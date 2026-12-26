//go:build unix

// Package procgroup ends a program together with what it started.
package procgroup

import (
	"os/exec"
	"syscall"
)

// Own puts cmd in a process group of its own and returns what kills that group.
func Own(cmd *exec.Cmd) func() {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	}
}
