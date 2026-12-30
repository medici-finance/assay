package main

// check_test.go — end-to-end wiring: cmdCheck against a RECORDING fake forge, so "run the
// check against a fixture PR" (Verify rows 1-4's own wording) exercises the real read →
// Evaluate → write pipeline, not just the pure function protected_test.go already covers.

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const fixtureRepo = "medici-finance/assay"

type fakeForge struct {
	deskkit.Forge
	issue     *deskkit.Issue
	issueErr  error
	files     []deskkit.ChangedFile
	filesErr  error
	diff      string
	diffErr   error
	applyErr  error
	diffCalls int
	unlisted  int  // files the forge counts and does not list
	uncounted bool // the read that gives the count fails
	applied   []deskkit.LabelChange
}

func (f *fakeForge) GetIssue(fr deskkit.ForgeRepo, n int) (*deskkit.Issue, error) {
	if f.issueErr != nil {
		return nil, f.issueErr
	}
	iss := *f.issue
	iss.Number = n
	return &iss, nil
}

func (f *fakeForge) ListChangedFiles(fr deskkit.ForgeRepo, n int) ([]deskkit.ChangedFile, error) {
	if f.filesErr != nil {
		return nil, f.filesErr
	}
	return f.files, nil
}

func (f *fakeForge) ChangeDiff(fr deskkit.ForgeRepo, n int) (string, error) {
	f.diffCalls++
	if f.diffErr != nil {
		return "", f.diffErr
	}
	return f.diff, nil
}

func (f *fakeForge) ApplyLabels(fr deskkit.ForgeRepo, n int, change deskkit.LabelChange) (*deskkit.LabelOutcome, error) {
	f.applied = append(f.applied, change)
	if f.applyErr != nil {
		return nil, f.applyErr
	}
	out := &deskkit.LabelOutcome{}
	for _, l := range change.Add {
		out.Added = append(out.Added, l.Name)
	}
	return out, nil
}

func plantCheckWorld(t *testing.T, fg deskkit.Forge) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	plantFixtureRoster(t, home)
	t.Setenv("DESK_TOOLS_DISABLED", "")
	t.Setenv("CLAUDE_SESSION_ID", "deskpathguard-test")
	t.Setenv("DESK_LOOP", "")

	oldRole, oldForge, oldMinted, oldToken := roleFn, forgeForFn, mintedRole, ghToken
	roleFn = func() (string, error) { return "reviewer", nil }
	forgeForFn = func(repo string) (deskkit.Forge, deskkit.ForgeRepo, error) {
		owner, name, _ := strings.Cut(repo, "/")
		return fg, deskkit.ForgeRepo{Owner: owner, Name: name}, nil
	}
	mintedRole, ghToken = "", ""
	t.Cleanup(func() {
		roleFn, forgeForFn, mintedRole, ghToken = oldRole, oldForge, oldMinted, oldToken
	})
}

func TestCmdCheckRow1LabelsWorkerAuthoredPathAndCodeDiff(t *testing.T) {
	fg := &fakeForge{
		issue: &deskkit.Issue{IsPullRequest: true, Author: deskkit.Account{Login: workerLogin}},
		files: []deskkit.ChangedFile{
			{Filename: "statusgen/unrun.go"},
			{Filename: "docs/streams/verify-integrity/brief-01-protected-verifier-paths.md"},
		},
		diff: verifyTableEditDiff,
	}
	plantCheckWorld(t, fg)

	var buf bytes.Buffer
	err := cmdCheck([]string{fixtureRepo, "42"}, &buf)
	if err != nil {
		t.Fatalf("cmdCheck: unexpected error: %v (out=%s)", err, buf.String())
	}
	if !strings.Contains(buf.String(), gateForcedLine) {
		t.Fatalf("stdout must carry the gate-forced line; got: %s", buf.String())
	}
	if fg.diffCalls != 1 {
		t.Fatalf("want exactly one ChangeDiff call (a brief file was touched), got %d", fg.diffCalls)
	}
	if len(fg.applied) != 1 || len(fg.applied[0].Add) != 1 || fg.applied[0].Add[0].Name != wroteToTheTestLabel {
		t.Fatalf("want one ApplyLabels call adding %q, got %+v", wroteToTheTestLabel, fg.applied)
	}
}

