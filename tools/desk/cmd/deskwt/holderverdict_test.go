package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A resume refused because another worktree holds the PR branch reports four checks on that
// holder. Only a holder passing all four is offered for removal; nothing is removed by `add`.

const (
	holderRunKey = "assay--issue-8"
	resumeRunKey = "assay--issue-9"
	holderOffer  = "All four holder checks passed"
	holderKept   = "Holder kept:"
)

// heldResume builds a worktree holding branch feat, stamped as another run's home, and the
// argv of the resume that wants that branch.
func heldResume(t *testing.T) (work, home string, resume []string) {
	t.Helper()
	work = newRepo(t)
	withEnv(t, work)
	head := mustGit(t, work, "rev-parse", "HEAD")
	upstream := "refs/remotes/origin/feat"
	mustGit(t, work, "update-ref", upstream, head)
	add := []string{"add", "holder", "--branch", "feat", "--base", head, "--upstream", upstream}
	if rc, stderr := runCapErr(t, add); rc != deskkit.ExitOK {
		t.Fatalf("fixture add rc=%d:\n%s", rc, stderr)
	}
	home = resolvePath(filepath.Join(tmpBaseDir, deskkit.SanctionedWorktreeLeafPrefix+"holder"))
	mustGit(t, home, "config", "extensions.worktreeConfig", "true")
	runKeyed(t, home, holderRunKey)
	resume = []string{"add", "resume", "--branch", "feat", "--base", head, "--upstream", upstream,
		"--adopt-run", resumeRunKey}
	return work, home, resume
}

func wantAll(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

// regression: #4827
func TestHeldBranchOffersRemove(t *testing.T) {
	_, home, resume := heldResume(t)

	rc, stderr := runCapErr(t, resume)
	if rc != deskkit.ExitRefused {
		t.Fatalf("rc=%d, want the held-branch refusal kept:\n%s", rc, stderr)
	}
	wantAll(t, stderr, "CHECKED OUT in the worktree", "clean: pass", "head pushed: pass", "unlocked: pass",
		"claim free: pass", holderOffer, "\n  deskwt remove "+home+"\n")
	if strings.Contains(stderr, holderKept) {
		t.Fatalf("a passing holder was also reported kept:\n%s", stderr)
	}
	if _, err := os.Stat(home); err != nil {
		t.Fatalf("add touched the holder: %v", err)
	}
	// The offered line is one `remove` itself accepts, after which the resume allocates.
	if rc, out := runCapErr(t, []string{"remove", home}); rc != deskkit.ExitOK {
		t.Fatalf("offered remove rc=%d:\n%s", rc, out)
	}
	if rc, out := runCapErr(t, resume); rc != deskkit.ExitOK {
		t.Fatalf("resume after remove rc=%d:\n%s", rc, out)
	}
}

// regression: #4827
func TestHeldBranchNamesFailedCheck(t *testing.T) {
	cases := []struct {
		name  string
		plant func(t *testing.T, work, home string)
		want  string
	}{
		{"untracked file", func(t *testing.T, _, home string) {
			writeFile(t, filepath.Join(home, "scratch.txt"), "x\n")
		}, "clean: FAIL"},
		{"tracked edit", func(t *testing.T, _, home string) {
			writeFile(t, filepath.Join(home, "README.md"), "edited\n")
		}, "clean: FAIL"},
		{"merge in progress", func(t *testing.T, _, home string) {
			head := mustGit(t, home, "rev-parse", "HEAD")
			gitPath := mustGit(t, home, "rev-parse", "--git-path", "MERGE_HEAD")
			if !filepath.IsAbs(gitPath) {
				gitPath = filepath.Join(home, gitPath)
			}
			writeFile(t, gitPath, head+"\n")
		}, "clean: FAIL"},
		{"unpushed commit", func(t *testing.T, _, home string) {
			mustGit(t, home, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "--allow-empty", "-m", "local")
		}, "head pushed: FAIL"},
		{"no upstream", func(t *testing.T, _, home string) {
			mustGit(t, home, "branch", "--unset-upstream")
		}, "head pushed: FAIL"},
		{"locked", func(t *testing.T, work, home string) {
			bareLock(t, work, home)
		}, "unlocked: FAIL"},
		{"claimed", func(t *testing.T, work, _ string) {
			holdClaim(t, work, holderRunKey)
		}, "claim free: FAIL"},
		{"no run key", func(t *testing.T, _, home string) {
			mustGit(t, home, "config", "--worktree", "--unset", "assay.runKey")
		}, "claim free: could-not-check"},
		{"claims unreadable", func(t *testing.T, _, _ string) {
			old := listDispatchClaims
			listDispatchClaims = func(string, string) (map[string]bool, error) {
				return nil, errors.New("forge unreachable")
			}
			t.Cleanup(func() { listDispatchClaims = old })
		}, "claim free: could-not-check"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			work, home, resume := heldResume(t)
			c.plant(t, work, home)

			rc, stderr := runCapErr(t, resume)
			if rc != deskkit.ExitRefused {
				t.Fatalf("rc=%d, want a refusal:\n%s", rc, stderr)
			}
			wantAll(t, stderr, "CHECKED OUT in the worktree", c.want, holderKept)
			if strings.Contains(stderr, holderOffer) {
				t.Fatalf("an unproven holder was offered for removal:\n%s", stderr)
			}
			if _, err := os.Stat(home); err != nil {
				t.Fatalf("refusal touched the holder: %v", err)
			}
		})
	}
}

