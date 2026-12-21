package harnessrefinement

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

// Stages of a refinement trial. Every one is charged; none is optional.
const (
	StageReference   = "reference"
	StageRetry       = "retry"
	StageProposal    = "proposal"
	StageProbe       = "probe"
	StageComposition = "composition"
	StageReflection  = "reflection"
	StageFailed      = "failed-attempt"
	StageReview      = "review"
	StageEvaluation  = "evaluation"
)

// Arms of the comparison. The refinement arm is charged every stage the
// refinement loop spends before evaluation; the equal-budget retry
// comparator receives exactly that many executor runs.
var (
	refinementStages = []string{StageProposal, StageProbe, StageComposition, StageReflection, StageFailed, StageReview}
	baselineStages   = []string{StageReference, StageRetry}
	sharedStages     = []string{StageEvaluation}
)

// Figure is a count that may be unknown. Unknown is never zero: any sum with
// an unknown term is unknown.
type Figure struct {
	known bool
	n     int
}

// Known is a measured count.
func Known(n int) Figure { return Figure{known: true, n: n} }

// Unknown is an unmeasured count.
var Unknown = Figure{}

// Add sums two figures.
func (f Figure) Add(g Figure) Figure {
	if !f.known || !g.known {
		return Unknown
	}
	return Known(f.n + g.n)
}

// Value returns the count and whether it is known.
func (f Figure) Value() (int, bool) { return f.n, f.known }

// MarshalJSON writes a number, or the string "unknown".
func (f Figure) MarshalJSON() ([]byte, error) {
	if !f.known {
		return []byte(`"unknown"`), nil
	}
	return []byte(strconv.Itoa(f.n)), nil
}

// UnmarshalJSON reads a number or "unknown"; null and anything else refuse.
func (f *Figure) UnmarshalJSON(b []byte) error {
	if bytes.Equal(b, []byte(`"unknown"`)) {
		*f = Unknown
		return nil
	}
	var n int
	if err := json.Unmarshal(b, &n); err != nil || bytes.Equal(b, []byte("null")) || n < 0 {
		return fmt.Errorf("%w: figure %s", ErrInvalid, b)
	}
	*f = Known(n)
	return nil
}

// Entry is one charged unit of work.
type Entry struct {
	Stage         string `json:"stage"`
	Subject       string `json:"subject"`
	Outcome       string `json:"outcome"`
	ExecutorRuns  Figure `json:"executor_runs"`
	EditorCalls   Figure `json:"editor_calls"`
	ReviewMinutes Figure `json:"review_minutes"`
}

// Totals sums a set of entries.
type Totals struct {
	Entries       int    `json:"entries"`
	Failed        int    `json:"failed_or_refused"`
	ExecutorRuns  Figure `json:"executor_runs"`
	EditorCalls   Figure `json:"editor_calls"`
	ReviewMinutes Figure `json:"review_minutes"`
}

func total(es []Entry, stages []string) Totals {
	t := Totals{ExecutorRuns: Known(0), EditorCalls: Known(0), ReviewMinutes: Known(0)}
	for _, e := range es {
		if stages != nil && !contains(stages, e.Stage) {
			continue
		}
		t.Entries++
		if e.Outcome != "ok" {
			t.Failed++
		}
		t.ExecutorRuns = t.ExecutorRuns.Add(e.ExecutorRuns)
		t.EditorCalls = t.EditorCalls.Add(e.EditorCalls)
		t.ReviewMinutes = t.ReviewMinutes.Add(e.ReviewMinutes)
	}
	return t
}

// Cost is the ledger and its totals, overall and per arm.
type Cost struct {
	Unit       string  `json:"budget_unit"`
	Entries    []Entry `json:"entries"`
	Total      Totals  `json:"total"`
	Refinement Totals  `json:"refinement_arm"`
	Baseline   Totals  `json:"baseline_arm"`
	Shared     Totals  `json:"evaluation"`
}

// Account totals a ledger and refuses one that does not close: every stage
// must be present, every entry must land in exactly one arm, and the arms
// must sum to the overall total.
func Account(es []Entry) (Cost, error) {
	c := Cost{
		Unit:       "executor_runs",
		Entries:    es,
		Total:      total(es, nil),
		Refinement: total(es, refinementStages),
		Baseline:   total(es, baselineStages),
		Shared:     total(es, sharedStages),
	}
	all := []string{StageReference, StageRetry, StageProposal, StageProbe, StageComposition, StageReflection, StageFailed, StageReview, StageEvaluation}
	for _, s := range all {
		found := false
		for _, e := range es {
			found = found || e.Stage == s
		}
		if !found {
			return Cost{}, fmt.Errorf("%w: ledger has no %s entry", ErrEvidence, s)
		}
	}
	for i, e := range es {
		if !contains(all, e.Stage) {
			return Cost{}, fmt.Errorf("%w: entries[%d].stage %q", ErrInvalid, i, e.Stage)
		}
	}
	sum := Totals{
		Entries:       c.Refinement.Entries + c.Baseline.Entries + c.Shared.Entries,
		Failed:        c.Refinement.Failed + c.Baseline.Failed + c.Shared.Failed,
		ExecutorRuns:  c.Refinement.ExecutorRuns.Add(c.Baseline.ExecutorRuns).Add(c.Shared.ExecutorRuns),
		EditorCalls:   c.Refinement.EditorCalls.Add(c.Baseline.EditorCalls).Add(c.Shared.EditorCalls),
		ReviewMinutes: c.Refinement.ReviewMinutes.Add(c.Baseline.ReviewMinutes).Add(c.Shared.ReviewMinutes),
	}
	if sum != c.Total {
		return Cost{}, fmt.Errorf("%w: arm totals do not sum to the ledger total", ErrEvidence)
	}
	return c, nil
}
