package deskkit

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// hubCommit is one commit as the forge knows it. Its addresses stand for accounts of commitHost.who.
type hubCommit struct {
	author, committer string
	verified          bool
	changes           []CommitChange
}

// commitHost answers for commits as GitHub was seen to: the shared query names an app's account as a
// person's and never the forge's own, and a commit's own read names each as it is.
type commitHost struct {
	*GitHubForge
	mu      sync.Mutex
	who     map[string]Account
	commits map[string]*hubCommit
	now     time.Time

	most    int           // how many changes one answer holds; the others are left out without a word
	slug    bool          // the query names an app without the "[bot]" of its login
	drops   int           // the connection of a query for more commits ends without an answer; 0: none
	gives   int           // the forge gives a query up that asks for more commits; 0: none
	takes   time.Duration // that a query takes
	fails   func(asked, slot int) bool
	alone   func(sha string, own map[string]any) int      // changes a commit's own read, or gives an error status
	limit   [2]string                                     // the header that says that a 403 is a limit; none: its words do
	refuses bool                                          // the repository is not shown to this caller
	before  func(http.ResponseWriter, *http.Request) bool // answers a request in place of the forge
	gave    map[string]bool                               // the commits that an answer to a query held whole
	settled map[string]bool                               // the addresses that an own read named an account for
	holds   map[int][]string                              // the commits of a change
	queries []int                                         // how many commits each query asked for
	reads   map[string]int                                // own reads by path
}

const byForge = "noreply@github.com"

func newCommitHost(t *testing.T) *commitHost {
	h := &commitHost{commits: map[string]*hubCommit{}, now: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), most: 310, reads: map[string]int{}, who: map[string]Account{
		byForge:                       {Login: "web-flow", ID: 19864447, Type: "User"},
		"1+worker[bot]@example.test":  {Login: "worker[bot]", ID: 1, Type: "Bot"},
		"2+checker[bot]@example.test": {Login: "checker[bot]", ID: 2, Type: "Bot"},
		"3+desk[bot]@example.test":    {Login: "desk[bot]", ID: 3, Type: "Bot"},
		"ada@example.test":            {Login: "ada", ID: 4, Type: "User"},
	}}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	h.GitHubForge = &GitHubForge{Token: t.Name(), BaseURL: srv.URL, now: func() time.Time { h.mu.Lock(); defer h.mu.Unlock(); return h.now }}
	h.another()
	t.Cleanup(h.another)
	return h
}

// another starts as a new process does, which knows no account.
func (h *commitHost) another() {
	commitNames.Lock()
	defer commitNames.Unlock()
	clear(commitNames.of)
	h.queries, h.reads, h.gave, h.settled = nil, map[string]int{}, map[string]bool{}, map[string]bool{}
}

// add puts n commits in, each held by one change that the worker opened, and gives their names.
func (h *commitHost) add(n int, author, committer string, verified bool) (shas []string) {
	for range n {
		i := len(h.commits) + 1
		sha := fmt.Sprintf("%040x", i)
		h.commits[sha] = &hubCommit{author, committer, verified, []CommitChange{{Number: i, MergeCommitSHA: fmt.Sprintf("%040x", 1<<20+i), Author: h.who["1+worker[bot]@example.test"]}}}
		shas = append(shas, sha)
	}
	return shas
}

