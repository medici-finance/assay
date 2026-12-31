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
		if strings.TrimLeft(out[i].word, ":") != "-1" {
			out[i].word = strings.Trim(out[i].word, ":/-_")
		} else {
			out[i].word = "-1"
		}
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
	ending  = "ending" // the brief is not to be done at all
	object  = "object" // what an ending may be said of, when it does not name the brief
	reason  = "reason" // what may follow, for it says why
)

type meanings map[string]string

func means(table map[string][]string) meanings {
	out := meanings{}
	for as, list := range table {
		for _, w := range list {
			out[w] = as
		}
	}
	return out
}

var (
	deciding = means(map[string][]string{
		between: {"i", "we", "do", "does", "please", "is", "are", "was", "be", "been", "am", "will", "would", "can", "could", "should",
			"must", "to", "for", "of", "on", "and", "so", "but", "still", "then", "the", "my", "answer", "decision", "ruling", "design", "approval"},
		agreed: {"approve", "approved", "accept", "accepted", "ratify", "ratified", "agree", "agreed", "ok", "okay"},
		hollow: {"go", "yet"},
		noun:   {"objection", "objections", "concern", "concerns", "problem", "problems", "say"},
		mild:   {"no", "not", "never", "cannot", "later", "postponed"},
		no: {"n", "neither", "none", "nope", "nein", "denied", "veto", "vetoed", "nack", "-1", "unapproved", "disagree", "postpone",
			"changed my mind", "on second thought", "on second thoughts", "thumbs down", "thumbs-down", "thumbsdown",
			"withheld", "nah", "needs changes", "needs rework", "needs work", "needs more work", "send it back", "send this back", "sent back", "take my yes back", "take back my yes"},
	})
	endings = means(map[string][]string{
		between: {"now", "just", "yes", "has", "have"},
		ending: {"withdraw", "withdrawn", "withdrawing", "withdrawal", "drop", "dropped", "close", "closed", "stop", "stopped", "supersede",
			"superseded", "retire", "retired", "cancel", "cancelled", "canceled", "abandon", "abandoned", "kill", "scrap", "scrapped",
			"delete", "remove", "obsolete", "wont do", "not needed", "no longer needed", "no longer need", "not needed any more"},
		object: {"it", "this", "them", "both", "all", "brief", "the brief", "this brief", "the work", "this work", "all of them"},
		reason: {"as", "by", "in favour of", "in favor of", "because", "since", "for", "now", "please", "entirely"},
	})
)

// does is what the words from here on do, by the table and by the words that refuse anywhere.
func does(ws []term) string {
	if as, _ := deciding.of(ws); as != "" {
		return as
	}
	if _, refuses := refusal(ws[0].word, true, false, nil); refuses && strings.HasSuffix(strings.ToLower(ws[0].word), "nt") {
		return mild
	} else if refuses {
		return no
	}
	return ""
}

// of finds the longest entry that these words start with, and how many they are.
func (m meanings) of(ws []term) (string, int) {
	for n := min(4, len(ws)); n > 0; n-- {
		var said []string
		for _, w := range ws[:n] {
			said = append(said, strings.ToLower(w.word))
		}
		if as := m[strings.Join(said, " ")]; as != "" {
			return as, n
		}
	}
	return "", 0
}

// withdraws: a sentence, or a part of one, says that the brief is not to be done at all. That is what
// a withdrawal needs, and no yes to the work. Where the comment also says not to, it asks for nothing.
func withdraws(body string, ours func(string) bool, here bool) bool {
	found := false
	for _, line := range unquoted(body) {
		ws := terms(line)
		named := here || slices.ContainsFunc(ws, func(w term) bool { return ours(w.word) })
		from := 0 // where the sentence starts
		for i := range ws {
			if i > 0 && ws[i-1].ends() {
				from = i
			}
			if _, n := endings.of(ws[i:]); n < 2 && does(ws[i:]) == mild && slices.ContainsFunc(sentence(ws[i:]), endingWord) {
				return false
			}
			if named && (i == from || strings.ContainsAny(ws[i-1].after, ",:(—–") || ours(ws[i-1].word)) {
				found = found || endsIt(ws[from:i], sentence(ws[i:]), ours)
			}
		}
	}
	return found
}

// stops: a line has a word that ends something. A comment that does not name the brief says it on the
// brief's own issue, and not in the line that decides another brief there.
func (s *subject) stops(body string, own bool) bool {
	mine := slices.ContainsFunc(words(body), s.ours)
	return slices.ContainsFunc(unquoted(body), func(line string) bool {
		ws := terms(line)
		return slices.ContainsFunc(ws, endingWord) && (mine || own && !s.endsAnother(ws))
	})
}

