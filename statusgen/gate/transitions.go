package gate

import (
	"cmp"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/record"
	"github.com/medici-finance/assay/statusgen/tree"
)

// skew is how far apart two honest clocks may be.
const skew = 10 * time.Minute

// Transitions judges the change from t.Base to t. Every finding refuses the change, the
// Unknown ones too: they say what could not be decided, and that is never a pass.
//
// The base must be the merge base of the change, so what others landed since is neither
// blamed on it nor hidden by it.
func Transitions(t *tree.Tree) []tree.Finding { return New(t).Transitions() }

// Refused reports whether findings stop a change.
func Refused(fs []tree.Finding) bool {
	return slices.ContainsFunc(fs, func(f tree.Finding) bool { return f.Sev == tree.Problem })
}

func (g *Gate) Transitions() []tree.Finding {
	c := &change{Gate: g, kept: map[*tree.Brief]bool{}}
	if g.base == nil {
		c.whole("", unknown("no-base", "operator", "the change has no base to compare with; fetch enough history to find its merge base"))
		return c.out
	}
	c.unreadable()
	c.generated()
	c.ambiguous()
	for _, b := range g.head.all {
		c.brief(b)
	}
	c.dropped()
	c.stores()
	c.delivering()
	c.designs()
	slices.SortStableFunc(c.out, func(a, b tree.Finding) int {
		return cmp.Or(cmp.Compare(a.Brief, b.Brief), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Key, b.Key))
	})
	return slices.CompactFunc(c.out, func(a, b tree.Finding) bool { return a == b })
}

type change struct {
	*Gate
	kept map[*tree.Brief]bool // base records that still stand after the change
	out  []tree.Finding
	read int // deliveries that converting reads out of history, which no old table shows
}

func (c *change) add(b *tree.Brief, key string, rs []Reason) {
	for _, r := range rs {
		c.out = append(c.out, tree.Finding{Rule: "gate-" + r.Code, Sev: tree.Problem, Brief: b.ID, Path: b.Path, Key: key,
			Msg: r.Detail, Unknown: r.Result == fact.Unknown})
	}
}

func (c *change) whole(p string, rs []Reason) {
	for _, r := range rs {
		c.out = append(c.out, tree.Finding{Rule: "gate-" + r.Code, Sev: tree.Problem, Path: p, Msg: r.Detail, Unknown: r.Result == fact.Unknown})
	}
}

// unreadable: a record that cannot be read may be the one that holds a brief back.
func (c *change) unreadable() {
	for _, side := range []struct {
		t    *tree.Tree
		name string
	}{{c.t, "after the change"}, {c.t.Base, "at the base"}} {
		for _, gap := range side.t.Gaps {
			if gap.Blocks || strings.Contains(gap.Path, "/records/") {
				c.whole(gap.Path, unknown("unreadable", "author", "could not be read "+side.name+": "+gap.Why))
			}
		}
	}
}

// converted names the streams whose store this change turns from tables into records.
func (g *Gate) converted() []string {
	var out []string
	for _, b := range g.head.all {
		if was := g.before(b); was != nil && b.Stream != nil && was.Stream != nil && b.Stream.Native && !was.Stream.Native && !slices.Contains(out, b.Stream.Name) {
			out = append(out, b.Stream.Name)
		}
	}
	return out
}

