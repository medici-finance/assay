package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// Tests for what newbrief's open-PR read may trust (issue #8622, review
// findings on the authoring check): a fork's pull request does not steer or
// block the allotted number, a brief number past newBriefMaxNum is never
// counted or allotted, the gh argv is the one the partial check assumes, a PR
// the listing cut short is completed by a per-PR file read, and a partial read
// is never reported as checked.

// nbFakeGH puts a `gh` on PATH that answers `pr list` with listing and `api`
// with apiFiles (one path a line), and returns the file it appends each call's
// argv to. A non-zero apiExit makes every `api` call print an error on stderr
// and exit with that code instead.
//
// It also supplies its own placeholder forge credential, as the autonomy gate
// fixture does: where verifier admission is required (a verifier worktree),
// ghGuard refuses a gh launch with no forge credential variable set, so a test
// that relied on the caller's environment never reached the stub (#8862).
// Inside an admitted Verify row ghGuard ignores token variables by design, so
// the fixture first removes the row's git config pins from this test's
// environment (clearAdmittedRowPins), as the autonomy fixture does. ghGuard
// itself is unchanged.
func nbFakeGH(t *testing.T, listing, apiFiles string, apiExit int) string {
	t.Helper()
	clearAdmittedRowPins(t)
	t.Setenv("GH_TOKEN", "fixture-placeholder-not-a-credential")
	bin := t.TempDir()
	argsFile := filepath.Join(t.TempDir(), "gh.args")
	api := "api) cat <<'EOF'\n" + apiFiles + "\nEOF\n;;\n"
	if apiExit != 0 {
		api = "api) echo 'HTTP 502: per-PR read refused' >&2; exit " + strconv.Itoa(apiExit) + ";;\n"
	}
	writeStubBin(t, bin, "gh", "#!/bin/sh\n"+
		"echo \"$*\" >> '"+argsFile+"'\n"+
		"case \"$1\" in\n"+
		"pr) cat <<'EOF'\n"+listing+"\nEOF\n;;\n"+
		api+
		"*) exit 2;;\nesac\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return argsFile
}

// regression: #8622
func TestNewBriefGHArgv(t *testing.T) {
	argsFile := nbFakeGH(t, `[
 {"number": 10, "isCrossRepository": false, "changedFiles": 2, "files": [{"path": "docs/streams/demo/brief-07-a.md"}, {"path": "docs/streams/demo/brief-10000-big.md"}]},
 {"number": 11, "isCrossRepository": false, "changedFiles": 2, "files": [{"path": "docs/streams/demo/README.md"}]},
 {"number": 12, "isCrossRepository": true, "changedFiles": 1, "files": [{"path": "docs/streams/demo/brief-08-fork.md"}]}
]`, "docs/streams/demo/README.md\ndocs/streams/demo/brief-09-late.md", 0)
	prev := newBriefOpenPRs
	newBriefOpenPRs = defaultNewBriefOpenPRs
	t.Cleanup(func() { newBriefOpenPRs = prev })

	var stderr bytes.Buffer
	held := newBriefHeldNumbers(false, "o/r", "demo", &stderr)

	b, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("the gh stub was never called: %v", err)
	}
	calls := strings.Split(strings.TrimSpace(string(b)), "\n")
	wantList := "pr list -R o/r --state open --limit 1000 --json number,changedFiles,files,isCrossRepository"
	if calls[0] != wantList {
		t.Errorf("listing argv = %q, want %q", calls[0], wantList)
	}
	wantFiles := "api --paginate repos/o/r/pulls/11/files --jq .[].filename"
	if len(calls) != 2 || calls[1] != wantFiles {
		t.Errorf("want exactly one per-PR file read %q for the cut PR; got %q", wantFiles, calls[1:])
	}
	if want := map[string][]int{"7": {10}, "9": {11}}; !reflect.DeepEqual(held, want) {
		t.Errorf("held = %v, want %v (the fork's 08 not counted; the cut PR's 09 found by the file read)", held, want)
	}
	got := stderr.String()
	if !strings.Contains(got, "checked 3 open PR(s)") || strings.Contains(got, "partial") {
		t.Errorf("a read completed by the per-PR file read must report checked, not partial; got %q", got)
	}
	if !strings.Contains(got, "(1 from forks not counted") {
		t.Errorf("the fork PR not counted must be reported; got %q", got)
	}
	if !strings.Contains(got, "ignored brief number(s) past 9999 in open PRs: 10000 (#10)") {
		t.Errorf("a brief number past 9999 must be reported as ignored; got %q", got)
	}
}

// nbCutPRListing is one same-repository open PR, #11, whose listing returns 1
// of its 3 changed files, so the run must read its full file list.
const nbCutPRListing = `[
 {"number": 11, "isCrossRepository": false, "changedFiles": 3, "files": [{"path": "docs/streams/demo/README.md"}]}
]`

// nbAssertCutPartial runs the open-PR read against the fake gh and asserts the
// run says could-not-check (partial), names the cut PR #11 and its reason, and
// never says checked.
func nbAssertCutPartial(t *testing.T, reason string) {
	t.Helper()
	prev := newBriefOpenPRs
	newBriefOpenPRs = defaultNewBriefOpenPRs
	t.Cleanup(func() { newBriefOpenPRs = prev })
	var stderr bytes.Buffer
	newBriefHeldNumbers(false, "o/r", "demo", &stderr)
	got := stderr.String()
	if !strings.Contains(got, "could-not-check (partial)") || strings.Contains(got, "checked") {
		t.Errorf("a cut PR the per-PR read did not complete must report could-not-check (partial), never checked; got %q", got)
	}
	if !strings.Contains(got, "#11 (") || !strings.Contains(got, reason) {
		t.Errorf("the partial line must name the cut PR #11 and %q; got %q", reason, got)
	}
}

