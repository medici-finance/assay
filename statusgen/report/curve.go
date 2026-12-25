package report

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// periodStart is the first moment of the day, week (from Monday) or month t is in.
func periodStart(t time.Time, period string) time.Time {
	y, m, d := t.UTC().Date()
	switch period {
	case "day":
	case "month":
		d = 1
	default:
		d -= (int(t.UTC().Weekday()) + 6) % 7
	}
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func periodNext(t time.Time, period string) time.Time {
	switch period {
	case "day":
		return t.AddDate(0, 0, 1)
	case "month":
		return t.AddDate(0, 1, 0)
	}
	return t.AddDate(0, 0, 7)
}

// backlog counts, at the end of every period, the briefs that were delivered and not closed.
func backlog(x *Q) Obj {
	var times []time.Time
	x.moved(func(_ *Brief, m Move) { times = append(times, m.At) })
	points := []Obj{}
	if x.unread(partHistory) == "" && len(times) >= 2 {
		first, last := slices.MinFunc(times, time.Time.Compare), slices.MaxFunc(times, time.Time.Compare)
		if x.Since.After(first) {
			first = x.Since
		}
		for at := periodStart(first, x.Period); !at.After(last); {
			next := periodNext(at, x.Period)
			n := 0
			for i := range x.Briefs {
				if s, _ := x.Briefs[i].at(next.Add(-time.Nanosecond)); s == fact.Implemented || s == fact.Verified {
					n++
				}
			}
			points = append(points, Obj{{"period", at.Format(time.DateOnly)}, {"backlog", n}})
			at = next
		}
	}
	state := stateOK
	if len(points) == 0 {
		state = stateUnknown
	}
	var seen any
	if x.unread(partHistory) == "" {
		seen = len(times)
	}
	return Obj{{"generated", stamp(x.Now)}, {"state", state}, {"period", x.Period}, {"transitions", seen}, {"points", points}}
}

// backlogText keeps the first line and the two columns its readers look for.
func backlogText(x *Q, o Obj) string {
	points := o.Get("points").([]Obj)
	if len(points) == 0 {
		return "insufficient history — need at least two recorded transitions to form a backlog curve\n"
	}
	var b strings.Builder
	name := map[string]string{"day": "daily", "week": "weekly", "month": "monthly"}[x.Period]
	fmt.Fprintf(&b, "statusgen --verif-backlog — awaiting-verification backlog curve (%s)\n", name)
	fmt.Fprintf(&b, "%d periods · %d transitions\n\n%-12s %8s\n", len(points), o.Get("transitions"), "period", "backlog")
	var v []int
	for _, p := range points {
		n := p.Get("backlog").(int)
		v = append(v, n)
		fmt.Fprintf(&b, "%-12s %8d\n", p.Get("period"), n)
	}
	fmt.Fprintf(&b, "\nawaiting-verification backlog:   %s  (%d → %d)\n", spark(v), v[0], v[len(v)-1])
	return b.String()
}

func spark(v []int) string {
	bars := []rune("▁▂▃▄▅▆▇█")
	lo, hi := slices.Min(v), slices.Max(v)
	var b strings.Builder
	for _, n := range v {
		i := len(bars) / 2
		if hi > lo {
			i = (n - lo) * (len(bars) - 1) / (hi - lo)
		}
		b.WriteRune(bars[i])
	}
	return b.String()
}
