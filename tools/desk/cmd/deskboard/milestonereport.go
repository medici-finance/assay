package main

// milestonereport.go — `deskboard milestones` over one milestone-report/v1
// document: JSON, a text table (--table) or a self-contained page (--html).
//
// The renderer consumes the document `statusgen milestone-report` wrote. It
// derives no lifecycle, readiness or acceptance: an unknown reading stays a gap,
// zero remaining work never reads as accepted, and a provisional path says so.

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/streamview"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

//go:embed milestonereport.html.tmpl
var milestoneReportPage string

const countsNotice = "Counts are briefs. They do not measure effort or a share of usable capability."

type milestoneReportOut struct {
	Header
	Report *streamview.MilestoneReport `json:"report"`
	// Disagreements are contradictions between readings of different age. Both
	// readings stay on the page; neither is corrected.
	Disagreements []string `json:"disagreements,omitempty"`
	// WithheldEvidence lists the refs whose evidence names a repository outside
	// the board's allow-list; the locator itself is never echoed.
	WithheldEvidence []string `json:"withheldEvidence,omitempty"`
	WithheldLocators int      `json:"withheldLocators"`
}

type countLine struct {
	Name string
	Get  func(*streamview.ReportCounts) int
}

var (
	reportLines = []countLine{
		{"Total work", func(c *streamview.ReportCounts) int { return c.TotalWork }},
		{"All work remaining", func(c *streamview.ReportCounts) int { return c.Remaining }},
		{"Not started", func(c *streamview.ReportCounts) int { return c.NotStarted }},
		{"Being implemented", func(c *streamview.ReportCounts) int { return c.BeingImplemented }},
		{"Awaiting verification", func(c *streamview.ReportCounts) int { return c.AwaitingVerification }},
		{"Awaiting final approval", func(c *streamview.ReportCounts) int { return c.AwaitingFinalApproval }},
	}
	reportDisclosures = []countLine{
		{"Blocked (in remaining)", func(c *streamview.ReportCounts) int { return c.Blocked }},
		{"Withdrawn", func(c *streamview.ReportCounts) int { return c.Withdrawn }},
	}
)

// cmdMilestoneReport renders one decoded document. A repository outside the
// allow-list is refused without naming it.
func cmdMilestoneReport(hdr Header, file string, data []byte) (*Report, error) {
	r, err := streamview.DecodeMilestoneReport(data)
	if err != nil {
		why := flatMilestoneErr(err.Error())
		if namesHiddenRepo(data) {
			why = "the report is invalid; the detail is withheld because the report names a repository outside the board's allow-list"
		}
		return nil, deskkit.Refused("refused: milestones: " + inert(file, 80) + ": " + why)
	}
	if !deskkit.IsAllowedRepo(r.Repo) {
		return nil, deskkit.Refused("refused: milestones: " + inert(file, 80) + ": the report is about a repository outside the board's allow-list")
	}
	out := milestoneReportOut{Header: hdr, Report: r}
	out.withhold()
	out.Disagreements = reportDisagreements(r)
	return &Report{
		value:  out,
		render: func(w io.Writer) { renderMilestoneReport(w, out) },
		html:   func(w io.Writer) error { return renderMilestonePage(w, out) },
		detail: fmt.Sprintf("milestone-report unfinished=%d completed=%d coverage=%s withheldLocators=%d", len(r.Unfinished), len(r.Completed), r.Coverage, out.WithheldLocators),
	}, nil
}

// namesHiddenRepo reads a refused document leniently and reports whether it is
// about, or cites, a repository the board may not name. The decoder's error
// quotes the document, so it is shown only when this is false.
func namesHiddenRepo(data []byte) bool {
	var r streamview.MilestoneReport
	_ = json.Unmarshal(data, &r) // a refused document still yields the members that parsed
	o := milestoneReportOut{Report: &r}
	o.withhold()
	return r.Repo != "" && !deskkit.IsAllowedRepo(r.Repo) || o.WithheldLocators > 0
}

// withhold removes every locator the board may not show and counts it.
func (o *milestoneReportOut) withhold() {
	drop := func(owner string) {
		o.WithheldLocators++
		o.WithheldEvidence = appendUnique(o.WithheldEvidence, owner)
	}
	r := o.Report
	keep := r.Provenance.Sources[:0]
	for _, s := range r.Provenance.Sources {
		if deskkit.IsAllowedRepo(s.Repo) {
			keep = append(keep, s)
		} else {
			o.WithheldLocators++
		}
	}
	r.Provenance.Sources = keep
	if m := r.Milestone; m != nil {
		shown := m.Evidence[:0]
		for _, e := range m.Evidence {
			if _, ok := evidenceLocator(e); ok {
				shown = append(shown, e)
			} else {
				drop(m.Ref)
			}
		}
		m.Evidence = shown
	}
	for _, nodes := range [][]streamview.ReportNode{r.Unfinished, r.Completed} {
		for i := range nodes {
			if e := nodes[i].Evidence; e != nil {
				if _, ok := evidenceLocator(*e); !ok {
					nodes[i].Evidence = nil
					drop(nodes[i].Ref)
				}
			}
		}
	}
}

