package main

// milestonereport.go — `statusgen milestone-report`: one selected milestone
// version read through the canonical readers and written as milestone-report/v1
// (milestone-support/13).
//
// OWNER. This file joins; it decides nothing. Records come from the plan reader
// (milestones.go), edges from the retained graph input (milestonegraph.go),
// work, holds, acceptance and availability from evaluation/readiness.go through
// streamMilestoneSection, and counts, membership and receipts from
// milestonehistory.go. buildMilestoneReport takes explicit values. The verb is
// read-only: it writes one document to stdout and nothing anywhere else.
//
// Exit: 0 a valid document was written, including one whose coverage is unknown;
// 2 usage; 6 could-not-check, no truthful document could be built.

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/evaluation"
	"github.com/medici-finance/assay/statusgen/streamview"
	"github.com/medici-finance/assay/statusgen/workref"
)

const (
	milestoneReportExitOK            = 0
	milestoneReportExitUsage         = 2
	milestoneReportExitCouldNotCheck = 6
)

// milestoneReportInput is every explicit input to buildMilestoneReport.
type milestoneReportInput struct {
	Ref       string // exact <cell>:<repo>:<stream>:m-<NN>@<version>
	Repo      string // <owner>/<name>
	Source    streamview.SourceRef
	Observed  time.Time
	Stream    *Stream // the stream that owns the selected milestone
	Streams   []*Stream
	Graph     *retainedMilestoneGraph
	Readiness *evaluation.ReadinessResult
	// Membership and History are the historical readings; a gap says why one
	// was not read, and every point it affects is unknown for that reason.
	Membership    []*MembershipRecord
	MembershipGap string
	History       []HistoryEntry
	HistoryGap    string
	Identities    *briefIdentities
	TZ            string
	AsOf          time.Time
	// BriefPaths maps a brief key to its repository-relative file.
	BriefPaths map[string]string
}

