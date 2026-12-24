package gate

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

func question(c fact.Check) fact.Check { return c.Question() }

// ChecksDigest is fact's, by its name of old.
func ChecksDigest(cs []fact.Check) string { return fact.ChecksDigest(cs) }

// covered: each check is answered by its latest answer, and only a creditable pass is one.
func (s *subject) covered(fact.Status) []Reason {
	if len(s.b.Checks) == 0 {
		return unknown("no-checks", "author", "the brief has no checks, so nothing shows that it works")
	}
	var out []Reason
	seen := map[string]bool{}
	for _, c := range s.b.Checks {
		if seen[c.ID] {
			return fail("ambiguous", "author", "two checks share the id "+c.ID)
		}
		seen[c.ID] = true
		out = append(out, s.answer(c)...)
	}
	return out
}

// answer reads the runs newest first. A result that is not a pass settles the question
// whoever recorded it; a pass that cannot be credited is passed over, never counted. A run
// that failed as a whole without saying where has answered every check.
func (s *subject) answer(c fact.Check) []Reason {
	runs := s.runs()
	why := s.latest(c, runs)
	if len(why) == 0 || c.Class == "human" {
		return why
	}
	if b := s.blocker(c, runs); b != nil {
		return append([]Reason{{"blocked", "check " + c.ID + " is blocked: " + cmp.Or(b.Ref, b.Kind), ownerOf(b, why[0].Result), why[0].Result}}, why...)
	}
	return why
}

// blocker is the newest one that stopped the check, if no pass that counts came after it. A run
// that names a blocker for some of its checks says nothing of the others.
func (s *subject) blocker(c fact.Check, runs []*fact.Event) *fact.Blocker {
	for _, e := range runs {
		own := slices.ContainsFunc(e.Run.Checks, func(r fact.CheckResult) bool { return r.Blocker != nil })
		if unexplained(e.Run) && e.Run.Blocker != nil {
			return e.Run.Blocker
		}
		for _, r := range e.Run.Checks {
			switch {
			case r.ID != c.ID:
			case r.Blocker != nil:
				return r.Blocker
			case r.Result != fact.Pass && !own && e.Run.Blocker != nil:
				return e.Run.Blocker
			case r.Result == fact.Pass && r.Hash == c.Hash() && len(s.credit(e, c, r)) == 0:
				return nil
			}
		}
	}
	return nil
}

func (s *subject) runs() (runs []*fact.Event) {
	for i := range s.b.Events {
		if e := &s.b.Events[i]; e.Kind == fact.KRun && e.Run != nil {
			runs = append(runs, e)
		}
	}
	slices.SortStableFunc(runs, func(a, b *fact.Event) int { return a.At.Compare(b.At) })
	slices.Reverse(runs)
	return runs
}

func (s *subject) latest(c fact.Check, runs []*fact.Event) []Reason {
	want, stale := c.Hash(), false
	var why []Reason
	settled := func(e *fact.Event, res fact.Result) []Reason {
		if why != nil && why[0].Result == fact.Unknown {
			return why // whether the newer pass stands is not known, so the older answer may be out of date
		}
		return []Reason{{"check-" + res.String(), "check " + c.ID + " last answered " + res.String(), ownerOf(nil, res), res}}
	}
	for _, e := range runs {
		if unexplained(e.Run) {
			return settled(e, e.Run.Verdict)
		}
		for _, r := range e.Run.Checks {
			switch {
			case r.ID != c.ID:
			case r.Hash != want:
				stale = true
			case c.Class == "human" && r.Result != fact.Pass && r.Result != fact.Fail:
				// It waits for a human, as every run says of it; the approval below ends that.
			case r.Result != fact.Pass:
				return settled(e, r.Result)
			case c.Class == "human":
				// Software cannot answer for a human; the approval below can.
			default:
				bad := s.credit(e, c, r)
				if len(bad) == 0 {
					return nil
				}
				if why == nil {
					why = bad
				}
			}
		}
	}
	switch {
	case c.Class == "human":
		return s.needHuman(scopeDelivery, "needs-human", s.afterDelivery)
	case why != nil:
		return why
	case stale:
		return unknown("check-stale", "verifier", "check "+c.ID+" was only run as it stood before it changed; run it again")
	}
	return unknown("check-not-run", "verifier", "check "+c.ID+" has not been run")
}

