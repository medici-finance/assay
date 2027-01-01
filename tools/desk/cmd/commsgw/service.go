package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/medici-finance/assay/comms/backend/file"
	"github.com/medici-finance/assay/comms/contract"
	"github.com/medici-finance/assay/comms/server"
	"github.com/medici-finance/assay/tools/desk/internal/comms"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// service.go — the Assay host's binding of the public comms service
// (comms/server) over the public file backend (comms/backend/file).
//
// Both listeners (socket.go, a2a.go) call the one service's Send; the socket
// also serves Poll and Ack through it. What differs per listener is only the
// content Filter bound to its ingress, a recorded ruling (C1(a) on
// medici-finance/assay#6567):
//
//   - local socket: the outbound prose gate (prosegate.go), which holds by
//     default;
//   - A2A peer: server.DeliverAll. Peer-inbound content is screened at drain by
//     commsloop's inbound prose router, which quarantines by default.
//
// The Assay-only effects stay here behind ports: the lane ACL data (Authorizer),
// deskkit claims (Dedupe), the deskkit kill switch (Stop) and deskfile issue
// filing (Quarantine). The service fails construction when any port is
// missing; it never defaults one to allow.

// hostAuthenticator vouches for a caller by ingress: a local caller must be
// bound to this gateway's own cell (the owner-only socket is this cell's
// endpoint), and a peer caller was authenticated by the mTLS listener.
type hostAuthenticator struct {
	cell string
}

var errCallerCell = errors.New("local caller is not bound to this gateway's cell")

func (h hostAuthenticator) Authenticate(c server.Caller) error {
	switch c.Ingress {
	case server.IngressLocal:
		if c.Cell != h.cell {
			return fmt.Errorf("%w (caller %q, gateway %q)", errCallerCell, c.Cell, h.cell)
		}
		return nil
	case server.IngressPeer:
		return nil
	default:
		return fmt.Errorf("unknown ingress %q", c.Ingress)
	}
}

// laneAuthorizer is the Assay lane and mailbox policy. Lane admission is the
// compiled lane ACL (checkLane). Mailbox access needs nothing beyond the
// service's own cell binding (C2(a) on medici-finance/assay#6567): with one
// signing key per cell the transport cannot name a role, so role isolation
// inside a cell stays the documented client-side limit.
type laneAuthorizer struct {
	acl *comms.ACL
}

func (a laneAuthorizer) AdmitLane(env *contract.Envelope) error { return checkLane(env, a.acl) }

func (laneAuthorizer) AuthorizeMailbox(server.Caller, string, string) error { return nil }

// claimDedupe is the lineage-lock stage: a message id is claimed exactly once
// through deskkit.Acquire, the same double-dispatch-proof primitive loopengine
// uses, under <queue>/claims.
type claimDedupe struct {
	cfg     deskkit.ClaimConfig
	owner   string
	acquire func(deskkit.ClaimConfig, deskkit.Claim) (bool, error)
}

func (d claimDedupe) Claim(id string) (bool, error) {
	return d.acquire(d.cfg, deskkit.Claim{Kind: deskkit.KindRoute, Item: "commsmsg/" + id, Owner: d.owner})
}

// queueQuarantine holds a message in the file backend and files its issue
// through the Assay filer (commsqueue.Quarantine): the quarantine-filing port.
// commsqueue.Quarantine never returns nil: a stored message comes back as
// ErrQuarantined, also when only its issue failed to file (which it prints).
// The port returns nil for a stored message, so only a failed hold is an error.
type queueQuarantine struct {
	root  string
	filer IssueFiler
}

func (q queueQuarantine) Quarantine(env contract.Envelope, reason string, now time.Time) error {
	if err := Quarantine(q.root, env, reason, now, q.filer); !errors.Is(err, ErrQuarantined) {
		return err
	}
	return nil
}

// holdFailure is the report of a hold that could not be stored
// (server.SendResult.HoldErr): the message is neither held nor sent.
func holdFailure(id string, err error) error {
	return fmt.Errorf("commsgw: hold of message %s failed: it could not be stored, so it is neither held nor sent: %w", id, err)
}

// proseFilter binds the outbound prose gate as the local ingress's Filter.
type proseFilter struct {
	gate *ProseGate
}

