package report

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Table is every report. To add one, add a row.
var Table = []Report{
	{"bottleneck", "where briefs pile up: how many stand at each stage and for how long", bottleneck.answer, nil},
	{"net-flow", "per stream, briefs that arrived and finished in the window", netFlow.answer, nil},
	{"throughput", "briefs finished in the window, weighted by effort", throughput.answer, nil},
	{"leadtime", "days from writing a brief to finishing it, by effort", leadTime.answer, nil},
	{"flow-efficiency", "share of a brief's time that is work and not waiting", flowEfficiency.answer, nil},
	{"first-pass-yield", "finished briefs nobody had to send back", firstPass.answer, nil},
	{"review-rework", "how often reviewers ask for changes before a merge", reviewRework.answer, nil},
	{"decision-latency", "how long a question to a person waits for its answer", decisionLatency.answer, nil},
	{"assayscore", "speed, flow, quality and value in one number", score, nil},
	{"dora", "delivery figures per stream", dora.answer, nil},
	{"dora-json", "delivery figures of the whole repository, in the published shape", doraFeed, nil},
	{"dora-timing", "recorded lead and restore times", doraTiming, nil},
	{"verif-backlog", "delivered briefs waiting for verification, period by period", backlog, backlogText},
	{"cynefin", "active briefs by the kind of problem they are", cynefin.answer, nil},
	{"autonomy", "who opens the merged pull requests: apps or people", autonomy.answer, nil},
	{"intake-debt", "ideas nobody has triaged yet", intakeDebt, nil},
	{"intake-exits", "what triaged ideas turned into", intakeExits, nil},
	{"alarms", "open findings: how many, how old, which parks ran out", alarms, nil},
	{"graph", "briefs and streams with the edges between them; --graph dot draws them for Graphviz", graph, graphText},
	{"gate-telemetry", "how often each gate fired and was overruled, from the files of one window", gateTelemetry, nil},
	{"roadmap", "every stream with its stage counts and what it needs next", roadmap, roadmapPage},
}

// Find returns the report with the name, or nil.
func Find(name string) *Report {
	for i := range Table {
		if Table[i].Name == name {
			return &Table[i]
		}
	}
	return nil
}

var (
	effortPoints = map[string]float64{"S": 1, "M": 3, "L": 8}
	efforts      = []string{"S", "M", "L"}
	stages       = []fact.Status{fact.Todo, fact.InProgress, fact.Implemented, fact.Verified, fact.Done, fact.Blocked}
)

const (
	issueStream = "issue-loop"
	stallDays   = 14
	day         = 24 * time.Hour
	fewest      = 5 // below this many samples a ratio or a band says nothing
)

// board yields the rows of the active board.
func (x *Export) board() []*Brief {
	var out []*Brief
	for i := range x.Briefs {
		if b := &x.Briefs[i]; b.Listed && !b.Archived {
			out = append(out, b)
		}
	}
	return out
}

// moved selects every dated change of state.
func (x *Export) moved(f func(*Brief, Move)) {
	for i := range x.Briefs {
		for _, m := range x.Briefs[i].Moves {
			if !m.Guess {
				f(&x.Briefs[i], m)
			}
		}
	}
}

// entered is when the brief got to where it is; false when nobody recorded it.
func (b *Brief) entered() (time.Time, bool) {
	if n := len(b.Moves); n > 0 && !b.Moves[n-1].Guess && b.Moves[n-1].To == b.Status {
		return b.Moves[n-1].At, true
	}
	return time.Time{}, false
}

// at is the brief's state at a moment and when it got there; "" before its first record.
func (b *Brief) at(t time.Time) (s fact.Status, since time.Time) {
	for _, m := range b.Moves {
		if m.At.After(t) {
			break
		}
		s, since = m.To, m.At
	}
	return s, since
}

func names[T ~string](v []T) func(*Q) []string {
	return func(*Q) []string {
		out := make([]string, len(v))
		for i, s := range v {
			out[i] = string(s)
		}
		return out
	}
}

