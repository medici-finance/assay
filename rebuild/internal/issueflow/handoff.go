// Package issueflow judges the record a role leaves when it triages an issue or an intake entry.
package issueflow

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/strict"
)

// Schema names the record below, which is a judgment and never a permission.
const Schema = "intake-handoff-v1"

const (
	NeedsScoping = "needs-scoping"
	Repair       = "repair"
	External     = "external-prerequisite"
	Duplicate    = "duplicate"
)

type Disposition string

// IntakeHandoff and the types below keep the names that the decoder shows in its messages.
type IntakeHandoff struct {
	Schema         string      `json:"schema"`
	Item           string      `json:"item"`
	Opened         string      `json:"opened"`
	Revision       int         `json:"revision"`
	DecidingRole   string      `json:"deciding_role"`
	Disposition    Disposition `json:"disposition"`
	Delivered      bool        `json:"delivered"`
	Route          string      `json:"route"`
	Successor      string      `json:"successor"`
	AuthorTier     string      `json:"author_tier"`
	ExternalRole   string      `json:"external_role"`
	RequiredAction string      `json:"required_action"`
	WakeCondition  string      `json:"wake_condition"`
	Evidence       string      `json:"evidence"`
	Verification   *Handoff    `json:"verification"`
}

// VerificationSchema names the record of one failed verification.
const VerificationSchema = "verification-handoff-v1"

type Handoff struct {
	Schema         string        `json:"schema"`
	Source         HandoffSource `json:"source"`
	Disposition    Disposition   `json:"disposition"`
	DecidingRole   string        `json:"deciding_role"`
	Successor      string        `json:"successor"`
	ExternalRole   string        `json:"external_role"`
	RequiredAction string        `json:"required_action"`
	ObservedAt     time.Time     `json:"observed_at"`
	FreshUntil     time.Time     `json:"fresh_until"`
}

type HandoffSource struct {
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
func Decode(raw []byte) (h IntakeHandoff, err error) {
	if err := strict.Decode(raw, &h); err != nil {
		return h, err
	}
	if h.Schema != Schema {
		return h, fmt.Errorf("unsupported intake handoff schema %q", h.Schema)
	}
	return h, nil
}

// Read decodes the record in the file called name beside another file, and nowhere else.
func Read(beside, name string) (h IntakeHandoff, err error) {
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

func (l Labels) free() bool {
	return !l.Excluded && !l.Decision && !l.Help && l.Role == "" && !l.Unknown
}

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
func (h IntakeHandoff) Assess(item, opened string, labels Labels, complete bool) Assessment {
	return h.AssessWith(item, opened, labels, complete, Observed{})
}

// AssessNew judges a record while it is being made, when the source of its verification is at hand.
func (h IntakeHandoff) AssessNew(item, opened string, now time.Time) Assessment {
	var source HandoffSource
	if h.Verification != nil {
		source = h.Verification.Source
	}
	return h.AssessWith(item, opened, Labels{}, true, Observed{Now: now, Source: source})
}

// Observed is what a reader saw of a failed verification itself. A zero Now means that its source is not at hand.
type Observed struct {
	Now                       time.Time
	Source                    HandoffSource
	HumanHold, ActivationHold bool
}

func (h IntakeHandoff) AssessWith(item, opened string, labels Labels, complete bool, seen Observed) Assessment {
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
	case h.unverified(seen) != "":
		return is(unclassified, h.unverified(seen))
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
	case !slices.Contains([]Disposition{NeedsScoping, Repair, Duplicate}, h.Disposition):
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

var (
	repoRe  = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	briefRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[0-9]+$`)
	issueRe = regexp.MustCompile(`^([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)?#[1-9][0-9]*$`)
)

// unverified says what is wrong with the record of the failed verification, "" when there is none or it holds.
func (h IntakeHandoff) unverified(seen Observed) string {
	v, now := h.Verification, seen.Now
	if v == nil {
		return ""
	}
	src, external := v.Source, slices.Contains(externalRoles, v.ExternalRole)
	switch {
	case v.Schema != VerificationSchema:
		return "absent or unsupported handoff version"
	case now.IsZero():
		return "incomplete or unreadable observation"
	case !repoRe.MatchString(src.Repo) || !briefRe.MatchString(src.Brief) || src.SourceVersion == "" || src.SourceRevision == "" ||
		src.ReceiptID == "" || src.CaseID == "" || !issueRe.MatchString(src.BlockerRef) || len(src.Rows) == 0:
		return "missing or invalid source/case binding"
	case slices.Min(src.Rows) < 1 || len(slices.Compact(slices.Sorted(slices.Values(src.Rows)))) != len(src.Rows):
		return "invalid held rows"
	case !src.same(seen.Source):
		return "source binding differs"
	case v.ObservedAt.IsZero() || v.FreshUntil.IsZero() || v.FreshUntil.Before(v.ObservedAt) || now.Before(v.ObservedAt) ||
		now.After(v.FreshUntil):
		return "stale or unknown freshness"
	case seen.HumanHold:
		return "existing human hold"
	case seen.ActivationHold:
		return "existing activation hold"
	case !slices.Contains(roles, v.DecidingRole):
		return "missing accountable deciding role"
	case v.Disposition == "unresolved" || v.Disposition == "":
		return "no accountable disposition"
	case v.Disposition == External && !external:
		return "missing external owner"
	case v.Disposition == External && (blank(v.RequiredAction) || v.Successor != ""):
		return "missing action or conflicting successor"
	case v.Disposition == External:
	case !slices.Contains([]Disposition{NeedsScoping, Repair, Duplicate}, v.Disposition):
		return "unsupported disposition"
	case !successorRe.MatchString(v.Successor):
		return "missing typed successor"
	case v.ExternalRole != "" || v.RequiredAction != "":
		return "conflicting external owner"
	}
	if h.Disposition != v.Disposition || h.DecidingRole != v.DecidingRole || h.Successor != v.Successor ||
		h.ExternalRole != v.ExternalRole || h.RequiredAction != v.RequiredAction {
		return "verification and intake judgments differ"
	}
	return ""
}

func (s HandoffSource) same(o HandoffSource) bool {
	rows := slices.Equal(slices.Sorted(slices.Values(s.Rows)), slices.Sorted(slices.Values(o.Rows)))
	s.Rows, o.Rows = nil, nil
	return rows && reflect.DeepEqual(s, o)
}