// regression: #8862
// TestNewBriefUnderRowPins: the newbrief fixture's fake gh starts even when
// the test runs with an admitted Verify row's git config pins set and no forge
// token variable, the environment a verifier's Verify row gives it.
func TestNewBriefUnderRowPins(t *testing.T) {
	for _, kv := range admittedRowEnv(nil) {
		if key, val, _ := strings.Cut(kv, "="); strings.HasPrefix(key, "GIT_CONFIG_") {
			t.Setenv(key, val)
		}
	}
	slUnset(t, forgeTokenVars...)
	if !admittedRowEnvMarked() {
		t.Fatal("the planted pins do not mark an admitted Verify row; the test checks nothing")
	}
	argsFile := nbFakeGH(t, nbCutPRListing, "docs/streams/demo/README.md\ndocs/streams/demo/brief-09-late.md", 0)
	prev := newBriefOpenPRs
	newBriefOpenPRs = defaultNewBriefOpenPRs
	t.Cleanup(func() { newBriefOpenPRs = prev })
	var stderr bytes.Buffer
	newBriefHeldNumbers(false, "o/r", "demo", &stderr)
	b, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("under admitted row pins the gh stub was never called: %v; stderr %q", err, stderr.String())
	}
	if lines := strings.Split(strings.TrimSpace(string(b)), "\n"); len(lines) != 2 {
		t.Fatalf("the fake gh was not launched twice (list, then the per-PR read): %q", lines)
	}
}

// regression: #8622
func TestNewBriefCutReadFails(t *testing.T) {
	nbFakeGH(t, nbCutPRListing, "", 1)
	nbAssertCutPartial(t, "its file read failed: `gh api pulls/11/files` failed: HTTP 502: per-PR read refused")
}

// regression: #8622
func TestNewBriefCutReadShort(t *testing.T) {
	nbFakeGH(t, nbCutPRListing, "docs/streams/demo/README.md\ndocs/streams/demo/brief-09-late.md", 0)
	nbAssertCutPartial(t, "#11 (2 of 3 files listed)")
}

// regression: #8622
func TestNewBriefPartialReport(t *testing.T) {
	prev := newBriefOpenPRs
	newBriefOpenPRs = func(string, string) (openPRBriefNums, error) {
		return openPRBriefNums{held: map[string][]int{}, prs: 3, partial: []string{"the listing returned 3 PRs, its limit"}}, nil
	}
	t.Cleanup(func() { newBriefOpenPRs = prev })
	var stderr bytes.Buffer
	newBriefHeldNumbers(false, "o/r", "demo", &stderr)
	got := stderr.String()
	if !strings.Contains(got, "could-not-check (partial)") || strings.Contains(got, "checked 3") {
		t.Errorf("a partial read must say could-not-check (partial), never checked; got %q", got)
	}
}

// regression: #8622
func TestOpenPRForkNotCounted(t *testing.T) {
	got, err := parseOpenPRBriefs([]byte(`[
 {"number": 5, "isCrossRepository": true, "changedFiles": 2, "files": [
   {"path": "docs/streams/demo/brief-999999-y.md"}, {"path": "docs/streams/demo/brief-07-x.md"}]},
 {"number": 6, "isCrossRepository": false, "changedFiles": 1, "files": [{"path": "docs/streams/demo/brief-08-z.md"}]}
]`), "demo", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string][]int{"8": {6}}; !reflect.DeepEqual(got.held, want) {
		t.Errorf("held = %v, want %v: a fork PR neither steers nor blocks the number", got.held, want)
	}
}

// regression: #8622
func TestOpenPRNumberBound(t *testing.T) {
	got, err := parseOpenPRBriefs([]byte(`[
 {"number": 5, "isCrossRepository": false, "changedFiles": 3, "files": [
   {"path": "docs/streams/demo/brief-9223372036854775807-x.md"},
   {"path": "docs/streams/demo/brief-99999999999999999999-y.md"},
   {"path": "docs/streams/demo/brief-10000-z.md"}]}
]`), "demo", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.held) != 0 {
		t.Errorf("held = %v: a brief number past 9999 must not be counted", got.held)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "brief-01-a.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	// A held number past the bound (from any source) does not move the default.
	num, code := newBriefResolveNumber(dir, "", map[string][]int{"9223372036854775807": {5}}, &stderr)
	if code != newBriefExitOK || num != "02" {
		t.Errorf("default with an out-of-bound held number = %q (exit %d), want 02 (exit 0)", num, code)
	}
	// An explicit number past the bound is refused.
	if num, code := newBriefResolveNumber(dir, "10000", nil, &stderr); code != newBriefExitRefuse {
		t.Errorf("--number 10000 = %q (exit %d), want a refusal (exit 2)", num, code)
	}
	// A stream already at the bound refuses rather than allotting past it.
	if err := os.WriteFile(filepath.Join(dir, "brief-9999-last.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if num, code := newBriefResolveNumber(dir, "", nil, &stderr); code != newBriefExitRefuse {
		t.Errorf("next after 9999 = %q (exit %d), want a refusal (exit 2)", num, code)
	}
}
