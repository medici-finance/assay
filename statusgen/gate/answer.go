package gate

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// answer is one line of a comment that says yes or no to some questions of the card.
type answer struct {
	ids  []string // in small letters
	yes  bool
	more bool // the line says something else too
}

func answerIn(line string, hs []tree.Hold) (a answer, ok bool) {
	w := strings.Fields(line)
	word := func(i int) string { return strings.ToLower(strings.Trim(w[i], "*_.,:!")) }
	asked := func(id string) bool {
		return slices.ContainsFunc(hs, func(h tree.Hold) bool { return strings.EqualFold(h.ID, id) })
	}
	if len(w) > 1 && (word(0) == tree.Accept || word(0) == tree.Yes) {
		a.yes = true
		for i := range w[1:] {
			if id := word(i + 1); asked(id) {
				a.ids = append(a.ids, id)
			} else {
				a.more = true
			}
		}
	} else if words, no := refusal(line, true, true, asked); no { // every id on the line, whatever stands between them
		for _, w := range words {
			for _, id := range strings.Split(strings.ToLower(w), "/") {
				if asked(id) {
					a.ids = append(a.ids, id)
				}
			}
		}
	}
	return a, a.ids != nil
}

func (a answer) to(h tree.Hold) bool {
	return slices.ContainsFunc(a.ids, func(id string) bool { return strings.EqualFold(h.ID, id) })
}

// onlyAnswers: nothing in the comment is a remark, not even a text it quotes. Words after a yes may
// be a condition; a question that takes a typed answer sees to that itself.
func onlyAnswers(body string, hs []tree.Hold) bool {
	lines := strings.FieldsFunc(body, func(r rune) bool { return r == '\n' || r == '\r' })
	_, others := tree.SplitTyped(hs)
	return !slices.ContainsFunc(lines, func(l string) bool {
		a, ok := answerIn(l, hs)
		return strings.TrimSpace(l) != "" && (!ok || a.more && slices.ContainsFunc(others, a.to))
	})
}

// refuses: a line on the card starts with a no, and does not say that it is meant for another
// brief or for one of these questions.
func refuses(body string, hs []tree.Hold) bool {
	return slices.ContainsFunc(unquoted(body), func(l string) bool {
		words, no := refusal(l, true, false, nil)
		_, some := answerIn(l, hs)
		return no && !some && !slices.ContainsFunc(words, namesBrief)
	})
}

const (
	accepted  = "accepted"
	sentBack  = "sent-back"
	noAnswer  = "answer-missing"
	changed   = "answer-edited"
	withWords = "answer-conditional"
	mixed     = "answer-unclear"
	tooEarly  = "answer-too-early"
	elsewhere = "answer-elsewhere"
)

// ignored says why an answer does not count.
var ignored = map[string]string{
	changed:   "the comment that accepts it was edited, and the forge does not say by whom, or only members of the project can read it; write a new comment",
	withWords: "more words stand on the line that accepts it, and they may be a condition; write the line with nothing else on it",
	mixed:     "the comment that accepts it holds something else too, which may be a condition, or ends with the line \"On-behalf-of:\" that software writes; send the line with nothing beside it, in a new comment",
	tooEarly:  "it was accepted before the card had its present text; read it as it stands now and answer again",
	elsewhere: "it was answered on the decision issue, where the question is not shown; answer on the card",
}

// reply is what a human says to one question on the card: one of the words above, and when.
type reply struct {
	code string
	at   time.Time
}

// asked is what the current sign-off card says to each question. A close answers those that are
// not typed, unless they were sent back. The card is nil when none is current.
func (s *subject) asked(hs []tree.Hold) (card *tree.Issue, says []reply, why []Reason) {
	says = make([]reply, len(hs))
	for i, h := range hs {
		if says[i].code = accepted; h.Typed {
			says[i].code = noAnswer
		}
	}
	if len(hs) == 0 {
		return nil, nil, nil
	}
	if card, why = s.current(); card == nil || why != nil {
		return nil, says, why
	}
	_, cs, why := s.thread(card.Number)
	if why == nil && !card.History {
		why = unknown("card-unread", "operator", "the forge did not give the comments and edits of the card")
	}
	if why != nil {
		return nil, says, why
	}
	var elsewhereToo []reply
	if n := s.issue(); n != 0 && n != card.Number {
		_, cs, _ := s.thread(n) // an answer there counts for nothing: this only says why it is missing
		elsewhereToo = s.heard(card, cs, hs)
	}
	for i, r := range s.heard(card, cs, hs) {
		switch {
		case hs[i].Typed && r.code == "" && elsewhereToo != nil && elsewhereToo[i].code != "":
			says[i].code = elsewhere
		case hs[i].Typed && r.code != "" || r.code == sentBack:
			says[i] = r
		}
	}
	where, _ := s.places(scopeDelivery, 0) // what was not read there is reported with the sign-off
	for _, p := range where {
		cs, _ := s.comments(p)
		for i, r := range s.heard(card, cs, hs) {
			if r.code == sentBack && r.at.After(card.Created) && r.at.After(says[i].at) {
				says[i] = r
			}
		}
	}
	return card, says, nil
}

