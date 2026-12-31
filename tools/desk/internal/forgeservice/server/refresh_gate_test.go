package server

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/forgeread/mirror"
	"github.com/medici-finance/assay/forgeread/refresh"
	"github.com/medici-finance/assay/workflow/store"
)

// scriptedGate stands in for the PostgreSQL gate where a test needs a database that
// fails at an exact step. deskmonitor's live copy tests run the real one.
type scriptedGate struct {
	refresh.Gate
	refresh.WarmGate
	mu        sync.Mutex
	down      bool                 // every call fails in doubt and writes nothing
	unacked   int                  // so many writes land without an answer
	ledger    map[string]int64     // recorded HTTP count by reservation
	open      map[string]bool      // reserved, not recorded
	completed []refresh.Completion // what reached Complete
}

func doubt() error { return &mirror.AttemptError{Hold: mirror.AttemptUnknownHeld} }

func (g *scriptedGate) BeforeAttempt(_ context.Context, grant mirror.AttemptGrant) (mirror.AttemptReservation, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.down {
		return mirror.AttemptReservation{}, doubt()
	}
	r := mirror.AttemptReservation{ID: fmt.Sprint(len(g.open) + len(g.ledger)), Grant: grant}
	g.open[r.ID] = true
	if g.unacked > 0 {
		g.unacked--
		return r, doubt()
	}
	return r, nil
}

func (g *scriptedGate) ObserveAttempt(ctx context.Context, r mirror.AttemptReservation, o mirror.AttemptObservation) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.down || ctx.Err() != nil {
		return doubt()
	}
	if !g.open[r.ID] {
		return &mirror.AttemptError{Hold: mirror.AttemptAdmissionHeld}
	}
	delete(g.open, r.ID)
	g.ledger[r.ID] = o.HTTP.Value
	if g.unacked > 0 {
		g.unacked--
		return doubt()
	}
	return nil
}

func (g *scriptedGate) AttemptRecord(ctx context.Context, r mirror.AttemptReservation) (store.AttemptRecord, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.down || ctx.Err() != nil {
		return "", refresh.ErrHeld
	}
	if _, ok := g.ledger[r.ID]; ok {
		return store.AttemptQualified, nil
	}
	if g.open[r.ID] {
		return store.AttemptOpen, nil
	}
	return store.AttemptAbsent, nil
}

func (g *scriptedGate) Complete(_ context.Context, _ refresh.Ticket, _ mirror.Store, _ mirror.Admission, c refresh.Completion) error {
	g.completed = append(g.completed, c)
	return nil
}

func (g *scriptedGate) set(down bool) { g.mu.Lock(); g.down = down; g.mu.Unlock() }

func (g *scriptedGate) state() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return fmt.Sprint(g.ledger, len(g.open))
}

func servedRig(t *testing.T) (servedGate, *scriptedGate) {
	t.Helper()
	g := &scriptedGate{ledger: map[string]int64{}, open: map[string]bool{}}
	h := &MirrorQueryHandler{reports: reports{idle: make(chan struct{})}}
	h.reporting, h.stopReports = context.WithCancel(context.Background())
	t.Cleanup(h.stopReports)
	return servedGate{canonicalGate: g, h: h}, g
}

func sent() mirror.AttemptObservation {
	return mirror.AttemptObservation{HTTP: mirror.WorkCount{Value: 1, Known: true}, ObservedAt: time.Now()}
}

// TestServedGateRecordsLate — a request whose outcome misses the refresh's deadline is recorded
// later. Until then the refresh is not closed, and a stopping server waits for it.
func TestServedGateRecordsLate(t *testing.T) {
	g, db := servedRig(t)
	r, err := g.BeforeAttempt(context.Background(), mirror.AttemptGrant{Generation: "g1"})
	if err != nil {
		t.Fatal(err)
	}
	db.set(true)
	over, cancel := context.WithCancel(context.Background())
	cancel()
	if err := g.ObserveAttempt(over, r, sent()); !errors.Is(err, mirror.ErrAttemptHeld) {
		t.Fatal("an unrecorded outcome was accepted", err)
	}
	if err := g.Complete(context.Background(), refresh.Ticket{Generation: "g1"}, nil, nil, refresh.Completion{}); err == nil || len(db.completed) != 0 {
		t.Fatal("a refresh was closed while its last request was still being recorded", err)
	}
	idle := g.h.reports.close()
	select {
	case <-idle:
		t.Fatal("the server would close its database under an unrecorded request")
	case <-time.After(2 * reportPause):
	}
	db.set(false)
	select {
	case <-idle:
	case <-time.After(10 * time.Second):
		t.Fatal("the outcome was never recorded")
	}
	if got := db.state(); got != "map[0:1] 0" {
		t.Fatal("ledger", got)
	}
	if err := g.Complete(context.Background(), refresh.Ticket{Generation: "g2"}, nil, nil, refresh.Completion{}); err != nil || len(db.completed) != 1 {
		t.Fatal("the next refresh was not closed", err)
	}
}

// TestServedGateUnansweredCommits — a write that lands without an answer is looked up, not doubted: a
// reservation nobody was given a permit for is reported as unused, and an outcome counts once.
func TestServedGateUnansweredCommits(t *testing.T) {
	g, db := servedRig(t)
	db.unacked = 1
	r, err := g.BeforeAttempt(context.Background(), mirror.AttemptGrant{})
	if err != nil || r.ID != "1" || db.state() != "map[0:0] 1" {
		t.Fatal("the unanswered reservation was not reported as unused", err, r.ID, db.state())
	}
	db.unacked = 1
	if err := g.ObserveAttempt(context.Background(), r, sent()); err != nil || db.state() != "map[0:0 1:1] 0" {
		t.Fatal("a recorded outcome was doubted", err, db.state())
	}
	select {
	case <-g.h.reports.close():
	default:
		t.Fatal("a settled request is still counted as open")
	}
}

// TestServedGateNoRequestNoDoubt — without a database no request is permitted. The refresh then ends
// as one the source could not serve, because a refresh in doubt is held for good.
func TestServedGateNoRequestNoDoubt(t *testing.T) {
	g, db := servedRig(t)
	db.set(true)
	ctx, cancel := context.WithTimeout(context.Background(), 2*reportPause)
	defer cancel()
	served := func(ctx context.Context) mirror.AttemptHold {
		_, err := g.BeforeAttempt(ctx, mirror.AttemptGrant{})
		var held *mirror.AttemptError
		if !errors.As(err, &held) {
			t.Fatal(err)
		}
		return held.Hold
	}
	if got := served(ctx); got != mirror.AttemptSourceHeld {
		t.Fatal("no database:", got)
	}
	<-g.h.reports.close()
	if got := served(context.Background()); got != mirror.AttemptSourceHeld {
		t.Fatal("closing:", got)
	}
	failed := refresh.Completion{Failure: mirror.RateLimited, Update: &mirror.ScanUpdate{}, Attempts: mirror.AttemptReceipt{HTTP: mirror.WorkCount{Known: true}}}
	asked := failed
	asked.Attempts.HTTP.Value = 1
	for _, c := range []refresh.Completion{failed, asked} {
		if err := g.Complete(context.Background(), refresh.Ticket{Generation: "g"}, nil, nil, c); err != nil {
			t.Fatal(err)
		}
	}
	if db.completed[0].Update != nil || db.completed[1].Update == nil {
		t.Fatal("a failure that asked the forge nothing must change no coverage, and only that one")
	}
}
