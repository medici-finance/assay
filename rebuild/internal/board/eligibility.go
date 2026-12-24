package board

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const (
	satisfied     = "satisfied"
	unsatisfied   = "unsatisfied"
	couldNotCheck = "could-not-check"
)

// Hold is an edge of a brief's graph that is not satisfied.
type Hold struct {
	Ref    string `json:"ref"`
	Type   string `json:"type"`
	Reason string `json:"reason,omitempty"`
	State  string `json:"state"`
	why    string
}

// Eligibility is what the graph says about starting one brief.
type Eligibility struct {
	Holds, Notices []Hold
	waits          []string // the producers whose handoff receipt could not be read
}

func (e *Eligibility) held() bool { return e != nil && len(e.Holds) > 0 }

// humanPassed is whether a human-gated brief at implemented has a standing live pass.
func (b *Brief) humanPassed() bool {
	return b.Gate == "human" && b.Status == "implemented" && passStanding(b.Evidence)
}

// eligibility evaluates every brief's depends:, gates: and feathers: from the tree alone.
func (v *View) eligibility() map[string]*Eligibility {
	return once(v, "eligibility", func() map[string]*Eligibility {
		out := map[string]*Eligibility{}
		for _, s := range v.universe {
			for i := range s.Briefs {
				b, e := &s.Briefs[i], &Eligibility{}
				for _, dep := range b.Depends {
					if t := v.ownBrief(dep); t != nil && (settled(t.Status) || t.humanPassed()) {
						continue
					}
					if t := v.ownBrief(dep); t != nil { // a handoff's receipt is read from the forge
						if i := slices.IndexFunc(t.Handoffs, func(h Handoff) bool { return h.Consumer == s.Name+"/"+b.Num }); i >= 0 {
							if v.Receipts {
								gap("a consumer receipt read from the forge")
							}
							e.waits = append(e.waits, dep)
							e.Holds = append(e.Holds, Hold{Ref: dep, Type: "build-dep", State: couldNotCheck, Reason: "receipt-unavailable-offline"})
							continue
						}
					}
					e.Holds = append(e.Holds, Hold{Ref: dep, Type: "build-dep", State: unsatisfied,
						Reason: "depends: target is not done/verified (nor gate:human at implemented with a recorded pass)"})
				}
				open := func(edges []GraphEdge) (holds []Hold) {
					for _, g := range edges {
						state, why := g.state, g.why
						if state == "" {
							state, why = v.edgeState(g.Ref)
						}
						if state != satisfied {
							holds = append(holds, Hold{g.Ref, g.Type, g.Reason, state, why})
						}
					}
					return holds
				}
				e.Holds = append(e.Holds, open(b.Gates)...)
				e.Notices = open(b.Feathers)
				out[s.Name+"/"+b.Num] = e
			}
		}
		return out
	})
}

func (v *View) edgeState(ref string) (state, why string) {
	switch {
	case refInRepoBrief.MatchString(ref):
		return refState(ref, v.ownBrief(ref))
	case refInRepoIssue.MatchString(ref):
		return couldNotCheck, "forge-backed gate " + ref + " — the evaluator reads the tree only, never the forge"
	case refCrossRepoIssue.MatchString(ref):
		return couldNotCheck, "forge-backed cross-repo gate " + ref + " — the evaluator reads the tree only, never the forge"
	case refCrossRepoBrief.MatchString(ref):
		alias, target, _ := strings.Cut(ref, ":")
		return v.siblingState(alias, target)
	case refCrossCellBrief.MatchString(ref):
		return couldNotCheck, "cross-cell reference " + ref + " — no cross-cell resolution exists in this evaluator"
	}
	return couldNotCheck, "ref " + ref + " does not match a recognized §3.3 reference form"
}

func refState(ref string, b *Brief) (state, why string) {
	switch {
	case b == nil:
		return couldNotCheck, "brief " + ref + " not found in this tree"
	case settled(b.Status):
		return satisfied, ""
	case b.humanPassed():
		return unsatisfied, "brief " + ref + " is gate:human at implemented with a recorded pass — that satisfies depends: edges only, never gates:/feathers:"
	}
	return unsatisfied, ""
}

func (v *View) siblingState(alias, target string) (state, why string) {
	reg, err := v.aliases()
	if err != nil || reg == nil {
		return couldNotCheck, "no docs/streams/graph-repos.yaml registry — alias " + alias + " cannot be resolved"
	}
	entry, ok := reg.Repos[alias]
	switch {
	case !ok:
		return couldNotCheck, "alias " + alias + " is not in docs/streams/graph-repos.yaml"
	case entry.Unpublished || entry.Repo == "":
		return couldNotCheck, "alias " + alias + " is unpublished — its target repo is not resolvable from this tree"
	}
	abs, err := filepath.Abs(v.root)
	if err != nil {
		abs = v.root
	}
	where := filepath.Join(filepath.Dir(abs), path.Base(entry.Repo))
	if fi, err := os.Stat(where); err != nil || !fi.IsDir() {
		return couldNotCheck, "sibling checkout for " + entry.Repo + " not found at " + where
	}
	type loaded struct {
		view *View
		err  error
	}
	sib := once(v, "sibling "+where, func() loaded {
		w := NewView(where, v.cfg, v.Options)
		return loaded{w, w.load()}
	})
	if sib.err != nil {
		return couldNotCheck, "sibling checkout for " + entry.Repo + " at " + where + " could not be read: " + sib.err.Error()
	}
	stream, num, _ := strings.Cut(target, "/")
	var row *Brief
	if s := byName(sib.view.streams, stream); s != nil {
		row = s.row(num)
	}
	if state, why = refState(target, row); state == couldNotCheck {
		why = "in the sibling checkout for " + entry.Repo + ": " + why
	}
	return state, why
}

func unresolvedEdges(v *View) (r report) {
	for id, e := range v.eligibility() {
		for _, h := range e.Holds {
			if h.State == couldNotCheck {
				r.note("[%s] %s: held by %s — could-not-check (%s)", "eligibility-could-not-check", id, h.Ref, h.why)
			}
		}
	}
	return r.sorted()
}
