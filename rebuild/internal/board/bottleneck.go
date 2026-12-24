package board

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Where the work piles up: how many briefs stand at each stage and for how long, and the stage where the product is largest.

var floorStages = []struct{ name, label, action string }{
	{"todo", "todo→in-progress", "Dispatch-bound — check dispatch health (fanout throughput, claim contention, span-of-control overflow)."},
	{"in-progress", "in-progress→implemented", "WIP-bound — stop starting, start finishing; current WIP exceeds delivery capacity."},
	{"implemented", "implemented→verified", "Verify-bound — add verify capacity (verifier workers, verify-desk throughput); CONWIP throttle."},
	{"verified", "verified→done", "Review-bound — parallelize review recording; clear the review queue before starting new implementation."},
	{"done", "done (exited)", ""},
	{"blocked", "blocked", "Unblock-bound — resolve blocking findings or staleness before pulling new work."},
}

type floorStage struct {
	Stage   string  `json:"stage"`
	Label   string  `json:"label"`
	WIP     int     `json:"wip"`
	Dwell   string  `json:"median_dwell"`
	Seconds float64 `json:"median_dwell_seconds"`
	Unknown int     `json:"unknown_dwell"`
	Score   float64 `json:"score"`
}

type floorReport struct {
	Generated       string       `json:"generated"`
	Date            string       `json:"date"`
	Note            string       `json:"note"`
	Stages          []floorStage `json:"stages"`
	Constraint      string       `json:"constraint"`
	ConstraintLabel string       `json:"constraint_label"`
	ShiftedFrom     string       `json:"shifted_from"`
	Action          string       `json:"action"`
	Total           int          `json:"total_briefs"`
}

func (v *View) floor() (rep floorReport) {
	entered := map[string]time.Time{}
	events, _ := v.statusMoves()
	for _, e := range events {
		if t, err := time.Parse(time.RFC3339, e.TS); err == nil {
			entered[e.Brief+" "+e.To] = t
		}
	}
	rep = floorReport{Generated: v.now.Format(time.RFC3339), Date: v.now.Format(time.DateOnly), Note: "Bottleneck metrics are DIAGNOSTIC, for continuous improvement — " +
		"never a target or a scorecard (Goodhart's law: a measure that becomes a target ceases to be " +
		"a good measure). WIP x dwell is a heuristic constraint locator, not a proof."}
	waits := map[string][]time.Duration{}
	wip := map[string]int{}
	for _, s := range v.streams {
		for _, b := range s.Briefs {
			if isWithdrawn(b.Status) {
				continue
			}
			rep.Total++
			wip[b.Status]++
			if t, ok := entered[s.Name+"/"+b.Num+" "+b.Status]; ok {
				waits[b.Status] = append(waits[b.Status], max(v.now.Sub(t), 0))
			}
		}
	}
	best := 0.0
	for _, at := range floorStages {
		st := floorStage{Stage: at.name, Label: at.label, WIP: wip[at.name], Unknown: wip[at.name] - len(waits[at.name])}
		if all := slices.Sorted(slices.Values(waits[at.name])); len(all) > 0 {
			if mid := (all[(len(all)-1)/2] + all[len(all)/2]) / 2; mid > 0 {
				st.Dwell, st.Seconds = shortDur(mid), mid.Seconds()
				st.Score = float64(st.WIP) * st.Seconds
			}
		}
		if at.name != "done" && st.Score > best && (at.name != "blocked" || rep.Constraint == "") {
			best, rep.Constraint, rep.ConstraintLabel, rep.Action = st.Score, at.name, at.label, at.action
		}
		rep.Stages = append(rep.Stages, st)
	}
	return rep
}

const floorReports = "docs/reports/factory-floor"

// lastConstraint is the constraint the newest earlier report names.
func (v *View) lastConstraint(today string) string {
	entries, _ := os.ReadDir(v.path(floorReports))
	newest := ""
	for _, e := range entries {
		if date, ok := strings.CutSuffix(e.Name(), ".md"); ok && !e.IsDir() && date < today && len(date) == 10 {
			newest = max(newest, date)
		}
	}
	raw, err := os.ReadFile(v.path(floorReports + "/" + newest + ".md"))
	if newest == "" || err != nil {
		return ""
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "**Likely constraint:**") {
			if _, rest, ok := strings.Cut(line, "`"); ok {
				if name, _, ok := strings.Cut(rest, "`"); ok {
					return name
				}
			}
		}
	}
	return ""
}

// Bottleneck prints the report and, unless it is asked for as JSON, keeps it as a dated file in out.
func (v *View) Bottleneck(out string) int {
	if err := v.open(false); err != nil {
		return failed(1, fmt.Errorf("bottleneck: %w", err))
	}
	rep := v.floor()
	rep.ShiftedFrom = v.lastConstraint(rep.Date)
	if v.JSON {
		return emitIndented(rep)
	}
	text := rep.text()
	if out == "" {
		out = v.path(floorReports)
	}
	err := os.MkdirAll(out, 0o755)
	if err == nil {
		err = os.WriteFile(filepath.Join(out, rep.Date+".md"), []byte(text), 0o644)
	}
	if err != nil {
		return failed(1, fmt.Errorf("bottleneck: %w", err))
	}
	fmt.Print(text)
	return 0
}

func (rep floorReport) text() string {
	p := &page{}
	p.para("# Daily factory-floor bottleneck report — %s", rep.Date)
	p.para("_%s_", rep.Note)
	p.para("## Per-stage WIP & dwell")
	p.line("| Stage | WIP | Median dwell | Unknown dwell | WIP x dwell (score) |\n|---|---|---|---|---|")
	for _, st := range rep.Stages {
		score := "—"
		if st.Dwell != "" {
			score = fmt.Sprintf("%.0f", st.Score)
		}
		p.line("| %s | %d | %s | %d | %s |", st.Label, st.WIP, orDash(st.Dwell), st.Unknown, score)
	}
	p.line("")
	if rep.Constraint == "" {
		p.para("%s", "**Likely constraint:** unknown — no stage has both WIP and known dwell time. The historian may not have enough data yet.")
	} else {
		p.para("**Likely constraint:** `%s`", rep.ConstraintLabel)
		// The earlier report gives the stage by its label, so an unmoved constraint reads as a shift.
		switch rep.ShiftedFrom {
		case "":
			p.para("_First report — no prior to compare for shift detection._")
		case rep.Constraint:
			p.para("**No shift:** the constraint remains at `%s` — same as the previous report.", rep.ConstraintLabel)
		default:
			from := rep.ShiftedFrom
			for _, at := range floorStages {
				if at.name == from {
					from = at.label
				}
			}
			p.para("**Shift detected:** the constraint moved from `%s` → `%s` (ToC signal: relieve one station, the next becomes the bottleneck).", from, rep.ConstraintLabel)
		}
		p.para("**Prescribed action:** %s", rep.Action)
	}
	p.line("_%d briefs total across all streams · historian: docs/streams/.history.jsonl · generated %s_", rep.Total, rep.Date)
	return p.String()
}
