package streamview

// milestonereport.go — the milestone-report/v1 document: one selected milestone
// version with its history counts, unfinished prerequisite graph, completed
// evidence and coverage (milestone-support/13).
//
// The document carries what the canonical graph, readiness, view and history
// readers returned. Nothing here fetches, claims, approves, launches or stores.
// Validate refuses a document whose parts contradict each other, so a consumer
// never has to choose between two readings of one fact.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// MilestoneReportVersion is the contract discriminator of a milestone report.
const MilestoneReportVersion = "milestone-report/v1"

// Observation point kinds and the fixed shape of the chart window.
const (
	PointPeriod      = "period"
	PointDay         = "day"
	reportPeriods    = 3
	reportDays       = 7
	reportPointCount = reportPeriods + reportDays
)

// Requirement states of a prerequisite milestone.
const (
	RequirementSatisfied     = "satisfied"
	RequirementUnsatisfied   = "unsatisfied"
	RequirementCouldNotCheck = "could-not-check"
)

// Edge kinds: work a milestone lists, a milestone it requires, a brief a brief
// depends on, and a milestone a brief must have before it starts.
const (
	EdgeContributes = "contributes"
	EdgeRequires    = "requires"
	EdgeDepends     = "depends"
	EdgeStart       = "start-requirement"
)

// ReportStatusUnknown is the node status when no lifecycle could be read.
const ReportStatusUnknown = "unknown"

var (
	reportStatuses = map[string]bool{"todo": true, "in-progress": true, "implemented": true, "verified": true,
		"blocked": true, "withdrawn": true, "done": true, ReportStatusUnknown: true}
	reportEdgeKinds = map[string]bool{EdgeContributes: true, EdgeRequires: true, EdgeDepends: true, EdgeStart: true}
)

// ReportCounts are briefs, never effort and never a share of usable capability.
// The six lines come first; Blocked and Withdrawn are disclosures.
type ReportCounts struct {
	TotalWork             int `json:"totalWork"`
	Remaining             int `json:"remaining"`
	NotStarted            int `json:"notStarted"`
	BeingImplemented      int `json:"beingImplemented"`
	AwaitingVerification  int `json:"awaitingVerification"`
	AwaitingFinalApproval int `json:"awaitingFinalApproval"`
	Blocked               int `json:"blocked"`
	Withdrawn             int `json:"withdrawn"`
}

// ReportPoint is one end-of-day or period-end observation of the expanded
// plan in force at that instant. Counts is null when the point is unknown; it is never zero.
type ReportPoint struct {
	Kind             string        `json:"kind"`
	Label            string        `json:"label"`
	At               time.Time     `json:"at"`
	Counts           *ReportCounts `json:"counts"`
	Incomplete       bool          `json:"incomplete"`
	UnknownLifecycle int           `json:"unknownLifecycle"`
	Unknown          []string      `json:"unknown,omitempty"`
	Blocked          []string      `json:"blocked,omitempty"`
	Sources          []string      `json:"sources,omitempty"`
}

// ReportScopeChange is one change of the briefs in the expanded plan. Coverage
// unknown means the record was unreadable at Revision, not that scope emptied.
type ReportScopeChange struct {
	At       time.Time `json:"at"`
	Revision string    `json:"revision"`
	Coverage string    `json:"coverage"`
	Added    []string  `json:"added,omitempty"`
	Removed  []string  `json:"removed,omitempty"`
}

// ReportReceipt is one acceptance receipt read against the current scope. The
// receipt keeps its own accepted set; later work never joins it.
type ReportReceipt struct {
	Receipt    string   `json:"receipt"`
	State      string   `json:"state"`
	Coverage   string   `json:"coverage"`
	Accepted   []string `json:"accepted"`
	AddedAfter []string `json:"addedAfter,omitempty"`
	Removed    []string `json:"removed,omitempty"`
}

// ReportNode is one brief of the prerequisite closure.
type ReportNode struct {
	Ref      string       `json:"ref"`
	Title    string       `json:"title,omitempty"`
	Status   string       `json:"status"`
	Effort   string       `json:"effort,omitempty"`
	Gate     string       `json:"gate,omitempty"`
	Parked   bool         `json:"parked,omitempty"`
	Reason   string       `json:"reason,omitempty"`
	Evidence *EvidenceRef `json:"evidence,omitempty"`
}

