//go:build darwin || linux

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"time"

	"golang.org/x/sys/unix"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// lockInstall lets one install at a time work on bin; closing the file ends the lock. The kernel
// holds it for the open file, so it ends with the process too, and the file itself, which stays,
// says nothing. Root opens it, so it must be a file of root's own under this one name: never a
// link, and closed to others, who could otherwise hold the lock.
func lockInstall(bin string) (*os.File, error) {
	path := bin + ".lock"
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, fmt.Errorf("opening the lock file: %w", err)
	}
	var st unix.Stat_t
	if err = unix.Fstat(int(f.Fd()), &st); err == nil &&
		(st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || int(st.Uid) != os.Geteuid() || st.Mode&0o077 != 0) {
		err = fmt.Errorf("%s is not the lock file an install makes; look at it and remove it", path)
	}
	if err == nil {
		err = deskkit.TryLockExclusive(f)
	}
	if errors.Is(err, deskkit.ErrLockBusy) {
		err = errors.New("another install is running on this machine; when it has ended, run the same command again")
	}
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

// errInterrupted is the answer of a user's program that the operator stopped.
var errInterrupted = errors.New("interrupted")

// userDelay is how long a program the user's part left running may keep the answer open.
var userDelay = 5 * time.Second

// runApart runs cmd, a program of the user, in a session of its own: no terminal, nothing to
// read, and pipes for its answers. An interrupt of this process ends it too.
func runApart(cmd func(context.Context) *exec.Cmd, stdout, stderr io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, unix.SIGTERM, unix.SIGHUP)
	defer stop()
	c := cmd(ctx)
	c.SysProcAttr = &unix.SysProcAttr{Setsid: true}
	c.Stdin, c.Stdout, c.Stderr = nil, piped{stdout}, piped{stderr}
	c.Cancel = func() error { return unix.Kill(-c.Process.Pid, unix.SIGTERM) }
	c.WaitDelay = userDelay
	err := c.Run()
	switch {
	case ctx.Err() != nil:
		return errInterrupted
	case errors.Is(err, exec.ErrWaitDelay): // the program itself ended well
		return nil
	}
	return err
}

// piped hides that a writer is a file, which os/exec would hand to the program itself.
type piped struct{ io.Writer }
