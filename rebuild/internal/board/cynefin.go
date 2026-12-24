package board

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The Cynefin view: which kind of problem each open brief says it is, and whether it is worked on that way.

const disorder = "disorder"

// domains are in display order, each with what to do about it.
var domains = [][2]string{
	{"clear", "Ordered → ToC (sense-categorize-respond; best practice)"},
	{"complicated", "Ordered → ToC (sense-analyze-respond; good practice, expertise)"},
	{"complex", "Complex → probe-sense-respond (enabling constraints; emergent practice)"},
	{"chaotic", "Chaotic → act-sense-respond (novel practice; impose a constraint first)"},
	{disorder, "untagged — the author should classify this brief"},
}

func domainCounts() map[string]int {
	out := map[string]int{}
	for _, d := range domains {
		out[d[0]] = 0
	}
	return out
}

var probeWordRe = regexp.MustCompile(`(?i)\b(probe|probes|experiment|experiments|safe-to-fail|safe to fail)\b`)

type cynefinMeasure struct {
	State  string   `json:"state"`
	Value  *float64 `json:"value,omitempty"`
	Reason string   `json:"reason,omitempty"`
}

type cynefinDrift struct {
	Period string         `json:"period"`
	Counts map[string]int `json:"distribution"`
	Moves  int            `json:"transitions"`
}

type cynefinMisfit struct {
	ID      string   `json:"id"`
	Signals []string `json:"signals"`
}

type cynefinReport struct {
	State    string          `json:"state"`
	Reason   string          `json:"reason,omitempty"`
	Total    int             `json:"total"`
	Counts   map[string]int  `json:"distribution"`
	Disorder []string        `json:"disorder"`
	Drift    []cynefinDrift  `json:"drift"`
	Period   string          `json:"period"`
	Misfits  []cynefinMisfit `json:"mismatch"`
	Measures struct {
		Learning cynefinMeasure `json:"learning-velocity"`
		Probes   cynefinMeasure `json:"probe-rate"`
		Surprise cynefinMeasure `json:"surprise"`
	} `json:"complex-measures"`
}

// periodStart is the day, or the Monday of the week, a time falls in.
func periodStart(t time.Time, daily bool) time.Time {
	day := t.UTC().Truncate(24 * time.Hour)
	if !daily {
		day = day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
	}
	return day
}

// Cynefin prints the view, with the status changes of each period by domain.
func (v *View) Cynefin(daily bool) int {
	if err := v.open(false); err != nil {
		return failed(1, fmt.Errorf("cynefin: %w", err))
	}
	rep := cynefinReport{Counts: domainCounts(), Period: "weekly"}
	if daily {
		rep.Period = "daily"
	}
	rep.Measures.Learning = cynefinMeasure{State: couldNotCheck, Reason: "no decision-latency source wired in this build (learning velocity composes with the decision-latency instrumentation; measure degrades to could-not-check by design)"}
	rep.Measures.Surprise = cynefinMeasure{State: couldNotCheck, Reason: "no prediction record exists to compare outcomes against (surprise = outcome != prediction; nothing records predictions in this build)"}
	domainOf := map[string]string{}
	complex, probing := 0, 0
	for c := range v.cards(v.streams) {
		num, ok := briefNum(c.File.Path)
		if !ok {
			continue
		}
		id, domain := filepath.Base(c.Stream.Dir)+"/"+num, strings.TrimSpace(c.File.Domain)
		if _, known := rep.Counts[domain]; !known {
			domain = disorder
		}
		domainOf[id] = domain
		if row := c.Stream.row(num); row == nil || row.Status == "done" {
			continue
		}
		rep.Total++
		rep.Counts[domain]++
		switch domain {
		case disorder:
			rep.Disorder = append(rep.Disorder, id)
		case "complex":
			complex++
			if probeWordRe.MatchString(c.File.Body) {
				probing++
			} else if verifyRows(c.File.Verify) <= 1 {
				rep.Misfits = append(rep.Misfits, cynefinMisfit{id, []string{"single-answer Verify (one runnable row)", "no probe/experiment marker in body"}})
			}
		}
	}
	slices.Sort(rep.Disorder)
	slices.SortStableFunc(rep.Misfits, func(a, b cynefinMisfit) int { return strings.Compare(a.ID, b.ID) })
	rep.Measures.Probes = cynefinMeasure{State: couldNotCheck, Reason: "no active complex briefs to measure"}
	if complex > 0 {
		share := float64(probing) / float64(complex)
		rep.Measures.Probes = cynefinMeasure{State: "checked-clean", Value: &share}
	}
	rep.Drift = v.domainDrift(domainOf, daily)
	switch {
	case rep.Total == 0:
		rep.State, rep.Reason = couldNotCheck, "no active brief-v1 work to classify"
	case len(rep.Disorder) > 0:
		rep.State, rep.Reason = "checked-failed", fmt.Sprintf("%d active brief(s) in Disorder — untagged, the author should classify", len(rep.Disorder))
	default:
		rep.State = "checked-clean"
	}
	if v.JSON {
		return emitIndented(rep)
	}
	fmt.Print(rep.text())
	return 0
}

