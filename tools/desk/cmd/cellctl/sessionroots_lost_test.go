package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// TestSessionRootsLostTree: a per-session tree whose folder is gone while git still has it is made
// again when cellctl's own lock for this cell, or none, is on it. Anybody else's lock, a commit
// of the lost tree that origin/main does not contain and a record that cannot be read leave git's
// record as it is. With two records of the path, each of them counts.
func TestSessionRootsLostTree(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	const name = "example-org/example-repo"
	relock := func(args ...string) func(t *testing.T, shared, wt string) {
		return func(t *testing.T, shared, wt string) {
			srGit(t, shared, "worktree", "unlock", wt)
			if len(args) > 0 {
				srGit(t, shared, append(append([]string{"worktree"}, args...), wt)...)
			}
		}
	}
	record := func(file, content string) func(t *testing.T, shared, wt string) {
		return func(t *testing.T, shared, _ string) {
			must(t, os.WriteFile(filepath.Join(shared, ".git", "worktrees", "example-org--example-repo", file), []byte(content), 0o600))
		}
	}
	second := func(reason string) func(t *testing.T, shared, wt string) {
		return func(t *testing.T, shared, _ string) {
			admin := filepath.Join(shared, ".git", "worktrees", "example-org--example-repo")
			must(t, os.CopyFS(admin+"-2", os.DirFS(admin)))
			must(t, os.WriteFile(filepath.Join(admin+"-2", "locked"), []byte(reason+"\n"), 0o600))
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
		{"on a branch of main", func(t *testing.T, _, wt string) { srGit(t, wt, "checkout", "-q", "-b", "kept") }, ""},
		{"on a branch with a local commit", func(t *testing.T, _, wt string) {
			srGit(t, wt, "checkout", "-q", "-b", "kept")
			srGit(t, wt, "commit", "-q", "--allow-empty", "-m", "local")
		}, "does not contain"},
		{"on a branch that is gone", record("HEAD", "ref: refs/heads/gone\n"), "refs/heads/gone, which it was on, cannot be read"},
		{"control characters in the branch", record("HEAD", "ref: refs/heads/a\x1b[2K\rb\u009bc\u202ed\n"), `refs/heads/a\x1b[2K\rb\u009bc\u202ed, which it was on`},
		{"control characters in the lock", relock("lock", "--reason", "a\x1b[2Kb\u009bc\u202ed"), `a\x1b[2Kb\u009bc\u202ed`},
		{"control characters in a record's name", func(t *testing.T, shared, _ string) {
			must(t, os.MkdirAll(filepath.Join(shared, ".git", "worktrees", "a\u009bb\u202ec", "gitdir"), 0o700))
		}, `a\u009bb\u202ec`},
		{"a second record locked for another reason", second("on a disk that is away"), "locked for another reason"},
		{"no commit in the record", record("HEAD", "origin/main\n"), "does not say at which commit"},
		{"unreadable lock", func(t *testing.T, shared, _ string) {
			locked := filepath.Join(shared, ".git", "worktrees", "example-org--example-repo", "locked")
			must(t, os.Remove(locked))
			must(t, os.Mkdir(locked, 0o700))
		}, "cannot be read"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			origin, shared := srWorld(t)
			c := srCell(t)
			wired := srWired(t, nil)
			c.prepareSessionRoots(name + "=" + shared)
			wt := c.sessionRootPath(name)
			tc.before(t, shared, wt)
			must(t, os.RemoveAll(wt))
			known := srRecords(t, shared)
			next := srPushMain(t, origin, "two")

			err := c.refreshSessionRootsPass()
			if tc.refuse != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refuse) {
					t.Fatalf("err = %v, want %q", err, tc.refuse)
				}
				if s := err.Error(); deskkit.GraphicText(s) != s {
					t.Fatalf("the refusal has characters a terminal acts on: %q", s)
				}
				if now := srRecords(t, shared); now != known {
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

// srRecords is everything git keeps about the linked worktrees of repo, by file.
func srRecords(t *testing.T, repo string) string {
	t.Helper()
	var out strings.Builder
	must(t, filepath.WalkDir(filepath.Join(repo, ".git", "worktrees"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			fmt.Fprintln(&out, path)
			return err
		}
		b, err := os.ReadFile(path)
		fmt.Fprintf(&out, "%s %q\n", path, b)
		return err
	}))
	return out.String()
}

// TestSessionRootsLinkAtTheTree: a link at the tree's path is something that is there, also when it
// leads nowhere. It is refused as a stray folder is, and nothing is made or replaced.
func TestSessionRootsLinkAtTheTree(t *testing.T) {
	_, shared := srWorld(t)
	c := srCell(t)
	c.prepareSessionRoots("example-org/example-repo=" + shared)
	wt := c.sessionRootPath("example-org/example-repo")
	must(t, os.RemoveAll(wt))
	nowhere := filepath.Join(t.TempDir(), "nowhere")
	must(t, os.Symlink(nowhere, wt))
	known := srRecords(t, shared)
	if err := c.refreshSessionRootsPass(); err == nil || !strings.Contains(err.Error(), "is not a worktree of") {
		t.Fatalf("err = %v", err)
	}
	if to, err := os.Readlink(wt); err != nil || to != nowhere || srRecords(t, shared) != known {
		t.Fatalf("the link is %q (%v), or git's record changed", to, err)
	}
	if _, err := os.Lstat(nowhere); !os.IsNotExist(err) {
		t.Fatalf("something was made where the link leads: %v", err)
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
