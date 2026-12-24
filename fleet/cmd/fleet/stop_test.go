package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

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
	if err := stop(t.Context()); err != nil || time.Since(begin) > 5*time.Second {
		t.Errorf("%v after %s", err, time.Since(begin))
	}
}

func TestStopSaysWhenItDidNotWork(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	defer srv.Close()
	t.Setenv("FLEET_URL", srv.URL)
	if err := stop(t.Context()); err == nil {
		t.Error("a refused stop was reported as done")
	}
	t.Setenv("FLEET_URL", "http://127.0.0.1:1")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := stop(ctx); err == nil {
		t.Error("a stop that reached nobody was reported as done")
	}
}