// endsAnother: the line starts with "x/2: withdraw" or is "withdraw x/2", ends nothing else, and the
// issue is made for that brief too.
func (s *subject) endsAnother(ws []term) bool {
	at := slices.IndexFunc(ws, endingWord)
	if len(ws) < 2 || at > 1 || at == 0 && len(ws) > 2 || slices.ContainsFunc(ws[at+1:], endingWord) {
		return false
	}
	b := s.t.ByID[fact.ID(ws[1-at].word)]
	issue, _, _ := s.thread(s.issue())
	return b != nil && s.subject(b).marked(issue)
}

func endingWord(w term) bool { return endings[strings.ToLower(w.word)] == ending }

func sentence(ws []term) []term {
	if end := slices.IndexFunc(ws, term.ends); end >= 0 {
		return ws[:end+1]
	}
	return ws
}

// endsIt: this part of a sentence, after what stands before it, ends the brief and nothing else.
func endsIt(before, ws []term, ours func(string) bool) bool {
	if len(ws) == 0 || strings.Contains(ws[len(ws)-1].after, "?") {
		return false
	}
	about := true // the last name before it, if any, is ours
	name := func(w string) bool { return ours(w) || otherName(w) }
	for _, w := range before {
		if name(w.word) {
			about = ours(w.word)
		}
	}
	for i, w := range ws {
		as, n := endings.of(ws[i:])
		if as == ending {
			return about && ofTheBrief(ws[i+n-1:], ours)
		}
		if about = about || ours(w.word); as != between && as != object && !ours(w.word) && !option(w.word) && does(ws[i:]) != between && does(ws[i:]) != agreed {
			return false
		}
	}
	return false
}

