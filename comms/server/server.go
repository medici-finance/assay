// Package server is the comms service: the one authoritative path every
// ingress (a host-local socket, an authenticated peer listener) calls to send,
// poll and acknowledge cellmsg-v1 messages, over a backend that persists them.
//
// The service owns ordering, not policy. Every policy decision is a port the
// host binds at construction, and every port is required: a nil port fails
// New, so a host that forgets one fails to start instead of running with an
// allow-by-default hole.
//
// Admission runs in one fixed order and each stage is terminal:
//
//  1. caller authentication (Caller.Authenticated, then the Authenticator port)
//  2. ParseEnvelopeWith the Vocabulary port (the contract's one parser)
//  3. VerifyEnvelope against the TrustStore, skew and ReplayGuard
//  4. lane admission (the Authorizer port)
//  5. dedupe claim on the message id (the Dedupe port)
//  6. sender rate limit, keyed "<cell>/<role>" (the RateLimit port)
//  7. stop check, last (the Stop port)
//
// An admitted message then meets the Filter bound to the caller's ingress. A
// deliver decision writes it to the backend's accepted queue; any other
// decision hands it to the Quarantine port (held, never dropped). Hosts bind
// filters per ingress so one Send path serves listeners whose content policy
// differs.
//
// Poll and Ack bind the caller to its own cell: a caller can never read or
// acknowledge another cell's mailbox, whatever the Authorizer says. Role-level
// isolation inside a cell is the Authorizer's business; with one signing key
// per cell the transport cannot name a role, so the Assay host leaves it a
// client-side limit.
//
// Refusal error texts keep their historical "commsgw:" prefix because they
// reach the socket wire and existing clients print them.
//
// The package reads no environment, opens no network connection and launches
// no process. Transports, credentials and forge effects stay with the host.
package server

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/medici-finance/assay/comms/backend/file"
	"github.com/medici-finance/assay/comms/contract"
)

// Admission refusals. Each is a distinct sentinel so a host can classify a
// refusal with errors.Is.
var (
	ErrPeerUnauthenticated     = errors.New("commsgw: peer connection is not authenticated (mTLS peer auth failed)")
	ErrEnvelopeParse           = errors.New("commsgw: envelope does not parse")
	ErrAssertionInvalid        = errors.New("commsgw: signed assertion failed verification")
	ErrDuplicateMessage        = errors.New("commsgw: message id already claimed (duplicate)")
	ErrBudgetExhausted         = errors.New("commsgw: sender rate/budget exhausted")
	ErrRateLimiterUnconfigured = errors.New("commsgw: rate limiter is not configured (fail closed, never default-allow)")
	ErrKillSwitch              = errors.New("commsgw: kill switch armed")
	// ErrIngressUnbound refuses a send from an ingress the host bound no
	// filter for: an unbound ingress is never treated as unfiltered.
	ErrIngressUnbound = errors.New("commsgw: no filter is bound for this ingress (fail closed)")
	// ErrAcceptedWrite marks a send that cleared every check but could not be
	// written to the accepted queue. It is not a policy refusal.
	ErrAcceptedWrite = errors.New("commsgw: accepted-queue write failed")
	// ErrMailboxForeignCell refuses a poll or ack of a mailbox outside the
	// caller's own cell.
	ErrMailboxForeignCell = errors.New("commsgw: gateway refuses another cell's mailbox")
	// ErrPollAddress and ErrAckAddress refuse an incomplete mailbox address.
	ErrPollAddress = errors.New("commsgw: poll needs cell and role")
	ErrAckAddress  = errors.New("commsgw: ack needs cell, role and id")
	// ErrMissingPort is the construction failure for an absent port.
	ErrMissingPort = errors.New("comms/server: required port is not bound")
)

// Ingress names the listener a caller arrived on. Filters bind per ingress.
type Ingress string

const (
	// IngressLocal is the host-local endpoint (an owner-only socket or pipe).
	IngressLocal Ingress = "local"
	// IngressPeer is an authenticated peer listener (mutual TLS).
	IngressPeer Ingress = "peer"
)

