package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// oddTemp makes every later t.TempDir() of this test sit under a directory called name.
// TempDir reads GOTMPDIR where it is set and TMPDIR otherwise.
func oddTemp(t *testing.T, name string) {
	t.Helper()
	root, err := os.MkdirTemp("", "q")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(root); err != nil {
			t.Errorf("remove %s: %v", root, err)
		}
	})
	odd := filepath.Join(root, name)
	if err := os.Mkdir(odd, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", odd)
	t.Setenv("GOTMPDIR", odd)
}

// regression: #9665
func TestHeldRemoveCmdQuoted(t *testing.T) {
	for _, name := range []string{"a b", "a;b"} {
		t.Run(name, func(t *testing.T) {
			oddTemp(t, name)
			_, home, resume := heldResume(t)
			rc, stderr := runCapErr(t, resume)
			if rc != deskkit.ExitRefused {
				t.Fatalf("rc=%d, want refused:\n%s", rc, stderr)
			}
			if !strings.Contains(home, name) {
				t.Fatalf("fixture home %q is not under %q", home, name)
			}
			wantAll(t, stderr, "(`deskwt remove '"+home+"'`)", "\n  deskwt remove '"+home+"'")
		})
	}
}

// regression: #9665
func TestStaleRemoveCmdQuoted(t *testing.T) {
	for _, name := range []string{"a b", "a;b"} {
		t.Run(name, func(t *testing.T) {
			oddTemp(t, name)
			work := newRepo(t)
			withEnv(t, work)
			target := sweptRoleWorktree(t, "keep")
			if !strings.Contains(target, name) {
				t.Fatalf("fixture worktree %q is not under %q", target, name)
			}
			mustGit(t, work, "worktree", "unlock", target)
			rc, stderr := runCapErr(t, []string{"role-init", "--role", "verifier", "--session", "keep"})
			if rc != deskkit.ExitRefused {
				t.Fatalf("rc=%d, want refused:\n%s", rc, stderr)
			}
			wantAll(t, stderr, "`deskwt remove '"+target+"'`")
		})
	}
}

// A branch name is forge data, and git allows `;`, `$` and `(` in one.
//
// regression: #9665
func TestBranchCmdQuoted(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	const br = "col;$(id)"
	branchAhead(t, work, br)

	_, err := reclaimStaleBranch(nil, work, br, "refs/remotes/origin/main")
	if err == nil {
		t.Fatal("want a refusal")
	}
	wantAll(t, err.Error(), "(`git branch -D '"+br+"'`)")

	// With no upstream, a base that does not resolve leaves the commits uncounted.
	mustGit(t, work, "branch", "--unset-upstream", br)
	_, err = reclaimStaleBranch(nil, work, br, "refs/heads/no;such")
	if err == nil {
		t.Fatal("want could-not-check")
	}
	wantAll(t, err.Error(), "(`git log 'refs/heads/no;such.."+br+"'`)")
}
