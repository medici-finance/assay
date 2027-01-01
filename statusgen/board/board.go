// Package board answers, from one tree, which work can start, in what order, and who owes
// the next act on everything that is waiting.
package board

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/report/milestone"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Code names why a brief is not offered, or what a reader should know about one that is.
type Code string

const (
	// facts about the brief itself
	StreamInactive Code = "stream-inactive"
	NotOpen        Code = "not-open"
	NoBrief        Code = "no-brief-file"
	Finding        Code = "open-finding"
	HomedElsewhere Code = "homed-elsewhere"
	OnHold         Code = "on-hold"
	Delivered      Code = "delivered-not-recorded"
	Unproven       Code = "merge-unproven"
	NextDoor       Code = "merged-next-door"
	Claimed        Code = "claimed"
	Environment    Code = "environment"
	AwaitingReply  Code = "awaiting-issue-reply"
	Untriaged      Code = "untriaged"
	QueueBreached  Code = "drain-first"

	// edges to something else
	Depends   Code = "depends"
	Gate      Code = "gate"
	Feather   Code = "feather"
	Handoff   Code = "handoff"
	Milestone Code = "milestone"

	// eligible, but not shown this time
	StreamCap     Code = "stream-cap"
	SerialUnknown Code = "in-flight-unknown"
	SpanCap       Code = "span-cap"
	DriveCap      Code = "drive-cap"
)

// Reason is one fact behind a decision. State is Fail when it is known to hold the brief and
// Unknown when it could not be checked; both hold it unless Advisory is set.
type Reason struct {
	Code     Code        `json:"code"`
	State    fact.Result `json:"state"`
	Ref      string      `json:"ref,omitempty"`
	Type     string      `json:"type,omitempty"` // the edge's own type
	Detail   string      `json:"detail,omitempty"`
	Owner    string      `json:"owner,omitempty"`
	Rerun    []string    `json:"rerun,omitempty"` // checks of Ref to run again
	Advisory bool        `json:"advisory,omitempty"`
}

func (r Reason) isCap() bool {
	switch r.Code {
	case StreamCap, SerialUnknown, SpanCap, DriveCap:
		return true
	}
	return false
}

// Decision is the one answer per brief that every view is made from.
type Decision struct {
	ID      fact.ID  `json:"id"`
	Offered bool     `json:"offered"`
	Rank    int      `json:"rank,omitempty"` // 1-based position in the queue
	Score   int      `json:"score"`
	Blocked int      `json:"blocked"` // unfinished briefs waiting on this one, at any distance
	Boost   int      `json:"boost,omitempty"`
	Drive   string   `json:"drive,omitempty"`
	Reasons []Reason `json:"reasons,omitempty"`
	// Holds are those no human has cleared yet.
	Holds []tree.Hold `json:"open_holds,omitempty"`
	// Against is a run that failed or was held after the brief was signed off. The sign-off stands.
	Against *Against `json:"last_run,omitempty"`
	// Alone: nobody but its author verified the brief, and a person took that.
	Alone *gate.Alone `json:"author_alone,omitempty"`

	brief    *tree.Brief
	critical bool
	problem  bool
}

// Eligible reports whether the brief could start now; caps may still keep it off the queue.
func (d *Decision) Eligible() bool {
	for _, r := range d.Reasons {
		if !r.Advisory && !r.isCap() {
			return false
		}
	}
	return true
}

func (d *Decision) has(c Code) *Reason {
	for i := range d.Reasons {
		if d.Reasons[i].Code == c {
			return &d.Reasons[i]
		}
	}
	return nil
}

func (d *Decision) total() int { return d.Score + d.Boost }

// Critical: a drive in force counts this brief among those everything else waits for.
func (d *Decision) Critical() bool { return d.critical }

// Limits bound the queue. The zero value of a field means its default.
type Limits struct{ Span, PerStream int }

// Options is what a board needs beyond the tree.
type Options struct {
	Limits
	// Landed are deliveries that history or the forge proves and nobody has recorded yet. The
	// gate package decides what counts as one; the board only keeps such briefs out of the queue.
	// A state among them is one that the next run gives.
	Landed []fact.Event
	// Unproven are the briefs the gate would not move, each with why. One with no proven delivery
	// at all may still have landed, so it is not handed out again.
	Unproven []gate.Skip
	// Accepted is what was decided about milestones, by full reference with the version. No command fills
	// it yet; a milestone that is not in it could not be checked, and holds the work that waits for it.
	Accepted map[string]milestone.Acceptance
	// Problems are what lint has against the board. Each marks the briefs whose next step it stops.
	Problems []tree.Finding
}

// Board is everything computed from one tree.
type Board struct {
	Now       time.Time   `json:"now"`
	Limits    Limits      `json:"limits"`
	Decisions []*Decision `json:"decisions"` // stream order, then board order
	Queue     []*Decision `json:"-"`         // offered, best first
	Waiting   []Wait      `json:"waiting"`
	OnlyYou   []Ask       `json:"only_you,omitempty"`
	Drives    DriveSet    `json:"drives"`
	Claims    Claims      `json:"claims"`
	Debt      Debt        `json:"debt"`
	Owed      []Owed      `json:"owed,omitempty"`
	Reruns    []Rerun     `json:"reruns,omitempty"`
	Intake    Intake      `json:"intake"`
	Unlanded  string      `json:"deliveries_unknown,omitempty"` // why landed work may be missing from Owed
	Beside    bool        `json:"next_door_unknown,omitempty"`  // some registered repository was not searched

	t    *tree.Tree
	gate judge
	byID map[fact.ID]*Decision

	problems []tree.Finding
}

