// Package gate decides whether a brief may be, or validly is, at a state, and whether a
// change to the repository keeps the promises the board rests on. Every caller asks here.
//
// Nothing a record says about itself is believed. Who ran a check is read from the commit
// that landed the record, what was delivered from history or the forge, and a human's
// decision from the comment on the forge. Whatever could not be read is Unknown, and
// Unknown never passes.
package gate

import (
	"cmp"
	"maps"
	"path"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Reason is one thing standing between a brief and a state, and who can remove it.
type Reason struct {
	Code   string      `json:"code"`
	Detail string      `json:"detail"`
	Owner  string      `json:"owner"` // author, implementer, verifier, reviewer, human, operator
	Result fact.Result `json:"result"`
}

// Verdict passes only when it carries no reason.
type Verdict struct {
	Result  fact.Result `json:"result"`
	Reasons []Reason    `json:"reasons,omitempty"`
}

func verdict(rs []Reason) Verdict {
	out := fact.Pass
	for _, r := range rs {
		if worse(r.Result, out) {
			out = r.Result
		}
	}
	// What stands in the way comes before what is missing because of it.
	slices.SortStableFunc(rs, func(a, b Reason) int { return cmp.Compare(btoi(b.Code == "blocked"), btoi(a.Code == "blocked")) })
	return Verdict{out, rs}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// worse orders Pass < Unknown < Held < Fail.
func worse(a, b fact.Result) bool {
	order := []fact.Result{fact.Pass, fact.Unknown, fact.Held, fact.Fail}
	return slices.Index(order, a) > slices.Index(order, b)
}

func fail(code, owner, detail string) []Reason {
	return []Reason{{code, detail, owner, fact.Fail}}
}
func held(code, owner, detail string) []Reason {
	return []Reason{{code, detail, owner, fact.Held}}
}
func unknown(code, owner, detail string) []Reason {
	return []Reason{{code, detail, owner, fact.Unknown}}
}

// offline are the reasons that reading the forge may take away: an approval, a review, a merge or an
// author is there or not. Every other unknown stays one, whoever looks.
var offline = []string{"forge-unread", "card-unread", "delivery-unknown", "delivery-unproven", "review-unproven", "actor-unknown", "runner-unread"}

// NeedsForge reports whether a finding of this rule may be gone once the forge is read.
func NeedsForge(rule string) bool {
	return slices.Contains(offline, strings.TrimPrefix(rule, "gate-"))
}

// Gate is the decision over one tree. It only caches; asking twice gives the same answer.
type Gate struct {
	t      *tree.Tree
	head   *board
	base   *board // nil when the tree has no base: then the tree itself is the landed state
	landed *lane
	gaps   map[string]tree.Gap
	people *tree.Config // who is trusted, as of the base: a change cannot appoint its own approver

	signOffs []signOff
	counted  map[*tree.Brief]*counting
	turn     turn
	subjects map[*tree.Brief]*subject
	pages    func() *pages // read when somebody asks first
	titles   func() map[string]map[*tree.Commit]bool

	// Proposed is for the conversion alone: the earlier pages that it is about to put on record.
	Proposed map[fact.ID]*fact.Earlier

	// Bound comes from whoever keeps the instances of the work patterns: the node that a brief is at. A
	// brief that is not in it is at none, so an instance without a known node goes in as an empty one.
	Bound map[fact.ID]Node
}

// Node is a node of a work pattern, and the one where the paths of that pattern join.
type Node struct{ ID, Join string }

func New(t *tree.Tree) *Gate {
	g := &Gate{t: t, head: index(t), people: t.Config, gaps: gapsByPath(t), signOffs: signOffs(t.Forge), counted: map[*tree.Brief]*counting{}, subjects: map[*tree.Brief]*subject{}}
	g.pages, g.titles = sync.OnceValue(g.readPages), sync.OnceValue(g.byTitle)
	if t.Base != nil {
		g.base, g.people = index(t.Base), t.Base.Config
	}
	if g.people == nil {
		g.people = &tree.Config{}
	}
	return g
}

// Each does something with every index below n on every core, each with a gate of its own over the same
// tree. What they looked up is known here afterwards.
func (g *Gate) Each(n int, do func(own *Gate, i int)) {
	g.t.Share()
	if g.t.Base != nil {
		g.t.Base.Share()
	}
	g.lane()
	var next atomic.Int64
	var wg sync.WaitGroup
	each := make([]Gate, min(runtime.GOMAXPROCS(0), n))
	for i := range each {
		each[i] = *g
		own := &each[i]
		own.subjects, own.counted = map[*tree.Brief]*subject{}, map[*tree.Brief]*counting{}
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				do(own, i)
			}
		})
	}
	wg.Wait()
	for i := range each {
		maps.Copy(g.subjects, each[i].subjects)
		maps.Copy(g.counted, each[i].counted)
	}
}

// Decide says whether the brief may be at the given state now.
func Decide(t *tree.Tree, id fact.ID, to fact.Status) Verdict { return New(t).Decide(id, to) }

func (g *Gate) Decide(id fact.ID, to fact.Status) Verdict {
	if !to.Valid() {
		return verdict(fail("bad-status", "author", "no such state: "+string(to)))
	}
	b, why := g.only(id)
	if why != nil {
		return verdict(why)
	}
	return g.judge(b, to)
}

func (g *Gate) only(id fact.ID) (*tree.Brief, []Reason) {
	recs := g.head.byID[normID(id)]
	switch {
	case len(recs) == 0:
		return nil, fail("no-brief", "author", "no brief has this id")
	case len(recs) > 1 || len(g.head.sharing(recs[0])) > 1:
		return nil, fail("ambiguous", "author", "more than one brief answers to this identity; give each its own id and uuid")
	}
	return recs[0], nil
}

// YesFinishes: the work is delivered, it is a person's to accept, and nothing else keeps the brief
// from being done. Only then is a person asked, and only then does anything say that it waits for one.
func (g *Gate) YesFinishes(b *tree.Brief) bool {
	if at := b.State.Status; at != fact.Implemented && at != fact.Verified || len(g.BeforeYes(b)) > 0 {
		return false
	}
	s := g.subject(b)
	return len(s.reasons(fact.Done)) > 0 && (s.flags.guarded() || len(tree.OnCard(s.holds())) > 0 || s.personal() != nil)
}

// BeforeYes is what else keeps the brief from being done: all that a person's yes to the delivery
// and to every question on the sign-off card would leave open. What only the forge can tell is
// left out when nobody read it.
func (g *Gate) BeforeYes(b *tree.Brief) []Reason {
	if _, why := g.only(b.ID); why != nil {
		return why
	}
	s := *g.subject(b)
	s.yes = true
	why := verdict(append(s.reasons(fact.Done), s.saidNo()...)).Reasons
	if g.t.Forge == nil {
		why = slices.DeleteFunc(why, func(r Reason) bool { return r.Code == "forge-unread" })
	}
	return why
}

// subject is one brief under judgement.
type subject struct {
	*Gate
	b     *tree.Brief
	was   *tree.Brief // the same brief at the base, if it was there
	state fact.State
	ids   []fact.ID // every board id the brief had on either side
	flags flags
	yes   bool // take it that a person said yes to the delivery and all that the card asks

	*looked
}

// looked is what was looked up about a brief, whoever asks and whatever a person would say to it. It is
// worked out once, when it is first asked for.
type looked struct {
	merges     []merge
	mergeWhy   []Reason
	mergesRead mark
	all        []merge
	workRead   mark
	landedAll  []merge
	landedRead mark
	unlisted   []Reason        // why there may be more merges than deliveries gives
	vouches    map[string]bool // merges that a person named as this brief's
	vouchRead  mark
	asksDesign designAsk
	designRead mark

	unsettled     []Unsettled
	unsettledRead mark
	uncompared    []Reason // why there may be more of them
	unapproved    []Reason
	agentsRead    bool      // another agent's word on its checks is enough
	seconded      time.Time // when the approval came that second found
	settledAt     time.Time // when the one came that settled them
	compared      compared
	editors       editors
	outcomes      map[string]*outcome
}

type compared struct {
	mark
	out []Unsettled
	why []Reason
}

type editors struct {
	mark
	who []fact.Actor
	by  []*tree.Commit
	err error
}

type outcome struct {
	mark
	why []Reason
	run *fact.Event
}

// requirement is one row of what a state needs. It binds every state from From on.
type requirement struct {
	From  fact.Status
	Doc   string
	Check func(*subject, fact.Status) []Reason
}

