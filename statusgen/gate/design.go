package gate

import (
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/tree"
)

// designAsk is the question about the design as the sign-off card puts it, and whether nobody
// has answered it anywhere else.
type designAsk struct {
	*cards.Design
	open bool
}

// Design is the question that stands on the sign-off card when no person ruled on the design
// before the work was built. open: it must stand there, as no answer exists elsewhere.
func (g *Gate) Design(b *tree.Brief) (d *cards.Design, open bool) {
	ask := g.subject(b).design()
	return ask.Design, ask.open
}

func (s *subject) design() designAsk {
	s.once(&s.designRead, func() {
		s.asksDesign = designAsk{}
		if s.flags.guarded() && s.state.Status.Rank() >= fact.Implemented.Rank() {
			if d := s.designText(); d != nil {
				s.asksDesign = designAsk{d, s.onlyAPersonIsMissing()}
			}
		}
	})
	return s.asksDesign
}

// designText asks about the design record as it stands, or about the brief when it cites none.
// The hash in the question makes a yes count for this very text and for no other.
func (s *subject) designText() *cards.Design {
	path, title, decides := s.b.Path, s.b.Title, "" // a card shows the title of its brief already
	if s.b.Design != "" {
		rec, why := s.record()
		if why != nil {
			return nil
		}
		path = rec.Path
		if title, _ = rec.Fields["title"].(string); title == "" {
			title = rec.Title
		}
		decides = " It decides: " + strings.TrimRight(title, ". ") + "."
	}
	raw, err := s.t.Read(path)
	if err != nil {
		return nil
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if s.b.Design == "" { // what is written down about the work later is no part of its design
		if _, body, ok := strings.Cut(text, "\n---\n"); ok {
			text = body
		}
		text = title + "\n" + strings.Replace(text, legacy.Section(text, "Evidence"), "", 1)
	}
	return &cards.Design{Path: path, Ask: tree.Hold{ID: designID, State: tree.HoldOpen, OnCard: true, Typed: true,
		Ask: "Do you approve the design this was built on?" + decides + " The work was built before an approval of the design was on record.",
		Why: "This approves the text of " + path + " with the hash " + fact.Sum([]byte(text)) + ", and no later one."}}
}

const designID = "design"

// onlyAPersonIsMissing: nothing stands between the design and its approval but a person's word. A
// person who said no, or something, was asked already, and an agent mends the rest.
func (s *subject) onlyAPersonIsMissing() bool {
	offCard := func(p proven) []Reason {
		if slices.ContainsFunc(s.cards(), func(i *tree.Issue) bool { return i.Number == p.ref.issue }) {
			return held("needs-ruling", "human", "it is on the sign-off card")
		}
		return nil
	}
	why := s.recorded()
	d, perhaps := s.approve(scopeDesign, false, offCard)
	if d == nil {
		var more []Reason
		if d, more = s.approve(scopeDelivery, false, offCard); d == nil {
			why = slices.Concat(why, s.ruling(scopeDesign), perhaps, more)
		}
	}
	unread := s.t.Forge == nil && s.b.Ruling == "" // whether somebody answered is not known, and asking twice does no harm
	return len(why) > 0 && !slices.ContainsFunc(why, func(r Reason) bool {
		return (r.Owner != "human" || r.Code == "approval-refused" || r.Code == "approval-mixed") && (!unread || r.Code != "forge-unread")
	})
}

// orOnCard: what is missing about the design may be answered on the sign-off card.
func (s *subject) orOnCard(why []Reason) []Reason {
	ask := s.design()
	switch {
	case len(why) == 0 || !ask.open:
		return why
	case s.yes:
		return nil
	}
	hs := []tree.Hold{ask.Ask}
	if card, _, _ := s.asked(hs); card != nil {
		return s.answered(proven{ref: ref{issue: card.Number}}, hs)
	}
	return why
}

// asks are the questions that a sign-off names by their digest; own are the holds among them.
func (s *subject) asks(own []tree.Hold) []tree.Hold {
	if d := s.design(); d.open {
		own = append([]tree.Hold{d.Ask}, own...)
	}
	return own
}

// personal are the checks that only a person can answer, as questions that a close says yes to.
func (s *subject) personal() (out []tree.Hold) {
	for _, c := range s.b.Checks {
		if c.Class == "human" {
			out = append(out, tree.Hold{ID: c.ID, Why: c.Text, State: tree.HoldOpen, OnCard: true})
		}
	}
	return out
}

// answerable is every question that a line on a card may be about, asked now or not.
func (s *subject) answerable() []tree.Hold {
	out := append(s.personal(), tree.Hold{ID: designID, OnCard: true, Typed: true})
	out = append(out, tree.OnCard(s.b.Holds)...)
	if s.was != nil {
		out = append(out, tree.OnCard(s.was.Holds)...)
	}
	return out
}
