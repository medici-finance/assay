package gate

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// closable is a finished brief whose only missing thing is the human's yes, with its real card.
func closable(holds ...tree.Hold) (*world, *tree.Brief, *tree.Issue) {
	w := newWorld()
	w.Config.Bots["board-writer"], w.Config.HomeRepo = writer, repo
	text := map[string]string{}
	w.ReadBy(func(p string) ([]byte, error) {
		if s, ok := text[p]; ok {
			return []byte(s), nil
		}
		return nil, fs.ErrNotExist
	})
	b := w.brief("01", func(b *tree.Brief) {
		guardedBrief(b)
		b.Name, b.Title, b.DecisionIssue, b.Holds = "x/01", "Do it", 7, holds
	})
	text[b.Path] = "---\nbrief: x/01\n---\n# Do it\n\n## Verify\n\nas said\n"
	w.push(builder, b.Path)
	w.say(b, ada, "approve x/01 design")
	w.state(b, fact.InProgress)
	w.deliver(b, builder)
	w.review(b, reviewer)
	w.state(b, fact.Implemented)
	w.pass(b)
	return w, b, w.card(b)
}

// card raises the sign-off card that is due.
func (w *world) card(b *tree.Brief) *tree.Issue {
	i := slices.IndexFunc(cards.Plan(w.Tree, cards.Acceptance, "", New(w.Tree)), func(c cards.Card) bool { return c.Brief == b.Name })
	if i < 0 {
		panic("no card is due")
	}
	w.n++
	n := 200 + w.n
	w.Forge.Issues[n] = &tree.Issue{Number: n, Body: cards.Plan(w.Tree, cards.Acceptance, "", New(w.Tree))[i].Body, State: "open", Author: writer, Created: w.at(w.n),
		Comments: tree.Read[tree.Comment](), States: tree.Read[tree.StateEvent](), History: true}
	return w.Forge.Issues[n]
}

func (w *world) close(i *tree.Issue, by fact.Actor) *tree.StateEvent {
	w.n++
	i.State = "closed"
	i.States.Add(tree.StateEvent{Closed: true, By: by, At: w.at(w.n), Reason: "completed", Via: tree.ByHand})
	return last(i.States)
}

func (w *world) reopen(i *tree.Issue, by fact.Actor) {
	w.n++
	i.State = "open"
	i.States.Add(tree.StateEvent{By: by, At: w.at(w.n)})
}

func (w *world) comment(i *tree.Issue, by fact.Actor, body string) *tree.Comment {
	w.n++
	i.Comments.Add(tree.Comment{ID: int64(5000 + w.n), Author: by, Body: body, At: w.at(w.n)})
	return last(i.Comments)
}

func remarks() []tree.Hold {
	return []tree.Hold{{ID: "A5", Ask: "May the log go?", Why: "the log is <b>not</b> kept", State: tree.HoldOpen, OnCard: true},
		{ID: "N4", Why: "the limit was not measured", State: tree.HoldUnchecked, OnCard: true}}
}

func TestClosingTheCardApprovesTheDelivery(t *testing.T) {
	for name, hs := range map[string][]tree.Hold{"no remarks": nil, "with remarks": remarks()} {
		t.Run(name, func(t *testing.T) {
			w, b, card := closable(hs...)
			code := "needs-human"
			if hs != nil {
				code = "holds-unruled"
			}
			refused(t, w, b.ID, fact.Done, code)
			w.close(card, ada)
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
				t.Errorf("the closed card did not finish the brief: %v", events)
			}
			if !slices.ContainsFunc(events, func(e fact.Event) bool {
				return e.Approval != nil && *e.Approval == fact.Approval{Repo: repo, Issue: card.Number, Scope: scopeDelivery, Verdict: fact.Pass, Closed: true}
			}) {
				t.Errorf("the close is not on record: %v", events)
			}
			y := x.branch()
			y.ByID[b.ID].Holds = nil
			clean(t, y)
		})
	}
}

