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

// plainly: the whole comment is text that reads as it was typed. With a quote, code, a tag or a mark
// that a later line closes nobody can tell from the text alone what its author said, so it gives no
// yes. A no counts wherever it stands.
func plainly(body string) bool {
	return !slices.ContainsFunc(typedLines(body), func(line string) bool {
		text := strings.TrimLeft(line, " ")
		return strings.TrimSpace(line) != "" && (len(line)-len(text) > 3 || text[0] == '\t' || quotes(text)) ||
			strings.Contains(line, "```") || strings.Contains(line, "~~~") || opensTag(line) ||
			strings.Count(line, "`")%2 != 0 || strings.Count(line, "~~")%2 != 0
	})
}

// quotes: the line, or an item of a list in it, starts with a quote mark.
func quotes(text string) bool {
	for {
		text = strings.TrimSpace(text)
		if strings.HasPrefix(text, ">") {
			return true
		}
		mark, rest, more := strings.Cut(text, " ")
		if n := strings.TrimRight(mark, ".)"); !more || !slices.Contains([]string{"-", "*", "+"}, mark) && (n == mark || strings.Trim(n, "0123456789") != "") {
			return false
		}
		text = rest
	}
}

func typedLines(body string) []string {
	return strings.Split(strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n"), "\n")
}

// unquoted is every line but those with a quote mark: where a no is looked for.
func unquoted(body string) (out []string) {
	for _, l := range typedLines(body) {
		if !quotes(l) {
			out = append(out, strings.TrimSpace(l))
		}
	}
	return out
}

// alone: the comment is nothing but lines that say yes, each in the form that is asked for.
func (g *Gate) alone(body string, hs []tree.Hold) bool {
	return plainly(body) && !slices.ContainsFunc(typedLines(body), func(l string) bool {
		a, answers := answerIn(l, hs)
		ds := g.approval(l)
		return strings.TrimSpace(l) != "" && (!answers || !a.yes || a.more) && (len(ds) == 0 || ds[0].verdict != fact.Pass) &&
			!strings.HasPrefix(strings.TrimSpace(l), workref.RulingSubjectPrefix)
	})
}

// refusal: the line starts with a word that refuses, or anywhere: it has one in it. Marks, numbers
// and names do not count as its start. all: take the words that refuse since the cutover too. words
// are those of the line that may be names.
func refusal(line string, all, anywhere bool, named func(string) bool) (words []string, ok bool) {
	words = namesIn(strings.NewReplacer("n't", "nt", "n’t", "nt", "N'T", "nt").Replace(line))
	back := slices.ContainsFunc(words, func(w string) bool { return strings.EqualFold(w, "back") })
	first := true
	for i, name := range words {
		w := strings.ToLower(name)
		switch {
		case strings.Trim(w, "0123456789") == "", strings.Contains(w, "/"), strings.Contains(w, ":"), named != nil && named(name):
			continue
		case anywhere && w == "no" && i+1 < len(words) && strings.EqualFold(words[i+1], "to"):
			return words, true
		case slices.Contains(noes, w), all && slices.Contains(alsoNoes, w), back && slices.Contains(returns, w), first && w == "no":
			return words, true
		case !anywhere:
			return nil, false
		}
		first = false
	}
	return nil, false
}

var (
	noes     = []string{"reject", "rejected", "decline", "declined", "hold"}
	alsoNoes = []string{"not", "never", "cannot", "stop", "wait", "revoke", "revoked", "withdraw", "withdrawn",
		"refuse", "refused", "disapprove", "disapproved", "pause", "cancel", "abort", "rejecting", "holding", "on-hold",
		"dont", "doesnt", "didnt", "cant", "wont", "isnt", "arent", "wasnt", "shouldnt", "mustnt"}
	returns = []string{"send", "sent", "take", "taken", "taking", "took"}
)

// sinceCutover: from then on a ruling names its revision, and a no is heard anywhere in a line that
// names the brief. What was said before is read as it was meant to be read then.
func (g *Gate) sinceCutover(c *tree.Comment) bool {
	before, _ := workref.BeforeCutover(g.spokeAt(c).Format(time.RFC3339))
	return !before
}

// namesIn are the words of a line that may be a name, ids whole.
func namesIn(line string) (out []string) {
	for _, w := range strings.FieldsFunc(line, func(r rune) bool {
		return r != '/' && r != '-' && r != '_' && r != ':' && (r < '0' || r > '9') && (r|0x20 < 'a' || r|0x20 > 'z')
	}) {
		out = append(out, strings.Trim(w, ":/-_"))
	}
	return out
}

// spokeAt is when a comment said what it says now. An edited one said it with the edit; when that was
// is not always known, and then it is taken for the last word.
func (g *Gate) spokeAt(c *tree.Comment) time.Time {
	switch {
	case !c.Edited:
		return c.At
	case c.EditedAt.After(c.At):
		return c.EditedAt
	}
	return g.t.Now.AddDate(100, 0, 0)
}

// place is an issue or a pull request on which somebody may decide about the brief. One number can
// mean one of each.
type place struct {
	number int
	change bool
}

func (s *subject) comments(p place) ([]tree.Comment, []Reason) {
	if !p.change {
		_, cs, why := s.thread(p.number)
		return cs, why
	}
	if s.t.Forge == nil {
		return nil, unknown("forge-unread", "operator", "the forge was not read, so no approval can be proven")
	}
	miss := s.t.Forge.Missing["comments change "+strconv.Itoa(p.number)]
	if pr := s.t.Forge.PRs[p.number]; pr != nil && miss == "" {
		if cs, read := pr.Comments.All(); read {
			return cs, nil
		}
	}
	return nil, unknown("forge-unread", "operator", strings.TrimSuffix("the comments on pull request "+strconv.Itoa(p.number)+" were not read from the forge: "+miss, ": "))
}

// places are where somebody may have decided about the brief: its issue, its cards, the pull requests
// that delivered it, and where else the approval in question was given.
func (s *subject) places(scope string, on int) (out []place, why []Reason) {
	add := func(p place) {
		if p.number != 0 && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	add(place{number: s.issue()})
	f := s.t.Forge
	issue := f == nil || f.PRs[on] == nil || f.Issues[on] != nil
	if issue {
		add(place{number: on})
	}
	if f != nil && f.PRs[on] != nil {
		// Where a number can mean one of each, one that nobody read is not where this was said.
		if _, why := s.comments(place{on, true}); why == nil || !issue {
			add(place{on, true})
		}
	}
	for _, i := range s.cards() {
		add(place{number: i.Number})
	}
	if kinds[scope].first {
		return out, nil
	}
	ns, why := s.deliveredIn()
	for _, n := range ns {
		add(place{n, true})
	}
	return out, why
}

// deliveredIn are the pull requests of this repository that delivered the work.
func (s *subject) deliveredIn() (out []int, why []Reason) {
	if s.t.Forge == nil {
		return nil, nil
	}
	for _, m := range s.work() {
		if m.there != nil || m.commit != nil && s.isLanded(m.commit.Hash) != fact.Pass {
			continue
		}
		if m.number > 0 {
			out = append(out, m.number)
			if pr := s.t.Forge.PRs[m.number]; pr == nil || m.commit == nil || pr.Merge == m.commit.Hash {
				continue
			}
		}
		if m.commit == nil {
			continue
		}
		c, bad := s.signed(m.commit) // its title names no pull request, or another one's
		if bad != nil {
			why = append(why, bad...)
			continue
		}
		changes, read := c.Changes.All()
		if !read {
			why = append(why, unknown("forge-unread", "operator", "which pull request delivered commit "+short(m.commit.Hash)+" was not read")...)
		}
		for _, ch := range changes {
			out = append(out, ch.Number)
		}
	}
	return out, why
}

// voice is what a person who may decide said about one scope of the brief.
type voice struct {
	at    time.Time
	login string
	no    bool
	all   bool // a no that names no scope, or a yes that takes such a no back and says no more here
	other bool // a yes with something else beside it: it takes an earlier yes back, and is none itself
	bound string
}

// voices are the words of people about the scope, in every place. Where nobody could look there may
// be a no.
func (s *subject) voices(on int, scope string) (out []voice, unheard []Reason) {
	if why := s.t.Forge.Unread("cards"); why != "" && s.t.Forge != nil && scope == scopeDelivery {
		unheard = unknown("card-unread", "operator", "the sign-off cards were not read, and one may hold a refusal: "+why)
	}
	ours, hs := map[int]bool{}, s.answerable()
	for _, i := range s.cards() {
		ours[i.Number] = true
	}
	where, why := s.places(scope, on)
	unheard = append(unheard, why...)
	for _, p := range where {
		cs, why := s.comments(p)
		own := false
		if !p.change && p.number == s.issue() {
			body, _, _ := s.thread(p.number)
			own = s.marked(body)
		}
		if p.number != s.issue() || p.change || s.b.HomedIn == "" || strings.EqualFold(s.b.HomedIn, s.t.Repo) || s.unheard() == nil {
			unheard = append(unheard, why...)
		}
		for _, c := range cs {
			var said []voice
			for _, d := range s.decides(&c) {
				if d.option && !s.sinceCutover(&c) {
					continue
				}
				v := voice{at: s.spokeAt(&c), login: c.Author.Login, other: d.verdict == fact.Unknown, bound: d.bound}
				v.no = !v.other && d.verdict != fact.Pass
				v.all = v.no && d.scope == "" || !d.covers(scope)
				switch {
				case v.other && (!plainly(c.Body) || !d.covers(scope)), d.verdict == fact.Pass && c.Edited:
					continue
				case !d.covers(scope) && (v.no || v.other || !d.covers(scopeDesign) && !d.covers(scopeDelivery)):
					continue
				}
				said = append(said, v)
			}
			if scope == scopeDelivery && !p.change && ours[p.number] && refuses(c.Body, hs) { // on its card a no need not name the brief
				said = append(said, voice{at: s.spokeAt(&c), login: c.Author.Login, no: true})
			}
			if own && s.sinceCutover(&c) && refuses(c.Body, hs) { // nor on its own issue
				said = append(said, voice{at: s.spokeAt(&c), login: c.Author.Login, no: true, all: true})
			}
			if len(said) == 0 {
				continue
			}
			c.Edited = false // an edited refusal is still a refusal
			if _, why := s.author(&c, false); why == nil {
				out = append(out, said...)
			} else if why[0].Result == fact.Unknown && slices.ContainsFunc(said, func(v voice) bool { return v.no }) {
				unheard = append(unheard, why...)
			}
		}
	}
	return out, unheard
}

// about: words on the scope that name one thing speak of the other too.
func about(scope, one, other string) bool {
	return !kinds[scope].several || one == "" || other == "" || one == other
}

func (v voice) refuses(scope, bound string) bool {
	return v.no && (v.all || about(scope, v.bound, bound))
}

// refusal says who refused, and what takes it back.
func (s *subject) refusal(v voice, scope, bound string) []Reason {
	what := "declines, or sets a condition"
	if v.all {
		what = "says no and does not say to what, so it is about the whole brief"
	}
	if scope == scopeDelivery && bound == "" {
		bound = tree.HoldsDigest(s.asks(tree.OnCard(s.b.Holds)))
	}
	return fail("approval-refused", "human", "a later comment by "+v.login+" "+what+"; to take it back, a person writes \""+
		strings.TrimSpace("approve "+string(s.b.ID)+" "+scope+" "+bound)+"\" in a new comment, with nothing beside it")
}

// refused looks for a no after a time, by anyone who may decide.
func (s *subject) refused(after time.Time, on int, scope, bound string) []Reason {
	said, unheard := s.voices(on, scope)
	for _, v := range said {
		if v.at.Before(after) {
			continue
		} else if v.refuses(scope, bound) {
			return s.refusal(v, scope, bound)
		} else if v.other && v.at.After(after) && about(scope, v.bound, bound) {
			return unclear()
		}
	}
	return unheard
}

// overruled: a person said no to this, or to all of its kind, and no person has said yes to it since.
// What an account says or signs in between changes nothing. A no to the whole brief also ends with a
// later yes to the design or the delivery.
func (s *subject) overruled(on int, scope, bound string) []Reason {
	said, unheard := s.voices(on, scope)
	for _, v := range said {
		if v.refuses(scope, bound) && !slices.ContainsFunc(said, func(y voice) bool {
			return !y.no && !y.other && y.at.After(v.at) && (v.all && y.all || !y.all && about(scope, y.bound, bound))
		}) {
			return s.refusal(v, scope, bound)
		}
	}
	return unheard
}
