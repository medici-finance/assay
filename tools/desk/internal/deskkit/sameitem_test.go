package deskkit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The forge answers a request for an issue that was moved, and one for a repository that was
// renamed, with the same kind of redirect.
func TestARedirectNeverLeadsToAnotherItem(t *testing.T) {
	repo := ForgeRepo{Owner: "example-org", Name: "old"}
	const old = "/repos/example-org/old"
	reads := map[string]func(*GitHubForge) error{
		"issue":            func(g *GitHubForge) error { _, err := g.GetIssue(repo, 7); return err },
		"label history":    func(g *GitHubForge) error { _, err := g.IssueLabelHistory(repo, 7); return err },
		"change":           func(g *GitHubForge) error { _, err := g.GetPullRequest(repo, 7); return err },
		"reviews":          func(g *GitHubForge) error { _, err := g.ReviewsAtHead(repo, 7); return err },
		"changed files":    func(g *GitHubForge) error { _, err := g.ListChangedFiles(repo, 7); return err },
		"change's commits": func(g *GitHubForge) error { _, err := g.ListChangeCommits(repo, 7); return err },
	}
	for name, tc := range map[string]struct {
		renamed, item string // where the forge sends the repository, and everything about the item
		number        int
		ok            bool
	}{
		"nothing moved":                      {number: 7, ok: true},
		"the repository has a new name":      {renamed: "/repositories/1", item: "/repositories/1", number: 7, ok: true},
		"the same, by name":                  {renamed: "/repos/example-org/new", item: "/repos/example-org/new", number: 7, ok: true},
		"the item is in another repository":  {item: "/repositories/2", number: 7},
		"both":                               {renamed: "/repositories/1", item: "/repositories/2", number: 7},
		"the item has another number there":  {item: "/repositories/2", number: 9},
		"another number in the renamed one":  {renamed: "/repositories/1", item: "/repositories/1", number: 9},
		"it is sent away from issues at all": {item: "/elsewhere", number: 7},
	} {
		for read, do := range reads {
			t.Run(name+"/"+read, func(t *testing.T) {
				reached := false
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					rest, asked := strings.CutPrefix(r.URL.Path, old)
					switch {
					case asked && rest == "" && tc.renamed != "":
						http.Redirect(w, r, tc.renamed, http.StatusMovedPermanently)
					case asked && rest != "" && tc.item != "":
						http.Redirect(w, r, tc.item+strings.Replace(rest, "/7", "/"+string(rune('0'+tc.number)), 1)+"?"+r.URL.RawQuery, http.StatusMovedPermanently)
					default:
						reached = reached || rest != ""
						if strings.HasSuffix(r.URL.Path, "/7") || strings.HasSuffix(r.URL.Path, "/9") {
							_ = json.NewEncoder(w).Encode(map[string]any{"number": tc.number, "state": "open"})
							return
						}
						_, _ = w.Write([]byte(`[]`))
					}
				}))
				defer srv.Close()
				err := do(&GitHubForge{Token: "t", BaseURL: srv.URL, Client: srv.Client()})
				if tc.ok != (err == nil) || reached != tc.ok {
					t.Fatalf("answered %v, reached %v: %v", err == nil, reached, err)
				}
				if err != nil && ExitCodeOf(err) != ExitUnverifiable {
					t.Errorf("exit %d", ExitCodeOf(err))
				}
			})
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"number":8,"state":"open"}`)) }))
	defer srv.Close()
	for _, read := range []string{"issue", "change"} {
		if err := reads[read](&GitHubForge{Token: "t", BaseURL: srv.URL, Client: srv.Client()}); err == nil {
			t.Errorf("%s: number 8 was taken for number 7", read)
		}
	}
}
