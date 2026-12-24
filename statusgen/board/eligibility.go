package board

import (
	"slices"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Eligibility is what a brief's own edges say of it, in the words the desk tools read.
type Eligibility struct {
	ID       fact.ID    `json:"id"`
	Verdict  string     `json:"verdict"`
	Holds    []Edge     `json:"holds,omitempty"`
	Notices  []Edge     `json:"notices,omitempty"`
	Handoffs []Transfer `json:"handoffs,omitempty"`
}

type Edge struct {
	Ref    string `json:"ref"`
	Type   string `json:"type,omitempty"`
	Reason string `json:"reason,omitempty"`
	State  string `json:"state"`
	Owner  string `json:"owner,omitempty"`
}

// Transfer is one edge between two briefs that is not proven yet.
type Transfer struct {
	Repo     string `json:"repo,omitempty"`
	Producer string `json:"producer"`
	Consumer string `json:"consumer"`
	Needs    string `json:"needs"`
	Contract string `json:"contract"`
	State    string `json:"state"`
	Hold     string `json:"hold,omitempty"`
	Owner    string `json:"owner,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// stateWord names an edge state in the words the desk tools compare with.
var stateWord = map[fact.Result]string{fact.Unknown: "could-not-check", fact.Fail: "unsatisfied", fact.Held: "unsatisfied", fact.Pass: "satisfied"}

func (b *Board) Transfers(d *Decision) (out []Transfer) {
	for _, r := range d.Reasons {
		if r.Code != Handoff {
			continue
		}
		h := Transfer{Producer: r.Ref, Consumer: string(d.ID), State: stateWord[r.State], Owner: r.Owner, Reason: r.Detail}
		if r.State != fact.Unknown {
			h.Hold = r.Detail
		}
		if id, ok := b.t.Local(r.Ref); ok && b.t.ByID[id] != nil {
			for _, x := range b.t.ByID[id].Handoffs {
				if to, _ := b.t.Local(x.Consumer); to == d.ID {
					h.Needs, h.Contract = x.Needs, x.Contract
				}
			}
		}
		out = append(out, h)
	}
	return out
}

func (b *Board) Eligibility(d *Decision) Eligibility {
	r := Eligibility{ID: d.ID, Verdict: "eligible", Handoffs: b.Transfers(d)}
	for _, x := range d.Reasons {
		if !slices.Contains([]Code{Depends, Gate, Feather, Handoff, Milestone}, x.Code) {
			continue
		}
		e := Edge{x.Ref, x.Type, x.Detail, stateWord[x.State], x.Owner}
		switch {
		case x.Advisory:
			r.Notices = append(r.Notices, e)
			continue
		case x.State != fact.Unknown:
			r.Verdict = "held"
		case r.Verdict == "eligible":
			r.Verdict = "could-not-check"
		}
		r.Holds = append(r.Holds, e)
	}
	return r
}
