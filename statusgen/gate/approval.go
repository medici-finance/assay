package gate

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/tree"
	"github.com/medici-finance/assay/statusgen/workref"
)

// What an approval can be for. A decision line that names no scope covers design and
// delivery only; the ones that relax a protection must be named.
const (
	scopeDesign      = "design"
	scopeDelivery    = "delivery"
	scopeCheckChange = "check-change"
	scopeRelink      = "relink" // of the design, the ruling and the decision issue
	scopeRun         = "run"    // that a record tells the truth about who ran the checks
	scopeWithdraw    = "withdraw"
	scopeRelabel     = "relabel"
	scopeDrop        = "drop"
	scopeSecurity    = "security"
	scopeLift        = "lift-hold"
	scopeMerge       = "delivered-by" // and the merge commit that holds the work, though it does not say so
	scopeUnshown     = "unshown"      // and the records of runs that a person takes though a check lacks its proof, or did not run
	scopeReview      = "review"       // of a pull request, not a word anybody types
)

// kind is how the words of people on one scope are read. All that differs between scopes is here.
type kind struct {
	bound   func(string) bool // whether a word behind the scope is what the line is about; nil: nothing may follow
	several bool              // a brief can have several of them, and a no to one says nothing of the others
	onWork  bool              // a yes also counts on the pull requests that delivered the work, as most briefs have no issue
	first   bool              // which deliveries there are hangs on the answer, so a no on them cannot be looked for
}

func anyWord(string) bool { return true }

var kinds = map[string]kind{
	scopeDesign:      {},
	scopeDelivery:    {bound: isDigest},
	scopeCheckChange: {bound: anyWord, several: true, onWork: true},
	scopeRelink:      {bound: anyWord},
	scopeRun:         {bound: anyWord, several: true, onWork: true},
	scopeWithdraw:    {},
	scopeRelabel:     {first: true},
	scopeDrop:        {},
	scopeSecurity:    {},
	scopeLift:        {bound: anyWord, first: true},
	scopeMerge:       {bound: anyWord, first: true},
	scopeUnshown:     {bound: isDigest, several: true, onWork: true},
}

// decision is one line of a comment that says yes or no. A yes is read strictly: it is
// "approve <brief or record> [scope] [digest]" in a comment that holds nothing else. A no is read
// generously: see refusal.
type decision struct {
	verdict               fact.Result
	subject, scope, bound string
	option                bool // of a question; see picked
}

var yeses = []string{"approve", "approved"}

// spoken is the text of an issue or a card without quotes, code blocks and hidden comments. It is
// good enough to find a name or a hold in a text that nobody decides with; see plainly.
func spoken(body string) []string {
	var out []string
	fence, hidden := "", false
	for _, line := range typedLines(body) {
		trim := strings.TrimSpace(line)
		mark := trim[:len(trim)-len(strings.TrimLeft(trim, "`"))]
		if mark == "" {
			mark = trim[:len(trim)-len(strings.TrimLeft(trim, "~"))]
		}
		switch {
		case fence != "":
			if strings.HasPrefix(mark, fence) && mark == trim {
				fence = ""
			}
			continue
		case hidden:
			hidden = !strings.Contains(trim, "-->") || leavesHidden(trim)
			continue
		case len(mark) > 2:
			fence = mark
			continue
		case strings.Contains(line, "<!--"):
			hidden = leavesHidden(line)
			continue
		case strings.HasPrefix(trim, ">"), strings.HasPrefix(line, "    "), strings.HasPrefix(line, "\t"):
			continue
		}
		out = append(out, trim)
	}
	return out
}

// leavesHidden: the last comment that the line opens goes on after it.
func leavesHidden(line string) bool {
	return strings.LastIndex(line, "<!--") > strings.LastIndex(line, "-->")
}

// kind: a word for something that nobody may approve is a word like any other, and a no with it is
// a no to the whole brief.
func (g *Gate) kind(word string) (k kind, ok bool) {
	word = strings.ToLower(word)
	k, ok = kinds[word]
	return k, ok && (word != scopeUnshown || g.takesRuns)
}

// decisions are what the lines of a comment say to whatever has one of the names. A yes in a comment
// that holds anything else is unknown: it is neither. So is a chosen option, as no program knows
// what it means.
func (g *Gate) decisions(c *tree.Comment, named func(string) bool, hs []tree.Hold) (out []decision) {
	plain, late := g.alone(c.Body, hs), g.sinceCutover(c)
	for _, line := range unquoted(c.Body) {
		ds := g.approval(line)
		if name, _, ok := picked(line); ok && named(name) {
			out = append(out, decision{verdict: fact.Unknown, subject: name, scope: scopeDesign, option: true})
			continue
		} else if words, no := refusal(line, late, late, named); no && (len(ds) == 0 || ds[0].verdict != fact.Pass) {
			out = append(out, g.noTo(words, named)...)
			continue
		}
		if len(ds) == 0 || !named(ds[0].subject) {
			continue
		}
		for _, d := range ds {
			if d.verdict == fact.Pass && !plain {
				d.verdict = fact.Unknown
			}
			out = append(out, d)
		}
	}
	return out
}

