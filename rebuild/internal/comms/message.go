// Package comms holds the messages that desks and cells send each other: the envelope and its signature, who may send what
// to whom, the queue files under one root, the local transport and the contained reader that judges a message's text.
package comms

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	Schema           = "cellmsg-v1"
	MaxEnvelopeBytes = 64 * 1024
	maxPayloadBytes  = 16 * 1024
	maxFieldBytes    = 256
	maxRefs          = 32
)

var (
	errOversize     = errors.New("comms: envelope exceeds a size cap")
	errMalformed    = errors.New("comms: payload does not parse as cellmsg-v1")
	errBadSchema    = errors.New("comms: unrecognised envelope schema")
	errAbsentTriple = errors.New("comms: envelope is missing part of the required {from, to, verb} triple")
	errUnknownVerb  = errors.New("comms: verb is not in the lane-ACL vocabulary")
	errUnknownClass = errors.New("comms: class is not a recognised handling class")
)

type SenderID struct {
	Cell    string `json:"cell"`
	Role    string `json:"role"`
	App     string `json:"app,omitempty"`
	Session string `json:"session,omitempty"`
}

type Lane struct {
	Cell string `json:"cell"`
	Role string `json:"role"`
}

type Envelope struct {
	Schema  string          `json:"schema"`
	ID      string          `json:"id"`
	Cell    string          `json:"cell"`
	From    SenderID        `json:"from"`
	To      Lane            `json:"to"`
	Verb    string          `json:"verb"`
	Class   string          `json:"class"`
	Refs    []string        `json:"refs,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
	Sent    time.Time       `json:"sent"`
	Sig     Assertion       `json:"sig"`
}

// Classes are the ways a message may ask to be handled.
var Classes = []string{"routine", "sensitive"}

// oldNames keeps the packages that decoder errors have always named.
func oldNames(err error) error {
	return kit.OldNames(err, "comms.SenderID", "contract.SenderID", "comms.Lane", "contract.Lane",
		"comms.Envelope", "contract.Envelope", "comms.Assertion", "contract.Assertion",
		"comms.AcceptedItem", "file.AcceptedItem", "comms.HeldItem", "file.HeldItem", "comms.Notice", "file.Notice")
}

// Parse reads one envelope and refuses anything outside the size caps and the known verbs and classes.
func Parse(raw []byte) (*Envelope, error) {
	if len(raw) > MaxEnvelopeBytes {
		return nil, fmt.Errorf("%w: payload is %d bytes, cap is %d", errOversize, len(raw), MaxEnvelopeBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var e Envelope
	if err := dec.Decode(&e); err != nil {
		return nil, fmt.Errorf("%w: %v", errMalformed, oldNames(err))
	}
	if dec.More() {
		return nil, fmt.Errorf("%w: trailing content after the envelope", errMalformed)
	}
	if e.Schema != Schema {
		return nil, fmt.Errorf("%w: %q is not the %q this reader accepts", errBadSchema, e.Schema, Schema)
	}
	for _, f := range []struct {
		empty bool
		name  string
	}{
		{e.From.Cell == "" || e.From.Role == "", "from.{cell,role}"},
		{e.To.Cell == "" || e.To.Role == "", "to.{cell,role}"},
		{e.Verb == "", "verb"},
		{e.ID == "", "id"},
	} {
		if f.empty {
			return nil, fmt.Errorf("%w: %s is empty", errAbsentTriple, f.name)
		}
	}
	if err := e.capped(); err != nil {
		return nil, err
	}
	if !in(e.Verb, withinVerbs) && !in(e.Verb, CrossVerbs) {
		return nil, fmt.Errorf("%w: %q", errUnknownVerb, e.Verb)
	}
	if e.Class != "" && !in(e.Class, Classes) {
		return nil, fmt.Errorf("%w: %q", errUnknownClass, e.Class)
	}
	return &e, nil
}

func (e *Envelope) capped() error {
	for _, f := range [][2]string{
		{"id", e.ID}, {"cell", e.Cell}, {"from.cell", e.From.Cell}, {"from.role", e.From.Role}, {"from.app", e.From.App},
		{"from.session", e.From.Session}, {"to.cell", e.To.Cell}, {"to.role", e.To.Role}, {"verb", e.Verb}, {"class", e.Class},
	} {
		if len(f[1]) > maxFieldBytes {
			return fmt.Errorf("%w: field %s is %d bytes, cap is %d", errOversize, f[0], len(f[1]), maxFieldBytes)
		}
	}
	if len(e.Refs) > maxRefs {
		return fmt.Errorf("%w: %d refs, cap is %d", errOversize, len(e.Refs), maxRefs)
	}
	for i, r := range e.Refs {
		if len(r) > maxFieldBytes {
			return fmt.Errorf("%w: refs[%d] is %d bytes, cap is %d", errOversize, i, len(r), maxFieldBytes)
		}
	}
	if len(e.Payload) > maxPayloadBytes {
		return fmt.Errorf("%w: payload is %d bytes, cap is %d", errOversize, len(e.Payload), maxPayloadBytes)
	}
	return nil
}

// Summary is the one line a decider and the journal see of a message.
func (e *Envelope) Summary() string {
	return fmt.Sprintf("%s/%s -> %s/%s verb=%s class=%s", e.From.Cell, e.From.Role, e.To.Cell, e.To.Role, e.Verb, e.Class)
}
