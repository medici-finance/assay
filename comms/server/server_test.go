package server_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/comms/backend/file"
	"github.com/medici-finance/assay/comms/contract"
	"github.com/medici-finance/assay/comms/server"
)

// legacyAt is the clock the legacy fixtures were written at.
// testdata/legacy was written by the Assay desk tools' own queue code
// (tools/desk/internal/commsqueue) as it stood before this package existed,
// so its bytes are the persisted state an upgraded host finds on disk.
var legacyAt = time.Date(2026, 10, 13, 9, 0, 0, 0, time.UTC)

const legacyReason = "outbound prose gate: hold-for-human — message held for human review (payload digest sha256:0000)"

// vocab is the host fixture's closed vocabulary.
type vocab struct{}

func (vocab) KnownVerb(v string) bool  { return v == "status" || v == "handoff" }
func (vocab) KnownClass(c string) bool { return c == "routine" }

// authn accepts a local caller bound to cell-a and any authenticated peer.
type authn struct{}

func (authn) Authenticate(c server.Caller) error {
	if c.Ingress == server.IngressLocal && c.Cell != "cell-a" {
		return errors.New("local caller is not cell-a")
	}
	return nil
}

// authz admits within-cell lanes except to "janitor" and refuses the
// "sealed" mailbox role.
type authz struct{}

var (
	errLane   = errors.New("lane denied")
	errSealed = errors.New("mailbox sealed")
)

func (authz) AdmitLane(e *contract.Envelope) error {
	if e.To.Cell != e.Cell || e.To.Role == "janitor" {
		return errLane
	}
	return nil
}

func (authz) AuthorizeMailbox(_ server.Caller, _, role string) error {
	if role == "sealed" {
		return errSealed
	}
	return nil
}

type dedupe map[string]bool

func (d dedupe) Claim(id string) (bool, error) {
	if d[id] {
		return false, nil
	}
	d[id] = true
	return true, nil
}

// heldQueue is the fixture's quarantine port: the file backend's held mailbox.
type heldQueue struct{ root string }

func (h heldQueue) Quarantine(env contract.Envelope, reason string, now time.Time) error {
	return file.WriteHeld(h.root, env, reason, now)
}

// holdMarked holds any message whose payload carries "HOLD".
var holdMarked = server.FilterFunc(func(_ context.Context, e *contract.Envelope, _ time.Time) server.Decision {
	if bytes.Contains(e.Payload, []byte("HOLD")) {
		return server.Decision{Verdict: "hold", Reason: legacyReason}
	}
	return server.Decision{Deliver: true, Verdict: "clean"}
})

type host struct {
	root string
	priv ed25519.PrivateKey
	cfg  server.Config
}

// newHost builds an independent host fixture: every port is bound by this
// test, none by a production host.
func newHost(t *testing.T) *host {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	return &host{root: root, priv: priv, cfg: server.Config{
		AdmissionConfig: server.AdmissionConfig{
			Authenticator: authn{},
			Authorizer:    authz{},
			Vocabulary:    vocab{},
			Trust:         contract.Ed25519TrustStore{"cell-a": pub},
			Skew:          time.Minute,
			ReplayGuard:   contract.NewMemReplayGuardWithClock(func() time.Time { return legacyAt }),
			Dedupe:        dedupe{},
			RateLimit:     server.NewRateLimiter(100, time.Minute),
			Stop:          server.StopFunc(func() error { return nil }),
		},
		Filters:    map[server.Ingress]server.Filter{server.IngressLocal: holdMarked, server.IngressPeer: server.DeliverAll},
		Quarantine: heldQueue{root: root},
		Backend:    file.Store{Root: root},
	}}
}

