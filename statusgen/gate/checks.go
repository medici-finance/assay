package gate

import (
	"cmp"
	"errors"
	"maps"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/deskcore/trust"
	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/legacy"
	"github.com/medici-finance/assay/statusgen/needs"
	"github.com/medici-finance/assay/statusgen/tree"
)

func question(c fact.Check) fact.Check { return c.Question() }

// ChecksDigest is fact's, by its name of old.
func ChecksDigest(cs []fact.Check) string { return fact.ChecksDigest(cs) }

// covered: each check is answered by its latest answer, and only a creditable pass is one.
// semantic: S-evidence-coverage
func (s *subject) covered(fact.Status) []Reason {
	if len(s.b.Checks) == 0 {
		return unknown("no-checks", "author", "the brief has no checks, so nothing shows that it works")
	}
	var out []Reason
	for _, c := range s.b.Checks {
		if why := s.twice(c); why != nil {
			return why
		}
		out = append(out, s.answer(c)...)
	}
	return slices.Concat(out, s.unshown(), s.joined())
}

// joined: that each part passes alone says nothing about the whole. Where the paths of a work pattern
// join, one of the checks has to be of the whole flow.
func (s *subject) joined() (out []Reason) {
	for _, id := range slices.Sorted(maps.Keys(s.Bound)) {
		at := s.Bound[id]
		switch {
		case !slices.ContainsFunc(s.ids, func(own fact.ID) bool { return normID(own) == normID(id) }):
		case at.ID == "" || at.Join == "":
			out = append(out, unknown("node-unread", "operator", "the brief is part of a work pattern, and at which node is not known")...)
		case at.ID == at.Join && !slices.ContainsFunc(s.b.Checks, func(c fact.Check) bool { return slices.Contains(c.Tags, "flow") }):
			out = append(out, held("integration-check", "author", "the paths of a work pattern join at "+at.ID+", and no check has the tag flow: add one of the whole flow")...)
		}
	}
	return out
}

func (s *subject) twice(c fact.Check) []Reason {
	n := 0
	for _, x := range s.b.Checks {
		n += btoi(x.ID == c.ID)
	}
	if n < 2 {
		return nil
	}
	return fail("ambiguous", "author", "two checks share the id "+c.ID)
}

// Answers is what covered finds for each check, as the sign-off card shows it. What only a person
// can say stays open there: the approval that the card asks for says it.
func (g *Gate) Answers(b *tree.Brief) []cards.Answer {
	s := g.subject(b)
	out := []cards.Answer{}
	for _, c := range b.Checks {
		why, e := s.found(c)
		if same := s.twice(c); same != nil {
			why, e = same, nil
		}
		a := cards.Answer{ID: c.ID, Code: cards.Passed}
		if e != nil {
			a.At, a.Commit = e.At.UTC(), e.Commit
		}
		if len(why) > 0 {
			a.Unread = !slices.ContainsFunc(why, func(r Reason) bool { return !NeedsForge(r.Code) })
			a.Code, a.Failed = why[0].Code, why[0].Code == "check-fail" || why[0].Code == "blocked" && why[0].Result == fact.Fail
			if e := s.failedLast(c); e != nil && why[0].Result == fact.Fail {
				a.Failed, a.At, a.Commit = true, e.At.UTC(), e.Commit
			}
			about, _ := strings.CutPrefix(why[0].Detail, "check "+c.ID)
			a.Why = strings.TrimLeft(about, ": ")
		} else {
			a.Fell = s.fell(c, e)
			if p := s.takenRun(c); p != nil {
				a.Code, a.By, a.Why = cards.Unproven, p.By, "nothing shows that it fails without the work"
				if p.NotRun != "" {
					a.Code, a.Why = cards.NotRun, p.NotRun
				}
			}
		}
		out = append(out, a)
	}
	return out
}

// failedLast is the run in which the check failed, if every run since only passed it. The caller knows that
// none of those counts, and whoever reads the card has to see the failure all the same. A failure of the
// check in other words is one where something blocked it.
func (s *subject) failedLast(c fact.Check) *fact.Event {
	for _, e := range s.runs() {
		if unexplained(e.Run) {
			if e.Run.Verdict == fact.Fail {
				return e
			}
			return nil
		}
		for _, r := range e.Run.Checks {
			switch {
			case r.ID != c.ID || r.Hash != c.Hash() && r.Blocker == nil && e.Run.Blocker == nil:
			case r.Result == fact.Fail:
				return e
			case r.Result != fact.Pass:
				return nil
			}
		}
	}
	return nil
}

func (s *subject) answer(c fact.Check) []Reason {
	why, _ := s.found(c)
	if len(why) > 0 && why[0].Code == cards.Yours {
		return s.signOff(cards.Yours)
	}
	return why
}

// found reads the runs newest first, and gives the one that decides. A result that is not a pass
// settles the question whoever recorded it; a pass that cannot be credited is passed over, never
// counted. A run that failed as a whole without saying where has answered every check.
func (s *subject) found(c fact.Check) ([]Reason, *fact.Event) {
	k := strings.Join([]string{c.ID, c.Hash(), c.Class, c.Waits, c.Text}, "\x00")
	f := s.outcomes[k]
	if f == nil {
		if f = new(outcome); s.outcomes == nil {
			s.outcomes = map[string]*outcome{}
		}
		s.outcomes[k] = f
	}
	s.once(&f.mark, func() { f.why, f.run = s.outcome(c) })
	return slices.Clone(f.why), f.run
}

func (s *subject) outcome(c fact.Check) ([]Reason, *fact.Event) {
	runs := s.runs()
	why, e := s.latest(c, runs)
	if len(why) == 0 || c.Class == "human" || c.Waits != "" {
		return why, e
	}
	if b, at := s.blocker(c, runs); b != nil {
		by := cmp.Or(b.Ref, b.Kind, "the run does not say by what")
		if passes(e, c) && slices.Index(runs, at) > slices.Index(runs, e) {
			return after(why, "before that run it was blocked: "+by, why[0].Result), e
		}
		return append([]Reason{{"blocked", "check " + c.ID + " is blocked: " + by, ownerOf(b, why[0].Result), why[0].Result}}, why...), e
	}
	return why, e
}

// after adds what an older run said to why the newest pass does not count. That pass is what has to be
// mended, and the brief stands no better for it than it did before.
func after(why []Reason, older string, res fact.Result) []Reason {
	why = slices.Clone(why)
	why[0].Detail += "; " + older
	if worse(res, why[0].Result) {
		why[0].Result = res
	}
	return why
}

// passes: the run calls the check, as it reads now, passed, and did not fail as a whole.
func passes(e *fact.Event, c fact.Check) bool {
	return e != nil && !unexplained(e.Run) && slices.ContainsFunc(e.Run.Checks, func(r fact.CheckResult) bool {
		return r.ID == c.ID && r.Hash == c.Hash() && r.Result == fact.Pass
	})
}

