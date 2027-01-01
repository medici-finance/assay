package gate

import (
	"errors"
	"slices"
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
// open pull request moves nothing, and the merge of the new one does. Reconcile lowers no state by itself, so
// for what was on record already the test opens the work again, as a person would.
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

// Of several deliveries the newest one decides, for reconcile and for who builds on the brief alike, and it
// is the witness of the move.
// regression: #10040 — an older delivery that stood let a newer one that was taken back be the witness.
func TestTheNewestDeliveryDecides(t *testing.T) {
	for name, c := range map[string]struct {
		onRecord int // of the merges, how many were recorded before
		gone     []int
		want     int // the witness; -1: it is held
	}{
		"both stand":                      {0, nil, 1},
		"the first was taken back":        {0, []int{0}, 1},
		"the last was taken back":         {0, []int{1}, -1},
		"both were":                       {0, []int{0, 1}, -1},
		"the first on record, and stands": {1, []int{1}, -1},
		"the first on record, and gone":   {1, []int{0}, 1},
		"both on record":                  {2, nil, 1},
		"both on record, the last gone":   {2, []int{1}, -1},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		var ms, gone []*tree.Commit
		for i := range 2 {
			if i < c.onRecord {
				ms = append(ms, w.deliver(b, builder))
			} else {
				ms = append(ms, w.merge(b, builder))
			}
		}
		for _, i := range c.gone {
			gone = append(gone, ms[i])
		}
		w.undo(gone...)
		found, _ := Reconcile(w.Tree, writer)
		to, held := moves(b, Reconcile, w)
		if c.want < 0 {
			if len(to) != 0 || !has(held, "receipt-stale") {
				t.Errorf("%s: moved to %v, held for %s", name, to, codes(held))
			}
		} else if by := Witness(w.Tree, b, found); len(to) != 1 || by != "#"+fmtInt(int64(ms[c.want].PR))+" @ "+ms[c.want].Hash {
			t.Errorf("%s: moved to %v, held for %s, witness %s", name, to, codes(held), by)
		}
		for _, e := range found { // what reconcile writes is what Handed reads
			if e.Kind == fact.KDelivery {
				w.add(b, e, writer)
			}
		}
		for range 2 { // in any order of the records
			if got, _, why := New(w.Tree).Handed(b); (got == fact.Pass) != (c.want >= 0) || c.want < 0 && why != "receipt-stale" {
				t.Errorf("%s: who builds on it hears %s %s", name, got, why)
			}
			slices.Reverse(b.Events)
		}
	}
}

// What the spec says of a part of the work: a merge that calls itself one goes on record, one that the brief
// lists does not, and neither moves the brief. Another merge with code can be the whole work, whatever became
// of the parts. One with only pages needs them.
func TestAPartIsNotTheWhole(t *testing.T) {
	const part, code, pages = "src/a.go", "src/b.go", "docs/a.md"
	for name, c := range map[string]struct {
		lands    []string // the first path is the part, where it is there
		titled   bool     // the part says so itself, and the brief does not list it
		gone     bool     // the part was taken back
		moved    bool
		recorded int
	}{
		"a listed part alone":                {lands: []string{part}},
		"a titled part alone":                {lands: []string{part}, titled: true, recorded: 1},
		"code, and the part never landed":    {lands: []string{code}, moved: true, recorded: 1},
		"code after a part taken back":       {lands: []string{part, code}, gone: true, moved: true, recorded: 1},
		"code before the part":               {lands: []string{code, part}, moved: true, recorded: 1},
		"pages after the part":               {lands: []string{part, pages}, moved: true, recorded: 1},
		"pages, and the part never landed":   {lands: []string{pages}},
		"pages after a part taken back":      {lands: []string{part, pages}, gone: true},
		"pages before the part":              {lands: []string{pages, part}},
		"pages after a part that is titled":  {lands: []string{part, pages}, titled: true, moved: true, recorded: 2},
		"code after a part that is titled":   {lands: []string{part, code}, titled: true, moved: true, recorded: 2},
		"pages after a titled one, and gone": {lands: []string{part, pages}, titled: true, gone: true, recorded: 1},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Files = []string{part, code, pages} })
		listed := repo + "#9999"
		for _, f := range c.lands {
			m := w.merge(b, builder)
			m.Files, m.Code = []string{f}, f != pages
			if f != part {
				continue
			}
			if listed = repo + "#" + fmtInt(int64(m.PR)); c.titled {
				w.Forge.PRs[m.PR].Title = "half (partial)"
			}
			if c.gone {
				w.undo(m)
			}
		}
		if !c.titled {
			b.Meta = map[string]any{"delivery": []any{map[string]any{"in": listed, "covers": "partial"}}}
		}
		found, _ := Reconcile(w.Tree, writer)
		recorded := 0
		for _, e := range found {
			if e.Kind == fact.KDelivery {
				recorded++
			}
		}
		if to, held := moves(b, Reconcile, w); (len(to) == 1) != c.moved || recorded != c.recorded {
			t.Errorf("%s: moved to %v, held for %s, %d on record", name, to, codes(held), recorded)
		}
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
