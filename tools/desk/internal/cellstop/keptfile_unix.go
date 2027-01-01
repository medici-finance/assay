//go:build unix

package cellstop

import (
	"os/exec"
	"syscall"
)

const keptOpenFlags = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

func ownGroup(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }
