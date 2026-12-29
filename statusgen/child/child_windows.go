//go:build windows

package child

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

// OwnGroup returns what kills cmd. There are no process groups here, so what it started goes on.
func OwnGroup(cmd *exec.Cmd) func() {
	return func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}
}

// atTerminal does not matter here, where OwnGroup makes no group.
func atTerminal(*os.File) bool { return false }

// End does nothing here: a program cannot send itself such a signal.
func End(syscall.Signal) {}

// told adds nothing here: no such signal comes.
func told(ctx context.Context) (until context.Context, done func()) { return ctx, func() {} }
