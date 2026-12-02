package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitquiet/goquiet"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
)

// fakeGHSource is compiled in TestMain into a temp dir placed first on PATH.
// It reads FAKEGH_STATE env to return the right PR JSON or a "not found" error.
const fakeGHSource = `package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "api" {
		if log := os.Getenv("FAKEGH_ARGLOG"); log != "" {
			_ = os.WriteFile(log, []byte(strings.Join(os.Args[1:], " ")), 0o644)
		}
		rest := os.Getenv("FAKEGH_REST")
		if rest == "" || rest == "ERROR" {
			fmt.Fprintln(os.Stderr, "gh: HTTP 404: Not Found")
			os.Exit(1)
		}
		fmt.Println(rest)
		os.Exit(0)
	}
	state := os.Getenv("FAKEGH_STATE")
	if state == "RESOLVE" {
		fmt.Fprintln(os.Stderr, "GraphQL: Could not resolve to a Repository with the name 'example-org/tracker'. (repository)")
		os.Exit(1)
	}
	if state == "EMPTY" {
		os.Exit(0)
	}
	if state == "CRASH" {
		fmt.Fprintln(os.Stderr, "gh: connection refused")
		os.Exit(1)
	}
	if state == "NONE" || state == "" {
		fmt.Fprintln(os.Stderr, "no pull requests found for branch test-branch")
		os.Exit(1)
	}
	if state == "GARBAGE" {
		fmt.Println("not json")
		os.Exit(0)
	}
	fmt.Printf("{\"state\":%q,\"number\":42}\n", state)
	os.Exit(0)
}
`

var (
	fakeGHDir string
	origPATH  string
)

// TestMain installs the roster fixture, runs the suite through runTests (whose defers
// fire, unlike anything deferred here), then hands the exit code through
// finishFixtureRoster so the fixture HOME is removed and proven gone before os.Exit (#1195).
func TestMain(m *testing.M) {
	rosterCleanup, rerr := installFixtureRoster()
	if rerr != nil {
		panic("cannot install the test-fixture roster: " + rerr.Error())
	}
	os.Exit(finishFixtureRoster(rosterCleanup, runTests(m)))
}

func runTests(m *testing.M) int {
	origPATH = os.Getenv("PATH")
	dir, err := os.MkdirTemp("", "deskpushguard-fakegh")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	if werr := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module fakegh\n\ngo 1.25\n"), 0o644); werr != nil {
		fmt.Fprintln(os.Stderr, werr)
		return 1
	}
	if werr := os.WriteFile(filepath.Join(dir, "main.go"), []byte(fakeGHSource), 0o644); werr != nil {
		fmt.Fprintln(os.Stderr, werr)
		return 1
	}
	build := exec.Command("go", "build", "-o", filepath.Join(dir, "gh"), ".")
	build.Dir = dir
	build.Env = fakeBuildEnv()
	if out, berr := goquiet.Cmd(build).CombinedOutput(); berr != nil {
		fmt.Fprintf(os.Stderr, "build fake gh: %v\n%s\n", berr, out)
		return 1
	}
	fakeGHDir = dir
	return gitquiet.Run(m)
}

func withFakeGH(t *testing.T) {
	t.Helper()
	t.Setenv("PATH", fakeGHDir+string(os.PathListSeparator)+origPATH)
	fixtureHome := t.TempDir()
	t.Setenv("HOME", fixtureHome)
	plantFixtureRoster(t, fixtureHome)
	t.Setenv("DESK_TOOLS_DISABLED", "")
	t.Setenv("DESKPUSHGUARD_FAKE_STATE", "") // clear test seam
	// Replace execCommand so the tool runs the real gh (our fake).
	oldExec := execCommand
	execCommand = exec.Command
	t.Cleanup(func() { execCommand = oldExec })
}

// stdinString returns a reader from a string.
func stdinString(s string) *strings.Reader {
	return strings.NewReader(s)
}

// --- Unit: parseRepo ---

