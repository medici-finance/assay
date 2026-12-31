package gate

import (
	"errors"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// moves are the states that a planner gives the brief, and why it holds it back.
func moves(b *tree.Brief, plan func(*tree.Tree, fact.Actor) ([]fact.Event, []Skip), w *world) (to []fact.Status, held []Reason) {
	evs, skips := plan(w.Tree, writer)
	for _, e := range evs {
		if e.Brief == b.ID && e.Kind == fact.KState {
			to = append(to, e.State.To)
		}
	}
	for _, s := range skips {
		if s.Brief == b.ID {
			held = append(held, s.Verdict.Reasons...)
		}
	}
	return to, held
}

// undo takes landed merges back from the default branch.
func (w *world) undo(gone ...*tree.Commit) {
	w.SinceBy(func(_ *tree.Brief, at *tree.Commit) (tree.Since, error) {
		for _, c := range gone {
			if c == at {
				return tree.Since{Revision: 1, Undone: "back"}, nil
			}
		}
		return tree.Since{Revision: 1}, nil
	})
}

// A merged pull request is taken back and the work is opened again: the old merge moves nothing, an
// open pull request moves nothing, and the merge of the new one does.
// regression: #10040 — a merge that was taken back before it was recorded still moved its brief.
func TestReopenedAfterARevert(t *testing.T) {
	for name, recorded := range map[string]bool{"before it was recorded": false, "after it was recorded": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("1", nil)
			var old *tree.Commit
			if recorded {
				old = w.deliver(b, builder)
				w.state(b, fact.Implemented)
			} else {
				old = w.merge(b, builder)
			}
			if to, held := moves(b, Reconcile, w); recorded != (len(to) == 0) || len(held) != 0 {
				t.Fatalf("while it stands: moved to %v, held for %s", to, codes(held))
			}
			w.push(builder) // the revert
			w.undo(old)
			if got, _, why := New(w.Tree).Handed(b); got != fact.Fail || recorded && why != "receipt-stale" {
				t.Errorf("another brief may build on work that is gone: %s %s", got, why)
			}
			if recorded {
				w.state(b, fact.InProgress)
			}
			if to, held := moves(b, Reconcile, w); len(to) != 0 || !recorded && !has(held, "receipt-stale") {
				t.Errorf("work that is gone: moved to %v, held for %s", to, codes(held))
			}
			w.Forge.PRs[900] = &tree.PR{Number: 900, State: "open", HeadSHA: "again", Author: builder, Briefs: []fact.ID{b.ID}, BodyRead: true,
				Comments: tree.Read[tree.Comment](), Reviews: tree.Read[tree.Review]()}
			if to, _ := moves(b, Reconcile, w); len(to) != 0 {
				t.Errorf("an open pull request moved it to %v", to)
			}
			w.merge(b, builder)
			if to, held := moves(b, Reconcile, w); len(to) != 1 || to[0] != fact.Implemented {
				t.Errorf("the work landed again: moved to %v, held for %s", to, codes(held))
			}
		})
	}
	w := newWorld()
	b := w.brief("1", nil)
	w.merge(b, builder)
	w.SinceBy(func(*tree.Brief, *tree.Commit) (tree.Since, error) {
		return tree.Since{}, errors.New("a shallow clone")
	})
	if to, held := moves(b, Reconcile, w); len(to) != 0 || !has(held, "delivery-unknown") {
		t.Errorf("nobody can tell whether it stands: moved to %v, held for %s", to, codes(held))
	}
}

// A run that fails takes away what an earlier run had shown.
func TestARedRunPromotesNothing(t *testing.T) {
	for name, c := range map[string]struct {
		runs []fact.Result
		want fact.Status
	}{
		"green":            {[]fact.Result{fact.Pass}, fact.Verified},
		"red":              {[]fact.Result{fact.Fail}, ""},
		"green, then red":  {[]fact.Result{fact.Pass, fact.Fail}, ""},
		"red, then green":  {[]fact.Result{fact.Fail, fact.Pass}, fact.Verified},
		"nobody could run": {[]fact.Result{fact.Unknown}, ""},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		w.state(b, fact.Implemented)
		for _, r := range c.runs {
			w.add(b, w.result(b, r, w.Git.Head), verifier)
		}
		to, held := moves(b, Flip, w)
		if c.want == "" && len(to) != 0 || c.want != "" && (len(to) != 1 || to[0] != c.want) {
			t.Errorf("%s: moved to %v, held for %s", name, to, codes(held))
		}
	}
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	w.review(b, reviewer)
	w.pass(b)
	w.state(b, fact.Verified)
	w.add(b, w.result(b, fact.Fail, w.Git.Head), verifier)
	if to, held := moves(b, Flip, w); len(to) != 0 || !has(held, "check-fail") {
		t.Errorf("verified, then red: moved to %v, held for %s", to, codes(held))
	}
}

// An approval that was dismissed finishes nothing: the brief stays at what its runs show.
func TestADismissedApprovalEndsIt(t *testing.T) {
	for state, want := range map[string]int{"APPROVED": 2, "DISMISSED": 1} {
		w := newWorld()
		b := w.brief("1", nil)
		c := w.deliver(b, builder)
		w.state(b, fact.Implemented)
		w.pass(b)
		w.review(b, reviewer)
		pr := w.Forge.PRs[c.PR]
		pr.Reviews.Add(tree.Review{Author: reviewer, State: state, Commit: pr.HeadSHA, At: w.at(w.n)})
		if to, held := moves(b, Flip, w); len(to) != want || to[0] != fact.Verified || want == 1 && !has(held, "needs-review") {
			t.Errorf("%s: moved to %v, held for %s", state, to, codes(held))
		}
	}
}
