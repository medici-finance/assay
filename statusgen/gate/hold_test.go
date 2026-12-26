package gate

import (
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// heldWorld has one brief that has earned done in every way but for its hold.
func heldWorld() (*world, *tree.Brief) {
	w := newWorld()
	b := w.brief("01", func(b *tree.Brief) {
		guardedBrief(b)
		b.Holds = []tree.Hold{{Why: "open remarks need a ruling", Ruling: "https://github.com/acme/app/issues/7#issuecomment-1"}}
	})
	w.say(b, ada, "approve x/01 design")
	w.deliver(b, builder)
	w.review(b, reviewer)
	w.state(b, fact.Implemented)
	w.pass(b)
	w.say(b, ada, "approve x/01 delivery")
	return w, b
}

func TestHoldStopsEveryTransition(t *testing.T) {
	w, b := heldWorld()
	for _, to := range []fact.Status{fact.Verified, fact.Done, fact.Withdrawn, fact.Blocked} {
		refused(t, w, b.ID, to, "on-hold")
	}
	if v := Decide(w.Tree, b.ID, fact.Implemented); has(v.Reasons, "on-hold") {
		t.Error("the hold takes back the state the brief had")
	}
	if events, _ := Flip(w.Tree, writer); len(events) > 0 {
		t.Errorf("a held brief was moved: %v", events)
	}
	x := w.branch()
	x.state(x.ByID[b.ID], fact.Verified)
	stopped(t, x, "on-hold")

	b.Holds = nil
	allowed(t, w, b.ID, fact.Verified)
}

// The link of a hold says who asked for it. Whatever the linked comment says, it is not an answer.
func TestTheLinkOfAHoldLiftsNothing(t *testing.T) {
	for _, on := range []string{"issues", "pull"} {
		for _, card := range []bool{false, true} {
			w, b := heldWorld()
			b.Holds = []tree.Hold{{ID: "A5", Why: "ask", State: tree.HoldOpen, OnCard: card, Ruling: "https://github.com/" + repo + "/" + on + "/50#issuecomment-51"}}
			hs := b.Holds
			said := []tree.Comment{{ID: 51, Author: ada, At: w.Now, Body: hs[0].Line() + "\n\napprove x/01 lift-hold " + hs[0].Digest() + "\napprove x/01 delivery " + tree.HoldsDigest(hs)}}
			if on == "pull" {
				w.Forge.PRs[50] = &tree.PR{Number: 50, State: "open", Author: ada, Comments: tree.Read(said...), BodyRead: true}
			} else {
				w.Forge.Issues[50] = &tree.Issue{Number: 50, State: "open", Author: ada, Comments: tree.Read(said...), History: true}
			}
			stays := "on-hold"
			if card {
				stays = "holds-unruled"
			}
			if n := len(New(w.Tree).OpenHolds(b)); n != 1 {
				t.Errorf("%s, on the card %v: %d holds open", on, card, n)
			}
			refused(t, w, b.ID, fact.Done, stays)
			x := w.branch()
			x.ByID[b.ID].Holds = nil
			stopped(t, x, "hold-dropped")
			w.say(b, ada, "approve x/01 lift-hold "+hs[0].Digest()) // the same words where an answer belongs
			x = w.branch()
			x.ByID[b.ID].Holds = nil
			clean(t, x)
		}
	}
}

func TestOnlyAHumanLiftsAHoldAndOnlyThatOne(t *testing.T) {
	_, held := heldWorld()
	lift := "approve x/01 lift-hold " + held.Holds[0].Digest()
	for name, c := range map[string]struct {
		by   fact.Actor
		text string
		code string // "" = lifted
	}{
		"nobody":           {code: "hold-dropped"},
		"the human":        {ada, lift, ""},
		"an app":           {builder, lift, "hold-dropped"},
		"a stranger":       {mallory, lift, "hold-dropped"},
		"another hold":     {ada, "approve x/01 lift-hold 000000000000", "hold-dropped"},
		"no hold named":    {ada, "approve x/01 lift-hold", "hold-dropped"},
		"for the delivery": {ada, "approve x/01 delivery", "hold-dropped"},
		"with a condition": {ada, lift + " if the remarks are closed", "approval-refused"},
	} {
		t.Run(name, func(t *testing.T) {
			w, b := heldWorld()
			if c.text != "" {
				w.say(b, c.by, c.text)
			}
			x := w.branch()
			y := x.ByID[b.ID]
			y.Holds = nil
			if c.code == "" {
				clean(t, x)
				allowed(t, x, b.ID, fact.Verified)
				return
			}
			stopped(t, x, c.code)
			refused(t, x, b.ID, fact.Verified, "on-hold")
		})
	}
	t.Run("reworded", func(t *testing.T) {
		w, b := heldWorld()
		x := w.branch()
		x.ByID[b.ID].Holds = []tree.Hold{{Why: "nothing much"}}
		stopped(t, x, "hold-dropped")
	})
	t.Run("the brief removed", func(t *testing.T) {
		w := newWorld()
		w.brief("02", func(b *tree.Brief) { b.Holds = held.Holds })
		x := w.branch()
		x.Streams[0].Briefs, x.ByID = nil, map[fact.ID]*tree.Brief{}
		stopped(t, x, "drop")
	})
}

// carded has earned done but for two remarks the sign-off card must rule on. say posts the
// human's answer on a card that shows body.
func carded() (*world, *tree.Brief, func(*world, fact.Actor, string, ...tree.Hold)) {
	w := newWorld()
	b := w.brief("01", func(b *tree.Brief) {
		guardedBrief(b)
		b.DecisionIssue = 7
		b.Holds = []tree.Hold{
			{ID: "A5", Ask: "May the log go?", Why: "the log is\n  not kept", State: tree.HoldOpen, OnCard: true},
			{ID: "N4", Why: "the limit was not measured", State: tree.HoldUnchecked, OnCard: true}}
	})
	w.say(b, ada, "approve x/01 design")
	w.state(b, fact.InProgress)
	w.deliver(b, builder)
	w.review(b, reviewer)
	w.state(b, fact.Implemented)
	w.pass(b)
	return w, b, func(w *world, by fact.Actor, text string, shown ...tree.Hold) {
		body := "Please rule.\n\n"
		for _, h := range shown {
			body += h.Line() + "\n"
		}
		body += "\n<details>\n\n"
		for _, h := range shown {
			body += h.Quote() + "\n"
		}
		body += "\n</details>\n"
		w.Forge.Issues[7].Body, w.Forge.Issues[7].History = strings.ReplaceAll(body, "\n", "\r\n"), true
		w.say(b, by, text)
	}
}

func TestSignOffRulesOnTheHoldsOfItsCard(t *testing.T) {
	w, b, say := carded()
	open := func(n int) {
		t.Helper()
		if hs := New(w.Tree).OpenHolds(b); len(hs) != n {
			t.Errorf("%d holds open, want %d: %v", len(hs), n, hs)
		}
	}
	open(2)
	allowed(t, w, b.ID, fact.Implemented) // the card is only raised once there is something to sign
	for _, to := range []fact.Status{fact.Verified, fact.Done, fact.Withdrawn, fact.Blocked} {
		refused(t, w, b.ID, to, "holds-unruled")
	}
	line := "approve x/01 delivery " + tree.HoldsDigest(b.Holds)
	slices.Reverse(b.Holds)
	say(w, ada, line, b.Holds...)
	open(0)
	allowed(t, w, b.ID, fact.Done)
	events, _ := Flip(w.Tree, writer)
	x := w.branch()
	for _, e := range events {
		x.add(x.ByID[b.ID], e, writer)
	}
	clean(t, x)
	if x.ByID[b.ID].State.Status != fact.Done {
		t.Errorf("the signed brief did not finish: %v", events)
	}
	x = w.branch()
	x.ByID[b.ID].Holds = nil // the ruling settled them, so taking them off is tidying up
	clean(t, x)
	allowed(t, x, b.ID, fact.Done)

	b.Holds = append(b.Holds, tree.Hold{Why: "ask the owner first", State: tree.HoldOpen})
	open(1)
	refused(t, w, b.ID, fact.Done, "on-hold")
}

func TestNoWayRoundTheHoldsOnACard(t *testing.T) {
	_, held, _ := carded()
	hs := held.Holds
	line := "approve x/01 delivery " + tree.HoldsDigest(hs)
	plain := func(w *world, say func(*world, fact.Actor, string, ...tree.Hold)) { say(w, ada, line, hs...) }
	type cardSay = func(*world, fact.Actor, string, ...tree.Hold)
	for name, c := range map[string]struct {
		answer func(*world, cardSay)
		change func(*world, *tree.Brief) // the pull request that signs it off
		code   string
	}{
		"the card lacks a remark": {func(w *world, say cardSay) { say(w, ada, line, hs[0]) }, nil, "card-incomplete"},
		"the card has another wording": {func(w *world, say cardSay) {
			say(w, ada, line, hs[0], tree.Hold{ID: "N4", Why: "a limit", State: hs[1].State})
		}, nil, "card-incomplete"},
		"the card lacks the question": {func(w *world, say cardSay) {
			say(w, ada, line, tree.Hold{ID: "A5", Why: hs[0].Why, State: hs[0].State}, hs[1])
		}, nil, "card-incomplete"},
		"the card asks something else": {func(w *world, say cardSay) {
			say(w, ada, line, tree.Hold{ID: "A5", Ask: "All good?", Why: hs[0].Why, State: hs[0].State}, hs[1])
		}, nil, "card-incomplete"},
		"the card has the question and no quote": {func(w *world, say cardSay) {
			say(w, ada, line, hs...)
			w.Forge.Issues[7].Body = hs[0].Line() + "\n" + hs[1].Line() + "\n"
		}, nil, "card-incomplete"},
		"the card has the quote for another question": {func(w *world, say cardSay) {
			say(w, ada, line, hs...)
			w.Forge.Issues[7].Body = hs[0].Line() + "\n" + hs[1].Line() + "\n" + strings.Replace(hs[0].Quote(), "A5", "N4", 1) + "\n"
		}, nil, "card-incomplete"},
		"the question is reworded": {plain, func(_ *world, b *tree.Brief) {
			b.Holds = []tree.Hold{{ID: "A5", Ask: "All good?", Why: hs[0].Why, State: hs[0].State, OnCard: true}, hs[1]}
		}, "holds-unruled"},
		"the question is dropped": {plain, func(_ *world, b *tree.Brief) {
			b.Holds = []tree.Hold{{ID: "A5", Why: hs[0].Why, State: hs[0].State, OnCard: true}, hs[1]}
		}, "holds-unruled"},
		"the card calls it settled": {func(w *world, say cardSay) {
			say(w, ada, line, tree.Hold{ID: "A5", Why: hs[0].Why, Ask: hs[0].Ask, State: "closed"}, hs[1])
		}, nil, "card-incomplete"},
		"the card hides a remark": {func(w *world, say cardSay) {
			say(w, ada, line, hs[0])
			w.Forge.Issues[7].Body += "<!--\n" + hs[1].Line() + "\n-->\n"
		}, nil, "card-incomplete"},
		"the card folds a remark away": {func(w *world, say cardSay) {
			say(w, ada, line, hs[0])
			w.Forge.Issues[7].Body += "<Details><summary>more</summary>\n\n" + hs[1].Line() + "\n\n</details>\n"
		}, nil, "card-incomplete"},
		"the card was mended afterwards": {func(w *world, say cardSay) {
			say(w, ada, line, hs...)
			w.Forge.Issues[7].BodyEdited = w.Now
		}, nil, "card-edited"},
		"the card folds the question away": {func(w *world, say cardSay) {
			say(w, ada, line, hs...)
			w.Forge.Issues[7].Body = "<details>\n" + w.Forge.Issues[7].Body
		}, nil, "card-incomplete"},
		"nobody knows if the card was edited": {func(w *world, say cardSay) {
			say(w, ada, line, hs...)
			w.Forge.Issues[7].History = false
		}, nil, "card-unread"},
		"the approval names no list":            {func(w *world, say cardSay) { say(w, ada, "approve x/01 delivery", hs...) }, nil, "holds-unruled"},
		"the approval names a shorter list":     {func(w *world, say cardSay) { say(w, ada, "approve x/01 delivery "+tree.HoldsDigest(hs[:1]), hs...) }, nil, "holds-unruled"},
		"the approval names one hold":           {func(w *world, say cardSay) { say(w, ada, "approve x/01 delivery "+hs[0].Digest(), hs...) }, nil, "holds-unruled"},
		"the approval has a condition":          {func(w *world, say cardSay) { say(w, ada, line+" once A5 is fixed", hs...) }, nil, "approval-refused"},
		"the design was approved with the list": {func(w *world, say cardSay) { say(w, ada, strings.Replace(line, "delivery", "design", 1), hs...) }, nil, "holds-unruled"},
		"an app answers":                        {func(w *world, say cardSay) { say(w, builder, line, hs...) }, nil, "holds-unruled"},
		"a stranger answers":                    {func(w *world, say cardSay) { say(w, mallory, line, hs...) }, nil, "holds-unruled"},
		"an app closes the card": {func(w *world, say cardSay) {
			say(w, builder, "closing", hs...)
			w.Forge.Issues[7].State, w.Forge.Issues[7].Closed = "closed", w.Now
		}, nil, "holds-unruled"},
		"the human took it back": {func(w *world, say cardSay) { plain(w, say); say(w, ada, "hold x/01", hs...) }, nil, "approval-refused"},
		"a remark is removed": {func(w *world, say cardSay) { say(w, ada, "approve x/01 delivery "+tree.HoldsDigest(hs[:1]), hs[0]) },
			func(_ *world, b *tree.Brief) { b.Holds = hs[:1:1] }, "holds-unruled"},
		"all remarks are removed": {func(w *world, say cardSay) { say(w, ada, "approve x/01 delivery") },
			func(_ *world, b *tree.Brief) { b.Holds = nil }, "holds-unruled"},
		"a remark is reworded": {plain, func(_ *world, b *tree.Brief) {
			b.Holds = []tree.Hold{hs[0], {ID: "N4", Why: "a limit", State: hs[1].State, OnCard: true}}
		}, "holds-unruled"},
		"a remark changes its state": {plain, func(_ *world, b *tree.Brief) {
			b.Holds = []tree.Hold{hs[0], {ID: "N4", Why: hs[1].Why, State: tree.HoldOpen, OnCard: true}}
		}, "holds-unruled"},
		"a remark is added": {plain, func(_ *world, b *tree.Brief) {
			b.Holds = append(slices.Clone(hs), tree.Hold{ID: "N5", Why: "more", OnCard: true})
		}, "holds-unruled"},
		"a remark is taken off the card": {plain, func(_ *world, b *tree.Brief) {
			b.Holds = []tree.Hold{hs[0], {ID: "N4", Why: hs[1].Why, State: hs[1].State}}
		}, "on-hold"},
		"the brief moves to another number": {func(w *world, say cardSay) { say(w, ada, "approve x/01 delivery") }, func(w *world, b *tree.Brief) {
			delete(w.ByID, b.ID)
			b.ID, b.Holds = "x/99", nil
			w.ByID[b.ID] = b
		}, "hold-dropped"},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, say := carded()
			c.answer(w, say)
			x := w.branch()
			y := x.ByID[b.ID]
			if c.change != nil {
				c.change(x, y)
			} else {
				refused(t, w, b.ID, fact.Verified, c.code)
				refused(t, w, b.ID, fact.Done, c.code)
			}
			// Taking away what was ruled on is stopped too, but it opens nothing again.
			if len(New(x.Tree).OpenHolds(y)) == 0 && c.code != "hold-dropped" {
				t.Error("nothing is reported as open")
			}
			x.state(y, fact.Done)
			stopped(t, x, c.code)
		})
	}
}

