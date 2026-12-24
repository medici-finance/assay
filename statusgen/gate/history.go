package gate

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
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

// commitOf also accepts the short hash a converted record carries, when it names one commit.
func (g *Gate) commitOf(e *fact.Event, hash string) *tree.Commit {
	if c := g.commit(hash); c != nil || e.Basis == fact.Recorded || len(hash) < 7 || g.t.Git == nil {
		return c
	}
	var found *tree.Commit
	for h, c := range g.t.Git.ByHash {
		if strings.HasPrefix(h, hash) {
			if found != nil {
				return nil
			}
			found = c
		}
	}
	return found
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

// merge is one landed delivery and everyone who wrote it.
type merge struct {
	commit  *tree.Commit
	pr      *tree.PR // nil when the forge was not read or does not know it
	number  int
	authors []fact.Actor
	sure    bool // authors is complete and every one has a forge id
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

func (g *Gate) mergeAt(c *tree.Commit) merge {
	m := merge{commit: c, number: c.PR, at: c.At, sure: true}
	commits, whole := g.introduced(c)
	if g.t.Forge != nil {
		for _, pr := range g.t.Forge.PRs {
			if pr.Merge == c.Hash {
				m.pr, m.number = pr, pr.Number
			}
		}
	}
	if m.pr != nil {
		m.authors = append(m.authors, m.pr.Author)
		if m.pr.MergedAt.After(m.at) {
			m.at = m.pr.MergedAt
		}
	}
	for i, x := range commits {
		if i == 0 && len(commits) > 1 {
			continue // the merge button's own commit wrote nothing
		}
		m.authors = append(m.authors, x.Author)
	}
	m.sure = whole && !slices.ContainsFunc(m.authors, func(a fact.Actor) bool { return a.UID == 0 })
	return m
}

// trailered reports whether the merge itself says it delivers this brief: in a commit it
// brought in, or in a pull request body that names one brief and was not touched after the merge.
// The brief on main may say it instead.
func (s *subject) trailered(m merge) fact.Result {
	if m.number != 0 && s.declared(s.citeOf("", m.number)) {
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
	if s.mergesRead {
		return s.merges, s.mergeWhy
	}
	s.mergesRead = true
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
	if len(s.merges) == 0 && !s.native() {
		s.merges, s.mergeWhy = s.unrecorded()
	}
	return s.merges, s.mergeWhy
}

func (s *subject) native() bool { return s.b.Stream == nil || s.b.Stream.Native }

// unrecorded is what history says of a brief whose store has no word for a delivery: the merges
// that name it, and the change that moved it with its work.
func (s *subject) unrecorded() ([]merge, []Reason) {
	ms, why := s.tied(func(merge) bool { return false })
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

// commitsHere are the commits of the change under judgement, newest first, without merges: the
// merge button's own commit, or main merged into a branch, wrote nothing.
func (g *Gate) commitsHere() (out []*tree.Commit) {
	if g.t.Base == nil || g.t.Git == nil {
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
		if len(c.Parents) < 2 {
			out = append(out, c)
		}
	}
	return out
}

// thisChange is the change under judgement as a delivery, when it carries work. Its merge does
// not exist yet, so its newest commit stands for it.
func (g *Gate) thisChange() *merge {
	cs := g.commitsHere()
	if !slices.ContainsFunc(cs, isWork) {
		return nil
	}
	head := g.commit(g.t.Git.Head)
	m := &merge{commit: head, number: head.PR, at: head.At, sure: true}
	for _, c := range cs {
		m.authors = append(m.authors, c.Author)
		m.sure = m.sure && c.Author.UID != 0
	}
	return m
}

// isWork: the commit changes more than what the board says about briefs.
func isWork(c *tree.Commit) bool { return c.Code || slices.ContainsFunc(c.Files, tree.IsWork) }

// work is every delivery an answer or an approval must have covered: the proven ones, and with
// them those the old job reported and nobody proved or lifted. A report alone is not work.
func (s *subject) work() []merge {
	ms, _ := s.deliveries()
	if len(ms) == 0 {
		return nil
	}
	proven := ms
	for i := range s.b.Events {
		e := &s.b.Events[i]
		if e.Kind != fact.KDelivery || e.Delivery == nil || e.Basis != fact.Inferred {
			continue
		}
		d := e.Delivery
		m := merge{number: d.PR, at: e.At}
		if c := s.commitOf(e, d.Merge); c != nil && s.isLanded(c.Hash) == fact.Pass {
			m = s.mergeAt(c)
		}
		if d.Author != (fact.Actor{}) {
			m.authors = append(slices.Clone(m.authors), d.Author)
		}
		if !slices.ContainsFunc(proven, func(p merge) bool {
			return p.commit != nil && p.commit == m.commit || p.number != 0 && p.number == m.number && s.ownWork(d.Repo)
		}) {
			if m.report = reportDigest(e); s.lift(m.report) != nil {
				ms = append(slices.Clip(ms), m)
			}
		}
	}
	return ms
}

// reportDigest names one converted delivery record, whatever number its brief has.
func reportDigest(e *fact.Event) string {
	sum := sha256.Sum256([]byte(eventKey(e)))
	return hex.EncodeToString(sum[:16])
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
		if c := s.commitOf(e, d.Merge); c != nil && s.isLanded(c.Hash) == fact.Pass {
			m = s.mergeAt(c)
			if d.Author != (fact.Actor{}) {
				m.authors = append(m.authors, d.Author)
			}
		}
		return &m, nil
	}
	if d.Merge == "" {
		return s.carried(e)
	}
	c := s.commit(d.Merge)
	if c == nil {
		return nil, unknown("delivery-unproven", "implementer", "the delivery names a commit that is not in the history that was read")
	}
	switch s.isLanded(c.Hash) {
	case fact.Fail:
		return nil, fail("not-landed", "implementer", "the delivery names a commit that has not landed")
	case fact.Unknown:
		return nil, unknown("delivery-unproven", "operator", "history is too short to tell whether the delivery landed; fetch all of it")
	}
	m := s.mergeAt(c)
	if d.PR != 0 && m.number != 0 && d.PR != m.number {
		return nil, fail("delivery-mismatch", "implementer", "the delivery names a pull request its merge does not belong to")
	}
	switch s.trailered(m) {
	case fact.Fail:
		return nil, fail("delivery-mismatch", "implementer", "the merge does not name this brief in a Brief: trailer")
	case fact.Unknown:
		return nil, unknown("delivery-unproven", "operator", "nothing that was read ties the merge to this brief; read the forge")
	}
	return &m, s.byAuthor(m, d)
}

func (s *subject) byAuthor(m merge, d *fact.Delivery) []Reason {
	if d.Author != (fact.Actor{}) && !slices.ContainsFunc(m.authors, func(a fact.Actor) bool { return a.Same(d.Author) == fact.Pass }) {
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
	return x != nil && (s.named(x.Briefs) || s.declared(s.citeOf(x.Repo, x.PR)))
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
			return nil, fail("delivery-mismatch", "implementer", "the merge in "+d.Repo+" is another one, or neither it nor the brief on main names the other")
		}
		m := s.mergeThere(x)
		return &m, s.byAuthor(m, d)
	}
	if s.landedEvent(e) {
		return &merge{number: d.PR, authors: []fact.Actor{d.Author}, sure: d.Author.UID != 0, at: e.At,
			there: &tree.Landing{Cite: tree.Cite{Repo: d.Repo, PR: d.PR}, Hash: d.Merge, At: e.At, Work: true}}, nil
	}
	return nil, unknown("delivery-elsewhere", "operator", "the work is said to have landed as "+d.Repo+"#"+strconv.Itoa(d.PR)+", and that repository was not read here; put a clone of it beside this one")
}

// elsewhere names the pull requests of other repositories that the brief, its records or the change
// give for the work and that were not read. They prove nothing: they say what was not looked at.
func (s *subject) elsewhere() string {
	var all []string
	part, _ := s.partials(s.b)
	see := func(c tree.Cite) {
		if n := c.Repo + "#" + strconv.Itoa(c.PR); !s.ownWork(c.Repo) && !part[c] && !slices.Contains(all, n) &&
			!slices.ContainsFunc(s.t.There, func(x tree.Landing) bool { return s.citeOf(x.Repo, x.PR) == c }) {
			all = append(all, n)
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
	return strings.Join(all, " and ")
}

func (s *subject) delivered(fact.Status) []Reason {
	ms, why := s.deliveries()
	if s.grandfathered(fact.Implemented) || len(why) > 0 {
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
	if best == fact.Unknown {
		return unknown("delivery-unproven", "implementer", "it is on record that the work was delivered, and history does not show with which merge")
	}
	if there := s.elsewhere(); there != "" {
		return unknown("delivery-elsewhere", "operator", "the work is said to have landed as "+there+", and that repository was not read here; put a clone of it beside this one")
	}
	if f := s.t.Forge; f == nil || f.Missing["prs"]+f.Missing[tree.OlderPRs]+f.Missing["all"] != "" {
		return unknown("delivery-unknown", "implementer", "this change carries no work for the brief, history names no merge that did, and not every merged pull request was read")
	}
	switch {
	case s.native() && s.moved() && s.thisChange() != nil:
		return held("no-delivery", "implementer", "this change carries work and moves the brief, but its record does not say so; let statusgen write the move, it writes the delivery with it")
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
	return len(parts) == 3 && strings.HasPrefix(parts[0], "feat/") && s.named([]fact.ID{fact.ID(parts[1] + "/" + parts[2])})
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
		if !m.sure && !converted {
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
	}
	return out
}

// landedBy is who put the event's file into history. The record's own word for it is
// checked against this.
func (s *subject) landedBy(e *fact.Event) *tree.Commit {
	if s.t.Git == nil || e.Src == "" {
		return nil
	}
	if !s.landedEvent(e) { // a new record cannot borrow the name of an old one
		return s.t.Git.Touched[e.Src]
	}
	return s.t.Landed().Recorder(e.Src)
}

// attested checks that the identity an event claims is the one that committed it.
func (s *subject) attested(e *fact.Event) []Reason {
	c := s.landedBy(e)
	switch {
	case c == nil:
		return unknown("event-unlanded", "operator", "no commit in the history that was read carries the record "+e.Src+", so who wrote it is not known")
	case e.By.UID == 0 || c.Author.UID == 0:
		return unknown("actor-unknown", "operator", "the record or its commit names no forge id; a login proves nothing")
	case e.By.UID != c.Author.UID:
		return fail("actor-forged", "verifier", "the record says "+e.By.Login+" but "+c.Author.Login+" committed it")
	}
	return nil
}