var requirements = []requirement{
	{fact.Todo, "the brief's own files could be read", (*subject).readable},
	{fact.InProgress, "a guarded brief cites an approved design record before work starts", (*subject).designed},
	{fact.InProgress, "no issue it comes from has a label that only the owner takes off, or a person decides", (*subject).calm},
	{fact.Implemented, "a human ruled on a guarded brief before the act", (*subject).ruled},
	{fact.Implemented, "the work was delivered", (*subject).delivered},
	{fact.Verified, "the four risk answers are known", (*subject).riskKnown},
	{fact.Verified, "nobody changed a check after delivery without a second identity", (*subject).checksHeld},
	{fact.Verified, "nobody took somebody else's bad result off a page without records", (*subject).nothingErased},
	{fact.Verified, "every current check passed for someone else, on landed code", (*subject).covered},
	{fact.Verified, "somebody else than the author of the brief ran one of its checks", (*subject).anotherVerifier},
	{fact.Verified, "a human approved what cannot be undone", (*subject).irreversible},
	{fact.Done, "the delivery was reviewed", (*subject).reviewed},
	{fact.Done, "the delivery is on a file that the brief names", (*subject).onItsFiles},
	{fact.Done, "what the brief says in its fields changed since the delivery only with a review", (*subject).pageHeld},
	{fact.Done, "a human approved a guarded brief", (*subject).signedOff},
}

func (g *Gate) judge(b *tree.Brief, to fact.Status) Verdict {
	return verdict(g.subject(b).reasons(to))
}

func (g *Gate) subject(b *tree.Brief) *subject {
	s := g.subjects[b]
	if s == nil {
		if s = g.newSubject(b); g.Proposed == nil && g.subjects != nil { // the conversion changes what it judges
			g.subjects[b] = s
		}
	}
	return s
}

func (g *Gate) newSubject(b *tree.Brief) *subject {
	s := &subject{Gate: g, b: b, was: g.before(b), state: fact.Reduce(b.Checks, b.Events), ids: []fact.ID{b.ID}, looked: &looked{}}
	s.flags = flagsOf(b)
	if s.was != nil {
		if normID(s.was.ID) != normID(b.ID) {
			s.ids = append(s.ids, s.was.ID)
		}
		if old := flagsOf(s.was); old.lost(s.flags) != "" && !s.typedApproval(scopeRelabel) {
			s.flags = s.flags.or(old)
		}
	}
	return s
}

func (s *subject) reasons(to fact.Status) []Reason {
	if out := s.onHold(to); out != nil {
		return out
	}
	if e := s.state.Since; e != nil && e.Basis != fact.Recorded && s.state.Status == to && to.Rank() == 0 && s.landedEvent(e) {
		return s.readable(to) // blocked and withdrawn were converted as they stood
	}
	switch to {
	case fact.Todo:
		return s.readable(to)
	case fact.Blocked:
		if s.state.Status == fact.Done {
			return fail("blocked-after-done", "author", "a finished brief cannot become blocked")
		}
		return s.readable(to)
	case fact.Withdrawn:
		return slices.Concat(s.readable(to), s.withdrawable())
	}
	if s.grandfathered(to) {
		if to.Rank() < fact.Verified.Rank() {
			return nil
		}
		return s.amendments() // the old state rests on approvals the forge can still show
	}
	var out []Reason
	for _, r := range requirements {
		if to.Rank() >= r.From.Rank() {
			out = append(out, r.Check(s, to)...)
		}
	}
	return out
}

// grandfathered accepts a state that was converted from the old store, but only one that
// was already there: a change cannot bring its own past along.
func (s *subject) grandfathered(to fact.Status) bool {
	e := s.state.Since
	if e == nil || e.Basis == fact.Recorded || !s.landedEvent(e) || s.state.Status.Rank() < max(to.Rank(), 1) {
		return false
	}
	return e.Basis == fact.Imported || (e.Basis == fact.Inferred && !s.flags.guarded())
}

