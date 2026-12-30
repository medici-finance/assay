package convert

import (
	"slices"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Altered is an open brief whose checks nobody but their author has read since the work came.
type Altered struct {
	Brief          fact.ID
	Brought, Since int    // checks that came with the work, and those that changed after it
	Why            string // what kept them from being compared
	Lost           bool   // no delivery is on record, and no comment makes up for that
	Approved       bool
	Line           string // the comment with which a person approves the checks as the conversion leaves them

	checks   []string // the ids of those checks
	compared map[string]Compared
}

func (a Altered) settled() bool {
	return !slices.ContainsFunc(a.checks, func(id string) bool { return a.compared[id].Check == "" })
}

// altered finds these briefs. It has to look before anything here changes a check.
func altered(t *tree.Tree, g *gate.Gate, rep *Report) {
	for _, s := range slices.Concat(t.Streams, t.Archived) {
		for _, b := range s.Briefs {
			if s.Native || b.State.Status != fact.Implemented && b.State.Status != fact.Verified {
				continue
			}
			found, why := g.Unsettled(b)
			if a := judge(b, found, why); a != nil {
				rep.Altered = append(rep.Altered, *a)
			}
		}
	}
}

// judge: merging the conversion approves such checks only where the brief has no risk and asks for
// no person.
func judge(b *tree.Brief, found []gate.Unsettled, why []gate.Reason) *Altered {
	if len(found)+len(why) == 0 {
		return nil
	}
	a := Altered{Brief: b.ID}
	for _, u := range found {
		a.checks = append(a.checks, u.Check)
		if u.Brought {
			a.Brought++
		}
		if u.Since {
			a.Since++
		}
	}
	if len(why) > 0 {
		a.Why, a.Lost = why[0].Detail, slices.ContainsFunc(why, func(r gate.Reason) bool { return r.Code == "delivery-unknown" })
		return &a // nobody approves what nobody could compare
	}
	a.Approved = b.Gate != "human" && !b.Risk.Any()
	return &a
}

// approval says that whoever merges the conversion approves the checks as it leaves them.
func approval(b *tree.Brief) fact.Event {
	return fact.Event{V: 1, Kind: fact.KApproval, Brief: b.ID, Basis: fact.Imported, Note: fact.ChecksDigest(b.Checks),
		Approval: &fact.Approval{Scope: "check-change", Verdict: fact.Pass}}
}

// approves is asked when the checks are as the conversion leaves them. What it does not approve gets
// the line for a person.
func (r *Report) approves(b *tree.Brief) bool {
	i := slices.IndexFunc(r.Altered, func(a Altered) bool { return a.Brief == b.ID })
	if i >= 0 && !r.Altered[i].Approved {
		r.Altered[i].Line = gate.ApproveChecks(b)
	}
	return i >= 0 && r.Altered[i].Approved
}
