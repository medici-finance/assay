package deskkit

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// historyForge is a fake GitHub with every change of a repository. It serves the kept-list
// document and the bounded window (ListChanges); cursors name the value they are ordered by.
type historyForge struct {
	t        *testing.T
	changes  []keptChange // by number
	minute   int          // the forge's clock
	event    func(h *historyForge, i int)
	fault    func(i int) int
	hidden   int // changes the count has and the list does not
	history  int // requests for the kept-list document
	window   int // and for the bounded window
	searches int
	srv      *httptest.Server
}

func newHistoryForge(t *testing.T, n int) *historyForge {
	t.Helper()
	dir := t.TempDir()
	old := dirOverride
	dirOverride = dir
	t.Cleanup(func() { dirOverride = old })
	h := &historyForge{t: t}
	for i := 1; i <= n; i++ {
		state := "MERGED"
		if i%10 == 0 {
			state = "CLOSED"
		} else if i > n-5 {
			state = "OPEN"
		}
		h.add(state, fmt.Sprintf("text\n\nBrief: stream/%02d\n", i))
	}
	h.srv = httptest.NewServer(h)
	t.Cleanup(h.srv.Close)
	return h
}

func (h *historyForge) tick() time.Time {
	h.minute++
	return time.Date(2026, 1, 1, 0, h.minute, 0, 0, time.UTC)
}

func (h *historyForge) add(state, body string) {
	h.changes = append(h.changes, keptChange{Number: len(h.changes) + 1, State: state, Body: body, UpdatedAt: h.tick()})
}

func (h *historyForge) touch(n int, state, body string) {
	h.changes[n-1] = keptChange{Number: n, State: state, Body: body, UpdatedAt: h.tick()}
}

func (h *historyForge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query     string
		Variables struct {
			First  int
			After  string
			States []string
			By     struct{ Field, Direction string }
		}
	}
	if r.URL.Path == "/search/issues" {
		h.searches++
	}
	if r.URL.Path != "/graphql" || json.NewDecoder(r.Body).Decode(&req) != nil {
		http.Error(w, `{"message":"API rate limit exceeded"}`, http.StatusForbidden)
		return
	}
	v := req.Variables
	switch req.Query {
	case ghChangeHistoryQuery:
		h.history++
	case ghListChangesQuery:
		h.window++
		v.By.Field, v.By.Direction = "UPDATED_AT", "DESC"
	default:
		h.t.Errorf("unknown document %s", req.Query)
	}
	i := h.history + h.window
	if h.event != nil {
		h.event(h, i)
	}
	if h.fault != nil {
		if code := h.fault(i); code != 0 {
			w.WriteHeader(code)
			_, _ = w.Write([]byte(`{"message":"no"}`))
			return
		}
	}
	list := slices.Clone(h.changes)
	key := func(c keptChange) string { return fmt.Sprintf("%08d", c.Number) }
	if v.By.Field == "UPDATED_AT" {
		key = func(c keptChange) string { return fmt.Sprintf("%012d%08d", c.UpdatedAt.Unix(), c.Number) }
	}
	slices.SortFunc(list, func(a, b keptChange) int {
		if v.By.Direction == "DESC" {
			a, b = b, a
		}
		return strings.Compare(key(a), key(b))
	})
	counts := map[string]int{"OPEN": h.hidden}
	nodes, end, more := []any{}, "", false
	for _, c := range list {
		counts[c.State]++
		if len(v.States) > 0 && !slices.Contains(v.States, c.State) {
			continue
		}
		if v.After != "" && (v.By.Direction == "DESC") == (key(c) >= v.After) && key(c) != v.After || key(c) == v.After {
			continue
		}
		if len(nodes) == v.First {
			more = true
			continue
		}
		end = key(c)
		nodes = append(nodes, map[string]any{"number": c.Number, "state": c.State, "body": c.Body, "updatedAt": c.UpdatedAt})
	}
	total := func(s string) any { return map[string]any{"totalCount": counts[s]} }
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": map[string]any{
		"pullRequests": map[string]any{"pageInfo": map[string]any{"hasNextPage": more, "endCursor": end}, "nodes": nodes},
		"open":         total("OPEN"), "merged": total("MERGED"), "closed": total("CLOSED")}}})
}