// Caller is what a trusted transport vouches for about one request.
type Caller struct {
	// Ingress is the listener the request arrived on.
	Ingress Ingress
	// Cell is the cell the transport binds the caller to. A peer transport that
	// cannot name a cell leaves it empty, and such a caller owns no mailbox.
	Cell string
	// Authenticated is true only when the transport authenticated the endpoint.
	Authenticated bool
}

// Authenticator confirms a Caller is one this host vouches for.
type Authenticator interface {
	Authenticate(c Caller) error
}

// Authorizer holds the host's lane and mailbox policy.
type Authorizer interface {
	// AdmitLane refuses an envelope whose lane the host's ACL forbids.
	AdmitLane(env *contract.Envelope) error
	// AuthorizeMailbox refuses a poll or ack of (cell, role) by c. It runs
	// after the service's own cell binding, so it can only narrow.
	AuthorizeMailbox(c Caller, cell, role string) error
}

// Decision is a Filter's verdict on one admitted message.
type Decision struct {
	// Deliver is true only when the message may be written to the accepted
	// queue. Anything else holds it.
	Deliver bool
	// Verdict names the decision for the sender's receipt.
	Verdict string
	// Reason is the hold reason recorded with a held message. It must never
	// carry the raw payload.
	Reason string
}

// Filter decides whether an admitted message is delivered or held.
type Filter interface {
	Screen(ctx context.Context, env *contract.Envelope, now time.Time) Decision
}

// FilterFunc adapts a function to Filter.
type FilterFunc func(ctx context.Context, env *contract.Envelope, now time.Time) Decision

// Screen implements Filter.
func (f FilterFunc) Screen(ctx context.Context, env *contract.Envelope, now time.Time) Decision {
	return f(ctx, env, now)
}

// DeliverAll is the explicit pass-through filter, for an ingress whose content
// is screened elsewhere (the Assay host screens peer-inbound content at drain).
// Binding it is a recorded decision; leaving an ingress unbound refuses.
var DeliverAll Filter = FilterFunc(func(context.Context, *contract.Envelope, time.Time) Decision {
	return Decision{Deliver: true, Verdict: "deliver"}
})

// Dedupe claims a message id once. It returns false for an id already claimed.
type Dedupe interface {
	Claim(id string) (bool, error)
}

// RateLimit admits or refuses one send for a sender key at now.
type RateLimit interface {
	Allow(key string, now time.Time) bool
}

// Stop reports an armed stop (kill switch) as an error.
type Stop interface {
	Check() error
}

// StopFunc adapts a function to Stop.
type StopFunc func() error

// Check implements Stop.
func (f StopFunc) Check() error { return f() }

// Quarantine durably holds a message and raises it for a human. It returns nil
// once the message is stored, and an error only when it could not be stored.
// The host's implementation owns any filing effect, and reports a filing
// failure itself.
type Quarantine interface {
	Quarantine(env contract.Envelope, reason string, now time.Time) error
}

// Backend persists accepted messages and serves mailboxes.
type Backend interface {
	WriteAccepted(env contract.Envelope, now time.Time) error
	PollMailbox(cell, role string) ([]file.Notice, error)
	AckMailbox(cell, role, id string) error
}

// AdmissionConfig is every port the deterministic admission pipeline needs.
type AdmissionConfig struct {
	Authenticator Authenticator
	Authorizer    Authorizer
	Vocabulary    contract.Vocabulary
	Trust         contract.TrustStore
	// Skew is the clock-skew tolerance passed to VerifyEnvelope. It is a value,
	// not a port: zero tolerates no skew, it never admits more.
	Skew        time.Duration
	ReplayGuard contract.ReplayGuard
	Dedupe      Dedupe
	RateLimit   RateLimit
	Stop        Stop
}

// Config is every port the service needs.
type Config struct {
	AdmissionConfig
	// Filters binds a Filter per ingress. At least one is required and none
	// may be nil.
	Filters    map[Ingress]Filter
	Quarantine Quarantine
	Backend    Backend
}