// The scheduled job records what a person signed off, and closes nothing by itself.
func TestSignedLeavesTheRestAlone(t *testing.T) {
	w, b, card := closable()
	m := w.brief("02", nil)
	w.deliver(m, builder)
	w.review(m, reviewer)
	w.state(m, fact.Implemented)
	w.pass(m)
	allowed(t, w, m.ID, fact.Verified)
	if evs, skips := Signed(w.Tree, writer); len(evs)+len(skips) != 0 {
		t.Errorf("nobody signed anything: %v, %v", evs, skips)
	}
	w.close(card, ada)
	evs, skips := Signed(w.Tree, writer)
	if len(evs) == 0 || evs[len(evs)-1].State == nil || evs[len(evs)-1].State.To != fact.Done || len(skips) != 0 ||
		slices.ContainsFunc(evs, func(e fact.Event) bool { return e.Brief != b.ID }) {
		t.Errorf("after the close: %v, %v", evs, skips)
	}
	w.comment(card, ada, "Only if A5 is fixed.")
	evs, skips = Signed(w.Tree, writer)
	if slices.ContainsFunc(evs, func(e fact.Event) bool { return e.State == nil || e.State.To == fact.Done }) || len(skips) != 1 || skips[0].Brief != b.ID || !has(skips[0].Verdict.Reasons, "card-remarked") {
		t.Errorf("after a remark: %v, %v", evs, skips)
	}
}

// A person who acted hears of it, although it counts for nothing.
func TestWhatAPersonDidIsAnswered(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(*world, *tree.Brief, *tree.Issue)
		code string // in the log of the job, "" for nothing
		open bool   // the board still asks for a close
	}{
		"nothing": {func(*world, *tree.Brief, *tree.Issue) {}, "", true},
		"a yes with a condition": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "approve x/01 delivery\nonce the docs are in")
		}, "comment-unclear", true},
		"a yes that was edited": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "approve x/01 delivery").Edited = true
		}, "comment-edited", true},
		"an internal yes": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "approve x/01 delivery").Internal = true
		}, "comment-internal", true},
		"a yes before the work": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "approve x/01 delivery").At = w.Now.Add(-1000 * time.Hour)
		}, "approval-too-early", true},
		"an edited yes of a stranger": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, fact.Actor{Login: "eve-login", UID: 666, Kind: "human"}, "approve x/01 delivery").Edited = true
		}, "", true},
		"a close that refuses": {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, ada).Reason = "not_planned" }, "approval-refused", false},
		"an older card":        {func(w *world, b *tree.Brief, i *tree.Issue) { w.card(b); w.close(i, ada) }, "card-outdated", true},
		"an older card, before there was another": {func(w *world, b *tree.Brief, i *tree.Issue) {
			w.close(i, ada)
			i.State = "open" // or no other card would be due
			w.card(b)
			i.State = "closed"
		}, "", true},
	} {
		w, b, card := closable()
		c.do(w, b, card)
		evs, skips := Signed(w.Tree, writer)
		if len(evs) != 0 || len(skips) != min(1, len(c.code)) || c.code != "" && (!has(skips[0].Verdict.Reasons, c.code) || skips[0].Verdict.Result == fact.Unknown) {
			t.Errorf("%s: %v, %v", name, evs, skips)
		}
		if got := New(w.Tree).YesFinishes(b); got != c.open {
			t.Errorf("%s: a yes would finish it: %v", name, got)
		}
	}
}

// Who closes the card may have talked on it before: the close is the later act.
func TestTheCloserMayComment(t *testing.T) {
	w, b, card := closable(remarks()...)
	w.comment(card, ada, "I read the log. No findings; hold x/02 is another matter.\n\n> Hold this?")
	early := w.comment(card, ada, "hold x/02 for now")
	early.Edited, early.EditedAt = true, early.At.Add(time.Second)
	c := *w.close(card, ada)
	w.comment(card, ada, "and closed").At = c.At
	allowed(t, w, b.ID, fact.Done)
	w.comment(card, ada, "Only if A5 is fixed.")
	refused(t, w, b.ID, fact.Done, "card-remarked")
}

func TestATypedLineOnTheCardCounts(t *testing.T) {
	w, b, card := closable(remarks()...)
	line := "approve x/01 delivery " + tree.HoldsDigest(b.Holds)
	w.comment(card, ada, "Fine by me.\n\n"+line)
	refused(t, w, b.ID, fact.Done, "comment-unclear")
	w.comment(card, ada, line)
	allowed(t, w, b.ID, fact.Done)
	w.say(b, ada, "hold x/01 delivery")
	refused(t, w, b.ID, fact.Done, "approval-refused")
}

