package report

import (
	"cmp"
	"fmt"
	"html/template"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

const (
	oldInQueue = 3 * day
	oldAtHand  = 7 * day
)

// health is the first row that fires; the last always does.
var health = []struct {
	color, why string
	fires      func(*Q, Stream, []*Brief) bool
}{
	{"red", "a P0 stream has an open finding", func(x *Q, s Stream, _ []*Brief) bool {
		return s.Priority == "P0" && x.openFinding(s.Name) != ""
	}},
	{"unknown", "it could not be read in full", func(x *Q, _ Stream, _ []*Brief) bool { return x.unread(partBriefs, partHistory, partFindings) != "" }},
	{"red", "work in progress has not moved for a week", func(x *Q, _ Stream, briefs []*Brief) bool {
		return x.stale(briefs, oldAtHand, fact.InProgress) > 0
	}},
	{"amber", "two or more delivered briefs have waited over three days", func(x *Q, _ Stream, briefs []*Brief) bool {
		return x.stale(briefs, oldInQueue, fact.Implemented, fact.Verified) >= 2
	}},
	{"amber", "a brief that nothing holds back has waited over three days", func(x *Q, _ Stream, briefs []*Brief) bool {
		var free []*Brief
		for _, b := range briefs {
			if b.Status == fact.Todo && x.holds(b) == "" {
				free = append(free, b)
			}
		}
		return x.stale(free, oldInQueue, fact.Todo) > 0
	}},
	{"green", "", func(*Q, Stream, []*Brief) bool { return true }},
}

func (x *Q) stale(briefs []*Brief, over time.Duration, in ...fact.Status) (n int) {
	for _, b := range briefs {
		if at, ok := b.entered(); ok && slices.Contains(in, b.Status) && x.Until.Sub(at) > over {
			n++
		}
	}
	return n
}

func (x *Q) openFinding(stream string) string {
	for _, f := range x.Findings {
		if f.Status != "resolved" && slices.ContainsFunc(f.Affects, func(a string) bool { return fact.ID(a).Stream() == stream }) {
			return f.ID
		}
	}
	return ""
}

// holds is the first unfinished brief that b depends on.
func (x *Q) holds(b *Brief) string {
	for _, d := range b.Depends {
		for i := range x.Briefs {
			if t := &x.Briefs[i]; string(t.ID) == d && t.Status != fact.Verified && t.Status != fact.Done {
				return d
			}
		}
	}
	return ""
}

func roadmap(x *Q) Obj {
	by := map[string][]*Brief{}
	for _, b := range x.board() {
		if b.Status != fact.Withdrawn {
			by[b.ID.Stream()] = append(by[b.ID.Stream()], b)
		}
	}
	list, exceptions := []Obj{}, []Obj{}
	streams := slices.Clone(x.Streams)
	slices.SortStableFunc(streams, func(a, b Stream) int {
		return cmp.Or(cmp.Compare(cmp.Or(a.Priority, "P9"), cmp.Or(b.Priority, "P9")), cmp.Compare(a.Name, b.Name))
	})
	for _, s := range streams {
		if s.Archived {
			continue
		}
		briefs := by[s.Name]
		stage := Obj{}
		for _, st := range stages {
			n := 0
			for _, b := range briefs {
				if b.Status == st {
					n++
				}
			}
			var seen any = "?"
			if x.unread(partBriefs) == "" {
				seen = n
			}
			stage = append(stage, Field{string(st), seen})
		}
		row := Obj{{"stream", s.Name}, {"title", s.Title}, {"serves", s.Serves}, {"priority", s.Priority}, {"status", s.Status}}
		for _, h := range health {
			if h.fires(x, s, briefs) {
				row = append(row, Field{"health", h.color}, Field{"why", h.why})
				if h.color != "green" {
					exceptions = append(exceptions, Obj{{"stream", s.Name}, {"health", h.color}, {"why", h.why}})
				}
				break
			}
		}
		row = append(row, Field{"stages", stage}, Field{"next_wave", nextWave(briefs)}, Field{"blocker", x.blocker(s, briefs)}, Field{"moves", x.moves(briefs)})
		list = append(list, row)
	}
	return Obj{{"generated", stamp(x.Now)}, {"window", x.window()}, {"exceptions", exceptions}, {"streams", list}}
}

func nextWave(briefs []*Brief) any {
	var w any
	for _, b := range briefs {
		if n, ok := w.(int); b.Status == fact.Todo && (!ok || b.Wave < n) {
			w = b.Wave
		}
	}
	return w
}

func (x *Q) blocker(s Stream, briefs []*Brief) string {
	if f := x.openFinding(s.Name); f != "" {
		return "finding " + f
	}
	for _, b := range briefs {
		if b.Status == fact.Blocked {
			return string(b.ID) + " is blocked"
		}
	}
	for _, b := range briefs {
		if d := x.holds(b); b.Status == fact.Todo && d != "" {
			return string(b.ID) + " waits for " + d
		}
	}
	return ""
}

// moves lists what changed state in the window: the last step of each brief.
func (x *Q) moves(briefs []*Brief) []string {
	out := []string{}
	for _, b := range briefs {
		last := ""
		for _, m := range b.Moves {
			if !m.Guess && x.in(m.At) {
				last = fmt.Sprintf("%s → %s", b.ID.Num(), m.To)
			}
		}
		if last != "" {
			out = append(out, last)
		}
	}
	return out
}

var page = template.Must(template.New("roadmap").Funcs(template.FuncMap{
	"get": func(o Obj, key string) any { return o.Get(key) },
}).Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><title>Roadmap {{.Repo}}</title>
<style>
body{font:15px/1.5 system-ui,sans-serif;margin:2rem auto;max-width:76rem;padding:0 1rem;color:#1d2430;background:#fff}
table{border-collapse:collapse;width:100%}th,td{text-align:left;vertical-align:top;padding:.4rem .6rem;border-bottom:1px solid #d9dee6}
td.n{text-align:right;font-variant-numeric:tabular-nums}.red{color:#a4001d}.amber{color:#8a5300}.green{color:#1b6b3a}small{color:#5a6577}
</style>
<h1>Roadmap <small>{{.Repo}}</small></h1>
<p>{{.Since}} to {{.Until}}, generated {{.Now}}.</p>
<h2>Exceptions</h2>
{{if .Exceptions}}<table><tr><th>Stream<th>Health<th>Why</tr>
{{range .Exceptions}}<tr><td><a href="#{{get . "stream"}}">{{get . "stream"}}</a><td class="{{get . "health"}}">{{get . "health"}}<td>{{get . "why"}}</tr>
{{end}}</table>{{else if .Rows}}<p>No exceptions: every stream is green.</p>{{else}}<p>No stream was read.</p>{{end}}
<h2>Streams</h2>
<table><tr><th>Stream<th>Serves<th>Health{{range .Stages}}<th>{{.}}{{end}}<th>Next wave<th>Held by<th>Moved in the window</tr>
{{range .Rows}}<tr id="{{get . "stream"}}"><td><b>{{get . "stream"}}</b> {{get . "priority"}}<br><small>{{get . "title"}}</small><td>{{get . "serves"}}
<td class="{{get . "health"}}">{{get . "health"}}<br><small>{{get . "why"}}</small>{{range get . "stages"}}<td class="n">{{.Val}}{{end}}
<td class="n">{{$w := get . "next_wave"}}{{if ne $w nil}}{{$w}}{{end}}<td>{{get . "blocker"}}<td>{{range get . "moves"}}{{.}}<br>{{end}}</tr>
{{end}}</table></html>
`))

// roadmapPage is the one page a cadence job stores: no scripts, no links that can break.
func roadmapPage(x *Q, o Obj) string {
	var b strings.Builder
	err := page.Execute(&b, map[string]any{"Repo": x.Repo, "Since": x.Since.Format(time.DateOnly), "Until": x.Until.Format(time.DateOnly),
		"Now": stamp(x.Now), "Stages": stages, "Exceptions": o.Get("exceptions"), "Rows": o.Get("streams")})
	if err != nil {
		panic(err) // the template and its data are both ours
	}
	return b.String()
}

// ClosedPeriod is the last whole week or month before now, and its name.
func ClosedPeriod(now time.Time, period string) (since, until time.Time, name string) {
	until = periodStart(now, period)
	if period == "month" {
		since = until.AddDate(0, -1, 0)
		return since, until, since.Format("2006-01")
	}
	since = until.AddDate(0, 0, -7)
	y, w := since.ISOWeek()
	return since, until, fmt.Sprintf("%d-W%02d", y, w)
}
