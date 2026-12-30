package deskkit

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// An empty repository frees whoever asks for the changes of a file, so both forges have to say it twice.
func TestEmptyRepository(t *testing.T) {
	const said = `{"message":"Git Repository is empty.","status":"409"}`
	yes := func(v string) string { return `{"data":{"repository":{"isEmpty":` + v + `}}}` }
	type answer struct {
		status int
		body   string
	}
	type want string
	const empty, none, failed want = "empty", "no change", "could not be read"
	for name, c := range map[string]struct {
		gitlab        bool
		first, second answer
		want          want
	}{
		"empty":                          {false, answer{409, said}, answer{200, yes("true")}, empty},
		"another 409":                    {false, answer{409, `{"message":"Git Repository is unavailable."}`}, answer{200, yes("true")}, failed},
		"409 without a message":          {false, answer{409, ``}, answer{200, yes("true")}, failed},
		"409 that quotes it":             {false, answer{409, `{"message":"Conflict: Git Repository is empty"}`}, answer{200, yes("true")}, failed},
		"404 with that message":          {false, answer{404, said}, answer{200, yes("true")}, failed},
		"403":                            {false, answer{403, `{"message":"Forbidden"}`}, answer{200, yes("true")}, failed},
		"500":                            {false, answer{500, said}, answer{200, yes("true")}, failed},
		"not empty after all":            {false, answer{409, said}, answer{200, yes("false")}, failed},
		"no second answer":               {false, answer{409, said}, answer{502, ``}, failed},
		"half a second answer":           {false, answer{409, said}, answer{200, `{"data":{"repository":{"isEmpty":true`}, failed},
		"second answer names nothing":    {false, answer{409, said}, answer{200, `{"data":{"repository":null}}`}, failed},
		"second answer with an error":    {false, answer{409, said}, answer{200, `{"data":{"repository":{"isEmpty":true}},"errors":[{"message":"no"}]}`}, failed},
		"no change of the folder":        {false, answer{200, `[]`}, answer{200, yes("true")}, none},
		"GitLab: empty":                  {true, answer{200, `[]`}, answer{200, `[]`}, empty},
		"GitLab: empty, by 404":          {true, answer{404, `{"message":"404 Tree Not Found"}`}, answer{200, `[]`}, empty},
		"GitLab: no change":              {true, answer{200, `[]`}, answer{200, `[{"name":"main"}]`}, none},
		"GitLab: no such project":        {true, answer{404, `{"message":"404 Project Not Found"}`}, answer{404, `{"message":"404 Project Not Found"}`}, failed},
		"GitLab: 404 with a branch":      {true, answer{404, `{"message":"404 Not Found"}`}, answer{200, `[{"name":"side"}]`}, failed},
		"GitLab: 403":                    {true, answer{403, `{"message":"403 Forbidden"}`}, answer{200, `[]`}, failed},
		"GitLab: 409":                    {true, answer{409, said}, answer{200, `[]`}, failed},
		"GitLab: branches unread":        {true, answer{404, `{}`}, answer{403, `{}`}, failed},
		"GitLab: branches say null":      {true, answer{404, `{}`}, answer{200, `null`}, failed},
		"GitLab: branches cut off":       {true, answer{404, `{}`}, answer{200, `[`}, failed},
		"GitLab: no change, and no more": {true, answer{200, `[]`}, answer{403, `{}`}, none},
	} {
		t.Run(name, func(t *testing.T) {
			var asked []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				a := c.first
				if strings.HasSuffix(r.URL.Path, "/graphql") || strings.HasSuffix(r.URL.Path, "/repository/branches") {
					a = c.second
				} else if !strings.HasSuffix(r.URL.Path, "/commits") {
					t.Errorf("unexpected: %s %s", r.Method, r.URL)
				}
				asked = append(asked, r.URL.Path)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(a.status)
				_, _ = fmt.Fprint(w, a.body)
			}))
			defer srv.Close()
			var f Forge = &GitHubForge{Token: "test-injected-token-0000", BaseURL: srv.URL, Client: srv.Client()}
			if c.gitlab {
				f = &GitLabForge{Token: "test-injected-token-0000", BaseURL: srv.URL, Client: srv.Client()}
			}
			commits, err := f.ListFileCommits(ForgeRepo{Owner: "example-org", Name: "app"}, "main", "docs/orders", 1)
			got := failed
			if IsForgeEmptyRepo(err) {
				got = empty
			} else if err == nil {
				got = none
			}
			if got != c.want || len(commits) > 0 {
				t.Errorf("%s, want %s (%v, asked %v)", got, c.want, err, asked)
			}
		})
	}
}