func (h *commitHost) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if h.before != nil && h.before(w, r) {
		return
	}
	if h.refuses {
		hubError(w, http.StatusNotFound, "Not Found")
		return
	}
	if r.URL.Path == "/graphql" {
		h.query(w, r)
		return
	}
	h.reads[r.URL.Path]++
	if h.ofChange(w, r) {
		return
	}
	sha, list := strings.CutSuffix(r.URL.Path[strings.LastIndex(r.URL.Path, "/commits/")+len("/commits/"):], "/pulls")
	c := h.commits[sha]
	if c == nil {
		hubError(w, http.StatusNotFound, "Not Found")
		return
	}
	rest := func(a Account) any {
		if a.ID == 0 {
			return nil
		}
		return map[string]any{"login": a.Login, "id": a.ID, "type": a.Type}
	}
	if list {
		out := []any{}
		if len(c.changes) > 100 {
			w.Header().Set("Link", `<https://example.test/2>; rel="next"`)
		}
		for _, ch := range c.changes[:min(100, len(c.changes))] {
			out = append(out, map[string]any{"number": ch.Number, "merged_at": "2026-09-02T00:00:00Z", "merge_commit_sha": ch.MergeCommitSHA, "user": rest(ch.Author),
				"base": map[string]any{"repo": map[string]any{"full_name": "o/r"}}})
		}
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	reason := map[bool]string{true: "valid", false: "unsigned"}[c.verified]
	own := map[string]any{"sha": sha, "author": rest(h.who[c.author]), "committer": rest(h.who[c.committer]),
		"commit": map[string]any{"author": map[string]any{"date": "2026-09-01T00:00:00Z"}, "verification": map[string]any{"verified": c.verified, "reason": reason}}}
	if h.alone != nil {
		if code := h.alone(sha, own); code != 0 {
			why := ""
			if code == http.StatusForbidden && h.limit[0] == "" {
				why = "API rate limit exceeded"
			} else if code == http.StatusForbidden {
				w.Header().Set(h.limit[0], h.limit[1])
			}
			hubError(w, code, why)
			return
		}
	}
	h.settled[c.author], h.settled[c.committer] = true, true
	_ = json.NewEncoder(w).Encode(own)
}

func hubError(w http.ResponseWriter, status int, why string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"message": why})
}

