//go:build windows

package procgroup

import "os/exec"

// Own returns what kills cmd. There are no process groups here, so what it started goes on.
func Own(cmd *exec.Cmd) func() {
	return func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}
}
