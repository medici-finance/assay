package deskkit

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// changeQuery answers a shared query for the commits of changes.
func (h *commitHost) changeQuery(w http.ResponseWriter, vars map[string]any) {
	var asked []int
	for i := 0; vars[fmt.Sprintf("use%d", i)] == true; i++ {
		asked = append(asked, int(vars[fmt.Sprintf("n%d", i)].(float64)))
	}
	h.queries = append(h.queries, len(asked))
	if h.gives > 0 && len(asked) > h.gives {
		hubError(w, http.StatusBadGateway, "")
		return
	}
	home := map[string]any{"nameWithOwner": "o/r"}
	all := map[string]any{"nameWithOwner": "o/r"}
	for i, n := range asked {
		nodes := []any{}
		for _, sha := range h.holds[n][:min(100, len(h.holds[n]))] {
			nodes = append(nodes, map[string]any{"commit": h.commitNode(sha)})
			h.gave[sha] = h.gave[sha] || len(h.holds[n]) <= 100
		}
		all[fmt.Sprintf("a%d", i)] = map[string]any{"number": n, "repository": home,
			"commits": map[string]any{"totalCount": len(h.holds[n]), "pageInfo": map[string]any{"hasNextPage": len(h.holds[n]) > 100}, "nodes": nodes}}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": all}})
}

// ofChange answers the own reads of a change.
func (h *commitHost) ofChange(w http.ResponseWriter, r *http.Request) bool {
	rest, is := strings.CutPrefix(r.URL.Path, "/repos/o/r/pulls/")
	if !is {
		return false
	}
	num, list := strings.CutSuffix(rest, "/commits")
	n, _ := strconv.Atoi(num)
	shas := h.holds[n]
	if !list {
		_ = json.NewEncoder(w).Encode(map[string]any{"number": n, "commits": len(shas)})
		return true
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	out := []any{}
	for i := (page - 1) * 100; i < min(page*100, len(shas)); i++ {
		c := h.truth(shas[i])
		reason := map[bool]string{true: "valid", false: "unsigned"}[*c.Verified]
		out = append(out, map[string]any{"sha": shas[i], "author": restAccount(c.Author), "committer": restAccount(c.Committer),
			"commit": map[string]any{"author": map[string]any{"date": c.AuthoredAt}, "verification": map[string]any{"verified": *c.Verified, "reason": reason}}})
	}
	if page*100 < len(shas) {
		w.Header().Set("Link", `<https://example.test/next>; rel="next"`)
	}
	_ = json.NewEncoder(w).Encode(out)
	return true
}

func restAccount(a Account) any {
	if a.ID == 0 {
		return nil
	}
	return map[string]any{"login": a.Login, "id": a.ID, "type": a.Type}
}

// known says whether the answers so far tell who made a commit, without another request.
func (h *commitHost) known(sha string, opened bool) bool {
	c := h.commits[sha]
	person := func(address string) bool { return strings.HasPrefix(address, "ada@") }
	named := func(address string) bool {
		return h.settled[address] || opened && address == "1+worker[bot]@example.test" // who opens every change
	}
	return h.gave[sha] && (person(c.author) && person(c.committer) || named(c.author) && named(c.committer))
}

// Every request of a read is once the one that a limit ends, in every way in which the forge says so.
// Nothing is sent after it, what the answers before it gave whole is there, and the rest names the limit.
func TestNothingIsSentAfterALimit(t *testing.T) {
	const worker, checker, desk, ada = "1+worker[bot]@example.test", "2+checker[bot]@example.test", "3+desk[bot]@example.test", "ada@example.test"
	repo := ForgeRepo{Owner: "o", Name: "r"}
	say := func(code int, header, value, text string) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) {
			if header != "" {
				w.Header().Set(header, value)
			}
			hubError(w, code, text)
		}
	}
	const hour, wait = "API rate limit exceeded for installation ID 1.", "You have exceeded a secondary rate limit."
	limits := map[string]func(http.ResponseWriter){
		"403 with Retry-After": say(403, "Retry-After", "60", "Forbidden"), "403 with none left": say(403, "X-RateLimit-Remaining", "0", "Forbidden"),
		"403, the hour": say(403, "", "", hour), "403, to wait": say(403, "", "", wait), "429": say(429, "", "", ""),
		"200, the hour": func(w http.ResponseWriter) {
			_ = json.NewEncoder(w).Encode(map[string]any{"data": nil, "errors": []any{map[string]any{"type": "RATE_LIMITED", "message": hour}}})
		},
		"200, to wait": func(w http.ResponseWriter) { _ = json.NewEncoder(w).Encode(map[string]any{"message": wait}) },
	}
	commits := func(t *testing.T, h *commitHost, set func(h *commitHost)) func() (whole, must int) {
		var shas []string
		for range 13 { // so that each query has some of each kind
			for _, c := range []struct {
				author, committer string
				n                 int
			}{{ada, ada, 5}, {worker, worker, 3}, {checker, byForge, 1}, {desk, byForge, 1}} {
				shas = append(shas, h.add(c.n, c.author, c.committer, c.committer == byForge)...)
			}
		}
		set(h)
		return func() (whole, must int) {
			for i, got := range ReadCommits(h.GitHubForge, repo, shas, 1) {
				known := h.known(shas[i], true)
				switch {
				case got.Err == nil && !reflect.DeepEqual(got, h.truth(shas[i])):
					t.Errorf("commit %d:\n got %+v\nwant %+v", i, got, h.truth(shas[i]))
				case got.Err == nil:
					whole++
				case !ForgeLimitSpent(got.Err) || !strings.Contains(got.Err.Error(), shas[i]):
					t.Errorf("commit %d: %v", i, got.Err)
				case known:
					t.Errorf("commit %d was known, and is lost: %v", i, got.Err)
				}
				if known {
					must++
				}
			}
			return whole, must
		}
	}
	changes := func(t *testing.T, h *commitHost, set func(h *commitHost)) func() (whole, must int) {
		h.holds = map[int][]string{}
		for n, by := range [][2]string{{ada, ada}, {checker, byForge}, {worker, worker}, {ada, ada}, {desk, byForge}, {checker, checker}} {
			h.holds[n+1] = h.add(3, by[0], by[1], by[1] == byForge)
		}
		set(h)
		return func() (whole, must int) {
			for n, got := range ReadItems(h.GitHubForge, repo, ItemChangeCommits, []int{1, 2, 3, 4, 5, 6}) {
				want, known := &ChangeCommits{SHAs: h.holds[n], Complete: true}, true
				for _, sha := range h.holds[n] {
					want.Commits = append(want.Commits, h.truth(sha).CommitAccounts)
					known = known && h.known(sha, false)
				}
				switch {
				case got.Err == nil && !reflect.DeepEqual(got.Commits, want):
					t.Errorf("change %d:\n got %+v\nwant %+v", n, got.Commits, want)
				case got.Err == nil:
					whole++
				case !ForgeLimitSpent(got.Err):
					t.Errorf("change %d: %v", n, got.Err)
				case known:
					t.Errorf("change %d was known, and is lost: %v", n, got.Err)
				}
				if known {
					must++
				}
			}
			return whole, must
		}
	}
	nothing := func(*commitHost) {}
	for name, c := range map[string]struct {
		world func(*testing.T, *commitHost, func(*commitHost)) func() (int, int)
		set   func(*commitHost)
		least int // requests without a limit
	}{
		"commits":               {commits, nothing, 4},
		"commits in halves":     {commits, func(h *commitHost) { h.gives = 60 }, 6},
		"commits, a part again": {commits, func(h *commitHost) { h.fails = func(asked, slot int) bool { return asked > 50 && slot%9 == 0 } }, 5},
		"commits, with reads that fail": {commits, func(h *commitHost) {
			h.alone = func(sha string, _ map[string]any) int {
				if strings.HasSuffix(sha, "09") || strings.HasSuffix(sha, "13") { // the first two by the checker
					return http.StatusInternalServerError
				}
				return 0
			}
		}, 6},
		"commits of changes":            {changes, nothing, 4},
		"commits of changes, in halves": {changes, func(h *commitHost) { h.gives = 2 }, 8},
		"long changes": {changes, func(h *commitHost) {
			for _, n := range []int{2, 4, 5} {
				h.holds[n] = append(h.holds[n], h.add(99, ada, ada, true)...)
			}
		}, 9},
	} {
		t.Run(name, func(t *testing.T) {
			h := newCommitHost(t)
			ask := c.world(t, h, c.set)
			sent, at, met := 0, 0, false
			var limit func(http.ResponseWriter)
			onlyQueries := false
			h.before = func(w http.ResponseWriter, r *http.Request) bool {
				if sent++; sent != at || onlyQueries && r.URL.Path != "/graphql" {
					return false
				}
				met = true
				limit(w)
				return true
			}
			ask()
			all := sent
			if all < c.least {
				t.Fatalf("%d requests, and the case is made for %d", all, c.least)
			}
			for how, says := range limits {
				before := 0
				for k := 1; k <= all; k++ {
					h.another()
					sent, at, limit, met, onlyQueries = 0, k, says, false, strings.HasPrefix(how, "200")
					whole, must := ask()
					if !met {
						continue // an own read does not say it so
					}
					if sent != k {
						t.Errorf("%s in request %d of %d: %d were sent", how, k, all, sent)
					}
					if whole < must || whole < before {
						t.Errorf("%s in request %d of %d: %d whole, %d known, and %d with one request less", how, k, all, whole, must, before)
					}
					before = whole
				}
			}
		})
	}
}