// picked reads "<brief>: <option>", the answer that a decision issue asks for. An option is a letter,
// a number or both, as in "1a" or "Option B", or several of them. Anything else may be a question,
// a condition or a no, and "n" and "y" are no options.
func picked(line string) (name, option string, ok bool) {
	name, option, _ = strings.Cut(strings.Trim(line, " \t*_`"), ":")
	if at := strings.Index(option, ": "); at > 0 && !strings.ContainsAny(option[:at], " \t") {
		name, option = name+":"+option[:at], option[at+1:] // the name has colons of its own
	}
	option = strings.Trim(option, " \t*_`.")
	parts := strings.FieldsFunc(option, func(r rune) bool { return r == ' ' || r == ',' })
	for i, p := range parts {
		p = strings.ToLower(p)
		if p == "option" && i+1 < len(parts) {
			continue
		}
		digits := strings.Trim(p, "abcdefghijklmnopqrstuvwxyz")
		if strings.Trim(digits, "0123456789") != "" || len(p)-len(digits) > 1 || p == "n" || p == "y" {
			return "", "", false
		}
	}
	return strings.Trim(name, "*_` "), option, len(parts) > 0
}

// picks: the comment is the two lines that a decision issue prints, with an option filled in. It
// counts only where something links to it.
func picks(c *tree.Comment, named func(string) bool) bool {
	n := 0
	for _, l := range typedLines(c.Body) {
		if strings.TrimSpace(l) == "" || strings.HasPrefix(l, workref.RulingSubjectPrefix) {
			continue
		}
		name, _, ok := picked(l)
		if n++; !ok || !named(name) {
			return false
		}
	}
	return n == 1 && plainly(c.Body)
}

// approval reads one line as a yes, once for each digest in it. One with more words is held: they
// may be a condition.
func (g *Gate) approval(line string) (out []decision) {
	w := strings.Fields(line)
	for i := range w {
		w[i] = strings.Trim(w[i], "*_.,:!")
	}
	if len(w) < 2 || !slices.Contains(yeses, strings.ToLower(w[0])) {
		return nil
	}
	d, rest := decision{verdict: fact.Pass, subject: w[1]}, w[2:]
	if len(rest) > 0 {
		if _, ok := g.kind(rest[0]); ok {
			d.scope, rest = strings.ToLower(rest[0]), rest[1:]
		}
	}
	if is := kinds[d.scope].bound; len(rest) > 0 && is != nil && is(rest[0]) {
		d.bound, rest = strings.ToLower(rest[0]), rest[1:]
	}
	out = []decision{d}
	for d.scope == scopeUnshown && len(rest) > 0 && isDigest(rest[0]) {
		d.bound, rest = strings.ToLower(rest[0]), rest[1:]
		out = append(out, d)
	}
	for i := range out {
		if len(rest) > 0 {
			out[i].verdict = fact.Held
		}
	}
	return out
}

// noTo reads the words of a no. One that names nothing it could be told by, and no other brief, is
// about nothing here. Where only the brief is clear, or only a digest, it is about all of the brief.
func (g *Gate) noTo(words []string, named func(string) bool) (out []decision) {
	i := slices.IndexFunc(words, named)
	digests := slices.DeleteFunc(slices.Clone(words), func(w string) bool { return !isDigest(w) })
	if i < 0 {
		if len(digests) == 0 || slices.ContainsFunc(words, namesBrief) {
			return nil
		}
		return []decision{{verdict: fact.Fail}}
	}
	d := decision{verdict: fact.Fail, subject: words[i]}
	if i+1 < len(words) {
		if k, ok := g.kind(words[i+1]); ok {
			if d.scope = strings.ToLower(words[i+1]); k.bound != nil {
				for _, x := range digests {
					d.bound = strings.ToLower(x)
					out = append(out, d)
				}
			}
		}
	}
	if out == nil {
		out = []decision{d}
	}
	return out
}

// namesBrief: the word has the form of a brief's id.
func namesBrief(w string) bool {
	stream, num, ok := strings.Cut(w, "/")
	return ok && stream != "" && num != "" && num[0] >= '0' && num[0] <= '9' && strings.Trim(stream, "0123456789") != ""
}

// isDigest keeps "delivery if it passes" a condition, and not a list nobody has.
func isDigest(s string) bool {
	return fact.IsDigest(strings.ToLower(s))
}

// covers: the line speaks of this scope. A no that names none speaks of all of them.
func (d decision) covers(scope string) bool {
	return d.scope == scope || d.scope == "" && (d.verdict == fact.Fail || scope == scopeDesign || scope == scopeDelivery)
}

// decides are the decisions of a comment about this brief.
func (s *subject) decides(c *tree.Comment) []decision {
	return s.decisions(c, s.answersTo, s.answerable())
}

// answersTo reports whether a name written on the forge means this brief: its board id in
// any spelling, its uuid, or the colon form [[cell:]repo:]stream:NN.
func (s *subject) answersTo(name string) bool {
	if s.b.UUID != "" && strings.EqualFold(name, s.b.UUID) {
		return true
	}
	name, own := s.local(name)
	if !own {
		return false
	}
	stream, num, ok := strings.Cut(name, "/")
	return ok && stream != "" && num != "" &&
		slices.ContainsFunc(s.ids, func(id fact.ID) bool { return normID(id) == normID(fact.ID(name)) })
}

// local turns the colon form into a board id, and reports whether it is of this repository.
func (g *Gate) local(name string) (string, bool) {
	p := strings.Split(name, ":")
	n := len(p)
	if n == 1 {
		return name, true
	}
	cell := g.registry().Cell
	own := n == 2 || n == 3 && g.ownRepo(p[0]) || n == 4 && g.ownRepo(p[1]) && (cell == "" || cell == p[0])
	return p[n-2] + "/" + p[n-1], own
}

