package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/confinement"
)

// The host creates the worktree before invoking the harness. Never grant
// access to its parent, the operator's home or the backing checkout.
func (c *Cell) scrubbedScope(wt string) confinement.Scope {
	s := confinement.Scope{Worktree: wt, CellHome: c.Home}
	if tmp := filepath.Join(c.Dir, "tmp"); isDir(tmp) {
		s.CellTemp = tmp
	}
	for _, path := range []string{filepath.Join(c.Dir, "shim"), "/opt/desk-tools/bin"} {
		if st, err := os.Stat(path); err == nil && st.IsDir() {
			s.ReadOnly = append(s.ReadOnly, path)
		}
	}
	return s
}

// scrubbedRoleScope accepts a deskwt link only when the configured
// repository and the physical worktree name each other. A pointer supplied
// by the role tree alone cannot grant access to another directory.
func (c *Cell) scrubbedRoleScope(wt string) (confinement.Scope, error) {
	var empty confinement.Scope
	physical, err := filepath.EvalSymlinks(wt)
	if err != nil {
		return empty, err
	}
	common, err := gitcore.CommonDir(c.Repo)
	if err != nil || filepath.Base(common) != ".git" {
		return empty, fmt.Errorf("cannot resolve the cell repository's Git metadata")
	}
	admin, err := gitcore.GitDir(physical)
	if err != nil || filepath.Dir(admin) != filepath.Join(common, "worktrees") {
		return empty, fmt.Errorf("role directory is not a linked worktree of the cell repository")
	}
	pointer, err := os.ReadFile(filepath.Join(admin, "gitdir"))
	if err != nil || filepath.Clean(strings.TrimSuffix(string(pointer), "\n")) != filepath.Join(physical, ".git") {
		return empty, fmt.Errorf("role worktree registration mismatch")
	}
	s := c.scrubbedScope(physical)
	s.ReadOnly = append(s.ReadOnly, common)
	s.CellGit = []string{admin, filepath.Join(common, "objects"), filepath.Join(common, "refs")}
	if logs := filepath.Join(common, "logs"); isDir(logs) {
		s.CellGit = append(s.CellGit, logs)
	}
	p, err := c.cachePolicy()
	if err != nil {
		return empty, err
	}
	if p != nil {
		if p.Root != filepath.Join(c.Dir, "go-cache") {
			return empty, fmt.Errorf("scrubbed Go cache must use the cell's own go-cache directory")
		}
		// Admission creates these directories. Ownership records and
		// accounting state in the cache root remain outside the grant.
		for _, pair := range p.Env() {
			key, path, _ := strings.Cut(pair, "=")
			switch key {
			case "GOCACHE", "GOMODCACHE", "GOPATH", "GOTMPDIR":
				s.CellCache = append(s.CellCache, path)
			}
		}
	}
	return s, nil
}

// Verify the OS can apply the policy before starting a detached tmux
// session. The actual launch still executes through the same boundary.
func (c *Cell) checkIsolation(scope confinement.Scope, harness string) error {
	if scope.CellHome != c.Home || c.Home == "" {
		return fmt.Errorf("missing or mismatched cell home")
	}
	args, err := scope.Command([]string{"/usr/bin/true"})
	if err != nil {
		return err
	}
	// Codex workspace-write must also apply its own macOS sandbox to
	// shell commands. Check nesting with a tool-free local child before
	// opening a window. Neither layer can be turned off on failure.
	nested := harness == "codex" && runtime.GOOS == "darwin"
	if nested {
		args, err = scope.Command(args)
		if err != nil {
			return err
		}
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = scope.Worktree
	cmd.Env = []string{"PATH=/usr/bin:/bin", "KUBECONFIG=/dev/null"}
	if err := cmd.Run(); err != nil {
		if nested {
			return fmt.Errorf("scrubbed Codex requires nested macOS sandbox support for workspace-write shell commands: %w", err)
		}
		return fmt.Errorf("could not apply process isolation: %w", err)
	}
	return nil
}
