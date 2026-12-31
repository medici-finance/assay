// Package overlaptest is a forge server for tests that hold how a command spends its requests: how
// many it sends, how many it waits for one after another, and how many are in flight at once.
package overlaptest

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"
)

// DelayEnv sets how long the server holds each answer back, in milliseconds. Unset, it is long
// enough for requests sent together to overlap. Set it to a real network delay to time a command.
const DelayEnv = "OVERLAPTEST_DELAY_MS"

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
// query shares, the table is asked for the one key "POST /graphql".
func New(t *testing.T, table map[string]Answer) *Server {
	t.Helper()
	delay := 40 * time.Millisecond
	if ms, err := strconv.Atoi(os.Getenv(DelayEnv)); err == nil {
		delay = time.Duration(ms) * time.Millisecond
	}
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

// AtMost fails the test when more requests were sent than requests, when more than rounds of them
// had to be waited for one after another, or when more than inFlight overlapped.
func (s *Server) AtMost(t *testing.T, requests, rounds, inFlight int) {
	t.Helper()
	asked := s.Asked()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(asked) > requests {
		t.Errorf("sent %d requests, want at most %d: %v", len(asked), requests, asked)
	}
	if s.rounds > rounds {
		t.Errorf("waited for %d requests one after another, want at most %d: %v", s.rounds, rounds, asked)
	}
	if s.peak > inFlight {
		t.Errorf("%d requests in flight at once, want at most %d: %v", s.peak, inFlight, asked)
	}
}
