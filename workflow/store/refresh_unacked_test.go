package store

import (
	"context"
	"errors"
	"io"
	"net"
	"os/exec"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/medici-finance/assay/forgeread/mirror"
	"github.com/medici-finance/assay/forgeread/refresh"
)

// deafLink carries a connection to the test database. While deaf, the database hears what is sent
// and its answer ends the connection, as when the network goes away under a commit.
type deafLink struct {
	ln   net.Listener
	deaf atomic.Bool
}

func newDeafLink(t *testing.T, target string) *deafLink {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	l := &deafLink{ln: ln}
	go func() {
		for {
			in, err := ln.Accept()
			if err != nil {
				return
			}
			go l.carry(in, target)
		}
	}()
	return l
}

func (l *deafLink) carry(in net.Conn, target string) {
	defer func() { _ = in.Close() }()
	out, err := net.Dial("tcp", target)
	if err != nil {
		return
	}
	defer func() { _ = out.Close() }()
	go func() { _, _ = io.Copy(out, in); _ = out.Close() }()
	for buf := make([]byte, 32<<10); ; {
		n, err := out.Read(buf)
		if err != nil || l.deaf.Load() {
			return
		}
		if _, err := in.Write(buf[:n]); err != nil {
			return
		}
	}
}

// deafAuthority loses the database's answers from one authorization check on. BeforeAttempt makes its
// second check just before the commit and its third just after.
type deafAuthority struct {
	link  *deafLink
	from  int32
	calls atomic.Int32
}

func (a *deafAuthority) Authorize(ctx context.Context, _ refresh.Caller, _ mirror.Scope) error {
	if a.calls.Add(1) == a.from {
		a.link.deaf.Store(true)
		if a.from == 3 {
			return mirror.ErrPermission
		}
	}
	return ctx.Err()
}

// TestPGRefreshUnackedReservation — a reservation that may be in the ledger although no permit left is
// handed back with the error. Without it nobody could report it, and it would hold the source for good.
func TestPGRefreshUnackedReservation(t *testing.T) {
	for name, c := range map[string]struct {
		from int32
		hold mirror.AttemptHold
	}{
		"the commit is not acknowledged":               {2, mirror.AttemptUnknownHeld},
		"a caller refused after it cannot be recorded": {3, mirror.AttemptCallerHeld},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			r := sqlRefresh(t)
			_, u := mirrorInput()
			config := r.config
			link := newDeafLink(t, net.JoinHostPort(config.Host, strconv.Itoa(int(config.Port))))
			config.Host, config.Port = "127.0.0.1", uint16(link.ln.Addr().(*net.TCPAddr).Port)
			db, err := Open(ctx, config)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = db.Close() }()
			s, err := db.Mirror(r.s.limits)
			if err != nil {
				t.Fatal(err)
			}
			g, err := db.Refresh(s, r.cfg, &deafAuthority{link: link, from: c.from}, refreshTestClock{})
			if err != nil {
				t.Fatal(err)
			}
			ticket := acquireRefresh(t, r, r.demand(u.Scope, "caller-a"))
			reservation, err := g.BeforeAttempt(ctx, ticket.AttemptGrant)
			var held *mirror.AttemptError
			if !errors.As(err, &held) || held.Hold != c.hold || reservation.ID == "" || !reservation.Grant.Equal(ticket.AttemptGrant) {
				t.Fatalf("reservation %+v with %v (%+v), want one to report and the hold %q", reservation, err, held, c.hold)
			}
			link.deaf.Store(false)
			if got, err := r.g.AttemptRecord(ctx, reservation); err != nil || got != AttemptOpen {
				t.Fatalf("the ledger says %q, %v: this test needs a commit that landed", got, err)
			}
			if err := r.g.ObserveAttempt(ctx, reservation, UnsentAttempt(refreshTestClock{}.Now())); err != nil {
				t.Fatal("the owner could not report the unused reservation", err)
			}
			if got, err := r.g.AttemptRecord(ctx, reservation); err != nil || got != AttemptQualified {
				t.Fatalf("after the report the ledger says %q, %v", got, err)
			}
		})
	}
}

// TestRefreshMutationAnchors — each fault in refresh_mutations.py still fits the source. The script
// stops at the first that does not, so one stale anchor hides every control after it. This plants
// nothing and needs no database.
func TestRefreshMutationAnchors(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal("requires python3:", err)
	}
	if out, err := exec.Command(python, "testdata/refresh_mutations.py", "--anchors").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