func missing(port string, also ...error) error {
	if len(also) == 0 {
		return fmt.Errorf("%w: %s", ErrMissingPort, port)
	}
	return fmt.Errorf("%w: %s: %w", ErrMissingPort, port, errors.Join(also...))
}

// Admission is the deterministic admission pipeline on its own, for a host
// that needs the checks without a send (a pre-check, a test).
type Admission struct {
	cfg AdmissionConfig
}

// NewAdmission validates cfg; a nil port fails.
func NewAdmission(cfg AdmissionConfig) (*Admission, error) {
	switch {
	case cfg.Authenticator == nil:
		return nil, missing("Authenticator", ErrPeerUnauthenticated)
	case cfg.Authorizer == nil:
		return nil, missing("Authorizer")
	case cfg.Vocabulary == nil:
		return nil, missing("Vocabulary", ErrEnvelopeParse)
	case cfg.Trust == nil:
		return nil, missing("Trust", ErrAssertionInvalid)
	case cfg.ReplayGuard == nil:
		return nil, missing("ReplayGuard", ErrAssertionInvalid)
	case cfg.Dedupe == nil:
		return nil, missing("Dedupe")
	case cfg.RateLimit == nil:
		return nil, missing("RateLimit", ErrRateLimiterUnconfigured)
	case cfg.Stop == nil:
		return nil, missing("Stop", ErrKillSwitch)
	}
	return &Admission{cfg: cfg}, nil
}

// authenticate is stage 1, shared by Admit, Poll and Ack.
func (a *Admission) authenticate(c Caller) error {
	if !c.Authenticated {
		return ErrPeerUnauthenticated
	}
	if err := a.cfg.Authenticator.Authenticate(c); err != nil {
		return fmt.Errorf("%w: %w", ErrPeerUnauthenticated, err)
	}
	return nil
}

// Admit runs the deterministic pipeline on raw and returns the admitted
// envelope. Every stage is terminal; the first refusal is returned.
func (a *Admission) Admit(c Caller, raw []byte, now time.Time) (*contract.Envelope, error) {
	if err := a.authenticate(c); err != nil {
		return nil, err
	}
	env, err := contract.ParseEnvelopeWith(raw, a.cfg.Vocabulary)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrEnvelopeParse, err)
	}
	if err := contract.VerifyEnvelope(env, now, a.cfg.Trust, a.cfg.Skew, a.cfg.ReplayGuard); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAssertionInvalid, err)
	}
	if err := a.cfg.Authorizer.AdmitLane(env); err != nil {
		return nil, err
	}
	acquired, err := a.cfg.Dedupe.Claim(env.ID)
	if err != nil {
		return nil, fmt.Errorf("commsgw: message claim unverifiable: %w", err)
	}
	if !acquired {
		return nil, fmt.Errorf("%w: %s", ErrDuplicateMessage, env.ID)
	}
	if !a.cfg.RateLimit.Allow(env.From.Cell+"/"+env.From.Role, now) {
		return nil, fmt.Errorf("%w: %s/%s", ErrBudgetExhausted, env.From.Cell, env.From.Role)
	}
	if err := a.cfg.Stop.Check(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKillSwitch, err)
	}
	return env, nil
}

// Server is the comms service.
type Server struct {
	adm *Admission
	cfg Config
}

// New validates cfg and returns the service; a nil port fails.
func New(cfg Config) (*Server, error) {
	adm, err := NewAdmission(cfg.AdmissionConfig)
	if err != nil {
		return nil, err
	}
	if len(cfg.Filters) == 0 {
		return nil, missing("Filters")
	}
	for ing, f := range cfg.Filters {
		if f == nil {
			return nil, missing("Filters[" + string(ing) + "]")
		}
	}
	if cfg.Quarantine == nil {
		return nil, missing("Quarantine")
	}
	if cfg.Backend == nil {
		return nil, missing("Backend")
	}
	filters := make(map[Ingress]Filter, len(cfg.Filters))
	for k, v := range cfg.Filters {
		filters[k] = v
	}
	cfg.Filters = filters
	return &Server{adm: adm, cfg: cfg}, nil
}