// saidNo: somebody who may decide has answered the current card with a no. It waits for new work
// then, not for them.
func (s *subject) saidNo() []Reason {
	hs := slices.Concat(s.asks(tree.OnCard(s.holds())), s.personal())
	card, why := s.current()
	if card == nil {
		return slices.DeleteFunc(why, func(r Reason) bool { return r.Code != "card-unread" })
	}
	_, says, why := s.asked(hs)
	if verdict(why).Result == fact.Unknown {
		return why // there may be a no on it
	}
	for i, r := range says {
		if r.code == sentBack {
			return fail(sentBack, "implementer", hs[i].ID+" was sent back")
		}
	}
	for _, r := range s.refused(card.Created, 0, scopeDelivery, "") {
		if r.Result == fact.Fail {
			return []Reason{r}
		}
	}
	if _, why := s.closed(); len(why) > 0 && why[0].Code == "approval-refused" {
		return why
	}
	return nil
}

// heard: the last line about a question decides, whatever it says.
func (s *subject) heard(card *tree.Issue, cs []tree.Comment, hs []tree.Hold) []reply {
	says, all := make([]reply, len(hs)), slices.Concat(hs, s.answerable()) // one line may answer others too
	for _, c := range s.inOrder(cs) {
		edited, plain, at := c.Edited || c.Internal, s.alone(&c, all), s.spokeAt(&c)
		c.Edited, c.Internal = false, false // an edited no is still a no, and so is one that few can read
		if _, no := s.author(&c, false); no != nil {
			continue
		}
		for _, line := range unquoted(c.Body) {
			a, ok := answerIn(line, all)
			code := accepted
			switch {
			case !a.yes:
				code = sentBack
			case edited:
				code = changed
			case a.more:
				code = withWords
			case !plain:
				code = mixed
			case !c.At.After(card.Created) || !c.At.After(card.BodyEdited):
				code = tooEarly
			}
			for i, h := range hs {
				if code == mixed && says[i].code != "" && !plainly(c.Body) {
					continue // nobody can tell that it was said at all, so what was said before stands
				}
				if ok && a.to(h) {
					says[i] = reply{code, at}
				}
			}
		}
	}
	return says
}

// answered asks, of the sign-off p, for a typed yes on the current card to every question that
// needs one, and that nothing is sent back. Where one is typed, p must be on that card too: no
// other place shows what is asked. A later approval line takes back what it can answer itself.
func (s *subject) answered(p proven, hs []tree.Hold) (out []Reason) {
	card, says, why := s.asked(hs)
	typed, _ := tree.SplitTyped(hs)
	switch {
	case card == nil && typed == nil:
		return nil // the sign-off itself says what it is worth
	case why != nil:
		return why
	case card == nil:
		return held(noAnswer, "human", "some questions take a typed answer on the sign-off card, and no current card asks them; wait for one")
	}
	place := "sign-off card #" + strconv.Itoa(card.Number)
	if typed != nil && card.Number != p.ref.issue {
		return held(elsewhere, "human", "some questions take a typed answer on "+place+", so answer and sign off there and nowhere else")
	}
	var missing []tree.Hold
	for i, h := range hs {
		line := "\"" + h.Yes() + "\""
		switch r := says[i]; {
		case h.Typed && slices.ContainsFunc(hs, func(x tree.Hold) bool { return x != h && strings.EqualFold(x.ID, h.ID) }):
			out = append(out, held("answer-ambiguous", "author", "two holds have the id "+h.ID+", so an answer fits both; give each its own")...)
		case r.code == noAnswer:
			missing = append(missing, h)
		case r.code == sentBack && !h.Typed && p.ref.comment != 0 && p.at.After(r.at):
		case r.code == sentBack:
			out = append(out, fail(sentBack, "implementer", h.ID+" was sent back; do what that comment asks for")...)
		case r.code != accepted:
			out = append(out, held(r.code, "human", h.ID+": "+ignored[r.code]+": "+line+" on "+place)...)
		}
	}
	if missing != nil {
		out = append(out, held(noAnswer, "human", "closing "+place+" approves nothing until each question marked there has a typed answer; missing, to be written alone on its line in a comment: \""+tree.YesTo(missing)+"\"")...)
	}
	return out
}

// Questions are those the brief's sign-off card still needs a typed yes to, and those a human sent
// back to the agents.
func (g *Gate) Questions(b *tree.Brief) (open, back []tree.Hold) {
	s := g.subject(b)
	hs := slices.Concat(s.asks(tree.OnCard(s.holds())), s.personal())
	_, says, _ := s.asked(hs)
	for i, h := range hs {
		switch says[i].code {
		case accepted:
		case sentBack:
			back = append(back, h)
		default:
			open = append(open, h)
		}
	}
	return open, back
}
