package main

// What is staged while the index still notes HEAD's trees, as GitPython leaves it: git status calls
// such a tree clean, and so does the removal that git itself makes.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitcore/gittest"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// stageUnseen stages an edit of docs/guide in rt that git status does not see.
func stageUnseen(t *testing.T, rt string) {
	t.Helper()
	put("docs/guide")(t, rt)
	mustGit(t, rt, "add", "docs/guide")
	settle(t, rt)
	gittest.PlantStaleTreeNotes(t, rt)
	if got := mustGit(t, rt, "--no-optional-locks", "status", "--porcelain"); got != "" {
		t.Fatalf("control: git status sees it: %q", got)
	}
}

// docsRepo is looseRepo with a file in a folder, as only a folder below the top has such a note.
func docsRepo(t *testing.T) string {
	t.Helper()
	work := looseRepo(t)
	writeFile(t, filepath.Join(work, "docs", "guide"), "guide\n")
	mustGit(t, work, "add", "docs")
	mustGit(t, work, "commit", "-q", "-m", "docs")
	mustGit(t, work, "push", "-q", "origin", "main")
	mustGit(t, work, "update-ref", "refs/remotes/origin/main", mustGit(t, work, "rev-parse", "HEAD"))
	return work
}

// regression: stale-tree-note
func TestStagedUnseenByGitHoldsEveryArm(t *testing.T) {
	for _, arm := range looseArms {
		t.Run(arm.name, func(t *testing.T) {
			work := docsRepo(t)
			rt := arm.make(t, work)
			stageUnseen(t, rt)
			if arm.name == "prune at tip" {
				ageWorktreeAdmin(t, work, rt)
			}
			rc, stderr := runCapErr(t, arm.args(rt))
			if _, err := os.Stat(filepath.Join(rt, "docs", "guide")); err != nil || rc != arm.kept {
				t.Fatalf("rc=%d, want %d with the tree kept (%v):\n%s", rc, arm.kept, err, stderr)
			}
		})
	}
}

// The check before the delete does not rest on git status either.
// regression: stale-tree-note
func TestStagedUnseenByGitBeforeDeleteHolds(t *testing.T) {
	for _, arm := range looseArms[:4] { // role-clean judges and deletes in one step
		t.Run(arm.name, func(t *testing.T) {
			rt := arm.make(t, docsRepo(t))
			orig, reads := looseFilesIn, 0
			looseFilesIn = func(common, dir string, seen *judgedTree) (looseFiles, error) {
				l, err := orig(common, dir, seen)
				if reads++; reads == 1 {
					stageUnseen(t, rt)
				}
				return l, err
			}
			t.Cleanup(func() { looseFilesIn = orig })
			_, stderr := runCapErr(t, arm.args(rt))
			assertExists(t, filepath.Join(rt, "docs", "guide"))
			if reads != 2 || !strings.Contains(stderr, "docs/guide") {
				t.Fatalf("%d reads, want 2 and the file named:\n%s", reads, stderr)
			}
		})
	}
}

// Review retirement asked git status alone, and then git to remove the tree.
// regression: stale-tree-note
func TestReviewRetirementHoldsStagedUnseenByGit(t *testing.T) {
	work := docsRepo(t)
	r, admin := finishedReviewIn(t, work, "example-org/tracker", "tracker--pr-42")
	if err := r.Acknowledge(admin); err != nil {
		t.Fatal(err)
	}
	if plan := pruneOK(t, "--dry-run"); !strings.Contains(plan, "review_would_retire=1") {
		t.Fatalf("control: the checkout is not ready to go:\n%s", plan)
	}
	stageUnseen(t, r.Home)
	for _, args := range [][]string{{"--dry-run"}, {"--no-singleton"}} {
		if plan := pruneOK(t, args...); !strings.Contains(plan, "files require handoff") {
			t.Errorf("%v:\n%s", args, plan)
		}
	}
	assertExists(t, filepath.Join(r.Home, "docs", "guide"))
}

// A locked entry whose worktree is gone may be all that leads to a staged file. Reclaiming its lock
// lets git drop it, and git calls the index clean.
// regression: stale-tree-note
func TestReclaimKeepsEntryStagedUnseenByGit(t *testing.T) {
	for name, c := range map[string]struct {
		make func(t *testing.T, rt string)
		why  string // "" when the entry goes
	}{
		"clean":  {func(*testing.T, string) {}, ""},
		"staged": {stageUnseen, "its entry holds staged changes"},
		// Git reads this index without a word, and gitcore does not.
		"damaged": {indexForms["damaged"].make, "could-not-check: its staged changes"},
		// Git is not started here, and gitcore reads the index.
		"own configuration": {func(t *testing.T, rt string) {
			mustGit(t, rt, "config", "extensions.worktreeConfig", "true")
			mustGit(t, rt, "config", "--worktree", "filter.x.clean", "false")
		}, "could-not-check: its staged changes"},
	} {
		t.Run(name, func(t *testing.T) {
			work := docsRepo(t)
			rt := addWorktree(t, "gone")
			c.make(t, rt)
			mustGit(t, work, "worktree", "lock", rt)
			if err := os.RemoveAll(rt); err != nil {
				t.Fatal(err)
			}
			out := pruneOK(t, "--reclaim-stale-locks", "--lock-ttl", "1ns", "--no-singleton")
			if registered(t, work, rt) != (c.why != "") || !strings.Contains(out, c.why) {
				t.Fatalf("registered %v, want it kept with %q:\n%s", registered(t, work, rt), c.why, out)
			}
		})
	}
}

