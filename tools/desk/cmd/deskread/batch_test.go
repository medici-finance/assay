package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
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
	// A label that an issue has was put on, and its history says so.
	put := []any{}
	for _, l := range x["labels"].([]any) {
		name := l.(obj)["name"].(string)
		if !slices.ContainsFunc(x["timelineItems"].([]any), func(e any) bool {
			of, _ := e.(obj)["label"].(obj)
			return of != nil && of["name"] == name
		}) {
			put = append(put, labelled("LabeledEvent", name, name, at(2), who("person", 7), nil))
		}
	}
	x["timelineItems"] = append(put, x["timelineItems"].([]any)...)
	return x
}

// labelled is a label that was put on, or taken off, at a time, under the name that it had then.
func labelled(kind, then, now, changed string, by any, app any) obj {
	return obj{"__typename": kind, "createdAt": at(30), "actor": by, "then": then, "app": app, "label": obj{"name": now, "updatedAt": changed}}
}

var appByREST = obj{"login": "some-app[bot]", "id": 8, "type": "Bot"}

// hubCommit is signed by an app, whose account only the single read names.
func hubCommit(i int) obj {
	by := obj{"email": "8+some-app[bot]@example.test", "user": nil}
	return obj{"__typename": "PullRequestCommit", "commit": obj{"__typename": "Commit", "oid": fullSHA(i), "authoredDate": at(i), "signature": obj{"isValid": true, "state": "VALID"}, "author": by, "committer": by, "rest": appByREST}}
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
		"reviewThreads": []any{obj{"comments": remarks(2, who("person", 7))}}, "commits": []any{hubCommit(2 * n), hubCommit(2*n + 1)}}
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
		{"labels": []any{}, "timelineItems": []any{labelled("LabeledEvent", "bug", "bug", at(2), who("person", 7), nil), labelled("UnlabeledEvent", "bug", "bug", at(2), who("person", 7), "some-app")}},
		{"timelineItems": []any{labelled("LabeledEvent", "risk:high", "harmless", at(40), who("person", 7), nil)}},
		{"timelineItems": []any{labelled("LabeledEvent", "bug", "bug", at(2), nil, nil)}},
		{"lastEditedAt": at(9), "timelineItems": func() (all []any) {
			for range 101 {
				all = append(all, labelled("LabeledEvent", "bug", "bug", at(2), who("person", 7), nil))
			}
			return all
		}()},
	} {
		h.issues[101+i] = hubIssue(101+i, more)
	}
	for i, more := range []obj{
		{}, {"state": "OPEN", "merged": false, "mergedAt": nil, "mergeCommit": nil, "isDraft": true}, {"state": "CLOSED", "merged": false, "mergedAt": nil, "mergeCommit": nil},
		{"mergeCommit": nil}, {"headRepository": nil}, {"headRepository": obj{"nameWithOwner": "someone/alpha"}}, {"author": nil}, {"reviews": many}, {"reviews": []any{}, "comments": []any{}, "reviewThreads": []any{}},
		{"reviews": []any{hubReview(1, nil, obj{"oid": "head"})}}, {"reviewThreads": threads}, {"reviewThreads": []any{obj{"comments": remarks(31, who("person", 7))}}}, {"comments": remarks(101, bot("some-app", 8))},
		{"author": noID}, {"reviews": []any{hubReview(2, noID, obj{"oid": "head"})}},
		{"commits": func() (all []any) {
			for i := range 101 {
				all = append(all, hubCommit(5000+i))
			}
			return all
		}()}, {"commits": []any{}},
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

// A record holds what each of its kinds answers alone, except the events of the trust kinds and
// how a label was taken off.
func TestRecordAnswersLikeItsKinds(t *testing.T) {
	h := newFakeHub(t)
	oddItems(h)
	ciSetup(t, &recSrv{Server: h.Server})
	for kind, all := range map[string]map[int]obj{"issue-record": h.issues, "change-record": h.changes} {
		flag, parts := "--issue", deskkit.ItemIssueRecord.Parts()
		if kind == "change-record" {
			flag, parts = "--change", deskkit.ItemChangeRecord.Parts()
		}
		nums := slices.Sorted(maps.Keys(all))
		untold := []int{} // a label that was changed since, somebody the forge no longer names, more than a page, and nothing at all
		if kind == "issue-record" {
			untold = append(nums[len(nums)-3:], 104, 108)
		}
		h.reset()
		got, partial := readCI(t, kind, flag, nums...)
		if rest, graph := h.sent(); len(partial) != 0 || graph >= len(nums) {
			t.Errorf("%s: not read %v; %d and %d requests", kind, partial, rest, graph)
		}
		for _, n := range nums {
			want := ItemResult{Repo: ciRepo, Number: n, Failed: map[string]string{}}
			for _, part := range parts {
				one, why := readCI(t, partKinds[part], flag, n)
				if why[n] != "" {
					want.Failed[partKinds[part]] = "why"
					continue
				}
				if err := json.Unmarshal([]byte(one[n]), &want); err != nil {
					t.Fatal(err)
				}
			}
			if want.Trust != nil {
				want.Trust.Events, want.Trust.Complete = []EventJSON{}, false
			}
			var is ItemResult
			_ = json.Unmarshal([]byte(got[n]), &is)
			if is.LabelEvents == nil && slices.Contains(untold, n) {
				want.LabelEvents = nil
			}
			if want.LabelEvents != nil {
				for i := range want.LabelEvents.Events {
					want.LabelEvents.Events[i].Via = ""
				}
			}
			for k := range is.Failed {
				is.Failed[k] = "why"
			}
			a, _ := json.Marshal(is)
			b, _ := json.Marshal(want)
			if !bytes.Equal(a, b) {
				t.Errorf("%s #%d\n record %.600s\n kinds  %.600s", kind, n, a, b)
			}
		}
	}
}

// What a record could not get of one kind is named for that item and that kind, and is no empty list.
func TestARecordNamesTheKindItDidNotGet(t *testing.T) {
	in := func(a obj, slot string) obj { return a["data"].(obj)["repository"].(obj)[slot].(obj) }
	fault := func(path ...any) func(obj) {
		return func(a obj) {
			a["errors"] = []any{obj{"message": "internal", "path": append([]any{"repository", "a1"}, path...)}}
		}
	}
	for name, tc := range map[string]struct {
		after  func(obj)
		want   map[string]string // the kinds that failed for #302, and a word of the reason
		all    bool
		untold bool // the history of the labels is left out, for the caller to ask
	}{
		"a list is null":            {after: func(a obj) { in(a, "a1")["comments"] = nil }, want: map[string]string{"comments": "has no comments"}},
		"a list does not end":       {after: func(a obj) { in(a, "a1")["comments"].(obj)["pageInfo"] = nil }, want: map[string]string{"comments": "not whole"}},
		"an entry is null":          {after: func(a obj) { in(a, "a1")["timelineItems"].(obj)["nodes"] = []any{nil} }, want: map[string]string{"issue-states": "missing"}},
		"an error about a list":     {after: fault("comments", "nodes", 0), want: map[string]string{"comments": "internal"}},
		"an error about the labels": {after: fault("marks", "nodes", 0, "label"), untold: true},
		"no label events at all":    {after: func(a obj) { in(a, "a1")["marks"].(obj)["nodes"] = []any{} }, untold: true},
		"an error about the item":   {after: fault("author"), all: true},
		"the item is null":          {after: func(a obj) { a["data"].(obj)["repository"].(obj)["a1"] = nil }, all: true},
		"the item is another":       {after: func(a obj) { in(a, "a1")["number"] = 303 }, all: true},
		"a text without its edits":  {after: func(a obj) { delete(in(a, "a1"), "lastEditedAt") }},
	} {
		t.Run(name, func(t *testing.T) {
			h := newFakeHub(t)
			for n := 301; n < 304; n++ {
				h.issues[n] = hubIssue(n, nil)
			}
			ciSetup(t, &recSrv{Server: h.Server})
			clean, _ := readCI(t, "issue-record", "--issue", 301, 302, 303)
			h.after = func(a obj) { // of the shared answer only
				if repo, _ := a["data"].(obj)["repository"].(obj); repo["a1"] != nil {
					tc.after(a)
				}
			}
			h.reset()
			got, partial := readCI(t, "issue-record", "--issue", 301, 302, 303)
			if got[301] != clean[301] || got[303] != clean[303] || (partial[302] != "") != tc.all {
				t.Errorf("not read: %v; %v", partial, got)
			}
			var is ItemResult
			_ = json.Unmarshal([]byte(got[302]), &is)
			if len(is.Failed) != len(tc.want) {
				t.Errorf("failed: %v, want %v", is.Failed, tc.want)
			}
			for k, why := range tc.want {
				if !strings.Contains(is.Failed[k], why) || k == "comments" && is.Comments != nil || k == "issue-states" && is.IssueStates != nil {
					t.Errorf("%s: %q in %s", k, is.Failed[k], got[302])
				}
			}
			if (is.LabelEvents == nil) != (tc.untold || tc.all) {
				t.Errorf("the labels: %s", got[302])
			}
			if len(tc.want) == 0 && !tc.all && !tc.untold && got[302] != clean[302] {
				t.Errorf("%s is not %s", got[302], clean[302])
			}
			if rest, _ := h.sent(); rest != 0 {
				t.Errorf("%d single requests", rest)
			}
		})
	}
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
		"the second limit, with status 200": {before: func(w http.ResponseWriter, _ string, _ obj) bool {
			refuse(w, http.StatusOK, "You have exceeded a secondary rate limit.")
			return true
		}, lost: []int{301, 302, 303}, why: "rate limit is used up"},
		"not allowed": {before: func(w http.ResponseWriter, _ string, _ obj) bool {
			refuse(w, http.StatusForbidden, "Resource not accessible by integration")
			return true
		}, rest: 3},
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

// A list of commits that is shorter than its own count is read again.
func TestABatchDoesNotLoseACommit(t *testing.T) {
	h := newFakeHub(t)
	h.changes[301], h.changes[302] = hubChange(301, nil), hubChange(302, nil)
	ciSetup(t, &recSrv{Server: h.Server})
	want, _ := readCI(t, "change-commits", "--change", 301, 302)
	h.after = func(a obj) {
		if c, _ := a["data"].(obj)["repository"].(obj)["a1"].(obj); c != nil {
			list := c["commits"].(obj)
			list["nodes"] = list["nodes"].([]any)[:1]
		}
	}
	if got, partial := readCI(t, "change-commits", "--change", 301, 302); len(want) != 2 || !maps.Equal(got, want) {
		t.Errorf("%v, not read %v, want %v", got, partial, want)
	}
}

// A forge that refuses everything is given up after a few items, whatever is asked.
func TestNobodyAnswers(t *testing.T) {
	var sent atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sent.Add(1)
		refuse(w, http.StatusForbidden, "Resource not accessible by integration")
	}))
	t.Cleanup(srv.Close)
	ciSetup(t, &recSrv{Server: srv})
	nums := []int{}
	for n := 1; n <= 40; n++ {
		nums = append(nums, n)
	}
	for kind, flag := range map[string]string{"issue-record": "--issue", "change-record": "--change", "issue": "--issue"} {
		sent.Store(0)
		if items, partial := readCI(t, kind, flag, nums...); len(items) != 0 || len(partial) != 40 || sent.Load() > 13 {
			t.Errorf("%s: %d answered, %d not, %d requests", kind, len(items), len(partial), sent.Load())
		}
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

// A limit at an item's own read stops what it covers. The allowance of REST is not that of queries, so
// the items of a query that is still to be sent are read. A word to wait is about everything.
func TestALimitStopsOnlyWhatItCovers(t *testing.T) {
	const (
		used = "API rate limit exceeded for installation ID 1."
		wait = "You have exceeded a secondary rate limit. Please wait a few minutes before you try again."
	)
	for name, tc := range map[string]struct {
		kind    string
		status  int
		message string
		read    int // of 40 items
		queries int
	}{
		"used up":           {"issue", 403, used, 38, 3},
		"used up, as a 429": {"issue", 429, used, 38, 3},
		"to wait":           {"issue", 403, wait, 19, 2},
		"429":               {"issue", 429, "slow down", 19, 2},
		"record, used up":   {"issue-record", 403, used, 40, 3},
		"record, to wait":   {"issue-record", 403, wait, 20, 2},
	} {
		t.Run(name, func(t *testing.T) {
			h := newFakeHub(t)
			nums := []int{}
			for n := 1; n <= 40; n++ {
				h.issues[n], nums = hubIssue(n, nil), append(nums, n)
			}
			for _, n := range []int{3, 25} { // the shared answer does not name who wrote it
				h.issues[n]["author"] = nil
			}
			h.before = func(w http.ResponseWriter, _ string, _ obj) bool {
				if _, graph := h.sent(); graph > 1 {
					return false
				}
				refuse(w, http.StatusBadGateway, "")
				return true
			}
			var single atomic.Int64
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/graphql" {
					h.serve(w, r)
					return
				}
				single.Add(1)
				refuse(w, tc.status, tc.message)
			}))
			defer srv.Close()
			ciSetup(t, &recSrv{Server: srv})
			items, partial := readCI(t, tc.kind, "--issue", nums...)
			if _, graph := h.sent(); len(items) != tc.read || len(partial) != 40-tc.read || graph != tc.queries || single.Load() != 1 {
				t.Errorf("%d read, %d not, %d queries, %d single reads; want %d read, %d queries and 1: %v",
					len(items), len(partial), graph, single.Load(), tc.read, tc.queries, partial)
			}
			for n, why := range partial {
				if !strings.Contains(why, deskkit.ForgeLimitSpentText) {
					t.Errorf("#%d: %s", n, why)
				}
			}
		})
	}
}

