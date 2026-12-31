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
	"strings"
	"time"
	"unicode"

	"golang.org/x/sys/unix"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// plainOnly keeps an open from following a link and from waiting at a pipe.
const plainOnly = unix.O_NOFOLLOW | unix.O_NONBLOCK

var ownUID = os.Geteuid // tests use another one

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
		(st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || int(st.Uid) != ownUID() || st.Mode&0o077 != 0) {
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

// userDelay is how long the user's part may keep the answer open after it ended, or go on after
// an interrupt. It is longer than leash needs.
var userDelay = 5 * time.Second

// leash is the user's side of an interrupt, run by sh with the script as its argument.
// Descriptor 3 is a pipe from this process on which nothing is ever sent. When it closes, also
// because this process was killed, leash ends its own process group: the script and what it
// started there, whatever su put between the two. A script that ended by itself ends the watch.
// Descriptor 4 stays open in all programs of the script, so that this process sees their end.
// There is no terminal, so git is told not to ask on one: it then names the missing login itself.
// That is set here because su -l drops most of the environment it is given.
// It ends with reported only after a script that ended with 0: the su of macOS answers 0 also when
// a signal ended its shell, so 0 says nothing.
const leash = `exec 5<&3 3<&- </dev/null; export GIT_TERMINAL_PROMPT=0; (trap "" TERM; read -r x <&5; kill -TERM 0; sleep 2; kill -KILL 0) & w=$!; ` +
	`sh -c "$1" 5<&-; r=$?; exec 2>/dev/null; kill -KILL $w; case $r in 0) r=100;; 100) r=1;; esac; exit $r`

const reported = 100

// runApart runs script as a program of the user, started by start, in a session of its own: no
// terminal, nothing to read, and pipes for its answers. After an interrupt of this process it
// returns when the user's side has ended, or says that a program may still be running: one that
// left the process group, as timeout does, is not ended. Only one that also closed descriptor 4
// goes unnoticed.
func runApart(start func(ctx context.Context, script string) *exec.Cmd, script string, stdout, stderr io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, unix.SIGTERM, unix.SIGHUP)
	defer stop()
	end, hold, err := os.Pipe()
	if err != nil {
		return err
	}
	defer func() { _, _ = end.Close(), hold.Close() }()
	gone, alive, err := os.Pipe()
	if err != nil {
		return err
	}
	defer func() { _, _ = gone.Close(), alive.Close() }()
	c := start(ctx, "/bin/sh -c "+deskkit.ShellQuote(leash)+" sh "+deskkit.ShellQuote(script))
	c.SysProcAttr = &unix.SysProcAttr{Setsid: true}
	out, errOut := &piped{w: stdout}, &piped{w: stderr}
	c.Stdin, c.Stdout, c.Stderr = nil, out, errOut
	c.ExtraFiles = []*os.File{end, alive}
	var asked time.Time
	c.Cancel = func() error { asked = time.Now(); return hold.Close() }
	c.WaitDelay = userDelay
	if err = c.Start(); ctx.Err() != nil && err != nil {
		return errInterrupted // before it began
	} else if err != nil {
		return err
	}
	_ = alive.Close() // the user's side has its own
	err = c.Wait()
	switch {
	case ctx.Err() != nil:
		if asked.IsZero() { // the script had ended, but not all that it started
			asked = time.Now()
		}
		err = gone.SetReadDeadline(asked.Add(userDelay))
		if err == nil { // or the read could last for ever
			_, err = io.Copy(io.Discard, gone)
		}
		if err != nil {
			return fmt.Errorf("%w, but a program started as you did not end and may still be running", errInterrupted)
		}
		return errInterrupted
	case out.err != nil || errOut.err != nil: // the reason for what the program then said
		return errors.Join(out.err, errOut.err)
	case c.ProcessState.ExitCode() == reported:
		return nil
	case c.ProcessState.ExitCode() == 0:
		return errors.New("a program started as you was ended before it could say how it went")
	}
	return err
}

// piped hides that a writer is a file, which os/exec would hand to the program itself, and
// passes on text only: no control or invisible formatting character except tab and newline.
type piped struct {
	w   io.Writer
	err error // of w, which ends the program
}

func (p *piped) Write(b []byte) (int, error) {
	text := strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cc, unicode.Cf) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, deskkit.StripControl(string(b)))
	if _, p.err = io.WriteString(p.w, text); p.err != nil {
		return 0, p.err
	}
	return len(b), nil
}
