// Package cards plans the issues that ask a person for something: to accept finished work, to
// decide, or to look at a board that stopped moving. It returns their text and opens none.
package cards

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Card is one issue to open. Marker is how a card that is already open is recognised.
type Card struct {
	Gate   *Gate    `json:"card,omitempty"`
	Brief  string   `json:"brief,omitempty"`
	Title  string   `json:"title"`
	Labels []string `json:"labels"`
	Marker string   `json:"marker"`
	Body   string   `json:"body"`
}

// Gate is the machine-readable line in a card about a brief.
type Gate struct {
	Schema         string `json:"schema"`
	Purpose        string `json:"purpose"`
	Brief          string `json:"brief"`
	Local          string `json:"local"`
	Repository     string `json:"repository,omitempty"`
	ID             string `json:"id,omitempty"`
	Version        int    `json:"version"`
	SourceRevision string `json:"source_revision,omitempty"`
	SourceURL      string `json:"source_url,omitempty"`
	VerifyRevision string `json:"verification_revision,omitempty"`
	VerifyURL      string `json:"verification_url,omitempty"`
	DecisionURL    string `json:"decision_url,omitempty"`
	AcceptanceURL  string `json:"acceptance_url,omitempty"`
	Unavailable    string `json:"could_not_check,omitempty"`

	// What a sign-off card is bound to: see Current.
	ChecksDigest string `json:"checks_digest,omitempty"`
	HoldsDigest  string `json:"holds_digest,omitempty"`
	Deliveries   string `json:"deliveries,omitempty"` // merge commits on record
	AsOf         string `json:"as_of,omitempty"`      // the newest event the card shows

	Answers []Answer `json:"answers,omitempty"`
	Open    []string `json:"open_items,omitempty"` // what Judge.OpenActions named when the card was made
	Later   []string `json:"later,omitempty"`      // see Judge
}

// Answer is what the gate says of one check. A card shows it and never judges by itself.
type Answer struct {
	ID     string    `json:"id"`
	Code   string    `json:"code"`         // Passed, Yours, NotRun, Unproven, or the gate's word for why it does not count
	By     string    `json:"by,omitempty"` // the person whose word stands for what NotRun or Unproven lack
	Failed bool      `json:"failed,omitempty"`
	Why    string    `json:"why,omitempty"`
	At     time.Time `json:"at,omitzero"` // of the run that decides
	Commit string    `json:"commit,omitempty"`
	Fell   bool      `json:"fell,omitempty"` // seen to fail without the work
	Unread bool      `json:"-"`              // it may count once the forge is read
}

const (
	Passed = "pass"
	Yours  = "needs-human" // only a person can say it

	// A person accepted these. Neither is a pass, and a card has to say so.
	NotRun   = "accepted-not-run"
	Unproven = "accepted-unproven" // it passed, and nothing shows that it can fail
	Refused  = "approval-refused"  // a person said no
	Mixed    = "approval-mixed"    // a person said yes and no, and has to say what holds
)

// Judge is the gate.
type Judge interface {
	Answers(*tree.Brief) []Answer // to every check, in their order
	YesFinishes(*tree.Brief) bool // a person's yes is all that the brief still needs
	// Design is the question about the design the work was built on; open: no person answered it
	// elsewhere, so a card must ask it. Nil when there is nothing to ask about.
	Design(*tree.Brief) (d *Design, open bool)
	// AskedElsewhere is Elsewhere or NotAbout when the number of the decision issue may not be read
	// as one of this repository, and "" when it may.
	AskedElsewhere(*tree.Brief) string
	// OpenActions is what a run that counts leaves for a person to do. A yes does not end it, so it is
	// about these only if the card names them.
	OpenActions(*tree.Brief) []tree.OpenAction
	// Later is what people wrote about the brief after its ruling and no program understands.
	Later(*tree.Brief) []string
}

// Elsewhere stands on a card in place of the link to a decision that was asked in another repository.
const Elsewhere = "in another repository, not named"

