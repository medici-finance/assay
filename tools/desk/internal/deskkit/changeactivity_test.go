package deskkit

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// headsForge answers CompareHeads, every head as many commits behind as its branch's name says, and
// keeps how many heads each query asked for. answer, when it is set, takes the place of that.
func headsForge(t *testing.T, answer func(asked int) (status int, body string)) (*GitHubForge, *[]int) {
	t.Helper()
	var asked []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Query     string
			Variables map[string]any
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || r.URL.Path != "/graphql" || in.Variables["base"] != "refs/heads/main" || !strings.Contains(in.Query, "headTarget{oid}") {
			t.Errorf("another request: %s %v", r.URL.Path, in.Variables)
		}
		ref := map[string]any{}
		for i := 0; in.Variables[fmt.Sprintf("use%d", i)] == true; i++ {
			var behind int
			_, _ = fmt.Sscanf(in.Variables[fmt.Sprintf("h%d", i)].(string), "b%d", &behind)
			ref[fmt.Sprintf("a%d", i)] = map[string]any{"status": "BEHIND", "aheadBy": 0, "behindBy": behind, "headTarget": map[string]any{"oid": fmt.Sprintf("%040x", behind)}}
		}
		asked = append(asked, len(ref))
		w.Header().Set("Content-Type", "application/json")
		if answer != nil {
			if status, body := answer(len(ref)); status != 0 {
				w.WriteHeader(status)
				_, _ = fmt.Fprint(w, body)
				return
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": map[string]any{"nameWithOwner": "example/repo", "ref": ref}}})
	}))
	t.Cleanup(srv.Close)
	return &GitHubForge{Token: "fixture", BaseURL: srv.URL, onlyRepo: "example/repo"}, &asked
}

func someHeads(n int) (out []BranchHead) {
	for i := 1; i <= n; i++ {
		out = append(out, BranchHead{Branch: fmt.Sprintf("b%d", i), SHA: fmt.Sprintf("%040x", i)})
	}
	return out
}

func TestCompareHeads(t *testing.T) {
	repo := ForgeRepo{Owner: "example", Name: "repo"}
	timeout := `{"data":{"repository":null},"errors":[{"message":"Something went wrong while executing your query."}]}`
	for name, c := range map[string]struct {
		heads  int
		answer func(asked int) (int, string)
		got    int
		asked  []int
		err    bool
	}{
		"all":                     {60, nil, 60, []int{25, 25, 10}, false},
		"one alone is not shared": {1, nil, 0, nil, false},
		"none":                    {0, nil, 0, nil, false},
		"too much is halved":      {25, func(n int) (int, string) { return map[bool]int{true: 200}[n > 12], timeout }, 25, []int{25, 12, 13, 6, 7}, false},
		"never answered":          {60, func(int) (int, string) { return 502, "{}" }, 0, []int{25, 12, 13, 6, 6, 6, 7, 3, 4}, false},
		"refused":                 {60, func(int) (int, string) { return 403, `{"message":"Resource not accessible by integration"}` }, 0, []int{25}, false},
		"the limit for both":      {60, func(int) (int, string) { return 403, `{"message":"You have exceeded a secondary rate limit."}` }, 0, []int{25}, true},
		"the limit in an answer": {60, func(int) (int, string) {
			return 200, `{"data":null,"errors":[{"type":"RATE_LIMITED","message":"wait"}]}`
		}, 0, []int{25}, true},
		"the allowance for queries": {60, func(int) (int, string) { return 403, `{"message":"API rate limit exceeded for installation."}` }, 0, []int{25}, false},
	} {
		t.Run(name, func(t *testing.T) {
			g, asked := headsForge(t, c.answer)
			got, err := CompareHeads(ReadOnly(OutboundChecked(g, "worker")), repo, "main", someHeads(c.heads))
			if (err != nil) != c.err || len(got) != c.got || !slices.Equal(*asked, c.asked) {
				t.Fatalf("%d heads, asked %v, %v; want %d, %v", len(got), *asked, err, c.got, c.asked)
			}
			for i := 1; i <= c.got; i++ {
				if r := got[fmt.Sprintf("%040x", i)]; r.BehindBy != i || r.Status != "behind" {
					t.Errorf("head %d: %+v", i, r)
				}
			}
		})
	}
}

