package main

// The unpushed commit of a worktree whose .git file or folder is missing: the registration can be
// the last thing that names it (keepregistration.go).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// detachedOnlyCopy makes a worktree whose detached HEAD is the only thing that names its
// commit: no branch, no tag and no remote-tracking ref holds it.
func detachedOnlyCopy(t *testing.T, work, name string) (target, sha string) {
	t.Helper()
	target = addWorktree(t, name)
	branch := headBranch(t, target)
	writeFile(t, filepath.Join(target, "work.txt"), "not pushed\n")
	mustGit(t, target, "add", "work.txt")
	mustGit(t, target, "commit", "-m", "work on no branch")
	sha = mustGit(t, target, "rev-parse", "HEAD")
	mustGit(t, target, "checkout", "--detach", "HEAD")
	mustGit(t, work, "branch", "-D", branch)
	if refs := mustGit(t, work, "for-each-ref", "--contains", sha); refs != "" {
		t.Fatalf("positive control: the commit is on a ref: %s", refs)
	}
	return target, sha
}

// unlink breaks a worktree the way a partial delete does: its .git file, or the whole folder.
func unlink(t *testing.T, target string, wholeFolder bool) {
	t.Helper()
	if wholeFolder {
		if err := os.RemoveAll(target); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := os.Remove(filepath.Join(target, ".git")); err != nil {
		t.Fatal(err)
	}
}

// The registration is the last pointer to the commit, so a sweep keeps it, says so, and says
// how to save the commit. The dry run gives the same answer and writes nothing. Once the
// commit is on a branch, the next sweep clears the registration.
func TestPruneKeepsRegistrationOfUnpushedCommit(t *testing.T) {
	for name, wholeFolder := range map[string]bool{"git-file-gone": false, "folder-gone": true} {
		t.Run(name, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			target, sha := detachedOnlyCopy(t, work, "only-"+name)
			unlink(t, target, wholeFolder)
			registry := filepath.Join(work, ".git", "worktrees")

			before := hashTree(t, registry)
			plan := pruneOK(t, "--dry-run")
			if hashTree(t, registry) != before {
				t.Fatal("the dry run wrote to the registry")
			}
			live := pruneOK(t, "--no-singleton")
			again := pruneOK(t, "--no-singleton") // a kept entry stays kept
			for _, out := range []string{plan, live, again} {
				if !strings.Contains(out, "git branch <name> "+sha) || !strings.Contains(out, "held 2") {
					t.Fatalf("the kept registration is not reported:\n%s", out)
				}
			}
			if !strings.Contains(plan, "would prune 0 bookkeeping") || !strings.Contains(live, "pruned 0 bookkeeping") {
				t.Fatalf("dry run and real run count different entries:\n%s\n%s", plan, live)
			}
			if !registered(t, work, target) {
				t.Fatalf("the registration was dropped; %s has no name left", sha)
			}
			// Another tool's repo-wide prune must not drop it either.
			mustGit(t, work, "worktree", "prune")
			if !registered(t, work, target) {
				t.Fatal("a later `git worktree prune` dropped the registration")
			}

			mustGit(t, work, "branch", "saved", sha)
			if plan := pruneOK(t, "--dry-run"); !strings.Contains(plan, "would prune 1 bookkeeping") {
				t.Fatalf("the dry run does not see that the commit is saved:\n%s", plan)
			} else if !wholeFolder && !strings.Contains(plan, "would clear stale registration "+resolvePath(target)) {
				t.Fatalf("the dry run holds the entry for deskwt's own lock:\n%s", plan)
			}
			if out := pruneOK(t, "--no-singleton"); registered(t, work, target) || !strings.Contains(out, "pruned 1 bookkeeping") {
				t.Fatalf("the registration outlived its reason:\n%s", out)
			}
		})
	}
}

// The deregistration after a removal is repo-wide too: removing one tree must not drop the
// registration of another.
func TestRemoveKeepsOtherRegistrationOfUnpushedCommit(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	target, sha := detachedOnlyCopy(t, work, "bystander")
	unlink(t, target, false)
	other := addWorktree(t, "removed")

	if rc, out := runCapErr(t, []string{"remove", other}); rc != deskkit.ExitOK {
		t.Fatalf("remove rc = %d: %s", rc, out)
	}
	if registered(t, work, other) {
		t.Fatal("the removed tree is still registered")
	}
	if !registered(t, work, target) {
		t.Fatalf("removing another tree dropped the only pointer to %s", sha)
	}
}

// deskwt's own lock is no owner's lock: once a remote has the commit, `remove` clears the entry.
func TestRemoveClearsMarkedRegistrationOfSavedCommit(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	target, sha := detachedOnlyCopy(t, work, "marked")
	unlink(t, target, true)
	pruneOK(t)
	assertLocked(t, work, target, true)
	if rc, _ := runCapErr(t, []string{"remove", target}); rc != deskkit.ExitRefused {
		t.Fatalf("remove of the only pointer to %s: rc = %d", sha, rc)
	}
	mustGit(t, work, "update-ref", "refs/remotes/origin/pr", sha)
	if rc, out := runCapErr(t, []string{"remove", target}); rc != deskkit.ExitOK || registered(t, work, target) {
		t.Fatalf("rc = %d: %s", rc, out)
	}
}