// NotAbout is the same for an issue here that is about something else. Without a # the forge makes
// no link of it.
func NotAbout(n int) string { return "issue " + strconv.Itoa(n) + " here does not name this brief" }

// Design asks a person for the approval that was due before the work began.
type Design struct {
	Ask  tree.Hold
	Path string // the file that holds the design
}

// Kind is one sort of card about a brief.
type Kind struct {
	label, purpose string
	key            func(*tree.Brief) string // what the marker names
	body           func(*page) string
}

var (
	// Acceptance asks a person to accept work that only they can finish.
	Acceptance = Kind{"verify-gate", "verification-acceptance", func(b *tree.Brief) string { return string(b.ID) }, acceptance}
	// Decision asks a person to choose before the work goes on.
	Decision = Kind{"needs-decision", "decision", func(b *tree.Brief) string { return b.Name }, decision}
)

// SignOff: only a card that asks for a yes to finished work is looked for on the forge.
func (k Kind) SignOff() bool { return k.label == Acceptance.label }

func (k Kind) marker(key string) string { return "<!-- " + k.label + ": " + key + " -->" }

// Plan lists the cards of one kind that are due and not there yet. bodies is the text of every issue
// with the kind's label, open or closed. A sign-off card is there only while it is Current. One that
// calls a check passed which no longer counts gives way to one that says so.
func Plan(t *tree.Tree, k Kind, bodies string, judge Judge) []Card {
	bodies = plain(bodies)
	have := map[string]bool{}
	for _, part := range strings.Split(bodies, k.open())[1:] {
		if key := keyOf(part); key != "" {
			have[key] = true
		}
	}
	out := []Card{}
	for b := range briefs(t) {
		overtaken := false
		if have[string(b.ID)] {
			if !k.SignOff() || t.Git != nil && t.Git.Shallow {
				continue
			}
			found, holds := rendered(t, b, bodies, judge, strings.Contains)
			if holds != fact.Fail { // that the forge was not read makes no new card due
				continue
			}
			// after a person's no the card waits: their next word decides whether it holds again
			overtaken = found && undone(b) && !slices.ContainsFunc(judge.Answers(b), func(a Answer) bool { return a.Code == Refused || a.Code == Mixed })
		}
		if !overtaken && !k.due(b, judge) {
			continue
		}
		var ask *Design
		if k.SignOff() {
			if d, open := judge.Design(b); open {
				ask = d
			}
		}
		p := newPage(t, b, k, ask, judge.AskedElsewhere(b), revision(t, b.Path))
		p.gate.Later = judge.Later(b)
		if k.SignOff() {
			p.gate.answered(judge.Answers(b))
			for _, a := range judge.OpenActions(b) {
				p.gate.Open = append(p.gate.Open, a.Ref)
			}
		}
		out = append(out, Card{Gate: &p.gate, Brief: b.Name, Title: title(k.label + ": " + b.Name + " — " + b.Title), Labels: []string{k.label},
			Marker: k.marker(k.key(b)), Body: k.body(p)})
	}
	slices.SortFunc(out, func(a, b Card) int { return cmp.Compare(a.Brief, b.Brief) })
	return out
}

// About is the brief that a text claims to be the sign-off card of, or "".
func About(body string) string {
	part, ok := strings.CutPrefix(plain(body), Acceptance.open())
	if !ok {
		return ""
	}
	return keyOf(part)
}

func (k Kind) open() string { return "<!-- " + k.label + ":" }

// keyOf is the brief that a marker names, in its short form; part starts after the marker's label.
func keyOf(part string) string {
	key, _, ok := strings.Cut(part, "-->")
	if key = strings.TrimSpace(key); !ok || strings.Contains(key, ">") {
		return ""
	}
	if r, ok := tree.ParseRef(key); ok && r.ID != "" {
		return string(r.ID)
	}
	return key
}

