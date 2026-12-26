package adapter_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/medici-finance/assay/deskd/internal/adapter"
	"github.com/medici-finance/assay/deskd/internal/domain"
)

// listAPI is a stand-in GitHub that honours If-None-Match. A page's ETag is a
// hash of its body only, so a Link header that changes on its own does not
// change the ETag.
type listAPI struct {
	mu    sync.Mutex
	pages map[string][][]int // label -> pages of issue numbers
	rev   map[int]int        // bumped by an edit, so the page body changes
	// fault injection
	failLabel string // this label's list answers 500
	failGraph bool   // the by-number lookup answers 502
	gone      int    // the by-number lookup answers null for this number
	always304 bool
	pulls     map[int]bool // these numbers are pull requests
	// link, when set, gives the next-page address sent with a page that has one.
	link   func(r *http.Request, page int) string
	seen   []string // one entry per list request: "full" or "conditional"
	graphs int
}

func (f *listAPI) set(mutate func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	mutate()
}

func (f *listAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/graphql" {
		f.graph(w, r)
		return
	}
	kind := "full"
	if r.Header.Get("If-None-Match") != "" {
		kind = "conditional"
	}
	f.seen = append(f.seen, kind)
	label := r.URL.Query().Get("labels")
	if label == f.failLabel {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if f.always304 {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	page := 1
	if p := r.URL.Query().Get("page"); p != "" {
		_, _ = fmt.Sscan(p, &page)
	}
	items := []map[string]any{}
	if pages := f.pages[label]; page <= len(pages) {
		for _, n := range pages[page-1] {
			item := map[string]any{"number": n, "rev": f.rev[n]}
			if f.pulls[n] {
				item["pull_request"] = map[string]any{}
			}
			items = append(items, item)
		}
	}
	body, _ := json.Marshal(items)
	tag := fmt.Sprintf(`"%x"`, sha256.Sum256(body))
	w.Header().Set("ETag", tag)
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if page < len(f.pages[label]) {
		q := r.URL.Query()
		q.Set("page", fmt.Sprint(page+1))
		next := fmt.Sprintf("http://%s%s?%s", r.Host, r.URL.Path, q.Encode())
		if f.link != nil {
			next = f.link(r, page+1)
		}
		w.Header().Set("Link", fmt.Sprintf(`<%s>; rel="next"`, next))
	}
	_, _ = w.Write(body)
}

func (f *listAPI) graph(w http.ResponseWriter, r *http.Request) {
	f.graphs++
	if f.failGraph {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	var req struct {
		Query string `json:"query"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	repo := map[string]any{}
	for _, line := range strings.Split(req.Query, "\n") {
		var alias, n int
		if _, err := fmt.Sscanf(strings.TrimSpace(line), "a%d: issue(number: %d)", &alias, &n); err != nil {
			continue
		}
		var issue any
		if n != f.gone {
			issue = map[string]any{"number": n, "state": "OPEN"}
		}
		repo[fmt.Sprintf("a%d", alias)] = issue
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": repo}})
}

// startList serves f and returns a poll of one repo through ONE long-lived
// client whose caller stores every clean result, so ETags carry from each poll
// to the next.
func startList(t *testing.T, f *listAPI) func() adapter.FetchResult {
	t.Helper()
	if f.rev == nil {
		f.rev = map[int]int{}
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c := adapter.NewGitHub(srv.URL, "read-token", nil)
	return func() adapter.FetchResult {
		return stored(c.FetchEscalations(context.Background(), adapter.Repo{Owner: "o", Name: "r"}))
	}
}

// asked counts the list requests since the last call.
func (f *listAPI) asked() (full, conditional int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.seen {
		if s == "full" {
			full++
		} else {
			conditional++
		}
	}
	f.seen = nil
	return full, conditional
}

// stored is what the poller does once a result's rows are in the index.
func stored(res adapter.FetchResult) adapter.FetchResult {
	if res.Stored != nil {
		res.Stored()
	}
	return res
}

func numbersOf(res adapter.FetchResult) []int {
	var out []int
	for _, i := range res.Issues {
		out = append(out, i.Number)
	}
	return out
}

// wantSet requires a checked-clean, changed result holding exactly want.
func wantSet(t *testing.T, res adapter.FetchResult, want ...int) {
	t.Helper()
	if res.Health.Assessment.Confidence != domain.CheckedClean || res.Health.NotModified {
		t.Fatalf("confidence %v, not_modified %v (%s); want a checked-clean changed set",
			res.Health.Assessment.Confidence, res.Health.NotModified, res.Health.Assessment.Reason)
	}
	if got := numbersOf(res); !slices.Equal(got, want) {
		t.Errorf("issues = %v, want %v", got, want)
	}
}

// regression: #9672
func TestPartlyUnchangedList(t *testing.T) {
	f := &listAPI{pages: map[string][][]int{
		"needs-decision": {{1}},
		"question":       {{2}},
		"ask":            {{100}, {200}},
	}}
	poll := startList(t, f)
	wantSet(t, poll(), 1, 2, 100, 200)

	t.Run("nothing changed", func(t *testing.T) {
		before := f.graphs
		res := poll()
		if !res.Health.NotModified || res.Health.Assessment.Confidence != domain.CheckedClean {
			t.Fatalf("health = %+v, want checked-clean and not modified", res.Health)
		}
		if f.graphs != before {
			t.Errorf("an unchanged set cost %d by-number lookups", f.graphs-before)
		}
	})
	steps := []struct {
		name   string
		change func()
		want   []int
	}{
		{"one label changed", func() { f.rev[2]++ }, []int{1, 2, 100, 200}},
		{"only a later page changed", func() { f.pages["ask"][1] = []int{201} }, []int{1, 2, 100, 201}},
		{"a later page unchanged", func() { f.rev[100]++ }, []int{1, 2, 100, 201}},
		{"an issue closed", func() { f.pages["needs-decision"] = nil }, []int{2, 100, 201}},
		{"a later page lost its label", func() { f.pages["ask"] = [][]int{{100}} }, []int{2, 100}},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			f.set(s.change)
			wantSet(t, poll(), s.want...)
		})
	}
}

// regression: #9672
func TestFullPageGainsNext(t *testing.T) {
	full := make([]int, 100)
	for i := range full {
		full[i] = i + 1
	}
	f := &listAPI{pages: map[string][][]int{"ask": {full}}}
	poll := startList(t, f)
	wantSet(t, poll(), full...)
	// An older issue gains the label: page 1 is unchanged, page 2 appears.
	f.set(func() { f.pages["ask"] = [][]int{full, {101}} })
	wantSet(t, poll(), append(slices.Clone(full), 101)...)
}

// A change the client never handed back in full must be read again, not
// answered "not modified" from the ETags that the failed poll saw.
//
// regression: #9672
func TestUnstoredChangeReread(t *testing.T) {
	for name, fault := range map[string]func(f *listAPI, on bool){
		"a later label's list failed": func(f *listAPI, on bool) {
			f.failLabel = map[bool]string{true: "ask"}[on]
		},
		"the by-number lookup failed": func(f *listAPI, on bool) { f.failGraph = on },
		"a listed issue did not resolve": func(f *listAPI, on bool) {
			f.gone = map[bool]int{true: 3}[on]
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := &listAPI{pages: map[string][][]int{"needs-decision": {{1}}, "ask": {{2}}}}
			poll := startList(t, f)
			wantSet(t, poll(), 1, 2)

			f.set(func() {
				f.pages["needs-decision"] = [][]int{{1, 3}}
				fault(f, true)
			})
			for range 2 {
				if res := poll(); res.Health.Assessment.Confidence == domain.CheckedClean {
					t.Fatalf("poll under the fault read clean: %+v", res.Health)
				}
			}
			f.set(func() { fault(f, false) })
			wantSet(t, poll(), 1, 2, 3)
		})
	}
}

// regression: #9672
func TestCappedListStaysUnknown(t *testing.T) {
	var pages [][]int
	for n := range 41 {
		pages = append(pages, []int{n + 1})
	}
	poll := startList(t, &listAPI{pages: map[string][][]int{"ask": pages}})
	for i := range 2 {
		if res := poll(); res.Health.Assessment.Confidence == domain.CheckedClean {
			t.Fatalf("poll %d of a list past the page budget read clean: %+v", i+1, res.Health)
		}
	}
}

// regression: #9672
func TestUnasked304(t *testing.T) {
	poll := startList(t, &listAPI{always304: true})
	if res := poll(); res.Health.Assessment.Confidence == domain.CheckedClean {
		t.Fatalf("a 304 to a request with no If-None-Match read clean: %+v", res.Health)
	}
}
