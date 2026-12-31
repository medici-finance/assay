package deskkit

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// chosenChanges is a fake GraphQL forge for the chosen-change document. It answers every slot in
// use with node(number); fault, when set, answers request i (1-based) with a status instead.
type chosenChanges struct {
	node   func(n int) any
	errors func() []any
	fault  func(i, asked int) int
	asked  [][]int
}

func (f *chosenChanges) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.Query != ghQueuedChangesQuery {
		http.Error(w, `{"message":"not served"}`, http.StatusNotFound)
		return
	}
	var nums []int
	repo := map[string]any{}
	for i := range forgeOpenChangesPage {
		if use, _ := req.Variables[fmt.Sprintf("use%d", i)].(bool); use {
			n := int(req.Variables[fmt.Sprintf("n%d", i)].(float64))
			nums = append(nums, n)
			repo[fmt.Sprintf("a%d", i)] = f.node(n)
		}
	}
	f.asked = append(f.asked, nums)
	if f.fault != nil {
		if code := f.fault(len(f.asked), len(nums)); code != 0 {
			w.WriteHeader(code)
			return
		}
	}
	out := map[string]any{"data": map[string]any{"repository": repo}}
	if f.errors != nil {
		out["errors"] = f.errors()
	}
	_ = json.NewEncoder(w).Encode(out)
}

func chosenNode(n int) any {
	head := fmt.Sprintf("%040x", n)
	return map[string]any{"number": n, "state": "OPEN", "headRefOid": head, "mergeStateStatus": "CLEAN",
		"reviews": map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": []any{}},
		"commits": map[string]any{"nodes": []any{map[string]any{"commit": map[string]any{"oid": head,
			"statusCheckRollup": map[string]any{"contexts": map[string]any{"nodes": []any{}}}}}}}}
}

func chosenRows(n int) []OpenChange {
	rows := make([]OpenChange, n)
	for i := range rows {
		rows[i] = OpenChange{Number: i + 1}
	}
	return rows
}

func chosenForge(t *testing.T, f *chosenChanges) Forge {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return ReadOnly(&GitHubForge{Token: "stub", BaseURL: srv.URL, Client: srv.Client()})
}

// regression: #6041
func TestOpenChangeRowsReadsTheWholeListLight(t *testing.T) {
	fake := &pagedOpenChanges{n: 301}
	oc, err := OpenChangeRows(ReadOnly(pagedForge(t, fake)), pagedRepo)
	if err != nil {
		t.Fatal(err)
	}
	if len(oc.Changes) != 301 || oc.TruncatedAtCap || oc.Changes[300].Number != 1 {
		t.Fatalf("%d rows, truncated=%v: the oldest change must be in the list", len(oc.Changes), oc.TruncatedAtCap)
	}
	if want := []string{"100/0", "100/100", "100/200", "100/300"}; !reflect.DeepEqual(fake.requests, want) {
		t.Errorf("requests %v, want %v", fake.requests, want)
	}
	for _, heavy := range []string{"statusCheckRollup", "mergeStateStatus", "reviews", "labels", "body"} {
		if strings.Contains(ghOpenChangeRowsQuery, heavy) {
			t.Errorf("the light list asks for %s, which the forge works out per change", heavy)
		}
	}
	if !strings.Contains(ghOpenChangeRowsQuery, " updatedAt ") {
		t.Error("the light list must say when a change was last updated")
	}
}

// regression: #6041
func TestQueuedChangesReadsOnlyTheChosen(t *testing.T) {
	fake := &chosenChanges{node: chosenNode}
	got, err := QueuedChanges(chosenForge(t, fake), pagedRepo, chosenRows(60))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Read) != 60 || len(got.Unread) != 0 || !got.Read[60].ReviewsComplete || !got.Read[60].MonitorChecksComplete || got.Read[60].MergeStateStatus != "CLEAN" {
		t.Fatalf("%d changes, last %+v", len(got.Read), got.Read[60])
	}
	if len(fake.asked) != 3 || len(fake.asked[0]) != 25 || len(fake.asked[2]) != 10 {
		t.Errorf("pages %v", fake.asked)
	}
	if !strings.Contains(ghReviewQueueQuery, "nodes{"+ghReviewQueueNodeSel+"}") ||
		!strings.Contains(ghQueuedChangesQuery, "on PullRequest{"+ghReviewQueueNodeSel+"}") {
		t.Error("the snapshot and the chosen read must ask the same of a change")
	}
	if none, err := QueuedChanges(chosenForge(t, fake), pagedRepo, nil); err != nil || len(none.Read) != 0 || len(fake.asked) != 3 {
		t.Errorf("nothing chosen must cost nothing: %v %v, %d requests", none, err, len(fake.asked))
	}
}

