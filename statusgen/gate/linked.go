package gate

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/statusgen/workref"
)

// A ruling that somebody links is read by people: whoever links it answers for what it says, and the
// sign-off card and the reviewer of the change show its text. Here only the facts about it are judged,
// and whether the decision itself is a no.

// term is a word of a line, and the marks between it and the next.
type term struct{ word, after string }

// ends: a sentence does.
func (w term) ends() bool { return strings.ContainsAny(w.after, ".;!?") }

func terms(line string) (out []term) {
	for line = apostrophes.Replace(line); line != ""; {
		at := strings.IndexFunc(line, inName)
		if at < 0 {
			at = len(line)
		}
		if out != nil {
			out[len(out)-1].after += line[:at]
		}
		if line = line[at:]; line == "" {
			break
		}
		end := strings.IndexFunc(line, func(r rune) bool { return !inName(r) })
		if end < 0 {
			end = len(line)
		}
		for i, w := range strings.SplitAfter(line[:end], ":") { // "x/1:no" is two words, and "repo:x:1" one name
			if n := len(out) - 1; i > 0 && w != "" && !otherName(strings.TrimSuffix(out[n].word, ":")) {
				out[n].word += w
			} else if w != "" {
				out = append(out, term{word: w})
			}
		}
		line = line[end:]
	}
	for i := range out {
		out[i].word = strings.Trim(out[i].word, ":/-_")
	}
	return slices.DeleteFunc(out, func(w term) bool { return w.word == "" })
}

// What a word does where a decision is looked for. Every other word ends the search, and no program
// guesses what it says: see Later.
const (
	between = "between" // it may stand before the decision
	agreed  = "agreed"  // it says yes, so a no before it is one
	hollow  = "hollow"  // a no before it is one, and alone it says nothing
	noun    = "noun"    // a no before it is none
	mild    = "mild"    // a no that may be about the next word only
	no      = "no"
)

var deciding = func() map[string]string {
	out := map[string]string{}
	for as, list := range map[string][]string{
		between: {"i", "we", "do", "does", "please", "is", "are", "was", "be", "been", "am", "will", "would", "can", "could", "should",
			"must", "to", "for", "of", "on", "and", "so", "but", "still", "then", "the", "my", "answer", "decision", "ruling", "design"},
		agreed: {"approve", "approved", "accept", "accepted", "ratify", "ratified", "agree", "agreed", "ok", "okay"},
		hollow: {"go", "yet"},
		noun:   {"objection", "objections", "concern", "concerns", "problem", "problems", "say"},
		mild:   {"no", "not", "never", "cannot"},
		no:     {"n", "neither", "none", "nope", "denied", "veto", "vetoed", "nack", "unapproved", "disagree", "changed my mind", "on second thought", "on second thoughts"},
	} {
		for _, w := range list {
			out[w] = as
		}
	}
	return out
}()

// does is what the words from here on do, by the table and by the words that refuse anywhere.
func does(ws []term) string {
	for n := min(4, len(ws)); n > 0; n-- {
		var said []string
		for _, w := range ws[:n] {
			said = append(said, strings.ToLower(w.word))
		}
		if as := deciding[strings.Join(said, " ")]; as != "" {
			return as
		}
	}
	if _, refuses := refusal(ws[0].word, true, false, nil); refuses && strings.HasSuffix(strings.ToLower(ws[0].word), "nt") {
		return mild
	} else if refuses {
		return no
	}
	return ""
}

// option: a letter, a number, or both, as the answers to a question are called.
func option(w string) bool {
	w = strings.ToLower(w)
	return w == "option" || len(strings.Trim(w, "0123456789")) < 2 && w != "i"
}

// otherName: an id, a digest or a link, whatever it means.
func otherName(w string) bool {
	return namesBrief(w) || isDigest(w) || strings.Contains(w, "/") || strings.HasPrefix(strings.ToLower(w), "dr-")
}

