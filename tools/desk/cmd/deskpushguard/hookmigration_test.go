package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func hookFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0755); err != nil {
		t.Fatal(err)
	}
}
func hookContent(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func guardFor(target string) string {
	if target == "windows" {
		return testWinGuard
	}
	return testGuard
}
func shimFor(target string) string { return unixShim(strings.ReplaceAll(guardFor(target), `\`, "/")) }

// regression: #2801
func TestHookInstallLegacyMigration(t *testing.T) {
	legacy := hookContent(t, "testdata/legacy-pre-push")
	for _, target := range []string{"linux", "windows"} {
		for _, force := range []bool{false, true} {
			for _, crlf := range []bool{false, true} {
				name := target
				if force {
					name += "/force"
				}
				if crlf {
					name += "/crlf"
				}
				t.Run(name, func(t *testing.T) {
					dir := t.TempDir()
					old := legacy
					if crlf {
						old = strings.ReplaceAll(old, "\n", "\r\n")
					}
					path := filepath.Join(dir, "pre-push")
					hookFile(t, path, old)
					installed, err := writeHooks(dir, target, guardFor(target), force)
					if err != nil {
						t.Fatal(err)
					}
					if target != "windows" && !force {
						// The absolute guard anchor survives a routine Unix install.
						if len(installed) != 0 || hookContent(t, path) != old {
							t.Fatalf("anchored hook not kept: installed=%v content=%q", installed, hookContent(t, path))
						}
						return
					}
					want := 1
					if target == "windows" {
						want = 2
					}
					if len(installed) != want || hookContent(t, path) != shimFor(target) {
						t.Fatalf("legacy hook not migrated: installed=%v content=%q", installed, hookContent(t, path))
					}
					if target == "windows" && hookContent(t, filepath.Join(dir, "pre-push.cmd")) != windowsCmdShim(testWinGuard) {
						t.Fatal("missing current Windows pair")
					}
					again, err := writeHooks(dir, target, guardFor(target), force)
					if err != nil || len(again) != 0 {
						t.Fatalf("current pair not idempotent: %v %v", again, err)
					}
				})
			}
		}
	}
}

// regression: #2801
func TestHookInstallForeignAndPartialPair(t *testing.T) {
	legacy := hookContent(t, "testdata/legacy-pre-push")
	for _, foreign := range []string{"#!/bin/sh\necho custom\n", "#!/bin/sh\n# deskpushguard customization\nexit 0\n", legacy + "echo custom\n"} {
		dir := t.TempDir()
		path := filepath.Join(dir, "pre-push")
		hookFile(t, path, foreign)
		if _, err := writeHooks(dir, "linux", testGuard, false); err == nil {
			t.Errorf("accepted foreign hook %q", foreign)
		}
		if hookContent(t, path) != foreign {
			t.Fatal("refusal modified foreign hook")
		}
		if _, err := writeHooks(dir, "linux", testGuard, true); err != nil {
			t.Fatal(err)
		}
		if hookContent(t, path) != unixShim(testGuard) {
			t.Fatal("explicit force did not replace foreign hook")
		}
	}
	for _, first := range []string{"", legacy, pathShims[0], shimFor("windows")} {
		dir := t.TempDir()
		path := filepath.Join(dir, "pre-push")
		if first != "" {
			hookFile(t, path, first)
		}
		partner := filepath.Join(dir, "pre-push.cmd")
		foreign := "@echo off\nrem deskpushguard custom\nexit /b 0\n"
		hookFile(t, partner, foreign)
		if _, err := writeHooks(dir, "windows", testWinGuard, false); err == nil {
			t.Error("accepted foreign Windows partner")
		}
		if first == "" {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("refused pair created first hook")
			}
		} else if hookContent(t, path) != first {
			t.Fatal("refused pair changed first hook")
		}
		if hookContent(t, partner) != foreign {
			t.Fatal("refused pair changed foreign partner")
		}
		if _, err := writeHooks(dir, "windows", testWinGuard, true); err != nil {
			t.Fatal(err)
		}
		if hookContent(t, path) != shimFor("windows") || hookContent(t, partner) != windowsCmdShim(testWinGuard) {
			t.Fatal("force did not complete pair")
		}
	}
	// A current Unix half plus a missing Windows half must complete the pair.
	dir := t.TempDir()
	hookFile(t, filepath.Join(dir, "pre-push"), shimFor("windows"))
	installed, err := writeHooks(dir, "windows", testWinGuard, false)
	if err != nil || len(installed) != 1 || hookContent(t, filepath.Join(dir, "pre-push.cmd")) != windowsCmdShim(testWinGuard) {
		t.Fatalf("partial owned pair: %v %v", installed, err)
	}
}

// A hook that looked the guard up on PATH is replaced without --force, in both halves.
func TestHookInstallReplacesPathHooks(t *testing.T) {
	dir := t.TempDir()
	hookFile(t, filepath.Join(dir, "pre-push"), pathShims[0])
	hookFile(t, filepath.Join(dir, "pre-push.cmd"), strings.ReplaceAll(pathShims[1], "\n", "\r\n"))
	installed, err := writeHooks(dir, "windows", testWinGuard, false)
	if err != nil || len(installed) != 2 || hookContent(t, filepath.Join(dir, "pre-push")) != shimFor("windows") {
		t.Fatalf("installed=%v err=%v", installed, err)
	}
}

// hookRepoFixture is a repository with one commit, one linked worktree and an install folder
// outside it whose guard answers with its own marker.
func hookRepoFixture(t *testing.T) (repo, linked, install string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX hook execution; the Windows pair's bytes are covered separately")
	}
	base := canonical(t.TempDir())
	repo, linked, install = filepath.Join(base, "repo"), filepath.Join(base, "linked"), filepath.Join(base, "bin")
	if err := os.MkdirAll(install, 0o755); err != nil {
		t.Fatal(err)
	}
	hookFile(t, filepath.Join(install, "deskpushguard"), "#!/bin/sh\ncat >/dev/null\necho the installed guard ran >&2\nexit 23\n")
	hookGit(t, base, "init", "-q", "-b", "main", repo)
	hookGit(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	hookGit(t, repo, "worktree", "add", "-q", "-b", "topic", linked)
	hookGit(t, base, "init", "-q", "--bare", filepath.Join(base, "remote.git"))
	hookGit(t, repo, "remote", "add", "origin", filepath.Join(base, "remote.git"))
	return repo, linked, install
}

// hookCopy puts the hook that belongs to the fixture's install folder into the linked worktree.
func hookCopy(t *testing.T, repo, linked string, mode os.FileMode) {
	t.Helper()
	dir := filepath.Join(linked, ".githooks")
	if _, err := writeHooks(dir, "linux", filepath.Join(filepath.Dir(repo), "bin", "deskpushguard"), false); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "pre-push"), mode); err != nil {
		t.Fatal(err)
	}
}

func hookGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := hookGitRun(dir, nil, args...)
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return out
}

func hookGitRun(dir string, env []string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// A push meets the installed guard from the main and from a linked worktree, whatever is called
// deskpushguard on PATH, or hook-install says which worktree is left open.
func TestHookInstallCoversLinkedWorktrees(t *testing.T) {
	for name, tc := range map[string]struct {
		setup func(t *testing.T, repo, linked string)
		code  int
	}{
		"git reads the shared hooks folder": {func(*testing.T, string, string) {}, 0},
		"one absolute folder for all worktrees": {func(t *testing.T, repo, _ string) {
			hookGit(t, repo, "config", "core.hooksPath", filepath.Join(repo, ".githooks"))
		}, 0},
		"a folder in each worktree, and the hook is not committed": {func(t *testing.T, repo, _ string) {
			hookGit(t, repo, "config", "core.hooksPath", ".githooks")
		}, 5},
		"a folder in each worktree, both with the hook": {func(t *testing.T, repo, linked string) {
			hookGit(t, repo, "config", "core.hooksPath", ".githooks")
			hookCopy(t, repo, linked, 0o755)
		}, 0},
		"a folder in each worktree, one hook that git skips": {func(t *testing.T, repo, linked string) {
			hookGit(t, repo, "config", "core.hooksPath", ".githooks")
			hookCopy(t, repo, linked, 0o644)
		}, 5},
		"a folder in each worktree, one with another hook": {func(t *testing.T, repo, linked string) {
			hookGit(t, repo, "config", "core.hooksPath", ".githooks")
			if err := os.MkdirAll(filepath.Join(linked, ".githooks"), 0o755); err != nil {
				t.Fatal(err)
			}
			hookFile(t, filepath.Join(linked, ".githooks", "pre-push"), "#!/bin/sh\nexit 0\n")
		}, 5},
	} {
		t.Run(name, func(t *testing.T) {
			repo, linked, install := hookRepoFixture(t)
			tc.setup(t, repo, linked)
			planted := t.TempDir()
			hookFile(t, filepath.Join(planted, "deskpushguard"), "#!/bin/sh\necho planted >&2\nexit 0\n")
			env := []string{"PATH=" + planted + string(os.PathListSeparator) + os.Getenv("PATH")}

			var stderr strings.Builder
			code := installHooks(filepath.Join(repo, ".githooks"), install, runtime.GOOS, false, &stderr)
			if code != tc.code {
				t.Fatalf("exit %d, want %d: %s", code, tc.code, stderr.String())
			}
			for _, dir := range []string{repo, linked} {
				branch := map[string]string{repo: "main", linked: "topic"}[dir]
				out, err := hookGitRun(dir, env, "push", "origin", branch)
				guarded := err != nil && strings.Contains(out, "the installed guard ran") && !strings.Contains(out, "planted")
				if !guarded && !strings.Contains(stderr.String(), dir) {
					t.Errorf("a push from %s met no guard and hook-install did not say so: %v %s\n%s", dir, err, out, stderr.String())
				}
				if tc.code == 0 && !guarded {
					t.Errorf("a push from %s met no guard: %v %s", dir, err, out)
				}
			}
			if tc.code != 0 {
				return
			}
			if err := os.Remove(filepath.Join(install, "deskpushguard")); err != nil {
				t.Fatal(err)
			}
			if out, err := hookGitRun(linked, env, "push", "origin", "topic"); err == nil || !strings.Contains(out, filepath.Join(install, "deskpushguard")) {
				t.Errorf("the guard is gone: the push must be refused and the file named: %v %s", err, out)
			}
		})
	}
}

// What hook-install refuses before it writes anything.
func TestHookInstallRefuses(t *testing.T) {
	repo, _, install := hookRepoFixture(t)
	inRepo := filepath.Join(repo, "dist")
	if err := os.MkdirAll(inRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	hookFile(t, filepath.Join(inRepo, "deskpushguard"), "#!/bin/sh\nexit 0\n")
	empty := t.TempDir()
	for name, tc := range map[string]struct{ dir, own, want string }{
		"no guard in the own folder":     {filepath.Join(repo, ".githooks"), empty, filepath.Join(empty, "deskpushguard")},
		"a build inside the repository":  {filepath.Join(repo, ".githooks"), inRepo, testGuard},
		"a folder outside of repository": {filepath.Join(empty, "hooks"), install, "not in a git repository"},
	} {
		if name == "a build inside the repository" {
			if _, err := os.Stat(testGuard); err == nil {
				continue // the desk tools are installed on this machine
			}
		}
		var stderr strings.Builder
		if code := installHooks(tc.dir, tc.own, runtime.GOOS, false, &stderr); code != 5 || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("%s: exit %d: %s", name, code, stderr.String())
		}
		if _, err := os.Stat(filepath.Join(tc.dir, "pre-push")); err == nil {
			t.Errorf("%s: a hook was written", name)
		}
	}
}

// regression: #2801
func TestHookInstallAnchorNotice(t *testing.T) {
	repo, _, install := hookRepoFixture(t)
	dir := filepath.Join(repo, ".githooks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(dir, "pre-push")
	old := hookContent(t, "testdata/legacy-pre-push")
	hookFile(t, hook, old)
	var stderr strings.Builder
	if code := installHooks(dir, install, runtime.GOOS, false, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if hookContent(t, hook) != old || !strings.Contains(stderr.String(), "pass --force") {
		t.Fatalf("anchored hook not kept with notice: %s", stderr.String())
	}
}

// regression: #2801
func TestHookInstallGuardInvocation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX hook execution; Windows pair bytes covered separately")
	}
	dir := t.TempDir()
	hook, guard := filepath.Join(dir, "pre-push"), filepath.Join(dir, "it's a guard")
	if _, err := writeHooks(dir, "linux", guard, false); err != nil {
		t.Fatal(err)
	}
	hookFile(t, guard, "#!/bin/sh\nprintf 'args=<%s><%s>\\n' \"$1\" \"$2\"\nwhile IFS= read -r line; do printf 'stdin=<%s>\\n' \"$line\"; done\nexit 23\n")
	cmd := exec.Command("/bin/sh", hook, "origin", "https://example.invalid/repo with space")
	cmd.Stdin = strings.NewReader("refs/heads/topic abc refs/heads/topic def\n")
	out, err := cmd.CombinedOutput()
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 23 {
		t.Fatalf("guard status not propagated: %v %s", err, out)
	}
	if string(out) != "args=<origin><https://example.invalid/repo with space>\nstdin=<refs/heads/topic abc refs/heads/topic def>\n" {
		t.Fatalf("guard argv/stdin changed: %q", out)
	}
}
