package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func who(login string, id int) obj {
	return obj{"__typename": "User", "login": login, "databaseId": id}
}

func bot(login string, id int) obj {
	return obj{"__typename": "Bot", "login": login, "databaseId": id}
}

func at(n int) string { return fmt.Sprintf("2026-09-%02dT%02d:00:00Z", 1+n/24%28, n%24) }

func remarks(n int, by any) []any {
	out := []any{}
	for i := range n {
		out = append(out, obj{"__typename": "IssueComment", "id": fmt.Sprintf("node%d", i), "databaseId": 4_000_000_000 + i, "body": fmt.Sprintf("remark %d\r\n\"quoted\" ünï", i),
			"isMinimized": i%7 == 3, "createdAt": at(i), "updatedAt": at(i + 1), "lastEditedAt": nil, "url": fmt.Sprintf("https://example.test/c/%d", i), "author": by})
	}
	return out
}

func hubIssue(n int, more obj) obj {
	x := obj{"__typename": "Issue", "repository": obj{"nameWithOwner": ciRepo}, "number": n, "title": fmt.Sprintf("issue %d", n), "state": "OPEN", "body": "text", "url": fmt.Sprintf("https://example.test/i/%d", n),
		"createdAt": at(1), "updatedAt": at(2), "closedAt": nil, "lastEditedAt": nil, "author": who("person", 7), "labels": []any{obj{"name": "bug"}}, "comments": remarks(2, bot("some-app", 8)),
		"timelineItems": []any{}, "closedByPullRequestsReferences": []any{}}
	maps.Copy(x, more)
	return x
}

func closing(kind string, by any, reason any) obj {
	return obj{"__typename": kind, "createdAt": at(4), "actor": by, "stateReason": reason, "closer": nil}
}

func hubReview(id int, by any, commit any) obj {
	return obj{"__typename": "PullRequestReview", "url": fmt.Sprintf("https://example.test/p#pullrequestreview-%d", id), "state": "APPROVED", "body": "",
		"submittedAt": at(3), "lastEditedAt": at(5), "commit": commit, "author": by}
}

func hubChange(n int, more obj) obj {
	own := obj{"nameWithOwner": ciRepo}
	x := obj{"__typename": "PullRequest", "repository": own, "number": n, "title": fmt.Sprintf("change %d", n), "state": "MERGED", "isDraft": false, "merged": true, "mergedAt": at(3), "closedAt": at(3),
		"mergeCommit": obj{"oid": fmt.Sprintf("merge%d", n)}, "body": "text", "url": fmt.Sprintf("https://example.test/p/%d", n), "changedFiles": 3, "headRefOid": "head", "headRefName": "topic", "baseRefName": "main",
		"headRepository": own, "baseRepository": own, "isCrossRepository": false, "createdAt": at(1), "updatedAt": at(2), "lastEditedAt": at(2), "author": bot("some-app", 8), "labels": []any{},
		"comments": remarks(1, who("person", 7)), "reviews": []any{hubReview(3_100_000_000+n, who("person", 7), obj{"oid": "head"})},
		"reviewThreads": []any{obj{"comments": remarks(2, who("person", 7))}}}
	maps.Copy(x, more)
	return x
}