// blocker is the newest one that stopped the check, if no pass that counts, or may, came after it. A run
// that names a blocker for some of its checks says nothing of the others.
func (s *subject) blocker(c fact.Check, runs []*fact.Event) (*fact.Blocker, *fact.Event) {
	for _, e := range runs {
		own := slices.ContainsFunc(e.Run.Checks, func(r fact.CheckResult) bool { return r.Blocker != nil })
		if unexplained(e.Run) && e.Run.Blocker != nil {
			return e.Run.Blocker, e
		}
		for _, r := range e.Run.Checks {
			switch {
			case r.ID != c.ID:
			case r.Blocker != nil:
				return r.Blocker, e
			case r.Result != fact.Pass && !own && e.Run.Blocker != nil:
				return e.Run.Blocker, e
			case r.Result == fact.Pass && r.Hash == c.Hash() && !slices.ContainsFunc(s.credit(e, c, r), func(w Reason) bool { return !NeedsForge(w.Code) }):
				return nil, nil // where only the forge can tell whether the pass counts, the forge is what is missing
			}
		}
	}
	return nil, nil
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

func (s *subject) latest(c fact.Check, runs []*fact.Event) ([]Reason, *fact.Event) {
	if c.Waits != "" {
		return waits(c), nil
	}
	want, stale := c.Hash(), false
	var why, newer []Reason
	var by, newerBy *fact.Event
	last := func(res fact.Result) []Reason {
		return []Reason{{"check-" + res.String(), "check " + c.ID + " last answered " + res.String(), ownerOf(nil, res), res}}
	}
	settled := func(e *fact.Event, res fact.Result) ([]Reason, *fact.Event) {
		if why == nil {
			return last(res), e
		} else if why[0].Result == fact.Unknown {
			return why, by // whether the newer pass stands is not known, so the older answer may be out of date
		}
		return after(why, "the answer before that run was "+res.String(), res), by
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
				res, by := settled(e, r.Result)
				if s.byPerson(e, c, r) && !s.failedBefore(c, runs) {
					if newer != nil {
						return newer, newerBy
					} else if bad := s.credit(e, c, r); len(bad) == 0 {
						return nil, e
					} else {
						if why != nil && why[0].Result != fact.Unknown { // a person can still take this run, and not that pass
							res, by = after(last(r.Result), "a newer pass does not count: "+strings.TrimPrefix(why[0].Detail, "check "+c.ID+": "), r.Result), e
						}
						for _, b := range bad {
							res[0].Detail += "; " + b.Detail
						}
						if bad[0].Code == "owner-unknown" {
							res = append(res, bad[0])
						}
					}
				}
				return res, by
			case c.Class == "human":
				// Software cannot answer for a human; the approval below can.
			default:
				bad := s.credit(e, c, r)
				if len(bad) == 0 && newer != nil && s.byPerson(e, c, r) {
					return newer, newerBy // what a person said of an older run is not said of this one
				} else if len(bad) == 0 {
					return nil, e
				}
				if why == nil {
					why, by = bad, e
				}
				// Who wrote the work can end nobody's decision on it with a run of their own.
				if newer == nil && s.wrote(e.By, e.Basis != fact.Recorded) != fact.Pass {
					newer, newerBy = bad, e
				}
			}
		}
	}
	switch {
	case c.Class == "human":
		return held(cards.Yours, "human", "check "+c.ID+" waits for a person"), nil
	case why != nil:
		return why, by
	case stale:
		return unknown("check-stale", "verifier", "check "+c.ID+" was only run as it stood before it changed; run it again"), nil
	}
	return unknown("check-not-run", "verifier", "check "+c.ID+" has not been run"), nil
}

// waits: a builder has to do something first, and until then neither a run nor a person answers the check.
func waits(c fact.Check) []Reason {
	return held("check-waits", "implementer", "check "+c.ID+" waits for a builder: "+c.Waits)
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
	converted, signed := e.Basis != fact.Recorded, e.Basis == fact.Recorded && e.Run.Signed != ""
	if s.mended() != "" {
		return fail("check-stale", "verifier", about+"the run is from when the checks of this brief could not be read; run them again once this change has landed")
	}
	if converted {
		if why := s.fromBefore(e, about); why != nil {
			return why
		}
	} else if why := s.attested(e); !signed && why != nil {
		return why
	}
	if e.At.After(s.t.Now) {
		return fail("future-event", "verifier", about+"the run is dated in the future")
	}
	// Where a person signs in the end, a run may say that it waits for one and still have passed.
	idle := idle(c, r)
	if b := e.Run.Blocker; idle {
		// it says why it did not run, and there is no output and no other commit to ask about
	} else if r.Blocker != nil || b != nil && (b.Kind != "human-action" || !s.flags.guarded()) && !slices.ContainsFunc(e.Run.Checks, func(o fact.CheckResult) bool { return o.Result != fact.Pass }) {
		return unknown("run-contradicts", "verifier", about+"the run names something that blocked it, and calls itself a pass")
	}
	if !converted {
		if why := answered(c, r, about); why != nil {
			return why
		}
	}
	if r.Output == "" && c.Run != "" && !idle && (!signed || c.Class == "ci") { // the signer stands for what no program can repeat
		return unknown("no-witness", "verifier", about+"the pass is stated without the output of a run")
	}
	if why := s.strongEnough(e, about); why != nil {
		return why
	}
	run := s.commit(e.Commit)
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
	if !converted && !idle {
		if why := s.ranOnMain(run, c, r, about); why != nil {
			return why
		}
	}
	for _, m := range ms {
		if m.there != nil && idle {
			continue
		} else if m.there != nil {
			if why := s.ranThere(c, r, m.there, about); why != nil {
				return why
			}
			continue
		}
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
			if by = s.commit(ch.Commit); ch.Commit == "" { // else its file came later, with the conversion
				by = s.broughtBy(ch)
			}
		}
		if by == nil {
			return unknown("check-stale", "verifier", about+"it is not known when the check was changed")
		}
		if got := s.contains(run.Hash, by.Hash); got != fact.Pass {
			return []Reason{{"check-stale", about + "the run is older than the last change to the check", "verifier", got}}
		}
	}
	wrote := s.wrote(e.By, converted)
	if wrote == fact.Pass {
		return fail("own-work", "verifier", about+"the run is by someone who wrote the delivery")
	}
	if why := s.mayRun(e.By, about); !converted && why != nil {
		return why
	}
	if why := s.forWhom(e.By, about); why != nil && !signed && (!converted || !s.landedEvent(e)) { // nobody asked the old runs for it
		return why
	}
	personal := s.byPerson(e, c, r)
	if s.flags.failsFirst(c) && r.Base != fact.Fail && !personal {
		if r.Base == fact.Pass {
			return fail("proves-nothing", "author", about+"it also passes without the delivery")
		} else if inCluster(c) {
			do := "put that proof into a check that needs no cluster"
			if s.flags.risk.Any() {
				do = "and with a risk answer every command of the brief owes that. Let a person look at it in the cluster (class human), and check by command what can be shown without one"
			}
			return unknown("not-fail-first", "author", about+"a risk-bearing check must be shown to fail without the delivery, and nothing can show that in the cluster; "+do)
		}
		return unknown("not-fail-first", "verifier", about+"a risk-bearing check must be shown to fail without the delivery; if it cannot be judged there, change it so that it fails when the work is missing (statusgen check-change), and run it again")
	}
	if s.flags.failsFirst(c) && !converted && !personal {
		if why := s.wentBack(e.Run.BaseCommit, c, r, about); why != nil {
			return why
		}
	}
	if !converted {
		if why := s.ordered(e, about); why != nil {
			return why
		}
	}
	if why := s.fitted(c, about); why != nil {
		return why
	}
	// What takes the forge comes last, so that without it every other reason still shows.
	if wrote == fact.Unknown {
		if why := s.nobody(about); why != nil {
			return why
		}
		return unknown("actor-unknown", "verifier", about+"it cannot be shown that the runner did not write the delivery")
	}
	if converted {
		return nil
	}
	if why := s.ranBy(e, about); why != nil || !personal {
		return why
	}
	return s.takenUnshown(e, c, r, about) // asked last, so that a person is asked only about a run that counts
}