// A labelled check whose label write fails AFTER the state line was printed must exit
// non-zero and print no applied: line — the state line alone says checked-failed, and the
// usage tells callers the exit code is the one signal the label did not land.
// regression: #2493
func TestCmdCheckLabelWriteFailureExitsNonZero(t *testing.T) {
	fg := &fakeForge{
		issue: &deskkit.Issue{IsPullRequest: true, Author: deskkit.Account{Login: workerLogin}},
		files: []deskkit.ChangedFile{
			{Filename: "statusgen/unrun.go"},
			{Filename: "docs/streams/verify-integrity/brief-01-protected-verifier-paths.md"},
		},
		diff:     verifyTableEditDiff,
		applyErr: errors.New("boom 502"),
	}
	plantCheckWorld(t, fg)

	var buf bytes.Buffer
	err := cmdCheck([]string{fixtureRepo, "42"}, &buf)
	if err == nil {
		t.Fatalf("a failed label write must exit non-zero; got nil (out=%s)", buf.String())
	}
	if code := deskkit.ExitCodeOf(err); code != deskkit.ExitUnverifiable {
		t.Fatalf("a failed label write must exit %d (could-not-check); got %d (%v)", deskkit.ExitUnverifiable, code, err)
	}
	out := buf.String()
	if !strings.Contains(out, "state=checked-failed") || !strings.Contains(out, gateForcedLine) {
		t.Fatalf("the state and gate-forced lines print before the write; got: %s", out)
	}
	if strings.Contains(out, "applied:") {
		t.Fatalf("no applied: line may print when the label write failed; got: %s", out)
	}
}

func TestCmdCheckDeskIdentityExemptNoForgeWrite(t *testing.T) {
	fg := &fakeForge{
		issue: &deskkit.Issue{IsPullRequest: true, Author: deskkit.Account{Login: deskLogin}},
		files: []deskkit.ChangedFile{
			{Filename: "statusgen/unrun.go"},
			{Filename: "docs/streams/verify-integrity/brief-01-protected-verifier-paths.md"},
		},
		diff: verifyTableEditDiff,
	}
	plantCheckWorld(t, fg)

	var buf bytes.Buffer
	if err := cmdCheck([]string{fixtureRepo, "42"}, &buf); err != nil {
		t.Fatalf("cmdCheck: unexpected error: %v", err)
	}
	if len(fg.applied) != 0 {
		t.Fatalf("the desk identity must never be labelled: applied=%+v", fg.applied)
	}
	if !strings.Contains(buf.String(), "label: none") {
		t.Fatalf("want an explicit 'label: none' line, got: %s", buf.String())
	}
}

// TestCmdCheckRow4UnreadableDiffIsCouldNotCheck is Verify row 4: a PR whose changed-files
// read fails (a deleted head) is could-not-check, exits non-OK, and never applies a label.
func TestCmdCheckRow4UnreadableDiffIsCouldNotCheck(t *testing.T) {
	fg := &fakeForge{
		issue:    &deskkit.Issue{IsPullRequest: true, Author: deskkit.Account{Login: workerLogin}},
		filesErr: errors.New("404: head ref deleted"),
	}
	plantCheckWorld(t, fg)

	var buf bytes.Buffer
	err := cmdCheck([]string{fixtureRepo, "42"}, &buf)
	if err == nil {
		t.Fatal("want a could-not-check error, got nil")
	}
	if deskkit.ExitCodeOf(err) != deskkit.ExitUnverifiable {
		t.Fatalf("want exit %d (unverifiable), got %d: %v", deskkit.ExitUnverifiable, deskkit.ExitCodeOf(err), err)
	}
	if strings.Contains(buf.String(), "label: none") || strings.Contains(buf.String(), "checked-clean") {
		t.Fatalf("could-not-check must never read as clean: %s", buf.String())
	}
	if len(fg.applied) != 0 {
		t.Fatalf("a could-not-check diff must never apply a label: %+v", fg.applied)
	}
}

