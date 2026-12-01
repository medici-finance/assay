package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A resume meets a dead run's worktree still holding the PR branch. Through the real
// allocator, the dispatch reports the four checks, names the remove line, and its hint no
// longer says to leave a proven holder alone.
//
// regression: #4827
func TestResumeOffersStaleHolder(t *testing.T) {
	r := newRealResume(t)
	home := finishedHome(t, r)
	r.git(home, "config", "--worktree", "assay.runKey", "assay--issue-7")
	r.git(home, "config", "--worktree", "assay.claimRepo", allowedRepo)
	r.git(home, "config", "--worktree", "assay.claimStore", deskkit.ClaimStoreForgeRef)

	for _, handoff := range []bool{false, true} {
		later := r.plan
		later.wtName = fmt.Sprintf("resume-stale-%d", time.Now().UnixNano())
		later.resume.handoffBrief = handoff
		refused := createDispatchWorktree(r.o, later)
		if exitCodeOf(refused.err) == 0 {
			t.Fatalf("handoff=%v: a held branch was allocated", handoff)
		}
		for _, want := range []string{"CHECKED OUT in the worktree", "clean: pass", "head pushed: pass",
			"unlocked: pass", "claim free: pass", "deskwt remove " + home} {
			if !strings.Contains(refused.stderr, want) {
				t.Fatalf("handoff=%v: missing %q:\n%s", handoff, want, refused.stderr)
			}
		}
		hint := worktreeCreateHint("worker", r.branch, refused.stderr)
		if !strings.Contains(hint, "run the `deskwt remove` line") {
			t.Fatalf("handoff=%v: hint does not offer the proven holder: %s", handoff, hint)
		}
		if _, err := os.Stat(home); err != nil {
			t.Fatalf("handoff=%v: the refusal touched the holder: %v", handoff, err)
		}
	}
}

// A kept holder never takes the offering hint, even when quoted text carries its marker.
func TestKeptHolderHintStays(t *testing.T) {
	said := "refused: branch feat/item-1 already exists and is CHECKED OUT in the worktree /x\n" +
		"  unlocked: FAIL (locked \"" + deskkit.HolderRemovableMarker + "\")\n" +
		deskkit.HolderKeptMarker + " not proven: unlocked."
	if hint := worktreeCreateHint("worker", "feat/item-1", said); strings.Contains(hint, "run the `deskwt remove` line") {
		t.Fatalf("a kept holder was offered: %s", hint)
	}
}
