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
	i := slices.IndexFunc(cards.Plan(w.Tree, cards.Acceptance, ""), func(c cards.Card) bool { return c.Brief == b.Name })
	if i < 0 {
		panic("no card is due")
	}
	w.n++
	n := 200 + w.n
	w.Forge.Issues[n] = &tree.Issue{Number: n, Body: cards.Plan(w.Tree, cards.Acceptance, "")[i].Body, State: "open", Author: writer, Created: w.at(w.n),
		Comments: []tree.Comment{}, History: true, StatesRead: true}
	return w.Forge.Issues[n]
}

func (w *world) close(i *tree.Issue, by fact.Actor) *tree.StateEvent {
	w.n++
	i.State = "closed"
	i.States = append(i.States, tree.StateEvent{Closed: true, By: by, At: w.at(w.n), Reason: "completed", Via: tree.ByHand})
	return &i.States[len(i.States)-1]
}

func (w *world) reopen(i *tree.Issue, by fact.Actor) {
	w.n++
	i.State = "open"
	i.States = append(i.States, tree.StateEvent{By: by, At: w.at(w.n)})
}

func (w *world) comment(i *tree.Issue, by fact.Actor, body string) *tree.Comment {
	w.n++
	i.Comments = append(i.Comments, tree.Comment{ID: int64(5000 + w.n), Author: by, Body: body, At: w.at(w.n)})
	return &i.Comments[len(i.Comments)-1]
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

func TestATypedLineOnTheCardCounts(t *testing.T) {
	w, b, card := closable(remarks()...)
	w.comment(card, ada, "Fine by me.\n\napprove x/01 delivery "+tree.HoldsDigest(b.Holds))
	allowed(t, w, b.ID, fact.Done)
	w.say(b, ada, "hold x/01 delivery")
	refused(t, w, b.ID, fact.Done, "approval-refused")
}

func TestACloseThatDoesNotCount(t *testing.T) {
	bot := fact.Actor{Login: "helper", UID: 77, Kind: "app"}
	last := func(i *tree.Issue) *tree.StateEvent { return &i.States[len(i.States)-1] }
	for name, c := range map[string]struct {
		do   func(*world, *tree.Brief, *tree.Issue)
		code string
	}{
		"a bot closes":        {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, bot) }, "not-human"},
		"the card app closes": {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, writer) }, "not-human"},
		"a stranger closes":   {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, mallory) }, "not-mapped"},
		"a stranger with the same name": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.close(i, fact.Actor{Login: "ada", UID: 6, Kind: "human"})
		}, "not-mapped"},
		"no id for the closer":   {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, fact.Actor{Login: "ada", Kind: "human"}) }, "author-unknown"},
		"no kind for the closer": {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, fact.Actor{Login: "ada", UID: 1}) }, "author-unknown"},
		"software for the human": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.close(i, fact.Actor{Login: "ada", UID: 1, Kind: "human", For: "tool"})
		}, "not-human"},
		"the human has no id on file": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.Config.Humans["ada"] = fact.Actor{Login: "ada", Kind: "human"}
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
		"the log was not read":                   {func(w *world, _ *tree.Brief, i *tree.Issue) { w.close(i, ada); i.States, i.StatesRead = nil, false }, "card-unread"},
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
		"closed with a no": {func(w *world, _ *tree.Brief, i *tree.Issue) {
			w.comment(i, ada, "No, this is not good enough.").Edited = true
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
			if n := len(card.States); n > 0 {
				at = card.States[n-1].At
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
	for _, scope := range scopes {
		if s.typedApproval(scope) != (scope == scopeDesign) {
			t.Errorf("the close speaks for %s", scope)
		}
	}
	for _, a := range []fact.Approval{
		{Scope: scopeDesign}, {Scope: scopeLift}, {Scope: scopeCheckChange}, {Scope: scopeWithdraw}, {Scope: scopeSecurity}, {Scope: scopeDelivery, Comment: 5},
	} {
		x := w.branch()
		a.Repo, a.Issue, a.Verdict, a.Closed = repo, card.Number, fact.Pass, true
		x.add(x.ByID[b.ID], fact.Event{Kind: fact.KApproval, At: card.States[0].At, By: writer, Approval: &a}, writer)
		stopped(t, x, "bad-event")
	}
	// The design ruling is still owed.
	w.Forge.Issues[7].Comments = nil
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