func TestACloseThatDoesNotCount(t *testing.T) {
	bot := fact.Actor{Login: "helper", UID: 77, Kind: "app"}
	last := func(i *tree.Issue) *tree.StateEvent { return last(i.States) }
	for name, c := range map[string]struct {
		do   func(*world, *tree.Brief, *tree.Issue)
		code string
	}{
		"a bot closes":        {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, bot) }, "not-human"},
		"the card app closes": {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, writer) }, "not-human"},
		"a stranger closes":   {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, mallory) }, "not-mapped"},
		"a stranger with the same name": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.close(i, fact.Actor{Login: "ada-login", UID: 6, Kind: "human"})
		}, "not-mapped"},
		"no id for the closer": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.close(i, fact.Actor{Login: "ada-login", Kind: "human"})
		}, "author-unknown"},
		"no kind for the closer": {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, fact.Actor{Login: "ada-login", UID: 1}) }, "author-unknown"},
		"software for the human": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.close(i, fact.Actor{Login: "ada-login", UID: 1, Kind: "human", For: "tool"})
		}, "not-human"},
		"the human has no id on file": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.Config.Humans["ada"] = fact.Actor{Login: "ada-login", Kind: "human"}
			w.close(i, ada)
		}, "human-unpinned"},
		"the body was edited before": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			i.BodyEdited = w.at(w.n)
			w.close(i, ada)
		}, "card-edited"},
		"the body was edited and reads otherwise": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			i.Body, i.BodyEdited = strings.Replace(i.Body, "not measured", "measured", 1), w.at(w.n)
			w.close(i, ada)
		}, "card-outdated"},
		"nobody knows if it was edited":             {func(w *world, _ *tree.Brief, i *tree.Issue) { i.History = false; w.close(i, ada) }, "card-unread"},
		"someone else opened it with a copied text": {func(w *world, _ *tree.Brief, i *tree.Issue) { i.Author = mallory; w.close(i, ada) }, "holds-unruled"},
		"a workflow of a branch opened it":          {func(w *world, _ *tree.Brief, i *tree.Issue) { i.Author = bot; w.close(i, ada) }, "holds-unruled"},
		"nobody knows who opened it":                {func(w *world, _ *tree.Brief, i *tree.Issue) { i.Author.UID = 0; w.close(i, ada) }, "card-unread"},
		"the card app has no id on file": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.Config.Bots["board-writer"] = fact.Actor{Login: writer.Login, Kind: "app"}
			w.close(i, ada)
		}, "card-app-unknown"},
		"the marker is further down": {func(w *world, _ *tree.Brief, i *tree.Issue) { i.Body = "Please close.\n\n" + i.Body; w.close(i, ada) }, "holds-unruled"},
		"the card is for another brief": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			i.Body = strings.Replace(i.Body, "verify-gate: x/01", "verify-gate: x/02", 1)
			w.close(i, ada)
		}, "holds-unruled"},
		"closed, and reopened by the workflow":   {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, ada); w.reopen(i, writer) }, "holds-unruled"},
		"reopened, then closed by a bot":         {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, ada); w.reopen(i, writer); w.close(i, bot) }, "not-human"},
		"the forge says closed, the log open":    {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, ada); w.reopen(i, writer); i.State = "closed" }, "card-unread"},
		"the log was not read":                   {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, ada); i.States = tree.List[tree.StateEvent]{} }, "card-unread"},
		"the cards were not listed":              {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, ada); w.Forge.Missing["cards"] = "refused" }, "card-unread"},
		"a merge that names the card closed it":  {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, ada).Via = "change" }, "closed-by-merge"},
		"a commit that names the card closed it": {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, ada).Via = "commit" }, "closed-by-merge"},
		"nobody knows what closed it":            {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, ada); last(i).Via = "" }, "close-unexplained"},
		"closed as not planned":                  {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, ada).Reason = "not_planned" }, "approval-refused"},
		"closed as a duplicate":                  {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, ada).Reason = "duplicate" }, "approval-refused"},
		"closed with a condition": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.close(i, ada)
			w.comment(i, ada, "Only once A5 is fixed.")
		}, "card-remarked"},
		"closed over a no": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "No, this is not good enough.").Edited = true
			w.close(i, ada)
		}, "card-remarked"},
		"a comment edited after the close": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			c := w.comment(i, ada, "Fine, once the docs are in.")
			c.Edited, c.EditedAt = true, w.close(i, ada).At.Add(time.Minute)
		}, "card-remarked"},
		"a comment edited in the second of the close": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			c := w.comment(i, ada, "Fine, once the docs are in.")
			c.Edited, c.EditedAt = true, w.close(i, ada).At
		}, "card-remarked"},
		"a comment edited at an unknown time": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "Fine, once the docs are in.").Edited = true
			w.close(i, ada)
		}, "card-unread"},
		"closed over a hold": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "Fine so far.\n\n**Hold** this until Monday.")
			w.close(i, ada)
		}, "card-remarked"},
		"declined, and closed": {func(w *world, _ *tree.Brief, i *tree.Issue) { w.comment(i, ada, "Declined"); w.close(i, ada) }, "card-remarked"},
		"declined by name, and closed": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "decline x/01 delivery")
			w.close(i, ada)
		}, "approval-refused"},
		"sent back, and closed": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "send back, it is slow")
			w.close(i, ada)
		}, "card-remarked"},
		"one that is not there is sent back": {func(w *world, _ *tree.Brief, i *tree.Issue) { w.comment(i, ada, "send back A9"); w.close(i, ada) }, "card-remarked"},
		"a question sent back, and closed":   {func(w *world, _ *tree.Brief, i *tree.Issue) { w.comment(i, ada, "send back N4"); w.close(i, ada) }, sentBack},
		"another person has a question": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.Config.Humans["bob"] = fact.Actor{Login: "bob-login", UID: 2, Kind: "human"}
			w.comment(i, w.Config.Humans["bob"], "Did anybody measure it?")
			w.close(i, ada)
		}, "card-remarked"},
		"a comment by who knows whom": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, fact.Actor{Login: "ghost"}, "No.")
			w.close(i, ada)
		}, "author-unknown"},
		"held on the decision issue":       {func(w *world, b *tree.Brief, i *tree.Issue) { w.say(b, ada, "hold x/01"); w.close(i, ada) }, "approval-refused"},
		"taken back on the decision issue": {func(w *world, b *tree.Brief, i *tree.Issue) { w.close(i, ada); w.say(b, ada, "reject x/01 delivery") }, "approval-refused"},
		"closed before the last delivery": {func(w *world, b *tree.Brief, i *tree.Issue) {
			w.close(i, ada)
			w.deliver(b, builder)
			w.review(b, reviewer)
			w.pass(b)
		}, "card-outdated"},
		"closed before a delivery nobody recorded in the card": {func(w *world, b *tree.Brief, i *tree.Issue) {
			w.close(i, ada).At = b.Events[1].At.Add(-time.Hour)
		}, "approval-too-early"},
		"a delivery is reported since": {func(w *world, b *tree.Brief, i *tree.Issue) {
			w.close(i, ada)
			w.add(b, fact.Event{Kind: fact.KDelivery, Basis: fact.Inferred, Delivery: &fact.Delivery{Repo: repo, PR: 900}}, writer)
			w.fold()
		}, "card-outdated"},
		"an old card, the new one is open": {func(w *world, b *tree.Brief, i *tree.Issue) {
			w.close(i, ada)
			b.Holds = append(slices.Clone(b.Holds), tree.Hold{ID: "N5", Why: "more", State: tree.HoldOpen, OnCard: true})
			w.card(b)
		}, "holds-unruled"},
		"an old card and no new one": {func(w *world, b *tree.Brief, i *tree.Issue) {
			w.close(i, ada)
			b.Holds = b.Holds[:1:1]
		}, "card-outdated"},
		"the checks changed since": {func(w *world, b *tree.Brief, i *tree.Issue) {
			w.close(i, ada)
			b.Checks = append(slices.Clone(b.Checks), testCheck("2"))
		}, "card-outdated"},
		"the brief reads otherwise": {func(w *world, b *tree.Brief, i *tree.Issue) {
			w.close(i, ada)
			b.Title = "Do something else"
		}, "card-outdated"},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, card := closable(remarks()...)
			c.do(w, b, card)
			v := Decide(w.Tree, b.ID, fact.Done)
			if v.Result == fact.Pass || !has(v.Reasons, c.code) {
				t.Errorf("done: %v %v, want %s", v.Result, v.Reasons, c.code)
			}
			// Nor by a record that says so.
			at := t0
			if s, _ := card.States.All(); len(s) > 0 {
				at = s[len(s)-1].At
			}
			x := w.branch()
			y := x.ByID[b.ID]
			x.add(y, fact.Event{Kind: fact.KApproval, At: at, By: writer, Approval: &fact.Approval{Repo: repo, Issue: card.Number, Scope: scopeDelivery, Verdict: fact.Pass, Closed: true}}, writer)
			x.state(y, fact.Done)
			for _, on := range []string{string(fact.KApproval), string(fact.Done)} {
				if on == string(fact.KApproval) && c.code == "approval-too-early" {
					continue // it was closed, only too early
				}
				if !slices.ContainsFunc(Transitions(x.Tree), func(f tree.Finding) bool { return f.Sev == tree.Problem && strings.HasPrefix(f.Key, on) }) {
					t.Errorf("the recorded %s was let through", on)
				}
			}
		})
	}
}