// read is one run: a client of its own, with what an earlier run left on disk.
func (h *historyForge) read() (refs []PRRef, incomplete bool, err error) {
	h.history, h.window = 0, 0
	return RepresentedPRHistory(&GitHubForge{Token: "stub", BaseURL: h.srv.URL, Client: h.srv.Client()}, pagedRepo)
}

// check reads and compares the answer with the forge's own changes.
func (h *historyForge) check(when string) []PRRef {
	h.t.Helper()
	refs, incomplete, err := h.read()
	if err != nil || incomplete {
		h.t.Fatalf("%s: incomplete=%v err=%v", when, incomplete, err)
	}
	got := map[int]PRRef{}
	for i, r := range refs {
		if r.PastWindow != (i >= forgeListChangesWindow) {
			h.t.Fatalf("%s: change %d of the list has PastWindow=%v", when, i, r.PastWindow)
		}
		r.PastWindow = false
		got[r.Number] = r
	}
	want := map[int]PRRef{}
	for _, c := range h.changes {
		if c.State != "CLOSED" {
			want[c.Number] = PRRef{Number: c.Number, State: c.State, Body: c.Body}
		}
	}
	if len(got) != len(refs) || !reflect.DeepEqual(got, want) {
		h.t.Fatalf("%s: %d changes, want %d", when, len(refs), len(want))
	}
	return refs
}

func TestChangeHistoryReadsOnlyWhatMoved(t *testing.T) {
	h := newHistoryForge(t, 1200)
	refs, incomplete, err := RepresentedPRRefs(&GitHubForge{Token: "stub", BaseURL: h.srv.URL, Client: h.srv.Client()}, pagedRepo)
	if err != nil || !incomplete || len(refs) != 500 {
		t.Fatalf("the bounded read: %d changes, incomplete=%v, %v", len(refs), incomplete, err)
	}
	windowed := h.window
	h.check("first read")
	first := h.history
	h.check("nothing moved")
	if h.history != 1 || h.window != 0 {
		t.Errorf("a repeat took %d requests and %d of the window, want 1 and 0", h.history, h.window)
	}
	t.Logf("1200 changes: %d requests for the last 500, %d for the first whole read, %d for the next", windowed, first, h.history)
	if first > 1200/changeHistoryPage+3 {
		t.Errorf("the first read took %d requests", first)
	}

	h.touch(3, "MERGED", "Brief: other/01\n") // an old body, edited
	h.touch(1199, "CLOSED", h.changes[1198].Body)
	h.touch(10, "OPEN", h.changes[9].Body)
	h.add("OPEN", "Issue: #9\n")
	h.check("four moved")
	if h.history != 1 {
		t.Errorf("four changes took %d requests, want 1", h.history)
	}
	for n := 100; n < 300; n++ {
		h.touch(n, "MERGED", "Brief: s/01\n")
	}
	h.check("two hundred moved")
	if h.history > 7 {
		t.Errorf("two hundred changes took %d requests, want at most 7", h.history)
	}
}

// The order is the bounded read's for the window and the search's, newest first, behind it.
func TestChangeHistoryOrder(t *testing.T) {
	h := newHistoryForge(t, 700)
	h.touch(5, "MERGED", "Brief: s/05\n")
	want, _, err := RepresentedPRRefs(&GitHubForge{Token: "stub", BaseURL: h.srv.URL, Client: h.srv.Client()}, pagedRepo)
	if err != nil {
		t.Fatal(err)
	}
	refs := h.check("read")
	if refs[0].Number != 5 || !reflect.DeepEqual(refs[:500], want) {
		t.Errorf("the first five hundred are not the window's, in its order")
	}
	if !slices.IsSortedFunc(refs[500:], func(a, b PRRef) int { return b.Number - a.Number }) {
		t.Errorf("the changes past the window are not newest first")
	}
}

