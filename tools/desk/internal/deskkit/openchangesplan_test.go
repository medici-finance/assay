package deskkit

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// movingQueue is a fake GitHub that serves the open-change documents with their index. Its queue
// can move: event runs before request i (1-based) is answered, or, for i = 0, between the index
// and the page of the first request. Cursors name a change (GitHub's do) or, with offsets, a
// position in the list.
type movingQueue struct {
	mu       sync.Mutex
	open     []int // newest first
	offsets  bool
	noIndex  bool
	latency  time.Duration
	before   func(kind, after string) // runs before the request has its turn
	event    func(q *movingQueue, i int)
	fault    func(i int, kind, after string) string
	files    func(n int) map[string]any
	errors   []any
	branch   any
	requests []string // kind:after:size
	inFlight int
	most     int
}

func newMovingQueue(n int) *movingQueue {
	q := &movingQueue{}
	for i := n; i > 0; i-- {
		q.open = append(q.open, i*10)
	}
	return q
}

func (q *movingQueue) insert(n int) {
	at := slices.IndexFunc(q.open, func(o int) bool { return o < n })
	if at < 0 {
		at = len(q.open)
	}
	q.open = slices.Insert(q.open, at, n)
}

func (q *movingQueue) remove(n int) {
	q.open = slices.DeleteFunc(q.open, func(o int) bool { return o == n })
}

func (q *movingQueue) slice(after string, size int) (from, to int) {
	if after != "" {
		n, _ := strconv.Atoi(after)
		if q.offsets {
			from = min(n, len(q.open))
		} else {
			for from < len(q.open) && q.open[from] >= n {
				from++
			}
		}
	}
	return from, min(from+size, len(q.open))
}

func (q *movingQueue) cursor(at int) string {
	if q.offsets {
		return strconv.Itoa(at + 1)
	}
	return strconv.Itoa(q.open[at])
}

func (q *movingQueue) node(n int, withFiles bool) map[string]any {
	head := fmt.Sprintf("%040x", n)
	m := map[string]any{"number": n, "title": fmt.Sprintf("change %d", n), "state": "OPEN", "body": "",
		"createdAt": time.Date(2026, 1, 1, 0, n, 0, 0, time.UTC),
		"author":    map[string]any{"login": "ada", "__typename": "User"}, "headRefOid": head, "headRefName": "b", "baseRefName": "main",
		"labels":  map[string]any{"nodes": []any{}},
		"reviews": map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": []any{}},
		"commits": map[string]any{"nodes": []any{}}}
	if withFiles {
		m["changedFiles"] = 1
		m["files"] = map[string]any{"pageInfo": map[string]any{"hasNextPage": false},
			"nodes": []any{map[string]any{"path": fmt.Sprintf("src/%d.go", n), "changeType": "MODIFIED"}}}
		if q.files != nil {
			for k, v := range q.files(n) {
				m[k] = v
			}
		}
	}
	return m
}

func (q *movingQueue) indexOf(after string) map[string]any {
	from, to := q.slice(after, 100)
	edges := []any{}
	for i := from; i < to; i++ {
		edges = append(edges, map[string]any{"cursor": q.cursor(i), "node": map[string]any{"number": q.open[i]}})
	}
	return map[string]any{"totalCount": len(q.open), "pageInfo": map[string]any{"hasNextPage": to < len(q.open)}, "edges": edges}
}

