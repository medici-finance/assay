// Package milestone reports on one milestone: what it still needs, how its work moved over the
// last weeks, and the longest chain of work before it.
package milestone

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/streamview"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/statusgen/workref"
)

// Request says which milestone to report and when.
type Request struct {
	Milestone string // <cell>:<repo>:<stream>:m-<NN>[@<version>], short forms allowed
	Zone      string // IANA name of the days' timezone
	AsOf      time.Time
	Reads     readercaps.Advertisement // what this binary can read; records are read only if it lists them
	Accepted  map[string]Acceptance    // by milestone reference; a milestone not in it could not be checked
}

// Report reads the milestone. An error means there is no report; what could not be read inside
// one is said in it.
func Report(ctx context.Context, t *tree.Tree, q Request) (*streamview.MilestoneReport, error) {
	sc, err := scopeOf(t)
	if err != nil {
		return nil, fmt.Errorf("the owning root could not be established: %w", err)
	}
	g := newGraph(t, sc, q.Reads, q.Accepted)
	ref, s, err := g.choose(q.Milestone)
	if err != nil {
		return nil, err
	}
	if t.Git == nil || t.Git.Head == "" {
		return nil, errors.New("no source revision: the root's HEAD could not be read")
	}
	r := &streamview.MilestoneReport{Contract: streamview.MilestoneReportVersion, Selected: ref, Repo: g.repo(), GeneratedAt: t.Now.UTC(), Timezone: q.Zone}
	g.current(r, s)
	if r.Milestone != nil && slices.Contains(r.Milestone.Prerequisites, ref) {
		return nil, fmt.Errorf("milestone report: dependency cycle: %s requires itself", ref)
	}

	var ms []membership
	gap := "the milestone's records were not read, so its membership history was not read"
	if p := g.plans[s.Name]; p != nil && len(p.records) > 0 {
		gap = ""
		if ms, err = g.memberships(ctx, s.Name); err != nil {
			gap = err.Error()
		}
	}
	blind := gap != ""
	if gap == "" && lifecycleUnread(t) {
		gap = "the lifecycle history could not be read"
	}
	if r.Points, err = g.points(ms, gap, ref, q.Zone, q.AsOf); err != nil {
		return nil, err
	}
	if !blind {
		r.ScopeChanges = changes(ms, ref, r.Points[0].At, q.AsOf)
	}

	if r.Milestone != nil {
		w := newWalk(g, ref)
		w.milestone(ref)
		w.finish(r)
	} else {
		r.CriticalPath = streamview.ReportPath{Nodes: []string{}, Provisional: true, Reasons: []string{"the selected milestone could not be read"}}
	}
	return r, r.Validate()
}

// lifecycleUnread reports whether some status changes are missing from what was read.
func lifecycleUnread(t *tree.Tree) bool {
	const old = "docs/streams/.history.jsonl"
	markdown := slices.ContainsFunc(t.Streams, func(s *tree.Stream) bool { return !s.Native })
	return markdown && t.Paths[old] == tree.Absent ||
		slices.ContainsFunc(t.Gaps, func(g tree.Gap) bool { return strings.HasPrefix(g.Path, old) || strings.Contains(g.Path, "/records/") })
}

// choose finds the milestone a request names, and the one version there is when it names none.
func (g *graph) choose(want string) (string, *tree.Stream, error) {
	spelled, _, versioned := strings.Cut(want, "@")
	if spelled += "@1"; versioned {
		spelled = want
	}
	x, err := workref.Resolve(spelled, g.sc.owner, g.sc.reg, workref.TypedMilestone)
	if err != nil {
		return "", nil, fmt.Errorf("milestone %q: %w", want, err)
	}
	key := x.String()
	if x.Cell != g.sc.owner.Cell || x.Repo != g.sc.owner.Repo {
		return "", nil, fmt.Errorf("milestone %s is owned by another root; run the report there", key)
	}
	i := slices.IndexFunc(g.t.Streams, func(s *tree.Stream) bool { return s.Name == x.Stream })
	if i < 0 {
		return "", nil, fmt.Errorf("no loaded stream %q owns milestone %s", x.Stream, key)
	}
	s := g.t.Streams[i]
	if versioned {
		return pin(x), s, nil
	}
	var found []string
	if p := g.plans[s.Name]; p != nil {
		for _, r := range p.records {
			if r.key == key {
				found = append(found, r.ref())
			}
		}
	}
	if len(found) != 1 {
		return "", nil, fmt.Errorf("milestone %s has %d readable versions (%s); name one as @<version>", key, len(found), strings.Join(found, ", "))
	}
	return found[0], s, nil
}

