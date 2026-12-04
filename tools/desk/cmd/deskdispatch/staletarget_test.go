package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// regression: #2746
//
// The target-directory refusal names the stale directory; the hint must hand the operator
// the exact command for THAT directory, on every lane that can hit it, not a `<path>`
// placeholder to reconstruct.
func TestHintNamesTheExactReclaimCommand(t *testing.T) {
	stale := filepath.Join(t.TempDir(), "stale-worktree-dir")
	said := "refused: target already exists (never clobbered): " + stale
	want := "`deskwt remove " + stale + "`"
	for _, kit := range []string{"worker", "verifier"} {
		got := worktreeCreateHint(kit, "feat/item-1", said)
		if !strings.Contains(got, want) {
			t.Errorf("%s hint does not carry the exact command %s:\n%s", kit, want, got)
		}
		if strings.Contains(got, "<path>") {
			t.Errorf("%s hint still leaves a <path> placeholder:\n%s", kit, got)
		}
	}
	// A message that carries no absolute path is never guessed at.
	if got := worktreeCreateHint("worker", "feat/item-1", "refused: target already exists (never clobbered)"); !strings.Contains(got, "`deskwt remove <path>`") {
		t.Errorf("a pathless refusal must keep the placeholder, not a guess:\n%s", got)
	}
}

// regression: #2746
//
// A post-claim abort whose home could not be removed leaves the worktree in place. The
// abort report must name it and the exact command that reclaims it, so the same-key
// re-dispatch is not a "target exists" dead end the operator has to diagnose by hand. That
// holds both when deskwt refuses the removal and when the claim could not be released.
func TestAbortNamesTheWorktreeItLeft(t *testing.T) {
	_, home, stderr := gateRefusal(t,
		reply{match: "deskwt remove", stderr: "refused: dirty", code: deskkit.ExitRefused})
	if want := removeCommand(home); !strings.Contains(stderr, want) {
		t.Errorf("a refused removal does not carry %s:\n%s", want, stderr)
	}
	_, home, stderr = gateRefusal(t,
		reply{match: "dispatch-claim.sh release", stderr: "forge down", code: deskkit.ExitUnverifiable})
	if want := removeCommand(home); !strings.Contains(stderr, want) {
		t.Errorf("a home kept behind a held claim does not carry %s:\n%s", want, stderr)
	}
}

// A refused worktree-create created nothing, so the report must not point at a worktree.
func TestCreateRefusalNamesNoWorktree(t *testing.T) {
	h := &heldClaim{phrase: "released"}
	err := h.settle(deskkit.Refused("step worktree-create: refused"))
	if err == nil || strings.Contains(err.Error(), "deskwt remove") {
		t.Fatalf("a run that created no worktree named one to remove: %v", err)
	}
}

// regression: #2746
func TestReclaimWhitespace(t *testing.T) {
	target := filepath.Join(t.TempDir(), "parent space", "worktree")
	want := "`deskwt remove '" + target + "'`"
	if got := reclaimCommand("refused: target already exists (never clobbered): " + target + "\n"); got != want {
		t.Fatalf("reclaim = %s, want %s", got, want)
	}
	h := &heldClaim{phrase: "released", home: target}
	if got := h.settle(deskkit.Refused("abort")).Error(); !strings.Contains(got, want) {
		t.Fatalf("settle does not quote path: %s", got)
	}
}

// regression: #2746
func TestSettleFreshHome(t *testing.T) {
	h := &heldClaim{phrase: "released", home: t.TempDir()}
	got := h.settle(deskkit.Refused("abort")).Error()
	if strings.Contains(got, "before re-dispatching") {
		t.Fatalf("fresh review home incorrectly blocks retry: %s", got)
	}
}
