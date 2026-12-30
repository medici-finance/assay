package adapter_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/medici-finance/assay/deskd/internal/adapter"
	"github.com/medici-finance/assay/deskd/internal/domain"
)

// ownerTokens is a TokenSource whose answer a test changes between cycles.
type ownerTokens map[string]string

func (s ownerTokens) Resolve(owners []string) (map[string]string, []adapter.MissingToken) {
	got := map[string]string{}
	var missing []adapter.MissingToken
	for _, o := range owners {
		if s[o] == "" {
			missing = append(missing, adapter.MissingToken{Owner: o, Detail: "test source"})
			continue
		}
		got[o] = s[o]
	}
	return got, missing
}

// One list request per label, each cycle, through the router deskd ships.
//
// regression: #9674
func TestCyclesAreConditional(t *testing.T) {
	const labels = 4
	f := &listAPI{pages: map[string][][]int{"needs-decision": {{1}}, "ask": {{2}}}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	src := ownerTokens{"o": "first"}
	router := adapter.NewReloadingRouter(srv.URL, src, []string{"o"}, nil)
	repo := adapter.Repo{Owner: "o", Name: "r"}
	cycle := func() adapter.FetchResult {
		router.RefreshCycle(context.Background())
		return router.FetchEscalations(context.Background(), repo)
	}
	wantFull := func(t *testing.T, res adapter.FetchResult) {
		t.Helper()
		wantSet(t, res, 1, 2)
		if full, cond := f.asked(); full != labels || cond != 0 {
			t.Fatalf("%d full and %d conditional list requests, want every one full", full, cond)
		}
	}
	wantUnchanged := func(t *testing.T) {
		t.Helper()
		res := cycle()
		if !res.Health.NotModified || res.Health.Assessment.Confidence != domain.CheckedClean {
			t.Fatalf("health = %+v, want checked-clean and not modified", res.Health)
		}
		if n, ok := res.Candidates.Value(); !ok || n != 2 {
			t.Errorf("an unchanged set of 2 reports %d candidates (known: %v)", n, ok)
		}
		if res.Stored != nil {
			t.Error("an unchanged result asks to be stored")
		}
		if full, cond := f.asked(); full != 0 || cond != labels {
			t.Fatalf("%d full and %d conditional list requests, want every one conditional", full, cond)
		}
	}

	wantFull(t, stored(cycle()))
	wantUnchanged(t)

	t.Run("result not stored", func(t *testing.T) {
		f.set(func() { f.rev = map[int]int{1: 1} })
		wantSet(t, cycle(), 1, 2)
		f.asked()
		wantFull(t, cycle())
		wantFull(t, stored(cycle()))
		wantUnchanged(t)
	})
	t.Run("one issue refreshed", func(t *testing.T) {
		if _, ok, err := router.FetchOne(context.Background(), repo, 1); !ok || err != nil {
			t.Fatalf("refresh: found %v, err %v", ok, err)
		}
		wantFull(t, stored(cycle()))
		wantUnchanged(t)
	})
	t.Run("token changed", func(t *testing.T) {
		src["o"] = "second"
		wantFull(t, stored(cycle()))
		wantUnchanged(t)
	})
	t.Run("token missing for a cycle", func(t *testing.T) {
		src["o"] = ""
		if res := cycle(); res.Health.Assessment.Confidence == domain.CheckedClean {
			t.Fatalf("a cycle with no token read clean: %+v", res.Health)
		}
		src["o"] = "second"
		wantFull(t, stored(cycle()))
		wantUnchanged(t)
	})
}

// regression: #9674
func TestPageMemoryPerRepo(t *testing.T) {
	f := &listAPI{pages: map[string][][]int{"ask": {{1}}}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := adapter.NewGitHub(srv.URL, "read-token", nil)
	repos := []adapter.Repo{{Owner: "o", Name: "a"}, {Owner: "o", Name: "b"}}
	for _, r := range repos {
		wantSet(t, stored(c.FetchEscalations(context.Background(), r)), 1)
	}
	for _, r := range repos {
		if res := c.FetchEscalations(context.Background(), r); !res.Health.NotModified {
			t.Errorf("%s: health = %+v, want not modified", r, res.Health)
		}
	}
}

// Fails under -race, or on a concurrent map access, if the page memory is
// touched without its lock.
//
// regression: #9674
func TestPageMemoryLocked(t *testing.T) {
	f := &listAPI{pages: map[string][][]int{"ask": {{1}}}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	c := adapter.NewGitHub(srv.URL, "read-token", nil)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 5 {
				stored(c.FetchEscalations(context.Background(), adapter.Repo{Owner: "o", Name: fmt.Sprint(i % 2)}))
			}
		}()
	}
	wg.Wait()
}

// A page is full by what GitHub sent, pull requests included, and a pull
// request is never one of the issues.
//
// regression: #9674
func TestFullPageWithPullRequest(t *testing.T) {
	full := make([]int, 100)
	for i := range full {
		full[i] = i + 1
	}
	f := &listAPI{pages: map[string][][]int{"ask": {full}}, pulls: map[int]bool{100: true}}
	poll := startList(t, f)
	wantSet(t, poll(), full[:99]...)
	f.set(func() { f.pages["ask"] = [][]int{full, {101}} })
	wantSet(t, poll(), append(slices.Clone(full[:99]), 101)...)
}

// regression: #9674
func TestNextPageAddress(t *testing.T) {
	var elsewhere atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		elsewhere.Add(1)
		_, _ = w.Write([]byte(`[]`))
	}))
	defer other.Close()

	at := func(format string) func(*http.Request, int) string {
		return func(r *http.Request, page int) string {
			q := r.URL.Query()
			q.Set("page", fmt.Sprint(page))
			return strings.NewReplacer("HOST", r.Host, "PATH", r.URL.Path).Replace(format) + "?" + q.Encode()
		}
	}
	for name, c := range map[string]struct {
		link func(*http.Request, int) string
		ok   bool
	}{
		"same path":           {at("http://HOSTPATH"), true},
		"by-id path":          {at("http://HOST/repositories/7/issues"), true},
		"another host":        {at(other.URL + "PATH"), false},
		"another scheme":      {at("https://HOSTPATH"), false},
		"user in the address": {at("http://u@HOSTPATH"), false},
		"no host":             {at("PATH"), false},
		"another repo":        {at("http://HOST/repos/o/other/issues"), false},
		"another list":        {at("http://HOST/repositories/7/pulls"), false},
		"a second id": {func(r *http.Request, page int) string {
			return at(fmt.Sprintf("http://HOST/repositories/%d/issues", page))(r, page)
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := &listAPI{pages: map[string][][]int{"ask": {{1}, {2}, {3}}}, link: c.link}
			poll := startList(t, f)
			res := poll()
			if c.ok {
				wantSet(t, res, 1, 2, 3)
				if res := poll(); !res.Health.NotModified {
					t.Errorf("second poll: health = %+v, want not modified", res.Health)
				}
				return
			}
			if res.Health.Assessment.Confidence == domain.CheckedClean {
				t.Errorf("read clean: %+v", res.Health)
			}
			if !strings.Contains(res.Health.Assessment.Reason, "next-page address") {
				t.Errorf("reason does not name the next-page address: %s", res.Health.Assessment.Reason)
			}
			if n := elsewhere.Load(); n != 0 {
				t.Errorf("%d request(s) reached another server", n)
			}
		})
	}
}