// Current says whether body is, to the letter, the sign-off card for the brief as it is now. Two
// things may differ, and are taken from the card: the commit its links point to, and which runs
// and states it shows, since later ones do not change what is asked. Of those runs the gate must
// still say that each check which the card calls passed did pass, and the card names all that a person
// still has to do; what has ended since may stay on it. The checks, holds, deliveries
// and the brief's own text must be those of today. Who opened, edited or closed the card is for the
// gate to ask.
func Current(t *tree.Tree, b *tree.Brief, body string, judge Judge) (fact.Result, string) {
	body = plain(body)
	part, ok := strings.CutPrefix(body, Acceptance.open())
	if !ok || keyOf(part) != string(b.ID) {
		return fact.Fail, "it is no sign-off card for " + string(b.ID)
	}
	g, ok := machine(part)
	ask, fits := g.design(b, judge)
	now := binding(b, ask)
	const again = ": a new card is needed"
	switch {
	case !ok || g.ChecksDigest == "":
		return fact.Fail, "the card does not say which checks it is about" + again
	case g.ChecksDigest != now.ChecksDigest:
		return fact.Fail, "the checks changed since the card was made" + again
	case !fits:
		return fact.Fail, "the questions changed since the card was made" + again
	case g.Deliveries != now.Deliveries:
		return fact.Fail, "something was delivered since the card was made" + again
	case t.Git != nil && t.Git.Shallow:
		return fact.Unknown, "this clone lacks the history that the card points into"
	}
	if _, err := t.Read(b.Path); err != nil {
		return fact.Unknown, "the brief could not be read: " + err.Error()
	}
	if !g.namesOpen(b, judge) {
		return fact.Fail, "a person still has to do something that the card does not name" + again
	}
	switch found, holds := rendered(t, b, body, judge, func(a, b string) bool { return a == b }); {
	case !found:
		return fact.Fail, "the text is not that of the card for the brief as it is now" + again
	case holds == fact.Unknown:
		return holds, "the forge was not read well enough to tell whether each check counts that the card calls passed"
	case holds != fact.Pass:
		return fact.Fail, "a check that the card calls passed does not count" + again
	}
	return fact.Pass, ""
}

// namesOpen: the card names all that a person still has to do.
func (g Gate) namesOpen(b *tree.Brief, judge Judge) bool {
	return !slices.ContainsFunc(judge.OpenActions(b), func(a tree.OpenAction) bool { return !slices.Contains(g.Open, a.Ref) })
}

// design is the question about the design that the card asks. fits: the card asks this and the open
// holds, and nothing else. One that asks for an answer which came elsewhere since still stands.
func (g Gate) design(b *tree.Brief, judge Judge) (d *Design, fits bool) {
	d, open := judge.Design(b)
	if d != nil && g.HoldsDigest == binding(b, d).HoldsDigest {
		return d, true
	}
	return nil, !open && g.HoldsDigest == binding(b, nil).HoldsDigest
}

// Stale lists the open sign-off cards that a new one replaces. Closing them settles nothing.
func Stale(t *tree.Tree, issues []*tree.Issue, judge Judge) (out []int) {
	for _, i := range issues {
		part, ok := strings.CutPrefix(plain(i.Body), Acceptance.open())
		if !ok || strings.EqualFold(i.State, "closed") || !slices.Contains(i.Labels, Acceptance.label) {
			continue
		}
		if b := t.ByID[fact.ID(keyOf(part))]; b != nil {
			if r, _ := Current(t, b, i.Body, judge); r == fact.Fail {
				out = append(out, i.Number)
			}
		}
	}
	return out
}

