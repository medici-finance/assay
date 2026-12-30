package report

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Q is one question: the export, the window it is about and the few choices a report offers.
type Q struct {
	*Export
	Since, Until time.Time
	Period       string // day, week or month
	Limit        int    // most intervals a median may rest on
	Standing     int    // days an open finding may stand
	Flood        int    // open findings the register can carry
	Files        map[string][]byte
	Dot          bool // the graph for Graphviz
}

// Report is one row of the table: a name people type and the query behind it.
type Report struct {
	Name, Doc string
	Answer    func(*Q) Obj
	Text      func(*Q, Obj) string // nil = the plain layout
}

// Defaults for what the question leaves open.
const (
	windowDays   = 28
	defaultLimit = 500
	standingDays = 7
	floodCount   = 7
)

// Ask fills in what q leaves open and answers it, as data and as text.
func (r *Report) Ask(q Q) (Obj, string) {
	if q.Until.IsZero() {
		q.Until = q.Now
	}
	if q.Since.IsZero() && r.Name != "verif-backlog" { // the curve starts where the record does
		q.Since = q.Until.AddDate(0, 0, -windowDays)
	}
	q.Period = cmp.Or(q.Period, "week")
	q.Limit = cmp.Or(q.Limit, defaultLimit)
	q.Standing = cmp.Or(q.Standing, standingDays)
	q.Flood = cmp.Or(q.Flood, floodCount)
	o := r.Answer(&q)
	if r.Text != nil {
		return o, r.Text(&q, o)
	}
	return o, Plain(r.Name, o)
}

// Obj is a JSON object that keeps its order.
type Obj []Field

type Field struct {
	Key string
	Val any
}

func (o Obj) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, f := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(f.Key)
		v, err := json.Marshal(f.Val)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Key, err)
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// Get returns the value under a key, or nil.
func (o Obj) Get(key string) any {
	for _, f := range o {
		if f.Key == key {
			return f.Val
		}
	}
	return nil
}

const (
	stateOK      = "ok"
	stateUnknown = "could-not-check"
)

// item is one selected fact: the group it counts in, when it happened, and how much of the
// measured thing it is. An item whose amount is not known is counted, never dropped.
type item struct {
	group string
	kind  string // for a report whose figures count different things
	at    time.Time
	v     float64
	known bool
}

type items []item

func (s items) known() items {
	return slices.DeleteFunc(slices.Clone(s), func(i item) bool { return !i.known })
}

// col is one figure over the items of a group. A nil answer leaves the key out.
type col struct {
	key string
	of  func(*Q, string, items) any
}

type shape uint8

const (
	flat    shape = iota // one group, its figures at the top level
	members              // each group is a member of the answer
	mapped               // one member holds a map of the groups
	listed               // one member holds a list of the groups, each naming itself
)

// query is a report that is a selection, a grouping and figures over the groups.
type query struct {
	from   func(*Q) items
	groups func(*Q) []string // every group in its order, those without items too
	shape  shape
	in     string // the member of a map or list
	name   string // what a listed group calls itself
	cols   []col
	needs  []string                 // parts of the export it cannot do without
	ok     func(*Q, items) bool     // nil = some item is known
	extra  func(*Q, Obj, items) Obj // more members, from the figures
}

func (q query) answer(x *Q) Obj {
	var all items
	why := x.unread(q.needs...)
	if why == "" {
		all = q.from(x)
	}
	good := why == "" && (q.ok == nil && len(all.known()) > 0 || q.ok != nil && q.ok(x, all))
	state := stateOK
	if !good {
		state = stateUnknown
	}
	out := append(x.head(), Field{"state", state})
	if why != "" {
		out = append(out, Field{"reason", why})
	}
	names := []string{""}
	if q.groups != nil {
		names = q.groups(x)
	}
	by := map[string]items{}
	for _, i := range all {
		by[i.group] = append(by[i.group], i)
	}
	var rows Obj
	for _, n := range names {
		row := Obj{}
		if q.shape == listed {
			row = append(row, Field{q.name, n})
		}
		for _, c := range q.cols {
			if why != "" {
				row = append(row, Field{c.key, nil}) // a zero would read as counted
			} else if v := c.of(x, n, by[n]); v != nil {
				row = append(row, Field{c.key, v})
			}
		}
		rows = append(rows, Field{n, row})
	}
	switch q.shape {
	case flat:
		out = append(out, rows[0].Val.(Obj)...)
	case members:
		out = append(out, rows...)
	case mapped:
		out = append(out, Field{q.in, rows})
	case listed:
		list := make([]Obj, len(rows))
		for i, r := range rows {
			list[i] = r.Val.(Obj)
		}
		out = append(out, Field{q.in, list})
	}
	if q.extra != nil {
		more := q.extra(x, rows, all)
		for i := range more {
			if _, count := more[i].Val.(int); count && why != "" {
				more[i].Val = nil
			}
		}
		out = append(out, more...)
	}
	return out
}

