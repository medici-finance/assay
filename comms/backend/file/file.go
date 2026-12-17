// Package file is the file-system backend for the comms server: the durable
// on-disk queue a gateway writes and a drain consumer reads and retires. The
// gateway and the drain are separate processes, so they agree on disk, never
// over an in-process channel, and this package is the one place that disk
// shape is defined.
//
// Every record here is byte-compatible with the queue the Assay desk tools wrote
// before this package existed (they now use it through aliases): the same paths
// under the queue root, the same JSON field names and indentation, the same
// modes (directories 0700, files 0600) and the same segment sanitizer.
//
//	accepted/<id>.json                    AcceptedItem
//	held/<id>.json                        HeldItem
//	mailbox/<cell>/<role>/<id>.json       Notice
//	mailbox/<cell>/<role>/acked/<id>.json Notice (acknowledged: copy, then remove)
//	journal.log                           append-only lines
//
// Every write is atomic: build the full bytes, write a sibling temp file, then
// rename into place, so a reader never observes a partial file. Error texts keep
// their historical "commsqueue:" prefix because they reach the socket wire.
//
// The package reads no environment, no credential and no network: a host hands
// it a queue root. Store adapts the package functions to the server's Backend
// port.
package file

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/medici-finance/assay/comms/contract"
)

// AcceptedItem is one message durably queued for the drain to land.
type AcceptedItem struct {
	Envelope   contract.Envelope `json:"envelope"`
	AcceptedAt time.Time         `json:"acceptedAt"`
}

// HeldItem is one quarantined message: held for a human, never dropped.
type HeldItem struct {
	Envelope contract.Envelope `json:"envelope"`
	Reason   string            `json:"reason"`
	HeldAt   time.Time         `json:"heldAt"`
}

// Notice is one message a role's mailbox holds. It is the wire shape a poll
// returns, field for field.
type Notice struct {
	ID      string            `json:"id"`
	From    contract.SenderID `json:"from"`
	Verb    string            `json:"verb"`
	Class   string            `json:"class"`
	Payload json.RawMessage   `json:"payload,omitempty"`
	Sent    time.Time         `json:"sent"`
}

// JournalName is the append-only journal file under the queue root.
const JournalName = "journal.log"

// AcceptedDir is the accepted-queue directory under root.
func AcceptedDir(root string) string { return filepath.Join(root, "accepted") }

// HeldDir is the held (quarantine) directory under root.
func HeldDir(root string) string { return filepath.Join(root, "held") }

// MailboxDir is (cell, role)'s mailbox directory under root.
func MailboxDir(root, cell, role string) string {
	return filepath.Join(root, "mailbox", SafeSeg(cell), SafeSeg(role))
}

// MailboxAckedDir is the acknowledged partition of (cell, role)'s mailbox.
func MailboxAckedDir(root, cell, role string) string {
	return filepath.Join(MailboxDir(root, cell, role), "acked")
}

// SafeSeg keeps a cell, role or id name to a single path segment, so a hostile
// or malformed field can never escape the queue root. Any rune outside
// [A-Za-z0-9._-] becomes '_'; an empty name becomes "_".
func SafeSeg(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			out = append(out, r)
		default:
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "_"
	}
	return string(out)
}

func atomicWriteJSON(dir, name string, v any) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("commsqueue: cannot create %s: %w", dir, err)
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("commsqueue: cannot marshal %s/%s: %w", dir, name, err)
	}
	final := filepath.Join(dir, SafeSeg(name)+".json")
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("commsqueue: cannot write %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("commsqueue: cannot rename %s -> %s: %w", tmp, final, err)
	}
	return nil
}

// WriteAccepted durably queues env for the drain.
func WriteAccepted(root string, env contract.Envelope, now time.Time) error {
	return atomicWriteJSON(AcceptedDir(root), env.ID, AcceptedItem{Envelope: env, AcceptedAt: now})
}

// ListAccepted reads every queued item, sorted by id. A missing accepted/
// directory is an empty queue, not an error.
func ListAccepted(root string) ([]AcceptedItem, error) {
	return listJSON[AcceptedItem](AcceptedDir(root))
}

// RemoveAccepted removes a landed item from the accepted queue.
func RemoveAccepted(root, id string) error {
	return removeJSON(AcceptedDir(root), id)
}

// WriteHeld durably quarantines env. A second hold of the same id updates the
// reason and time in place; the message is held either way.
func WriteHeld(root string, env contract.Envelope, reason string, now time.Time) error {
	return atomicWriteJSON(HeldDir(root), env.ID, HeldItem{Envelope: env, Reason: reason, HeldAt: now})
}