// The question must stand open on the card, and its full text where one click shows it.
func TestTheTextOfAHoldCanBeSeen(t *testing.T) {
	_, held, _ := carded()
	hs := held.Holds
	line, quote := hs[0].Line(), hs[0].Quote()
	top := line + "\n" + hs[1].Line() + "\n\n"
	fold := func(s string) string { return "<details>\n<summary>More</summary>\n\n" + s + "\n\n</details>\n" }
	for name, c := range map[string]struct {
		body string
		ok   bool
	}{
		"open":                             {top + quote + "\n", true},
		"in a fold":                        {top + fold(quote), true},
		"in the second fold":               {top + fold("Links") + fold(quote), true},
		"quote in a comment":               {top + fold("<!--\n"+quote+"\n-->"), false},
		"quote in a second comment":        {top + "<!-- a --> <!--\n" + quote + "\n-->\n", false},
		"quote in a comment after another": {top + "<!--\na --> <!--\n" + quote + "\n-->\n", false},
		"quote in an attribute":            {top + fold("<p title=\"\n"+quote+"\n\">"), false},
		"quote in one of an end tag":       {top + fold("</p title=\"\n"+quote+"\n\">"), false},
		"quote in one of the fold":         {top + "<details title=\"\n" + quote + "\n\">\n</details>\n", false},
		"quote in one of the summary":      {top + "<details>\n<summary title=\"\n" + quote + "\n\">More</summary>\n</details>\n", false},
		"quote in a tag that is not shown": {top + fold("<template>\n\n"+quote+"\n\n</template>"), false},
		"quote in a link target":           {top + fold("[log](https://example.com \""+quote+"\")"), false},
		"quote in a link definition":       {top + fold("[log]: https://example.com \""+quote+"\""), false},
		"quote in the text of an image":    {top + fold("!["+quote+"](https://example.com/a.png)"), false},
		"line in a fold":                   {hs[1].Line() + "\n\n" + fold(line+"\n"+quote), false},
		"line in a comment":                {hs[1].Line() + "\n<!-- a --> <!--\n" + line + "\n-->\n" + quote + "\n", false},
		"line in an attribute":             {"<p title=\"\n" + line + "\n\">\n\n" + hs[1].Line() + "\n" + quote + "\n", false},
		"line in one of an end tag":        {"</p title=\"\n" + line + "\n\">\n\n" + hs[1].Line() + "\n" + quote + "\n", false},
		"line in a link target":            {hs[1].Line() + "\n\n[log](https://example.com \"" + line + "\")\n\n" + quote + "\n", false},
		"line in the text of an image":     {hs[1].Line() + "\n\n![" + line + "](https://example.com/a.png)\n\n" + quote + "\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, say := carded()
			say(w, ada, "approve x/01 delivery "+tree.HoldsDigest(hs), hs...)
			w.Forge.Issues[7].Body = c.body
			if c.ok {
				allowed(t, w, b.ID, fact.Done)
			} else {
				refused(t, w, b.ID, fact.Done, "card-incomplete")
			}
		})
	}
}