// unexplained: the run did not pass, and none of its rows says why.
func unexplained(r *fact.Run) bool {
	return r.Verdict != fact.Pass && !slices.ContainsFunc(r.Checks, func(o fact.CheckResult) bool { return o.Result != fact.Pass })
}

// amendments are the check changes from before the conversion that nobody can be shown to have approved.
func (s *subject) amendments() (out []Reason) {
	for i := range s.b.Events {
		if e := &s.b.Events[i]; e.Kind == fact.KCheckChange && e.Change != nil && e.Basis != fact.Recorded && s.landedEvent(e) {
			out = append(out, s.amended(e)...)
		}
	}
	return out
}

func ownerOf(b *fact.Blocker, res fact.Result) string {
	if b != nil {
		switch b.Kind {
		case "check-definition":
			return "author"
		case "environment":
			return "operator"
		case "human-action":
			return "human"
		}
	}
	if res == fact.Fail {
		return "implementer"
	}
	return "verifier"
}

// credit is everything that must hold for one passing answer to count.
func (s *subject) credit(e *fact.Event, c fact.Check, r fact.CheckResult) []Reason {
	about := "check " + c.ID + ": "
	converted := e.Basis != fact.Recorded
	if converted {
		if !s.landedEvent(e) {
			if s.native() {
				return fail("basis-not-on-base", "verifier", about+"a converted run cannot be added by a change")
			}
			if why := s.addedBy(e, about); why != nil {
				return why
			}
		}
	} else if why := s.attested(e); why != nil {
		return why
	}
	if e.At.After(s.t.Now) {
		return fail("future-event", "verifier", about+"the run is dated in the future")
	}
	// Where a person signs in the end, a run may say that it waits for one and still have passed.
	if b := e.Run.Blocker; r.Blocker != nil || b != nil && !(b.Kind == "human-action" && s.flags.guarded()) && !slices.ContainsFunc(e.Run.Checks, func(o fact.CheckResult) bool { return o.Result != fact.Pass }) {
		return unknown("run-contradicts", "verifier", about+"the run names something that blocked it, and calls itself a pass")
	}
	if r.Output == "" && c.Run != "" {
		return unknown("no-witness", "verifier", about+"the pass is stated without the output of a run")
	}
	if why := s.strongEnough(e, about); why != nil {
		return why
	}
	run := s.commitOf(e, e.Commit)
	if run == nil {
		return unknown("run-unplaced", "verifier", about+"the run names no commit in the history that was read")
	}
	if got := s.isLanded(run.Hash); got != fact.Pass {
		return []Reason{{"not-landed", about + "the run was not on landed code", "verifier", got}}
	}
	ms := s.work()
	if len(ms) == 0 {
		return unknown("delivery-unknown", "implementer", about+"no delivery is on record, so the run cannot be shown to include it")
	}
	for _, m := range ms {
		if m.commit == nil {
			return unknown("delivery-unknown", "implementer", about+"a delivery names no commit that was read, so the run cannot be shown to include it"+m.doubt(s.b))
		}
		if got := s.contains(run.Hash, m.commit.Hash); got != fact.Pass {
			return []Reason{{"wrong-code", about + "the run was on code without the latest delivery" + m.doubt(s.b), "verifier", got}}
		}
	}
	for i := range s.b.Events {
		ch := &s.b.Events[i]
		if ch.Kind != fact.KCheckChange || ch.Change == nil || ch.Change.Check != c.ID && ch.Change.Check != "" {
			continue
		}
		by := s.landedBy(ch)
		if ch.Basis != fact.Recorded {
			by = s.commitOf(ch, ch.Commit) // its file came later, with the conversion
		}
		if by == nil {
			return unknown("check-stale", "verifier", about+"it is not known when the check was changed")
		}
		if got := s.contains(run.Hash, by.Hash); got != fact.Pass {
			return []Reason{{"check-stale", about + "the run is older than the last change to the check", "verifier", got}}
		}
	}
	switch s.wrote(e.By, converted) {
	case fact.Pass:
		return fail("own-work", "verifier", about+"the run is by someone who wrote the delivery")
	case fact.Unknown:
		return unknown("actor-unknown", "verifier", about+"it cannot be shown that the runner did not write the delivery")
	}
	if !converted && s.stranger(e.By) {
		return unknown("actor-unknown", "operator", about+"the roster does not know "+e.By.Login+", who may be another account of whoever wrote the delivery; add it to the roster")
	}
	if s.flags.failsFirst(c) && r.Base != fact.Fail {
		if r.Base == fact.Pass {
			return fail("proves-nothing", "author", about+"it also passes without the delivery")
		}
		return unknown("not-fail-first", "verifier", about+"a risk-bearing check must be shown to fail without the delivery")
	}
	return nil
}