// The word to wait stops the items that are still to be read, whether they share a query or not.
// regression: class forge-limit-lost
func TestAWordToWaitStopsTheWholeRead(t *testing.T) {
	const wait = "You have exceeded a secondary rate limit. Please wait a few minutes before you try again."
	for _, kind := range []string{"issue", "issue-record", "label-events"} {
		var sent atomic.Int64
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sent.Add(1)
			refuse(w, http.StatusForbidden, wait)
		}))
		t.Cleanup(srv.Close)
		ciSetup(t, &recSrv{Server: srv})
		args := []string{kind, "--ci-workflow-token", "--max-parallel", "1", "--live"}
		for n := 1; n <= 250; n++ {
			args = append(args, "--issue", fmt.Sprintf("%s#%d", ciRepo, n))
		}
		stdout, stderr, code := runCI(t, args...)
		if code != deskkit.ExitUnverifiable || sent.Load() != 1 || strings.Count(stdout, deskkit.ForgeLimitSpentText) < 250 {
			t.Errorf("%s: exit %d, %d requests, %d reasons; want 1 request and 250: %.300s", kind, code, sent.Load(), strings.Count(stdout, deskkit.ForgeLimitSpentText), stderr)
		}
	}
}

// A group never mixes repositories, and names every item once.
func TestItemBatches(t *testing.T) {
	o := readOpts{target: deskkit.TargetIssue}
	for n := range 3 * deskkit.ItemBatchSize {
		o.items = append(o.items, issueTarget{Repo: []string{ciRepo, ciRepo, ciOtherRepo}[n%3], Number: n + 1})
	}
	for kind, want := range map[string]int{"issue": 3, "label-events": 3 * deskkit.ItemBatchSize} {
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

// A whole board, as statusgen reads it in a job, for a repository with 184 issues, 40 sign-off cards,
// 500 merged changes of which 220 matter, and 250 commits. The job's token allows 1,000 plain
// requests and 1,000 points of queries an hour.
func TestBoardFitsTheLimitOfAJob(t *testing.T) {
	h := newFakeHub(t)
	prs, asked, names, shas := []int{}, []int{}, []string{}, []string{}
	for n := 1; n <= 184; n++ {
		h.issues[n], asked = hubIssue(n, obj{"timelineItems": []any{labelled("LabeledEvent", "bug", "bug", at(2), who("person", 7), nil)}}), append(asked, n)
	}
	for n := 185; n <= 224; n++ {
		name := fmt.Sprintf("alpha/%d", n)
		names = append(names, name)
		h.issues[n] = hubIssue(n, obj{"title": "Sign off " + name, "state": "CLOSED", "labels": []any{obj{"name": "verify-gate"}}, "timelineItems": []any{closing("ClosedEvent", who("person", 7), "COMPLETED")}})
	}
	for n := 1001; n <= 1500; n++ {
		if h.changes[n] = hubChange(n, nil); n <= 1220 {
			prs = append(prs, n)
		}
	}
	for i := range 250 {
		shas = append(shas, fullSHA(i))
	}
	ciSetup(t, &recSrv{Server: h.Server})
	load := func(alone bool) map[string]string {
		h.reset()
		got := forge.Load(context.Background(), forge.Need{Repo: ciRepo, PRs: prs, Merged: true, Issues: asked, Labels: asked, Commits: shas, Cards: names, Weighs: func(string) bool { return false },
			Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
				if alone && strings.HasSuffix(args[0], "-record") {
					return nil, errors.New("refused")
				} else if !alone || repoKinds[args[0]] {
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
		if len(got.PRs) != 500 || len(got.Issues) != 224 || len(got.Commits) != 250 {
			t.Fatalf("%d changes and %d issues were read: %v", len(got.PRs), len(got.Issues), got.Missing)
		}
		commits, _ := json.Marshal(got.Commits)
		return map[string]string{"changes": string(raw), "issues": string(cards), "commits": string(commits), "missing": fmt.Sprint(got.Missing)}
	}
	batch := load(false)
	rest, graph := h.sent()
	if !maps.Equal(batch, load(true)) {
		t.Error("the two boards differ")
	}
	restAlone, graphAlone := h.sent()
	t.Logf("one by one: %d + %d requests; shared: %d + %d", restAlone, graphAlone, rest, graph)
	if rest > 5 || graph > 25 {
		t.Errorf("%d requests", rest+graph)
	}
}