func (q *movingQueue) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	if r.URL.Path != "/graphql" || json.NewDecoder(r.Body).Decode(&req) != nil {
		http.Error(w, `{"message":"not served"}`, http.StatusNotFound)
		return
	}
	kind := map[string]string{
		ghOpenChangesQuery: "page", ghReviewQueueQuery: "page", ghReviewQueueLightQuery: "light", ghOpenIndexQuery: "index",
		ghOpenChangesFirstQuery: "first", ghReviewQueueFirstQuery: "first", ghQueuedChangesQuery: "chosen",
	}[req.Query]
	q.mu.Lock()
	q.inFlight++
	q.most = max(q.most, q.inFlight)
	q.mu.Unlock()
	time.Sleep(q.latency)
	after, _ := req.Variables["after"].(string)
	if q.before != nil {
		q.before(kind, after)
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.inFlight--
	size, _ := req.Variables["first"].(float64)
	q.requests = append(q.requests, fmt.Sprintf("%s:%s:%d", kind, after, int(size)))
	i := len(q.requests)
	if q.event != nil {
		q.event(q, i)
	}
	w.Header().Set("Content-Type", "application/json")
	if q.fault != nil {
		switch q.fault(i, kind, after) {
		case "504":
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		case "403":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"Resource not accessible by integration"}`))
			return
		case "429":
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"message":"too many requests"}`))
			return
		}
	}
	repo := map[string]any{"visibility": "PRIVATE", "branch": q.branch}
	switch kind {
	case "index":
		repo["index"] = q.indexOf(after)
	case "chosen":
		for k := range forgeOpenChangesPage {
			if use, _ := req.Variables[fmt.Sprintf("use%d", k)].(bool); !use {
				continue
			}
			n := int(req.Variables[fmt.Sprintf("n%d", k)].(float64))
			node := q.node(n, true)
			if !slices.Contains(q.open, n) {
				node["state"] = "CLOSED"
			}
			repo[fmt.Sprintf("a%d", k)] = node
		}
	case "first", "page", "light":
		if kind == "first" && !q.noIndex {
			repo["index"] = q.indexOf("")
			if q.event != nil {
				q.event(q, 0)
			}
		}
		from, to := q.slice(after, int(size))
		nodes, end := []any{}, ""
		for i := from; i < to; i++ {
			nodes = append(nodes, q.node(q.open[i], kind != "light" && strings.Contains(req.Query, "changedFiles")))
			end = q.cursor(i)
		}
		repo["pullRequests"] = map[string]any{"pageInfo": map[string]any{"hasNextPage": to < len(q.open), "endCursor": end}, "nodes": nodes}
	default:
		http.Error(w, `{"message":"unknown document"}`, http.StatusNotFound)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": repo}, "errors": q.errors})
}

func (q *movingQueue) forge(t *testing.T) *GitHubForge {
	t.Helper()
	srv := httptest.NewServer(q)
	t.Cleanup(srv.Close)
	return &GitHubForge{Token: "stub", BaseURL: srv.URL, Client: srv.Client()}
}

func (q *movingQueue) read(t *testing.T) (*ReviewQueue, []int) {
	t.Helper()
	got, err := q.forge(t).ReviewQueueSnapshot(pagedRepo)
	if err != nil {
		t.Fatalf("%v\nrequests: %v", err, q.requests)
	}
	var nums []int
	for _, c := range got.Changes {
		nums = append(nums, c.Number)
	}
	return got, nums
}

func (q *movingQueue) count(kind string) (n int) {
	for _, r := range q.requests {
		if strings.HasPrefix(r, kind+":") {
			n++
		}
	}
	return n
}

// The planned walk gives the answer of the page-by-page one, for no more requests up to 150 open
// changes and one more for each further hundred.
func TestPlannedQueueEqualsSerialWalk(t *testing.T) {
	for _, n := range []int{0, 3, 25, 26, 56, 100, 101, 148, 150, 151, 217, 300, OpenChangesCeiling, OpenChangesCeiling + 30} {
		for _, offsets := range []bool{false, true} {
			serial, planned := newMovingQueue(n), newMovingQueue(n)
			serial.noIndex, serial.offsets, planned.offsets = true, offsets, offsets
			want, _ := serial.read(t)
			got, _ := planned.read(t)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("n=%d offsets=%v: the planned walk's answer differs", n, offsets)
			}
			limit := len(serial.requests)
			if in := min(n, OpenChangesCeiling); in > 150 {
				limit += (in - 1) / 100
			}
			if len(planned.requests) > limit {
				t.Errorf("n=%d: %d requests, the ceiling is %d (page by page: %d)\n%v", n, len(planned.requests), limit, len(serial.requests), planned.requests)
			}
		}
	}
}

