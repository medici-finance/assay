package gate

import (
	"cmp"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Unsettled is a check that nobody but its author has read since the work came: whoever did the work
// may have fitted it to that.
type Unsettled struct {
	Check   string
	Hash    string // as it reads now; empty when it is gone
	Brought bool   // a delivery added, changed or dropped it with the work
	Since   bool   // it was changed or dropped after a delivery, and nobody is known to have approved that
}

// point is a landing that explains why checks changed with it.
type point struct {
	commit    *tree.Commit
	delivery  bool
	elsewhere bool // the work landed in another repository then, and this is the last landing here before
	converted bool
	amended   []string // the checks whose change there a person approved
}

// Unsettled are such checks of a delivered brief, in their order, and what kept them from being
// compared. It does not say whether somebody has approved them as they read now.
func (g *Gate) Unsettled(b *tree.Brief) (out []Unsettled, why []Reason) {
	s := g.subject(b)
	s.once(&s.compared.mark, func() { s.compared.out, s.compared.why = s.compare() })
	return slices.Clone(s.compared.out), slices.Clone(s.compared.why)
}

func (s *subject) compare() (out []Unsettled, why []Reason) {
	g, b := s.Gate, s.b
	points, why := s.points()
	brought, since, delivered, then := map[string]bool{}, map[string]bool{}, map[string]bool{}, had{}
	note := func(to map[string]bool, was had, now []fact.Check, but func(string) bool) {
		for _, d := range was.edits(now) {
			if !but(d.Check) {
				to[d.Check] = true
			}
		}
	}
	none := func(string) bool { return false }
	for i, p := range points {
		before, after, err := g.t.ChecksAround(b, p.commit)
		if err != nil {
			return nil, append(why, unknown("history-unread", "operator", "the checks as they were at the delivery cannot be read: "+err.Error())...)
		}
		was := had{checks: before}
		switch {
		case len(after) == 0 && then.elsewhere != nil:
			continue // it had not come yet
		case len(after) == 0:
			e, no := (*fact.Earlier)(nil), ""
			if i == 0 {
				e, no = s.earlier(p.commit)
			}
			if e == nil { // what came with the work is not known then
				say := "the page of the brief is not found as it was at " + short(p.commit.Hash) + no + ", so nobody can tell which checks came with the work"
				if g.Proposed == nil { // the conversion makes other checks of them and names those itself
					say += "; a person who read the checks must comment \"" + ApproveChecks(b) + "\""
				}
				return nil, append(why, unknown("history-unread", "human", say)...)
			}
			then = had{elsewhere: e.Checks}
			for id := range e.Checks {
				delivered[id] = true
			}
			continue
		case then.elsewhere != nil && len(before) == 0:
			was = then
		case i > 0:
			note(since, then, before, none)
		}
		switch {
		case p.elsewhere && !p.delivery && i == 0: // of a later one it is known what was there before
		case p.delivery:
			note(brought, was, after, func(id string) bool { return slices.Contains(p.amended, id) })
			for _, c := range after {
				delivered[c.ID] = true
			}
		case p.converted && was.elsewhere == nil:
			note(since, was, after, func(id string) bool { return s.convertedAs(id, before, after) })
		default:
			note(since, was, after, func(id string) bool { return slices.Contains(p.amended, id) })
		}
		then = had{checks: after}
	}
	if len(points) == 0 {
		return nil, why
	}
	note(since, then, b.Checks, none)
	there := func(id string) bool {
		return slices.ContainsFunc(b.Checks, func(c fact.Check) bool { return c.ID == id })
	}
	gone := slices.DeleteFunc(slices.Collect(maps.Keys(brought)), there)
	for _, c := range b.Checks {
		if len(gone) > 0 && since[c.ID] && !delivered[c.ID] {
			brought[c.ID] = true // it may be one that came with the work, under another number
		}
		if brought[c.ID] || since[c.ID] {
			out = append(out, Unsettled{Check: c.ID, Hash: c.Hash(), Brought: brought[c.ID], Since: since[c.ID]})
		}
	}
	gone = slices.DeleteFunc(slices.AppendSeq(gone, maps.Keys(since)), there)
	slices.Sort(gone)
	for _, id := range slices.Compact(gone) {
		out = append(out, Unsettled{Check: id, Brought: brought[id], Since: since[id]})
	}
	return out, why
}

// points are the deliveries of the brief and the approved changes since the first, oldest first.
func (s *subject) points() (out []point, why []Reason) {
	at := func(c *tree.Commit) *point {
		if i := slices.IndexFunc(out, func(p point) bool { return p.commit == c }); i >= 0 {
			return &out[i]
		}
		out = append(out, point{commit: c})
		return &out[len(out)-1]
	}
	for _, m := range s.work() {
		if m.there != nil {
			if c := s.landingAt(m.at); c != nil {
				at(c).elsewhere = true
				continue
			}
		}
		if m.commit == nil {
			why = append(why, unknown("delivery-unknown", "implementer", "a delivery names no commit that was read, so nobody can tell which checks came with it"+m.doubt(s.b))...)
			continue
		}
		at(m.commit).delivery = true
	}
	if len(out)+len(why) == 0 {
		why = unknown("delivery-unknown", "implementer", "no delivery is on record, so nobody can tell which checks came with it")
	}
	order := func(c *tree.Commit) int { return s.lane().at[c.Hash] }
	if len(out) == 0 {
		return nil, why
	}
	first := order(slices.MinFunc(out, func(a, b point) int { return cmp.Compare(order(a.commit), order(b.commit)) }).commit)
	git := s.t.Landed()
	for i := range s.b.Events {
		e := &s.b.Events[i]
		if e.Kind != fact.KCheckChange || e.Change == nil || e.Basis == fact.Recorded || e.Commit == "" || !s.landedEvent(e) {
			continue
		}
		c := s.commit(e.Commit)
		if c == nil || git == nil || git.Landing[c] == nil || order(c) < first || s.amended(e) != nil {
			continue
		}
		p := at(git.Landing[c])
		p.amended = append(p.amended, e.Change.Check)
	}
	if git != nil && git.Converted != nil && s.native() && order(git.Converted) > first {
		at(git.Converted).converted = true
	}
	slices.SortStableFunc(out, func(a, b point) int { return cmp.Compare(order(a.commit), order(b.commit)) })
	return out, why
}

// landingAt is what main was at a time.
func (s *subject) landingAt(at time.Time) (last *tree.Commit) {
	for _, l := range s.lane().brought {
		if c := l[0]; !c.At.After(at) {
			last = c
		}
	}
	return last
}

// convertedAs: the conversion says on record what it made of the check, which is judged there, or it
// only wrote down what the check needs around it.
func (s *subject) convertedAs(id string, before, after []fact.Check) bool {
	is := func(c fact.Check) bool { return c.ID == id }
	i, j := slices.IndexFunc(before, is), slices.IndexFunc(after, is)
	if j < 0 {
		return s.rewrites(fact.CheckChange{Check: id, Old: before[i].Hash()})
	}
	return i >= 0 && asks(before[i], after[j]) || slices.ContainsFunc(s.b.Events, func(e fact.Event) bool {
		return s.isRewrite(&e) && e.Change.Check == id && e.Change.New == after[j].Hash()
	})
}

// fitted: whoever delivered the work wrote or changed the check, or it was changed since, and nobody
// else has approved the checks as they read now. One that was dropped holds all that are left.
func (s *subject) fitted(c fact.Check, about string) []Reason {
	s.once(&s.unsettledRead, func() {
		s.unapproved, s.agentsRead, s.settledAt = nil, false, time.Time{}
		s.unsettled, s.uncompared = s.Unsettled(s.b)
		s.unsettled = slices.DeleteFunc(s.unsettled, s.comparedByConversion)
		if len(s.unsettled)+len(s.uncompared) == 0 || s.settledByConversion() {
			s.unsettled, s.uncompared = nil, nil
		} else {
			s.seconded = time.Time{}
			if s.unapproved = s.readByAnother(); s.unapproved == nil {
				s.unsettled, s.uncompared = nil, nil
			}
			s.settledAt = s.seconded
		}
	})
	i := slices.IndexFunc(s.unsettled, func(u Unsettled) bool { return u.Check == c.ID })
	if i < 0 {
		i = slices.IndexFunc(s.unsettled, func(u Unsettled) bool { return u.Hash == "" })
	}
	if i < 0 {
		return slices.Clone(s.uncompared)
	} else if s.unapproved[0].Code != "needs-second" {
		return slices.Clone(s.unapproved)
	}
	who, owner := "a person", "human"
	if s.agentsRead {
		who, owner = "somebody else", "reviewer"
	}
	line := who + " who read the checks of this brief must comment \"" + ApproveChecks(s.b) + "\" on the pull request that delivered the work, or on " + s.theIssue()
	if u := s.unsettled[i]; u.Hash == "" && u.Since {
		return held("changed-since", owner, "check "+u.Check+" was dropped after the delivery; "+line)
	} else if u.Hash == "" {
		return held("author-added", owner, "check "+u.Check+" was dropped by whoever delivered the work; "+line)
	} else if u.Since {
		return held("changed-since", owner, about+"it was changed after the delivery; "+line)
	}
	return held("author-added", owner, about+"whoever delivered the work also wrote it, so its pass shows nothing yet; "+line)
}

// readByAnother: somebody else approved the checks as they read now. Where the work itself brought
// checks, that takes a person, but for work that the desk or a verifier delivered: that is what the
// rule on protected paths leaves out. Another agent, who made none of the changes, may approve what was
// changed later, in a brief that asks for no person.
func (s *subject) readByAnother() []Reason {
	exempt := func(a fact.Actor) bool {
		return a.UID != 0 && (a.UID == s.people.Bots["desk"].UID || a.UID == s.people.Bots["verifier"].UID)
	}
	s.agentsRead = !s.flags.guarded() && len(s.uncompared) == 0 &&
		(!slices.ContainsFunc(s.unsettled, func(u Unsettled) bool { return u.Brought }) ||
			!slices.ContainsFunc(s.work(), func(m merge) bool {
				other := func(m merge) bool {
					return !m.sure || slices.ContainsFunc(m.authors, func(a fact.Actor) bool { return !exempt(a) })
				}
				return m.there == nil && (other(m) || other(m.withButton()))
			}))
	byPerson := s.checksApproved(nil, nil, false)
	if byPerson == nil || !s.agentsRead {
		return byPerson
	}
	changers, by, err := s.checkEditors()
	if err != nil {
		s.agentsRead = false
		return byPerson
	}
	return s.checksApproved(changers, by, true)
}

// checkEditors are the people and commits behind every change of the checks since the first delivery.
func (s *subject) checkEditors() (changers []fact.Actor, by []*tree.Commit, err error) {
	s.once(&s.editors.mark, func() {
		changers, by, err = s.readEditors()
		s.editors.who, s.editors.by, s.editors.err = slices.Clip(changers), slices.Clip(by), err
	})
	return s.editors.who, s.editors.by, s.editors.err
}

func (s *subject) readEditors() (changers []fact.Actor, by []*tree.Commit, err error) {
	points, _ := s.points() // the caller knows that they were all read
	by, last, err := s.t.CheckEditors(s.b, points[0].commit, s.cameWith(points[0].commit))
	if err != nil {
		return nil, nil, err
	}
	k := len(by)
	for _, c := range s.commitsHere() {
		if c.Touches(s.isPage) || c.Touches(needs.RunsScript) {
			by = append(by, c.Commit)
		}
	}
	if len(by) == k && last != ChecksDigest(s.b.Checks) {
		return nil, nil, errors.New("no commit made the checks what they are")
	}
	for _, c := range by {
		who, whole := s.hands(c.Hash, map[string]bool{}, everyAuthor) // of a squash, whoever wrote its parts
		if !whole {
			return nil, nil, errors.New("the forge does not say who made commit " + short(c.Hash))
		}
		changers = append(slices.Concat(changers, who, c.CoAuthors()), c.Author)
	}
	return changers, by, nil
}

// settledByConversion: the owner let the conversion say that merging it approves the checks as it
// leaves them, in a brief that asks for no person. It wrote their digest down, and no later change of a check is in that.
func (s *subject) settledByConversion() bool {
	return !s.flags.guarded() && s.mergedWithConversion(func(e *fact.Event) bool {
		return isSettling(e) && e.Note == ChecksDigest(s.b.Checks)
	})
}

// comparedByConversion: the conversion names this one check, which a second reader had compared, and
// the owner's merge approves it as it reads there, or that it is gone, in any brief. Where the work is
// their own, the record must name another reader, and a reviewer must have approved the conversion too.
func (s *subject) comparedByConversion(u Unsettled) bool {
	asked := "" // it is gone
	if i := slices.IndexFunc(s.b.Checks, func(c fact.Check) bool { return c.ID == u.Check }); i >= 0 {
		asked = s.b.Checks[i].Asked()
	}
	reader := ""
	if !s.mergedWithConversion(func(e *fact.Event) bool {
		if !isComparison(e) {
			return false
		}
		named, ok := e.Approval.Compared.Checks[u.Check]
		reader = e.Approval.Compared.Reader
		return ok && named == asked
	}) {
		return false
	}
	owner := s.t.Landed().Converted.Author
	return s.outside(owner) == nil || s.another(reader) && s.reviewedConversion()
}

// another: the record names a reader, and neither the owner that merged it nor whoever is known to have
// done the work or changed the checks. The name is only claimed; a wrong one cannot be told from it.
func (s *subject) another(reader string) bool {
	owner := s.t.Landed().Converted.Author
	hands := []fact.Actor{owner}
	if points, _ := s.points(); len(points) > 0 {
		who, _, _ := s.checkEditors() // of others nobody knows
		hands = append(hands, who...)
	}
	for _, m := range s.work() {
		hands = append(hands, m.withButton().authors...)
	}
	words := strings.FieldsFunc(reader, func(r rune) bool {
		return r != '-' && r != '_' && r != '.' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	return reader != "" && s.people.Humans[reader].UID != owner.UID && !slices.ContainsFunc(hands, func(a fact.Actor) bool {
		return a.Login != "" && slices.ContainsFunc(words, func(w string) bool { return strings.EqualFold(w, strings.TrimSuffix(a.Login, "[bot]")) })
	})
}

// reviewedConversion: a reviewer who wrote neither the work, nor a check of it, nor the conversion
// approved that one before it was merged.
func (s *subject) reviewedConversion() bool {
	m := s.mergeAt(s.t.Landed().Converted)
	pr, r, _ := s.reviewOf(m)
	changers, _, err := s.checkEditors()
	return r != nil && !r.At.After(pr.MergedAt) && err == nil && m.by(r.Author, false) == fact.Fail &&
		!slices.ContainsFunc(changers, func(a fact.Actor) bool { return a.UID == 0 || a.Same(r.Author) != fact.Fail })
}

// mergedWithConversion: such an event is on record since the one conversion, which the owner merged.
func (s *subject) mergedWithConversion(such func(*fact.Event) bool) bool {
	return len(s.eventsOfConversion(such)) > 0
}

func (s *subject) eventsOfConversion(such func(*fact.Event) bool) (out []*fact.Event) {
	git := s.t.Landed()
	if git == nil || git.Shallow || git.Converted == nil || !s.wholeBoard() {
		return nil
	}
	for i := range s.b.Events {
		e := &s.b.Events[i]
		if file, _, _ := strings.Cut(path.Base(e.Src), ":"); such(e) && file == "import.jsonl" && s.landedEvent(e) && s.broughtBy(e) == git.Converted {
			out = append(out, e)
		}
	}
	if len(out) == 0 || s.ownersMerge(git.Converted, "") != nil {
		return nil
	}
	return out
}

// isSettling: the conversion's word that whoever merges it approves the checks of the brief.
func isSettling(e *fact.Event) bool {
	a := e.Approval
	return e.Kind == fact.KApproval && e.Basis == fact.Imported && a != nil && a.Scope == scopeCheckChange && a.Verdict == fact.Pass && a.Issue == 0 && a.Comment == 0
}

// ApprovedSince: checks that run left without a pass had been changed, or came with the work, and what they
// ask now was approved after it. A run from before the conversion counts as older than all that the
// conversion approves. Whether the run stopped for want of just that is for the next run to show.
func (g *Gate) ApprovedSince(b *tree.Brief, run *fact.Event) bool {
	s, ran := g.subject(b), lastMoment(run)
	all, why := s.Unsettled(b)
	if len(why) > 0 {
		all = append(all, Unsettled{}) // nobody can tell which
	}
	left := map[string]bool{}
	for _, c := range b.Checks {
		if s.fitted(c, "") != nil {
			return false
		} else if c.Class != "human" && b.State.Result[c.ID].Result != fact.Pass {
			left[c.ID] = true
		}
	}
	bears := func(id string) bool { return len(left) == 0 || left[id] || fact.CheckOf(b.Checks, id) == nil }
	for _, u := range all {
		if bears(u.Check) && (s.settledAt.After(ran) || run.Basis != fact.Recorded && (s.comparedByConversion(u) || s.settledByConversion())) {
			return true
		}
	}
	return slices.ContainsFunc(b.Events, func(ch fact.Event) bool { // each in the form of before the conversion
		return ch.Kind == fact.KCheckChange && ch.Change != nil && ch.Basis != fact.Recorded && ch.Commit != "" && bears(ch.Change.Check) &&
			slices.ContainsFunc(b.Events, func(e fact.Event) bool {
				return e.Kind == fact.KApproval && e.Commit == ch.Commit && e.At.After(ran)
			}) && s.amended(&ch) == nil
	})
}
