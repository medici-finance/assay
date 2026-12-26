package gate

import (
	"cmp"
	"maps"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/record"
	"github.com/medici-finance/assay/statusgen/tree"
)

const skew = fact.Skew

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
	c.entries()
	slices.SortStableFunc(c.out, func(a, b tree.Finding) int {
		return cmp.Or(cmp.Compare(a.Brief, b.Brief), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Key, b.Key))
	})
	return slices.CompactFunc(c.out, func(a, b tree.Finding) bool { return reflect.DeepEqual(a, b) })
}

type change struct {
	*Gate
	kept     map[*tree.Brief]bool // base records that still stand after the change
	out      []tree.Finding
	read     int // deliveries that converting reads out of history, which no old table shows
	rewrote  int // checks that converting puts in the place of others
	placed   int // checks of which converting only wrote down what they need
	answers  int // questions of the old pages that converting answers
	settled  int // briefs whose altered checks the merge of the conversion approves
	compared int // altered checks that it approves one by one
	earlier  int // briefs whose page was somewhere else when the work landed
	unseen   int // of those, the ones that nobody here can read
	refused  int // runs that converting puts back, because somebody had taken their fail away
}

func (c *change) add(b *tree.Brief, key string, rs []Reason) {
	for _, r := range rs {
		c.out = append(c.out, tree.Finding{Rule: "gate-" + r.Code, Sev: tree.Problem, Brief: b.ID, Path: b.Path, Key: key,
			Msg: r.Detail, Unknown: r.Result == fact.Unknown, About: tree.Subject{Briefs: []fact.ID{b.ID}}})
	}
}

// whole is about a file, or without one about the whole change.
func (c *change) whole(p string, rs []Reason) {
	var about tree.Subject
	if p != "" {
		about.Paths = []string{p}
	}
	c.on(about, p, rs)
}

func (c *change) on(about tree.Subject, p string, rs []Reason) {
	for _, r := range rs {
		c.out = append(c.out, tree.Finding{Rule: "gate-" + r.Code, Sev: tree.Problem, Path: p, Msg: r.Detail, Unknown: r.Result == fact.Unknown, About: about})
	}
}