// rendered makes each card about the brief in text again. found: one of them is the same. holds: so
// it is, the gate counts what it calls passed, and it names what is still open; unknown, when only
// the forge could tell.
func rendered(t *tree.Tree, b *tree.Brief, text string, judge Judge, same func(text, card string) bool) (found bool, holds fact.Result) {
	tried := map[string]bool{}
	holds = fact.Fail
	for _, part := range strings.Split(text, Acceptance.open())[1:] {
		g, ok := machine(part)
		if !ok || keyOf(part) != string(b.ID) || g.ChecksDigest == "" || g.SourceRevision != "" && (t.Git == nil || t.Git.ByHash[g.SourceRevision] == nil) {
			continue
		}
		key, then := g.SourceRevision+fmt.Sprintf("%v %v %q", g.Answers, g.Later, g.Open), b
		if end, err := time.Parse(time.RFC3339Nano, g.AsOf); err == nil {
			key, then = key+g.AsOf, at(b, end)
		}
		if tried[key] {
			continue
		}
		tried[key] = true
		ask, fits := g.design(b, judge)
		if !fits {
			continue
		}
		// Where the decision was asked may have been unknown then, and what it says decides nothing. The
		// card says so itself when a ruling was not read.
		unread := false
		if !slices.ContainsFunc([]string{"", Elsewhere, NotAbout(b.DecisionIssue)}, func(where string) bool {
			p := newPage(t, then, Acceptance, ask, where, g.SourceRevision)
			p.gate.answered(g.Answers)
			p.gate.Later, p.gate.Open = g.Later, g.Open
			if same(text, plain(acceptance(p))) {
				return true
			}
			for i := range p.rulings {
				unread = unread || !p.rulings[i].Read
				p.rulings[i].Read = false
			}
			return p.rulings != nil && same(text, plain(acceptance(p)))
		}) {
			if unread {
				found, holds = true, fact.Unknown
			}
			continue
		}
		if found = true; !g.namesOpen(b, judge) {
			continue
		}
		if r := bears(judge.Answers(then), g.Answers); r == fact.Pass {
			return true, r
		} else if r == fact.Unknown {
			holds = r
		}
	}
	return found, holds
}

// worth orders the codes by what they say for the work.
func worth(code string) int { return map[string]int{NotRun: 1, Unproven: 2, Passed: 3}[code] }

// bears: the gate says of no check less than the card does, and saw each one fail that
// the card says failed without the work; and the card leaves none out.
func bears(gate, card []Answer) fact.Result {
	out := fact.Pass
	if len(gate) != len(card) {
		return fact.Fail
	}
	for i, c := range card {
		switch g := gate[i]; {
		case g.ID == c.ID && worth(g.Code) >= worth(c.Code) && (g.Fell || !c.Fell):
		case g.ID == c.ID && g.Unread && out == fact.Pass:
			out = fact.Unknown
		default:
			return fact.Fail
		}
	}
	return out
}

// at is the brief as it stood when its events ended at that time. One that keeps no records has
// only its present state. Deliveries stay: a card must know of every one.
func at(b *tree.Brief, end time.Time) *tree.Brief {
	if b.Stream == nil || !b.Stream.Native {
		return b
	}
	c := *b
	c.Events = slices.DeleteFunc(slices.Clone(b.Events), func(e fact.Event) bool { return e.At.After(end) && e.Kind != fact.KDelivery })
	c.State = fact.Reduce(c.Checks, c.Events)
	return &c
}

// binding is what an approval given on the card is about.
func binding(b *tree.Brief, ask *Design) (g Gate) {
	g.ChecksDigest, g.HoldsDigest = fact.ChecksDigest(b.Checks), tree.HoldsDigest(asked(b, ask))
	var merges []string
	var last time.Time
	for i := range b.Events {
		switch e := &b.Events[i]; {
		case e.Kind == fact.KDelivery && e.Delivery != nil:
			merges = append(merges, cmp.Or(e.Delivery.Merge, e.Commit, e.At.UTC().Format(time.RFC3339)))
		case e.At.After(last):
			last = e.At
			g.AsOf = last.UTC().Format(time.RFC3339Nano)
		}
	}
	slices.Sort(merges)
	g.Deliveries = strings.Join(slices.Compact(merges), " ")
	return g
}

// asked are all the questions on a sign-off card but the checks that only a person can answer.
func asked(b *tree.Brief, ask *Design) []tree.Hold {
	hs := tree.OnCard(b.Holds)
	if ask != nil {
		hs = append([]tree.Hold{ask.Ask}, hs...)
	}
	return hs
}

