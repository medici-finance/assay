package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestAddSharesTheCheckout: a new worktree's files are written by several git workers and are the
// files of the commit; the operator's own number stands, and a hook that would see the setting
// keeps the checkout as it was.
func TestAddSharesTheCheckout(t *testing.T) {
	if runtime.NumCPU() < 2 {
		t.Skip("one processor")
	}
	work := newRepo(t)
	withEnv(t, work)
	for i := range 300 { // git shares nothing below a hundred
		writeFile(t, filepath.Join(work, "d", fmt.Sprintf("f%03d", i)), fmt.Sprintln("file", i))
	}
	mustGit(t, work, "add", "d")
	mustGit(t, work, "commit", "-m", "files")
	mustGit(t, work, "update-ref", "refs/remotes/origin/main", "HEAD")
	hook := filepath.Join(work, ".git", "hooks", "post-checkout")
	for i, c := range []struct {
		what   string
		before func()
		shared bool
	}{
		{"a plain repository", func() {}, true},
		{"checkout.workers=1", func() { mustGit(t, work, "config", "checkout.workers", "1") }, false},
		{"it is unset again", func() { mustGit(t, work, "config", "--unset", "checkout.workers") }, true},
		{"a post-checkout hook", func() { writeFile(t, hook, "#!/bin/sh\n") }, false},
	} {
		c.before()
		trace := filepath.Join(t.TempDir(), "trace")
		t.Setenv("GIT_TRACE2_PERF", trace)
		if rc := run([]string{"add", fmt.Sprint("shared-", i)}); rc != 0 {
			t.Fatalf("%s: add exits %d", c.what, rc)
		}
		_ = os.Unsetenv("GIT_TRACE2_PERF")
		raw, err := os.ReadFile(trace)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(raw), "checkout--worker"); got != c.shared {
			t.Errorf("%s: several workers wrote the checkout: %v, want %v", c.what, got, c.shared)
		}
		target := filepath.Join(tmpBaseDir, fmt.Sprint("tracker-shared-", i))
		if dirty := mustGit(t, target, "status", "--porcelain"); dirty != "" {
			t.Errorf("%s: the new worktree is not the commit:\n%s", c.what, dirty)
		}
		if b, err := os.ReadFile(filepath.Join(target, "d", "f123")); err != nil || string(b) != "file 123\n" {
			t.Errorf("%s: f123 holds %q, %v", c.what, b, err)
		}
	}
}

// TestCheckoutEnvKeepsWhatIsThere: settings the caller gave git in the environment stay in force.
func TestCheckoutEnvKeepsWhatIsThere(t *testing.T) {
	if runtime.NumCPU() < 2 {
		t.Skip("one processor")
	}
	work := newRepo(t)
	withEnv(t, work)
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.pager")
	t.Setenv("GIT_CONFIG_VALUE_0", "mine")
	cmd := execCommand("git", "config", "--get-regexp", "^(core.pager|checkout.workers)$")
	cmd.Dir, cmd.Env = work, checkoutEnv(work)
	out, err := cmd.Output()
	if err != nil || !strings.HasPrefix(string(out), "core.pager mine\ncheckout.workers ") {
		t.Errorf("git sees %q, %v", out, err)
	}
	t.Setenv("GIT_CONFIG_COUNT", "no number")
	if env := checkoutEnv(work); env != nil {
		t.Error("a count that does not read was replaced")
	}
}
