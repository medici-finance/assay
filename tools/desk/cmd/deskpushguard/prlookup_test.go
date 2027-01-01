package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// guardBranch runs the guard for a push of branch to url. The fake gh answers state, or the list
// nodes when that is not empty. It returns the exit code, the messages and gh's arguments per call.
func guardBranch(t *testing.T, branch, url, state, nodes string) (int, string, [][]string) {
	t.Helper()
	withFakeGH(t)
	t.Chdir(t.TempDir()) // the checks of the commits are not the matter here, and slow in a large checkout
	log := filepath.Join(t.TempDir(), "args")
	t.Setenv("FAKEGH_ARGS", log)
	t.Setenv("FAKEGH_STATE", state)
	t.Setenv("FAKEGH_NODES", nodes)
	var stderr strings.Builder
	rc := run([]string{"origin", url}, stdinString("refs/heads/"+branch+" x refs/heads/"+branch+" y\n"), &stderr)
	b, err := os.ReadFile(log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var calls [][]string
	for d := json.NewDecoder(strings.NewReader(string(b))); d.More(); {
		var args []string
		if err := d.Decode(&args); err != nil {
			t.Fatal(err)
		}
		calls = append(calls, args)
	}
	return rc, stderr.String(), calls
}

const trackerURL = "https://github.com/example-org/tracker.git"

// GitHub refuses the request with HTTP 200 and only a message. `gh pr view` says "no pull requests
// found" for that, and a push to a branch that may be merged went through without a word.
func TestRefusedLookupIsNotNoPR(t *testing.T) {
	rc, out, calls := guardBranch(t, "test-branch", trackerURL, "REFUSED", "")
	if rc != deskkit.ExitOK {
		t.Errorf("rc = %d, want %d: a lookup that failed still allows the push", rc, deskkit.ExitOK)
	}
	for _, want := range []string{"LOOKUP-FAILED for test-branch", "NOT a pass", "secondary rate limit"} {
		if !strings.Contains(out, want) {
			t.Errorf("the notice lacks %q:\n%s", want, out)
		}
	}
	if len(calls) != 1 {
		t.Errorf("%d requests, want 1: %q", len(calls), calls)
	}
	entries, err := deskkit.LoadEntries()
	if err != nil {
		t.Fatal(err)
	}
	audited := false
	for _, e := range entries {
		audited = audited || e.Result == deskkit.ResultUnwritten && strings.Contains(e.Detail, "PR lookup failed (could-not-check)")
	}
	if !audited {
		t.Errorf("the refused lookup is not in the audit log as could-not-check: %+v", entries)
	}
}

// With none, one or several pull requests on the branch the guard judges the one that
// `gh pr view <branch>` shows, and asks once. The lists are as GitHub sends them, newest first.
func TestJudgesThePRThatGHShows(t *testing.T) {
	for _, c := range []struct{ name, branch, nodes, refused string }{
		{"none", "b", `[]`, ""},
		{"one open", "b", `[{"number":5,"state":"OPEN"}]`, ""},
		{"one merged", "b", `[{"number":5,"state":"MERGED"}]`, "PR #5 for b is MERGED"},
		{"one closed", "b", `[{"number":5,"state":"CLOSED"}]`, "PR #5 for b is CLOSED"},
		{"an open one before a newer merged one", "b",
			`[{"number":9,"state":"MERGED"},{"number":5,"state":"OPEN"}]`, ""},
		{"the newest of several that are not open", "b",
			`[{"number":9,"state":"CLOSED"},{"number":5,"state":"MERGED"}]`, "PR #9 for b is CLOSED"},
		{"only one from a fork", "b",
			`[{"number":9,"state":"MERGED","isCrossRepository":true}]`, ""},
		{"an open one from a fork hides nothing", "b",
			`[{"number":9,"state":"OPEN","isCrossRepository":true},{"number":5,"state":"MERGED"}]`, "PR #5 for b is MERGED"},
		{"an old one of the default branch", "main", `[{"number":5,"state":"MERGED"}]`, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			rc, out, calls := guardBranch(t, c.branch, trackerURL, "", c.nodes)
			if want := c.refused != ""; (rc == deskkit.ExitRefused) != want || !want && rc != deskkit.ExitOK {
				t.Errorf("rc = %d, want a refusal: %v\n%s", rc, want, out)
			}
			if !strings.Contains(out, c.refused) {
				t.Errorf("the refusal does not say %q:\n%s", c.refused, out)
			}
			if strings.Contains(out, "LOOKUP-FAILED") {
				t.Errorf("a lookup that GitHub answered is reported as failed:\n%s", out)
			}
			if len(calls) != 1 {
				t.Errorf("%d requests, want 1: %q", len(calls), calls)
			}
		})
	}
}