// stores: a conversion rewrites every record at once, so it is refused here, always. What lets it
// through is a second run that gives the same bytes, and the owner's own hand. And once a
// repository keeps records, no stream of tables may come in.
func (c *change) stores() {
	if n := len(c.converted()); n > 0 {
		c.whole("", fail("conversion", "owner", "this change converts "+strconv.Itoa(n)+" streams to records and adds "+strconv.Itoa(c.read)+" deliveries read from history; run `statusgen migrate records-v1` on its base and compare: every file must come out the same; then the owner of the repository merges it past this finding"))
	}
	native := func(t *tree.Tree, name string) (is, any bool) {
		for _, s := range slices.Concat(t.Streams, t.Archived) {
			is, any = is || s.Native && s.Name == name, any || s.Native
		}
		return is, any
	}
	for _, s := range slices.Concat(c.t.Streams, c.t.Archived) {
		was, any := native(c.t.Base, s.Name)
		if !s.Native && any && (was || !slices.ContainsFunc(slices.Concat(c.t.Base.Streams, c.t.Base.Archived), func(o *tree.Stream) bool { return o.Name == s.Name })) {
			c.whole(s.Path, fail("not-records", "author", "this repository keeps records; a stream whose board is a table cannot come in or come back, create it with statusgen"))
		}
	}
}

// generated: the board has one writer, and it is not a branch.
func (c *change) generated() {
	views := map[string]bool{"STATUS.md": true,
		"docs/streams/FINDINGS.md": registerDir(c.t.Reg.Findings, "docs/streams/findings/"),
		"docs/streams/INTAKE.md":   registerDir(c.t.Reg.Intake, "docs/streams/intake/")}
	for _, p := range c.t.Changed {
		if views[path.Clean(p)] {
			c.whole(p, fail("generated", "author", "this file is written by the board job only; restore it to the base version"))
		}
	}
}

func registerDir(rs []tree.Record, dir string) bool {
	return slices.ContainsFunc(rs, func(r tree.Record) bool { return strings.HasPrefix(r.Path, dir) })
}

// ambiguous: when an identity names two records, no decision can be tied to either.
func (c *change) ambiguous() {
	shape := func(bs []*tree.Brief) string {
		var s []string
		for _, b := range bs {
			s = append(s, canon([]any{b.ID, b.UUID, b.Path, b.Gate, b.Risk, fact.Reduce(b.Checks, b.Events).Status}))
		}
		slices.Sort(s)
		return strings.Join(s, "\n")
	}
	for _, id := range slices.Sorted(maps.Keys(c.head.byID)) {
		if bs := c.head.byID[id]; len(bs) > 1 && shape(bs) != shape(c.base.byID[id]) {
			c.add(bs[0], "id", fail("ambiguous", "author", "more than one record stands behind this id"))
		}
	}
	for _, u := range slices.Sorted(maps.Keys(c.head.byUUID)) {
		if bs := c.head.byUUID[u]; len(bs) > 1 && shape(bs) != shape(c.base.byUUID[u]) {
			c.add(bs[1], "uuid", fail("ambiguous", "author", "shares its uuid with "+string(bs[0].ID)))
		}
	}
}

func (c *change) brief(b *tree.Brief) {
	s := c.subject(b)
	if s.was != nil {
		for _, o := range c.base.byID[normID(s.was.ID)] {
			c.kept[o] = true
		}
		c.history(s)
		c.identity(s)
	}
	c.parentage(s)
	fresh := s.fresh()
	for _, e := range fresh {
		c.event(s, e)
	}
	// Edits that landed before are not this change's doing.
	if s.was != nil && len(edits(s.was.Checks, b.Checks)) > 0 || slices.ContainsFunc(fresh, func(e *fact.Event) bool { return e.Kind == fact.KCheckChange }) {
		c.add(b, "checks", s.editsHeld())
	}
	c.status(s, fresh)
	c.link(s)
}

// history: what was recorded stays recorded, word for word.
func (c *change) history(s *subject) {
	if s.was.Stream != nil && !s.was.Stream.Native && (s.b.Stream == nil || !s.b.Stream.Native) {
		return // events of an unconverted stream are read off its tables, and move with them
	}
	now := map[string]int{}
	for i := range s.b.Events {
		now[eventKey(&s.b.Events[i])]++
	}
	for i := range s.was.Events {
		k := eventKey(&s.was.Events[i])
		if now[k]--; now[k] < 0 {
			c.add(s.b, s.was.Events[i].Src, fail("history-rewritten", "author", "a recorded event was removed or altered; restore it and add a new one instead"))
		}
	}
}

