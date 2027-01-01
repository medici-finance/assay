package gate

import (
	"cmp"
	"maps"
	"reflect"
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
	found := make([]struct {
		events []fact.Event
		skips  []Skip
	}, len(g.head.all))
	g.Each(len(found), func(g *Gate, i int) { found[i].events, found[i].skips = g.reconcile(g.head.all[i], by) })
	for _, f := range found {
		out, skips = append(out, f.events...), append(skips, f.skips...)
	}
	return out, skips
}

func (g *Gate) reconcile(b *tree.Brief, by fact.Actor) (out []fact.Event, skips []Skip) {
	s := g.subject(b)
	if b.Archived || b.Placeholder || s.state.Status == fact.Withdrawn || s.state.Status == fact.Done {
		return nil, nil
	}
	now := *b
	now.Events = slices.Clone(b.Events)
	merges, unsure := s.undelivered(false)
	for _, m := range merges {
		if m.there != nil {
			now.Events = append(now.Events, fact.Event{V: 1, Kind: fact.KDelivery, Brief: b.ID, At: m.at.UTC(), By: by, Basis: fact.Recorded,
				Delivery: &fact.Delivery{Repo: m.there.Repo, PR: m.number, Merge: m.there.Hash, Author: m.author()}})
			continue
		}
		d := fact.Delivery{Repo: g.t.Repo, PR: m.number, Merge: m.commit.Hash, Author: m.author()}
		now.Events = append(now.Events, fact.Event{V: 1, Kind: fact.KDelivery, Brief: b.ID, At: m.at.UTC(), By: by,
			Commit: m.commit.Hash, Basis: fact.Recorded, Delivery: &d})
	}
	if unsure != nil && (unsure[0].Code != "delivery-unknown" || !s.arrived()) { // one is on record already
		return nil, []Skip{{b.ID, fact.Implemented, verdict(unsure)}}
	}
	if s.state.Status.Rank() < fact.Implemented.Rank() && len(merges) == 0 && !s.arrived() {
		if why := s.onlyPages(); why != nil {
			skips = append(skips, Skip{b.ID, fact.Implemented, verdict(why)})
		}
	}
	if s.state.Status != fact.Blocked && s.state.Status.Rank() < fact.Implemented.Rank() && g.subject(&now).arrived() {
		// The delivery is a fact whether or not the brief may advance on it.
		if why := g.subject(&now).gone(); why != nil {
			skips = append(skips, Skip{b.ID, fact.Implemented, verdict(why)})
		} else if v := g.judge(&now, fact.Implemented); v.Result == fact.Pass {
			now.Events = append(now.Events, g.moved(b, s.state.Status, fact.Implemented, by, "delivered"))
		} else {
			skips = append(skips, Skip{b.ID, fact.Implemented, v})
		}
	}
	return now.Events[len(b.Events):], skips
}

// arrived: something was delivered, and not before the brief was reopened. A state recorded since
// was given with the delivery in view.
func (s *subject) arrived() bool { return len(s.arrivals()) > 0 }

func (s *subject) arrivals() (out []merge) {
	ms, _ := s.deliveries()
	e := s.state.Since
	for _, m := range ms {
		if s.finishes(m) == fact.Pass && (s.native() || !s.onlyTitled(m)) && (e == nil || e.Basis != fact.Recorded || m.at.After(e.At)) {
			out = append(out, m)
		}
	}
	return out
}

// gone: the delivery that counts was taken back, or nobody can tell. That is the newest one, for Handed
// too: an older or smaller one that still stands does not speak for it. A merge in another repository
// counts as standing, because its history is not here.
func (s *subject) gone() []Reason {
	m := s.newest(s.arrivals())
	if m == nil || m.commit == nil {
		return nil
	}
	since, err := s.t.SinceLanding(s.b, m.commit)
	switch {
	case err != nil:
		return unknown("delivery-unknown", "operator", "whether "+s.nameOf(*m)+" still stands is not known: "+err.Error())
	case since.Undone != "":
		return fail("receipt-stale", "worker", s.nameOf(*m)+", the newest delivery, was taken back. It counts again when a commit reverts that and puts all of the work back. Or land the work again in a merge with the brief's trailer, which then is the newest delivery")
	}
	return nil
}

