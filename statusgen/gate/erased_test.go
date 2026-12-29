package gate

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// TestABadResultIsNotTakenAway: a pass counts again only when whoever wrote the later answer took
// it back, or somebody wrote a newer pass down after it.
func TestABadResultIsNotTakenAway(t *testing.T) {
	for name, c := range map[string]struct {
		native bool
		wrote  fact.Actor // who wrote the lost answer, after the pass; with no id, nobody knows
		gone   fact.Actor
		signer fact.Actor // who the forge says took it, when that is somebody else
		res    fact.Result
		other  bool       // to another question
		whole  bool       // the run failed without saying where
		again  bool       // a pass was written down after it
		more   fact.Actor // who wrote it once before
		unread bool       // the forge was not asked who took it
		want   string
	}{
		"the author took it":           {wrote: verifier, gone: builder, res: fact.Fail, want: "result-erased"},
		"another agent took it":        {wrote: verifier, gone: reviewer, res: fact.Fail, want: "result-erased"},
		"a held one":                   {wrote: verifier, gone: builder, res: fact.Held, want: "result-erased"},
		"an open one":                  {wrote: verifier, gone: builder, res: fact.Unknown, want: "result-erased"},
		"of the whole run":             {wrote: verifier, gone: builder, res: fact.Fail, whole: true, want: "result-erased"},
		"nobody knows who took it":     {wrote: verifier, res: fact.Fail, want: "result-erased"},
		"nobody knows who wrote it":    {gone: verifier, res: fact.Fail, want: "result-erased"},
		"under the verifier's address": {wrote: verifier, gone: verifier, signer: builder, res: fact.Fail, want: "result-erased"},
		"the author put it back once":  {wrote: builder, more: verifier, gone: builder, res: fact.Fail, want: "result-erased"},
		"the forge was not asked":      {wrote: verifier, gone: verifier, unread: true, res: fact.Fail, want: "result-erased"},
		"whoever wrote it took it":     {wrote: verifier, gone: verifier, res: fact.Fail},
		"to another question":          {wrote: verifier, gone: builder, res: fact.Fail, other: true},
		"there is a newer pass":        {wrote: verifier, gone: builder, res: fact.Fail, again: true},
		"a stream that keeps records":  {native: true, wrote: verifier, gone: builder, res: fact.Fail},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		b.Stream.Native = c.native
		m := w.merge(b, builder)
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: repo, PR: m.PR, Merge: m.Hash, Author: builder}}, writer)
		w.pass(b)
		x := tree.Erased{Run: &fact.Event{Commit: m.Hash}, CheckResult: fact.CheckResult{ID: "1", Hash: b.Checks[0].Hash(), Result: c.res}}
		if c.whole {
			x.ID, x.Hash = "", ""
		} else if c.other {
			x.Hash = weak.Hash()
		}
		if c.wrote.UID != 0 {
			x.Wrote = []*tree.Commit{w.push(c.wrote, b.Path)}
		}
		if c.more.UID != 0 {
			x.Wrote = append(x.Wrote, w.push(c.more, b.Path))
		}
		if c.gone.UID != 0 {
			x.Gone = []*tree.Commit{w.push(c.gone, b.Path)}
			if c.signer.UID != 0 {
				w.Forge.Commits[x.Gone[0].Hash].Author = c.signer
			}
		}
		if c.unread {
			delete(w.Forge.Commits, x.Gone[0].Hash)
		}
		if c.again {
			w.pass(b)
		}
		w.ErasedBy(func(*tree.Brief) ([]tree.Erased, error) { return []tree.Erased{x}, nil })
		if c.want == "" {
			allowed(t, w, b.ID, fact.Verified)
		} else {
			refused(t, w, b.ID, fact.Verified, c.want)
			w.add(b, fact.Event{Kind: fact.KState, By: writer, Basis: fact.Imported, State: &fact.StateChange{To: fact.Verified}}, writer)
			if v, _ := New(w.Tree).Closure(b); v.Result == fact.Pass || !has(v.Reasons, c.want) {
				t.Errorf("the proof stands: %s (%s)", v.Result, codes(v.Reasons))
			}
		}
		if t.Failed() {
			t.Fatal(name)
		}
	}
}
