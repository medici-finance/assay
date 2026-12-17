package main

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/medici-finance/assay/tools/desk/internal/commsqueue"
)

// TestGatewayListenersShareServicePath: the production wiring mounts the
// local socket and the A2A listener on ONE comms service, both reach its Send,
// and the quarantine-filing port is the Assay deskfile adapter, not anything
// in the public module.
//
// regression: #6567
func TestGatewayListenersShareServicePath(t *testing.T) {
	bypassHome(t)
	g := newBypassGateway(t)
	cfg := Config{Cell: "cell-a", QueueDir: g.root}

	prod, err := buildListeners(cfg, g.f.deps, g.gate, gatewayFiler(cfg))
	if err != nil {
		t.Fatalf("buildListeners: %v", err)
	}
	if prod.Service == nil || prod.Socket.Service != prod.Service || prod.Agent.Service != prod.Service {
		t.Fatalf("listeners must share one service: socket %p, agent %p, built %p",
			prod.Socket.Service, prod.Agent.Service, prod.Service)
	}
	if _, ok := prod.Quarantine.filer.(DeskfileIssueFiler); !ok {
		t.Fatalf("quarantine port must file through the Assay deskfile adapter, got %T", prod.Quarantine.filer)
	}
	if _, err := buildListeners(cfg, g.f.deps, nil, gatewayFiler(cfg)); err == nil {
		t.Fatal("a gateway without its prose gate must refuse to start")
	}

	// Drive both listeners of one wiring (a capturing filer, so nothing shells
	// out) and read the shared queue.
	ls, err := buildListeners(cfg, g.f.deps, g.gate, g.filer)
	if err != nil {
		t.Fatalf("buildListeners: %v", err)
	}
	now := func() time.Time { return g.f.now }
	sock, agent := ls.Socket, ls.Agent
	sock.Now, agent.Now = now, now

	if r := sock.handleSubmit(gwRequest{Op: "submit", Message: addPayload(t, g.f.envelope(t, "share-local", nil))}); r.Receipt == nil || !r.Receipt.Accepted {
		t.Fatalf("socket send must be accepted, got %+v", r)
	}
	if got := g.spy.calls; got != 1 {
		t.Fatalf("the local ingress must screen through the prose gate once, consulted %d times", got)
	}
	ec := &a2asrv.ExecutorContext{Message: a2a.NewMessage(a2a.MessageRoleUser, a2a.NewRawPart(addPayload(t, g.f.envelope(t, "share-peer", nil))))}
	for ev, err := range agent.Execute(t.Context(), ec) {
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		var r wireReply
		if err := json.Unmarshal(ev.(*a2a.Message).Parts[0].Raw(), &r); err != nil || !r.Accepted {
			t.Fatalf("A2A send must be accepted, got %+v (%v)", r, err)
		}
	}
	if got := g.spy.calls; got != 1 {
		t.Fatalf("the peer ingress is screened at drain, not by the prose gate; consulted %d times", got)
	}
	items, err := commsqueue.ListAccepted(g.root)
	if err != nil || len(items) != 2 {
		t.Fatalf("both listeners must write the one accepted queue, got %d items (%v)", len(items), err)
	}

	// A non-clean verdict on the local ingress goes to the quarantine port.
	g.spy.answer = string(VerdictHoldForHuman)
	if r := sock.handleSubmit(gwRequest{Op: "submit", Message: addPayload(t, g.f.envelope(t, "share-held", nil))}); r.Receipt == nil || r.Receipt.Accepted {
		t.Fatalf("a held send must not be accepted, got %+v", r)
	}
	held, err := commsqueue.ListHeld(g.root)
	if err != nil || len(held) != 1 || held[0].Envelope.ID != "share-held" {
		t.Fatalf("held send must land in the held mailbox, got %+v (%v)", held, err)
	}
	if len(g.filer.filed) != 1 || g.filer.filed[0].env.ID != "share-held" {
		t.Fatalf("held send must be filed through the host filer, got %+v", g.filer.filed)
	}
}