// declines: the first word of a decision from here on refuses. behind: they are words behind a name,
// where one that refuses may belong to an explanation. naming: the no has to go on to name one of ours.
func declines(ws []term, ours func(string) bool, behind, naming bool) bool {
	loose, said := false, false
	for i, w := range ws {
		as := does(ws[i:])
		switch {
		case said && ours(w.word):
			return true
		case naming && (as == no || as == mild):
			said = true
		case naming && as != between && as != agreed && as != hollow:
			return false
		case naming:
		case as == no, as == mild && (i+1 == len(ws) || strings.Trim(w.after, " \t*_~`") != ""):
			return true
		case as == mild:
			next := ws[i+1].word
			if !loose {
				return does(ws[i+1:]) != noun && (ours(next) || !otherName(next))
			}
			then := does(ws[i+1:])
			return then == agreed || then == hollow || ours(next) || strings.EqualFold(w.word, "no") && (then == between || option(next) || otherName(next))
		case option(w.word), !ours(w.word) && otherName(w.word):
			loose = true
			continue // "1." is no sentence
		case ours(w.word):
			if i > 0 || !behind {
				behind = true
				continue
			}
		case as == between:
			loose = loose || behind && !slices.Contains([]string{"i", "we", "do", "please"}, strings.ToLower(w.word))
		default:
			return false
		}
		if w.ends() {
			return false
		}
	}
	return false
}

// turnedDown: the decision in a comment is a no. The first word that decides says it: at the start of
// the comment, or behind a name. A word further on that refuses is the reader's to weigh. here: the
// comment stands where a no needs no name.
func turnedDown(body string, ours func(string) bool, here bool) bool {
	first := here
	for _, line := range unquoted(body) {
		ws := terms(line)
		if len(ws) == 0 || strings.HasPrefix(line, workref.RulingSubjectPrefix) {
			continue
		}
		if first && declines(ws, ours, false, false) {
			at := slices.IndexFunc(ws, func(w term) bool { return ours(w.word) || otherName(w.word) || w.ends() && !option(w.word) })
			if at < 0 || ours(ws[at].word) || !otherName(ws[at].word) { // else it is a no to something else
				return true
			}
		}
		first = false
		for i, w := range ws {
			if ours(w.word) && declines(ws[i:], ours, true, false) || (i == 0 || strings.ContainsAny(ws[i-1].after, ",.;:!?(—–")) && declines(ws[i:], ours, false, true) {
				return true
			}
		}
	}
	return false
}

// linked reports whether a comment is the ruling that the brief, or its design record, links to.
func (s *subject) linked(c *tree.Comment) bool {
	return c.ID != 0 && slices.ContainsFunc(s.links(), func(r ref) bool { return r.comment == c.ID && strings.EqualFold(r.repo, s.t.Repo) })
}

// links are the rulings that the brief and its design record link to.
func (s *subject) links() (out []ref) {
	add := func(link string) {
		if r, ok := parseRef(link); ok {
			out = append(out, r)
		}
	}
	add(s.b.Ruling)
	for _, r := range s.t.Reg.Decisions {
		if link, _ := r.Fields["ruling"].(string); s.b.Design != "" && r.ID == s.b.Design {
			add(link)
		}
	}
	return out
}

// ownIssue: the decision issue is marked as that of this brief.
func (s *subject) ownIssue() bool {
	body, _, _ := s.thread(s.issue())
	return s.issue() != 0 && s.marked(body)
}

// ours: a name means the brief, or its design record.
func (s *subject) ours(name string) bool {
	return s.answersTo(name) || s.b.Design != "" && strings.EqualFold(name, s.b.Design)
}

// spokenOf: the comment names the brief, its design record or, in the line made for it, a revision.
func (s *subject) spokenOf(c *tree.Comment) bool {
	line, err := workref.ParseRulingSubject(c.Body)
	return line != nil || err != nil || slices.ContainsFunc(words(c.Body), s.ours)
}

