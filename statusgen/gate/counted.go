package gate

import (
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Counted is a brief whose runs hold no pass that does not count.
type Counted struct {
	*tree.Brief
	// Doubt is why a pass that is still there proves nothing yet, by check: mostly that nobody read
	// the forge. It may be shown, and nothing may be decided by it.
	Doubt map[string][]Reason
	// Unshown: a person has to accept the work, none is known to have done so, and no check shows that
	// it made a difference. Nothing may build on it yet, whatever its state says. Nobody asked for that
	// before the conversion, and what passed then stands here too.
	Unshown bool
}

// Covered is a pass only when every check has one and nothing speaks against any of them; else the
// worst of what is known, with the checks that hold it back.
func (c Counted) Covered() (fact.Result, []string) {
	r, open := c.State.Covered(c.Checks)
	if r == fact.Pass && len(c.Doubt) > 0 {
		r = fact.Unknown
	}
	same := map[string][]string{}
	var why []string
	for _, x := range c.Checks {
		if d := c.Doubt[x.ID]; d != nil {
			about := strings.TrimPrefix(d[0].Detail, "check "+x.ID+": ")
			if same[about] == nil {
				why = append(why, about)
			}
			same[about] = append(same[about], x.ID)
		}
	}
	for _, about := range why {
		ids := same[about]
		if len(ids) == 1 {
			open = append(open, "check "+ids[0]+": "+about)
		} else {
			open = append(open, "checks "+strings.Join(ids, ", ")+": "+about)
		}
	}
	return r, open
}

// Counted is what anybody has to read who asks whether something passed. What stood before the
// conversion was judged then, and of a row in a table only who wrote it down is asked; every other pass
// is judged by the rule that the gate has.
func (g *Gate) Counted(b *tree.Brief) Counted {
	c := g.counted[b]
	if c == nil {
		c = &counting{}
		g.counted[b] = c
	}
	g.once(&c.mark, func() { c.is = g.count(b) })
	return c.is
}

type counting struct {
	mark
	is Counted
}

func (g *Gate) count(b *tree.Brief) Counted {
	s, seen := g.subject(b), *b
	seen.Events = nil
	for i := range b.Events {
		e := &b.Events[i]
		if e.Kind != fact.KRun || e.Run == nil {
			seen.Events = append(seen.Events, *e)
		} else if run := s.counts(e); run != nil {
			kept := *e
			kept.Run = run
			seen.Events = append(seen.Events, kept)
		}
	}
	seen.State = fact.Reduce(seen.Checks, seen.Events)
	c := Counted{Brief: &seen, Doubt: map[string][]Reason{}}
	for _, x := range b.Checks {
		e := seen.State.ByCheck[x.ID]
		if e == nil || seen.State.Result[x.ID].Result != fact.Pass {
			continue
		}
		var why []Reason
		if s.old(e) {
			why = s.fromBefore(e, "check "+x.ID+": ")
		} else {
			why, _ = s.found(x)
		}
		if len(why) > 0 {
			c.Doubt[x.ID] = why
		}
	}
	if at, since := b.State.Status, s.state.Since; s.flags.guarded() && (at == fact.Implemented || at == fact.Verified && (since == nil || !s.old(since))) {
		c.Unshown = !slices.ContainsFunc(b.Checks, func(x fact.Check) bool {
			e := seen.State.ByCheck[x.ID]
			return seen.State.Result[x.ID].Result == fact.Pass && c.Doubt[x.ID] == nil && (s.old(e) || s.fell(x, e))
		}) && s.signOff("needs-human") != nil
	}
	return c
}

// proofs are the runs that answer the checks, newest first: those whose pass counts, or waits for the forge.
func (s *subject) proofs() (out []*fact.Event) {
	for _, c := range s.b.Checks {
		if why, e := s.found(c); e != nil && !slices.Contains(out, e) && !slices.ContainsFunc(why, func(r Reason) bool { return !NeedsForge(r.Code) }) {
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(a, b *fact.Event) int { return b.At.Compare(a.At) })
	return out
}

// Closure answers whoever wants the proof itself: may the brief be verified, and did each of its
// checks pass. A state from before the conversion stands without a proof, and is none. Only a person's
// sign-off, or their word on one run, shown as the gate wants every approval shown, stands in for a
// pass; despite names what it was given in spite of.
func (g *Gate) Closure(b *tree.Brief) (v Verdict, despite []Reason) {
	v = g.Decide(b.ID, fact.Verified)
	if _, why := g.only(b.ID); why != nil {
		return v, nil
	}
	s := g.subject(b)
	open := s.unproven()
	if v.Result == fact.Pass && len(open) == 0 {
		if a := g.Alone(b); a != nil {
			despite = unknown("own-brief", "human", "nobody but "+a.Author+", who wrote the brief, verified it; "+a.Word)
		}
		return v, append(s.acceptedRuns(), despite...)
	}
	answers := s.covered(fact.Verified)
	rest := slices.DeleteFunc(slices.Clone(v.Reasons), func(r Reason) bool { return slices.Contains(answers, r) })
	if len(open) == 0 {
		open = answers
	}
	if s.state.Status != fact.Done {
		return verdict(append(rest, open...)), nil
	}
	why := append(rest, s.signOff("needs-human")...)
	if len(why) == 0 {
		return Verdict{Result: fact.Pass}, open
	}
	v = verdict(append(slices.Clone(why), open...))
	if verdict(why).Result == fact.Unknown {
		v.Result = fact.Unknown // the sign-off may be there
	}
	return v, nil
}

// acceptedRuns are the checks that a person took though they lack their proof, or did not run at all.
func (s *subject) acceptedRuns() (out []Reason) {
	for _, c := range s.b.Checks {
		if p := s.takenRun(c); p != nil && p.NotRun != "" {
			out = append(out, Reason{cards.NotRun, "check " + c.ID + " was accepted by a person, not run, because " + p.NotRun, "human", fact.Held})
		} else if p != nil {
			out = append(out, Reason{cards.Unproven, "check " + c.ID + " was accepted by a person, though nothing shows that it fails without the work", "human", fact.Unknown})
		}
	}
	return out
}

// unproven are the checks without a pass that counts, and why.
func (s *subject) unproven() (out []Reason) {
	if len(s.b.Checks) == 0 {
		return unknown("no-checks", "author", "the brief has no checks, so nothing shows that it works")
	}
	seen := s.Counted(s.b)
	for _, c := range s.b.Checks {
		r, ran := seen.State.Result[c.ID]
		about := "check " + c.ID
		switch why := seen.Doubt[c.ID]; {
		case why != nil:
			out = append(out, why...)
		case c.Waits != "":
			out = append(out, waits(c)...)
		case r.Result == fact.Pass || s.takenRun(c) != nil:
		case !ran && c.Class == "human":
			out = append(out, s.signOff(cards.Yours)...)
		case s.refusedPass(c) != nil:
			out = append(out, s.refusedPass(c)...)
		case !ran:
			if why := s.discounted(c); why != nil {
				out = append(out, why...)
				continue
			}
			out = append(out, held("check-not-run", "verifier", about+" has no run that counts and answers it as it reads now")...)
		default:
			why := Reason{"check-" + r.Result.String(), about + " last answered " + r.Result.String(), ownerOf(nil, r.Result), r.Result}
			if r.Result == fact.Unknown {
				why.Result = fact.Held // that nobody knows the answer is known
			}
			out = append(out, why)
		}
	}
	return slices.Concat(out, s.joined(), s.erased(nil))
}

// refusedPass is why the newest pass of the check does not count, if no other answer came after it.
func (s *subject) refusedPass(c fact.Check) []Reason {
	if why, e := s.found(c); len(why) > 0 && passes(e, c) {
		return why
	}
	return nil
}

// discounted is why a pass from before the conversion, or in a table, does not count.
func (s *subject) discounted(c fact.Check) []Reason {
	for _, e := range s.runs() {
		if s.old(e) && slices.ContainsFunc(e.Run.Checks, func(r fact.CheckResult) bool { return r.ID == c.ID && r.Hash == c.Hash() && r.Result == fact.Pass }) {
			return s.fromBefore(e, "check "+c.ID+": ")
		}
	}
	return nil
}

// counts is the run without the passes that are refused. One that waits for an answer stays, and so
// does one of a check that has changed since: both say what to do next. Nil: nothing is left of it.
func (s *subject) counts(e *fact.Event) *fact.Run {
	run := *e.Run
	run.Checks = slices.DeleteFunc(slices.Clone(e.Run.Checks), func(r fact.CheckResult) bool {
		if r.Result != fact.Pass {
			return false
		}
		if s.old(e) {
			return settled(s.fromBefore(e, ""))
		}
		i := slices.IndexFunc(s.b.Checks, func(c fact.Check) bool { return c.ID == r.ID })
		if i < 0 || s.b.Checks[i].Hash() != r.Hash {
			return settled(s.attested(e)) || s.wrote(e.By, false) == fact.Pass
		}
		why := s.credit(e, s.b.Checks[i], r)
		return s.b.Checks[i].Class == "human" || settled(why) && why[0].Code != "check-stale"
	})
	if len(run.Checks) == len(e.Run.Checks) && len(run.Checks) > 0 || run.Verdict != fact.Pass {
		return &run
	}
	if run.Verdict = fact.Unknown; len(run.Checks) == 0 && run.Blocker == nil {
		return nil
	}
	return &run
}

// old: it was there before the tool kept records, or the change under judgement.
func (s *subject) old(e *fact.Event) bool { return e.Basis != fact.Recorded && s.landedEvent(e) }

func settled(why []Reason) bool { return worse(verdict(why).Result, fact.Unknown) }
