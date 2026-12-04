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

// TestRetiredReviewWorktreeAdoptionIsCellScoped: cell `acme` left a pre-rename review worktree
// for its session `acme-pr-review`. Cell `acme-pr`'s renamed review session spells the same
// string, so the retired leaf is the same path. That cell must neither adopt the tree through
// role-init nor remove it through role-clean; cell `acme` itself still adopts it, and a shell
// with no cell marker does not adopt a retired-shape session's tree.
func TestRetiredReviewWorktreeAdoptionIsCellScoped(t *testing.T) {
	const session = "acme-pr-review"

	t.Run("another cell's role-init does not adopt", func(t *testing.T) {
		work := newRepo(t)
		withEnv(t, work)
		old := provisionPreRenameReviewWorktree(t, session)
		t.Setenv(deskkit.CellMarkerEnv, "acme-pr")
		var rc int
		stdout := runCapOut(t, func() { rc = run([]string{"role-init", "--role", "review-desk", "--session", session}) })
		if rc != deskkit.ExitOK {
			t.Fatalf("role-init rc = %d, want 0 (a fresh worktree of its own)", rc)
		}
		if strings.Contains(stdout, retiredReviewLeaf(session)) {
			t.Fatalf("cell acme-pr adopted cell acme's retired review worktree; stdout:\n%s", stdout)
		}
		assertExists(t, old)
		if br := mustGit(t, old, "rev-parse", "--abbrev-ref", "HEAD"); br != "pr-review-desk/"+session {
			t.Fatalf("cell acme's worktree branch = %q, want pr-review-desk/%s", br, session)
		}
	})

	t.Run("another cell's role-clean does not remove", func(t *testing.T) {
		work := newRepo(t)
		withEnv(t, work)
		old := provisionPreRenameReviewWorktree(t, session)
		t.Setenv(deskkit.CellMarkerEnv, "acme-pr")
		rc, errout := runCapErr(t, []string{"role-clean", "--role", "review-desk", "--session", session})
		if rc != deskkit.ExitOK {
			t.Fatalf("role-clean rc = %d, want 0 (noop); stderr:\n%s", rc, errout)
		}
		assertExists(t, old)
	})

	t.Run("a shell with no cell marker does not adopt", func(t *testing.T) {
		work := newRepo(t)
		withEnv(t, work)
		old := provisionPreRenameReviewWorktree(t, session)
		t.Setenv(deskkit.CellMarkerEnv, "")
		rc, errout := runCapErr(t, []string{"role-clean", "--role", "review-desk", "--session", session})
		if rc != deskkit.ExitOK {
			t.Fatalf("role-clean rc = %d, want 0 (noop); stderr:\n%s", rc, errout)
		}
		assertExists(t, old)
	})

	t.Run("the owning cell adopts", func(t *testing.T) {
		work := newRepo(t)
		withEnv(t, work)
		provisionPreRenameReviewWorktree(t, session)
		t.Setenv(deskkit.CellMarkerEnv, "acme")
		var rc int
		stdout := runCapOut(t, func() { rc = run([]string{"role-init", "--role", "review-desk", "--session", session}) })
		if rc != deskkit.ExitOK || !strings.Contains(stdout, retiredReviewLeaf(session)) {
			t.Fatalf("cell acme did not adopt its own retired review worktree: rc = %d; stdout:\n%s", rc, stdout)
		}
	})
}

// TestRoleOfWorktreePathFoldsRetiredPrefix pins the attribution itself: a new-prefix and a
// retired-prefix leaf both belong to review-desk, and a non-role leaf to no role.
func TestRoleOfWorktreePathFoldsRetiredPrefix(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		roleLeaf("review-desk", "s1"): "review-desk",
		retiredReviewLeaf("s1"):       "review-desk",
		roleLeaf("worker-desk", "s1"): "worker-desk",
		roleLeaf("feature", "s1"):     "",
	}
	for leaf, want := range cases {
		path := filepath.Join(dir, leaf)
		if got := roleOfWorktreePath(path); got != want {
			t.Errorf("roleOfWorktreePath(%q) = %q, want %q", path, got, want)
		}
	}
}
