package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/medici-finance/assay/fleet/internal/api"
	"github.com/medici-finance/assay/fleet/internal/store"
)

// database makes one that is gone after the test.
func database(t *testing.T) (dsn string) {
	t.Helper()
	admin := os.Getenv("FLEET_TEST_DSN")
	if admin == "" {
		t.Skip("FLEET_TEST_DSN is not set: these tests need a disposable PostgreSQL")
	}
	conn, err := pgx.Connect(t.Context(), admin)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("fleet_cmd_%d_%d", os.Getpid(), time.Now().UnixNano())
	if _, err := conn.Exec(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		_ = conn.Close(context.Background())
	})
	a := conn.Config()
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable", a.User, a.Password, a.Host, a.Port, name)
}

// `fleet stop --db` takes no lock that a backup, a controller or somebody's open transaction could stand in the way of: only the rows
// that it changes. Applying the schema would wait for all of them.
func TestStopThroughTheDatabaseWaitsForNoTable(t *testing.T) {
	dsn := database(t)
	db, err := store.Open(t.Context(), dsn, 20*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	other, err := pgx.Connect(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close(context.Background()) }()
	// Writers in the tables that the stop writes too, and somebody who has the others alone.
	if _, err := other.Exec(t.Context(), `BEGIN; LOCK TABLE control, jobs, attempts, events IN ROW EXCLUSIVE MODE;
		LOCK TABLE bundles, candidates, effects, evidence, usage, writes IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "stop", "--db")
	cmd.Env = append(os.Environ(), "FLEET_TEST_MAIN=1", "DATABASE_URL="+dsn)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("not stopped while the tables are in use: %v (%v) %s", err, ctx.Err(), out)
	}
	var state string
	if err := db.QueryRow(t.Context(), `SELECT concat_ws(' ', stopped, stopped_by, (SELECT string_agg(kind||' '||actor,',') FROM events)) FROM control`).Scan(&state); err != nil || state != "t owner stop owner" {
		t.Errorf("%q, %v", state, err)
	}
}

// The first request hangs on a controller that has just died. The stop must reach the next one at once.
func TestStopDoesNotWaitForADeadController(t *testing.T) {
	var n atomic.Int32
	end := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch n.Add(1) {
		case 1:
			<-end
		case 2:
			w.WriteHeader(http.StatusBadGateway)
		default:
			_, _ = w.Write([]byte(`{"stopped":true}`))
		}
	}))
	defer srv.Close()
	defer close(end)
	t.Setenv("FLEET_URL", srv.URL)
	begin := time.Now()
	if err := stop(t.Context()); err != nil || time.Since(begin) > time.Minute {
		t.Errorf("%v after %s", err, time.Since(begin))
	}
}

// The first request is sent at once, not when it is time to ask again. One try of a few is enough: this machine may be busy.
func TestStopIsSentAtOnce(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) }))
	defer srv.Close()
	t.Setenv("FLEET_URL", srv.URL)
	for range 5 {
		begin := time.Now()
		if err := stop(t.Context()); err != nil {
			t.Fatal(err)
		}
		if time.Since(begin) < api.StopAgain {
			return
		}
	}
	t.Error("the stop waits before it asks")
}

func TestStopSaysWhenItDidNotWork(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { n.Add(1); w.WriteHeader(http.StatusUnauthorized) }))
	defer srv.Close()
	t.Setenv("FLEET_URL", srv.URL)
	short, end := context.WithTimeout(t.Context(), time.Minute)
	defer end()
	if err := stop(short); err == nil || short.Err() != nil || n.Load() > 5 { // asking again would only hide that the token is wrong
		t.Errorf("a refused stop: %v after %d requests", err, n.Load())
	}
	t.Setenv("FLEET_URL", "http://127.0.0.1:1")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := stop(ctx); err == nil || !strings.Contains(err.Error(), "NOT STOPPED") || !strings.Contains(err.Error(), "--db") {
		t.Error("a stop that reached nobody was reported as done")
	}
}
