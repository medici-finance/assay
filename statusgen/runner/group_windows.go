//go:build windows

package runner

import (
	"os"
	"os/exec"
)

// ownGroup returns what kills cmd. There are no process groups here, so what it started goes on.
func ownGroup(cmd *exec.Cmd) func() {
	return func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}
}

// atTerminal does not matter here, where ownGroup makes no group.
func atTerminal(*os.File) bool { return false }
