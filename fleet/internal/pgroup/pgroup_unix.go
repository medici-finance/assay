//go:build unix

// Package pgroup starts a command in a process group of its own and kills that whole group.
package pgroup

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

// Own makes a command the leader of a new process group.
func Own() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

// Kill kills the group that pid leads.
func Kill(pid int) error { return syscall.Kill(-pid, syscall.SIGKILL) }

// Run runs a command that ctx may cut short. All of its group is asked to end first and killed only later: git that is killed leaves its
// lock files behind, and then nobody can write the same ref again.
func Run(ctx context.Context, cmd *exec.Cmd) error {
	cmd.SysProcAttr = Own()
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 2 * time.Second // less than control.Config.Settle, after which another controller may write
	err := cmd.Run()
	if ctx.Err() != nil && cmd.Process != nil {
		_ = Kill(cmd.Process.Pid)
	}
	return err
}
