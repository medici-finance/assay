package deskkit

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// regression: #6908
func TestDispatchIssueLinks(t *testing.T) {
	const repo = "example-org/target"
	prs := []PRRef{
		{Number: 1, State: "OPEN", Body: "Issue: #42"},
		{Number: 2, State: "MERGED", Body: "Fixes: example-org/target#43"},
		{Number: 3, State: "OPEN", Body: "Closes: example-org/other#44"},
		{Number: 4, State: "CLOSED", Body: "Issue: #45"},
		{Number: 5, State: "OPEN", Body: "Example:\n~~~\nIssue: #46\n~~~"},
		{Number: 6, State: "OPEN", Body: "Brief: example/02\nIssue: #47"},
		{Number: 7, State: "OPEN", Body: "Issue: #480"},
		{Number: 8, State: "MERGED", Body: "Issue: #49"},
		{Number: 9, State: "OPEN", Body: "Issue: #49"},
	}
	calls := 0
	idx := IssuePRIndex{List: func(got string) ([]PRRef, bool, error) {
		calls++
		if got != repo {
			t.Fatal(got)
		}
		return prs, false, nil
	}}
	for _, tt := range []struct {
		n, pr  int
		merged bool
	}{{42, 1, false}, {43, 2, true}, {44, 0, false}, {45, 0, false}, {46, 0, false}, {47, 0, false}, {48, 0, false}, {49, 9, false}} {
		got, err := idx.Match(DispatchIssue{Repo: repo, Number: tt.n})
		if err != nil || got.Number != tt.pr || got.Merged != tt.merged {
			t.Errorf("issue %d: %+v, %v", tt.n, got, err)
		}
	}
	if calls != 1 {
		t.Fatalf("list read %d times", calls)
	}
}

func TestDispatchIssuePastWindow(t *testing.T) {
	gh := newB33GitHub(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		if got := r.URL.Query().Get("q"); got != `repo:example-org/target is:pr "42" in:body` {
			t.Errorf("query %q", got)
		}
		if _, err := fmt.Fprint(w, `{"total_count":2,"incomplete_results":false,"items":[{"number":81,"state":"closed","body":"Fixes: #42","pull_request":{"merged_at":"2026-01-02T00:00:00Z"}},{"number":82,"state":"open","body":"Issue: #420","pull_request":{}}]}`); err != nil {
			t.Errorf("write search response: %v", err)
		}
	})
	calls := 0
	idx := IssuePRIndex{Lookup: func(_ string, id string) ([]PRRef, error) {
		calls++
		return ChangesByBriefReader(gh.forge())(ForgeRepo{Owner: "example-org", Name: "target"}, id)
	}}
	idx.RecordWindow("example-org/target", []PRRef{{Number: 79, State: "MERGED", Body: "Issue: #42"}}, true, nil)
	issue := DispatchIssue{Repo: "example-org/target", Number: 42, partial: map[int]bool{79: true}}
	for i := 0; i < 2; i++ {
		got, err := idx.Match(issue)
		if err != nil || got.Number != 81 || !got.Merged {
			t.Fatalf("got %+v, %v", got, err)
		}
	}
	if calls != 1 {
		t.Fatalf("%d lookups", calls)
	}
	idx.Lookup = func(string, string) ([]PRRef, error) { return nil, errors.New("offline") }
	if _, err := idx.Match(DispatchIssue{Repo: issue.Repo, Number: 44}); err == nil {
		t.Fatal("failed read became fresh")
	}
}

func TestDispatchPlaceholderSource(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "issue-loop")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	withRoster(t, map[string]string{"ASSAY_ALLOWED_REPOS": "example-org/target:ci:public"})
	file := filepath.Join(dir, "target-issue-7.md")
	put := func(n int) {
		t.Helper()
		if err := os.WriteFile(file, []byte(fmt.Sprintf("---\nschema: placeholder-v1\nbrief: issue-loop/target-issue-7\nissue: %d\nrepo: example-org/target\n---\n", n)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(7)
	issue, err := DispatchPlaceholder(root, "example-org/tracking", "issue-loop/target-issue-7")
	if err != nil || issue.Repo != "example-org/target" || issue.Number != 7 {
		t.Fatalf("%+v %v", issue, err)
	}
	put(8)
	if _, err := DispatchPlaceholder(root, "example-org/tracking", "issue-loop/target-issue-7"); err == nil {
		t.Fatal("mismatched file admitted")
	}
	if _, err := DispatchPlaceholder(root, "example-org/tracking", "issue-loop/missing-issue-7"); err == nil {
		t.Fatal("missing foreign identity guessed")
	}
	if _, err := DispatchPlaceholder(root, "example-org/tracking", "issue-loop/issue-7"); err == nil {
		t.Fatal("missing legacy source guessed")
	}
	if _, err := DispatchPlaceholder(root, "example-org/tracking", "../issue-7"); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Fatal(err)
	}
}

// regression: #7922
// TestPlaceholderCarriesUnadmitted: reading carriage never applies the dispatch scope check.
func TestPlaceholderCarriesUnadmitted(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "docs", "streams", "issue-loop")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	withRoster(t, map[string]string{"ASSAY_ALLOWED_REPOS": "example-org/target:ci:public"})
	ph := "---\nschema: placeholder-v1\nbrief: issue-loop/other-issue-9\nissue: 9\nrepo: example-other/unlisted\n---\n"
	if err := os.WriteFile(filepath.Join(dir, "other-issue-9.md"), []byte(ph), 0600); err != nil {
		t.Fatal(err)
	}
	id := "issue-loop/other-issue-9"
	if _, err := DispatchPlaceholder(root, "example-org/tracking", id); err == nil || !strings.Contains(err.Error(), "admitted scope") {
		t.Fatalf("dispatch admitted an unlisted source repo: %v", err)
	}
	issue, err := PlaceholderCarries(root, id)
	if err != nil || issue.Repo != "example-other/unlisted" || issue.Number != 9 {
		t.Fatalf("carriage = %+v %v", issue, err)
	}
	if _, err := PlaceholderCarries(root, "issue-loop/missing-issue-9"); err == nil {
		t.Fatal("unreadable placeholder read as carrying nothing")
	}
}

