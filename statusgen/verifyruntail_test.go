package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tailRun runs one Verify row expecting exit 0 through verifyrun --dry-run in
// a fresh repo and returns verifyrun's stderr and the brief as it stands after
// the run.
func tailRun(t *testing.T, row string) (string, string) {
	t.Helper()
	return tailRunExpect(t, row, "exit 0")
}

// tailRunExpect is tailRun with the row's Expect cell given.
func tailRunExpect(t *testing.T, row, expect string) (string, string) {
	t.Helper()
	clearAdmittedRowPins(t)
	t.Setenv("DESK_LOOP", "")
	root := t.TempDir()
	gitInit(t, root, "fixture", "fixture@example.invalid")
	runGit(t, root, "commit", "--allow-empty", "-qm", "fixture")
	tick := string(rune(96))
	brief := filepath.Join(t.TempDir(), "brief.md")
	body := "# Fixture\n\n## Verify\n\n| # | Command | Expect |\n|---|---|---|\n| 1 | " + tick + row + tick + " | " + expect + " |\n\n## Evidence\n\n"
	if err := os.WriteFile(brief, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	_, stderr := captureVerifyrun(t, []string{"--brief", brief, "--root", root, "--dry-run"})
	after, err := os.ReadFile(brief)
	if err != nil {
		t.Fatal(err)
	}
	return stderr, string(after)
}

// regression: #9154
func TestVerifyrunKeepsExit2Tail(t *testing.T) {
	// A row that says it could not look (exit 2) leaves the reason on the
	// console, not only as a digest. The second case is a planted instance of
	// the same class: a command not found (exit 127).
	for name, tc := range map[string]struct{ row, want string }{
		"exit 2":   {"echo statusgen-9154 could not take the diff >&2; exit 2", "statusgen-9154 could not take the diff"},
		"exit 127": {"nosuchcmd-9154-xyz", "nosuchcmd-9154-xyz"},
	} {
		t.Run(name, func(t *testing.T) {
			stderr, brief := tailRun(t, tc.row)
			if !strings.Contains(stderr, "row 1: output tail (exit=") || !strings.Contains(stderr, "| ") || !strings.Contains(stderr, tc.want) {
				t.Fatalf("stderr must carry the row's output tail naming %q:\n%s", tc.want, stderr)
			}
			if strings.Contains(brief, "output tail") {
				t.Fatalf("the tail is console-only; it reached the brief:\n%s", brief)
			}
		})
	}
}

// regression: #7192
func TestVerifyrunKeepsFailTail(t *testing.T) {
	// A row that ran and failed its Expect leaves the end of its output on the
	// console, so a failure seen only inside an admitted lane, where nobody can
	// re-run the row by hand, still names its cause. The second case is a
	// planted instance of the same class: a row that fails by exiting 0.
	for name, tc := range map[string]struct{ row, expect, want string }{
		"exit 1, expected 0": {"printf 'statusgen-%s\\n' '7192 --- FAIL: TestFixture' >&2; exit 1", "exit 0", "statusgen-7192 --- FAIL: TestFixture"},
		"exit 0, expected 1": {"printf 'statusgen-%s\\n' '7192 unexpectedly fine'", "exit 1", "statusgen-7192 unexpectedly fine"},
	} {
		t.Run(name, func(t *testing.T) {
			stderr, brief := tailRunExpect(t, tc.row, tc.expect)
			if !strings.Contains(stderr, "row 1: output tail (exit=") || !strings.Contains(stderr, tc.want) {
				t.Fatalf("stderr must carry the failing row's output tail naming %q:\n%s", tc.want, stderr)
			}
			// The marker is assembled at run time, so it is in the brief only
			// if the output reached it.
			if strings.Contains(brief, "output tail") || strings.Contains(brief, "statusgen-7192") {
				t.Fatalf("the tail is console-only; it reached the brief:\n%s", brief)
			}
		})
	}
}

// regression: #9154
func TestVerifyrunNoTailOnPass(t *testing.T) {
	// A row that passed its Expect leaves no tail, whether it exited 0 or the
	// row expected its exit 1.
	for name, tc := range map[string]struct{ row, expect string }{
		"exit 0": {"echo statusgen-9154-ordinary >&2; exit 0", "exit 0"},
		"exit 1": {"echo statusgen-9154-ordinary >&2; exit 1", "exit 1"},
	} {
		t.Run(name, func(t *testing.T) {
			stderr, _ := tailRunExpect(t, tc.row, tc.expect)
			if strings.Contains(stderr, "output tail") || strings.Contains(stderr, "statusgen-9154-ordinary") {
				t.Fatalf("a passing row has no tail:\n%s", stderr)
			}
		})
	}
}

// regression: #9154
func TestRowOutputTailBounds(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 50; i++ {
		b.WriteString("line ")
		b.WriteString(strings.Repeat("x", i))
		b.WriteString("\n")
	}
	b.WriteString("secret-9154 \x1b[2Jcleared\u202e\n")
	res := runResult{exit: 2, output: []byte(b.String()), redact: strings.NewReplacer("secret-9154", "[redacted]")}
	got := rowOutputTail(res, stateCouldNotRun)
	if n := strings.Count(got, "\n  | "); n != rowTailLines {
		t.Fatalf("want %d tail lines, got %d:\n%s", rowTailLines, n, got)
	}
	if strings.Contains(got, "secret-9154") || !strings.Contains(got, "[redacted]") {
		t.Fatalf("the redaction set must apply to the tail:\n%s", got)
	}
	if strings.ContainsAny(got, "\x1b\u202e") || !strings.Contains(got, `\u001B`) {
		t.Fatalf("control and format characters must be escaped:\n%q", got)
	}
	if rowOutputTail(runResult{exit: 1, output: []byte("x")}, statePass) != "" || rowOutputTail(runResult{exit: 2}, stateCouldNotRun) != "" {
		t.Fatal("no tail for a passing row below exit 2 or for an empty output")
	}
	if rowOutputTail(runResult{exit: 1, output: []byte("x")}, stateFail) == "" {
		t.Fatal("a failing row keeps its tail")
	}
}
