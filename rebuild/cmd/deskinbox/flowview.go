package main

import (
	"cmp"
	"fmt"
	"math"
	"strconv"
	"strings"
)

func number(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func countOf(n *int) string {
	if n == nil {
		return "n/a"
	}
	return strconv.Itoa(*n)
}

func ratioOf(r *float64) string {
	if r == nil {
		return "n/a"
	}
	return number(math.Round(*r*100) / 100)
}

func suffixed(s, mark string, when bool) string {
	if when {
		return s + mark
	}
	return s
}

func (m model) text() string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	list := func(head string, items []string) {
		line("%s", head)
		for _, s := range items {
			line("  - %s", s)
		}
	}
	line("pipeline flow — asOf %s · window %s\n", m.asOf, m.since)
	for _, r := range m.rows {
		head := "FLEET"
		if !r.fleet {
			head = "cell " + r.cell + " (" + r.root + ")"
		}
		line("== %s", suffixed(head, "  board "+r.sha, r.sha != ""))
		columns := func(cells ...string) {
			b.WriteString(" ")
			for i, width := range []int{12, 7, 7, 6, 6, 9} {
				b.WriteString(" " + cells[i] + strings.Repeat(" ", max(0, width-len(cells[i]))))
			}
			line(" %s", cells[6])
		}
		columns("STAGE", "COUNT", "QUEUE", "SLOTS", "RATIO", "DWELL", "NOTE")
		for _, s := range r.stages {
			note := s.capacity
			switch {
			case s.count == nil && s.na != "":
				note = "n/a — " + s.na
			case s.count == nil:
				note = "could-not-check: " + s.blind
			case s.partial:
				note = "AT LEAST — some cells unread"
			case s.queueBlind != "":
				note = "queue could-not-check (see below)"
			}
			columns(suffixed(s.name, " *", s.bottleneck), countOf(s.count), countOf(s.queue), countOf(s.slots), ratioOf(s.ratio),
				cmp.Or(s.dwell, "-"), note)
		}
		if r.capacity != "" {
			line("  %s", r.capacity)
		}
		flow := "  flow in window: arrivals " + countOf(r.arrivals) + " -> ... -> completions " + countOf(r.completions)
		line("\n%s", suffixed(flow, "   ["+r.flowBlind+"]", r.flowBlind != ""))
		line("  interior steps: %s", interiorNote)
		line("  dwell-weighted constraint (ToC): %s\n", cmp.Or(r.constraint, "n/a — "+r.judgedBy))
	}
	line("bottleneck (largest queue/slots ratio): %s   read %d of %d stages",
		cmp.Or(suffixed(m.bottleneck, " *", m.bottleneck != ""), "none named"), m.stagesRead, m.stagesTotal)
	line("advice: %s\n", m.advice)
	list("sources:", flowSources)
	if len(m.blind) > 0 {
		list("could-not-check:", m.blind)
	}
	line("\n%s", flowNote)
	return b.String()
}

// The diagram's measures: a gutter with the row's name, then a box for each stage.
const (
	boxWidth  = 116
	boxHeight = 66
	pitch     = 152
	gutter    = 132
	rowHeight = 96
)

func (s stage) box(x, top int) []string {
	class, center := "box", x+boxWidth/2
	text := func(class string, down int, value string) string {
		return fmt.Sprintf(`<text class="%s" x="%d" y="%d">%s</text>`, class, center, top+down, escape(value))
	}
	count := text("ct", 44, suffixed(countOf(s.count), "+", s.partial))
	switch {
	case s.count == nil && s.na != "":
		class, count = "box na", text("nat", 41, "n/a here")
	case s.count == nil:
		class, count = "box blind", text("cnc", 41, "could-not-check")
	}
	if s.bottleneck {
		class = "box bneck"
	}
	load := countOf(s.queue) + "/" + countOf(s.slots) + " · r " + ratioOf(s.ratio)
	switch {
	case s.slots == nil:
		load = "no pool"
	case s.queueBlind != "":
		load = "? of " + countOf(s.slots) + " slots"
	}
	out := []string{"<g>",
		fmt.Sprintf(`<rect class="%s" x="%d" y="%d" width="%d" height="%d" rx="7"/>`, class, x, top, boxWidth, boxHeight),
		text("st", 17, s.name), count, text("sub", 58, load)}
	if s.bottleneck {
		out = append(out, text("tag", -4, "bottleneck"))
	}
	return append(out, "</g>")
}

// arrow leads to the next stage, as thick as the flow measured; dashed where nothing measures it.
func arrow(flow *int, from, top int) []string {
	x1, x2, y := from+boxWidth, from+pitch, top+boxHeight/2
	class, width := "arr dash", 1.2
	if flow != nil {
		const thickest = 24
		class, width = "arr", 1.4+min(math.Abs(float64(*flow)), thickest)/thickest*4.6
	}
	out := []string{
		fmt.Sprintf(`<line class="%s" x1="%d" y1="%d" x2="%d" y2="%d" stroke-width="%s"/>`, class, x1, y, x2-8, y, number(width)),
		fmt.Sprintf(`<path class="ahp" d="M %d %s L %d %d L %d %s z"/>`, x2-9, number(float64(y)-4.5), x2, y, x2-9, number(float64(y)+4.5)),
	}
	if flow != nil {
		out = append(out, fmt.Sprintf(`<text class="wt" x="%s" y="%d">%d</text>`, number(float64(x1+x2)/2), y-6, *flow))
	}
	return out
}

