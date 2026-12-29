// Package child ends what this program starts, in time and together with it. It stands alone, so
// that whoever only reads the tree gets nothing of the runner with it.
package child

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Within gives read a context that ends after limit, with ctx, or as soon as this program is told to end.
// What read started with it then ends, and the error says which of these it was. In all other cases it
// is the error of read.
func Within(ctx context.Context, limit time.Duration, what string, read func(context.Context) error) error {
	until, done := told(ctx)
	defer done()
	within, cancel := context.WithTimeout(until, limit)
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
