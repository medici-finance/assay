package main

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/medici-finance/assay/comms/backend/file"
	"github.com/medici-finance/assay/comms/contract"
	"github.com/medici-finance/assay/comms/server"
)

// TestHoldFailureIsReported: when the prose gate holds a message and the held
// mailbox cannot store it, the sender's receipt says so. A stored hold still
// reads as held, also when only its issue failed to file.
//
// regression: #10207
func TestHoldFailureIsReported(t *testing.T) {
	const heldText = "held for human review"
	cases := []struct {
		name    string
		broken  bool
		fileErr error
	}{
		{name: "stored"},
		{name: "stored, issue not filed", fileErr: errors.New("deskfile unavailable")},
		{name: "not stored", broken: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := newBypassGateway(t)
			g.spy.answer = string(VerdictHoldForHuman)
			if c.fileErr != nil {
				g.gate.Filer = failingFiler{c.fileErr}
			}
			if c.broken {
				breakHeld(t, g.root)
			}
			r := g.server().handleSubmit(gwRequest{Op: "submit", Message: addPayload(t, g.f.envelope(t, "hold-1", nil))}).Receipt
			if r == nil || r.Accepted || r.ID != "hold-1" {
				t.Fatalf("a held send must not be accepted, got %+v", r)
			}
			if got := strings.Contains(r.Detail, heldText); got == c.broken {
				t.Fatalf("receipt says held = %v, want %v: %q", got, !c.broken, r.Detail)
			}
			if got := strings.Contains(r.Detail, "could not be stored"); got != c.broken {
				t.Fatalf("receipt reports a failed hold = %v, want %v: %q", got, c.broken, r.Detail)
			}
			if ids := acceptedIDs(t, g.root); len(ids) != 0 {
				t.Fatalf("a held send reached the accepted queue: %v", ids)
			}
		})
	}
}

// TestPeerHoldFailureIsReported: a peer send is never held today
// (server.DeliverAll). If a filter ever holds one, a failed hold is in the
// error the peer listener reports.
//
// regression: #10207
func TestPeerHoldFailureIsReported(t *testing.T) {
	g := newBypassGateway(t)
	breakHeld(t, g.root)
	cfg := server.Config{
		AdmissionConfig: admissionConfig(g.f.deps, "cell-a"),
		Filters:         map[server.Ingress]server.Filter{server.IngressPeer: holdAll},
		Quarantine:      queueQuarantine{root: g.root, filer: g.filer},
		Backend:         file.Store{Root: g.root},
	}
	svc, err := server.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	agent := GatewayAgent{Root: g.root, Cell: "cell-a", Service: svc}
	_, err = agent.send(t.Context(), addPayload(t, g.f.envelope(t, "hold-peer", nil)), g.f.now)
	if err == nil || !strings.Contains(err.Error(), "could not be stored") {
		t.Fatalf("a failed hold must be reported, got %v", err)
	}
}

// failingFiler never files the issue.
type failingFiler struct{ err error }

func (f failingFiler) File(contract.Envelope, string) error { return f.err }

// breakHeld puts a regular file where the held directory belongs, so every
// held write fails.
func breakHeld(t *testing.T, root string) {
	t.Helper()
	if err := os.WriteFile(file.HeldDir(root), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}