// A branch name reaches GitHub as it is, whatever is in it. A name of digits is a branch too:
// `gh pr view 123` showed pull request 123, whatever branch that was of.
func TestBranchNameIsSentAsItIs(t *testing.T) {
	for _, branch := range []string{"fix/issue-108", "a/b/c.d", "x=1&y#2%20+z", `q"uo'te$(id)`, "{owner}-{branch}", "@me", "größe/日本", "123", "#123"} {
		t.Run(branch, func(t *testing.T) {
			rc, out, calls := guardBranch(t, branch, trackerURL, "MERGED", "")
			if rc != deskkit.ExitRefused {
				t.Errorf("rc = %d, want %d:\n%s", rc, deskkit.ExitRefused, out)
			}
			want := [][]string{{"api", "graphql", "-f", "owner=example-org", "-f", "repo=tracker", "-f", "branch=" + branch, "-f", "query=" + prQuery}}
			if !reflect.DeepEqual(calls, want) {
				t.Errorf("gh was asked %q, want %q", calls, want)
			}
		})
	}
}

// What `gh --repo` took is still taken: a host in front, and nothing else than that.
func TestRepositoryNameForms(t *testing.T) {
	args, err := prQueryArgs("ghe.example.com/o/r", "b")
	if err != nil || !reflect.DeepEqual(args[:8], []string{"api", "graphql", "--hostname", "ghe.example.com", "-f", "owner=o", "-f", "repo=r"}) {
		t.Errorf("with a host: %q, %v", args, err)
	}
	for _, repo := range []string{"", "r", "/r", "o/", "/o/r", "a/b/c/d"} {
		if args, err := prQueryArgs(repo, "b"); err == nil {
			t.Errorf("%q is taken as a repository: %q", repo, args)
		}
	}
}

// Only an answer with the list in it can say that there is no pull request.
func TestAnswerWithoutTheListIsAnError(t *testing.T) {
	for _, answer := range []string{
		`{"message":"You have exceeded a secondary rate limit."}`,
		`{}`, `null`, `[]`, `{"data":null}`, `{"data":{"repository":null}}`,
		`{"data":{"repository":{"pullRequests":null}}}`,
		`{"data":{"repository":{"pullRequests":{}}}}`,
		`{"data":{"repository":{"pullRequests":{"nodes":null}}}}`,
	} {
		if pr, err := choosePR(answer, "b"); err == nil {
			t.Errorf("%s is read as %+v, want an error", answer, pr)
		}
	}
	// Nor can a list with a pull request that GitHub does not show, on the default branch either.
	for _, branch := range []string{"b", "main"} {
		if _, out, _ := guardBranch(t, branch, trackerURL, "", `[null]`); !strings.Contains(out, "LOOKUP-FAILED for "+branch) {
			t.Errorf("%s: a pull request without a state is passed over:\n%s", branch, out)
		}
	}
	// An empty repository has no default branch.
	if pr, err := choosePR(`{"data":{"repository":{"pullRequests":{"nodes":[]},"defaultBranchRef":null}}}`, "b"); pr != nil || err != nil {
		t.Errorf("an empty list is read as %+v, %v; want none", pr, err)
	}
}
