package gate

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Whoever signs has seen on the card what a person still has to do.
func TestAYesIsAboutWhatWasOpenThen(t *testing.T) {
	waits := func(w *world, b *tree.Brief, ref string) {
		e := w.result(b, fact.Pass, w.Git.Head)
		e.Run.Tier, e.Run.Blocker = "strong", &fact.Blocker{Kind: "human-action", Ref: ref}
		w.add(b, e, verifier)
	}
	card := func(w *world, b *tree.Brief, refs ...string) {
		body := "Please rule.\n\n"
		for _, ref := range refs {
			body += tree.OpenAction{Ref: ref}.Line() + "\n"
		}
		w.n++
		i := w.Forge.Issues[7]
		i.Body, i.BodyEdited, i.History = body, w.at(w.n), true
	}
	yes := func(w *world, b *tree.Brief) { w.say(b, ada, "approve x/01 delivery") }
	for name, c := range map[string]struct {
		do   func(w *world, b *tree.Brief)
		code string
	}{
		"the card names it": {func(w *world, b *tree.Brief) { waits(w, b, "#31"); card(w, b, "#31"); yes(w, b) }, ""},
		"the card does not": {func(w *world, b *tree.Brief) { waits(w, b, "#31"); card(w, b); yes(w, b) }, "card-incomplete"},
		"it names another":  {func(w *world, b *tree.Brief) { waits(w, b, "#31"); card(w, b, "#32"); yes(w, b) }, "card-incomplete"},
		"in a fold": {func(w *world, b *tree.Brief) {
			waits(w, b, "#31")
			card(w, b)
			w.Forge.Issues[7].Body += "<details>\n\n" + tree.OpenAction{Ref: "#31"}.Line() + "\n\n</details>\n"
			yes(w, b)
		}, "card-incomplete"},
		"it came after the yes": {func(w *world, b *tree.Brief) { w.pass(b); card(w, b); yes(w, b); waits(w, b, "#31") }, "card-incomplete"},
		"the card named it after the yes": {func(w *world, b *tree.Brief) {
			waits(w, b, "#31")
			card(w, b)
			yes(w, b)
			card(w, b, "#31")
		}, "card-edited"},
		"the same one again":            {func(w *world, b *tree.Brief) { waits(w, b, "#31"); card(w, b, "#31"); yes(w, b); waits(w, b, "#31") }, ""},
		"the same one by a longer name": {func(w *world, b *tree.Brief) { waits(w, b, repo+"#31"); card(w, b, "#31"); yes(w, b) }, ""},
		"another one later":             {func(w *world, b *tree.Brief) { waits(w, b, "#31"); card(w, b, "#31"); yes(w, b); waits(w, b, "#32") }, "card-incomplete"},
		"words, no number":              {func(w *world, b *tree.Brief) { waits(w, b, "turn the key"); card(w, b, "turn the key"); yes(w, b) }, ""},
		"it does not say what":          {func(w *world, b *tree.Brief) { waits(w, b, ""); card(w, b); yes(w, b) }, "card-incomplete"},
		"a later run waits for nothing": {func(w *world, b *tree.Brief) { waits(w, b, "#31"); w.pass(b); card(w, b); yes(w, b) }, ""},
		"the issue was closed": {func(w *world, b *tree.Brief) {
			waits(w, b, "#31")
			w.Forge.Issues[31] = &tree.Issue{Number: 31, State: "closed"}
			card(w, b)
			yes(w, b)
		}, "card-incomplete"},
		"a later run by who did the work": {func(w *world, b *tree.Brief) {
			waits(w, b, "#31")
			w.ran(b, builder, "1", "2")
			card(w, b)
			yes(w, b)
		}, "card-incomplete"},
		"a later run of one check": {func(w *world, b *tree.Brief) {
			waits(w, b, "#31")
			w.ran(b, verifier, "1")
			card(w, b)
			yes(w, b)
		}, "card-incomplete"},
		"later runs of both": {func(w *world, b *tree.Brief) {
			waits(w, b, "#31")
			w.ran(b, verifier, "1")
			w.ran(b, verifier, "2")
			card(w, b)
			yes(w, b)
		}, ""},
	} {
		w := newWorld()
		b := w.brief("01", func(b *tree.Brief) {
			guardedBrief(b)
			b.DecisionIssue, b.Checks = 7, append(b.Checks, testCheck("2"))
		})
		w.say(b, ada, "approve x/01 design")
		w.state(b, fact.InProgress)
		w.deliver(b, builder)
		w.review(b, reviewer)
		w.state(b, fact.Implemented)
		c.do(w, b)
		v := Decide(w.Tree, b.ID, fact.Done)
		if c.code == "" && v.Result != fact.Pass || c.code != "" && !has(v.Reasons, c.code) {
			t.Errorf("%s: %s %v", name, v.Result, v.Reasons)
		}
	}
}