// registry is the alias registry as of the base: a change cannot name itself into scope.
func (g *Gate) registry() tree.Registers {
	if g.t.Base != nil {
		return g.t.Base.Reg
	}
	return g.t.Reg
}

// ownRepo reports whether a repository word means this one, by its name or by an alias the
// registry already declared for it.
func (g *Gate) ownRepo(word string) bool {
	_, name, _ := strings.Cut(g.t.Repo, "/")
	if name != "" && strings.EqualFold(word, name) {
		return true
	}
	a, ok := g.registry().Aliases[word]
	return ok && word != "" && g.t.Repo != "" && strings.EqualFold(a.Repo, g.t.Repo)
}

// ref is where a comment is.
type ref struct {
	repo    string
	issue   int
	comment int64
}

func parseRef(url string) (r ref, ok bool) {
	r.repo, r.issue, r.comment, ok = tree.CommentRef(url)
	return r, ok
}

// proven is a decision with the forge comment that proves it.
type proven struct {
	decision
	ref  ref
	by   fact.Actor
	name string // the human's short name; "" for a trusted app
	at   time.Time
}

// thread is the comments and body of an issue or pull request, as the forge gave them.
func (g *Gate) thread(n int) (body string, cs []tree.Comment, why []Reason) {
	f := g.t.Forge
	if f == nil {
		return "", nil, unknown("forge-unread", "operator", "the forge was not read, so no approval can be proven")
	}
	var said tree.List[tree.Comment]
	miss := ""
	if i := f.Issues[n]; i != nil {
		body, said, miss = i.Body, i.Comments, f.Missing["comments issue "+strconv.Itoa(n)]
	} else if p := f.PRs[n]; p != nil {
		body, said, miss = p.Body, p.Comments, f.Missing["comments change "+strconv.Itoa(n)]
	}
	if cs, read := said.All(); read && miss == "" {
		return body, cs, nil
	}
	return "", nil, unknown("forge-unread", "operator", strings.TrimSuffix("issue "+strconv.Itoa(n)+" was not read from the forge: "+miss, ": "))
}

func (g *Gate) find(r ref) (*tree.Comment, string, []Reason) {
	if g.t.Repo == "" {
		return nil, "", unknown("no-repository", "operator", "the name of this repository is not known, so a link cannot be placed in it")
	}
	if !strings.EqualFold(r.repo, g.t.Repo) {
		return nil, "", fail("wrong-repo", "human", "an approval must be a comment in this repository")
	}
	body, cs, why := g.thread(r.issue)
	if why != nil {
		return nil, "", why
	}
	for i := range cs {
		if cs[i].ID == r.comment && r.comment != 0 {
			return &cs[i], body, nil
		}
	}
	return nil, "", unknown("no-such-comment", "human", "the comment is not on that issue: it was deleted, belongs elsewhere, or was not read")
}

// author says who really wrote a comment: a mapped human, or a trusted app when apps are
// allowed. Only forge ids count; a login can be renamed and registered again.
func (g *Gate) author(c *tree.Comment, apps bool) (name string, why []Reason) {
	switch a := c.Author; {
	case c.Edited:
		return "", fail("comment-edited", "human", "the comment was edited after it was posted; post a new one")
	case a.UID == 0:
		return "", unknown("author-unknown", "operator", "the forge gave no id for the comment's author")
	case a.For != "":
		return "", fail("not-human", "human", "the comment was posted by software on a person's behalf")
	case a.Kind == "human" && !strings.HasSuffix(strings.ToLower(a.Login), "[bot]"):
		loginOnly := false
		for name, h := range g.people.Humans {
			if h.UID == a.UID {
				return name, nil
			}
			loginOnly = loginOnly || h.UID == 0 && strings.EqualFold(h.Login, a.Login)
		}
		if loginOnly {
			return "", unknown("human-unpinned", "operator", "the human map names this login without its forge id; add the id")
		}
		return "", fail("not-mapped", "human", a.Login+" is not mapped to a human who may decide")
	case a.Kind == "human" || a.Kind == "app":
		if apps {
			for _, b := range g.people.Bots {
				if b.UID == a.UID {
					return "", nil
				}
			}
		}
		return "", fail("not-human", "human", a.Login+" is software and cannot decide this")
	}
	return "", unknown("author-unknown", "operator", "the forge did not say what kind of account wrote the comment")
}

// approve looks for a proven approval of this brief in the given scope, first where the
// approval events point and then on the brief's decision issue. want may refuse a proof
// that is real but does not answer the question.
func (s *subject) approve(scope string, apps bool, want func(proven) []Reason) (*proven, []Reason) {
	type found struct {
		c  tree.Comment
		at ref
	}
	var claims, all []found
	var why []Reason
	report := func(bad []Reason) { why = append(why, bad...) }
	for i := range s.b.Events {
		e := &s.b.Events[i]
		if a := e.Approval; (e.Kind == fact.KApproval || e.Kind == fact.KReview) && a != nil && a.Scope == scope && a.Verdict == fact.Pass && !a.Closed && !isSettling(e) {
			at := ref{a.Repo, a.Issue, a.Comment}
			if c, _, bad := s.find(at); bad != nil {
				report(bad)
			} else {
				claims = append(claims, found{*c, at})
			}
		}
	}
	look := func(p place) {
		cs, bad := s.comments(p)
		report(bad)
		for _, c := range cs {
			if slices.ContainsFunc(s.decides(&c), func(d decision) bool { return d.covers(scope) }) {
				all = append(all, found{c, ref{s.t.Repo, p.number, c.ID}})
			}
		}
	}
	if n := s.issue(); n > 0 {
		look(place{number: n})
	}
	for _, i := range s.cards() {
		if app := s.people.Bots[cardApp].UID; i.Number != s.issue() && app != 0 && i.Author.UID == app {
			look(place{number: i.Number})
		}
	}
	if kinds[scope].onWork {
		ns, bad := s.deliveredIn()
		report(bad)
		slices.Sort(ns)
		for _, n := range slices.Compact(ns) {
			look(place{n, true})
		}
	}
	for i, x := range slices.Backward(slices.Concat(claims, all)) {
		p, bad := s.reads(&x.c, x.at, scope, apps, want)
		if bad == nil {
			return p, nil
		}
		// A stranger may write anything on a public issue; only a claimed proof or a mapped
		// human's own comment is worth reporting.
		if i < len(claims) || !slices.Contains([]string{"not-mapped", "not-human", "author-unknown"}, bad[0].Code) {
			report(bad)
		}
	}
	return nil, why
}