// buildMilestoneReport assembles and validates the document.
func buildMilestoneReport(in milestoneReportInput) (*streamview.MilestoneReport, error) {
	if in.Stream == nil {
		return nil, errors.New("milestone report: no owning stream was supplied")
	}
	r := &streamview.MilestoneReport{
		Contract: streamview.MilestoneReportVersion, Selected: in.Ref, Repo: in.Repo,
		GeneratedAt: in.Observed.UTC(), Timezone: in.TZ,
	}
	sec := streamMilestoneSection(in.Stream.Milestones, in.Readiness, in.Repo, in.Source, in.Observed)
	r.Provenance, r.Coverage, r.Unknowns = sec.Provenance, sec.Coverage, sec.Unknowns
	for i := range sec.Items {
		if sec.Items[i].Ref == in.Ref {
			r.Milestone = &sec.Items[i]
		}
	}
	if r.Milestone == nil {
		why := sec.Provenance.Reason
		if why == "" || len(sec.Items) > 0 {
			why = "the stream's milestone plan has no record of this version"
		}
		r.Provenance.Availability, r.Provenance.Reason = streamview.CouldNotCheck, why
		r.Coverage = streamview.CoverageUnknown
		r.Unknowns = append(append([]string{why}, sec.Unknowns...), sec.Provenance.Diagnostics...)
	} else if in.Graph == nil {
		return nil, errors.New("milestone report: a milestone record was read but no canonical graph was supplied")
	} else if slices.Contains(r.Milestone.Prerequisites, in.Ref) {
		return nil, fmt.Errorf("milestone report: dependency cycle: %s requires itself", in.Ref) // self-requirement
	}
	if err := reportHistory(r, in); err != nil {
		return nil, err
	}
	if r.Milestone != nil {
		w := newReportWalk(in)
		w.milestone(in.Ref)
		w.finish(r)
	} else {
		r.CriticalPath = streamview.ReportPath{Nodes: []string{}, Provisional: true, Reasons: []string{"the selected milestone could not be read"}}
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return r, nil
}

// reportHistory fills the points, scope changes and receipts.
func reportHistory(r *streamview.MilestoneReport, in milestoneReportInput) error {
	points, err := MilestoneHistoryCounts(HistoryCountInput{
		TZ: in.TZ, AsOf: in.AsOf, Milestones: []string{in.Ref}, Expand: true, // expanded-counts
		Membership: in.Membership, History: in.History, Identities: in.Identities,
	})
	if err != nil {
		return err
	}
	gap := in.MembershipGap
	if gap == "" {
		gap = in.HistoryGap
	}
	name := reportNames(in.Graph)
	for _, p := range points {
		rp := streamview.ReportPoint{Kind: p.Kind, Label: p.Label, At: p.At, Incomplete: p.Incomplete,
			UnknownLifecycle: p.UnknownLifecycle, Unknown: p.Unknown, Sources: p.Sources}
		if c := p.Counts; c != nil && gap == "" {
			rp.Counts = &streamview.ReportCounts{TotalWork: c.TotalWork, Remaining: c.Remaining, NotStarted: c.NotStarted,
				BeingImplemented: c.BeingImplemented, AwaitingVerification: c.AwaitingVerification,
				AwaitingFinalApproval: c.AwaitingApproval, Blocked: c.Blocked, Withdrawn: c.Withdrawn}
			rp.Blocked = name(p.BlockedBriefs)
		} else if gap != "" {
			rp.Unknown = append([]string{gap}, p.Unknown...) // source-gap
		}
		r.Points = append(r.Points, rp)
	}
	if in.MembershipGap != "" {
		return nil
	}
	r.ScopeChanges = scopeChanges(in.Membership, in.Ref, points[0].At, in.AsOf, name)
	for _, s := range acceptedScope(in.Membership, in.Ref, in.AsOf) {
		r.Receipts = append(r.Receipts, streamview.ReportReceipt{Receipt: s.Receipt, State: s.State, Coverage: s.Coverage,
			Accepted: name(s.Accepted), AddedAfter: name(s.AddedAfter), Removed: name(s.Removed)})
	}
	return nil
}

// reportNames maps permanent identities, with any pinned revision, to the brief
// keys the graph uses. An identity the current tree does not carry stays a uuid.
func reportNames(g *retainedMilestoneGraph) func([]string) []string {
	byID := map[string]string{}
	if g != nil {
		for _, b := range g.Input.Briefs {
			if b.ID != "" {
				byID[b.ID] = b.Key
			}
		}
	}
	return func(ids []string) []string {
		out := make([]string, 0, len(ids))
		for _, id := range ids {
			if k := byID[memberKey(id)]; k != "" {
				id = k + strings.TrimPrefix(id, memberKey(id))
			}
			out = append(out, id)
		}
		sort.Strings(out)
		return out
	}
}

// scopeChanges compares consecutive readings of ref's expanded plan, reporting
// those after from and up to to, so it explains the same total the points count.
// An unreadable record is reported as unknown; the next readable plan is compared
// with the last known one, so a gap never reads as removed scope.
func scopeChanges(recs []*MembershipRecord, ref string, from, to time.Time, name func([]string) []string) []streamview.ReportScopeChange {
	var instants []time.Time
	for _, m := range recs {
		if m.Observation == "members" && !m.OccurredAt.After(to) {
			instants = append(instants, m.OccurredAt)
		}
	}
	slices.SortFunc(instants, time.Time.Compare)
	instants = slices.CompactFunc(instants, time.Time.Equal)
	var out []streamview.ReportScopeChange
	var last []string
	blind, partial := false, false
	for _, at := range instants {
		if membershipAt(recs, ref, at) == nil {
			continue // the selected milestone does not exist yet
		}
		plan := planAt(recs, []string{ref}, true, at)
		c := streamview.ReportScopeChange{At: at.UTC(), Revision: revisionAt(append(plan.records, recs...), at), Coverage: "observed"}
		changed := false
		if len(plan.unknown) > 0 {
			c.Coverage = "unknown"
			changed, blind = !blind, true
		} else {
			if plan.partial {
				c.Coverage = "partial"
			}
			c.Added, c.Removed = name(without(plan.members, last)), name(without(last, plan.members))
			changed = blind || plan.partial != partial || len(c.Added)+len(c.Removed) > 0
			last, blind, partial = plan.members, false, plan.partial
		}
		if changed && at.After(from) {
			out = append(out, c)
		}
	}
	return out
}

// revisionAt is the commit of the first of recs that changed at exactly at.
func revisionAt(recs []*MembershipRecord, at time.Time) string {
	for _, m := range recs {
		if m.Observation == "members" && m.OccurredAt.Equal(at) {
			return m.Revision
		}
	}
	return ""
}

func without(list, drop []string) []string {
	var out []string
	for _, x := range list {
		if !slices.Contains(drop, x) {
			out = append(out, x)
		}
	}
	return out
}

// reportWalk collects the unfinished prerequisite closure of one milestone from
// the canonical graph input. It stops at done briefs and satisfied milestones.
type reportWalk struct {
	in           milestoneReportInput
	briefs       map[string]evaluation.GraphBrief
	milestones   map[string]evaluation.GraphMilestone
	parked       map[string]bool // milestone ref -> its stream is not active
	direct       map[string]bool
	holds        map[string]evaluation.EligibilityState
	holdWhy      map[string]string
	nodes        map[string]streamview.ReportNode
	requirements map[string]streamview.ReportRequirement
	edges        map[streamview.ReportEdge]bool
	walked       map[string]bool
}

func newReportWalk(in milestoneReportInput) *reportWalk {
	w := &reportWalk{in: in, briefs: map[string]evaluation.GraphBrief{}, milestones: map[string]evaluation.GraphMilestone{},
		parked: map[string]bool{}, direct: map[string]bool{}, holds: map[string]evaluation.EligibilityState{}, holdWhy: map[string]string{},
		nodes: map[string]streamview.ReportNode{}, requirements: map[string]streamview.ReportRequirement{},
		edges: map[streamview.ReportEdge]bool{}, walked: map[string]bool{}}
	for _, b := range in.Graph.Input.Briefs {
		w.briefs[b.Key] = b
	}
	for _, m := range in.Graph.Input.Milestones {
		w.milestones[m.Ref()] = m
	}
	for _, s := range in.Streams {
		if s.Milestones != nil {
			for _, rec := range s.Milestones.Records {
				w.parked[rec.Ref()] = s.Status != "active"
			}
		}
	}
	for _, p := range w.milestones[in.Ref].Requires {
		w.direct[p.Ref()] = true
	}
	if in.Readiness != nil {
		for _, h := range in.Readiness.Milestones[in.Ref].Holds {
			if h.Kind == evaluation.HoldPrerequisite && w.holds[h.Ref] != evaluation.StateUnsatisfied {
				w.holds[h.Ref], w.holdWhy[h.Ref] = h.State, h.Reason
			}
		}
	}
	return w
}

func (w *reportWalk) edge(from, to, kind string) {
	w.edges[streamview.ReportEdge{From: from, To: to, Kind: kind}] = true
}

// milestone walks one milestone's own contributors and prerequisites.
func (w *reportWalk) milestone(ref string) {
	if w.walked[ref] {
		return
	}
	w.walked[ref] = true
	m := w.milestones[ref]
	for _, pin := range m.Contributes {
		obs := evaluation.PinObservation{Why: "no source snapshot was supplied"}
		if w.in.Graph.Input.Lookup != nil {
			obs = w.in.Graph.Input.Lookup(pin)
		}
		why := ""
		if !obs.Found {
			why = obs.Why
		}
		w.brief(pin.Key, why)
		w.edge(pin.Key, ref, streamview.EdgeContributes)
	}
	for _, pin := range m.Requires {
		w.require(pin)
		w.edge(pin.Ref(), ref, streamview.EdgeRequires)
	}
}

// brief records one brief; unreadable is why this pin could not be bound.
func (w *reportWalk) brief(key, unreadable string) {
	b, scanned := w.briefs[key]
	n, seen := w.nodes[key]
	if !seen {
		n = streamview.ReportNode{Ref: key, Status: b.Status}
		if row, ok := w.in.Graph.Rows[key]; ok {
			n.Parked = row.Stream.Status != "active"
			for _, x := range row.Stream.Briefs {
				if x.Num == row.Num {
					n.Title, n.Effort, n.Gate = x.Title, x.Effort, x.Gate
				}
			}
		}
		if p := w.in.BriefPaths[key]; p != "" {
			ref := streamview.EvidenceRef{Kind: streamview.EvidencePath, Repo: w.in.Repo, Path: p}
			if ref.Validate() == nil {
				n.Evidence = &ref
			}
		}
	}
	switch {
	case !scanned && unreadable == "":
		unreadable = "brief " + key + " is not in a loaded source snapshot"
	case scanned && !knownReportStatus(b.Status):
		unreadable = fmt.Sprintf("the brief's status %q is not a lifecycle state", b.Status)
	}
	if unreadable != "" {
		n.Status, n.Reason = streamview.ReportStatusUnknown, unreadable
	}
	w.nodes[key] = n
	if n.Status == "done" || w.walked[key] {
		return
	}
	w.walked[key] = true
	for _, d := range b.Depends {
		w.brief(d, "")
		w.edge(d, key, streamview.EdgeDepends) // depends-edge
	}
	for _, pin := range b.Requires {
		w.require(pin)
		w.edge(pin.Ref(), key, streamview.EdgeStart)
	}
}

func knownReportStatus(s string) bool {
	switch s {
	case "todo", "in-progress", "implemented", "verified", "blocked", "withdrawn", "done":
		return true
	}
	return false
}

// require records one prerequisite milestone and walks it while unsatisfied.
func (w *reportWalk) require(pin evaluation.MilestonePin) {
	ref := pin.Ref()
	if _, seen := w.requirements[ref]; seen || ref == w.in.Ref {
		return
	}
	q := streamview.ReportRequirement{Ref: ref, Direct: w.direct[ref], Parked: w.parked[ref]}
	q.State, q.Reason = w.requirementState(pin)
	w.requirements[ref] = q
	if q.State != streamview.RequirementSatisfied {
		w.milestone(ref)
	}
}

// requirementState reads the evaluator's answer; it never infers acceptance
// from finished work.
func (w *reportWalk) requirementState(pin evaluation.MilestonePin) (string, string) {
	ref := pin.Ref()
	if pin.Key == "" {
		return streamview.RequirementCouldNotCheck, "the reference did not resolve: " + pin.Why
	}
	if _, ok := w.milestones[ref]; !ok {
		return streamview.RequirementCouldNotCheck, "not a loaded record version"
	}
	if w.in.Readiness == nil {
		return streamview.RequirementCouldNotCheck, "no readiness evaluation was supplied"
	}
	m, ok := w.in.Readiness.Milestones[ref]
	if !ok {
		return streamview.RequirementCouldNotCheck, "the readiness evaluation has no result for this milestone"
	}
	state, held := w.holds[ref]
	switch {
	case m.Availability == evaluation.AvailabilityBlocked || state == evaluation.StateUnsatisfied:
		if m.WorkRemaining > 0 {
			return streamview.RequirementUnsatisfied, fmt.Sprintf("%d contributing briefs remain", m.WorkRemaining)
		}
		if state == evaluation.StateUnsatisfied {
			return streamview.RequirementUnsatisfied, w.holdWhy[ref]
		}
		return streamview.RequirementUnsatisfied, "the evaluator holds this milestone: " + firstHold(m)
	case held:
		return streamview.RequirementCouldNotCheck, w.holdWhy[ref]
	case m.Availability != evaluation.AvailabilitySupported:
		return streamview.RequirementCouldNotCheck, firstHold(m)
	}
	return streamview.RequirementSatisfied, ""
}

func firstHold(m evaluation.MilestoneReadiness) string {
	for _, h := range m.Holds {
		if h.Reason != "" {
			return h.Reason
		}
	}
	return "no reason recorded"
}

// finish writes the graph. Finished work leaves it and stays under Completed.
func (w *reportWalk) finish(r *streamview.MilestoneReport) {
	open := map[string]bool{w.in.Ref: true}
	for _, k := range sortedKeys(w.nodes) {
		if n := w.nodes[k]; n.Status == "done" {
			r.Completed = append(r.Completed, n)
		} else {
			open[k] = true
			r.Unfinished = append(r.Unfinished, n)
		}
	}
	for _, k := range sortedKeys(w.requirements) {
		q := w.requirements[k]
		open[k] = q.State != streamview.RequirementSatisfied
		r.Requirements = append(r.Requirements, q)
	}
	for e := range w.edges {
		if open[e.From] && open[e.To] {
			r.Edges = append(r.Edges, e)
		}
	}
	sort.Slice(r.Edges, func(i, j int) bool {
		a, b := r.Edges[i], r.Edges[j]
		return a.From+"\x00"+a.To+"\x00"+a.Kind < b.From+"\x00"+b.To+"\x00"+b.Kind
	})
	r.CriticalPath = reportPath(r)
}

// reportWeight is the trace-path-to-live weight of one unfinished brief.
func reportWeight(n streamview.ReportNode) (int, string) {
	switch n.Status {
	case "implemented":
		return 1, ""
	case "verified":
		return 0, ""
	case "withdrawn":
		return 0, n.Ref + " is withdrawn but still listed; re-scoping it is a human decision"
	case streamview.ReportStatusUnknown:
		return 0, n.Ref + " has no readable status"
	}
	weight, ok := map[string]int{"S": 1, "M": 2, "L": 3}[n.Effort]
	if n.Gate == "human" {
		weight++
	}
	if !ok {
		return weight, n.Ref + " has no S, M or L effort"
	}
	return weight, ""
}

// reportPath finds the heaviest chain of unfinished work that ends at the
// selected milestone. A cycle has no longest chain, so it yields no path.
func reportPath(r *streamview.MilestoneReport) streamview.ReportPath {
	weight := map[string]int{}
	var why []string
	if r.Coverage != streamview.CoverageKnown {
		why = append(why, "milestone coverage is unknown")
	}
	for _, n := range r.Unfinished {
		w, reason := reportWeight(n)
		weight[n.Ref] = w
		if reason != "" {
			why = append(why, reason)
		}
	}
	for _, q := range r.Requirements {
		if q.State == streamview.RequirementCouldNotCheck {
			why = append(why, q.Ref+" could not be checked")
		}
	}
	into := map[string][]string{}
	for _, e := range r.Edges {
		into[e.To] = append(into[e.To], e.From)
	}
	type chain struct {
		weight int
		nodes  []string
	}
	best, onStack, cycle := map[string]chain{}, map[string]bool{}, false
	var visit func(string) chain
	visit = func(at string) chain {
		if c, ok := best[at]; ok {
			return c
		}
		if onStack[at] {
			cycle = true
			return chain{}
		}
		onStack[at] = true
		var top chain
		for _, from := range into[at] { // edges are sorted, so ties are stable
			if c := visit(from); c.weight > top.weight || (c.weight == top.weight && len(c.nodes) > len(top.nodes)) {
				top = c
			}
		}
		onStack[at] = false
		c := chain{weight: top.weight + weight[at], nodes: append(slices.Clone(top.nodes), at)}
		best[at] = c
		return c
	}
	c := visit(r.Selected)
	if cycle {
		c, why = chain{nodes: []string{}}, append(why, "the prerequisites contain a dependency cycle")
	}
	return streamview.ReportPath{Nodes: c.nodes, Weight: c.weight, Provisional: len(why) > 0, Reasons: why}
}

// selectMilestone resolves the requested milestone against the loaded records.
// Without a version it binds only when exactly one version is recorded.
func selectMilestone(want string, owner *workref.Context, reg workref.Registry, streams []*Stream) (string, *Stream, error) {
	spelled := want
	versioned := strings.Contains(want, "@")
	if !versioned {
		spelled += "@1" // only to resolve the identity; the version is chosen below
	}
	res, err := workref.Resolve(spelled, owner, reg, workref.TypedMilestone)
	if err != nil {
		return "", nil, fmt.Errorf("milestone %q: %w", want, err)
	}
	key := res.String()
	if res.Cell != owner.Cell || res.Repo != owner.Repo {
		return "", nil, fmt.Errorf("milestone %s is owned by another root; run the report there", key)
	}
	var owning *Stream
	for _, s := range streams {
		if s.Name == res.Stream {
			owning = s
		}
	}
	if owning == nil {
		return "", nil, fmt.Errorf("no loaded stream %q owns milestone %s", res.Stream, key)
	}
	if versioned {
		return fmt.Sprintf("%s@%d", key, res.Revision), owning, nil
	}
	var found []string
	if owning.Milestones != nil {
		for _, rec := range owning.Milestones.Records {
			if rec.Key == key {
				found = append(found, rec.Ref())
			}
		}
	}
	if len(found) != 1 {
		return "", nil, fmt.Errorf("milestone %s has %d readable versions (%s); name one as @<version>", key, len(found), strings.Join(found, ", "))
	}
	return found[0], owning, nil
}

// readMilestoneReport is the host adapter: it gathers the canonical readings of
// one root for the pure builder.
func readMilestoneReport(root, want, tz string, asOf, now time.Time) (*streamview.MilestoneReport, error) {
	reg, _, err := loadGraphRepos(root)
	if err != nil {
		return nil, err
	}
	owner, registry, why := milestoneOwner(reg)
	if why != "" {
		return nil, fmt.Errorf("the owning root could not be established: %s", why)
	}
	streams, _, err := loadHydratedStreams(root)
	if err != nil {
		return nil, err
	}
	ref, s, err := selectMilestone(want, owner, registry, streams)
	if err != nil {
		return nil, err
	}
	head := fullTreeRevision(root)
	if head == "" {
		return nil, errors.New("no source revision: the root's HEAD could not be read")
	}
	in := milestoneReportInput{Ref: ref, Repo: reg.Aliases[owner.Repo].Repo, Observed: now, Stream: s, Streams: streams,
		Graph: s.MilestoneGraph, Readiness: s.MilestoneReadiness, TZ: tz, AsOf: asOf, BriefPaths: map[string]string{}}
	in.Source = streamview.SourceRef{Repo: in.Repo, Path: path.Join("docs", "streams", s.Name, "README.md"), Revision: head}
	if in.Graph != nil {
		for key, row := range in.Graph.Rows {
			if rel, err := filepath.Rel(root, briefPathFor(row.Stream, row.Num)); err == nil {
				in.BriefPaths[key] = filepath.ToSlash(rel)
			}
		}
	}
	// Capability first: records this reader may not read have no history here.
	if s.Milestones == nil || len(s.Milestones.Records) == 0 {
		in.MembershipGap = "the milestone's records were not read, so its membership history was not read"
		return buildMilestoneReport(in)
	}
	in.Membership, in.Identities, in.MembershipGap = readReportMembership(root, s.Name, in.Repo, now)
	if _, err := os.Stat(historyAbsPath(root)); err != nil {
		in.HistoryGap = "the lifecycle history could not be read"
	} else if in.History, err = LoadHistory(historyAbsPath(root)); err != nil {
		in.HistoryGap = "the lifecycle history could not be read"
	}
	return buildMilestoneReport(in)
}

// readReportMembership replays the stream's records on the first-parent line,
// then those of every stream in this root that a replayed record ever required.
// The gap names what is missing; a shallow clone hides commits, so it is one.
func readReportMembership(root, stream, repo string, now time.Time) ([]*MembershipRecord, *briefIdentities, string) {
	ids := treeIdentities(root)
	if ids == nil {
		return nil, nil, "brief identities could not be read"
	}
	if !historyComplete(root) {
		return nil, ids, "the clone is shallow or its depth is unknown, so the membership history is incomplete"
	}
	var out []*MembershipRecord
	queue := []string{stream}
	for i := 0; i < len(queue); i++ {
		commits, err := readMilestoneCommits(root, queue[i])
		if err != nil {
			return nil, ids, "the commits of stream " + queue[i] + "'s milestone directory could not be read"
		}
		recs, _, err := membershipObservations(commits, membershipSource{Stream: queue[i], Owner: *ids.declaring, Registry: ids.bound, Repo: repo}, now)
		if err != nil {
			return nil, ids, "the milestone membership replay failed for stream " + queue[i]
		}
		out = append(out, recs...)
		for _, m := range recs {
			for _, ref := range m.Prerequisites {
				// Another root has no history here, so its points stay unknown.
				q, err := workref.Parse(ref, workref.TypedMilestone)
				if err == nil && q.Cell == ids.declaring.Cell && q.Repo == ids.declaring.Repo && !slices.Contains(queue, q.Stream) {
					queue = append(queue, q.Stream)
				}
			}
		}
	}
	return out, ids, ""
}

func runMilestoneReport(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("milestone-report", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "repository root to read; a full, clean clone, since readings are bound to its HEAD")
	want := fs.String("milestone", "", "milestone to report, <cell>:<repo>:<stream>:m-<NN>[@<version>]")
	tz := fs.String("tz", "", "IANA timezone of the daily points (required; there is no default)")
	at := fs.String("as-of", "", "RFC 3339 instant of the last point (default: now)")
	if err := fs.Parse(args); err != nil {
		return milestoneReportExitUsage
	}
	now := time.Now().UTC()
	asOf := now
	var err error
	if *at != "" {
		asOf, err = time.Parse(time.RFC3339, *at)
	}
	if err != nil || fs.NArg() > 0 || *want == "" || *tz == "" || asOf.After(now) {
		_, _ = fmt.Fprintln(stderr, "statusgen milestone-report: needs --milestone REF and --tz IANA-NAME, takes no arguments, and --as-of must be a past RFC 3339 instant")
		return milestoneReportExitUsage
	}
	r, err := readMilestoneReport(*root, *want, *tz, asOf, now)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "statusgen milestone-report: could-not-check — %v\n", err)
		return milestoneReportExitCouldNotCheck
	}
	b, err := streamview.EncodeMilestoneReport(r)
	if err == nil {
		_, err = stdout.Write(b)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "statusgen milestone-report: could-not-check — %v\n", err)
		return milestoneReportExitCouldNotCheck
	}
	return milestoneReportExitOK
}
