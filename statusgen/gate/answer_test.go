package gate

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// asking has two questions that take a typed answer and one remark that the close settles.
func asking() []tree.Hold {
	return []tree.Hold{{ID: "Q1", Ask: "May the log go?", Why: "the log is not kept", State: tree.HoldOpen, OnCard: true, Typed: true},
		{ID: "Q10", Why: "the key is shared", State: tree.HoldOpen, OnCard: true, Typed: true},
		{ID: "N4", Why: "the limit was not measured", State: tree.HoldUnchecked, OnCard: true}}
}

func details(w *world, b *tree.Brief) (out string) {
	for _, r := range Decide(w.Tree, b.ID, fact.Done).Reasons {
		out += r.Detail + "\n"
	}
	return out
}

func TestTypedAnswersAndACloseFinishTheBrief(t *testing.T) {
	both := "accept Q1\naccept Q10"
	for name, do := range map[string]func(*world, *tree.Issue){
		"answers, then the close": func(w *world, i *tree.Issue) { w.comment(i, ada, both); w.close(i, ada) },
		"the close, then answers": func(w *world, i *tree.Issue) { w.close(i, ada); w.comment(i, ada, both) },
		"in two comments": func(w *world, i *tree.Issue) {
			w.comment(i, ada, "accept Q10")
			w.close(i, ada)
			w.comment(i, ada, "accept Q1")
		},
		"any case and stops": func(w *world, i *tree.Issue) {
			w.comment(i, ada, "**Accept q1.**\r\n\r\nACCEPT Q10\r\n")
			w.close(i, ada)
		},
		"the typed approval": func(w *world, i *tree.Issue) {
			w.comment(i, ada, both+"\napprove x/01 delivery "+tree.HoldsDigest(asking()))
		},
		"a no, then a yes": func(w *world, i *tree.Issue) {
			w.comment(i, ada, "accept Q10")
			w.comment(i, ada, "send back Q1 because the log matters")
			w.comment(i, ada, "accept Q1")
			w.close(i, ada)
		},
		"words, then the line alone": func(w *world, i *tree.Issue) {
			w.comment(i, ada, "accept Q10")
			w.comment(i, ada, "accept Q1 thanks")
			w.close(i, ada)
			w.comment(i, ada, "accept Q1")
		},
		"in one line":           func(w *world, i *tree.Issue) { w.comment(i, ada, "accept Q1 Q10"); w.close(i, ada) },
		"in one line, and more": func(w *world, i *tree.Issue) { w.comment(i, ada, "Yes Q1, Q10, N4."); w.close(i, ada) },
		"in other words":        func(w *world, i *tree.Issue) { w.comment(i, ada, "Yes Q1\nyes q10"); w.close(i, ada) },
		"with a remark": func(w *world, i *tree.Issue) {
			w.comment(i, ada, "I looked at the copy, and found nothing.")
			w.comment(i, ada, both)
			w.close(i, ada)
		},
		"a remark sent back, then the line": func(w *world, i *tree.Issue) {
			w.comment(i, ada, both)
			w.comment(i, ada, "send back N4, not measured")
			w.comment(i, ada, "approve x/01 delivery "+tree.HoldsDigest(asking()))
		},
		"others talk": func(w *world, i *tree.Issue) {
			w.comment(i, ada, both)
			w.comment(i, mallory, "send back Q1")
			w.comment(i, builder, "send back Q1")
			w.close(i, ada)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, card := closable(asking()...)
			do(w, card)
			allowed(t, w, b.ID, fact.Done)
			if n := len(New(w.Tree).OpenHolds(b)); n != 0 {
				t.Errorf("%d holds still open", n)
			}
			events, _ := Flip(w.Tree, writer)
			x := w.branch()
			for _, e := range events {
				x.add(x.ByID[b.ID], e, writer)
			}
			clean(t, x)
			if x.ByID[b.ID].State.Status != fact.Done {
				t.Errorf("the brief did not finish: %v", events)
			}
			y := x.branch()
			y.ByID[b.ID].Holds = nil // settled, so taking them off is tidying up
			clean(t, y)
		})
	}
}

