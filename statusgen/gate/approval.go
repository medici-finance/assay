package gate

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/tree"
)

// What an approval can be for. A decision line that names no scope covers design and
// delivery only; the ones that relax a protection must be named.
const (
	scopeDesign      = "design"
	scopeDelivery    = "delivery"
	scopeCheckChange = "check-change"
	scopeWithdraw    = "withdraw"
	scopeRelabel     = "relabel"
	scopeDrop        = "drop"
	scopeSecurity    = "security"
	scopeLift        = "lift-hold"
	scopeReview      = "review" // of a pull request, not a word anybody types
)

var scopes = []string{scopeDesign, scopeDelivery, scopeCheckChange, scopeWithdraw, scopeRelabel, scopeDrop, scopeSecurity, scopeLift}

// decision is one typed line of a comment: "<verb> <brief or record> [scope] [digest]".
// Nothing else in a comment is read as a decision.
type decision struct {
	verdict               fact.Result
	subject, scope, bound string
}

var verbs = map[string]fact.Result{
	"approve": fact.Pass, "approved": fact.Pass,
	"reject": fact.Fail, "rejected": fact.Fail, "decline": fact.Fail, "declined": fact.Fail,
	"hold": fact.Held,
}

// spoken is the text the author wrote: quotes, code blocks and hidden comments are
// somebody else's words.
func spoken(body string) []string {
	var out []string
	fence, hidden := "", false
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r", "\n"), "\n") {
		trim := strings.TrimSpace(line)
		switch {
		case fence != "":
			if strings.HasPrefix(trim, fence) {
				fence = ""
			}
			continue
		case hidden:
			hidden = !strings.Contains(trim, "-->")
			continue
		case strings.HasPrefix(trim, "```"), strings.HasPrefix(trim, "~~~"):
			fence = trim[:3]
			continue
		case strings.Contains(line, "<!--"):
			hidden = !strings.Contains(line[strings.Index(line, "<!--"):], "-->")
			continue
		case strings.HasPrefix(trim, ">"), strings.HasPrefix(line, "    "), strings.HasPrefix(line, "\t"):
			continue
		}
		out = append(out, trim)
	}
	return out
}

func decisions(body string) []decision {
	var out []decision
	for _, line := range spoken(body) {
		w := strings.Fields(line)
		if len(w) < 2 {
			continue
		}
		for i := range w {
			w[i] = strings.Trim(w[i], "*_.,:!")
		}
		v, ok := verbs[strings.ToLower(w[0])]
		if !ok {
			continue
		}
		d, rest := decision{verdict: v, subject: w[1]}, w[2:]
		if len(rest) > 0 && slices.Contains(scopes, strings.ToLower(rest[0])) {
			d.scope, rest = strings.ToLower(rest[0]), rest[1:]
		}
		if len(rest) > 0 && (d.scope == scopeCheckChange || d.scope == scopeLift || d.scope == scopeDelivery && isDigest(rest[0])) {
			d.bound, rest = strings.ToLower(rest[0]), rest[1:]
		}
		if len(rest) > 0 && v == fact.Pass {
			d.verdict = fact.Held // an approval with conditions attached is not one yet
		}
		out = append(out, d)
	}
	return out
}

// isDigest keeps "delivery if it passes" a condition, and not a list nobody has.
func isDigest(s string) bool {
	return len(s) == 32 && strings.Trim(strings.ToLower(s), "0123456789abcdef") == ""
}

