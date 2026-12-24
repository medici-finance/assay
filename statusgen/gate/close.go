package gate

import (
	"slices"
	"strings"
	"time"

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
	if why, missing := f.Missing["cards"]; missing {
		return nil, unknown("card-unread", "operator", "the sign-off cards were not read, so a close cannot count: "+why)
	}
	card, why := s.current()
	if card == nil || why != nil {
		return nil, why
	}
	switch n := len(card.States); {
	case !card.StatesRead:
		return nil, unknown("card-unread", "operator", "the forge did not say who closed or reopened the card")
	case card.State == "open":
		return nil, nil
	case n == 0 || card.State != "closed" || !card.States[n-1].Closed:
		return nil, unknown("card-unread", "operator", "the forge calls the card "+card.State+", and its closes and reopens do not say so")
	}
	last := card.States[len(card.States)-1]
	name, why := s.author(&tree.Comment{Author: last.By}, false)
	switch {
	case why != nil:
		return nil, why
	case last.Via == "":
		return nil, unknown("close-unexplained", "operator", "the forge did not say whether the card was closed by hand or by a merge that names it")
	case last.Via != tree.ByHand:
		return nil, fail("closed-by-merge", "human", "the card was closed by a change that names it, not by hand; reopen it and close it")
	case last.Reason != "" && last.Reason != "completed":
		return nil, fail("approval-refused", "human", "the card was closed as "+last.Reason)
	case !card.History:
		return nil, unknown("card-unread", "operator", "the forge did not give the comments and edits of the card")
	case !card.BodyEdited.IsZero():
		return nil, fail("card-edited", "human", "the card was edited, so what it showed is not known; comment the approval line on it instead")
	}
	// Software cannot tell a condition from a remark, so either asks for the typed line.
	for _, c := range card.Comments {
		c.Edited = false
		if _, no := s.author(&c, false); no == nil {
			return nil, held("card-remarked", "human", "the card has a comment by someone who may decide, so the close alone does not say yes; "+
				"comment \""+strings.TrimSpace("approve "+string(s.b.ID)+" "+scopeDelivery+" "+tree.HoldsDigest(tree.OnCard(s.b.Holds)))+"\"")
		} else if no[0].Result == fact.Unknown {
			return nil, no
		}
	}
	p := &proven{decision{fact.Pass, string(s.b.ID), scopeDelivery, tree.HoldsDigest(tree.OnCard(s.b.Holds))}, ref{repo: s.t.Repo, issue: card.Number}, last.By, name, last.At}
	if why := s.refused(card.Created, 0, scopeDelivery); why != nil {
		return nil, why
	}
	return p, nil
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
	return nil
}

// current is the newest card that the card app opened and that says what it would say now. A
// copy of a card opened by anyone else is not one.
func (s *subject) current() (*tree.Issue, []Reason) {
	var why []Reason
	t := s.t
	if s.b == s.was {
		t = t.Base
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
		got, detail := cards.Current(t, s.b, i.Body)
		if got != fact.Pass && s.sameFile() {
			got, detail = cards.Current(s.t.Base, s.was, i.Body) // the change under judgement only moves the brief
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
	if f == nil {
		return nil
	}
	for _, i := range f.Issues {
		if name := cards.About(i.Body); name != "" {
			out = append(out, signOff{name, i})
		}
	}
	slices.SortFunc(out, func(a, b signOff) int { return b.issue.Number - a.issue.Number })
	return out
}

func (s *subject) sameFile() bool {
	if s.was == nil || s.t.Base == nil {
		return false
	}
	was, err1 := s.t.Base.Read(s.was.Path)
	now, err2 := s.t.Read(s.b.Path)
	return err1 == nil && err2 == nil && string(was) == string(now)
}

// refused looks for a decision against the brief after a time by anyone who may decide, on the
// decision issue, on a sign-off card, or where else the approval was given. Where nobody could
// look there may be one.
func (s *subject) refused(after time.Time, on int, scope string) (unheard []Reason) {
	if scope == scopeDelivery && s.t.Forge != nil && s.t.Forge.Missing["cards"] != "" {
		unheard = unknown("card-unread", "operator", "the sign-off cards were not read, and one may hold a refusal: "+s.t.Forge.Missing["cards"])
	}
	issues := []int{on, s.issue()}
	for _, i := range s.cards() {
		issues = append(issues, i.Number)
	}
	slices.Sort(issues)
	for _, n := range slices.Compact(issues) {
		if n == 0 {
			continue
		}
		_, cs, why := s.thread(n)
		unheard = append(unheard, why...)
		for _, c := range cs {
			if c.At.Before(after) {
				continue
			}
			c.Edited = false // an edited refusal is still a refusal
			if _, why := s.author(&c, false); why != nil {
				continue
			}
			if slices.ContainsFunc(decisions(c.Body), func(d decision) bool { return d.verdict != fact.Pass && s.answersTo(d.subject) && d.covers(scope) }) {
				return fail("approval-refused", "human", "a later comment by "+c.Author.Login+" declines, or sets a condition")
			}
		}
	}
	return unheard
}
