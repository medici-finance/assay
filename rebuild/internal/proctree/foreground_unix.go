//go:build unix

package proctree

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// NotifyContext ends with the signals that ask a program to stop.
func NotifyContext(parent context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
}

// onTerminal gives the terminal back to the group that lent it.
type onTerminal struct {
	tree
	fd, previous int
}

// foreground makes the child's group the terminal's foreground group; without a terminal it changes nothing.
func foreground(t tree, cmd *exec.Cmd, stdin *os.File) (tree, error) {
	fd := int(stdin.Fd())
	if !term.IsTerminal(fd) {
		return t, nil
	}
	previous, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP)
	if err == nil && previous != syscall.Getpgrp() {
		err = errors.New("interactive owner is not the terminal foreground process group")
	}
	if err != nil {
		_ = t.close()
		return nil, err
	}
	cmd.SysProcAttr.Foreground, cmd.SysProcAttr.Ctty = true, fd
	return onTerminal{t, fd, previous}, nil
}

func (t onTerminal) close() error {
	// Setting the foreground group from the background raises SIGTTOU, which would stop this process.
	ignored := signal.Ignored(syscall.SIGTTOU)
	signal.Ignore(syscall.SIGTTOU)
	err := unix.IoctlSetPointerInt(t.fd, unix.TIOCSPGRP, t.previous)
	if !ignored {
		signal.Reset(syscall.SIGTTOU)
	}
	return errors.Join(err, t.tree.close())
}