// A shared read serves the repository its credential is for, and no wrapper that it does not know.
func TestChangeActivityScope(t *testing.T) {
	g, asked := headsForge(t, nil)
	repo, other := ForgeRepo{Owner: "example", Name: "repo"}, ForgeRepo{Owner: "example", Name: "other"}
	type guard struct{ Forge }
	lab := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { t.Errorf("asked GitLab: %s", r.URL) }))
	defer lab.Close()
	for name, f := range map[string]Forge{"a wrapper": guard{g}, "GitLab": &GitLabForge{Token: "fixture", BaseURL: lab.URL}} {
		if got := ReadChangeActivity(f, repo, []int{1, 2}); got != nil {
			t.Errorf("%s: activity %v", name, got)
		}
		if got, err := CompareHeads(f, repo, "main", someHeads(3)); got != nil || err != nil {
			t.Errorf("%s: compares %v, %v", name, got, err)
		}
	}
	if got, err := CompareHeads(g, other, "main", someHeads(3)); got != nil || err != nil {
		t.Errorf("another repository: %v, %v", got, err)
	}
	for n, read := range ReadChangeActivity(g, other, []int{1, 2}) {
		if read.Err == nil {
			t.Errorf("another repository: #%d %+v", n, read)
		}
	}
	many := make([]int, BatchSize(ItemChangeActivity)+1)
	for i := range many {
		many[i] = i + 1
	}
	for _, numbers := range [][]int{many, {0, 1}, {-1, 1}, {1, 1 << 31}} {
		if got := ReadItems(g, repo, ItemChangeActivity, numbers); len(got) != len(numbers) {
			t.Errorf("%d numbers, %d answers", len(numbers), len(got))
		} else {
			for n, read := range got {
				if read.Err == nil {
					t.Errorf("%d numbers: #%d was read", len(numbers), n)
				}
			}
		}
	}
	if len(*asked) != 0 {
		t.Errorf("asked %v", *asked)
	}
}

// The word of a comparison and its counts have to agree.
func TestCompareAddsUp(t *testing.T) {
	for _, c := range []struct {
		status        string
		ahead, behind int
		want          bool
	}{
		{"IDENTICAL", 0, 0, true}, {"IDENTICAL", 1, 0, false}, {"IDENTICAL", 0, 1, false},
		{"AHEAD", 2, 0, true}, {"AHEAD", 2, 1, false}, {"AHEAD", 0, 0, false},
		{"BEHIND", 0, 2, true}, {"BEHIND", 1, 2, false}, {"BEHIND", 0, 0, false},
		{"DIVERGED", 1, 1, true}, {"DIVERGED", 0, 1, false}, {"DIVERGED", 1, 0, false},
		{"", 0, 0, false}, {"behind", 0, 1, false},
	} {
		if got := compareAddsUp(c.status, c.ahead, c.behind); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

// ReadCommitInfo is GetCommit without the files: one request for a commit that has many.
func TestReadCommitInfo(t *testing.T) {
	sha := strings.Repeat("a", 40)
	said := sha
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		w.Header().Set("Link", `<http://next>; rel="next"`)
		_, _ = fmt.Fprintf(w, `{"sha":%q,"files":[{"filename":"a"}],"parents":[],"author":{"login":"ada"},"committer":{"login":"web-flow"},"commit":{"message":"m","committer":{"date":"2026-08-01T00:00:00Z"}}}`, said)
	}))
	defer srv.Close()
	repo := ForgeRepo{Owner: "example", Name: "repo"}
	f := ReadOnly(OutboundChecked(&GitHubForge{Token: "fixture", BaseURL: srv.URL}, "worker"))
	c, err := ReadCommitInfo(f, repo, sha)
	if err != nil || c.SHA != sha || c.CommittedDate != "2026-08-01T00:00:00Z" || c.CommitterLogin != "web-flow" || c.AuthorLogin != "ada" || c.Files != nil || c.FilesComplete {
		t.Errorf("%+v, %v", c, err)
	}
	if len(asked) != 1 || asked[0] != "/repos/example/repo/commits/"+sha+"?per_page=1" {
		t.Errorf("asked %v", asked)
	}
	said = strings.Repeat("b", 40)
	if c, err := ReadCommitInfo(f, repo, sha); err == nil {
		t.Errorf("another commit: %+v", c)
	}
	if _, err := ReadCommitInfo(f, repo, " "); err == nil || len(asked) != 2 {
		t.Errorf("no commit: %v, asked %v", err, asked)
	}
}