// machine reads the line for machines. It is the first thing after the marker: further down, a
// brief's own text can carry a copy.
func machine(part string) (g Gate, ok bool) {
	_, rest, _ := strings.Cut(part, "-->")
	line, ok := strings.CutPrefix(strings.TrimSpace(rest), blockOpen)
	line, _, end := strings.Cut(line, " -->")
	return g, ok && end && json.Unmarshal([]byte(line), &g) == nil
}

// plain drops what a forge may change in a text it keeps.
func plain(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }

// due: only the gate knows whether a person's yes to the work would finish it.
func (k Kind) due(b *tree.Brief, judge Judge) bool {
	if k.SignOff() {
		return judge.YesFinishes(b)
	}
	return b.Gate == "human" && undecided(b)
}

func briefs(t *tree.Tree) func(func(*tree.Brief) bool) {
	return func(yield func(*tree.Brief) bool) {
		for b := range t.Rows() {
			if b.Path != "" && b.InTable && !b.Placeholder && b.Name != "" && !yield(b) {
				return
			}
		}
	}
}

func undecided(b *tree.Brief) bool { return b.DecisionIssue == 0 && undone(b) }

func undone(b *tree.Brief) bool {
	return b.State.Status == fact.Implemented || b.State.Status == fact.Verified
}

func title(s string) string {
	const limit = 256
	s = tree.Visible(flat(s))
	if utf8.RuneCountInString(s) > limit {
		return string([]rune(s)[:limit-1]) + "…"
	}
	return s
}

// page is what the text of a card is written from.
type page struct {
	*tree.Brief
	gate                     Gate
	kind                     Kind
	design                   *Design
	ruling                   string // see Subject
	elsewhere                string // see Judge.AskedElsewhere
	rulings                  []Ruling
	link, designLink         string // the brief and its design at the commit they were read from
	pulls, risks             []string
	verify, evidence, trades string
}

const gitHub = "https://github.com/"

// newPage gathers a card for the brief as it was at the commit rev; "" when that is not known.
func newPage(t *tree.Tree, b *tree.Brief, k Kind, ask *Design, elsewhere, rev string) *page {
	p := &page{Brief: b, kind: k, rulings: Rulings(t, b), design: ask, elsewhere: elsewhere, gate: Gate{Schema: "gate-card/v1", Purpose: k.purpose, Brief: string(b.ID), Local: string(b.ID), ID: b.UUID, Version: max(b.Revision, 1)}}
	if k.SignOff() {
		w := binding(b, ask)
		p.gate.ChecksDigest, p.gate.HoldsDigest, p.gate.Deliveries, p.gate.AsOf = w.ChecksDigest, w.HoldsDigest, w.Deliveries, w.AsOf
	}
	raw, err := t.Read(b.Path)
	body := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if _, rest, ok := strings.Cut(body, "\n---\n"); ok && strings.HasPrefix(body, "---\n") {
		body = rest
	}
	p.risks = b.Risk.Names()
	text := func(name string) string { return strings.TrimSpace(legacy.Section(body, name)) }
	p.pulls, p.trades = legacy.PullLinks(body), text("Trade-offs")
	if p.verify, p.evidence = words(text("Verify")), words(text("Evidence")); b.Legacy == nil {
		p.verify, p.evidence = commandTable(b.Checks), runTable(b)
	}

	g := &p.gate
	if self := t.Reg.Self; self != "" && t.Reg.Cell != "" {
		g.Brief = t.Reg.Cell + ":" + self + ":" + b.ID.Stream() + ":" + b.ID.Num()
	}
	// What the repository says of itself is the same wherever the card is made or judged.
	if a := t.Reg.Aliases[t.Reg.Self]; !a.Unpublished {
		g.Repository = a.Repo
	}
	g.Repository = cmp.Or(g.Repository, t.Config.HomeRepo)
	repo := gitHub + g.Repository
	blob := repo + "/blob/" + cmp.Or(rev, "main") + "/"
	if p.link = link(b.Path, blob+b.Path); ask != nil {
		p.designLink = link(ask.Path, blob+ask.Path)
	}
	if rev != "" && err == nil {
		g.SourceRevision, g.SourceURL = rev, repo+"/blob/"+rev+"/"+b.Path
	} else {
		g.Unavailable = "source revision unavailable or brief differs from HEAD"
	}
	search := func(label string) string {
		return repo + "/issues?q=" + url.QueryEscape("is:issue label:"+label+` in:body "`+g.Local+`"`)
	}
	g.DecisionURL, g.AcceptanceURL = search(Decision.label), search(Acceptance.label)
	if p.elsewhere != "" {
		g.DecisionURL = ""
	} else if b.DecisionIssue > 0 {
		g.DecisionURL = fmt.Sprintf("%s/issues/%d", repo, b.DecisionIssue)
	}
	if g.Repository == "" {
		g.SourceURL, g.DecisionURL, g.AcceptanceURL = "", "", ""
	}
	p.ruling = Subject(t, b, p.head())
	return p
}