func (m model) diagram() []string {
	last := len(stageDefs) - 1
	out := []string{
		fmt.Sprintf(`<svg class="flow" viewBox="0 0 %d %d" role="img" aria-labelledby="flowt flowd" preserveAspectRatio="xMinYMin meet">`,
			gutter+last*pitch+boxWidth+12, 12+len(m.rows)*rowHeight+14),
		`<title id="flowt">Pipeline flow by stage</title>`,
		`<desc id="flowd">Seven stages left to right — intake, todo, in-progress, review, ` +
			`implemented, verified, done — each box carrying the count now, the owning loop's ` +
			`queue against its pool slots, and the ratio. The same figures follow in the table ` +
			`below this diagram.</desc>`,
	}
	for i, r := range m.rows {
		top := 30 + i*rowHeight
		out = append(out, fmt.Sprintf(`<text class="cell" x="8" y="%d">%s</text>`, top+boxHeight/2, escape(r.title())))
		for k, s := range r.stages {
			out = append(out, s.box(gutter+k*pitch, top)...)
		}
		for k := range last {
			out = append(out, arrow(map[int]*int{0: r.arrivals, last - 1: r.completions}[k], gutter+k*pitch, top)...)
		}
	}
	return append(out, "</svg>")
}

const unread = `<span class="cncx">could-not-check</span>`

func (s stage) tableRow() string {
	head := escape(s.name)
	tr := "<tr>"
	if s.bottleneck {
		tr, head = `<tr class="bn">`, head+` <span class="rec">bottleneck</span>`
	}
	count, source := escape(countOf(s.count)), cmp.Or(s.source, s.capacity)
	switch {
	case s.count == nil && s.na != "":
		count, source = `<span class="nax">n/a</span>`, s.na
	case s.count == nil:
		count, source = unread, s.blind
	case s.partial:
		count += ` <abbr title="at least: one or more cells were unread">+</abbr>`
	}
	queue := countOf(s.queue)
	if s.queueBlind != "" {
		queue = markup(`<span class="cncx" title="%s">could-not-check</span>`, s.queueBlind)
	}
	return tr + `<th scope="row">` + head + "</th>" + markup("<td>%s</td>", s.label) + `<td class="n">` + count + `</td><td class="n">` + queue + "</td>" +
		markup(`<td class="n">%s</td><td class="n">%s</td><td class="n">%s</td><td class="src">%s</td></tr>`,
			countOf(s.slots), ratioOf(s.ratio), cmp.Or(s.dwell, "—"), source)
}

func (r row) table() []string {
	head, scope := "fleet", "across every cell read"
	if !r.fleet {
		head, scope = "cell "+escape(r.cell), "for this cell"
	}
	out := []string{
		"<h3>" + suffixed(head, markup(` <span class="sha">board %s</span>`, r.sha), r.sha != "") + "</h3>",
		`<div class="scroll"><table>`,
		"<caption>Stage counts " + scope + " — the same figures the diagram draws.</caption>",
		`<thead><tr><th scope="col">Stage</th><th scope="col">What it holds</th>` +
			`<th scope="col">Count</th><th scope="col">Queue</th><th scope="col">Slots</th>` +
			`<th scope="col">Ratio</th><th scope="col">Dwell</th><th scope="col">Source</th></tr></thead>`,
		"<tbody>",
	}
	for _, s := range r.stages {
		out = append(out, s.tableRow())
	}
	out = append(out, "</tbody></table></div>")
	if r.capacity != "" {
		out = append(out, markup(`<p class="flowmeta">%s</p>`, r.capacity))
	}
	flow := markup(`<p class="flowmeta">Flow in the window: arrivals <b>%s</b> into the pipeline, completions <b>%s</b> out of it`,
		countOf(r.arrivals), countOf(r.completions))
	return append(out,
		suffixed(flow, markup(` — <span class="cncx">%s</span>`, r.flowBlind), r.flowBlind != "")+
			markup(`. Interior steps: <span class="cncx">%s</span></p>`, interiorNote),
		markup(`<p class="flowmeta">Dwell-weighted constraint (Theory of Constraints, WIP × dwell): <b>%s</b> — %s</p>`,
			cmp.Or(r.constraint, "n/a"), r.judgedBy))
}

// html is the flow section of a page.
func (m model) html() []string {
	out := []string{`<section class="flow-sec">`, "<h2>Flow — how the system is performing</h2>",
		markup(`<p class="meta">asOf %s · window %s · read %s of %s capacity stages · %s cell(s)</p>`, m.asOf, m.since,
			strconv.Itoa(m.stagesRead), strconv.Itoa(m.stagesTotal), strconv.Itoa(m.cells))}
	out = append(append(out, m.diagram()...),
		`<p class="legend">Arrow thickness is the flow measured for the window; a dashed arrow `+
			`is a step no reader measures. A box outlined in the alert colour is a stage whose `+
			`reader failed — could-not-check, never zero. A faintly dotted box is a figure that `+
			`does not exist at that granularity, which is not the same thing.</p>`,
		markup(`<p class="advice"><b>%s</b> — %s</p>`, cmp.Or(m.bottleneck, "no bottleneck named"), m.advice))
	for _, r := range m.rows {
		out = append(out, r.table()...)
	}
	list := func(head, open string, items []string) {
		out = append(out, "<h3>"+head+"</h3>", open)
		for _, s := range items {
			out = append(out, markup("<li>%s</li>", s))
		}
		out = append(out, "</ul>")
	}
	list("Where these numbers come from", "<ul>", flowSources)
	if len(m.blind) > 0 {
		list("Could not check", `<ul class="cnclist">`, m.blind)
	}
	return append(out, markup(`<p class="honest">%s</p>`, flowNote), "</section>")
}
