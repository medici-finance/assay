//go:build unix && !linux

package runner

import (
	"os/exec"
	"syscall"
)

// ownGroup puts cmd in a process group of its own and returns what kills that group.
func ownGroup(cmd *exec.Cmd) func() {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	}
}