// identity: a brief keeps its uuid, its flags and its place on the board.
func (c *change) identity(s *subject) {
	was, b := s.was, s.b
	started := flagsOf(was).guarded() || len(was.Events) > 0
	if started && was.UUID != "" && !strings.EqualFold(was.UUID, b.UUID) {
		c.add(b, "uuid", fail("identity-changed", "author", "the brief under this id is no longer the same one; give the new brief a new id"))
	}
	old := flagsOf(was)
	if f := old.lost(flagsOf(b)); f != "" {
		c.add(b, f, s.needHuman(scopeRelabel, "relabel", nil))
	}
	if was.RiskSet && !b.RiskSet {
		c.add(b, "risk", fail("relabel", "author", "the risk answers were removed; restore them"))
	}
	native := b.Stream != nil && b.Stream.Native
	if old.guarded() && was.InTable && !b.InTable && !native {
		c.add(b, "table", s.needHuman(scopeDrop, "drop", nil))
	}
	for _, h := range s.taken() {
		if !s.ruledOn(h) {
			c.add(b, "holds", s.lift(h.Digest()))
		}
	}
	if b.Archived && !was.Archived {
		c.archived(s)
	}
}

// archived: the archive holds finished work, and moving there is not a way to finish.
func (c *change) archived(s *subject) {
	if s.flags.guarded() && s.state.Status != fact.Done && s.state.Status != fact.Withdrawn {
		c.add(s.b, "archive", fail("open-archive", "author", "a guarded brief is archived only once it is done or withdrawn"))
	}
}

// parentage: a new brief split off a guarded one is guarded the same way.
func (c *change) parentage(s *subject) {
	if s.was != nil {
		return
	}
	if s.b.Archived {
		c.archived(s)
	}
	for _, id := range refsIn(s.b.Meta["split-from"], s.b) {
		var from flags
		name, own := c.local(string(id))
		if id = fact.ID(name); !own {
			continue // its flags are kept by the repository that has it
		}
		for _, p := range slices.Concat(c.base.byID[normID(id)], c.head.byID[normID(id)]) {
			from = from.or(flagsOf(p))
		}
		if f := from.lost(flagsOf(s.b)); f != "" {
			c.add(s.b, f, fail("flag-lost", "author", "split from "+string(id)+" but dropped its "+f+" flag"))
		}
	}
}

// fresh is the events the change adds.
func (s *subject) fresh() []*fact.Event {
	left := map[string]int{}
	if s.was != nil {
		for i := range s.was.Events {
			left[eventKey(&s.was.Events[i])]++
		}
	}
	var out []*fact.Event
	for i := range s.b.Events {
		k := eventKey(&s.b.Events[i])
		if left[k]--; left[k] < 0 {
			out = append(out, &s.b.Events[i])
		}
	}
	return out
}