// ranOnMain: a check that gets the login of a cluster runs with the files of the default branch, and
// says something of the commit it names only when that commit was in them.
func (s *subject) ranOnMain(run *tree.Commit, c fact.Check, r fact.CheckResult, about string) []Reason {
	command, runs := c.Runs()
	if !runs || !slices.Contains(needs.Uses(command), needs.Cluster) {
		if r.Main != "" {
			return fail("wrong-code", "verifier", about+"the run used other files than those of the commit it names")
		}
		return nil
	}
	if r.Main == "" {
		return unknown("wrong-code", "verifier", about+"it needs the cluster, and the record does not say which commit of the default branch it ran with; run it again")
	}
	at := s.commit(r.Main)
	if at == nil {
		return unknown("run-unplaced", "operator", about+"it ran with the files of "+r.Main+", which is not in the history that was read")
	}
	if got := s.isLanded(at.Hash); got != fact.Pass {
		return []Reason{{"not-landed", about + "the files it ran with are not of the default branch", "verifier", got}}
	}
	if got := s.contains(at.Hash, run.Hash); got != fact.Pass {
		return []Reason{{"wrong-code", about + "it ran with files from before the commit that the run names", "verifier", got}}
	}
	return nil
}

// answered: a model answers the checks of its class, in words, to the question as it stands now, and
// nothing else is answered so.
func answered(c fact.Check, r fact.CheckResult, about string) []Reason {
	switch {
	case c.Class != "model" && r.Answer != nil:
		return fail("no-witness", "verifier", about+"it was answered in words, and only running it answers it")
	case c.Class == "model" && r.Answer == nil:
		return unknown("no-witness", "verifier", about+"the record does not say what the model looked at; answer it with verifyrun --answers")
	case c.Class == "model" && r.Answer.Asked != c.Asked():
		return fail("check-stale", "verifier", about+"the question reads differently than when it was answered; answer it again")
	}
	return nil
}

// ordered: an order is for one run. Of the records that carry its id only the one that landed first counts.
func (s *subject) ordered(e *fact.Event, about string) []Reason {
	if e.Run.Order == "" {
		return nil
	}
	mine, known := s.landing(e)
	for _, b := range s.head.all {
		o := s.subject(b)
		for i := range b.Events {
			x := &b.Events[i]
			if x == e || x.Kind != fact.KRun || x.Run == nil || x.Run.Order != e.Run.Order {
				continue
			}
			at, ok := o.landing(x)
			switch {
			case !known || !ok:
				return unknown("order-unplaced", "operator", about+"another record, for "+string(b.ID)+", is of the same order, and which of them landed first is not known")
			case at <= mine: // of two that came together neither is the first
				return fail("order-spent", "verifier", about+"the order of this run was already used for "+string(b.ID)+"; order a new run")
			}
		}
	}
	return nil
}

// landing is the place of a record in the order of the landings; what this change adds comes last.
func (s *subject) landing(e *fact.Event) (int, bool) {
	if !s.landedEvent(e) {
		return math.MaxInt, true
	}
	c := s.landedBy(e)
	if c == nil {
		return 0, false
	}
	at, ok := s.lane().at[c.Hash]
	return at, ok
}

// forWhom: an app answers to somebody. Without the person it ran for, nobody stands behind the run.
func (s *subject) forWhom(by fact.Actor, about string) []Reason {
	if !by.App() {
		return nil
	}
	if by.For == "" {
		return unknown("no-principal", "verifier", about+"the run does not say for which person "+by.Called()+" made it; run it again with --for")
	}
	if _, ok := s.people.Person(by.For); !ok {
		return unknown("principal-unlisted", "verifier", about+"the run was made for "+strconv.Quote(by.For)+", who is nobody in the roster")
	}
	return nil
}

// ranThere: work that landed in another repository is tested by the checks that read it, at a commit
// of its main that has the work. The others tell nothing of it, so one at least must read it.
func (s *subject) ranThere(c fact.Check, r fact.CheckResult, x *tree.Landing, about string) []Reason {
	repo, name := s.citeOf(x.Repo, 0).Repo, path.Base(x.Repo)
	reads := func(c fact.Check) bool { return c.Reads(repo) }
	if !reads(c) {
		if slices.ContainsFunc(s.b.Checks, reads) {
			return nil
		}
		return unknown("delivery-unread", "author", about+"the work landed in "+repo+", and no check says that it reads that repository; put \"repos: ["+name+"]\" on those that test the work")
	}
	main := s.t.Mains[repo]
	landed := slices.Index(main, x.Hash)
	if landed < 0 {
		return s.notRead(tree.Cite{Repo: repo, PR: x.PR})
	}
	if len(r.Repos) == 0 {
		return unknown("run-unplaced", "verifier", about+"the run does not say at which commit it read "+repo)
	}
	for i, hash := range main {
		if !stoodAt(r.Repos, name, hash) {
			continue
		}
		if i > landed {
			return fail("wrong-code", "verifier", about+"the run read "+repo+" as it was before the work landed there")
		}
		return nil
	}
	return unknown("run-unplaced", "verifier", about+"the run read "+repo+" at a commit that is not on the main of the clone here; fetch that clone, or run it again on main")
}

// stoodAt reports whether a check read the repository of that name at commit.
func stoodAt(read []fact.Beside, name, commit string) bool {
	at := fact.Beside{Repo: name, Commit: commit}
	return slices.ContainsFunc(read, func(b fact.Beside) bool {
		return b.Seal != "" && b == at.Sealed() || b.Seal == "" && strings.EqualFold(b.Repo, name) && b.Commit == commit
	})
}

// wentBack: "it fails without the work" is only true of a run that had the work of a known delivery
// taken away, and nothing else: here, to the commit at, and in each repository beside this one that
// got some and that the check reads.
func (s *subject) wentBack(at string, c fact.Check, r fact.CheckResult, about string) []Reason {
	back, right := false, false
	for _, m := range s.work() {
		if m.commit != nil && s.isLanded(m.commit.Hash) == fact.Pass {
			back = true
			right = right || len(m.commit.Parents) > 0 && m.commit.Parents[0] == at
		}
	}
	if back != right || !back && at != "" {
		return unknown("not-fail-first", "verifier", about+"the run without the delivery was not on the commit just before a delivery of this brief that is on record; run it again without --delivering-commit, or name a delivery that is")
	}
	for repo, hash := range s.deliveredThere() {
		if !c.Reads(repo) {
			continue
		}
		main := s.t.Mains[repo]
		if before := slices.Index(main, hash) + 1; before == len(main) || !stoodAt(r.BaseRepos, path.Base(repo), main[before]) {
			return unknown("not-fail-first", "verifier", about+"the run does not show that it fails with "+repo+" as it was before the work landed there; run it again")
		}
		back = true
	}
	if !back {
		return unknown("not-fail-first", "author", about+"it reads none of the repositories that the work landed in, so nothing shows that it fails without the work")
	}
	return nil
}