// The index is only a plan: an error about it leaves the walk page by page.
func TestPlannedQueueWithoutItsIndex(t *testing.T) {
	q := newMovingQueue(60)
	q.errors = []any{map[string]any{"message": "timed out", "path": []any{"repository", "index", "edges", 3}}}
	q.event = func(q *movingQueue, i int) {
		if i == 0 {
			q.remove(300) // the index lists it still
		}
	}
	if _, nums := q.read(t); !slices.Equal(nums, q.open) || q.count("page") != 2 || q.count("chosen") != 0 {
		t.Errorf("%d changes, requests %v", len(nums), q.requests)
	}
}

func TestPlannedQueuePagesSideBySide(t *testing.T) {
	for _, n := range []int{148, 300} {
		serial, planned := newMovingQueue(n), newMovingQueue(n)
		serial.noIndex = true
		serial.latency, planned.latency = 40*time.Millisecond, 40*time.Millisecond
		start := time.Now()
		serial.read(t)
		before := time.Since(start)
		start = time.Now()
		planned.read(t)
		after := time.Since(start)
		t.Logf("%d open changes at 40 ms a request: %d requests %v page by page, %d requests %v planned", n, len(serial.requests), before.Round(time.Millisecond), len(planned.requests), after.Round(time.Millisecond))
		if serial.most != 1 || planned.most < 2 || planned.most > forgeOpenChangesParallel {
			t.Errorf("n=%d: %d requests at once page by page and %d planned, want 1 and 2 to %d", n, serial.most, planned.most, forgeOpenChangesParallel)
		}
	}
}

// Whatever moves while the queue is read, no change that stayed open is dropped.
func TestPlannedQueueDropsNothingThatStaysOpen(t *testing.T) {
	for _, tc := range []struct {
		name   string
		move   func(q *movingQueue)
		chosen int
	}{
		{"one opens", func(q *movingQueue) { q.insert(5000) }, 1},
		{"three open", func(q *movingQueue) { q.insert(5000); q.insert(5010); q.insert(5020) }, 1},
		{"an old one opens again in the middle", func(q *movingQueue) { q.insert(605) }, 1},
		{"one closes", func(q *movingQueue) { q.remove(600) }, 1},
		{"the last of a page closes", func(q *movingQueue) { q.remove(q.open[49]) }, 1},
	} {
		for _, offsets := range []bool{false, true} {
			for at := 0; at <= 4; at++ {
				t.Run(fmt.Sprintf("%s/offsets=%v/at=%d", tc.name, offsets, at), func(t *testing.T) {
					q := newMovingQueue(120)
					q.offsets = offsets
					before := slices.Clone(q.open)
					if offsets {
						// A list paged by position skips a change when one before it closes. GitHub's
						// is not, and the index still covers what it lists: the first hundred.
						before = before[:100]
					}
					q.event = func(q *movingQueue, i int) {
						if i == at {
							tc.move(q)
						}
					}
					_, got := q.read(t)
					for _, n := range before {
						if slices.Contains(q.open, n) && !slices.Contains(got, n) {
							t.Errorf("#%d was open throughout and is not in the answer\nrequests: %v", n, q.requests)
						}
					}
					if !slices.IsSortedFunc(got, func(a, b int) int { return b - a }) {
						t.Errorf("the answer is not newest first: %v", got)
					}
					if c := q.count("chosen"); c > tc.chosen {
						t.Errorf("%d reads by number, want at most %d: %v", c, tc.chosen, q.requests)
					}
				})
			}
		}
	}
}

// The first of the cases above by hand: a change opens after the index was taken and pushes #960
// off the first page. It is read on its own, in its place.
func TestPlannedQueueReadsThePushedOffChangeOnItsOwn(t *testing.T) {
	q := newMovingQueue(120)
	pushed := q.open[24]
	q.event = func(q *movingQueue, i int) {
		if i == 0 {
			q.insert(5000)
		}
	}
	got, nums := q.read(t)
	if len(nums) != 121 || nums[0] != 5000 || nums[25] != pushed || !got.Changes[25].FilesComplete {
		t.Fatalf("got %d changes, #%d first and #%d at 25; want 121, #5000 and #%d", len(nums), nums[0], nums[25], pushed)
	}
	if q.count("chosen") != 1 || len(q.requests) != 6 {
		t.Errorf("requests %v, want five pages and one read by number", q.requests)
	}
}

