package main

// The unpushed commit of a worktree whose .git file or folder is missing: the registration can be
// the last thing that names it, and git's prune drops the registration (savecommits.go).

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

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
	mustGit(t, target, "commit", "-m", "work on no branch: "+name)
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

// savedCommits lists the commits that have a ref of ours, sorted.
func savedCommits(t *testing.T, work string) []string {
	t.Helper()
	return strings.Fields(mustGit(t, work, "for-each-ref", "--sort=objectname", "--format=%(objectname)", "refs/assay/saved-worktrees"))
}

// onGit runs before for every git command of the tool; an error in place of nil fails the command.
func onGit(t *testing.T, before func(args []string) error) {
	t.Helper()
	orig := execCommand
	t.Cleanup(func() { execCommand = orig })
	execCommand = func(name string, args ...string) *exec.Cmd {
		if before(args) != nil {
			return orig("git", "fixture-injected-failure")
		}
		return orig(name, args...)
	}
}

func isPrune(args []string) bool {
	return len(args) > 1 && args[0] == "worktree" && args[1] == "prune" && !slices.Contains(args, "--dry-run")
}

// The sweep drops the registration as git does, and the commit keeps a name that survives git's
// own clean-up. The dry run gives the same counts and writes nothing.
func TestPruneSavesUnpushedCommit(t *testing.T) {
	for name, wholeFolder := range map[string]bool{"git-file-gone": false, "folder-gone": true} {
		t.Run(name, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			target, sha := detachedOnlyCopy(t, work, "only-"+name)
			unlink(t, target, wholeFolder)

			before := hashTree(t, filepath.Join(work, ".git"))
			plan := pruneOK(t, "--dry-run")
			if hashTree(t, filepath.Join(work, ".git")) != before {
				t.Fatal("the dry run wrote to the repository")
			}
			live := pruneOK(t, "--no-singleton")
			if registered(t, work, target) || !slices.Equal(savedCommits(t, work), []string{sha}) {
				t.Fatalf("saved %v, want %s and no registration:\n%s", savedCommits(t, work), sha, live)
			}
			for out, want := range map[string][]string{
				plan: {"would prune 1 bookkeeping", "0 saved, 1 would be saved now"},
				live: {"pruned 1 bookkeeping", "1 saved, 1 saved now"},
			} {
				if !strings.Contains(out, want[0]) || !strings.Contains(out, want[1]) || !strings.Contains(out, "held 1 ") {
					t.Fatalf("want %q and only the shared checkout held:\n%s", want, out)
				}
			}

			mustGit(t, work, "worktree", "prune")
			mustGit(t, work, "reflog", "expire", "--expire=now", "--all")
			mustGit(t, work, "gc", "--quiet", "--prune=now")
			if got := mustGit(t, work, "show", sha+":work.txt"); got != "not pushed" {
				t.Fatalf("the commit lost its content: %q", got)
			}

			// The owner finds it with the printed command, and the line goes with the last ref.
			if out := pruneOK(t, "--no-singleton"); !strings.Contains(out, "1 saved, 0 saved now") {
				t.Fatalf("a later sweep does not name the saved commit:\n%s", out)
			}
			if out := mustGit(t, work, "log", "--no-walk", "--format=%H", "--glob=refs/assay/saved-worktrees/*"); out != sha {
				t.Fatalf("the printed command lists %q", out)
			}
			mustGit(t, work, "update-ref", "-d", "refs/assay/saved-worktrees/"+sha)
			if out := pruneOK(t, "--no-singleton"); strings.Contains(out, "lost worktrees") {
				t.Fatalf("a line about no saved commits:\n%s", out)
			}
		})
	}
}