// A dollar sign in a question brings a tag along that hides nothing; no other tag passes with it.
func TestAQuestionMayNameAPrice(t *testing.T) {
	for name, c := range map[string]struct {
		spoil func(string) string
		ok    bool
	}{
		"as the card writes it": {func(s string) string { return s }, true},
		"a tag of another kind": {func(s string) string { return strings.Replace(s, "<span>", "<span hidden>", 1) + "\n" + s }, false},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, say := carded()
			hs := w.ByID[b.ID].Holds
			hs[0].Ask, hs[0].Why = "Is $5 or $6 fine?", "it costs $5"
			say(w, ada, "approve x/01 delivery "+tree.HoldsDigest(hs), hs...)
			w.Forge.Issues[7].Body = c.spoil(hs[0].Line() + "\n" + hs[1].Line() + "\n\n" + hs[0].Quote() + "\n" + hs[1].Quote() + "\n")
			if c.ok {
				allowed(t, w, b.ID, fact.Done)
			} else {
				refused(t, w, b.ID, fact.Done, "card-incomplete")
			}
		})
	}
}

// A hold that is moved onto the card is ruled on by the card only after a human let it move.
func TestAHoldGoesOnTheCardByAHumanOnly(t *testing.T) {
	w, b, _ := carded()
	off := tree.Hold{ID: "A5", Why: "ask first", State: tree.HoldOpen}
	b.Holds = []tree.Hold{off}
	move := func() *world {
		x := w.branch()
		on := off
		on.OnCard = true
		x.ByID[b.ID].Holds = []tree.Hold{on}
		return x
	}
	x := move()
	stopped(t, x, "hold-dropped")
	refused(t, x, b.ID, fact.Verified, "on-hold")
	w.say(b, ada, "approve x/01 lift-hold "+off.Digest())
	clean(t, move())
}

