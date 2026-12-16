package main

// Tests for the verifier home's per-run parent (#7972): placement under the already
// sanctioned <repo-root>/.claude/worktrees/ prefix, read-only sibling snapshots taken from
// merged main (never a working tree), one parent per run, and removal of the whole parent
// by remove and by prune.

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// unlockTree restores owner write permission under dir so t.TempDir can clean up a
// snapshot a test left behind. Registered after the fixture's TempDir, it runs first.
func unlockTree(t *testing.T, dir string) {
	t.Helper()
	t.Cleanup(func() {
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.Type()&fs.ModeSymlink == 0 {
				_ = os.Chmod(p, 0o755)
			}
			return nil
		})
	})
}

// newSibling makes a sibling repository beside work (the DESK_ROOTS layout) whose merged
// main carries lib.txt = "merged", then piles local-only state on top: an unpushed commit,
// a dirty tracked edit and an untracked file. A snapshot must show none of it.
func newSibling(t *testing.T, work, name string) (string, string) {
	t.Helper()
	root := filepath.Dir(work)
	repo := filepath.Join(root, name)
	bare := filepath.Join(root, "origin", name+".git")
	mustGit(t, "", "init", "-b", "main", repo)
	mustGit(t, repo, "config", "user.email", "t@example.com")
	mustGit(t, repo, "config", "user.name", "Test")
	mustGit(t, repo, "config", "commit.gpgsign", "false")
	mustGit(t, "", "init", "--bare", "-b", "main", bare)
	mustGit(t, repo, "remote", "add", "origin", bare)
	writeFile(t, filepath.Join(repo, "lib.txt"), "merged\n")
	writeFile(t, filepath.Join(repo, "pkg", "tool.sh"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(repo, "pkg", "tool.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repo, "add", ".")
	mustGit(t, repo, "commit", "-m", "merged")
	mustGit(t, repo, "push", "--quiet", "origin", "main")
	sha := mustGit(t, repo, "rev-parse", "HEAD")
	mustGit(t, repo, "update-ref", "refs/remotes/origin/main", sha)

	writeFile(t, filepath.Join(repo, "lib.txt"), "local commit\n")
	mustGit(t, repo, "commit", "-am", "unpushed")
	writeFile(t, filepath.Join(repo, "lib.txt"), "dirty edit\n")
	writeFile(t, filepath.Join(repo, "untracked.txt"), "untracked\n")
	return repo, sha
}

// addVerify runs `deskwt add <name> --detach --verify-parent [--sibling s]...` and returns
// its stdout and exit code.
func addVerify(t *testing.T, name string, siblings ...string) (int, string) {
	t.Helper()
	args := []string{"add", name, "--detach", "--verify-parent"}
	for _, s := range siblings {
		args = append(args, "--sibling", s)
	}
	var rc int
	out := capturePipe(t, &os.Stdout, func() { rc = run(args) })
	return rc, out
}

// The on-disk contract, spelled literally so a rename shows up here: the parent is
// verify-<key> (key = the name less a leading "verify-"), its marker .verify-parent, its
// module cache .modcache.
const (
	vpMarker   = ".verify-parent"
	vpModCache = ".modcache"
)

// homeLeaf is the leaf deskwt gives a home inside its per-run parent, derived from the
// worktree name the same way runAdd derives it.
func homeLeaf(name string) string { return "tracker-" + name }

func verifyParentPath(work, name string) string {
	return filepath.Join(resolvePath(work), ".claude", "worktrees", "verify-"+strings.TrimPrefix(name, "verify-"))
}

// regression: #7972
func TestVerifyParentPlacement(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	unlockTree(t, filepath.Dir(work))

	rc, out := addVerify(t, "verify-item-s1")
	if rc != deskkit.ExitOK {
		t.Fatalf("add --verify-parent rc = %d, want 0", rc)
	}
	parent := verifyParentPath(work, "verify-item-s1")
	if filepath.Base(parent) != "verify-item-s1" {
		t.Fatalf("parent %s: the key must not double the verify- prefix", parent)
	}
	target := filepath.Join(parent, homeLeaf("verify-item-s1"))
	if got := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0]); got != target {
		t.Fatalf("stdout home = %q, want %q", got, target)
	}
	if !strings.Contains(mustGit(t, work, "worktree", "list", "--porcelain"), target) {
		t.Fatalf("%s is not a registered worktree", target)
	}
	for _, p := range []string{filepath.Join(parent, vpMarker), filepath.Join(parent, vpModCache)} {
		assertExists(t, p)
	}
	if fi, err := os.Stat(filepath.Join(parent, vpModCache)); err != nil || !fi.IsDir() {
		t.Fatalf("module cache is not a directory: %v", err)
	}
	// Not under the tmp prefix any more: the per-run parent is the home's directory.
	if _, err := os.Stat(filepath.Join(tmpBaseDir, homeLeaf("verify-item-s1"))); !os.IsNotExist(err) {
		t.Fatalf("a verify-parent home must not also land under the tmp prefix (err=%v)", err)
	}

	// The refusals, each before anything is created.
	for _, args := range [][]string{
		{"add", "vp-nodetach", "--verify-parent"},
		{"add", "vp-sibonly", "--detach", "--sibling", "libsib"},
		{"add", "vp-badsib", "--detach", "--verify-parent", "--sibling", ".."},
		{"add", "vp-dupsib", "--detach", "--verify-parent", "--sibling", "a", "--sibling", "a"},
		{"add", "vp-cache", "--detach", "--verify-parent", "--sibling", ".modcache"},
	} {
		if rc := run(args); rc != deskkit.ExitRefused {
			t.Fatalf("%v rc = %d, want %d", args, rc, deskkit.ExitRefused)
		}
	}
	// A sibling with no checkout beside this one is could-not-check, and leaves no parent.
	if rc, _ := addVerify(t, "verify-nosib", "absent"); rc != deskkit.ExitUnverifiable {
		t.Fatalf("missing sibling rc = %d, want %d", rc, deskkit.ExitUnverifiable)
	}
	if _, err := os.Stat(verifyParentPath(work, "verify-nosib")); !os.IsNotExist(err) {
		t.Fatalf("a refused add left its parent behind (err=%v)", err)
	}
}

// regression: #7972
func TestSiblingSnapshotReadOnlyMain(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	unlockTree(t, filepath.Dir(work))
	repo, sha := newSibling(t, work, "libsib")

	if rc, _ := addVerify(t, "verify-snap", "libsib"); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	parent := verifyParentPath(work, "verify-snap")
	target := filepath.Join(parent, homeLeaf("verify-snap"))

	// ../libsib from the home resolves to this run's snapshot, at MERGED main.
	got, err := os.ReadFile(filepath.Join(target, "..", "libsib", "lib.txt"))
	if err != nil {
		t.Fatalf("../libsib/lib.txt does not resolve from the home: %v", err)
	}
	if string(got) != "merged\n" {
		t.Fatalf("snapshot lib.txt = %q, want the merged-main content (not a local commit or a dirty edit)", got)
	}
	snap := filepath.Join(parent, "libsib")
	if _, err := os.Lstat(filepath.Join(snap, "untracked.txt")); !os.IsNotExist(err) {
		t.Fatalf("snapshot carries untracked.txt from the working tree (err=%v)", err)
	}
	// Its .git is a repository of its own, never a pointer into the sibling's repository: the
	// sibling's objects are reached only through a read-only object alternate.
	if fi, err := os.Lstat(filepath.Join(snap, ".git")); err != nil || !fi.IsDir() {
		t.Fatalf("snapshot .git is not the snapshot's own repository directory (err=%v)", err)
	}
	alt, err := os.ReadFile(filepath.Join(snap, ".git", "objects", "info", "alternates"))
	if err != nil || resolvePath(strings.TrimSpace(string(alt))) != resolvePath(filepath.Join(repo, ".git", "objects")) {
		t.Fatalf("snapshot alternates = %q (err=%v), want the sibling's object store", alt, err)
	}
	marker, _ := os.ReadFile(filepath.Join(parent, vpMarker))
	if !strings.Contains(string(marker), "sibling libsib "+sha) {
		t.Fatalf("marker does not record the merged-main sha %s:\n%s", sha, marker)
	}

	// Read-only: no write bit anywhere, and a new file cannot be created.
	_ = filepath.WalkDir(snap, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatalf("walk %s: %v", p, err)
		}
		fi, _ := d.Info()
		if fi.Mode().Perm()&0o222 != 0 {
			t.Fatalf("%s is writable (%v)", p, fi.Mode())
		}
		return nil
	})
	if fi, _ := os.Stat(filepath.Join(snap, "pkg", "tool.sh")); fi.Mode().Perm()&0o111 == 0 {
		t.Fatalf("the executable bit was lost: %v", fi.Mode())
	}
	if os.Geteuid() != 0 {
		if err := os.WriteFile(filepath.Join(snap, "new.txt"), []byte("x"), 0o644); err == nil {
			t.Fatalf("wrote a new file into a read-only snapshot")
		}
	}
}