// Every other command and step that ends in a repo-wide prune saves the commit of a broken
// worktree beside it. The worktree breaks as late as it can: just before git looks for them.
func TestEveryPruneSavesCommitOfAnotherWorktree(t *testing.T) {
	const role = "verifier"
	removeOther := func(t *testing.T, work string) []string { return []string{"remove", addWorktree(t, "removed")} }
	for name, setUp := range map[string]func(t *testing.T, work string) []string{
		"remove": removeOther,
		"remove-missing-folder": func(t *testing.T, work string) []string {
			args := removeOther(t, work)
			unlink(t, args[1], true)
			return args
		},
		"role-clean": func(t *testing.T, work string) []string {
			if rc := run([]string{"role-init", "--role", role, "--session", "x"}); rc != deskkit.ExitOK {
				t.Fatalf("role-init rc = %d", rc)
			}
			return []string{"role-clean", "--role", role, "--session", "x"}
		},
		"sweep-removal": func(t *testing.T, work string) []string {
			ageAdminEntry(t, work, addWorktree(t, "merged"))
			return []string{"prune", "--no-singleton"}
		},
		"clear-after-reclaim": func(t *testing.T, work string) []string {
			husk := addWorktree(t, "husk")
			mustGit(t, work, "worktree", "lock", husk)
			unlink(t, husk, false)
			return []string{"prune", "--no-singleton", "--reclaim-stale-locks", "--lock-ttl", "1ns"}
		},
		"prune-after-reclaim": func(t *testing.T, work string) []string {
			mustGit(t, work, "worktree", "lock", addWorktree(t, "locked"))
			return []string{"prune", "--no-singleton", "--reclaim-stale-locks", "--lock-ttl", "1ns"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			args := setUp(t, work)
			target, sha := detachedOnlyCopy(t, work, "bystander")
			looks, last := 0, 1
			if args[0] == "prune" {
				last = 2 // the first look is the sweep's first step
			}
			onGit(t, func(args []string) error {
				if len(args) > 1 && args[1] == "prune" && slices.Contains(args, "--dry-run") {
					if looks++; looks == last {
						unlink(t, target, false)
					}
				}
				return nil
			})
			rc, out := runCapErr(t, args)
			if rc != deskkit.ExitOK || looks < last {
				t.Fatalf("rc = %d after %d looks: %s", rc, looks, out)
			}
			if registered(t, work, target) || !slices.Equal(savedCommits(t, work), []string{sha}) || !strings.Contains(out, "1 saved") {
				t.Fatalf("saved %v, want %s and no registration:\n%s", savedCommits(t, work), sha, out)
			}
			if len(args) == 2 && registered(t, work, args[1]) {
				t.Fatalf("the removed tree is still registered:\n%s", out)
			}
		})
	}
}

// ageAdminEntry makes a worktree at main's tip old enough for a sweep.
func ageAdminEntry(t *testing.T, work, target string) {
	t.Helper()
	old := time.Now().Add(-3 * time.Hour)
	if err := os.Chtimes(filepath.Join(work, ".git", "worktrees", filepath.Base(target)), old, old); err != nil {
		t.Fatal(err)
	}
}

// A retired lock opens the way to the same prune, so the commit is saved before the unlock. A
// plain sweep retires no lock and has nothing to save.
// regression: #2660
func TestReclaimSavesUnpushedCommit(t *testing.T) {
	for name, wholeFolder := range map[string]bool{"git-file-gone": false, "folder-gone": true} {
		t.Run(name, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			target, sha := detachedOnlyCopy(t, work, "locked-"+name)
			mustGit(t, work, "worktree", "lock", target)
			unlink(t, target, wholeFolder)
			onGit(t, func(args []string) error {
				if len(args) > 1 && args[1] == "unlock" && len(savedCommits(t, work)) != 1 {
					t.Error("the lock is retired before the commit is saved")
				}
				return nil
			})

			if out := pruneOK(t); !registered(t, work, target) || len(savedCommits(t, work)) != 0 || strings.Contains(out, "lost worktrees") {
				t.Fatalf("a plain sweep touched a locked entry:\n%s", out)
			}
			args := []string{"--reclaim-stale-locks", "--lock-ttl", "1ns", "--no-singleton"}
			if plan := pruneOK(t, append(args, "--dry-run")...); !strings.Contains(plan, "1 would be saved now") || len(savedCommits(t, work)) != 0 {
				t.Fatalf("the dry run does not announce the saved commit, or saved it:\n%s", plan)
			}
			out := pruneOK(t, args...)
			if registered(t, work, target) || !slices.Equal(savedCommits(t, work), []string{sha}) || !strings.Contains(out, "locks-reclaimed 1") {
				t.Fatalf("saved %v, want %s and no registration:\n%s", savedCommits(t, work), sha, out)
			}
			if !wholeFolder {
				assertExists(t, filepath.Join(target, "work.txt"))
			}
		})
	}
}