func TestPlannedQueueCannotReadAListedChange(t *testing.T) {
	q := newMovingQueue(60)
	q.event = func(q *movingQueue, i int) {
		if i == 0 {
			q.insert(5000)
		}
	}
	q.fault = func(_ int, kind, _ string) string {
		if kind == "chosen" {
			return "403"
		}
		return ""
	}
	if got, err := q.forge(t).ReviewQueueSnapshot(pagedRepo); err == nil || got != nil {
		t.Fatalf("a listed change that cannot be read must fail the read, got %v", got)
	}
}

// A page the forge did not finish is asked again at half the size, without file lists, up to the
// next boundary only: the pages after it are not asked for twice.
func TestPlannedQueueTransientPage(t *testing.T) {
	q := newMovingQueue(120)
	failed := false
	q.fault = func(_ int, kind, after string) string {
		if kind == "page" && after == strconv.Itoa(q.open[24]) && !failed {
			failed = true
			return "504"
		}
		return ""
	}
	got, nums := q.read(t)
	if !slices.Equal(nums, newMovingQueue(120).open) {
		t.Fatalf("got %d changes", len(nums))
	}
	if q.count("first") != 1 || q.count("page") != 4 || q.count("light") != 3 || q.count("chosen") != 0 {
		t.Errorf("requests %v, want the first page, four pages and three smaller ones", q.requests)
	}
	for i, c := range got.Changes {
		if c.FilesComplete != (i < 25 || i >= 50) {
			t.Fatalf("change %d of the queue: FilesComplete=%v", i, c.FilesComplete)
		}
	}
}

// A page that is read again in smaller ones, while a change of the queue closes: the walk goes on
// at the page that is waiting, as the page-by-page walk goes on at the next one.
func TestPlannedQueueTransientPageAndAClose(t *testing.T) {
	const n = 60
	for at := 0; at <= 6; at++ {
		for x := range n {
			q := newMovingQueue(n)
			gone, failed := q.open[x], false
			stays := slices.DeleteFunc(slices.Clone(q.open), func(o int) bool { return o == gone })
			q.event = func(q *movingQueue, i int) {
				if i == at {
					q.remove(gone)
				}
			}
			q.fault = func(i int, _, _ string) string {
				if i == 2 && !failed {
					failed = true
					return "504"
				}
				return ""
			}
			_, got := q.read(t)
			if got = slices.DeleteFunc(got, func(o int) bool { return o == gone }); !slices.Equal(got, stays) {
				t.Fatalf("#%d closes at request %d: got %v, want %v\nrequests: %v", gone, at, got, stays, q.requests)
			}
		}
	}
}

// The smaller pages read one change past the boundary, because the change at it had closed. The
// page that waits there was read while another one was open between the two.
func TestPlannedQueueKeepsItsOrderAcrossABoundary(t *testing.T) {
	q := newMovingQueue(75)
	waiting := make(chan struct{})
	q.before = func(kind, after string) {
		if kind == "page" && after == "510" {
			<-waiting
		}
	}
	q.event = func(q *movingQueue, i int) {
		if i == 0 {
			return
		}
		switch q.requests[i-1] {
		case "page:260:25":
			q.insert(255)
			close(waiting)
		case "light:510:12":
			q.remove(255)
			q.remove(260)
		}
	}
	q.fault = func(_ int, kind, after string) string {
		if kind == "page" && after == "510" {
			return "504"
		}
		return ""
	}
	_, got := q.read(t)
	if !slices.Contains(q.requests, "light:270:1") || !slices.Contains(got, 255) {
		t.Fatalf("the walk did not go past the boundary: %v", q.requests)
	}
	if !slices.IsSortedFunc(got, func(a, b int) int { return b - a }) {
		t.Errorf("the answer is not newest first: %v", got)
	}
}