// An issue's change is the one that the window followed by a search names, whatever order the
// changes past the window were made in, and is found without the search.
func TestIssueIndexSameFromTheKeptList(t *testing.T) {
	h := newHistoryForge(t, 900)
	rnd := rand.New(rand.NewPCG(3, 3))
	states := []string{"MERGED", "MERGED", "MERGED", "MERGED", "MERGED", "CLOSED", "OPEN"}
	for range 1200 {
		h.touch(1+rnd.IntN(900), states[rnd.IntN(len(states))], fmt.Sprintf("Issue: #%d\n", 1+rnd.IntN(400)))
	}
	g := &GitHubForge{Token: "stub", BaseURL: h.srv.URL, Client: h.srv.Client()}
	var intake []ChangedFile // puts any of the issues on the board
	for n := 1; n <= 400; n++ {
		intake = append(intake, cfAdded(fmt.Sprintf("docs/streams/issue-loop/app-issue-%d.md", n)))
	}
	files := func(_ string, n int) ([]ChangedFile, error) {
		if n%3 == 0 {
			return intake, nil
		}
		return []ChangedFile{cfAdded("app.py")}, nil
	}
	searches := 0
	before := &IssuePRIndex{Files: files, List: func(string) ([]PRRef, bool, error) { return RepresentedPRRefs(g, pagedRepo) },
		Lookup: func(string, string) (hits []PRRef, _ error) {
			searches++
			for _, c := range h.changes {
				hits = append(hits, PRRef{Number: c.Number, State: c.State, Body: c.Body})
			}
			return hits, nil
		}}
	after := &IssuePRIndex{Files: files, List: func(string) ([]PRRef, bool, error) { return RepresentedPRHistory(g, pagedRepo) }}
	for n := 1; n <= 400; n++ {
		at := DispatchIssue{Repo: pagedRepo.Slug(), Number: n}
		want, err := before.Match(at)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := after.Match(at); err != nil || got != want {
			t.Errorf("issue #%d: %+v (%v), want %+v", n, got, err, want)
		}
	}
	if searches < 100 {
		t.Errorf("only %d issues were past the window", searches)
	}
}

// Changes that move while a walk is under way, at every point of it, are in the answer.
func TestChangeHistoryMovingChanges(t *testing.T) {
	for at := 1; at <= 9; at++ {
		h := newHistoryForge(t, 180)
		h.event = func(h *historyForge, i int) {
			if i == at {
				h.touch(20, "OPEN", "Brief: moved/20\n")
				h.touch(150, "MERGED", "Brief: moved/150\n")
				h.add("OPEN", "Brief: new/01\n")
			}
		}
		h.check(fmt.Sprintf("first read, moved at request %d", at))
		h.event = nil
		for n := 1; n <= 120; n++ {
			h.touch(n, "MERGED", "Brief: s/02\n")
		}
		h.event = func(h *historyForge, i int) {
			if i == at {
				h.touch(30, "CLOSED", "Brief: moved/30\n")
				h.touch(160, "OPEN", "Brief: moved/160\n")
			}
		}
		h.check(fmt.Sprintf("later read, moved at request %d", at))
	}
}

func TestChangeHistoryInterruptedWalkGoesOn(t *testing.T) {
	h := newHistoryForge(t, 1200)
	h.fault = func(i int) int {
		if i == 15 {
			return http.StatusTooManyRequests
		}
		return 0
	}
	if _, _, err := h.read(); !IsForgeRateLimited(err) || h.window != 0 {
		t.Fatalf("a spent rate limit must end the run: %v, %d requests of the window", err, h.window)
	}
	h.fault = nil
	h.touch(7, "OPEN", "Brief: s/07\n")
	h.check("the next run")
	if h.history > 15 {
		t.Errorf("%d requests: the walk began again", h.history)
	}
}

