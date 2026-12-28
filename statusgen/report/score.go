package report

import (
	"math"
	"slices"
	"time"
)

const (
	bandDays = 90
	weekDays = 7
)

// part is one of the four dimensions. Its score is 0 to 100, or nil with the reason.
type part struct {
	name  string
	score *float64
	why   string
}

func scored(name string, share float64) part {
	v := round(100*min(1, max(0, share)), 10)
	return part{name: name, score: &v}
}

// band is where the slow and the fast tenth of the past observations lie.
type band struct {
	lo, hi float64
	n      int // -1 = could not be read
}

func bandOf(s items, per float64) band {
	return band{round(s.quantile(0.1), per), round(s.quantile(0.9), per), len(s.known())}
}

func (b band) ok() bool { return b.n >= fewest }

func (b band) obj() Obj {
	switch {
	case b.n < 0:
		return Obj{{"n", nil}, {"state", stateUnknown}}
	case !b.ok():
		return Obj{{"n", b.n}, {"state", stateUnknown}}
	}
	return Obj{{"band_lo", b.lo}, {"band_hi", b.hi}, {"n", b.n}, {"state", stateOK}}
}

// against places a figure in the band; it needs enough past and a band with some width.
func (b band) against(name string, share func() float64) part {
	switch {
	case !b.ok():
		return part{name: name, why: name + ": too few observations in the last 90 days"}
	case b.hi <= b.lo:
		return part{name: name, why: name + ": the last 90 days have no spread to compare with"}
	}
	return scored(name, share())
}

// score is the geometric mean of the dimensions that can be measured. One that cannot is named
// as missing and is not counted as zero.
func score(x *Q) Obj {
	from := x.Until.AddDate(0, 0, -bandDays)
	inputs, bands := Obj{}, Obj{{"since", stamp(from)}, {"until", stamp(x.Until)}}
	parts := []part{x.speed(from, &inputs, &bands), x.flow(&inputs), x.quality(&inputs), x.worth(from, &inputs, &bands)}

	product, n := 1.0, 0
	var missing []string
	subs := Obj{}
	for _, p := range parts {
		o := Obj{{"score", p.score}, {"state", stateOK}}
		if p.score == nil {
			missing = append(missing, p.name)
			o = Obj{{"score", nil}, {"state", stateUnknown}, {"reason", p.why}}
		} else {
			product *= *p.score
			n++
		}
		subs = append(subs, Field{p.name, o})
	}
	out := x.head()
	if why := x.unread(partHistory, partChanges, partQuestions, partFindings); why != "" {
		out = append(out, Field{"state", stateUnknown}, Field{"reason", why}, Field{"score", nil})
	} else if n == 0 {
		out = append(out, Field{"state", stateUnknown}, Field{"score", nil})
	} else {
		out = append(out, Field{"state", stateOK}, Field{"score", round(math.Pow(product, 1/float64(n)), 10)})
	}
	out = append(out, Field{"incomplete", missing != nil})
	if missing != nil {
		slices.Sort(missing)
		out = append(out, Field{"missing", missing})
	}
	return append(out, Field{"subscores", subs}, Field{"inputs", inputs}, Field{"baseline_window", bands})
}

func (x *Q) speed(from time.Time, inputs, bands *Obj) part {
	now, past := finished(x, x.Since, x.Until, leadDays).known(), bandOf(finished(x, from, x.Until, leadDays), 10)
	if x.unread(partHistory) != "" {
		past.n = -1
	}
	*bands = append(*bands, Field{"speed", past.obj()})
	if len(now) == 0 || past.n < 0 {
		*inputs = append(*inputs, Field{"speed", band{n: min(0, past.n)}.obj()})
		return part{name: "speed", why: "speed: nothing with a known start was finished in the window"}
	}
	mid := round(now.median(), 10)
	*inputs = append(*inputs, Field{"speed", Obj{{"median_lead_days", mid}, {"n", len(now)}, {"state", stateOK}}})
	return past.against("speed", func() float64 { return (past.hi - mid) / (past.hi - past.lo) })
}

func (x *Q) flow(inputs *Obj) part {
	a := flowEfficiency.answer(x)
	e, ok := a.Get("efficiency").(float64)
	if !ok {
		*inputs = append(*inputs, Field{"flow", Obj{{"state", stateUnknown}}})
		return part{name: "flow", why: "flow: too few finished intervals in the window"}
	}
	*inputs = append(*inputs, Field{"flow", Obj{{"efficiency", e}, {"state", stateOK}}})
	return scored("flow", e)
}

func (x *Q) quality(inputs *Obj) part {
	a := firstPass.answer(x)
	n, _ := a.Get("n").(int)
	good, _ := a.Get("first_pass").(int)
	in := Obj{{"first_pass", good}, {"n", n}}
	if a.Get("n") == nil {
		in = Obj{{"first_pass", nil}, {"n", nil}}
	}
	if n == 0 {
		*inputs = append(*inputs, Field{"quality", append(in, Field{"state", stateUnknown})})
		return part{name: "quality", why: "quality: no finished brief with a readable pull request"}
	}
	yield := float64(good) / float64(n)
	*inputs = append(*inputs, Field{"quality", append(in, Field{"yield", round(yield, 10000)}, Field{"state", stateOK})})
	return scored("quality", yield)
}

// worth is finished points per hour that questions waited for a person.
func (x *Q) worth(from time.Time, inputs, bands *Obj) part {
	done := finished(x, x.Since, x.Until, points).in("authored").sum()
	in := Obj{{"throughput_points", done}}
	if x.unread(partHistory) != "" {
		in = Obj{{"throughput_points", nil}}
	}
	waited := x.waited(x.Since, x.Until)
	if x.unread(partQuestions, partHistory) != "" || waited == 0 {
		*inputs = append(*inputs, Field{"value", append(in, Field{"state", stateUnknown})})
		none := band{}
		if x.unread(partQuestions, partHistory) != "" {
			none.n = -1
		}
		*bands = append(*bands, Field{"value", none.obj()})
		return part{name: "value", why: "value: no answered question to a person could be read in the window"}
	}
	var weeks items
	for end := x.Until; end.After(from); end = end.AddDate(0, 0, -weekDays) {
		start := end.AddDate(0, 0, -weekDays)
		if h := x.waited(start, end); h > 0 {
			weeks = append(weeks, item{v: finished(x, start, end, points).in("authored").sum() / h, known: true})
		}
	}
	past, rate := bandOf(weeks, 10000), done/waited
	*inputs = append(*inputs, Field{"value", append(in, Field{"decision_hours", round(waited, 10)}, Field{"v_raw", round(rate, 10000)}, Field{"state", stateOK})})
	*bands = append(*bands, Field{"value", past.obj()})
	return past.against("value", func() float64 { return (rate - past.lo) / (past.hi - past.lo) })
}

func (x *Q) waited(from, to time.Time) (h float64) {
	for _, d := range x.Questions {
		if !d.Closed.IsZero() && during(d.Closed, from, to) && !d.Closed.Before(d.Opened) {
			h += d.Closed.Sub(d.Opened).Hours()
		}
	}
	return h
}