// issue is the decision issue, and not one the change under judgement swapped in.
func (s *subject) issue() int {
	if s.was != nil && s.was.DecisionIssue != 0 {
		return s.was.DecisionIssue
	}
	return s.b.DecisionIssue
}

func (s *subject) prove(r ref, scope string, apps bool) (*proven, []Reason) {
	c, _, why := s.find(r)
	if why != nil {
		return nil, why
	}
	return s.reads(c, r, scope, apps, nil)
}

// reads judges one comment, wherever it was found.
func (s *subject) reads(c *tree.Comment, r ref, scope string, apps bool, want func(proven) []Reason) (*proven, []Reason) {
	if r.comment == 0 {
		return nil, unknown("no-such-comment", "human", "the forge gave no id for the comment, so nobody can point at it")
	}
	name, why := s.author(c, apps)
	if why != nil {
		return nil, why
	}
	var lines, yes []decision
	open := false
	for _, d := range s.decides(c) {
		if !d.covers(scope) {
			continue
		}
		if open = open || d.verdict == fact.Unknown; d.verdict == fact.Pass {
			yes = append(yes, d)
		}
		lines = append(lines, d)
	}
	no := slices.IndexFunc(lines, func(d decision) bool { return worse(d.verdict, fact.Unknown) })
	switch {
	case len(lines) == 0:
		return nil, unknown("no-decision", "human", "the comment has no line \"approve "+string(s.b.ID)+" "+scope+"\"")
	case no >= 0 && (open || len(yes) == 0):
		return nil, declined(lines[no])
	case open:
		return nil, unclear()
	}
	for _, d := range yes {
		p := &proven{d, r, c.Author, name, c.At}
		bad := s.sameRevision(c, r, scope)
		if bad == nil {
			bad = s.kept(p, lines, scope)
		}
		if bad == nil && want != nil {
			bad = want(*p)
		}
		if bad == nil {
			return p, nil
		}
		why = append(why, bad...)
	}
	return nil, why
}

func declined(d decision) []Reason {
	return []Reason{{"approval-refused", "the comment declines, holds or attaches a condition", "human", d.verdict}}
}

// sameRevision: a ruling is about one revision of the brief. Since the cutover one on the design says
// which, and so does any on a later revision; a card shows it to whoever answers there.
func (s *subject) sameRevision(c *tree.Comment, r ref, scope string) []Reason {
	line, err := workref.ParseRulingSubject(c.Body)
	before, _ := workref.BeforeCutover(c.At.Format(time.RFC3339))
	body, now := "", max(s.b.Revision, 1)
	if s.t.Forge != nil && s.t.Forge.Issues[r.issue] != nil {
		body = s.t.Forge.Issues[r.issue].Body
	}
	copied := "copy it as it is here, beside the line that approves: \"" + cards.Subject(s.t, s.b, body) + "\""
	switch onCard := slices.ContainsFunc(s.cards(), func(i *tree.Issue) bool { return i.Number == r.issue }); {
	case err != nil:
		return fail("ruling-unbound", "human", "the line of the comment that names its subject cannot be read; "+copied)
	case line == nil && (before || scope != scopeDesign && (now == 1 || scope != scopeDelivery || onCard)):
		return nil
	case line == nil:
		return held("ruling-unbound", "human", "the comment does not say which revision of the brief it is about; "+copied)
	}
	name, rev, _ := strings.Cut(line.Reference, "@")
	if at := strings.LastIndex(name, ":b-"); at >= 0 {
		name = name[:at+1] + name[at+3:]
	}
	block := cards.Block(body)
	switch {
	case !s.answersTo(name):
		return fail("ruling-elsewhere", "human", "the comment says that it is about "+line.Reference+", which is not this brief; "+copied)
	case rev != strconv.Itoa(now):
		return fail("ruling-elsewhere", "human", "the comment is about another revision than the brief's present one, which is "+strconv.Itoa(now)+"; "+copied)
	case (line.Card == "none") != (block == "") || block != "" && line.Card != workref.CardDigest(block):
		return fail("ruling-elsewhere", "human", "the issue asked something else when the comment was written; read it as it stands now, and "+copied)
	}
	return nil
}

// kept: nobody who may decide takes the line back, in the same comment or in a later one.
func (s *subject) kept(p *proven, lines []decision, scope string) []Reason {
	for _, no := range lines {
		if no.verdict != fact.Pass && about(scope, no.bound, p.bound) {
			return declined(no)
		}
	}
	if p.name != "" {
		return s.refused(p.at, p.ref.issue, scope, p.bound)
	}
	return s.overruled(p.ref.issue, scope, p.bound)
}

