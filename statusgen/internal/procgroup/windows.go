//go:build windows

package procgroup

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

// Own returns what kills cmd. There are no process groups here, so what it started goes on.
func Own(cmd *exec.Cmd) func() {
	return func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}
}

// AtTerminal does not matter here, where Own makes no group.
func AtTerminal(*os.File) bool { return false }

// End does nothing here: a program cannot send itself such a signal.
func End(syscall.Signal) {}

// Told adds nothing here: no such signal comes.
func Told(ctx context.Context) (told context.Context, done func()) { return ctx, func() {} }
