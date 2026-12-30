package gate

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// accepted is a human's yes to the delivery: a typed line, or else the sign-off card closed by hand.
func (s *subject) accepted(want func(proven) []Reason) (*proven, []Reason) {
	p, why := s.approve(scopeDelivery, false, want)
	if p != nil {
		return p, nil
	}
	c, also := s.closed()
	if also == nil && c != nil {
		if also = want(*c); also == nil {
			return c, nil
		}
	}
	return nil, append(why, also...)
}

// closed reads the close of the brief's current sign-off card as an approval of the delivery it
// shows, and of nothing else. Both nil: no card asks, or the one that does is still open.
func (s *subject) closed() (*proven, []Reason) {
	f := s.t.Forge
	if f == nil {
		return nil, nil
	}
	if why := f.Unread("cards"); why != "" {
		return nil, unknown("card-unread", "operator", "the sign-off cards were not read, so a close cannot count: "+why)
	}
	card, why := s.current()
	if card == nil || why != nil {
		return nil, why
	}
	states, read := card.States.All()
	said, heard := card.Comments.All()
	switch n := len(states); {
	case !read:
		return nil, unknown("card-unread", "operator", "the forge did not say who closed or reopened the card")
	case card.State == "open":
		return nil, s.closedAnother(card)
	case n == 0 || card.State != "closed" || !states[n-1].Closed:
		return nil, unknown("card-unread", "operator", "the forge calls the card "+card.State+", and its closes and reopens do not say so")
	}
	last := states[len(states)-1]
	name, why := s.author(&tree.Comment{Author: last.By}, false)
	switch {
	case why != nil:
		return nil, why
	case last.Via == "":
		return nil, unknown("close-unexplained", "operator", "the forge did not say whether the card was closed by hand or by a merge that names it")
	case last.Via != tree.ByHand:
		return nil, fail("closed-by-merge", "human", "the card was closed by a change that names it, not by hand; reopen it and close it")
	case last.Reason != "" && last.Reason != "completed":
		return nil, fail("approval-refused", "human", "the card was closed as "+last.Reason+", which says no; to say yes after all, reopen it and close it as completed")
	case !card.History || !heard:
		return nil, unknown("card-unread", "operator", "the forge did not give the comments and edits of the card")
	case !card.BodyEdited.IsZero():
		return nil, fail("card-edited", "human", "the card was edited, so what it showed is not known; comment the approval line on it instead")
	}
	// The close is the last word of who closes, except about what they refused before. It says
	// nothing about a remark that came later or that somebody else wrote, which may be a condition.
	hs, lines := s.asks(tree.OnCard(s.b.Holds)), s.answerable()
	for _, c := range said {
		if onlyAnswers(c.Body, lines) {
			continue
		}
		edited := c.Edited
		c.Edited, c.Internal = false, false
		if _, no := s.author(&c, false); no == nil {
			said := "a comment there came after the close or is by another person who may decide"
			if c.Author.UID == last.By.UID && !c.At.After(last.At) {
				switch {
				case refuses(c.Body, lines):
					said = "a comment there says no"
				case !edited || c.EditedAt.After(c.At) && c.EditedAt.Before(last.At):
					continue
				case !c.EditedAt.After(c.At):
					return nil, unknown("card-unread", "operator", "the forge did not say when a comment on the card was edited, so it may be a condition that came after the close")
				default:
					said = "a comment there was edited after the close"
				}
			}
			return nil, held("card-remarked", "human", "the close of the card alone does not say yes, because "+said+"; "+
				"comment \""+strings.TrimSpace("approve "+string(s.b.ID)+" "+scopeDelivery+" "+tree.HoldsDigest(hs))+"\"")
		} else if no[0].Result == fact.Unknown {
			return nil, no
		}
	}
	p := &proven{decision{verdict: fact.Pass, subject: string(s.b.ID), scope: scopeDelivery, bound: tree.HoldsDigest(hs)}, ref{repo: s.t.Repo, issue: card.Number}, last.By, name, last.At}
	if why := s.refused(card.Created, 0, scopeDelivery, ""); why != nil {
		return nil, why
	}
	return p, nil
}

// closedAnother: since the current card came, a person closed one that it takes the place of.
func (s *subject) closedAnother(card *tree.Issue) []Reason {
	for _, i := range s.cards() {
		states, _ := i.States.All() // one that was not read closed nothing here
		if n := len(states); n > 0 && states[n-1].Closed && states[n-1].Via == tree.ByHand && states[n-1].At.After(card.Created) {
			if _, why := s.author(&tree.Comment{Author: states[n-1].By}, false); why == nil {
				return held("card-outdated", "human", "card #"+strconv.Itoa(i.Number)+" is out of date; the one to close is #"+strconv.Itoa(card.Number))
			}
		}
	}
	return nil
}

