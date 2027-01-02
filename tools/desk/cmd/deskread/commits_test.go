package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func fullSHA(i int) string { return fmt.Sprintf("%040x", i+1) }

// commitCase is what the forge holds about one commit, in the words of its REST answers.
type commitCase struct {
	commit string // "" for one that the forge does not have
	pulls  []obj
	next   bool   // the list of pulls goes on
	want   string // "" when the commit must be in partial
}

const (
	webFlow  = `{"login":"web-flow","id":19864447,"type":"User"}`
	someApp  = `{"login":"some-app[bot]","id":8,"type":"Bot"}`
	signed   = `"commit":{"author":{"name":"typed"},"verification":{"verified":true,"reason":"valid"}}`
	unsigned = `"commit":{"author":{"name":"typed"},"verification":{"verified":false,"reason":"unsigned"}}`
)

func pull(n int, merged bool, repo string) obj {
	p := obj{"number": n, "merged_at": nil, "merge_commit_sha": fullSHA(100 + n),
		"user": obj{"login": "some-app[bot]", "id": 8, "type": "Bot"}, "base": obj{"repo": obj{"full_name": repo}}}
	if merged {
		p["merged_at"] = at(1)
	}
	return p
}

func commitCases() []commitCase {
	noMerge := pull(4, true, ciRepo)
	noMerge["merge_commit_sha"] = nil
	cutSHA := pull(7, true, ciRepo)
	cutSHA["merge_commit_sha"] = "0123abc"
	ghost := pull(5, false, ciRepo)
	ghost["user"] = nil
	return []commitCase{
		{commit: `"author":` + someApp + `,"committer":` + webFlow + `,` + signed, pulls: []obj{pull(1, true, ciRepo)},
			want: `"verified":true,"author":` + someApp + `,"committer":` + webFlow + `,"changes":[{"number":1,"mergeCommitSha":"` + fullSHA(101) + `","author":` + someApp + `}]`},
		{commit: `"author":null,"committer":null,` + unsigned, pulls: []obj{pull(2, false, ciRepo), pull(9, true, "someone/alpha")},
			want: `"verified":false,"reason":"unsigned","author":null,"committer":null,"changes":[{"number":2,"author":` + someApp + `}]`},
		{commit: `"author":{"login":"no-id","type":"User"},"committer":` + someApp + `,` + signed, pulls: []obj{},
			want: `"verified":true,"author":null,"committer":` + someApp + `,"changes":[]`},
		{commit: `"author":null,"committer":null,` + unsigned, pulls: []obj{ghost},
			want: `"verified":false,"reason":"unsigned","author":null,"committer":null,"changes":[{"number":5,"author":null}]`},
		{commit: `"author":null,"committer":null,` + unsigned, pulls: []obj{noMerge}},
		{commit: `"author":null,"committer":null,` + unsigned, pulls: []obj{cutSHA}},
		{commit: `"author":null,"committer":null,` + unsigned, pulls: []obj{pull(6, false, ciRepo)}, next: true},
		{commit: `"author":` + someApp + `,"committer":` + webFlow + `,"commit":{}`, pulls: []obj{}},
		{commit: `"sha":"` + strings.Repeat("f", 40) + `","author":null,"committer":null,` + signed, pulls: []obj{}},
		{},
	}
}

type commitForge struct {
	*httptest.Server
	mu    sync.Mutex
	cases []commitCase
	spent bool                        // the limit is used up
	after func(n int, slots obj) bool // changes the answer to a query for n commits, or lets it fail
	sent  map[string]int
}

func newCommitForge(t *testing.T, cases []commitCase) *commitForge {
	h := &commitForge{cases: cases, sent: map[string]int{}}
	h.Server = httptest.NewServer(h)
	t.Cleanup(h.Close)
	return h
}

