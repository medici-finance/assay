package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/fakes"
)

// The database address holds a password, so an error must not repeat it.
func TestBadAddressIsNotRepeated(t *testing.T) {
	for _, dsn := range []string{"postgres://fleet:hunter2@db:notaport/x", "host=db password=hunter2 port=notaport"} {
		if _, err := Connect(t.Context(), dsn); err == nil || strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "notaport") {
			t.Errorf("got %v", err)
		}
		if _, err := Open(t.Context(), dsn, 0); err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("got %v", err)
		}
	}
}

// A database that does not answer yet is waited for.
func TestSilentDatabaseIsWaitedFor(t *testing.T) {
	t.Parallel()
	began := time.Now()
	if _, err := Open(t.Context(), "postgres://x:y@127.0.0.1:1/x", 100*time.Millisecond); err == nil || time.Since(began) < 100*time.Millisecond {
		t.Errorf("after %s: %v", time.Since(began), err)
	}
}

// The history and the reason that the owner reads hold no secret, also where they are cut.
func TestHistoryHoldsNoSecret(t *testing.T) {
	db := open(t)
	db.must(t, `INSERT INTO jobs (id,repo,key,title,brief,checks,checks_sha,state) VALUES (1,'r','a','','','[]','','ready')`)
	for _, s := range fakes.Secrets() {
		text := strings.Repeat("-", 1990) + " " + s.Text
		if err := db.Tx(t.Context(), func(tx pgx.Tx) error {
			if err := Move(t.Context(), tx, 1, "ready", "ready", "x", text); err != nil {
				return err
			}
			return Log(t.Context(), tx, Event{Kind: "x", Detail: text})
		}); err != nil {
			t.Fatal(err)
		}
		if got := db.text(t, `SELECT (SELECT reason FROM jobs WHERE id=1) || ' ' || string_agg(detail, ' ') FROM events`); s.Left(got) != "" || !strings.Contains(got, "---- [reda") {
			t.Errorf("%s: %q is stored", s.Name, s.Left(got))
		}
	}
	over, cancel := context.WithCancel(t.Context())
	tx, err := db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := Move(over, tx, 1, "ready", "done", "x", ""); !errors.Is(err, context.Canceled) {
		t.Errorf("a failure of the database reads as a job that has moved: %v", err)
	}
	_ = tx.Rollback(t.Context())
}
