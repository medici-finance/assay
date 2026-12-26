//go:build windows

package runner

import (
	"context"
	"os"
	"os/exec"
	"syscall"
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

// End does nothing here: a program cannot send itself such a signal.
func End(syscall.Signal) {}

// Told adds nothing here: no such signal comes.
func Told(ctx context.Context) (told context.Context, done func()) { return ctx, func() {} }
