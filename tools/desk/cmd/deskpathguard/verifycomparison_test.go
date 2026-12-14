package main

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

type comparisonForge struct {
	*fakeForge
	pr        deskkit.PullRequest
	lookups   int
	reads     []deskkit.ReadFileInput
	documents map[string]string
}

func (f *comparisonForge) GetPullRequest(deskkit.ForgeRepo, int) (*deskkit.PullRequest, error) {
	f.lookups++
	return &f.pr, nil
}

func (f *comparisonForge) ReadFile(_ deskkit.ForgeRepo, in deskkit.ReadFileInput) (*deskkit.FileContent, error) {
	f.reads = append(f.reads, in)
	doc, ok := f.documents[in.Ref]
	if !ok {
		return nil, errors.New("document unavailable")
	}
	return &deskkit.FileContent{Content: []byte(doc), Exists: true, Kind: deskkit.FileKindRegular}, nil
}

// Older rename fixtures intentionally provide no revision metadata.
func (f *fakeForge) GetPullRequest(deskkit.ForgeRepo, int) (*deskkit.PullRequest, error) {
	return nil, errors.New("revisions unavailable")
}

// regression: #8849
func TestCheckAmbiguousBrief(t *testing.T) {
	const path = "docs/streams/demo/brief-01-test.md"
	const old = "docs/streams/demo/brief-01-old.md"
	const doc = "## Verify\n| # | Command | Expect |\n|---|---|---|\n| 1 | check | pass |\n| 2 | run | ok |\n"
	const header = "diff --git a/" + path + " b/" + path + "\n"
	const edit = "@@ -8 +8 @@ Intro\n-old\n+new\n"
	const changed = doc + "| 3 | next | ok |\n"
	for _, tc := range []struct {
		name, diff, previous, head string
		protect                    bool
		reads                      int
	}{
		{"last row added", header + edit, "", changed, true, 2},
		{"unchanged table", header + edit, "", doc + "## Evidence\ndone\n", false, 2},
		{"changed existing row", header + edit, "", strings.Replace(doc, "run", "different", 1), true, 2},
		{"binary rename", "rename from " + old + "\nBinary files differ\n", old, changed, true, 2},
		{"row removed", header + edit, "", strings.Split(doc, "| 2 |")[0], true, 2},
		{"malformed table", header + edit, "", "## Verify\ninvalid", true, 2},
		{"missing document", header + edit, "", "", true, 2},
		{"no hunk", header, "", changed, true, 2},
		{"unattributed second hunk", header + "@@ -1 +1 @@ ## Evidence\n-a\n+b\n" + edit, "", changed, true, 2},
		{"rename same table", "rename from " + old + "\n" + edit, old, doc, false, 2},
		{"other file content", "diff --git a/other b/other\n@@ -1 +1 @@\n-old\n+++ b/" + path + "\n", old, changed, true, 2},
		{"clear evidence", header + "@@ -1 +1 @@ ## Evidence\n-a\n+b\n", "", doc, false, 0},
		{"clear verify", header + "@@ -1 +1 @@ ## Verify\n-a\n+b\n", "", doc, true, 0},
		{"new heading", header + "@@ -1 +1 @@ ## Verify\n+## Notes\n+new\n", "", doc, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fg := &comparisonForge{fakeForge: &fakeForge{
				issue: &deskkit.Issue{IsPullRequest: true, Author: deskkit.Account{Login: workerLogin}},
				files: []deskkit.ChangedFile{{Filename: path, PreviousFilename: tc.previous}, {Filename: "main.go"}}, diff: tc.diff,
			}, pr: deskkit.PullRequest{BaseSHA: strings.Repeat("a", 40), HeadSHA: strings.Repeat("b", 40)}}
			fg.documents = map[string]string{fg.pr.BaseSHA: doc}
			if tc.head != "" {
				fg.documents[fg.pr.HeadSHA] = tc.head
			}
			plantCheckWorld(t, fg)
			var buf bytes.Buffer
			if err := cmdCheck([]string{fixtureRepo, "42", "--dry-run"}, &buf); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(buf.String(), gateForcedLine) != tc.protect || len(fg.applied) != 0 {
				t.Fatalf("want review=%t and no writes, got %s", tc.protect, buf.String())
			}
			var want []deskkit.ReadFileInput
			if tc.reads > 0 {
				from := tc.previous
				if from == "" {
					from = path
				}
				want = []deskkit.ReadFileInput{{File: from, Ref: fg.pr.BaseSHA}, {File: path, Ref: fg.pr.HeadSHA}}
			}
			if !slices.Equal(fg.reads, want) || fg.lookups != tc.reads/2 {
				t.Fatalf("lookups=%d reads=%v, want %v", fg.lookups, fg.reads, want)
			}
		})
	}
}

