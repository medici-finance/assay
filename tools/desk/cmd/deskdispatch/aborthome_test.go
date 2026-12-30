package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// gateRefusal runs a dispatch whose decision gate refuses AFTER the home was created, with
// extra stub replies ahead of the happy path. It returns the stub, the home and stderr.
func gateRefusal(t *testing.T, extra ...reply) (*stub, string, string) {
	t.Helper()
	return gateRefusalOf(t, nil, extra...)
}

// verifierFlags dispatch a verifier; its decision gate comes before its attestation.
var verifierFlags = []string{"--kit", "verifier", "--repo", allowedRepo, "--model", "gpt-6-astra", "--tier", "strong"}

// installVerifiable installs s with a root from which verifierFlags dispatch.
func installVerifiable(t *testing.T, s *stub) string {
	t.Helper()
	deskHome, root := s.install(t)
	plantScripts(t, root)
	pinFixtureForge(t, deskHome, allowedRepo)
	listStrong(t, deskHome, "gpt-6-astra")
	return root
}

// gateRefusalOf is gateRefusal with more flags on the command line.
func gateRefusalOf(t *testing.T, flags []string, extra ...reply) (*stub, string, string) {
	t.Helper()
	s := &stub{}
	root := installVerifiable(t, s)
	home := filepath.Join(t.TempDir(), "home")
	s.replies = append(extra, happyReplies(home)...)
	s.replies = append(s.replies,
		reply{match: "decision-issue.sh ensure", stderr: "refused: no decision surface", code: deskkit.ExitRefused})
	rc, stderr := runCapturingStderr(t, append([]string{"item-1", "--root", root, "--gate-human", "--brief", "spec.md",
		"--prompt-file", filepath.Join(t.TempDir(), "p.md")}, flags...))
	if rc == deskkit.ExitOK {
		t.Fatal("a failed decision gate must fail the dispatch")
	}
	return s, home, stderr
}

// A post-create abort that releases the claim also removes the home it created, through
// `deskwt remove` (never a raw delete). Pre-fix the home was left behind on every abort.
// regression: #6847
func TestAbortRemovesNewHome(t *testing.T) {
	s, home, stderr := gateRefusal(t)
	if !s.ran("dispatch-claim.sh release") {
		t.Fatal("the claim was not released — the precondition for this test does not hold")
	}
	if !s.ran("deskwt remove " + home) {
		t.Fatalf("the aborted dispatch left its home %s behind:\n%s", home, stderr)
	}
	if !strings.Contains(stderr, "its worktree "+home+" was removed") {
		t.Errorf("the abort must say the home was removed:\n%s", stderr)
	}
}

// A claim that could not be released keeps the home: deskwt would refuse a held run anyway,
// and the home is the evidence for the hand release.
// regression: #6847
func TestAbortKeepsHomeOnHeldClaim(t *testing.T) {
	s, _, stderr := gateRefusal(t,
		reply{match: "dispatch-claim.sh release", stderr: "forge down", code: deskkit.ExitUnverifiable})
	if s.ran("deskwt remove") {
		t.Fatalf("a home was removed while its claim stayed held:\n%s", stderr)
	}
}

// A refusal by deskwt is reported, never fatal, and never retried with force.
// regression: #6847
func TestAbortReportsRemoveRefusal(t *testing.T) {
	s, home, stderr := gateRefusal(t,
		reply{match: "deskwt remove", stderr: "refused: dirty", code: deskkit.ExitRefused})
	if !s.ran("deskwt remove " + home) {
		t.Fatalf("no removal was attempted:\n%s", stderr)
	}
	if !strings.Contains(stderr, "was NOT removed") {
		t.Errorf("the refusal must be reported:\n%s", stderr)
	}
	for _, c := range s.calls {
		if strings.Contains(strings.Join(c, " "), "--force") {
			t.Fatalf("a forced call ran: %v", c)
		}
	}
}

// A verifier's new home goes too when the gate refuses. No attestation names it yet, and left
// behind it stopped the next try with "target already exists".
// regression: #9820
func TestAbortRemovesVerifierHome(t *testing.T) {
	s, home, stderr := gateRefusalOf(t, verifierFlags)
	if !s.ran("deskwt remove "+home) || !strings.Contains(stderr, "its worktree "+home+" was removed") {
		t.Fatalf("the refused verifier dispatch left its home %s behind:\n%s", home, stderr)
	}
}

// From the attestation on a record may name the verifier's home, so an abort keeps it.
// regression: #9820
func TestAbortKeepsAttestedHome(t *testing.T) {
	s := &stub{}
	root := installVerifiable(t, s)
	attestVerifierDispatchFn = func(dispatchOpts, string, string) (string, error) { // s.install restores it
		return "", errors.New("the record was opened and not closed")
	}
	home := filepath.Join(t.TempDir(), "home")
	s.replies = happyReplies(home)
	rc, stderr := runCapturingStderr(t, append([]string{"item-1", "--root", root, "--brief", "spec.md",
		"--prompt-file", filepath.Join(t.TempDir(), "p.md")}, verifierFlags...))
	if rc != deskkit.ExitUnverifiable || !strings.Contains(stderr, "retained worktree "+home) {
		t.Fatalf("rc = %d, want %d naming the retained home:\n%s", rc, deskkit.ExitUnverifiable, stderr)
	}
	if s.ran("deskwt remove") {
		t.Fatalf("a home that an attestation may name was removed: %v", s.calls)
	}
}