// Each of these is a case in which the shared query and the single read could differ.
func oddItems(h *fakeHub) {
	threads := []any{}
	for range 21 {
		threads = append(threads, obj{"comments": remarks(1, who("person", 7))})
	}
	many := []any{}
	for i := range 120 {
		many = append(many, hubReview(i+1, who("person", 7), obj{"oid": "head"}))
	}
	labels := []any{}
	for i := range 101 {
		labels = append(labels, obj{"name": fmt.Sprintf("label-%d", i)})
	}
	own := obj{"nameWithOwner": ciRepo}
	noID := obj{"__typename": "User", "login": "person", "databaseId": nil, "restId": 7} // only the single read has it
	for i, more := range []obj{
		{"author": noID}, {"state": "CLOSED", "timelineItems": []any{closing("ClosedEvent", noID, "COMPLETED")}},
		{}, {"body": "", "labels": []any{}, "comments": []any{}}, {"author": nil}, {"author": bot("some-app", 8), "lastEditedAt": at(9)},
		{"author": obj{"__typename": "Mannequin", "login": "moved", "databaseId": 9}}, {"labels": labels}, {"comments": remarks(230, nil)},
		{"state": "CLOSED", "timelineItems": []any{closing("ClosedEvent", who("first", 1), "COMPLETED"), closing("ReopenedEvent", who("second", 2), nil), closing("ClosedEvent", bot("third", 3), "NOT_PLANNED")}},
		{"state": "CLOSED", "timelineItems": []any{closing("ClosedEvent", nil, "COMPLETED")}},
		{"timelineItems": []any{closing("ClosedEvent", who("first", 1), "COMPLETED"), closing("ReopenedEvent", who("second", 2), nil)}},
		{"closedByPullRequestsReferences": []any{obj{"__typename": "PullRequest", "number": 5, "state": "MERGED", "merged": true, "repository": own, "author": who("person", 7)}}},
	} {
		h.issues[101+i] = hubIssue(101+i, more)
	}
	for i, more := range []obj{
		{}, {"state": "OPEN", "merged": false, "mergedAt": nil, "mergeCommit": nil, "isDraft": true}, {"state": "CLOSED", "merged": false, "mergedAt": nil, "mergeCommit": nil},
		{"mergeCommit": nil}, {"headRepository": nil}, {"headRepository": obj{"nameWithOwner": "someone/alpha"}}, {"author": nil}, {"reviews": many}, {"reviews": []any{}, "comments": []any{}, "reviewThreads": []any{}},
		{"reviews": []any{hubReview(1, nil, obj{"oid": "head"})}}, {"reviewThreads": threads}, {"reviewThreads": []any{obj{"comments": remarks(31, who("person", 7))}}}, {"comments": remarks(101, bot("some-app", 8))},
		{"author": noID}, {"reviews": []any{hubReview(2, noID, obj{"oid": "head"})}},
	} {
		h.changes[201+i] = hubChange(201+i, more)
	}
}

// itemRoutes are the kinds a batch serves, each with its address flag.
func itemRoutes() map[string][2]string {
	out := map[string][2]string{}
	for r := range sharedKinds {
		flag := map[deskkit.TargetKind]string{deskkit.TargetIssue: "--issue", deskkit.TargetChange: "--change"}[r.target]
		out[r.kind+flag] = [2]string{r.kind, flag}
	}
	return out
}

func readCI(t *testing.T, kind, flag string, nums ...int) (items map[int]string, partial map[int]string) {
	t.Helper()
	args := []string{kind, "--ci-workflow-token"}
	for _, n := range nums {
		args = append(args, flag, fmt.Sprintf("%s#%d", ciRepo, n))
	}
	stdout, stderr, _ := runCI(t, args...)
	var env struct {
		Items   []json.RawMessage
		Partial []PartialItem
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("%s: %v %s", kind, err, stderr)
	}
	items, partial = map[int]string{}, map[int]string{}
	for _, raw := range env.Items {
		var it ItemResult
		_ = json.Unmarshal(raw, &it)
		items[it.Number] = string(compact(t, raw))
	}
	for _, p := range env.Partial {
		partial[p.Number] = p.Reason
	}
	return items, partial
}

func TestBatchAnswersLikeSingleReads(t *testing.T) {
	h := newFakeHub(t)
	oddItems(h)
	ciSetup(t, &recSrv{Server: h.Server})
	for name, r := range itemRoutes() {
		t.Run(name, func(t *testing.T) {
			nums := []int{999} // there is no such item
			if r[1] == "--issue" {
				nums = append(nums, 201) // a change, asked for as an issue
				nums = append(nums, slices.Sorted(maps.Keys(h.issues))...)
			} else {
				nums = append(nums, slices.Sorted(maps.Keys(h.changes))...)
			}
			single := map[int]string{}
			for _, n := range nums {
				items, partial := readCI(t, r[0], r[1], n)
				if len(items)+len(partial) != 1 {
					t.Fatalf("#%d: %v %v", n, items, partial)
				}
				maps.Copy(single, items)
			}
			h.reset()
			batch, partial := readCI(t, r[0], r[1], nums...)
			rest, graph := h.sent()
			if len(batch)+len(partial) != len(nums) {
				t.Errorf("%d items were asked for, %d answered", len(nums), len(batch)+len(partial))
			}
			for _, n := range nums {
				if batch[n] != single[n] {
					t.Errorf("#%d\n batch  %.400s %s\n single %.400s", n, batch[n], partial[n], single[n])
				}
			}
			if graph == 0 || rest+graph >= len(nums) {
				t.Errorf("%d and %d requests for %d items is no batch", rest, graph, len(nums))
			}
		})
	}
}