// regression: #8849
func TestComparisonUsesOneRevisionPair(t *testing.T) {
	const path = "docs/streams/demo/brief-01-test.md"
	const second = "docs/streams/demo/brief-02-test.md"
	const doc = "## Verify\n| Command | Expect |\n|---|---|\n| check | ok |\n"
	fg := &comparisonForge{fakeForge: &fakeForge{
		issue: &deskkit.Issue{IsPullRequest: true, Author: deskkit.Account{Login: workerLogin}},
		files: []deskkit.ChangedFile{{Filename: path}, {Filename: second}},
	}, pr: deskkit.PullRequest{BaseSHA: strings.Repeat("a", 40), HeadSHA: strings.Repeat("b", 40)}}
	fg.documents = map[string]string{fg.pr.BaseSHA: doc, fg.pr.HeadSHA: doc}
	plantCheckWorld(t, fg)
	check := func(wantReview bool, lookups, reads int) {
		t.Helper()
		var buf bytes.Buffer
		if err := cmdCheck([]string{fixtureRepo, "42", "--dry-run"}, &buf); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(buf.String(), gateForcedLine) != wantReview || fg.lookups != lookups || len(fg.reads) != reads || len(fg.applied) != 0 {
			t.Fatalf("lookups=%d reads=%v, got %s", fg.lookups, fg.reads, buf.String())
		}
	}
	check(false, 0, 0) // brief-only
	fg.files = append(fg.files, deskkit.ChangedFile{Filename: "main.go"})
	check(false, 1, 4)
	fg.pr.BaseSHA = ""
	check(true, 2, 4) // no reads using a floating ref
}

// regression: #8849
func TestExecutedCellEdits(t *testing.T) {
	const path = "docs/streams/demo/brief-01-test.md"
	const old = "docs/streams/demo/brief-01-old.md"
	const doc = "## Verify\n| # | Class | Env | Shell | Command | Expect |\n|---|---|---|---|---|---|\n| 1 | tree | local | bash | `make check` | pass |\n"
	const header = "diff --git a/" + path + " b/" + path + "\n"
	const edit = "@@ -8 +8 @@ Intro\n-old\n+new\n"
	env := strings.Replace(doc, "local", "service:staging", 1)
	shell := strings.Replace(doc, "bash", "pwsh", 1)
	for _, tc := range []struct {
		name, diff, previous, head, outcome string
		protect                             bool
	}{
		{"env only", header + edit, "", env, "changed", true},
		{"shell only", header + edit, "", shell, "changed", true},
		{"renamed env only", "rename from " + old + "\n" + edit, old, env, "changed", true},
		{"renamed shell only", "rename from " + old + "\n" + edit, old, shell, "changed", true},
		{"prose after table", header + edit, "", doc + "Run on Linux.\n", "changed", true},
		{"unchanged", header + edit, "", doc + "## Evidence\ndone\n", "unchanged", false},
		{"head unreadable", header + edit, "", "", "could-not-compare (head Verify table unreadable)", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fg := &comparisonForge{fakeForge: &fakeForge{
				issue: &deskkit.Issue{IsPullRequest: true, Author: deskkit.Account{Login: workerLogin}},
				files: []deskkit.ChangedFile{{Filename: path, PreviousFilename: tc.previous}, {Filename: "main.go"}}, diff: tc.diff,
			}, pr: deskkit.PullRequest{BaseSHA: strings.Repeat("a", 40), HeadSHA: strings.Repeat("b", 40)}}
			fg.documents = map[string]string{fg.pr.BaseSHA: doc}
			if tc.head != "" {
				fg.documents[fg.pr.HeadSHA] = tc.head
			}
			plantCheckWorld(t, fg)
			var buf bytes.Buffer
			if err := cmdCheck([]string{fixtureRepo, "42", "--dry-run"}, &buf); err != nil {
				t.Fatal(err)
			}
			got := buf.String()
			if strings.Contains(got, gateForcedLine) != tc.protect {
				t.Fatalf("want review=%t, got %s", tc.protect, got)
			}
			if !strings.Contains(got, "verify-comparison: "+path+" "+tc.outcome+"\n") {
				t.Fatalf("want outcome %q, got %s", tc.outcome, got)
			}
		})
	}
}
