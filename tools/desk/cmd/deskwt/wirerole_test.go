package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// regression: F-verify-root-wire
// A linked worktree cut by a bare `git worktree add` (the way a per-session verify root is
// cut) has no worktree-scoped config, so git resolves the operator's global helper and
// identity inside it. wire-role gives it the verifier App identity, the App-only origin and
// the host-scoped helper, and is idempotent.
func TestWireRoleStampsBareWorktree(t *testing.T) {
	requireGitListReset(t)
	work := newRepo(t)
	withEnv(t, work)
	sshOperatorCheckout(t, work, sharedSSHOrigin)
	t.Setenv("DESK_LOOP", "verify-desk")

	bare := filepath.Join(t.TempDir(), "root")
	mustGit(t, work, "worktree", "add", "--detach", bare, "HEAD")
	// Before: no config.worktree, so the shared identity is what git resolves.
	sharedEmail := mustGit(t, work, "config", "--get", "user.email")
	if got := mustGit(t, bare, "config", "--get", "user.email"); got != sharedEmail {
		t.Fatalf("fixture drift: a bare worktree should inherit the shared identity, got %q", got)
	}

	for i := 0; i < 2; i++ { // the second pass is the refresh-time repair: idempotent
		rc, stderr := runCapErr(t, []string{"wire-role", bare, "--role", "verifier"})
		if rc != deskkit.ExitOK {
			t.Fatalf("pass %d: wire-role rc = %d, want 0; stderr:\n%s", i, rc, stderr)
		}
		if got := mustGit(t, bare, "config", "--get", "user.email"); got != verifierBotEmail {
			t.Fatalf("pass %d: effective user.email = %q, want %q", i, got, verifierBotEmail)
		}
		if got := gitLines(t, bare, "remote", "get-url", "--push", "--all", "origin"); len(got) != 1 || got[0] != wantAppURL {
			t.Fatalf("pass %d: push urls = %v, want exactly [%s]", i, got, wantAppURL)
		}
		if got := gitLines(t, bare, "config", "--worktree", "--get-all", "credential.https://github.com.helper"); len(got) != 1 || !strings.HasPrefix(got[0], "!f(){") {
			t.Fatalf("pass %d: host-scoped helper = %q, want exactly the App helper", i, got)
		}
		if got := mustGit(t, bare, "config", "--worktree", "--get-all", "credential.helper"); got != "" {
			t.Fatalf("pass %d: worktree credential.helper = %q, want the empty reset entry", i, got)
		}
	}
	// The shared checkout is untouched.
	if got := mustGit(t, work, "config", "--get", "user.email"); got != sharedEmail {
		t.Fatalf("shared checkout identity changed to %q", got)
	}
}

// regression: F-verify-root-wire
// wire-role never writes the primary checkout's config and never accepts an unknown role.
func TestWireRoleRefusals(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)

	before := mustGit(t, work, "config", "--get", "user.email")
	if rc, _ := runCapErr(t, []string{"wire-role", work, "--role", "verifier"}); rc != deskkit.ExitRefused {
		t.Fatalf("primary checkout: rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
	}
	if got := mustGit(t, work, "config", "--get", "user.email"); got != before {
		t.Fatalf("a refused wire-role changed the shared identity to %q", got)
	}
	bare := filepath.Join(t.TempDir(), "root")
	mustGit(t, work, "worktree", "add", "--detach", bare, "HEAD")
	if rc, _ := runCapErr(t, []string{"wire-role", bare, "--role", "nonesuch"}); rc != deskkit.ExitRefused {
		t.Fatalf("unknown role: rc = %d, want %d (refused)", rc, deskkit.ExitRefused)
	}
	if got := mustGit(t, bare, "config", "--get", "user.email"); got != before {
		t.Fatalf("a refused wire-role stamped %q", got)
	}
}

// regression: F-verify-root-wire
// user.name and user.email are not what git signs a commit with when the operator's config
// (or environment) sets author.* or committer.*: those win. wire-role refuses such a root
// rather than hand back a worktree whose commits still carry the operator's identity.
func TestWireRoleRefusesOperatorIdentityOverride(t *testing.T) {
	requireGitListReset(t)
	cases := []struct {
		name  string
		setup func(t *testing.T)
	}{
		{"environment GIT_AUTHOR_*", func(t *testing.T) {
			t.Setenv("GIT_AUTHOR_NAME", "Operator")
			t.Setenv("GIT_AUTHOR_EMAIL", "operator@example.com")
		}},
		{"environment GIT_COMMITTER_*", func(t *testing.T) {
			t.Setenv("GIT_COMMITTER_NAME", "Operator")
			t.Setenv("GIT_COMMITTER_EMAIL", "operator@example.com")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			work := newRepo(t)
			withEnv(t, work)
			sshOperatorCheckout(t, work, sharedSSHOrigin)
			t.Setenv("DESK_LOOP", "verify-desk")
			bare := filepath.Join(t.TempDir(), "root")
			mustGit(t, work, "worktree", "add", "--detach", bare, "HEAD")
			tc.setup(t)
			rc, stderr := runCapErr(t, []string{"wire-role", bare, "--role", "verifier"})
			if rc != deskkit.ExitRefused || !strings.Contains(stderr, "operator") && !strings.Contains(stderr, "ident") {
				t.Fatalf("rc = %d, want %d (refused) naming the identity; stderr:\n%s", rc, deskkit.ExitRefused, stderr)
			}
		})
	}
}

// writeGlobalConfig points git's global scope at a fixture file holding body.
func writeGlobalConfig(t *testing.T, body string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", p)
}

// TestWireRoleHoldsUnderOperatorHome is the cross-HOME case: wire-role runs under one HOME
// (the cell home) while the window's git runs under another whose global config carries
// author.* and committer.*. The identity must hold under the second HOME too.
func TestWireRoleHoldsUnderOperatorHome(t *testing.T) {
	requireGitListReset(t)
	work := newRepo(t)
	withEnv(t, work)
	sshOperatorCheckout(t, work, sharedSSHOrigin)
	t.Setenv("DESK_LOOP", "verify-desk")
	bare := filepath.Join(t.TempDir(), "root")
	mustGit(t, work, "worktree", "add", "--detach", bare, "HEAD")

	cellHome := os.Getenv("HOME") // withEnv's fixture home: it also holds the roster
	opHome := t.TempDir()
	body := "[author]\n\tname = Operator\n\temail = operator@example.com\n[committer]\n\tname = Operator\n\temail = operator@example.com\n"
	if err := os.WriteFile(filepath.Join(opHome, ".gitconfig"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(cellHome, ".gitconfig"))
	if rc, stderr := runCapErr(t, []string{"wire-role", bare, "--role", "verifier"}); rc != 0 {
		t.Fatalf("wire-role rc = %d; stderr:\n%s", rc, stderr)
	}
	t.Setenv("HOME", opHome)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(opHome, ".gitconfig"))
	for _, who := range []string{"GIT_AUTHOR_IDENT", "GIT_COMMITTER_IDENT"} {
		got := mustGit(t, bare, "var", who)
		if strings.Contains(got, "operator@example.com") || strings.Contains(got, "Operator") {
			t.Fatalf("%s under the operator HOME = %q: the operator's global identity authors commits in the wired root", who, got)
		}
	}
}
