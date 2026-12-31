package main

// A removal finishes, or leaves the worktree whole and registered (removetree.go).

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func asOrdinaryUser(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("folder modes bind only an ordinary user on a Unix host")
	}
}

// readOnlyFolder plants a folder of mode 0555 with one entry, as the Go module cache has them.
func readOnlyFolder(t *testing.T, target, entry string) {
	t.Helper()
	dir := filepath.Join(target, "node_modules", "pkg")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if entry == "folder" {
		if err := os.Mkdir(filepath.Join(dir, "empty"), 0o755); err != nil {
			t.Fatal(err)
		}
	} else {
		writeFile(t, filepath.Join(dir, "index.js"), "// from the registry\n")
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}

func ignoreNodeModules(t *testing.T, work string) {
	t.Helper()
	writeFile(t, filepath.Join(work, ".git", "info", "exclude"), "node_modules/\n")
}

// assertWhole proves a refused removal cost nothing: the files, the link and the registration
// are there, git can use the tree, and no renamed copy is left beside it.
func assertWhole(t *testing.T, work, target string) {
	t.Helper()
	for _, f := range []string{".git", "README.md"} {
		assertExists(t, filepath.Join(target, f))
	}
	if !registered(t, work, target) {
		t.Fatalf("%s lost its registration", target)
	}
	mustGit(t, target, "status")
	assertNoLeftover(t, target)
}

func assertNoLeftover(t *testing.T, target string) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(filepath.Dir(target), removingPrefix+"*"))
	if err != nil || len(left) != 0 {
		t.Fatalf("left behind: %v (%v)", left, err)
	}
}

func TestRemovalFinishesWithReadOnlyFolder(t *testing.T) {
	asOrdinaryUser(t)
	for _, verb := range []string{"prune", "remove"} {
		t.Run(verb, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			ignoreNodeModules(t, work)
			target := addWorktree(t, "readonly-"+verb)
			advanceMain(t, work, "past")
			readOnlyFolder(t, target, "file")
			args := []string{"prune"}
			if verb == "remove" {
				args = []string{"remove", target}
			}
			rc, out := runCapErr(t, args)
			if rc != deskkit.ExitOK {
				t.Fatalf("rc = %d: %s", rc, out)
			}
			gone(t, target, out)
			if registered(t, work, target) {
				t.Fatalf("still registered: %s", out)
			}
			assertNoLeftover(t, target)
		})
	}
}

// Review retirement removes through `git worktree remove`, which half deletes in the same way.
// git reports no file there, so only an empty folder inside the read-only one gets this far.
func TestReviewRetirementFinishesWithReadOnlyFolder(t *testing.T) {
	asOrdinaryUser(t)
	_, r, admin := finishedReview(t)
	if err := r.Acknowledge(admin); err != nil {
		t.Fatal(err)
	}
	readOnlyFolder(t, r.Home, "folder")
	out := pruneOK(t)
	if !strings.Contains(out, "review_retired=1") {
		t.Fatal(out)
	}
	gone(t, r.Home, out)
	if _, err := os.Stat(admin); !os.IsNotExist(err) {
		t.Fatalf("registration survived: %v", err)
	}
}