// unread says why one of the parts could not be read in full; "" when all were.
func (x *Export) unread(parts ...string) string {
	if slices.Contains(parts, partHistory) {
		parts = append(parts, partBriefs) // the history is that of the briefs that were read
	}
	for _, p := range parts {
		if x.Unread[p] != "" {
			return x.Unread[p]
		}
	}
	return ""
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func (x *Q) head() Obj {
	return Obj{{"generated", stamp(x.Now)}, {"window", x.window()}}
}

func (x *Q) window() Obj { return Obj{{"since", stamp(x.Since)}, {"until", stamp(x.Until)}} }

// in says whether a moment is in the window; the end is not.
func (x *Q) in(t time.Time) bool { return !t.IsZero() && !t.Before(x.Since) && t.Before(x.Until) }

func during(t, from, to time.Time) bool { return !t.Before(from) && t.Before(to) }

// Figures.

func count(_ *Q, _ string, s items) any { return len(s) }

func countKnown(_ *Q, _ string, s items) any { return len(s.known()) }

func countUnknown(_ *Q, _ string, s items) any { return len(s) - len(s.known()) }

func sum(_ *Q, _ string, s items) any { return s.sum() }

func (s items) sum() (n float64) {
	for _, i := range s.known() {
		n += i.v
	}
	return n
}

// ifAny leaves the figure out of a group in which nothing is known.
func ifAny(f func(*Q, string, items) any) func(*Q, string, items) any {
	return func(x *Q, g string, s items) any {
		if len(s.known()) == 0 {
			return nil
		}
		return f(x, g, s)
	}
}

func ifNone(v any) func(*Q, string, items) any {
	return func(_ *Q, _ string, s items) any {
		if len(s.known()) > 0 {
			return nil
		}
		return v
	}
}

func medianOf(_ *Q, _ string, s items) any { return round(s.median(), 10) }

func quantile(p float64) func(*Q, string, items) any {
	return func(_ *Q, _ string, s items) any { return round(s.quantile(p), 10) }
}

func (s items) sorted() []float64 {
	var out []float64
	for _, i := range s.known() {
		out = append(out, i.v)
	}
	slices.Sort(out)
	return out
}

func (s items) median() float64 {
	v := s.sorted()
	n := len(v)
	switch {
	case n == 0:
		return 0
	case n%2 == 1:
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}

func (s items) quantile(p float64) float64 {
	v := s.sorted()
	if len(v) == 0 {
		return 0
	}
	return v[min(int(float64(len(v))*p), len(v)-1)]
}

// round keeps 1/per of a unit, halves up.
func round(v, per float64) float64 { return float64(int64(v*per+0.5)) / per }

// Plain is the layout of every report without its own: one line per figure, one per row.
func Plain(name string, o Obj) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", name)
	plain(&b, o, "  ")
	return b.String()
}

func plain(b *strings.Builder, o Obj, indent string) {
	for _, f := range o {
		switch v := f.Val.(type) {
		case Obj:
			if line, ok := oneLine(v); ok {
				fmt.Fprintf(b, "%s%-20s %s\n", indent, f.Key, line)
				continue
			}
			fmt.Fprintf(b, "%s%s\n", indent, f.Key)
			plain(b, v, indent+"  ")
		case []Obj:
			fmt.Fprintf(b, "%s%s\n", indent, f.Key)
			for _, r := range v {
				if line, ok := oneLine(r); ok {
					fmt.Fprintf(b, "%s  %s\n", indent, line)
				} else {
					plain(b, r, indent+"  ")
				}
			}
		default:
			fmt.Fprintf(b, "%s%-20s %s\n", indent, f.Key, cell(v))
		}
	}
}

func oneLine(o Obj) (string, bool) {
	parts := make([]string, 0, len(o))
	for _, f := range o {
		switch f.Val.(type) {
		case Obj, []Obj:
			return "", false
		}
		parts = append(parts, f.Key+"="+cell(f.Val))
	}
	return strings.Join(parts, " "), true
}

func cell(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case nil:
		return "-"
	case []string:
		return strings.Join(v, ", ")
	}
	b, _ := json.Marshal(v)
	return string(b)
}