// closing judges an added event that says the card was closed.
func (s *subject) closing(e *fact.Event) []Reason {
	a := e.Approval
	if a.Scope != scopeDelivery || a.Verdict != fact.Pass || a.Comment != 0 || e.Kind != fact.KApproval {
		return fail("bad-event", "author", "closing a card approves a delivery and says nothing else")
	}
	p, why := s.closed()
	switch {
	case why != nil:
		return why
	case s.t.Forge == nil:
		return unknown("forge-unread", "operator", "the forge was not read, so the close cannot be proven")
	case p == nil || p.ref.issue != a.Issue || !strings.EqualFold(p.ref.repo, a.Repo) || !p.at.Equal(e.At):
		return fail("approval-elsewhere", "human", "no human closed the current sign-off card of this brief there and then")
	}
	return s.answered(*p, slices.Concat(s.asks(tree.OnCard(s.b.Holds)), s.personal()))
}

// landedGate judges the base by itself, with what was read from the forge.
func (g *Gate) landedGate() *Gate {
	t := *g.t.Base
	t.Forge, t.Now = g.t.Forge, g.t.Now
	return New(&t)
}

// current is the newest card that the card app opened and that says what it would say now. A
// copy of a card opened by anyone else is not one.
func (s *subject) current() (*tree.Issue, []Reason) {
	var why []Reason
	g := s.Gate
	if s.b == s.was {
		g = g.landedGate()
	}
	for _, i := range s.cards() {
		app := s.people.Bots[cardApp]
		switch {
		case app.UID == 0:
			return nil, unknown("card-app-unknown", "operator", "the roster gives no id for the "+cardApp+" app, so nobody knows whether it opened the card")
		case i.Author.UID == 0:
			return nil, unknown("card-unread", "operator", "the forge gave no id for who opened the card")
		case i.Author.UID != app.UID:
			continue
		}
		got, detail := cards.Current(g.t, s.b, i.Body, g)
		if got != fact.Pass && s.sameFile() && s.sameDesign() {
			old := s.landedGate()
			got, detail = cards.Current(old.t, s.was, i.Body, old) // the change under judgement only moves the brief
		}
		if got == fact.Pass {
			return i, nil
		}
		if why == nil {
			if why = held("card-outdated", "human", detail); got == fact.Unknown {
				why = unknown("card-unread", "operator", detail)
			}
		}
	}
	return nil, why
}

// cardApp is the one app whose cards count; the token every workflow has can open an issue too.
const cardApp = "board-writer"

// Raised is the text of every sign-off card the card app has opened, open or closed, but for those
// that were edited since: their close never counts, so another one is due.
func (g *Gate) Raised() (all string, err error) {
	app := g.t.Config.Bots[cardApp]
	if app.UID == 0 {
		return "", errors.New("the roster gives no id for the " + cardApp + " app, so a card that is opened now would never count")
	}
	for _, c := range signOffs(g.t.Forge) {
		if c.issue.Author.UID == app.UID && c.issue.BodyEdited.IsZero() {
			all += c.issue.Body + "\n"
		}
	}
	return all, nil
}

// cards are the issues that call themselves a sign-off card of this brief, newest first.
func (s *subject) cards() (out []*tree.Issue) {
	for _, c := range s.signOffs {
		if s.answersTo(c.name) {
			out = append(out, c.issue)
		}
	}
	return out
}

type signOff struct {
	name  string // the brief it names
	issue *tree.Issue
}

func signOffs(f *tree.Forge) (out []signOff) {
	issues, _ := f.ListIssues() // closed and refused ask whether these are all
	for _, i := range issues {
		if name := cards.About(i.Body); name != "" {
			out = append(out, signOff{name, i})
		}
	}
	slices.SortFunc(out, func(a, b signOff) int { return b.issue.Number - a.issue.Number })
	return out
}

// sameDesign: the design that a card may ask about reads as it did at the base.
func (s *subject) sameDesign() bool {
	text := func(s *subject) string {
		if d := s.designText(); d != nil {
			return d.Ask.Digest()
		}
		return ""
	}
	return !s.flags.guarded() || text(s) == text(s.landedGate().subject(s.was))
}

func (s *subject) sameFile() bool {
	if s.was == nil || s.t.Base == nil {
		return false
	}
	was, err1 := s.t.Base.Read(s.was.Path)
	now, err2 := s.t.Read(s.b.Path)
	return err1 == nil && err2 == nil && string(was) == string(now)
}