// A close answers for the delivery and for nothing else.
func TestACloseCoversTheDeliveryOnly(t *testing.T) {
	w, b, card := closable()
	w.close(card, ada)
	allowed(t, w, b.ID, fact.Done)
	s := New(w.Tree).subject(b)
	for scope := range kinds {
		if s.typedApproval(scope) != (scope == scopeDesign) {
			t.Errorf("the close speaks for %s", scope)
		}
	}
	for _, a := range []fact.Approval{
		{Scope: scopeDesign}, {Scope: scopeLift}, {Scope: scopeCheckChange}, {Scope: scopeWithdraw}, {Scope: scopeSecurity}, {Scope: scopeDelivery, Comment: 5},
	} {
		x := w.branch()
		a.Repo, a.Issue, a.Verdict, a.Closed = repo, card.Number, fact.Pass, true
		x.add(x.ByID[b.ID], fact.Event{Kind: fact.KApproval, At: first(card.States).At, By: writer, Approval: &a}, writer)
		stopped(t, x, "bad-event")
	}
	// The design ruling is still owed.
	w.Forge.Issues[7].Comments = tree.Read[tree.Comment]()
	refused(t, w, b.ID, fact.Done, "needs-ruling")
	// So is a strong verifier.
	w, b, card = closable()
	for i := range b.Events {
		if r := b.Events[i].Run; r != nil {
			r.Tier = "weak"
		}
	}
	w.fold()
	w.close(card, ada)
	refused(t, w, b.ID, fact.Done, "weak-tier")
}