// After the forge says that its limit is used up, no further group is asked for.
func TestReadChangeActivityStopsAtTheLimit(t *testing.T) {
	sent := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sent++
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	var numbers []int
	for n := range 120 {
		numbers = append(numbers, n+1)
	}
	got := ReadChangeActivity(&GitHubForge{Token: "fixture", BaseURL: srv.URL}, ForgeRepo{Owner: "example", Name: "repo"}, numbers)
	if sent != 1 || len(got) != len(numbers) {
		t.Fatalf("%d requests, %d answers", sent, len(got))
	}
	for n, read := range got {
		if !ForgeLimitSpent(read.Err) {
			t.Fatalf("#%d: %v", n, read.Err)
		}
	}
}

// A head without its date is not in the answer, and the replies beside it are.
func TestChangeActivityHeadWithoutDate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"data":{"repository":{"nameWithOwner":"example/repo","a0":{"number":7,"repository":{"nameWithOwner":"example/repo"},
			"head":{"pageInfo":{"hasNextPage":false},"nodes":[{"commit":{"oid":"%040x","signature":null,"author":{"email":"a","user":{"login":"ada","databaseId":1,"__typename":"User"}},"committer":{"email":"a","user":{"login":"ada","databaseId":1,"__typename":"User"}}}}]},
			"comments":{"pageInfo":{"hasNextPage":false},"nodes":[{"createdAt":"2026-08-01T00:00:00Z","author":null}]}}}}}`, 7)
	}))
	defer srv.Close()
	got := ReadChangeActivity(&GitHubForge{Token: "fixture", BaseURL: srv.URL}, ForgeRepo{Owner: "example", Name: "repo"}, []int{7})[7]
	if got.Err != nil || got.Head != nil || got.Failed[ItemChangeHead] == nil || got.Failed[ItemChangeReplies] != nil || len(got.Comments) != 1 {
		t.Errorf("%+v", got)
	}
}

// What a limit says is in its words, not in its status or in digits of a name.
func TestLimitIn(t *testing.T) {
	const allowance = "API rate limit exceeded for installation ID 14291."
	for _, c := range []struct {
		err       error
		hit, wait bool
	}{
		{nil, false, false},
		{errors.New("unavailable"), false, false},
		{errors.New(allowance), true, false},
		{errors.New("RATE_LIMITED " + allowance), true, false},
		{errors.New("RATE_LIMITED"), true, true},
		{errors.New("You have exceeded a secondary rate limit."), true, true},
		{errors.New("abuse detection mechanism"), true, true},
		{&ForgeAPIError{Status: 403, Path: "/graphql", Message: allowance, RateLimited: true}, true, false},
		{&ForgeAPIError{Status: 429, Path: "/x", Message: allowance}, true, false},
		{&ForgeAPIError{Status: 429, Path: "/x"}, true, true},
		{&ForgeAPIError{Status: 403, Path: "/x", Message: allowance + "\nsecondary rate limit"}, true, true},
		{&ForgeAPIError{Status: 403, Path: "/x", Message: "denied"}, false, false},
	} {
		if hit, wait := LimitIn(c.err); hit != c.hit || wait != c.wait {
			t.Errorf("%v: %v, %v", c.err, hit, wait)
		}
	}
}

// Every error of an answer counts, and the word to wait goes before an allowance, in both orders.
func TestChangeActivityHearsTheWordToWait(t *testing.T) {
	const allowance, wait = `{"type":"RATE_LIMITED","message":"API rate limit exceeded."}`, `{"message":"You have exceeded a secondary rate limit."}`
	repo := ForgeRepo{Owner: "example", Name: "repo"}
	for errs, want := range map[string]bool{
		allowance + "," + wait: true, wait + "," + allowance: true, `{"message":"unavailable"},` + wait: true, allowance: false,
	} {
		g, asked := headsForge(t, func(int) (int, string) { return 200, `{"data":{"repository":null},"errors":[` + errs + `]}` })
		if _, err := CompareHeads(g, repo, "main", someHeads(60)); (err != nil) != want || len(*asked) != 1 {
			t.Errorf("compares, %s: %v, asked %v", errs, err, *asked)
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"data":{"repository":null},"errors":[`+errs+`]}`)
		}))
		for n, read := range ReadChangeActivity(&GitHubForge{Token: "fixture", BaseURL: srv.URL}, repo, []int{1, 2}) {
			if hit, got := LimitIn(read.Err); !hit || got != want {
				t.Errorf("activity, %s: #%d %v", errs, n, read.Err)
			}
		}
		srv.Close()
	}
}