// ofTheBrief: the ending, which comes first here, is said of the brief alone, and only a reason follows.
func ofTheBrief(ws []term, ours func(string) bool) bool {
	rest := ws[1:]
	stops := func(w term) bool { return strings.Trim(w.after, " \t*_~`") != "" }
	if len(rest) == 0 || stops(ws[0]) {
		return true
	}
	if as, n := endings.of(rest); as == object {
		if stops(rest[n-1]) {
			return true
		}
		rest = rest[n:]
	} else if ours(rest[0].word) || otherName(rest[0].word) {
		all := slices.IndexFunc(rest, func(w term) bool {
			return !ours(w.word) && !otherName(w.word) && !strings.EqualFold(w.word, "and")
		})
		if all < 0 {
			all = len(rest)
		}
		if !slices.ContainsFunc(rest[:all], func(w term) bool { return ours(w.word) }) {
			return false
		}
		rest = rest[all:]
	}
	if len(rest) == 0 {
		return true
	}
	as, n := endings.of(rest)
	return as == reason && !(strings.EqualFold(rest[0].word, "by") && slices.ContainsFunc(rest[n:], func(w term) bool { return ours(w.word) }))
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
		case as == no && loose && i+1 < len(ws) && otherName(ws[i+1].word) && !slices.ContainsFunc(ws[i:], func(w term) bool { return ours(w.word) }):
			return false // it is about another one
		case as == no, as == mild && (i+1 == len(ws) || strings.Trim(w.after, " \t*_~`") != ""):
			return true
		case as == mild:
			next := ws[i+1].word
			if !loose {
				return does(ws[i+1:]) != noun && (ours(next) || !otherName(next))
			}
			then, at := does(ws[i+1:]), i
			if strings.EqualFold(ws[i-1].word+w.word, "donot") {
				at--
			}
			if at > 0 && option(ws[at-1].word) && (at < i || strings.EqualFold(w.word, "dont")) {
				return true // "1a: do not build it" is an order, "1a: we do not need it" is none
			}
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
// comment stands where a no needs no name. A known commit is no other thing that the no could be to.
func (g *Gate) turnedDown(body string, ours func(string) bool, here bool) bool {
	if withdraws(body, ours, here) {
		return true
	}
	other := func(w string) bool { return otherName(w) && !g.isCommit(w) }
	first := here
	for _, line := range unquoted(body) {
		ws := terms(line)
		if len(ws) == 0 || strings.HasPrefix(line, workref.RulingSubjectPrefix) {
			continue
		}
		if first && declines(ws, ours, false, false) {
			at := slices.IndexFunc(ws, func(w term) bool { return ours(w.word) || other(w.word) || w.ends() && !option(w.word) })
			if at < 0 || ours(ws[at].word) || !other(ws[at].word) { // else it is a no to something else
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

// yesAndNo: the comment opens with an approval that is, or may be, one of the brief, and no part of it
// refuses the brief. A no in it may be a condition or a limit of the yes, so it is no refusal, and the
// yes is no approval.
func yesAndNo(body string, ours func(string) bool) bool {
	return opensWithYes(body, ours) && !withdraws(body, ours, true) && !slices.ContainsFunc(unquoted(body), func(line string) bool {
		ws := terms(line)
		for i := range ws {
			if (i == 0 || strings.ContainsAny(ws[i-1].after, partEnds+":") || ours(ws[i-1].word) || slices.Contains([]string{"but", "and"}, strings.ToLower(ws[i-1].word))) && refusesIt(ws[i:], ours) {
				return true
			}
		}
		return false
	})
}

const partEnds = ",.;!?(—–"

// opensWithYes: the first line approves something, and it is not only another brief.
func opensWithYes(body string, ours func(string) bool) bool {
	for _, line := range unquoted(body) {
		ws := terms(line)
		if len(ws) == 0 || strings.HasPrefix(line, workref.RulingSubjectPrefix) {
			continue
		}
		named := len(ws) > 1 && ours(ws[0].word) // "x/1: approved, but ..."
		if named {
			ws = ws[1:]
		}
		for len(ws) > 1 && slices.Contains([]string{"i", "we", "yes"}, strings.ToLower(ws[0].word)) {
			ws = ws[1:]
		}
		n, plain := approves(ws)
		if whole := sentence(ws); n == 0 || strings.Contains(whole[len(whole)-1].after, "?") {
			return false
		}
		end := slices.IndexFunc(ws, func(w term) bool { return strings.ContainsAny(w.after, partEnds) }) + 1
		if end == 0 {
			end = len(ws)
		}
		if named {
			return end <= n
		} else if len(ws) > n && slices.Contains([]string{no, mild}, does(ws[n:])) {
			return false
		}
		part, rest := ws[:end], ws[end:]
		has := func(ws []term, f func(string) bool) bool {
			return slices.ContainsFunc(ws, func(w term) bool { return f(w.word) })
		}
		if !plain { // it may answer somebody, so it has to go on to the brief, and to nothing that is said of it
			for n < end && !ours(part[n].word) && (does(part[n:]) == between || slices.Contains([]string{"with", "brief", "delivery"}, strings.ToLower(part[n].word))) {
				n++
			}
			if n == end || !ours(part[n].word) {
				return false
			}
			n++
			for n < end && slices.Contains([]string{"delivery", "design", "only", "now", "today"}, strings.ToLower(part[n].word)) {
				n++
			}
			return n == end || strings.EqualFold(part[n].word, "but") // any other word goes on to say something of the brief
		}
		return has(part, ours) || !has(part, namesBrief) && (!has(part, otherName) || !has(rest, ours))
	}
	return false
}

// approves counts the words of a yes that a line starts with. plain: it is one in any place.
func approves(ws []term) (n int, plain bool) {
	switch w := strings.ToLower(ws[0].word); w {
	case "approve", "approved", "accept", "accepted", "ratify", "ratified":
		return 1, true
	case "ok", "okay", "agree", "agreed", "lgtm", "to": // of "yes to"
		return 1, false
	case "go":
		if len(ws) > 1 && strings.EqualFold(ws[1].word, "ahead") {
			return 2, false
		}
	}
	return 0, false
}

// refusesIt: a part of a sentence is a no to the brief, or to nothing else that it names: "hold",
// "not yet", "do not build it before Monday".
func refusesIt(ws []term, ours func(string) bool) bool {
	i := 0
	for i < len(ws) && does(ws[i:]) == between {
		i++
	}
	// closes: from here on there is nothing, the brief, or only when or why.
	closes := func(at int, bare bool) bool {
		if at >= len(ws) || at > 0 && strings.Trim(ws[at-1].after, " \t*_~`") != "" {
			return bare
		}
		if as, n := endings.of(ws[at:]); as == object {
			at, bare = at+n, true
		} else if ours(ws[at].word) {
			at, bare = at+1, true
		}
		if at >= len(ws) || strings.Trim(ws[at-1].after, " \t*_~`") != "" {
			return bare
		}
		as, _ := endings.of(ws[at:])
		return bare && (as == reason || slices.Contains([]string{"until", "till", "before", "yet", "on", "off", "back"}, strings.ToLower(ws[at].word)))
	}
	if i >= len(ws) {
		return false
	}
	switch does(ws[i:]) {
	case no:
		_, n := deciding.of(ws[i:])
		i += max(n, 1)
		return closes(i, true) || i < len(ws) && ours(ws[i].word)
	case mild:
		if i+1 == len(ws) || strings.Trim(ws[i].after, " \t*_~`") != "" {
			return true
		}
		next := does(ws[i+1:])
		if strings.HasPrefix(strings.ToLower(ws[i].word), "dont") || i > 0 && strings.EqualFold(ws[i-1].word+ws[i].word, "donot") {
			if slices.Contains([]string{"merge", "land", "start", "begin", "build", "ship", "deploy", "proceed", "continue", "close"}, strings.ToLower(ws[i+1].word)) && closes(i+2, true) {
				return true
			}
		}
		return next == hollow || next == agreed || strings.EqualFold(ws[i].word, "no") && strings.EqualFold(ws[i+1].word, "to") && closes(i+2, false) ||
			next != no && closes(i+2, false)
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

// ruling judges the ruling that the brief links to, for an act of this scope: the design is to be built,
// or the brief to be withdrawn. Without one, any answer of a person will do.
func (s *subject) ruling(scope string) []Reason {
	if s.b.Ruling == "" || s.b.DecisionIssue == 0 {
		if why := s.unheard(); why != nil {
			return why
		}
		if why := s.refused(time.Time{}, 0, scopeDesign, ""); s.t.Forge != nil && why != nil && scope == scopeDesign {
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
	refuses := s.turnedDown(c.Body, s.ours, true)
	switch {
	case !s.marked(body):
		return fail("wrong-issue", "author", "the issue is not marked as the decision issue of this brief")
	case !s.spokenOf(c):
		return fail("ruling-elsewhere", "human", "the ruling comment does not name this brief")
	case scope == scopeWithdraw && !withdraws(c.Body, s.ours, true):
		return held("needs-human", "human", "the ruling does not say that this brief is withdrawn; a person must comment \"approve "+string(s.b.ID)+" withdraw\"")
	case scope == scopeWithdraw:
		return s.denied(r.issue, scopeWithdraw, "", func(v voice) bool { return v.at.After(c.At) })
	case refuses && scope == "":
		return nil
	case refuses:
		return declined(decision{verdict: fact.Fail, mixed: yesAndNo(c.Body, s.ours)})
	}
	if why := s.sameRevision(c, r, scopeDesign); why != nil || scope == "" {
		return why
	}
	return s.takenBack()
}

// affirms: the decision in a comment is a yes, or an option of the question. A question is neither.
func (g *Gate) affirms(body string, ours func(string) bool) bool {
	if g.turnedDown(body, ours, true) {
		return false
	}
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
		if c, _, why := s.find(r); why == nil && c.At.After(yes) && s.affirms(c.Body, s.ours) {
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
		out = append(out, "a person said no before the ruling: "+v.link)
	}
	where, _ := s.places(scopeDelivery, on)
	for _, p := range where {
		cs, _ := s.comments(p) // what was not read holds every move that it could stop
		own := !p.change && (p.number != s.issue() || s.ownIssue())
		for _, c := range cs {
			wrote := c
			c.Edited, c.Internal = false, false
			if who, why := s.author(&c, false); why == nil && s.spokeAt(&wrote).After(after) && (own || s.spokenOf(&c)) &&
				!s.linked(&c) && !s.alone(&c, s.answerable()) && !s.turnedDown(c.Body, s.ours, own) {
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
	if yesAndNo(c.Body, is) && g.turnedDown(c.Body, is, true) {
		return declined(decision{mixed: true})
	} else if g.turnedDown(c.Body, is, true) {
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
	settled := g.affirms(ruling.Body, is)
	for _, c := range g.inOrder(cs) {
		at, edited := g.spokeAt(&c), c.Edited || c.Internal
		c.Edited, c.Internal = false, false
		if _, why := g.author(&c, false); why != nil || c.ID == ruling.ID || settled && at.Before(ruling.At) {
			continue
		}
		if yesAndNo(c.Body, is) && g.turnedDown(c.Body, is, true) {
			why = held("approval-mixed", "human", "the comment "+g.link(place{number: on}, &c)+" opens with an approval and says no to something as well, so a person has to say what holds for the design record "+rec.ID)
		} else if g.turnedDown(c.Body, is, true) {
			why = fail("approval-refused", "human", "the comment "+g.link(place{number: on}, &c)+" declines the design record "+rec.ID+", and nobody has said yes to it since")
		} else if !edited && slices.ContainsFunc(g.decisions(&c, is, nil, true), func(d decision) bool { return d.verdict == fact.Pass }) {
			why = nil
		}
	}
	return append(why, unheard...)
}