// regression: #7972
func TestConcurrentHomesDistinct(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	unlockTree(t, filepath.Dir(work))
	newSibling(t, work, "libsib")

	for _, n := range []string{"verify-run-a", "verify-run-b"} {
		if rc, _ := addVerify(t, n, "libsib"); rc != deskkit.ExitOK {
			t.Fatalf("add %s rc = %d, want 0", n, rc)
		}
	}
	a := filepath.Join(verifyParentPath(work, "verify-run-a"), "libsib")
	b := filepath.Join(verifyParentPath(work, "verify-run-b"), "libsib")
	if a == b {
		t.Fatalf("two live homes share one sibling path %s", a)
	}
	for _, p := range []string{a, b} {
		assertExists(t, filepath.Join(p, "lib.txt"))
	}
	// Removing one run's home takes its parent and leaves the other run's snapshot whole.
	if rc := run([]string{"remove", filepath.Join(verifyParentPath(work, "verify-run-a"), homeLeaf("verify-run-a"))}); rc != deskkit.ExitOK {
		t.Fatalf("remove rc = %d, want 0", rc)
	}
	assertExists(t, filepath.Join(b, "lib.txt"))

	// A parent another run already holds is never clobbered: the add refuses and the
	// existing parent is untouched.
	held := verifyParentPath(work, "verify-run-c")
	if err := os.MkdirAll(held, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(held, "other-run.txt"), "mine\n")
	if rc, _ := addVerify(t, "verify-run-c", "libsib"); rc != deskkit.ExitRefused {
		t.Fatalf("add over a held parent rc = %d, want %d", rc, deskkit.ExitRefused)
	}
	assertExists(t, filepath.Join(held, "other-run.txt"))
	if _, err := os.Stat(filepath.Join(held, "libsib")); !os.IsNotExist(err) {
		t.Fatalf("a refused add wrote into another run's parent (err=%v)", err)
	}
}

