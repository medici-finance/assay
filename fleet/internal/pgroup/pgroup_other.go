//go:build !unix

// Package pgroup starts a command in a process group of its own and kills that whole group. Here it reaches only the
// command itself: the service runs on Linux, and this lets the module build elsewhere.
package pgroup

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

func Own() *syscall.SysProcAttr { return nil }

func Kill(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}

func Run(_ context.Context, cmd *exec.Cmd) error { return cmd.Run() }
