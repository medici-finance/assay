package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSessionRootsLostTree: a per-session tree whose folder is gone while git still has it is made
// again when cellctl's own lock for this cell, or none, is on it. Anybody else's lock, and a
// commit of the lost tree that origin/main does not contain, leave git's record as it is.
func TestSessionRootsLostTree(t *testing.T) {
	const name = "example-org/example-repo"
	relock := func(args ...string) func(t *testing.T, shared, wt string) {
		return func(t *testing.T, shared, wt string) {
			srGit(t, shared, "worktree", "unlock", wt)
			if len(args) > 0 {
				srGit(t, shared, append(append([]string{"worktree"}, args...), wt)...)
			}
		}
	}
	for _, tc := range []struct {
		name   string
		before func(t *testing.T, shared, wt string)
		refuse string
	}{
		{"own lock", func(*testing.T, string, string) {}, ""},
		{"no lock", relock(), ""},
		{"another reason", relock("lock", "--reason", "on a disk that is away"), "locked for another reason"},
		{"another cell", relock("lock", "--reason", "cellctl other-cell/verify-desk session root"), "locked for another reason"},
		{"no reason", relock("lock"), "locked for another reason"},
		{"own lock and a local commit", func(t *testing.T, _, wt string) {
			srGit(t, wt, "commit", "-q", "--allow-empty", "-m", "local")
		}, "does not contain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			origin, shared := srWorld(t)
			c := srCell(t)
			wired := srWired(t, nil)
			c.prepareSessionRoots(name + "=" + shared)
			wt := c.sessionRootPath(name)
			tc.before(t, shared, wt)
			must(t, os.RemoveAll(wt))
			known := srGit(t, shared, "worktree", "list", "--porcelain")
			next := srPushMain(t, origin, "two")

			err := c.refreshSessionRootsPass()
			if tc.refuse != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refuse) {
					t.Fatalf("err = %v, want %q", err, tc.refuse)
				}
				if now := srGit(t, shared, "worktree", "list", "--porcelain"); now != known {
					t.Fatalf("git's record changed:\n%s\nwas\n%s", now, known)
				}
				if _, err := os.Lstat(wt); !os.IsNotExist(err) {
					t.Fatalf("the refused tree was made: %v", err)
				}
				return
			}
			must(t, err)
			if head := srGit(t, wt, "rev-parse", "HEAD"); head != next || len(*wired) != 2 {
				t.Fatalf("remade at %s, want %s; wired %d times, want 2", head, next, len(*wired))
			}
			if list := srGit(t, shared, "worktree", "list", "--porcelain"); strings.Count(list, "locked cellctl example-cell/verify-desk session root") != 1 {
				t.Fatalf("the remade tree is not locked:\n%s", list)
			}
		})
	}
}

// TestSessionRootsLostTreeUnderALink: git records a tree by its path with links resolved, so the
// cell may be reached through one.
func TestSessionRootsLostTreeUnderALink(t *testing.T) {
	_, shared := srWorld(t)
	c := srCell(t)
	link := filepath.Join(t.TempDir(), "cell")
	must(t, os.Symlink(c.Dir, link))
	c.Dir = link
	c.prepareSessionRoots("example-org/example-repo=" + shared)
	must(t, os.RemoveAll(c.sessionRootPath("example-org/example-repo")))
	must(t, c.refreshSessionRootsPass())
}
