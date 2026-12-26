//go:build windows

package procgroup

import (
	"context"
	"os/exec"
)

// Own returns what kills cmd. There are no process groups here, so what it started goes on.
func Own(cmd *exec.Cmd) func() {
	return func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}
}

// Told adds nothing here: no such signal comes.
func Told(ctx context.Context) (told context.Context, done func()) { return ctx, func() {} }