// Moves and unfinished pages together, in many orders: no refusal but the forge's own, nothing
// that stayed open missing, nothing twice, newest first.
func TestPlannedQueueMovesAndFaultsTogether(t *testing.T) {
	for seed := range uint64(400) {
		r := rand.New(rand.NewPCG(seed, 1))
		q := newMovingQueue(1 + r.IntN(420))
		stays := map[int]bool{}
		for _, o := range q.open {
			stays[o] = true
		}
		moves, faults := r.IntN(10), r.IntN(4)
		q.event = func(q *movingQueue, _ int) {
			for ; moves > 0 && len(q.open) > 0 && r.IntN(2) == 0; moves-- {
				if r.IntN(2) == 0 {
					x := q.open[r.IntN(len(q.open))]
					q.remove(x)
					delete(stays, x)
				} else if x := 1 + r.IntN(4400); !slices.Contains(q.open, x) {
					q.insert(x)
				}
			}
		}
		q.fault = func(int, string, string) string {
			if faults > 0 && r.IntN(4) == 0 {
				faults--
				return "504"
			}
			return ""
		}
		srv := httptest.NewServer(q)
		got, err := (&GitHubForge{Token: "stub", BaseURL: srv.URL, Client: srv.Client()}).ReviewQueueSnapshot(pagedRepo)
		srv.Close()
		if err != nil {
			if !strings.Contains(err.Error(), "504") {
				t.Errorf("seed %d: %v\nrequests: %v", seed, err, q.requests)
			}
			continue
		}
		for i, c := range got.Changes {
			if i > 0 && got.Changes[i-1].Number <= c.Number {
				t.Errorf("seed %d: #%d comes after #%d", seed, c.Number, got.Changes[i-1].Number)
			}
			delete(stays, c.Number)
		}
		if len(stays) > 0 {
			t.Errorf("seed %d: %v stayed open and are not in the answer\nrequests: %v", seed, stays, q.requests)
		}
	}
}

func TestPlannedQueueRefusalStopsTheRest(t *testing.T) {
	for _, shape := range []string{"403", "429"} {
		q := newMovingQueue(900)
		q.latency = 3 * time.Millisecond
		refusedAt := 0
		// The refusals begin when the index is long enough to have many pages waiting to be sent.
		q.fault = func(i int, kind, _ string) string {
			if kind != "page" || q.count("index") < 7 {
				return ""
			}
			if refusedAt == 0 {
				refusedAt = i
			}
			return shape
		}
		got, err := q.forge(t).ReviewQueueSnapshot(pagedRepo)
		if err == nil || got != nil || IsForgeRateLimited(err) != (shape == "429") {
			t.Fatalf("%s: got %v, %v", shape, got, err)
		}
		if refusedAt == 0 {
			t.Fatalf("%s: nothing was refused: %v", shape, q.requests)
		}
		if after := len(q.requests) - refusedAt; after >= 2*forgeOpenChangesParallel {
			t.Errorf("%s: %d requests were sent after a refusal: %v", shape, after, q.requests)
		}
	}
}

func TestQueueFileLists(t *testing.T) {
	list := func(more bool, nodes ...any) map[string]any {
		return map[string]any{"pageInfo": map[string]any{"hasNextPage": more}, "nodes": nodes}
	}
	f := func(path, kind string) any { return map[string]any{"path": path, "changeType": kind} }
	for _, tc := range []struct {
		name string
		node map[string]any
		want []ChangedFile
	}{
		{"every kind it can carry", map[string]any{"changedFiles": 4, "files": list(false, f("a", "ADDED"), f("b", "MODIFIED"), f("c", "DELETED"), f("d", "CHANGED"))},
			[]ChangedFile{{Filename: "a", Status: "added", PatchAbsent: true}, {Filename: "b", Status: "modified", PatchAbsent: true},
				{Filename: "c", Status: "removed", PatchAbsent: true}, {Filename: "d", Status: "changed", PatchAbsent: true}}},
		{"a rename", map[string]any{"changedFiles": 2, "files": list(false, f("a", "ADDED"), f("b", "RENAMED"))}, nil},
		{"a copy", map[string]any{"changedFiles": 1, "files": list(false, f("b", "COPIED"))}, nil},
		{"an unknown kind", map[string]any{"changedFiles": 1, "files": list(false, f("b", "MOVED"))}, nil},
		{"more pages", map[string]any{"changedFiles": 1, "files": list(true, f("b", "ADDED"))}, nil},
		{"fewer than counted", map[string]any{"changedFiles": 2, "files": list(false, f("b", "ADDED"))}, nil},
		{"one twice", map[string]any{"changedFiles": 2, "files": list(false, f("b", "ADDED"), f("b", "ADDED"))}, nil},
		{"a null entry", map[string]any{"changedFiles": 1, "files": list(false, nil)}, nil},
		{"none", map[string]any{"changedFiles": 0, "files": list(false)}, nil},
		{"no list", map[string]any{"changedFiles": 1, "files": nil}, nil},
		{"no count", map[string]any{"changedFiles": nil, "files": list(false, f("b", "ADDED"))}, nil},
	} {
		q := newMovingQueue(1)
		q.files = func(int) map[string]any { return tc.node }
		got, _ := q.read(t)
		if c := got.Changes[0]; !reflect.DeepEqual(c.Files, tc.want) || c.FilesComplete != (tc.want != nil) {
			t.Errorf("%s: files %+v complete=%v, want %+v", tc.name, c.Files, c.FilesComplete, tc.want)
		}
	}
}

