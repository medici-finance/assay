// Package issueflow judges the record a role leaves when it triages an issue or an intake entry.
package issueflow

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Schema names the record below, which is a judgment and never a permission.
const Schema = "intake-handoff-v1"

const (
	NeedsScoping = "needs-scoping"
	Repair       = "repair"
	External     = "external-prerequisite"
	Duplicate    = "duplicate"
)

type Handoff struct {
	Schema         string        `json:"schema"`
	Item           string        `json:"item"`
	Opened         string        `json:"opened"`
	Revision       int           `json:"revision"`
	DecidingRole   string        `json:"deciding_role"`
	Disposition    string        `json:"disposition"`
	Delivered      bool          `json:"delivered"`
	Route          string        `json:"route"`
	Successor      string        `json:"successor"`
	AuthorTier     string        `json:"author_tier"`
	ExternalRole   string        `json:"external_role"`
	RequiredAction string        `json:"required_action"`
	WakeCondition  string        `json:"wake_condition"`
	Evidence       string        `json:"evidence"`
	Verification   *Verification `json:"verification"`
}

// VerificationSchema names the record of one failed verification.
const VerificationSchema = "verification-handoff-v1"

type Verification struct {
	Schema         string    `json:"schema"`
	Source         Source    `json:"source"`
	Disposition    string    `json:"disposition"`
	DecidingRole   string    `json:"deciding_role"`
	Successor      string    `json:"successor"`
	ExternalRole   string    `json:"external_role"`
	RequiredAction string    `json:"required_action"`
	ObservedAt     time.Time `json:"observed_at"`
	FreshUntil     time.Time `json:"fresh_until"`
}

type Source struct {
	Repo           string `json:"repo"`
	Brief          string `json:"brief"`
	SourceVersion  string `json:"source_version"`
	SourceRevision string `json:"source_revision"`
	ReceiptID      string `json:"receipt_id"`
	CaseID         string `json:"case_id"`
	Rows           []int  `json:"rows"`
	BlockerRef     string `json:"blocker_ref"`
}

// Decode refuses a key it does not know, spelt exactly, a key given twice, and anything after the value.
func Decode(raw []byte) (h Handoff, err error) {
	if err := exactKeys(json.NewDecoder(bytes.NewReader(raw))); err != nil {
		return h, fmt.Errorf("strict decode: %w", err)
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&h); err != nil {
		return h, fmt.Errorf("strict decode: %w", err)
	}
	if _, err := d.Token(); err != io.EOF {
		return h, errors.New("strict decode: trailing data after the value")
	}
	if h.Schema != Schema {
		return h, fmt.Errorf("unsupported intake handoff schema %q", h.Schema)
	}
	return h, nil
}