func TestParseRepo(t *testing.T) {
	cases := map[string]string{
		"https://github.com/example-org/tracker.git":              "example-org/tracker",
		"https://github.com/example-org/agents":                   "example-org/agents",
		"git@github.com:example-org/examples.git":                 "example-org/examples",
		"ssh://git@github.com/example-org/example-reconciler.git": "example-org/example-reconciler",
	}
	for in, want := range cases {
		got, err := parseRepo(in)
		if err != nil || got != want {
			t.Errorf("parseRepo(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

// --- Unit: parseRef ---

func TestParseRef(t *testing.T) {
	tests := []struct {
		line   string
		branch string
		ok     bool
	}{
		{"refs/heads/feature-branch x refs/heads/feature-branch y", "feature-branch", true},
		{"refs/heads/merged-fixture x refs/heads/merged-fixture y", "merged-fixture", true},
		// Slashed house-convention branches must keep their FULL name so fetchPR
		// can find the PR — filepath.Base would collapse these to the leaf and
		// defeat the guard (#267).
		{"refs/heads/fix/issue-108 x refs/heads/fix/issue-108 y", "fix/issue-108", true},
		{"refs/heads/claude/session-42 x refs/heads/claude/session-42 y", "claude/session-42", true},
		{"refs/heads/brief/desk-10 x refs/heads/brief/desk-10 y", "brief/desk-10", true},
		{"refs/heads/docs/readme-fix x refs/heads/docs/readme-fix y", "docs/readme-fix", true},
		{"refs/tags/v1.0 x refs/tags/v1.0 y", "v1.0", true},
		// Detached-HEAD update push: `git push origin HEAD:refs/heads/<branch>`, the shape a
		// resume/shepherd worker uses to update an existing PR branch from an isolated
		// worktree. The LOCAL ref is `HEAD`; the branch must be derived from the REMOTE ref so
		// the foreign-commit self-exclusion compares against origin/<realbranch> (matching the
		// branch's own already-published commits) instead of a nonexistent origin/HEAD, which
		// misreported the PR's own head as a foreign commit (#22).
		{"HEAD deadbeef refs/heads/brief/example-04 0000000000000000000000000000000000000000", "brief/example-04", true},
		{"HEAD deadbeef refs/heads/mine 0000000000000000000000000000000000000000", "mine", true},
		// Neither side names a real branch (a bare-HEAD line): nothing to guard.
		{"HEAD deadbeef HEAD 0000000000000000000000000000000000000000", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		ref, ok := parseRef(tt.line)
		if ok != tt.ok {
			t.Errorf("parseRef(%q) ok = %v, want %v", tt.line, ok, tt.ok)
		}
		if ok && ref.branch != tt.branch {
			t.Errorf("parseRef(%q) branch = %q, want %q", tt.line, ref.branch, tt.branch)
		}
	}
}

// --- Integration tests (using fake gh) ---

func TestMergedBranchBlocked(t *testing.T) {
	withFakeGH(t)
	t.Setenv("FAKEGH_STATE", "MERGED")
	stdin := stdinString("refs/heads/test-branch x refs/heads/test-branch y\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/example-org/tracker.git"}, stdin, &stderr)
	if rc != deskkit.ExitRefused {
		t.Fatalf("MERGED branch rc = %d, want %d (ExitRefused). stderr: %s", rc, deskkit.ExitRefused, stderr.String())
	}
	if !strings.Contains(stderr.String(), "MERGED") {
		t.Errorf("expected stderr to mention MERGED, got: %s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "refusing") {
		t.Errorf("expected stderr to say 'refusing', got: %s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "DONE") {
		t.Errorf("expected stderr to mention DONE/new branch, got: %s", stderr.String())
	}
}

func TestClosedBranchBlocked(t *testing.T) {
	withFakeGH(t)
	t.Setenv("FAKEGH_STATE", "CLOSED")
	stdin := stdinString("refs/heads/test-branch x refs/heads/test-branch y\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/example-org/tracker.git"}, stdin, &stderr)
	if rc != deskkit.ExitRefused {
		t.Fatalf("CLOSED branch rc = %d, want %d (ExitRefused)", rc, deskkit.ExitRefused)
	}
	if !strings.Contains(stderr.String(), "CLOSED") {
		t.Errorf("expected stderr to mention CLOSED, got: %s", stderr.String())
	}
}

func TestOpenBranchAllowed(t *testing.T) {
	withFakeGH(t)
	t.Setenv("FAKEGH_STATE", "OPEN")
	stdin := stdinString("refs/heads/test-branch x refs/heads/test-branch y\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/example-org/tracker.git"}, stdin, &stderr)
	if rc != deskkit.ExitOK {
		t.Fatalf("OPEN branch rc = %d, want %d (ExitOK). stderr: %s", rc, deskkit.ExitOK, stderr.String())
	}
}

func TestNoPRAllowed(t *testing.T) {
	withFakeGH(t)
	t.Setenv("FAKEGH_STATE", "NONE")
	stdin := stdinString("refs/heads/test-branch x refs/heads/test-branch y\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/example-org/tracker.git"}, stdin, &stderr)
	if rc != deskkit.ExitOK {
		t.Fatalf("no-PR branch rc = %d, want %d (ExitOK). stderr: %s", rc, deskkit.ExitOK, stderr.String())
	}
}

func TestGHErrorAllowedFailOpen(t *testing.T) {
	withFakeGH(t)
	t.Setenv("FAKEGH_STATE", "CRASH")
	stdin := stdinString("refs/heads/test-branch x refs/heads/test-branch y\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/example-org/tracker.git"}, stdin, &stderr)
	if rc != deskkit.ExitOK {
		t.Fatalf("gh-error branch rc = %d, want %d (ExitOK; fail-open). stderr: %s", rc, deskkit.ExitOK, stderr.String())
	}
	if !strings.Contains(stderr.String(), "fail-open") {
		t.Errorf("expected stderr to mention fail-open on error, got: %s", stderr.String())
	}
}

func TestGarbageOutputAllowedFailOpen(t *testing.T) {
	withFakeGH(t)
	t.Setenv("FAKEGH_STATE", "GARBAGE")
	stdin := stdinString("refs/heads/test-branch x refs/heads/test-branch y\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/example-org/tracker.git"}, stdin, &stderr)
	if rc != deskkit.ExitOK {
		t.Fatalf("garbage-gh-output rc = %d, want 0 (ExitOK; fail-open)", rc)
	}
}

// --- LOOKUP-FAILED and the REST fallback (#8022) ---

// runLookup runs the guard for test-branch with gh's GraphQL lookup answering graphql and the
// REST pulls endpoint answering rest ("ERROR" or unset fails it).
func runLookup(t *testing.T, graphql, rest string) (int, string) {
	t.Helper()
	withFakeGH(t)
	t.Setenv("FAKEGH_STATE", graphql)
	t.Setenv("FAKEGH_REST", rest)
	stdin := stdinString("refs/heads/test-branch x refs/heads/test-branch y\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/example-org/tracker.git"}, stdin, &stderr)
	return rc, stderr.String()
}