// fromBefore: a run without a record of its own. Once a stream is converted that is one which stood in
// the conversion; the tree reads no other. A table has no proof of who ran anything, so there it is
// asked of every row who wrote it down.
func (s *subject) fromBefore(e *fact.Event, about string) []Reason {
	switch {
	case !s.native():
		return s.addedBy(e, about)
	case !s.landedEvent(e):
		return fail("basis-not-on-base", "verifier", about+"a converted run cannot be added by a change")
	case s.t.Landed() == nil || s.t.Landed().Shallow:
		return unknown("run-unplaced", "operator", about+"the history was not read to its start, so whether the conversion brought this run is not known; fetch all of it")
	}
	return nil
}

// addedBy: everyone who wrote down a row of the run, what is said beside it or its outcome record
// must be a stranger to the work.
func (s *subject) addedBy(e *fact.Event, about string) []Reason {
	by, err := s.writers(e)
	if err != nil {
		return unknown("history-unread", "operator", about+err.Error())
	}
	if len(by) == 0 {
		return unknown("event-unlanded", "operator", about+"no commit that was read carries the run")
	}
	for _, c := range by {
		switch is := s.wrote(c.Author, false); {
		case is == fact.Pass:
			return fail("own-work", "verifier", about+"a line of the run was written down in commit "+short(c.Hash)+" by someone who wrote the delivery; the verifier writes all of them, the head of the table too")
		case is == fact.Unknown && c.Author.UID != 0 && s.nobody(about) != nil:
			return s.nobody(about)
		case is == fact.Unknown || c.Author.UID == 0: // an address of any name differs from the author's
			return unknown("actor-unknown", "verifier", about+"it cannot be shown that whoever wrote the run down did not write the delivery")
		}
	}
	return nil
}

// nobody says why it is not known who delivered the work, if that is for want of a merge or of the forge.
func (s *subject) nobody(about string) []Reason {
	work := s.work()
	if len(work) == 0 && s.t.Forge.Unread("prs") == "" {
		return unknown("no-delivery", "human", about+"no merge on record names this brief, so who delivered the work is not known. If one holds the work, a mapped human can comment \"approve "+
			string(s.b.ID)+" "+scopeMerge+" <its commit>\" on "+s.theIssue())
	} else if slices.ContainsFunc(work, func(m merge) bool { m = m.withButton(); return !m.sure && !m.unasked }) {
		return nil
	}
	return unknown("forge-unread", "operator", about+"the forge was not read, so who delivered the work is not known")
}

// writers are the commits that a run on a table came with: of this change those that touched its
// files, and before it those that put its lines there.
func (s *subject) writers(e *fact.Event) (out []*tree.Commit, err error) {
	files := map[string]string{} // where it stands → the number of its line, for a shared log
	for _, at := range []string{e.Src, e.Mate} {
		if f, line, _ := strings.Cut(at, ":"); f != "" {
			files[f] = line
		}
	}
	if s.t.Git == nil {
		return nil, nil
	}
	if !s.landedEvent(e) {
		for _, c := range s.commitsHere() {
			if c.Touches(func(f string) bool { _, ok := files[f]; return ok }) {
				out = append(out, c.Commit)
			}
		}
		return out, nil
	}
	put := func(file, line string) {
		c, bad := s.t.LineOwner(file, line)
		if c == nil {
			err = cmp.Or(err, bad, errors.New("nobody can tell which commit wrote a line of it in "+file))
			return
		}
		out = append(out, c)
	}
	for _, l := range e.Lines {
		put(s.b.Path, l)
	}
	for f, n := range files {
		if f == s.b.Path {
			continue
		}
		if n == "" { // a file of its own
			out = append(out, s.wroteFile(f)...)
			continue
		}
		raw, bad := s.t.Read(f)
		at, _ := strconv.Atoi(n)
		if text := strings.Split(string(raw), "\n"); bad != nil || at < 1 || at > len(text) {
			err = cmp.Or(err, bad, errors.New("line "+n+" of "+f+" is not there"))
		} else {
			put(f, text[at-1])
		}
	}
	return out, err
}

// wroteFile are the commits that changed a file, newest first. A merge is one when it did so itself.
func (s *subject) wroteFile(f string) []*tree.Commit {
	return append(s.t.WhoWrote(f, s.unlanded()), s.t.LandedWriters(f)...)
}

// Attributed asks of a brief that is not converted what a record says by itself: who wrote the
// evidence down. One line must have come in with a commit of the verifier or of a mapped human who
// did not write the delivery. The name in the table proves nothing.
func (g *Gate) Attributed(id fact.ID, evidence []string) Verdict {
	b, why := g.only(id)
	if why != nil {
		return verdict(why)
	}
	s := g.subject(b)
	if s.native() {
		return verdict(nil)
	}
	out := fail("actor-forged", "verifier", "no line of its evidence came in with a commit of the verifier or of a mapped human who did not write the work")
	if g.people.Bots["verifier"].UID == 0 {
		out = unknown("actor-unknown", "operator", "the roster names no verifier, so nobody can tell whether one wrote the evidence")
	}
	for _, line := range evidence {
		c, err := s.t.LineOwner(b.Path, line)
		if err != nil {
			return verdict(unknown("history-unread", "operator", err.Error()))
		}
		if c == nil || c.Author.UID == 0 {
			out = unknown("event-unlanded", "operator", "a line of its evidence has no commit with a forge account behind it")
			continue
		}
		app := c.Author.UID == g.people.Bots["verifier"].UID
		if !app && !slices.ContainsFunc(slices.Collect(maps.Values(g.people.Humans)), func(h fact.Actor) bool { return h.UID == c.Author.UID }) {
			continue
		}
		// The app does no other work unless a delivery says so. A person may, so for them it must be known.
		switch wrote := s.wrote(c.Author, true); {
		case wrote == fact.Fail || app && wrote == fact.Unknown:
			return verdict(nil)
		case wrote == fact.Unknown:
			out = unknown("actor-unknown", "operator", "a person wrote the evidence down, and who wrote the work is not known")
		}
	}
	return verdict(out)
}

