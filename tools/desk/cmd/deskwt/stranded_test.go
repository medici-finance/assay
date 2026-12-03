package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A worktree outside the sanctioned prefixes, locked with no session, can be cleared by no
// desk verb, and nothing said so (#8074). `deskwt stranded` is the read-only report: it names
// every such tree, judges it clean (ignored files included) and pushed (HEAD equal to its
// upstream), and prints the two git commands a person runs. It changes nothing itself.

// strandedTree plants the issue's shape: a worktree outside both prefixes on branch br, set to
// track origin/main at origin/main's commit, locked with no reason. It returns the resolved path.
func strandedTree(t *testing.T, work, br string) string {
	t.Helper()
	held := branchHeld(t, work, br)
	mustGit(t, held, "branch", "--set-upstream-to", "refs/remotes/origin/main")
	bareLock(t, work, held)
	return resolvePath(held)
}

func clearLines(work, rt string) []string {
	shared := resolvePath(work)
	return []string{
		"git -C " + shared + " worktree unlock " + rt,
		"git -C " + shared + " worktree remove " + rt,
	}
}

// regression: #8074
func TestStrandedPrintsCommands(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	rt := strandedTree(t, work, "strand-a")

	rc, stdout, stderr := runCapBoth(t, []string{"stranded"})
	if rc != deskkit.ExitOK {
		t.Fatalf("rc=%d, want 0:\n%s%s", rc, stdout, stderr)
	}
	wantAll(t, stdout, append(clearLines(work, rt), "CLEAR "+rt, "strand-a",
		"1 clearable, 0 kept")...)
	if !isLocked(t, work, rt) {
		t.Fatalf("the report changed the lock; it must be read only")
	}
	if _, err := os.Stat(rt); err != nil {
		t.Fatalf("the report touched the worktree: %v", err)
	}
}

// Every gate the issue names holds the tree: it is listed as KEEP with the reason, and no
// command is printed for it. A tree the report does not cover is not listed at all.
//
// regression: #8074
func TestStrandedGatesHold(t *testing.T) {
	cases := []struct {
		name  string
		plant func(t *testing.T, work, rt string)
		why   string // "" = not listed at all
	}{
		{"dirty tracked file", func(t *testing.T, work, rt string) {
			writeFile(t, filepath.Join(rt, "README.md"), "changed\n")
		}, "uncommitted or untracked changes"},
		{"untracked file", func(t *testing.T, work, rt string) {
			writeFile(t, filepath.Join(rt, "notes.txt"), "x\n")
		}, "uncommitted or untracked changes"},
		{"ignored file", func(t *testing.T, work, rt string) {
			exclude := filepath.Join(work, ".git", "info", "exclude")
			if err := os.MkdirAll(filepath.Dir(exclude), 0o755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, exclude, "build.log\n")
			writeFile(t, filepath.Join(rt, "build.log"), "x\n")
		}, "ignored files"},
		{"ahead of upstream", func(t *testing.T, work, rt string) {
			mustGit(t, rt, "-c", "user.name=T", "-c", "user.email=t@example.com",
				"commit", "--allow-empty", "-m", "local only")
		}, "HEAD is not its upstream"},
		{"no upstream", func(t *testing.T, work, rt string) {
			mustGit(t, rt, "branch", "--unset-upstream")
		}, "no upstream"},
		{"detached HEAD", func(t *testing.T, work, rt string) {
			mustGit(t, rt, "checkout", "--detach", "--quiet")
		}, "detached"},
		{"session lock", func(t *testing.T, work, rt string) {
			mustGit(t, work, "worktree", "unlock", rt)
			lockAs(t, work, rt, "live-one")
		}, ""},
		{"unlocked", func(t *testing.T, work, rt string) {
			mustGit(t, work, "worktree", "unlock", rt)
		}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			rt := strandedTree(t, work, "strand-b")
			c.plant(t, work, rt)

			rc, stdout, stderr := runCapBoth(t, []string{"stranded"})
			if rc != deskkit.ExitOK {
				t.Fatalf("rc=%d, want 0:\n%s%s", rc, stdout, stderr)
			}
			for _, cmd := range clearLines(work, rt) {
				if strings.Contains(stdout, cmd) {
					t.Fatalf("a held tree was offered for clearing:\n%s", stdout)
				}
			}
			if c.why == "" {
				if strings.Contains(stdout, rt) {
					t.Fatalf("a tree outside the report's scope was listed:\n%s", stdout)
				}
				return
			}
			wantAll(t, stdout, "KEEP "+rt, c.why, "0 clearable, 1 kept")
		})
	}
}

// A tree inside a sanctioned prefix is remove's and prune's to judge; the report never
// lists it, however it is locked.
//
// regression: #8074
func TestStrandedSkipsSanctioned(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	inside := resolvePath(addWorktree(t, "inside"))
	bareLock(t, work, inside)

	rc, stdout, stderr := runCapBoth(t, []string{"stranded"})
	if rc != deskkit.ExitOK {
		t.Fatalf("rc=%d, want 0:\n%s%s", rc, stdout, stderr)
	}
	if strings.Contains(stdout, inside) {
		t.Fatalf("a sanctioned tree was listed:\n%s", stdout)
	}
	wantAll(t, stdout, "0 clearable, 0 kept")
}

