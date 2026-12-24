//go:build !unix

package proctree

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
)

func foreground(t tree, _ *exec.Cmd, _ *os.File) (tree, error) { return t, nil }

// NotifyContext ends with the signals that ask a program to stop.
func NotifyContext(parent context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, os.Interrupt)
}