// domainDrift is nil when the history cannot be read or holds a bad time.
func (v *View) domainDrift(domainOf map[string]string, daily bool) []cynefinDrift {
	events, err := v.statusMoves()
	if err != nil || len(events) == 0 {
		return nil
	}
	by := map[string]*cynefinDrift{}
	for _, e := range events {
		at, err := time.Parse(time.RFC3339, e.TS)
		if err != nil {
			return nil
		}
		if domain := domainOf[e.Brief]; domain != "" {
			day := periodStart(at, daily).Format(time.DateOnly)
			if by[day] == nil {
				by[day] = &cynefinDrift{Period: day, Counts: domainCounts()}
			}
			by[day].Counts[domain]++
			by[day].Moves++
		}
	}
	out := []cynefinDrift{}
	for _, day := range slices.Sorted(maps.Keys(by)) {
		out = append(out, *by[day])
	}
	return out
}

// verifyRows counts the rows with both a command and an expectation. A pipe always ends a cell here, also inside backticks.
func verifyRows(section string) (n int) {
	command, expect := -1, -1
	for raw := range strings.SplitSeq(section, "\n") {
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, "|") {
			command, expect = -1, -1
			continue
		}
		if strings.Trim(line, "|:- \t\f\v") == "" {
			continue
		}
		cells := splitRow(line)
		if command >= 0 && expect >= 0 {
			filled := func(i int) bool { return i < len(cells) && !in(strings.TrimSpace(cells[i]), "", "—", "-", "–") }
			if filled(command) && filled(expect) {
				n++
			}
			continue
		}
		for i, c := range cells {
			switch strings.ToLower(strings.TrimSpace(c)) {
			case "command":
				command = i
			case "expect":
				expect = i
			}
		}
	}
	return n
}

