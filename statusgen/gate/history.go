package gate

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// commit finds a commit by its full hash.
func (g *Gate) commit(hash string) *tree.Commit {
	if g.t.Git == nil || hash == "" {
		return nil
	}
	return g.t.Git.ByHash[hash]
}

// main is the commit the landed state is read at: the merge base, or the tree itself. A write is
// judged against the working tree it starts from, which has no commit of its own but stands on one.
func (g *Gate) main() string {
	t := g.t
	for t.Base != nil {
		if t = t.Base; t.Rev != "" {
			return t.Rev
		}
	}
	if t.Git != nil && t.Git.Head != "" {
		return t.Git.Head
	}
	return t.Rev
}

// lane is the landed history laid out along its first-parent line. Every landed commit has
// the position of the merge that brought it in, so "did this land", "does that contain
// this" and "what did this merge bring" are lookups.
type lane struct {
	at      map[string]int
	brought [][]*tree.Commit // by position; the merge itself first
	partial []bool           // some of what this position brought was not in the history read
	whole   bool             // all of history was read
}

func (g *Gate) lane() *lane {
	if g.landed != nil {
		return g.landed
	}
	l := &lane{at: map[string]int{}, whole: true}
	g.landed = l
	if g.t.Git == nil {
		l.whole = false
		return l
	}
	var line []*tree.Commit
	for h := g.main(); ; {
		c := g.commit(h)
		if c == nil {
			l.whole = false
			break
		}
		line = append(line, c)
		if len(c.Parents) == 0 {
			break
		}
		h = c.Parents[0]
	}
	slices.Reverse(line)
	l.whole = l.whole && !g.t.Git.Shallow
	for i, c := range line {
		l.at[c.Hash] = i
		bring, partial := []*tree.Commit{c}, i == 0 && !l.whole
		stack := slices.Clone(c.Parents)
		for len(stack) > 0 {
			h := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if _, ok := l.at[h]; ok {
				continue
			}
			x := g.commit(h)
			if x == nil {
				partial, l.whole = true, false
				continue
			}
			l.at[h] = i
			bring = append(bring, x)
			stack = append(stack, x.Parents...)
		}
		l.brought, l.partial = append(l.brought, bring), append(l.partial, partial)
	}
	return l
}

func (g *Gate) isLanded(hash string) fact.Result {
	_, ok := g.lane().at[hash]
	return found(ok, g.lane().whole)
}

func found(ok, whole bool) fact.Result {
	switch {
	case ok:
		return fact.Pass
	case whole:
		return fact.Fail
	}
	return fact.Unknown
}

// contains reports whether a landed commit has another in its history.
func (g *Gate) contains(later, earlier string) fact.Result {
	l := g.lane()
	i, ok := l.at[later]
	j, ok2 := l.at[earlier]
	switch {
	case !ok || !ok2:
		return found(false, l.whole)
	case later == earlier:
		return fact.Pass
	case l.brought[i][0].Hash == later:
		return found(j <= i, true)
	}
	// later sits on a branch: only its own ancestors count.
	whole, seen, stack := true, map[string]bool{}, []string{later}
	for len(stack) > 0 {
		h := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if h == earlier {
			return fact.Pass
		}
		if seen[h] {
			continue
		}
		seen[h] = true
		if c := g.commit(h); c != nil {
			stack = append(stack, c.Parents...)
		} else {
			whole = false
		}
	}
	return found(false, whole)
}

// introduced lists the commits a landed merge brought in, itself first. A commit that is
// not on the first-parent line brought in only itself.
func (g *Gate) introduced(c *tree.Commit) ([]*tree.Commit, bool) {
	l := g.lane()
	if i, ok := l.at[c.Hash]; ok && l.brought[i][0] == c {
		return l.brought[i], !l.partial[i]
	}
	return []*tree.Commit{c}, len(c.Parents) < 2
}

// brings is what such a commit did to the default branch, with all that it brought in.
func (g *Gate) brings(c *tree.Commit) tree.Work {
	commits, whole := g.introduced(c)
	return tree.Together(c, commits, whole)
}

// merge is one landed delivery and everyone who wrote it.
type merge struct {
	commit  *tree.Commit
	pr      *tree.PR // nil when the forge was not read or does not know it
	number  int
	authors []fact.Actor
	sure    bool         // authors is complete and every one has a forge id
	unasked bool         // it would be sure, had anybody asked the forge who is behind it
	pressed func() merge // see withButton; nil when there is no more to say
	button  func() merge // the same as if the merge had written something, which nobody had to look at for it
	at      time.Time
	report  string        // names the converted record, when that is all that tells of the delivery
	there   *tree.Landing // in another repository; commit is nil then
}