func exactKeys(d *json.Decoder) error {
	t, err := d.Token()
	open, nested := t.(json.Delim)
	if err != nil || !nested {
		return err
	}
	seen := map[string]bool{}
	for d.More() {
		if open == '{' {
			t, err := d.Token()
			key, _ := t.(string)
			if err != nil {
				return err
			}
			if seen[key] || strings.Trim(key, "abcdefghijklmnopqrstuvwxyz_") != "" {
				return fmt.Errorf("key %q is repeated or not a field of this object", key)
			}
			seen[key] = true
		}
		if err := exactKeys(d); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

// Read decodes the record in the file called name beside another file, and nowhere else.
func Read(beside, name string) (h Handoff, err error) {
	if name == "" || filepath.Base(name) != name || !strings.HasSuffix(name, ".json") {
		return h, errors.New("missing or invalid handoff filename")
	}
	dir, err := os.OpenRoot(filepath.Dir(beside))
	if err != nil {
		return h, err
	}
	defer dir.Close()
	raw, err := dir.ReadFile(name)
	if err != nil {
		return h, err
	}
	return Decode(raw)
}

// Labels are what the labels of an issue say about who it is for.
type Labels struct {
	Role    string // the desk role a "to:" label names
	Unknown bool   // the "to:" labels are empty or disagree
	Decision, Help,
	Excluded bool
}

func ReadLabels(labels []string, excluded func(string) bool) (l Labels) {
	for _, name := range labels {
		name = strings.ToLower(strings.TrimSpace(name))
		l.Excluded = l.Excluded || excluded(name)
		l.Decision = l.Decision || name == "needs-decision" || name == "question"
		l.Help = l.Help || name == "help wanted"
		if role, ok := strings.CutPrefix(name, "to:"); ok && !l.Unknown {
			role = strings.TrimSpace(role)
			l.Unknown = role == "" || l.Role != "" && l.Role != role
			l.Role = role
		}
	}
	if l.Unknown {
		l.Role = ""
	}
	return l
}

func (l Labels) free() bool { return !l.Excluded && !l.Decision && !l.Help && l.Role == "" && !l.Unknown }

type Assessment struct {
	State  string // classification-needed, held, successor-owed, observed or external-wait
	Reason string
	Direct bool // the item itself is what gets repaired
}

// Settled is whether ordinary work may take the item up.
func (a Assessment) Settled() bool { return a.State == "observed" && a.Direct }

const (
	unclassified = "classification-needed"
	owed         = "successor-owed"
)

var (
	roles         = strings.Fields("the-desk worker-desk review-desk pr-review-desk verify-desk intake-desk driver")
	externalRoles = strings.Fields("human operator brief-author verifier")
	successorRe   = regexp.MustCompile(`^(?:[a-z0-9][a-z0-9-]*/[0-9]+|(?:[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)?#[1-9][0-9]*)$`)
)

func blank(s string) bool { return strings.TrimSpace(s) == "" }

// Assess says how far the judgment takes the item. complete is whether the whole record could be read.
func (h Handoff) Assess(item, opened string, labels Labels, complete bool) Assessment {
	_, badTime := time.Parse(time.RFC3339, h.Opened)
	is := func(state, why string) Assessment { return Assessment{State: state, Reason: why} }
	switch {
	case h.Schema != Schema || !complete:
		return is(unclassified, "legacy or unreadable disposition")
	case h.Item == "" || !strings.EqualFold(h.Item, item) || h.Opened == "" || h.Opened != opened || h.Revision < 1:
		return is(unclassified, "source event or revision differs")
	case badTime != nil:
		return is(unclassified, "unknown source event time")
	case !slices.Contains(roles, h.DecidingRole) || blank(h.Evidence):
		return is(unclassified, "accountable role and evidence required")
	case !labels.free():
		return is("held", "independent decision, addressee or exclusion")
	case h.Verification != nil && h.Verification.Schema != VerificationSchema:
		return is(unclassified, "absent or unsupported handoff version")
	case h.Verification != nil: // no reader has the source of the verification at hand
		return is(unclassified, "incomplete or unreadable observation")
	case h.Delivered && h.Route != "qualification":
		return is(owed, "delivered source requires installation or qualification")
	}
	if h.Disposition == External {
		if h.Route != "external" || h.Successor != "" || blank(h.RequiredAction) || blank(h.WakeCondition) {
			return is(owed, "external owner, action and wake required")
		}
		if !slices.Contains(externalRoles, h.ExternalRole) {
			return is(owed, "unknown external owner")
		}
		return is("external-wait", "explicit external prerequisite; no repair dispatch")
	}
	switch {
	case h.ExternalRole != "" || h.RequiredAction != "" || h.WakeCondition != "":
		return is(unclassified, "conflicting external obligation")
	case !successorRe.MatchString(h.Successor):
		return is(owed, "linked successor required")
	case h.Disposition == NeedsScoping && (h.Route != "authoring" || h.AuthorTier != "strong"):
		return is(owed, "linked strong authoring task required")
	case h.Disposition == Repair && h.Route != "repair" && h.Route != "qualification":
		return is(unclassified, "repair or delivered-source qualification required")
	case h.Disposition == Duplicate && h.Route != "duplicate":
		return is(unclassified, "duplicate owner required")
	case !slices.Contains([]string{NeedsScoping, Repair, Duplicate}, h.Disposition):
		return is(unclassified, "accountable disposition owed")
	}
	a := is("observed", "judgment recorded; successor admission and completion remain independent")
	successor := h.Successor
	if repo, _, ok := strings.Cut(h.Item, "#"); ok && strings.HasPrefix(successor, "#") {
		successor = repo + successor
	}
	a.Direct = h.Disposition == Repair && h.Route == "repair" && strings.EqualFold(h.Item, successor)
	return a
}