// The card says of each check what the gate says, and no more.
func TestTheCardCountsWithTheGate(t *testing.T) {
	w, b, card := closable()
	if !strings.Contains(card.Body, "The one check passed, on ") {
		t.Errorf("not all passed: %s", card.Body)
	}
	b.Checks = append(b.Checks, fact.Check{ID: "2", Class: "human", Text: "does it read well?"})
	w.pass(b)
	card = w.card(b)
	if !strings.Contains(card.Body, "**1 of 2 checks passed.**") || !strings.Contains(card.Body, "| 2 | **YOU SAY IT** | asked above |") || !strings.Contains(card.Body, "marks the work done") {
		t.Errorf("a run spoke for a person: %s", card.Body)
	}
	refused(t, w, b.ID, fact.Done, "needs-human")
	w.close(card, ada)
	allowed(t, w, b.ID, fact.Done)
	if a := New(w.Tree).Answers(b); a[1].Code != cards.Yours {
		t.Errorf("the close changes what the card said: %+v", a)
	}

	for i := range b.Events {
		if r := b.Events[i].Run; r != nil {
			r.Tier = "weak"
		}
	}
	w.fold()
	refused(t, w, b.ID, fact.Done, "card-outdated")
	if got := cards.Plan(w.Tree, cards.Acceptance, "", New(w.Tree)); len(got) != 0 {
		t.Error("a person is asked, and a yes would not finish the brief")
	}
	card.Body = cards.Plan(w.Tree, cards.Acceptance, card.Body, New(w.Tree))[0].Body
	if !strings.Contains(card.Body, "**None of 2 checks counts as passed.**") || strings.Contains(card.Body, "marks the work done") {
		t.Errorf("a pass that does not count is counted: %s", card.Body)
	}
	b.Checks = append(b.Checks, b.Checks[0])
	if a := New(w.Tree).Answers(b); a[0].Code != "ambiguous" || a[2].Code != "ambiguous" {
		t.Errorf("one id, two checks: %+v", a)
	}
}

