package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

// EndWhole makes the end of cmd's context end everything that cmd started, too: git leaves the
// transport to a program of its own.
//
// Where a person can be asked, for a passphrase for one, cmd stays in this program's group: a Ctrl-C
// reaches them all there, but a transport that never answers may outlive the context. In says whether
// somebody can be asked. A person at a terminal who gives this program another input still sees the
// question, and the answer does not arrive; many programs are started so with nobody there.
func EndWhole(cmd *exec.Cmd, in io.Reader) {
	if f, ok := in.(*os.File); ok && atTerminal(f) {
		return
	}
	kill := ownGroup(cmd)
	cmd.Cancel = func() error { kill(); return nil }
}

// Within gives read a context that ends after limit, with ctx, or as soon as this program is told to end.
// What read started with it then ends, and the error says which of these it was. In all other cases it
// is the error of read.
func Within(ctx context.Context, limit time.Duration, what string, read func(context.Context) error) error {
	told, done := Told(ctx)
	defer done()
	within, cancel := context.WithTimeout(told, limit)
	defer cancel()
	err := read(within)
	switch {
	case errors.Is(within.Err(), context.Canceled):
		return fmt.Errorf("%s: this program was told to end", what)
	case within.Err() != nil:
		return fmt.Errorf("%s: no answer in %s", what, limit)
	}
	return err
}
