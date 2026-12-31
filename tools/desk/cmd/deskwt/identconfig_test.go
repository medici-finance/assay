package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAddWritesTheIdentityInOneStep: a new worktree's identity costs one git process, the read
// of the shared setting, once that setting is on.
func TestAddWritesTheIdentityInOneStep(t *testing.T) {
	work := newRepo(t)
	calls := withEnv(t, work)
	if rc := run([]string{"add", "first"}); rc != 0 {
		t.Fatalf("add rc = %d", rc)
	}
	resetCalls(calls)
	if rc := run([]string{"add", "second"}); rc != 0 {
		t.Fatalf("add rc = %d", rc)
	}
	var writes [][]string
	for _, c := range gitCalls(*calls) {
		if c[1] == "config" && c[2] != "--list" && c[len(c)-1] != "checkout.workers" {
			writes = append(writes, c)
		}
	}
	if len(writes) != 1 || writes[0][3] != "-z" {
		t.Errorf("the identity took these git config processes, want the one read of the shared settings: %v", writes)
	}
	home := filepath.Join(tmpBaseDir, "tracker-second")
	for _, key := range []string{"user.name", "user.email"} {
		if got, err := runGit(home, "config", "--worktree", "--get", key); err != nil || got != "" {
			t.Errorf("%s = %q (%v), want set and empty", key, got, err)
		}
	}
}

// TestGlobalWorktreeConfigTurnsNothingOn: git ignores extensions.worktreeConfig outside the
// repository's config, so an operator who has it there must still get it set here. Without it the
// identity would be written to a file git does not read, and the shared one would be used.
func TestGlobalWorktreeConfigTurnsNothingOn(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	mustGit(t, work, "config", "--global", "extensions.worktreeConfig", "true")
	if rc := run([]string{"add", "noinherit"}); rc != 0 {
		t.Fatalf("add rc = %d", rc)
	}
	home := filepath.Join(tmpBaseDir, "tracker-noinherit")
	if got := mustGit(t, home, "config", "--get", "user.name"); got != "" {
		t.Errorf("the new worktree would commit as %q", got)
	}
}

// TestWorktreeConfigIsReadAsGitReadsIt: every spelling of the setting gives git's own answer.
func TestWorktreeConfigIsReadAsGitReadsIt(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	config := filepath.Join(work, ".git", "config")
	plain, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"", "worktreeConfig", "worktreeConfig =", "worktreeConfig = true", "worktreeConfig = Yes", "WORKTREECONFIG = on",
		"worktreeConfig = 1", "worktreeConfig = 1k", "worktreeConfig = 0", "worktreeConfig = false", "worktreeConfig = no", "worktreeConfig = off",
		"worktreeConfig = false\n\tworktreeConfig = true", "worktreeConfig = true\n\tworktreeConfig = false"} {
		writeFile(t, config, string(plain)+"[extensions]\n\t"+line+"\n")
		cmd := execCommand("git", "config", "--local", "--bool", "--get", "extensions.worktreeConfig")
		cmd.Dir = work
		out, _ := cmd.Output()
		if got, want := worktreeConfigEnabled(work), strings.TrimSpace(string(out)) == "true"; got != want {
			t.Errorf("%q: read as %v, git says %v", line, got, want)
		}
	}
}

// TestIdentityIsReadBackByGit: git reads the file exactly as it was meant, beside its own way of
// writing the same values, and a config that exists is edited, never replaced.
func TestIdentityIsReadBackByGit(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	mustGit(t, work, "config", "extensions.worktreeConfig", "true")
	for i, v := range []string{"assay-worker-app[bot]", `quo"te \\ back\slash`, "semi; hash # tail ", "  lead", "", "tab\there"} {
		home := filepath.Join(t.TempDir(), "home")
		mustGit(t, work, "worktree", "add", "-q", "--detach", home)
		if err := setCommitIdentity(home, v, "e@x"); err != nil {
			t.Fatal(err)
		}
		for key, want := range map[string]string{"user.name": v, "user.email": "e@x"} {
			raw, _, err := runGitStreams(home, "config", "--worktree", "-z", "--get-all", key)
			if err != nil || raw != trimmed(want)+"\x00" && raw != want+"\x00" {
				t.Errorf("case %d: %s reads back as %q (%v), want %q", i, key, raw, err, want)
			}
		}
	}

	home := filepath.Join(t.TempDir(), "home")
	mustGit(t, work, "worktree", "add", "-q", "--detach", home)
	mustGit(t, home, "config", "--worktree", "Author.Name", "Somebody")
	mustGit(t, home, "config", "--worktree", "assay.runKey", "k1")
	if err := setCommitIdentity(home, "n", "e"); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, home, "config", "--worktree", "assay.runKey"); got != "k1" {
		t.Errorf("the worktree's own key was lost: %q", got)
	}
	if got, err := runGit(home, "config", "--worktree", "--get", "author.name"); err == nil {
		t.Errorf("author.name survived as %q", got)
	}
	if got := mustGit(t, home, "config", "--worktree", "user.name"); got != "n" {
		t.Errorf("user.name = %q", got)
	}

	// A lock somebody holds is theirs: nothing is written past it.
	home = filepath.Join(t.TempDir(), "home")
	mustGit(t, work, "worktree", "add", "-q", "--detach", home)
	if err := os.WriteFile(worktreeConfigFile(home)+".lock", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := setCommitIdentity(home, "n", "e"); err == nil {
		t.Error("the identity was reported set while another process held the config's lock")
	}
}

// TestIdentityFileIsGitsOwn: the file has the bytes and the permissions git gives it, whoever
// writes it, also in a repository that several users share.
func TestIdentityFileIsGitsOwn(t *testing.T) {
	for _, shared := range []string{"", "group", "0660", "umask"} {
		work := newRepo(t)
		withEnv(t, work)
		mustGit(t, work, "config", "extensions.worktreeConfig", "true")
		if shared != "" {
			mustGit(t, work, "config", "core.sharedRepository", shared)
		}
		for i, v := range []string{"assay-worker-app[bot]", "", `quo"te \ back`, "semi; colon", "hash #", "ends ", " starts", "é = x"} {
			var texts, modes []string
			for _, ours := range []bool{true, false} {
				home := filepath.Join(t.TempDir(), "home")
				mustGit(t, work, "worktree", "add", "-q", "--detach", home)
				if ours {
					if err := setCommitIdentity(home, v, "e@x"); err != nil {
						t.Fatal(err)
					}
				} else {
					mustGit(t, home, "config", "--worktree", "user.name", v)
					mustGit(t, home, "config", "--worktree", "user.email", "e@x")
				}
				raw, err := os.ReadFile(worktreeConfigFile(home))
				if err != nil {
					t.Fatal(err)
				}
				info, err := os.Stat(worktreeConfigFile(home))
				if err != nil {
					t.Fatal(err)
				}
				texts, modes = append(texts, string(raw)), append(modes, info.Mode().String())
			}
			if texts[0] != texts[1] || modes[0] != modes[1] {
				t.Errorf("shared %q, case %d: wrote %q %s, git writes %q %s", shared, i, texts[0], modes[0], texts[1], modes[1])
			}
		}
	}
}

// trimmed is what deskkit.Run leaves of a value's own leading space.
func trimmed(s string) string {
	for len(s) > 0 && s[0] == ' ' {
		s = s[1:]
	}
	return s
}