func (rep cynefinReport) text() string {
	p := &page{}
	p.line("statusgen --cynefin — Cynefin domain view (%s drift)", rep.Period)
	p.para("%d active brief-v1 brief(s) classified", rep.Total)
	p.line("%-12s %5s  %-20s %s", "domain", "count", "share", "diagnostic")
	most := max(1, slices.Max(slices.Collect(maps.Values(rep.Counts))))
	for _, d := range domains {
		p.line("%-12s %5d  %-20s %s", d[0], rep.Counts[d[0]], strings.Repeat("█", rep.Counts[d[0]]*20/most), d[1])
	}
	p.line("\nswitch: Ordered (clear/complicated) → Theory of Constraints; " +
		"Complex → probe-sense-respond / enabling constraints; Chaotic → act first, then sense.")
	if len(rep.Disorder) > 0 {
		p.line("\nDisorder — %d untagged brief(s), add a `domain:` field:", len(rep.Disorder))
		for _, id := range rep.Disorder {
			p.line("  - %s", id)
		}
	}
	if len(rep.Misfits) > 0 {
		p.line("\nmismatch — %d complex brief(s) managed with ordered tools (single-answer Verify, no probe/experiment marker):", len(rep.Misfits))
		for _, m := range rep.Misfits {
			p.line("  - %s  [%s]", m.ID, strings.Join(m.Signals, "; "))
		}
		p.line("  (probe-sense-respond, not plan-verify: add a probe/experiment marker or reclassify the domain.)")
	}
	if len(rep.Drift) > 0 {
		row := func(period string, count func(string) any, total any) {
			line := fmt.Sprintf("%-12s", period)
			for _, d := range domains {
				line += fmt.Sprintf(" %8v", count(d[0]))
			}
			p.line("%s %8v", line, total)
		}
		p.line("\ndrift — domain mix of recorded transitions per period:")
		row("period", func(d string) any { return d }, "total")
		var totals []int
		for _, d := range rep.Drift {
			row(d.Period, func(domain string) any { return d.Counts[domain] }, d.Moves)
			totals = append(totals, d.Moves)
		}
		bars, ends := sparkline(totals)
		p.line("\ntransitions per period: %s  (%s)", bars, ends)
	}
	p.line("\ncomplex measures:")
	for _, m := range []struct {
		name string
		cynefinMeasure
	}{{"learning-velocity", rep.Measures.Learning}, {"probe-rate", rep.Measures.Probes}, {"surprise", rep.Measures.Surprise}} {
		if m.Value != nil {
			p.line("  %s: %.2f (checked-clean)", m.name, *m.Value)
		} else {
			p.line("  %s: %s — %s", m.name, m.State, m.Reason)
		}
	}
	state := rep.State
	if rep.Reason != "" {
		state += " — " + rep.Reason
	}
	p.line("\nstate: %s", state)
	return p.String()
}

type backingBrief struct {
	Brief    string `json:"brief"`
	Status   string `json:"status"`
	Resolved bool   `json:"resolved"`
	Evidence string `json:"evidence,omitempty"`
}

type rolledRequirement struct {
	ID         string         `json:"id"`
	Title      string         `json:"title"`
	Impact     string         `json:"impact"`
	Status     string         `json:"status"`
	Date       string         `json:"date"`
	Acceptance []string       `json:"acceptance"`
	Briefs     []backingBrief `json:"briefs"`
	State      string         `json:"state"`
}

type requirementRollup struct {
	Since        string              `json:"since,omitempty"`
	Note         string              `json:"note"`
	Requirements []rolledRequirement `json:"requirements"`
}

const authoredNote = "reports what was AUTHORED (the register + board rows), not what was MEASURED — a done backing brief means " +
	"the board says the work landed, not that this tool re-ran the acceptance criteria (registers-v1 §6.4)"

// citations are the briefs by name, and by the requirement they say they satisfy.
func (v *View) citations() (known map[string]backingBrief, citing map[string][]backingBrief) {
	known, citing = map[string]backingBrief{}, map[string][]backingBrief{}
	for c := range v.cards(v.streams) {
		num, ok := briefNum(c.File.Path)
		if !ok {
			continue
		}
		b := backingBrief{Brief: c.Stream.Name + "/" + num, Resolved: true, Evidence: strings.TrimSpace(c.File.Evidence)}
		if row := c.Stream.row(num); row != nil {
			b.Status = row.Status
		}
		known[b.Brief] = b
		for _, ref := range c.File.Satisfies {
			if ref = strings.TrimSpace(ref); requirementID.MatchString(ref) {
				citing[ref] = append(citing[ref], b)
			}
		}
	}
	return known, citing
}

