package gate

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Every check passes each time. Only the node that the brief is at, and what its checks are of, differ.
// regression: #10030
func TestCoverageJoinRequiresIntegrationRow(t *testing.T) {
	join, site := Node{ID: "verify", Join: "verify"}, Node{ID: "review", Join: "verify"}
	for name, c := range map[string]struct {
		bound map[fact.ID]Node
		tag   string
		code  string
	}{
		"at the join, only checks of the parts":    {map[fact.ID]Node{"x/1": join}, "", "integration-check"},
		"at the join, another tag":                 {map[fact.ID]Node{"x/1": join}, "mutation", "integration-check"},
		"at the join, one check of the whole flow": {map[fact.ID]Node{"x/1": join}, "flow", ""},
		"the number written in another way":        {map[fact.ID]Node{"x/01": join}, "", "integration-check"},
		"at another node":                          {map[fact.ID]Node{"x/1": site}, "", ""},
		"another brief is at the join":             {map[fact.ID]Node{"x/2": join}, "", ""},
		"in no pattern":                            {nil, "", ""},
		"at a node that nobody knows":              {map[fact.ID]Node{"x/1": {Join: "verify"}}, "flow", "node-unread"},
		"in a pattern whose join nobody knows":     {map[fact.ID]Node{"x/1": {ID: "verify"}}, "flow", "node-unread"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", func(b *tree.Brief) {
				b.Checks = append(b.Checks, testCheck("2"))
				if c.tag != "" {
					b.Checks[1].Tags = []string{c.tag}
				}
			})
			w.deliver(b, builder)
			w.pass(b)
			g := New(w.Tree)
			g.Bound = c.bound
			proof, _ := g.Closure(b)
			for what, v := range map[string]Verdict{"may be verified": g.Decide(b.ID, fact.Verified), "is proven": proof} {
				if (v.Result == fact.Pass) != (c.code == "") || c.code != "" && codes(v.Reasons) != c.code {
					t.Errorf("%s: %s %s, want %q", what, v.Result, codes(v.Reasons), c.code)
				}
			}
		})
	}
}

// A brief that was converted as verified keeps its state at the join, but that is no proof.
func TestJoinOfAConvertedBrief(t *testing.T) {
	for _, tag := range []string{"", "flow"} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Checks[0].Tags = []string{tag} })
		w.deliver(b, builder)
		w.pass(b)
		w.add(b, fact.Event{Kind: fact.KState, By: writer, Basis: fact.Imported, State: &fact.StateChange{To: fact.Verified}}, writer)
		g := New(w.Tree)
		g.Bound = map[fact.ID]Node{"x/1": {ID: "verify", Join: "verify"}}
		if v := g.Decide(b.ID, fact.Verified); v.Result != fact.Pass {
			t.Errorf("tag %q: the state is gone: %s", tag, codes(v.Reasons))
		}
		if v, _ := g.Closure(b); has(v.Reasons, "integration-check") != (tag == "") || (v.Result == fact.Pass) != (tag != "") {
			t.Errorf("tag %q: %s %s", tag, v.Result, codes(v.Reasons))
		}
	}
}