// ruling judges the ruling that the brief links to. anyAnswer: a no is one too.
func (s *subject) ruling(anyAnswer bool) []Reason {
	if s.b.Ruling == "" || s.b.DecisionIssue == 0 {
		if why := s.unheard(); why != nil {
			return why
		}
		if why := s.refused(time.Time{}, 0, scopeDesign, ""); s.t.Forge != nil && why != nil && !anyAnswer {
			return why
		}
		return held("needs-ruling", "human", "no human ruling is recorded; "+s.askRuling())
	}
	r, ok := parseRef(s.b.Ruling)
	if !ok || r.issue != s.b.DecisionIssue {
		return fail("bad-ruling", "author", "the ruling is not a link to a comment on the decision issue")
	}
	c, body, why := s.find(r)
	if why != nil {
		return why
	}
	if _, why = s.author(c, false); why != nil {
		return why
	}
	refuses := turnedDown(c.Body, s.ours, true)
	switch {
	case !s.marked(body):
		return fail("wrong-issue", "author", "the issue is not marked as the decision issue of this brief")
	case !s.spokenOf(c):
		return fail("ruling-elsewhere", "human", "the ruling comment does not name this brief")
	case refuses && anyAnswer:
		return nil
	case refuses:
		return declined(decision{verdict: fact.Fail})
	}
	if why := s.sameRevision(c, r, scopeDesign); why != nil || anyAnswer {
		return why
	}
	return s.takenBack()
}

// affirms: the decision in a comment is a yes, or an option of the question. A question is neither.
func affirms(body string, ours func(string) bool) bool {
	first := true
	for _, line := range unquoted(body) {
		ws := terms(line)
		for at := range ws {
			if (at > 0 || !first) && !ours(ws[at].word) {
				continue
			}
			for i := at; i < len(ws); i++ {
				w := ws[i]
				as := does(ws[i:])
				if as == agreed || option(w.word) && (i+1 == len(ws) || strings.TrimSpace(w.after) != "") {
					end := slices.IndexFunc(ws[i:], term.ends)
					return end < 0 || !strings.Contains(ws[i+end].after, "?")
				}
				if as != between && !option(w.word) && !ours(w.word) && !otherName(w.word) || w.ends() {
					break
				}
			}
		}
		first = first && len(ws) == 0
	}
	return false
}

// takenBack: a person turned the design down, and has not said yes since. A ruling that is linked is
// such a yes when it says so.
func (s *subject) takenBack() []Reason {
	var yes time.Time
	on := 0
	for _, r := range s.links() {
		if !strings.EqualFold(r.repo, s.t.Repo) {
			continue
		}
		on = r.issue
		if c, _, why := s.find(r); why == nil && c.At.After(yes) && affirms(c.Body, s.ours) {
			if _, why := s.author(c, false); why == nil {
				yes = c.At
			}
		}
	}
	return s.denied(on, scopeDesign, "", func(v voice) bool { return v.first && v.at.After(yes) })
}

func (g *Gate) link(p place, c *tree.Comment) string {
	return "https://github.com/" + g.t.Repo + "/" + map[bool]string{false: "issues", true: "pull"}[p.change] + "/" + strconv.Itoa(p.number) + "#issuecomment-" + strconv.FormatInt(c.ID, 10)
}

