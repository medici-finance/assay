package deskkit

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestLinkedIssues(t *testing.T) {
	const five, two = `{"number":5,"repository":{"nameWithOwner":"example/repo"}}`, `{"number":2,"repository":{"nameWithOwner":"other/place"}}`
	hub := func(n int, linked string) string {
		return fmt.Sprintf(`{"data":{"repository":{"pullRequest":{"number":%d,"closingIssuesReferences":%s}}}}`, n, linked)
	}
	both := []string{"example/repo#5", "other/place#2"}
	for name, c := range map[string]struct {
		gitlab bool
		status int
		answer string
		next   string
		want   []string // nil: an error
	}{
		"two":                    {answer: hub(6, `{"totalCount":2,"nodes":[`+five+`,`+two+`]}`), want: both},
		"none":                   {answer: hub(6, `{"totalCount":0,"nodes":[]}`), want: []string{}},
		"cut off":                {answer: hub(6, `{"totalCount":3,"nodes":[`+five+`,`+two+`]}`)},
		"one is hidden":          {answer: hub(6, `{"totalCount":2,"nodes":[`+five+`,null]}`)},
		"no number":              {answer: hub(6, `{"totalCount":1,"nodes":[{"repository":{"nameWithOwner":"example/repo"}}]}`)},
		"no repository on it":    {answer: hub(6, `{"totalCount":1,"nodes":[{"number":5}]}`)},
		"no list":                {answer: hub(6, `null`)},
		"another pull request":   {answer: hub(7, `{"totalCount":0,"nodes":[]}`)},
		"with an error":          {answer: strings.TrimSuffix(hub(6, `{"totalCount":0,"nodes":[]}`), "}") + `,"errors":[{"message":"no"}]}`},
		"no repository":          {answer: `{"data":{"repository":null}}`},
		"refused":                {status: http.StatusForbidden, answer: `{}`},
		"GitLab, two":            {gitlab: true, answer: `[{"id":1,"iid":5,"references":{"full":"example/repo#5"}},{"id":1,"iid":2,"references":{"full":"other/place#2"}}]`, want: both},
		"GitLab, none":           {gitlab: true, answer: `[]`, want: []string{}},
		"GitLab, more pages":     {gitlab: true, answer: `[{"id":1,"iid":5,"references":{"full":"example/repo#5"}}]`, next: "2"},
		"GitLab, without a name": {gitlab: true, answer: `[{"id":1,"iid":5}]`},
		"GitLab, an odd name":    {gitlab: true, answer: `[{"id":1,"iid":5,"references":{"full":"5"}}]`},
		"GitLab, one is hidden":  {gitlab: true, answer: `[null]`},
		"GitLab, refused":        {gitlab: true, status: http.StatusForbidden, answer: `{}`},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				asked, _ := io.ReadAll(r.Body)
				var in struct {
					Query     string
					Variables struct {
						Owner, Name string
						Number      int
					}
				}
				_ = json.Unmarshal(asked, &in)
				if c.gitlab {
					if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/merge_requests/6/closes_issues") {
						t.Errorf("%s %s", r.Method, r.URL)
					}
				} else if v := in.Variables; r.URL.Path != "/graphql" || !strings.HasPrefix(in.Query, "query(") || v.Owner+"/"+v.Name != "example/repo" || v.Number != 6 {
					t.Errorf("%s %s", r.URL, asked)
				}
				w.Header().Set("Content-Type", "application/json")
				if c.next != "" {
					w.Header().Set("X-Next-Page", c.next)
				}
				w.WriteHeader(max(c.status, http.StatusOK))
				_, _ = io.WriteString(w, c.answer)
			}))
			defer srv.Close()
			var f Forge = &GitHubForge{Token: "fixture", BaseURL: srv.URL, onlyRepo: "example/repo"}
			if c.gitlab {
				f = &GitLabForge{Token: "fixture", BaseURL: srv.URL, onlyRepo: "example/repo"}
			}
			got, err := LinkedIssues(ReadOnly(OutboundChecked(f, "worker")), ForgeRepo{Owner: "example", Name: "repo"}, 6)
			if (err != nil) != (c.want == nil) || !slices.Equal(got, c.want) || err != nil && ExitCodeOf(err) != ExitUnverifiable {
				t.Errorf("%v, %v", got, err)
			}
			calls = 0
			if _, err := LinkedIssues(f, ForgeRepo{Owner: "other", Name: "repo"}, 6); err == nil || calls != 0 {
				t.Errorf("another repository: %v, %d calls", err, calls)
			}
			if _, err := LinkedIssues(struct{ Forge }{f}, ForgeRepo{Owner: "example", Name: "repo"}, 6); err == nil || calls != 0 {
				t.Errorf("an unknown wrapper: %v, %d calls", err, calls)
			}
		})
	}
}