func TestACloseWithoutEveryTypedAnswer(t *testing.T) {
	bot := fact.Actor{Login: "helper", UID: 77, Kind: "app"}
	say := func(by fact.Actor, text string) func(*world, *tree.Brief, *tree.Issue) {
		return func(w *world, _ *tree.Brief, i *tree.Issue) { w.comment(i, by, text) }
	}
	for name, c := range map[string]struct {
		do    func(*world, *tree.Brief, *tree.Issue)
		codes []string
		lines string // the answers the message asks for
	}{
		"no answer":                       {func(*world, *tree.Brief, *tree.Issue) {}, []string{noAnswer}, `"accept Q1 Q10"`},
		"one answer":                      {say(ada, "accept Q10"), []string{noAnswer}, `"yes Q1"`},
		"one sent back":                   {say(ada, "accept Q10\nSend back Q1: the log matters"), []string{sentBack, mixed}, `"accept Q10"`},
		"both sent back":                  {say(ada, "send back Q1\nsend back Q10"), []string{sentBack, sentBack}, ""},
		"one id left out":                 {say(ada, "accept Q1 N4"), []string{noAnswer}, `"accept Q10"`},
		"one line, a condition":           {say(ada, "accept Q1 Q10 if the rest is kept"), []string{withWords, withWords}, ""},
		"one line, struck out":            {say(ada, "accept Q1 ~~Q10~~"), []string{noAnswer, withWords}, `"accept Q10"`},
		"a no to two, a yes to one":       {say(ada, "accept Q1 Q10\nsend back Q1, Q10: too early\naccept Q1"), []string{sentBack, mixed}, `"yes Q1"`},
		"one line, then a no":             {say(ada, "accept Q1 Q10\nsend back Q10: the key"), []string{sentBack, mixed}, `"yes Q1"`},
		"a condition":                     {say(ada, "accept Q10\naccept Q1 if the rest is kept"), []string{withWords, mixed}, `"yes Q1"`},
		"a bot":                           {say(bot, "accept Q1\naccept Q10"), []string{noAnswer}, `"accept Q1 Q10"`},
		"the card app":                    {say(writer, "accept Q1\naccept Q10"), []string{noAnswer}, `"accept Q1 Q10"`},
		"a stranger":                      {say(mallory, "accept Q1\naccept Q10"), []string{noAnswer}, `"accept Q1 Q10"`},
		"the name, another id":            {say(fact.Actor{Login: "ada-login", UID: 6, Kind: "human"}, "accept Q1\naccept Q10"), []string{noAnswer}, `"accept Q1 Q10"`},
		"software for the human":          {say(fact.Actor{Login: "ada-login", UID: 1, Kind: "human", For: "tool"}, "accept Q1\naccept Q10"), []string{noAnswer}, `"accept Q1 Q10"`},
		"only quoted":                     {say(ada, "> accept Q1\n> accept Q10"), []string{noAnswer}, `"accept Q1 Q10"`},
		"in a code block":                 {say(ada, "```\naccept Q1\naccept Q10\n```"), []string{mixed, mixed}, `"yes Q1"`},
		"hidden":                          {say(ada, "<!--\naccept Q1\naccept Q10\n-->"), []string{mixed, mixed}, `"yes Q1"`},
		"beside a quote":                  {say(ada, "> keep a copy\n\naccept Q1\naccept Q10"), []string{mixed, mixed}, `"yes Q1"`},
		"to the remark, not both":         {say(ada, "accept Q1\naccept N4"), []string{noAnswer}, `"accept Q10"`},
		"a remark sent back":              {say(ada, "accept Q1\naccept Q10\nsend back N4: measure it"), []string{sentBack, mixed, mixed}, ""},
		"no to both, with a word between": {say(ada, "send back Q1 and Q10"), []string{sentBack, sentBack}, ""},
		"no to both, with a sign between": {say(ada, "reject Q1 & Q10, please"), []string{sentBack, sentBack}, ""},
		"no to both, with a stroke":       {say(ada, "No: Q1/Q10"), []string{sentBack, sentBack}, ""},
		"a condition on the next line":    {say(ada, "accept Q1 Q10\nif the rest is kept"), []string{mixed, mixed}, `"yes Q1"`},
		"another person writes": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.Config.Humans["bob"] = fact.Actor{Login: "bob-login", UID: 2, Kind: "human"}
			w.comment(i, w.Config.Humans["bob"], "Is this safe?")
			w.comment(i, ada, "accept Q1\naccept Q10")
		}, []string{"card-remarked"}, ""},
		"an edited yes": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "accept Q10")
			w.comment(i, ada, "accept Q1").Edited = true
		}, []string{changed}, `"yes Q1"`},
		"an edited no": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "accept Q10\nsend back Q1").Edited = true
		}, []string{sentBack, changed}, `"accept Q10"`},
		"a yes, then a no": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "accept Q1\naccept Q10")
			w.comment(i, ada, "send back Q1")
		}, []string{sentBack}, ""},
		"a yes, then a condition": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "accept Q1\naccept Q10")
			w.comment(i, ada, "accept Q1 unless it costs more")
		}, []string{withWords}, `"yes Q1"`},
		"a yes, then one with a condition below": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "accept Q1\naccept Q10")
			w.comment(i, ada, "accept Q1\nunless it costs more")
		}, []string{mixed}, `"yes Q1"`},
		"before the card was there": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "accept Q1\naccept Q10").At = i.Created
		}, []string{tooEarly, tooEarly}, `"yes Q1"`},
		"on the decision issue": {func(w *world, b *tree.Brief, _ *tree.Issue) { w.say(b, ada, "accept Q1\naccept Q10") }, []string{elsewhere, elsewhere}, `"yes Q1"`},
		"the comments were not read": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "accept Q1\naccept Q10")
			i.History = false
		}, []string{"card-unread"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, card := closable(asking()...)
			c.do(w, b, card)
			w.close(card, ada)
			got := strings.Split(codes(Decide(w.Tree, b.ID, fact.Done).Reasons), ",")
			slices.Sort(got)
			slices.Sort(c.codes)
			if !slices.Equal(got, c.codes) {
				t.Errorf("%v, want %v", got, c.codes)
			}
			if d := details(w, b); !strings.Contains(d, c.lines) || c.lines == `"yes Q1"` && strings.Contains(d, `"accept Q10"`) && name != "on the decision issue" && !slices.Contains(c.codes, mixed) && name != "before the card was there" {
				t.Errorf("the message asks for something else than %s: %s", c.lines, d)
			}
			if len(New(w.Tree).OpenHolds(b)) != 3 {
				t.Error("the close settled something")
			}
			x := w.branch()
			y := x.ByID[b.ID]
			x.add(y, fact.Event{Kind: fact.KApproval, At: first(card.States).At, By: writer, Approval: &fact.Approval{Repo: repo, Issue: card.Number, Scope: scopeDelivery, Verdict: fact.Pass, Closed: true}}, writer)
			x.state(y, fact.Done)
			for _, on := range []string{string(fact.KApproval), string(fact.Done)} {
				if !slices.ContainsFunc(Transitions(x.Tree), func(f tree.Finding) bool { return f.Sev == tree.Problem && strings.HasPrefix(f.Key, on) }) {
					t.Errorf("the recorded %s was let through", on)
				}
			}
			z := w.branch()
			z.ByID[b.ID].Holds = nil
			if len(Transitions(z.Tree)) == 0 {
				t.Error("the questions could be taken away")
			}
		})
	}
}