// unreadable: a record that cannot be read may be the one that holds a brief back.
func (c *change) unreadable() {
	for _, side := range []struct {
		t    *tree.Tree
		name string
	}{{c.t, "after the change"}, {c.t.Base, "at the base"}} {
		for _, gap := range side.t.Gaps {
			if side.t == c.t.Base && aboutChecks(gap) && slices.ContainsFunc(c.head.all, func(b *tree.Brief) bool {
				s := c.subject(b)
				return s.was != nil && s.was.Path == gap.Path && s.mended() != ""
			}) {
				continue // brief says what becomes of it
			}
			if gap.Blocks || strings.Contains(gap.Path, "/records/") {
				c.on(gap.About(), gap.Path, unknown("unreadable", "author", "could not be read "+side.name+": "+gap.Why))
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
		c.whole("", fail("conversion", "owner", "this change converts "+strconv.Itoa(n)+" streams to records and adds "+strconv.Itoa(c.read)+" deliveries read from history, "+strconv.Itoa(c.rewrote)+" rewritten checks, "+strconv.Itoa(c.placed)+" checks that now say what they need and "+strconv.Itoa(c.answers)+" answers to open questions, puts back "+strconv.Itoa(c.refused)+" results that somebody took away, and settles "+strconv.Itoa(c.settled)+" briefs whose checks came with the work or changed after it, and "+strconv.Itoa(c.compared)+" such checks of other briefs that a second reader compared, and says of "+strconv.Itoa(c.earlier)+" briefs what their checks were on an earlier page, "+strconv.Itoa(c.unseen)+" of them in another repository, where nobody can look it up from here; run `statusgen migrate records-v1` on its base and compare: every file must come out the same; then the owner of the repository merges it past this finding, as a merge commit and not squashed, and that merge approves the rewritten checks, the compared ones and those of the settled briefs, and takes the earlier pages as they are told"))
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
			about := &c.out[len(c.out)-1].About
			for _, b := range bs {
				about.Briefs = append(about.Briefs, b.ID)
			}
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
	c.risky(s)
	fresh := s.fresh()
	if s.converting() {
		for _, k := range b.Checks {
			if old := s.given(k.Hash()); old != "" && old != k.Hash() {
				c.placed++
			}
		}
	}
	for _, e := range fresh {
		c.event(s, e)
	}
	// Edits that landed before are not this change's doing.
	mended := s.mended()
	if mended != "" {
		c.out = append(c.out, tree.Finding{Rule: "gate-checks-mended", Sev: tree.Notice, Brief: b.ID, Path: b.Path,
			Msg: "the checks of this brief could not be read on main, so see for yourself that none of them is lost: " + mended})
	}
	if mended != "" || s.was != nil && len(edits(s.was.Checks, b.Checks)) > 0 || slices.ContainsFunc(fresh, func(e *fact.Event) bool { return e.Kind == fact.KCheckChange }) {
		c.add(b, "checks", s.editsHeld())
	}
	c.status(s, fresh)
	c.link(s)
}

// risky: a change that brings in a brief, or changes which issues one names, answers for those issues
// at once and not only when the work starts.
func (c *change) risky(s *subject) {
	if s.flags.guarded() {
		return
	}
	for _, ref := range s.b.Recited(s.was) {
		if s.b.Placeholder && c.t.Issue(ref) == 0 { // the scan read the labels there
			c.out = append(c.out, tree.Finding{Rule: "gate-risk-label", Sev: tree.Notice, Brief: s.b.ID, Path: s.b.Path, Key: ref, Unknown: true,
				Msg: "the issue is in another repository, so nothing here says whether a label there asks for a person"})
			continue
		}
		c.add(s.b, ref, s.riskOf(ref))
	}
	if !s.b.Placeholder && c.t.Forge != nil {
		c.linked(s)
	}
}

// linked: a source may be only quoted, so an issue that asks for a person is pointed out there and
// refuses nothing.
func (c *change) linked(s *subject) {
	for _, n := range c.t.SourceIssues(s.b, s.was) {
		num := strconv.Itoa(n)
		note := tree.Finding{Rule: "gate-risk-source", Sev: tree.Notice, Brief: s.b.ID, Path: s.b.Path, Key: "#" + num}
		if i := c.t.Forge.Issues[n]; i == nil {
			why := c.t.Forge.Missing["issue issue "+num]
			if strings.Contains(why, "is a change, not an issue") {
				continue
			}
			note.Unknown, note.Msg = true, strings.TrimSuffix("sources: links an issue whose labels were not read: "+why, ": ")
		} else if label, why := i.OwnerLabel(c.people); label != "" {
			note.Msg = "sources: links an issue that counts as " + label + strings.TrimSuffix(": "+why, ": ") + "; if the work comes out of it, name it in issues: and set gate: human"
		} else {
			continue
		}
		c.out = append(c.out, note)
	}
}

// calm: no issue that the brief comes from has a label only the owner may take off, or a person decides.
func (s *subject) calm(fact.Status) (out []Reason) {
	if s.flags.guarded() {
		return nil
	}
	for _, ref := range s.b.Cited(s.was) {
		out = append(out, s.riskOf(ref)...)
	}
	return out
}

func (s *subject) riskOf(ref string) []Reason {
	const fix = "; set gate: human, or let the owner decide"
	n := s.t.Issue(ref)
	switch {
	case n == 0:
		return unknown("risk-label", "author", ref+" is in another repository, so nothing here says whether a label there asks for a person"+fix)
	case s.t.Forge == nil || s.t.Forge.Issues[n] == nil:
		return unknown("forge-unread", "operator", "the labels of "+ref+" were not read from the forge, so a person may have to decide")
	}
	label, why := s.t.Forge.Issues[n].OwnerLabel(s.people)
	if label == "" {
		return nil
	}
	return fail("risk-label", "author", ref+" counts as "+label+", so a person decides"+strings.TrimSuffix(": "+why, ": ")+fix)
}

// history: what was recorded stays recorded, word for word.
func (c *change) history(s *subject) {
	if s.was.Stream != nil && !s.was.Stream.Native && (s.b.Stream == nil || !s.b.Stream.Native) {
		told := func(x tree.Erased) bool { return x.In(s.was) } // earlier changes were judged when they came
		if slices.ContainsFunc(s.was.Events, func(e fact.Event) bool {
			return e.Kind == fact.KRun && e.Run != nil && !(tree.Erased{Run: &e}).In(s.b)
		}) {
			c.add(s.b, "evidence", s.erased(told))
		}
		return // all else on such a page is read off its tables, and moves with them
	}
	now := map[string]int{}
	for i := range s.b.Events {
		now[s.keyOnBase(&s.b.Events[i])]++
	}
	for i := range s.was.Events {
		if readOff(s.was, &s.was.Events[i]) {
			continue // gone when its issue is opened again; status judges that
		}
		k := eventKey(&s.was.Events[i])
		if now[k]--; now[k] < 0 {
			c.add(s.b, s.was.Events[i].Src, fail("history-rewritten", "author", "a recorded event was removed or altered; restore it and add a new one instead"))
		}
	}
}

// identity: a brief keeps its uuid, its flags and its place on the board.
func (c *change) identity(s *subject) {
	was, b := s.was, s.b
	if b.Placeholder && !was.Placeholder { // it would leave the board with its issue, whatever it still owes
		c.add(b, "placeholder", fail("identity-changed", "author", "a brief cannot become the placeholder of an issue; withdraw it instead"))
	}
	started := flagsOf(was).guarded() || len(was.Events) > 0
	if started && was.UUID != "" && !strings.EqualFold(was.UUID, b.UUID) {
		c.add(b, "uuid", fail("identity-changed", "author", "the brief under this id is no longer the same one; give the new brief a new id"))
	}
	old := flagsOf(was)
	if f := old.lost(flagsOf(b)); f != "" {
		c.add(b, f, s.needHuman(scopeRelabel, "relabel", nil))
	}
	if old.human && !flagsOf(b).human {
		c.unlinked(s, "gate")
	}
	c.add(b, "links", s.linksHeld())
	if was.RiskSet && !b.RiskSet {
		c.add(b, "risk", fail("relabel", "author", "the risk answers were removed; restore them"))
	}
	native := b.Stream != nil && b.Stream.Native
	if old.guarded() && was.InTable && !b.InTable && !native {
		c.add(b, "table", s.needHuman(scopeDrop, "drop", nil))
		c.unlinked(s, "table")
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
		k := s.keyOnBase(&s.b.Events[i])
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
	case readOff(s.b, e):
		return // nor here, and status judges it too
	case s.newlyNative() && isNote(e):
		bad(s.quoted(e))
		return
	case s.newlyNative() && e.Kind == fact.KDelivery && e.Basis != fact.Recorded && payload(e) && normID(e.Brief) == normID(s.b.ID):
		c.read++ // only the comparison that stores asks for can tell whether it is a true one
		return
	case s.converting() && isAnswer(e) && payload(e) && normID(e.Brief) == normID(s.b.ID):
		c.answers++
		return
	case s.converting() && s.isRewrite(e) && payload(e) && normID(e.Brief) == normID(s.b.ID):
		c.rewrote++
		return
	case s.converting() && payload(e) && normID(e.Brief) == normID(s.b.ID) && !s.flags.guarded() && isSettling(e) && e.Note == ChecksDigest(s.b.Checks):
		c.settled++
		return
	case s.converting() && payload(e) && normID(e.Brief) == normID(s.b.ID) && isComparison(e) && comparesTheseChecks(e, s.b.Checks):
		c.compared += len(e.Approval.Compared.Checks)
		return
	case s.converting() && payload(e) && normID(e.Brief) == normID(s.b.ID) && isEarlier(e):
		if c.earlier++; e.Approval.Earlier.Commit == "" {
			c.unseen++
		}
		return
	case s.converting() && payload(e) && normID(e.Brief) == normID(s.b.ID) && isRefusal(e):
		c.refused++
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
	case fact.KState:
		if run := e.State.Run; run != "" && !slices.ContainsFunc(s.proofs(), func(r *fact.Event) bool { return r.FileName() == run }) {
			bad(fail("bad-event", "author", "it says that the brief is verified by "+run+", which is no run that answers a check"))
		}
	}
}

// readOff: the state of a placeholder in done/ is what its own file says, and no record.
func readOff(b *tree.Brief, e *fact.Event) bool {
	return b.Placeholder && b.Archived && e.Kind == fact.KState && e.Src == b.Path
}

// retired: a placeholder stands for its issue and carries no work, so only the end of the issue, as
// the forge shows it, ends the placeholder.
func (c *change) retired(s *subject) {
	ref := s.b.Issues[0]
	n := c.t.Issue(ref)
	if n == 0 && s.flags.guarded() {
		c.add(s.b, ref, unknown("retired-open", "human", "a person decides on it, and its issue "+ref+" is in another repository, so nothing here says who closed it: the owner takes it off the board"))
		return
	} else if n == 0 {
		c.out = append(c.out, tree.Finding{Rule: "gate-retired-open", Sev: tree.Notice, Brief: s.b.ID, Path: s.b.Path, Key: ref, Unknown: true,
			Msg: "it leaves the board because its issue ended, and the issue is in another repository, so nothing here says whether it did"})
		return
	}
	var i *tree.Issue
	if c.t.Forge != nil {
		i = c.t.Forge.Issues[n]
	}
	if i == nil || i.State == "" {
		c.add(s.b, ref, unknown("forge-unread", "operator", "the issue "+ref+" was not read from the forge, so nobody can tell whether it is closed and its placeholder may leave the board"))
	} else if why, unread := i.Lasts(c.people, s.flags.guarded()); unread {
		c.add(s.b, ref, unknown("retired-open", "operator", "the placeholder of "+ref+" stays, put the file back: "+why))
	} else if why != "" {
		c.add(s.b, ref, fail("retired-open", "author", "the placeholder of "+ref+" stays, put the file back: "+why))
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

// isRefusal: a run read from the old pages that says no and lets nothing pass.
func isRefusal(e *fact.Event) bool {
	return e.Kind == fact.KRun && e.Basis == fact.Imported && e.Run != nil && (e.Run.Verdict == fact.Fail || e.Run.Verdict == fact.Held) &&
		!slices.ContainsFunc(e.Run.Checks, func(r fact.CheckResult) bool { return r.Result == fact.Pass })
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
// isComparison: the conversion names single checks that whoever merges it approves. It never stands
// for the whole brief, and its list says what was compared.
func isComparison(e *fact.Event) bool {
	a := e.Approval
	return e.Kind == fact.KApproval && e.Basis == fact.Imported && e.Note == "" && a != nil && a.Compared != nil && len(a.Compared.Checks) > 0 && fact.NamesList(a.Compared.List) &&
		(a.Compared.Reader == "" || fact.NamesReader(a.Compared.Reader)) &&
		*a == (fact.Approval{Scope: scopeCheckChange, Verdict: fact.Pass, Compared: a.Compared})
}

func comparesTheseChecks(e *fact.Event, now []fact.Check) bool {
	left := maps.Clone(e.Approval.Compared.Checks)
	for _, c := range now {
		if left[c.ID] == c.Asked() {
			delete(left, c.ID)
		} else if _, named := left[c.ID]; named {
			return false
		}
	}
	return !slices.ContainsFunc(slices.Collect(maps.Values(left)), func(asked string) bool { return asked != "" })
}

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
	if s.b.Retired(s.was) {
		c.retired(s)
		delete(claims, fact.Done)
	}
	for _, to := range slices.Sorted(maps.Keys(claims)) {
		if !to.Valid() {
			c.add(s.b, string(to), fail("bad-status", "author", "no such state"))
			continue
		}
		c.add(s.b, string(to), s.reasons(to))
		if to.Rank() >= fact.Implemented.Rank() || to == fact.Withdrawn {
			c.unlinked(s, string(to))
		}
	}
}

// unlinked: without the forge nobody can read what a person said, but a brief that links no ruling
// and has no approval on record shows by itself that it still waits for one.
func (c *change) unlinked(s *subject, key string) {
	links := func(b *tree.Brief) bool {
		r, ok := parseRef(b.Ruling)
		return ok && r.issue == b.DecisionIssue
	}
	if c.t.Forge != nil || !s.flags.human && (s.was == nil || !flagsOf(s.was).human) || links(s.b) || s.was != nil && links(s.was) ||
		slices.ContainsFunc(s.b.Events, func(e fact.Event) bool {
			return e.Kind == fact.KApproval && e.Approval != nil && e.Approval.Verdict == fact.Pass && e.Approval.Issue != 0
		}) {
		return
	}
	c.add(s.b, key, held("needs-ruling", "human", "a person decides on this brief first, and it links no ruling on its decision issue (only the files were read): put the link of the comment in ruling:, or lint where the forge can be read"))
}

// link: a ruling link is judged when it is added or changed, whatever the brief's gate.
func (c *change) link(s *subject) {
	b := s.b
	if b.Ruling != "" && (s.was == nil || s.was.Ruling != b.Ruling || s.was.DecisionIssue != b.DecisionIssue) {
		c.add(b, "ruling", s.ruling(""))
	}
}

// dropped: a base brief that nothing after the change stands for.
func (c *change) dropped() {
	for _, b := range c.base.all {
		if c.kept[b] {
			continue
		}
		gone := &subject{Gate: c.Gate, b: b, was: b, ids: []fact.ID{b.ID}, flags: flagsOf(b), looked: &looked{}}
		switch {
		case gone.flags.guarded(), len(b.Holds) > 0:
			c.add(b, "", gone.needHuman(scopeDrop, "drop", nil))
			c.unlinked(gone, "")
		case len(b.Events) > 0:
			c.add(b, "", fail("history-rewritten", "author", "the brief was removed with its records; withdraw it instead"))
		case b.Design != "" || b.Ruling != "" || b.DecisionIssue != 0:
			c.add(b, "", fail("history-rewritten", "author", "the brief was removed with the links to what a person said about it; withdraw it instead"))
		case b.OnBoard():
			c.retired(gone)
		}
	}
}

// delivering: the merge of this change will deliver the briefs its commits or its text name, so the
// ruling a guarded one needs is asked for now, while it can still stop the act.
func (c *change) delivering() {
	for _, p := range c.t.Proposals {
		if p.Unread != "" {
			c.whole("", unknown("change-unread", "operator", "the text of the pull request was not read, so nobody can tell which briefs it delivers: "+p.Unread))
		}
	}
	if c.t.Git == nil {
		c.whole("", unknown("history-unread", "operator", "git history was not read, so nothing recorded can be checked"))
		return
	}
	for _, b := range c.carried() {
		s := c.subject(b)
		if s.state.Status.Rank() < fact.Implemented.Rank() {
			c.add(b, "delivery", slices.Concat(s.designed(fact.Implemented), s.ruled(fact.Implemented)))
			c.unlinked(s, "delivery")
		}
	}
}

// carried is the briefs that the commits which have not landed name, and those the text of the pull
// request does: the board's job takes such a brief from todo or in-progress, unless this is a part of it.
func (g *Gate) carried() (out []*tree.Brief) {
	for _, p := range g.t.Proposals {
		for _, id := range p.Briefs {
			for _, b := range g.head.byID[normID(id)] {
				s := g.subject(b)
				part, _ := s.partials(b)
				if st := b.State.Status; (st == fact.Todo || st == fact.InProgress) && !part[s.citeOf("", p.PR)] {
					out = append(out, b)
				}
			}
		}
	}
	for _, x := range g.unlanded() {
		for _, id := range x.Briefs {
			out = append(out, g.head.byID[normID(id)]...)
		}
	}
	return out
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
