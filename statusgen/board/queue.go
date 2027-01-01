package board

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/report/milestone"
	"github.com/medici-finance/assay/statusgen/tree"
)

// The score is a sum of these, so any row can be checked by hand.
var priorityPoints = map[string]int{"P0": 3000, "P1": 2000}

const (
	otherPriority    = 1000
	pointsPerIdleDay = 10
	maxIdleDays      = 30
	pointsPerBlocked = 500
)

var valuePoints = map[string]int{"low": -200, "high": 200}

// score gives every brief the same base score, whichever queue it is in.
// Idle time runs from the brief's own last transition to the newest one on the board, not to
// the clock: a quiet repository must not reorder itself overnight.
func (b *Board) score() {
	var newest time.Time
	see := func(at time.Time) {
		if at.After(newest) {
			newest = at
		}
	}
	for _, s := range b.t.Streams {
		see(s.LastTouch)
	}
	waiting := map[fact.ID][]fact.ID{}
	for _, d := range b.Decisions {
		see(changed(d.brief))
		for _, dep := range d.brief.Depends {
			waiting[fact.ID(dep)] = append(waiting[fact.ID(dep)], d.ID)
		}
	}
	for _, d := range b.Decisions {
		br := d.brief
		points, ok := priorityPoints[br.Stream.Priority]
		if !ok {
			points = otherPriority
		}
		at := changed(br)
		if at.IsZero() {
			at = br.Stream.LastTouch
		}
		d.Blocked = b.countWaiting(waiting, d.ID)
		d.Score = points + min(daysBetween(at, newest), maxIdleDays)*pointsPerIdleDay +
			valuePoints[br.Value] + d.Blocked*pointsPerBlocked
	}
}

func changed(b *tree.Brief) time.Time {
	if b.State.Since == nil {
		return time.Time{}
	}
	return b.State.Since.At
}

func (b *Board) countWaiting(waiting map[fact.ID][]fact.ID, id fact.ID) int {
	seen := map[fact.ID]bool{id: true}
	n := 0
	for todo := slices.Clone(waiting[id]); len(todo) > 0; {
		at := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if seen[at] {
			continue
		}
		seen[at] = true
		if b.byID[at].brief.State.Status != fact.Done {
			n++
		}
		todo = append(todo, waiting[at]...)
	}
	return n
}