// SendResult is the outcome of one Send.
type SendResult struct {
	// Env is the admitted envelope; nil when admission refused.
	Env *contract.Envelope
	// Stage is accepted, held or refused.
	Stage contract.Stage
	// Verdict is the filter's verdict for an admitted message.
	Verdict string
	// HoldErr is the Quarantine port's return when Stage is held. Nil means
	// the message is stored. Non-nil means it could not be stored: it is
	// neither held nor delivered, and the host must report that.
	HoldErr error
}

// Send admits raw from c and delivers or holds it. A returned error is a
// refusal (Stage refused); ErrAcceptedWrite marks a backend write failure. A
// hold that could not be stored is not a refusal: it is in SendResult.HoldErr.
func (s *Server) Send(ctx context.Context, c Caller, raw []byte, now time.Time) (SendResult, error) {
	filter, ok := s.cfg.Filters[c.Ingress]
	if !ok {
		return SendResult{Stage: contract.StageRefused}, fmt.Errorf("%w: %q", ErrIngressUnbound, c.Ingress)
	}
	env, err := s.adm.Admit(c, raw, now)
	if err != nil {
		return SendResult{Stage: contract.StageRefused}, err
	}
	d := filter.Screen(ctx, env, now)
	if !d.Deliver {
		reason := d.Reason
		if reason == "" {
			reason = "held by the " + string(c.Ingress) + " filter (no reason given)"
		}
		herr := s.cfg.Quarantine.Quarantine(*env, reason, now)
		return SendResult{Env: env, Stage: contract.StageHeld, Verdict: d.Verdict, HoldErr: herr}, nil
	}
	if err := s.cfg.Backend.WriteAccepted(*env, now); err != nil {
		return SendResult{Env: env, Stage: contract.StageRefused, Verdict: d.Verdict}, fmt.Errorf("%w: %v", ErrAcceptedWrite, err)
	}
	return SendResult{Env: env, Stage: contract.StageAccepted, Verdict: d.Verdict}, nil
}

// authorizeMailbox authenticates c, checks the address is complete (addrErr
// when not), binds c to its own cell, then consults the Authorizer port.
func (s *Server) authorizeMailbox(c Caller, cell, role string, complete bool, addrErr error) error {
	if err := s.adm.authenticate(c); err != nil {
		return err
	}
	if !complete {
		return addrErr
	}
	if c.Cell == "" || cell != c.Cell {
		return ErrMailboxForeignCell
	}
	return s.cfg.Authorizer.AuthorizeMailbox(c, cell, role)
}

// Poll returns the unacknowledged notices in (cell, role)'s mailbox.
func (s *Server) Poll(c Caller, cell, role string) ([]file.Notice, error) {
	if err := s.authorizeMailbox(c, cell, role, cell != "" && role != "", ErrPollAddress); err != nil {
		return nil, err
	}
	return s.cfg.Backend.PollMailbox(cell, role)
}

// Ack acknowledges id out of (cell, role)'s mailbox.
func (s *Server) Ack(c Caller, cell, role, id string) error {
	if err := s.authorizeMailbox(c, cell, role, cell != "" && role != "" && id != "", ErrAckAddress); err != nil {
		return err
	}
	return s.cfg.Backend.AckMailbox(cell, role, id)
}

// RateLimiter is an in-memory sliding-window limiter: at most Limit sends per
// key within Window. It satisfies RateLimit. Its state is not persisted; a
// restart resets it.
type RateLimiter struct {
	mu     sync.Mutex
	Limit  int
	Window time.Duration
	counts map[string][]time.Time
}

// NewRateLimiter returns a limiter of limit sends per window.
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{Limit: limit, Window: window, counts: make(map[string][]time.Time)}
}

// Allow reports whether one more send for key is within budget at now, and
// counts it when it is.
func (r *RateLimiter) Allow(key string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.counts == nil {
		r.counts = make(map[string][]time.Time)
	}
	cutoff := now.Add(-r.Window)
	kept := r.counts[key][:0]
	for _, t := range r.counts[key] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= r.Limit {
		r.counts[key] = kept
		return false
	}
	r.counts[key] = append(kept, now)
	return true
}