// Later are the words of people about the brief since the ruling that it links to, where they neither
// approve something nor are understood as a no. No program knows what they mean, so they stop nothing
// and are shown to whoever moves, reviews or signs the brief. So is a no that only that ruling ended.
func (g *Gate) Later(b *tree.Brief) (out []string) {
	s := g.subject(b)
	var after time.Time
	on := 0
	for _, r := range s.links() {
		if c, _, why := s.find(r); why == nil {
			on = r.issue
			if c.At.After(after) {
				after = c.At
			}
		}
	}
	if after.IsZero() {
		return nil
	}
	if v, ok, _ := s.standing(on, scopeDesign, "", func(v voice) bool { return v.first && !v.at.After(after) }); ok {
		out = append(out, v.login+" said no before the ruling: "+v.link)
	}
	where, _ := s.places(scopeDelivery, on)
	for _, p := range where {
		cs, _ := s.comments(p) // what was not read holds every move that it could stop
		own := !p.change && (p.number != s.issue() || s.ownIssue())
		for _, c := range cs {
			wrote := c
			c.Edited = false
			if who, why := s.author(&c, false); why == nil && s.spokeAt(&wrote).After(after) && (own || s.spokenOf(&c)) &&
				!s.linked(&c) && !s.alone(c.Body, s.answerable()) && !turnedDown(c.Body, s.ours, own) {
				out = append(out, who+" wrote on this brief after the ruling: "+s.link(p, &c))
			}
		}
	}
	return out
}

// inOrder is a copy of the comments, as they were last said.
func (g *Gate) inOrder(cs []tree.Comment) []tree.Comment {
	return slices.SortedStableFunc(slices.Values(cs), func(a, b tree.Comment) int { return g.spokeAt(&a).Compare(g.spokeAt(&b)) })
}

// ruledBy judges the ruling that a design record links to, or a brief that rests on it.
func (g *Gate) ruledBy(rec *tree.Record, name string, r ref) []Reason {
	c, _, why := g.find(r)
	if why != nil {
		return why
	}
	who, why := g.author(c, false)
	if why != nil {
		return why
	}
	if !unnamed(name) && who != name {
		return fail("needs-design", "author", "the design record "+rec.ID+" says that "+name+" decided it, and "+who+" wrote the ruling")
	}
	var on []*subject
	for _, b := range g.head.all {
		if b.Design == rec.ID {
			on = append(on, g.subject(b))
		}
	}
	is := func(name string) bool {
		return strings.EqualFold(name, rec.ID) || slices.ContainsFunc(on, func(s *subject) bool { return s.answersTo(name) })
	}
	if turnedDown(c.Body, is, true) {
		return fail("approval-refused", "human", "the ruling declines the design record "+rec.ID)
	}
	if why := g.declined(rec, is, c, r.issue); why != nil {
		return why
	}
	line, bad := workref.ParseRulingSubject(c.Body)
	if line == nil && bad == nil && slices.ContainsFunc(words(c.Body), func(w string) bool { return strings.EqualFold(w, rec.ID) }) {
		return nil // a record has no revision to name
	}
	why = held("needs-design", "human", "the ruling names neither the design record nor a brief that cites it; comment \"approve "+rec.ID+"\" and link that")
	for _, s := range on {
		if s.spokenOf(c) {
			if why = s.sameRevision(c, r, scopeDesign); why == nil {
				return nil
			}
		}
	}
	return why
}

// declined: on the issue where the design record was ruled on, the last word of a person about it is a
// no.
func (g *Gate) declined(rec *tree.Record, is func(string) bool, ruling *tree.Comment, on int) (why []Reason) {
	_, cs, unheard := g.thread(on)
	settled := affirms(ruling.Body, is)
	for _, c := range g.inOrder(cs) {
		at, edited := g.spokeAt(&c), c.Edited
		c.Edited = false
		if _, why := g.author(&c, false); why != nil || c.ID == ruling.ID || settled && at.Before(ruling.At) {
			continue
		}
		if turnedDown(c.Body, is, true) {
			why = fail("approval-refused", "human", "the comment "+g.link(place{number: on}, &c)+" by "+c.Author.Login+" declines the design record "+rec.ID+", and nobody has said yes to it since")
		} else if !edited && slices.ContainsFunc(g.decisions(&c, is, nil), func(d decision) bool { return d.verdict == fact.Pass }) {
			why = nil
		}
	}
	return append(why, unheard...)
}
