package reviewflow

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// RoundCap is how often a class of finding may go back and forth before a human decides.
const RoundCap = 3

const (
	reviewer = "reviewer"
	worker   = "worker"

	resolved = "resolved"
	awaiting = "fixed-awaiting-review"
	arbiter  = "awaiting-arbitration"

	laneAmbiguous = "(ambiguous)"
)

// ReviewRecord is one review or reply with the findings it states.
type ReviewRecord struct {
	Seq      int
	Role     string
	Head     string
	Lane     string
	Block    bool // it carried a finding block, even an empty one
	Findings []change.Finding
}

type LedgerFinding struct {
	change.Finding
	class *FindingClass
}

func (f *LedgerFinding) Blocking() bool { return f.Severity == "blocking" }
func (f *LedgerFinding) Rounds() int    { return f.class.rounds }
func (f *LedgerFinding) label() string  { return f.ID + laneNote(f.Lane) }

// FindingClass counts the rounds of one kind of finding in one lane. A finding stays with its class however often it moves on.
type FindingClass struct {
	key, lane, name string
	rounds          int
	raised, held    bool
	answered        bool // a worker replied since the reviewer's last word
	settled         bool
}

type ArbiterPacket struct {
	Lane, Class string
	Rounds      int
	FindingIDs  []string // ledger keys
	Summary     string
}

// FindingLedger is what the findings of a pull request add up to, worked out from its records alone.
type FindingLedger struct {
	Findings map[string]*LedgerFinding
	Arbiter  []ArbiterPacket
	Blind    []string // what could not be attributed

	classes map[string]*FindingClass
}

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func laneNote(lane string) string {
	if lane == "" {
		return ""
	}
	return " (lane " + lane + ")"
}

func ledgerKey(lane, id string) string {
	if lane == "" {
		return id
	}
	return lane + "/" + id
}

func (l *FindingLedger) blind(format string, args ...any) {
	l.Blind = append(l.Blind, fmt.Sprintf(format, args...))
}

// OpenBlocking lists the keys of unresolved blocking findings.
func (l *FindingLedger) OpenBlocking() (keys []string) {
	for _, key := range kit.SortedKeys(l.Findings) {
		if f := l.Findings[key]; f.Blocking() && f.State != resolved {
			keys = append(keys, key)
		}
	}
	return keys
}

func (l *FindingLedger) SharedRepairs() []string {
	set := map[string]bool{}
	for _, f := range l.Findings {
		if f.Blocker == "external-prerequisite" && strings.TrimSpace(f.SharedRepair) != "" {
			set[f.SharedRepair] = true
		}
	}
	return kit.SortedKeys(set)
}

// DeriveLedger replays the records in order.
func DeriveLedger(records []ReviewRecord) *FindingLedger {
	l := &FindingLedger{Findings: map[string]*LedgerFinding{}, classes: map[string]*FindingClass{}}
	records = slices.Clone(records)
	slices.SortStableFunc(records, func(a, b ReviewRecord) int { return cmp.Compare(a.Seq, b.Seq) })
	var laned, laneless []string
	for _, r := range records {
		switch seq := strconv.Itoa(r.Seq); {
		case r.Role != reviewer || !r.Block || strings.TrimSpace(r.Head) == "":
		case lower(r.Lane) == "":
			laneless = append(laneless, seq)
		default:
			laned = append(laned, seq)
		}
	}
	if len(laned) > 0 && len(laneless) > 0 {
		l.blind("reviewer records mix laned (seq %s) and lane-less (seq %s) — a lane-less reviewer record takes its block's lane, "+
			"so its findings cannot be attributed safely; set the lane on every reviewer record of a thread or on none",
			strings.Join(laned, ","), strings.Join(laneless, ","))
	}
	for _, r := range records {
		switch lane := lower(r.Lane); {
		case r.Role != reviewer && r.Role != worker:
			l.blind("record seq %d has no authenticated role — cannot attribute it", r.Seq)
		case strings.TrimSpace(r.Head) == "":
			l.blind("record seq %d by %s has no head SHA — cannot pin its assertion", r.Seq, r.Role)
		case lane != "" && lane != laneAmbiguous && !change.KnownLane(lane):
			l.blind("record seq %d carries lane %q, which is not a published lane — cannot attribute its findings; ignored", r.Seq, r.Lane)
		default:
			for _, f := range r.Findings {
				l.apply(r, f)
			}
		}
	}
	return l
}

