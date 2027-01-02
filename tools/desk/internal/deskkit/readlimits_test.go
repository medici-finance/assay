package deskkit

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

const (
	limitUsed = "API rate limit exceeded for installation ID 1."
	limitWait = "You have exceeded a secondary rate limit. Please wait a few minutes before you try again."
)

// An answer can have several errors. The word to wait goes before an allowance that is used up.
// regression: class forge-limit-lost
func TestEveryErrorOfAnAnswerCounts(t *testing.T) {
	used, wait, other := answerError{"RATE_LIMITED", limitUsed}, answerError{"", limitWait}, answerError{"NOT_FOUND", "no such thing"}
	for _, c := range []struct {
		errs      []answerError
		hit, wait bool
	}{
		{nil, false, false}, {[]answerError{other}, false, false},
		{[]answerError{used}, true, false}, {[]answerError{other, used}, true, false}, {[]answerError{used, other}, true, false},
		{[]answerError{used, wait}, true, true}, {[]answerError{wait, used}, true, true}, {[]answerError{other, used, wait, used}, true, true},
		{[]answerError{{"RATE_LIMITED", "no more for now"}, used}, true, true},
	} {
		var wire []any
		var errs []error
		for _, e := range c.errs {
			wire, errs = append(wire, map[string]any{"type": e.kind, "message": e.text}), append(errs, e)
		}
		raw, _ := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{}}, "errors": wire})
		// A reader of the answer looks at the first error, or keeps the messages of all.
		var got struct {
			Data   map[string]any
			Errors []struct{ Type, Message string }
		}
		if err := json.Unmarshal(limitFirst(raw), &got); err != nil || got.Data["repository"] == nil || len(got.Errors) != len(c.errs) {
			t.Fatalf("%v: %v, %+v", c.errs, err, got)
		}
		seen := map[string]error{"limitOf": limitOf(errs...)}
		var all []string
		for i, e := range got.Errors {
			if all = append(all, e.Message); i == 0 {
				seen["the first error"] = answerError{e.Type, e.Message}
			}
		}
		if seen["all messages"] = Unverifiable("comments GraphQL error: "+strings.Join(all, "; "), nil); len(c.errs) == 2 && c.errs[0].text == "no more for now" {
			delete(seen, "all messages") // beside an allowance, the type alone is lost among the messages
		}
		for from, err := range seen {
			if hit, wait := forgeLimit(err); hit != c.hit || wait != c.wait {
				t.Errorf("%s of %v: %v", from, c.errs, err)
			}
		}
	}
	for _, same := range []string{`{"data":{"a":1}}`, `{"data":null,"errors":[{"message":"no such thing","path":["a"]},{"message":"no such thing"}]}`,
		`{"errors":[{"type":"RATE_LIMITED","message":"` + limitUsed + `"}]}`, `{"errors":"none"}`, `{"errors":[null]}`, `"errors"`} {
		if got := string(limitFirst([]byte(same))); got != same {
			t.Errorf("%s became %s", same, got)
		}
	}
}

// Each reader keeps its own words for the errors of an answer, because callers tell failures by them, and a
// reader that uses what it got beside an error still does.
// regression: class forge-limit-lost
func TestReadersKeepTheirWordsForALimit(t *testing.T) {
	const other = "Something went wrong"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": nil}, "errors": []any{map[string]any{"message": other}, map[string]any{"message": limitWait}}})
	}))
	t.Cleanup(srv.Close)
	g, repo := &GitHubForge{Token: "fixture", BaseURL: srv.URL}, ForgeRepo{Owner: "o", Name: "r"}
	for name, read := range map[string]func() error{
		"open-changes GraphQL error: ":       func() error { _, err := g.ListOpenChanges(repo); return err },
		"comments GraphQL error: ":           func() error { _, err := g.ListCommentsTyped(repo, 7, TargetIssue); return err },
		"issue-state-events GraphQL error: ": func() error { _, err := g.IssueStateEvents(repo, 7); return err },
	} {
		var de *DeskError
		if err := read(); !errors.As(err, &de) || de.Msg != name+limitWait+"; "+other || !ForgeSaysWait(err) {
			t.Errorf("want %q and the two messages: %v", name, err)
		}
	}
}

// limitForge answers for records and change commits, and counts what is sent after the first refusal.
type limitForge struct {
	mu      sync.Mutex
	refuse  func(kind string, numbers []int) (status int, message string) // 0 for an answer
	sent    []string
	refused int // how many were sent up to the first refusal
}

