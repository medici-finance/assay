package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/medici-finance/assay/comms/server"
	"github.com/medici-finance/assay/tools/desk/internal/comms"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// precheck.go — the Assay host's view of the deterministic inbound pre-check
// pipeline. The pipeline itself (its order and its stage sentinels) lives in
// the public comms service (comms/server, Admission); the sentinels below that
// the service owns are aliases of its values, and this file keeps the Assay
// lane ACL stage (checkLane), which the service reaches through its Authorizer
// port (service.go). Every accepted
// message crosses ALL of these, in this order, whether it arrived cross-cell
// (a2a.go) or within-cell (socket.go) — ONE enforcement point. Each stage
// returns a DISTINCT typed refusal so the refusal battery, the daily sweep and
// an incident review can tell one failure mode from another; none of them is
// ever collapsed into a bare "rejected".
//
// NO DETERMINISTIC ROUTING (#1767 ruling 3): PreCheck answers accept-or-refuse
// only. What an accepted message DOES next is commsloop's job (loop.go), via
// the prose router once it lands — until then, every accepted message
// quarantines, which is fail-closed by construction: PreCheck never decides
// delivery, so there is no routing decision here to get wrong.
var (
	// ErrPeerUnauthenticated — the connection presented no verified peer identity
	// (no client certificate under mTLS, or the presented certificate did not
	// chain to the house trust store). Checked FIRST: a message from an
	// unauthenticated peer is refused before a single byte of it is parsed.
	ErrPeerUnauthenticated = server.ErrPeerUnauthenticated
	// ErrEnvelopeParse — the raw bytes do not parse as a well-formed cellmsg-v1
	// envelope. Wraps the specific comms.Err* (oversize / malformed / bad schema
	// / absent triple / unknown verb or class) — see comms.ParseEnvelope.
	ErrEnvelopeParse = server.ErrEnvelopeParse
	// ErrAssertionInvalid — the envelope's signed assertion failed
	// verify-or-refuse. Wraps the specific comms identity error (unknown cell /
	// bad signature / expired / not-yet-valid / replayed / identity mismatch) —
	// see comms.VerifyEnvelope.
	ErrAssertionInvalid = server.ErrAssertionInvalid
	// ErrLaneDenied — a within-cell (fromCell == toCell) message whose
	// (fromRole, verb, toRole) is not in the compiled lane ACL.
	ErrLaneDenied = errors.New("commsgw: lane ACL denies this within-cell message")
	// ErrCrossCellPair — a cross-cell message whose (fromRole, toRole) pair is
	// not the-desk<->the-desk. DISTINCT from ErrCrossCellVerb (Verify row 12):
	// an out-of-pair message and an out-of-verb message are different incidents.
	ErrCrossCellPair = errors.New("commsgw: cross-cell pair is not the-desk<->the-desk")
	// ErrCrossCellVerb — a cross-cell message whose pair is legal but whose verb
	// is outside the ruled four-verb allow-set (#1896: status, metrics,
	// help-offered, focus-on). DISTINCT from ErrCrossCellPair.
	ErrCrossCellVerb = errors.New("commsgw: verb is not in the cross-cell allow-set")
	// ErrDuplicateMessage — this message id is already claimed: either a live
	// in-flight duplicate (concurrent submit) or a replay of an id already
	// landed. The lineage lock (claimDedupe) is deskkit.Acquire, the same
	// double-dispatch-proof primitive loopengine uses — never a soft
	// "assume free".
	ErrDuplicateMessage = server.ErrDuplicateMessage
	// ErrBudgetExhausted — this sender (cell/role) is over its rate/budget.
	ErrBudgetExhausted = server.ErrBudgetExhausted
	// ErrRateLimiterUnconfigured — deps.RateLimiter is nil. Per PreCheckDeps'
	// own doc ("a nil/zero field here fails a specific stage closed rather
	// than skipping it silently"), a gateway missing its rate limiter refuses
	// every message at this stage rather than admitting them uncounted — a
	// misconfiguration is never allowed to present as "no rate limiting
	// needed". DISTINCT from ErrBudgetExhausted: one is "we checked and this
	// sender is over budget", the other is "we could not check at all".
	ErrRateLimiterUnconfigured = server.ErrRateLimiterUnconfigured
	// ErrKillSwitch — the desk kill switch (deskkit.Guard) is armed. Checked
	// LAST, deliberately: every prior stage is a property of THIS message, so a
	// malformed/forged/out-of-lane message is refused on ITS OWN merits even
	// while the kill switch is armed, rather than the kill switch masking what
	// specifically was wrong with it.
	ErrKillSwitch = server.ErrKillSwitch
)