// answered also says at which commit the newest pass that counts was run.
func (g *Gate) answered(as []Answer) {
	g.Answers = as
	var last time.Time
	for _, a := range as {
		if a.Code != Passed || a.Commit == "" || a.At.Before(last) {
			continue
		}
		if last, g.VerifyRevision = a.At, a.Commit; g.Repository != "" {
			g.VerifyURL = gitHub + g.Repository + "/tree/" + a.Commit
		}
	}
}

// revision is HEAD, if the brief on disk is the one at HEAD: the caller loads the tree with HEAD as
// its base.
func revision(t *tree.Tree, path string) string {
	if t.Base == nil || t.Base.Git == nil || t.Git == nil || t.Base.Git.Head != t.Git.Head {
		return ""
	}
	now, err := t.Read(path)
	was, err2 := t.Base.Read(path)
	if err != nil || err2 != nil || string(now) != string(was) {
		return ""
	}
	return t.Git.Head
}

// commandTable and runTable are the same in full, for who wants to look.
func commandTable(checks []fact.Check) string {
	rows := []string{"| # | Command | Expected |", "|---|---|---|"}
	for _, c := range checks {
		rows = append(rows, "| "+cell(c.ID)+" | "+cell(cmp.Or(c.Run, c.Target))+" | "+cell(strings.Join(slices.DeleteFunc([]string{c.Text, matchers(c)}, func(s string) bool { return s == "" }), "; "))+" |")
	}
	return strings.Join(rows, "\n")
}

func matchers(c fact.Check) string {
	var out []string
	for _, e := range c.Expect {
		out = append(out, flat(e.Kind+" "+strings.TrimPrefix(e.Op, "==")+" "+e.Value))
	}
	return strings.Join(out, "; ")
}

func runTable(b *tree.Brief) string {
	r := b.State.LastRun
	if r == nil {
		return ""
	}
	rows := []string{fmt.Sprintf("Last run: %s by %s at %s: %s", r.At.UTC().Format("2006-01-02 15:04"), tree.Plain(who(r.By)), tree.Plain(r.Commit), r.Run.Verdict), "", "| # | Result | Output |", "|---|---|---|"}
	for _, c := range r.Run.Checks {
		rows = append(rows, "| "+cell(c.ID)+" | "+c.Result.String()+" | "+cell(c.Output)+" |")
	}
	return strings.Join(rows, "\n")
}

func who(a fact.Actor) string { return cmp.Or(a.Login, a.For, a.Kind, "unknown") }

func cell(s string) string { return strings.ReplaceAll(tree.Plain(s), "|", `\|`) }

// link names a file, and points to it.
func link(name, url string) string {
	return "[" + tree.Plain(name) + "](" + strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29", "<", "%3C").Replace(url) + ")"
}

// head opens every card about a brief: the marker and the line for machines.
func (p *page) head() string {
	raw, err := json.Marshal(p.gate)
	if err != nil {
		raw = []byte("{}")
	}
	return p.kind.marker(p.kind.key(p.Brief)) + "\n\n" + blockOpen + string(raw) + " -->\n\n"
}
