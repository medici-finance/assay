// Package overlaptest is a forge server for tests that hold how a command spends its requests: how
// many it sends, how many it waits for one after another, and how many are in flight at once.
package overlaptest

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// DelayEnv sets how long the server holds each answer back, in milliseconds. Unset, it is long
// enough for requests sent together to overlap. Set it to a real network delay to time a command.
const DelayEnv = "OVERLAPTEST_DELAY_MS"

// Limits is what a command may spend: how many requests it sends, how many of them it waits for
// one after another, and how many are in flight at once.
type Limits struct{ Requests, Rounds, InFlight int }

// Spend runs a command and fails the test when it spends more than limit. run serves the command
// from a new server that holds each answer back for delay, and returns that server.
//
// A busy machine can send a request late, after an answer it did not need, and then it counts as a
// round of its own. That can only add rounds, so a run with too many is repeated with a longer
// delay before the test fails.
func Spend(t *testing.T, limit Limits, run func(t *testing.T, delay time.Duration) *Server) {
	t.Helper()
	delay := 60 * time.Millisecond
	if ms, err := strconv.Atoi(os.Getenv(DelayEnv)); err == nil {
		delay = time.Duration(ms) * time.Millisecond
	}
	for attempt := 1; ; attempt++ {
		var s *Server
		if !t.Run("run "+strconv.Itoa(attempt), func(t *testing.T) { s = run(t, delay) }) || s == nil {
			return // run has said what went wrong
		}
		asked, rounds, peak := s.Spent()
		if len(asked) > limit.Requests {
			t.Errorf("sent %d requests, want at most %d: %v", len(asked), limit.Requests, asked)
		}
		if peak > limit.InFlight {
			t.Errorf("%d requests in flight at once, want at most %d: %v", peak, limit.InFlight, asked)
		}
		if rounds <= limit.Rounds {
			return
		}
		if attempt == 3 {
			t.Errorf("waited for %d requests one after another, want at most %d: %v", rounds, limit.Rounds, asked)
			return
		}
		delay *= 5
	}
}

// Server answers "METHOD /path" from a table and records what it was asked.
type Server struct {
	URL string

	mu       sync.Mutex
	asked    []string
	inFlight int
	answered int // the longest chain of requests answered so far
	rounds   int
	peak     int
}

// Answer is one entry of the table: the body for the n-th time it is asked (from 0), given the
// request's body. A body of the form "HTTP 403" answers with that status and nothing else.
type Answer func(n int, body string) string

// Always answers every request with the same body.
func Always(body string) Answer { return func(int, string) string { return body } }

// New starts a server. A request the table does not name fails the test. For /graphql, which every
// query shares, the table is asked for the one key "POST /graphql". Each answer is held back for
// delay.
func New(t *testing.T, delay time.Duration, table map[string]Answer) *Server {
	t.Helper()
	s := &Server{}
	times := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in bytes.Buffer
		_, _ = in.ReadFrom(r.Body)
		key := r.Method + " " + r.URL.Path

		s.mu.Lock()
		round := s.answered + 1
		s.rounds = max(s.rounds, round)
		s.inFlight++
		s.peak = max(s.peak, s.inFlight)
		s.asked = append(s.asked, key)
		answer, known := table[key]
		n := times[key]
		times[key]++
		s.mu.Unlock()

		time.Sleep(delay)

		s.mu.Lock()
		defer s.mu.Unlock()
		s.inFlight--
		s.answered = max(s.answered, round)
		if !known {
			t.Errorf("the command asked for %s, which this test does not serve", key)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		body := answer(n, in.String())
		var status int
		if got, _ := fmt.Sscanf(body, "HTTP %d", &status); got == 1 {
			w.WriteHeader(status)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	s.URL = srv.URL
	return s
}

// Asked is every request so far, in the order they arrived.
func (s *Server) Asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.asked...)
}

// Spent is every request so far, the longest chain of them that were each sent only after the one
// before had been answered, and the most that were in flight at once.
func (s *Server) Spent() (asked []string, rounds, peak int) {
	asked = s.Asked()
	s.mu.Lock()
	defer s.mu.Unlock()
	return asked, s.rounds, s.peak
}

// LocksHeld is how many of the host's locks on forge reads (deskkit.ReadAhead) are taken now. It fails
// the test when no command has opened them, since none could be held then.
func LocksHeld(t *testing.T) int {
	t.Helper()
	state, err := deskkit.StateDir()
	if err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob(filepath.Join(state, "forge-reads", "slot-*"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no command has opened the locks on forge reads (%v)", err)
	}
	held := 0
	for _, path := range paths {
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		if deskkit.TryLockExclusive(f) != nil {
			held++
		}
		_ = f.Close()
	}
	return held
}
