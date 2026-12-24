package gate

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Skip is a brief a planner left alone, and why.
type Skip struct {
	Brief   fact.ID
	To      fact.Status
	Verdict Verdict
}

// Reconcile derives the delivery events history already proves, and the implemented state
// they earn. It returns events for the caller to write; it writes nothing.
func Reconcile(t *tree.Tree, by fact.Actor) ([]fact.Event, []Skip) {
	g := New(t)
	var out []fact.Event
	var skips []Skip
	for _, b := range g.head.all {
		s := g.subject(b)
		if b.Archived || b.Placeholder || s.state.Status == fact.Withdrawn || s.state.Status == fact.Done {
			continue
		}
		now := *b
		now.Events = slices.Clone(b.Events)
		merges, unsure := s.undelivered()
		for _, m := range merges {
			if m.there != nil {
				now.Events = append(now.Events, fact.Event{V: 1, Kind: fact.KDelivery, Brief: b.ID, At: m.at.UTC(), By: by, Basis: fact.Recorded,
					Delivery: &fact.Delivery{Repo: m.there.Repo, PR: m.number, Merge: m.there.Hash, Author: m.authors[0]}})
				continue
			}
			d := fact.Delivery{Repo: t.Repo, PR: m.number, Merge: m.commit.Hash, Author: m.authors[0]}
			now.Events = append(now.Events, fact.Event{V: 1, Kind: fact.KDelivery, Brief: b.ID, At: m.at.UTC(), By: by,
				Commit: m.commit.Hash, Basis: fact.Recorded, Delivery: &d})
		}
		if unsure != nil {
			skips = append(skips, Skip{b.ID, fact.Implemented, verdict(unsure)})
			continue
		}
		if s.state.Status != fact.Blocked && s.state.Status.Rank() < fact.Implemented.Rank() && g.subject(&now).arrived() {
			// The delivery is a fact whether or not the brief may advance on it.
			if v := g.judge(&now, fact.Implemented); v.Result == fact.Pass {
				now.Events = append(now.Events, g.moved(b, s.state.Status, fact.Implemented, by, "delivered"))
			} else {
				skips = append(skips, Skip{b.ID, fact.Implemented, v})
			}
		}
		out = append(out, now.Events[len(b.Events):]...)
	}
	return out, skips
}

// arrived: something was delivered, and not before the brief was reopened. A state recorded since
// was given with the delivery in view.
func (s *subject) arrived() bool {
	ms, _ := s.deliveries()
	e := s.state.Since
	return slices.ContainsFunc(ms, func(m merge) bool {
		return s.finishes(m) == fact.Pass && (e == nil || e.Basis != fact.Recorded || m.at.After(e.At))
	})
}

// finishes: the merge holds work, the brief never called it a part, and nobody took the brief out
// of implemented after it. Whatever ties a merge to a brief says only where to look.
func (s *subject) finishes(m merge) fact.Result {
	var subject string
	repo, work, whole := "", true, true
	switch here := s.thisChange(); {
	case m.there != nil:
		repo, subject, work = m.there.Repo, m.there.Subject, m.there.Work
	case m.commit == nil:
		return fact.Unknown
	case here != nil && here.commit == m.commit:
		if s.halfDone() {
			return fact.Fail
		}
		return fact.Pass
	default:
		var commits []*tree.Commit
		commits, whole = s.introduced(m.commit)
		subject, work = m.commit.Subject, slices.ContainsFunc(commits, isWork)
	}
	if !work {
		return found(false, whole)
	}
	if strings.Contains(subject, "(partial)") || m.pr != nil && strings.Contains(m.pr.Title, "(partial)") {
		return fact.Fail
	}
	said := []*tree.Brief{s.b}
	if s.was != nil {
		said = append(said, s.was)
	}
	for _, b := range said {
		if part, why := s.partials(b); why != nil {
			return fact.Unknown
		} else if part[s.citeOf(repo, m.number)] {
			return fact.Fail
		}
	}
	e := s.setBack()
	if e == nil {
		return fact.Pass
	}
	back := s.commitOf(e, e.Commit)
	if e.Basis == fact.Recorded {
		back = s.landedBy(e)
	}
	switch {
	case back == nil:
		return fact.Unknown
	case m.there != nil:
		return found(m.at.After(back.At), true)
	case back == m.commit:
		return fact.Fail
	}
	return s.contains(m.commit.Hash, back.Hash)
}