// ListHeld reads every quarantined item, sorted by id.
func ListHeld(root string) ([]HeldItem, error) {
	return listJSON[HeldItem](HeldDir(root))
}

// DeliverToMailbox places notice in (cell, role)'s mailbox for poll and ack.
func DeliverToMailbox(root, cell, role string, notice Notice) error {
	return atomicWriteJSON(MailboxDir(root, cell, role), notice.ID, notice)
}

// PollMailbox returns every unacknowledged notice in (cell, role)'s mailbox,
// sorted by id.
func PollMailbox(root, cell, role string) ([]Notice, error) {
	return listJSON[Notice](MailboxDir(root, cell, role))
}

// IsAcked reports whether id sits in (cell, role)'s acknowledged partition. A
// missing partition is "not acked".
func IsAcked(root, cell, role, id string) (bool, error) {
	_, err := os.Stat(filepath.Join(MailboxAckedDir(root, cell, role), SafeSeg(id)+".json"))
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, fmt.Errorf("commsqueue: cannot stat acked notice %s (%s/%s): %w", id, cell, role, err)
}

// AckMailbox moves id from (cell, role)'s mailbox to its acknowledged
// partition. Acknowledgement copies then removes; it never deletes.
func AckMailbox(root, cell, role, id string) error {
	dir := MailboxDir(root, cell, role)
	src := filepath.Join(dir, SafeSeg(id)+".json")
	raw, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("commsqueue: ack %s: not in mailbox (%s/%s): %w", id, cell, role, err)
	}
	ackedDir := MailboxAckedDir(root, cell, role)
	if err := os.MkdirAll(ackedDir, 0o700); err != nil {
		return fmt.Errorf("commsqueue: ack %s: cannot create acked dir: %w", id, err)
	}
	dst := filepath.Join(ackedDir, SafeSeg(id)+".json")
	if err := os.WriteFile(dst, raw, 0o600); err != nil {
		return fmt.Errorf("commsqueue: ack %s: cannot write acked copy: %w", id, err)
	}
	if err := os.Remove(src); err != nil {
		return fmt.Errorf("commsqueue: ack %s: acked copy written but original not removed: %w", id, err)
	}
	return nil
}

// AppendJournal appends one line to the queue's append-only journal. It never
// truncates or rewrites prior lines.
func AppendJournal(root, line string) error {
	return appendLine(root, JournalName, line)
}

// listJSON reads every *.json file directly under dir (never recursing into a
// subdirectory such as a mailbox's acked/), sorted by filename. A missing dir
// is an empty, nil-error result.
func listJSON[T any](dir string) ([]T, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("commsqueue: cannot list %s: %w", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	out := make([]T, 0, len(names))
	for _, n := range names {
		raw, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			return nil, fmt.Errorf("commsqueue: cannot read %s/%s: %w", dir, n, err)
		}
		var v T
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("commsqueue: %s/%s does not parse: %w", dir, n, err)
		}
		out = append(out, v)
	}
	return out, nil
}

func removeJSON(dir, id string) error {
	p := filepath.Join(dir, SafeSeg(id)+".json")
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("commsqueue: cannot remove %s: %w", p, err)
	}
	return nil
}

// appendLine appends one line plus a newline to root/name with an O_APPEND
// write, so two writers never race a truncate.
func appendLine(root, name, line string) error {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("commsqueue: cannot create %s: %w", root, err)
	}
	f, err := os.OpenFile(filepath.Join(root, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("commsqueue: cannot open %s/%s: %w", root, name, err)
	}
	if _, err := f.WriteString(line + "\n"); err != nil {
		_ = f.Close()
		return fmt.Errorf("commsqueue: cannot append to %s/%s: %w", root, name, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("commsqueue: cannot close %s/%s: %w", root, name, err)
	}
	return nil
}

// Store is the file backend bound to one queue root. It satisfies the comms
// server's Backend port.
type Store struct {
	Root string
}

// WriteAccepted implements the server's Backend port.
func (s Store) WriteAccepted(env contract.Envelope, now time.Time) error {
	return WriteAccepted(s.Root, env, now)
}

// PollMailbox implements the server's Backend port.
func (s Store) PollMailbox(cell, role string) ([]Notice, error) {
	return PollMailbox(s.Root, cell, role)
}

// AckMailbox implements the server's Backend port.
func (s Store) AckMailbox(cell, role, id string) error {
	return AckMailbox(s.Root, cell, role, id)
}