// PreCheckInput is the per-message input PreCheck evaluates. PeerAuthenticated
// is supplied by the transport (a2a.go's mTLS listener, socket.go's loopback
// listener) — this package never re-derives peer identity itself, so the
// pipeline is testable independent of any real TLS handshake or Unix socket.
type PreCheckInput struct {
	PeerAuthenticated bool
	Raw               []byte
	Now               time.Time
}

// PreCheckDeps is everything PreCheck consults besides the message itself.
// Every field is REQUIRED for a real gateway (see NewPreCheckDeps, which is the
// gateway's one construction site and the site Verify row 8/8a pin); a nil/zero
// field here fails a specific stage closed rather than skipping it silently —
// see the nil guards in PreCheck.
type PreCheckDeps struct {
	Trust       comms.TrustStore
	Skew        time.Duration
	ReplayGuard comms.ReplayGuard
	ACL         *comms.ACL

	ClaimConfig deskkit.ClaimConfig
	Owner       string
	// Acquire is the claim primitive PreCheck dedupes through. nil defaults to
	// deskkit.Acquire; a test substitutes a fake to drive the collision branch
	// without a real claims directory race.
	Acquire func(deskkit.ClaimConfig, deskkit.Claim) (bool, error)

	RateLimiter *RateLimiter

	// GuardFn is the kill-switch check. nil defaults to deskkit.Guard; a test
	// substitutes a fake so "STOP flag halts mid-drain" is provable without
	// touching the real ~/.config/assay state directory.
	GuardFn func() error
}

// PreCheck runs the deterministic pipeline in the frozen order:
// mTLS peer accept -> envelope parse-or-refuse -> signed-assertion verify ->
// lane ACL (incl. cross-cell pair + verb allow-set) -> Claim() dedupe -> per-
// sender rate/budget -> kill switch. It returns the parsed, authenticated
// Envelope on ACCEPT, or the first stage's distinct typed refusal.
//
// It is the public service's Admission over this host's ports (service.go), so
// the gateway's listeners and this pre-check run the same code. A missing port
// (a nil Trust, ReplayGuard or RateLimiter) fails the construction and the
// message is refused, never admitted.
func PreCheck(in PreCheckInput, deps PreCheckDeps) (*comms.Envelope, error) {
	adm, err := server.NewAdmission(admissionConfig(deps, ""))
	if err != nil {
		return nil, err
	}
	return adm.Admit(server.Caller{Ingress: server.IngressPeer, Authenticated: in.PeerAuthenticated}, in.Raw, in.Now)
}

// checkLane is the lane-ACL stage. Cross-cell carries TWO distinct refusals
// (ErrCrossCellPair, ErrCrossCellVerb — Verify rows 11/12) so an out-of-pair
// message is never confused with an in-pair, out-of-verb one in an audit trail.
func checkLane(env *comms.Envelope, acl *comms.ACL) error {
	if acl == nil {
		return fmt.Errorf("%w: nil lane ACL (fail closed, never default-allow)", ErrLaneDenied)
	}
	if env.From.Cell == env.To.Cell {
		if !acl.AllowEnvelope(env) {
			return fmt.Errorf("%w: (%s -> %s) verb %q", ErrLaneDenied, env.From.Role, env.To.Role, env.Verb)
		}
		return nil
	}

	pairOK := false
	for _, p := range acl.CrossPairs {
		if p.From == env.From.Role && p.To == env.To.Role {
			pairOK = true
			break
		}
	}
	if !pairOK {
		return fmt.Errorf("%w: (%s -> %s)", ErrCrossCellPair, env.From.Role, env.To.Role)
	}

	verbOK := false
	for _, v := range acl.CrossVerbs {
		if v == env.Verb {
			verbOK = true
			break
		}
	}
	if !verbOK {
		return fmt.Errorf("%w: %q (allow-set: %v)", ErrCrossCellVerb, env.Verb, acl.CrossVerbs)
	}
	return nil
}

// RateLimiter is the service's in-memory sliding-window limiter: at most Limit
// sends per sender key within Window, never persisted.
type RateLimiter = server.RateLimiter

// NewRateLimiter returns a limiter of limit sends per window.
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return server.NewRateLimiter(limit, window)
}