// Only the approval that named a hold settles its removal.
func TestTidyingUpNeedsTheRulingOnThatHold(t *testing.T) {
	_, held, _ := carded()
	hs := held.Holds
	line := "approve x/01 delivery " + tree.HoldsDigest(hs)
	type cardSay = func(*world, fact.Actor, string, ...tree.Hold)
	for name, c := range map[string]struct {
		do func(*world, *tree.Brief, cardSay)
		ok bool
	}{
		"ruled on":          {func(w *world, _ *tree.Brief, say cardSay) { say(w, ada, line, hs...) }, true},
		"nobody ruled":      {func(*world, *tree.Brief, cardSay) {}, false},
		"software ruled":    {func(w *world, _ *tree.Brief, say cardSay) { say(w, builder, line, hs...) }, false},
		"only the delivery": {func(w *world, _ *tree.Brief, say cardSay) { say(w, ada, "approve x/01 delivery", hs...) }, false},
		"a shorter list": {func(w *world, _ *tree.Brief, say cardSay) {
			say(w, ada, "approve x/01 delivery "+tree.HoldsDigest(hs[:1]), hs...)
		}, false},
		"the card lacked one": {func(w *world, _ *tree.Brief, say cardSay) { say(w, ada, line, hs[0]) }, false},
		"taken back": {func(w *world, _ *tree.Brief, say cardSay) {
			say(w, ada, line, hs...)
			say(w, ada, "reject x/01", hs...)
		}, false},
		"delivered again since": {func(w *world, b *tree.Brief, say cardSay) { say(w, ada, line, hs...); w.deliver(b, builder) }, false},
		"one more came after it": {func(w *world, b *tree.Brief, say cardSay) {
			say(w, ada, line, hs...)
			b.Holds = append(slices.Clone(b.Holds), tree.Hold{ID: "N9", Why: "new", State: tree.HoldOpen, OnCard: true})
		}, false},
		"it is not for the card": {func(w *world, b *tree.Brief, say cardSay) {
			say(w, ada, line, hs...)
			b.Holds = append(slices.Clone(b.Holds), tree.Hold{ID: "N9", Why: "new", State: tree.HoldOpen})
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, say := carded()
			c.do(w, b, say)
			x := w.branch()
			x.ByID[b.ID].Holds = nil
			if c.ok {
				clean(t, x)
				return
			}
			if fs := Transitions(x.Tree); len(fs) == 0 {
				t.Error("a hold nobody ruled on was taken away")
			}
		})
	}
}