func unclear() []Reason {
	return unknown("comment-unclear", "human", "the comment holds more than lines that approve, and that may be a condition; send the line again with nothing beside it, in a new comment, or link the comment that chose an option last in ruling:")
}

// unheard: nobody could look for an approval where it would be typed, or that is another issue.
func (s *subject) unheard() []Reason {
	if s.issue() == 0 {
		return nil
	}
	body, _, why := s.thread(s.issue())
	if why != nil || s.marked(body) || s.namedIn(body) {
		return why
	}
	if i := s.t.Forge.Issues[s.issue()]; i == nil || !s.namedIn(i.Title) {
		return unknown("wrong-issue", "author", "issue "+strconv.Itoa(s.issue())+" here does not say that it is about this brief; if the question is in another repository, ask it here as well, or put \""+markerOpen+" "+string(s.b.ID)+" -->\" in the issue that is meant")
	}
	return why
}

// AskedElsewhere says why the number of a brief's decision issue may not be read as one of this
// repository, or "". The number alone cannot say it, so an issue here must be about the brief, and
// for a brief that is at home elsewhere that has to be seen.
func (g *Gate) AskedElsewhere(b *tree.Brief) string {
	why := g.subject(b).unheard()
	switch {
	case why == nil:
		return ""
	case b.HomedIn != "" && !strings.EqualFold(b.HomedIn, g.t.Repo):
		return cards.Elsewhere
	case why[0].Code == "wrong-issue":
		return cards.NotAbout(b.DecisionIssue)
	}
	return ""
}

// vouched: a mapped human named this merge as the brief's own.
func (s *subject) vouched(hash string) bool {
	if s.vouches == nil {
		s.vouches = map[string]bool{}
		s.approve(scopeMerge, false, func(p proven) []Reason {
			s.vouches[p.bound] = true
			return held("no-delivery", "human", "there may be more of them")
		})
	}
	return hash != "" && s.vouches[strings.ToLower(hash)]
}

// typedApproval is a line somebody typed; closing a card is no answer to anything but the delivery.
func (s *subject) typedApproval(scope string) bool {
	p, _ := s.approve(scope, false, nil)
	return p != nil
}

// needHuman is the shared shape of every "a human must have said yes" requirement.
func (s *subject) needHuman(scope, code string, want func(proven) []Reason) []Reason {
	if s.yes && scope == scopeDelivery {
		return nil
	}
	ask := func() (*proven, []Reason) { return s.approve(scope, false, want) }
	if scope == scopeDelivery {
		ask = func() (*proven, []Reason) { return s.accepted(want) }
	}
	p, why := ask()
	if p != nil {
		return nil
	}
	if s.t.Forge == nil {
		return unknown("forge-unread", "operator", "the forge was not read, so no approval can be proven")
	}
	line := "\"approve " + string(s.b.ID) + " " + scope + "\""
	if len(why) > 0 {
		return why
	}
	return held(code, "human", "a mapped human must comment "+line+" on the decision issue")
}

// signedOff: the approval must come after the last delivery, or it approved something else.
func (s *subject) signedOff(fact.Status) []Reason {
	if !s.flags.guarded() {
		return nil
	}
	return s.signOff("needs-human")
}

func (s *subject) afterDelivery(p proven) []Reason {
	if why := s.coversWork(p); why != nil {
		return why
	}
	return s.rulesOnHolds(p, s.asks(tree.OnCard(s.holds())))
}

func (s *subject) coversWork(p proven) []Reason {
	ms := s.work()
	if len(ms) == 0 {
		return unknown("delivery-unknown", "implementer", "no delivery is on record, so the approval cannot be shown to cover it")
	}
	for _, m := range ms {
		if !p.at.After(m.at) {
			return fail("approval-too-early", "human", "the approval is older than the delivery it is meant to cover"+m.doubt(s.b))
		}
	}
	return nil
}

func (s *subject) irreversible(to fact.Status) []Reason {
	if !s.flags.risk.Irreversible || to == fact.Done { // done asks signedOff, the same question
		return nil
	}
	return s.signedOff(to)
}

// ruled: a human decided before the act. A typed approval says so; so does the ruling the
// brief records, when it is a human's own unedited words naming this brief on its decision issue.
func (s *subject) ruled(fact.Status) []Reason {
	if !s.flags.guarded() {
		return nil
	}
	var said []Reason
	for _, scope := range []string{scopeDesign, scopeDelivery} {
		p, why := s.approve(scope, false, nil)
		if p != nil {
			return nil
		}
		said = append(said, slices.DeleteFunc(why, func(r Reason) bool {
			return !strings.HasPrefix(r.Code, "ruling-") && r.Code != "comment-unclear" && r.Code != "comment-edited"
		})...)
	}
	why := s.ruling(false)
	if verdict(why).Result == fact.Pass {
		return nil
	}
	return s.orOnCard(append(why, said...)) // a person who has answered is told why it does not count
}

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
	if !s.marked(body) {
		return fail("wrong-issue", "author", "the issue is not marked as the decision issue of this brief")
	}
	if !s.namedIn(c.Body) {
		return fail("ruling-elsewhere", "human", "the ruling comment does not name this brief")
	}
	for _, d := range s.decides(c) {
		if d.verdict != fact.Pass && d.verdict != fact.Unknown {
			if !anyAnswer {
				return []Reason{{"approval-refused", "the ruling declines or holds this brief", "human", d.verdict}}
			}
			return nil
		}
	}
	if before, _ := workref.BeforeCutover(c.At.Format(time.RFC3339)); before && !plainly(c.Body) {
		return unclear()
	} else if !before && !picks(c, s.answersTo) {
		_, why := s.reads(c, r, scopeDesign, false, nil)
		return why
	} else if why := s.sameRevision(c, r, scopeDesign); why != nil {
		return why
	}
	if why := s.refused(c.At, r.issue, scopeDesign, ""); why != nil && !anyAnswer {
		return why
	}
	return nil
}