// regression: #7972
func TestRemoveCleansVerifyParent(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	unlockTree(t, filepath.Dir(work))
	newSibling(t, work, "libsib")

	if rc, _ := addVerify(t, "verify-rm", "libsib"); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	parent := verifyParentPath(work, "verify-rm")
	if rc := run([]string{"remove", filepath.Join(parent, homeLeaf("verify-rm"))}); rc != deskkit.ExitOK {
		t.Fatalf("remove rc = %d, want 0", rc)
	}
	gone(t, parent, "")

	// A parent holding something its marker does not name is KEPT; the home still goes.
	if rc, _ := addVerify(t, "verify-keep", "libsib"); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	kept := verifyParentPath(work, "verify-keep")
	writeFile(t, filepath.Join(kept, "notes.txt"), "someone's work\n")
	rc, errout := runCapErr(t, []string{"remove", filepath.Join(kept, homeLeaf("verify-keep"))})
	if rc != deskkit.ExitOK {
		t.Fatalf("remove rc = %d, want 0; stderr:\n%s", rc, errout)
	}
	gone(t, filepath.Join(kept, homeLeaf("verify-keep")), errout)
	assertExists(t, filepath.Join(kept, "notes.txt"))
	if !strings.Contains(errout, "kept the per-run parent") {
		t.Fatalf("a held parent was not reported; stderr:\n%s", errout)
	}
}