// The card that the program writes is one that the gate takes, closed or answered, until a run that
// counts names something else.
func TestTheCardAndTheGateNameTheSame(t *testing.T) {
	waits := func(w *world, b *tree.Brief, ref string) {
		e := w.result(b, fact.Pass, w.Git.Head)
		e.Run.Tier, e.Run.Blocker = "strong", &fact.Blocker{Kind: "human-action", Ref: ref}
		w.add(b, e, verifier)
		w.fold()
	}
	const item = "turn the <b>key</b> in room_2, see `x` & #9"
	for name, yes := range map[string]func(*world, *tree.Brief, *tree.Issue){
		"closed":   func(w *world, _ *tree.Brief, card *tree.Issue) { w.close(card, ada) },
		"answered": func(w *world, b *tree.Brief, card *tree.Issue) { w.comment(card, ada, "approve x/01 delivery") },
	} {
		w, b, old := closable()
		waits(w, b, item)
		if r, _ := cards.Current(w.Tree, b, old.Body, New(w.Tree)); r != fact.Fail {
			t.Errorf("%s: the card from before the run stands: %v", name, r)
		}
		card := w.card(b)
		yes(w, b, card)
		allowed(t, w, b.ID, fact.Done)
		waits(w, b, item)
		allowed(t, w, b.ID, fact.Done)
		waits(w, b, "#31")
		if v := Decide(w.Tree, b.ID, fact.Done); v.Result == fact.Pass {
			t.Errorf("%s: the yes counts for an item that came later", name)
		}
		w.pass(b)
		allowed(t, w, b.ID, fact.Done)
	}
}

func TestOpenActionsAreListedOnce(t *testing.T) {
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) {
		b.Gate, b.Checks = "human", []fact.Check{testCheck("1"), testCheck("2"), testCheck("3"), {ID: "4", Class: "human", Text: "does it read well?"}}
	})
	w.deliver(b, builder)
	run := func(ref string, checks ...string) {
		e := w.result(b, fact.Pass, w.Git.Head)
		all := e.Run.Checks
		e.Run.Checks, e.Run.Blocker = nil, &fact.Blocker{Kind: "human-action", Ref: ref}
		for _, id := range checks {
			for _, r := range all {
				if r.ID == id {
					e.Run.Checks = append(e.Run.Checks, r)
				}
			}
		}
		w.add(b, e, verifier)
	}
	run("old", "2")
	run("b", "2")
	run("a", "3")
	run("b", "1")
	got := New(w.Tree).OpenActions(b)
	if len(got) != 2 || got[0].Ref != "b" || len(got[0].Checks) != 2 || got[1].Ref != "a" || got[0].ID() == got[1].ID() {
		t.Errorf("got %+v", got)
	}
	e := w.result(b, fact.Pass, w.Git.Head) // the check that only a person answers is on the card anyway
	e.Run.Verdict, e.Run.Blocker = fact.Held, &fact.Blocker{Kind: "human-action", Ref: "a human answers this check"}
	at := len(e.Run.Checks) - 1
	e.Run.Checks[at].Result, e.Run.Checks[at].Blocker = fact.Held, &fact.Blocker{Kind: "human-action", Ref: "a human answers this check"}
	w.add(b, e, verifier)
	if got = New(w.Tree).OpenActions(b); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
	b.Gate = "model"
	if got = New(w.Tree).OpenActions(b); got != nil {
		t.Errorf("nobody signs: %+v", got)
	}
}

// What a pass asks of a person stays open while no later run counts, whatever other pass does not count either.
func TestWhatARefusedPassAsksOfAPerson(t *testing.T) {
	pass := func(by fact.Actor, ref string) func(*world, *tree.Brief) {
		return func(w *world, b *tree.Brief) {
			e := w.result(b, fact.Pass, w.Git.Head)
			if e.By = by; ref != "" {
				e.Run.Blocker = &fact.Blocker{Kind: "human-action", Ref: ref}
			}
			w.add(b, e, by)
		}
	}
	more := func(w *world, b *tree.Brief) { w.deliver(b, builder) }
	fails := func(w *world, b *tree.Brief) { w.add(b, w.result(b, fact.Fail, w.Git.Head), builder) }
	for name, c := range map[string]struct {
		does []func(*world, *tree.Brief)
		want string
	}{
		"one":                               {[]func(*world, *tree.Brief){pass(builder, "#31")}, "#31"},
		"after one that asks nothing":       {[]func(*world, *tree.Brief){pass(builder, ""), pass(builder, "#31")}, "#31"},
		"before one that asks nothing":      {[]func(*world, *tree.Brief){pass(builder, "#31"), pass(builder, "")}, "#31"},
		"the newest of two":                 {[]func(*world, *tree.Brief){pass(builder, "#30"), pass(builder, "#31")}, "#31"},
		"before the work changed":           {[]func(*world, *tree.Brief){pass(verifier, ""), pass(verifier, "#31"), more}, "#31"},
		"both before the work changed":      {[]func(*world, *tree.Brief){pass(verifier, "#30"), pass(verifier, "#31"), more}, "#31"},
		"after one that counts":             {[]func(*world, *tree.Brief){pass(verifier, ""), pass(builder, "#31")}, ""},
		"before one that counts":            {[]func(*world, *tree.Brief){pass(builder, "#31"), pass(verifier, "")}, ""},
		"before one that fails":             {[]func(*world, *tree.Brief){pass(builder, "#31"), fails}, ""},
		"and one that counts asks it again": {[]func(*world, *tree.Brief){pass(builder, "#30"), pass(verifier, "#31")}, "#31"},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Gate = "human" })
		w.deliver(b, builder)
		for _, do := range c.does {
			do(w, b)
		}
		got := ""
		for _, a := range New(w.Tree).OpenActions(b) {
			got += a.Ref
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