// Case 1 — lookup error: GraphQL and REST both fail. Allowed for now, but announced as a
// distinct non-pass state.
//
// regression: #8022
func TestLookupErrorIsLoudNotPass(t *testing.T) {
	rc, out := runLookup(t, "RESOLVE", "ERROR")
	if rc != deskkit.ExitOK {
		t.Fatalf("lookup-failed rc = %d, want %d (allowed for now). stderr: %s", rc, deskkit.ExitOK, out)
	}
	for _, want := range []string{"LOOKUP-FAILED for test-branch", "did NOT run", "NOT a pass", "Could not resolve", "REST fallback"} {
		if !strings.Contains(out, want) {
			t.Errorf("lookup-failed stderr lacks %q:\n%s", want, out)
		}
	}
}

// An unparseable or empty answer from either lookup is LOOKUP-FAILED too, never the silent
// "no PR" it used to collapse into.
//
// regression: #8022
func TestBadAnswerIsLookupFailed(t *testing.T) {
	cases := []struct{ name, graphql, rest string }{
		{"graphql garbage", "GARBAGE", "ERROR"},
		{"graphql empty", "EMPTY", "ERROR"},
		{"rest garbage", "RESOLVE", "not json"},
		{"rest unknown state", "RESOLVE", `[{"number":4,"state":"draft"}]`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rc, out := runLookup(t, c.graphql, c.rest)
			if rc != deskkit.ExitOK || !strings.Contains(out, "LOOKUP-FAILED for test-branch") {
				t.Errorf("%s: rc = %d, want 0 with a LOOKUP-FAILED notice. stderr:\n%s", c.name, rc, out)
			}
		})
	}
}