// The shape a cleaner of old files in /tmp leaves behind, many times: the .git file is gone, the
// lock and the other files stay, and the commits are on refs, not on main. One sweep clears them
// all, saves nothing, asks git twice at most (before the unlock and before the prune), and leaves the
// folders and the refs alone.
func TestReclaimClearsLockedEntriesOfPushedCommits(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	const n = 26
	var targets []string
	refs := map[string]string{}
	for i := range n {
		target, sha := detachedOnlyCopy(t, work, fmt.Sprintf("cleaned-%d", i))
		ref := fmt.Sprintf([]string{"refs/remotes/origin/pr-%d", "refs/heads/only-here-%d", "refs/tags/v%d"}[i%3], i)
		mustGit(t, work, "update-ref", ref, sha)
		mustGit(t, work, "worktree", "lock", "--reason", "review-desk live session", target)
		unlink(t, target, false)
		targets, refs[ref] = append(targets, target), sha
	}
	args := []string{"--reclaim-stale-locks", "--lock-ttl", "1ns", "--no-singleton"}
	plan := pruneOK(t, append(args, "--dry-run")...)
	asks := 0
	onGit(t, func(args []string) error {
		if args[0] == "rev-list" && slices.Contains(args, "--stdin") {
			asks++
		}
		return nil
	})
	live := pruneOK(t, args...)
	if !strings.Contains(plan, "stale-registrations-would-clear 26") || !strings.Contains(live, "stale-registrations-cleared 26") {
		t.Fatalf("want 26 entries cleared in both:\n%s\n%s", plan, live)
	}
	if asks > 2 || len(savedCommits(t, work)) != 0 || strings.Contains(live, "lost worktrees") {
		t.Fatalf("asked git %d times, saved %v:\n%s", asks, savedCommits(t, work), live)
	}
	for _, target := range targets {
		if registered(t, work, target) {
			t.Fatalf("%s is still registered:\n%s", target, live)
		}
		assertExists(t, filepath.Join(target, "work.txt"))
	}
	for ref, sha := range refs {
		if got := mustGit(t, work, "rev-parse", ref); got != sha {
			t.Fatalf("%s = %s, want %s", ref, got, sha)
		}
	}
}

// deskmerge deletes its temporary refs, so one of them does not make a commit safe.
func TestPruneSavesUnpushedCommitOnTemporaryRef(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	target, sha := detachedOnlyCopy(t, work, "temporary-ref")
	mustGit(t, work, "update-ref", "refs/deskmerge/tmp/x", sha)
	unlink(t, target, false)
	if out := pruneOK(t); !slices.Equal(savedCommits(t, work), []string{sha}) {
		t.Fatalf("a temporary ref counted as saving the commit:\n%s", out)
	}
}

// When a commit cannot be saved or judged, the entries and their locks stay, the sweep says so,
// and the rest of it goes on. The next sweep makes up for it.
func TestPruneIsSkippedWhenCommitsCannotBeSaved(t *testing.T) {
	for _, broken := range []string{"rev-list", "update-ref", "HEAD"} {
		t.Run(broken, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			target, sha := detachedOnlyCopy(t, work, "unsaved")
			locked, lockedSHA := detachedOnlyCopy(t, work, "unsaved-locked")
			mustGit(t, work, "worktree", "lock", "--reason", "mine", locked)
			unlink(t, target, false)
			unlink(t, locked, true)
			healthy := addWorktree(t, "healthy")
			mustGit(t, work, "worktree", "lock", healthy)
			merged := addWorktree(t, "merged")
			ageAdminEntry(t, work, merged)

			fail := true
			onGit(t, func(args []string) error {
				if fail && slices.Contains(args, "--stdin") && args[0] == broken {
					return os.ErrInvalid
				}
				return nil
			})
			if broken == "HEAD" {
				for _, wt := range []string{target, locked} { // a HEAD that cannot be read, for root too
					head := filepath.Join(work, ".git", "worktrees", filepath.Base(wt), "HEAD")
					if err := os.Rename(head, head+".aside"); err != nil {
						t.Fatal(err)
					}
					if err := os.Mkdir(head, 0o755); err != nil {
						t.Fatal(err)
					}
				}
			}
			args := []string{"--reclaim-stale-locks", "--lock-ttl", "1ns", "--no-singleton"}
			out := pruneOK(t, args...)
			for _, wt := range []string{target, locked} {
				assertExists(t, filepath.Join(work, ".git", "worktrees", filepath.Base(wt)))
			}
			assertExists(t, filepath.Join(work, ".git", "worktrees", filepath.Base(locked), "locked"))
			if !strings.Contains(out, "no missing worktree is pruned") || !strings.Contains(out, "pruned 0 bookkeeping") ||
				!strings.Contains(out, "the locks of 1 worktrees without a .git file stay") || !strings.Contains(out, "locks-reclaimed 1") {
				t.Fatalf("the skipped step is not reported, or a healthy lock was held too:\n%s", out)
			}
			gone(t, merged, out)

			fail = false
			if broken == "HEAD" {
				for _, wt := range []string{target, locked} {
					head := filepath.Join(work, ".git", "worktrees", filepath.Base(wt), "HEAD")
					if err := os.Remove(head); err != nil {
						t.Fatal(err)
					}
					if err := os.Rename(head+".aside", head); err != nil {
						t.Fatal(err)
					}
				}
			}
			out = pruneOK(t, args...)
			want := []string{sha, lockedSHA}
			slices.Sort(want)
			if registered(t, work, target) || registered(t, work, locked) || registered(t, work, merged) || !slices.Equal(savedCommits(t, work), want) {
				t.Fatalf("saved %v, want %v and no registration:\n%s", savedCommits(t, work), want, out)
			}
		})
	}
}