// refuse answers as the forge does: the word is in JSON, and says that it is.
func refuse(w http.ResponseWriter, status int, why string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(obj{"message": why})
}

// What an answer lacks is a gap in the answer about that item, and never an empty answer.
func TestBatchNamesWhatItDidNotGet(t *testing.T) {
	row := func(answer obj, slot string) obj { return answer["data"].(obj)["repository"].(obj)[slot].(obj) }
	fault := func(e obj) func(obj) { return func(a obj) { a["errors"] = []any{e} } }
	for name, tc := range map[string]struct {
		after  func(obj)
		before func(http.ResponseWriter, string, obj) bool
		lost   []int
		why    string
		rest   int
	}{
		"one item is null":            {after: func(a obj) { a["data"].(obj)["repository"].(obj)["a1"] = nil }, lost: []int{302}},
		"one item is absent":          {after: func(a obj) { delete(a["data"].(obj)["repository"].(obj), "a1") }, lost: []int{302}},
		"one item is another":         {after: func(a obj) { row(a, "a1")["number"] = 303 }, lost: []int{302}},
		"one item is elsewhere":       {after: func(a obj) { row(a, "a1")["repository"] = obj{"nameWithOwner": "example-org/other"} }, lost: []int{302}},
		"the place is not said":       {after: func(a obj) { delete(a["data"].(obj)["repository"].(obj), "nameWithOwner") }, lost: []int{301, 302, 303}},
		"a list is absent":            {after: func(a obj) { delete(row(a, "a1"), "reviews") }, lost: []int{302}},
		"a list is null":              {after: func(a obj) { row(a, "a1")["reviews"] = nil }, lost: []int{302}},
		"a list has no entries field": {after: func(a obj) { row(a, "a1")["reviews"].(obj)["nodes"] = nil }, lost: []int{302}},
		"an entry is null":            {after: func(a obj) { row(a, "a1")["reviews"].(obj)["nodes"] = []any{nil} }, lost: []int{302}},
		"a list does not say its end": {after: func(a obj) { row(a, "a1")["reviews"].(obj)["pageInfo"] = nil }, lost: []int{302}},
		"an error about one item":     {after: fault(obj{"message": "internal", "path": []any{"repository", "a1", "reviews"}}), lost: []int{302}, why: "internal"},
		"an error about nothing":      {after: fault(obj{"message": "something went wrong"}), rest: 3},
		"an error about all":          {after: fault(obj{"message": "no", "path": []any{"repository"}}), lost: []int{301, 302, 303}},
		"the repository is null":      {after: func(a obj) { a["data"].(obj)["repository"] = nil }, lost: []int{301, 302, 303}},
		"the limit, in the answer":    {after: fault(obj{"type": "RATE_LIMITED", "message": "API rate limit exceeded"}), lost: []int{301, 302, 303}, why: "rate limit is used up"},
		"the limit, about one item":   {after: fault(obj{"type": "RATE_LIMITED", "message": "exceeded", "path": []any{"repository", "a1"}}), lost: []int{301, 302, 303}, why: "rate limit is used up"},
		"the limit, as a refusal": {before: func(w http.ResponseWriter, _ string, _ obj) bool {
			refuse(w, http.StatusForbidden, "API rate limit exceeded for installation")
			return true
		}, lost: []int{301, 302, 303}, why: "rate limit is used up"},
		"the second limit": {before: func(w http.ResponseWriter, _ string, _ obj) bool {
			refuse(w, http.StatusTooManyRequests, "slow down")
			return true
		}, lost: []int{301, 302, 303}, why: "rate limit is used up"},
		"not allowed": {before: func(w http.ResponseWriter, _ string, _ obj) bool {
			refuse(w, http.StatusForbidden, "Resource not accessible by integration")
			return true
		}, lost: []int{301, 302, 303}, why: "HTTP 403"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newFakeHub(t)
			for n := 301; n < 304; n++ {
				h.changes[n] = hubChange(n, nil)
			}
			h.after, h.before = tc.after, tc.before
			ciSetup(t, &recSrv{Server: h.Server})
			items, partial := readCI(t, "reviews", "--change", 301, 302, 303)
			if got := slices.Sorted(maps.Keys(partial)); !slices.Equal(got, tc.lost) || len(items) != 3-len(tc.lost) {
				t.Errorf("not read: %v, want %v; answered: %v", partial, tc.lost, items)
			}
			for n, why := range partial {
				if !strings.Contains(why, tc.why) {
					t.Errorf("#%d: %s", n, why)
				}
			}
			if rest, graph := h.sent(); rest != tc.rest || tc.rest == 0 && graph != 1 {
				t.Errorf("a read that failed was tried again: %d and %d requests", rest, graph)
			}
		})
	}
}

