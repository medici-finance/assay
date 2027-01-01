package gate

import (
	"cmp"
	"slices"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Unobserved is why a handoff stays shut when nobody asked the forge, which might have opened it. The
// desk tools compare with this word.
const Unobserved = "receipt-unavailable-offline"

// Handover is what another brief may build on before this one is verified, or why it may not.
type Handover struct {
	Result        fact.Result
	Owner, Detail string       // who has to act, and why; empty for a pass
	Landing       *tree.Commit // on the first-parent line of the default branch; it has a parent. nil unless this is a pass
	PR            int          // that brought it in; 0 when nobody says
}

// Handed tells whether another brief may build on what this one delivered before it is verified: the
// whole work landed here, it is still on the default branch, and the brief asks for what it asked then.
func (g *Gate) Handed(b *tree.Brief) Handover {
	s := g.subject(b)
	ms, why := s.deliveries()
	no := func(got fact.Result, owner, detail string) Handover {
		return Handover{Result: got, Owner: owner, Detail: detail}
	}
	got := fact.Fail
	for _, m := range slices.Backward(ms) {
		switch s.finishes(m) {
		case fact.Unknown:
			got = fact.Unknown
			continue
		case fact.Fail:
			continue
		}
		if _, _, away := s.together(m); away || m.commit == nil {
			return no(fact.Unknown, "operator", "it was delivered in another repository, and what became of it there was not read")
		}
		since, err := g.t.SinceLanding(b, m.commit)
		switch {
		case err != nil:
			return no(fact.Unknown, "operator", "whether the delivery still stands is not known: "+err.Error())
		case since.Undone != "":
			return no(fact.Fail, "producer", "receipt-stale")
		case since.Revision == 0:
			return no(fact.Unknown, "producer's author", "the brief was not there when the work landed, so nobody knows whether it asked for the same")
		case since.Revision != max(b.Revision, 1):
			return no(fact.Fail, "producer", "receipt-stale")
		}
		at := m.commit
		if i, ok := g.lane().at[at.Hash]; ok { // a record may name the head of the branch that was merged
			at = g.lane().brought[i][0]
		}
		if len(at.Parents) == 0 {
			return no(fact.Unknown, "operator", "the history does not reach back to before the landing")
		}
		return Handover{Result: fact.Pass, Landing: at, PR: cmp.Or(m.number, at.PR)}
	}
	if i := slices.IndexFunc(why, func(r Reason) bool { return NeedsForge(r.Code) }); i >= 0 && !g.t.Forge.Asked("prs") {
		return no(fact.Unknown, "operator", Unobserved)
	} else if i >= 0 && g.t.Forge.Unread("prs") != "" { // it was asked and did not answer, or not in full
		return no(fact.Unknown, "operator", why[i].Detail)
	}
	if got == fact.Unknown {
		return no(got, "producer's author", "whether a delivery holds the whole work is not known")
	}
	return no(got, "producer's worker", "awaiting-delivery")
}
