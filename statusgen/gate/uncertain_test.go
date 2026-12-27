package gate

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Proof that is missing, for something else or not readable holds a brief, each for its own reason and
// in words. Only a pass of the check as it reads now, on code that has the delivery, lets it go on, and
// it stays good when other files change.
func TestUncertainProofHolds(t *testing.T) {
	ran := func(r fact.Result, commit string) func(*world, *tree.Brief) {
		return func(w *world, b *tree.Brief) { w.add(b, w.result(b, r, commit), verifier) }
	}
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief)
		want string
		is   fact.Result
	}{
		"nothing ran":             {func(w *world, b *tree.Brief) {}, "check-not-run", fact.Unknown},
		"on code from before":     {ran(fact.Pass, hash(1)), "wrong-code", fact.Fail},
		"on a commit nobody has":  {ran(fact.Pass, "0123456789ab0123456789ab0123456789ab0123"), "run-unplaced", fact.Unknown},
		"on a commit cut short":   {ran(fact.Pass, "abc"), "run-unplaced", fact.Unknown},
		"without history":         {func(w *world, b *tree.Brief) { w.pass(b); w.Git = nil }, "event-unlanded", fact.Unknown},
		"it could not run":        {func(w *world, b *tree.Brief) { ran(fact.Unknown, w.Git.Head)(w, b) }, "check-unknown", fact.Unknown},
		"it is held":              {func(w *world, b *tree.Brief) { ran(fact.Held, w.Git.Head)(w, b) }, "check-held", fact.Held},
		"it failed":               {func(w *world, b *tree.Brief) { ran(fact.Fail, w.Git.Head)(w, b) }, "check-fail", fact.Fail},
		"the check changed since": {func(w *world, b *tree.Brief) { w.pass(b); b.Checks[0].Run = "false" }, "check-stale", fact.Unknown},
		"for no version of the check": {func(w *world, b *tree.Brief) {
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Checks[0].Hash = ""
			w.add(b, e, verifier)
		}, "check-stale", fact.Unknown},
		"a pass":                         {func(w *world, b *tree.Brief) { w.pass(b) }, "", fact.Pass},
		"a pass, and other files change": {func(w *world, b *tree.Brief) { w.pass(b); w.push(ada, "src/other.txt", "policy/writers.yaml") }, "", fact.Pass},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		c.do(w, b)
		v := Decide(w.Tree, b.ID, fact.Verified)
		if v.Result != c.is || c.want != "" && !has(v.Reasons, c.want) {
			t.Errorf("%s: got %s (%s), want %s (%s)", name, v.Result, codes(v.Reasons), c.is, c.want)
		}
		for _, r := range v.Reasons {
			if r.Detail == "" || r.Result == fact.Pass {
				t.Errorf("%s: a brief is held without saying why: %+v", name, r)
			}
		}
	}
}
