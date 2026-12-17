package server

import (
	"errors"
	"fmt"
	"time"

	"github.com/medici-finance/assay/comms/backend/file"
	"github.com/medici-finance/assay/comms/contract"
)

// The drain is the consumer half of the service: it reads the accepted queue
// the Send path wrote and gives every message exactly one exit. A delivered
// message is placed in its addressee's mailbox, journalled and retired; a
// held message goes to the Quarantine port and is retired. The drain owns
// that order. The routing decision between the two exits is the host's
// policy adapter, not the drain's: the drain never decides whether a message
// is delivered.

// Drain refusals. Each is a distinct sentinel so a host can classify it.
var (
	// ErrMailboxUnreadable marks a delivery that could not read whether the
	// addressee already acknowledged the message.
	ErrMailboxUnreadable = errors.New("comms/server: addressee mailbox acknowledgement could not be read")
	// ErrMailboxWrite marks a delivery whose mailbox write failed.
	ErrMailboxWrite = errors.New("comms/server: addressee mailbox write failed")
)

// DrainBackend is the backend surface the drain reads and retires through.
type DrainBackend interface {
	ListAccepted() ([]file.AcceptedItem, error)
	IsAcked(cell, role, id string) (bool, error)
	DeliverToMailbox(cell, role string, n file.Notice) error
	AppendJournal(line string) error
	RemoveAccepted(id string) error
}

// DrainConfig is every port the drain needs.
type DrainConfig struct {
	// Stop is checked before every queue read.
	Stop Stop
	// Quarantine holds a message the host's policy did not deliver. It
	// returns nil once the message is held.
	Quarantine Quarantine
	Backend    DrainBackend
}

// Drain is the drain service.
type Drain struct {
	cfg DrainConfig
}

// NewDrain validates cfg; a nil port fails.
func NewDrain(cfg DrainConfig) (*Drain, error) {
	switch {
	case cfg.Stop == nil:
		return nil, missing("Stop", ErrKillSwitch)
	case cfg.Quarantine == nil:
		return nil, missing("Quarantine")
	case cfg.Backend == nil:
		return nil, missing("Backend")
	}
	return &Drain{cfg: cfg}, nil
}

// Select checks the stop port, then reads the accepted queue. An armed stop
// returns its error and reads nothing.
func (d *Drain) Select() ([]file.AcceptedItem, error) {
	if err := d.cfg.Stop.Check(); err != nil {
		return nil, err
	}
	return d.cfg.Backend.ListAccepted()
}

// NoticeOf is the mailbox notice for env, with class as the host routed it.
func NoticeOf(env contract.Envelope, class string) file.Notice {
	return file.Notice{ID: env.ID, From: env.From, Verb: env.Verb, Class: class, Payload: env.Payload, Sent: env.Sent}
}

// Deliver places env in its addressee's mailbox. It is idempotent: a retried
// delivery rewrites the same unacknowledged notice, and a notice the
// addressee already acknowledged is left acknowledged. A failure leaves the
// message queued; nothing is retired.
func (d *Drain) Deliver(env contract.Envelope, class string) error {
	acked, err := d.cfg.Backend.IsAcked(env.To.Cell, env.To.Role, env.ID)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrMailboxUnreadable, err)
	}
	if acked {
		return nil
	}
	if err := d.cfg.Backend.DeliverToMailbox(env.To.Cell, env.To.Role, NoticeOf(env, class)); err != nil {
		return fmt.Errorf("%w: %v", ErrMailboxWrite, err)
	}
	return nil
}

// LandedLine is the journal line for a landed message.
func LandedLine(env contract.Envelope, reason string, now time.Time) string {
	return fmt.Sprintf("%s landed id=%s from=%s/%s to=%s/%s verb=%s (%s, no session fired)",
		now.Format(time.RFC3339), env.ID, env.From.Cell, env.From.Role, env.To.Cell, env.To.Role, env.Verb, reason)
}

// Land journals a delivered message and retires it from the accepted queue.
// A journal failure retires nothing.
func (d *Drain) Land(env contract.Envelope, reason string, now time.Time) error {
	if err := d.cfg.Backend.AppendJournal(LandedLine(env, reason, now)); err != nil {
		return err
	}
	return d.cfg.Backend.RemoveAccepted(env.ID)
}

// Hold quarantines a message and retires it from the accepted queue. A
// quarantine failure retires nothing, so the message is never dropped.
func (d *Drain) Hold(env contract.Envelope, reason string, now time.Time) error {
	if err := d.cfg.Quarantine.Quarantine(env, reason, now); err != nil {
		return err
	}
	return d.cfg.Backend.RemoveAccepted(env.ID)
}

// DrainStore is the file backend bound to one queue root. It satisfies
// DrainBackend.
type DrainStore struct {
	file.Store
}

// ListAccepted implements DrainBackend.
func (s DrainStore) ListAccepted() ([]file.AcceptedItem, error) { return file.ListAccepted(s.Root) }

// IsAcked implements DrainBackend.
func (s DrainStore) IsAcked(cell, role, id string) (bool, error) {
	return file.IsAcked(s.Root, cell, role, id)
}

// DeliverToMailbox implements DrainBackend.
func (s DrainStore) DeliverToMailbox(cell, role string, n file.Notice) error {
	return file.DeliverToMailbox(s.Root, cell, role, n)
}

// AppendJournal implements DrainBackend.
func (s DrainStore) AppendJournal(line string) error { return file.AppendJournal(s.Root, line) }

// RemoveAccepted implements DrainBackend.
func (s DrainStore) RemoveAccepted(id string) error { return file.RemoveAccepted(s.Root, id) }
