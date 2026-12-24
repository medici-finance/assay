package reviewflow

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

const (
	selectionEvaluator = "review-selection-v1"

	useObservedScore UnmappedPolicy = "observed-score"
	holdUnmapped     UnmappedPolicy = "hold"
)

type UnmappedPolicy string

type PrioritySubject struct {
	Repository Repository
	Number     int
}

type PriorityEntry struct {
	Subject PrioritySubject
	Score   int
}

// SelectionPolicy ranks changes. Unmapped says what happens to one it does not name.
type SelectionPolicy struct {
	Owner      string
	Revision   string
	Evaluator  string
	Unmapped   UnmappedPolicy
	Priorities []PriorityEntry
}

type CandidateDecision struct {
	Row            ObservationRow
	Priority       int
	PriorityMapped bool
	Order          int
	Disposition    string // selected, deferred, held or watch
	Reason         string
	Proposal       *PlannedVerb
}

type PriorityGap struct {
	Subject PrioritySubject
	Reason  string
}

type SelectionPlan struct {
	Role                 string
	Evaluator            string
	PolicyOwner          string
	PolicyRevision       string
	ObservationSchema    string
	ObservationEvaluator string
	ObservationPolicy    string
	Collection           CollectionInterval
	Requested            []Repository
	Admitted             []Repository
	Population           []PopulationCoverage
	Now                  time.Time
	Oldest               time.Time
	Capacity             int
	Depths               ObservationDepths
	Idle                 IdleVerdict
	Candidates           []CandidateDecision
	NotObserved          []PriorityGap
}

// PlanCandidates picks up to capacity changes to act on and says why each other one is not picked.
func PlanCandidates(o Observation, freshness ObservationPolicy, policy SelectionPolicy, capacity int) (plan SelectionPlan, err error) {
	switch {
	case capacity < 0 || blank(policy.Owner, policy.Revision) || policy.Evaluator != selectionEvaluator:
		return plan, invalid("selection requires owner, revision, supported evaluator and nonnegative capacity", nil)
	case policy.Unmapped != useObservedScore && policy.Unmapped != holdUnmapped:
		return plan, invalid("explicit supported unmapped-priority policy is required", nil)
	case policy.Priorities == nil:
		return plan, partial("priority population is unavailable; supply an explicit empty list for measured zero")
	}
	priorities := map[PrioritySubject]int{}
	for _, entry := range policy.Priorities {
		if !entry.Subject.Repository.canonical() || entry.Subject.Number < 1 {
			return plan, invalid("noncanonical priority subject", nil)
		}
		if _, exists := priorities[entry.Subject]; exists {
			return plan, invalid("duplicate priority subject", nil)
		}
		priorities[entry.Subject] = entry.Score
	}
	board, err := o.board(freshness)
	if err != nil {
		return plan, err
	}
	proposals := map[PrioritySubject]*PlannedVerb{}
	for _, v := range board.Verbs() {
		proposals[PrioritySubject{Repository{v.Key.Provider, v.Key.Host, v.Key.Repo}, v.Key.PR}] = &v
	}
	in := o.Inputs
	plan = SelectionPlan{Role: "review", Evaluator: selectionEvaluator, PolicyOwner: policy.Owner, PolicyRevision: policy.Revision,
		ObservationSchema: o.Schema, ObservationEvaluator: in.Evaluator, ObservationPolicy: in.Policy,
		Collection: in.Collection, Requested: in.Requested, Admitted: in.Admitted, Population: in.Population,
		Now: freshness.Now, Oldest: freshness.Oldest, Capacity: capacity, Depths: o.Result.Depths, Idle: board.counts(),
		Candidates: []CandidateDecision{}, NotObserved: []PriorityGap{}}
	observed := map[PrioritySubject]bool{}
	for _, row := range o.Result.Rows {
		subject := PrioritySubject{row.Identity.Repository, row.Identity.Number}
		observed[subject] = true
		score, mapped := priorities[subject]
		if !mapped {
			score = row.Score
		}
		plan.Candidates = append(plan.Candidates, decide(CandidateDecision{Row: row, Priority: score, PriorityMapped: mapped, Proposal: proposals[subject]}, policy.Unmapped))
	}
	slices.SortFunc(plan.Candidates, func(a, b CandidateDecision) int {
		return cmp.Or(cmp.Compare(b.Priority, a.Priority), strings.Compare(a.Row.Identity.String(), b.Row.Identity.String()))
	})
	for i := range plan.Candidates {
		d := &plan.Candidates[i]
		d.Order = i + 1
		if d.Disposition == "deferred" && capacity > 0 {
			d.Disposition = "selected"
			d.Reason = "selected by explicit priority within capacity"
			if !d.PriorityMapped {
				d.Reason += observedScoreKept
			}
			capacity--
		}
	}
	for subject := range priorities {
		if observed[subject] {
			continue
		}
		reason := "priority subject not observed in the admitted candidate population"
		if !slices.Contains(in.Admitted, subject.Repository) {
			reason = "priority subject outside the admitted candidate scope; not observed"
		}
		plan.NotObserved = append(plan.NotObserved, PriorityGap{Subject: subject, Reason: reason})
	}
	slices.SortFunc(plan.NotObserved, func(a, b PriorityGap) int {
		return cmp.Or(strings.Compare(a.Subject.Repository.String(), b.Subject.Repository.String()), cmp.Compare(a.Subject.Number, b.Subject.Number))
	})
	if len(plan.NotObserved) > 0 && plan.Idle.State == IdleYes {
		plan.Idle.State = IdleCouldNotCheck
		plan.Idle.BlindReasons = append(plan.Idle.BlindReasons, "priority subjects not observed in the admitted candidate population")
	}
	return plan, nil
}

const observedScoreKept = "; priority unmapped; existing observed-score default retained"

func decide(d CandidateDecision, unmapped UnmappedPolicy) CandidateDecision {
	d.Disposition, d.Reason = "watch", d.Row.Note
	if d.Row.Disposition == DispositionWait.String() {
		d.Disposition = "held"
	}
	if d.Proposal != nil {
		d.Disposition, d.Reason = "deferred", "proposal awaits capacity"
	}
	switch {
	case d.PriorityMapped:
	case unmapped == holdUnmapped:
		d.Disposition = "held"
		d.Reason = d.Row.Note + "; priority unmapped; explicit policy holds selection"
	default:
		d.Reason += observedScoreKept
	}
	return d
}
