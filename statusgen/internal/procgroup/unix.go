//go:build unix

// Package procgroup ends a program together with what it started.
package procgroup

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

// Own puts cmd in a process group of its own and returns what kills that group.
func Own(cmd *exec.Cmd) func() {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	}
}

// Told gives a context that also ends when this program is told to end: a signal to its group does not
// reach a group of its own. The caller runs done once that program is over. It then lets the signal
// end this one, as it would have.
func Told(ctx context.Context) (told context.Context, done func()) {
	told, cancel := context.WithCancel(ctx)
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
	return told, func() {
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
		_ = syscall.Kill(os.Getpid(), by.(syscall.Signal))
		time.Sleep(time.Second) // it comes at once
	}
}