// askRuling is what a person has to write, complete.
func (s *subject) askRuling() string {
	body, _, _ := s.thread(s.issue())
	return "comment \"approve " + string(s.b.ID) + " design\" on the decision issue, with \"" + cards.Subject(s.t, s.b, body) + "\" on the next line and nothing else"
}

const markerOpen = "<!-- decision-gate:"

func (s *subject) marked(body string) bool {
	for {
		_, rest, ok := strings.Cut(body, markerOpen)
		if !ok {
			return false
		}
		id, after, ok := strings.Cut(rest, "-->")
		if id = strings.TrimSpace(id); ok && (s.answersTo(id) || s.b.Name != "" && id == s.b.Name) {
			return true
		}
		body = after
	}
}

// namedIn reports whether the author's own text names this brief as a whole word.
func (s *subject) namedIn(body string) bool { return slices.ContainsFunc(words(body), s.answersTo) }

// words are the words of what the author wrote, ids whole.
func words(body string) (out []string) {
	inWord := func(r rune) bool {
		return r == '/' || r == '-' || r == '_' || r == ':' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
	}
	for _, line := range spoken(body) {
		for _, w := range strings.FieldsFunc(line, func(r rune) bool { return !inWord(r) }) {
			out = append(out, strings.Trim(w, ":/-_"))
		}
	}
	return out
}

// Record is a paper a guarded brief must have before its delivered work counts.
type Record string

const (
	DesignRecord  Record = "design record"
	DecisionIssue Record = "decision issue"
	Ruling        Record = "ruling"
)

// Missing lists the records a brief still lacks, in the order they are made. A record that is
// there but proves nothing is not listed; Decide says what is wrong with it.
func (g *Gate) Missing(b *tree.Brief) []Record {
	s := g.subject(b)
	var out []Record
	if s.needsDesign() && b.Design == "" {
		out = append(out, DesignRecord)
	}
	switch {
	case len(s.ruled(fact.Implemented)) == 0:
	case b.DecisionIssue == 0:
		out = append(out, DecisionIssue)
	case b.Ruling == "":
		out = append(out, Ruling)
	}
	return out
}

func (s *subject) needsDesign() bool { return s.flags.guarded() && !s.designExempt() }

// designed: work on a guarded brief starts from an approved design record.
func (s *subject) designed(fact.Status) []Reason { return s.orOnCard(s.recorded()) }

// record is the design record that the brief cites.
func (s *subject) record() (rec *tree.Record, why []Reason) {
	for i := range s.t.Reg.Decisions {
		if d := &s.t.Reg.Decisions[i]; d.ID == s.b.Design {
			if rec != nil {
				return nil, fail("ambiguous", "author", "two design records share the id "+d.ID)
			}
			rec = d
		}
	}
	if rec == nil {
		return nil, fail("needs-design", "author", "the design record "+s.b.Design+" does not exist")
	}
	return rec, nil
}

// recorded: the record that says the design is approved.
func (s *subject) recorded() []Reason {
	if !s.needsDesign() {
		return nil
	}
	if s.b.Design == "" {
		return held("needs-design", "author", "a guarded brief cites an approved design record before work starts")
	}
	rec, why := s.record()
	if why != nil {
		return why
	}
	link, _ := rec.Fields["ruling"].(string)
	_, linked := parseRef(link)
	if name := decidedBy(rec); s.recordLanded(rec) && (s.people.Humans[name] != fact.Actor{} || unnamed(name) && linked) {
		return nil
	}
	return s.edited(rec)
}

// decidedBy is the human a design record says decided it, by whatever name; "" when it says none.
func decidedBy(rec *tree.Record) string {
	by, _ := rec.Fields["decided-by"].(string)
	by, _, _ = strings.Cut(strings.TrimSpace(by), " ")
	name, _ := strings.CutPrefix(by, "human:")
	if name == by {
		return ""
	}
	return name
}

// unnamed: a public record may keep the name of its human to itself.
func unnamed(name string) bool { return strings.HasPrefix(name, "<") }

// edited judges a record that is not as it landed. A ruling was given on what the record said
// then, so other words under the same link need a new one.
func (g *Gate) edited(rec *tree.Record) []Reason {
	ruling := func(r *tree.Record) ref {
		link, _ := r.Fields["ruling"].(string)
		to, _ := parseRef(link)
		return to
	}
	if g.t.Base != nil && ruling(rec) != (ref{}) && decidedBy(rec) != "" && slices.ContainsFunc(g.t.Base.Reg.Decisions, func(o tree.Record) bool {
		return o.ID == rec.ID && decidedBy(&o) != "" && ruling(&o) == ruling(rec) && canon(o.Fields) != canon(rec.Fields)
	}) {
		return held("design-edited", "human", "the design record "+rec.ID+" says something else than when it was ruled on; comment \"approve "+rec.ID+"\" on it as it stands, and link that")
	}
	return g.decided(rec)
}

