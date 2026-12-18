package main

import (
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