// newest is the last of some merges that landed: of two commits the one that has the other in it, and
// else the later one.
func (s *subject) newest(ms []merge) (last *merge) {
	for i := range ms {
		m := &ms[i]
		switch {
		case last == nil:
		case m.commit != nil && last.commit != nil:
			if s.contains(m.commit.Hash, last.commit.Hash) != fact.Pass {
				continue
			}
		case !m.at.After(last.at):
			continue
		}
		last = m
	}
	return last
}

// Witness names the delivery that moves a brief to implemented, with what Reconcile found of it.
func Witness(t *tree.Tree, b *tree.Brief, found []fact.Event) string {
	now := *b
	now.Events = slices.Clone(b.Events)
	for _, e := range found {
		if e.Brief == b.ID && e.Kind == fact.KDelivery {
			now.Events = append(now.Events, e)
		}
	}
	s := New(t).subject(&now)
	m := s.newest(s.arrivals())
	if m == nil {
		return ""
	}
	at := ""
	if m.there != nil {
		at = m.there.Hash
	} else if m.commit != nil {
		at = m.commit.Hash
	}
	if m.number == 0 {
		return at + " @ " + at
	}
	return "#" + strconv.Itoa(m.number) + " @ " + at
}

// finishes: the merge holds work, the brief never called it a part, and nobody took the brief out
// of implemented after it. Whatever ties a merge to a brief says only where to look.
func (s *subject) finishes(m merge) fact.Result {
	whole := s.whole(m)
	if whole == fact.Fail {
		return whole
	}
	if got, _, _ := s.together(m); got != fact.Pass {
		return got
	}
	return whole
}

// together: the files of the merge can be the work that the brief asks for, or it is the last part of
// that work, whose earlier parts hold the rest. why says what is missing; away: one of those parts
// landed in another repository, where nobody looked whether it is still there.
func (s *subject) together(m merge) (got fact.Result, why string, away bool) {
	files, read := s.changes(m)
	if s.b.Finishable(files) {
		return fact.Pass, "", false
	} else if !read {
		return fact.Unknown, "not every file that it changes was read", false
	}
	repo, now := s.t.Repo, false
	if m.there != nil {
		repo = m.there.Repo
	} else if here := s.thisChange(); here != nil {
		now = here.commit == m.commit
	}
	open, unread := s.partials(s.b)
	if unread != nil {
		return fact.Unknown, unread[0].Detail, false
	}
	parts, unseen := false, ""
	if got = fact.Fail; !s.b.Declares(repo, files) {
		return got, "it changes only pages, and none that the brief names under files", false
	}
	for _, p := range s.landed() {
		at := s.citeOf("", p.number)
		if p.there != nil {
			at = s.citeOf(p.there.Repo, p.number)
		}
		if p.commit != nil && p.commit == m.commit || !open[at] && !saysPart(p) {
			continue
		}
		delete(open, at)
		parts = true
		if back := s.afterBack(p); back == fact.Fail {
			continue
		} else if back == fact.Unknown {
			return back, "whether " + s.nameOf(p) + " landed after the brief was taken back is not known", false
		}
		before := found(p.at.Before(m.at), true)
		if now {
			before = fact.Pass
		} else if p.commit != nil && m.commit != nil {
			before = s.contains(m.commit.Hash, p.commit.Hash)
		}
		if before != fact.Pass {
			return before, s.nameOf(p) + " is a part of the work, and it did not land before this", false
		}
		if away = away || p.commit == nil; p.commit != nil {
			since, err := s.t.SinceLanding(s.b, p.commit)
			if err != nil {
				return fact.Unknown, "whether " + s.nameOf(p) + " still stands is not known: " + err.Error(), false
			} else if since.Undone != "" {
				return fact.Fail, s.nameOf(p) + ", a part of the work, was taken back", false
			}
		}
		if brought, read := s.changes(p); len(brought) == 0 || !read {
			unseen = s.nameOf(p)
		} else if s.b.Finishable(brought) {
			got = fact.Pass
		}
	}
	switch {
	case len(open) > 0:
		at := slices.SortedFunc(maps.Keys(open), func(a, b tree.Cite) int { return cmp.Or(cmp.Compare(a.Repo, b.Repo), cmp.Compare(a.PR, b.PR)) })[0]
		return fact.Fail, "the brief calls " + at.Repo + "#" + strconv.Itoa(at.PR) + " a part of the work, and no landed change of that number names the brief", false
	case !parts:
		return got, "nothing calls an earlier change a part of the work", false
	case got == fact.Fail && unseen != "":
		return fact.Unknown, "what " + unseen + ", a part of the work, changes was not read", false
	case got == fact.Fail:
		return got, "no part of the work changes anything else", false
	}
	return got, "", away
}