// decide records every reason a brief cannot start now, not just the first.
func (b *Board) decide(landed, unproven map[fact.ID]string, accepted map[string]milestone.Acceptance) {
	found := map[fact.ID]string{}
	for _, f := range b.t.Reg.Findings {
		if resolved(f) {
			continue
		}
		for _, a := range f.Affects {
			if s, n, ok := strings.Cut(a, "/"); ok {
				found[fact.ID(s+"/"+strings.TrimPrefix(n, "brief-"))] = f.ID
			}
		}
	}
	nextDoor, unread := b.t.NextDoor()
	b.Beside = len(unread) > 0
	waits := milestone.NewWaits(b.t)
	waits.Accepted = accepted
	for _, d := range b.Decisions {
		br := d.brief
		status := br.State.Status
		hold := func(c Code, state fact.Result, ref, detail string) {
			d.Reasons = append(d.Reasons, Reason{Code: c, State: state, Ref: ref, Detail: detail})
		}
		if br.Stream.Status != "active" {
			hold(StreamInactive, fact.Fail, "", br.Stream.Status)
		}
		if !open(status) {
			hold(NotOpen, fact.Fail, "", string(status))
		} else if br.Path == "" {
			hold(NoBrief, fact.Unknown, "", "the board lists it but there is no brief file")
		}
		if f := found[br.ID]; f != "" {
			hold(Finding, fact.Fail, f, "")
		}
		for _, h := range d.Holds { // the sign-off card settles its own, after the work
			d.Reasons = append(d.Reasons, Reason{Code: OnHold, State: fact.Fail, Ref: h.Ruling, Detail: h.Why, Advisory: h.OnCard})
		}
		if open(status) && br.DecisionIssue > 0 {
			for _, r := range b.gate.Ruled(br.ID).Reasons {
				if r.Code == "approval-refused" || r.Code == "approval-mixed" {
					hold(OnHold, r.Result, fmt.Sprintf("#%d", br.DecisionIssue), r.Detail)
				}
			}
		}
		if br.HomedIn != "" {
			hold(HomedElsewhere, fact.Fail, br.HomedIn, "")
		}
		if open(status) {
			if ref := landed[br.ID]; ref != "" {
				hold(Delivered, fact.Fail, ref, "")
			} else if why := unproven[br.ID]; why != "" {
				d.Reasons = append(d.Reasons, Reason{Code: Unproven, State: fact.Unknown, Detail: why, Owner: "operator"})
			} else if at := nextDoor[br.ID]; len(at) > 0 && status == fact.Todo {
				hold(NextDoor, fact.Fail, at[0].Name(), "")
			}
		}
		if branch := b.Claims.Branch[br.ID]; branch != "" {
			hold(Claimed, fact.Fail, branch, "")
		}
		if br.BlockedBy == "env" {
			hold(Environment, fact.Fail, "", "")
		}
		if br.Blocked != "" {
			hold(AwaitingReply, fact.Fail, "", br.Blocked)
		}
		if br.Intake != "" {
			hold(Untriaged, fact.Fail, br.Intake, br.IntakeWhy)
		}
		edges := edgeReasons(b.gate, waits, b.t, br)
		for i := range edges {
			// Work under way is not taken back because something it waits for slipped.
			edges[i].Advisory = edges[i].Advisory || status == fact.InProgress
		}
		d.Reasons = append(d.Reasons, edges...)
		if br.Measures != nil && status == fact.Todo {
			if q := strings.TrimSpace(*br.Measures); q != "verification-debt" {
				hold(QueueBreached, fact.Unknown, q, "no such queue")
			} else if b.Debt.Breached() {
				hold(QueueBreached, fact.Fail, q, "")
			}
		}
	}
}

func resolved(f tree.Record) bool { return f.Status == "resolved" }

// queue ranks what is eligible and fills the queue within the stream, drive and span caps.
func (b *Board) queue() {
	var all []*Decision
	for _, d := range b.Decisions {
		if d.Eligible() {
			all = append(all, d)
		}
	}
	b.boost(all)
	slices.SortFunc(all, func(x, y *Decision) int {
		if x.critical != y.critical {
			if x.critical {
				return -1
			}
			return 1
		}
		return cmp.Or(y.total()-x.total(), cmp.Compare(x.ID.Stream(), y.ID.Stream()), cmp.Compare(x.ID.Num(), y.ID.Num()))
	})
	room := map[string]int{}
	for _, s := range b.t.Streams {
		n := b.Limits.PerStream
		for _, c := range []int{s.MaxConcurrent, b.Drives.streamCap(s.Name)} {
			if c > 0 && c < n {
				n = c
			}
		}
		room[s.Name] = n - b.Claims.inStream(s.Name)
	}
	cap := func(d *Decision, c Code, state fact.Result) {
		d.Reasons = append(d.Reasons, Reason{Code: c, State: state})
	}
	take := func(d *Decision) {
		s := d.brief.Stream
		switch {
		case s.MaxConcurrent > 0 && !b.Claims.Known:
			cap(d, SerialUnknown, fact.Unknown)
		case len(b.Queue) >= b.Limits.Span:
			cap(d, SpanCap, fact.Fail)
		case room[s.Name] <= 0:
			cap(d, StreamCap, fact.Fail)
		default:
			room[s.Name]--
			b.Queue = append(b.Queue, d)
			d.Offered, d.Rank = true, len(b.Queue)
		}
	}
	var later []*Decision
	boosted := 0
	for _, d := range all {
		if d.Boost > 0 {
			if boosted++; boosted > driveSlots {
				later = append(later, d) // drives may not fill the whole queue
				continue
			}
		}
		take(d)
	}
	for _, d := range later {
		if take(d); d.has(SpanCap) != nil {
			d.has(SpanCap).Code = DriveCap
		}
	}
}
