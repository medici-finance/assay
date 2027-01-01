package board

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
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

// Transfer is an edge that lets Consumer start before Producer is verified. A satisfied one names
// the commit to start from; the desks keep Digest, which changes when any of the facts above Main do.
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
	Landing  string `json:"landing_commit,omitempty"`
	Result   string `json:"result,omitempty"`
	Digest   string `json:"digest,omitempty"`
	Parent   string `json:"first_parent,omitempty"` // of Landing: what the delivery is compared with
	PR       int    `json:"pr,omitempty"`           // that delivered it
	Source   string `json:"source,omitempty"`       // the record that says Result
	Version  int    `json:"producer_version,omitempty"`
	Main     string `json:"main_head,omitempty"` // what this was worked out against; not in Digest, or every commit would change that
	Next     string `json:"next,omitempty"`      // what Owner does now, or the consumer's worker with a receipt; advice, so not in Digest
}

// nextAct says for the reason of a handoff what to do about it. The empty reason is that of a receipt.
var nextAct = map[string]string{
	"":                             "pick up; the first consumer test runs against the landing commit",
	"awaiting-delivery":            "land the producer's delivery",
	"awaiting-contract-run":        "record the contract row at the landing commit or a later commit on main's first-parent chain",
	"contract-failed":              "repair the producer through the verifier blocker route",
	"contract-waits-for-a-builder": "deliver what the contract check waits for, then take away its waits:",
	"receipt-stale":                "re-derive after the version bump, revert or later delivery",
	gate.Unobserved:                "derive receipts with --consumer-receipts --forge",
}

// stateWord names an edge state in the words the desk tools compare with.
var stateWord = map[fact.Result]string{fact.Unknown: "could-not-check", fact.Fail: "unsatisfied", fact.Held: "unsatisfied", fact.Pass: "satisfied"}

func (b *Board) Transfers(d *Decision) (out []Transfer) {
	for _, r := range d.Reasons {
		if r.Code != Handoff {
			continue
		}
		h := Transfer{Producer: r.Ref, Consumer: string(d.ID), State: stateWord[r.State], Owner: r.Owner, Reason: r.Detail,
			Next: cmp.Or(nextAct[r.Detail], "fix the named reason, then derive the receipt again")}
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
	if !open(d.brief.State.Status) {
		return out
	}
	for _, dep := range d.brief.Depends {
		row := b.t.ByID[fact.ID(dep)]
		if row == nil || slices.ContainsFunc(d.Reasons, func(r Reason) bool { return r.Ref == dep && (r.Code == Handoff || r.Code == Depends) }) {
			continue
		}
		p := b.gate.Counted(row)
		x := handoffTo(p, d.ID)
		if x == nil || startable(p) {
			continue
		}
		from := b.gate.Handed(row)
		if from.Landing == nil { // the edge would not be satisfied
			continue
		}
		run := p.State.ByCheck[x.Contract]
		h := Transfer{Producer: dep, Consumer: string(d.ID), Needs: x.Needs, Contract: x.Contract, State: stateWord[fact.Pass],
			Landing: from.Landing.Hash, Result: "pass", Parent: from.Landing.Parents[0], PR: from.PR, Source: run.File(), Version: max(row.Revision, 1)}
		sum := sha256.Sum256(fmt.Appendf(nil, "%+v %q %d", h, p.State.Result[x.Contract].Hash, run.At.Unix()))
		h.Digest, h.Main = "cr1-"+hex.EncodeToString(sum[:12]), b.t.Landed().Head
		h.Next = nextAct[h.Reason]
		out = append(out, h)
	}
	return out
}

// Eligibility holds work under way too, for as long as something it depends on is not there: the queue
// goes on showing such a brief to whoever has it, but nobody may be sent to it.
func (b *Board) Eligibility(d *Decision) Eligibility {
	r := Eligibility{ID: d.ID, Verdict: "eligible", Handoffs: b.Transfers(d)}
	for _, x := range d.Reasons {
		if !slices.Contains([]Code{Depends, Gate, Feather, Handoff, Milestone}, x.Code) {
			continue
		}
		e := Edge{x.Ref, x.Type, x.Detail, stateWord[x.State], x.Owner}
		switch {
		case x.Code == Feather:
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
