package report

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// The job that repeats every night what passed before reads this: a check that waits has no pass
// there, not even in a finished brief.
func TestTheExportSaysThatACheckWaits(t *testing.T) {
	for _, waits := range []string{"", "a second file"} {
		b := &tree.Brief{ID: "a/01", Checks: []fact.Check{{ID: "1", Class: "ci", Run: "true", Waits: waits}}}
		b.Events = []fact.Event{{Kind: fact.KState, At: ago(3), State: &fact.StateChange{To: fact.Done}},
			{Kind: fact.KRun, At: ago(2), Run: &fact.Run{Verdict: fact.Pass, Checks: []fact.CheckResult{{ID: "1", Hash: b.Checks[0].Hash(), Result: fact.Pass}}}}}
		b.State = fact.Reduce(b.Checks, b.Events)
		x := briefOf(b, nil)
		if c := x.Checks[0]; x.Status != fact.Done || c.Waits != waits || (c.Result == fact.Pass) != (waits == "") {
			t.Errorf("waits %q: %s %+v", waits, x.Status, c)
		}
	}
}
