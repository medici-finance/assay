package main

// A locked entry whose worktree lost its .git file or folder keeps its lock unless only a HEAD
// that is safe elsewhere would go (lockedentry.go).

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// brokenLockStates make what an entry can hold in the worktree wt, and return what stays named by
// nothing else: commits or a blob.
var brokenLockStates = map[string]func(t *testing.T, wt string) []string{
	"unpushed HEAD": func(t *testing.T, wt string) []string { return []string{commitFile(t, wt, "head.txt", "x")} },
	"reset away": func(t *testing.T, wt string) []string {
		sha := commitFile(t, wt, "away.txt", "x")
		mustGit(t, wt, "reset", "--hard", "HEAD~1")
		mustGit(t, wt, "reset", "--hard", "HEAD") // ORIG_HEAD names it no more
		return []string{sha}
	},
	"rebase": func(t *testing.T, wt string) []string {
		base := mustGit(t, wt, "rev-parse", "HEAD")
		commitFile(t, wt, "same.txt", "one")
		sha := commitFile(t, wt, "same.txt", "two")
		mustGit(t, wt, "checkout", "--detach", base)
		onto := commitFile(t, wt, "same.txt", "other")
		mustFailGit(t, wt, "rebase", "--onto", onto, base, sha)
		return []string{sha, onto}
	},
	"merge": func(t *testing.T, wt string) []string {
		theirs := commitFile(t, wt, "same.txt", "theirs")
		mustGit(t, wt, "checkout", "--detach", "HEAD~1")
		ours := commitFile(t, wt, "same.txt", "ours")
		mustFailGit(t, wt, "merge", theirs)
		return []string{theirs, ours}
	},
	"bisect": func(t *testing.T, wt string) []string {
		good := mustGit(t, wt, "rev-parse", "HEAD")
		commitFile(t, wt, "b.txt", "1")
		commitFile(t, wt, "b.txt", "2")
		bad := commitFile(t, wt, "b.txt", "3")
		mustGit(t, wt, "bisect", "start", bad, good)
		return []string{bad}
	},
	"bisect of safe commits": func(t *testing.T, wt string) []string { // no commit is lost, the bisect is
		good := mustGit(t, wt, "rev-parse", "HEAD")
		commitFile(t, wt, "b.txt", "1")
		commitFile(t, wt, "b.txt", "2")
		bad := commitFile(t, wt, "b.txt", "3")
		mustGit(t, wt, "branch", "safe", bad)
		mustGit(t, wt, "bisect", "start", bad, good)
		return []string{bad}
	},
	"worktree ref": func(t *testing.T, wt string) []string {
		sha := commitFile(t, wt, "ref.txt", "x")
		mustGit(t, wt, "update-ref", "refs/worktree/keep", sha)
		mustGit(t, wt, "reset", "--hard", "HEAD~1")
		return []string{sha}
	},
	"staged": func(t *testing.T, wt string) []string {
		writeFile(t, filepath.Join(wt, "staged.txt"), "staged only\n")
		mustGit(t, wt, "add", "staged.txt")
		sha := mustGit(t, wt, "rev-parse", ":staged.txt")
		writeFile(t, filepath.Join(wt, "staged.txt"), "later\n")
		return []string{sha}
	},
	"amended on a branch": func(t *testing.T, wt string) []string {
		mustGit(t, wt, "checkout", "-b", "amended-"+filepath.Base(wt))
		sha := commitFile(t, wt, "a.txt", "x")
		mustGit(t, wt, "commit", "--amend", "-m", "again")
		return []string{sha}
	},
}

// mustFailGit runs a git command that has to stop half way.
func mustFailGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("positive control: git %v did not stop:\n%s", args, out)
	}
}

