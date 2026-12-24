//go:build unix

package board

import (
	"os/exec"
	"syscall"
)

// killWithChildren makes a cancelled command take its transport helpers with it.
func killWithChildren(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
