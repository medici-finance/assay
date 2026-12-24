// Package cards plans the issues that ask a person for something: to accept finished work, to
// decide, or to look at a board that stopped moving. It returns their text and opens none.
package cards

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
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
	// Adjudicate says that a check of the last run is held, so the close needs a ruling on it first.
	Adjudicate bool `json:"adjudicationRoute,omitempty"`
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
}

// Kind is one sort of card about a brief.
type Kind struct {
	label, purpose string
	key            func(*tree.Brief) string // what the marker names
	due            func(*tree.Brief) bool
	body           func(*page) string
}

var (
	// Acceptance asks a person to accept work whose checks passed.
	Acceptance = Kind{"verify-gate", "verification-acceptance", func(b *tree.Brief) string { return string(b.ID) }, awaiting, acceptance}
	// Decision asks a person to choose before the work goes on.
	Decision = Kind{"needs-decision", "decision", func(b *tree.Brief) string { return b.Name }, undecided, decision}
)

func (k Kind) marker(key string) string { return "<!-- " + k.label + ": " + key + " -->" }

// Plan lists the cards of one kind that are due and not there yet. bodies is the text of every issue
// with the kind's label, open or closed. A sign-off card is there only while it is Current.
func Plan(t *tree.Tree, k Kind, bodies string) []Card {
	bodies = plain(bodies)
	have := map[string]bool{}
	for _, part := range strings.Split(bodies, k.open())[1:] {
		if key := keyOf(part); key != "" {
			have[key] = true
		}
	}
	out := []Card{}
	for b := range due(t, k) {
		if have[string(b.ID)] && (k.label != Acceptance.label || t.Git != nil && t.Git.Shallow || rendered(t, b, bodies, strings.Contains)) {
			continue
		}
		p := newPage(t, b, k, revision(t, b.Path))
		out = append(out, Card{Gate: &p.gate, Brief: b.Name, Title: title(k.label + ": " + b.Name + " — " + b.Title), Labels: []string{k.label},
			Marker: k.marker(k.key(b)), Body: k.body(p), Adjudicate: b.State.Status == fact.Verified && k.label == Acceptance.label && held(b)})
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
// and states it shows, since later ones do not change what is asked. The checks, holds, deliveries
// and the brief's own text must be those of today. Who opened, edited or closed the card is for the
// gate to ask.
func Current(t *tree.Tree, b *tree.Brief, body string) (fact.Result, string) {
	body = plain(body)
	part, ok := strings.CutPrefix(body, Acceptance.open())
	if !ok || keyOf(part) != string(b.ID) {
		return fact.Fail, "it is no sign-off card for " + string(b.ID)
	}
	g, ok := machine(part)
	now := binding(b)
	const again = ": a new card is needed"
	switch {
	case !ok || g.ChecksDigest == "":
		return fact.Fail, "the card does not say which checks it is about" + again
	case g.ChecksDigest != now.ChecksDigest:
		return fact.Fail, "the checks changed since the card was made" + again
	case g.HoldsDigest != now.HoldsDigest:
		return fact.Fail, "the open remarks changed since the card was made" + again
	case g.Deliveries != now.Deliveries:
		return fact.Fail, "something was delivered since the card was made" + again
	case t.Git != nil && t.Git.Shallow:
		return fact.Unknown, "this clone lacks the history that the card points into"
	}
	if _, err := t.Read(b.Path); err != nil {
		return fact.Unknown, "the brief could not be read: " + err.Error()
	}
	if !rendered(t, b, body, func(a, b string) bool { return a == b }) {
		return fact.Fail, "the text is not that of the card for the brief as it is now" + again
	}
	return fact.Pass, ""
}

// Stale lists the open sign-off cards that a new one replaces. Closing them settles nothing.
func Stale(t *tree.Tree, issues []*tree.Issue) (out []int) {
	for _, i := range issues {
		part, ok := strings.CutPrefix(plain(i.Body), Acceptance.open())
		if !ok || strings.EqualFold(i.State, "closed") || !slices.Contains(i.Labels, Acceptance.label) {
			continue
		}
		if b := t.ByID[fact.ID(keyOf(part))]; b != nil {
			if r, _ := Current(t, b, i.Body); r == fact.Fail {
				out = append(out, i.Number)
			}
		}
	}
	return out
}

// rendered makes each card about the brief in text again, and says whether one of them is the same.
func rendered(t *tree.Tree, b *tree.Brief, text string, same func(text, card string) bool) bool {
	tried := map[string]bool{}
	for _, part := range strings.Split(text, Acceptance.open())[1:] {
		g, ok := machine(part)
		if !ok || keyOf(part) != string(b.ID) || g.ChecksDigest == "" || g.SourceRevision != "" && (t.Git == nil || t.Git.ByHash[g.SourceRevision] == nil) {
			continue
		}
		key, then := g.SourceRevision, b
		if end, err := time.Parse(time.RFC3339Nano, g.AsOf); err == nil {
			key, then = key+g.AsOf, at(b, end)
		}
		if !tried[key] && same(text, plain(acceptance(newPage(t, then, Acceptance, g.SourceRevision)))) {
			return true
		}
		tried[key] = true
	}
	return false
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
func binding(b *tree.Brief) (g Gate) {
	g.ChecksDigest, g.HoldsDigest = fact.ChecksDigest(b.Checks), tree.HoldsDigest(tree.OnCard(b.Holds))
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

// machine reads the line for machines. It is the first thing after the marker: further down, a
// brief's own text can carry a copy.
func machine(part string) (g Gate, ok bool) {
	_, rest, _ := strings.Cut(part, "-->")
	line, ok := strings.CutPrefix(strings.TrimSpace(rest), "<!-- assay-card: ")
	line, _, end := strings.Cut(line, " -->")
	return g, ok && end && json.Unmarshal([]byte(line), &g) == nil
}

// plain drops what a forge may change in a text it keeps.
func plain(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }

func due(t *tree.Tree, k Kind) func(func(*tree.Brief) bool) {
	return func(yield func(*tree.Brief) bool) {
		for b := range t.Rows() {
			if b.Path != "" && b.InTable && !b.Placeholder && b.Name != "" && b.Gate == "human" && k.due(b) && !yield(b) {
				return
			}
		}
	}
}

// awaiting: verified, or implemented and passed: the last run passed, it left nothing held, and no
// check has failed since. An imported pass may have lost which check text it answered; a native one
// must answer every check as it is now. A hold the card does not rule on comes first.
func awaiting(b *tree.Brief) bool {
	s := b.State
	if len(tree.OnCard(b.Holds)) < len(b.Holds) {
		return false // closing a card would settle more than the card asks
	}
	if s.Status != fact.Implemented {
		return s.Status == fact.Verified
	}
	all, _ := s.Covered(b.Checks)
	return s.LastRun != nil && s.LastRun.Run.Verdict == fact.Pass && !held(b) && (all == fact.Pass || all == fact.Unknown && b.Legacy != nil)
}

func undecided(b *tree.Brief) bool {
	return b.DecisionIssue == 0 && (b.State.Status == fact.Implemented || b.State.Status == fact.Verified)
}

func held(b *tree.Brief) bool {
	r := b.State.LastRun
	return r != nil && (r.Run.Verdict == fact.Held || slices.ContainsFunc(r.Run.Checks, func(c fact.CheckResult) bool { return c.Result == fact.Held }))
}

func title(s string) string {
	const limit = 256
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
	link                     string // the brief at the commit it was read from
	pulls, risks             []string
	verify, evidence, trades string
}

const gitHub = "https://github.com/"

// newPage gathers a card for the brief as it was at the commit rev; "" when that is not known.
func newPage(t *tree.Tree, b *tree.Brief, k Kind, rev string) *page {
	p := &page{Brief: b, kind: k, gate: Gate{Schema: "gate-card/v1", Purpose: k.purpose, Brief: string(b.ID), Local: string(b.ID), ID: b.UUID, Version: max(b.Revision, 1)}}
	if k.label == Acceptance.label {
		w := binding(b)
		p.gate.ChecksDigest, p.gate.HoldsDigest, p.gate.Deliveries, p.gate.AsOf = w.ChecksDigest, w.HoldsDigest, w.Deliveries, w.AsOf
	}
	raw, err := t.Read(b.Path)
	body := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if _, rest, ok := strings.Cut(body, "\n---\n"); ok && strings.HasPrefix(body, "---\n") {
		body = rest
	}
	for _, r := range []struct {
		yes  bool
		name string
	}{{b.Risk.Regulatory, "regulatory"}, {b.Risk.Customer, "customer"}, {b.Risk.Irreversible, "irreversible"}, {b.Risk.SensitiveData, "sensitive-data"}} {
		if r.yes {
			p.risks = append(p.risks, r.name)
		}
	}
	text := func(name string) string { return strings.TrimSpace(legacy.Section(body, name)) }
	p.pulls, p.trades = legacy.PullLinks(body), text("Trade-offs")
	if p.verify, p.evidence = text("Verify"), text("Evidence"); b.Legacy == nil {
		p.verify, p.evidence = checkTable(b.Checks), runTable(b)
	}

	g := &p.gate
	if self := t.Reg.Self; self != "" && t.Reg.Cell != "" {
		g.Brief = t.Reg.Cell + ":" + self + ":" + b.ID.Stream() + ":" + b.ID.Num()
	}
	g.Repository = t.Config.HomeRepo
	if a := t.Reg.Aliases[t.Reg.Self]; g.Repository == "" && !a.Unpublished {
		g.Repository = a.Repo
	}
	repo := gitHub + g.Repository
	p.link = "[" + b.Path + "](" + repo + "/blob/" + cmp.Or(rev, "main") + "/" + b.Path + ")"
	if rev != "" && err == nil {
		g.SourceRevision, g.SourceURL = rev, repo+"/blob/"+rev+"/"+b.Path
	} else {
		g.Unavailable = "source revision unavailable or brief differs from HEAD"
	}
	for _, e := range b.Events {
		if e.Kind == fact.KRun && e.Run.Verdict == fact.Pass {
			g.VerifyRevision, g.VerifyURL = e.Commit, ""
			if e.Commit != "" {
				g.VerifyURL = repo + "/tree/" + e.Commit
			}
		}
	}
	search := func(label string) string {
		return repo + "/issues?q=" + url.QueryEscape("is:issue label:"+label+` in:body "`+g.Local+`"`)
	}
	g.DecisionURL, g.AcceptanceURL = search(Decision.label), search(Acceptance.label)
	if b.DecisionIssue > 0 {
		g.DecisionURL = fmt.Sprintf("%s/issues/%d", repo, b.DecisionIssue)
	}
	if g.Repository == "" {
		g.SourceURL, g.VerifyURL, g.DecisionURL, g.AcceptanceURL = "", "", "", ""
	}
	return p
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

func checkTable(checks []fact.Check) string {
	rows := []string{"| # | Command | Expect |", "|---|---|---|"}
	for _, c := range checks {
		want := make([]string, len(c.Expect))
		for i, e := range c.Expect {
			want[i] = strings.TrimSpace(e.Kind + " " + e.Op + " " + e.Value)
		}
		rows = append(rows, "| "+cell(c.ID)+" | "+cell(cmp.Or(c.Run, c.Target, c.Text))+" | "+cell(strings.Join(want, "; "))+" |")
	}
	return strings.Join(rows, "\n")
}

func runTable(b *tree.Brief) string {
	r := b.State.LastRun
	if r == nil {
		return ""
	}
	rows := []string{fmt.Sprintf("%s by %s at `%s`: %s", r.At.UTC().Format("2006-01-02 15:04"), who(r.By), r.Commit, r.Run.Verdict), "", "| # | Result | Output |", "|---|---|---|"}
	for _, c := range r.Run.Checks {
		rows = append(rows, "| "+cell(c.ID)+" | "+c.Result.String()+" | "+cell(c.Output)+" |")
	}
	return strings.Join(rows, "\n")
}

func who(a fact.Actor) string { return cmp.Or(a.Login, a.For, a.Kind, "unknown") }

func cell(s string) string {
	return strings.NewReplacer("|", `\|`, "\n", " ", "<!--", "&lt;!--").Replace(s)
}

// head opens every card about a brief: the marker, the line for machines, and the links.
func (p *page) head() string {
	raw, err := json.Marshal(p.gate)
	if err != nil {
		raw = []byte("{}")
	}
	g := p.gate
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n<!-- assay-card: %s -->\n\n**Card purpose:** `%s`. Related records remain separate; links grant no acceptance authority.\n\n", p.kind.marker(p.kind.key(p.Brief)), raw, g.Purpose)
	fmt.Fprintf(&b, "**Canonical brief:** `%s` (revision %d).\n\n", g.Brief, g.Version)
	for _, l := range [][2]string{{"Decision record (or search)", g.DecisionURL}, {"Verification acceptance records (search)", g.AcceptanceURL},
		{"Brief source revision", g.SourceURL}, {"Recorded verification revision (not acceptance)", g.VerifyURL}} {
		if l[1] != "" {
			fmt.Fprintf(&b, "- [%s](%s)\n", l[0], l[1])
		}
	}
	if g.Unavailable != "" {
		fmt.Fprintf(&b, "\nLink provenance: could-not-check — %s.\n", g.Unavailable)
	}
	b.WriteString("\nA closed earlier decision does not satisfy verification. Final acceptance still requires the independent verification prerequisite and the existing human-only close path. Combined decision/acceptance cards are not supported.\n\n")
	return b.String()
}