func (h *commitForge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	graph := r.URL.Path == "/graphql"
	h.sent[map[bool]string{true: "graph", false: "rest"}[graph]]++
	w.Header().Set("Content-Type", "application/json")
	if h.spent {
		refuse(w, http.StatusForbidden, "API rate limit exceeded")
		return
	}
	if graph {
		var in struct{ Variables map[string]any }
		_ = json.NewDecoder(r.Body).Decode(&in)
		all, n := obj{"nameWithOwner": ciRepo}, 0
		for slot := 0; in.Variables[fmt.Sprintf("use%d", slot)] == true; slot++ {
			n++
			sha := in.Variables[fmt.Sprintf("o%d", slot)].(string)
			all[fmt.Sprintf("a%d", slot)] = nil
			for i, c := range h.cases {
				if fullSHA(i) == sha && c.commit != "" {
					all[fmt.Sprintf("a%d", slot)] = c.graph(sha)
				}
			}
		}
		if h.after != nil && !h.after(n, all) {
			refuse(w, http.StatusBadGateway, "")
			return
		}
		_ = json.NewEncoder(w).Encode(obj{"data": obj{"repository": all}})
		return
	}
	rest, list := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/repos/"+ciRepo+"/commits/"), "/pulls")
	for i, c := range h.cases {
		if fullSHA(i) != rest || c.commit == "" {
			continue
		}
		if list {
			if c.next {
				w.Header().Set("Link", `<https://example.test/2>; rel="next"`)
			}
			_ = json.NewEncoder(w).Encode(c.pulls)
			return
		}
		own := `"sha":"` + rest + `",`
		if strings.HasPrefix(c.commit, `"sha"`) {
			own = ""
		}
		_, _ = fmt.Fprintf(w, `{%s%s,"url":"https://example.test/repos/%s/commits/%s"}`, own, c.commit, ciRepo, rest)
		return
	}
	refuse(w, http.StatusNotFound, "Not Found")
}

// graph is the same commit in the words of the shared query.
func (c commitCase) graph(sha string) obj {
	nodes := []obj{}
	for _, p := range c.pulls {
		n := obj{"number": p["number"], "merged": p["merged_at"] != nil, "mergeCommit": nil, "author": nil,
			"baseRepository": obj{"nameWithOwner": p["base"].(obj)["repo"].(obj)["full_name"]}}
		if sha, ok := p["merge_commit_sha"].(string); ok && p["merged_at"] != nil {
			n["mergeCommit"] = obj{"oid": sha}
		}
		if p["user"] != nil {
			n["author"] = bot("some-app", 8)
		}
		nodes = append(nodes, n)
	}
	var own struct {
		SHA               string
		Author, Committer obj
		Commit            struct{ Verification *struct{ Verified bool } }
	}
	if err := json.Unmarshal([]byte("{"+c.commit+"}"), &own); err != nil {
		panic(err)
	}
	by := func(a obj) obj { // the query names an app like a person, and web-flow not at all; an address stands for one account
		out := obj{"email": "nobody@example.test", "user": nil}
		if a != nil {
			out["email"] = fmt.Sprint(a["login"], "@example.test")
			if a["login"] != "web-flow" && a["id"] != nil {
				out["user"] = obj{"__typename": "User", "login": a["login"], "databaseId": a["id"]}
			}
		}
		return out
	}
	out := obj{"oid": cmp.Or(own.SHA, sha), "author": by(own.Author), "committer": by(own.Committer),
		"associatedPullRequests": obj{"pageInfo": obj{"hasNextPage": c.next}, "nodes": nodes}}
	if v := own.Commit.Verification; v != nil && v.Verified {
		out["signature"] = obj{"isValid": true, "state": "VALID"}
	} else if v != nil {
		out["signature"] = nil
	}
	return out
}

func readCommitKind(t *testing.T, url string, shas ...string) (got map[string]string, partial map[string]string, code int) {
	t.Helper()
	defer stubForges(t, map[string]deskkit.Forge{ciRepo: &deskkit.GitHubForge{Token: "t", BaseURL: url}}, nil)()
	args := []string{"commit", "--repo", ciRepo}
	for _, s := range shas {
		args = append(args, "--sha", s)
	}
	var out, errs bytes.Buffer
	code = run(args, &out, &errs)
	var env struct {
		Commits []json.RawMessage
		Partial []struct{ Repo, SHA, Reason string }
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err, errs.String())
	}
	got, partial = map[string]string{}, map[string]string{}
	for _, raw := range env.Commits {
		var c struct{ SHA string }
		_ = json.Unmarshal(raw, &c)
		got[c.SHA] = string(compact(t, raw))
	}
	for _, p := range env.Partial {
		partial[p.SHA] = p.Reason
	}
	if len(got)+len(partial) != len(shas) {
		t.Fatalf("%d commits asked, %d read and %d not", len(shas), len(got), len(partial))
	}
	return got, partial, code
}