// A dead run of the SAME item left its home behind the current PR head. The claim of that key
// is the one this resume holds, so it does not count against the holder.
//
// regression: #4827
func TestHeldBranchOwnClaimIsFree(t *testing.T) {
	work, home, resume := heldResume(t)
	runKeyed(t, home, resumeRunKey)
	holdClaim(t, work, resumeRunKey)
	old := mustGit(t, work, "rev-parse", "HEAD")
	tree := mustGit(t, work, "rev-parse", old+"^{tree}")
	next := mustGit(t, work, "-c", "user.email=t@example.com", "-c", "user.name=Test",
		"commit-tree", tree, "-p", old, "-m", "newer head")
	mustGit(t, work, "update-ref", "refs/remotes/origin/feat", next)
	for i, arg := range resume {
		if arg == old {
			resume[i] = next
		}
	}

	rc, stderr := runCapErr(t, resume)
	if rc != deskkit.ExitRefused {
		t.Fatalf("rc=%d, want a refusal:\n%s", rc, stderr)
	}
	wantAll(t, stderr, "not the pinned head", "claim free: pass", holderOffer, "deskwt remove "+home)
}

// A dispatch that is not a resume meets the same holder and gets the same report.
//
// regression: #4827
func TestFreshAddReportsHolder(t *testing.T) {
	_, home, _ := heldResume(t)

	rc, stderr := runCapErr(t, []string{"add", "fresh", "--branch", "feat"})
	if rc != deskkit.ExitRefused {
		t.Fatalf("rc=%d, want the held-branch refusal:\n%s", rc, stderr)
	}
	wantAll(t, stderr, "CHECKED OUT in the worktree", "clean: pass", holderOffer, "deskwt remove "+home)
}

// A holder `remove` would never accept is not offered, whatever its state.
//
// regression: #4827
func TestHolderOutsidePrefixKept(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	held := branchHeld(t, work, "elsewhere")
	mustGit(t, held, "branch", "--set-upstream-to", "refs/remotes/origin/main")

	rc, stderr := runCapErr(t, []string{"add", "fresh", "--branch", "elsewhere"})
	if rc != deskkit.ExitRefused {
		t.Fatalf("rc=%d, want the held-branch refusal:\n%s", rc, stderr)
	}
	wantAll(t, stderr, "CHECKED OUT in the worktree", holderKept, "`deskwt remove` does not accept")
	if strings.Contains(stderr, holderOffer) {
		t.Fatalf("a path outside the prefixes was offered for removal:\n%s", stderr)
	}
}
