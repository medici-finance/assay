package board

import (
	"fmt"
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Work has landed whose design record nobody approved, or does not exist. The board names the record
// as missing, also where a ruling is linked, and does not send the desk to record a delivery that the
// gate refuses.
func TestOwedNamesADesignThatIsNotApproved(t *testing.T) {
	t.Skip("waits for a change of owed.go and Gate.Missing: a cited record counts there as an approved one")
	delivered := event(fact.Event{Kind: fact.KDelivery, At: ago(1), Delivery: &fact.Delivery{PR: 4}})
	const link = "https://github.com/o/here/issues/9#issuecomment-1"
	mk := func(id, design, ruling string) *tree.Brief {
		return brief(id, fact.Todo, 3, delivered, func(b *tree.Brief) {
			b.Gate, b.Authored, b.DecisionIssue, b.Design, b.Ruling = "human", now, 9, design, ruling
		})
	}
	w := world(stream("a", "P1",
		mk("a/01", "DR-open", link),
		mk("a/02", "DR-gone", link),
		mk("a/03", "DR-open", ""),
		brief("a/09", fact.Todo, 1, depends("a/01", "a/02", "a/03"))))
	w.Reg.Decisions = []tree.Record{{ID: "DR-open", Path: "docs/decisions/DR-open.md", Status: "proposed"}}
	owed := Build(w, Options{}).Owed
	want := []string{"a/01 driver [design record]", "a/02 worker [design record]", "a/03 driver [design record ruling]"}
	var got []string
	for _, o := range owed {
		got = append(got, fmt.Sprintf("%s %s %v", o.ID, o.Owner, o.Missing))
		if v := gate.New(w).Ruled(o.ID); v.Result == fact.Pass || o.Act.Kind == actRecordOutcome {
			t.Errorf("%s: the gate says %s, and the board: %s", o.ID, v.Result, o.Act.Kind)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