// Each commit reads the same alone, where every answer is its own, and among others, where the
// changes come from one query for all.
func TestCommitKind(t *testing.T) {
	cases := commitCases()
	h := newCommitForge(t, cases)
	all := []string{}
	for i := range cases {
		all = append(all, fullSHA(i))
	}
	check := func(i int, got, partial map[string]string) {
		t.Helper()
		sha := fullSHA(i)
		want := ""
		if cases[i].want != "" {
			want = string(compact(t, json.RawMessage(`{"repo":"`+ciRepo+`","sha":"`+sha+`",`+cases[i].want+`}`)))
		}
		if got[sha] != want || (want == "") != (partial[sha] != "") {
			t.Errorf("commit %d of %d:\n got %s\nwant %s\nnot read: %s", i, len(got)+len(partial), got[sha], want, partial[sha])
		}
	}
	for i := range cases {
		got, partial, code := readCommitKind(t, h.URL, fullSHA(i))
		check(i, got, partial)
		if (code == deskkit.ExitOK) != (len(got) == 1) {
			t.Errorf("commit %d: exit %d", i, code)
		}
	}
	if h.sent["graph"] != 0 {
		t.Errorf("one commit took %d queries", h.sent["graph"])
	}
	h.sent = map[string]int{}
	got, partial, _ := readCommitKind(t, h.URL, all...)
	for i := range cases {
		check(i, got, partial)
	}
	if h.sent["graph"] != 1 || h.sent["rest"] > len(cases)+4 {
		t.Errorf("%d commits took %v", len(cases), h.sent)
	}
}

// Commits with the same two typed addresses and the same word on the signature share one read of
// their accounts. What the query and that read do not agree on is read by itself.
func TestCommitsShareTheReadOfTheirAccounts(t *testing.T) {
	mine, theirs := `"author":`+someApp+`,"committer":`+webFlow, `"author":{"login":"other-app[bot]","id":9,"type":"Bot"},"committer":`+webFlow
	read := func(change func(h *commitForge)) (map[string]string, map[string]int, int) {
		cases := []commitCase{}
		for i := range 240 {
			who, word := mine, signed
			if i%3 == 1 {
				who = theirs
			}
			if i%4 == 3 {
				word = unsigned
			}
			cases = append(cases, commitCase{commit: who + "," + word, pulls: []obj{}})
		}
		h := newCommitForge(t, cases)
		change(h)
		all := []string{}
		for i := range cases {
			all = append(all, fullSHA(i))
		}
		got, partial, _ := readCommitKind(t, h.URL, all...)
		return got, h.sent, len(partial)
	}
	want, sent, lost := read(func(*commitForge) {})
	if lost != 0 || sent["graph"] != 2 || sent["rest"] != 3 {
		t.Errorf("%d lost, sent %v", lost, sent)
	}
	for name, c := range map[string]struct {
		after      func(n int, slots obj) bool // false: the query fails
		graph, own int
	}{
		"too much at once": {func(n int, _ obj) bool { return n <= 50 }, 6, 0},
		"no query at all":  {func(int, obj) bool { return false }, 6, 240},
		"an account it can't name": {func(_ int, slots obj) bool {
			if c, _ := slots["a0"].(obj); c != nil && c["oid"] == fullSHA(0) {
				c["committer"].(obj)["user"] = obj{"__typename": "User", "login": "ada", "databaseId": 1}
			}
			return true
		}, 2, 1},
		"a word it can't have": {func(_ int, slots obj) bool {
			if c, _ := slots["a0"].(obj); c != nil && c["oid"] == fullSHA(0) {
				c["signature"] = obj{"isValid": true, "state": "UNKNOWN_KEY"}
			}
			return true
		}, 2, 1},
		"another account than its own read": {func(_ int, slots obj) bool {
			for _, c := range slots {
				if c, _ := c.(obj); c != nil {
					c["committer"].(obj)["user"] = obj{"__typename": "User", "login": "ada", "databaseId": 1}
				}
			}
			return true
		}, 2, 240},
		"another signature than its own read": {func(_ int, slots obj) bool {
			for _, c := range slots {
				if c, _ := c.(obj); c != nil {
					c["signature"] = obj{"isValid": false, "state": "INVALID"}
				}
			}
			return true
		}, 2, 240},
	} {
		got, sent, lost := read(func(h *commitForge) { h.after = c.after })
		if !maps.Equal(got, want) || lost != 0 || sent["graph"] != c.graph || sent["rest"] < c.own || sent["rest"] > 2*c.own+12 {
			t.Errorf("%s: %d lost, sent %v, the same: %t", name, lost, sent, maps.Equal(got, want))
		}
	}
}

func TestCommitKindStopsAtTheLimit(t *testing.T) {
	h := newCommitForge(t, commitCases())
	h.spent = true
	shas := []string{}
	for i := range 80 {
		shas = append(shas, fullSHA(i))
	}
	_, partial, code := readCommitKind(t, h.URL, shas...)
	for sha, why := range partial {
		if !strings.Contains(why, deskkit.ForgeLimitSpentText) {
			t.Errorf("%s: %s", sha, why)
		}
	}
	if code != deskkit.ExitUnverifiable || h.sent["graph"] > 3 || h.sent["rest"] != 0 {
		t.Errorf("exit %d after %v", code, h.sent)
	}
}

