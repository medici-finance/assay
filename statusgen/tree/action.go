package tree

import (
	"cmp"

	"github.com/medici-finance/assay/statusgen/fact"
)

// OpenAction is something that a person still has to do and that a run which counts has named.
type OpenAction struct {
	Ref    string   // what it is, in the words of the run
	Checks []string // those that the runs naming it answer, in the order of the brief
}

// ID stays the same as long as the item does, whichever run names it.
func (a OpenAction) ID() string { return fact.Sum([]byte(a.Ref)) }

// Line is how a sign-off card names the item. A yes counts only on a card that has it, so the card and
// the gate must both take it from here.
func (a OpenAction) Line() string {
	return "- **Still open, for a person:** " + Plain(cmp.Or(a.Ref, "the run does not say what"))
}