func (l *limitForge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	reply := func(kind string, numbers []int, body any) {
		l.sent = append(l.sent, fmt.Sprint(kind, numbers))
		if status, message := l.refuse(kind, numbers); status != 0 {
			if l.refused == 0 && status != http.StatusBadGateway {
				l.refused = len(l.sent)
			}
			w.WriteHeader(status)
			body = map[string]any{"message": message}
		}
		_ = json.NewEncoder(w).Encode(body)
	}
	if r.URL.Path != "/graphql" {
		var n int
		if _, err := fmt.Sscanf(r.URL.Path, "/repos/o/r/issues/%d", &n); err == nil {
			reply("issue", []int{n}, map[string]any{"number": n, "state": "open", "body": "as edited", "user": map[string]any{"login": "ada", "id": 2001, "type": "User"}})
			return
		}
		reply("commits", nil, []any{})
		return
	}
	var in struct {
		Query     string
		Variables map[string]any
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	empty := map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": []any{}}
	node := func(n int) map[string]any {
		out := map[string]any{"number": n, "repository": map[string]any{"nameWithOwner": "o/r"}, "state": "OPEN", "body": "as written", "lastEditedAt": nil, "author": nil}
		for _, l := range []string{"labels", "closes", "comments", "timelineItems", "closedByPullRequestsReferences", "marks"} {
			out[l] = empty
		}
		sha := strings.Repeat("a", 36) + fmt.Sprintf("%04d", n)
		by := map[string]any{"email": fmt.Sprintf("%d@example.test", n), "user": nil}
		out["commits"] = map[string]any{"totalCount": 1, "pageInfo": map[string]any{"hasNextPage": false}, "nodes": []any{map[string]any{"commit": map[string]any{
			"oid": sha, "authoredDate": "2026-05-02T10:00:00Z", "signature": nil, "author": by, "committer": by}}}}
		return out
	}
	if !strings.Contains(in.Query, "fragment item") {
		n := int(in.Variables["number"].(float64))
		kind := "edit"
		if strings.Contains(in.Query, "comments(first: 100, after") {
			kind = "comments"
		} else if strings.Contains(in.Query, "CLOSED_EVENT") {
			kind = "states"
		}
		reply(kind, []int{n}, map[string]any{"data": map[string]any{"repository": map[string]any{"issue": node(n)}}})
		return
	}
	at := map[string]any{"nameWithOwner": "o/r"}
	var numbers []int
	for i := 0; in.Variables[fmt.Sprintf("use%d", i)] == true; i++ {
		n := int(in.Variables[fmt.Sprintf("n%d", i)].(float64))
		numbers, at[fmt.Sprintf("a%d", i)] = append(numbers, n), node(n)
	}
	reply("shared", numbers, map[string]any{"data": map[string]any{"repository": at}})
}

// A limit at any read of a batch stops every later read that it covers, and only those: queries and the
// other reads have an allowance each.
// regression: class forge-limit-lost
func TestALimitAtAnyReadOfABatchStopsTheOthers(t *testing.T) {
	wide := func(kind string, ns []int) bool { return kind == "shared" && len(ns) > 2 }
	for _, c := range []struct {
		name    string
		kind    ItemKind
		refuse  func(kind string, ns []int) int // 1 for the limit, 2 for no answer
		message string
		later   []string // what may still be sent, in the order of the numbers
	}{
		{"the edit time of a changed text, to wait", ItemIssueRecord, func(k string, _ []int) int { return map[string]int{"edit": 1}[k] }, limitWait, nil},
		{"the edit time of a changed text, used up", ItemIssueRecord, func(k string, _ []int) int { return map[string]int{"edit": 1}[k] }, limitUsed, []string{"issue", "issue", "issue"}},
		{"a text, to wait", ItemIssueRecord, func(k string, _ []int) int { return map[string]int{"issue": 1}[k] }, limitWait, nil},
		{"a text, used up", ItemIssueRecord, func(k string, _ []int) int { return map[string]int{"issue": 1}[k] }, limitUsed, nil},
		{"a record by itself, to wait", ItemIssueRecord, func(k string, ns []int) int {
			if k == "shared" {
				return 2
			}
			return map[string]int{"issue": 1}[k]
		}, limitWait, nil},
		{"a record by itself, its comments, to wait", ItemIssueRecord, func(k string, ns []int) int {
			if k == "shared" {
				return 2
			}
			return map[string]int{"comments": 1}[k]
		}, limitWait, nil},
		{"a query after one whose commits have no names yet, to wait", ItemChangeCommits, func(k string, ns []int) int {
			if wide(k, ns) {
				return 2
			}
			if k == "shared" && slices.Contains(ns, 3) {
				return 1
			}
			return 0
		}, limitWait, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := &limitForge{}
			l.refuse = func(k string, ns []int) (int, string) {
				switch c.refuse(k, ns) {
				case 1:
					return http.StatusForbidden, c.message
				case 2:
					return http.StatusBadGateway, ""
				}
				return 0, ""
			}
			srv := httptest.NewServer(l)
			t.Cleanup(srv.Close)
			got := ReadItems(&GitHubForge{Token: t.Name(), BaseURL: srv.URL}, ForgeRepo{Owner: "o", Name: "r"}, c.kind, []int{1, 2, 3, 4})
			if l.refused == 0 {
				t.Fatalf("nothing was refused: %v", l.sent)
			}
			later := []string{}
			for _, s := range l.sent[l.refused:] {
				kind, _, _ := strings.Cut(s, "[")
				later = append(later, kind)
			}
			if fmt.Sprint(later) != fmt.Sprint(append([]string{}, c.later...)) {
				t.Errorf("after the refusal were sent %v, want %v; in all %v", later, c.later, l.sent)
			}
			limits := 0
			for _, r := range got {
				if r.Limit() != nil {
					limits++
				}
			}
			if len(got) != 4 || limits == 0 {
				t.Errorf("%d items, %d with a limit", len(got), limits)
			}
		})
	}
}

// The groups of many items are not sent on after a limit that they would meet too.
// regression: class forge-limit-lost
func TestManyItemsStopAtALimit(t *testing.T) {
	for _, message := range []string{limitWait, limitUsed} {
		l := &limitForge{refuse: func(string, []int) (int, string) { return http.StatusForbidden, message }}
		srv := httptest.NewServer(l)
		t.Cleanup(srv.Close)
		var ns []int
		for n := 1; n <= 40; n++ {
			ns = append(ns, n)
		}
		got := ReadManyItems(&GitHubForge{Token: "fixture", BaseURL: srv.URL}, ForgeRepo{Owner: "o", Name: "r"}, ItemIssueEdit, ns, 4)
		if most := manyItemsWidth; len(got) != 40 || len(l.sent) > most {
			t.Errorf("%q: %d items and %d requests, want 40 and at most the %d that were under way", message, len(got), len(l.sent), most)
		}
		for n, r := range got {
			if !ForgeLimitSpent(r.Err) {
				t.Errorf("#%d: %v", n, r.Err)
			}
		}
	}
}
