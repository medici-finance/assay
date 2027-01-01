package board

import (
	"fmt"
	"slices"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Owed is a brief whose work has landed while its board still says it is open: somebody owes the
// record that would let it advance.
type Owed struct {
	ID       fact.ID       `json:"id"`
	Status   fact.Status   `json:"status"`
	Delivery string        `json:"delivery"`
	Missing  []gate.Record `json:"missing,omitempty"`
	Owner    string        `json:"owner,omitempty"`
	Act      Act           `json:"act"`
	Wanted   bool          `json:"wanted"` // an unfinished brief waits on it
}

const (
	actNone          = "none"
	actFileIssue     = "file-decision-issue"
	actRule          = "rule"
	actRecordOutcome = "record-delivery"
)

// landed names the latest delivery of each brief: those on record, then the ones the caller found.
func landed(t *tree.Tree, found []fact.Event) map[fact.ID]string {
	out := map[fact.ID]string{}
	see := func(e *fact.Event) {
		d := e.Delivery
		switch {
		case d == nil || d.PR == 0 && d.Merge == "":
			out[e.Brief] = "a delivery on record"
		case d.PR == 0:
			out[e.Brief] = "commit " + short(d.Merge)
		case d.Repo != "" && d.Repo != t.Repo:
			out[e.Brief] = fmt.Sprintf("PR %s#%d", d.Repo, d.PR)
		default:
			out[e.Brief] = fmt.Sprintf("PR #%d", d.PR)
		}
	}
	each(t, func(b *tree.Brief) {
		for i := range b.Events { // an inferred one is no proof, but it is reason not to offer the work
			if e := &b.Events[i]; e.Kind == fact.KDelivery && e.Basis == fact.Inferred {
				see(e)
			}
		}
		if b.State.Delivery != nil {
			see(b.State.Delivery)
		}
	})
	for i := range found {
		if found[i].Kind == fact.KDelivery {
			see(&found[i])
		}
	}
	return out
}

// unproven is why each skipped brief may have landed without proof, and who looks: the one the gate
// names, and an operator where it names nobody or several.
func unproven(skips []gate.Skip) map[fact.ID]Reason {
	out := map[fact.ID]Reason{}
	for _, s := range skips {
		u := Reason{Code: Unproven, State: fact.Unknown, Detail: "a merge names it, not proven", Owner: "operator"}
		for i, r := range s.Verdict.Reasons {
			u.Detail += "; " + r.Detail
			if i == 0 && r.Owner != "" {
				u.Owner = r.Owner
			} else if r.Owner != u.Owner {
				u.Owner = "operator"
			}
		}
		out[s.Brief] = u
	}
	return out
}

func short(sha string) string { return sha[:min(len(sha), 9)] }

// owed leaves out a brief that the next run moves on: nobody has to do anything for it. A problem
// stops that run.
func owed(b *Board, found []fact.Event) []Owed {
	var out []Owed
	moves := map[fact.ID]bool{}
	for i := range found {
		if found[i].Kind == fact.KState {
			moves[found[i].Brief] = true
		}
	}
	g := gate.New(b.t)
	wanted := map[string]bool{}
	for _, d := range b.Decisions {
		if s := d.brief.State.Status; s != fact.Done && s != fact.Withdrawn {
			for _, dep := range d.brief.Depends {
				wanted[dep] = true
			}
		}
	}
	for _, d := range b.Decisions {
		r := d.has(Delivered)
		if r == nil || moves[d.ID] && !d.problem {
			continue
		}
		br := d.brief
		o := Owed{ID: d.ID, Status: br.State.Status, Delivery: r.Ref, Wanted: wanted[string(d.ID)]}
		o.Wanted = o.Wanted || slices.ContainsFunc(br.Unblocks, func(u string) bool {
			x := b.byID[fact.ID(u)]
			return x != nil && x != d && x.brief.State.Status != fact.Done && x.brief.State.Status != fact.Withdrawn
		})
		o.Missing = g.Missing(br)
		switch {
		case !o.Wanted:
			o.Act.Kind = actNone
		case len(o.Missing) == 0:
			o.Owner, o.Act = "desk", Act{Kind: actRecordOutcome}
		case br.DecisionIssue == 0:
			o.Owner, o.Act = "desk", Act{Kind: actFileIssue}
		case agentFirst(g.Ruled(br.ID)) != "":
			o.Owner, o.Act = "worker", Act{Kind: actGate, Ref: agentFirst(g.Ruled(br.ID))}
		default:
			o.Owner, o.Act = "driver", Act{Kind: actRule, Ref: fmt.Sprintf("#%d", br.DecisionIssue)}
			if why := g.AskedElsewhere(br); why != "" {
				o.Act.Ref = "the decision issue (" + why + ")"
			}
			if slices.Contains(o.Missing, gate.DesignRecord) { // a ruling that names only the brief approves no record
				names := br.Design
				if slices.Contains(o.Missing, gate.Ruling) {
					names = string(br.ID) + " and " + names
				}
				o.Act.Ref += ", naming " + names
				o.Act.Then = "the desk links that comment as the ruling of the record and of the brief"
			}
		}
		out = append(out, o)
	}
	return out
}

// agentFirst is what an agent has to do before a person can rule; "" when only the person is left.
func agentFirst(v gate.Verdict) string {
	for _, r := range v.Reasons {
		if r.Owner != "human" && r.Result != fact.Unknown {
			return r.Detail
		}
	}
	return ""
}