// landed are the merges tied to the brief, and those on record for it, the parts of the work among them.
func (s *subject) landed() []merge {
	s.once(&s.landedRead, func() { s.landedAll = s.allLanded() })
	return s.landedAll
}

func (s *subject) allLanded() []merge {
	out, _, _ := s.namedBy(true, func(merge) bool { return false })
	for i := range s.b.Events {
		e := &s.b.Events[i]
		if e.Kind != fact.KDelivery || e.Delivery == nil || e.Basis == fact.Inferred {
			continue
		}
		m, _ := s.delivery(e)
		if m != nil && (m.commit != nil || m.there != nil) && !slices.ContainsFunc(out, func(p merge) bool {
			return p.commit != nil && p.commit == m.commit || p.there != nil && m.there != nil && p.there.Hash == m.there.Hash
		}) {
			out = append(out, *m)
		}
	}
	return out
}

// saysPart: its own title calls the merge a part of the work.
func saysPart(m merge) bool {
	subject := ""
	if m.there != nil {
		subject = m.there.Subject + "\n" + m.there.Pull
	} else if m.commit != nil {
		subject = m.commit.Subject + "\n" + m.commit.Pull
	}
	return strings.Contains(subject, "(partial)") || m.pr != nil && strings.Contains(m.pr.Title, "(partial)")
}

func (s *subject) whole(m merge) fact.Result {
	repo, work, whole := "", true, true
	switch here := s.thisChange(); {
	case m.there != nil:
		repo, work = m.there.Repo, m.there.Work
	case m.commit == nil:
		return fact.Unknown
	case here != nil && here.commit == m.commit:
		if s.halfDone() {
			return fact.Fail
		}
		return fact.Pass
	default:
		did := s.brings(m.commit)
		_, whole = did.Files()
		work = did.HoldsWork()
	}
	if !work {
		return found(false, whole)
	}
	if saysPart(m) {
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
		} else if m.number == 0 && m.commit != nil && slices.ContainsFunc(slices.Collect(maps.Keys(part)), func(c tree.Cite) bool { return c.Repo == s.citeOf("", 0).Repo }) {
			return fact.Unknown // it may be the part: a commit without a number does not say
		}
	}
	return s.afterBack(m)
}