// decided: the record's own word proves nothing. The comment it links must be a mapped human's,
// and name the record or a brief that rests on it.
func (g *Gate) decided(rec *tree.Record) []Reason {
	name := decidedBy(rec)
	if name == "" {
		return held("needs-design", "human", "the design record "+rec.ID+" has not been decided by a human")
	}
	link, _ := rec.Fields["ruling"].(string)
	links := []string{link}
	for _, b := range g.head.all {
		if link == "" && b.Design == rec.ID && b.Ruling != "" {
			links = append(links, b.Ruling) // the decision on the brief it was written for
		}
	}
	why := held("needs-design", "human", "neither the design record "+rec.ID+" nor a brief that cites it links a ruling comment; leave decided-by empty until a human has ruled")
	for _, link := range links {
		if r, ok := parseRef(link); ok {
			if why = g.ruledBy(rec, name, r); why == nil {
				return nil
			}
		}
	}
	return why
}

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
	before, _ := workref.BeforeCutover(c.At.Format(time.RFC3339))
	if !plainly(c.Body) {
		return unclear()
	}
	answer := fact.Unknown
	is := func(name string) bool { return strings.EqualFold(name, rec.ID) }
	for _, d := range g.decisions(c, is, nil) {
		answer = d.verdict
	}
	if why := g.declined(rec, r.issue, c.At); why != nil {
		return why
	}
	switch {
	case answer == fact.Pass:
		return nil
	case answer != fact.Unknown:
		return []Reason{{"approval-refused", "the ruling declines the design record " + rec.ID + ", or sets a condition", "human", answer}}
	case before && slices.Contains(words(c.Body), rec.ID), !before && picks(c, is): // a record has no revision to name
		return nil
	}
	for _, b := range g.head.all {
		if b.Design != rec.ID {
			continue
		}
		s := g.subject(b)
		if before && s.namedIn(c.Body) {
			return nil
		} else if p, _ := s.reads(c, r, scopeDesign, false, nil); p != nil || picks(c, s.answersTo) && s.sameRevision(c, r, scopeDesign) == nil {
			return nil
		}
	}
	return held("needs-design", "human", "the ruling names neither the design record nor a brief that cites it; comment \"approve "+rec.ID+"\" and link that")
}

// declined: on the issue where the design record was ruled on, the last word of a person about it
// since then is a no.
func (g *Gate) declined(rec *tree.Record, on int, since time.Time) (why []Reason) {
	_, cs, unheard := g.thread(on)
	cs = slices.Clone(cs)
	slices.SortStableFunc(cs, func(a, b tree.Comment) int { return g.spokeAt(&a).Compare(g.spokeAt(&b)) })
	for _, c := range cs {
		at, late, edited := g.spokeAt(&c), g.sinceCutover(&c), c.Edited
		said := g.decisions(&c, func(name string) bool { return strings.EqualFold(name, rec.ID) }, nil)
		if late && refuses(c.Body, nil) { // here a no needs no name
			said = append(said, decision{verdict: fact.Fail})
		}
		c.Edited = false
		if _, no := g.author(&c, false); no != nil || at.Before(since) {
			continue
		}
		for _, d := range said {
			switch {
			case d.option && late && at.After(since):
				why = unclear()
			case d.verdict == fact.Unknown:
			case d.verdict != fact.Pass:
				why = fail("approval-refused", "human", "a later comment by "+c.Author.Login+" declines the design record "+rec.ID+", or sets a condition")
			case !edited:
				why = nil
			}
		}
	}
	return append(why, unheard...)
}

// recordLanded: a record that was already there, saying the same, was judged when it landed.
func (g *Gate) recordLanded(rec *tree.Record) bool {
	if g.t.Base == nil {
		return true
	}
	return slices.ContainsFunc(g.t.Base.Reg.Decisions, func(o tree.Record) bool {
		return o.ID == rec.ID && (canon(o.Fields) == canon(rec.Fields) || g.statusMoved(&o, rec))
	})
}

// statusMoved: the only difference is that the status its page gave is now a field, as converting
// a repository writes it. No other change may do that, for nobody judged what the page said.
func (g *Gate) statusMoved(was, now *tree.Record) bool {
	if len(g.converted()) == 0 {
		return false
	}
	page, err := g.t.Base.Read(was.Path)
	if err != nil || was.Fields["status"] != nil {
		return false
	}
	_, body, _ := strings.Cut(strings.ReplaceAll(string(page), "\r\n", "\n"), "\n---\n")
	fields := maps.Clone(was.Fields)
	fields["status"] = legacy.DocState(body)
	return fields["status"] != "" && canon(fields) == canon(now.Fields)
}

// designCutover is when the design gate began; older briefs were authored without it.
var designCutover = time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC)

// designExempt uses the date the base knew: a change cannot backdate a brief out of the gate.
func (s *subject) designExempt() bool {
	if s.grandfathered(fact.InProgress) {
		return true
	}
	b := s.b
	if s.base != nil {
		if b = s.was; b == nil {
			return false
		}
	}
	return !b.Authored.IsZero() && !b.Authored.Truncate(24*time.Hour).After(designCutover)
}