// halfDone: the change itself says that a pull request which has not landed is a part, and that can
// only be its own.
func (s *subject) halfDone() bool {
	now, _ := s.partials(s.b)
	for c := range now {
		if c.Repo == s.citeOf("", 0).Repo && !slices.ContainsFunc(s.t.Landed().Chain(), func(x *tree.Commit) bool { return x.PR == c.PR }) {
			return true
		}
	}
	return false
}

// setBack is the landed change of state that last took a finished brief back to todo or in-progress.
func (s *subject) setBack() (back *fact.Event) {
	b := s.b
	if s.was != nil {
		b = s.was
	}
	finished := false
	for i := range b.Events {
		e := &b.Events[i]
		switch {
		case e.Kind != fact.KState || e.State == nil:
		case e.State.To.Rank() >= fact.Implemented.Rank():
			finished, back = true, nil
		case (e.State.To == fact.Todo || e.State.To == fact.InProgress) && (finished || e.State.From.Rank() >= fact.Implemented.Rank()):
			finished, back = false, e
		}
	}
	return back
}

// undelivered is the landed merges that name the brief and are not on record yet.
func (s *subject) undelivered() ([]merge, []Reason) {
	known := map[string]bool{}
	for i := range s.b.Events {
		if e := &s.b.Events[i]; e.Kind == fact.KDelivery && e.Delivery != nil && e.Basis != fact.Inferred {
			if !s.ownWork(e.Delivery.Repo) {
				known[e.Delivery.Merge] = true
				continue
			}
			if c := s.commitOf(e, e.Delivery.Merge); c != nil {
				known[c.Hash] = true
			} else if e.Delivery.Merge == "" {
				if m, _ := s.carried(e); m != nil {
					known[m.commit.Hash] = true
				}
			}
			if e.Delivery.PR != 0 {
				known["#"+strconv.Itoa(e.Delivery.PR)] = true
			}
		}
	}
	return s.tied(func(m merge) bool {
		if m.there != nil {
			return known[m.there.Hash] || s.counted(m)
		}
		return known[m.commit.Hash] || known["#"+strconv.Itoa(m.number)] || s.counted(m)
	})
}

// tied is the landed merges with work that name the brief, but for those to be passed over.
func (s *subject) tied(over func(merge) bool) ([]merge, []Reason) {
	known := map[string]bool{}
	partial, unsure := s.partials(s.b)
	partialsUnread := unsure != nil
	var out []merge
	try := func(c *tree.Commit) {
		if c == nil || known[c.Hash] || s.isLanded(c.Hash) != fact.Pass || !s.bringsWork(c) {
			return
		}
		known[c.Hash] = true
		m := s.mergeAt(c)
		own := s.citeOf("", m.number)
		if partial[own] || over(m) {
			return
		}
		tied := s.trailered(m)
		if s.shared(m) && !s.declared(own) {
			tied = fact.Unknown
		}
		switch tied {
		case fact.Fail:
			return
		case fact.Unknown:
			partialsUnread = false
			unsure = unknown("delivery-unproven", "operator", "a merge names this brief, but it names several, or the pull request was edited after the merge, or its edits were not read")
			return
		}
		out = append(out, m)
	}
	if s.t.Git == nil {
		return nil, nil
	}
	for _, id := range s.ids {
		for _, c := range s.t.Git.Delivered[id] {
			try(c)
		}
	}
	if s.t.Forge != nil {
		for _, pr := range s.t.Forge.PRs {
			if pr.Merge != "" && s.named(pr.Briefs) {
				try(s.commit(pr.Merge))
			}
		}
	}
	for _, c := range s.t.Git.Chain() {
		if c.PR != 0 && s.declared(s.citeOf("", c.PR)) {
			try(c)
		}
	}
	for i := range s.t.There {
		if m := s.mergeThere(&s.t.There[i]); s.tiedThere(m.there) && !partial[s.citeOf(m.there.Repo, m.number)] && !over(m) {
			out = append(out, m)
		}
	}
	slices.SortFunc(out, func(a, b merge) int { return a.at.Compare(b.at) })
	if len(out) == 0 && partialsUnread {
		unsure = nil // nothing landed, so an unreadable partial claim changes nothing
	}
	return out, unsure
}

