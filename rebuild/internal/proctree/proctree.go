// Package proctree runs a program and ends everything it started, and says so when that cannot be shown.
package proctree

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

const (
	pipeWait    = 500 * time.Millisecond
	cleanupWait = 2 * time.Second
)

// tree is a child with its descendants: a process group, or a job object on Windows.
type tree interface {
	started(*os.Process) error
	kill(*os.Process) error
	empty(*os.Process) (bool, error)
	close() error
}

// Run gives the exit code; uncertain reports that a descendant may still run. The caller must pass an environment that
// names no shared cell cache: this runner does not take part in that cache's custody.
func Run(ctx context.Context, argv, env []string, dir string, stdout, stderr io.Writer) (code int, uncertain bool, err error) {
	if err := ctx.Err(); err != nil {
		return -1, false, err
	}
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(child, argv[0], argv[1:]...)
	cmd.Env = append([]string{}, env...)
	cmd.Dir, cmd.Stdout, cmd.Stderr, cmd.WaitDelay = dir, stdout, stderr, pipeWait
	t, err := newTree(cmd)
	if err != nil {
		return -1, false, fmt.Errorf("prepare process containment: %w", err)
	}
	ready := make(chan struct{})
	cmd.Cancel = func() error {
		<-ready
		return t.kill(cmd.Process)
	}
	if err := cmd.Start(); err != nil {
		close(ready)
		return -1, false, errors.Join(err, t.close())
	}
	startErr := t.started(cmd.Process)
	close(ready)
	var abortErr error
	if startErr != nil {
		abortErr = t.kill(cmd.Process)
		cancel()
	}
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	var waitErr error
	select {
	case waitErr = <-waited:
	case <-child.Done():
		select {
		case waitErr = <-waited:
		case <-time.After(pipeWait + cleanupWait):
			return -1, true, errors.Join(startErr, abortErr, ctx.Err(), errors.New("direct child could not be reaped after cancellation"), t.close())
		}
	}
	code = -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	cleanErr := cleanup(t, cmd.Process)
	closeErr := t.close()
	return code, abortErr != nil || cleanErr != nil || closeErr != nil, errors.Join(startErr, abortErr, waitErr, ctx.Err(), cleanErr, closeErr)
}

func cleanup(t tree, p *os.Process) error {
	killErr := t.kill(p)
	for until := time.Now().Add(cleanupWait); ; {
		empty, err := t.empty(p)
		if err == nil && empty && killErr == nil {
			return nil
		}
		if !time.Now().Before(until) {
			if err != nil {
				return errors.Join(killErr, fmt.Errorf("cannot verify process-tree cleanup: %w", err))
			}
			return errors.Join(killErr, errors.New("process-tree cleanup not confirmed within its bound"))
		}
		time.Sleep(10 * time.Millisecond)
		if killErr != nil {
			killErr = t.kill(p)
		}
	}
}