// doubt says how to clear a delivery that was reported and never happened.
func (m merge) doubt(b *tree.Brief) string {
	if m.report == "" {
		return ""
	}
	return "; that delivery is only reported, and if it never happened a mapped human can comment \"approve " + string(b.ID) + " " + scopeLift + " " + m.report + "\""
}

func (g *Gate) mergeAt(c *tree.Commit, pushed ...fact.Pushed) merge {
	m := merge{commit: c, number: c.PR, at: c.At, sure: true}
	commits, whole := g.introduced(c)
	d := &delivered{Gate: g, as: c, commits: commits, pushed: pushed}
	prs, _ := g.t.Forge.ListPRs() // one that is not here is missed below
	for _, pr := range prs {
		if pr.Merge == c.Hash {
			m.pr, m.number = pr, pr.Number
		}
	}
	if m.pr != nil {
		m.authors = append(m.authors, m.pr.Author)
		if m.pr.MergedAt.After(m.at) {
			m.at = m.pr.MergedAt
		}
	}
	work := commits
	if len(commits) > 1 {
		work = commits[1:] // of the landing itself see withButton
	}
	for _, x := range tree.MergesLast(work) {
		m.authors = append(m.authors, d.writers(x.Hash, x.Author)...)
	}
	// An address in a commit can be typed, so whoever the forge names behind each one counts as an
	// author too: also who opened a pull request into the branch that the work came from.
	named := true
	for i, x := range commits {
		if i == 0 && len(commits) > 1 && m.pr != nil {
			continue
		}
		by, ok := g.hands(x.Hash, map[string]bool{}, d.writers)
		m.authors, named = append(m.authors, by...), named && ok
		for _, pr := range prs {
			if pr.Merge == x.Hash {
				m.authors = append(m.authors, pr.Author)
			}
		}
	}
	whole = whole && !slices.ContainsFunc(m.authors, func(a fact.Actor) bool { return a.UID == 0 })
	m.sure, m.unasked = whole && named, whole && !named && g.t.Forge == nil
	if len(commits) > 1 {
		m.button = sync.OnceValue(func() (more merge) {
			by, named := g.hands(c.Hash, map[string]bool{}, d.writers)
			more.authors = append(by, d.writers(c.Hash, c.Author)...)
			known := !slices.ContainsFunc(more.authors, func(a fact.Actor) bool { return a.UID == 0 })
			more.sure, more.unasked = known && named, known && !named && g.t.Forge == nil
			return more
		})
		m.pressed = sync.OnceValue(func() merge {
			if more := m.button(); !d.wroteNothing(c.Hash) { // in this order, as both keep things in d
				return more
			}
			return merge{sure: true}
		})
	}
	return m
}

// withButton counts whoever pressed the merge button among the authors, unless the merge wrote nothing itself.
// To see that takes longer than all the rest, so it is asked only where an answer hangs on it.
func (m merge) withButton() merge {
	if m.pressed == nil {
		return m
	}
	more := m.pressed()
	m.unasked = m.unasked && (more.sure || more.unasked) || m.sure && more.unasked
	m.authors, m.sure, m.pressed = slices.Concat(m.authors, more.authors), m.sure && more.sure, nil
	return m
}

// author is the one that the record of a delivery names. Where nobody else did any of it, that is whoever made
// the landing, also when no account is known for them. It is empty when nothing says who that was.
func (m merge) author() fact.Actor {
	if len(m.authors) == 0 {
		m = m.withButton()
	}
	if len(m.authors) == 0 {
		return fact.Actor{}
	}
	return m.authors[0]
}

// writerOf is who wrote a commit: the account it names, and only when it names none the one that is said
// to have pushed it. Where two are said, nobody knows.
func writerOf(sha string, author fact.Actor, pushed []fact.Pushed) fact.Actor {
	by := author
	for _, p := range pushed {
		if p.Commit != sha || strings.TrimSpace(p.Seen) == "" {
			continue
		} else if p.By.UID < 1 || by.UID != 0 && by.UID != p.By.UID {
			return author
		}
		by = p.By
	}
	return by
}

// delivered is one landed merge while it is worked out who wrote it.
type delivered struct {
	*Gate
	as      *tree.Commit
	commits []*tree.Commit // that it brought in
	pushed  []fact.Pushed
	judged  map[string]bool // every commit whose writers are asked for
	open    bool            // one of the writers is not known, so no merge can settle it any more
}