// The line that approves names the list and still answers nothing in it.
func TestTheApprovalLineIsNoTypedAnswer(t *testing.T) {
	w, b, card := closable(asking()...)
	line := "approve x/01 delivery " + tree.HoldsDigest(b.Holds)
	w.comment(card, ada, line)
	refused(t, w, b.ID, fact.Done, noAnswer)
	w.comment(card, ada, "accept Q1\naccept Q10")
	allowed(t, w, b.ID, fact.Done)

	w, b, card = closable(asking()...)
	w.comment(card, ada, "accept Q1\naccept Q10")
	refused(t, w, b.ID, fact.Done, "holds-unruled")
	w.say(b, ada, line) // where nothing shows what is asked
	refused(t, w, b.ID, fact.Done, elsewhere)
}

// An answer is to the question as the card asks it, and not to a later one of the same name.
func TestAnswersEndWithTheirCard(t *testing.T) {
	for name, change := range map[string]func(*world, *tree.Brief){
		"reworded":        func(_ *world, b *tree.Brief) { b.Holds[0].Why = "the log and its key are not kept" },
		"asked otherwise": func(_ *world, b *tree.Brief) { b.Holds[0].Ask = "May the log and the key go?" },
		"delivered again": func(w *world, b *tree.Brief) { w.deliver(b, builder); w.review(b, reviewer); w.pass(b) },
	} {
		t.Run(name, func(t *testing.T) {
			w, b, old := closable(asking()...)
			w.comment(old, ada, "accept Q1\naccept Q10")
			w.close(old, ada)
			change(w, b)
			refused(t, w, b.ID, fact.Done, "card-outdated")
			card := w.card(b)
			w.close(card, ada)
			refused(t, w, b.ID, fact.Done, noAnswer)
			w.comment(old, ada, "accept Q1\naccept Q10")
			refused(t, w, b.ID, fact.Done, noAnswer)
			w.comment(card, ada, "accept Q1\naccept Q10")
			allowed(t, w, b.ID, fact.Done)
		})
	}
}