func TestQueuedChangesHalvesAnUnfinishedPage(t *testing.T) {
	fake := &chosenChanges{node: chosenNode, fault: func(i, _ int) int {
		if i == 1 {
			return http.StatusGatewayTimeout
		}
		return 0
	}}
	got, err := QueuedChanges(chosenForge(t, fake), pagedRepo, chosenRows(25))
	if err != nil || len(got.Read) != 25 {
		t.Fatalf("%d changes, %v", len(got.Read), err)
	}
	var sizes []int
	for _, a := range fake.asked {
		sizes = append(sizes, len(a))
	}
	if !reflect.DeepEqual(sizes, []int{25, 12, 12, 1}) {
		t.Errorf("page sizes %v", sizes)
	}

	fake = &chosenChanges{node: chosenNode, fault: func(int, int) int { return http.StatusGatewayTimeout }}
	if got, err := QueuedChanges(chosenForge(t, fake), pagedRepo, chosenRows(25)); ExitCodeOf(err) != ExitUnverifiable || got.Read != nil || len(fake.asked) != 3 {
		t.Errorf("a forge that stays down: %v %v after %d requests, want could-not-check after 3", got, err, len(fake.asked))
	}
}

func TestQueuedChangesLeavesOutWhatItCouldNotSee(t *testing.T) {
	fake := &chosenChanges{node: func(n int) any {
		switch n {
		case 1: // closed since the list was read
			c := chosenNode(n).(map[string]any)
			c["state"] = "CLOSED"
			return c
		case 2: // gone
			return nil
		}
		return chosenNode(n)
	}, errors: func() []any { // the checks of #3 could not be read
		return []any{map[string]any{"message": "boom", "path": []any{"repository", "a2", "commits", 0}}}
	}}
	got, err := QueuedChanges(chosenForge(t, fake), pagedRepo, chosenRows(4))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Read[4]; len(got.Read) != 1 || !ok || !reflect.DeepEqual(got.Unread, []int{3}) {
		t.Errorf("got %v, want #4 read, #3 could-not-check and neither #1 nor #2", got)
	}

	for name, e := range map[string]map[string]any{
		"about all":  {"message": "Something went wrong"},
		"rate limit": {"type": "RATE_LIMITED", "message": "API rate limit exceeded", "path": []any{"repository", "a0"}},
	} {
		fake := &chosenChanges{node: chosenNode, errors: func() []any { return []any{e} }}
		if got, err := QueuedChanges(chosenForge(t, fake), pagedRepo, chosenRows(4)); ExitCodeOf(err) != ExitUnverifiable || got.Read != nil {
			t.Errorf("%s: %v %v, want could-not-check for the whole read", name, got, err)
		}
	}
	other := &chosenChanges{node: func(n int) any { return chosenNode(n + 1) }}
	if got, err := QueuedChanges(chosenForge(t, other), pagedRepo, chosenRows(1)); err == nil {
		t.Errorf("an answer for another number was taken: %v", got)
	}
}

// opaqueForge is a wrapper that this package does not know.
type opaqueForge struct{ Forge }

func TestUnknownWrapperKeepsItsOwnReads(t *testing.T) {
	fake := &pagedOpenChanges{n: 3}
	f := opaqueForge{pagedForge(t, fake)}
	if CanWatchOpenChanges(f) {
		t.Fatal("an unknown wrapper was looked through")
	}
	if oc, err := OpenChangeRows(f, pagedRepo); err != nil || len(oc.Changes) != 3 || fake.requests[0] != "25/0" {
		t.Errorf("rows through an unknown wrapper: %v %v %v", oc, err, fake.requests)
	}
	if _, err := QueuedChanges(f, pagedRepo, chosenRows(1)); err == nil {
		t.Error("a chosen read went past an unknown wrapper")
	}
}