// converted: the brief had come as far as to when it was converted, and has not gone back since. What
// was not asked of that step then is not asked when it takes the next one either.
func (s *subject) converted(to fact.Status) bool {
	if s.grandfathered(to) {
		return true
	}
	var old []fact.Event
	for i := range s.b.Events {
		switch e := &s.b.Events[i]; {
		case e.Kind != fact.KState || e.State == nil:
		case e.Basis != fact.Recorded:
			if s.landedEvent(e) {
				old = append(old, *e)
			}
		case e.State.To.Rank() < to.Rank():
			return false
		}
	}
	then := fact.Reduce(nil, old)
	return then.Since != nil && min(then.Status.Rank(), s.state.Status.Rank()) >= to.Rank() && (then.Since.Basis == fact.Imported || then.Since.Basis == fact.Inferred && !s.flags.guarded())
}

// graded are the notes a converted brief leaves about something it did read, and already
// recorded as unknown, as inferred or as the worse of two answers. They hide nothing.
var graded = []string{"result-exit-only", "result-prose", "result-empty", "result-struck", "evidence-width",
	"outcome-disagrees", "outcome-reason-differs", "state-unrecorded", "verdict-word", "verdict-over-several-runs",
	"evidence-unlinked", "answer-kept", "verify-always-passes", "delivery-unfound", "delivery-inferred"}

// harmless: a gap in the list of files a brief declares says nothing about what was proven.
func harmless(gap tree.Gap) bool {
	class, _, ok := strings.Cut(gap.Why, ":")
	return ok && !gap.Blocks && (slices.Contains(graded, class) || strings.HasPrefix(class, "files-"))
}

// aboutRuns: the gap leaves open which old run is the latest, and nothing else.
func aboutRuns(gap tree.Gap) bool {
	class, _, ok := strings.Cut(gap.Why, ":")
	return ok && !gap.Blocks && (class == "run-undated" || class == "outcome-unplaced")
}

// gapsByPath files each unread thing under its path, and an unread record under its brief's directory.
func gapsByPath(t *tree.Tree) map[string]tree.Gap {
	out := map[string]tree.Gap{}
	for _, gap := range t.Gaps {
		if harmless(gap) {
			continue
		}
		at := gap.Path
		if dir, rest, ok := strings.Cut(at, "/records/"); ok {
			num, _, _ := strings.Cut(rest, "/")
			at = dir + "/records/" + num
		}
		if _, known := out[at]; !known || !aboutRuns(gap) {
			out[at] = gap
		}
	}
	return out
}

func (s *subject) readable(to fact.Status) []Reason {
	dir := path.Dir(s.b.Path)
	for _, at := range []string{s.b.Path, dir, dir + "/README.md", dir + "/records", dir + "/records/" + s.b.ID.Num()} {
		if gap, ok := s.gaps[at]; ok && (!aboutRuns(gap) || to.Rank() >= fact.Verified.Rank() && !s.overtaken(at)) {
			return unknown("unreadable", "author", gap.Path+" could not be read: "+gap.Why)
		}
	}
	return nil
}

// overtaken: every old record that may tell of a run the brief already holds is beside the point,
// as it agrees that all passed, or a later run answered every check again.
func (s *subject) overtaken(at string) bool {
	for _, gap := range s.t.Gaps {
		class, text, _ := strings.Cut(gap.Why, ": ")
		if gap.Path != at || harmless(gap) {
			continue
		}
		src, _, _ := strings.Cut(text, " ")
		i := slices.IndexFunc(s.b.Events, func(e fact.Event) bool { return e.Kind == fact.KRun && e.Run != nil && e.Src == src })
		if class != "outcome-unplaced" || i < 0 {
			return false
		}
		if e := &s.b.Events[i]; !allPassed(e.Run) && !slices.ContainsFunc(s.Counted(s.b).Events, func(r fact.Event) bool {
			return r.Kind == fact.KRun && r.Run != nil && r.At.Sub(e.At) > 24*time.Hour && !slices.ContainsFunc(s.b.Checks, func(c fact.Check) bool {
				return !slices.ContainsFunc(r.Run.Checks, func(x fact.CheckResult) bool { return x.ID == c.ID })
			})
		}) {
			return false
		}
	}
	return true
}

func allPassed(r *fact.Run) bool {
	return r.Verdict == fact.Pass && r.Blocker == nil && !slices.ContainsFunc(r.Checks, func(x fact.CheckResult) bool { return x.Result != fact.Pass })
}

func (s *subject) riskKnown(fact.Status) []Reason {
	if s.b.RiskSet || s.flags.guarded() {
		return nil
	}
	return unknown("risk-unanswered", "author", "answer all four risk questions; the gate is derived from them")
}
