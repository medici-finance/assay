package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// provisionPreRenameReviewWorktree makes the role worktree an earlier boot left behind when the
// review loop was still called pr-review-desk: role-init run with the old prefix in force.
// roleLeaf is the worktree leaf role-init gives a session: tracker-<prefix>-<session>.
func roleLeaf(prefix, session string) string {
	return "tracker-" + prefix + "-" + session
}

// retiredReviewLeaf is the worktree leaf a pre-rename review session was given.
func retiredReviewLeaf(session string) string { return roleLeaf("pr-review-desk", session) }

func provisionPreRenameReviewWorktree(t *testing.T, session string) string {
	t.Helper()
	saved := roleWorktreeConfig["reviewer"]
	roleWorktreeConfig["reviewer"] = roleWTConfig{branchPrefix: "pr-review-desk"}
	defer func() { roleWorktreeConfig["reviewer"] = saved }()
	if rc, stderr := runCapErr(t, []string{"role-init", "--role", "reviewer", "--session", session}); rc != deskkit.ExitOK {
		t.Fatalf("pre-rename role-init rc = %d; stderr: %s", rc, stderr)
	}
	return filepath.Join(tmpBaseDir, retiredReviewLeaf(session))
}

// TestRoleInitReusesRetiredReviewWorktree: after the rename, `role-init review-desk` adopts the
// session's existing pr-review-desk worktree instead of cutting a second one; prune attributes
// that tree to the review role, and keeps it while it holds unmerged, unpushed work.
func TestRoleInitReusesRetiredReviewWorktree(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	old := provisionPreRenameReviewWorktree(t, "s1")
	writeFile(t, filepath.Join(old, "review.txt"), "unmerged review work\n")
	mustGit(t, old, "add", "review.txt")
	mustGit(t, old, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-m", "unmerged")

	var rc int
	stdout := runCapOut(t, func() { rc = run([]string{"role-init", "--role", "review-desk", "--session", "s1"}) })
	if rc != deskkit.ExitOK {
		t.Fatalf("role-init review-desk rc = %d, want 0 (reuse)", rc)
	}
	if !strings.Contains(stdout, retiredReviewLeaf("s1")) {
		t.Fatalf("role-init did not hand back the existing worktree; stdout:\n%s", stdout)
	}
	if _, err := os.Stat(filepath.Join(tmpBaseDir, roleLeaf("review-desk", "s1"))); !os.IsNotExist(err) {
		t.Fatalf("a second, new-prefix worktree was cut beside the retired one (err=%v)", err)
	}
	if br := mustGit(t, old, "rev-parse", "--abbrev-ref", "HEAD"); br != "pr-review-desk/s1" {
		t.Fatalf("adopted worktree branch = %q, want pr-review-desk/s1", br)
	}
	if _, err := os.Stat(filepath.Join(old, "review.txt")); err != nil {
		t.Fatalf("reuse lost the worktree's work: %v", err)
	}

	// The session stopped reporting hours ago and the lock TTL is past: only the unmerged
	// work keeps the tree.
	plantBeacon(t, "s1", time.Now().Add(-6*time.Hour))
	rc, errout := runCapErr(t, []string{"prune", "--reap-dead-sessions", "--dry-run", "--lock-ttl", "1ns"})
	if rc != deskkit.ExitOK {
		t.Fatalf("prune rc = %d; stderr:\n%s", rc, errout)
	}
	assertExists(t, old)
	var line string
	for _, l := range strings.Split(errout, "\n") {
		if strings.Contains(l, resolvePath(old)) && (strings.Contains(l, "KEEP ") || strings.Contains(l, "REAP ")) {
			line = l
		}
	}
	if !strings.Contains(line, "KEEP ") || !strings.Contains(line, "role review-desk") {
		t.Fatalf("the retired-prefix review worktree is not KEPT and attributed to review-desk; plan:\n%s", errout)
	}
}

// TestRoleOfWorktreePathFoldsRetiredPrefix pins the attribution itself: a new-prefix and a
// retired-prefix leaf both belong to review-desk, and a non-role leaf to no role.
func TestRoleOfWorktreePathFoldsRetiredPrefix(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		roleLeaf("review-desk", "s1"): "review-desk",
		retiredReviewLeaf("s1"):       "review-desk",
		roleLeaf("worker-desk", "s1"): "worker-desk",
		"tracker-somebranch":          "",
	}
	for leaf, want := range cases {
		path := filepath.Join(dir, leaf)
		if got := roleOfWorktreePath(path); got != want {
			t.Errorf("roleOfWorktreePath(%q) = %q, want %q", path, got, want)
		}
	}
}
