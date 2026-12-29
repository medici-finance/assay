//go:build unix

package child

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// OwnGroup puts cmd in a process group of its own and returns what kills that group.
func OwnGroup(cmd *exec.Cmd) func() {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	}
}

// atTerminal: f is the terminal that this program was started from. Only the group in front may ask
// there, so whatever may have a question has to stay in this one.
func atTerminal(f *os.File) bool {
	_, err := unix.IoctlGetInt(int(f.Fd()), unix.TIOCGPGRP)
	return err == nil
}

// End lets s end this program, as it would have if nobody had listened for it.
func End(s syscall.Signal) {
	_ = syscall.Kill(os.Getpid(), s)
	time.Sleep(time.Second) // it comes at once
}

// told gives a context that also ends when this program is told to end: a signal to its group does not
// reach a group of its own. The caller runs done once that program is over. It then lets the signal
// end this one, as it would have.
func told(ctx context.Context) (until context.Context, done func()) {
	until, cancel := context.WithCancel(ctx)
	signals, over, seen := make(chan os.Signal, 1), make(chan struct{}), make(chan struct{})
	for _, s := range []os.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		if !signal.Ignored(s) {
			signal.Notify(signals, s)
		}
	}
	var by os.Signal
	go func() {
		defer close(seen)
		select {
		case by = <-signals:
			cancel()
		case <-over:
		}
	}()
	return until, func() {
		close(over)
		<-seen
		signal.Stop(signals)
		cancel()
		if by == nil {
			select {
			case by = <-signals:
			default:
				return
			}
		}
		End(by.(syscall.Signal))
	}
}
