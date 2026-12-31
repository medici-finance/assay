package server

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/medici-finance/assay/forgeread/mirror"
	"github.com/medici-finance/assay/forgeread/refresh"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/auth"
	"github.com/medici-finance/assay/workflow/store"
)

// reportPause separates two tries to reach the database.
const reportPause = 250 * time.Millisecond

// servedGate is the canonical gate as a long-lived server uses it. Every rule stays the
// gate's. What it adds is persistence: the gate holds a source for good when a request's
// outcome is never recorded, so while this process lives it keeps trying to record the
// outcome it knows. It also remembers why the last refresh failed, for the reader.
type servedGate struct {
	canonicalGate
	h *MirrorQueryHandler
}

// canonicalGate is what servedGate uses of store.RefreshGate.
type canonicalGate interface {
	refresh.Gate
	refresh.WarmGate
	mirror.AttemptAuthority
	AttemptRecord(context.Context, mirror.AttemptReservation) (store.AttemptRecord, error)
}

// reports counts requests whose outcome is not recorded yet, so a stopping server does
// not close the database under them.
type reports struct {
	mu      sync.Mutex
	open    int
	closing bool
	idle    chan struct{}
	cause   auth.Cause // of the last failed refresh
	walked  bool       // the current refresh read the forge without an error
	late    string     // the refresh that ended before its last request was recorded
	full    bool
}

func (r *reports) add(n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.open += n; r.open == 0 && r.closing {
		close(r.idle)
	}
}

// begin refuses once the server is closing.
func (r *reports) begin() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.closing {
		r.open++
	}
	return !r.closing
}

func (r *reports) close() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.closing {
		r.closing = true
		if r.open == 0 {
			close(r.idle)
		}
	}
	return r.idle
}

func (r *reports) isFull() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.full
}

func (r *reports) noteFull() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.full = true
}

func pause(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(reportPause):
		return true
	}
}

func inDoubt(err error) bool {
	var held *mirror.AttemptError
	return errors.As(err, &held) && held != nil && held.Hold == mirror.AttemptUnknownHeld
}

// Acquire starts no refresh that cannot be stored: the copy only grows, so a full one
// stays full and each try would cost forge requests. The next start looks again.
func (g servedGate) Acquire(ctx context.Context, d refresh.Demand) (refresh.Ticket, error) {
	if g.h.reports.isFull() {
		return refresh.Ticket{}, refresh.ErrHeld
	}
	return g.canonicalGate.Acquire(ctx, d)
}

// BeforeAttempt waits out a lost database within the refresh's own deadline. No permit
// leaves until the gate grants one. If it never does, the refresh ends as one the source
// could not serve and not as one in doubt: no request was made, and a reservation that
// may exist is reported as unused.
func (g servedGate) BeforeAttempt(ctx context.Context, grant mirror.AttemptGrant) (mirror.AttemptReservation, error) {
	unserved := &mirror.AttemptError{Hold: mirror.AttemptSourceHeld}
	if !g.h.reports.begin() {
		return mirror.AttemptReservation{}, unserved
	}
	for {
		r, err := g.canonicalGate.BeforeAttempt(ctx, grant)
		if err == nil {
			return r, nil // ObserveAttempt settles it
		}
		if r.ID != "" {
			g.h.reports.add(1)
			_ = g.ObserveAttempt(ctx, r, store.UnsentAttempt(time.Now()))
		}
		if inDoubt(err) {
			if pause(ctx) {
				continue
			}
			err = unserved
		}
		g.h.reports.add(-1)
		return mirror.AttemptReservation{}, err
	}
}

// ObserveAttempt records one outcome. If the refresh's deadline passes first, it returns
// the failure, so the refresh publishes nothing, and goes on recording in the background.
func (g servedGate) ObserveAttempt(ctx context.Context, r mirror.AttemptReservation, o mirror.AttemptObservation) error {
	settled, err := g.record(ctx, r, o)
	if settled {
		g.h.reports.add(-1)
		return err
	}
	g.h.reports.mu.Lock()
	g.h.reports.late = r.Grant.Generation
	g.h.reports.mu.Unlock()
	go func() {
		defer g.h.reports.add(-1)
		_, _ = g.record(g.h.reporting, r, o)
	}()
	return err
}