func (e Requirement) rolled(known map[string]backingBrief, citing map[string][]backingBrief) rolledRequirement {
	q := rolledRequirement{ID: e.ID, Title: e.Title, Impact: strings.TrimSpace(e.Impact), Status: strings.TrimSpace(e.Status),
		Date: strings.TrimSpace(e.Date), Acceptance: append([]string{}, filled(e.Acceptance)...), Briefs: slices.Clone(citing[e.ID]), State: "satisfied"}
	for _, ref := range filled(e.SatisfiedBy) {
		b, ok := known[ref]
		if !ok {
			b = backingBrief{Brief: ref}
		}
		q.Briefs = append(q.Briefs, b)
	}
	slices.SortStableFunc(q.Briefs, func(a, b backingBrief) int { return strings.Compare(a.Brief, b.Brief) })
	q.Briefs = slices.CompactFunc(q.Briefs, func(a, b backingBrief) bool { return a.Brief == b.Brief })
	if slices.ContainsFunc(q.Briefs, func(b backingBrief) bool { return !b.Resolved }) {
		q.State = couldNotCheck
	} else if len(q.Briefs) == 0 || slices.ContainsFunc(q.Briefs, func(b backingBrief) bool { return strings.TrimSpace(b.Status) != "done" }) {
		q.State = "partial"
	}
	return q
}

func (v *View) rollup(since string) (*requirementRollup, error) {
	from, dated := isoDate(since)
	if since != "" && !dated {
		return nil, fmt.Errorf("--since %q is not a YYYY-MM-DD date", since)
	}
	entries, err := v.requirements()
	if err != nil {
		return nil, fmt.Errorf("requirements register unreadable: %w", err)
	}
	if err := v.open(false); err != nil {
		return nil, fmt.Errorf("could not load streams: %w", err)
	}
	v.attachPlaceholders()
	known, citing := v.citations()
	rep := &requirementRollup{Since: since, Note: authoredNote}
	for _, e := range entries {
		if at, ok := isoDate(strings.TrimSpace(e.Date)); !ok || !dated || !at.Before(from) {
			rep.Requirements = append(rep.Requirements, e.rolled(known, citing))
		}
	}
	slices.SortStableFunc(rep.Requirements, func(a, b rolledRequirement) int {
		if d := slices.Index(impacts, b.Impact) - slices.Index(impacts, a.Impact); d != 0 {
			return d
		}
		return strings.Compare(a.ID, b.ID)
	})
	return rep, nil
}

// Rollup prints each requirement with the briefs that say they satisfy it, and whether all of them are done.
func (v *View) Rollup(since string) int {
	rep, err := v.rollup(strings.TrimSpace(since))
	if err != nil {
		return failed(2, err)
	}
	since = rep.Since
	if v.JSON {
		return emitIndented(rep)
	}
	p := &page{}
	p.line("REQUIREMENTS ROLLUP\nnote: %s", rep.Note)
	if since != "" {
		p.line("since: %s", since)
	}
	if len(rep.Requirements) == 0 {
		p.line("(no requirements)")
	}
	for _, q := range rep.Requirements {
		p.line("\n%s  [%s]  impact=%s  status=%s\n  title: %s", q.ID, q.State, q.Impact, q.Status, q.Title)
		if len(q.Acceptance) > 0 {
			p.line("  acceptance:")
			for _, a := range q.Acceptance {
				p.line("    - %s", a)
			}
		}
		if len(q.Briefs) == 0 {
			p.line("  briefs: (none — nothing traces to this requirement)")
			continue
		}
		p.line("  briefs:")
		for _, b := range q.Briefs {
			status := b.Status
			if !b.Resolved {
				status = "could-not-check (no brief row found)"
			} else if status == "" {
				status = "could-not-check (no board row)"
			}
			p.line("    - %s: %s", b.Brief, status)
			if b.Evidence != "" {
				p.line("      evidence:\n        %s", strings.ReplaceAll(b.Evidence, "\n", "\n        "))
			}
		}
	}
	fmt.Print(p)
	return 0
}
