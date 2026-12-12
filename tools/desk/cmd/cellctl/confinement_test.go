//go:build darwin || linux

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/confinement/testfixture"
)

// Exercise Git's real linked-worktree metadata and the cache directories the
// configured role inherits. No remote, tmux server or provider is involved.
// regression: #8682
func TestScrubbedRoleWorktree(t *testing.T) {
	c := scrubbedFixture(t)
	c.Repo = t.TempDir()
	c.Env.Put("CELL_GO_CACHE", "on")
	c.Env.Put("CELL_GO_CACHE_MIN_FREE", "0")
	c.Env.Put("DESK_TOOLS_BIN", t.TempDir())
	if err := os.MkdirAll(c.Home, 0700); err != nil {
		t.Fatal(err)
	}
	if err := c.cacheAdmission(); err != nil {
		t.Fatal(err)
	}
	c.genShims()
	gitIn(t, c.Repo, "init", "--quiet")
	gitIn(t, c.Repo, "commit", "--allow-empty", "-m", "fixture")
	backing := filepath.Join(c.Repo, "unrelated")
	if err := os.WriteFile(backing, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	wt := filepath.Join(t.TempDir(), "tree")
	gitIn(t, c.Repo, "worktree", "add", "--detach", wt)
	link := filepath.Join(c.Dir, "role")
	if err := os.Symlink(wt, link); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(c.Dir, "other")
	if err := os.Symlink(c.Repo, bad); err != nil {
		t.Fatal(err)
	}
	if _, err := c.scrubbedRoleScope(bad); err == nil {
		t.Fatal("admitted backing checkout")
	}
	for _, path := range []string{wt, link} {
		scope, err := c.scrubbedRoleScope(path)
		if err != nil || scope.Worktree != wt {
			t.Fatalf("role scope %q: %v (%s)", path, err, scope.Worktree)
		}
		err = c.checkIsolation(scope, "claude")
		if testfixture.MissingBubblewrap(t) {
			if err == nil || !strings.Contains(err.Error(), "/usr/bin/bwrap") {
				t.Fatalf("isolation preflight: %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS == "darwin" {
			if err := c.checkIsolation(scope, "codex"); err != nil {
				if !strings.Contains(err.Error(), "nested macOS sandbox support") {
					t.Fatalf("unexpected Codex refusal: %v", err)
				}
				t.Log(err)
			}
		}
		const check = `set -eu
git status --porcelain
for dir in "$GOCACHE" "$GOMODCACHE" "$GOPATH" "$GOTMPDIR"; do
  echo ok > "$dir/fixture"
done
test ! -r "$1"
test ! -w "$2"
echo ready`
		argv, err := scope.Command([]string{"/bin/sh", "-c", check, "probe", backing, filepath.Join(c.Repo, ".git", "config")})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = scope.Worktree
		cmd.Env = c.scrubbedComposeEnv("the-desk", "claude", "s").Pairs
		if out, err := cmd.CombinedOutput(); err != nil || !strings.HasSuffix(string(out), "ready\n") {
			t.Fatalf("role probe %q: %v %s", path, err, out)
		}
	}
}