// regression: #7972
func TestPruneRemovesVerifyParent(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	unlockTree(t, filepath.Dir(work))
	newSibling(t, work, "libsib")

	if rc, _ := addVerify(t, "verify-pr", "libsib"); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	parent := verifyParentPath(work, "verify-pr")
	target := filepath.Join(parent, homeLeaf("verify-pr"))
	advanceMain(t, work, "vp")
	agedOut(t, work, target)

	// An orphan parent (no home registered) past the fresh window goes too; a fresh one
	// may still be mid-add and stays.
	orphan := verifyParentPath(work, "verify-orphan")
	fresh := verifyParentPath(work, "verify-fresh")
	for _, p := range []string{orphan, fresh} {
		if err := os.MkdirAll(filepath.Join(p, vpModCache), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, vpMarker), []byte("home "+homeLeaf("x")+"\n"), 0o444); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * freshWorktreeSafetyWindow)
	if err := os.Chtimes(filepath.Join(orphan, vpMarker), old, old); err != nil {
		t.Fatal(err)
	}

	rc, errout := runCapErr(t, []string{"prune", "--no-branches", "--no-cache"})
	if rc != deskkit.ExitOK {
		t.Fatalf("prune rc = %d, want 0; stderr:\n%s", rc, errout)
	}
	gone(t, target, errout)
	gone(t, parent, errout)
	gone(t, orphan, errout)
	assertExists(t, filepath.Join(fresh, vpMarker))
	if !strings.Contains(errout, "verify-parents-removed 2") {
		t.Fatalf("prune summary does not count the parents; stderr:\n%s", errout)
	}
}

// assertNoVerifyParent fails when a failed add left its per-run parent behind: a re-dispatch
// under the same session-scoped name would otherwise be refused until prune's window passes.
func assertNoVerifyParent(t *testing.T, work, name, errout string) {
	t.Helper()
	if _, err := os.Lstat(verifyParentPath(work, name)); !os.IsNotExist(err) {
		t.Fatalf("a rolled-back add left its per-run parent behind (err=%v); stderr:\n%s", err, errout)
	}
}

// A role-transport failure rolls back the per-run parent with the home.
// regression: #7972
func TestVPTransportRollback(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	unlockTree(t, filepath.Dir(work))
	newSibling(t, work, "libsib")
	// The scp-style remote is assembled from parts so the source carries no host-alias literal.
	alias := "corp-alias"
	sshOperatorCheckout(t, work, strings.Join([]string{"git", "@", alias, ":", "example-org/tracker.git"}, ""))
	old := sshConfigHostname
	sshConfigHostname = func(alias string) (string, error) { return alias, nil } // resolves to no qualified host
	t.Cleanup(func() { sshConfigHostname = old })

	args := []string{"add", "verify-tp", "--detach", "--verify-parent", "--sibling", "libsib", "--role", "verifier"}
	rc, errout := runCapErr(t, args)
	if rc != deskkit.ExitRefused || !strings.Contains(errout, "ROLLED BACK") {
		t.Fatalf("add with a failing transport rc = %d, want %d and a rollback; stderr:\n%s", rc, deskkit.ExitRefused, errout)
	}
	assertNoVerifyParent(t, work, "verify-tp", errout)
	// The same name is not refused as "already exists" on the retry.
	if _, errout = runCapErr(t, args); strings.Contains(errout, "already exists") {
		t.Fatalf("a retry was refused over the rolled-back parent; stderr:\n%s", errout)
	}
}

// A lock-session failure rolls back the per-run parent with the home.
// regression: #7972
func TestVPLockRollback(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	unlockTree(t, filepath.Dir(work))
	newSibling(t, work, "libsib")
	old := worktreeLockFn
	t.Cleanup(func() { worktreeLockFn = old })
	worktreeLockFn = func(string, string, string) error { return errors.New("lock refused (fixture)") }

	rc, errout := runCapErr(t, []string{"add", "verify-lk", "--detach", "--verify-parent", "--sibling", "libsib",
		"--lock-session", "sess-42"})
	if rc != deskkit.ExitUnverifiable || !strings.Contains(errout, "ROLLED BACK") {
		t.Fatalf("add with a failing lock rc = %d, want %d and a rollback; stderr:\n%s", rc, deskkit.ExitUnverifiable, errout)
	}
	assertAddRolledBack(t, work, filepath.Join(verifyParentPath(work, "verify-lk"), homeLeaf("verify-lk")))
	assertNoVerifyParent(t, work, "verify-lk", errout)
}