func (h *commitHost) query(w http.ResponseWriter, r *http.Request) {
	var in struct{ Variables map[string]any }
	_ = json.NewDecoder(r.Body).Decode(&in)
	if in.Variables["n0"] != nil {
		h.changeQuery(w, in.Variables)
		return
	}
	var asked []string
	for i := 0; in.Variables[fmt.Sprintf("use%d", i)] == true; i++ {
		asked = append(asked, in.Variables[fmt.Sprintf("o%d", i)].(string))
	}
	h.queries, h.now = append(h.queries, len(asked)), h.now.Add(h.takes)
	if h.gives > 0 && len(asked) > h.gives {
		hubError(w, http.StatusBadGateway, "")
		return
	}
	if h.drops > 0 && len(asked) > h.drops {
		panic(http.ErrAbortHandler)
	}
	all, failed, left, whole := map[string]any{"nameWithOwner": "o/r"}, []any{}, h.most, map[string]bool{}
	for i, sha := range asked {
		slot, c := fmt.Sprintf("a%d", i), h.commits[sha]
		if all[slot] = nil; c == nil {
			continue
		}
		if h.fails != nil && h.fails(len(asked), i) {
			failed = append(failed, map[string]any{"message": "Something went wrong", "path": []any{"repository", slot, "signature"}})
		}
		nodes := []any{}
		for _, ch := range c.changes[:min(left, 100, len(c.changes))] {
			left--
			nodes = append(nodes, map[string]any{"number": ch.Number, "merged": true, "mergeCommit": map[string]any{"oid": ch.MergeCommitSHA}, "baseRepository": map[string]any{"nameWithOwner": "o/r"},
				"author": map[string]any{"login": strings.TrimSuffix(ch.Author.Login, "[bot]"), "databaseId": ch.Author.ID, "__typename": ch.Author.Type}})
		}
		one := h.commitNode(sha)
		if whole[sha] = true; h.fails != nil && h.fails(len(asked), i) {
			one["signature"], whole[sha] = nil, false
		}
		one["associatedPullRequests"] = map[string]any{"pageInfo": map[string]any{"hasNextPage": len(nodes) == 100 && len(c.changes) > 100}, "nodes": nodes}
		all[slot] = one
	}
	if h.most-left < changesSafe { // else the answer is not believed
		maps.DeleteFunc(whole, func(_ string, is bool) bool { return !is })
		maps.Copy(h.gave, whole)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": all}, "errors": failed})
}

// commitNode is a commit in the words of a shared query.
func (h *commitHost) commitNode(sha string) map[string]any {
	by := func(address string) any {
		var user any
		if a := h.who[address]; a.ID != 0 && address != byForge {
			if h.slug {
				a.Login = strings.TrimSuffix(a.Login, "[bot]")
			}
			user = map[string]any{"login": a.Login, "databaseId": a.ID, "__typename": "User"}
		}
		return map[string]any{"email": address, "user": user}
	}
	c := h.commits[sha]
	out := map[string]any{"oid": sha, "authoredDate": "2026-09-01T00:00:00Z", "signature": nil, "author": by(c.author), "committer": by(c.committer)}
	if c.verified {
		out["signature"] = map[string]any{"isValid": true, "state": "VALID"}
	}
	return out
}

// truth is what a commit's own read says of it now.
func (h *commitHost) truth(sha string) CommitRead {
	c := h.commits[sha]
	verified := c.verified
	out := CommitRead{CommitAccounts: CommitAccounts{SHA: sha, AuthoredAt: "2026-09-01T00:00:00Z", Verified: &verified, Author: h.who[c.author], Committer: h.who[c.committer]}, Changes: c.changes}
	if !verified {
		out.Reason = "unsigned"
	}
	return out
}

// check reads shas and compares every answer with the truth.
func (h *commitHost) check(t *testing.T, shas []string) (queries, reads int) {
	t.Helper()
	wrong := 0
	for i, got := range ReadCommits(h.GitHubForge, ForgeRepo{Owner: "o", Name: "r"}, shas, 4) {
		if want := h.truth(shas[i]); !reflect.DeepEqual(got, want) {
			if wrong++; wrong < 4 {
				t.Errorf("commit %d:\n got %+v\nwant %+v", i, got, want)
			}
		}
	}
	if wrong > 3 {
		t.Errorf("%d answers of %d are wrong", wrong, len(shas))
	}
	for _, n := range h.reads {
		reads += n
	}
	return len(h.queries), reads
}

// The mix is that of the 992 commits that statusgen asked about on 1 January 2027: 282 requests each time.
func TestCommitsOfAppsAreReadTogether(t *testing.T) {
	h := newCommitHost(t)
	worker, checker, desk := "1+worker[bot]@example.test", "2+checker[bot]@example.test", "3+desk[bot]@example.test"
	shas := h.add(656, worker, worker, false)
	shas = append(shas, h.add(197, checker, byForge, true)...)
	shas = append(shas, h.add(64, worker, byForge, true)...)
	shas = append(shas, h.add(41, checker, checker, false)...)
	shas = append(shas, h.add(5, desk, byForge, true)...)
	shas = append(shas, h.add(7, desk, desk, false)...)
	shas = append(shas, h.add(18, "ada@example.test", "ada@example.test", true)...)
	shas = append(shas, h.add(4, "nobody@example.test", "nobody@example.test", false)...)
	if queries, reads := h.check(t, shas); len(shas) != 992 || queries > 6 || reads > 4 {
		t.Errorf("%d commits took %d queries and %d reads", len(shas), queries, reads)
	}
	// All that can change does, and the next run says so.
	h.commits[shas[0]].changes = append(h.commits[shas[0]].changes, CommitChange{Number: 5000, MergeCommitSHA: shas[1], Author: h.who[desk]})
	h.commits[shas[1]].changes = []CommitChange{}
	h.commits[shas[700]].verified = false
	h.commits[shas[2]].verified = true
	h.who[checker] = Account{Login: "renamed[bot]", ID: 2, Type: "Bot"}
	h.who["nobody@example.test"] = Account{Login: "somebody", ID: 9, Type: "User"}
	h.another()
	if queries, reads := h.check(t, shas); queries > 6 || reads > 6 {
		t.Errorf("again: %d queries and %d reads", queries, reads)
	}
}

// An app's commit has the same account in a shared answer as alone: it is an app, not a person.
func TestAnAppIsNoPersonInASharedAnswer(t *testing.T) {
	h := newCommitHost(t)
	shas := h.add(3, "2+checker[bot]@example.test", "2+checker[bot]@example.test", false)
	if queries, reads := h.check(t, shas); queries != 1 || reads != 1 {
		t.Errorf("%d queries and %d reads", queries, reads)
	}
	// Either the login or the address is enough to tell that it may be one.
	h.another()
	h.who["ci@example.test"] = Account{Login: "ci[bot]", ID: 7, Type: "Bot"}
	if queries, reads := h.check(t, h.add(3, "ci@example.test", "ci@example.test", false)); queries != 1 || reads != 1 {
		t.Errorf("%d queries and %d reads of an app under a plain address", queries, reads)
	}
	h.another()
	h.slug = true
	if queries, reads := h.check(t, shas); queries != 1 || reads != 1 {
		t.Errorf("%d queries and %d reads of an app under a plain login", queries, reads)
	}
	h.slug = false
	h.another()
	shas = h.add(3, "1+worker[bot]@example.test", "1+worker[bot]@example.test", false)
	if queries, reads := h.check(t, shas); queries != 1 || reads != 0 { // the opener of their changes says it
		t.Errorf("%d queries and %d reads where a change names the app", queries, reads)
	}
}

// The login of an app's commits can be another one than that under which it opens changes.
func TestAnOpenerLendsItsNameOnlyToItsOwnLogin(t *testing.T) {
	h := newCommitHost(t)
	h.who["copilot@example.test"] = Account{Login: "Copilot", ID: 8, Type: "Bot"}
	shas := h.add(1, "1+worker[bot]@example.test", byForge, true) // its own read settles who byForge is
	for _, sha := range h.add(5, "copilot@example.test", byForge, true) {
		shas = append(shas, sha)
		h.commits[sha].changes[0].Author = Account{Login: "copilot-agent[bot]", ID: 8, Type: "Bot"}
	}
	if queries, reads := h.check(t, shas); queries != 1 || reads != 2 {
		t.Errorf("%d queries and %d reads", queries, reads)
	}
}

// Nobody is read by themselves where the query names persons on both sides.
func TestPersonsTakeNoReadOfTheirOwn(t *testing.T) {
	h := newCommitHost(t)
	var shas []string
	for i := range 80 {
		address := fmt.Sprintf("p%d@example.test", i)
		h.who[address] = Account{Login: fmt.Sprint("p", i), ID: int64(100 + i), Type: "User"}
		shas = append(shas, h.add(1, address, address, i%2 == 0)...)
	}
	if queries, reads := h.check(t, shas); queries != 1 || reads != 0 {
		t.Errorf("%d queries and %d reads", queries, reads)
	}
}

// Where the one commit that is read for many cannot be read, another one is. Where its own read and the
// shared answer do not agree, neither counts for any other commit: each is read by itself.
func TestOneCommitThatDoesNotAgreeSpeaksForItself(t *testing.T) {
	for name, c := range map[string]struct {
		alone func(h *commitHost, first string) func(string, map[string]any) int
		most  int
	}{
		"its read fails": {func(_ *commitHost, first string) func(string, map[string]any) int {
			return func(sha string, _ map[string]any) int {
				if sha == first {
					return http.StatusInternalServerError
				}
				return 0
			}
		}, 4},
		"its signature was judged again": {func(h *commitHost, first string) func(string, map[string]any) int {
			return func(sha string, own map[string]any) int {
				if sha == first {
					h.commits[sha].verified = false
					own["commit"].(map[string]any)["verification"] = map[string]any{"verified": false, "reason": "unsigned"}
				}
				return 0
			}
		}, 61},
		"its address is another account's now": {func(h *commitHost, first string) func(string, map[string]any) int {
			return func(sha string, own map[string]any) int {
				if sha == first {
					h.commits[sha].author = "ada@example.test"
					own["author"] = map[string]any{"login": "ada", "id": 4, "type": "User"}
				}
				return 0
			}
		}, 61},
		"some signatures are not as the query says": {func(h *commitHost, _ string) func(string, map[string]any) int {
			return func(sha string, own map[string]any) int {
				if n := h.commits[sha].changes[0].Number; n%2 == 1 {
					h.commits[sha].verified = false
					own["commit"].(map[string]any)["verification"] = map[string]any{"verified": false, "reason": "unsigned"}
				}
				return 0
			}
		}, 61},
		"none agrees": {func(h *commitHost, _ string) func(string, map[string]any) int {
			return func(sha string, own map[string]any) int {
				h.commits[sha].author = "ada@example.test"
				own["author"] = map[string]any{"login": "ada", "id": 4, "type": "User"}
				return 0
			}
		}, 61},
	} {
		t.Run(name, func(t *testing.T) {
			h := newCommitHost(t)
			shas := h.add(60, "2+checker[bot]@example.test", byForge, true)
			h.alone = c.alone(h, shas[0])
			got := ReadCommits(h.GitHubForge, ForgeRepo{Owner: "o", Name: "r"}, shas, 1)
			for i, sha := range shas {
				if want := h.truth(sha); !reflect.DeepEqual(got[i], want) {
					t.Errorf("commit %d:\n got %+v\nwant %+v", i, got[i], want)
				}
			}
			reads := 0
			for _, n := range h.reads {
				reads += n
			}
			if len(h.queries) != 1 || reads > c.most {
				t.Errorf("%d queries and %d reads, want at most %d", len(h.queries), reads, c.most)
			}
		})
	}
}

// A commit whose changes were left out looks like one that no change holds.
func TestChangesThatOneAnswerLeavesOutAreAskedForAgain(t *testing.T) {
	h := newCommitHost(t)
	shas := h.add(100, "1+worker[bot]@example.test", byForge, true)
	for i, sha := range shas {
		for k := range 3 {
			h.commits[sha].changes = append(h.commits[sha].changes, CommitChange{Number: 1000*(k+1) + i, MergeCommitSHA: sha, Author: h.who["ada@example.test"]})
		}
	}
	if queries, reads := h.check(t, shas); queries != 3 || reads != 1 {
		t.Errorf("%d queries and %d reads", queries, reads)
	}
}

// What the forge failed on, and what goes on after its page, counts towards what an answer holds.
func TestEveryChangeOfAnAnswerCounts(t *testing.T) {
	for name, broken := range map[string]bool{"of commits that it failed on": true, "of a list that goes on": false} {
		t.Run(name, func(t *testing.T) {
			h := newCommitHost(t)
			h.add(100, "1+worker[bot]@example.test", byForge, true)
			many, each := 3, 101
			if broken {
				many, each = 20, 10
				h.fails = func(asked, slot int) bool { return asked == 100 && slot < 20 }
			}
			var shas []string
			for i := range 100 {
				sha := fmt.Sprintf("%040x", i+1)
				c := h.commits[sha]
				for len(c.changes) < each && i < many || len(c.changes) < 2 {
					c.changes = append(c.changes, CommitChange{Number: 1000 + 200*i + len(c.changes), MergeCommitSHA: sha, Author: h.who["ada@example.test"]})
				}
				shas = append(shas, sha)
			}
			for i, got := range ReadCommits(h.GitHubForge, ForgeRepo{Owner: "o", Name: "r"}, shas, 4) {
				if i < many && !broken {
					if got.Err == nil {
						t.Errorf("commit %d has more changes than one read gives, and is said to be read", i)
					}
				} else if want := h.truth(shas[i]); !reflect.DeepEqual(got, want) {
					t.Errorf("commit %d: %d changes, %v, want %d", i, len(got.Changes), got.Err, len(want.Changes))
				}
			}
		})
	}
}

// The commits that a query failed on are asked for again together.
func TestTheRestOfAQueryIsAskedForTogether(t *testing.T) {
	h := newCommitHost(t)
	shas := h.add(100, "1+worker[bot]@example.test", byForge, true)
	h.fails = func(asked, slot int) bool { return asked > 50 && slot%3 == 0 }
	if queries, reads := h.check(t, shas); queries != 2 || reads != 1 {
		t.Errorf("%d queries and %d reads", queries, reads)
	}
	h.another()
	h.fails = func(asked, _ int) bool { return asked > 50 }
	if queries, reads := h.check(t, shas); queries != 3 || reads != 1 {
		t.Errorf("with every commit failed: %d queries and %d reads", queries, reads)
	}
}

// A query asks for more only where the forge was quick, and not again for what it gave up.
func TestTheSizeOfAQueryFollowsTheForge(t *testing.T) {
	for name, c := range map[string]struct {
		takes        time.Duration
		gives, drops int
		each         int // changes of a commit
		of           int // commits
		want         []int
	}{
		"quick":                 {time.Second, 0, 0, 1, 500, []int{100, 200, 200}},
		"slow":                  {5 * time.Second, 0, 0, 1, 500, []int{100, 100, 100, 100, 100}},
		"no more at all":        {time.Second, 100, 0, 1, 500, []int{100, 200, 100, 100, 100, 100}},
		"less":                  {time.Second, 60, 0, 1, 500, []int{100, 50, 50, 50, 50, 50, 50, 50, 50, 50, 50}},
		"no more, and hangs up": {time.Second, 0, 100, 1, 500, []int{100, 200, 100, 100, 100, 100}},
		"less, and hangs up":    {time.Second, 0, 60, 1, 500, []int{100, 50, 50, 50, 50, 50, 50, 50, 50, 50, 50}},
		"a part of 200":         {time.Second, 0, 100, 1, 250, []int{100, 150, 100, 50}},
		"three changes each":    {time.Second, 0, 0, 3, 500, []int{100, 50, 50, 50, 50, 50, 50, 50, 50, 50, 50}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newCommitHost(t)
			shas := h.add(c.of, "1+worker[bot]@example.test", byForge, true)
			for _, sha := range shas {
				for k := 1; k < c.each; k++ {
					h.commits[sha].changes = append(h.commits[sha].changes, CommitChange{Number: 1000 * k, MergeCommitSHA: sha, Author: h.who["ada@example.test"]})
				}
			}
			h.takes, h.gives, h.drops = c.takes, c.gives, c.drops
			if _, reads := h.check(t, shas); !reflect.DeepEqual(h.queries, c.want) || reads != 1 {
				t.Errorf("queries for %v commits and %d reads, want %v", h.queries, reads, c.want)
			}
		})
	}
}