// The two cases of the review: a limit in the second of two queries for commits, and in the second half
// of a query for changes, of which the first half needs an account.
func TestALimitLeavesWhatWasAnsweredBefore(t *testing.T) {
	ResetForgeUse()
	h := newCommitHost(t)
	shas := h.add(101, "ada@example.test", "ada@example.test", true)
	sent := 0
	at := 2
	h.before = func(w http.ResponseWriter, _ *http.Request) bool {
		if sent++; sent == at {
			w.Header().Set("Retry-After", "60")
			hubError(w, http.StatusForbidden, "")
		}
		return sent == at
	}
	for i, got := range ReadCommits(h.GitHubForge, ForgeRepo{Owner: "o", Name: "r"}, shas, 4) {
		if i < 100 && !reflect.DeepEqual(got, h.truth(shas[i])) || i == 100 && !ForgeLimitSpent(got.Err) {
			t.Errorf("commit %d: %+v", i, got)
		}
	}
	if sent != 2 {
		t.Errorf("%d requests", sent)
	}
	h.holds, h.gives = map[int][]string{}, 2
	for n := 1; n <= 4; n++ {
		h.holds[n] = h.add(1, "1+worker[bot]@example.test", "1+worker[bot]@example.test", false)
	}
	sent, at = 0, 3
	for n, got := range ReadItems(h.GitHubForge, ForgeRepo{Owner: "o", Name: "r"}, ItemChangeCommits, []int{1, 2, 3, 4}) {
		if !ForgeLimitSpent(got.Err) || got.Commits != nil {
			t.Errorf("change %d: %+v", n, got)
		}
	}
	if sent != 3 || ForgeAlone() != 0 {
		t.Errorf("%d requests, %d own reads counted", sent, ForgeAlone())
	}
}