// event judges one added event against what can be derived without it.
func (c *change) event(s *subject, e *fact.Event) {
	bad := func(rs []Reason) { c.add(s.b, string(e.Kind)+" "+e.Src, rs) }
	switch {
	case s.b.Stream != nil && !s.b.Stream.Native:
		return // no event was added, only a table edited; status judges what it claims
	case s.newlyNative() && isNote(e):
		bad(s.quoted(e))
		return
	case s.newlyNative() && e.Kind == fact.KDelivery && e.Basis != fact.Recorded && payload(e) && normID(e.Brief) == normID(s.b.ID):
		c.read++ // only the comparison that stores asks for can tell whether it is a true one
		return
	case e.Basis != fact.Recorded:
		bad(fail("basis-not-on-base", "author", "a change can only add events the tool recorded; converted ones must already be on the base"))
		return
	case !payload(e):
		bad(fail("bad-event", "author", "the event does not carry the one payload its kind names"))
		return
	case normID(e.Brief) != normID(s.b.ID):
		bad(fail("bad-event", "author", "the event belongs to another brief"))
		return
	case e.At.After(s.t.Now.Add(skew)) || e.At.IsZero():
		bad(fail("future-event", "author", "the event is not dated in the past"))
		return
	}
	if a := e.Approval; a != nil && e.Kind == fact.KReview && a.Scope == scopeReview {
		bad(s.forged(e))
		return
	} else if a != nil && a.Closed {
		bad(s.closing(e))
	} else if a != nil && a.Verdict == fact.Pass {
		p, why := s.prove(ref{a.Repo, a.Issue, a.Comment}, a.Scope, a.Scope == scopeCheckChange || a.Scope == scopeSecurity)
		if why == nil && a.Scope == scopeSecurity {
			why = s.outside(p.by)
		}
		bad(why)
	}
	switch e.Kind {
	case fact.KDelivery:
		_, why := s.delivery(e)
		bad(why)
	case fact.KRun, fact.KReview:
		bad(s.attested(e))
		if e.Kind == fact.KRun {
			if r := s.isLanded(e.Commit); r != fact.Pass && slices.ContainsFunc(e.Run.Checks, func(x fact.CheckResult) bool { return x.Result == fact.Pass }) {
				bad([]Reason{{"not-landed", "the run passed on code that has not landed", "verifier", r}})
			}
		}
	case fact.KCheckChange:
		bad(s.attested(e))
	}
}

// newlyNative: this change converts the stream of a brief that was there before.
func (s *subject) newlyNative() bool {
	return s.was != nil && s.was.Stream != nil && !s.was.Stream.Native
}

// isNote: a text and nothing else, exactly as the converter writes it.
func isNote(e *fact.Event) bool {
	return eventKey(e) == eventKey(&fact.Event{V: 1, Kind: fact.KNote, Basis: fact.Imported, Note: e.Note})
}

// quoted: converting a stream takes the old tables out of its files and keeps them as notes, so
// each note is one whole table of the brief's own file on the base, or its own README row there.
func (s *subject) quoted(e *fact.Event) []Reason {
	if s.t.Base == nil {
		return unknown("base-unread", "operator", "the old files were not read, so nobody can tell whether the note quotes them")
	}
	file, err1 := s.t.Base.Read(s.was.Path)
	page, err2 := s.t.Base.Read(s.was.Stream.Path + "/README.md")
	if err := cmp.Or(err1, err2); err != nil {
		return unknown("base-unread", "operator", "the old files could not be read, so nobody can tell whether the note quotes them: "+err.Error())
	}
	_, body, _ := strings.Cut(string(file), "\n---")
	_, tables := legacy.Strip(body)
	_, rows, _ := record.Readme(string(page), s.was.Stream)
	if text := strings.TrimSpace(e.Note); text == "" || normID(e.Brief) != normID(s.b.ID) || !slices.Contains(tables, e.Note) && rows[s.was.ID.Num()] != e.Note {
		return fail("basis-not-on-base", "author", "the note is not a table that converting the brief takes out of its old files; convert it again")
	}
	return nil
}

// payload: exactly the payload its kind names, and nothing else.
func payload(e *fact.Event) bool {
	has := map[fact.Kind]bool{fact.KState: e.State != nil, fact.KRun: e.Run != nil, fact.KDelivery: e.Delivery != nil,
		fact.KApproval: e.Approval != nil, fact.KCheckChange: e.Change != nil}
	want, carries := has[e.Kind]
	n := 0
	for _, on := range has {
		if on {
			n++
		}
	}
	if !carries { // a review may point at the comment that carries it
		return n == 0 && e.Kind == fact.KNote || e.Kind == fact.KReview && (n == 0 || n == 1 && e.Approval != nil)
	}
	return want && n == 1
}