// afterBack: the merge landed after the brief was last taken back, if it ever was.
func (s *subject) afterBack(m merge) fact.Result {
	e := s.setBack()
	if e == nil {
		return fact.Pass
	}
	back := s.commit(e.Commit)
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

// fits: the files that the merge changes can be the work that the brief asks for. whole: all of them
// were read.
func (s *subject) fits(m merge) (fits, whole bool) {
	files, whole := s.changes(m)
	return s.b.Finishable(files), whole
}

// changes are the files that the merge changes, in the repository where it landed.
func (s *subject) changes(m merge) (files []string, whole bool) {
	whole = true
	switch here := s.thisChange(); {
	case m.there != nil:
		files = m.there.Files
	case m.commit == nil:
	default:
		if here != nil && here.commit == m.commit {
			for _, c := range s.commitsHere() {
				own, read := c.Files()
				files, whole = append(files, own...), whole && read
			}
			return files, whole
		}
		return s.brings(m.commit).Files()
	}
	return files, whole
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

// undelivered is the landed merges that name the brief and are not on record yet, with or without
// those it calls a part.
func (s *subject) undelivered(parts bool) ([]merge, []Reason) {
	known := map[string]bool{}
	for i := range s.b.Events {
		if e := &s.b.Events[i]; e.Kind == fact.KDelivery && e.Delivery != nil && e.Basis != fact.Inferred {
			if !s.ownWork(e.Delivery.Repo) {
				known[e.Delivery.Merge] = true
				continue
			}
			if c := s.commit(e.Delivery.Merge); c != nil {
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
	out, unsure, _ := s.tied(parts, func(m merge) bool {
		if !parts {
			if got, _, _ := s.together(m); got != fact.Pass {
				return true
			}
		}
		if m.there != nil {
			return known[m.there.Hash] || s.counted(m)
		}
		return !parts && s.onlyTitled(m) || known[m.commit.Hash] || known["#"+strconv.Itoa(m.number)] || s.counted(m)
	})
	return out, unsure
}

// tied is the landed merges with work that name the brief, but for those to be passed over. unlisted
// says that the forge may know of more, which matters to who asks for everyone that wrote the work.
func (s *subject) tied(parts bool, over func(merge) bool) (out []merge, unsure, unlisted []Reason) {
	out, unsure, why := s.namedBy(parts, over)
	if why != "" && s.t.Forge.Asked("prs") {
		unlisted = unknown("delivery-unknown", "operator", "the merged pull requests were not read, and one may name this brief: "+why)
		if !slices.ContainsFunc(out, func(m merge) bool { return s.finishes(m) == fact.Pass }) { // else the history has answered
			return out, unlisted, unlisted
		}
	}
	return out, unsure, unlisted
}

// namedBy is tied without that. unread: why the merged pull requests were not all read.
func (s *subject) namedBy(parts bool, over func(merge) bool) (out []merge, unsure []Reason, unread string) {
	known := map[string]bool{}
	partial, unsure := s.partials(s.b)
	partialsUnread := unsure != nil
	if parts {
		partial = nil
	}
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
		if s.shared(m) && !s.declared(own) && !s.vouched(c.Hash) {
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
		return nil, nil, ""
	}
	for _, id := range s.ids {
		for _, c := range s.t.Git.Delivered[id] {
			try(c)
		}
	}
	prs, unread := s.t.Forge.ListPRs("prs")
	for _, pr := range prs {
		if pr.Merge != "" && s.named(pr.Briefs) {
			try(s.commit(pr.Merge))
		}
	}
	titled := map[*tree.Commit]bool{}
	for _, id := range append(slices.Clone(s.ids), fact.ID(s.b.UUID)) {
		maps.Copy(titled, s.titles()[titleKey(string(id))])
	}
	declares := slices.ContainsFunc(s.declaring().Delivers, func(d tree.Delivers) bool { return d.Covers == "full" })
	for _, c := range s.t.Git.Chain() {
		if s.vouched(c.Hash) || titled[c] && s.titled(c) || declares && c.PR != 0 && s.declared(s.citeOf("", c.PR)) { // a note says where to look, and no more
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
	return out, unsure, unread
}

// bringsWork: a merge that only touches the record is a verifier's, not a delivery.
func (g *Gate) bringsWork(c *tree.Commit) bool { return g.brings(c).IsWork() }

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
		covers = strings.ToLower(strings.TrimSpace(covers))
		c, ok := s.cite(in)
		if !ok || covers != "full" && covers != "partial" {
			return nil, unknown("delivery-undecided", "author", "a delivery entry does not say which pull request it means or what it covers")
		}
		if covers == "partial" {
			if !s.known(c.Repo) {
				return nil, unknown("delivery-undecided", "author", "a delivery entry calls "+in+" a part of the work, and the register here does not say which repository that is, so nobody can tell which merge is the part")
			}
			out[c] = true
		}
	}
	return out, nil
}

// known: it is this repository or one that the register names in full.
func (s *subject) known(repo string) bool {
	if repo == "" || strings.EqualFold(repo, s.t.Repo) {
		return repo != ""
	}
	for _, a := range s.registry().Aliases {
		if strings.EqualFold(a.Repo, repo) {
			return true
		}
	}
	return false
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

// declaring is the brief as it stands on main, or an empty one.
func (s *subject) declaring() *tree.Brief {
	b := s.b
	if s.t.Base != nil {
		b = s.was
	}
	return cmp.Or(b, &tree.Brief{})
}

// byTitle are the changes on the first-parent line by the brief that their title starts with.
func (g *Gate) byTitle() map[string]map[*tree.Commit]bool {
	out := map[string]map[*tree.Commit]bool{}
	if g.t.Git == nil {
		return out
	}
	for _, c := range g.t.Git.Chain() {
		if name, _ := g.local(string(c.Title)); c.Title != "" {
			k := titleKey(name)
			if out[k] == nil {
				out[k] = map[*tree.Commit]bool{}
			}
			out[k][c] = true
		}
	}
	return out
}

func titleKey(name string) string { return strings.ToLower(string(normID(fact.ID(name)))) }

// declared: the brief as it stands on main says that this pull request delivered all of it. That
// tells where to look, and what a merge that names several briefs held of this one; it ties nothing.
func (s *subject) declared(c tree.Cite) bool {
	return slices.ContainsFunc(s.declaring().Delivers, func(d tree.Delivers) bool {
		at, ok := s.cite(d.In)
		return ok && at == c && d.Covers == "full"
	})
}

var next = map[fact.Status]fact.Status{fact.Implemented: fact.Verified, fact.Verified: fact.Done}

// needsRun are the reasons that only another run of the checks takes away, or work on one.
var needsRun = []string{"check-stale", "check-not-run", "check-waits", "run-unplaced"}

// Hinges says whether the forge can still change the answer about a brief. In a change it can when
// the change touches the brief; otherwise it can until something else stops the brief's next state.
func (g *Gate) Hinges(b *tree.Brief) bool {
	if g.base != nil {
		was := g.before(b)
		if was == nil || slices.Contains(g.carried(), b) {
			return true
		}
		now, old := *b, *was
		now.Stream, old.Stream = nil, nil
		return !reflect.DeepEqual(now, old)
	}
	to := next[b.State.Status]
	return to == "" || !slices.ContainsFunc(g.Decide(b.ID, to).Reasons, func(r Reason) bool {
		return r.Result == fact.Fail || slices.Contains(needsRun, r.Code)
	})
}

// Flip writes the next state of every brief that has earned one, and says what holds the
// others. A brief that has earned two moves both.
func Flip(t *tree.Tree, by fact.Actor) ([]fact.Event, []Skip) {
	g := New(t)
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
			e := g.moved(b, at, to, by, "every requirement holds")
			if s := g.subject(b); to == fact.Verified {
				if is, author, runs, _ := s.ownPage(); len(runs) > 0 {
					e.State.Run = runs[0].FileName()
					if p, _, _ := s.acceptedOwn(author, runs); is == fact.Pass && p != nil {
						e.State.Why += "; " + byTheRecord + p.accepted()
					}
				}
			}
			out = append(out, e)
		}
	}
	return out, skips
}

// Signed is the part of Flip that a person's yes on the forge carries, and what is wrong with a
// closed card or an approval in words that carries nothing. The other moves wait for whoever says that work may close by itself.
func Signed(t *tree.Tree, by fact.Actor) ([]fact.Event, []Skip) {
	g := New(t)
	unsigned := func(id fact.ID) bool {
		s := g.subject(t.ByID[id])
		yes, _ := s.accepted(s.afterDelivery)
		return yes == nil
	}
	events, skips := Flip(t, by)
	return slices.DeleteFunc(events, func(e fact.Event) bool { return unsigned(e.Brief) }),
		slices.DeleteFunc(skips, func(skip Skip) bool {
			s := g.subject(t.ByID[skip.Brief])
			_, wrong := s.closed()
			_, said := s.approve(scopeDelivery, false, s.afterDelivery)
			return wrong == nil && unsigned(skip.Brief) && !slices.ContainsFunc(said, func(r Reason) bool { return r.Owner == "human" })
		})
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
	reviews, read := pr.Reviews.All()
	if strings.EqualFold(a.Repo, s.t.Repo) && a.Verdict == fact.Pass && s.mayReview(e.By) &&
		slices.ContainsFunc(s.work(), func(m merge) bool { return m.commit != nil && m.commit.Hash == pr.Merge }) &&
		slices.ContainsFunc(reviews, func(r tree.Review) bool {
			return r.State == "APPROVED" && r.Author.UID == e.By.UID && r.Commit == e.Commit && r.At.Equal(e.At)
		}) {
		return s.outside(e.By)
	}
	if why, missing := s.t.Forge.Missing["reviews change "+strconv.Itoa(a.Issue)]; missing || !read || !pr.BodyRead {
		return unknown("review-unproven", "operator", strings.TrimSuffix("the reviews of the pull request were not read: "+why, ": "))
	}
	return fail("review-unproven", "reviewer", "the forge has no such review of a delivery of this brief")
}
