//go:build windows

package child

import (
	"context"
	"syscall"
)

// End does nothing here: a program cannot send itself such a signal.
func End(syscall.Signal) {}

// told adds nothing here: no such signal comes.
func told(ctx context.Context) (until context.Context, done func()) { return ctx, func() {} }