func (d decision) covers(scope string) bool {
	return d.scope == scope || d.scope == "" && (scope == scopeDesign || scope == scopeDelivery)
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
	miss := ""
	if i := f.Issues[n]; i != nil {
		if miss = f.Missing["comments issue "+strconv.Itoa(n)]; miss == "" {
			return i.Body, i.Comments, nil
		}
	} else if p := f.PRs[n]; p != nil {
		if miss = f.Missing["comments change "+strconv.Itoa(n)]; miss == "" {
			return p.Body, p.Comments, nil
		}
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
	var refs []ref
	for i := range s.b.Events {
		e := &s.b.Events[i]
		if a := e.Approval; (e.Kind == fact.KApproval || e.Kind == fact.KReview) && a != nil && a.Scope == scope && a.Verdict == fact.Pass && !a.Closed {
			refs = append(refs, ref{a.Repo, a.Issue, a.Comment})
		}
	}
	claimed := len(refs)
	var why []Reason
	if n := s.issue(); n > 0 {
		var cs []tree.Comment
		_, cs, why = s.thread(n)
		for _, c := range cs {
			refs = append(refs, ref{s.t.Repo, n, c.ID})
		}
	}
	for _, i := range s.cards() {
		if app := s.people.Bots[cardApp].UID; i.Number == s.issue() || app == 0 || i.Author.UID != app {
			continue
		}
		for _, c := range i.Comments {
			refs = append(refs, ref{s.t.Repo, i.Number, c.ID})
		}
	}
	for i := len(refs) - 1; i >= 0; i-- {
		if i >= claimed && !s.speaksTo(refs[i], scope) {
			continue
		}
		p, bad := s.prove(refs[i], scope, apps)
		if bad == nil && want != nil {
			bad = want(*p)
		}
		if bad == nil {
			return p, nil
		}
		// A stranger may write anything on a public issue; only a claimed proof or a mapped
		// human's own comment is worth reporting.
		if i < claimed || !slices.Contains([]string{"not-mapped", "not-human", "author-unknown"}, bad[0].Code) {
			why = append(why, bad...)
		}
	}
	return nil, why
}

func (s *subject) speaksTo(r ref, scope string) bool {
	c, _, why := s.find(r)
	return why == nil && slices.ContainsFunc(decisions(c.Body), func(d decision) bool { return s.answersTo(d.subject) && d.covers(scope) })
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
	name, why := s.author(c, apps)
	if why != nil {
		return nil, why
	}
	var got *decision
	for _, d := range decisions(c.Body) {
		if !s.answersTo(d.subject) || !d.covers(scope) {
			continue
		}
		if d.verdict != fact.Pass {
			return nil, []Reason{{"approval-refused", "the comment declines, holds or attaches a condition", "human", d.verdict}}
		}
		if got == nil || got.scope == "" {
			got = &d
		}
	}
	if got == nil {
		return nil, unknown("no-decision", "human", "the comment has no line \"approve "+string(s.b.ID)+" "+scope+"\"")
	}
	p := &proven{*got, r, c.Author, name, c.At}
	if why := s.refused(p.at, r.issue, scope); why != nil {
		return nil, why
	}
	return p, nil
}

// typedApproval is a line somebody typed; closing a card is no answer to anything but the delivery.
// unheard: nobody could look for an approval where it would be typed.
func (s *subject) unheard() []Reason {
	if s.issue() == 0 {
		return nil
	}
	_, _, why := s.thread(s.issue())
	return why
}

func (s *subject) typedApproval(scope string) bool {
	p, _ := s.approve(scope, false, nil)
	return p != nil
}

// needHuman is the shared shape of every "a human must have said yes" requirement.
func (s *subject) needHuman(scope, code string, want func(proven) []Reason) []Reason {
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
	return s.needHuman(scopeDelivery, "needs-human", s.afterDelivery)
}

func (s *subject) afterDelivery(p proven) []Reason {
	if why := s.coversWork(p); why != nil {
		return why
	}
	return s.rulesOnHolds(p, tree.OnCard(s.holds()))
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
	if !s.flags.guarded() || s.typedApproval(scopeDesign) || s.typedApproval(scopeDelivery) {
		return nil
	}
	return s.ruling(false)
}

func (s *subject) ruling(anyAnswer bool) []Reason {
	if s.b.Ruling == "" || s.b.DecisionIssue == 0 {
		if why := s.unheard(); why != nil {
			return why
		}
		return held("needs-ruling", "human", "no human ruling is recorded; comment \"approve "+string(s.b.ID)+" design\" on the decision issue")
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
	for _, d := range decisions(c.Body) {
		if d.verdict != fact.Pass && s.answersTo(d.subject) && !anyAnswer {
			return []Reason{{"approval-refused", "the ruling declines or holds this brief", "human", d.verdict}}
		}
	}
	if why := s.refused(c.At, r.issue, scopeDesign); why != nil && !anyAnswer {
		return why
	}
	return nil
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
func (s *subject) designed(fact.Status) []Reason {
	if !s.needsDesign() {
		return nil
	}
	if s.b.Design == "" {
		return held("needs-design", "author", "a guarded brief cites an approved design record before work starts")
	}
	var rec *tree.Record
	for i := range s.t.Reg.Decisions {
		if d := &s.t.Reg.Decisions[i]; d.ID == s.b.Design {
			if rec != nil {
				return fail("ambiguous", "author", "two design records share the id "+d.ID)
			}
			rec = d
		}
	}
	if rec == nil {
		return fail("needs-design", "author", "the design record "+s.b.Design+" does not exist")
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
	answer := fact.Unknown
	for _, d := range decisions(c.Body) {
		if d.subject == rec.ID {
			answer = d.verdict
		}
	}
	switch {
	case answer == fact.Pass:
		return nil
	case answer != fact.Unknown:
		return []Reason{{"approval-refused", "the ruling declines the design record " + rec.ID + ", or sets a condition", "human", answer}}
	case slices.Contains(words(c.Body), rec.ID):
		return nil
	}
	for _, b := range g.head.all {
		if b.Design == rec.ID && g.subject(b).namedIn(c.Body) {
			return nil
		}
	}
	return held("needs-design", "human", "the ruling names neither the design record nor a brief that cites it; comment \"approve "+rec.ID+"\" and link that")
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
// then: a human's comment that names the brief's file, the amending commit and the row.
func (s *subject) amended(ch *fact.Event) []Reason {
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
		switch {
		case bad != nil:
			why = bad
		case !s.formNames(c.Body, body, ch):
			why = fail("approval-elsewhere", "human", "the comment does not approve this change of check "+ch.Change.Check)
		default:
			if why = s.refused(c.At, r.issue, scopeCheckChange); why == nil {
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
		if b.Archived || b.Placeholder || s.state.Status != fact.Done || !s.flags.guarded() {
			continue
		}
		if p, _ := s.approve(scopeSecurity, true, func(p proven) []Reason { return s.outside(p.by) }); p == nil {
			out = append(out, tree.Finding{Rule: "gate-security-review", Sev: tree.Notice, Brief: b.ID, Path: b.Path, Unknown: t.Forge == nil,
				Msg: "no security review of this finished guarded brief is proven; a reviewer who did not write it must comment \"approve " + string(b.ID) + " security\""})
		}
	}
	return out
}