// gitIn runs git in dir and returns its trimmed stdout, failing the test with git's exit
// status and stderr when git does not succeed.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

// A Verify row that runs git in ../<repo> (`git -C ../<repo> archive HEAD`, `rev-parse`,
// the go toolchain's VCS stamp) must find a git checkout of that sibling at the pinned
// merged-main commit there. A plain file extract with no repository exits 128 in every
// such row instead.
// regression: #9101
func TestSnapshotIsGitCheckout(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	unlockTree(t, filepath.Dir(work))
	repo, sha := newSibling(t, work, "libsib")
	siblingHead := mustGit(t, repo, "rev-parse", "HEAD")
	// A remote ref other than the pin, naming the sibling's unpushed commit.
	mustGit(t, repo, "update-ref", "refs/remotes/origin/feature", siblingHead)

	if rc, _ := addVerify(t, "verify-gc", "libsib"); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	parent := verifyParentPath(work, "verify-gc")
	snap := filepath.Join(parent, "libsib")
	// The row's own spelling: ../libsib from the home.
	rel := filepath.Join(parent, homeLeaf("verify-gc"), "..", "libsib")

	if got := gitIn(t, rel, "rev-parse", "--show-toplevel"); resolvePath(got) != resolvePath(snap) {
		t.Fatalf("git in ../libsib resolved %s, want the snapshot %s", got, snap)
	}
	for _, rev := range []string{"HEAD", "refs/remotes/origin/main"} {
		if got := gitIn(t, rel, "rev-parse", rev); got != sha {
			t.Fatalf("../libsib %s = %s, want the pinned merged-main commit %s", rev, got, sha)
		}
	}
	if got := gitIn(t, rel, "show", "HEAD:lib.txt"); got != "merged" {
		t.Fatalf("../libsib HEAD:lib.txt = %q, want the merged-main content", got)
	}
	if got := gitIn(t, rel, "archive", "--format=tar", "HEAD"); !strings.Contains(got, "merged") {
		t.Fatalf("git archive HEAD in ../libsib carries no merged-main content")
	}
	// The go toolchain's VCS stamp reads exactly these two; a clean checkout reports nothing.
	if got := gitIn(t, rel, "status", "--porcelain"); got != "" {
		t.Fatalf("../libsib is not a clean checkout of its HEAD:\n%s", got)
	}
	gitIn(t, rel, "-c", "log.showsignature=false", "log", "-1", "--format=%H:%ct")
	// The snapshot records the pinned origin/main and no other ref of the sibling's.
	if got := gitIn(t, rel, "for-each-ref", "--format=%(refname)"); got != snapshotMainRef {
		t.Fatalf("../libsib refs = %q, want only %s", got, snapshotMainRef)
	}

	// The sibling's own checkout is never the one git reached, and it is left untouched.
	if got := mustGit(t, repo, "rev-parse", "HEAD"); got != siblingHead {
		t.Fatalf("the sibling's checkout moved: HEAD %s, was %s", got, siblingHead)
	}
}

