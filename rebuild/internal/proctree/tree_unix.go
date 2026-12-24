//go:build unix

package proctree

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

type group struct{}

func newTree(cmd *exec.Cmd) (tree, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return group{}, nil
}

func (group) started(*os.Process) error { return nil }
func (group) close() error              { return nil }

func (group) kill(p *os.Process) error {
	if err := syscall.Kill(-p.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}

func (group) empty(p *os.Process) (bool, error) { return GroupEmpty(p.Pid) }

// GroupEmpty says whether every process of a group has exited. A group of zombies is empty.
func GroupEmpty(id int) (bool, error) {
	err := syscall.Kill(-id, 0)
	if errors.Is(err, syscall.ESRCH) || (err == nil || errors.Is(err, syscall.EPERM)) && zombiesOnly(id) {
		return true, nil
	}
	return false, err
}