func (h *host) server(t *testing.T) *server.Server {
	t.Helper()
	s, err := server.New(h.cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s
}

// legacyEnvelope is the envelope the legacy fixtures carry for id, signed
// here with the host key (the fixture's own signature bytes are placeholders).
func (h *host) envelope(t *testing.T, id, payload string, key ed25519.PrivateKey) []byte {
	t.Helper()
	a, err := contract.Mint("cell-a", "worker-desk", id, "nonce-"+id, legacyAt, 5*time.Minute, contract.Ed25519Signer{Key: key})
	if err != nil {
		t.Fatal(err)
	}
	e := contract.Envelope{Schema: contract.Schema, ID: id, Cell: "cell-a",
		From: contract.SenderID{Cell: "cell-a", Role: "worker-desk", App: "legacy-app", Session: "legacy-session"},
		To:   contract.Lane{Cell: "cell-a", Role: "the-desk"}, Verb: "status", Class: "routine",
		Refs: []string{"brief:legacy"}, Payload: json.RawMessage(payload), Sent: legacyAt, Sig: a}
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

var local = server.Caller{Ingress: server.IngressLocal, Cell: "cell-a", Authenticated: true}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o700)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, parts ...string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// withLegacySig rewrites the record at path with the legacy fixture's
// placeholder signature bytes, so a record written for a freshly signed
// envelope can be compared byte for byte with the legacy one.
func withLegacySig[T any](t *testing.T, path string, env func(*T) *contract.Envelope) []byte {
	t.Helper()
	var v T
	if err := json.Unmarshal(read(t, path), &v); err != nil {
		t.Fatal(err)
	}
	env(&v).Sig.Sig = []byte("legacy-signature-bytes")
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestServerCompatibilityFlow replays the legacy accepted/held/acked file
// state through the service and the file backend, then has an independently
// built host send, filter, poll and acknowledge, and checks every record it
// writes equals the legacy one byte for byte.
//
// regression: #6567
func TestServerCompatibilityFlow(t *testing.T) {
	legacy := filepath.Join("testdata", "legacy")

	t.Run("legacy state reads through the backend", func(t *testing.T) {
		h := newHost(t)
		copyTree(t, legacy, h.root)
		s := h.server(t)

		acc, err := file.ListAccepted(h.root)
		if err != nil || len(acc) != 1 || acc[0].Envelope.ID != "legacy-accepted" || !acc[0].AcceptedAt.Equal(legacyAt.Add(time.Second)) {
			t.Fatalf("legacy accepted record: %+v (%v)", acc, err)
		}
		held, err := file.ListHeld(h.root)
		if err != nil || len(held) != 1 || held[0].Reason != legacyReason {
			t.Fatalf("legacy held record: %+v (%v)", held, err)
		}
		notices, err := s.Poll(local, "cell-a", "the-desk")
		if err != nil || len(notices) != 1 || notices[0].ID != "legacy-pending" {
			t.Fatalf("poll must return only the unacked legacy notice: %+v (%v)", notices, err)
		}
		if ok, err := file.IsAcked(h.root, "cell-a", "the-desk", "legacy-acked"); err != nil || !ok {
			t.Fatalf("legacy acked notice must read as acked: %v %v", ok, err)
		}
		if err := s.Ack(local, "cell-a", "the-desk", "legacy-pending"); err != nil {
			t.Fatalf("ack legacy notice: %v", err)
		}
		if got, want := read(t, file.MailboxAckedDir(h.root, "cell-a", "the-desk"), "legacy-pending.json"),
			read(t, legacy, "mailbox", "cell-a", "the-desk", "legacy-pending.json"); !bytes.Equal(got, want) {
			t.Fatalf("ack must move the legacy bytes unchanged:\n%s\nwant\n%s", got, want)
		}
		if notices, _ := s.Poll(local, "cell-a", "the-desk"); len(notices) != 0 {
			t.Fatalf("acked notice still polled: %+v", notices)
		}
		var rec file.RefusalRecord
		line := bytes.TrimSpace(read(t, h.root, file.JournalName))
		if err := json.Unmarshal(line, &rec); err != nil || rec.Refusal != file.RefusalLaneDenied {
			t.Fatalf("legacy journal line: %+v (%v)", rec, err)
		}
		if again, _ := json.Marshal(rec); !bytes.Equal(again, line) {
			t.Fatalf("journal line does not round-trip:\n%s\nwant\n%s", again, line)
		}
	})

	t.Run("host fixture writes the legacy bytes", func(t *testing.T) {
		h := newHost(t)
		s := h.server(t)

		res, err := s.Send(context.Background(), local, h.envelope(t, "legacy-accepted", `{"note":"legacy fixture"}`, h.priv), legacyAt.Add(time.Second))
		if err != nil || res.Stage != contract.StageAccepted {
			t.Fatalf("send: %+v (%v)", res, err)
		}
		got := withLegacySig(t, filepath.Join(file.AcceptedDir(h.root), "legacy-accepted.json"), func(a *file.AcceptedItem) *contract.Envelope { return &a.Envelope })
		if want := read(t, legacy, "accepted", "legacy-accepted.json"); !bytes.Equal(got, want) {
			t.Fatalf("accepted record differs from legacy:\n%s\nwant\n%s", got, want)
		}

		// A filter that holds sends to the quarantine port; the held record
		// equals the legacy one.
		h2 := newHost(t)
		h2.cfg.Filters[server.IngressLocal] = server.FilterFunc(func(context.Context, *contract.Envelope, time.Time) server.Decision {
			return server.Decision{Verdict: "hold", Reason: legacyReason}
		})
		s2 := h2.server(t)
		res, err = s2.Send(context.Background(), local, h2.envelope(t, "legacy-held", `{"note":"legacy fixture"}`, h2.priv), legacyAt.Add(2*time.Second))
		if err != nil || res.Stage != contract.StageHeld || res.HoldErr != nil {
			t.Fatalf("filtered send must be held: %+v (%v)", res, err)
		}
		got = withLegacySig(t, filepath.Join(file.HeldDir(h2.root), "legacy-held.json"), func(a *file.HeldItem) *contract.Envelope { return &a.Envelope })
		if want := read(t, legacy, "held", "legacy-held.json"); !bytes.Equal(got, want) {
			t.Fatalf("held record differs from legacy:\n%s\nwant\n%s", got, want)
		}

		// Drain (the host's job) delivers; the service polls and acks.
		for _, id := range []string{"legacy-pending", "legacy-acked"} {
			n := file.Notice{ID: id, From: contract.SenderID{Cell: "cell-a", Role: "worker-desk"}, Verb: "status", Class: "routine",
				Payload: json.RawMessage(`{"note":"legacy fixture"}`), Sent: legacyAt}
			if err := file.DeliverToMailbox(h.root, "cell-a", "the-desk", n); err != nil {
				t.Fatal(err)
			}
		}
		notices, err := s.Poll(local, "cell-a", "the-desk")
		if err != nil || len(notices) != 2 {
			t.Fatalf("poll: %+v (%v)", notices, err)
		}
		if err := s.Ack(local, "cell-a", "the-desk", "legacy-acked"); err != nil {
			t.Fatalf("ack: %v", err)
		}
		if got, want := read(t, file.MailboxAckedDir(h.root, "cell-a", "the-desk"), "legacy-acked.json"),
			read(t, legacy, "mailbox", "cell-a", "the-desk", "acked", "legacy-acked.json"); !bytes.Equal(got, want) {
			t.Fatalf("acked record differs from legacy:\n%s\nwant\n%s", got, want)
		}
		if got, want := read(t, file.MailboxDir(h.root, "cell-a", "the-desk"), "legacy-pending.json"),
			read(t, legacy, "mailbox", "cell-a", "the-desk", "legacy-pending.json"); !bytes.Equal(got, want) {
			t.Fatalf("pending record differs from legacy:\n%s\nwant\n%s", got, want)
		}

		// A structurally valid but policy-forbidden message is refused and
		// writes nothing.
		raw := h.envelope(t, "to-janitor", `{}`, h.priv)
		raw = bytes.Replace(raw, []byte(`"role":"the-desk"`), []byte(`"role":"janitor"`), 1)
		if _, err := s.Send(context.Background(), local, raw, legacyAt); !errors.Is(err, errLane) {
			t.Fatalf("forbidden lane must be refused by the authorizer, got %v", err)
		}
		if acc, _ := file.ListAccepted(h.root); len(acc) != 1 {
			t.Fatalf("forbidden lane reached the accepted queue: %+v", acc)
		}
	})
}

// TestServerBypassRefused calls the service directly, with no CLI and no
// listener: a missing port, a forged identity, an unauthorized mailbox and a
// failing filter each refuse or hold.
//
// regression: #6567
func TestServerBypassRefused(t *testing.T) {
	ctx := context.Background()

	t.Run("missing port fails construction", func(t *testing.T) {
		drop := map[string]func(*server.Config){
			"authorizer":    func(c *server.Config) { c.Authorizer = nil },
			"authenticator": func(c *server.Config) { c.Authenticator = nil },
			"vocabulary":    func(c *server.Config) { c.Vocabulary = nil },
			"trust":         func(c *server.Config) { c.Trust = nil },
			"replay":        func(c *server.Config) { c.ReplayGuard = nil },
			"dedupe":        func(c *server.Config) { c.Dedupe = nil },
			"rate limit":    func(c *server.Config) { c.RateLimit = nil },
			"stop":          func(c *server.Config) { c.Stop = nil },
			"filters":       func(c *server.Config) { c.Filters = nil },
			"nil filter":    func(c *server.Config) { c.Filters[server.IngressPeer] = nil },
			"quarantine":    func(c *server.Config) { c.Quarantine = nil },
			"backend":       func(c *server.Config) { c.Backend = nil },
		}
		for name, f := range drop {
			h := newHost(t)
			f(&h.cfg)
			if s, err := server.New(h.cfg); err == nil || s != nil || !errors.Is(err, server.ErrMissingPort) {
				t.Errorf("%s: New must fail with ErrMissingPort, got %v", name, err)
			}
		}
		h := newHost(t)
		h.cfg.Authorizer = nil
		if _, err := server.NewAdmission(h.cfg.AdmissionConfig); !errors.Is(err, server.ErrMissingPort) {
			t.Errorf("NewAdmission without authorizer must fail, got %v", err)
		}
	})

	t.Run("forged identity is refused", func(t *testing.T) {
		h := newHost(t)
		s := h.server(t)
		_, rogue, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Send(ctx, local, h.envelope(t, "forged", `{}`, rogue), legacyAt); !errors.Is(err, server.ErrAssertionInvalid) {
			t.Fatalf("assertion under a key the trust store lacks must be refused, got %v", err)
		}
		raw := bytes.Replace(h.envelope(t, "spoofed", `{}`, h.priv), []byte(`"from":{"cell":"cell-a","role":"worker-desk"`), []byte(`"from":{"cell":"cell-a","role":"the-desk"`), 1)
		if _, err := s.Send(ctx, local, raw, legacyAt); !errors.Is(err, server.ErrAssertionInvalid) {
			t.Fatalf("declared sender differing from the assertion must be refused, got %v", err)
		}
		if _, err := s.Send(ctx, server.Caller{Ingress: server.IngressPeer}, h.envelope(t, "unauth", `{}`, h.priv), legacyAt); !errors.Is(err, server.ErrPeerUnauthenticated) {
			t.Fatalf("unauthenticated caller must be refused, got %v", err)
		}
		other := server.Caller{Ingress: server.IngressLocal, Cell: "cell-b", Authenticated: true}
		if _, err := s.Send(ctx, other, h.envelope(t, "wrong-cell", `{}`, h.priv), legacyAt); !errors.Is(err, server.ErrPeerUnauthenticated) {
			t.Fatalf("caller the authenticator rejects must be refused, got %v", err)
		}
		if _, err := s.Send(ctx, server.Caller{Ingress: "smuggled", Authenticated: true}, h.envelope(t, "unbound", `{}`, h.priv), legacyAt); !errors.Is(err, server.ErrIngressUnbound) {
			t.Fatalf("an ingress with no filter must be refused, got %v", err)
		}
		if acc, _ := file.ListAccepted(h.root); len(acc) != 0 {
			t.Fatalf("a refused send reached the accepted queue: %+v", acc)
		}
	})

	t.Run("unauthorized mailbox is refused", func(t *testing.T) {
		h := newHost(t)
		s := h.server(t)
		n := file.Notice{ID: "theirs", Verb: "status", Class: "routine", Sent: legacyAt}
		for _, box := range [][2]string{{"cell-b", "the-desk"}, {"cell-a", "sealed"}} {
			if err := file.DeliverToMailbox(h.root, box[0], box[1], n); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.Poll(local, "cell-b", "the-desk"); !errors.Is(err, server.ErrMailboxForeignCell) {
			t.Fatalf("poll of another cell's mailbox must be refused, got %v", err)
		}
		if err := s.Ack(local, "cell-b", "the-desk", "theirs"); !errors.Is(err, server.ErrMailboxForeignCell) {
			t.Fatalf("ack of another cell's mailbox must be refused, got %v", err)
		}
		peer := server.Caller{Ingress: server.IngressPeer, Authenticated: true}
		if _, err := s.Poll(peer, "cell-a", "the-desk"); !errors.Is(err, server.ErrMailboxForeignCell) {
			t.Fatalf("a caller bound to no cell must not poll, got %v", err)
		}
		if err := s.Ack(local, "cell-a", "sealed", "theirs"); !errors.Is(err, errSealed) {
			t.Fatalf("the authorizer must be able to refuse a mailbox, got %v", err)
		}
		if _, err := s.Poll(server.Caller{Ingress: server.IngressLocal, Cell: "cell-a"}, "cell-a", "the-desk"); !errors.Is(err, server.ErrPeerUnauthenticated) {
			t.Fatalf("an unauthenticated caller must not poll, got %v", err)
		}
		for _, box := range [][2]string{{"cell-b", "the-desk"}, {"cell-a", "sealed"}} {
			if ok, err := file.IsAcked(h.root, box[0], box[1], "theirs"); err != nil || ok {
				t.Fatalf("%v: refused ack still acknowledged: %v %v", box, ok, err)
			}
		}
	})

	t.Run("failing filter holds", func(t *testing.T) {
		h := newHost(t)
		h.cfg.Filters[server.IngressLocal] = server.FilterFunc(func(context.Context, *contract.Envelope, time.Time) server.Decision {
			return server.Decision{} // a filter that fails answers no deliver
		})
		s := h.server(t)
		res, err := s.Send(ctx, local, h.envelope(t, "unscreened", `{}`, h.priv), legacyAt)
		if err != nil || res.Stage != contract.StageHeld {
			t.Fatalf("a failing filter must hold, got %+v (%v)", res, err)
		}
		held, _ := file.ListHeld(h.root)
		if len(held) != 1 || !strings.Contains(held[0].Reason, "no reason given") {
			t.Fatalf("held record must exist with the default reason: %+v", held)
		}
		if acc, _ := file.ListAccepted(h.root); len(acc) != 0 {
			t.Fatalf("a held send reached the accepted queue: %+v", acc)
		}
	})
}