// regression: #8771
func TestCmdCheckRenamePaths(t *testing.T) {
	const brief = "docs/streams/demo/brief-01-check.md"
	const note = "docs/note.md"
	const workflow = ".github/workflows/check.yml"
	const fixture = "pkg/testdata/golden"
	const verifyDiff = "diff --git a/" + brief + " b/" + note + "\n@@ -1 +1 @@ ## Verify\n-old\n+new\n"
	for _, tc := range []struct {
		name, from, to string
		diff           string
		diffErr        error
		wantCalls      int
		protected      string
	}{
		{name: "move out of workflow", from: workflow, to: "check.yml", protected: workflow},
		{name: "same name reported once", from: workflow, to: workflow, protected: workflow},
		{name: "move out of fixtures", from: fixture, to: note, protected: fixture},
		{name: "move into fixtures", from: note, to: fixture, protected: fixture},
		{name: "fixture only", from: fixture, to: "testdata/new"},
		{name: "ordinary rename", from: note, to: "docs/new.md"},
		{name: "former brief Verify edit", from: brief, to: note, diff: verifyDiff, wantCalls: 1, protected: brief},
		{name: "former brief Evidence edit", from: brief, to: note, diff: strings.Replace(verifyDiff, "## Verify", "## Evidence", 1), wantCalls: 1, protected: brief},
		{name: "brief moves without edits", from: brief, to: note, diff: "rename from " + brief + "\nrename to " + note + "\n", wantCalls: 1, protected: brief},
		{name: "brief only", from: brief, to: "docs/streams/demo/brief-01-new.md", wantCalls: 1},
		{name: "former brief unreadable", from: brief, to: note, diffErr: errors.New("diff unavailable"), wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fg := &fakeForge{
				issue:   &deskkit.Issue{IsPullRequest: true, Author: deskkit.Account{Login: workerLogin}},
				files:   []deskkit.ChangedFile{{Status: "renamed", PreviousFilename: tc.from, Filename: tc.to}},
				diff:    tc.diff,
				diffErr: tc.diffErr,
			}
			plantCheckWorld(t, fg)
			var buf bytes.Buffer
			err := cmdCheck([]string{fixtureRepo, "42", "--dry-run"}, &buf)
			out := buf.String()
			if fg.diffCalls != tc.wantCalls || len(fg.applied) != 0 {
				t.Fatalf("dry run made %d diff reads and %d writes, want %d and 0", fg.diffCalls, len(fg.applied), tc.wantCalls)
			}
			if tc.diffErr != nil {
				if deskkit.ExitCodeOf(err) != deskkit.ExitUnverifiable || !strings.Contains(out, "state=could-not-check") {
					t.Fatalf("unreadable diff: err=%v output=%s", err, out)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.protected == "" {
				if !strings.Contains(out, "state=checked-clean") || !strings.Contains(out, "label: none") {
					t.Fatalf("expected a clean result, got %s", out)
				}
			} else if !strings.Contains(out, "protected path ("+tc.protected+")") || !strings.Contains(out, gateForcedLine) {
				t.Fatalf("expected forced gate naming %q, got %s", tc.protected, out)
			}
		})
	}
}

// regression: #8800
func TestBriefRenameAttribution(t *testing.T) {
	const from = "docs/streams/demo/brief-01-café.md"
	const to = "docs/streams/demo/brief-01-changé.md"
	const oldQuoted = "docs/streams/demo/brief-01-caf\\303\\251.md"
	const newQuoted = "docs/streams/demo/brief-01-chang\\303\\251.md"
	const evidence = "@@ -1 +1 @@ ## Evidence\n-old\n+new\n"
	const verify = "@@ -1 +1 @@ ## Verify\n-old\n+new\n"
	for _, tc := range []struct {
		name, diff string
		protect    bool
	}{
		{"old side", "diff --git a/" + from + " b/other\n" + evidence, false},
		{"rename from", "rename from " + from + "\n" + evidence, false},
		{"quoted old side", "diff --git \"a/" + oldQuoted + "\" b/other\n" + evidence, false},
		{"quoted destination", "diff --git a/other \"b/" + newQuoted + "\"\n" + evidence, false},
		{"quoted rename", "rename from \"" + oldQuoted + "\"\n" + evidence, false},
		{"old header", "--- a/" + from + "\n+++ /dev/null\n" + evidence, false},
		{"destination header", "+++ \"b/" + newQuoted + "\"\n" + evidence, false},
		{"attributed Verify edit", "rename from " + from + "\n" + verify, true},
		{"unmatched file", "diff --git a/other b/other\n" + evidence, true},
		{"missing heading", "rename to " + to + "\n@@ -1 +1 @@\n-old\n+new\n", true},
		{"second hunk without heading", "rename from " + from + "\n" + evidence +
			"@@ -50 +50 @@ Some prose line\n-| 1 | old |\n+| 1 | new |\n", true},
		{"headers inside hunk", "rename to " + to + "\n@@ -1 +1 @@ ## Verify\n--- a/" + from + "\n+++ b/" + to + "\n", true},
		{"tab after old path", "--- a/" + from + "\t\n" + evidence, false},
		{"no diff", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fg := &fakeForge{
				issue: &deskkit.Issue{IsPullRequest: true, Author: deskkit.Account{Login: workerLogin}},
				files: []deskkit.ChangedFile{{Status: "renamed", PreviousFilename: from, Filename: to}, {Filename: "main.go"}},
				diff:  tc.diff,
			}
			plantCheckWorld(t, fg)
			var buf bytes.Buffer
			if err := cmdCheck([]string{fixtureRepo, "42", "--dry-run"}, &buf); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(buf.String(), gateForcedLine) != tc.protect || fg.diffCalls != 1 || len(fg.applied) != 0 {
				t.Fatalf("want protected=%t with one read and no writes, got %s", tc.protect, buf.String())
			}
		})
	}
}

