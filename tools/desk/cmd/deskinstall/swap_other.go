//go:build !darwin && !linux

package main

import (
	"errors"
	"os/exec"
)

func su(...string) *exec.Cmd { return &exec.Cmd{} }

func swapDirs(string, string) error {
	return errors.New("--pinned is not supported on this system")
}
