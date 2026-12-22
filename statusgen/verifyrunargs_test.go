package main

import (
	"strings"
	"testing"
)

// TestVerifyrunLeftoverArgs: the flag package stops at the first positional
// argument, so a flag written after the brief path never takes effect. Each
// such command line is refused before any row runs or anything is written.
// The fixture's rows only touch marker files in the test's own temp directory.
//
// regression: #9602
func TestVerifyrunLeftoverArgs(t *testing.T) {
	f := newRowsFixture(t, "")
	const flagsFirst = "flags go before the brief path"
	cases := []struct {
		name string
		args []string
		want string // the leftover argument the refusal must name
		hint bool   // the refusal says where flags go
	}{
		{"trailing dry-run", []string{"--root", f.root, f.brief, "--dry-run"}, `"--dry-run"`, true},
		{"trailing rows", []string{"--root", f.root, f.brief, "--rows", "2"}, `"--rows" "2"`, true},
		{"trailing fail-first", []string{"--root", f.root, f.brief, "--fail-first"}, `"--fail-first"`, true},
		{"trailing check", []string{"--root", f.root, f.brief, "--check"}, `"--check"`, true},
		{"trailing help", []string{"--root", f.root, f.brief, "--help"}, `"--help"`, true},
		{"flag after a second path", []string{"--root", f.root, f.brief, "other.md", "--dry-run"}, `"other.md" "--dry-run"`, true},
		{"second path", []string{"--root", f.root, f.brief, "other.md"}, `"other.md"`, false},
		{"path beside --brief", f.args("other.md"), `"other.md"`, false},
		{"path and flag beside --brief", f.args(f.brief, "--dry-run"), `"--dry-run"`, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := getFile(t, f.brief)
			res, stderr := captureVerifyrun(t, c.args)
			if got := f.touched(t); len(got) != 0 {
				t.Errorf("a refused command line ran rows %v", got)
			}
			if after := getFile(t, f.brief); after != before {
				t.Error("a refused command line changed the brief")
				putFile(t, f.brief, before)
			}
			if res.code != verifyrunExitUsageError || !strings.Contains(stderr, c.want) || !strings.Contains(stderr, "No row ran") {
				t.Errorf("exit %d stderr %q, want a usage refusal naming %s", res.code, stderr, c.want)
			}
			if got := strings.Contains(stderr, flagsFirst); got != c.hint {
				t.Errorf("stderr %q: says %q = %v, want %v", stderr, flagsFirst, got, c.hint)
			}
		})
	}

	// The control: flags before one path is the supported form, and it runs.
	res, stderr := captureVerifyrun(t, []string{"--root", f.root, "--dry-run", "--rows", "2", f.brief})
	if res.code != verifyrunExitPass {
		t.Fatalf("control: exit %d stderr %q", res.code, stderr)
	}
	if got := strings.Join(f.touched(t), ","); got != "2" {
		t.Fatalf("control: ran rows %q, want 2", got)
	}
}
