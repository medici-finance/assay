//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An apostrophe ends a hand-written '...' early.
//
// regression: #9665
func TestFetchRefusalPathQuoted(t *testing.T) {
	for _, c := range [][2]string{{"/w/a b", `'/w/a b'`}, {"/w/o'k;x", `'/w/o'\''k;x'`}} {
		got := fetchFailedMsg(c[0], "demo", "the-desk")
		if want := "git -C " + c[1] + ` config --show-origin --get-regexp '^credential\.' `; !strings.Contains(got, want) {
			t.Errorf("refusal lacks %q in:\n%s", want, got)
		}
	}
}

// regression: #9665
func TestBootMergeCmdQuoted(t *testing.T) {
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "fixture", "GIT_AUTHOR_EMAIL": "fixture@localhost",
		"GIT_COMMITTER_NAME": "fixture", "GIT_COMMITTER_EMAIL": "fixture@localhost",
	} {
		t.Setenv(k, v)
	}
	// Each case leaves a role worktree that boot cannot merge, for a different reason.
	cases := []struct {
		name, file, want, tail string
		arrange                func(t *testing.T, wt string)
	}{
		{"refused", "f", "or by hand: git -C %s merge %s", " (merge, never rebase)",
			func(t *testing.T, wt string) { must(t, os.WriteFile(filepath.Join(wt, "f"), []byte("dirty\n"), 0o644)) }},
		{"conflict", "f", "Resolve by hand: git -C %s merge %s", " (merge, never rebase",
			func(t *testing.T, wt string) { commitFile(t, wt, "f", "ours\n") }},
		{"commit", "STATUS.md", "Inspect: git -C %s status", "",
			func(t *testing.T, wt string) {
				commitFile(t, wt, "STATUS.md", "ours\n")
				must(t, os.WriteFile(filepath.Join(wt, ".git", "hooks", "pre-commit"), []byte("#!/bin/sh\nexit 1\n"), 0o755))
			}},
	}
	for _, dir := range []string{"a b", "a;b"} {
		for _, tc := range cases {
			t.Run(dir+"/"+tc.name, func(t *testing.T) {
				wt := filepath.Join(t.TempDir(), dir)
				must(t, os.MkdirAll(wt, 0o755))
				gitIn(t, wt, "init", "-q", "-b", "main")
				commitFile(t, wt, tc.file, "base\n")
				gitIn(t, wt, "checkout", "-q", "-b", "other")
				commitFile(t, wt, tc.file, "theirs\n")
				sha := gitIn(t, wt, "rev-parse", "HEAD")
				gitIn(t, wt, "checkout", "-q", "main")
				tc.arrange(t, wt)

				c := &Cell{Env: emptyEnv()}
				stderr := captureStderrOf(t, func() {
					defer func() {
						if recover() == nil {
							t.Error("the boot merge did not stop")
						}
					}()
					c.mergeRoleWorktree(wt, sha)
				})
				want := strings.Replace(tc.want, "%s", "'"+wt+"'", 1)
				want = strings.Replace(want, "%s", sha, 1) + tc.tail
				if !strings.Contains(stderr, want) {
					t.Errorf("stop message lacks %q in:\n%s", want, stderr)
				}
			})
		}
	}
}

func commitFile(t *testing.T, repo, name, body string) {
	t.Helper()
	must(t, os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644))
	gitIn(t, repo, "add", "--", name)
	gitIn(t, repo, "commit", "-q", "-m", name)
}

// CELL_ROOTS splits on spaces and commas, so a root path cannot hold a space; it can hold `;`,
// and so can the upstream branch name.
//
// regression: #9665
func TestBehindRootCmdQuoted(t *testing.T) {
	repo, _ := houseForgeWorld(t)
	root := filepath.Join(t.TempDir(), "r;x")
	must(t, os.MkdirAll(filepath.Join(root, "docs", "streams"), 0o755))
	gitIn(t, root, "init", "-q", "-b", "main")
	commitFile(t, root, "docs/streams/README.md", "one\n")
	commitFile(t, root, "docs/streams/README.md", "two\n")
	gitIn(t, root, "branch", "up;x")
	gitIn(t, root, "reset", "-q", "--hard", "HEAD~1")
	gitIn(t, root, "branch", "-q", "--set-upstream-to=up;x")
	if code := inproc("new", "h", "--kind", "house", "--repo", repo, "--roots", "o/r="+root); code != 0 {
		t.Fatalf("new exited %d", code)
	}
	cfg := t.TempDir() // without one, check stops early on a host with no Claude config dir
	out := captureStdout(t, func() { _ = inproc("check", "h", cfg) })
	if want := "(fix: git -C '" + root + "' merge --ff-only 'up;x', or CELL_FF_ROOTS=1 in cell.env)"; !strings.Contains(out, want) {
		t.Errorf("drift row lacks %q in:\n%s", want, out)
	}
}