// indexForms are forms of an index, and whether a clean tree with it may go. Git status finds nothing
// in any of them.
var indexForms = map[string]struct {
	make func(t *testing.T, rt string)
	goes bool
}{
	"no checksum": {func(t *testing.T, rt string) {
		mustGit(t, rt, "-c", "index.skipHash=true", "update-index", "--force-write-index")
	}, true},
	"split": {func(t *testing.T, rt string) { mustGit(t, rt, "update-index", "--split-index") }, true},
	"damaged": {func(t *testing.T, rt string) {
		file := mustGit(t, rt, "rev-parse", "--path-format=absolute", "--git-path", "index")
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		raw[len(raw)-1] ^= 1
		if err := os.WriteFile(file, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}, false},
}

// The comparison of the entries holds no clean tree for the form of its index, and none goes whose
// entries could not be read.
func TestStagedUnseenIndexForms(t *testing.T) {
	for name, form := range indexForms {
		t.Run(name, func(t *testing.T) {
			work := docsRepo(t)
			r, admin := finishedReviewIn(t, work, "example-org/tracker", "tracker--pr-42")
			if err := r.Acknowledge(admin); err != nil {
				t.Fatal(err)
			}
			settle(t, r.Home)
			form.make(t, r.Home)
			if got := mustGit(t, r.Home, "--no-optional-locks", "status", "--porcelain"); got != "" {
				t.Fatalf("control: git status lists %q", got)
			}
			if hold := holdOf(r.Home); (hold == "") != form.goes || !form.goes && !strings.Contains(hold, "could-not-check") {
				t.Errorf("the loose-file check holds it with %q, want it to go: %v", hold, form.goes)
			}
			plan := pruneOK(t, "--no-singleton")
			_, err := os.Stat(r.Home)
			if os.IsNotExist(err) != form.goes || !form.goes && !strings.Contains(plan, "index is damaged") {
				t.Errorf("retired: %v, want %v:\n%s", os.IsNotExist(err), form.goes, plan)
			}
		})
	}
}

// A dry run holds what the live run holds, in the same words, where git has a reason of its own that
// has nothing to do with the tree. No hook runs for a tree that is kept.
func TestPruneDryRunHoldsWhatTheLiveRunHolds(t *testing.T) {
	for name, c := range map[string]struct {
		spoil func(t *testing.T, work, rt string)
		want  string
	}{
		"the user's ignore file cannot be read": {func(t *testing.T, work, _ string) { mustGit(t, work, "config", "core.excludesFile", t.TempDir()) },
			"could-not-check: untracked and ignored files: git status"},
		"HEAD is replaced by a commit with another tree": {func(t *testing.T, work, rt string) {
			mustGit(t, work, "replace", mustGit(t, rt, "rev-parse", "HEAD"), mustGit(t, rt, "commit-tree", "-m", "x", "HEAD~1^{tree}"))
		}, "holds uncommitted or untracked files: other/x"},
	} {
		t.Run(name, func(t *testing.T) {
			work := docsRepo(t)
			writeFile(t, filepath.Join(work, "other", "x"), "x\n")
			mustGit(t, work, "add", "other")
			mustGit(t, work, "commit", "-q", "-m", "other")
			mustGit(t, work, "push", "-q", "origin", "main")
			rt := addWorktree(t, "same")
			settle(t, rt)
			advanceMain(t, work, "past")
			c.spoil(t, work, rt)
			ran := filepath.Join(t.TempDir(), "ran")
			plantHooks(t, "before_remove: echo x >> "+ran+"\n")
			held := func(args ...string) string {
				rc, stderr := runCapErr(t, args)
				for line := range strings.SplitSeq(stderr, "\n") {
					if rc == deskkit.ExitOK && strings.Contains(line, "skipped "+resolvePath(rt)) {
						return line
					}
				}
				t.Fatalf("rc=%d, no hold:\n%s", rc, stderr)
				return ""
			}
			dry, live := held("prune", "--dry-run"), held("prune", "--no-singleton")
			if dry != live || !strings.Contains(dry, c.want) || strings.Contains(live, "changed during") {
				t.Errorf("dry run: %s\nlive run: %s\nwant both with %q", dry, live, c.want)
			}
			if _, err := os.Stat(ran); err == nil {
				t.Error("before_remove ran for a tree that is kept")
			}
		})
	}
}

// What a hook writes is still seen, and a hook runs only for a tree that passed the whole check.
func TestBeforeRemoveRunsBetweenTwoWholeChecks(t *testing.T) {
	work := docsRepo(t)
	rt := addWorktree(t, "hooked")
	settle(t, rt)
	advanceMain(t, work, "past")
	plantHooks(t, "before_remove: echo late > late.md\n")
	var asked []bool
	orig := looseFilesIn
	looseFilesIn = func(common, dir string, seen *judgedTree) (looseFiles, error) {
		asked = append(asked, seen == nil)
		return orig(common, dir, seen)
	}
	t.Cleanup(func() { looseFilesIn = orig })
	_, stderr := runCapErr(t, []string{"prune"})
	assertExists(t, rt)
	if len(asked) != 3 || asked[0] || !asked[1] || !asked[2] || !strings.Contains(stderr, "late.md") {
		t.Fatalf("whole checks %v, want the look, then a whole one before and after the hook:\n%s", asked, stderr)
	}
}