// A hundred changes for each commit: two commits fit, and that is remembered.
func TestManyChangesTakeNoQueryForEachCommit(t *testing.T) {
	h := newCommitHost(t)
	shas := h.add(200, "1+worker[bot]@example.test", byForge, true)
	for _, sha := range shas {
		for k := 1; k < 100; k++ {
			h.commits[sha].changes = append(h.commits[sha].changes, CommitChange{Number: 1000 * k, MergeCommitSHA: sha, Author: h.who["ada@example.test"]})
		}
	}
	if queries, reads := h.check(t, shas); queries > 110 || reads != 1 {
		t.Errorf("%d queries and %d reads", queries, reads)
	}
}

// A forge that nobody reaches is not asked in halves.
func TestAQueryThatWasNotSentIsNotHalved(t *testing.T) {
	sent := 0
	g := &GitHubForge{Token: "t", BaseURL: "http://forge.example.test", Client: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		sent++
		return nil, &net.OpError{Op: "dial", Err: errors.New("no route")}
	})}}
	shas := make([]string, 100)
	for i := range shas {
		shas[i] = fmt.Sprintf("%040x", i+1)
	}
	if _, _, err := g.commitBatches(ForgeRepo{Owner: "o", Name: "r"}, shas); err != nil || sent != 1 {
		t.Errorf("%d queries, %v", sent, err)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Once the limit is used up nothing more is sent, however the forge says so, and no commit is said to
// be read that was not. Persons that the query named stay read.
func TestALimitInTheReadOfAnAccountEndsTheRun(t *testing.T) {
	for name, header := range map[string][2]string{"in words": {}, "by Retry-After": {"Retry-After", "60"}, "with nothing remaining": {"X-RateLimit-Remaining", "0"}} {
		t.Run(name, func(t *testing.T) {
			h := newCommitHost(t)
			shas := h.add(60, "2+checker[bot]@example.test", byForge, true)
			shas = append(shas, h.add(40, "3+desk[bot]@example.test", byForge, true)...)
			ada := h.add(5, "ada@example.test", "ada@example.test", true)
			h.alone = func(string, map[string]any) int { return http.StatusForbidden }
			h.limit = header
			for i, got := range ReadCommits(h.GitHubForge, ForgeRepo{Owner: "o", Name: "r"}, append(shas, ada...), 1) {
				if i >= len(shas) {
					if want := h.truth(ada[i-len(shas)]); !reflect.DeepEqual(got, want) {
						t.Errorf("a person's commit: %+v", got)
					}
				} else if !ForgeLimitSpent(got.Err) || got.SHA != "" {
					t.Fatalf("commit %d: %+v", i, got)
				}
			}
			if len(h.reads) != 1 {
				t.Errorf("read after the limit was used up: %v", maps.Clone(h.reads))
			}
		})
	}
}

// A refusal reaches the caller, and the accounts that an earlier run settled are no answer then.
func TestARefusedReadAnswersNothing(t *testing.T) {
	h := newCommitHost(t)
	shas := h.add(4, "2+checker[bot]@example.test", byForge, true)
	h.check(t, shas)
	h.refuses = true
	for i, got := range ReadCommits(h.GitHubForge, ForgeRepo{Owner: "o", Name: "r"}, shas, 1) {
		if !IsForgeNotFound(got.Err) || got.SHA != "" || got.Changes != nil {
			t.Errorf("commit %d: %+v", i, got)
		}
	}
}
