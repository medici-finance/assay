package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// wiredRoot returns a linked worktree of a fresh repo wired as the verifier, with deskwt's
// cwd inside it. git copies a linked worktree's config.worktree into every worktree added from
// there, so each home a test makes here starts with the verifier's six identity keys.
func wiredRoot(t *testing.T) string {
	t.Helper()
	requireGitListReset(t)
	work := newRepo(t)
	withEnv(t, work)
	sshOperatorCheckout(t, work, sharedSSHOrigin)
	root := filepath.Join(t.TempDir(), "root")
	mustGit(t, work, "worktree", "add", "--detach", root, "HEAD")
	if rc, stderr := runCapErr(t, []string{"wire-role", root, "--role", "verifier"}); rc != deskkit.ExitOK {
		t.Fatalf("fixture wire-role rc = %d:\n%s", rc, stderr)
	}
	getwd = func() (string, error) { return root, nil } // withEnv restores it
	return root
}

// commitIn makes an empty commit in home, with extra leading git arguments, and reports
// whether git accepted it plus the author and committer emails HEAD then carries.
func commitIn(t *testing.T, home string, extra ...string) (ok bool, emails string) {
	t.Helper()
	args := append(extra, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "probe")
	cmd := exec.Command("git", args...)
	cmd.Dir = home
	err := cmd.Run()
	return err == nil, mustGit(t, home, "log", "-1", "--format=%ae %ce")
}

// regression: class #9151
// A worktree provisioned from a wired verify root must commit as the identity deskwt reports
// for it, or not at all: never as the root's verifier through a copied author.* or committer.*.
// Every path that stamps or clears an identity is a row.
func TestWiredRootIdentityNeverLeaks(t *testing.T) {
	const runKey = "assay--issue-9"
	_, workerEmail, err := deskkit.RoleWorktreeCommitIdentity("worker")
	if err != nil {
		t.Fatal(err)
	}
	// adopt makes a finished home, plants the copied keys in it, then adopts it.
	adopt := func(role ...string) func(t *testing.T, root string) string {
		return func(t *testing.T, root string) string {
			head := mustGit(t, root, "rev-parse", "HEAD")
			upstream := "refs/remotes/origin/feat"
			mustGit(t, root, "update-ref", upstream, head)
			add := append([]string{"add", "leak", "--branch", "feat", "--base", head, "--upstream", upstream}, role...)
			home := mustProvision(t, add)
			plantVerifierOverrides(t, home)
			mustGit(t, home, "config", "--worktree", "assay.runKey", runKey)
			return mustProvision(t, append(add, "--adopt-run", runKey))
		}
	}
	add := func(args ...string) func(t *testing.T, root string) string {
		return func(t *testing.T, _ string) string {
			return mustProvision(t, append([]string{"add", "leak"}, args...))
		}
	}
	roleInit := []string{"role-init", "--role", "worker", "--session", "leak", "--no-fetch"}
	cases := []struct {
		name string
		make func(t *testing.T, root string) string
		want string // "" = a commit must fail closed
	}{
		{"add without a role", add(), ""},
		{"add detached without a role", add("--detach"), ""},
		{"add with another role", add("--role", "worker"), workerEmail},
		{"adopt without a role", adopt(), ""},
		{"adopt with another role", adopt("--role", "worker"), workerEmail},
		{"role-init fresh", func(t *testing.T, _ string) string {
			return mustProvision(t, roleInit)
		}, workerEmail},
		{"role-init reuse", func(t *testing.T, _ string) string {
			plantVerifierOverrides(t, mustProvision(t, roleInit))
			return mustProvision(t, roleInit)
		}, workerEmail},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := wiredRoot(t)
			home := c.make(t, root)
			ok, emails := commitIn(t, home)
			if c.want == "" {
				if ok {
					t.Fatalf("a commit in an identity-cleared home landed as %q; it must fail closed", emails)
				}
				// The documented way out still works: a per-commit user.* is the whole identity.
				if ok, emails = commitIn(t, home, "-c", "user.name=W", "-c", "user.email="+workerEmail); !ok || emails != workerEmail+" "+workerEmail {
					t.Fatalf("a commit with its own user.* landed=%v as %q, want %s for both", ok, emails, workerEmail)
				}
			} else if !ok || emails != c.want+" "+c.want {
				t.Fatalf("commit landed=%v with author and committer %q, want %s for both", ok, emails, c.want)
			}
			// Removed, not blanked: an author.* or committer.* key left there holds a review home's retirement.
			for _, key := range []string{"author.name", "author.email", "committer.name", "committer.email"} {
				if vals, err := worktreeValues(home, key); err != nil || len(vals) != 0 {
					t.Fatalf("worktree-scoped %s = %q (%v), want the key absent", key, vals, err)
				}
			}
			// The root keeps the overrides it was wired with.
			if got := mustGit(t, root, "config", "--worktree", "--get", "author.email"); got != verifierBotEmail {
				t.Fatalf("the wired root's own author.email became %q", got)
			}
		})
	}
}

// mustProvision runs a deskwt verb that provisions a home and returns the path it printed.
func mustProvision(t *testing.T, args []string) string {
	t.Helper()
	rc, stdout, stderr := runCapBoth(t, args)
	if rc != deskkit.ExitOK {
		t.Fatalf("deskwt %v rc = %d:\n%s", args, rc, stderr)
	}
	lines := strings.Fields(stdout)
	if len(lines) == 0 {
		t.Fatalf("deskwt %v printed no home", args)
	}
	return lines[len(lines)-1]
}

// plantVerifierOverrides gives home the author.* and committer.* a copied config.worktree
// carries, as a home made by an earlier deskwt would have them.
func plantVerifierOverrides(t *testing.T, home string) {
	t.Helper()
	if err := setIdentityOverrides(home, "assay-verifier-app[bot]", verifierBotEmail); err != nil {
		t.Fatal(err)
	}
}
