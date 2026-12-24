package comms

import (
	"encoding/json"
	"fmt"
	"time"
)

// JournalRefused is the kind of a refusal's line in the journal.
const JournalRefused = "refused"

// RefusalKinds are the reasons a refusal may name.
var RefusalKinds = []string{
	"peer-unauthenticated", "carrier-malformed", "envelope-parse", "unknown-cell", "bad-signature", "expired", "not-yet-valid",
	"replay", "identity-mismatch", "assertion-invalid", "lane-denied", "cross-cell-pair", "cross-cell-verb", "duplicate",
	"budget-exhausted", "rate-limiter-unconfigured", "kill-switch", "other",
}

func KnownRefusal(kind string) bool { return in(kind, RefusalKinds) }

type RefusalRecord struct {
	Time      time.Time `json:"time"`
	Kind      string    `json:"kind"`
	ID        string    `json:"id"`
	Cell      string    `json:"cell,omitempty"`
	Refusal   string    `json:"refusal"`
	From      SenderID  `json:"from,omitempty"`
	To        Lane      `json:"to,omitempty"`
	Verb      string    `json:"verb,omitempty"`
	RawDigest string    `json:"rawDigest,omitempty"`
}

func (q Queue) AppendRefusal(r RefusalRecord) error {
	if !KnownRefusal(r.Refusal) {
		return fmt.Errorf("commsqueue: refusal kind %q is not in the closed vocabulary", r.Refusal)
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("commsqueue: cannot marshal refusal record %s: %w", r.ID, err)
	}
	return q.AppendJournal(string(raw))
}
