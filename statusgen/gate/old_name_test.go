package gate

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/tree"
)

// A name that stood in the entry before says nothing about what is changed now. The person is asked
// again, on the pull request that settles, narrows or lengthens it.
func TestANameFromBeforeDecidesNothing(t *testing.T) {
	named := with(open, "authorized-by", "human:ada", "parked-until", "2027-01-10", "parked-by", "human:ada", "parked-reason", "later")
	for name, now := range map[string]tree.Record{
		"resolved":      with(named, "resolved", true),
		"narrowed":      with(named, "affects", []string{"x/01"}),
		"ack dropped":   with(named, "ack", ""),
		"parked longer": with(named, "parked-until", "2027-01-20"),
	} {
		w := entered([]tree.Record{named}, []tree.Record{now})
		stopped(t, w, "needs-human")
		w.on(12, ada, w.yes("F-a"))
		if clean(t, w); t.Failed() {
			t.Fatal(name)
		}
	}
}