// writers are the accounts to count for one commit of the delivery: its author, whether that is known or
// not. Only a merge that names no account and wrote nothing itself adds nobody.
func (d *delivered) writers(sha string, author fact.Actor) []fact.Actor {
	by := writerOf(sha, author, d.pushed)
	if by.UID == 0 {
		if !d.open && d.wroteNothing(sha) {
			return nil
		}
		d.open = true
	}
	return []fact.Actor{by}
}

// wroteNothing: git makes the same merge of the same two sides, and who wrote each side is not left open:
// it was on the default branch before, or it is judged with this delivery. All else is no for an answer,
// also that nobody could tell.
func (d *delivered) wroteNothing(sha string) bool {
	if c := d.commit(sha); c != nil && len(c.Parents) != 2 {
		return false
	}
	sides, err := d.t.Remade(sha)
	if err != nil || len(sides) != 2 {
		return false
	}
	if d.judged == nil {
		d.judged = map[string]bool{}
		for _, c := range d.commits {
			d.judge(c.Hash)
		}
	}
	return !slices.ContainsFunc(sides, func(side string) bool {
		return !d.judged[side] && d.contains(d.as.Hash, side) != fact.Pass
	})
}

// judge notes a commit and, if it is a squash, the parts that hands looks at.
func (d *delivered) judge(sha string) {
	if d.judged[sha] {
		return
	}
	d.judged[sha] = true
	for _, p := range d.parts(sha) {
		d.judge(p.SHA)
	}
}

// pushers are the accounts that the forge says pushed commits of a delivery. A commit does not show
// them, so they count only as the owner merged them with the conversion.
func (s *subject) pushers(e *fact.Event) []fact.Pushed {
	if d := e.Delivery; len(d.Pushed) > 0 && s.mergedWithConversion(func(x *fact.Event) bool { return x.Delivery == d }) {
		return d.Pushed
	}
	return nil
}

// trailered reports whether the merge itself says it delivers this brief: in a commit it
// brought in, or in a pull request body that names one brief and was not touched after the merge.
// Nothing on the board can say it instead; a person can.
func (s *subject) trailered(m merge) fact.Result {
	if s.titled(m.commit) {
		return fact.Pass
	}
	return s.says(m)
}

// onlyTitled: that is enough for somebody who says that the work is done, and not for the board's
// job, which would take the start of a piece of work for its end.
func (s *subject) onlyTitled(m merge) bool {
	return m.commit != nil && s.titled(m.commit) && s.says(m) != fact.Pass
}

func (s *subject) says(m merge) fact.Result {
	if s.vouched(m.commit.Hash) {
		return fact.Pass
	}
	commits, whole := s.introduced(m.commit)
	for _, c := range commits {
		if s.named(c.Briefs) {
			return fact.Pass
		}
	}
	if s.branched(m) {
		return fact.Pass
	}
	if m.pr != nil {
		switch {
		case !m.pr.BodyRead && !s.named(m.pr.Briefs):
			return fact.Unknown
		case !s.named(m.pr.Briefs):
			return found(false, whole)
		case len(m.pr.Briefs) > 1, !m.pr.BodyRead, m.pr.BodyEdited.After(m.pr.MergedAt):
			return fact.Unknown
		}
		return fact.Pass
	}
	return fact.Unknown
}

// shared reports whether every commit naming this brief names others too. Such a list does
// not say what each one got, so a person records that delivery.
func (s *subject) shared(m merge) bool {
	commits, _ := s.introduced(m.commit)
	most := 0
	for _, c := range commits {
		if s.named(c.Briefs) {
			if len(c.Briefs) == 1 {
				return false
			}
			most = len(c.Briefs)
		}
	}
	return most > 1
}

func (s *subject) named(ids []fact.ID) bool {
	return slices.ContainsFunc(ids, func(id fact.ID) bool { return s.answersTo(string(id)) })
}

// deliveries are the merges that hold this brief's work, and what is wrong with the claims.
func (s *subject) deliveries() ([]merge, []Reason) {
	s.once(&s.mergesRead, s.readDeliveries)
	return slices.Clip(s.merges), slices.Clip(s.mergeWhy)
}