func TestNoChangeWeakensATypedQuestion(t *testing.T) {
	for name, c := range map[string]struct {
		change func([]tree.Hold) []tree.Hold
		ok     bool
	}{
		"typed dropped":       {func(hs []tree.Hold) []tree.Hold { hs[0].Typed = false; return hs }, false},
		"off the card":        {func(hs []tree.Hold) []tree.Hold { hs[0].OnCard = false; return hs }, false},
		"the item dropped":    {func(hs []tree.Hold) []tree.Hold { return hs[1:] }, false},
		"another id":          {func(hs []tree.Hold) []tree.Hold { hs[0].ID = "Q2"; return hs }, false},
		"another question":    {func(hs []tree.Hold) []tree.Hold { hs[0].Ask = "All good?"; return hs }, false},
		"other words":         {func(hs []tree.Hold) []tree.Hold { hs[0].Why = "a detail"; return hs }, false},
		"another state":       {func(hs []tree.Hold) []tree.Hold { hs[0].State = tree.HoldUnchecked; return hs }, false},
		"typed added":         {func(hs []tree.Hold) []tree.Hold { hs[2].Typed = true; return hs }, true},
		"typed added, no ask": {func(hs []tree.Hold) []tree.Hold { hs[2].Typed, hs[2].Why = true, "less"; return hs }, false},
		"an item added": {func(hs []tree.Hold) []tree.Hold {
			return append(hs, tree.Hold{ID: "Q3", Why: "more", State: tree.HoldOpen, OnCard: true, Typed: true})
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			for _, answers := range []string{"", "accept Q10", "approve x/01 delivery " + tree.HoldsDigest(asking())} {
				w, b, card := closable(asking()...)
				if answers != "" {
					w.comment(card, ada, answers)
				}
				w.close(card, ada)
				x := w.branch()
				x.ByID[b.ID].Holds = c.change(slices.Clone(b.Holds))
				if c.ok {
					clean(t, x)
				} else if len(Transitions(x.Tree)) == 0 {
					t.Errorf("let through after %q", answers)
				}
				if v := Decide(x.Tree, b.ID, fact.Done); v.Result == fact.Pass {
					t.Errorf("done after %q", answers)
				}
			}
		})
	}
}

func TestTwoQuestionsOfOneName(t *testing.T) {
	hs := asking()
	hs[1].ID = "q1"
	w, b, card := closable(hs...)
	w.comment(card, ada, "accept Q1")
	w.close(card, ada)
	refused(t, w, b.ID, fact.Done, "answer-ambiguous")
}

func TestQuestions(t *testing.T) {
	w, b, card := closable(asking()...)
	ids := func(hs []tree.Hold) (out string) {
		for _, h := range hs {
			out += h.ID + " "
		}
		return out
	}
	want := func(open, back string) {
		t.Helper()
		if o, s := New(w.Tree).Questions(b); ids(o) != open || ids(s) != back {
			t.Errorf("open %s, sent back %s; want %s and %s", ids(o), ids(s), open, back)
		}
	}
	want("Q1 Q10 ", "")
	w.comment(card, ada, "accept Q10")
	want("Q1 ", "")
	w.comment(card, ada, "send back Q1 for now")
	want("", "Q1 ")
	refused(t, w, b.ID, fact.Done, sentBack) // though the card is open
	w.comment(card, ada, "accept Q1")
	want("", "")
}

