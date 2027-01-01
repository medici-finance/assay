package milestone

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/readercaps"
	"github.com/medici-finance/assay/statusgen/streamview"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/statusgen/workref"
)

const (
	satisfied   = streamview.RequirementSatisfied
	unsatisfied = streamview.RequirementUnsatisfied
	unchecked   = streamview.RequirementCouldNotCheck
)

// graph joins the briefs of the board with every milestone record that was read.
type graph struct {
	t        *tree.Tree
	sc       scope
	plans    map[string]*plan       // by stream
	briefs   map[string]*tree.Brief // by <cell>:<repo>:<stream>:b-<NN>
	nodes    map[string]node        // by milestone reference
	accepted map[string]Acceptance  // by milestone reference
	read     map[string]reading     // by milestone reference, filled as asked
	unread   []string               // gaps that touch every milestone
}

type node struct {
	record
	stream *tree.Stream
	doubts []string // what its own plan could not say about it
}

func newGraph(t *tree.Tree, sc scope, caps readercaps.Advertisement, accepted map[string]Acceptance) *graph {
	g := &graph{t: t, sc: sc, plans: map[string]*plan{}, briefs: map[string]*tree.Brief{}, nodes: map[string]node{}, accepted: accepted, read: map[string]reading{}}
	for b := range t.Rows() {
		g.briefs[g.key(b.ID)] = b
	}
	for _, s := range t.Streams {
		if p := readPlan(t, s, sc, caps); p != nil {
			g.plans[s.Name] = p
			for _, r := range p.records {
				g.nodes[r.ref()] = node{record: r, stream: s}
			}
		}
	}
	for _, s := range t.Streams {
		p := g.plans[s.Name]
		if p == nil {
			continue
		}
		for _, r := range p.records {
			for _, q := range r.requires {
				if _, ok := g.nodes[pin(q)]; !ok {
					p.doubt(r.path, "prerequisite %s is not a loaded record version; coverage unknown", pin(q))
				}
			}
		}
		for _, r := range p.records {
			n := g.nodes[r.ref()]
			for _, u := range p.unknown {
				if u.path == r.path || u.path == "" || u.path == "README.md" {
					n.doubts = append(n.doubts, u.why)
				}
			}
			g.nodes[r.ref()] = n
		}
		for _, u := range p.unknown {
			g.unread = append(g.unread, s.Name+": "+u.why)
		}
	}
	return g
}

func (g *graph) key(id fact.ID) string {
	return workref.Identity{Kind: workref.Brief, Cell: g.sc.owner.Cell, Repo: g.sc.owner.Repo, Stream: id.Stream(), Number: id.Num()}.String()
}

// status is what the board says, word for word on a stream that keeps it in markdown.
func status(b *tree.Brief) string {
	if b.Legacy != nil {
		return b.Legacy.Status
	}
	return string(b.State.Status)
}

// find is the brief a contribution means, or why there is none.
func (g *graph) find(x workref.Result) (*tree.Brief, string) {
	b := g.briefs[x.LogicalKey]
	if b == nil {
		return nil, "brief " + x.LogicalKey + " is not in a loaded root's source snapshot"
	}
	if x.Revision == 0 {
		return b, ""
	}
	if b.Meta["version"] == nil {
		return nil, fmt.Sprintf("brief %s records no authored revision, so revision %d is unavailable", x.LogicalKey, x.Revision)
	}
	if uint64(max(b.Revision, 0)) != x.Revision {
		return nil, fmt.Sprintf("revision %d of brief %s is unavailable in the selected source snapshot (it carries revision %d, which is never substituted)", x.Revision, x.LogicalKey, b.Revision)
	}
	return b, ""
}

// start is a milestone a brief waits for before it begins.
type start struct{ ref, why string } // why: the reference did not resolve

func (g *graph) starts(b *tree.Brief) (out []start) {
	for _, m := range b.Milestones {
		if x, err := workref.Resolve(m, g.sc.owner, g.sc.reg, workref.TypedMilestone); err != nil {
			out = append(out, start{m, err.Error()})
		} else {
			out = append(out, start{ref: pin(x)})
		}
	}
	return out
}

func (g *graph) depends(b *tree.Brief) (out []string) {
	for _, d := range b.Depends {
		if id, ok := g.t.Local(d); ok {
			out = append(out, g.key(id))
		}
	}
	return out
}

// circular reports whether a milestone's work or prerequisites lead back to it.
func (g *graph) circular(ref string) bool {
	seen := map[string]bool{}
	var back func(at string) bool
	next := func(at string) (out []string) {
		if n, ok := g.nodes[at]; ok {
			for _, x := range n.contributes {
				out = append(out, x.LogicalKey)
			}
			for _, x := range n.requires {
				out = append(out, pin(x))
			}
		} else if b := g.briefs[at]; b != nil {
			out = g.depends(b)
			for _, s := range g.starts(b) {
				out = append(out, s.ref)
			}
		}
		return out
	}
	back = func(at string) bool {
		return slices.ContainsFunc(next(at), func(to string) bool {
			if to == ref {
				return true
			}
			if seen[to] {
				return false
			}
			seen[to] = true
			return back(to)
		})
	}
	return back(ref)
}

// Acceptance is what was decided about the current subject of one milestone.
type Acceptance struct {
	State    string // accepted, outstanding, revoked or superseded
	Blockers []string
}

func accepted(by map[string]Acceptance, ref string) (state, why string) {
	a, ok := by[ref]
	switch {
	case !ok:
		return unchecked, "exact current subject acceptance observation unavailable or ambiguous"
	case a.State == streamview.AcceptanceAccepted && len(a.Blockers) == 0:
		return satisfied, ""
	}
	return unsatisfied, "acceptance " + a.State + ": " + strings.Join(a.Blockers, "; ")
}