func (s *subject) readDeliveries() {
	s.merges, s.mergeWhy, s.unlisted = nil, nil, nil
	for i := range s.b.Events {
		e := &s.b.Events[i]
		if e.Kind != fact.KDelivery || e.Delivery == nil || e.Basis == fact.Inferred {
			continue
		}
		m, why := s.delivery(e)
		s.mergeWhy = append(s.mergeWhy, why...)
		if m != nil {
			s.merges = append(s.merges, *m)
		}
	}
	if !s.native() {
		if m := s.thisChange(); len(s.merges) == 0 {
			s.merges, s.mergeWhy = s.unrecorded()
		} else if m != nil && s.moved() { // the parts that landed before do not hide the last one
			s.merges = append(s.merges, *m)
		}
	}
}

func (s *subject) native() bool { return s.b.Stream == nil || s.b.Stream.Native }

// unrecorded is what history says of a brief whose store has no word for a delivery: the merges
// that name it, and the change that moved it with its work.
func (s *subject) unrecorded() ([]merge, []Reason) {
	ms, why, unlisted := s.tied(false, func(merge) bool { return false })
	s.unlisted = unlisted
	if m := s.thisChange(); m != nil && s.moved() {
		m.sure = m.sure && why == nil
		return append(ms, *m), nil
	}
	return ms, why
}

// moved: the change under judgement calls the brief delivered, and the base did not.
func (s *subject) moved() bool {
	return s.t.Base != nil && s.state.Status.Rank() >= fact.Implemented.Rank() &&
		(s.was == nil || s.was.State.Status.Rank() < fact.Implemented.Rank())
}

// adds: the change under judgement has work that names the brief or is on its files, whatever it says
// about the brief itself. No run on main has seen that work.
func (s *subject) adds() bool {
	return slices.ContainsFunc(s.commitsHere(), func(c tree.Work) bool {
		return c.IsWork() && (s.named(c.Briefs) || c.Touches(s.plans))
	})
}

// commitsHere are the commits of the change under judgement, newest first, without the merges that wrote
// nothing, as the merge button's own or main merged into a branch. One that did counts with its own files.
func (g *Gate) commitsHere() []tree.Work {
	if g.t.Base == nil {
		return nil
	}
	return g.t.Works(g.unlanded())
}

// unlanded are the commits from here back to what has landed.
func (g *Gate) unlanded() (out []*tree.Commit) {
	if g.t.Git == nil {
		return nil
	}
	seen, stack := map[string]bool{}, []string{g.t.Git.Head}
	for len(stack) > 0 {
		h := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		c := g.commit(h)
		if c == nil || seen[h] || g.isLanded(h) == fact.Pass {
			continue
		}
		seen[h] = true
		stack = append(stack, c.Parents...)
		out = append(out, c)
	}
	return out
}

// thisChange is the change under judgement as a delivery, when it carries work. Its merge does
// not exist yet, so its newest commit stands for it.
func (g *Gate) thisChange() *merge {
	cs := g.commitsHere()
	if !slices.ContainsFunc(cs, tree.Work.IsWork) {
		return nil
	}
	head := g.commit(g.t.Git.Head)
	m := &merge{commit: head, number: head.PR, at: head.At}
	whole, named := true, true
	for _, c := range cs {
		by, ok := g.hands(c.Hash, map[string]bool{}, everyAuthor)
		m.authors, named = append(append(m.authors, c.Author), by...), named && ok
		whole = whole && c.Author.UID != 0
	}
	m.sure, m.unasked = whole && named, whole && !named && g.t.Forge == nil
	return m
}

// work is every delivery an answer or an approval must have covered: the proven ones, and with
// them the parts, what landed and is not on record yet, and what the old job reported and nobody
// proved or lifted. None of these alone is a delivery.
func (s *subject) work() []merge {
	s.once(&s.workRead, func() { s.all = s.allWork() })
	return s.all
}

func (s *subject) allWork() []merge {
	ms, _ := s.deliveries()
	if len(ms) == 0 {
		return nil
	}
	late, _ := s.undelivered(true) // a merge that may name it is reported when its record is written
	if m := s.thisChange(); m != nil && s.adds() {
		late = append(late, *m)
	}
	for _, m := range late {
		if !slices.ContainsFunc(ms, func(p merge) bool {
			return p.commit != nil && p.commit == m.commit || p.there != nil && p.there == m.there
		}) {
			ms = append(slices.Clip(ms), m)
		}
	}
	proven := ms
	for i := range s.b.Events {
		e := &s.b.Events[i]
		if e.Kind != fact.KDelivery || e.Delivery == nil || e.Basis != fact.Inferred {
			continue
		}
		d := e.Delivery
		m := merge{number: d.PR, at: e.At}
		if c := s.commit(d.Merge); c != nil && s.isLanded(c.Hash) == fact.Pass {
			m = s.mergeAt(c)
		}
		if d.Author != (fact.Actor{}) {
			m.authors = append(slices.Clone(m.authors), d.Author)
		}
		if !slices.ContainsFunc(proven, func(p merge) bool {
			return p.commit != nil && p.commit == m.commit || p.there == nil && p.number != 0 && p.number == m.number && s.ownWork(d.Repo) ||
				p.there != nil && s.citeOf(p.there.Repo, p.there.PR) == s.citeOf(d.Repo, d.PR) && (d.Merge == "" || d.Merge == p.there.Hash)
		}) {
			if m.report = recordDigest(e); s.lift(m.report) != nil {
				ms = append(slices.Clip(ms), m)
			}
		}
	}
	return ms
}