// The reads that stay single name the limit too.
func TestSingleReadNamesTheLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		refuse(w, http.StatusForbidden, "API rate limit exceeded for installation")
	}))
	defer srv.Close()
	ciSetup(t, &recSrv{Server: srv})
	if _, partial := readCI(t, "label-events", "--issue", 7, 8); len(partial) != 2 || !strings.Contains(partial[7], deskkit.ForgeLimitSpentText) {
		t.Errorf("%v", partial)
	}
}

// A group never mixes repositories, and names every item once.
func TestItemBatches(t *testing.T) {
	o := readOpts{target: deskkit.TargetIssue}
	for n := range 3 * deskkit.ItemBatchSize {
		o.items = append(o.items, issueTarget{Repo: []string{ciRepo, ciRepo, ciOtherRepo}[n%3], Number: n + 1})
	}
	for kind, want := range map[string]int{"issue": 3, "label-events": 150} {
		seen := map[int]bool{}
		all := itemBatches(kind, o)
		for _, b := range all {
			for _, i := range b {
				if o.items[i].Repo != o.items[b[0]].Repo || seen[i] || len(b) > deskkit.ItemBatchSize {
					t.Errorf("%s: a wrong group %v", kind, b)
				}
				seen[i] = true
			}
		}
		if len(all) != want || len(seen) != len(o.items) {
			t.Errorf("%s: %d groups with %d items", kind, len(all), len(seen))
		}
	}
}

// An item that is too much for the forge costs only itself, and the reads stay bounded.
func TestOneItemDoesNotTakeOthersDown(t *testing.T) {
	asked := func(vars obj) (nums []int) {
		for k, v := range vars {
			if n, _ := v.(float64); n > 0 && (k == "number" || strings.HasPrefix(k, "n")) {
				nums = append(nums, int(n))
			}
		}
		return nums
	}
	bad := func(which ...int) func(vars obj) bool {
		return func(vars obj) bool {
			return slices.ContainsFunc(asked(vars), func(n int) bool { return slices.Contains(which, n) })
		}
	}
	gateway := func(w http.ResponseWriter) { refuse(w, http.StatusBadGateway, "") }
	large := func(w http.ResponseWriter) {
		_, _ = io.WriteString(w, `{"data":"`)
		block := bytes.Repeat([]byte("x"), 1<<20)
		for range deskkit.MaxForgeBodyBytes>>20 + 1 {
			if _, err := w.Write(block); err != nil {
				return
			}
		}
	}
	for name, tc := range map[string]struct {
		fails func(vars obj) bool
		how   func(http.ResponseWriter)
		limit int // requests until the forge's limit is used up
		lost  int
		most  int
		why   string
	}{
		"the first":                  {fails: bad(1), how: gateway, lost: 1, most: 13},
		"one in between":             {fails: bad(27), how: gateway, lost: 1, most: 13},
		"the last":                   {fails: bad(50), how: gateway, lost: 1, most: 13},
		"one is too large":           {fails: bad(27), how: large, lost: 1, most: 13},
		"three":                      {fails: bad(1, 26, 50), how: gateway, lost: 3, most: 37},
		"half of them":               {fails: func(v obj) bool { return slices.ContainsFunc(asked(v), func(n int) bool { return n%2 == 0 }) }, how: gateway, lost: 50, most: 31},
		"twenty in a row":            {fails: func(v obj) bool { return slices.Min(asked(v)) <= 20 }, how: gateway, lost: 20, most: 99},
		"only together":              {fails: func(v obj) bool { return len(asked(v)) > 25 }, how: gateway, most: 3},
		"nobody answers":             {fails: func(obj) bool { return true }, how: gateway, lost: 50, most: 31},
		"the limit comes in between": {fails: bad(1), how: gateway, limit: 4, lost: 25, most: 5, why: deskkit.ForgeLimitSpentText},
	} {
		t.Run(name, func(t *testing.T) {
			h := newFakeHub(t)
			nums := []int{}
			for n := 1; n <= 50; n++ {
				h.changes[n], nums = hubChange(n, nil), append(nums, n)
			}
			h.before = func(w http.ResponseWriter, _ string, vars obj) bool {
				if _, graph := h.sent(); tc.limit > 0 && graph > tc.limit {
					refuse(w, http.StatusForbidden, "API rate limit exceeded")
				} else if tc.fails(vars) {
					tc.how(w)
				} else {
					return false
				}
				return true
			}
			ciSetup(t, &recSrv{Server: h.Server})
			items, partial := readCI(t, "change-trust", "--change", nums...)
			if _, graph := h.sent(); len(partial) != tc.lost || len(items)+len(partial) != 50 || graph > tc.most {
				t.Errorf("%d answered, %d not (want %d), %d requests (at most %d)", len(items), len(partial), tc.lost, graph, tc.most)
			}
			for n, why := range partial {
				if !strings.Contains(why, tc.why) {
					t.Errorf("#%d: %s", n, why)
				}
			}
		})
	}
}