// reading is what stands between a milestone and its acceptance.
type reading struct {
	holds     []streamview.MilestoneHold
	remaining []string // briefs still to be done, its prerequisites' included
	complete  bool
	unsure    bool // something could not be checked
	blocked   bool
}

func (g *graph) reading(ref string) reading {
	if r, ok := g.read[ref]; ok {
		return r
	}
	var r reading
	hold := func(at, kind, state, why string) {
		h := streamview.MilestoneHold{Ref: at, Kind: kind, State: state, Reason: why}
		if !slices.Contains(r.holds, h) {
			r.holds = append(r.holds, h)
		}
		r.unsure, r.blocked = r.unsure || state == unchecked, r.blocked || state == unsatisfied
	}
	seen, left := map[string]bool{}, map[string]bool{}
	var walk func(at string)
	walk = func(at string) {
		if seen[at] {
			return
		}
		seen[at] = true
		n, ok := g.nodes[at]
		if !ok {
			hold(at, "coverage", unchecked, "not a loaded record version")
			return
		}
		if g.circular(at) {
			hold(at, "cycle", unsatisfied, "dependency cycle")
		}
		for _, why := range n.doubts {
			hold(at, "coverage", unchecked, why)
		}
		for _, x := range n.contributes {
			b, why := g.find(x)
			if b != nil && !fact.Status(status(b)).Valid() {
				b = nil
			}
			if b == nil {
				hold(x.LogicalKey, "coverage", unchecked, "contributor "+x.LogicalKey+" is unknown: "+why)
			} else if s := status(b); s != string(fact.Done) {
				left[x.LogicalKey] = true
				hold(x.LogicalKey, "work", unsatisfied, "contributor "+x.LogicalKey+" is "+s)
			}
		}
		for _, q := range n.requires {
			q := pin(q)
			walk(q)
			state, why := accepted(g.accepted, q)
			_, a := g.accepted[ref]
			if _, b := g.accepted[q]; !a || !b {
				state, why = unchecked, "prerequisite subject/profile does not match consuming milestone"
			}
			if state != satisfied {
				hold(q, "prerequisite", state, why)
			}
		}
	}
	walk(ref)
	for _, why := range g.unread {
		hold(ref, "coverage", unchecked, why)
	}
	r.complete = len(r.holds) == 0
	if state, why := accepted(g.accepted, ref); state != satisfied {
		hold(ref, "acceptance", state, why)
	}
	r.remaining = slices.Sorted(maps.Keys(left))
	g.read[ref] = r
	return r
}

// doubts is everything that could not be checked about any milestone the board mentions.
func (g *graph) doubts() []string {
	refs := map[string]bool{}
	for ref := range g.nodes {
		refs[ref] = true
	}
	for _, b := range g.briefs {
		for _, s := range g.starts(b) {
			refs[s.ref] = true
		}
	}
	if len(refs) == 0 {
		return nil
	}
	out := map[string]bool{}
	for ref := range refs {
		for _, h := range g.reading(ref).holds {
			if h.State == unchecked {
				out[h.Ref+": "+h.Reason] = true
			}
		}
	}
	for _, u := range g.unread {
		out[u] = true
	}
	return slices.Sorted(maps.Keys(out))
}

// item is one milestone as the report shows it.
func (g *graph) item(r record) *streamview.MilestoneItem {
	it := &streamview.MilestoneItem{Ref: r.ref(), Title: r.title, Owner: r.owner, Scope: []string{}, Availability: streamview.MilestoneUnknown}
	for _, x := range r.contributes {
		it.Scope = append(it.Scope, x.LogicalKey)
	}
	for _, x := range r.requires {
		it.Prerequisites = append(it.Prerequisites, pin(x))
	}
	for _, p := range r.evidence {
		if e := g.evidence(p); e != nil {
			it.Evidence = append(it.Evidence, *e)
		}
	}
	now := g.reading(it.Ref)
	it.Holds = now.holds
	if now.unsure {
		const why = "readiness coverage for this milestone is incomplete"
		it.Work = streamview.MilestoneWork{State: streamview.WorkUnknown, Reason: why}
		it.Acceptance = streamview.MilestoneAcceptance{State: streamview.AcceptanceCouldNotCheck, Reason: why}
		return it
	}
	it.Work = streamview.MilestoneWork{State: streamview.WorkKnown, Remaining: len(now.remaining), Pending: now.remaining}
	switch {
	case len(now.holds) == 0:
		it.Acceptance.State, it.Availability = streamview.AcceptanceAccepted, streamview.MilestoneSupported
		return it
	case now.complete:
		it.Acceptance.State = streamview.AcceptanceOutstanding
	default:
		it.Acceptance.State = streamview.AcceptanceNotDue
	}
	it.Availability = streamview.MilestoneBlocked
	return it
}

func (g *graph) evidence(p string) *streamview.EvidenceRef {
	e := streamview.EvidenceRef{Kind: streamview.EvidencePath, Repo: g.repo(), Path: p}
	if e.Validate() != nil {
		return nil
	}
	return &e
}

func (g *graph) repo() string { return g.t.Reg.Aliases[g.sc.owner.Repo].Repo }

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// bound reports whether a brief keeps its identity when it is renumbered, so that its past can
// be told from another brief's.
func (g *graph) bound(key string) bool {
	b := g.briefs[key]
	return b != nil && uuidRe.MatchString(b.UUID)
}
