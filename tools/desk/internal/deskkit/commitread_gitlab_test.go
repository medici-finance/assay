package deskkit

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type gitlabCommits struct {
	*httptest.Server
	commit map[string]any
	pages  [][]any // one list of merge requests for each page
	mute   bool    // no word on whether a page follows
	status map[string]int
	sent   int
}

func newGitlabCommits(t *testing.T, sha string) *gitlabCommits {
	h := &gitlabCommits{commit: map[string]any{"id": sha, "project_id": 1, "author_email": "ada@example.test", "committer_email": glVerifierSA}, pages: [][]any{{}}, status: map[string]int{}}
	users := map[string]map[string]any{"/api/v4/users/7": {"id": 7, "username": "ada", "public_email": "ada@example.test"}, "/api/v4/users/5001": {"id": 5001, "username": "the-verifier"}}
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.sent++
		w.Header().Set("Content-Type", "application/json")
		at := strings.TrimPrefix(r.URL.Path, "/api/v4/projects/example-org/alpha")
		if s := h.status[at]; s != 0 {
			w.WriteHeader(s)
			return
		}
		var out any
		switch {
		case at == "/repository/commits/"+sha:
			out = h.commit
		case at == "/repository/commits/"+sha+"/merge_requests":
			page := 1
			_, _ = fmt.Sscan(r.URL.Query().Get("page"), &page)
			if page < len(h.pages) {
				w.Header().Set("X-Next-Page", fmt.Sprint(page+1))
			} else if !h.mute {
				w.Header().Set("X-Next-Page", "")
			}
			out = h.pages[page-1]
		case at == "/merge_requests":
			out = []any{}
		case at == "/merge_requests/3/commits":
			out = []any{h.commit}
		case r.URL.Path == "/api/v4/users":
			out = []any{}
			if r.URL.Query().Get("search") == "ada@example.test" {
				out = []any{users["/api/v4/users/7"]}
			}
		case users[r.URL.Path] != nil:
			out = users[r.URL.Path]
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(h.Close)
	return h
}

func TestReadCommitsOnGitLab(t *testing.T) {
	glRoster(t, map[string]string{EnvGitLabSessionEmails: glVerifierSA, EnvGitLabRoleEmails: "verifier=" + glVerifierSA})
	sha, other := strings.Repeat("a", 40), strings.Repeat("b", 40)
	mr := func(change ...any) map[string]any {
		m := map[string]any{"iid": 3, "state": "opened", "target_project_id": 1, "author": map[string]any{"id": 7, "username": "ada"}}
		for i := 0; i < len(change); i += 2 {
			m[change[i].(string)] = change[i+1]
		}
		return m
	}
	many := make([]any, gitlabPerPage)
	for i := range many {
		many[i] = mr("iid", i+1)
	}
	endless := make([][]any, gitlabMaxCommitMRs+1)
	for i := range endless {
		endless[i] = []any{mr()}
	}
	at := "/repository/commits/" + sha
	for name, c := range map[string]struct {
		pages  [][]any
		mute   bool
		commit map[string]any
		status map[string]int
		n      int    // how many changes are read; -1: the commit was not read
		merge  string // the merge commit of the first
	}{
		"open":                       {pages: [][]any{{mr()}}, n: 1},
		"an open one's trial merge":  {pages: [][]any{{mr("merge_commit_sha", other)}}, n: 1},
		"merged":                     {pages: [][]any{{mr("state", "merged", "merge_commit_sha", other)}}, n: 1, merge: other},
		"a squash under a merge":     {pages: [][]any{{mr("state", "merged", "merge_commit_sha", other, "squash_commit_sha", sha)}}, n: 1, merge: sha},
		"a part of a squash":         {pages: [][]any{{mr("state", "merged", "squash_commit_sha", other)}}, n: 1, merge: other},
		"on two pages":               {pages: [][]any{many, {mr("iid", 101)}}, n: 101},
		"on none":                    {n: 0},
		"on none that may be seen":   {status: map[string]int{"/merge_requests": 403}, n: -1},
		"no end":                     {pages: endless, n: -1},
		"a full page and no word":    {pages: [][]any{many}, mute: true, n: -1},
		"a bad second page":          {pages: [][]any{many, {mr("iid", 0)}}, n: -1},
		"no list":                    {pages: [][]any{nil}, n: -1},
		"list refused":               {status: map[string]int{at + "/merge_requests": 403}, n: -1},
		"commit unknown":             {status: map[string]int{at: 404}, n: -1},
		"another commit":             {commit: map[string]any{"id": other}, n: -1},
		"a commit of no project":     {commit: map[string]any{"project_id": 0}, n: -1},
		"of another project":         {pages: [][]any{{mr("target_project_id", 2)}}, n: -1},
		"of an unnamed project":      {pages: [][]any{{mr("target_project_id", nil)}}, n: -1},
		"one is of another project":  {pages: [][]any{{mr(), mr("iid", 4, "target_project_id", 2)}}, n: -1},
		"an entry that is null":      {pages: [][]any{{nil}}, n: -1},
		"nobody opened it":           {pages: [][]any{{mr("author", nil)}}, n: -1},
		"an opener without an id":    {pages: [][]any{{mr("author", map[string]any{"username": "ada"})}}, n: -1},
		"a deleted opener":           {pages: [][]any{{mr("author", map[string]any{"id": 9, "username": "ghost"})}}, n: -1},
		"an import":                  {pages: [][]any{{mr("imported", true)}}, n: -1},
		"an unknown state":           {pages: [][]any{{mr("state", "queued")}}, n: -1},
		"a merge that is stuck":      {pages: [][]any{{mr("state", "locked", "squash_commit_sha", sha)}}, n: -1},
		"a merge that runs":          {pages: [][]any{{mr("state", "locked")}}, n: -1},
		"closed":                     {pages: [][]any{{mr("state", "closed")}}, n: 1},
		"closed, yet merged by it":   {pages: [][]any{{mr("state", "closed", "squash_commit_sha", sha)}}, n: -1},
		"a merge commit cut short":   {pages: [][]any{{mr("state", "merged", "merge_commit_sha", "0123abc")}}, n: -1},
		"merged and nobody says how": {pages: [][]any{{mr("state", "merged")}}, n: 1},
	} {
		t.Run(name, func(t *testing.T) {
			h := newGitlabCommits(t, sha)
			if c.pages != nil {
				h.pages = c.pages
			}
			h.mute = c.mute
			maps.Copy(h.commit, c.commit)
			maps.Copy(h.status, c.status)
			got := ReadCommits(&GitLabForge{Token: "t", BaseURL: h.URL}, ForgeRepo{Owner: "example-org", Name: "alpha"}, []string{sha}, 2)[0]
			if c.n < 0 {
				if got.Err == nil || ExitCodeOf(got.Err) != ExitUnverifiable || got.Changes != nil {
					t.Fatalf("%+v", got)
				}
				return
			}
			if got.Err != nil || got.Changes == nil || len(got.Changes) != c.n || got.Verified != nil || got.Reason != gitlabNoSignature {
				t.Fatalf("%+v", got)
			}
			if got.SHA != sha || got.Author != (Account{Login: "ada", ID: 7}) || got.Committer != (Account{Login: "the-verifier", ID: 5001}) {
				t.Errorf("made by %+v", got.CommitAccounts)
			}
			if c.n > 0 && (got.Changes[0].MergeCommitSHA != c.merge || got.Changes[0].Author != (Account{Login: "ada", ID: 7})) {
				t.Errorf("%+v", got.Changes[0])
			}
		})
	}
}

func TestTypedAccountOnGitLab(t *testing.T) {
	glRoster(t, map[string]string{EnvGitLabSessionEmails: glVerifierSA, EnvGitLabRoleEmails: "verifier=" + glVerifierSA})
	h := newGitlabCommits(t, strings.Repeat("a", 40))
	f := &GitLabForge{Token: "t", BaseURL: h.URL}
	cl, err := f.client()
	if err != nil {
		t.Fatal(err)
	}
	for address, id := range map[string]int64{
		glVerifierSA: 5001, strings.ToUpper(glVerifierSA): 5001, "ada@example.test": 7, "": 0, "ada": 0, "eve@example.test": 0,
		"7-any-name@users.noreply.127.0.0.1": 7, "7-ada@users.noreply.example.test": 0, "8-ada@users.noreply.127.0.0.1": 0,
	} {
		if got := f.typedAccount(cl, address); got.ID != id || (got.Login == "") != (id == 0) || got.Login == "any-name" {
			t.Errorf("%q: %+v", address, got)
		}
	}
	h.commit["author_email"] = "eve@example.test"
	list, err := f.ListChangeCommits(ForgeRepo{Owner: "example-org", Name: "alpha"}, 3)
	if err != nil || !list.Complete || len(list.Commits) != 1 || list.Commits[0].Author.ID != 0 || list.Commits[0].Committer.ID != 5001 || list.Commits[0].Verified != nil {
		t.Errorf("%+v, %v", list, err)
	}
}

func TestReadCommitsOnGitLabServesOneRepository(t *testing.T) {
	h := newGitlabCommits(t, strings.Repeat("a", 40))
	f := &GitLabForge{Token: "t", BaseURL: h.URL, onlyRepo: "example-org/beta"}
	if got := ReadCommits(f, ForgeRepo{Owner: "example-org", Name: "alpha"}, []string{strings.Repeat("a", 40)}, 1)[0]; ExitCodeOf(got.Err) != ExitRefused || h.sent != 0 {
		t.Errorf("%v after %d requests", got.Err, h.sent)
	}
}