// A list that cannot be proven whole is never given out as one.
func TestChangeHistoryFallsBack(t *testing.T) {
	bounded := func(h *historyForge, when string) {
		t.Helper()
		refs, incomplete, err := h.read()
		if err != nil || !incomplete || len(refs) != 500 || h.window == 0 {
			t.Fatalf("%s: %d changes, incomplete=%v, %v", when, len(refs), incomplete, err)
		}
	}
	h := newHistoryForge(t, 700)
	h.hidden = 1
	bounded(h, "the forge counts a change it does not list")
	bounded(h, "the run after that")
	if h.history != 0 {
		t.Errorf("a repository that does not add up was read again at once: %d requests", h.history)
	}

	h = newHistoryForge(t, 700)
	h.fault = func(i int) int {
		if h.window == 0 {
			return http.StatusForbidden
		}
		return 0
	}
	bounded(h, "the document is refused")

	h = newHistoryForge(t, 700)
	h.check("whole")
	h.changes = h.changes[:699] // one is gone, and no update says so
	h.check("one is gone")

	files, err := filepath.Glob(filepath.Join(dirOverride, "change-history", "*"))
	if err != nil || len(files) != 1 {
		t.Fatalf("kept files %v, %v", files, err)
	}
	if info, err := os.Stat(files[0]); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the kept list has mode %v, %v", info.Mode(), err)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(files[0], raw[:len(raw)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	h.check("a torn file")

	// Another repository's file under this one's name is no list of this one's.
	if err := os.WriteFile(files[0], raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadChangeHistory(h.srv.URL, ForgeRepo{Owner: "o", Name: "r"}); !got.Whole {
		t.Fatalf("the kept list does not load")
	}
	if err := os.Rename(files[0], filepath.Join(filepath.Dir(files[0]), strings.Replace(filepath.Base(files[0]), "o__r", "o__s", 1))); err != nil {
		t.Fatal(err)
	}
	if got := loadChangeHistory(h.srv.URL, ForgeRepo{Owner: "o", Name: "s"}); got.Whole || len(got.Changes) != 0 {
		t.Errorf("a list of o/r was taken for o/s")
	}
}

// A kept list is on this machine for seven days after the last run that the forge let use it. A
// list in use stays, also when nothing in it changes; one whose repository can no longer be read
// is not in use, however often it is asked for.
func TestChangeHistoryExpires(t *testing.T) {
	const day = 24 * time.Hour
	h := newHistoryForge(t, 300)
	h.check("first read")
	dir := filepath.Join(dirOverride, "change-history")
	files, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil || len(files) != 1 {
		t.Fatalf("kept files %v, %v", files, err)
	}
	own := files[0]
	age := func(path string, by time.Duration) {
		t.Helper()
		then := time.Now().Add(-by)
		if err := os.Chtimes(path, then, then); err != nil {
			t.Fatal(err)
		}
	}
	there := func(path string) bool { _, err := os.Lstat(path); return err == nil }
	put := func(name string, by time.Duration) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("text of a pull request"), 0o600); err != nil {
			t.Fatal(err)
		}
		age(path, by)
		return path
	}

	oldList, oldTemp := put("o__gone.json.gz", 8*day), put(".tmp-1", 8*day)
	newList, newTemp := put("o__other.json.gz", 6*day), put(".tmp-2", time.Minute)
	age(own, 6*day)
	h.check("six days later, nothing moved")
	if h.history != 1 {
		t.Errorf("a list in use was read again: %d requests", h.history)
	}
	if there(oldList) || there(oldTemp) {
		t.Errorf("unused for eight days and still there: the list %v, the temp file %v", there(oldList), there(oldTemp))
	}
	if !there(newList) || !there(newTemp) {
		t.Errorf("removed too early: the list %v, the temp file %v", !there(newList), !there(newTemp))
	}
	if info, err := os.Stat(own); err != nil || time.Since(info.ModTime()) > day {
		t.Errorf("a run that used the list left it six days old: %v", err)
	}

	age(own, 6*day)
	h.fault = func(int) int { return http.StatusNotFound }
	if _, _, err := h.read(); err == nil {
		t.Fatal("a repository that is not there was read")
	}
	if info, err := os.Stat(own); err != nil || time.Since(info.ModTime()) < 5*day {
		t.Errorf("a run that the forge refused counts as use of the list: %v", err)
	}
	age(own, 8*day)
	_, _, _ = h.read()
	if kept := loadChangeHistory(h.srv.URL, pagedRepo); len(kept.Changes) != 0 {
		t.Errorf("%d changes of a repository that cannot be read are still there", len(kept.Changes))
	}

	// The seven days pass for a list of this repository too, before it is used.
	h.fault = nil
	h.check("read again")
	age(own, 8*day)
	h.check("eight days later")
	if h.history < 300/changeHistoryPage {
		t.Errorf("a list unused for eight days was used: %d requests", h.history)
	}

	// Any backend's run clears them, and a missing folder is no error.
	age(own, 8*day)
	_, _, _ = RepresentedPRHistory(&GitLabForge{Token: "stub", BaseURL: h.srv.URL}, pagedRepo)
	if there(own) {
		t.Error("a run on GitLab left a list unused for eight days")
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	PruneChangeHistory(time.Now())
}