// reportDisagreements compares the latest history reading with the current
// records. Both count the expanded plan. History leaves withdrawn briefs out of
// remaining work, so they are left out here too; a reading that could not read
// every lifecycle is marked incomplete and proves no disagreement.
func reportDisagreements(r *streamview.MilestoneReport) []string {
	last := r.Points[len(r.Points)-1]
	if r.Milestone == nil || last.Counts == nil || last.Incomplete || r.Milestone.Work.State != streamview.WorkKnown {
		return nil
	}
	now := r.Milestone.Work.Remaining
	for _, n := range r.Unfinished {
		if n.Status == "withdrawn" && slices.Contains(r.Milestone.Work.Pending, n.Ref) {
			now-- // withdrawn-not-remaining
		}
	}
	if now != last.Counts.Remaining {
		return []string{fmt.Sprintf("The latest history reading (%s) has %d remaining; the current records have %d. History is behind the records or was read at another revision.",
			inert(last.Label, 40), last.Counts.Remaining, now)}
	}
	return nil
}

// acceptanceLine states the outcome apart from the work count.
func acceptanceLine(r *streamview.MilestoneReport) string {
	m := r.Milestone
	if m == nil {
		return "Could not check: the milestone record was not read."
	}
	switch m.Acceptance.State {
	case streamview.AcceptanceAccepted:
		return "Accepted."
	case streamview.AcceptanceOutstanding:
		if m.Work.State == streamview.WorkKnown && m.Work.Remaining == 0 {
			return "Acceptance outstanding. No briefs remain, but the outcome has not been accepted." // outstanding-at-zero
		}
		return "Acceptance outstanding."
	case streamview.AcceptanceNotDue:
		return "Not due: work remains before acceptance can be sought."
	}
	s := "Could not check"
	if m.Acceptance.State != streamview.AcceptanceCouldNotCheck {
		s = m.Acceptance.State
	}
	if m.Acceptance.Reason != "" {
		s += ": " + inert(m.Acceptance.Reason, 160)
	}
	return s + "."
}

func reportWork(r *streamview.MilestoneReport) string {
	if r.Milestone == nil {
		return "unknown (the milestone record was not read)"
	}
	return workCell(r.Milestone.Work)
}

func countCell(p streamview.ReportPoint, l countLine) string {
	if p.Counts == nil {
		return "unknown" // unknown-cell
	}
	s := fmt.Sprint(l.Get(p.Counts))
	if p.Incomplete {
		s += "*"
	}
	return s
}

func nodeEvidence(o milestoneReportOut, n streamview.ReportNode) string {
	if n.Evidence != nil {
		loc, _ := evidenceLocator(*n.Evidence)
		return loc
	}
	if slices.Contains(o.WithheldEvidence, n.Ref) {
		return withheldLocator
	}
	return "none recorded"
}

func openRequirements(r *streamview.MilestoneReport) []streamview.ReportRequirement {
	var out []streamview.ReportRequirement
	for _, q := range r.Requirements {
		if q.State != streamview.RequirementSatisfied { // satisfied-hidden
			out = append(out, q)
		}
	}
	return out
}

func satisfiedRequirements(r *streamview.MilestoneReport) []streamview.ReportRequirement {
	var out []streamview.ReportRequirement
	for _, q := range r.Requirements {
		if q.State == streamview.RequirementSatisfied {
			out = append(out, q)
		}
	}
	return out
}

func parkedMark(parked bool) string {
	if parked {
		return " [parked; this report does not activate it]"
	}
	return ""
}