// The change that puts an issue on the board names it as its delivery does. Only the file list tells
// them apart, and the issue stays on offer until something delivers it.
func TestDispatchIssueAfterIntake(t *testing.T) {
	const at = "docs/streams/issue-loop/"
	intake := []ChangedFile{cfAdded(at + "app-issue-1.md"), cfAdded(at + "app-issue-1.handoff.json"), cfAdded(at + "README.md"), cfAdded(at + "records/.gitkeep")}
	with := func(more ...ChangedFile) []ChangedFile { return append(append([]ChangedFile{}, intake...), more...) }
	for name, tt := range map[string]struct {
		state string
		files []ChangedFile
		err   error
		held  bool
	}{
		"intake, merged":      {"MERGED", intake, nil, false},
		"with a second issue": {"MERGED", with(cfAdded(at + "app-issue-2.md")), nil, false},
		"intake, still open":  {"OPEN", intake, nil, true},
		"with a release note": {"MERGED", with(cfAdded("changelog/feat-app--issue-1.md")), nil, false},
		// A delivery that changes only briefs, as the note named for the issue shows (#8615, #8837).
		"a note named for it":      {"MERGED", []ChangedFile{cfAdded("changelog/feat-app--issue-1.md"), cfModified("docs/streams/statusgen/brief-29-run-checks.md")}, nil, true},
		"only a note named for it": {"MERGED", []ChangedFile{cfAdded("changelog/app-issue-1.md")}, nil, true},
		"outside the streams":      {"MERGED", with(cfAdded("docs/app-issue-1.md")), nil, true},
		"with code":                {"MERGED", with(cfAdded("app.py")), nil, true},
		"with a document":          {"MERGED", with(cfAdded(at + "audit.md")), nil, true},
		"with a script in records": {"MERGED", with(cfAdded(at + "records/run.sh")), nil, true},
		"with a deeper file":       {"MERGED", with(cfAdded(at + "records/x/y.py")), nil, true},
		"code moved into the lane": {"MERGED", with(ChangedFile{Filename: at + "app-issue-3.md", PreviousFilename: "app.py", Status: "renamed"}), nil, true},
		"another issue's intake":   {"MERGED", []ChangedFile{cfAdded(at + "app-issue-2.md")}, nil, true},
		"only edits it":            {"MERGED", []ChangedFile{cfModified(at + "app-issue-1.md")}, nil, true},
		"no files":                 {"MERGED", nil, nil, true},
		"files not readable":       {"MERGED", nil, errors.New("forge down"), true},
	} {
		idx := IssuePRIndex{
			List: func(string) ([]PRRef, bool, error) {
				return []PRRef{{Number: 7, State: tt.state, Body: "Issue: #1"}}, false, nil
			},
			Files: func(string, int) ([]ChangedFile, error) { return tt.files, tt.err },
		}
		got, err := idx.Match(DispatchIssue{Repo: "example-org/app", Number: 1})
		if held := got.Number == 7 || err != nil; held != tt.held || (err != nil) != (tt.err != nil) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

// TestDispatchIssueAfterIntakePastTheWindow: a cut list that shows only the intake change says nothing
// about a delivery, so the full search decides, and an issue is held while that cannot be read.
func TestDispatchIssueAfterIntakePastTheWindow(t *testing.T) {
	intake, code := []ChangedFile{cfAdded("docs/streams/issue-loop/app-issue-1.md")}, []ChangedFile{cfAdded("app.py")}
	first := PRRef{Number: 7, State: "MERGED", Body: "Issue: #1"}
	for name, tt := range map[string]struct {
		found []PRRef
		err   error // of the search
		files error // of the read of a found change
		want  int
	}{
		"delivery merged":       {[]PRRef{first, {Number: 5, State: "MERGED", Body: "Issue: #1"}}, nil, nil, 5},
		"delivery open":         {[]PRRef{first, {Number: 5, State: "OPEN", Body: "Issue: #1"}}, nil, nil, 5},
		"no delivery":           {[]PRRef{first}, nil, nil, 0},
		"delivery not readable": {[]PRRef{{Number: 5, State: "MERGED", Body: "Issue: #1"}, first}, nil, errors.New("forge down"), 0},
		"search failed":         {nil, errors.New("forge down"), nil, 0},
	} {
		searches, reads := 0, map[int]int{}
		idx := IssuePRIndex{
			List:   func(string) ([]PRRef, bool, error) { return []PRRef{first}, true, nil },
			Lookup: func(string, string) ([]PRRef, error) { searches++; return tt.found, tt.err },
			Files: func(_ string, n int) ([]ChangedFile, error) {
				reads[n]++
				if n == 7 {
					return intake, nil
				}
				return code, tt.files
			},
		}
		for range 2 { // the second answer comes from the first search, unless that failed
			got, err := idx.Match(DispatchIssue{Repo: "example-org/app", Number: 1})
			if got.Number != tt.want || (err != nil) != (tt.err != nil || tt.files != nil) {
				t.Errorf("%s: %+v, %v", name, got, err)
			}
		}
		if tt.err == nil && searches != 1 {
			t.Errorf("%s: %d searches", name, searches)
		}
		if reads[7] > 1 {
			t.Errorf("%s: the files of one change were read %d times", name, reads[7])
		}
	}
}
