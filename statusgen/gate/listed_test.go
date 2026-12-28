package gate

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// TestHistoryAnswersBeforeTheList: a list of pull requests that nobody could read matters only where
// the history names no merge, or where everyone who wrote the work must be known.
func TestHistoryAnswersBeforeTheList(t *testing.T) {
	for _, native := range []bool{true, false} {
		for _, merged := range []bool{true, false} {
			w := newWorld()
			b := w.brief("1", nil)
			b.Stream.Native = native
			if merged {
				w.merge(b, builder)
			}
			w.Forge.Missing["prs"] = "the forge did not answer"
			evs, skips := Reconcile(w.Tree, writer)
			if (len(evs) > 0) != merged || (len(skips) == 0) != merged {
				t.Errorf("native %v, merged %v: the job writes %d and skips %+v", native, merged, len(evs), skips)
			}
			if native {
				continue
			}
			if merged {
				allowed(t, w, b.ID, fact.Implemented)
			} else {
				refused(t, w, b.ID, fact.Implemented, "delivery-unknown")
			}
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Basis = fact.Imported
			w.add(b, e, verifier)
			refused(t, w, b.ID, fact.Verified, "delivery-unknown")
		}
	}

	// The part of the work that history does show is no answer.
	w := newWorld()
	b := w.brief("1", nil)
	c := w.merge(b, builder)
	c.Subject, w.Forge.Missing["prs"] = "half (partial)", "the forge did not answer"
	if evs, skips := Reconcile(w.Tree, writer); len(evs) != 0 || len(skips) != 1 {
		t.Errorf("a part: the job writes %+v and skips %+v", evs, skips)
	}
}

// TestAnApprovalWaitsForWhoWroteTheWork: while one delivery is unread nobody knows whether the
// reviewer of another wrote it. That is not the same as no review.
func TestAnApprovalWaitsForWhoWroteTheWork(t *testing.T) {
	w := newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	c := w.deliver(b, builder)
	w.review(b, reviewer)
	w.pass(b)
	allowed(t, w, b.ID, fact.Done)
	delete(w.Forge.PRs, c.PR)
	delete(w.Forge.Commits, c.Hash)
	v := Decide(w.Tree, b.ID, fact.Done)
	if v.Result != fact.Unknown || has(v.Reasons, "needs-review") {
		t.Errorf("%v: %s", v.Result, codes(v.Reasons))
	}
	if d := details(w, b); !strings.Contains(d, "#"+fmtInt(int64(c.PR))) {
		t.Errorf("it does not say which one: %s", d)
	}
}

// TestOneDeliveryNextDoor: what a table said of a merge in another repository, and the record of it,
// are one delivery.
func TestOneDeliveryNextDoor(t *testing.T) {
	const far = "acme/other"
	for name, c := range map[string]struct {
		told fact.Delivery
		n    int
	}{
		"the same":       {fact.Delivery{Repo: far, PR: 9}, 1},
		"and its merge":  {fact.Delivery{Repo: "Acme/Other", PR: 9, Merge: "f3"}, 1},
		"another merge":  {fact.Delivery{Repo: far, PR: 9, Merge: "f4"}, 2},
		"another number": {fact.Delivery{Repo: far, PR: 8}, 2},
		"here":           {fact.Delivery{PR: 9}, 2},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.There = []tree.Landing{{Cite: tree.Cite{Repo: far, PR: 9}, Hash: "f3", At: w.at(1), Authors: []fact.Actor{builder}, Briefs: []fact.ID{"x/1"}, Work: true}}
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Basis: fact.Inferred, Delivery: &c.told}, writer)
		w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: far, PR: 9, Merge: "f3", Author: builder}}, writer)
		if got := New(w.Tree).subject(b).work(); len(got) != c.n {
			t.Errorf("%s: %d deliveries, want %d: %+v", name, len(got), c.n, got)
		}
	}
}