// bringsWork: a merge that only touches the record is a verifier's, not a delivery.
func (g *Gate) bringsWork(c *tree.Commit) bool {
	commits, _ := g.introduced(c)
	return slices.ContainsFunc(commits, isWork)
}

// counted: a merge older than a converted state was already counted when that was written.
func (s *subject) counted(m merge) bool {
	e := s.state.Since
	if e == nil || e.Basis == fact.Recorded || s.state.Status.Rank() < fact.Implemented.Rank() {
		return false
	}
	at := e.At
	if e.DateOnly {
		at = at.Add(24 * time.Hour)
	}
	return !m.at.After(at)
}

// partials are the pull requests, here and elsewhere, that the brief itself calls partial deliveries.
func (s *subject) partials(b *tree.Brief) (map[tree.Cite]bool, []Reason) {
	out := map[tree.Cite]bool{}
	list, _ := b.Meta["delivery"].([]any)
	for _, x := range list {
		m, _ := x.(map[string]any)
		in, _ := m["in"].(string)
		covers, _ := m["covers"].(string)
		c, ok := s.cite(in)
		if !ok || covers != "full" && covers != "partial" {
			return nil, unknown("delivery-undecided", "author", "a delivery entry does not say which pull request it means or what it covers")
		}
		if covers == "partial" {
			out[c] = true
		}
	}
	return out, nil
}

// cite reads "repository#number", in lower case so that two of them compare.
func (s *subject) cite(in string) (tree.Cite, bool) {
	repo, num, ok := strings.Cut(in, "#")
	n, err := strconv.Atoi(num)
	if s.ownRepo(repo) {
		repo = s.t.Repo
	} else if a := s.registry().Aliases[repo]; a.Repo != "" {
		repo = a.Repo
	}
	return tree.Cite{Repo: strings.ToLower(repo), PR: n}, ok && err == nil
}

func (s *subject) citeOf(repo string, pr int) tree.Cite {
	if repo == "" {
		repo = s.t.Repo
	}
	return tree.Cite{Repo: strings.ToLower(repo), PR: pr}
}

// declared: the brief as it stands on main says that this pull request delivered all of it. That is
// one more way to say which merge to look at; what the change under judgement adds is not.
func (s *subject) declared(c tree.Cite) bool {
	b := s.b
	if s.t.Base != nil {
		b = s.was
	}
	return b != nil && slices.ContainsFunc(b.Delivers, func(d tree.Delivers) bool {
		at, ok := s.cite(d.In)
		return ok && at == c && d.Covers == "full"
	})
}

// Flip writes the next state of every brief that has earned one, and says what holds the
// others. A brief that has earned two moves both.
func Flip(t *tree.Tree, by fact.Actor) ([]fact.Event, []Skip) {
	g := New(t)
	next := map[fact.Status]fact.Status{fact.Implemented: fact.Verified, fact.Verified: fact.Done}
	var out []fact.Event
	var skips []Skip
	for _, b := range g.head.all {
		if b.Archived || b.Placeholder {
			continue
		}
		at := fact.Reduce(b.Checks, b.Events).Status
		for to := next[at]; to != ""; at, to = to, next[to] {
			// Decide, not judge: an identity shared by two briefs moves neither.
			if v := g.Decide(b.ID, to); v.Result != fact.Pass {
				skips = append(skips, Skip{b.ID, to, v})
				break
			}
			if to == fact.Done {
				out = append(out, g.evidence(b, by)...)
			}
			out = append(out, g.moved(b, at, to, by, "every requirement holds"))
		}
	}
	return out, skips
}

