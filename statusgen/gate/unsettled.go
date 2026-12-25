package gate

import (
	"cmp"
	"slices"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// agentsMayMend: may another agent approve a change of a check after the delivery, where the brief
// asks for no person? The owner has not said so. Until then every such change waits for a person.
const agentsMayMend = false

// Unsettled is a check that nobody but its author has read since the work came: whoever did the work
// may have fitted it to that.
type Unsettled struct {
	Check   string
	Hash    string // as it reads now
	Brought bool   // a delivery added it, or changed it with the work
	Since   bool   // it was changed after a delivery, and no person is known to have approved that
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
	points, why := s.points()
	brought, since, then := map[string]bool{}, map[string]bool{}, []fact.Check(nil)
	note := func(to map[string]bool, was, now []fact.Check, but func(string) bool) {
		for _, d := range edits(was, now) {
			if d.New != "" && !but(d.Check) {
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
		if i > 0 {
			note(since, then, before, none)
		}
		switch {
		case p.elsewhere && !p.delivery:
		case p.delivery:
			note(brought, before, after, func(id string) bool { return slices.Contains(p.amended, id) })
		case p.converted:
			note(since, before, after, func(id string) bool { return s.convertedAs(id, before, after) })
		default:
			note(since, before, after, func(id string) bool { return slices.Contains(p.amended, id) })
		}
		then = after
	}
	if len(points) == 0 {
		return nil, why
	}
	note(since, then, b.Checks, none)
	for _, c := range b.Checks {
		if brought[c.ID] || since[c.ID] {
			out = append(out, Unsettled{Check: c.ID, Hash: c.Hash(), Brought: brought[c.ID], Since: since[c.ID]})
		}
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
	return i >= 0 && j >= 0 && asks(before[i], after[j]) || j >= 0 && slices.ContainsFunc(s.b.Events, func(e fact.Event) bool {
		return s.isRewrite(&e) && e.Change.Check == id && e.Change.New == after[j].Hash()
	})
}

// fitted: whoever delivered the work wrote or changed the check, or it was changed since, and nobody
// else has approved the checks as they read now.
func (s *subject) fitted(c fact.Check, about string) []Reason {
	if !s.unsettledRead {
		s.unsettledRead = true
		s.unsettled, s.uncompared = s.Unsettled(s.b)
		if len(s.unsettled)+len(s.uncompared) == 0 || s.settledByConversion() {
			s.unsettled, s.uncompared = nil, nil
		} else if s.unapproved = s.readByAnother(); s.unapproved == nil {
			s.unsettled, s.uncompared = nil, nil
		}
	}
	i := slices.IndexFunc(s.unsettled, func(u Unsettled) bool { return u.Check == c.ID })
	if i < 0 {
		return s.uncompared
	} else if s.unapproved[0].Code != "needs-second" {
		return s.unapproved
	}
	line := "\"" + ApproveChecks(s.b) + "\""
	if s.unsettled[i].Since {
		return held("changed-since", "human", about+"it was changed after the delivery; a person who read the checks of this brief must comment "+line)
	}
	return held("author-added", "reviewer", about+"whoever delivered the work also wrote it, so its pass shows nothing yet; somebody else who read the checks of this brief must comment "+line)
}

// readByAnother: somebody else approved the checks as they read now. It takes a person, but for work
// that the desk or a verifier delivered: that is what the rule on protected paths leaves out.
func (s *subject) readByAnother() []Reason {
	exempt := func(a fact.Actor) bool {
		return a.UID != 0 && (a.UID == s.people.Bots["desk"].UID || a.UID == s.people.Bots["verifier"].UID)
	}
	agents := !s.flags.guarded() && (s.agentsMend || len(s.uncompared) == 0 &&
		!slices.ContainsFunc(s.unsettled, func(u Unsettled) bool { return u.Since }) &&
		!slices.ContainsFunc(s.work(), func(m merge) bool {
			return m.there == nil && (!m.sure || slices.ContainsFunc(m.authors, func(a fact.Actor) bool { return !exempt(a) }))
		}))
	return s.checksApproved(nil, nil, agents)
}

// settledByConversion: the owner let the conversion say that merging it approves the checks as it
// leaves them. It wrote their digest down, and no later change of a check is in that.
func (s *subject) settledByConversion() bool {
	git := s.t.Landed()
	return git != nil && git.Converted != nil && s.wholeBoard() && slices.ContainsFunc(s.b.Events, func(e fact.Event) bool {
		return isSettling(&e) && e.Note == ChecksDigest(s.b.Checks) && s.landedEvent(&e) && s.broughtBy(&e) == git.Converted &&
			s.ownersMerge(git.Converted, "") == nil
	})
}

// isSettling: the conversion's word that whoever merges it approves the checks of the brief.
func isSettling(e *fact.Event) bool {
	a := e.Approval
	return e.Kind == fact.KApproval && e.Basis == fact.Imported && a != nil && a.Scope == scopeCheckChange && a.Verdict == fact.Pass && a.Issue == 0 && a.Comment == 0
}