func (x *Q) activeStreams() (out []string) {
	for _, s := range x.Streams {
		if !s.Archived {
			out = append(out, s.Name)
		}
	}
	slices.Sort(out)
	return out
}

func ofKind(kind string) func(*Q, string, items) any {
	return func(_ *Q, _ string, s items) any { return s.kind(kind) }
}

func (s items) kind(kind string) (n int) {
	for _, i := range s {
		if i.kind == kind {
			n++
		}
	}
	return n
}

// bottleneck

type stageText struct{ label, action string }

var stageTexts = map[fact.Status]stageText{
	fact.Todo:        {"todo→in-progress", "Dispatch-bound: more is ready than is being picked up; check claims, worker count and the queue's span."},
	fact.InProgress:  {"in-progress→implemented", "WIP-bound: stop starting, start finishing."},
	fact.Implemented: {"implemented→verified", "Verify-bound: add verifiers, and slow new implementation until the queue is shorter."},
	fact.Verified:    {"verified→done", "Review-bound: clear the review queue before new implementation."},
	fact.Done:        {"done (exited)", ""},
	fact.Blocked:     {"blocked", "Unblock-bound: settle what blocks before pulling new work."},
}

const bottleneckNote = "A diagnosis for improving the flow, never a target or a scorecard. How many times how long only points at the constraint."

var bottleneck = query{
	from:   func(x *Q) items { return standing(x.Export, x.Now) },
	groups: names(stages), shape: listed, in: "stages", name: "stage", needs: []string{partBriefs},
	cols: []col{
		{"label", func(_ *Q, g string, _ items) any { return stageTexts[fact.Status(g)].label }},
		{"wip", count},
		{"median_dwell", func(x *Q, _ string, s items) any {
			if x.unread(partHistory) != "" {
				return nil
			}
			return long(seconds(s.median()))
		}},
		{"median_dwell_seconds", dwelt(items.median)},
		{"unknown_dwell", func(x *Q, _ string, s items) any {
			if x.unread(partHistory) != "" {
				return nil
			}
			return len(s) - len(s.known())
		}},
		{"score", dwelt(items.weight)},
	},
	ok: func(*Q, items) bool { return true },
	extra: func(x *Q, _ Obj, all items) Obj {
		now, before := constraint(all), constraint(standing(x.Export, x.Now.Add(-day)))
		if before == now || x.unread(partHistory) != "" {
			before = ""
		}
		if x.unread(partHistory) != "" {
			now = ""
		}
		t := stageTexts[now]
		return Obj{{"date", x.Now.Format(time.DateOnly)}, {"note", bottleneckNote}, {"constraint", now}, {"constraint_label", t.label},
			{"shifted_from", before}, {"action", t.action}, {"total_briefs", len(all)}}
	},
}

// dwelt: of briefs whose arrival nobody recorded there is no figure; of an empty stage it is zero.
func dwelt(f func(items) float64) func(*Q, string, items) any {
	return func(x *Q, _ string, s items) any {
		if len(s) > 0 && len(s.known()) == 0 || x.unread(partHistory) != "" {
			return nil
		}
		return f(s)
	}
}

// standing is where every brief stood at a moment, with the seconds it had stood there.
func standing(x *Export, at time.Time) (out items) {
	for _, b := range x.board() {
		if b.Issue {
			continue // an issue has no stages to pile up at
		}
		s, since := b.Status, time.Time{}
		known := false
		if at.Equal(x.Now) {
			since, known = b.entered()
		} else {
			s, since = b.at(at)
			known = s != ""
		}
		if s == "" || s == fact.Withdrawn {
			continue
		}
		i := item{group: string(s), at: since, known: known}
		if known {
			i.v = max(0, at.Sub(since).Seconds())
		}
		out = append(out, i)
	}
	return out
}

func (s items) weight() float64 { return float64(len(s)) * s.median() }

// constraint is the stage that holds the most brief-time; blocked only when nothing else does.
func constraint(all items) (at fact.Status) {
	most := 0.0
	for _, s := range stages[:4] {
		if w := all.in(string(s)).weight(); w > most {
			at, most = s, w
		}
	}
	if at == "" && all.in(string(fact.Blocked)).weight() > 0 {
		at = fact.Blocked
	}
	return at
}

