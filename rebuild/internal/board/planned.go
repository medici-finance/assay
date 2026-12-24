package board

import (
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/workref"
)

// A brief may wait for a milestone. Briefs and milestones are one graph here: a milestone is held by its work, by the
// milestones it requires, and by an acceptance, which no reader observes yet. So a wait is never over, only explained.

type snapshot struct {
	version int
	present bool
}

// pinned is why the revision a reference names is not the one the tree carries, "" when it is.
func (n snapshot) pinned(key string, revision uint64) string {
	switch {
	case !n.present:
		return "brief " + key + " is not in the selected source snapshot"
	case revision == 0 || uint64(n.version) == revision:
		return ""
	case n.version == 0:
		return fmt.Sprintf("brief %s records no authored revision, so revision %d is unavailable", key, revision)
	}
	return fmt.Sprintf("revision %d of brief %s is unavailable in the selected source snapshot (it carries revision %d, which is never substituted)", revision, key, n.version)
}

// plannedWait is a brief that requires milestones.
type plannedWait struct {
	path string
	row  *Brief
	refs []string
}

type planNode struct {
	needs           []string // other nodes
	works           []planWork
	doubts          []string
	loaded, onCycle bool
	index, low      int
	stacked         bool
}

// planWork is a brief that contributes to a milestone, as that milestone pins it.
type planWork struct{ key, status, unknown string }

type planGraph struct {
	nodes map[string]*planNode // by "brief <key>" and "milestone <key>@<version>"
	stack []string
	count int
	loops [][]string // the cycles that a milestone is on
}

func (g *planGraph) visit(name string) *planNode {
	n := g.nodes[name]
	if n == nil {
		n = &planNode{}
		g.nodes[name] = n
	}
	if n.index > 0 {
		return n
	}
	g.count++
	n.index, n.low, n.stacked = g.count, g.count, true
	g.stack = append(g.stack, name)
	for _, to := range n.needs {
		if fresh := g.nodes[to] == nil || g.nodes[to].index == 0; fresh {
			n.low = min(n.low, g.visit(to).low)
		} else if g.nodes[to].stacked {
			n.low = min(n.low, g.nodes[to].index)
		}
	}
	if n.low != n.index {
		return n
	}
	at := slices.Index(g.stack, name)
	loop := slices.Clone(g.stack[at:])
	g.stack = g.stack[:at]
	for _, m := range loop {
		g.nodes[m].stacked = false
	}
	if (len(loop) > 1 || slices.Contains(n.needs, name)) && slices.ContainsFunc(loop, func(m string) bool { return strings.HasPrefix(m, "milestone ") }) {
		for _, m := range loop {
			g.nodes[m].onCycle = true
		}
		slices.Sort(loop)
		g.loops = append(g.loops, loop)
	}
	return n
}