// current fills in what the milestone is now, or why that could not be read.
func (g *graph) current(r *streamview.MilestoneReport, s *tree.Stream) {
	r.Provenance = streamview.Provenance{Availability: streamview.CouldNotCheck, ObservedAt: r.GeneratedAt}
	r.Coverage = streamview.CoverageUnknown
	p := g.plans[s.Name]
	if p == nil {
		r.Provenance.Reason = "stream did not opt in to milestone-v1"
		r.Unknowns = []string{r.Provenance.Reason}
		return
	}
	var unknowns []string
	for _, x := range slices.Concat(p.refused, p.unknown) {
		unknowns = append(unknowns, x.path+": "+x.why)
	}
	unknowns = append(unknowns, g.doubts()...)
	slices.Sort(unknowns)
	if len(p.records) > 0 || len(unknowns) == 0 {
		r.Provenance.Sources = []streamview.SourceRef{{Repo: r.Repo, Path: path.Join("docs/streams", s.Name, "README.md"), Revision: g.t.Git.Head}}
	}
	i := slices.IndexFunc(p.records, func(x record) bool { return x.ref() == r.Selected })
	if i < 0 {
		r.Provenance.Reason = "the stream's milestone plan has no record of this version"
		if len(p.records) == 0 && len(unknowns) > 0 {
			r.Provenance.Reason, r.Provenance.Diagnostics = "the milestone plan could not be read", unknowns
		}
		r.Unknowns = append([]string{r.Provenance.Reason}, unknowns...)
		return
	}
	r.Milestone, r.Unknowns = g.item(p.records[i]), unknowns
	r.Provenance.Availability, r.Provenance.Reason = streamview.Partial, "milestone coverage is incomplete"
	if len(unknowns) == 0 {
		r.Coverage, r.Provenance.Availability, r.Provenance.Reason = streamview.CoverageKnown, streamview.Available, ""
	}
}

// walk goes back from the milestone over everything still open before it.
type walk struct {
	g        *graph
	selected string
	direct   []string
	walked   map[string]bool
	nodes    map[string]streamview.ReportNode
	needs    map[string]streamview.ReportRequirement
	edges    map[streamview.ReportEdge]bool
}

func newWalk(g *graph, ref string) *walk {
	w := &walk{g: g, selected: ref, walked: map[string]bool{}, nodes: map[string]streamview.ReportNode{},
		needs: map[string]streamview.ReportRequirement{}, edges: map[streamview.ReportEdge]bool{}}
	for _, x := range g.nodes[ref].requires {
		w.direct = append(w.direct, pin(x))
	}
	return w
}

func (w *walk) edge(from, to, kind string) {
	w.edges[streamview.ReportEdge{From: from, To: to, Kind: kind}] = true
}

func (w *walk) milestone(ref string) {
	if w.walked[ref] {
		return
	}
	w.walked[ref] = true
	n := w.g.nodes[ref]
	for _, x := range n.contributes {
		_, why := w.g.find(x)
		w.brief(x.LogicalKey, why)
		w.edge(x.LogicalKey, ref, streamview.EdgeContributes)
	}
	for _, x := range n.requires {
		w.need(start{ref: pin(x)})
		w.edge(pin(x), ref, streamview.EdgeRequires)
	}
}

func (w *walk) brief(key, unread string) {
	b := w.g.briefs[key]
	n, seen := w.nodes[key]
	if !seen {
		n.Ref = key
		if b != nil {
			n.Status, n.Title, n.Effort, n.Gate = status(b), b.Title, b.Effort, b.Gate
			n.Parked = b.Stream.Status != "active"
			n.Evidence = w.g.evidence(b.Path)
		}
	}
	switch {
	case b == nil:
		unread = cmp.Or(unread, "brief "+key+" is not in a loaded source snapshot")
	case !fact.Status(status(b)).Valid():
		unread = fmt.Sprintf("the brief's status %q is not a lifecycle state", status(b))
	}
	if unread != "" {
		n.Status, n.Reason = streamview.ReportStatusUnknown, unread
	}
	w.nodes[key] = n
	if n.Status == string(fact.Done) || w.walked[key] {
		return
	}
	w.walked[key] = true
	if b == nil {
		return
	}
	for _, d := range w.g.depends(b) {
		w.brief(d, "")
		w.edge(d, key, streamview.EdgeDepends)
	}
	for _, s := range w.g.starts(b) {
		w.need(s)
		w.edge(s.ref, key, streamview.EdgeStart)
	}
}