func TestAListThatIsNotWholeIsNotClean(t *testing.T) {
	for name, c := range map[string]struct {
		author, protected string
		unlisted          int
		uncounted         bool
		want              int
		label             bool
	}{
		"every file is listed":       {author: workerLogin},
		"files are missing":          {author: workerLogin, unlisted: 1, want: deskkit.ExitUnverifiable},
		"no count":                   {author: workerLogin, uncounted: true, want: deskkit.ExitUnverifiable},
		"what is listed is enough":   {author: workerLogin, protected: ".github/workflows/x.yml", unlisted: 1, label: true},
		"an account that is let off": {author: deskLogin, unlisted: 1},
	} {
		fg := &fakeForge{issue: &deskkit.Issue{IsPullRequest: true, Author: deskkit.Account{Login: c.author}},
			files: []deskkit.ChangedFile{{Filename: "main.go"}}, unlisted: c.unlisted, uncounted: c.uncounted}
		if c.protected != "" {
			fg.files = append(fg.files, deskkit.ChangedFile{Filename: c.protected})
		}
		plantCheckWorld(t, fg)
		err := cmdCheck([]string{fixtureRepo, "42"}, &bytes.Buffer{})
		if deskkit.ExitCodeOf(err) != c.want || (len(fg.applied) == 1) != c.label {
			t.Errorf("%s: %d labels, %v", name, len(fg.applied), err)
		}
	}
}
