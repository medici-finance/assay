package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/medici-finance/assay/forgeread/mirror"
	"github.com/medici-finance/assay/forgeread/mirror/mirrortest"
	"github.com/medici-finance/assay/forgeread/refresh"
)

// TestPGRefreshStanding — each rule that stops a source for good is named, limits that end by
// themselves are not, and a newly provisioned source and admission is what works again.
func TestPGRefreshStanding(t *testing.T) {
	ctx := context.Background()
	_, u := mirrorInput()
	config := testRefreshConfig()
	config.Limits.FillTimeout = time.Second
	config.Native.Reservations = 5
	standing := func(t *testing.T, r refreshRig, want RefreshStop, left int64) {
		t.Helper()
		got, err := r.db.RefreshAllowance(ctx, r.demand(u.Scope, "caller-a").Key)
		if err != nil || got.Stop != want || got.Left != left || got.Limit != 5 {
			t.Fatalf("standing %+v %v, want stop %q and %d left", got, err, want, left)
		}
		if _, err := r.g.Acquire(ctx, r.demand(u.Scope, "caller-b")); want != "" && want != RefreshStopSpent && !errors.Is(err, refresh.ErrHeld) {
			t.Fatal("a named stop still admitted a refresh", err)
		}
	}
	record := func(t *testing.T, r refreshRig, a mirror.AttemptReservation, want AttemptRecord) {
		t.Helper()
		if got, err := r.g.AttemptRecord(ctx, a); err != nil || got != want {
			t.Fatalf("record %q %v, want %q", got, err, want)
		}
	}
	reserve := func(t *testing.T, r refreshRig) mirror.AttemptReservation {
		t.Helper()
		a, err := r.g.BeforeAttempt(ctx, acquireRefresh(t, r, r.demand(u.Scope, "caller-a")).AttemptGrant)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	answered := mirror.AttemptObservation{HTTP: mirror.WorkCount{Value: 1, Known: true}, DecodedBytes: mirror.WorkCount{Known: true}, Status: 429, ObservedAt: time.Now()}

	t.Run("a known floor ends by itself", func(t *testing.T) {
		r := sqlRefreshConfig(t, config)
		standing(t, r, "", 5)
		a, o := reserve(t, r), answered
		o.Retry = mirror.RetryEvidence{Knowledge: mirror.RetryNotBefore, NotBefore: time.Now().Add(time.Hour)}
		if err := r.g.ObserveAttempt(ctx, a, o); err != nil {
			t.Fatal(err)
		}
		record(t, r, a, AttemptQualified)
		if got, err := r.db.RefreshAllowance(ctx, r.demand(u.Scope, "caller-a").Key); err != nil || got.Stop != "" || got.Left != 4 {
			t.Fatal("a retry floor was called a stop", got, err)
		}
	})
	t.Run("an answer without a time", func(t *testing.T) {
		r := sqlRefreshConfig(t, config)
		a, o := reserve(t, r), answered
		o.Retry = mirror.RetryEvidence{Knowledge: mirror.RetryUnknown}
		if err := r.g.ObserveAttempt(ctx, a, o); !errors.Is(err, mirror.ErrAttemptHeld) {
			t.Fatal(err)
		}
		record(t, r, a, AttemptDoubtful)
		standing(t, r, RefreshStopAnswer, 4)

		fresh := provisionInput(t, r.mirrorRig)
		fresh.Config.SourceID, fresh.Config.AdmissionID = "synthetic-source-2", "synthetic-b"
		if _, err := r.db.ProvisionRefresh(ctx, fresh); err != nil {
			t.Fatal(err)
		}
		g, err := r.db.Refresh(r.s, fresh.Config, refreshTestAuthority{}, refreshTestClock{})
		if err != nil {
			t.Fatal(err)
		}
		next, scope := refreshRig{r.mirrorRig, g, fresh.Config}, u.Scope
		scope.AdmissionID = fresh.Config.AdmissionID
		if _, err := g.BeforeAttempt(ctx, acquireRefresh(t, next, next.demand(scope, "caller-a")).AttemptGrant); err != nil {
			t.Fatal("a new source and admission is not free of the old stop", err)
		}
		if snap, err := r.s.Read(ctx, &mirrortest.TestAdmission{Name: "synthetic-b", Allowed: true}, scope); err != nil || snap.Version != "" {
			t.Fatal("a new admission did not start cold", err)
		}
	})
	t.Run("an outcome never recorded", func(t *testing.T) {
		r := sqlRefreshConfig(t, config)
		a := reserve(t, r)
		record(t, r, a, AttemptOpen)
		if got, err := r.db.RefreshAllowance(ctx, r.demand(u.Scope, "caller-a").Key); err != nil || got.Stop != "" {
			t.Fatal("a request in flight was called a stop", got, err)
		}
		time.Sleep(config.Limits.FillTimeout + 100*time.Millisecond)
		standing(t, r, RefreshStopUnreported, 4)
		if err := r.g.ObserveAttempt(ctx, a, UnsentAttempt(time.Now())); err != nil {
			t.Fatal("a late report was refused", err)
		}
		standing(t, r, "", 4)
	})
	t.Run("a refresh in doubt", func(t *testing.T) {
		r := sqlRefreshConfig(t, config)
		a, _ := mirrorInput()
		ticket := acquireRefresh(t, r, r.demand(u.Scope, "caller-a"))
		c := completionRefresh(r, ticket, nil)
		c.Attempts.Held = mirror.AttemptUnknownHeld
		if err := r.g.Complete(ctx, ticket, r.s, a, c); err != nil {
			t.Fatal(err)
		}
		standing(t, r, RefreshStopUnsettled, 5)
	})
	t.Run("the lifetime count", func(t *testing.T) {
		c := config
		c.Limits.FillTimeout = 5 * time.Second
		r := sqlRefreshConfig(t, c)
		ticket := acquireRefresh(t, r, r.demand(u.Scope, "caller-a"))
		for range 5 {
			knownRefreshAttempt(t, r, ticket)
		}
		standing(t, r, RefreshStopSpent, 0)
		record(t, r, mirror.AttemptReservation{ID: "none"}, AttemptAbsent)
	})
}

// TestPGMirrorFull — a snapshot over its limits is refused by name, whether a write would pass them
// or they were lowered under what is stored, and Usage counts what they bound.
func TestPGMirrorFull(t *testing.T) {
	ctx := context.Background()
	r := sqlMirror(t)
	a, u := mirrorInput()
	second := u.Upsert[0]
	second.ID.Number = 2
	u.Upsert = append(u.Upsert, second)
	applyMirror(t, r.s, a, u)
	records, bytes, err := r.s.Usage(ctx, a, u.Scope)
	if err != nil || records != 2 || bytes <= 0 {
		t.Fatal("usage", records, bytes, err)
	}
	empty := sqlMirror(t)
	for _, limits := range []MirrorLimits{{1, 1 << 20}, {128, int(bytes)}} {
		s, err := r.db.Mirror(limits)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Read(ctx, a, u.Scope); !errors.Is(err, ErrMirrorFull) || !errors.Is(err, mirror.ErrInvalid) {
			t.Fatal("read", limits, err)
		}
		if s, err = empty.db.Mirror(limits); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Apply(ctx, a, u); !errors.Is(err, ErrMirrorFull) {
			t.Fatal("write", limits, err)
		}
	}
	a.Allowed = false
	if _, _, err := r.s.Usage(ctx, a, u.Scope); !errors.Is(err, mirror.ErrPermission) {
		t.Fatal("usage without admission", err)
	}
}
