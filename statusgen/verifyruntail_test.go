package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tailRun runs one Verify row through verifyrun --dry-run in a fresh repo and
// returns verifyrun's stderr and the brief as it stands after the run.
func tailRun(t *testing.T, row string) (string, string) {
	t.Helper()
	clearAdmittedRowPins(t)
	t.Setenv("DESK_LOOP", "")
	root := t.TempDir()
	gitInit(t, root, "fixture", "fixture@example.invalid")
	runGit(t, root, "commit", "--allow-empty", "-qm", "fixture")
	tick := string(rune(96))
	brief := filepath.Join(t.TempDir(), "brief.md")
	body := "# Fixture\n\n## Verify\n\n| # | Command | Expect |\n|---|---|---|\n| 1 | " + tick + row + tick + " | exit 0 |\n\n## Evidence\n\n"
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

// regression: #9154
func TestVerifyrunNoTailBelow2(t *testing.T) {
	stderr, _ := tailRun(t, "echo statusgen-9154-ordinary >&2; exit 1")
	if strings.Contains(stderr, "output tail") || strings.Contains(stderr, "statusgen-9154-ordinary") {
		t.Fatalf("an exit-1 row is an ordinary failing check; no tail:\n%s", stderr)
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
	got := rowOutputTail(res)
	if n := strings.Count(got, "\n  | "); n != rowTailLines {
		t.Fatalf("want %d tail lines, got %d:\n%s", rowTailLines, n, got)
	}
	if strings.Contains(got, "secret-9154") || !strings.Contains(got, "[redacted]") {
		t.Fatalf("the redaction set must apply to the tail:\n%s", got)
	}
	if strings.ContainsAny(got, "\x1b\u202e") || !strings.Contains(got, `\u001B`) {
		t.Fatalf("control and format characters must be escaped:\n%q", got)
	}
	if rowOutputTail(runResult{exit: 1, output: []byte("x")}) != "" || rowOutputTail(runResult{exit: 2}) != "" {
		t.Fatal("no tail below exit 2 or for an empty output")
	}
}