// Against is the run shown beside a sign-off that it does not support.
type Against struct {
	Verdict fact.Result `json:"verdict"`
	At      time.Time   `json:"at"`
	Commit  string      `json:"commit"`
	By      string      `json:"by"`
	Checks  []string    `json:"checks,omitempty"` // that did not pass
	Took    []string    `json:"took,omitempty"`   // "a person" for each that one accepted, "" for the others; none when nobody took any
}

// taking adds which of the checks that did not run a person accepted.
func (a *Against) taking(by func(id string) string) *Against {
	if a == nil {
		return nil
	}
	for _, id := range a.Checks {
		a.Took = append(a.Took, by(id))
	}
	if !slices.ContainsFunc(a.Took, func(s string) bool { return s != "" }) {
		a.Took = nil
	}
	return a
}

func (a *Against) checks() string {
	out := slices.Clone(a.Checks)
	for i, who := range a.Took {
		if who != "" {
			out[i] += " (accepted by " + who + ", not run)"
		}
	}
	return strings.Join(out, ", ")
}

func against(s fact.State) *Against {
	e := s.LastRun
	if s.Status != fact.Verified && s.Status != fact.Done || e == nil || e.Run.Outcome() != fact.Fail && e.Run.Outcome() != fact.Held {
		return nil
	}
	a := &Against{Verdict: e.Run.Outcome(), At: e.At, Commit: e.Commit, By: e.By.Login}
	for _, r := range e.Run.Checks {
		if r.Result != fact.Pass {
			a.Checks = append(a.Checks, r.ID)
		}
	}
	return a
}

// notRun says whether a person accepted a check of the brief that did not run. The record names them.
func notRun(taken func(*tree.Brief, fact.Check) *gate.Taken, b *tree.Brief) func(string) string {
	return func(id string) string {
		for _, c := range b.Checks {
			if c.ID == id {
				if p := taken(b, c); p != nil && p.NotRun != "" {
					return "a person"
				}
			}
		}
		return ""
	}
}

// Build computes the whole board. It reads nothing but its arguments.
func Build(t *tree.Tree, o Options) *Board {
	lim := o.Limits
	if lim.Span <= 0 {
		lim.Span = 20
	}
	if lim.PerStream <= 0 {
		lim.PerStream = 4
	}
	g := gate.New(t)
	b := &Board{Now: t.Now, Limits: lim, t: t, gate: g, byID: map[fact.ID]*Decision{}}
	each(t, func(br *tree.Brief) {
		d := &Decision{ID: br.ID, brief: br, Holds: g.OpenHolds(br), Against: against(br.State), Alone: g.Alone(br)}
		b.Decisions = append(b.Decisions, d)
		if b.byID[br.ID] == nil {
			b.byID[br.ID] = d
		}
	})
	failed := slices.DeleteFunc(slices.Clone(b.Decisions), func(d *Decision) bool { return d.Against == nil })
	g.Each(len(failed), func(g *gate.Gate, i int) { failed[i].Against.taking(notRun(g.Taken, failed[i].brief)) })
	b.score()
	b.wait(g)
	b.Claims = readClaims(t)
	b.Drives = readDrives(t)
	b.decide(landed(t, o.Landed), unproven(o.Unproven), o.Accepted)
	b.queue()
	b.Drives.Status = driveStatus(b)
	b.mark(o.Problems)
	b.Owed = owed(b, o.Landed)
	b.OnlyYou = asksOf(b, g)
	b.Reruns = reruns(b)
	b.Unlanded = cmp.Or(unread(t, "prs"), unread(t, tree.OlderPRs))
	b.Intake = readIntake(t)
	return b
}

func (b *Board) mark(problems []tree.Finding) {
	if b.problems = problems; len(problems) == 0 {
		return
	}
	var ids []fact.ID
	for _, d := range b.Decisions {
		ids = append(ids, d.ID)
	}
	stops, _ := gate.Stops(b.t, ids, problems)
	for _, d := range b.Decisions {
		d.problem = len(stops[d.ID]) > 0
	}
	for i := range b.Waiting {
		b.Waiting[i].problem = len(stops[b.Waiting[i].ID]) > 0
	}
}

// Decision returns the decision for one brief, or nil when it is not on the board.
func (b *Board) Decision(id fact.ID) *Decision { return b.byID[id] }

func each(t *tree.Tree, f func(*tree.Brief)) {
	for _, s := range t.Streams {
		for _, br := range s.Briefs {
			f(br)
		}
	}
}

func open(s fact.Status) bool   { return s == fact.Todo || s == fact.InProgress }
func closed(s fact.Status) bool { return s == fact.Verified || s == fact.Done }