// recordDigest names one record, whatever number its brief has.
func recordDigest(e *fact.Event) string {
	return fact.Sum([]byte(eventKey(e)))
}

func (s *subject) ownWork(repo string) bool { return repo == "" || strings.EqualFold(repo, s.t.Repo) }

func (s *subject) delivery(e *fact.Event) (*merge, []Reason) {
	d := e.Delivery
	if e.Basis == fact.Recorded && !s.ownWork(d.Repo) {
		return s.deliveryThere(e)
	}
	if e.Basis != fact.Recorded {
		if !s.landedEvent(e) {
			return nil, fail("basis-not-on-base", "implementer", "a converted delivery record cannot be added by a change")
		}
		m := merge{number: d.PR, authors: []fact.Actor{d.Author}, sure: d.Author.UID != 0, at: e.At}
		if c := s.commit(d.Merge); c != nil && s.isLanded(c.Hash) == fact.Pass {
			m = s.mergeAt(c, s.pushers(e)...)
			if d.Author != (fact.Actor{}) {
				m.authors = append(m.authors, d.Author)
			}
		}
		for i := range s.t.There {
			if x := &s.t.There[i]; !s.ownWork(d.Repo) && s.citeOf(x.Repo, x.PR) == s.citeOf(d.Repo, d.PR) && (d.Merge == "" || d.Merge == x.Hash) {
				m = s.mergeThere(x)
				if d.Author != (fact.Actor{}) {
					m.authors = append(slices.Clone(m.authors), d.Author)
				}
			}
		}
		if m.there == nil && m.commit == nil && !s.ownWork(d.Repo) && d.Merge != "" { // that repository is not at hand, and the record says enough
			m.there = &tree.Landing{Cite: tree.Cite{Repo: d.Repo, PR: d.PR}, Hash: d.Merge, At: e.At, Work: true}
		}
		return &m, nil
	}
	if d.Merge == "" {
		return s.carried(e)
	}
	c := s.commit(d.Merge)
	if c == nil {
		return nil, unknown("delivery-unplaced", "implementer", "the delivery names a commit that is not in the history that was read")
	}
	switch s.isLanded(c.Hash) {
	case fact.Fail:
		return nil, fail("not-landed", "implementer", "the delivery names a commit that has not landed")
	case fact.Unknown:
		return nil, unknown("delivery-unplaced", "operator", "history is too short to tell whether the delivery landed; fetch all of it")
	}
	m := s.mergeAt(c)
	if d.PR != 0 && m.number != 0 && d.PR != m.number {
		return nil, fail("delivery-mismatch", "implementer", "the delivery names a pull request its merge does not belong to")
	}
	switch s.trailered(m) {
	case fact.Fail:
		return nil, fail("delivery-mismatch", "implementer", "the merge does not name this brief; "+s.untied(c.Hash))
	case fact.Unknown:
		return nil, unknown("delivery-unproven", "operator", "nothing that was read ties the merge to this brief; read the forge")
	}
	return &m, s.byAuthor(m, d)
}

func (s *subject) byAuthor(m merge, d *fact.Delivery) []Reason {
	is := func(a fact.Actor) bool { return a.Same(d.Author) == fact.Pass }
	if d.Author != (fact.Actor{}) && !slices.ContainsFunc(m.authors, is) && !slices.ContainsFunc(m.withButton().authors, is) {
		return fail("delivery-mismatch", "implementer", "the delivery names an author who did not write it")
	}
	return nil
}

