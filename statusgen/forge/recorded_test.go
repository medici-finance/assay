package forge

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/forgeread"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// recorded is what deskread printed for one provider's recorded answers, and what each repository
// in it must read as. The adapters and deskread are tested against the same files.
func recorded(t *testing.T, provider string) (printed string, repos []string, want map[string][]forgeread.Issue, unread map[string]string) {
	raw, err := os.ReadFile("../../forgeread/testdata/parity/deskread-" + provider + ".json")
	if err != nil {
		t.Fatal(err)
	}
	all, err := os.ReadFile("../../forgeread/testdata/parity/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var names struct{ Repos []string }
	var of map[string]json.RawMessage
	var is struct {
		Issues      map[string][]forgeread.Issue
		Unavailable map[string]string
	}
	for _, x := range []struct {
		raw []byte
		to  any
	}{{all, &names}, {all, &of}} {
		if err := json.Unmarshal(x.raw, x.to); err != nil {
			t.Fatal(err)
		}
	}
	if err := json.Unmarshal(of[provider], &is); err != nil {
		t.Fatal(err)
	}
	if len(names.Repos) != 4 || len(is.Issues) != 2 || len(is.Unavailable) != 2 || len(is.Issues["example-org/full"]) != 2 {
		t.Fatalf("%s: the recorded files are not the four repositories they were: %+v", provider, is)
	}
	return string(raw), names.Repos, is.Issues, is.Unavailable
}

// openIssuesOf reads the open issues of one repository out of one printed answer.
func openIssuesOf(t *testing.T, repo, printed string) (map[int]*tree.Issue, string) {
	var asked []string
	said := map[string]string{"issues": printed}
	if printed == "" {
		said = nil // the read itself is refused
	}
	f := Load(context.Background(), Need{Repo: repo, OpenAll: true, Run: fake(&asked, said)})
	if !slices.Contains(asked, "deskread issues --repo "+repo+" --live") {
		t.Fatalf("asked %v", asked)
	}
	return f.Issues, f.Missing["issues"]
}

// The recorded answers of GitHub and of GitLab read here as the issues they stand for, and the
// repositories that failed or were cut off read as unread, never as empty. An answer that calls one
// thing by another name is seen.
func TestRecordedAnswersReadAsTheyStand(t *testing.T) {
	for _, provider := range []string{"github", "gitlab"} {
		printed, repos, want, unread := recorded(t, provider)
		differs := func(printed string) (out []string) {
			for _, repo := range repos {
				got, missing := openIssuesOf(t, repo, printed)
				if len(got) != len(want[repo]) {
					out = append(out, fmt.Sprintf("%s: %d issues, want %d", repo, len(got), len(want[repo])))
				}
				for _, w := range want[repo] {
					by := fact.Actor{Login: w.AuthorLogin, UID: w.AuthorID, Kind: "unknown"}
					i := got[w.Number]
					if i == nil || i.Created.IsZero() || i.Number != w.Number || i.Title != w.Title || i.State != "open" ||
						!slices.Equal(i.Labels, w.Labels) || i.Author != by || !i.Created.Equal(w.Created()) {
						out = append(out, fmt.Sprintf("%s: read %+v, want %+v", repo, i, w))
					}
				}
				why, lost := unread[repo]
				if lost != (missing != "") || why == "truncated" && !strings.Contains(missing, "PARTIAL") {
					out = append(out, fmt.Sprintf("%s: missing %q, want %q", repo, missing, why))
				}
			}
			return out
		}
		for _, d := range differs(printed) {
			t.Errorf("%s, %s", provider, d)
		}
		for _, name := range []string{"number", "title", "state", "labels", "authorLogin", "authorId", "createdAt", "partial"} {
			other := strings.ReplaceAll(printed, `"`+name+`":`, `"other":`)
			if other == printed || len(differs(other)) == 0 {
				t.Errorf("%s: nobody sees that %s is called something else", provider, name)
			}
		}
	}
}

// An empty, a full and an unread repository beside each other in one answer stay three things, and
// one that the answer does not name is unread as well.
func TestEmptyFullAndUnreadStayApart(t *testing.T) {
	printed, repos, _, _ := recorded(t, "github")
	for _, repo := range repos {
		if got, missing := openIssuesOf(t, repo, ""); len(got) != 0 || missing != "refused" {
			t.Errorf("%s: nothing was read, and it says %d issues, missing %q", repo, len(got), missing)
		}
	}
	for repo, want := range map[string]struct {
		issues []int
		reason string
	}{
		"example-org/full":  {[]int{7, 9}, ""},
		"example-org/empty": {nil, ""},
		"example-org/down":  {nil, "returned HTTP 503"},
		"example-org/other": {nil, "the producer returned no result and no reason for this repository"},
	} {
		got, missing := openIssuesOf(t, repo, printed)
		var numbers []int
		for n := range got {
			numbers = append(numbers, n)
		}
		slices.Sort(numbers)
		if !reflect.DeepEqual(numbers, want.issues) || (missing == "") != (want.reason == "") || !strings.Contains(missing, want.reason) {
			t.Errorf("%s: issues %v, missing %q", repo, numbers, missing)
		}
		later := strings.Replace(printed, `"schema": 1`, `"schema": 2`, 1)
		if got, missing := openIssuesOf(t, repo, later); later == printed || len(got) != 0 || !strings.Contains(missing, "schema 2") {
			t.Errorf("%s in a form nobody knows: %d issues, missing %q", repo, len(got), missing)
		}
	}
}