// planHold is one reason why a milestone is not available: of kind work, coverage, cycle, prerequisite or acceptance.
type planHold struct {
	Ref    string `json:"ref"`
	Kind   string `json:"kind"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

// holds are the reasons a milestone is not available, first met first.
func (g *planGraph) holds(ref string, unknown []string) (all []planHold) {
	var seen []string
	hold := func(ref, kind, state, reason string) {
		if h := (planHold{ref, kind, state, reason}); !slices.Contains(all, h) {
			all = append(all, h)
		}
	}
	var walk func(string)
	walk = func(ref string) {
		if slices.Contains(seen, ref) {
			return
		}
		seen = append(seen, ref)
		n := g.nodes["milestone "+ref]
		if n == nil || !n.loaded {
			hold(ref, "coverage", couldNotCheck, "not a loaded record version")
			return
		}
		if n.onCycle {
			hold(ref, "cycle", unsatisfied, "dependency cycle")
		}
		for _, doubt := range n.doubts {
			hold(ref, "coverage", couldNotCheck, doubt)
		}
		for _, w := range n.works {
			switch {
			case w.unknown != "" || w.status != "withdrawn" && !in(w.status, briefStatuses...):
				hold(w.key, "coverage", couldNotCheck, "contributor "+w.key+" is unknown: "+w.unknown)
			case w.status != "done":
				hold(w.key, "work", unsatisfied, "contributor "+w.key+" is "+w.status)
			}
		}
		for _, before := range n.milestones() {
			walk(before)
			hold(before, "prerequisite", couldNotCheck, "prerequisite subject/profile does not match consuming milestone")
		}
	}
	walk(ref)
	for _, doubt := range unknown {
		hold(ref, "coverage", couldNotCheck, doubt)
	}
	hold(ref, "acceptance", couldNotCheck, "exact current subject acceptance observation unavailable or ambiguous")
	return all
}

// milestones are the ones a node needs.
func (n *planNode) milestones() (refs []string) {
	for _, need := range n.needs {
		if ref, ok := strings.CutPrefix(need, "milestone "); ok {
			refs = append(refs, ref)
		}
	}
	return refs
}

func blockedBy(holds []planHold) bool {
	return slices.ContainsFunc(holds, func(h planHold) bool { return h.State == unsatisfied })
}

// plannedBoard is the graph as the checks of the briefs built it.
type plannedBoard struct {
	*planGraph
	unknown []string // what could not be read of any plan or wait
	rows    map[string]plannedRow
}

// plannedRow is a brief on the graph with the milestones it requires; one that does not resolve has no revision.
type plannedRow struct {
	*Brief
	stream *Stream
	needs  []workref.Result
}

func planName(r workref.Result) string {
	if r.Revision == 0 {
		return r.Spelling
	}
	return milestoneRef(r.Identity.String(), r.Revision)
}

func fullKey(owner *workref.Context, stream, num string) string {
	return workref.Identity{Kind: workref.Brief, Cell: owner.Cell, Repo: owner.Repo, Stream: stream, Number: num}.String()
}

// waitForMilestones adds to each waiting brief a gate per milestone it requires.
func (c *briefChecker) waitForMilestones() {
	plans := slices.DeleteFunc(slices.Clone(c.universe), func(s *Stream) bool { return s.plan == nil })
	if len(c.waits) == 0 && !slices.ContainsFunc(plans, func(s *Stream) bool { return len(s.plan.records) > 0 }) {
		return
	}
	reg, _ := c.aliases()
	owner, known, unowned := reg.planOwner()
	g := &planGraph{nodes: map[string]*planNode{}}
	keyed, stuck, refs := map[*Brief]string{}, map[*Brief]string{}, map[*Brief][]workref.Result{}
	for _, w := range c.waits {
		for _, ref := range w.refs {
			r := workref.Result{Reference: workref.Reference{Spelling: ref}}
			if owner != nil {
				if got, err := workref.Resolve(ref, owner, known, workref.Milestone); err == nil {
					r = got
				}
			}
			refs[w.row] = append(refs[w.row], r)
		}
	}
	c.addBriefs(g, owner, unowned, keyed, stuck, refs)
	c.addMilestones(g, plans, keyed, stuck, owner)
	for _, name := range sortedPaths(g.nodes) {
		g.visit(name)
	}
	for _, loop := range g.loops {
		c.prob("milestone graph: dependency cycle %s — a brief cannot require a milestone its own work completes; refused", strings.Join(loop, " -> "))
	}
	var unknown []string
	for _, w := range c.waits {
		if stuck[w.row] != "" {
			unknown = append(unknown, stuck[w.row])
		}
	}
	for _, s := range plans {
		for _, u := range s.plan.unknown {
			unknown = append(unknown, s.Name+": "+u.why)
		}
	}
	c.planned = &plannedBoard{g, unknown, map[string]plannedRow{}}
	for _, s := range c.universe {
		for i := range s.Briefs {
			if b := &s.Briefs[i]; keyed[b] != "" {
				c.planned.rows[keyed[b]] = plannedRow{b, s, refs[b]}
			}
		}
	}
	for _, w := range c.waits {
		row, gates := w.row, slices.Clone(w.row.Gates)
		for i, ref := range w.refs {
			if why := stuck[row]; why != "" {
				gates = append(gates, GraphEdge{Ref: ref, Type: "behavioural-gate", Reason: "requires-milestones", state: couldNotCheck, why: why})
				c.note("%s: requires-milestones %s — held could-not-check: %s", w.path, ref, why)
				continue
			}
			r := refs[row][i]
			name, holds := planName(r), g.holds(planName(r), unknown)
			var reasons []string
			for _, h := range holds {
				addOnce(&reasons, h.Reason)
			}
			if len(reasons) > 20 {
				reasons = append(reasons[:20], fmt.Sprintf("… and %d more holds", len(reasons)-20))
			}
			e := GraphEdge{Ref: ref, Type: "behavioural-gate", state: couldNotCheck, why: strings.Join(reasons, "; ")}
			available := "unknown"
			if blockedBy(holds) {
				e.state, available = unsatisfied, "blocked"
			}
			a, b := "brief "+keyed[row], "milestone "+name
			if slices.ContainsFunc(g.loops, func(l []string) bool { return in(a, l...) && in(b, l...) }) {
				e.state, e.why = unsatisfied, "brief "+keyed[row]+" and milestone "+name+" are on one dependency cycle"
			}
			e.Reason = "requires-milestones: milestone " + available
			gates = append(gates, e)
			c.note("%s: requires-milestones %s — held %s (milestone %s): %s", w.path, ref, e.state, available, e.why)
		}
		row.Gates = gates
	}
}

// addBriefs puts every brief of the tree on the graph under its full key; one that shares its key has none.
func (c *briefChecker) addBriefs(g *planGraph, owner *workref.Context, unowned string, keyed, stuck map[*Brief]string, refs map[*Brief][]workref.Result) {
	if owner == nil {
		for _, w := range c.waits {
			stuck[w.row] = "the owning root could not be established: " + unowned
		}
		return
	}
	claims := map[string][]string{}
	each := func(visit func(s *Stream, b *Brief, key string)) {
		for _, s := range c.universe {
			for i := range s.Briefs {
				visit(s, &s.Briefs[i], fullKey(owner, s.Name, s.Briefs[i].Num))
			}
		}
	}
	each(func(s *Stream, b *Brief, key string) {
		at := claims[key]
		addOnce(&at, c.root+" "+s.Name+"/"+b.Num)
		claims[key] = at
	})
	each(func(s *Stream, b *Brief, key string) {
		if len(claims[key]) > 1 {
			stuck[b] = "logical key " + key + " is claimed by more than one scanned brief (" + strings.Join(claims[key], ", ") + "); no claimant is chosen"
			return
		}
		n := &planNode{}
		keyed[b], g.nodes["brief "+key] = key, n
		for _, dep := range b.Depends {
			if stream, num, ok := strings.Cut(dep, "/"); ok {
				n.needs = append(n.needs, "brief "+fullKey(owner, stream, num))
			}
		}
		for _, r := range refs[b] {
			if r.Revision != 0 {
				n.needs = append(n.needs, "milestone "+planName(r))
			}
		}
	})
}

func (c *briefChecker) addMilestones(g *planGraph, plans []*Stream, keyed, stuck map[*Brief]string, owner *workref.Context) {
	status, why := map[string]string{}, map[string]string{}
	for _, s := range c.universe {
		for i := range s.Briefs {
			b := &s.Briefs[i]
			if key := keyed[b]; key != "" {
				status[key] = b.Status // of a number used twice, the last
			}
			if owner != nil && stuck[b] != "" {
				why[fullKey(owner, s.Name, b.Num)] = stuck[b]
			}
		}
	}
	holders := map[string][]string{}
	for _, s := range plans {
		for _, m := range s.plan.records {
			at := holders[m.ref()]
			addOnce(&at, c.root+" "+s.Name+" "+m.path)
			holders[m.ref()] = at
		}
	}
	for _, s := range plans {
		for _, m := range s.plan.records {
			n := &planNode{loaded: true}
			g.nodes["milestone "+m.ref()] = n
			if at := holders[m.ref()]; len(at) > 1 {
				n.doubts = []string{"milestone " + m.ref() + " is declared by more than one loaded record (" + strings.Join(at, ", ") + "); no record is chosen"}
				continue
			}
			for _, u := range s.plan.unknown {
				if in(u.path, m.path, "", "README.md") {
					n.doubts = append(n.doubts, u.why)
				}
			}
			for _, w := range m.contributes {
				key, work := w.LogicalKey, planWork{key: w.LogicalKey}
				n.needs = append(n.needs, "brief "+key)
				if now, ok := status[key]; !ok && why[key] == "" {
					work.unknown = "brief " + key + " is not in a loaded root's source snapshot"
				} else if work.unknown = why[key]; work.unknown == "" {
					work.status, work.unknown = now, snapshot{max(c.versions[w.Stream+"/"+w.Number], 0), true}.pinned(key, w.Revision)
				}
				n.works = append(n.works, work)
			}
			for _, r := range m.requires {
				n.needs = append(n.needs, "milestone "+milestoneRef(r.Identity.String(), r.Revision))
			}
		}
	}
}