func (s items) in(group string) items {
	return slices.DeleteFunc(slices.Clone(s), func(i item) bool { return i.group != group })
}

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

func long(d time.Duration) string {
	switch {
	case d <= 0:
		return ""
	case d >= day:
		return fmt.Sprintf("%.1fd", d.Hours()/24)
	}
	return fmt.Sprintf("%.1fh", d.Hours())
}

// net-flow

var netFlow = query{
	from: func(x *Q) (out items) {
		x.moved(func(b *Brief, m Move) {
			g := b.ID.Stream()
			out = append(out, item{group: g, kind: "move", at: m.At})
			if m.From == "" && x.in(m.At) {
				out = append(out, item{group: g, kind: "arrival"})
			}
			if m.To == fact.Done && x.in(m.At) {
				out = append(out, item{group: g, kind: "completion"})
			}
		})
		for _, b := range x.board() {
			if b.Status == fact.Todo || b.Status == fact.InProgress {
				out = append(out, item{group: b.ID.Stream(), kind: "open"})
			}
		}
		return out
	},
	groups: (*Q).activeStreams, shape: listed, in: "streams", name: "stream", needs: []string{partHistory, partBriefs},
	cols: []col{
		{"arrivals", ofKind("arrival")},
		{"completions", ofKind("completion")},
		{"net_flow", func(_ *Q, _ string, s items) any { return s.kind("arrival") - s.kind("completion") }},
		{"backlog", ofKind("open")},
		{"stalled", func(x *Q, g string, s items) any {
			return x.stream(g).Status == "active" && s.kind("open") > 0 && x.Now.Sub(s.last()) >= stallDays*day
		}},
		{"last_transition", func(_ *Q, _ string, s items) any {
			if s.last().IsZero() {
				return nil
			}
			return stamp(s.last())
		}},
	},
	ok: func(x *Q, _ items) bool { return len(x.activeStreams()) > 0 },
}

func (s items) last() (t time.Time) {
	for _, i := range s {
		if i.at.After(t) {
			t = i.at
		}
	}
	return t
}

func (x *Export) stream(name string) Stream {
	for _, s := range x.Streams {
		if s.Name == name {
			return s
		}
	}
	return Stream{}
}

// throughput and leadtime

func finished(x *Q, from, to time.Time, f func(*Brief, Move) item) (out items) {
	x.moved(func(b *Brief, m Move) {
		if m.To == fact.Done && during(m.At, from, to) {
			i := f(b, m)
			i.at = m.At
			out = append(out, i)
		}
	})
	return out
}

func points(b *Brief, _ Move) item {
	g := "authored"
	if b.ID.Stream() == issueStream {
		g = "issue_loop"
	}
	v, ok := effortPoints[b.Effort]
	return item{group: g, v: v, known: ok}
}

func leadDays(b *Brief, m Move) item {
	at, err := time.Parse(time.DateOnly, b.Authored)
	return item{group: b.Effort, v: max(0, m.At.Sub(at).Hours()/24), known: err == nil && effortPoints[b.Effort] > 0}
}

var throughput = query{
	from: func(x *Q) (out items) {
		for _, i := range finished(x, x.Since, x.Until, points) {
			whole := i
			whole.group = "total"
			out = append(out, i, whole)
		}
		return out
	},
	groups: names([]string{"authored", "issue_loop", "total"}), shape: members, needs: []string{partHistory},
	cols: []col{{"points", sum}, {"count", countKnown}, {"unknown_effort", countUnknown}},
}

var leadTime = query{
	from:   func(x *Q) items { return finished(x, x.Since, x.Until, leadDays) },
	groups: names(efforts), shape: mapped, in: "by_size", needs: []string{partHistory},
	cols: []col{{"median_days", ifAny(medianOf)}, {"p85_days", ifAny(quantile(0.85))}, {"n", countKnown}, {"state", ifNone(stateUnknown)}},
}

// flow-efficiency