// The postcondition every snapshot passes is a positive control for the class. Each case
// below is wrong in exactly one way, so each condition of checkSnapshotCheckout is pinned
// on its own: a plain extract behind an inert .git file, a git file into a repository at
// the pin, HEAD at the pin with origin/main elsewhere, and origin/main at the pin with HEAD
// elsewhere. Each is refused as could-not-check.
// regression: #9101
func TestSnapshotCheckRefuses(t *testing.T) {
	root := t.TempDir()
	withEnv(t, root)
	repo := filepath.Join(root, "libsib")
	mustGit(t, "", "init", "-q", "-b", "main", repo)
	mustGit(t, repo, "config", "user.email", "t@example.com")
	mustGit(t, repo, "config", "user.name", "Test")
	mustGit(t, repo, "config", "commit.gpgsign", "false")
	writeFile(t, filepath.Join(repo, "lib.txt"), "merged\n")
	mustGit(t, repo, "add", ".")
	mustGit(t, repo, "commit", "-q", "-m", "merged")
	pin := mustGit(t, repo, "rev-parse", "HEAD")
	writeFile(t, filepath.Join(repo, "lib.txt"), "later\n")
	mustGit(t, repo, "commit", "-q", "-am", "later")
	later := mustGit(t, repo, "rev-parse", "HEAD")
	src := siblingSource{name: "libsib", repo: repo, sha: pin}

	refused := func(what, dir string) {
		t.Helper()
		err := checkSnapshotCheckout(src, dir)
		if err == nil || deskkit.ExitCodeOf(err) != deskkit.ExitUnverifiable {
			t.Fatalf("%s: snapshot check = %v, want could-not-check", what, err)
		}
	}
	at := func(head, main string) {
		t.Helper()
		mustGit(t, repo, "checkout", "-q", "--detach", head)
		mustGit(t, repo, "update-ref", snapshotMainRef, main)
	}

	// A plain extract behind the inert boundary file: the shape that exits 128 in a row.
	extract := filepath.Join(root, "extract")
	writeFile(t, filepath.Join(extract, "lib.txt"), "merged\n")
	if err := writeGitBoundary(extract); err != nil {
		t.Fatal(err)
	}
	refused("plain extract", extract)

	// A git file into a repository whose HEAD and origin/main are both the pin: the refs are
	// right, but the repository is not the snapshot's own.
	at(pin, pin)
	linked := filepath.Join(root, "linked")
	writeFile(t, filepath.Join(linked, ".git"), "gitdir: "+filepath.Join(repo, ".git")+"\n")
	refused("git file into another repository", linked)

	at(pin, later)
	refused("HEAD at the pin, origin/main elsewhere", repo)
	at(later, pin)
	refused("origin/main at the pin, HEAD elsewhere", repo)

	// A repository of its own at the pin on both refs passes.
	at(pin, pin)
	if err := checkSnapshotCheckout(src, repo); err != nil {
		t.Fatalf("a checkout of the pinned commit was refused: %v", err)
	}
}

// Every entry of a snapshot must resolve inside it. An entry that leads outside, or whose
// resolution cannot be confirmed, is refused as could-not-check; one that stays inside is
// kept.
// regression: #9101
func TestSnapshotEntryContainment(t *testing.T) {
	root := t.TempDir()
	src := siblingSource{name: "libsib", sha: strings.Repeat("a", 40)}
	snap := func(t *testing.T) string {
		t.Helper()
		d := filepath.Join(t.TempDir(), "libsib")
		writeFile(t, filepath.Join(d, "lib.txt"), "merged\n")
		writeFile(t, filepath.Join(d, "pkg", "tool.sh"), "#!/bin/sh\n")
		writeFile(t, filepath.Join(d, ".git", "HEAD"), "ref: refs/heads/main\n")
		return d
	}
	link := func(t *testing.T, target, at string) {
		t.Helper()
		if err := os.Symlink(target, at); err != nil {
			t.Fatal(err)
		}
	}
	const outside, unconfirmed = "resolves outside the snapshot", "cannot be confirmed inside the snapshot"
	for _, c := range []struct {
		name, why string
		plant     func(t *testing.T, d string)
	}{
		{"relative-out", outside, func(t *testing.T, d string) { link(t, "../..", filepath.Join(d, "pkg", "up")) }},
		{"absolute-out", outside, func(t *testing.T, d string) { link(t, root, filepath.Join(d, "out")) }},
		// Lexically inside (self/.. cleans to .), outside once resolved on disk.
		{"via-inner", outside, func(t *testing.T, d string) {
			link(t, ".", filepath.Join(d, "self"))
			link(t, "self/..", filepath.Join(d, "via"))
		}},
		{"unresolved", unconfirmed, func(t *testing.T, d string) { link(t, "missing.txt", filepath.Join(d, "gone")) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := snap(t)
			c.plant(t, d)
			err := checkSnapshotContained(src, d)
			if err == nil || deskkit.ExitCodeOf(err) != deskkit.ExitUnverifiable || !strings.Contains(err.Error(), c.why) {
				t.Fatalf("containment check = %v, want could-not-check (%s)", err, c.why)
			}
		})
	}
	t.Run("inside", func(t *testing.T) {
		d := snap(t)
		link(t, "lib.txt", filepath.Join(d, "alias.txt"))
		link(t, "../lib.txt", filepath.Join(d, "pkg", "lib.txt"))
		link(t, "pkg", filepath.Join(d, "tools"))
		if err := checkSnapshotContained(src, d); err != nil {
			t.Fatalf("a snapshot whose entries stay inside it was refused: %v", err)
		}
	})
}

