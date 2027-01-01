package gitcore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitcore/gittest"
)

// stagedChange is a repository on main with one staged file.
func stagedChange(t *testing.T) (f *gittest.Fixture, repo *Repo, head string) {
	t.Helper()
	f = gittest.NewFixture(t)
	head = mustFixtureGit(t, f, "rev-parse", "HEAD")
	writeTestFile(t, filepath.Join(f.Dir, "new.txt"), "new\n")
	mustFixtureGit(t, f, "add", "new.txt")
	return f, openFixture(t, f), head
}

// `git pack-refs` deletes the loose file of a branch it packed: it locks the branch, checks the
// value, and then deletes the file. A commit that writes the file in between is lost: the branch
// is back at its packed value. A hook stops git at exactly that point.
func TestCommitDuringPackRefsIsNotLost(t *testing.T) {
	shortLockWaits(t)
	f, repo, head := stagedChange(t)
	dir := t.TempDir()
	ready, resume := filepath.Join(dir, "ready"), filepath.Join(dir, "resume")
	hook := filepath.Join(f.Dir, ".git", "hooks", "reference-transaction")
	writeTestFile(t, hook, `#!/bin/sh
test "$1" = prepared && grep -q ' 0\{40\} refs/heads/main$' || exit 0
: >'`+filepath.ToSlash(ready)+`'
n=0
while test ! -e '`+filepath.ToSlash(resume)+`' && test $n -lt 600; do sleep 0.05; n=$((n+1)); done
`)
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	packed := make(chan error, 1)
	go func() { _, err := f.Git("pack-refs", "--all"); packed <- err }()
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		select {
		case err := <-packed:
			t.Skipf("this git runs no hook before it deletes the loose ref (%v)", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	sha, err := repo.Commit(CommitOpts{Message: "m", Parents: []string{head}})
	during := mustFixtureGit(t, f, "rev-parse", "refs/heads/main")
	writeTestFile(t, resume, "")
	if err := <-packed; err != nil {
		t.Fatal(err)
	}
	if err == nil {
		t.Errorf("Commit = %s with the branch locked by git; the branch is at %s", sha, mustFixtureGit(t, f, "rev-parse", "refs/heads/main"))
	} else if sha != "" || during != head || !strings.Contains(err.Error(), "main.lock") {
		t.Errorf("Commit = %q, %v with the branch at %s; want no commit, the lock named and the branch at %s", sha, err, during, head)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	if sha, err = repo.Commit(CommitOpts{Message: "m", Parents: []string{head}}); err != nil {
		t.Fatal(err)
	}
	if got := mustFixtureGit(t, f, "rev-parse", "HEAD"); got != sha {
		t.Errorf("HEAD = %s, want %s", got, sha)
	}
	noLockLeft(t, f)
}

// The commit is refused, with the branch where it was, when another process holds a lock on the
// branch or on HEAD, or has moved the branch away from the first parent. On a branch, on a
// detached HEAD and on a packed branch.
func TestCommitRefusesLockedOrMovedBranch(t *testing.T) {
	for _, on := range []string{"branch", "packed", "detached"} {
		for _, by := range []string{"branch lock", "HEAD lock", "moved"} {
			if on == "detached" && by == "branch lock" {
				continue
			}
			t.Run(on+"/"+by, func(t *testing.T) {
				shortLockWaits(t)
				f, repo, head := stagedChange(t)
				gitDir := filepath.Join(f.Dir, ".git")
				switch on {
				case "packed":
					mustFixtureGit(t, f, "pack-refs", "--all")
				case "detached":
					mustFixtureGit(t, f, "checkout", "-q", "--detach")
				}
				want, lock := head, ""
				switch by {
				case "branch lock":
					lock = filepath.Join(gitDir, "refs", "heads", "main.lock")
				case "HEAD lock":
					lock = filepath.Join(gitDir, "HEAD.lock")
				case "moved":
					want = mustFixtureGit(t, f, "commit-tree", "-p", head, "-m", "theirs", head+"^{tree}")
					mustFixtureGit(t, f, "update-ref", "HEAD", want)
				}
				if lock != "" {
					writeTestFile(t, lock, "theirs")
				}
				sha, err := repo.Commit(CommitOpts{Message: "m", Parents: []string{head}})
				if err == nil || sha != "" {
					t.Errorf("Commit = %q, %v; want an error and no hash", sha, err)
				}
				if err != nil && !strings.Contains(err.Error(), "was not moved") {
					t.Errorf("Commit = %v, want it to say that the ref was not moved", err)
				}
				if got := mustFixtureGit(t, f, "rev-parse", "HEAD"); got != want {
					t.Errorf("HEAD = %s, want %s", got, want)
				}
				if lock != "" {
					if got := readTestFile(t, lock); got != "theirs" {
						t.Errorf("the lock of the other process holds %q", got)
					}
					if err := os.Remove(lock); err != nil {
						t.Fatal(err)
					}
				}
				if sha, err = repo.Commit(CommitOpts{Message: "m", Parents: []string{want}}); err != nil {
					t.Fatal(err)
				}
				if got := mustFixtureGit(t, f, "rev-parse", "HEAD"); got != sha {
					t.Errorf("HEAD = %s after the second commit, want %s", got, sha)
				}
				noLockLeft(t, f)
			})
		}
	}
}

// The first commit of a branch, and one in a linked worktree, move that branch alone.
func TestCommitCreatesBranchAndUsesWorktreeHead(t *testing.T) {
	f, _, head := stagedChange(t)
	wt := &gittest.Fixture{Dir: filepath.Join(t.TempDir(), "wt")}
	mustFixtureGit(t, f, "worktree", "add", "-q", "-b", "side", wt.Dir, "HEAD")
	writeTestFile(t, filepath.Join(wt.Dir, "side.txt"), "side\n")
	mustFixtureGit(t, wt, "add", "side.txt")
	sha, err := openFixture(t, wt).Commit(CommitOpts{Message: "side", Parents: []string{head}})
	if err != nil {
		t.Fatal(err)
	}
	if side, main := mustFixtureGit(t, f, "rev-parse", "side"), mustFixtureGit(t, f, "rev-parse", "main"); side != sha || main != head {
		t.Errorf("side = %s, main = %s; want %s and %s", side, main, sha, head)
	}
	mustFixtureGit(t, wt, "symbolic-ref", "HEAD", "refs/heads/born/here")
	if sha, err = openFixture(t, wt).Commit(CommitOpts{Message: "root"}); err != nil {
		t.Fatal(err)
	}
	if got := mustFixtureGit(t, f, "rev-parse", "born/here"); got != sha {
		t.Errorf("born/here = %s, want %s", got, sha)
	}
	noLockLeft(t, f)
}