// carried is a delivery written by the very change that did the work. It names no merge, for
// there is none yet; the commit that brought its record in says which change that was.
func (s *subject) carried(e *fact.Event) (*merge, []Reason) {
	c := s.landedBy(e)
	if c == nil {
		return nil, unknown("event-unlanded", "operator", "no commit in the history that was read carries the record "+e.Src+", so which change it belongs to is not known")
	}
	m := s.thisChange()
	if i, ok := s.lane().at[c.Hash]; ok {
		x := s.mergeAt(s.lane().brought[i][0])
		if m = &x; !s.bringsWork(x.commit) {
			m = nil
		}
	}
	if m == nil {
		return nil, fail("no-work", "implementer", "the change that records the delivery changes nothing but the board and its briefs")
	}
	if e.Delivery.PR != 0 && m.number != 0 && e.Delivery.PR != m.number {
		return nil, fail("delivery-mismatch", "implementer", "the delivery names another pull request than the one it came in")
	}
	return m, s.byAuthor(*m, e.Delivery)
}

// mergeThere is a landed change of another repository as a delivery.
func (s *subject) mergeThere(x *tree.Landing) merge {
	return merge{there: x, number: x.PR, authors: x.Authors, at: x.At,
		sure: !slices.ContainsFunc(x.Authors, func(a fact.Actor) bool { return a.UID == 0 })}
}

func (s *subject) tiedThere(x *tree.Landing) bool {
	return x != nil && (s.named(x.Briefs) || s.vouched(x.Hash))
}

// deliveryThere judges a recorded delivery from another repository. What main holds was judged when
// it landed, with that repository at hand; a new one needs it now.
func (s *subject) deliveryThere(e *fact.Event) (*merge, []Reason) {
	d := e.Delivery
	for i := range s.t.There {
		x := &s.t.There[i]
		if s.citeOf(x.Repo, x.PR) != s.citeOf(d.Repo, d.PR) {
			continue
		}
		if x.Hash != d.Merge || !s.tiedThere(x) && !s.landedEvent(e) {
			return nil, fail("delivery-mismatch", "implementer", "the merge in "+d.Repo+" is another one, or it does not name this brief; "+s.untied(d.Merge))
		}
		m := s.mergeThere(x)
		return &m, s.byAuthor(m, d)
	}
	if s.landedEvent(e) {
		return &merge{number: d.PR, authors: []fact.Actor{d.Author}, sure: d.Author.UID != 0, at: e.At,
			there: &tree.Landing{Cite: tree.Cite{Repo: d.Repo, PR: d.PR}, Hash: d.Merge, At: e.At, Work: true}}, nil
	}
	return nil, s.notRead(s.citeOf(d.Repo, d.PR))
}

// elsewhere names the pull requests of other repositories that the brief, its records or the change
// give for the work and that were not read. They prove nothing: they say what was not looked at.
func (s *subject) elsewhere() []tree.Cite {
	var all []tree.Cite
	part, _ := s.partials(s.b)
	see := func(c tree.Cite) {
		if !s.ownWork(c.Repo) && !part[c] && !slices.Contains(all, c) &&
			!slices.ContainsFunc(s.t.There, func(x tree.Landing) bool { return s.citeOf(x.Repo, x.PR) == c }) {
			all = append(all, c)
		}
	}
	for _, d := range s.b.Delivers {
		if c, ok := s.cite(d.In); ok && d.Covers != "partial" {
			see(c)
		}
	}
	for i := range s.b.Events {
		if d := s.b.Events[i].Delivery; d != nil {
			see(s.citeOf(d.Repo, d.PR))
		}
	}
	if s.moved() {
		for _, c := range s.t.Cites {
			see(s.citeOf(c.Repo, c.PR))
		}
	}
	return all
}

// untied says how a merge that forgot to name the brief can still count.
func (s *subject) untied(hash string) string {
	return "what a brief says about a merge does not make it its own. If the work is in it, a mapped human can comment \"approve " + string(s.b.ID) + " " + scopeMerge + " " +
		hash + "\" on " + s.theIssue() + "; next time, put the line \"Brief: " + string(s.b.ID) + "\" in the pull request before it merges"
}

// onlyNoted are the merges that the brief points at and that do not name it.
func (s *subject) onlyNoted() []Reason {
	var out []Reason
	for _, d := range s.b.Delivers {
		at, ok := s.cite(d.In)
		if !ok || d.Covers != "full" {
			continue
		}
		hash := ""
		for i := range s.t.There {
			if x := &s.t.There[i]; s.citeOf(x.Repo, x.PR) == at && !s.tiedThere(x) {
				hash = x.Hash
			}
		}
		if s.ownWork(at.Repo) && s.t.Git != nil {
			for _, c := range s.t.Git.Chain() {
				if c.PR == at.PR && s.isLanded(c.Hash) == fact.Pass && s.trailered(s.mergeAt(c)) == fact.Fail {
					hash = c.Hash
				}
			}
		}
		if hash != "" {
			out = append(out, fail("only-noted", "implementer", "the brief says that "+at.Repo+"#"+strconv.Itoa(at.PR)+" delivered it, and that merge does not name this brief; "+s.untied(hash))...)
		}
	}
	return out
}