func renderMilestoneReport(w io.Writer, o milestoneReportOut) {
	r := o.Report
	p := func(format string, a ...any) { _, _ = fmt.Fprintf(w, format+"\n", a...) }
	p("MILESTONE REPORT %s", inert(r.Selected, 120))
	if r.Milestone != nil {
		p("  %s", inert(r.Milestone.Title, 160))
	}
	p("  work: %s | acceptance: %s | coverage: %s", reportWork(r), acceptanceLine(r), r.Coverage)
	p("  %s", countsNotice)
	for _, n := range o.Disagreements {
		p("  NOTICE: %s", n)
	}
	p("\nPROGRESS (three period ends, then seven days; * = some briefs unread)")
	for _, pt := range r.Points {
		cells := make([]string, 0, len(reportLines)+len(reportDisclosures))
		for _, l := range append(slices.Clone(reportLines), reportDisclosures...) {
			cells = append(cells, l.Name+"="+countCell(pt, l))
		}
		p("  %-6s %s: %s", pt.Kind, inert(pt.Label, 40), strings.Join(cells, " | "))
		for _, u := range pt.Unknown {
			p("    UNKNOWN: %s", inert(u, 200))
		}
	}
	p("\nSCOPE CHANGES")
	if len(r.ScopeChanges) == 0 {
		p("  none observed in the history that was read")
	}
	for _, c := range r.ScopeChanges {
		p("  %s %s added: %s; removed: %s", c.At.Format(time.RFC3339), c.Coverage, orNone(joinInert(c.Added, 80)), orNone(joinInert(c.Removed, 80)))
	}
	for _, c := range r.Receipts {
		p("  receipt %s %s accepted: %s; added after: %s", inert(c.Receipt, 80), inert(c.State, 40), orNone(joinInert(c.Accepted, 80)), orNone(joinInert(c.AddedAfter, 80)))
	}
	p("\nUNFINISHED WORK AND UNSATISFIED REQUIREMENTS")
	for _, n := range r.Unfinished {
		p("  %s %s %s%s", inert(n.Ref, 80), n.Status, inert(n.Title, 100), parkedMark(n.Parked))
		if n.Reason != "" {
			p("    reason: %s", inert(n.Reason, 160))
		}
	}
	for _, q := range openRequirements(r) {
		p("  %s %s: %s%s", inert(q.Ref, 80), q.State, inert(q.Reason, 160), parkedMark(q.Parked))
	}
	for _, e := range r.Edges {
		p("  %s -> %s (%s)", inert(e.From, 80), inert(e.To, 80), e.Kind)
	}
	p("\nCRITICAL PATH%s weight %d (relative estimate, not days)", provisionalMark(r.CriticalPath), r.CriticalPath.Weight)
	p("  %s", orNone(joinInert(r.CriticalPath.Nodes, 80)))
	for _, s := range r.CriticalPath.Reasons {
		p("  provisional because: %s", inert(s, 160))
	}
	p("\nCOMPLETED (evidence)")
	for _, n := range r.Completed {
		p("  %s %s", inert(n.Ref, 80), inert(nodeEvidence(o, n), 160))
	}
	for _, q := range satisfiedRequirements(r) {
		p("  %s satisfied%s", inert(q.Ref, 80), parkedMark(q.Parked))
	}
	p("\nCOVERAGE availability=%s", r.Provenance.Availability)
	if r.Provenance.Reason != "" {
		p("  reason: %s", inert(r.Provenance.Reason, 160))
	}
	for _, u := range r.Unknowns {
		p("  UNKNOWN: %s", inert(u, 200))
	}
	if o.WithheldLocators > 0 {
		p("  WITHHELD: %d locator(s) name a repository outside the board's allow-list", o.WithheldLocators)
	}
}

func provisionalMark(p streamview.ReportPath) string {
	if p.Provisional {
		return " (PROVISIONAL)" // provisional-label
	}
	return ""
}

// The page's drawing model. Coordinates are computed here so the template
// holds no arithmetic and the page needs no script.
type (
	chartDot   struct{ X, Y, Label string }
	chartPanel struct {
		Name, Last string
		Lines      []string
		Dots, Gaps []chartDot
	}
	graphBox struct {
		X, Y                  int
		Ref, Label, Sub, Kind string
	}
	graphLine struct{ X1, Y1, X2, Y2, MX int }
	graphView struct {
		W, H  int
		Boxes []graphBox
		Lines []graphLine
		// Omitted is the node count of a graph too large to draw, else 0.
		Omitted int
	}
	pageData struct {
		milestoneReportOut
		Panels      []chartPanel
		Max         int
		Lines, Also []countLine
		Graph       graphView
		Open, Met   []streamview.ReportRequirement
	}
)

// graphNodeLimit bounds the drawing: its layout time grows with nodes times
// edges, and a larger picture is unreadable. The tables below it list every node.
const graphNodeLimit = 400

const (
	panelW, panelH           = 300.0, 84.0
	boxW, boxH, gapX, gapY   = 250, 46, 60, 16
	panelLeft, panelTop, pad = 6.0, 8.0, 12
)