// status: each state the change claims must be one the brief may be at.
func (c *change) status(s *subject, fresh []*fact.Event) {
	claims := map[fact.Status]bool{}
	for _, e := range fresh {
		if e.Kind == fact.KState && e.State != nil {
			claims[e.State.To] = true
		}
	}
	before := fact.Todo
	if s.was != nil {
		before = fact.Reduce(s.was.Checks, s.was.Events).Status
	}
	if s.state.Status != before {
		claims[s.state.Status] = true
	}
	for _, to := range slices.Sorted(maps.Keys(claims)) {
		if !to.Valid() {
			c.add(s.b, string(to), fail("bad-status", "author", "no such state"))
			continue
		}
		c.add(s.b, string(to), s.reasons(to))
	}
}

// link: a ruling link is judged when it is added or changed, whatever the brief's gate.
func (c *change) link(s *subject) {
	b := s.b
	if b.Ruling != "" && (s.was == nil || s.was.Ruling != b.Ruling || s.was.DecisionIssue != b.DecisionIssue) {
		c.add(b, "ruling", s.ruling(true))
	}
}

// dropped: a base brief that nothing after the change stands for.
func (c *change) dropped() {
	for _, b := range c.base.all {
		if c.kept[b] {
			continue
		}
		gone := &subject{Gate: c.Gate, b: b, was: b, ids: []fact.ID{b.ID}, flags: flagsOf(b)}
		switch {
		case gone.flags.guarded(), len(b.Holds) > 0:
			c.add(b, "", gone.needHuman(scopeDrop, "drop", nil))
		case len(b.Events) > 0:
			c.add(b, "", fail("history-rewritten", "author", "the brief was removed with its records; withdraw it instead"))
		}
	}
}

// delivering: the merge of this change will deliver the briefs its commits name, so the
// ruling a guarded one needs is asked for now, while it can still stop the act.
func (c *change) delivering() {
	if c.t.Git == nil {
		c.whole("", unknown("history-unread", "operator", "git history was not read, so nothing recorded can be checked"))
		return
	}
	seen, stack := map[string]bool{}, []string{c.t.Git.Head}
	for len(stack) > 0 {
		h := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		x := c.commit(h)
		if x == nil || seen[h] || c.isLanded(h) == fact.Pass {
			continue
		}
		seen[h] = true
		stack = append(stack, x.Parents...)
		for _, id := range x.Briefs {
			for _, b := range c.head.byID[normID(id)] {
				s := c.subject(b)
				if s.state.Status.Rank() < fact.Implemented.Rank() {
					c.add(b, "delivery", slices.Concat(s.designed(fact.Implemented), s.ruled(fact.Implemented)))
				}
			}
		}
	}
}

// refsIn reads brief ids out of a frontmatter value: a word or a list of them, each
// a board id, a colon form, or a bare number of the same stream.
func refsIn(v any, b *tree.Brief) []fact.ID {
	var out []fact.ID
	switch x := v.(type) {
	case string:
		for _, w := range strings.FieldsFunc(x, func(r rune) bool { return r == ',' || r == ' ' }) {
			if !strings.ContainsAny(w, "/:") {
				w = b.ID.Stream() + "/" + w
			}
			out = append(out, fact.ID(w))
		}
	case []any:
		for _, y := range x {
			out = append(out, refsIn(y, b)...)
		}
	}
	return out
}

// designs: a record that says a human decided a design is judged when it comes in or changes, so
// that a later change can rest on it.
func (c *change) designs() {
	for i := range c.t.Reg.Decisions {
		r := &c.t.Reg.Decisions[i]
		switch {
		case decidedBy(r) == "":
		case !c.recordLanded(r):
			c.whole(r.Path, c.edited(r))
		case slices.Contains(c.t.Changed, r.Path) && len(c.converted()) == 0:
			c.out = append(c.out, tree.Finding{Rule: "gate-design-text", Sev: tree.Notice, Path: r.Path,
				Msg: "the text of a decided design changed and its ruling did not; if the design changed too, ask for a new ruling"})
		}
	}
}
