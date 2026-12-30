package gate

import (
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

const mend = "the fixture needs a second file"

// While a check waits for a builder, nothing answers it, whoever says so.
func TestNothingAnswersACheckThatWaits(t *testing.T) {
	for _, class := range []string{"ci", "model", "human"} {
		for _, waits := range []string{"", mend} {
			w := newWorld()
			b := w.brief("1", func(b *tree.Brief) {
				b.Checks = append(b.Checks, testCheck("2"))
				b.Checks[1].Class, b.Checks[1].Waits = class, waits
			})
			w.deliver(b, builder)
			w.pass(b)
			v := Decide(w.Tree, b.ID, fact.Verified)
			if stopped := has(v.Reasons, "check-waits"); stopped != (waits != "") {
				t.Errorf("%s, waits %q: %s %s", class, waits, v.Result, codes(v.Reasons))
			}
			if class == "ci" && (v.Result == fact.Pass) != (waits == "") {
				t.Errorf("waits %q: %s", waits, v.Result)
			}
			a, open := New(w.Tree).Answers(b)[1], New(w.Tree).subject(b).unproven()
			if waits != "" && (a.Code != "check-waits" || a.Failed || len(open) != 1 || open[0].Code != "check-waits" || open[0].Owner != "implementer") {
				t.Errorf("%s: %+v %+v", class, a, open)
			}
		}
	}
}

// Nor does a yes on the sign-off card, and none is asked for.
func TestNoYesStandsInForACheckThatWaits(t *testing.T) {
	for _, waits := range []string{"", mend} {
		w, b, card := closable()
		w.close(card, ada)
		b.Checks[0].Waits = waits
		w.pass(b)
		v := Decide(w.Tree, b.ID, fact.Done)
		if has(v.Reasons, "check-waits") != (waits != "") {
			t.Errorf("waits %q: %s", waits, codes(v.Reasons))
		}
		w.reopen(card, ada)
		if due := len(cards.Plan(w.Tree, cards.Acceptance, "", New(w.Tree))) > 0; due != (waits == "") {
			t.Errorf("waits %q: a card is due: %t", waits, due)
		}
	}
}

// To take the word off, or to write another, is to change the check: somebody besides whoever does
// it has to agree, and the check has to run again although it reads as it did when it last passed.
func TestToStopWaitingIsAChange(t *testing.T) {
	type change = struct {
		waits         string
		said, yes, on bool
		code          string
	}
	try := func(name string, c change, basis fact.Basis) {
		w := newWorld()
		b := w.brief("1", nil)
		plain := b.Checks[0].Hash()
		if basis == fact.Recorded {
			w.deliver(b, builder)
			w.pass(b)
			b.Checks[0].Waits = mend
			w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: "1", Old: plain, New: b.Checks[0].Hash(), Why: "it cannot run"}}, builder)
		} else {
			var merge *tree.Commit
			w, b, merge = rewritten()
			b.Checks[0].Run = testCheck("1").Run
			ran := w.result(b, fact.Pass, w.Git.ByHash[merge.Parents[0]].Hash)
			ran.V, ran.Brief, ran.Basis, ran.Src, ran.At = 1, b.ID, basis, b.Path, rewriting(b).At.Add(-time.Minute)
			b.Checks[0].Waits = mend
			rewriting(b).Change.New = b.Checks[0].Hash()
			b.Events = append(b.Events[:len(b.Events)-1], ran)
		}
		waiting := b.Checks[0].Hash()
		b.Checks[0].Waits = c.waits
		if c.waits == "" && b.Checks[0].Hash() != plain {
			t.Fatal("without the word it is another check than before")
		}
		if c.said {
			w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: "1", Old: waiting, New: b.Checks[0].Hash(), Why: "it is mended"}}, builder)
		}
		if c.yes {
			approveNow(w, b, ada)
		}
		w.fold()
		if c.on {
			w.pass(b)
		}
		if c.code == "" {
			allowed(t, w, b.ID, fact.Verified)
		} else if v := Decide(w.Tree, b.ID, fact.Verified); v.Result == fact.Pass || !has(v.Reasons, c.code) {
			t.Errorf("%s, %s: %s %s, want %s", name, basis, v.Result, codes(v.Reasons), c.code)
		}
		// Whoever doesn't ask the gate reads these two.
		if r, open := New(w.Tree).Counted(b).State.Result["1"].Result, New(w.Tree).subject(b).unproven(); (c.on && c.waits == "") != (r == fact.Pass && len(open) == 0) {
			t.Errorf("%s, %s: counted %q, unproven %s", name, basis, r, codes(open))
		}
	}
	for name, c := range map[string]change{
		"taken off in silence":           {"", false, false, true, "needs-second"},
		"only its author agrees":         {"", true, false, true, "needs-second"},
		"approved, but it has not run":   {"", true, true, false, "check-stale"},
		"approved, and it passed":        {"", true, true, true, ""},
		"another word, approved and run": {"something else", true, true, true, "check-waits"},
	} {
		try(name, c, fact.Recorded)
		try(name, c, fact.Imported)
	}
}

// The board says what the check waits for and not what stopped it once, and the forge is not asked:
// nothing on it changes the answer.
func TestTheWordComesBeforeWhatStoppedTheCheck(t *testing.T) {
	for _, waits := range []string{"", mend} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		e := w.result(b, fact.Held, w.Git.Head)
		stop(&e, fact.Held)
		w.add(b, e, verifier)
		b.Checks[0].Waits = waits
		if why := Decide(w.Tree, b.ID, fact.Verified).Reasons; has(why, "blocked") != (waits == "") {
			t.Errorf("waits %q: %s", waits, codes(why))
		}
		w.state(b, fact.Implemented)
		if got := New(w.Tree).Hinges(b); got != (waits == "") {
			t.Errorf("waits %q: the forge is asked: %t", waits, got)
		}
	}
}