func (l *FindingLedger) apply(r ReviewRecord, f change.Finding) {
	if strings.TrimSpace(f.ID) == "" || strings.TrimSpace(f.Class) == "" {
		l.blind("record seq %d carries a finding with no id/class — cannot track it", r.Seq)
		return
	}
	if strings.Contains(f.ID+f.Class, "/") {
		l.blind("record seq %d: finding %q has an id or class containing %q — it would collide with another lane's ledger key; ignored", r.Seq, f.ID, "/")
		return
	}
	lane, ok := l.laneOf(r, f)
	if !ok {
		return
	}
	f.Lane = lane
	key, classKey := ledgerKey(lane, f.ID), ledgerKey(lane, f.Class)
	class := l.classes[classKey]
	if class == nil {
		class = &FindingClass{key: classKey, lane: lane, name: f.Class}
		l.classes[classKey] = class
	}
	lf := &LedgerFinding{f, class}
	l.Findings[key] = lf
	if r.Role == reviewer {
		l.reviewed(class, r, lf)
	} else {
		l.answered(class, r, lf)
	}
}

// laneOf decides whose finding this is. A reviewer speaks only for the lane of its own record.
func (l *FindingLedger) laneOf(r ReviewRecord, f change.Finding) (lane string, ok bool) {
	record, stated := lower(r.Lane), lower(f.Lane)
	if stated != "" && !change.KnownLane(stated) {
		l.blind("record seq %d: finding %s states lane %q, which is not a published lane — the block lane is ignored", r.Seq, f.ID, f.Lane)
		stated = ""
	}
	if r.Role == reviewer && record != "" {
		if stated != "" && stated != record {
			l.blind("record seq %d: reviewer finding %s states lane %q but the record is the %q lane — a reviewer speaks only for its own lane; keyed under %q",
				r.Seq, f.ID, stated, record, record)
		}
		return record, true
	}
	lane = cmp.Or(stated, record)
	if lane != "" || r.Role == reviewer {
		return lane, true
	}
	var lanes []string
	for _, key := range kit.SortedKeys(l.Findings) {
		if held := l.Findings[key]; held.ID == f.ID {
			lane = held.Lane
			lanes = append(lanes, cmp.Or(lane, "(none)"))
		}
	}
	if len(lanes) > 1 {
		l.blind("record seq %d: worker finding %s names no lane and the id is held by lanes %s — cannot tell which lane it answers; ignored (state the lane in the block)",
			r.Seq, f.ID, strings.Join(lanes, ", "))
		return "", false
	}
	return lane, true
}

func (l *FindingLedger) reviewed(c *FindingClass, r ReviewRecord, f *LedgerFinding) {
	if f.State == resolved && f.Blocking() {
		if at := cmp.Or(f.EvidenceHead, r.Head); at != r.Head {
			f.State = awaiting
			c.settled = false
			l.blind("finding %s: reviewer resolution at seq %d carries evidence head %s != record head %s — not cleared", f.label(), r.Seq, short(at), short(r.Head))
			return
		}
		c.settled = true
		return
	}
	switch {
	case !c.raised:
		c.raised, c.answered = true, false
	case c.held:
		f.State = arbiter
		return
	case !c.answered:
		return
	case c.rounds >= RoundCap:
		c.answered, c.held, c.settled = false, true, false
		var keys []string
		for _, key := range kit.SortedKeys(l.Findings) {
			if l.Findings[key].class == c {
				keys = append(keys, key)
			}
		}
		l.Arbiter = append(l.Arbiter, ArbiterPacket{Lane: c.lane, Class: c.name, Rounds: c.rounds, FindingIDs: keys,
			Summary: fmt.Sprintf("class %q%s reached the %d-round cap; %d finding(s) held for the human decision lane", c.name, laneNote(c.lane), RoundCap, len(keys))})
		f.State = arbiter
		return
	default:
		c.answered = false
		c.rounds++
	}
	c.settled = c.settled || f.State == resolved
}

func (l *FindingLedger) answered(c *FindingClass, r ReviewRecord, f *LedgerFinding) {
	if c.held {
		f.State = arbiter
		return
	}
	switch {
	case f.Blocking() && f.State == resolved:
		l.blind("finding %s: worker record seq %d asserted 'resolved' on a blocking finding — a worker cannot clear a blocker; held as fixed-awaiting-review", f.label(), r.Seq)
		f.State = awaiting
	case f.State == arbiter:
		l.blind("finding %s: worker record seq %d asserted 'awaiting-arbitration' — the cap is derived, not asserted; held as fixed-awaiting-review", f.label(), r.Seq)
		f.State = awaiting
	}
	c.answered = c.answered || c.raised && !c.settled
	if f.State != resolved {
		c.settled = false
	}
}

func short(sha string) string { return sha[:min(12, len(sha))] }
