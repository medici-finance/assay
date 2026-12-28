package control

import (
	"context"
	"errors"
	"time"
)

// permitLasts is how old a permission to write may be when the request is sent. A controller that froze in between would otherwise send
// it when it wakes, long after a stop.
const permitLasts = 5 * time.Second

var errLapsed = errors.New("the permission to write is too old")

// permit is the context of a write. Nothing new begins under it once it is too old; what has begun by then goes on. It looks at the
// clock when it is asked, because after a long sleep a timer may come later than the request.
type permit struct {
	context.Context
	until time.Time
}

var over = func() <-chan struct{} { c := make(chan struct{}); close(c); return c }()

func (p permit) lapsed() bool { return time.Now().After(p.until) }

// Done is what net/http and os/exec ask right before they send or start something.
func (p permit) Done() <-chan struct{} {
	if p.lapsed() {
		return over
	}
	return p.Context.Done()
}

func (p permit) Err() error {
	if err := p.Context.Err(); err != nil || !p.lapsed() {
		return err
	}
	return errLapsed
}