func (g *Gate) moved(b *tree.Brief, from, to fact.Status, by fact.Actor, why string) fact.Event {
	return fact.Event{V: 1, Kind: fact.KState, Brief: b.ID, At: g.t.Now.UTC(), By: by, Commit: g.main(), Basis: fact.Recorded,
		State: &fact.StateChange{To: to, From: from, Why: why}}
}

// evidence is the human approval that closed a brief, or else the reviews that did, as far as
// no event says so yet.
func (g *Gate) evidence(b *tree.Brief, by fact.Actor) []fact.Event {
	s := g.subject(b)
	p, _ := s.accepted(s.afterDelivery)
	if p == nil {
		return s.reviews()
	}
	a := fact.Approval{Repo: p.ref.repo, Issue: p.ref.issue, Comment: p.ref.comment, Scope: scopeDelivery, Verdict: fact.Pass, Closed: p.ref.comment == 0}
	if slices.ContainsFunc(b.Events, func(e fact.Event) bool { return e.Approval != nil && *e.Approval == a }) {
		return nil
	}
	return []fact.Event{{V: 1, Kind: fact.KApproval, Brief: b.ID, At: p.at.UTC(), By: by, Basis: fact.Recorded, Approval: &a}}
}

func (s *subject) reviews() (out []fact.Event) {
	for _, m := range s.work() {
		pr, r, _ := s.reviewOf(m)
		if r == nil {
			continue
		}
		e := fact.Event{V: 1, Kind: fact.KReview, Brief: s.b.ID, At: r.At.UTC(), By: r.Author, Commit: r.Commit, Basis: fact.Recorded,
			Approval: &fact.Approval{Repo: s.t.Repo, Issue: pr.Number, Scope: scopeReview, Verdict: fact.Pass}}
		if !slices.ContainsFunc(s.b.Events, func(o fact.Event) bool {
			return o.Kind == e.Kind && o.Commit == e.Commit && o.By.UID == e.By.UID && o.Approval != nil && *o.Approval == *e.Approval
		}) {
			out = append(out, e)
		}
	}
	return out
}

// forged judges an added review event by the forge: who committed the record does not matter,
// the review it tells of must be there.
func (s *subject) forged(e *fact.Event) []Reason {
	a := e.Approval
	if s.t.Forge == nil || s.t.Forge.PRs[a.Issue] == nil {
		return unknown("forge-unread", "operator", "the pull request was not read from the forge, so the review cannot be proven")
	}
	pr := s.t.Forge.PRs[a.Issue]
	if strings.EqualFold(a.Repo, s.t.Repo) && a.Verdict == fact.Pass && s.mayReview(e.By) &&
		slices.ContainsFunc(s.work(), func(m merge) bool { return m.commit != nil && m.commit.Hash == pr.Merge }) &&
		slices.ContainsFunc(pr.Reviews, func(r tree.Review) bool {
			return r.State == "APPROVED" && r.Author.UID == e.By.UID && r.Commit == e.Commit && r.At.Equal(e.At)
		}) {
		return s.outside(e.By)
	}
	if why, missing := s.t.Forge.Missing["reviews change "+strconv.Itoa(a.Issue)]; missing || !pr.BodyRead {
		return unknown("review-unproven", "operator", strings.TrimSuffix("the reviews of the pull request were not read: "+why, ": "))
	}
	return fail("review-unproven", "reviewer", "the forge has no such review of a delivery of this brief")
}