// ReportRequirement is one prerequisite milestone version. Direct marks the
// selected milestone's own prerequisites; Parked says its stream is not active.
type ReportRequirement struct {
	Ref    string `json:"ref"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	Direct bool   `json:"direct,omitempty"`
	Parked bool   `json:"parked,omitempty"`
}

// ReportEdge points from a prerequisite to what needs it.
type ReportEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

// ReportPath is the heaviest unfinished chain ending at the selected milestone.
type ReportPath struct {
	Nodes       []string `json:"nodes"`
	Weight      int      `json:"weight"`
	Provisional bool     `json:"provisional"`
	Reasons     []string `json:"reasons,omitempty"`
}

// MilestoneReport is the whole document.
type MilestoneReport struct {
	Contract string `json:"contract"`
	// Selected is the exact versioned reference the report is about.
	Selected    string     `json:"selected"`
	Repo        string     `json:"repo"`
	GeneratedAt time.Time  `json:"generatedAt"`
	Provenance  Provenance `json:"provenance"`
	Coverage    string     `json:"coverage"`
	Unknowns    []string   `json:"unknowns,omitempty"`
	// Milestone is null when the selected record could not be read.
	Milestone    *MilestoneItem      `json:"milestone"`
	Timezone     string              `json:"timezone"`
	Points       []ReportPoint       `json:"points"`
	ScopeChanges []ReportScopeChange `json:"scopeChanges,omitempty"`
	Receipts     []ReportReceipt     `json:"receipts,omitempty"`
	// Unfinished holds every closure brief that is not done; Completed holds the
	// done ones with their evidence. No brief is in both. The closure stops at a
	// satisfied prerequisite milestone, which stands for its own briefs.
	Unfinished   []ReportNode        `json:"unfinished,omitempty"`
	Completed    []ReportNode        `json:"completed,omitempty"`
	Requirements []ReportRequirement `json:"requirements,omitempty"`
	Edges        []ReportEdge        `json:"edges,omitempty"`
	CriticalPath ReportPath          `json:"criticalPath"`
}

// Validate reports every contradiction in the document.
func (r *MilestoneReport) Validate() error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf("milestone report: "+format, a...)) }
	if r.Contract != MilestoneReportVersion {
		bad("contract %q is not %s", r.Contract, MilestoneReportVersion)
	}
	if r.Selected == "" || r.Repo == "" || r.Timezone == "" || r.GeneratedAt.IsZero() {
		bad("selected, repo, timezone and generatedAt are required")
	}
	errs = append(errs, r.Provenance.validate("milestone report", r.Milestone != nil)...)
	switch r.Coverage {
	case CoverageKnown:
		if len(r.Unknowns) > 0 || r.Milestone == nil {
			bad("coverage is known but an unknown is listed or the milestone was not read")
		}
		if r.Provenance.Availability == Partial {
			bad("a partial reading cannot claim known coverage")
		}
	case CoverageUnknown:
		if len(r.Unknowns) == 0 {
			bad("coverage is unknown but no unknown is listed")
		}
	default:
		bad("coverage %q is not one of known|unknown", r.Coverage)
	}
	errs = append(errs, r.validatePoints()...)
	for i, c := range r.ScopeChanges {
		if c.Revision == "" || c.At.IsZero() || (c.Coverage != "observed" && c.Coverage != "partial" && c.Coverage != "unknown") {
			bad("scopeChanges[%d] lacks revision, time or a valid coverage", i)
		}
		if c.Coverage == "unknown" && len(c.Added)+len(c.Removed) > 0 {
			bad("scopeChanges[%d] states a change from an unreadable record", i)
		}
	}
	for i, c := range r.Receipts {
		if c.Receipt == "" || c.State == "" || (c.Coverage != "observed" && c.Coverage != "unknown") {
			bad("receipts[%d] lacks receipt, state or a valid coverage", i)
		}
	}
	errs = append(errs, r.validateGraph()...)
	return errors.Join(errs...)
}

func (r *MilestoneReport) validatePoints() []error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf("milestone report: "+format, a...)) }
	if len(r.Points) != reportPointCount {
		bad("%d observation points, want %d period ends then %d days", len(r.Points), reportPeriods, reportDays)
		return errs
	}
	for i, p := range r.Points {
		want := PointDay
		if i < reportPeriods {
			want = PointPeriod
		}
		if p.Kind != want || p.Label == "" || p.At.IsZero() {
			bad("points[%d] is %q, want a labelled, dated %s", i, p.Kind, want)
		}
		if i > 0 && !p.At.After(r.Points[i-1].At) {
			bad("points[%d] is not after the point before it", i)
		}
		c := p.Counts
		if c == nil {
			if len(p.Unknown) == 0 {
				bad("points[%d] has no counts and no reason", i) // missing-reading
			}
			continue
		}
		if len(p.Unknown) > 0 {
			bad("points[%d] has counts and an unknown reading", i)
		}
		if p.UnknownLifecycle < 0 || (p.UnknownLifecycle > 0 && !p.Incomplete) {
			bad("points[%d] has unread lifecycles but is not marked incomplete", i)
		}
		for _, n := range []int{c.TotalWork, c.Remaining, c.NotStarted, c.BeingImplemented, c.AwaitingVerification, c.AwaitingFinalApproval, c.Blocked, c.Withdrawn} {
			if n < 0 {
				bad("points[%d] has a negative count", i)
				break
			}
		}
		if sum := c.NotStarted + c.BeingImplemented + c.AwaitingVerification + c.AwaitingFinalApproval + c.Blocked; sum != c.Remaining || c.Remaining > c.TotalWork {
			bad("points[%d] is inconsistent: remaining %d, stages %d, total %d", i, c.Remaining, sum, c.TotalWork)
		}
	}
	return errs
}

func (r *MilestoneReport) validateGraph() []error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf("milestone report: "+format, a...)) }
	known := map[string]bool{r.Selected: true}
	open := map[string]bool{r.Selected: true} // what the prerequisite graph may show
	unfinished := map[string]bool{}
	blind := false
	add := func(ref, where string) {
		if ref == "" || known[ref] {
			bad("%s: ref %q is empty or listed twice", where, ref)
		}
		known[ref] = true
	}
	evidence := func(n ReportNode, where string) {
		if n.Evidence != nil {
			if err := n.Evidence.Validate(); err != nil {
				bad("%s %w", where, err) // item-evidence
			}
		}
	}
	for i, n := range r.Unfinished {
		evidence(n, fmt.Sprintf("unfinished[%d]", i))
		add(n.Ref, fmt.Sprintf("unfinished[%d]", i))
		unfinished[n.Ref], open[n.Ref] = true, true
		if !reportStatuses[n.Status] || n.Status == "done" {
			bad("unfinished[%d] has status %q", i, n.Status)
		}
		if n.Status == ReportStatusUnknown {
			blind = true
			if n.Reason == "" {
				bad("unfinished[%d] is unknown without a reason", i)
			}
		}
	}
	for i, n := range r.Completed {
		evidence(n, fmt.Sprintf("completed[%d]", i))
		add(n.Ref, fmt.Sprintf("completed[%d]", i))
		if n.Status != "done" {
			bad("completed[%d] has status %q, want done", i, n.Status)
		}
	}
	states := map[string]string{}
	for i, q := range r.Requirements {
		add(q.Ref, fmt.Sprintf("requirements[%d]", i))
		states[q.Ref] = q.State
		open[q.Ref] = q.State != RequirementSatisfied
		switch q.State {
		case RequirementSatisfied:
		case RequirementUnsatisfied, RequirementCouldNotCheck:
			if q.Reason == "" {
				bad("requirements[%d] is %s without a reason", i, q.State)
			}
			blind = blind || q.State == RequirementCouldNotCheck
		default:
			bad("requirements[%d] has state %q", i, q.State)
		}
	}
	for i, e := range r.Edges {
		if !open[e.From] || !open[e.To] || !reportEdgeKinds[e.Kind] {
			bad("edges[%d] %q -> %q (%q) names a finished or unlisted node, or no known kind", i, e.From, e.To, e.Kind)
		}
	}
	if it := r.Milestone; it != nil {
		if it.Ref != r.Selected || it.Title == "" {
			bad("the milestone item is %q, not the selected %q, or has no title", it.Ref, r.Selected)
		}
		errs = append(errs, it.validate("milestone report: milestone")...)
		for _, p := range it.Prerequisites {
			if _, ok := states[p]; !ok {
				bad("prerequisite %q is not among the requirements", p) // dropped-prerequisite
			}
		}
		for _, w := range it.Scope {
			if !known[w] {
				bad("contributor %q is in neither the unfinished graph nor the completed work", w)
			}
			if unfinished[w] && it.Work.State == WorkKnown && it.Work.Remaining == 0 {
				bad("contributor %q is unfinished but the milestone says none remain", w) // none-remain
			}
		}
		for _, w := range it.Work.Pending {
			if !unfinished[w] {
				bad("%q remains but is not in the unfinished graph", w)
			}
		}
	}
	for _, n := range r.CriticalPath.Nodes {
		if !open[n] {
			bad("critical path names finished or unlisted %q", n)
		}
	}
	if (r.Coverage != CoverageKnown || blind) && !r.CriticalPath.Provisional {
		bad("the critical path rests on an incomplete reading but is not provisional")
	}
	if r.CriticalPath.Provisional && len(r.CriticalPath.Reasons) == 0 {
		bad("the critical path is provisional without a reason")
	}
	return errs
}

// EncodeMilestoneReport validates and writes the document.
func EncodeMilestoneReport(r *MilestoneReport) ([]byte, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// ContractOf reads only the contract discriminator of a document.
func ContractOf(data []byte) string {
	var head struct {
		Contract string `json:"contract"`
	}
	if json.Unmarshal(data, &head) != nil {
		return ""
	}
	return head.Contract
}

// DecodeMilestoneReport reads one document strictly: another contract version,
// an unknown member, trailing data or an internal contradiction is refused.
func DecodeMilestoneReport(data []byte) (*MilestoneReport, error) {
	if got := ContractOf(data); got != MilestoneReportVersion {
		return nil, &UnsupportedVersionError{Got: got, Supported: []string{MilestoneReportVersion}}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r MilestoneReport
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("milestone report: %w", err)
	}
	if dec.More() {
		return nil, errors.New("milestone report: trailing data after the document")
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return &r, nil
}