func TestCommitKindOnGitLab(t *testing.T) {
	want := `{"repo":"` + ciRepo + `","sha":"` + fullSHA(0) + `","verified":null,"reason":"whether it is signed was not read from GitLab","author":null,"committer":null,"changes":[{"number":3,"mergeCommitSha":"` + fullSHA(0) + `","author":{"login":"ada","id":7}}]}`
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/merge_requests") {
			_, _ = fmt.Fprintf(w, `[{"iid":3,"state":"merged","target_project_id":1,"squash_commit_sha":"%s","author":{"id":7,"username":"ada"}}]`, fullSHA(0))
			return
		}
		if !strings.HasSuffix(r.URL.Path, fullSHA(0)) {
			refuse(w, http.StatusNotFound, "Not Found")
			return
		}
		_, _ = fmt.Fprintf(w, `{"id":"%s","project_id":1}`, fullSHA(0))
	}))
	defer h.Close()
	defer stubForges(t, map[string]deskkit.Forge{ciRepo: &deskkit.GitLabForge{Token: "t", BaseURL: h.URL}}, nil)()
	var out, errs bytes.Buffer
	code := run([]string{"commit", "--repo", ciRepo, "--sha", fullSHA(0), "--sha", fullSHA(1)}, &out, &errs)
	var env struct {
		Commits []json.RawMessage
		Partial []PartialCommit
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil || code != deskkit.ExitOK || len(env.Commits) != 1 || len(env.Partial) != 1 || env.Partial[0].SHA != fullSHA(1) {
		t.Fatalf("exit %d, %v: %s", code, err, &out)
	}
	if got := string(compact(t, env.Commits[0])); got != string(compact(t, json.RawMessage(want))) {
		t.Error(got)
	}
}

func TestCommitAddressing(t *testing.T) {
	sha := fullSHA(0)
	for _, args := range [][]string{
		{"commit", "--repo", ciRepo}, {"commit", "--sha", sha}, {"commit", "--repo", ciRepo, "--sha", sha[:12]},
		{"commit", "--repo", ciRepo, "--repo", ciOtherRepo, "--sha", sha}, {"commit", "--repo", ciRepo, "--sha", sha, "--issue", ciRepo + "#7"},
		{"commit-changes", "--repo", ciRepo, "--sha", sha, "--sha", fullSHA(1)}, {"issues", "--repo", ciRepo, "--sha", sha},
	} {
		var out, errs bytes.Buffer
		if code := run(args, &out, &errs); code != deskkit.ExitRefused || out.Len() != 0 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

// The groups and the items of one run stop together at a limit, and each says so, also where one repository
// is spelled in two ways.
func TestARunStopsAtTheLimitOfOneGroup(t *testing.T) {
	sent := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sent++
		w.Header().Set("Retry-After", "60")
		refuse(w, http.StatusForbidden, "Forbidden")
	}))
	defer srv.Close()
	for read, flag := range map[string]string{"change-commits": "--change", "change-record": "--change", "label-events": "--issue", "label-events --live": "--issue", "change-files": "--change"} {
		kind, live, _ := strings.Cut(read, " ")
		sent = 0
		forge, spelled := &deskkit.GitHubForge{Token: "t", BaseURL: srv.URL}, []string{ciRepo, strings.ToUpper(ciRepo)}
		defer stubForges(t, map[string]deskkit.Forge{spelled[0]: forge, spelled[1]: forge}, nil)()
		args := []string{kind, "--max-parallel", "1"}
		for n := 1; n <= 130; n++ {
			args = append(args, flag, fmt.Sprintf("%s#%d", spelled[n%2], n)) // one repository, spelled in two ways
		}
		if live != "" { // without it the kept histories are asked about first
			args = append(args, live)
		}
		var out, errs bytes.Buffer
		code := run(args, &out, &errs)
		var env ItemEnvelope
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatal(read, err, errs.String())
		}
		if code != deskkit.ExitUnverifiable || sent != 1 || len(env.Partial) != 130 {
			t.Errorf("%s: exit %d, %d requests, %d not read", read, code, sent, len(env.Partial))
		}
		for _, p := range env.Partial {
			if !strings.Contains(p.Reason, deskkit.ForgeLimitSpentText) || p.Repo != spelled[p.Number%2] {
				t.Errorf("%s: %s#%d: %s", read, p.Repo, p.Number, p.Reason)
			}
		}
	}
}