// Case 2 — no PR found: GraphQL fails, REST answers an empty list, which is a positive
// "no PR" and allows the push with no failure notice.
//
// regression: #8022
func TestRESTFallbackNoPR(t *testing.T) {
	rc, out := runLookup(t, "RESOLVE", "[]")
	if rc != deskkit.ExitOK {
		t.Fatalf("REST no-PR rc = %d, want 0. stderr: %s", rc, out)
	}
	if strings.Contains(out, "LOOKUP-FAILED") || strings.Contains(out, "cannot query PR") {
		t.Errorf("REST answered \"no PR\", yet the guard reported a failed lookup:\n%s", out)
	}
}

// Case 3 — PR found: GraphQL fails and REST finds the PR, so the merged/closed check runs.
//
// regression: #8022
func TestRESTFallbackFindsPR(t *testing.T) {
	cases := []struct {
		name, rest string
		rc         int
		want       string
	}{
		{"merged", `[{"number":7,"state":"closed","merged_at":"2026-01-01T00:00:00Z"}]`, deskkit.ExitRefused, "PR #7 for test-branch is MERGED"},
		{"closed", `[{"number":8,"state":"closed","merged_at":null}]`, deskkit.ExitRefused, "PR #8 for test-branch is CLOSED"},
		{"open preferred", `[{"number":9,"state":"closed","merged_at":"2026-01-01T00:00:00Z"},{"number":3,"state":"open","merged_at":null}]`, deskkit.ExitOK, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			argLog := filepath.Join(t.TempDir(), "args")
			t.Setenv("FAKEGH_ARGLOG", argLog)
			rc, out := runLookup(t, "RESOLVE", c.rest)
			if rc != c.rc {
				t.Fatalf("rc = %d, want %d. stderr:\n%s", rc, c.rc, out)
			}
			if c.want != "" && !strings.Contains(out, c.want) {
				t.Errorf("stderr lacks %q:\n%s", c.want, out)
			}
			if strings.Contains(out, "LOOKUP-FAILED") {
				t.Errorf("REST found the PR, yet the guard reported a failed lookup:\n%s", out)
			}
			args, err := os.ReadFile(argLog)
			if err != nil {
				t.Fatalf("the REST fallback never called gh api: %v", err)
			}
			for _, want := range []string{"repos/example-org/tracker/pulls", "head=example-org:test-branch", "state=all"} {
				if !strings.Contains(string(args), want) {
					t.Errorf("gh api args %q lack %q", args, want)
				}
			}
		})
	}
}

func TestDESKPUSHGUARD_OFF(t *testing.T) {
	withFakeGH(t)
	t.Setenv("DESKPUSHGUARD_OFF", "1")
	stdin := stdinString("refs/heads/test-branch x refs/heads/test-branch y\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/example-org/tracker.git"}, stdin, &stderr)
	if rc != deskkit.ExitOK {
		t.Fatalf("DESKPUSHGUARD_OFF=1 rc = %d, want 0 (ExitOK)", rc)
	}
	if !strings.Contains(stderr.String(), "DESKPUSHGUARD_OFF=1") {
		t.Errorf("expected stderr to mention DESKPUSHGUARD_OFF=1 override, got: %s", stderr.String())
	}
}