// addedBy judges a run that a change writes into a store that is not converted. The table has no
// proof of who ran it, so everyone who touched the file in this change must be a stranger to the work.
func (s *subject) addedBy(e *fact.Event, about string) []Reason {
	n := 0
	for _, c := range s.commitsHere() {
		if !slices.Contains(c.Files, e.Src) {
			continue
		}
		n++
		switch s.wrote(c.Author, false) {
		case fact.Pass:
			return fail("own-work", "verifier", about+"the run was written down by someone who wrote the delivery")
		case fact.Unknown:
			return unknown("actor-unknown", "verifier", about+"it cannot be shown that whoever wrote the run down did not write the delivery")
		}
	}
	if n == 0 {
		return unknown("event-unlanded", "operator", about+"no commit of this change carries the run")
	}
	return nil
}

// strongEnough: a guarded brief is verified by a strong runner or by a mapped human. Records
// from before the conversion that state no tier are kept as they were.
func (s *subject) strongEnough(e *fact.Event, about string) []Reason {
	if !s.flags.guarded() || e.Run.Tier == "strong" || e.Basis != fact.Recorded && e.Run.Tier == "" {
		return nil
	}
	for _, h := range s.people.Humans {
		if h.UID != 0 && h.UID == e.By.UID && e.By.Kind == "human" && e.By.For == "" {
			return nil
		}
	}
	if e.Run.Tier == "" || e.Run.Tier == "unknown" {
		return unknown("tier-unknown", "verifier", about+"the run does not say how strong its runner was; a guarded brief needs a strong one")
	}
	return fail("weak-tier", "verifier", about+"the runner was "+e.Run.Tier+"; a guarded brief needs a strong one")
}

// FailsFirst: a check that guards a risk must have been seen to fail without the delivery.
func FailsFirst(b *tree.Brief, c fact.Check) bool { return flagsOf(b).failsFirst(c) }

// NeedsStrong: the runs of this brief count only from a strong runner, or from a person on the roster.
func NeedsStrong(b *tree.Brief) bool { return flagsOf(b).guarded() }

// DeliveredBy is the commit a run has to include, and whose first parent is the code without the
// delivery: the latest landed delivery that is known. nil when none is.
func DeliveredBy(t *tree.Tree, id fact.ID) *tree.Commit {
	g := New(t)
	var last *tree.Commit
	for _, c := range g.deliveredBy(id) {
		if last == nil || g.contains(c.Hash, last.Hash) == fact.Pass {
			last = c
		}
	}
	return last
}

func (g *Gate) deliveredBy(id fact.ID) (out []*tree.Commit) {
	recs := g.head.byID[normID(id)]
	if len(recs) != 1 {
		return nil
	}
	for _, m := range g.subject(recs[0]).work() {
		if m.commit != nil && g.isLanded(m.commit.Hash) == fact.Pass {
			out = append(out, m.commit)
		}
	}
	return out
}

// Deliveries is the briefs each merged pull request delivered. One that only names a brief is not there.
func Deliveries(t *tree.Tree) map[int][]fact.ID {
	g, out := New(t), map[int][]fact.ID{}
	for _, b := range g.head.all {
		for _, c := range g.deliveredBy(b.ID) {
			if c.PR > 0 && !slices.Contains(out[c.PR], b.ID) {
				out[c.PR] = append(out[c.PR], b.ID)
			}
		}
	}
	return out
}

func (f flags) failsFirst(c fact.Check) bool {
	return f.risk.Any() || slices.ContainsFunc(c.Tags, func(t string) bool {
		return slices.Contains([]string{"risk-bearing", "live", "mutating", "end-to-end"}, t)
	})
}