// Who sends a question back once all is done opens nothing: that takes a new brief.
func TestSendBackAfterDone(t *testing.T) {
	w, b, card := closable(asking()...)
	w.comment(card, ada, "accept Q1\naccept Q10")
	w.close(card, ada)
	events, _ := Flip(w.Tree, writer)
	for _, e := range events {
		w.add(b, e, writer)
	}
	w.comment(card, ada, "send back Q1")
	x := w.branch()
	x.brief("02", nil)
	x.ByID[b.ID].Title = "Do it well"
	clean(t, x)
	if b.State.Status != fact.Done {
		t.Error("the brief is not done")
	}
	if events, _ := Flip(w.Tree, writer); len(events) > 0 {
		t.Errorf("moved again: %v", events)
	}
}

// Whatever says yes, a later no or a condition on the card stands against it, and so does a card
// that could not be read. Nobody has to use the exact words to say no.
func TestALaterWordOnTheCardIsHeard(t *testing.T) {
	both := "accept Q1\naccept Q10"
	line := "approve x/01 delivery " + tree.HoldsDigest(asking())
	bob := fact.Actor{Login: "bob-login", UID: 2, Kind: "human"}
	for name, do := range map[string]func(*world, *tree.Issue){
		"hold this": func(w *world, i *tree.Issue) {
			w.comment(i, ada, both+"\n"+line)
			w.comment(i, ada, "Hold this until Monday")
		},
		"no":         func(w *world, i *tree.Issue) { w.comment(i, ada, both+"\n"+line); w.comment(i, bob, "No.") },
		"reject one": func(w *world, i *tree.Issue) { w.comment(i, ada, both+"\n"+line); w.comment(i, ada, "reject Q1") },
		"decline a remark": func(w *world, i *tree.Issue) {
			w.comment(i, ada, both+"\n"+line)
			w.comment(i, bob, "decline N4: measure it")
		},
		"send back one": func(w *world, i *tree.Issue) { w.comment(i, ada, both+"\n"+line); w.comment(i, bob, "send back N4") },
		"send back it all": func(w *world, i *tree.Issue) {
			w.comment(i, ada, both+"\n"+line)
			w.comment(i, bob, "send back, please")
		},
		"another's condition, then the close": func(w *world, i *tree.Issue) {
			w.comment(i, ada, both)
			w.comment(i, bob, "accept N4 only if somebody measured it")
			w.close(i, ada)
		},
		"a condition after the close": func(w *world, i *tree.Issue) {
			w.comment(i, ada, both)
			w.close(i, ada)
			w.comment(i, ada, "accept N4 if the limit holds")
		},
		"a no after the close": func(w *world, i *tree.Issue) {
			w.comment(i, ada, both)
			w.close(i, ada)
			w.comment(i, ada, "decline N4")
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, card := closable(asking()...)
			w.Config.Humans["bob"] = bob
			do(w, card)
			if v := Decide(w.Tree, b.ID, fact.Done); v.Result == fact.Pass {
				t.Error("it was approved all the same")
			}
			w.comment(card, ada, both+"\n"+line)
			allowed(t, w, b.ID, fact.Done)
		})
	}

	for name, forget := range map[string]func(*world, *tree.Issue){
		"history": func(_ *world, i *tree.Issue) { i.History = false },
		"comments": func(w *world, i *tree.Issue) {
			i.Comments, i.History = tree.List[tree.Comment]{}, false
			w.Forge.Missing["comments issue "+strconv.Itoa(i.Number)] = "no answer"
		},
	} {
		for _, hs := range [][]tree.Hold{asking(), asking()[2:]} {
			w, b, card := closable(hs...)
			w.say(b, ada, "approve x/01 delivery "+tree.HoldsDigest(hs))
			w.comment(card, ada, "send back N4")
			forget(w, card)
			if v := Decide(w.Tree, b.ID, fact.Done); v.Result != fact.Unknown {
				t.Errorf("%s of the card unread, %d holds: %s (%s)", name, len(hs), v.Result, codes(v.Reasons))
			}
		}
	}
}
