package convert

import (
	"fmt"
	"slices"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// What the merge of the conversion says about checks that came with the work, or changed after it.
const (
	AlteredOpen      = "open"      // nothing: somebody else has to read them
	AlteredUnguarded = "unguarded" // it approves those of briefs that ask for no person
	AlteredApproved  = "approved"  // it approves them all
)

// Altered is an open brief whose checks nobody but their author has read since the work came.
type Altered struct {
	Brief          fact.ID
	Brought, Since int    // checks that came with the work, and those that changed after it
	Why            string // what kept them from being compared
	Approved       bool
}

// altered finds these briefs. It has to look before anything here changes a check.
func altered(t *tree.Tree, how string, rep *Report) error {
	if how == "" {
		how = AlteredOpen
	}
	if !slices.Contains([]string{AlteredOpen, AlteredUnguarded, AlteredApproved}, how) {
		return fmt.Errorf("altered checks can be open, unguarded or approved, not %q", how)
	}
	g := gate.New(t)
	for _, s := range slices.Concat(t.Streams, t.Archived) {
		for _, b := range s.Briefs {
			if s.Native || b.State.Status != fact.Implemented && b.State.Status != fact.Verified {
				continue
			}
			found, why := g.Unsettled(b)
			if a := judge(b, found, why, how); a != nil {
				rep.Altered = append(rep.Altered, *a)
			}
		}
	}
	return nil
}

func judge(b *tree.Brief, found []gate.Unsettled, why []gate.Reason, how string) *Altered {
	if len(found)+len(why) == 0 {
		return nil
	}
	a := Altered{Brief: b.ID}
	for _, u := range found {
		if u.Brought {
			a.Brought++
		}
		if u.Since {
			a.Since++
		}
	}
	if len(why) > 0 {
		a.Why = why[0].Detail
		return &a // what nobody could compare, no setting approves
	}
	a.Approved = how == AlteredApproved || how == AlteredUnguarded && b.Gate != "human" && !b.Risk.Any()
	return &a
}

// approval says that whoever merges the conversion approves the checks as it leaves them.
func approval(b *tree.Brief) fact.Event {
	return fact.Event{V: 1, Kind: fact.KApproval, Brief: b.ID, Basis: fact.Imported, Note: fact.ChecksDigest(b.Checks),
		Approval: &fact.Approval{Scope: "check-change", Verdict: fact.Pass}}
}

func (r *Report) approves(b *tree.Brief) bool {
	return slices.ContainsFunc(r.Altered, func(a Altered) bool { return a.Brief == b.ID && a.Approved })
}
