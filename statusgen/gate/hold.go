package gate

import (
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// OpenHolds are the holds of a brief that no human has cleared yet.
func (g *Gate) OpenHolds(b *tree.Brief) []tree.Hold {
	s := g.subject(b)
	all := s.holds()
	if len(s.cardRuling()) == 0 {
		all = slices.DeleteFunc(all, func(h tree.Hold) bool { return h.OnCard })
	}
	return all
}

// holds are the brief's own and those the change under judgement took away without a human.
func (s *subject) holds() []tree.Hold {
	out := slices.Clone(s.b.Holds)
	for _, h := range s.taken() {
		if s.lift(h.Digest()) != nil && !s.ruledOn(h) {
			out = append(out, h)
		}
	}
	return out
}

func (s *subject) taken() (out []tree.Hold) {
	if s.was != nil {
		for _, h := range s.was.Holds {
			asks := h
			asks.Typed = true // to ask for more is free
			if !slices.Contains(s.b.Holds, h) && !slices.Contains(s.b.Holds, asks) {
				out = append(out, h)
			}
		}
	}
	return out
}

// lift asks whether a mapped human lifted exactly the hold, or the reported delivery, with this digest.
func (s *subject) lift(digest string) []Reason {
	line := "\"approve " + string(s.b.ID) + " " + scopeLift + " " + digest + "\""
	why := s.needHuman(scopeLift, "", func(p proven) []Reason {
		if p.bound != digest {
			return held("hold-dropped", "human", "the approval lifts another hold; this one is "+line)
		}
		return nil
	})
	if len(why) > 0 && why[0].Code == "" {
		return held("hold-dropped", "human", "a mapped human must comment "+line+" on "+s.theIssue())
	}
	return why
}

// ruledOn: the brief as it was has a human approval that covers the hold, so that taking the hold
// off afterwards is only tidying up.
func (s *subject) ruledOn(h tree.Hold) bool {
	if !h.OnCard {
		return false
	}
	was := &subject{Gate: s.Gate, b: s.was, was: s.was, state: fact.Reduce(s.was.Checks, s.was.Events), ids: s.ids, flags: flagsOf(s.was), looked: &looked{}}
	p, _ := was.accepted(func(p proven) []Reason {
		if why := s.coversWork(p); why != nil {
			return why
		}
		return was.rulesOnHolds(p, tree.OnCard(s.was.Holds))
	})
	return p != nil
}

// cardRuling asks whether the sign-off ruled on the holds that wait for it.
func (s *subject) cardRuling() []Reason {
	if len(tree.OnCard(s.holds())) == 0 {
		return nil
	}
	return s.signOff("holds-unruled")
}

// signOff asks for a person's yes to the delivery and to all that the card asks.
func (s *subject) signOff(code string) []Reason {
	why, hs := s.needHuman(scopeDelivery, code, s.afterDelivery), slices.Concat(s.asks(tree.OnCard(s.holds())), s.personal())
	if card, _, _ := s.asked(hs); card != nil && len(why) > 0 {
		// What a human wrote on an open card counts already: a question sent back is the next thing to do.
		said := slices.DeleteFunc(s.answered(proven{ref: ref{issue: card.Number}}, hs), func(r Reason) bool { return slices.Contains(why, r) })
		why = append(said, why...)
	}
	return why
}

// rulesOnHolds: a sign-off covers the holds on its card only if it names this very list, and
// the card showed every one of them in full when the human answered.
func (s *subject) rulesOnHolds(p proven, hs []tree.Hold) []Reason {
	if why := s.answered(p, slices.Concat(hs, s.personal())); why != nil {
		return why
	}
	if len(hs) == 0 { // holds that the approval names and the brief lost were settled when they went
		if s.commit(p.bound) != nil || slices.ContainsFunc(s.b.Events, func(e fact.Event) bool { return p.bound != "" && recordDigest(&e) == p.bound }) {
			return held("holds-unruled", "human", "behind \"delivery\" the approval names a commit or a record, and only a list of holds belongs there; the line is \"approve "+string(s.b.ID)+" "+scopeDelivery+"\"")
		}
		return nil
	}
	if want := tree.HoldsDigest(hs); p.bound != want {
		return held("holds-unruled", "human", "the approval does not name the holds that are open now; the line for them is \"approve "+string(s.b.ID)+" "+scopeDelivery+" "+want+"\"")
	}
	body, why := s.cardThen(p)
	if why != nil {
		return why
	}
	// Any other tag may hide what follows it, and a fold shows it only to who opens it.
	text := before(spoken(body), func(l string) bool { return !folds(l) && opensTag(l) })
	shown := before(text, folds)
	for _, h := range hs {
		if !shows(shown, h.Line()) || h.Quote() != "" && !shows(text, h.Quote()) {
			return fail("card-incomplete", "human", "the card does not show the hold "+h.ID+" and its full text; post a card that does, and approve that")
		}
	}
	return nil
}

// cardThen is the text of the card as it was when the approval was given.
func (s *subject) cardThen(p proven) (body string, why []Reason) {
	body, edited, whole := s.card(p.ref.issue)
	switch {
	case !whole:
		return "", unknown("card-unread", "operator", "the forge did not say whether the card was edited, so what it showed is not known")
	case !edited.Before(p.at):
		return "", unknown("card-edited", "human", "the card was edited after the approval, so what it showed is not known; approve it again")
	}
	return body, nil
}

// shows finds the lines of a text next to each other and in order; a carriage return may have
// left empty lines between them.
func shows(shown []string, text string) bool {
	flat := func(lines []string) (out string) {
		for _, l := range lines {
			if l = strings.TrimSpace(l); l != "" {
				out += l + "\n"
			}
		}
		return "\n" + out
	}
	return strings.Contains(flat(shown), flat(strings.Split(text, "\n")))
}

func before(lines []string, stop func(string) bool) []string {
	if i := slices.IndexFunc(lines, stop); i >= 0 {
		return lines[:i]
	}
	return lines
}

// folds: the line opens or ends a part that a click shows, and does nothing else.
func folds(line string) bool {
	name, open := strings.CutPrefix(line, "<summary>")
	name, ended := strings.CutSuffix(name, "</summary>")
	return line == "<details>" || line == "</details>" || open && ended && !strings.Contains(name, "<")
}

func opensTag(line string) bool {
	for _, after := range strings.Split(strings.ReplaceAll(line, tree.Dollar, ""), "<")[1:] {
		if after != "" && (after[0]|0x20 >= 'a' && after[0]|0x20 <= 'z' || strings.ContainsRune("!?/", rune(after[0]))) {
			return true
		}
	}
	return false
}

// card is the text of an issue or pull request, when it was last edited, and whether the
// forge gave the whole history that says so.
func (g *Gate) card(n int) (body string, edited time.Time, whole bool) {
	if i := g.t.Forge.Issues[n]; i != nil {
		return i.Body, i.BodyEdited, i.History
	}
	if pr := g.t.Forge.PRs[n]; pr != nil {
		return pr.Body, pr.BodyEdited, pr.BodyRead
	}
	return "", edited, false
}

// onHold: a held brief keeps the state it already had on the main branch and gets no other.
// What waits for the sign-off card does not stop the work that leads up to it.
func (s *subject) onHold(to fact.Status) (out []Reason) {
	if to == fact.Todo || s.settled(to) {
		return nil
	}
	onCard := false
	for _, h := range s.holds() {
		if h.OnCard {
			onCard = true
			continue
		}
		why := h.Why
		if h.Ruling != "" {
			why += " (" + h.Ruling + ")"
		}
		out = append(out, held("on-hold", "human", why+". To lift it, a mapped human comments \"approve "+string(s.b.ID)+" "+scopeLift+" "+h.Digest()+"\" on "+s.theIssue()+", and the hold is removed from the brief")...)
	}
	if onCard && to != fact.InProgress && to != fact.Implemented {
		out = append(out, s.cardRuling()...)
	}
	return out
}

// settled: the brief was in this state, or past it, before the change under judgement.
func (s *subject) settled(to fact.Status) bool {
	e := s.state.Since
	if e != nil && !s.landedEvent(e) {
		return false
	}
	return s.state.Status == to || to.Rank() > 0 && s.state.Status.Rank() >= to.Rank()
}