func (f proseFilter) Screen(ctx context.Context, env *contract.Envelope, _ time.Time) server.Decision {
	v := f.gate.Screen(ctx, env)
	if v == VerdictCleanSend {
		return server.Decision{Deliver: true, Verdict: string(v)}
	}
	return server.Decision{Verdict: string(v), Reason: proseHoldReason(v, env)}
}

// admissionConfig maps this host's pre-check deps onto the service's
// admission ports, applying the same defaults the pre-check always had
// (deskkit.Acquire, owner "commsgw", deskkit.Guard). A nil RateLimiter, Trust
// or ReplayGuard is left nil, so construction fails closed.
func admissionConfig(deps PreCheckDeps, cell string) server.AdmissionConfig {
	acquire := deps.Acquire
	if acquire == nil {
		acquire = deskkit.Acquire
	}
	owner := deps.Owner
	if owner == "" {
		owner = "commsgw"
	}
	guard := deps.GuardFn
	if guard == nil {
		guard = deskkit.Guard
	}
	cfg := server.AdmissionConfig{
		Authenticator: hostAuthenticator{cell: cell},
		Authorizer:    laneAuthorizer{acl: deps.ACL},
		Vocabulary:    comms.Vocabulary(),
		Trust:         deps.Trust,
		Skew:          deps.Skew,
		ReplayGuard:   deps.ReplayGuard,
		Dedupe:        claimDedupe{cfg: deps.ClaimConfig, owner: owner, acquire: acquire},
		Stop:          server.StopFunc(guard),
	}
	if deps.RateLimiter != nil {
		cfg.RateLimit = deps.RateLimiter
	}
	return cfg
}

// holdAll is the local filter when no prose gate is wired: every local send
// is held through the quarantine port, never delivered ungated. Production
// wiring (buildListeners) refuses to start without a gate; this keeps a
// wiring bug fail-closed.
var holdAll = server.FilterFunc(func(context.Context, *contract.Envelope, time.Time) server.Decision {
	return server.Decision{Verdict: string(VerdictHoldForHuman),
		Reason: "outbound prose gate: not wired — message held, never sent ungated"}
})

// newService builds the gateway's one service. local is the local ingress
// filter (the prose gate, or holdAll); nil leaves the local ingress unbound,
// so a local send refuses.
func newService(root, cell string, deps PreCheckDeps, local server.Filter, quarantine server.Quarantine) (*server.Server, error) {
	filters := map[server.Ingress]server.Filter{server.IngressPeer: server.DeliverAll}
	if local != nil {
		filters[server.IngressLocal] = local
	}
	return server.New(server.Config{
		AdmissionConfig: admissionConfig(deps, cell),
		Filters:         filters,
		Quarantine:      quarantine,
		Backend:         file.Store{Root: root},
	})
}

// gatewayListeners is the production wiring of both listeners onto one
// service (main.go).
type gatewayListeners struct {
	Service    *server.Server
	Quarantine queueQuarantine
	Socket     SocketServer
	Agent      GatewayAgent
}

func buildListeners(cfg Config, deps PreCheckDeps, gate *ProseGate, filer IssueFiler) (gatewayListeners, error) {
	if gate == nil {
		return gatewayListeners{}, deskkit.Refused("commsgw: the outbound prose gate is required (fail closed, never default-allow)")
	}
	q := queueQuarantine{root: cfg.QueueDir, filer: filer}
	svc, err := newService(cfg.QueueDir, cfg.Cell, deps, proseFilter{gate: gate}, q)
	if err != nil {
		return gatewayListeners{}, deskkit.Refused(fmt.Sprintf("commsgw: cannot construct the comms service: %v", err))
	}
	agent := GatewayAgent{Root: cfg.QueueDir, Cell: cfg.Cell, Deps: deps, Emitter: NoOpInboxEmitter{}, Filer: filer, Service: svc}
	sock := SocketServer{Root: cfg.QueueDir, Cell: cfg.Cell, Deps: deps, Emitter: agent.Emitter, Filer: filer, Gate: gate,
		LocalOnly: cfg.LocalOnly, Service: svc}
	return gatewayListeners{Service: svc, Quarantine: q, Socket: sock, Agent: agent}, nil
}