func TestMultiRefBlockedIfAnyMerged(t *testing.T) {
	withFakeGH(t)
	t.Setenv("FAKEGH_STATE", "MERGED")
	stdin := stdinString("refs/heads/branch-ok x refs/heads/branch-ok y\nrefs/heads/branch-bad x refs/heads/branch-bad y\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/example-org/tracker.git"}, stdin, &stderr)
	if rc != deskkit.ExitRefused {
		t.Fatalf("multi-ref with MERGED rc = %d, want %d (ExitRefused). stderr: %s", rc, deskkit.ExitRefused, stderr.String())
	}
	// Both branches are checked via fake gh so both return MERGED; ensure both named.
	if !strings.Contains(stderr.String(), "branch-ok") {
		t.Errorf("expected stderr to mention branch-ok, got: %s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "branch-bad") {
		t.Errorf("expected stderr to mention branch-bad, got: %s", stderr.String())
	}
}

func TestEmptyStdinAllowed(t *testing.T) {
	withFakeGH(t)
	stdin := stdinString("\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/example-org/tracker.git"}, stdin, &stderr)
	if rc != deskkit.ExitOK {
		t.Fatalf("empty stdin rc = %d, want 0 (ExitOK)", rc)
	}
}

func TestFAKESTATE_MERGED_Blocked(t *testing.T) {
	withFakeGH(t)
	t.Setenv("DESKPUSHGUARD_FAKE_STATE", "MERGED")
	stdin := stdinString("refs/heads/merged-fixture x refs/heads/merged-fixture y\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/example-org/tracker.git"}, stdin, &stderr)
	if rc != deskkit.ExitRefused {
		t.Fatalf("FAKE_STATE=MERGED rc = %d, want %d (ExitRefused)", rc, deskkit.ExitRefused)
	}
}

func TestFAKESTATE_OPEN_Allowed(t *testing.T) {
	withFakeGH(t)
	t.Setenv("DESKPUSHGUARD_FAKE_STATE", "OPEN")
	stdin := stdinString("refs/heads/open-fixture x refs/heads/open-fixture y\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/example-org/tracker.git"}, stdin, &stderr)
	if rc != deskkit.ExitOK {
		t.Fatalf("FAKE_STATE=OPEN rc = %d, want 0 (ExitOK)", rc)
	}
}

func TestFAKESTATE_OFF_MERGED_Warns(t *testing.T) {
	withFakeGH(t)
	t.Setenv("DESKPUSHGUARD_FAKE_STATE", "MERGED")
	t.Setenv("DESKPUSHGUARD_OFF", "1")
	stdin := stdinString("refs/heads/merged-fixture x refs/heads/merged-fixture y\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "https://github.com/example-org/tracker.git"}, stdin, &stderr)
	if rc != deskkit.ExitOK {
		t.Fatalf("FAKE_STATE=MERGED + OFF=1 rc = %d, want 0 (ExitOK)", rc)
	}
	if !strings.Contains(stderr.String(), "DESKPUSHGUARD_OFF=1") {
		t.Errorf("expected stderr to mention DESKPUSHGUARD_OFF=1 override warning, got: %s", stderr.String())
	}
}

func TestVersionPrints(t *testing.T) {
	var stderr strings.Builder
	rc := run([]string{"--version"}, strings.NewReader(""), &stderr)
	if rc != deskkit.ExitOK {
		t.Fatalf("--version rc = %d, want 0", rc)
	}
}

func TestUnparseableRemoteAllowedFailOpen(t *testing.T) {
	withFakeGH(t)
	stdin := stdinString("refs/heads/test-branch x refs/heads/test-branch y\n")
	var stderr strings.Builder
	rc := run([]string{"origin", "not-a-valid-url"}, stdin, &stderr)
	if rc != deskkit.ExitOK {
		t.Fatalf("unparseable remote rc = %d, want 0 (ExitOK; fail-open)", rc)
	}
}