// Without Any, a limit stops only what would meet it again.
func TestALimitStopsWhatItIsFor(t *testing.T) {
	refused := func(path string, e ForgeAPIError) error { e.Status, e.Path = 403, path; return &e }
	const rest = "/repos/o/r/issues/1"
	for name, c := range map[string]struct {
		path          string
		err           error
		queries, rest bool
	}{
		"the word to wait, to a query":   {"/graphql", refused("/graphql", ForgeAPIError{RetryAfter: true}), true, true},
		"the word to wait":               {rest, refused(rest, ForgeAPIError{Message: "You have exceeded a secondary rate limit.", RateLimited: true}), true, true},
		"the hour of queries":            {"/graphql", refused("/graphql", ForgeAPIError{Message: "API rate limit exceeded for installation."}), true, false},
		"the hour of queries, by header": {"/graphql", refused("/graphql", ForgeAPIError{NoneLeft: true}), true, false},
		"the hour of other reads":        {rest, refused(rest, ForgeAPIError{NoneLeft: true}), false, true},
		"a refusal":                      {rest, refused(rest, ForgeAPIError{Message: "Resource not accessible by integration"}), false, false},
	} {
		one, every := &LimitStop{}, &LimitStop{Any: true}
		one.note(c.path, c.err)
		every.note(c.path, c.err)
		if q, r := one.refusal("POST", "/graphql") != nil, one.refusal("GET", rest) != nil; q != c.queries || r != c.rest {
			t.Errorf("%s: queries stop %t, other reads %t", name, q, r)
		}
		any := c.queries || c.rest
		if q, r := every.refusal("POST", "/graphql") != nil, every.refusal("GET", rest) != nil; q != any || r != any {
			t.Errorf("%s, with Any: queries stop %t, other reads %t", name, q, r)
		}
		if err := every.refusal("GET", rest); any && (!ForgeLimitSpent(err) || !notSent(err) || GraphQLQuotaSpent(err) != GraphQLQuotaSpent(c.err)) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// What is kept of a repository goes when the forge refuses it, and not for a request that was not sent.
func TestARequestThatWasNotSentForgetsNothing(t *testing.T) {
	h := newKeptHub(t)
	h.fill(120, 40)
	h.same("first", "open issues")
	stop := &LimitStop{Any: true}
	stop.note("/repos/o/r/issues/1", &ForgeAPIError{Status: 403, NoneLeft: true})
	f := StopAtLimit(OutboundChecked(h.forge(), "worker"), stop)
	before := h.requests
	if _, err := f.ListOpenIssues(keptRepoOR); !ForgeLimitSpent(err) || h.requests != before {
		t.Errorf("%d requests, %v", h.requests-before, err)
	}
	if left := keptFiles(t); len(left) != 1 {
		t.Errorf("%q are left", left)
	}
}

// The shared queries of one caller stop together: only those under way are sent.
func TestManyItemsStopTogether(t *testing.T) {
	h := newCommitHost(t)
	sent := 0
	h.before = func(w http.ResponseWriter, _ *http.Request) bool {
		sent++
		w.Header().Set("Retry-After", "60")
		hubError(w, http.StatusForbidden, "")
		return true
	}
	numbers := make([]int, 100)
	for i := range numbers {
		numbers[i] = i + 1
	}
	got := ReadManyItems(h.GitHubForge, ForgeRepo{Owner: "o", Name: "r"}, ItemIssue, numbers, 10)
	for n, one := range got {
		if !ForgeLimitSpent(one.Err) {
			t.Errorf("issue %d: %v", n, one.Err)
		}
	}
	if len(got) != 100 || sent > manyItemsWidth {
		t.Errorf("%d answers after %d requests", len(got), sent)
	}
}