// folderToRefuse plants the folder refuseFolders refuses. It holds no file, so no gate that
// looks for files is what keeps the tree.
func folderToRefuse(t *testing.T, target string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(target, "pkg", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// refuseFolders makes every folder named "pkg" count as another user's, which a test cannot
// make for real without root.
func refuseFolders(t *testing.T) {
	t.Helper()
	orig := canEmptyFolder
	canEmptyFolder = func(p string, fi os.FileInfo) error {
		if filepath.Base(p) == "pkg" {
			return errors.New("it belongs to another user")
		}
		return orig(p, fi)
	}
	t.Cleanup(func() { canEmptyFolder = orig })
}

// A folder this user cannot empty stops the removal before anything is deleted. The lock that
// prune or remove retired for the removal comes back, and the dry run says the same.
func TestRemovalThatCannotFinishLeavesTreeWhole(t *testing.T) {
	t.Run("prune", func(t *testing.T) {
		work := newRepo(t)
		withEnv(t, work)
		target := addWorktree(t, "foreign")
		advanceMain(t, work, "past")
		folderToRefuse(t, target)
		opened := filepath.Join(target, "aaa") // opened before the walk reaches the refusal
		if err := os.Mkdir(opened, 0o555); err != nil {
			t.Fatal(err)
		}
		refuseFolders(t)
		plan := pruneOK(t, "--dry-run")
		live := pruneOK(t, "--no-singleton")
		for _, out := range []string{plan, live} {
			if !strings.Contains(out, "belongs to another user") || strings.Contains(out, "remove 1") || strings.Contains(out, "removed 1") {
				t.Fatalf("want a hold that names the folder:\n%s", out)
			}
		}
		if fi, err := os.Stat(opened); err != nil || fi.Mode().Perm() != 0o555 {
			t.Fatalf("a folder opened for the delete kept the new mode: %v %v", fi, err)
		}
		assertWhole(t, work, target)
	})
	t.Run("dead session", func(t *testing.T) {
		work := newRepo(t)
		withEnv(t, work)
		target, _ := openPRWorktree(t, work, "foreign-reap")
		folderToRefuse(t, target)
		lockAs(t, work, target, "dead")
		plantBeacon(t, "dead", time.Now().Add(-6*time.Hour))
		refuseFolders(t)
		plan := pruneOK(t, "--reap-dead-sessions", "--dry-run")
		live := pruneOK(t, "--reap-dead-sessions", "--no-singleton")
		if strings.Contains(plan, "REAP ") || !strings.Contains(plan, "belongs to another user") || !strings.Contains(live, "dead-session-reaped 0") {
			t.Fatalf("want KEEP:\n%s\n%s", plan, live)
		}
		assertWhole(t, work, target)
		assertLocked(t, work, target, true)
	})
	t.Run("remove", func(t *testing.T) {
		work := newRepo(t)
		withEnv(t, work)
		target := addWorktree(t, "foreign-remove")
		lockAs(t, work, target, "test")
		folderToRefuse(t, target)
		refuseFolders(t)
		rc, out := runCapErr(t, []string{"remove", target})
		if rc != deskkit.ExitUnverifiable || !strings.Contains(out, "belongs to another user") {
			t.Fatalf("rc = %d: %s", rc, out)
		}
		assertWhole(t, work, target)
		assertLocked(t, work, target, true)
	})
	t.Run("review", func(t *testing.T) {
		work, r, admin := finishedReview(t)
		if err := r.Acknowledge(admin); err != nil {
			t.Fatal(err)
		}
		folderToRefuse(t, r.Home)
		refuseFolders(t)
		for _, args := range [][]string{{"--dry-run"}, {"--no-singleton"}} {
			if out := pruneOK(t, args...); !strings.Contains(out, "belongs to another user") {
				t.Fatalf("%v: %s", args, out)
			}
		}
		assertWhole(t, work, r.Home)
	})
}

// The same, with a real failure: the folder that holds the worktrees refuses the last step.
func TestRemovalUnderReadOnlyParentLeavesTreeWhole(t *testing.T) {
	asOrdinaryUser(t)
	work := newRepo(t)
	withEnv(t, work)
	target := addWorktree(t, "readonly-parent")
	advanceMain(t, work, "past")
	readOnlyFolder(t, target, "folder")
	parent := filepath.Dir(target)
	if err := os.Chmod(parent, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o755) })
	out := pruneOK(t)
	if !strings.Contains(out, "removed 0 merged+clean") {
		t.Fatal(out)
	}
	assertWhole(t, work, target)
	fi, err := os.Stat(filepath.Join(target, "node_modules", "pkg"))
	if err != nil || fi.Mode().Perm() != 0o555 {
		t.Fatalf("the read-only folder did not get its mode back: %v %v", fi, err)
	}
}

// role-clean unlocks before it removes, so a removal that fails has to lock again.
func TestRoleCleanThatCannotFinishLocksAgain(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	if rc := run([]string{"role-init", "--role", "verifier", "--session", "keep"}); rc != deskkit.ExitOK {
		t.Fatalf("role-init rc = %d", rc)
	}
	target := filepath.Join(tmpBaseDir, "tracker-verify-desk-keep")
	folderToRefuse(t, target)
	refuseFolders(t)
	rc, out := runCapErr(t, []string{"role-clean", "--role", "verifier", "--session", "keep"})
	if rc != deskkit.ExitUnverifiable || !strings.Contains(out, "belongs to another user") {
		t.Fatalf("rc = %d: %s", rc, out)
	}
	assertWhole(t, work, target)
	assertLocked(t, work, target, true)
}