var flowEfficiency = query{
	from: func(x *Q) (out items) {
		kinds := map[fact.Status]string{fact.InProgress: "touch", fact.Todo: "wait", fact.Implemented: "wait", fact.Verified: "wait"}
		for i := range x.Briefs {
			ms := x.Briefs[i].Moves
			for j := 1; j < len(ms); j++ {
				if from, to := ms[j-1], ms[j]; !from.Guess && !to.Guess && x.in(to.At) && kinds[from.To] != "" {
					out = append(out, item{kind: kinds[from.To], v: to.At.Sub(from.At).Seconds(), known: true})
				}
			}
		}
		return out
	},
	needs: []string{partHistory},
	ok:    func(_ *Q, s items) bool { return len(s) >= fewest && s.sum() > 0 },
	cols: []col{
		{"efficiency", func(_ *Q, _ string, s items) any {
			if len(s) < fewest || s.sum() == 0 {
				return nil
			}
			return round(s.of("touch").sum()/s.sum(), 1000)
		}},
		{"touch_seconds", func(_ *Q, _ string, s items) any { return s.of("touch").sum() }},
		{"wait_seconds", func(_ *Q, _ string, s items) any { return s.of("wait").sum() }},
		{"touch_intervals", ofKind("touch")},
		{"wait_intervals", ofKind("wait")},
	},
}

func (s items) of(kind string) items {
	return slices.DeleteFunc(slices.Clone(s), func(i item) bool { return i.kind != kind })
}

// Reports over pull requests. Each item is one linked change; its amount is how often reviewers
// sent it back.

// linked is the last merged change per brief, and how many changes name no brief at all.
func (x *Q) linked() (map[fact.ID]Change, int) {
	by, unlinked := map[fact.ID]Change{}, 0
	for _, c := range x.Changes {
		if c.Merged.Before(x.Since) {
			continue
		}
		if len(c.Briefs) == 0 {
			unlinked++
		}
		for _, id := range c.Briefs {
			if cur, ok := by[id]; !ok || c.Merged.After(cur.Merged) {
				by[id] = c
			}
		}
	}
	return by, unlinked
}

func sentBack(c Change) item {
	if c.Sent == nil {
		return item{kind: "unread"}
	}
	return item{v: float64(*c.Sent), known: true}
}

func unlinked(x *Q, _ string, _ items) any {
	_, n := x.linked()
	return n
}

var firstPass = query{
	from: func(x *Q) (out items) {
		by, _ := x.linked()
		return slices.DeleteFunc(finished(x, x.Since, x.Until, func(b *Brief, _ Move) item {
			c, ok := by[b.ID]
			if !ok {
				return item{kind: "drop"}
			}
			i := sentBack(c)
			if i.known && (i.v > 0 || b.lastVerdict() == fact.Fail || x.criticised(b.ID)) {
				i.kind = "again"
			}
			return i
		}), func(i item) bool { return i.kind == "drop" })
	},
	needs: []string{partChanges, partHistory, partFindings},
	cols: []col{
		{"n", countKnown},
		{"first_pass", func(_ *Q, _ string, s items) any { return s.passed() }},
		{"yield", ifAny(func(_ *Q, _ string, s items) any { return round(100*float64(s.passed())/float64(len(s.known())), 10) })},
		{"unlinked_excluded", unlinked},
	},
}

func (s items) passed() int { return len(s.known().of("")) }

func (b *Brief) lastVerdict() (v fact.Result) {
	for _, r := range b.Runs {
		if r.Verdict == fact.Pass || r.Verdict == fact.Fail {
			v = r.Verdict
		}
	}
	return v
}

// criticised: an open or closed finding names the brief.
func (x *Export) criticised(id fact.ID) bool {
	return slices.ContainsFunc(x.Findings, func(f Entry) bool {
		return slices.ContainsFunc(f.Affects, func(a string) bool { return strings.Replace(a, "/brief-", "/", 1) == string(id) })
	})
}

var reworkBuckets = []string{"0", "1", "2", "3+"}