// A check that only a person can answer raises the card, whatever the gate of the brief: the runner
// leaves it open, and the close or the typed answer ends it.
func TestAPersonsCheckRaisesTheCard(t *testing.T) {
	for _, label := range []string{"human", "model"} {
		for _, typed := range []bool{false, true} {
			w, b, _ := closable()
			b.Gate, b.Risk = label, fact.Risk{Customer: label == "human"}
			b.Checks = append(b.Checks, fact.Check{ID: "2", Class: "human", Text: "does it read well?"})
			if typed {
				b.Holds = []tree.Hold{{ID: "Q1", Ask: "Have you read it?", Why: "nobody read it", State: tree.HoldUnchecked, OnCard: true, Typed: true}}
			}
			w.fold()
			if !New(w.Tree).YesFinishes(b) {
				t.Error("no run speaks of the person's check, and that keeps the card back")
			}
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Verdict, e.Run.Blocker = fact.Held, &fact.Blocker{Kind: "human-action"}
			e.Run.Checks[len(e.Run.Checks)-1].Result, e.Run.Checks[len(e.Run.Checks)-1].Blocker = fact.Held, e.Run.Blocker
			w.add(b, e, verifier)
			for _, forge := range []*tree.Forge{nil, w.Forge} { // the job that lists the cards reads none
				x := *w.Tree
				if x.Forge = forge; !New(&x).YesFinishes(b) {
					t.Fatalf("%s: %v", label, New(&x).BeforeYes(b))
				}
			}
			card := w.card(b)
			refused(t, w, b.ID, fact.Done, map[bool]string{false: "needs-human", true: "holds-unruled"}[typed])
			w.close(card, ada)
			if typed {
				refused(t, w, b.ID, fact.Done, noAnswer)
				w.comment(card, ada, "yes Q1")
			}
			allowed(t, w, b.ID, fact.Done)
			if New(w.Tree).YesFinishes(b) {
				t.Error("the yes was given, and is asked for again")
			}
			events, _ := Flip(w.Tree, writer)
			x := w.branch()
			for _, e := range events {
				x.add(x.ByID[b.ID], e, writer)
			}
			clean(t, x)
			if x.ByID[b.ID].State.Status != fact.Done {
				t.Errorf("%s: the brief did not finish: %v", label, events)
			}
		}
	}
}

// What a yes cannot mend keeps the question from being asked.
func TestAYesThatFinishesNothing(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(*world, *tree.Brief)
		code string
	}{
		"nothing":          {func(*world, *tree.Brief) {}, ""},
		"a check failed":   {func(w *world, b *tree.Brief) { w.add(b, w.result(b, fact.Fail, w.Git.Head), verifier) }, "check-fail"},
		"a check changed":  {func(w *world, b *tree.Brief) { b.Checks[0].Run += " again" }, "check-stale"},
		"own work":         {func(w *world, b *tree.Brief) { w.add(b, w.result(b, fact.Pass, w.Git.Head), builder) }, ""},
		"a hold elsewhere": {func(w *world, b *tree.Brief) { b.Holds = []tree.Hold{{Why: "ask first"}} }, "on-hold"},
		"no ruling":        {func(w *world, b *tree.Brief) { w.Forge.Issues[7].Comments = tree.Read[tree.Comment]() }, ""},
		"a design refused": {func(w *world, b *tree.Brief) { w.say(b, ada, "hold x/01 design") }, "approval-refused"},
		"one id twice":     {func(w *world, b *tree.Brief) { y := *b; w.Streams[0].Briefs = append(w.Streams[0].Briefs, &y) }, "ambiguous"},
	} {
		w, b, _ := closable()
		c.do(w, b)
		w.fold()
		g := New(w.Tree)
		if why := g.BeforeYes(b); g.YesFinishes(b) != (c.code == "") || c.code != "" && !has(why, c.code) {
			t.Errorf("%s: %v", name, why)
		}
	}
}

