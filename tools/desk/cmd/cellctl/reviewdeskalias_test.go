package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDeskRoleAliasResolvesToReviewDesk proves the review desk's retired name stays a permanent
// alias through the built binary: `desk <cell> pr-review-desk` boots review-desk, a worktree and
// a model pin a cell recorded under the retired name are still honoured, a ROLES list naming both
// spellings plans one window, and a role that is neither spelling is still refused.
func TestDeskRoleAliasResolvesToReviewDesk(t *testing.T) {
	f := newRepairFixture(t)

	r := f.run(t, []string{"DRY_RUN=1"}, "desk", "example", "pr-review-desk")
	if r.code != 0 {
		t.Fatalf("desk pr-review-desk: exit %d: %s%s", r.code, r.stdout, r.stderr)
	}
	out := r.stdout + r.stderr
	if !strings.Contains(out, " role=review-desk ") || !strings.Contains(out, filepath.Join("worktrees", "review-desk")+" ") {
		t.Errorf("desk pr-review-desk did not plan review-desk in its own worktree:\n%s", out)
	}
	if strings.Contains(out, "pr-review-desk") {
		t.Errorf("the plan still names the retired role:\n%s", out)
	}

	// A worktree and a pin recorded under the retired name are reused.
	if err := os.MkdirAll(filepath.Join(f.cellDir, "worktrees", "pr-review-desk"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.writeCellEnv(t, "DESK_MODEL_pr_review_desk=haiku\n")
	r = f.run(t, []string{"DRY_RUN=1"}, "desk", "example", "review-desk")
	out = r.stdout + r.stderr
	if r.code != 0 || !strings.Contains(out, "model=haiku") || !strings.Contains(out, filepath.Join("worktrees", "pr-review-desk")) {
		t.Errorf("retired worktree or pin not honoured (exit %d):\n%s", r.code, out)
	}
	f.writeCellEnv(t, "DESK_MODEL_pr_review_desk=haiku\nDESK_MODEL_review_desk=sonnet\n")
	r = f.run(t, []string{"DRY_RUN=1"}, "desk", "example", "review-desk")
	if out = r.stdout + r.stderr; r.code != 0 || !strings.Contains(out, "model=sonnet") {
		t.Errorf("a pin under the new name must win (exit %d):\n%s", r.code, out)
	}
	if err := os.RemoveAll(filepath.Join(f.cellDir, "worktrees", "pr-review-desk")); err != nil {
		t.Fatal(err)
	}

	// Both spellings in ROLES plan one review window.
	f.writeCellEnv(t, "ROLES=\"the-desk review-desk pr-review-desk\"\n")
	r = f.run(t, []string{"DRY_RUN=1"}, "up", "example")
	out = r.stdout + r.stderr
	if n := strings.Count(out, "[dry-run] review-desk: "); r.code != 0 || n != 1 || strings.Contains(out, "pr-review-desk") {
		t.Errorf("ROLES with both spellings: exit %d, %d review windows, want one and no retired name:\n%s", r.code, n, out)
	}

	// An unknown role is refused.
	f.writeCellEnv(t, "")
	r = f.run(t, []string{"DRY_RUN=1"}, "desk", "example", "reviewer-desk")
	if r.code == 0 || !strings.Contains(r.stdout+r.stderr, "unknown role") {
		t.Errorf("reviewer-desk was not refused: exit %d: %s%s", r.code, r.stdout, r.stderr)
	}
}
