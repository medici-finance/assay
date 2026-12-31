package main

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A forge that refuses the whole diff as too large still lists every file with its patch.
// regression: #10393
func TestDiffTooLarge(t *testing.T) {
	const brief = "docs/streams/demo/brief-01-test.md"
	const old = "docs/streams/demo/brief-01-old.md"
	const doc = "---\nstatus: todo\n---\n## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | check | pass |\n"
	const front = "@@ -1,3 +1,3 @@\n ---\n-status: todo\n+status: done\n ---\n"
	const verify = "@@ -7 +7 @@ ## Verify\n-| 1 | check | pass |\n+| 1 | true | pass |\n"
	const evidence = "@@ -9 +9 @@ ## Evidence\n-old\n+new\n"
	tooLarge := &deskkit.ForgeAPIError{Status: 406, Method: "GET", Path: "/pulls/42", DiffTooLarge: true,
		Body: "Sorry, the diff exceeded the maximum number of files (300)."}
	headDoc := strings.Replace(doc, "todo", "done", 1)
	edited := strings.Replace(doc, "| check |", "| true |", 1)
	for _, tc := range []struct {
		name     string
		file     deskkit.ChangedFile
		head     string
		err      error
		unlisted int
		state    string
		says     []string
	}{
		{name: "front matter only", file: deskkit.ChangedFile{Filename: brief, Patch: front}, head: headDoc, state: stateCheckedClean},
		{name: "another section", file: deskkit.ChangedFile{Filename: brief, Patch: evidence}, head: doc, state: stateCheckedClean},
		{name: "renamed, another section", file: deskkit.ChangedFile{Filename: brief, PreviousFilename: old, Patch: evidence}, head: doc, state: stateCheckedClean},
		{name: "path with a quote and a tab", file: deskkit.ChangedFile{Filename: "docs/streams/demo/brief-\"\t.md", Patch: evidence}, head: doc, state: stateCheckedClean},
		{name: "Verify section", file: deskkit.ChangedFile{Filename: brief, Patch: verify}, head: edited, state: stateCheckedFailed, says: []string{gateForcedLine}},
		{name: "renamed, Verify section", file: deskkit.ChangedFile{Filename: brief, PreviousFilename: old, Patch: verify}, head: edited, state: stateCheckedFailed},
		{name: "Verify edit without its heading", file: deskkit.ChangedFile{Filename: brief, Patch: "@@ -7 +7 @@\n-a\n+b\n"}, head: edited, state: stateCheckedFailed},
		{name: "no patch", file: deskkit.ChangedFile{Filename: brief, PatchAbsent: true}, head: doc, state: stateCouldNotCheck, says: []string{brief, "maximum number of files (300)"}},
		{name: "empty patch", file: deskkit.ChangedFile{Filename: brief}, head: doc, state: stateCouldNotCheck, says: []string{brief}},
		{name: "rename without a patch", file: deskkit.ChangedFile{Filename: brief, PreviousFilename: old, PatchAbsent: true}, head: doc, state: stateCouldNotCheck, says: []string{brief}},
		{name: "moved out without a patch", file: deskkit.ChangedFile{Filename: "docs/note.md", PreviousFilename: brief, PatchAbsent: true}, state: stateCouldNotCheck, says: []string{brief}},
		{name: "the list is not whole", file: deskkit.ChangedFile{Filename: brief, Patch: evidence}, head: doc, unlisted: 1, state: stateCouldNotCheck, says: []string{"not shown to be all files"}},
		{name: "another 406", file: deskkit.ChangedFile{Filename: brief, Patch: evidence}, head: doc, err: &deskkit.ForgeAPIError{Status: 406}, state: stateCouldNotCheck},
		{name: "a failed login", file: deskkit.ChangedFile{Filename: brief, Patch: evidence}, head: doc, err: &deskkit.ForgeAPIError{Status: 401}, state: stateCouldNotCheck},
		{name: "a timeout", file: deskkit.ChangedFile{Filename: brief, Patch: evidence}, head: doc, err: errors.New("timeout"), state: stateCouldNotCheck},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fg := &tooLargeForge{comparisonForge: &comparisonForge{fakeForge: &fakeForge{
				issue:   &deskkit.Issue{IsPullRequest: true, Author: deskkit.Account{Login: workerLogin}},
				files:   []deskkit.ChangedFile{tc.file, {Filename: "main.go", Patch: "@@ -1 +1 @@\n-a\n+b\n"}},
				diffErr: fmt.Errorf("read: %w", tooLarge),
			}, pr: deskkit.PullRequest{BaseSHA: strings.Repeat("a", 40), HeadSHA: strings.Repeat("b", 40)}}, unlisted: tc.unlisted}
			if tc.err != nil {
				fg.diffErr = tc.err
			}
			fg.documents = map[string]string{fg.pr.BaseSHA: doc, fg.pr.HeadSHA: tc.head}
			if tc.file.Patch == evidence {
				delete(fg.documents, fg.pr.BaseSHA) // the patch alone must settle these
			}
			plantCheckWorld(t, fg)
			var buf bytes.Buffer
			err := cmdCheck([]string{fixtureRepo, "42", "--dry-run"}, &buf)
			want := deskkit.ExitOK
			if tc.state == stateCouldNotCheck {
				want = deskkit.ExitUnverifiable
			}
			if deskkit.ExitCodeOf(err) != want || !strings.Contains(buf.String(), "state="+tc.state+" ") {
				t.Fatalf("want %s and exit %d, got %v %s", tc.state, want, err, buf.String())
			}
			for _, s := range tc.says {
				if !strings.Contains(buf.String(), s) {
					t.Errorf("the answer does not say %q: %s", s, buf.String())
				}
			}
		})
	}
}

type tooLargeForge struct {
	*comparisonForge
	unlisted int
}

func (f *tooLargeForge) GetPullRequest(fr deskkit.ForgeRepo, n int) (*deskkit.PullRequest, error) {
	pr, err := f.comparisonForge.GetPullRequest(fr, n)
	pr.ChangedFiles += f.unlisted
	return pr, err
}