// A card asks for a yes that closes the brief, so a check with no run, no output, or nothing seen to fail
// before the work raises no card and waits in no digest. With the witness there, both have it.
// regression: #9457
func TestNoCardWithoutAWitness(t *testing.T) {
	for code, spoil := range map[string]func(*fact.Event){
		"":               func(*fact.Event) {},
		"check-not-run":  nil,
		"no-witness":     func(e *fact.Event) { e.Run.Checks[0].Output = "" },
		"not-fail-first": func(e *fact.Event) { e.Run.Checks[0].Base = fact.Unknown },
	} {
		w, b, old := closable()
		delete(w.Forge.Issues, old.Number)
		b.Events = b.Events[:len(b.Events)-1] // the passing run
		if spoil != nil {
			e := w.result(b, fact.Pass, w.Git.Head)
			spoil(&e)
			w.add(b, e, verifier)
		}
		w.fold()
		g, due := New(w.Tree), 0
		if code == "" {
			due = 1
		}
		raised, waiting := len(cards.Plan(w.Tree, cards.Acceptance, "", g)), cards.Queue(w.Tree, g, w.Now, nil).Awaiting
		if why := g.BeforeYes(b); raised != due || waiting != due || code != "" && !has(why, code) {
			t.Errorf("%q: %d card(s), %d awaiting, want %d of each: %v", code, raised, waiting, due, why)
		}
	}
}

// Who said no waits for somebody else now, and is not asked again until they say yes or new work lands.
func TestAfterANoNobodyWaitsForAYes(t *testing.T) {
	for said, code := range map[string]string{
		"send back N1: not convinced": sentBack, "send back 2, it reads badly": sentBack, "No.": "approval-refused",
		"what is this about?": "",
	} {
		for _, shut := range []bool{false, true} {
			w, b, _ := closable()
			b.Holds = []tree.Hold{{ID: "N1", Ask: "Is it enough?", Why: "nobody measured it", State: tree.HoldUnchecked, OnCard: true}}
			b.Checks = append(b.Checks, fact.Check{ID: "2", Class: "human", Text: "does it read well?"})
			w.pass(b)
			card := w.card(b)
			w.comment(card, ada, said)
			if shut {
				w.close(card, ada)
			}
			if code == "" {
				if !shut && !New(w.Tree).YesFinishes(b) {
					t.Errorf("%q: %v", said, New(w.Tree).BeforeYes(b))
				}
				continue
			}
			if g := New(w.Tree); g.YesFinishes(b) || !has(g.BeforeYes(b), code) {
				t.Errorf("%q, closed %t: a yes is still waited for: %v", said, shut, g.BeforeYes(b))
			}
			if Decide(w.Tree, b.ID, fact.Done).Result == fact.Pass {
				t.Errorf("%q, closed %t: it is done", said, shut)
			}
		}
	}
}

// A card is signed for what it showed. What the gate finds later, and what it showed wrongly or not
// at all, is not signed for.
func TestTheCardMustStillBeTrue(t *testing.T) {
	for name, after := range map[string]func(*world, *tree.Brief, *tree.Issue){
		"the verifier left the roster": func(w *world, b *tree.Brief, _ *tree.Issue) { delete(w.Config.Bots, "verifier") },
		"a later run failed":           func(w *world, b *tree.Brief, _ *tree.Issue) { w.add(b, w.result(b, fact.Fail, w.Git.Head), verifier) },
		"a check was weakened":         func(w *world, b *tree.Brief, _ *tree.Issue) { b.Checks[0].Run = "true"; w.fold(); w.pass(b) },
		"a check was added": func(w *world, b *tree.Brief, _ *tree.Issue) {
			b.Checks = append(b.Checks, testCheck("2"))
			w.fold()
			w.pass(b)
		},
		"two checks have one id": func(w *world, b *tree.Brief, _ *tree.Issue) { b.Checks = append(b.Checks, testCheck("1")); w.fold() },
		"it is another brief's card": func(w *world, b *tree.Brief, i *tree.Issue) {
			i.Body = strings.ReplaceAll(i.Body, "x/01", "x/02")
		},
		"a passed check is not on it": func(w *world, b *tree.Brief, i *tree.Issue) {
			i.Body = strings.Replace(i.Body, `"1"`, `"9"`, 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, card := closable()
			body := card.Body
			w.close(card, ada)
			allowed(t, w, b.ID, fact.Done)
			after(w, b, card)
			if v := Decide(w.Tree, b.ID, fact.Done); v.Result == fact.Pass {
				t.Errorf("the close still counts (body changed: %v)", body != card.Body)
			}
		})
	}
}