// An error about one change's file list costs that list, not the queue; a rate limit is never that.
func TestQueueFileListError(t *testing.T) {
	path := []any{"repository", "pullRequests", "nodes", 0, "files"}
	q := newMovingQueue(2)
	q.files = func(n int) map[string]any {
		if n == 20 {
			return map[string]any{"files": nil}
		}
		return nil
	}
	q.errors = []any{map[string]any{"message": "timed out", "path": path}}
	got, nums := q.read(t)
	if len(nums) != 2 || got.Changes[0].FilesComplete || !got.Changes[1].FilesComplete {
		t.Fatalf("got %+v", got.Changes)
	}
	for _, e := range []map[string]any{
		{"message": "timed out", "path": []any{"repository", "pullRequests"}},
		{"message": "API rate limit exceeded", "type": "RATE_LIMITED", "path": path},
	} {
		q.errors = []any{e}
		if _, err := q.forge(t).ReviewQueueSnapshot(pagedRepo); err == nil {
			t.Errorf("%v read as success", e)
		}
	}
}

func TestQueueBranch(t *testing.T) {
	sha := func(c string) string { return strings.Repeat(c, 40) }
	commits := func(nodes ...any) any {
		return map[string]any{"target": map[string]any{"history": map[string]any{"nodes": nodes}}}
	}
	bare := map[string]any{"oid": sha("a"), "statusCheckRollup": nil}
	checked := map[string]any{"oid": sha("b"), "statusCheckRollup": map[string]any{"state": "FAILURE"}}
	for _, tc := range []struct {
		name   string
		branch any
		want   []BranchCommit
	}{
		{"two commits", commits(bare, checked), []BranchCommit{{SHA: sha("a"), NoChecks: true}, {SHA: sha("b")}}},
		{"no branch", nil, nil},
		{"no commit behind it", map[string]any{"target": nil}, nil},
		{"a commit without its id", commits(checked, map[string]any{"statusCheckRollup": nil}), nil},
		{"a null commit", commits(checked, nil), nil},
		{"more than asked", commits(bare, checked, bare, checked, bare, checked), nil},
	} {
		q := newMovingQueue(1)
		q.branch = tc.branch
		if got, _ := q.read(t); !reflect.DeepEqual(got.Branch, tc.want) {
			t.Errorf("%s: %+v, want %+v", tc.name, got.Branch, tc.want)
		}
	}
	// An error at one commit's checks leaves the null that a commit without a check has.
	for _, below := range [][]any{nil, {"target", "history", "nodes", 0, "statusCheckRollup"}} {
		q := newMovingQueue(1)
		q.branch = commits(bare, checked)
		q.errors = []any{map[string]any{"message": "not accessible", "type": "FORBIDDEN", "path": append([]any{"repository", "branch"}, below...)}}
		if got, nums := q.read(t); got.Branch != nil || len(nums) != 1 {
			t.Errorf("an error at %v must leave the queue without its branch: %+v", below, got)
		}
	}
}
