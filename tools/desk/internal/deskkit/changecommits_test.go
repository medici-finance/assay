package deskkit

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A list of commits or changes in which an entry names nothing is no answer: whoever reads it would
// take it for the whole list.
func TestAnEntryWithoutItsNameIsNoAnswer(t *testing.T) {
	repo := ForgeRepo{Owner: "example-org", Name: "alpha"}
	sha := strings.Repeat("a", 40)
	forges := map[string]func(url string) Forge{
		"github": func(url string) Forge { return &GitHubForge{Token: "t", BaseURL: url} },
		"gitlab": func(url string) Forge { return &GitLabForge{Token: "t", BaseURL: url} },
	}
	for kind, read := range map[string]func(Forge) error{
		"github commits": func(f Forge) error { _, err := f.ListChangeCommits(repo, 7); return err },
		"github changes": func(f Forge) error { _, err := f.ListCommitChanges(repo, sha); return err },
		"gitlab commits": func(f Forge) error { _, err := f.ListChangeCommits(repo, 7); return err },
		"gitlab changes": func(f Forge) error { _, err := f.ListCommitChanges(repo, sha); return err },
	} {
		commit := map[string]string{"github commits": `{"sha":"` + sha + `"}`, "gitlab commits": `{"id":"` + sha + `"}`,
			"github changes": `{"number":3}`, "gitlab changes": `{"iid":3}`}[kind]
		for entry, ok := range map[string]bool{
			commit: true,
			`{}`:   false,
			strings.Replace(strings.Replace(commit, sha, "", 1), "3", "0", 1):        false,
			strings.Replace(strings.Replace(commit, sha, "0123abc", 1), "3", "0", 1): false,
		} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if strings.HasSuffix(r.URL.Path, "/pulls/7") {
					_, _ = io.WriteString(w, `{"number":7,"commits":1}`)
					return
				}
				_, _ = io.WriteString(w, "["+entry+"]")
			}))
			if err := read(forges[kind[:6]](srv.URL)); (err == nil) != ok || err != nil && ExitCodeOf(err) != ExitUnverifiable {
				t.Errorf("%s with %s: %v", kind, entry, err)
			}
			srv.Close()
		}
	}
}

func TestTheCommitsOfAnotherChange(t *testing.T) {
	one, two := strings.Repeat("a", 40), strings.Repeat("b", 40)
	for name, tc := range map[string]struct {
		number, commits string
		read, complete  bool
	}{
		"the change asked for": {"7", one + " " + two, true, true},
		"another change":       {"99", one + " " + two, false, false},
		"no number":            {"0", one + " " + two, false, false},
		"one commit twice":     {"7", one + " " + one, true, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/commits") {
				_, _ = io.WriteString(w, `[{"sha":"`+strings.Replace(tc.commits, " ", `"},{"sha":"`, 1)+`"}]`)
				return
			}
			_, _ = io.WriteString(w, `{"commits":2,"number":`+tc.number+`}`)
		}))
		got, err := (&GitHubForge{Token: "t", BaseURL: srv.URL}).ListChangeCommits(ForgeRepo{Owner: "example-org", Name: "alpha"}, 7)
		srv.Close()
		if (err == nil) != tc.read || err == nil && got.Complete != tc.complete {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}