// Only a card that the card app opened keeps another from being opened.
func TestRaisedCards(t *testing.T) {
	w, b, card := closable()
	again := func() int {
		open, err := New(w.Tree).Raised()
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, c := range cards.Plan(w.Tree, cards.Acceptance, open, New(w.Tree)) {
			if c.Brief == b.Name {
				n++
			}
		}
		return n
	}
	if n := again(); n != 0 {
		t.Errorf("the card is there and %d more are due", n)
	}
	card.BodyEdited = card.Created.Add(time.Minute)
	if n := again(); n != 1 {
		t.Errorf("%d cards are due beside one that was edited and never counts", n)
	}
	card.BodyEdited, card.Author = time.Time{}, fact.Actor{Login: "github-actions[bot]", UID: 41898282, Kind: "app"}
	if n := again(); n != 1 {
		t.Errorf("%d cards are due beside one that does not count", n)
	}
	delete(w.Config.Bots, "board-writer")
	if _, err := New(w.Tree).Raised(); err == nil {
		t.Error("a card can be opened although the roster knows no app for it")
	}
}

// Without anybody who may review, a missing review says nothing about the work.
func TestNobodyMayReview(t *testing.T) {
	w, b, _ := closable()
	w.Config.Bots, w.Config.Humans = map[string]fact.Actor{}, map[string]fact.Actor{}
	g := New(w.Tree)
	s := g.subject(b)
	if why := s.reviewed(fact.Done); len(why) != 1 || why[0].Result != fact.Unknown {
		t.Errorf("%v", why)
	}
}

// The card links the number of a decision issue only where that issue is this brief's own, and a card
// stays the same card when more is known about it later.
func TestTheCardLinksNoForeignDecision(t *testing.T) {
	const link, away = "acme/app/issues/7", "The decision: " + cards.Elsewhere
	for name, c := range map[string]struct {
		homed, body string
		unread      bool
		want, not   string
	}{
		"its own":                       {"", "<!-- decision-gate: x/01 -->", false, link, "The decision: "},
		"another matter":                {"", "a leak", false, "The decision: issue 7 here does not name", link},
		"not read":                      {"", "", true, link, "The decision: "},
		"at home elsewhere":             {"other/repo", "a leak", false, away, link},
		"at home elsewhere, not read":   {"other/repo", "", true, away, link},
		"at home elsewhere, asked here": {"other/repo", "<!-- decision-gate: x/01 -->", false, link, away},
		"at home here":                  {repo, "", true, link, away},
	} {
		w, b, old := closable()
		b.HomedIn = c.homed
		if w.Forge.Issues[7].Body = c.body; c.unread {
			delete(w.Forge.Issues, 7)
		}
		p := cards.Plan(w.Tree, cards.Acceptance, "", yes{New(w.Tree)})
		if len(p) != 1 || !strings.Contains(p[0].Body, c.want) || strings.Contains(p[0].Body, c.not) {
			t.Errorf("%s: want %q and not %q in\n%v", name, c.want, c.not, p)
			continue
		}
		if (p[0].Gate.DecisionURL != "") != (c.want == link) {
			t.Errorf("%s: the card data links %q", name, p[0].Gate.DecisionURL)
		}
		for _, body := range []string{p[0].Body, old.Body} {
			want := fact.Pass
			if c.unread && c.want == link && body == old.Body { // a no may stand there, against what it calls passed
				want = fact.Unknown
			}
			if r, why := cards.Current(w.Tree, b, body, New(w.Tree)); r != want {
				t.Errorf("%s: the card is %v, want %v: %s", name, r, want, why)
			}
		}
	}
}

type yes struct{ *Gate }

func (yes) YesFinishes(*tree.Brief) bool { return true }