// A worktree that comes back between the look and the prune keeps its registration: git looks
// again. The prune beside it still drops the other entry.
func TestPruneKeepsWorktreeThatComesBackMeanwhile(t *testing.T) {
	for _, event := range []string{"re-added", "locked", "restored"} {
		t.Run(event, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			lost, sha := detachedOnlyCopy(t, work, "lost")
			unlink(t, lost, false)
			back := addWorktree(t, "back")
			branch := headBranch(t, back)
			aside := back + "-aside"
			if err := os.Rename(back, aside); err != nil {
				t.Fatal(err)
			}
			happened := false
			onGit(t, func(args []string) error {
				if !isPrune(args) || happened {
					return nil
				}
				happened = true
				switch event {
				case "re-added":
					mustGit(t, work, "worktree", "add", "-f", back, branch)
				case "locked":
					mustGit(t, work, "worktree", "lock", back)
				case "restored":
					return os.Rename(aside, back)
				}
				return nil
			})
			out := pruneOK(t)
			if !happened || !registered(t, work, back) || registered(t, work, lost) || !slices.Equal(savedCommits(t, work), []string{sha}) {
				t.Fatalf("happened %v, saved %v:\n%s\n%s", happened, savedCommits(t, work), mustGit(t, work, "worktree", "list", "--porcelain"), out)
			}
			if event != "locked" {
				mustGit(t, back, "status")
			}
		})
	}
}

// Each broken shape that a crash can leave is dropped as git drops it. The ones that name an
// unpushed commit have it saved, an entry without a pointer and a second entry for the same path
// among them; the others have nothing to save and stop nothing.
func TestPruneSavesCommitsOfBrokenEntries(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	registry := filepath.Join(work, ".git", "worktrees")
	put := func(target, file, text string) {
		writeFile(t, filepath.Join(registry, filepath.Base(target), file), text)
	}
	var want []string

	noPointer, sha := detachedOnlyCopy(t, work, "no-pointer")
	put(noPointer, "gitdir", "")
	want = append(want, sha)
	cutPointer, sha := detachedOnlyCopy(t, work, "cut-pointer")
	put(cutPointer, "gitdir", filepath.Join(cutPointer, ".g"))
	want = append(want, sha)
	double, sha := detachedOnlyCopy(t, work, "double-1")
	want = append(want, sha)
	first := addWorktree(t, "double-0")
	mustGit(t, first, "checkout", "--detach")
	put(double, "gitdir", filepath.Join(first, ".git")+"\n")

	empty := addWorktree(t, "empty")
	unlink(t, empty, false)
	put(empty, "HEAD", "")
	garbled := addWorktree(t, "garbled")
	unlink(t, garbled, false)
	put(garbled, "HEAD", "\x00\x00\x00")
	noHead := addWorktree(t, "no-head")
	unlink(t, noHead, true)
	if err := os.Remove(filepath.Join(registry, filepath.Base(noHead), "HEAD")); err != nil {
		t.Fatal(err)
	}
	lostObject := addWorktree(t, "lost-object")
	unlink(t, lostObject, false)
	put(lostObject, "HEAD", strings.Repeat("1", 40))
	unborn := addWorktree(t, "unborn")
	mustGit(t, unborn, "checkout", "--orphan", "never-committed")
	unlink(t, unborn, true)
	onBranch := addWorktree(t, "on-branch")
	unlink(t, onBranch, false)
	writeFile(t, filepath.Join(registry, "stray-file"), "not a folder")

	plan := pruneOK(t, "--dry-run")
	live := pruneOK(t, "--no-singleton")
	if !strings.Contains(plan, "would prune 10 bookkeeping") || !strings.Contains(live, "pruned 10 bookkeeping") {
		t.Fatalf("dry run and real run count different entries:\n%s\n%s", plan, live)
	}
	if !strings.Contains(plan, "3 would be saved now") || !strings.Contains(live, "3 saved now") {
		t.Fatalf("dry run and real run save different commits:\n%s\n%s", plan, live)
	}
	if !strings.Contains(plan, "would clear stale registration "+resolvePath(garbled)) {
		t.Fatalf("the dry run holds an entry that the real run drops:\n%s", plan)
	}
	slices.Sort(want)
	if got := savedCommits(t, work); !slices.Equal(got, want) {
		t.Fatalf("saved %v, want %v:\n%s", got, want, live)
	}
	for _, target := range []string{noPointer, cutPointer, double, empty, garbled, noHead, lostObject, unborn, onBranch} {
		gone(t, filepath.Join(registry, filepath.Base(target)), live)
	}
}