// The held-branch refusal names the stranded holder and the report (#8074 third ask).
//
// regression: #8074
func TestAddNamesStrandedHolder(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	rt := strandedTree(t, work, "strand-c")

	rc, stderr := runCapErr(t, []string{"add", "fresh", "--branch", "strand-c"})
	if rc != deskkit.ExitRefused {
		t.Fatalf("rc=%d, want the held-branch refusal:\n%s", rc, stderr)
	}
	wantAll(t, stderr, holderKept, deskkit.HolderStrandedMarker, rt, "deskwt stranded")
	// deskdispatch selects its hint on the marker at the START of a line (prompt.go); a marker
	// moved mid-line would silence that hint without failing anything else.
	if !strings.Contains(stderr, "\n"+deskkit.HolderStrandedMarker+" ") {
		t.Fatalf("%q does not start a line:\n%s", deskkit.HolderStrandedMarker, stderr)
	}
	if strings.Contains(stderr, holderOffer) {
		t.Fatalf("a path outside the prefixes was offered for removal:\n%s", stderr)
	}
}

// An out-of-prefix holder that fails a gate is not called stranded.
//
// regression: #8074
func TestAddDirtyHolderNotStranded(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	rt := strandedTree(t, work, "strand-d")
	writeFile(t, filepath.Join(rt, "notes.txt"), "x\n")

	rc, stderr := runCapErr(t, []string{"add", "fresh", "--branch", "strand-d"})
	if rc != deskkit.ExitRefused {
		t.Fatalf("rc=%d, want the held-branch refusal:\n%s", rc, stderr)
	}
	if strings.Contains(stderr, deskkit.HolderStrandedMarker) {
		t.Fatalf("a dirty holder was called stranded:\n%s", stderr)
	}
}

// The prune plan states how many out-of-prefix trees it keeps, BEFORE the rows, so a view cut
// after the first few lines still carries the total (#8074 fourth ask).
//
// regression: #8074
func TestPruneCountsProtected(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	strandedTree(t, work, "strand-e")
	strandedTree(t, work, "strand-f")

	rc, stderr := runCapErr(t, []string{"prune", "--reap-dead-sessions", "--dry-run", "--no-singleton"})
	if rc != deskkit.ExitOK {
		t.Fatalf("rc=%d:\n%s", rc, stderr)
	}
	head := "2 worktree(s) outside the sanctioned prefixes are kept"
	wantAll(t, stderr, head, "deskwt stranded")
	if strings.Index(stderr, head) > strings.Index(stderr, "  KEEP ") {
		t.Fatalf("the count must precede the plan rows:\n%s", stderr)
	}
}

// The count line belongs to the dry-run plan only (Desk-decided item 3): a live
// `prune --reap-dead-sessions` keeps the same trees and lists them, without the header.
//
// regression: #8074
func TestPruneLiveOmitsProtectedCount(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	a := strandedTree(t, work, "strand-g")
	b := strandedTree(t, work, "strand-h")

	rc, stderr := runCapErr(t, []string{"prune", "--reap-dead-sessions", "--no-singleton"})
	if rc != deskkit.ExitOK {
		t.Fatalf("rc=%d:\n%s", rc, stderr)
	}
	if strings.Contains(stderr, "outside the sanctioned prefixes are kept") {
		t.Fatalf("a live sweep printed the dry-run count line:\n%s", stderr)
	}
	for _, rt := range []string{a, b} {
		if !isLocked(t, work, rt) {
			t.Fatalf("a live sweep touched the out-of-prefix tree %s:\n%s", rt, stderr)
		}
	}
}

// Every row shows the lock reason a CLEAR advises lifting, so a deliberate free-text hold is
// visible before anyone runs `git worktree unlock` (security review S3).
//
// regression: #8074
func TestStrandedShowsLockReason(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	bare := strandedTree(t, work, "strand-r1")
	held := branchHeld(t, work, "strand-r2")
	mustGit(t, held, "branch", "--set-upstream-to", "refs/remotes/origin/main")
	mustGit(t, work, "worktree", "lock", "--reason", "kept for the audit, ask before clearing", held)
	held = resolvePath(held)
	writeFile(t, filepath.Join(held, "notes.txt"), "x\n") // a KEEP row carries the reason too

	rc, stdout, stderr := runCapBoth(t, []string{"stranded"})
	if rc != deskkit.ExitOK {
		t.Fatalf("rc=%d, want 0:\n%s%s", rc, stdout, stderr)
	}
	rows := map[string]string{
		"CLEAR " + bare: `(lock: (no reason given))`,
		"KEEP " + held:  `(lock: "kept for the audit, ask before clearing")`,
	}
	for prefix, want := range rows {
		found := false
		for _, line := range strings.Split(stdout, "\n") {
			if strings.Contains(line, prefix+" ") {
				found = true
				if !strings.Contains(line, want) {
					t.Fatalf("row %q lacks %s:\n%s", prefix, want, stdout)
				}
			}
		}
		if !found {
			t.Fatalf("no row %q:\n%s", prefix, stdout)
		}
	}
}