// A review removal that git then refuses gives the folders their modes back.
func TestReviewRetirementThatFailsClosesFolders(t *testing.T) {
	_, r, admin := finishedReview(t)
	if err := r.Acknowledge(admin); err != nil {
		t.Fatal(err)
	}
	opened := filepath.Join(r.Home, "aaa")
	if err := os.Mkdir(opened, 0o555); err != nil {
		t.Fatal(err)
	}
	orig := execCommand
	t.Cleanup(func() { execCommand = orig })
	execCommand = func(name string, args ...string) *exec.Cmd {
		if slices.Contains(args, "worktree") && slices.Contains(args, "remove") {
			return orig("git", "not-a-command")
		}
		return orig(name, args...)
	}
	out := pruneOK(t)
	if fi, err := os.Stat(opened); err != nil || fi.Mode().Perm() != 0o555 {
		t.Fatalf("a folder opened for the removal kept the new mode: %v %v\n%s", fi, err, out)
	}
}

// On a full disk even the rename can fail. The tree is then deleted where it is, as it always
// was: a full disk is why somebody prunes.
func TestPruneRemovesOnFullDisk(t *testing.T) {
	for _, full := range []error{syscall.ENOSPC, syscall.EDQUOT} {
		work := newRepo(t)
		withEnv(t, work)
		target := addWorktree(t, "full-disk")
		advanceMain(t, work, "past")
		orig := renameAside
		renameAside = func(from, to string) error { return &os.LinkError{Op: "rename", Old: from, New: to, Err: full} }
		t.Cleanup(func() { renameAside = orig })
		out := pruneOK(t)
		gone(t, target, out)
		if !strings.Contains(out, "removed 1 merged+clean") {
			t.Fatal(out)
		}
	}
}

// Another process that removes the same tree in between is no failure, and nothing is whole.
func TestPruneOfTreeRemovedMeanwhile(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	target := addWorktree(t, "raced")
	advanceMain(t, work, "past")
	orig := canEmptyFolder
	t.Cleanup(func() { canEmptyFolder = orig })
	canEmptyFolder = func(p string, fi os.FileInfo) error {
		_ = os.RemoveAll(target)
		return orig(p, fi)
	}
	out := pruneOK(t)
	if !strings.Contains(out, "removed 1 merged+clean") || strings.Contains(out, "whole") || registered(t, work, target) {
		t.Fatal(out)
	}
}

// A worktree in a subfolder is renamed to the top of the worktree folder, where the sweep looks
// for leftovers.
func TestRemovalOfNestedTreeIsRenamedToTheTop(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	target := filepath.Join(work, ".claude", "worktrees", "group", "nested")
	mustGit(t, work, "worktree", "add", "-b", "nested", target)
	advanceMain(t, work, "past")
	var to []string
	orig := renameAside
	t.Cleanup(func() { renameAside = orig })
	renameAside = func(from, aside string) error {
		to = append(to, filepath.Dir(aside))
		return orig(from, aside)
	}
	out := pruneOK(t)
	gone(t, target, out)
	if want := resolvePath(filepath.Join(work, ".claude", "worktrees")); len(to) != 1 || to[0] != want {
		t.Fatalf("renamed into %v, want %s", to, want)
	}
}

// A delete cut off by a crash leaves a folder that no registration shows, so the sweep names it.
func TestPruneNamesInterruptedRemoval(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	left := filepath.Join(tmpBaseDir, removingPrefix+"123")
	writeFile(t, filepath.Join(left, "tracker-x", "README.md"), "seed\n")
	if out := pruneOK(t); strings.Contains(out, left) {
		t.Fatalf("a delete that may be at work is reported as interrupted:\n%s", out)
	}
	old := time.Now().Add(-3 * time.Hour)
	if err := os.Chtimes(left, old, old); err != nil {
		t.Fatal(err)
	}
	if out := pruneOK(t, "--no-singleton"); !strings.Contains(out, left+" is what an interrupted removal left") {
		t.Fatalf("the leftover is not named:\n%s", out)
	}
	assertExists(t, filepath.Join(left, "tracker-x", "README.md"))
}