// isDelivered: once the work landed, was reported to have, or was ever called finished, its
// checks are fixed. A report that proves nothing is still reason enough to be careful.
func (g *Gate) isDelivered(b *tree.Brief) bool {
	for _, e := range b.Events {
		if e.Kind == fact.KDelivery || e.Kind == fact.KState && e.State != nil && e.State.To.Rank() >= fact.Implemented.Rank() {
			return true
		}
	}
	if b.State.Status.Rank() >= fact.Implemented.Rank() {
		return true
	}
	for _, t := range []*tree.Tree{g.t, g.t.Base} {
		if t == nil || t.Git == nil {
			continue
		}
		for _, c := range t.Git.Delivered[b.ID] {
			if cs, whole := g.introduced(c); g.isLanded(c.Hash) != fact.Fail && (!whole || slices.ContainsFunc(cs, isWork)) {
				return true
			}
		}
	}
	return false
}

// edits lists how the checks differ from what they were.
func edits(was, now []fact.Check) []fact.CheckChange {
	var out []fact.CheckChange
	find := func(cs []fact.Check, id string) *fact.Check {
		if i := slices.IndexFunc(cs, func(c fact.Check) bool { return c.ID == id }); i >= 0 {
			return &cs[i]
		}
		return nil
	}
	for _, c := range now {
		if o := find(was, c.ID); o == nil {
			out = append(out, fact.CheckChange{Check: c.ID, New: c.Hash()})
		} else if canon(question(*o)) != canon(question(c)) {
			out = append(out, fact.CheckChange{Check: c.ID, Old: o.Hash(), New: c.Hash()})
		}
	}
	for _, o := range was {
		if find(now, o.ID) == nil {
			out = append(out, fact.CheckChange{Check: o.ID, Old: o.Hash()})
		}
	}
	return out
}

// checksHeld: after delivery a check changes only on the record, and with the approval of
// somebody who neither made the change nor wrote the delivery.
func (s *subject) checksHeld(fact.Status) []Reason {
	return append(s.amendments(), s.editsHeld()...)
}

// editsHeld judges the edits of the change itself, and the recorded ones before it.
func (s *subject) editsHeld() []Reason {
	var diff []fact.CheckChange
	if s.was != nil && s.isDelivered(s.was) {
		diff = edits(s.was.Checks, s.b.Checks)
	}
	var out []Reason
	recorded := false
	var changers []fact.Actor
	for i := range s.b.Events {
		e := &s.b.Events[i]
		if e.Kind != fact.KCheckChange || e.Change == nil || e.Basis != fact.Recorded && s.landedEvent(e) {
			continue
		}
		recorded = true
		out = append(out, s.attested(e)...)
		changers = append(changers, e.By)
	}
	for _, d := range diff {
		if !slices.ContainsFunc(s.b.Events, func(e fact.Event) bool {
			return e.Kind == fact.KCheckChange && e.Change != nil && e.Change.Check == d.Check && e.Change.Old == d.Old && e.Change.New == d.New && !s.landedEvent(&e)
		}) {
			out = append(out, fail("check-edited", "author", "check "+d.Check+" changed after delivery without a check-change record")...)
		}
	}
	if !recorded && len(diff) == 0 {
		return nil
	}
	if s.t.Git != nil && len(diff) > 0 {
		if c := s.t.Git.Touched[s.b.Path]; c != nil {
			changers = append(changers, c.Author)
		}
	}
	bound := ChecksDigest(s.b.Checks)
	p, why := s.approve(scopeCheckChange, !s.flags.guarded(), func(p proven) []Reason {
		if p.bound != bound {
			return fail("approval-elsewhere", "reviewer", "the approval is for a different list of checks; the current one is "+bound)
		}
		for _, a := range changers {
			switch p.by.Same(a) {
			case fact.Pass:
				return fail("own-approval", "reviewer", "whoever changes a check cannot approve the change")
			case fact.Unknown:
				return unknown("actor-unknown", "reviewer", "it cannot be shown that the approver did not make the change")
			}
		}
		return s.outside(p.by)
	})
	switch {
	case p != nil:
	case len(why) > 0:
		out = append(out, why...)
	case s.t.Forge == nil:
		out = append(out, unknown("forge-unread", "operator", "the forge was not read, so the approval of a check change cannot be proven")...)
	default:
		out = append(out, held("needs-second", "reviewer", "a second identity must comment \"approve "+string(s.b.ID)+" check-change "+bound+"\"")...)
	}
	return out
}