// notRead says what would let somebody look at them. One whose repository the register keeps back
// can never be looked at from here.
func (s *subject) notRead(cs ...tree.Cite) []Reason {
	var names, hidden []string
	for _, c := range cs {
		names = append(names, c.Repo+"#"+strconv.Itoa(c.PR))
		if a, ok := s.registry().Aliases[c.Repo]; ok && a.Repo == "" && !slices.Contains(hidden, c.Repo) {
			hidden = append(hidden, c.Repo)
		}
	}
	said := "the work is said to have landed as " + strings.Join(names, " and ")
	if len(hidden) > 0 {
		return unknown("delivery-elsewhere", "author", said+", and the register here does not publish which repository "+strings.Join(hidden, " or ")+
			" is, so nobody can check that from here; give the work done there a brief in that repository and leave only the work of this one here, or let a mapped human withdraw this brief")
	}
	return unknown("delivery-elsewhere", "operator", said+", and that repository was not read here; put a clone of it beside this one")
}

// onlyPages: every change that names the brief changes pages alone, and the brief is about more.
func (s *subject) onlyPages() (out []Reason) {
	all, _, _ := s.tied(true, func(merge) bool { return false })
	if m := s.thisChange(); m != nil && s.moved() {
		all = append(all, *m)
	}
	for _, m := range all {
		if fits, _ := s.fits(m); fits {
			return nil
		}
		out = append(out, held("no-delivery", "implementer", s.nameOf(m)+" changes only documentation, and the brief names other files, so it does not deliver the brief; land the rest of the work, or correct the files of the brief if there is none")...)
	}
	return out
}

func (s *subject) nameOf(m merge) string {
	switch {
	case m.there != nil:
		return m.there.Name()
	case m.number != 0:
		return "#" + strconv.Itoa(m.number)
	case m.commit != nil && s.isLanded(m.commit.Hash) == fact.Pass:
		return "commit " + short(m.commit.Hash)
	}
	return "this change"
}

// unfinished is why the newest merge that nobody calls a part does not finish the work with the parts.
func (s *subject) unfinished(ms []merge) string {
	more, _, _ := s.tied(false, func(merge) bool { return false })
	for _, m := range slices.Backward(slices.Concat(more, ms)) {
		if got, why, _ := s.together(m); got != fact.Pass && s.whole(m) != fact.Fail {
			return s.nameOf(m) + " does not finish the brief: " + why
		}
	}
	return ""
}

func (s *subject) delivered(to fact.Status) []Reason {
	ms, why := s.deliveries()
	if len(why) == 0 && to.Rank() >= fact.Verified.Rank() {
		why = s.unlisted // whoever wrote a delivery nobody listed must not be its verifier
	}
	if s.converted(fact.Implemented) || len(why) > 0 {
		return why
	}
	best := fact.Fail
	for _, m := range ms {
		switch s.finishes(m) {
		case fact.Pass:
			return nil
		case fact.Unknown:
			best = fact.Unknown
		}
	}
	gap := s.unfinished(ms)
	if best == fact.Unknown {
		said := "it is on record that the work was delivered, and history does not show with which merge"
		return unknown("delivery-unproven", "implementer", strings.TrimSuffix(said+"; "+gap, "; "))
	}
	if why := s.onlyNoted(); why != nil {
		return why
	}
	if there := s.elsewhere(); len(there) > 0 {
		return s.notRead(there...)
	}
	if why := s.onlyPages(); why != nil {
		return why
	}
	if s.t.Forge.Unread("prs", tree.OlderPRs) != "" {
		return unknown("delivery-unknown", "implementer", "this change carries no work for the brief, history names no merge that did, and not every merged pull request was read")
	}
	here := s.thisChange()
	switch {
	case s.native() && s.moved() && here != nil && !slices.ContainsFunc(ms, func(m merge) bool { return m.commit == here.commit }):
		return held("no-delivery", "implementer", "this change carries work and moves the brief, but its record does not say so; let statusgen write the move, it writes the delivery with it")
	case gap != "":
		return held("no-delivery", "implementer", gap+"; land the rest of the work, or say in the brief which changes are parts of it and which files it is about")
	case len(ms) > 0:
		return held("no-delivery", "implementer", "the changes on record for this brief hold no work, or somebody calls them a part, or it was taken back after them; land the rest of the work")
	}
	return held("no-delivery", "implementer", "no merged change has delivered this brief, and this one carries no work")
}