// withdrawable: retiring a guarded brief is a human's call, and its successors keep its flags.
func (s *subject) withdrawable() []Reason {
	var out []Reason
	if s.flags.guarded() && !s.typedApproval(scopeWithdraw) {
		out = append(out, s.ruling(true)...)
	}
	for _, id := range s.successors() {
		name, own := s.local(string(id))
		if !own {
			if s.flags.guarded() && !s.typedApproval(scopeWithdraw) {
				if why := s.unheard(); why != nil {
					return append(out, why...)
				}
				out = append(out, held("needs-human", "human", "the successor "+string(id)+" is in another repository, where its flags cannot be read; a human must comment \"approve "+string(s.b.ID)+" withdraw\"")...)
			}
			continue
		}
		next := s.head.byID[normID(fact.ID(name))]
		if len(next) != 1 {
			out = append(out, fail("no-successor", "author", "the successor "+string(id)+" is not one brief")...)
		} else if f := s.flags.lost(flagsOf(next[0])); f != "" {
			out = append(out, fail("flag-lost", "author", "the successor "+string(id)+" dropped the "+f+" flag")...)
		}
	}
	return out
}

func (s *subject) successors() []fact.ID {
	if e := s.state.Since; e != nil && e.State.To == fact.Withdrawn && len(e.State.Succ) > 0 {
		return e.State.Succ
	}
	return refsIn(s.b.Meta["superseded-by"], s.b)
}

// Ruled answers whether a human has decided on the brief: its design record, where one is
// due, and its ruling.
func (g *Gate) Ruled(id fact.ID) Verdict {
	b := g.t.ByID[id]
	if b == nil {
		return verdict(unknown("no-brief", "author", "there is no brief "+string(id)))
	}
	s := g.subject(b)
	return verdict(slices.Concat(s.designed(fact.InProgress), s.ruled(fact.Implemented)))
}

// amended proves a check change from before the conversion by the form it was approved in
// then: a human's comment that names the brief's file, the amending commit and the row. One that
// names no commit is the conversion's own.
func (s *subject) amended(ch *fact.Event) []Reason {
	if ch.Commit == "" {
		return s.rewritten(ch)
	}
	why := unknown("change-unproven", "human", "check "+ch.Change.Check+" was changed after delivery and no approval of it is on record")
	for i := range s.b.Events {
		e := &s.b.Events[i]
		if e.Kind != fact.KApproval || e.Approval == nil || e.Approval.Scope != scopeCheckChange || e.Commit != ch.Commit || e.Basis == fact.Recorded || !s.landedEvent(e) {
			continue
		}
		r := ref{e.Approval.Repo, e.Approval.Issue, e.Approval.Comment}
		c, body, bad := s.find(r)
		if bad == nil {
			_, bad = s.author(c, false)
		}
		if bad == nil && !plainly(c.Body) {
			bad = unclear()
		}
		switch {
		case bad != nil:
			why = bad
		case !s.formNames(c.Body, body, ch):
			why = fail("approval-elsewhere", "human", "the comment does not approve this change of check "+ch.Change.Check)
		default:
			if why = s.refused(c.At, r.issue, scopeCheckChange, ""); why == nil {
				return nil
			}
		}
	}
	return why
}

// formNames reads the old approval form: a fixed first line, then one key=value a line.
func (s *subject) formNames(comment, issue string, ch *fact.Event) bool {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(comment, "\r\n", "\n")), "\n")
	if lines[0] != "Approve acceptance-transition v1" && lines[0] != "Approve acceptance-transition v2" {
		return false
	}
	said := map[string]string{}
	for _, l := range lines[1:] {
		k, v, ok := strings.Cut(l, "=")
		if _, twice := said[k]; !ok || twice {
			return false
		}
		said[k] = v
	}
	paths := []string{s.b.Path}
	if s.was != nil {
		paths = append(paths, s.was.Path)
	}
	row := slices.ContainsFunc(strings.Split(said["rows"], ","), func(r string) bool {
		id, _, _ := strings.Cut(r, ":")
		return id == ch.Change.Check && id != ""
	})
	return row && ch.Commit != "" && strings.EqualFold(said["repo"], s.t.Repo) && slices.Contains(paths, said["brief"]) && said["amendment"] == ch.Commit &&
		strings.Contains(issue, "<!-- acceptance-transition: "+said["brief"]+" -->")
}

// outside refuses an approver who wrote part of the delivery.
func (s *subject) outside(by fact.Actor) []Reason {
	switch s.wrote(by, false) {
	case fact.Pass:
		return fail("own-approval", "reviewer", "whoever wrote the delivery cannot approve it")
	case fact.Unknown:
		return unknown("actor-unknown", "reviewer", "it cannot be shown that the approver did not write the delivery")
	}
	return nil
}

// SecurityReviews notes each finished guarded brief whose security review cannot be proven.
// It is its own fact: an ordinary review, or the word in a sentence, is not one. It reports
// and holds nothing.
func SecurityReviews(t *tree.Tree) []tree.Finding {
	g := New(t)
	var out []tree.Finding
	for _, b := range g.head.all {
		s := g.subject(b)
		if b.Archived || b.Placeholder || s.state.Status != fact.Done || !s.flags.guarded() || g.base != nil && !g.Hinges(b) {
			continue
		}
		if p, why := s.approve(scopeSecurity, true, func(p proven) []Reason { return s.outside(p.by) }); p == nil {
			out = append(out, tree.Finding{Rule: "gate-security-review", Sev: tree.Notice, Brief: b.ID, Path: b.Path, Unknown: t.Forge == nil || slices.ContainsFunc(why, func(r Reason) bool { return r.Code == "forge-unread" }),
				Msg: "no security review of this finished guarded brief is proven; a reviewer who did not write it must comment \"approve " + string(b.ID) + " security\""})
		}
	}
	return out
}