// reviewed: every delivery was approved at the exact commit that merged, by a reviewer who
// did not write it. A human's approval of the delivery is a review too.
func (s *subject) reviewed(fact.Status) []Reason {
	if p, _ := s.accepted(s.afterDelivery); p != nil {
		return nil
	}
	ms := s.work()
	if len(ms) == 0 {
		return unknown("review-unproven", "implementer", "no delivery is on record, so there is nothing a review could cover")
	}
	if s.t.Forge == nil {
		return unknown("forge-unread", "operator", "the forge was not read, so no review can be proven")
	}
	var out []Reason
	for _, m := range ms {
		_, _, why := s.reviewOf(m)
		out = append(out, why...)
	}
	return out
}

// reviewOf is the review that covers a delivery, with its pull request.
func (s *subject) reviewOf(m merge) (*tree.PR, *tree.Review, []Reason) {
	pr := m.pr
	if pr == nil {
		if pr = s.t.Forge.PRs[m.number]; pr == nil {
			return pr, nil, unknown("review-unproven", "operator", "the pull request of a delivery was not read from the forge"+m.doubt(s.b))
		}
		if m.commit == nil || pr.Merge != m.commit.Hash {
			return pr, nil, unknown("review-unproven", "operator", "the delivery cannot be tied to the merge of its pull request"+m.doubt(s.b))
		}
	}
	if pr.HeadSHA == "" {
		return pr, nil, unknown("review-unproven", "operator", "the forge did not say which commit was merged")
	}
	if why, missing := s.t.Forge.Missing["reviews change "+strconv.Itoa(pr.Number)]; missing || !pr.BodyRead {
		return pr, nil, unknown("review-unproven", "operator", "the reviews of the pull request were not read"+m.doubt(s.b)+strings.TrimSuffix(": "+why, ": "))
	}
	last := map[int64]tree.Review{}
	stale := false
	for _, r := range pr.Reviews {
		if r.State != "APPROVED" && r.State != "CHANGES_REQUESTED" && r.State != "DISMISSED" || !s.mayReview(r.Author) {
			continue
		}
		last[r.Author.UID] = r
	}
	var best *tree.Review
	for _, r := range last {
		switch {
		case r.State == "CHANGES_REQUESTED":
			return pr, nil, fail("changes-requested", "implementer", r.Author.Login+" asked for changes and has not approved since")
		case r.State != "APPROVED":
		case !strings.EqualFold(r.Commit, pr.HeadSHA):
			stale = true
		case s.wrote(r.Author, false) == fact.Fail:
			if best == nil || r.At.After(best.At) || r.At.Equal(best.At) && r.Author.UID < best.Author.UID {
				best = &r
			}
		}
	}
	switch {
	case best != nil:
		return pr, best, nil
	case stale:
		return pr, nil, fail("review-stale", "reviewer", "the approval is for an earlier commit than the one that merged")
	}
	return pr, nil, held("needs-review", "reviewer", "no independent reviewer approved the delivery at the commit that merged")
}

// stranger: there is a roster, and the account is not on it.
func (g *Gate) stranger(a fact.Actor) bool {
	p := g.people
	known := slices.Concat(p.Trusted, []fact.Actor{p.Bless}, slices.Collect(maps.Values(p.Humans)), slices.Collect(maps.Values(p.Bots)),
		slices.Collect(maps.Values(p.Former)), slices.Collect(maps.Values(p.Authors)))
	known = slices.DeleteFunc(known, func(k fact.Actor) bool { return k.UID == 0 && k.Login == "" })
	return len(known) > 0 && !slices.ContainsFunc(known, func(k fact.Actor) bool { return k.Same(a) == fact.Pass })
}

func (g *Gate) mayReview(a fact.Actor) bool {
	if a.UID == 0 {
		return false
	}
	if g.people.Bots["reviewer"].UID == a.UID {
		return true
	}
	for _, h := range g.people.Humans {
		if h.UID == a.UID {
			return true
		}
	}
	return false
}