// A whole board, as statusgen reads it in a job, for a repository with 60 open issues, 40 sign-off
// cards and 400 changes. The job's token allows 1,000 requests an hour.
func TestBoardFitsTheLimitOfAJob(t *testing.T) {
	h := newFakeHub(t)
	prs, names := []int{}, []string{}
	for n := 1; n <= 60; n++ {
		h.issues[n] = hubIssue(n, nil)
	}
	for n := 61; n <= 100; n++ {
		name := fmt.Sprintf("alpha/%d", n)
		names = append(names, name)
		h.issues[n] = hubIssue(n, obj{"title": "Sign off " + name, "state": "CLOSED", "labels": []any{obj{"name": "verify-gate"}}, "timelineItems": []any{closing("ClosedEvent", who("person", 7), "COMPLETED")}})
	}
	for n := 1001; n <= 1400; n++ {
		h.changes[n] = hubChange(n, nil)
		prs = append(prs, n)
	}
	ciSetup(t, &recSrv{Server: h.Server})
	load := func(alone bool) map[string]string {
		h.reset()
		got := forge.Load(context.Background(), forge.Need{Repo: ciRepo, PRs: prs, OpenAll: true, Cards: names,
			Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
				if !alone || repoKinds[args[0]] {
					stdout, _, _ := runCI(t, append(args, "--ci-workflow-token")...)
					return []byte(stdout), nil
				}
				var all ItemEnvelope
				for i := 1; i < len(args); i += 2 {
					stdout, _, _ := runCI(t, args[0], args[i], args[i+1], "--ci-workflow-token")
					var one ItemEnvelope
					_ = json.Unmarshal([]byte(stdout), &one)
					all.Schema, all.Kind = one.Schema, one.Kind
					all.Items, all.Partial = append(all.Items, one.Items...), append(all.Partial, one.Partial...)
				}
				return json.Marshal(all)
			}})
		raw, _ := json.Marshal(got.PRs)
		cards, _ := json.Marshal(got.Issues)
		if len(got.PRs) != 400 || len(got.Issues) != 100 {
			t.Fatalf("%d changes and %d issues were read: %v", len(got.PRs), len(got.Issues), got.Missing)
		}
		return map[string]string{"changes": string(raw), "issues": string(cards), "missing": fmt.Sprint(got.Missing)}
	}
	batch := load(false)
	rest, graph := h.sent()
	if !maps.Equal(batch, load(true)) {
		t.Error("the two boards differ")
	}
	restAlone, graphAlone := h.sent()
	t.Logf("one by one: %d + %d requests; shared: %d + %d", restAlone, graphAlone, rest, graph)
	if rest+graph > 200 {
		t.Errorf("%d requests", rest+graph)
	}
}