func (g servedGate) record(ctx context.Context, r mirror.AttemptReservation, o mirror.AttemptObservation) (settled bool, err error) {
	for {
		if err = g.canonicalGate.ObserveAttempt(ctx, r, o); err == nil {
			return true, nil
		}
		switch found, lookup := g.AttemptRecord(ctx, r); {
		case lookup != nil:
		case found == store.AttemptQualified:
			return true, nil // an earlier try landed without an answer
		case found != store.AttemptOpen || !inDoubt(err):
			return true, err
		}
		if !pause(ctx) {
			return false, err
		}
	}
}

// Complete closes a refresh, except in three cases where the gate's record would outlast
// the fault:
//
//   - A refresh whose last request is still being recorded is left to expire. Closing it
//     would mark it in doubt for good.
//   - A failed refresh that asked the forge nothing has learned nothing, so it carries no
//     coverage. The gate takes coverage without a request as doubt.
//   - A refresh that does not fit the store is closed as truncated. Left open, every
//     waiting reader would sit out the whole refresh deadline.
func (g servedGate) Complete(ctx context.Context, t refresh.Ticket, s mirror.Store, a mirror.Admission, c refresh.Completion) error {
	n := &g.h.reports
	n.mu.Lock()
	late := n.late == t.Generation
	if n.walked && c.Failure == mirror.Unknown {
		n.cause = auth.CauseRefusedWalk
	}
	n.walked = false
	n.mu.Unlock()
	if late {
		return refresh.ErrHeld
	}
	if c.Failure != "" && c.Attempts.HTTP == (mirror.WorkCount{Known: true}) {
		c.Update = nil
	}
	err := g.canonicalGate.Complete(ctx, t, s, a, c)
	if errors.Is(err, store.ErrMirrorFull) {
		n.noteFull()
		c.Update, c.Failure = nil, mirror.Truncated
		err = g.canonicalGate.Complete(ctx, t, s, a, c)
	}
	return err
}

// servedSource notes how the last read of the forge went.
type servedSource struct {
	mirror.Source
	h *MirrorQueryHandler
}

func (s servedSource) Scan(ctx context.Context, a mirror.Admission, scope mirror.Scope, plan mirror.ScanPlan) (mirror.ScanResult, error) {
	out, err := s.Source.Scan(ctx, a, scope, plan)
	n := &s.h.reports
	n.mu.Lock()
	defer n.mu.Unlock()
	// A read that works clears the last cause; Complete may still name one for it.
	n.walked, n.cause = err == nil && out.Failure == "", ""
	if errors.Is(err, deskkit.ErrMirrorClockBehind) {
		n.cause = auth.CauseClock
	}
	return out, err
}

// Standing is the source's lifetime request count and what keeps the copy from being
// refreshed, if anything is known to.
type Standing struct {
	store.RefreshAllowance
	Cause auth.Cause
}

// Standing reads it. A request still being recorded by this process is not a stop.
func (h *MirrorQueryHandler) Standing(ctx context.Context) (Standing, error) {
	p := h.policy
	a, err := h.db.RefreshAllowance(ctx, refresh.FillKey{Scope: p.Scope, SourceID: p.SourceID, AccessEpoch: p.Caller.AccessEpoch,
		ConfigEpoch: p.Caller.ConfigEpoch, PolicyClass: p.Caller.PolicyClass, PolicyEpoch: p.Caller.PolicyEpoch})
	if err != nil {
		return Standing{}, err
	}
	n := &h.reports
	n.mu.Lock()
	defer n.mu.Unlock()
	out := Standing{RefreshAllowance: a, Cause: auth.Cause(a.Stop)}
	if a.Stop == store.RefreshStopUnreported && n.open > 0 {
		out.Stop, out.Cause = "", ""
	}
	if out.Cause == "" {
		if out.Cause = n.cause; n.full {
			out.Cause = auth.CauseFull
		}
	}
	return out, nil
}

// Usage counts the stored rows and their bytes against the configured limits.
func (h *MirrorQueryHandler) Usage(ctx context.Context) (records, bytes int64, err error) {
	return h.mirror.Usage(ctx, h.admission, h.policy.Scope)
}