// branched: the merge took a branch named after the brief, as feat/<repo>--<stream>--<number>.
func (s *subject) branched(m merge) bool {
	branch := ""
	if m.pr != nil && m.pr.Head != "" {
		branch = m.pr.Head
	} else if _, from, ok := strings.Cut(m.commit.Subject, "Merge pull request #"); ok {
		_, from, _ = strings.Cut(from, " from ")
		_, branch, _ = strings.Cut(from, "/")
	}
	parts := strings.Split(branch, "--")
	repo, ok := strings.CutPrefix(parts[0], "feat/")
	return ok && len(parts) == 3 && (s.ownRepo(repo) || strings.EqualFold(repo, strings.Replace(s.t.Repo, "/", "-", 1))) && s.named([]fact.ID{fact.ID(parts[1] + "/" + parts[2])})
}

// titled: before the board was converted, a pull request was often tied to its brief by its title and
// by the files that both name. A title is easy to type, so for later work it says nothing.
func (s *subject) titled(c *tree.Commit) bool {
	if c.Title == "" || !s.named([]fact.ID{c.Title}) {
		return false
	}
	if at := s.t.Landed().Converted; s.native() && (at == nil || s.contains(at.Hash, c.Hash) != fact.Pass) {
		return false
	}
	files, _ := s.brings(c).Files()
	return slices.ContainsFunc(files, s.plans)
}

// plans: the brief said that it would change this file. What a change under judgement writes there itself
// is no plan.
func (s *subject) plans(file string) bool {
	plan := s.b
	if s.t.Base != nil {
		plan = s.was
	}
	return plan != nil && plan.Plans(file)
}

// wrote reports whether the actor is among the people who wrote any delivery. Pass means
// provably one of them, Fail provably none.
func (s *subject) wrote(a fact.Actor, converted bool) fact.Result {
	ms := s.work()
	if len(ms) == 0 {
		return fact.Unknown
	}
	out := fact.Fail
	for _, m := range ms {
		switch m.by(a, converted) {
		case fact.Pass:
			return fact.Pass
		case fact.Unknown:
			out = fact.Unknown
		}
	}
	return out
}

// by tells whether the account wrote part of it. It provably did not only where everybody who did is known,
// or where those who are named will do, and somebody is.
func (m merge) by(a fact.Actor, named bool) fact.Result {
	if len(m.authors) == 0 {
		m = m.withButton()
	}
	out := fact.Fail
	if !m.sure && !named || len(m.authors) == 0 {
		out = fact.Unknown
	}
	for _, w := range m.authors {
		switch a.Same(w) {
		case fact.Pass:
			return fact.Pass
		case fact.Unknown:
			out = fact.Unknown
		}
	}
	if m.pressed != nil && (out == fact.Fail || a.Same(m.commit.Author) == fact.Pass) && m.button().by(a, named) != fact.Fail {
		return m.withButton().by(a, named)
	}
	return out
}

// landedBy is who put the event's file into history. The record's own word for it is
// checked against this.
func (s *subject) landedBy(e *fact.Event) *tree.Commit {
	if s.t.Git == nil || e.Src == "" {
		return nil
	}
	if !s.landedEvent(e) {
		return s.t.Adder(e)
	}
	return s.t.Recorder(e)
}

// attested checks that the identity an event claims is the one that committed it.
func (s *subject) attested(e *fact.Event) []Reason {
	if e.Kind == fact.KRun && e.Run.Signed != "" {
		return s.stated(e)
	}
	c := s.landedBy(e)
	switch {
	case c == nil:
		return unknown("event-unlanded", "operator", "no commit in the history that was read carries the record "+e.Src+", so who wrote it is not known")
	case e.By.UID == 0 || c.Author.UID == 0:
		return unknown("actor-unnamed", "operator", "the record or its commit names no forge id; a login proves nothing. On GitLab the roster gives it: ASSAY_GITLAB_ROLE_EMAILS=<role>=<the address its account commits with>")
	case e.By.UID != c.Author.UID:
		return fail("actor-forged", "verifier", "the record says "+e.By.Called()+" but "+another(e.By, c.Author)+" committed it")
	}
	return nil
}

func (s *subject) isPage(path string) bool { return path == s.b.Path }
