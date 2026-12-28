package report

import (
	"slices"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// dora is the per-stream view. A stream's figures come from its briefs; restore time exists only
// for the whole repository, so it is not here.
var dora = query{
	from: func(x *Q) (out items) {
		for i := range x.Briefs {
			b := &x.Briefs[i]
			g := b.ID.Stream()
			var delivered time.Time
			done := false
			for _, m := range b.Moves {
				if m.Guess {
					continue
				}
				if m.To == fact.Implemented && delivered.IsZero() {
					delivered = m.At
				}
				if !x.in(m.At) {
					continue
				}
				if m.To == fact.Done && !done {
					done = true
					out = append(out, item{group: g, kind: "done", v: m.At.Sub(delivered).Hours(), known: !delivered.IsZero()})
				}
			}
		}
		return out
	},
	groups: (*Q).activeStreams, shape: listed, in: "streams", name: "stream", needs: []string{partHistory},
	cols: []col{
		{"finished", ofKind("done")},
		{"per_week", func(x *Q, _ string, s items) any {
			return round(float64(s.kind("done"))/(x.Until.Sub(x.Since).Hours()/24/7), 10)
		}},
		{"lead_hours", func(_ *Q, _ string, s items) any { return hours(s) }},
		{"change_failure_rate", func(*Q, string, items) any { return nil }}, // nothing says which stream a bug belongs to
		{"few", func(_ *Q, _ string, s items) any { return s.kind("done") < fewest }},
	},
}

func intervals(x *Q, kind string) (out items) {
	for _, i := range x.Intervals {
		if i.Kind == kind && x.in(i.End) {
			out = append(out, item{at: i.End, v: float64(i.Seconds) / 3600, known: true})
		}
	}
	return out
}

func doraTiming(x *Q) Obj {
	if why := x.unread(partIntervals); why != "" {
		none := Obj{{"state", stateUnknown}, {"n", nil}}
		return append(x.head(), Field{"reason", why}, Field{"change_lead_time", none}, Field{"time_to_restore", none})
	}
	return append(x.head(), Field{"change_lead_time", hours(intervals(x, "lead"))}, Field{"time_to_restore", hours(intervals(x, "restore"))})
}

const (
	stateMeasured = "measured"
	statePartial  = "partial"

	feedReason = "This feed has only what the project itself records. Deployment frequency comes from elsewhere and is left out on purpose. " +
		"A metric that says could-not-check has no records in the window: it is unread, not zero."
	needLead    = "recorded pull-request commit-to-merge times; the log holds none for this window"
	needRestore = "recorded red-to-green times of the main branch; the log holds none for this window"
	needCause   = "a link from each bug to the change that caused it; this divides the bugs reported in the window by the merges in it"
	needMerges  = "pull requests merged in the window, to divide by"
	atLimit     = "over the limit the newest records in the window are used and the metric is marked partial"
)

// doraFeed keeps the shape its readers validate field by field.
func doraFeed(x *Q) Obj {
	metrics := Obj{
		{"change_failure_rate", x.failureRate()},
		{"change_lead_time", x.timing("lead", needLead)},
		{"time_to_restore", x.timing("restore", needRestore)},
	}
	measured, computed := 0, 0
	for _, m := range metrics {
		switch m.Val.(Obj).Get("state") {
		case stateMeasured:
			measured++
			computed++
		case statePartial:
			computed++
		}
	}
	out := Obj{{"generated", stamp(x.Now)}, {"since", stamp(x.Since)}, {"until", stamp(x.Until)}}
	switch {
	case measured == len(metrics):
		out = append(out, Field{"state", stateMeasured})
	case computed > 0:
		out = append(out, Field{"state", statePartial}, Field{"reason", feedReason})
	default:
		out = append(out, Field{"state", stateUnknown}, Field{"reason", feedReason})
	}
	limit := func(metric, probe string, n any, at string) Obj {
		return Obj{{"applies_to", []string{metric}}, {"probe", probe}, {"limit", n}, {"behaviour_at_limit", at}}
	}
	return append(out, Field{"caps", []Obj{
		limit("change_lead_time", "recorded pull-request commit-to-merge times", x.Limit, atLimit),
		limit("time_to_restore", "recorded red-to-green times of the main branch", x.Limit, atLimit),
		limit("change_failure_rate", "issues labelled bug and merged pull requests", nil, "a list the forge cuts off gives no figure"),
	}}, Field{"metrics", metrics})
}

// metric is one figure of the feed. Without a value it is null, never zero; with needs it is partial.
func metric(value *float64, unit string, needs []string, sample map[string]float64) Obj {
	out := Obj{{"computed", value != nil}}
	if len(needs) > 0 {
		out = append(out, Field{"needs", needs})
	}
	state := stateMeasured
	switch {
	case value == nil:
		state = stateUnknown
	case len(needs) > 0:
		state = statePartial
	}
	out = append(out, Field{"state", state}, Field{"value", value}, Field{"unit", unit})
	if sample != nil {
		out = append(out, Field{"sample", sample})
	}
	return out
}

func (x *Q) timing(kind, need string) Obj {
	s := intervals(x, kind)
	if len(s) == 0 {
		return metric(nil, "hours", []string{need}, nil)
	}
	var needs []string
	if x.Limit > 0 && len(s) > x.Limit {
		slices.SortStableFunc(s, func(a, b item) int { return a.at.Compare(b.at) })
		s = s[len(s)-x.Limit:]
		needs = []string{"more records than the limit allows; this covers the newest of them"}
	}
	p50 := round(s.quantile(0.5), 10)
	return metric(&p50, "hours", needs, map[string]float64{
		"n": float64(len(s)), "p50_hours": p50, "p90_hours": round(s.quantile(0.9), 10), "cap": float64(x.Limit)})
}

// failureRate is the bugs reported in the window over the pull requests merged in it. Half a list
// of either gives no figure.
func (x *Q) failureRate() Obj {
	merged, bugs := 0, 0
	for _, c := range x.Changes {
		if x.in(c.Merged) {
			merged++
		}
	}
	for _, b := range x.Bugs {
		if x.in(b.Opened) {
			bugs++
		}
	}
	for _, part := range []struct{ name, what string }{{partChanges, "the merged pull requests: "}, {partBugs, "the issues that report a bug: "}} {
		if why := x.Unread[part.name]; why != "" {
			return metric(nil, "ratio", []string{part.what + why}, nil)
		}
	}
	if merged == 0 {
		return metric(nil, "ratio", []string{needMerges}, nil)
	}
	rate := round(float64(bugs)/float64(merged), 10000)
	return metric(&rate, "ratio", []string{needCause}, map[string]float64{"merges": float64(merged), "bug_issues": float64(bugs)})
}