// A delivery that was only reported blocks what came before it until a human says it never happened.
func TestOnlyAHumanClearsAReportedDelivery(t *testing.T) {
	build := func(f func(*world, *tree.Brief, string)) (*world, *tree.Brief) {
		w := newWorld()
		b := w.brief("01", func(b *tree.Brief) { guardedBrief(b); b.DecisionIssue = 7 })
		w.say(b, ada, "approve x/01 design")
		w.deliver(b, builder)
		w.review(b, reviewer)
		w.state(b, fact.Implemented)
		w.pass(b)
		w.say(b, ada, "approve x/01 delivery")
		e := w.add(b, fact.Event{Kind: fact.KDelivery, Basis: fact.Inferred, At: w.at(500), Delivery: &fact.Delivery{Repo: repo, PR: 900}}, writer)
		for _, n := range []int{900, 901} {
			w.Forge.PRs[n] = &tree.PR{Number: n, Comments: tree.Read[tree.Comment]()}
		}
		if f != nil {
			f(w, b, "approve x/01 lift-hold "+recordDigest(e))
		}
		w.fold()
		return w, b
	}
	w, b := build(nil)
	refused(t, w, b.ID, fact.Done, "approval-too-early")
	refused(t, w, b.ID, fact.Verified, "delivery-unknown")
	w, b = build(func(w *world, b *tree.Brief, line string) { w.say(b, ada, line) })
	allowed(t, w, b.ID, fact.Verified)
	allowed(t, w, b.ID, fact.Done)
	if !New(w.Tree).isDelivered(b) {
		t.Error("the checks may change again")
	}

	other := func(change func(*fact.Event)) func(*world, *tree.Brief, string) {
		return func(w *world, b *tree.Brief, line string) {
			w.say(b, ada, line)
			change(&b.Events[len(b.Events)-1])
		}
	}
	for name, f := range map[string]func(*world, *tree.Brief, string){
		"software":         func(w *world, b *tree.Brief, line string) { w.say(b, builder, line) },
		"a stranger":       func(w *world, b *tree.Brief, line string) { w.say(b, mallory, line) },
		"no name":          func(w *world, b *tree.Brief, line string) { w.say(b, ada, "approve x/01 lift-hold") },
		"another name":     func(w *world, b *tree.Brief, line string) { w.say(b, ada, "approve x/01 lift-hold "+hash(1)[:32]) },
		"with a condition": func(w *world, b *tree.Brief, line string) { w.say(b, ada, line+" if nobody objects") },
		"of another brief": func(w *world, b *tree.Brief, line string) { w.say(b, ada, strings.Replace(line, "x/01", "x/02", 1)) },
		"for another act": func(w *world, b *tree.Brief, line string) {
			w.say(b, ada, strings.Replace(line, "lift-hold", "check-change", 1))
		},
		"taken back":         func(w *world, b *tree.Brief, line string) { w.say(b, ada, line); w.say(b, ada, "hold x/01 lift-hold") },
		"edited":             func(w *world, b *tree.Brief, line string) { w.say(b, ada, line).Edited = true },
		"not the same date":  other(func(e *fact.Event) { e.At = w.at(501) }),
		"not the same pull":  other(func(e *fact.Event) { e.Delivery = &fact.Delivery{Repo: repo, PR: 901} }),
		"not the same words": other(func(e *fact.Event) { e.Note = "again" }),
	} {
		t.Run(name, func(t *testing.T) {
			w, b := build(f)
			refused(t, w, b.ID, fact.Done, map[bool]string{true: "approval-refused", false: "approval-too-early"}[name == "taken back"])
		})
	}
	t.Run("a proven delivery is no report", func(t *testing.T) {
		w, b := build(func(w *world, b *tree.Brief, _ string) {
			for i := range b.Events {
				if e := &b.Events[i]; e.Kind == fact.KDelivery && e.Basis == fact.Recorded {
					w.say(b, ada, "approve x/01 lift-hold "+recordDigest(e))
				}
			}
			b.Events = b.Events[:len(b.Events)-1]
			w.fold()
			w.deliver(b, builder)
		})
		refused(t, w, b.ID, fact.Done, "approval-too-early")
	})
}
