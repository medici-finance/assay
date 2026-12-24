package comms

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Queue is the directory a gateway and its loop share: accepted/, held/, mailbox/<cell>/<role>/ and journal.log.
type Queue string

type AcceptedItem struct {
	Envelope   Envelope  `json:"envelope"`
	AcceptedAt time.Time `json:"acceptedAt"`
}

type HeldItem struct {
	Envelope Envelope  `json:"envelope"`
	Reason   string    `json:"reason"`
	HeldAt   time.Time `json:"heldAt"`
}

// Notice is what the addressee reads of a message.
type Notice struct {
	ID      string          `json:"id"`
	From    SenderID        `json:"from"`
	Verb    string          `json:"verb"`
	Class   string          `json:"class"`
	Payload json.RawMessage `json:"payload,omitempty"`
	Sent    time.Time       `json:"sent"`
}

func (q Queue) accepted() string { return filepath.Join(string(q), "accepted") }
func (q Queue) held() string     { return filepath.Join(string(q), "held") }
func (q Queue) Journal() string  { return filepath.Join(string(q), "journal.log") }

func (q Queue) mailbox(to Lane) string {
	return filepath.Join(string(q), "mailbox", segment(to.Cell), segment(to.Role))
}

func (q Queue) ackedFile(to Lane, id string) string {
	return filepath.Join(q.mailbox(to), "acked", segment(id)+".json")
}

// segment makes s one safe file name.
func segment(s string) string {
	if s == "" {
		return "_"
	}
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.", r) {
			return r
		}
		return '_'
	}, s)
}

func write(dir, id string, v any) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("commsqueue: cannot create %s: %w", dir, err)
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("commsqueue: cannot marshal %s/%s: %w", dir, id, err)
	}
	final := filepath.Join(dir, segment(id)+".json")
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return fmt.Errorf("commsqueue: cannot write %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, final); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("commsqueue: cannot rename %s -> %s: %w", tmp, final, err)
	}
	return nil
}

func list[T any](dir string) (out []T, err error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("commsqueue: cannot list %s: %w", dir, err)
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("commsqueue: cannot read %s/%s: %w", dir, e.Name(), err)
		}
		var v T
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, fmt.Errorf("commsqueue: %s/%s does not parse: %w", dir, e.Name(), oldNames(err))
		}
		out = append(out, v)
	}
	return out, nil
}

func (q Queue) Accept(e Envelope, now time.Time) error {
	return write(q.accepted(), e.ID, AcceptedItem{e, now})
}
func (q Queue) Accepted() ([]AcceptedItem, error) { return list[AcceptedItem](q.accepted()) }
func (q Queue) Held() ([]HeldItem, error)         { return list[HeldItem](q.held()) }
func (q Queue) Poll(box Lane) ([]Notice, error)   { return list[Notice](q.mailbox(box)) }
func (q Queue) Deliver(box Lane, n Notice) error  { return write(q.mailbox(box), n.ID, n) }

func (q Queue) RemoveAccepted(id string) error {
	p := filepath.Join(q.accepted(), segment(id)+".json")
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("commsqueue: cannot remove %s: %w", p, err)
	}
	return nil
}

func (q Queue) IsAcked(box Lane, id string) (bool, error) {
	_, err := os.Stat(q.ackedFile(box, id))
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("commsqueue: cannot stat acked notice %s (%s/%s): %w", id, box.Cell, box.Role, err)
	}
	return err == nil, nil
}

// Ack moves a notice to the mailbox's acked directory.
func (q Queue) Ack(box Lane, id string) error {
	src, dst := filepath.Join(q.mailbox(box), segment(id)+".json"), q.ackedFile(box, id)
	raw, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("commsqueue: ack %s: not in mailbox (%s/%s): %w", id, box.Cell, box.Role, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return fmt.Errorf("commsqueue: ack %s: cannot create acked dir: %w", id, err)
	}
	if err := os.WriteFile(dst, raw, 0o600); err != nil {
		return fmt.Errorf("commsqueue: ack %s: cannot write acked copy: %w", id, err)
	}
	if err := os.Remove(src); err != nil {
		return fmt.Errorf("commsqueue: ack %s: acked copy written but original not removed: %w", id, err)
	}
	return nil
}

func (q Queue) AppendJournal(line string) error {
	if err := os.MkdirAll(string(q), 0o700); err != nil {
		return fmt.Errorf("commsqueue: cannot create %s: %w", q, err)
	}
	f, err := os.OpenFile(q.Journal(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("commsqueue: cannot open %s/journal.log: %w", q, err)
	}
	_, err = f.WriteString(line + "\n")
	closed := f.Close()
	if err != nil {
		return fmt.Errorf("commsqueue: cannot append to %s/journal.log: %w", q, err)
	} else if closed != nil {
		return fmt.Errorf("commsqueue: cannot close %s/journal.log: %w", q, closed)
	}
	return nil
}