func (w *walk) need(s start) {
	if _, seen := w.needs[s.ref]; seen || s.ref == w.selected {
		return
	}
	q := streamview.ReportRequirement{Ref: s.ref, Direct: slices.Contains(w.direct, s.ref)}
	if n, ok := w.g.nodes[s.ref]; ok {
		q.Parked = n.stream.Status != "active"
	}
	q.State, q.Reason = w.state(s)
	w.needs[s.ref] = q
	if q.State != satisfied {
		w.milestone(s.ref)
	}
}

// state judges a prerequisite by its own reading and by what the selected milestone holds against it.
func (w *walk) state(s start) (string, string) {
	if s.why != "" {
		return unchecked, "the reference did not resolve: " + s.why
	}
	if _, ok := w.g.nodes[s.ref]; !ok {
		return unchecked, "not a loaded record version"
	}
	var held streamview.MilestoneHold
	for _, h := range w.g.reading(w.selected).holds {
		if h.Kind == "prerequisite" && h.Ref == s.ref && held.State != unsatisfied {
			held = h
		}
	}
	own := w.g.reading(s.ref)
	switch {
	case (own.blocked || held.State == unsatisfied) && len(own.remaining) > 0:
		return unsatisfied, fmt.Sprintf("%d contributing briefs remain", len(own.remaining))
	case held.State == unsatisfied:
		return unsatisfied, held.Reason
	case own.blocked:
		return unsatisfied, "the evaluator holds this milestone: " + own.holds[0].Reason
	case held.State != "":
		return unchecked, held.Reason
	case len(own.holds) > 0:
		return unchecked, own.holds[0].Reason
	}
	return satisfied, ""
}

func (w *walk) finish(r *streamview.MilestoneReport) {
	open := map[string]bool{w.selected: true}
	for _, k := range slices.Sorted(maps.Keys(w.nodes)) {
		if n := w.nodes[k]; n.Status == string(fact.Done) {
			r.Completed = append(r.Completed, n)
		} else {
			open[k] = true
			r.Unfinished = append(r.Unfinished, n)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(w.needs)) {
		open[k] = w.needs[k].State != satisfied
		r.Requirements = append(r.Requirements, w.needs[k])
	}
	for e := range w.edges {
		if open[e.From] && open[e.To] {
			r.Edges = append(r.Edges, e)
		}
	}
	slices.SortFunc(r.Edges, func(a, b streamview.ReportEdge) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To), cmp.Compare(a.Kind, b.Kind))
	})
	r.CriticalPath = longest(r)
}

// weight estimates what is left of a brief. A reason makes the whole chain provisional.
func weight(n streamview.ReportNode) (int, string) {
	switch n.Status {
	case string(fact.Implemented):
		return 1, ""
	case string(fact.Verified):
		return 0, ""
	case string(fact.Withdrawn):
		return 0, n.Ref + " is withdrawn but still listed; re-scoping it is a human decision"
	case streamview.ReportStatusUnknown:
		return 0, n.Ref + " has no readable status"
	}
	kg, ok := map[string]int{"S": 1, "M": 2, "L": 3}[n.Effort]
	if n.Gate == "human" {
		kg++
	}
	if !ok {
		return kg, n.Ref + " has no S, M or L effort"
	}
	return kg, ""
}

// longest is the heaviest chain of open work that ends in the selected milestone.
func longest(r *streamview.MilestoneReport) streamview.ReportPath {
	kg := map[string]int{}
	var why []string
	if r.Coverage != streamview.CoverageKnown {
		why = append(why, "milestone coverage is unknown")
	}
	for _, n := range r.Unfinished {
		var reason string
		if kg[n.Ref], reason = weight(n); reason != "" {
			why = append(why, reason)
		}
	}
	for _, q := range r.Requirements {
		if q.State == unchecked {
			why = append(why, q.Ref+" could not be checked")
		}
	}
	into := map[string][]string{}
	for _, e := range r.Edges {
		into[e.To] = append(into[e.To], e.From)
	}
	type chain struct {
		kg    int
		nodes []string
	}
	best, above, cycle := map[string]chain{}, map[string]bool{}, false
	var visit func(string) chain
	visit = func(at string) chain {
		if c, ok := best[at]; ok || above[at] {
			cycle = cycle || !ok
			return c
		}
		above[at] = true
		var top chain
		for _, from := range into[at] {
			if c := visit(from); c.kg > top.kg || c.kg == top.kg && len(c.nodes) > len(top.nodes) {
				top = c
			}
		}
		above[at] = false
		best[at] = chain{top.kg + kg[at], append(slices.Clone(top.nodes), at)}
		return best[at]
	}
	c := visit(r.Selected)
	if cycle {
		c, why = chain{nodes: []string{}}, append(why, "the prerequisites contain a dependency cycle")
	}
	return streamview.ReportPath{Nodes: c.nodes, Weight: c.kg, Provisional: len(why) > 0, Reasons: why}
}