// chartPanels draws each count on its own panel with one shared scale. The six
// counts often coincide, which one plot area would hide. A line breaks at an
// unknown reading; the gap is marked, never bridged and never drawn as zero.
func chartPanels(points []streamview.ReportPoint) ([]chartPanel, int) {
	top := 1
	for _, p := range points {
		if p.Counts != nil {
			top = max(top, p.Counts.TotalWork)
		}
	}
	first, span := points[0].At, points[len(points)-1].At.Sub(points[0].At)
	var out []chartPanel
	for _, l := range reportLines {
		panel := chartPanel{Name: l.Name, Last: countCell(points[len(points)-1], l)}
		var seg []string
		flush := func() {
			if len(seg) > 1 {
				panel.Lines = append(panel.Lines, strings.Join(seg, " "))
			}
			seg = nil
		}
		for _, p := range points {
			x := fmt.Sprintf("%.1f", panelLeft+(panelW-2*panelLeft)*float64(p.At.Sub(first))/float64(span))
			if p.Counts == nil {
				flush() // chart-gap
				panel.Gaps = append(panel.Gaps, chartDot{X: x, Label: p.Label + ": unknown"})
				continue
			}
			y := fmt.Sprintf("%.1f", panelTop+panelH*(1-float64(l.Get(p.Counts))/float64(top)))
			seg = append(seg, x+","+y)
			panel.Dots = append(panel.Dots, chartDot{X: x, Y: y, Label: p.Label + ": " + countCell(p, l)})
		}
		flush()
		out = append(out, panel)
	}
	return out, top
}

// prerequisiteGraph lays the open nodes out in columns, prerequisites to the
// left. Depth is bounded by the node count, so a dependency cycle still draws.
func prerequisiteGraph(r *streamview.MilestoneReport) graphView {
	boxes := []graphBox{{Ref: r.Selected, Sub: "selected milestone", Kind: "selected"}}
	for _, q := range openRequirements(r) {
		sub := q.State
		if q.Parked {
			sub += ", parked"
		}
		boxes = append(boxes, graphBox{Ref: q.Ref, Sub: sub, Kind: "milestone"})
	}
	for _, n := range r.Unfinished {
		sub := n.Status
		if n.Parked {
			sub += ", parked"
		}
		boxes = append(boxes, graphBox{Ref: n.Ref, Sub: sub, Kind: "brief"})
	}
	if len(boxes) > graphNodeLimit {
		return graphView{Omitted: len(boxes)}
	}
	depth := map[string]int{}
	for range boxes {
		for _, e := range r.Edges {
			if e.From != r.Selected {
				depth[e.From] = min(len(boxes)-1, max(depth[e.From], depth[e.To]+1))
			}
		}
	}
	// Close columns a capped cycle left empty.
	used := []int{}
	for _, b := range boxes {
		if !slices.Contains(used, depth[b.Ref]) {
			used = append(used, depth[b.Ref])
		}
	}
	slices.Sort(used)
	g := graphView{W: len(used)*(boxW+gapX) - gapX + 2*pad}
	rows, at := map[int]int{}, map[string]graphBox{}
	for i := range boxes {
		b := &boxes[i]
		col := slices.Index(used, depth[b.Ref])
		b.X = pad + (len(used)-1-col)*(boxW+gapX)
		// Odd columns sit half a row lower, so an edge that skips a column runs
		// between boxes instead of through one.
		b.Y = pad + rows[col]*(boxH+gapY) + col%2*(boxH+gapY)/2
		rows[col]++
		b.Label = trunc(deskkit.StripControl(b.Ref), 34)
		g.H = max(g.H, b.Y+boxH+pad)
		at[b.Ref] = *b
	}
	for _, e := range r.Edges {
		a, b := at[e.From], at[e.To]
		x1, x2 := a.X+boxW, b.X
		g.Lines = append(g.Lines, graphLine{x1, a.Y + boxH/2, x2, b.Y + boxH/2, (x1 + x2) / 2})
	}
	g.Boxes = boxes
	return g
}

func renderMilestonePage(w io.Writer, o milestoneReportOut) error {
	t, err := template.New("page").Funcs(template.FuncMap{
		"txt":         deskkit.StripControl,
		"cell":        countCell,
		"acceptance":  acceptanceLine,
		"work":        reportWork,
		"evidence":    func(n streamview.ReportNode) string { return nodeEvidence(o, n) },
		"locator":     func(e streamview.EvidenceRef) string { s, _ := evidenceLocator(e); return s },
		"parked":      parkedMark,
		"provisional": provisionalMark,
		"notice":      func() string { return countsNotice },
		"day":         func(t time.Time) string { return t.Format("2 Jan 2006 15:04 MST") },
		"rev":         func(s string) string { return trunc(s, 12) },
	}).Parse(milestoneReportPage)
	if err != nil {
		return err
	}
	d := pageData{milestoneReportOut: o, Lines: reportLines, Also: reportDisclosures, Graph: prerequisiteGraph(o.Report),
		Open: openRequirements(o.Report), Met: satisfiedRequirements(o.Report)}
	d.Panels, d.Max = chartPanels(o.Report.Points)
	var page bytes.Buffer
	if err := t.Execute(&page, d); err != nil {
		return err
	}
	// One pass over the finished page, so no field can carry a control character
	// into the file whichever helper its template action used.
	_, err = w.Write(bytes.Map(printable, page.Bytes()))
	return err
}