// A lock that a sweep may retire must not open the way to the same loss.
func TestReclaimKeepsRegistrationOfUnpushedCommit(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	target, sha := detachedOnlyCopy(t, work, "locked-only")
	mustGit(t, work, "worktree", "lock", target)
	unlink(t, target, true)

	out := pruneOK(t, "--reclaim-stale-locks", "--lock-ttl", "1ns")
	if !strings.Contains(out, "locks-reclaimed 0") {
		t.Fatalf("the lock that keeps the commit was retired:\n%s", out)
	}
	if !registered(t, work, target) {
		t.Fatalf("reclaiming the lock dropped the only pointer to %s:\n%s", sha, out)
	}
}

// The reverse: an entry whose commit is safe elsewhere is still dropped, and counted alike.
func TestPruneDropsRegistrationOfSavedCommit(t *testing.T) {
	for _, shape := range []string{"branch", "remote-ref", "tag"} {
		t.Run(shape, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			var target string
			if shape == "branch" {
				target = addWorktree(t, "saved-branch")
			} else {
				var sha string
				target, sha = detachedOnlyCopy(t, work, "saved-"+shape)
				mustGit(t, work, "update-ref", map[string]string{"remote-ref": "refs/remotes/origin/pr", "tag": "refs/tags/pr"}[shape], sha)
			}
			unlink(t, target, false)
			plan := pruneOK(t, "--dry-run")
			live := pruneOK(t, "--no-singleton")
			if !strings.Contains(plan, "would prune 1 bookkeeping") || !strings.Contains(live, "pruned 1 bookkeeping") {
				t.Fatalf("dry run and real run disagree:\n%s\n%s", plan, live)
			}
			if registered(t, work, target) {
				t.Fatalf("an entry with nothing to lose was kept:\n%s", live)
			}
		})
	}
}

// The shape a cleaner of old files in /tmp leaves: the .git file goes first, the lock and the
// other files stay. When the commit is safe on any branch, tag or remote-tracking ref, retiring
// the lock clears the registration. The folder is never touched, and the branch clean-up of the
// same sweep keeps a local branch that is the only place of the commit.
func TestReclaimClearsLockedRegistrationOfSavedCommit(t *testing.T) {
	for shape, ref := range map[string]string{
		"local-branch": "refs/heads/only-here", "tag": "refs/tags/only-here", "remote-ref": "refs/remotes/origin/pr",
	} {
		t.Run(shape, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			target, sha := detachedOnlyCopy(t, work, "cleaned-"+shape)
			mustGit(t, work, "update-ref", ref, sha)
			mustGit(t, work, "worktree", "lock", "--reason", "review-desk live session", target)
			unlink(t, target, false)
			writeFile(t, filepath.Join(target, "notes.md"), "cannot be compared with anything\n")

			if out := pruneOK(t); !registered(t, work, target) || !strings.Contains(out, "never retires a lock") {
				t.Fatalf("a plain sweep retired a lock:\n%s", out)
			}
			args := []string{"--reclaim-stale-locks", "--lock-ttl", "1ns", "--no-singleton"}
			if plan := pruneOK(t, append(args, "--dry-run")...); !strings.Contains(plan, "would clear stale registration "+resolvePath(target)) {
				t.Fatalf("the dry run does not name the entry:\n%s", plan)
			}
			out := pruneOK(t, args...)
			if registered(t, work, target) {
				t.Fatalf("the registration stays although the commit is safe:\n%s", out)
			}
			if got := mustGit(t, work, "rev-parse", ref); got != sha {
				t.Fatalf("%s = %s, want %s", ref, got, sha)
			}
			for _, f := range []string{"notes.md", "work.txt", "README.md"} {
				assertExists(t, filepath.Join(target, f))
			}
		})
	}
}

// deskmerge deletes its temporary refs, so one of them does not make a commit safe.
func TestPruneKeepsRegistrationOfUnpushedCommitOnTemporaryRef(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	target, sha := detachedOnlyCopy(t, work, "temporary-ref")
	mustGit(t, work, "update-ref", "refs/deskmerge/tmp/x", sha)
	unlink(t, target, false)
	if out := pruneOK(t); !registered(t, work, target) {
		t.Fatalf("a temporary ref counted as saving the commit:\n%s", out)
	}
}

// A worktree that is whole again loses the mark, so nothing keeps it registered for good.
func TestPruneUnmarksRepairedWorktree(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	target, _ := detachedOnlyCopy(t, work, "repaired")
	link, err := os.ReadFile(filepath.Join(target, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	unlink(t, target, false)
	pruneOK(t)
	assertLocked(t, work, target, true)
	writeFile(t, filepath.Join(target, ".git"), string(link))
	pruneOK(t, "--no-singleton")
	assertLocked(t, work, target, false)
	assertExists(t, filepath.Join(target, "work.txt"))
}
