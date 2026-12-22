package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// dryrungate_test.go — a --dry-run on a human-gated branch is previewed, never refused by the
// main-branch gate, and never writes; the same command without --dry-run still meets the gate.

// gateRefusal is the text the main-branch gate refuses with (draftroute.go).
const gateRefusal = "is human-gated — a forge commit lands on the remote branch immediately"

// dryGateShapes are the shapes gateMain refuses on an unsanctioned main: the two that have no
// draft route, and a landing that names no --root.
func dryGateShapes(t *testing.T) map[string]func(*testing.T) (*fakeForge, *bytes.Buffer, []string) {
	return map[string]func(*testing.T) (*fakeForge, *bytes.Buffer, []string){
		"remove-superseded": func(t *testing.T) (*fakeForge, *bytes.Buffer, []string) {
			f, errBuf, older, newer, _ := supersedeFixture(t)
			return f, errBuf.(*bytes.Buffer), []string{"--remove-superseded", older, "--superseded-by", newer}
		},
		"evidence-no-root": func(t *testing.T) (*fakeForge, *bytes.Buffer, []string) {
			f, errBuf := setupFake(t)
			f.setFile(gatedPath, "old\n")
			// No --root: the repo-relative file is read from the working directory.
			t.Chdir(rootWithFile(t, gatedPath, "old\nrow\n"))
			return f, errBuf, []string{"--evidence-file", gatedPath}
		},
	}
}

// regression: dry-run before gateMain
func TestDryRunNotGated(t *testing.T) {
	for name, shape := range dryGateShapes(t) {
		t.Run(name, func(t *testing.T) {
			f, errBuf, extra := shape(t)
			t.Setenv("VERIFIER_MAIN_OK", "")
			code := run(append([]string{"example-org/tracker", "main", "--dry-run"}, extra...))
			if code != deskkit.ExitOK {
				t.Fatalf("dry-run exit = %d, want 0 (stderr %q)", code, errBuf.String())
			}
			out := stdout.(*bytes.Buffer).String()
			if !strings.Contains(out, "dry-run plan") {
				t.Fatalf("no dry-run plan printed: %q", out)
			}
			// The preview says the real run would be refused, so it is not read as a clearance.
			if !strings.Contains(out, "a real run would be refused") || !strings.Contains(out, gateRefusal) {
				t.Fatalf("dry-run does not say the real run meets the gate: %q", out)
			}
			if f.putCalls != 0 || len(f.writes) != 0 || len(f.changes) != 0 {
				t.Fatalf("dry-run wrote: puts=%d writes=%d changes=%d", f.putCalls, len(f.writes), len(f.changes))
			}
		})
	}
}

// Control: the same commands without --dry-run are still refused by the gate, before any
// forge call.
// regression: dry-run before gateMain
func TestRealRunStillGated(t *testing.T) {
	for name, shape := range dryGateShapes(t) {
		t.Run(name, func(t *testing.T) {
			f, errBuf, extra := shape(t)
			t.Setenv("VERIFIER_MAIN_OK", "")
			code := run(append([]string{"example-org/tracker", "main"}, extra...))
			if code != deskkit.ExitRefused || !strings.Contains(errBuf.String(), gateRefusal) {
				t.Fatalf("exit = %d, want %d with the gate refusal (stderr %q)", code, deskkit.ExitRefused, errBuf.String())
			}
			if len(f.hits) != 0 || len(f.writes) != 0 {
				t.Fatalf("gate refusal reached the forge: hits=%v writes=%d", f.hits, len(f.writes))
			}
		})
	}
}

// A dry run that the gate would refuse still cannot write to the gated branch: the backstop
// wraps its forge exactly as it wraps the draft route's.
// regression: dry-run before gateMain
func TestDryRunBaseNeverWritten(t *testing.T) {
	f, _ := setupFake(t)
	ac := &auditCtx{}
	t.Setenv("VERIFIER_MAIN_OK", "")
	if _, err := gateMain("main", "", true, true, ac); err != nil {
		t.Fatalf("dry-run gate = %v, want a preview", err)
	}
	_, err := ac.guardBase(f).WriteFile(deskkit.ForgeRepo{}, deskkit.WriteFileInput{File: "docs/a.md", Branch: "main"})
	if err == nil || f.putCalls != 0 {
		t.Fatalf("write to main under a gated dry run = %v (puts=%d), want a refusal", err, f.putCalls)
	}
}