// add refuses, and leaves no per-run parent behind, when the sibling's merged main carries
// an entry that resolves outside the snapshot.
// regression: #9101
func TestAddRefusesUncontained(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	unlockTree(t, filepath.Dir(work))
	repo, sha := newSibling(t, work, "libsib")
	mustGit(t, repo, "reset", "-q", "--hard", sha)
	mustGit(t, repo, "clean", "-qfd")
	if err := os.Symlink("../../..", filepath.Join(repo, "pkg", "up")); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repo, "add", ".")
	mustGit(t, repo, "commit", "-q", "-m", "entry")
	mustGit(t, repo, "push", "--quiet", "origin", "HEAD:main")
	mustGit(t, repo, "update-ref", "refs/remotes/origin/main", mustGit(t, repo, "rev-parse", "HEAD"))

	if rc, _ := addVerify(t, "verify-ct", "libsib"); rc != deskkit.ExitUnverifiable {
		t.Fatalf("add rc = %d, want %d (could-not-check)", rc, deskkit.ExitUnverifiable)
	}
	if _, err := os.Lstat(verifyParentPath(work, "verify-ct")); !os.IsNotExist(err) {
		t.Fatalf("refused add left its per-run parent behind (err=%v)", err)
	}
}

// git run anywhere in the per-run parent never walks up to the dispatching repository's
// shared checkout: in a snapshot (or a directory inside one) it stops at the snapshot's own
// repository, and in the module cache or the parent itself it fails closed. The home is
// still its own worktree.
// regression: #7972
func TestSnapshotGitBoundary(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	unlockTree(t, filepath.Dir(work))
	newSibling(t, work, "libsib")

	if rc, _ := addVerify(t, "verify-gb", "libsib"); rc != deskkit.ExitOK {
		t.Fatalf("add rc = %d, want 0", rc)
	}
	parent := verifyParentPath(work, "verify-gb")
	snap := filepath.Join(parent, "libsib")
	for _, d := range []string{snap, filepath.Join(snap, "pkg")} {
		out, err := runGit(d, "rev-parse", "--show-toplevel")
		if err != nil || resolvePath(strings.TrimSpace(out)) != resolvePath(snap) {
			t.Fatalf("git in %s resolved %q (err=%v), want the snapshot's own repository %s", d, strings.TrimSpace(out), err, snap)
		}
	}
	for _, d := range []string{filepath.Join(parent, vpModCache), parent} {
		if out, err := runGit(d, "rev-parse", "--show-toplevel"); err == nil {
			t.Fatalf("git in %s resolved a repository (%s) instead of failing closed", d, strings.TrimSpace(out))
		}
	}
	home := filepath.Join(parent, homeLeaf("verify-gb"))
	if out, err := runGit(home, "rev-parse", "--show-toplevel"); err != nil || resolvePath(strings.TrimSpace(out)) != resolvePath(home) {
		t.Fatalf("the home is not its own worktree: %q, %v", out, err)
	}
	// The home's removal still clears the whole parent, boundary file included.
	if rc := run([]string{"remove", home}); rc != deskkit.ExitOK {
		t.Fatalf("remove rc = %d, want 0", rc)
	}
	gone(t, parent, "")
}
