package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Work has landed whose design record nobody approved, or does not exist. The board names the record
// as missing, also where a ruling is linked, and does not send the desk to record a delivery that the
// gate refuses.
func TestOwedNamesADesignThatIsNotApproved(t *testing.T) {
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
	const links = "; then the desk links that comment as the ruling of the record and of the brief"
	want := []string{
		"a/01 driver [design record] rule on #9, naming DR-open" + links,
		"a/02 worker [design record] the gate still asks: the design record DR-gone does not exist",
		"a/03 driver [design record ruling] rule on #9, naming a/03 and DR-open" + links,
	}
	var got []string
	for _, o := range owed {
		got = append(got, fmt.Sprintf("%s %s %v %s", o.ID, o.Owner, o.Missing, o.Act))
		if v := gate.New(w).Ruled(o.ID); v.Result == fact.Pass || o.Act.Kind == actRecordOutcome {
			t.Errorf("%s: the gate says %s, and the board: %s", o.ID, v.Result, o.Act.Kind)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