// The entries are read from git's report, so git has to write it untranslated.
func TestPruneReadsGitReportInAnyLanguage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for git is a shell script")
	}
	t.Setenv("LC_ALL", "fr_FR.UTF-8")
	orig := execCommand
	t.Cleanup(func() { execCommand = orig })
	execCommand = func(string, ...string) *exec.Cmd {
		return orig("sh", "-c", `[ "$LC_ALL" = C ] && echo "Removing worktrees/x: y" >&2 || echo "Suppression de worktrees/x : y" >&2`)
	}
	if ids, err := bookkeepingPrune(t.TempDir(), true); err != nil || !slices.Equal(ids, []string{"x"}) {
		t.Fatalf("got %q, %v", ids, err)
	}
}

// A saved commit counts as pushed nowhere, and nothing that runs by default moves or drops its
// ref: no branch clean-up, no fetch and no push.
func TestSavedCommitIsNotPushed(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	target, sha := detachedOnlyCopy(t, work, "saved-not-pushed")
	mustGit(t, work, "update-ref", "refs/assay/saved-worktrees/"+sha, sha)
	if rc, out := runCapErr(t, []string{"remove", target}); rc == deskkit.ExitOK {
		t.Fatalf("remove took a saved commit for a pushed one:\n%s", out)
	}
	assertExists(t, target)
	unlink(t, target, true)
	if rc, out := runCapErr(t, []string{"remove", target}); rc != deskkit.ExitRefused || !registered(t, work, target) {
		t.Fatalf("rc = %d, remove cleared an entry whose commit is only saved:\n%s", rc, out)
	}
	if plan := pruneOK(t, "--dry-run"); !strings.Contains(plan, "1 saved, 0 would be saved now") {
		t.Fatalf("a commit that has its ref is saved twice:\n%s", plan)
	}
	pruneOK(t, "--no-singleton", "--reap-dead-sessions")
	mustGit(t, work, "fetch", "--quiet", "--prune", "origin")
	mustGit(t, work, "push", "--quiet", "--all", "origin")
	mustGit(t, work, "push", "--quiet", "--tags", "origin")
	if got := savedCommits(t, work); !slices.Equal(got, []string{sha}) {
		t.Fatalf("saved %v, want %s", got, sha)
	}
	if refs := mustGit(t, work, "ls-remote", "origin"); strings.Contains(refs, sha) {
		t.Fatalf("the saved commit was pushed:\n%s", refs)
	}
}

// A removal asks nothing about the commits of locked entries, which git leaves alone, nor about
// the tree it has just deleted, and it writes no ref for either.
func TestRemovalAsksNothingWithoutBrokenEntries(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	locked, _ := detachedOnlyCopy(t, work, "locked-other")
	mustGit(t, work, "worktree", "lock", locked)
	unlink(t, locked, false)
	other, sha := detachedOnlyCopy(t, work, "pushed-elsewhere")
	mustGit(t, work, "update-ref", "refs/remotes/origin/pr", sha)
	onGit(t, func(args []string) error {
		if slices.Contains(args, "--stdin") {
			t.Errorf("git %v", args)
		}
		return nil
	})
	if rc, out := runCapErr(t, []string{"remove", other}); rc != deskkit.ExitOK || !registered(t, work, locked) {
		t.Fatalf("rc = %d: %s", rc, out)
	}
}
