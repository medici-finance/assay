package server_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/comms/backend/file"
	"github.com/medici-finance/assay/comms/contract"
	"github.com/medici-finance/assay/comms/server"
)

type holdFn func(env contract.Envelope, reason string, now time.Time) error

func (f holdFn) Quarantine(env contract.Envelope, reason string, now time.Time) error {
	return f(env, reason, now)
}

func drainEnv(id string) contract.Envelope {
	return contract.Envelope{Schema: contract.Schema, ID: id, Cell: "cell-a",
		From: contract.SenderID{Cell: "cell-a", Role: "worker-desk"},
		To:   contract.Lane{Cell: "cell-a", Role: "the-desk"}, Verb: "status", Class: "routine",
		Payload: json.RawMessage(`{"n":1}`), Sent: legacyAt}
}

// regression: #6567
// TestDrainExitsOnce drives the shared drain service over the file backend
// with no CLI and no loop: every port is required, an armed stop reads
// nothing, a delivered message is mailboxed, journalled and retired, an
// acknowledged notice is not resurrected, and a quarantine failure retires
// nothing.
func TestDrainExitsOnce(t *testing.T) {
	root := t.TempDir()
	store := server.DrainStore{Store: file.Store{Root: root}}
	var held []string
	var holdErr error
	q := holdFn(func(env contract.Envelope, reason string, now time.Time) error {
		if holdErr != nil {
			return holdErr
		}
		held = append(held, env.ID)
		return file.WriteHeld(root, env, reason, now)
	})
	var stopErr error
	stop := server.StopFunc(func() error { return stopErr })

	for name, cfg := range map[string]server.DrainConfig{
		"Stop":       {Quarantine: q, Backend: store},
		"Quarantine": {Stop: stop, Backend: store},
		"Backend":    {Stop: stop, Quarantine: q},
	} {
		if _, err := server.NewDrain(cfg); !errors.Is(err, server.ErrMissingPort) {
			t.Fatalf("NewDrain without %s = %v, want ErrMissingPort", name, err)
		}
	}
	d, err := server.NewDrain(server.DrainConfig{Stop: stop, Quarantine: q, Backend: store})
	if err != nil {
		t.Fatal(err)
	}

	now := legacyAt.Add(time.Minute)
	for _, id := range []string{"m-land", "m-hold"} {
		if err := file.WriteAccepted(root, drainEnv(id), now); err != nil {
			t.Fatal(err)
		}
	}

	stopErr = errors.New("stop armed")
	if items, err := d.Select(); err == nil || items != nil {
		t.Fatalf("Select with an armed stop = %v, %v; want the stop error and no read", items, err)
	}
	stopErr = nil
	items, err := d.Select()
	if err != nil || len(items) != 2 {
		t.Fatalf("Select = %d items, %v; want 2", len(items), err)
	}

	land := drainEnv("m-land")
	if err := d.Deliver(land, "routine"); err != nil {
		t.Fatal(err)
	}
	if err := d.Land(land, "router action=report", now); err != nil {
		t.Fatal(err)
	}
	notices, err := file.PollMailbox(root, "cell-a", "the-desk")
	if err != nil || len(notices) != 1 || notices[0].ID != "m-land" {
		t.Fatalf("mailbox after delivery = %+v, %v; want m-land", notices, err)
	}
	journal, err := os.ReadFile(filepath.Join(root, "journal.log"))
	if err != nil || !strings.Contains(string(journal), server.LandedLine(land, "router action=report", now)) {
		t.Fatalf("journal = %q, %v; want the landed line", journal, err)
	}

	if err := file.AckMailbox(root, "cell-a", "the-desk", "m-land"); err != nil {
		t.Fatal(err)
	}
	if err := d.Deliver(land, "routine"); err != nil {
		t.Fatal(err)
	}
	if notices, _ := file.PollMailbox(root, "cell-a", "the-desk"); len(notices) != 0 {
		t.Fatalf("an acknowledged notice was delivered again: %+v", notices)
	}

	hold := drainEnv("m-hold")
	holdErr = errors.New("held-mailbox write failed")
	if err := d.Hold(hold, "router action=quarantine", now); err == nil {
		t.Fatal("Hold returned nil after the quarantine port failed")
	}
	if items, _ := d.Select(); len(items) != 1 || items[0].Envelope.ID != "m-hold" {
		t.Fatalf("a failed hold retired the message: queue = %+v", items)
	}
	holdErr = nil
	if err := d.Hold(hold, "router action=quarantine", now); err != nil {
		t.Fatal(err)
	}
	if items, _ := d.Select(); len(items) != 0 {
		t.Fatalf("queue after both exits = %+v, want empty", items)
	}
	if len(held) != 1 || held[0] != "m-hold" {
		t.Fatalf("held = %v, want [m-hold]", held)
	}
}