// movingMRs serves n open merge requests by page number. moved, when set, is called before each
// page and may change the list.
func movingMRs(t *testing.T, iids *[]int, moved func(request int)) (*GitLabForge, *int) {
	t.Helper()
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/merge_requests") {
			http.NotFound(w, r)
			return
		}
		requests++
		if moved != nil {
			moved(requests)
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
		lo, hi := min((page-1)*per, len(*iids)), min(page*per, len(*iids))
		next := ""
		if hi < len(*iids) {
			next = strconv.Itoa(page + 1)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Next-Page", next)
		w.Header().Set("X-Total", strconv.Itoa(len(*iids)))
		out := []any{}
		for _, n := range (*iids)[lo:hi] {
			out = append(out, map[string]any{"iid": n, "title": "t", "state": "opened", "sha": fmt.Sprintf("%040x", n), "target_branch": "main"})
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	return &GitLabForge{Token: "t", BaseURL: srv.URL}, &requests
}

func downFrom(n int) []int {
	out := make([]int, 0, n)
	for ; n > 0; n-- {
		out = append(out, n)
	}
	return out
}

// regression: #6041
func TestGitLabOpenChangesReadToTheEnd(t *testing.T) {
	for _, n := range []int{100, 101, 217, OpenChangesCeiling, OpenChangesCeiling + 1} {
		iids := downFrom(n)
		f, _ := movingMRs(t, &iids, nil)
		oc, err := OpenChangeRows(f, pagedRepo)
		if err != nil {
			t.Fatalf("n=%d: %v", n, err)
		}
		if len(oc.Changes) != min(n, OpenChangesCeiling) || oc.TruncatedAtCap != (n > OpenChangesCeiling) || oc.Cap != OpenChangesCeiling {
			t.Errorf("n=%d: %d changes, truncated=%v, cap %d", n, len(oc.Changes), oc.TruncatedAtCap, oc.Cap)
		}
		if n <= OpenChangesCeiling && oc.Changes[n-1].Number != 1 {
			t.Errorf("n=%d: the oldest merge request is missing", n)
		}
	}
}

func TestGitLabOpenChangesNoticeAMovingList(t *testing.T) {
	iids := downFrom(250)
	f, _ := movingMRs(t, &iids, func(request int) {
		if request == 2 {
			iids = iids[1:] // the newest closes: #150 moves up onto the page already read
		}
	})
	oc, err := OpenChangeRows(f, pagedRepo)
	if err != nil || len(oc.Changes) != 249 {
		t.Fatalf("%v, %v: want all 249 from a second walk", oc, err)
	}
	have := map[int]bool{}
	for _, c := range oc.Changes {
		have[c.Number] = true
	}
	if !have[150] {
		t.Error("#150 slipped between two pages unseen")
	}

	iids = downFrom(250)
	f, _ = movingMRs(t, &iids, func(request int) {
		if request == 2 {
			iids = append([]int{251}, iids...) // one opens: #151 is on both pages
		}
	})
	if oc, err = OpenChangeRows(f, pagedRepo); err != nil || len(oc.Changes) != 250 {
		t.Fatalf("one opened during the walk: %d changes, %v; want 250, each once", len(oc.Changes), err)
	}

	iids = downFrom(400)
	f, requests := movingMRs(t, &iids, func(int) { iids = iids[1:] })
	if _, err = OpenChangeRows(f, pagedRepo); ExitCodeOf(err) != ExitUnverifiable || *requests != 4 {
		t.Errorf("a list that never rests: %v after %d requests, want could-not-check after two walks", err, *requests)
	}
}

func TestGitLabQueuedChangesReadsChosenPipelines(t *testing.T) {
	var shas []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sha := r.URL.Query().Get("sha")
		shas = append(shas, sha)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]any{map[string]any{"id": 5, "sha": sha, "status": "success"}})
	}))
	t.Cleanup(srv.Close)
	got, err := QueuedChanges(&GitLabForge{Token: "t", BaseURL: srv.URL}, pagedRepo, []OpenChange{{Number: 7, HeadSHA: strings.Repeat("a", 40)}})
	if err != nil || len(shas) != 1 || !got.Read[7].MonitorChecksComplete || got.Read[7].ReviewsComplete {
		t.Fatalf("%+v %v, pipelines read for %v", got, err, shas)
	}
}

// A repository name or a number that cannot be real is refused before a request leaves.
func TestQueuedChangesRefusesWhatItCannotName(t *testing.T) {
	one := []OpenChange{{Number: 7}}
	for _, tc := range []struct {
		name string
		repo ForgeRepo
		rows []OpenChange
	}{
		{"no owner", ForgeRepo{Name: "widget"}, one},
		{"no name", ForgeRepo{Owner: "acme"}, one},
		{"a path in the name", ForgeRepo{Owner: "acme", Name: "widget/x"}, one},
		{"a space in the owner", ForgeRepo{Owner: "ac me", Name: "widget"}, one},
		{"number 0", pagedRepo, []OpenChange{{Number: 7}, {Number: 0}}},
		{"a negative number", pagedRepo, []OpenChange{{Number: -1}}},
		{"a number past the forge's own range", pagedRepo, []OpenChange{{Number: 1 << 31}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &chosenChanges{node: chosenNode}
			got, err := QueuedChanges(chosenForge(t, fake), tc.repo, tc.rows)
			if ExitCodeOf(err) != ExitRefused || len(got.Read) != 0 {
				t.Errorf("got %d changes and %v, want a refusal", len(got.Read), err)
			}
			if len(fake.asked) != 0 {
				t.Errorf("the forge was asked for %v", fake.asked)
			}
		})
	}
	fake := &chosenChanges{node: chosenNode}
	if got, err := QueuedChanges(chosenForge(t, fake), pagedRepo, []OpenChange{{Number: 1<<31 - 1}}); err != nil || len(got.Read) != 1 {
		t.Errorf("the largest number a forge can use must be read: %d changes, %v", len(got.Read), err)
	}
}
