package main

import (
	"errors"
	"testing"
	"time"

	"github.com/medici-finance/assay/comms/server"
)

// regression: #6567
// TestUnboundPortBeforePeerAuth pins the admission order with an unbound
// port: PreCheck builds the service on every call, so an unbound rate
// limiter fails construction before peer authentication runs. The refusal
// is the missing port, never the peer-authentication refusal, and no
// dedupe claim is taken.
func TestUnboundPortBeforePeerAuth(t *testing.T) {
	f := newFixture(t)
	f.deps.RateLimiter = nil

	raw := f.envelope(t, "msg-unbound-before-auth", nil)
	env, err := PreCheck(PreCheckInput{PeerAuthenticated: false, Raw: raw, Now: f.now}, f.deps)
	if err == nil {
		t.Fatalf("PreCheck admitted with an unbound limiter and an unauthenticated peer (env=%v)", env)
	}
	if !errors.Is(err, server.ErrMissingPort) || !errors.Is(err, ErrRateLimiterUnconfigured) {
		t.Fatalf("PreCheck error = %v, want the missing rate-limit port", err)
	}
	if errors.Is(err, ErrPeerUnauthenticated) {
		t.Fatalf("an unbound port must refuse before peer authentication, got %v", err)
	}

	// The same message id is still unclaimed: construction refused before
	// the dedupe stage, so a bound service admits it.
	f.deps.RateLimiter = NewRateLimiter(10, time.Minute)
	if _, err := PreCheck(PreCheckInput{PeerAuthenticated: true, Raw: raw, Now: f.now}, f.deps); err != nil {
		t.Fatalf("after binding the limiter the unclaimed message should admit, got %v", err)
	}
}