// strongEnough: a guarded brief is verified by a model that the owner lists as strong, or by a mapped
// human. A record says which model was asked for, not which one ran. Records from before the
// conversion keep the tier they state, and count when they state none.
func (s *subject) strongEnough(e *fact.Event, about string) []Reason {
	strong := e.Run.Tier == "strong"
	if !s.flags.guarded() || e.Basis != fact.Recorded && (strong || e.Run.Tier == "") {
		return nil
	}
	for _, h := range s.people.Humans {
		if h.UID != 0 && h.UID == e.By.UID && e.By.Kind == "human" && e.By.For == "" {
			return nil
		}
	}
	var listed trust.Models
	if s.t.Config != nil {
		listed = s.t.Config.Strong
	}
	switch model := strings.TrimSpace(e.Run.Model); {
	case strong && listed.Has(model):
		return nil
	case strong && model == "":
		return unknown("tier-unknown", "verifier", about+"the run says strong and does not name its model; a guarded brief needs one that the owner lists")
	case strong && len(listed) == 0:
		return fail("weak-tier", "owner", about+"it was dispatched as "+strconv.Quote(model)+", and "+listed.Missing(model))
	case strong:
		return fail("weak-tier", "verifier", about+"it was dispatched as "+strconv.Quote(model)+", and "+listed.Missing(model))
	}
	if e.Run.Tier == "" || e.Run.Tier == "unknown" {
		return unknown("tier-unknown", "verifier", about+"the run does not say how strong its runner was; a guarded brief needs a strong one")
	}
	return fail("weak-tier", "verifier", about+"it was dispatched as "+strconv.Quote(e.Run.Tier)+"; a guarded brief needs a strong one")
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

// AllDelivered are the landed deliveries that DeliveredBy takes the latest of.
func AllDelivered(t *tree.Tree, id fact.ID) []*tree.Commit { return New(t).deliveredBy(id) }

// DeliveredThere is the same for the repositories beside this one: owner/name → the latest merge
// that delivered the brief there, as far as the clone's main shows it.
func DeliveredThere(t *tree.Tree, id fact.ID) map[string]string {
	g := New(t)
	if recs := g.head.byID[normID(id)]; len(recs) == 1 {
		return g.subject(recs[0]).deliveredThere()
	}
	return nil
}

func (s *subject) deliveredThere() map[string]string {
	out, latest := map[string]string{}, map[string]int{}
	for _, m := range s.holding() {
		if m.there == nil {
			continue
		}
		repo := s.citeOf(m.there.Repo, 0).Repo
		at := slices.Index(s.t.Mains[repo], m.there.Hash)
		if was, seen := latest[repo]; at >= 0 && (!seen || at < was) {
			out[repo], latest[repo] = m.there.Hash, at
		}
	}
	return out
}

// holding are the deliveries that can hold the work. Where none can, they are all there is to name.
func (s *subject) holding() []merge {
	all := s.work()
	if out := slices.DeleteFunc(slices.Clone(all), func(m merge) bool { fits, _ := s.fits(m); return !fits }); len(out) > 0 {
		return out
	}
	return all
}

func (g *Gate) deliveredBy(id fact.ID) (out []*tree.Commit) {
	recs := g.head.byID[normID(id)]
	if len(recs) != 1 {
		return nil
	}
	for _, m := range g.subject(recs[0]).holding() {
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

// byPerson: only a person can take this run for what it is.
func (s *subject) byPerson(e *fact.Event, c fact.Check, r fact.CheckResult) bool {
	return e.Basis == fact.Recorded && (idle(c, r) || s.flags.failsFirst(c) && r.Result == fact.Pass && r.Base == fact.Unknown && inCluster(c))
}

// idle: the command did not start, because the runner had no login for it or not the machine.
func idle(c fact.Check, r fact.CheckResult) bool {
	return isCommand(c) && r.Result == fact.Held && r.Blocker != nil && slices.Contains([]string{fact.LacksLogin, fact.LacksMachine}, r.Blocker.Lacks)
}

// failedBefore: the check, as it reads now, failed, and no run that counts has passed since. Neither
// a run that did not start clears that, nor a pass of whoever wrote the work.
func (s *subject) failedBefore(c fact.Check, runs []*fact.Event) bool {
	for _, e := range runs {
		if unexplained(e.Run) && e.Run.Verdict == fact.Fail {
			return true
		}
		for _, r := range e.Run.Checks {
			if r.ID != c.ID || r.Hash != c.Hash() {
				continue
			} else if r.Result == fact.Fail {
				return true
			} else if r.Result == fact.Pass && len(s.credit(e, c, r)) == 0 {
				return false
			}
		}
	}
	return false
}

func inCluster(c fact.Check) bool {
	command, _ := c.Runs()
	return slices.Contains(needs.Uses(command), needs.Cluster)
}

// takes is a person's yes to a run as it is, by the digest of its record. That names the commit of all
// that ran, so whatever changes needs another yes. It is no proof, and fell does not count it.
func (s *subject) takes(e *fact.Event) (*proven, []Reason) {
	owner := s.people.Bless
	if s.people.Owner() == "" {
		return nil, unknown("owner-unknown", "operator", "only the person in ASSAY_BLESS_LOGIN may accept such a run, and the roster read here sets none, or does not name them in ASSAY_HUMAN_LOGIN_MAP")
	}
	return s.approve(scopeUnshown, false, func(p proven) []Reason {
		if p.bound != recordDigest(e) {
			return fail("approval-elsewhere", "human", "the comment is about another run")
		} else if p.by.UID != owner.UID || !strings.EqualFold(p.by.Login, owner.Login) {
			return held("not-owner", "human", "only the person in ASSAY_BLESS_LOGIN may accept such a run, and somebody else wrote this")
		}
		return nil
	})
}

// Taken is a check that counts by the word of a person and not by its own answer.
type Taken struct {
	By     string // the person's short name
	Run    string // the digest of the record
	NotRun string // why it did not run; "" when it passed and only the proof is missing that it fails without the work
}

func (g *Gate) Taken(b *tree.Brief, c fact.Check) *Taken { return g.subject(b).takenRun(c) }

// Untaken is what a person may write to accept a run in which a check did not start, and what is
// wrong with what was written so far; "" when their word would not do.
func (g *Gate) Untaken(b *tree.Brief) string {
	s := g.subject(b)
	runs := s.runs()
	for _, c := range b.Checks {
		if why, e := s.latest(c, runs); len(why) > 0 && e != nil && !s.failedBefore(c, runs) {
			for _, r := range e.Run.Checks {
				if r.ID != c.ID || r.Hash != c.Hash() || !idle(c, r) || !s.byPerson(e, c, r) {
					continue
				}
				if bad := s.credit(e, c, r); len(bad) > 0 && bad[0].Code == "not-fail-first" {
					var out []string
					for _, x := range bad {
						out = append(out, x.Detail)
					}
					return strings.Join(out, "; ")
				}
			}
		}
	}
	return ""
}

func (s *subject) takenRun(c fact.Check) *Taken {
	why, e := s.found(c)
	if len(why) > 0 || e == nil {
		return nil
	}
	i := slices.IndexFunc(e.Run.Checks, func(r fact.CheckResult) bool { return r.ID == c.ID && r.Hash == c.Hash() })
	if i < 0 || !s.byPerson(e, c, e.Run.Checks[i]) {
		return nil
	}
	p, _ := s.takes(e)
	if p == nil {
		return nil
	}
	out := &Taken{By: p.name, Run: recordDigest(e)}
	if r := e.Run.Checks[i]; idle(c, r) {
		out.NotRun = cmp.Or(r.Blocker.Ref, r.Blocker.Lacks)
	}
	return out
}

// takenUnshown: with the login of the cluster only the files of the default branch run, so there is
// no run without the work, and no other wording of the check would bring one. And a check may need
// what no runner here has. A person decides, about this run.
func (s *subject) takenUnshown(e *fact.Event, c fact.Check, r fact.CheckResult, about string) []Reason {
	p, why := s.takes(e)
	if p != nil {
		return nil
	} else if s.people.Owner() == "" {
		why[0].Detail = about + why[0].Detail
		return why
	}
	why = slices.DeleteFunc(why, func(r Reason) bool { return r.Code == "approval-elsewhere" }) // of the run before, most likely
	says := ""
	for _, was := range []struct {
		is   func(fact.CheckResult) bool
		text string
	}{
		{func(o fact.CheckResult) bool { return o.Result == fact.Fail }, "An earlier run failed. "},
		{func(o fact.CheckResult) bool { return o.Base == fact.Pass }, "An earlier run passed without the work, so it showed nothing. "},
		{func(o fact.CheckResult) bool { return o.Base == fact.Fail }, "An earlier run was seen to fail without the work, and this one lacks that proof. "},
	} {
		if slices.ContainsFunc(s.runs(), func(e *fact.Event) bool {
			return slices.ContainsFunc(e.Run.Checks, func(o fact.CheckResult) bool {
				gone := !slices.ContainsFunc(s.b.Checks, func(c fact.Check) bool { return c.ID == o.ID })
				return was.is(o) && (o.ID == c.ID || gone)
			})
		}) {
			says += was.text
		}
	}
	var expected []string
	for _, x := range c.Expect {
		expected = append(expected, strings.Join(strings.Fields(x.Kind+" "+x.Path+" "+x.Op+" "+x.Value), " "))
	}
	got := r.Result.String()
	if r.Exit != nil {
		got += ", exit " + strconv.Itoa(*r.Exit)
	}
	what := "It ran in the cluster with the files of " + r.Main + ", and there nothing can show that it fails without the work. "
	if idle(c, r) {
		what, got = "It did not run: "+cmp.Or(r.Blocker.Ref, r.Blocker.Lacks)+". ", "none"
	}
	var with []string
	for _, o := range s.b.Checks {
		if slices.ContainsFunc(e.Run.Checks, func(r fact.CheckResult) bool { return r.ID == o.ID && r.Hash == o.Hash() && s.byPerson(e, o, r) }) {
			with = append(with, o.ID)
		}
	}
	also := ""
	if len(with) > 1 {
		also = ". That one line accepts the checks " + strings.Join(with, ", ") + " of the run"
	}
	return append(held("not-fail-first", "human", about+says+what+"Command: "+c.Run+". Expected: "+strings.Join(expected, "; ")+". Result: "+got+
		". To accept this run as it is, the person in ASSAY_BLESS_LOGIN, and nobody else, comments \"approve "+string(s.b.ID)+" "+scopeUnshown+" "+recordDigest(e)+"\" on the pull request that delivered the work, or on "+s.theIssue()+also), why...)
}

// failsFirst: the check must be shown to fail without the work. Nobody answers a question to a
// model or a person for the code as it was; what those leave open, unshown asks for.
func (f flags) failsFirst(c fact.Check) bool { return isCommand(c) && f.owesProof(c) }

func isCommand(c fact.Check) bool { return c.Class != "model" && c.Class != "human" }

func (f flags) owesProof(c fact.Check) bool {
	return f.risk.Any() || slices.ContainsFunc(c.Tags, func(t string) bool {
		return slices.Contains([]string{"risk-bearing", "live", "mutating", "end-to-end"}, t)
	})
}

// unshown: where the proof is owed, answers in words alone make nothing verified. At least one
// command must have failed without the work, or a person decides. A command that owes it is held to
// it already, unless a person took it without.
func (s *subject) unshown() []Reason {
	if !s.flags.guarded() || !slices.ContainsFunc(s.b.Checks, s.flags.owesProof) || slices.ContainsFunc(s.b.Checks, func(c fact.Check) bool {
		if c.Run != "" && s.flags.failsFirst(c) && s.takenRun(c) == nil {
			return true
		}
		why, e := s.found(c)
		return len(why) == 0 && s.fell(c, e)
	}) {
		return nil
	}
	why := slices.Clone(s.signOff("no-difference"))
	for i := range why {
		why[i].Detail = "no check shows that this work made a difference; " + why[i].Detail
	}
	return why
}

// fell: the command was seen to fail without the work, in the run whose pass counts.
func (s *subject) fell(c fact.Check, e *fact.Event) bool {
	return e != nil && isCommand(c) && c.Run != "" && slices.ContainsFunc(e.Run.Checks, func(r fact.CheckResult) bool {
		return r.ID == c.ID && r.Result == fact.Pass && r.Base == fact.Fail && (e.Basis != fact.Recorded || s.wentBack(e.Run.BaseCommit, c, r, "") == nil)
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
			if g.isLanded(c.Hash) != fact.Fail && g.brings(c).IsWork() {
				return true
			}
		}
	}
	return false
}

// edits lists how the checks differ from what they were.
func edits(was, now []fact.Check) []fact.CheckChange {
	var out []fact.CheckChange
	for _, c := range now {
		if o := fact.CheckOf(was, c.ID); o == nil {
			out = append(out, fact.CheckChange{Check: c.ID, New: c.Hash()})
		} else if canon(question(*o)) != canon(question(c)) || o.Script != c.Script {
			out = append(out, fact.CheckChange{Check: c.ID, Old: o.Hash(), New: c.Hash()})
		}
	}
	for _, o := range was {
		if fact.CheckOf(now, o.ID) == nil {
			out = append(out, fact.CheckChange{Check: o.ID, Old: o.Hash()})
		}
	}
	return out
}

// checksHeld: once a brief was delivered, and always when a person decides on it, a check changes only
// on the record, and with the approval of somebody who neither made the change nor did the work.
func (s *subject) checksHeld(fact.Status) []Reason {
	return append(s.amendments(), s.editsHeld()...)
}

// mended: this change makes the checks of a brief readable that nobody could read on main. It gives
// what was wrong there, or "". What stood there may have asked more than what stands there now.
func (s *subject) mended() string {
	if s.was == nil {
		return ""
	}
	why := ""
	for _, gap := range s.t.Base.Gaps {
		if gap.Path == s.was.Path && aboutChecks(gap) {
			why = gap.Why
		}
	}
	if why == "" || slices.ContainsFunc(s.t.Gaps, func(g tree.Gap) bool { return g.Blocks && g.Path == s.b.Path }) {
		return ""
	}
	if raw := s.was.Meta["checks"]; raw != nil {
		why += "; there stood " + canon(raw)
	}
	return why
}

// asNew: they are mended, and are fixed. What a conversion mends is on its reviewed list.
func (s *subject) asNew() bool {
	return s.mended() != "" && s.fixed() && (!s.converting() || s.b.Stream == nil || !s.b.Stream.Native)
}

// aboutChecks: the brief itself was read, and only its checks were not, or not all of them.
func aboutChecks(gap tree.Gap) bool {
	class, _, ok := strings.Cut(gap.Why, ":")
	return ok && gap.Blocks && (class == "checks" || class == legacy.Hidden)
}

// reworked is what the change does to the checks of a brief where they are fixed.
func (s *subject) reworked() []fact.CheckChange {
	if s.was == nil {
		return nil
	}
	diff := edits(s.was.Checks, s.b.Checks)
	if s.asNew() { // what is not known to be the same is new
		return edits(nil, s.b.Checks)
	}
	if len(diff) == 0 || !s.fixed() {
		return nil
	}
	if !s.isDelivered(s.was) { // one more check asks for more, and there is nothing yet that it could be fitted to
		diff = slices.DeleteFunc(diff, func(d fact.CheckChange) bool { return d.Old == "" })
	}
	if s.converting() {
		diff = slices.DeleteFunc(diff, func(d fact.CheckChange) bool { return s.rewrites(d) || s.given(d.New) != "" }) // the whole change waits for the owner, who approves them with it
	}
	return diff
}

// onRecord: the change under judgement brings the record of this edit. One that landed before was
// about an earlier edit, however alike.
func (s *subject) onRecord(d fact.CheckChange) bool {
	return slices.ContainsFunc(s.b.Events, func(e fact.Event) bool {
		return e.Kind == fact.KCheckChange && e.Change != nil && e.Change.Check == d.Check && e.Change.Old == d.Old && e.Change.New == d.New && !s.landedEvent(&e)
	})
}

// Rework is what a change does to the checks of one brief, and what the gate will ask for it.
type Rework struct {
	Delivered bool               // the brief was, at the base
	Fixed     bool               // its checks were too: it was delivered, has a risk, or a person rules on it
	Edits     []fact.CheckChange // without their reasons
	Missing   []fact.CheckChange // those of Edits that are not on record yet
	Approve   string             // the comment that somebody else has to write
	Issue     int                // the issue where it is looked for, beside the sign-off card; 0 = the brief names none
	Human     bool               // only a person may write it
}

// Rework gives reasons instead when it could not see enough to tell.
func (g *Gate) Rework(b *tree.Brief) (Rework, []Reason) {
	if g.base == nil || g.t.Git == nil {
		return Rework{}, unknown("no-base", "operator", "the base or the history was not read, so nobody can tell what changed")
	}
	s := g.subject(b)
	before := subject{Gate: New(g.t.Base), b: cmp.Or(s.was, b)}
	why := s.readable(fact.Implemented)
	if s.mended() == "" {
		why = append(why, before.readable(fact.Implemented)...)
	}
	if len(why) > 0 {
		return Rework{}, why
	}
	out := Rework{Delivered: s.was != nil && s.isDelivered(s.was), Edits: s.reworked(), Approve: ApproveChecks(b), Issue: s.issue()}
	out.Fixed = s.was != nil && s.fixed()
	out.Human = !s.agentsMay(out.Edits)
	for _, d := range out.Edits {
		if !s.onRecord(d) {
			out.Missing = append(out.Missing, d)
		}
	}
	return out, nil
}

// ApproveChecks is the comment that approves the checks of b as they are now, and no others.
func ApproveChecks(b *tree.Brief) string {
	return "approve " + string(b.ID) + " " + scopeCheckChange + " " + ChecksDigest(b.Checks)
}

// Found is what the first delivery of b found its checks to ask, by id.
func (g *Gate) Found(b *tree.Brief) (map[string]string, error) {
	s := g.subject(b)
	points, why := s.points()
	if len(why) > 0 {
		return nil, errors.New(why[0].Detail)
	}
	first := points[0]
	before, after, err := g.t.ChecksAround(b, first.commit)
	if err != nil {
		return nil, err
	}
	if len(after) == 0 {
		e, no := s.earlier(first.commit)
		if e == nil {
			return nil, errors.New("the page of the brief is not found there" + no)
		}
		return e.Checks, nil
	}
	if first.elsewhere && !first.delivery {
		before = after
	}
	return Asked(before), nil
}

// editsHeld judges the edits of the change itself, and the recorded ones before it.
func (s *subject) editsHeld() []Reason {
	diff := s.reworked()
	var out []Reason
	recorded := false
	var changers []fact.Actor
	var by []*tree.Commit
	for i := range s.b.Events {
		e := &s.b.Events[i]
		if e.Kind != fact.KCheckChange || e.Change == nil || e.Basis != fact.Recorded && (s.landedEvent(e) || s.newlyNative()) {
			continue
		}
		recorded = true
		out = append(out, s.attested(e)...)
		changers = append(changers, e.By)
		if c := s.landedBy(e); c != nil {
			by = append(by, c)
		}
	}
	for _, d := range diff {
		if !s.onRecord(d) {
			out = append(out, fail("check-edited", "author", "check "+d.Check+" changed and no check-change record says so; statusgen check-change writes it")...)
		}
	}
	if len(diff) == 0 && s.asNew() {
		return append(out, fail("check-edited", "author", "the checks on main could not be read, and now there are none; say what the brief has to pass")...)
	}
	if !recorded && len(diff) == 0 {
		return nil
	}
	if s.t.Git != nil && len(diff) > 0 {
		if c := s.t.Git.Touched[s.b.Path]; c != nil {
			changers, by = append(changers, c.Author), append(by, c)
		}
		for _, c := range s.commitsHere() { // the newest edit does not hide the ones before it
			if c.Touches(s.isPage) {
				changers, by = append(changers, c.Author), append(by, c.Commit)
			}
		}
		for _, c := range s.t.ScriptEdits(s.b, s.was) {
			changers, by = append(changers, c.Author), append(by, c)
		}
		if !s.isDelivered(s.was) { // who writes the work in the same change is nobody else either
			for _, c := range s.commitsHere() {
				changers = append(changers, c.Author)
			}
		}
	}
	return append(out, s.checksApproved(changers, by, s.agentsMay(diff))...)
}

// fixed: the checks of this brief are part of what a person decides on, so from the day the brief is
// on main nobody edits them alone. A flag or a link that this very change takes away or adds counts.
func (s *subject) fixed() bool {
	if s.isDelivered(s.was) {
		return true
	}
	if st := s.was.Stream; st == nil || !st.Native {
		return false // a table has no place for the record of an edit
	}
	return s.flags.guarded() || flagsOf(s.was).guarded() ||
		s.was.Ruling != "" || s.b.Ruling != "" || s.was.Design != "" || s.b.Design != ""
}

// agentsMay: another agent may approve the edits of a brief that asks for no person, unless they come
// with work, and in any brief those that landed before any of the work did.
func (s *subject) agentsMay(diff []fact.CheckChange) bool {
	if !s.flags.guarded() {
		return len(diff) == 0 || !slices.ContainsFunc(s.commitsHere(), func(c tree.Work) bool {
			return c.Code() || c.Touches(func(f string) bool { return tree.IsWork(f) && !needs.RunsScript(f) })
		})
	}
	if len(diff) > 0 && s.isDelivered(s.was) {
		return false
	}
	var first *tree.Commit
	for _, m := range s.work() {
		if m.commit == nil {
			return false
		}
		if first == nil || s.contains(first.Hash, m.commit.Hash) == fact.Pass {
			first = m.commit
		}
	}
	for i := range s.b.Events {
		e := &s.b.Events[i]
		if e.Kind != fact.KCheckChange || e.Basis != fact.Recorded || first == nil {
			continue
		}
		if c := s.landedBy(e); c == nil || s.contains(first.Hash, c.Hash) != fact.Pass {
			return false
		}
	}
	return true
}

// checksApproved: somebody who made none of the changes approved the list of checks as it is now.
func (s *subject) checksApproved(changers []fact.Actor, by []*tree.Commit, agents bool) []Reason {
	return s.second(scopeCheckChange, ChecksDigest(s.b.Checks), changers, by, agents)
}

// second: another identity approved exactly what now stands in the brief. by are the commits that
// changed it, whose addresses anybody can type.
func (s *subject) second(scope, bound string, changers []fact.Actor, by []*tree.Commit, agents bool) []Reason {
	p, why := s.approve(scope, agents, func(p proven) []Reason {
		if p.bound != bound {
			return fail("approval-elsewhere", "reviewer", "the approval is for something else than what the brief says now, which is "+bound)
		}
		all := changers
		for _, c := range by {
			who, why := s.openers(c)
			if why != nil {
				return why
			}
			all = slices.Concat(all, who)
		}
		for _, a := range all {
			switch p.by.Same(a) {
			case fact.Pass:
				return fail("own-approval", "reviewer", "whoever makes this change cannot approve it")
			case fact.Unknown:
				return unknown("actor-unknown", "reviewer", "it cannot be shown that the approver did not make the change")
			}
		}
		if len(s.work()) == 0 {
			return nil // nobody has written any of it yet
		}
		return s.outside(p.by)
	})
	switch {
	case p != nil:
		s.seconded = p.at
		return nil
	case len(why) > 0:
		return why
	case s.t.Forge == nil:
		return unknown("forge-unread", "operator", "the forge was not read, so the approval of this change cannot be proven")
	}
	who, owner := "a person", "human"
	if agents {
		who, owner = "a second identity", "reviewer"
	}
	return held("needs-second", owner, who+" must comment \"approve "+string(s.b.ID)+" "+scope+" "+bound+"\"")
}

// linksHeld: the links to what a person said about a brief are how the gate knows that somebody
// decides on it, so nobody takes one away or exchanges it alone. Adding one is free.
func (s *subject) linksHeld() []Reason {
	links := func(b *tree.Brief) [3]string {
		out := [3]string{strings.TrimSpace(b.Design), strings.TrimSpace(b.Ruling)}
		if b.DecisionIssue != 0 {
			out[2] = strconv.Itoa(b.DecisionIssue)
		}
		return out
	}
	now := links(s.b)
	moved := false
	for i, was := range links(s.was) {
		moved = moved || was != "" && was != now[i]
	}
	if !moved {
		return nil
	}
	if s.t.Git == nil {
		return unknown("no-history", "operator", "the history was not read, so who took the link away is not known")
	}
	var changers []fact.Actor
	for _, c := range s.commitsHere() {
		changers = append(changers, c.Author)
	}
	var by []*tree.Commit
	if c := s.t.Git.Touched[s.b.Path]; c != nil {
		by = append(by, c)
	}
	return s.second(scopeRelink, fact.Digest(now), changers, by, true)
}

// reviewed: every delivery was approved at the exact commit that merged, by a reviewer who
// did not write it. A human's approval of the delivery is a review too.
func (s *subject) reviewed(fact.Status) []Reason {
	if p, _ := s.accepted(s.afterDelivery); p != nil || s.yes {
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

// unsureOf names the deliveries of which nobody can say who wrote them.
func unsureOf(of ...merge) string {
	var which []string
	for _, m := range of {
		switch m = m.withButton(); {
		case m.sure:
		case m.number > 0:
			which = append(which, "pull request #"+strconv.Itoa(m.number))
		case m.commit != nil:
			which = append(which, "commit "+short(m.commit.Hash))
		}
	}
	if which == nil {
		return "the forge gives no id for one of them"
	}
	return strings.Join(which, ", ") + " was not read well enough to say who wrote it"
}

// reviewOf is the review that covers a delivery, with its pull request.
func (s *subject) reviewOf(m merge) (*tree.PR, *tree.Review, []Reason) {
	pr := m.pr
	if m.there != nil {
		return nil, nil, unknown("review-unproven", "human", "the work was reviewed in "+m.there.Repo+", which is not read here; a mapped human can comment \"approve "+string(s.b.ID)+" delivery\"")
	}
	if pr == nil {
		if pr = s.t.Forge.PRs[m.number]; pr == nil {
			return pr, nil, unknown("review-unproven", "operator", "the pull request of a delivery was not read from the forge"+s.because("change change "+strconv.Itoa(m.number), "prs")+m.doubt(s.b))
		}
		if m.commit == nil || pr.Merge != m.commit.Hash {
			return pr, nil, unknown("review-unproven", "operator", "the delivery cannot be tied to the merge of its pull request"+m.doubt(s.b))
		}
	}
	if pr.HeadSHA == "" {
		return pr, nil, unknown("review-unproven", "operator", "the forge did not say which commit was merged")
	}
	reviews, read := pr.Reviews.All()
	if why, missing := s.t.Forge.Missing["reviews change "+strconv.Itoa(pr.Number)]; missing || !read || !pr.BodyRead {
		return pr, nil, unknown("review-unproven", "operator", "the reviews of the pull request were not read"+m.doubt(s.b)+strings.TrimSuffix(": "+why, ": "))
	}
	if s.people.Bots["reviewer"].UID == 0 && !slices.ContainsFunc(slices.Collect(maps.Values(s.people.Humans)), func(h fact.Actor) bool { return h.UID != 0 }) {
		return pr, nil, unknown("review-unproven", "operator", "the roster gives no id for a reviewer, so no review can count")
	}
	last := map[int64]tree.Review{}
	stale, unnamed := false, false
	for _, r := range reviews {
		if r.State != "APPROVED" && r.State != "CHANGES_REQUESTED" && r.State != "DISMISSED" || !s.mayReview(r.Author) {
			continue
		}
		if r.State == "APPROVED" && r.Commit == "" && last[r.Author.UID].State == "APPROVED" {
			continue // it adds nothing to the approval before it, and takes nothing from it
		}
		last[r.Author.UID] = r
	}
	var best *tree.Review
	var perhaps string
	for _, id := range slices.Sorted(maps.Keys(last)) { // the reason names the same one each time
		r := last[id]
		wrote := s.wrote(r.Author, false)
		switch {
		case r.State == "CHANGES_REQUESTED":
			return pr, nil, fail("changes-requested", "implementer", s.reviewerOf(r)+" asked for changes and has not approved since")
		case r.State != "APPROVED":
		case r.Commit == "":
			unnamed = true
		case !strings.EqualFold(r.Commit, pr.HeadSHA):
			stale = true
		case wrote == fact.Unknown:
			perhaps = s.reviewerOf(r)
		case wrote == fact.Fail:
			if best == nil || r.At.After(best.At) || r.At.Equal(best.At) && r.Author.UID < best.Author.UID {
				best = &r
			}
		}
	}
	switch {
	case best != nil:
		return pr, best, nil
	case perhaps != "":
		return pr, nil, unknown("review-unproven", "operator", perhaps+" approved the delivery, and whether they wrote part of it is not known: "+unsureOf(s.work()...))
	case unnamed:
		return pr, nil, fail("review-stale", "reviewer", "an approval does not say for which commit it was given; approve the change again, on GitLab with the comment \"Verdict: approve\" on the merge request")
	case stale:
		return pr, nil, fail("review-stale", "reviewer", "the approval is for an earlier commit than the one that merged")
	}
	return pr, nil, held("needs-review", "reviewer", "no independent reviewer approved the delivery at the commit that merged")
}

// reviewerOf says who wrote a review that mayReview takes, of whose account the forge gives no kind.
func (g *Gate) reviewerOf(r tree.Review) string {
	if r.Author.UID == g.people.Bots["reviewer"].UID {
		return "the reviewer"
	}
	return "a person of the roster"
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