var reviewRework = query{
	from: func(x *Q) (out items) {
		by, _ := x.linked()
		for _, id := range slices.Sorted(maps.Keys(by)) {
			out = append(out, sentBack(by[id]))
		}
		return out
	},
	needs: []string{partChanges},
	cols: []col{
		{"n", countKnown},
		{"unlinked_excluded", unlinked},
		{"mean_rounds", ifAny(func(_ *Q, _ string, s items) any { return round(s.sum()/float64(len(s.known())), 10) })},
		{"rounds_distribution", func(_ *Q, _ string, s items) any {
			n := map[string]int{}
			if len(s.known()) > 0 {
				for _, b := range reworkBuckets {
					n[b] = 0
				}
			}
			for _, i := range s.known() {
				n[reworkBuckets[min(int(i.v), 3)]]++
			}
			return n
		}},
	},
}

// decision-latency

var decisionLatency = query{
	from: func(x *Q) (out items) {
		for _, d := range x.Questions {
			switch {
			case d.Closed.IsZero():
				out = append(out, item{kind: "open", at: d.Opened, group: ""})
			case x.in(d.Closed) && !d.Closed.Before(d.Opened):
				out = append(out, item{kind: "answered", v: d.Closed.Sub(d.Opened).Hours(), known: true})
			}
		}
		return out
	},
	needs: []string{partQuestions},
	ok:    func(*Q, items) bool { return true }, // a queue that was read and is empty is a real zero
	cols: []col{
		{"latency", func(_ *Q, _ string, s items) any { return hours(s) }},
		{"wip", ofKind("open")},
		{"oldest_open_age_hours", func(x *Q, _ string, _ items) any {
			if o := x.oldestQuestion(); o != nil {
				return round(x.Now.Sub(o.Opened).Hours(), 10)
			}
			return nil
		}},
		{"oldest_open_issue", func(x *Q, _ string, _ items) any {
			if o := x.oldestQuestion(); o != nil {
				return o.Number
			}
			return nil
		}},
	},
}

func (x *Q) oldestQuestion() (out *Question) {
	for i := range x.Questions {
		if q := &x.Questions[i]; x.Unread[partQuestions] == "" && q.Closed.IsZero() && (out == nil || q.Opened.Before(out.Opened)) {
			out = q
		}
	}
	return out
}

// hours is the middle and the slow end of durations given in hours.
func hours(s items) Obj {
	n := len(s.known())
	if n == 0 {
		return Obj{{"state", stateUnknown}, {"n", 0}}
	}
	return Obj{{"unit", "hours"}, {"p50", round(s.quantile(0.5), 10)}, {"p90", round(s.quantile(0.9), 10)}, {"n", n}}
}

// cynefin

const untagged = "disorder"

var domains = []string{"clear", "complicated", "complex", "chaotic", untagged}

var cynefin = query{
	from: func(x *Q) (out items) {
		for _, b := range x.board() {
			if b.Status != fact.Done && b.Status != fact.Withdrawn && strings.HasPrefix(b.Schema, "brief-v") {
				d := b.Domain
				if !slices.Contains(domains, d) {
					d = untagged
				}
				out = append(out, item{group: d, kind: string(b.ID), known: d != untagged})
			}
		}
		return out
	},
	groups: names(domains), shape: mapped, in: "domains", needs: []string{partBriefs},
	cols: []col{{"briefs", count}, {"ids", func(_ *Q, g string, s items) any {
		if g != untagged {
			return nil
		}
		ids := []string{}
		for _, i := range s {
			ids = append(ids, i.kind)
		}
		slices.Sort(ids)
		return ids
	}}},
	extra: func(_ *Q, _ Obj, all items) Obj { return Obj{{"total", len(all)}} },
}

// autonomy

var autonomy = query{
	from: func(x *Q) (out items) {
		for _, c := range x.Changes {
			if x.in(c.Merged) {
				out = append(out, item{group: cmp.Or(c.Author.Kind, "unknown"), known: true, v: 1})
			}
		}
		return out
	},
	groups: names([]string{"app", "human", "unknown"}), shape: mapped, in: "merged_by", needs: []string{partChanges},
	cols:  []col{{"changes", count}},
	extra: func(_ *Q, _ Obj, all items) Obj { return Obj{{"total", len(all)}} },
}
