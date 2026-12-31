//go:build !darwin && !linux

package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
)

func su(context.Context, ...string) *exec.Cmd { return &exec.Cmd{} }

const plainOnly = 0

var (
	errUnsupported = errors.New("--pinned is not supported on this system")
	errInterrupted = errors.New("interrupted")
)

func lockInstall(string) (*os.File, error) { return nil, errUnsupported }

func runApart(func(context.Context, string) *exec.Cmd, string, io.Writer, io.Writer) error {
	return errUnsupported
}

func swapDirs(string, string) error { return errUnsupported }
