//go:build unix

package child

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"
)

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