// Nothing of an interrupted worktree is lost: the entry and its lock stay, in the dry run too, the
// sweep says why, and the command it prints brings the worktree back as it was.
// regression: #2660
func TestReclaimKeepsEntryThatHoldsMoreThanSafeHEAD(t *testing.T) {
	printed := regexp.MustCompile("`([^`]+)`")
	for state, make := range brokenLockStates {
		for shape, wholeFolder := range map[string]bool{".git file gone": false, "folder gone": true} {
			t.Run(state+", "+shape, func(t *testing.T) {
				work := newRepo(t)
				withEnv(t, work)
				target := addWorktree(t, "interrupted")
				mustGit(t, target, "checkout", "--detach")
				objects := make(t, target)
				status := func() string {
					return mustGit(t, target, "status", "--porcelain=v2", "--branch", "--untracked-files=no")
				}
				if wholeFolder {
					mustGit(t, target, "checkout-index", "--all", "--force") // what `restore .` gives back
				}
				before := status()
				mustGit(t, work, "worktree", "lock", "--reason", "by hand", target)
				unlink(t, target, wholeFolder)

				args := []string{"--reclaim-stale-locks", "--lock-ttl", "1ns", "--no-singleton", "--no-branches"}
				plan := pruneOK(t, append(args, "--dry-run")...)
				live := pruneOK(t, args...)
				var way string
				for _, out := range []string{plan, live} {
					_, line, ok := strings.Cut(out, "skipped "+resolvePath(target)+" — ")
					line, _, _ = strings.Cut(line, "\n")
					if !ok || !strings.Contains(line, "the entry and its lock stay") || !strings.Contains(out, "locked-held 1") || !strings.Contains(out, "reclaim 0") && !strings.Contains(out, "reclaimed 0") {
						t.Fatalf("no reason, or another count:\n%s", out)
					}
					if way != "" && line != way {
						t.Fatalf("the dry run and the real run differ:\n%s\n%s", way, line)
					}
					way = line
				}
				assertLocked(t, work, target, true)
				if got := savedCommits(t, work); len(got) != 0 {
					t.Fatalf("a kept entry has its commit saved too: %v", got)
				}
				mustGit(t, work, "gc", "--quiet", "--prune=now")
				for _, sha := range objects {
					mustGit(t, work, "cat-file", "-e", sha)
				}

				commands := printed.FindAllStringSubmatch(way, -1)
				if len(commands) == 0 {
					t.Fatalf("no way back: %s", way)
				}
				for _, c := range commands {
					out, err := exec.Command("sh", "-c", c[1]).CombinedOutput()
					conflict := strings.Contains(c[1], "restore") && strings.Contains(string(out), "unmerged") // git leaves those to the owner
					if err != nil && !conflict {
						t.Fatalf("%s: %v\n%s", c[1], err, out)
					}
				}
				if after := status(); !wholeFolder && after != before || strings.Split(after, "\n")[0] != strings.Split(before, "\n")[0] {
					t.Fatalf("before:\n%s\nafter:\n%s", before, after)
				}
			})
		}
	}
}

// An entry without anything of its own is cleared, whether its folder is there or not, and with
// what git and deskwt leave in every entry. Two entries for one path are not judged: a lock is
// taken off by path.
func TestReclaimClearsEntryThatHoldsOnlySafeHEAD(t *testing.T) {
	for _, shape := range []string{".git file gone", "folder gone", "second entry"} {
		t.Run(shape, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			target := addWorktree(t, "plain")
			sha := commitFile(t, target, "pushed.txt", "x")
			mustGit(t, target, "push", "origin", "HEAD:refs/heads/pr")
			mustGit(t, target, "fetch", "origin")
			mustGit(t, target, "checkout", "--detach")
			mustGit(t, work, "branch", "-D", "plain")
			entries := filepath.Join(work, ".git", "worktrees")
			for _, name := range []string{"FETCH_HEAD", "COMMIT_EDITMSG", "config.worktree", "ORIG_HEAD"} {
				assertExists(t, filepath.Join(entries, "tracker-plain", name))
			}
			mustGit(t, work, "worktree", "lock", target) // before the second entry: git takes the first one it finds
			want := "pruned 1 bookkeeping"
			if shape == "second entry" {
				want = "more than one entry names this path"
				other := addWorktree(t, "other")
				unlink(t, other, true)
				writeFile(t, filepath.Join(entries, "tracker-other", "gitdir"), filepath.Join(target, ".git")+"\n")
				writeFile(t, filepath.Join(entries, "tracker-other", "locked"), "")
			}
			unlink(t, target, shape == "folder gone")
			if shape == ".git file gone" {
				want = "stale-registrations-cleared 1"
			}
			out := pruneOK(t, "--reclaim-stale-locks", "--lock-ttl", "1ns", "--no-singleton")
			if !strings.Contains(out, want) || registered(t, work, target) != (shape == "second entry") || len(savedCommits(t, work)) != 0 {
				t.Fatalf("no %q, or a wrong registration, or %s saved:\n%s", want, sha, out)
			}
		})
	}
}

// What cannot be read is no sign of an empty entry.
func TestReclaimKeepsEntryItCannotRead(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	target := addWorktree(t, "unreadable")
	mustGit(t, work, "worktree", "lock", target)
	unlink(t, target, true)
	index := filepath.Join(work, ".git", "worktrees", filepath.Base(target), "index")
	whole, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"--reclaim-stale-locks", "--lock-ttl", "1ns", "--no-singleton"}
	writeFile(t, index, "garbage")
	if out := pruneOK(t, args...); !registered(t, work, target) || !strings.Contains(out, "could-not-check: its staged changes") {
		t.Fatal(out)
	}
	writeFile(t, index, string(whole))
	failing := true
	onGit(t, func(args []string) error {
		if failing && args[0] == "rev-list" {
			return os.ErrInvalid
		}
		return nil
	})
	if out := pruneOK(t, args...); !registered(t, work, target) || !strings.Contains(out, "could-not-check: git rev-list") {
		t.Fatal(out)
	}
	failing = false
	if out := pruneOK(t, args...); registered(t, work, target) {
		t.Fatal(out)
	}
}
