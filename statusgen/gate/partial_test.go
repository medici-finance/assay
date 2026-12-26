package gate

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// An entry that calls a merge a part and does not say which one leaves the delivery open.
func TestAPartThatNobodyCanFind(t *testing.T) {
	aliases := map[string]tree.Alias{"here": {Repo: repo}, "far": {Repo: "acme/far"}, "hid": {}}
	for name, c := range map[string]struct {
		in, covers string
		aliases    map[string]tree.Alias
		undecided  bool // nobody can tell
		delivered  bool
	}{
		"nobody knows the name":      {"zz#%", "partial", aliases, true, false},
		"the name is held back":      {"hid#%", "partial", aliases, true, false},
		"no name":                    {"#%", "partial", aliases, true, false},
		"a full name nobody knows":   {"acme/zz#%", "partial", aliases, true, false},
		"no register":                {"here2#%", "partial", nil, true, false},
		"this repository":            {"here#%", "partial", aliases, false, false},
		"this repository in full":    {repo + "#%", "partial", aliases, false, false},
		"another repository":         {"far#%", "partial", aliases, false, true},
		"another repository in full": {"acme/far#%", "partial", aliases, false, true},
		"all of it, by no name":      {"zz#%", "full", aliases, false, true},
	} {
		w := newWorld()
		w.Reg.Aliases = c.aliases
		b := w.brief("1", nil)
		m := w.merge(b, builder)
		b.Meta = map[string]any{"delivery": []any{map[string]any{"in": strings.ReplaceAll(c.in, "%", fmtInt(int64(m.PR))), "covers": c.covers}}}
		events, skips := Reconcile(w.Tree, writer)
		if (len(events) > 0) != c.delivered {
			t.Errorf("%s: %d events, %v", name, len(events), skips)
		}
		if said := len(skips) == 1 && has(skips[0].Verdict.Reasons, "delivery-undecided"); said != c.undecided {
			t.Errorf("%s: %v", name, skips)
		}
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: repo, PR: m.PR, Merge: m.Hash, Author: builder}}, writer)
		if v := Decide(w.Tree, b.ID, fact.Implemented); (v.Result == fact.Pass) != c.delivered {
			t.Errorf("%s, with the delivery on record: %s %v", name, v.Result, v.Reasons)
		}
	}
}
