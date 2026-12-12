package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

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

// Verify the OS can apply the policy before starting a detached tmux
// session. The actual launch still executes through the same boundary.
func (c *Cell) checkIsolation(wt string) error {
	args, err := c.scrubbedScope(wt).Command([]string{"/usr/bin/true"})
	if err != nil {
		return err
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = wt
	cmd.Env = []string{"PATH=/usr/bin:/bin", "KUBECONFIG=/dev/null"}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("could not apply process isolation: %w", err)
	}
	return nil
}
