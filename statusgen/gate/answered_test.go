package gate

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/cards"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// A model's answer passes through every rule that a command's pass does, except the one that asks
// how the code answered before the work.
func TestWordsOfAModel(t *testing.T) {
	question := fact.Check{ID: "1", Class: "model", Tags: []string{"risk-bearing"}, Run: "cat doc.md", Expect: []fact.Expect{{Kind: "exit", Op: "==", Value: "0"}}, Text: "is it clear?"}
	for name, c := range map[string]struct {
		code   string // "" when it counts
		change func(*tree.Brief, *fact.Event)
	}{
		"as it should be":       {"", func(*tree.Brief, *fact.Event) {}},
		"by the builder":        {"own-work", func(_ *tree.Brief, e *fact.Event) { e.By = builder }},
		"for nobody":            {"principal-unlisted", func(_ *tree.Brief, e *fact.Event) { e.By.For = "eve" }},
		"by a weaker model":     {"weak-tier", func(_ *tree.Brief, e *fact.Event) { e.Run.Model = "other-1" }},
		"it says no":            {"check-fail", func(_ *tree.Brief, e *fact.Event) { e.Run.Checks[0].Result, e.Run.Verdict = fact.Fail, fact.Fail }},
		"without a place":       {"no-witness", func(_ *tree.Brief, e *fact.Event) { e.Run.Checks[0].Answer = nil }},
		"its command never ran": {"no-witness", func(_ *tree.Brief, e *fact.Event) { e.Run.Checks[0].Output = "" }},
		"to the old words":      {"check-stale", func(b *tree.Brief, _ *fact.Event) { b.Checks[0].Text = "is it there?" }},
		"in place of a command": {"no-witness", func(b *tree.Brief, e *fact.Event) {
			b.Checks[0].Class = "ci"
			e.Run.Checks[0].Hash = b.Checks[0].Hash()
		}},
		"in place of a person": {"needs-human", func(b *tree.Brief, e *fact.Event) {
			b.Checks[0].Class = "human"
			e.Run.Checks[0].Hash = b.Checks[0].Hash()
		}},
	} {
		w := newWorld()
		b := w.brief("01", func(b *tree.Brief) { b.Checks, b.Risk.Customer = []fact.Check{question}, name == "by a weaker model" })
		w.deliver(b, builder)
		if name == "by a weaker model" {
			w.review(b, reviewer)
		}
		w.state(b, fact.Implemented)
		e := w.result(b, fact.Pass, w.Git.Head)
		e.Run.Checks[0] = fact.CheckResult{ID: "1", Hash: question.Hash(), Result: fact.Pass, Output: "sha256:0", Answer: &fact.Answer{Asked: question.Asked(), Path: "doc.md", Lines: "3", Reason: "it is"}}
		c.change(b, &e)
		w.add(b, e, e.By)
		if c.code == "" {
			allowed(t, w, b.ID, fact.Verified)
		} else {
			refused(t, w, b.ID, fact.Verified, c.code)
		}
	}
}

// A check that got the login of a cluster ran with the files of the default branch. Its pass speaks
// for the commit it names only when that commit was in them.
func TestWhatRanInTheCluster(t *testing.T) {
	for name, c := range map[string]struct {
		code  string // "" when it counts
		class string
		needs []string
		main  func(w *world, delivery *tree.Commit) string
	}{
		"with that commit":          {"", "cluster", nil, func(w *world, _ *tree.Commit) string { return w.Git.Head }},
		"by its need":               {"", "host", []string{"cluster"}, func(w *world, _ *tree.Commit) string { return w.Git.Head }},
		"it does not say":           {"wrong-code", "cluster", nil, func(*world, *tree.Commit) string { return "" }},
		"by its need, says nothing": {"wrong-code", "host", []string{"cluster"}, func(*world, *tree.Commit) string { return "" }},
		"with older files":          {"wrong-code", "cluster", nil, func(_ *world, d *tree.Commit) string { return d.Parents[0] }},
		"with files nobody has":     {"run-unplaced", "cluster", nil, func(*world, *tree.Commit) string { return "elsewhere" }},
		"with files of a branch": {"not-landed", "cluster", nil, func(w *world, _ *tree.Commit) string {
			c := w.push(builder)
			w.Git.Head = c.Parents[0]
			return c.Hash
		}},
		"other files, and no reason": {"wrong-code", "ci", nil, func(w *world, _ *tree.Commit) string { return w.Git.Head }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			b := w.brief("01", func(b *tree.Brief) { b.Checks[0].Class, b.Checks[0].Needs = c.class, c.needs })
			w.push(builder)
			w.deliver(b, builder)
			w.state(b, fact.Implemented)
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Checks[0].Main = c.main(w, DeliveredBy(w.Tree, b.ID))
			w.add(b, e, e.By)
			if c.code == "" {
				allowed(t, w, b.ID, fact.Verified)
			} else {
				refused(t, w, b.ID, fact.Verified, c.code)
			}
		})
	}
}

// Only one person may accept a run that lacks its proof, whoever else the roster maps. A no is
// everybody's.
func TestOnlyTheOwnerAcceptsARun(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(s accepting, line string)
		code string
	}{
		"the owner":                {do: func(s accepting, line string) { s.say(s.b, ada, line) }},
		"another mapped person":    {do: func(s accepting, line string) { s.say(s.b, bob, line) }, code: "not-owner"},
		"both":                     {do: func(s accepting, line string) { s.say(s.b, ada, line); s.say(s.b, bob, line) }},
		"another says no after it": {do: func(s accepting, line string) { s.say(s.b, ada, line); s.say(s.b, bob, "reject x/01 unshown") }, code: "approval-refused"},
		"the login of the owner on another account": {do: func(s accepting, line string) {
			s.Config.Bless.UID = bob.UID
			s.say(s.b, ada, line)
		}, code: "not-owner"},
		"the account of the owner under another login": {do: func(s accepting, line string) {
			s.Config.Bless.Login = "eve"
			s.say(s.b, ada, line)
		}, code: "not-owner"},
		"the roster names no owner": {do: func(s accepting, line string) {
			s.Config.Bless = fact.Actor{}
			s.say(s.b, ada, line)
		}, code: "owner-unknown"},
		"the owner has no account id": {do: func(s accepting, line string) {
			s.Config.Bless.UID = 0
			s.say(s.b, ada, line)
		}, code: "owner-unknown"},
		"an app for the owner": {do: func(s accepting, line string) {
			by := ada
			by.For = "ada"
			s.say(s.b, by, line)
		}, code: "not-fail-first"},
		"an app": {do: func(s accepting, line string) { s.say(s.b, verifier, line) }, code: "not-fail-first"},
		"the owner is not mapped": {do: func(s accepting, line string) {
			s.Config.Bless = fact.Actor{Login: "cyd-login", UID: 3, Kind: "human"}
			s.say(s.b, ada, line)
		}, code: "owner-unknown"},
	} {
		for kind, is := range map[string]fact.CheckResult{"never ran": noLogin, "lacks its proof": {Result: fact.Pass}} {
			t.Run(name+", "+kind, func(t *testing.T) {
				s := newAccepting()
				if is.Result == fact.Pass {
					s.b.Checks[0].Class, is.Main = "cluster", s.Git.Head
				}
				s.run(verifier, is)
				c.do(s, s.line())
				g := New(s.Tree)
				why, _ := g.subject(s.b).found(s.b.Checks[0])
				if (len(why) == 0) != (c.code == "") || (g.Taken(s.b, s.b.Checks[0]) != nil) != (c.code == "") {
					t.Fatalf("got %q, want %q", codes(why), c.code)
				}
				// A check that never ran says the reason in the words of its own refusal.
				if c.code != "" && is.Result == fact.Pass && !has(why, c.code) || c.code == "owner-unknown" && !has(why, c.code) {
					t.Errorf("got %q, want %q", codes(why), c.code)
				}
			})
		}
	}
}

func judged(t *testing.T, w *world, b *tree.Brief, code string) {
	t.Helper()
	if v := New(w.Tree).Decide(b.ID, fact.Verified); (v.Result == fact.Pass) != (code == "") || code != "" && !has(v.Reasons, code) {
		t.Errorf("got %s (%s), want %q", v.Result, codes(v.Reasons), code)
	}
}

// What a person accepts keeps three conditions, each with a test of its own:
//   - the card says of such a check that it never ran and who accepted it, and no reader of the
//     answers can take it for a pass (TestTheCardSaysWhatAPersonTook, and TestAccepted in cards)
//   - a later real run always takes the place of the acceptance (TestARealRunEndsWhatAPersonTook)
//   - what does not count lifts nothing: only a run that counts ends a failure
//     (TestOnlyWhatCountsEndsAFailure)

// accepting is a brief with one risk-bearing check of a host, signed off by a person. run records what
// the check did, by whom, and line is how a person takes the newest record.
type accepting struct {
	*world
	b *tree.Brief
}

var noLogin = fact.CheckResult{Result: fact.Held, Blocker: &fact.Blocker{Kind: "environment", Ref: "needs a cluster", Lacks: fact.LacksLogin}}

// owned is a world whose roster names ada as the one whose word authorises. bob is mapped as well.
func owned() *world {
	w := newWorld()
	w.Config.Bless, w.Config.Humans["bob"] = ada, bob
	return w
}

var bob = fact.Actor{Login: "bob-login", UID: 2, Kind: "human"}

func newAccepting() accepting {
	w := owned()
	b := w.brief("01", func(b *tree.Brief) {
		b.Gate, b.Checks[0].Class, b.Checks[0].Tags = "human", "host", []string{"risk-bearing"}
	})
	w.push(builder)
	w.deliver(b, builder)
	w.state(b, fact.Implemented)
	w.say(b, ada, "approve x/01 delivery")
	return accepting{w, b}
}

func (s accepting) run(by fact.Actor, r fact.CheckResult) {
	e := s.result(s.b, r.Result, s.Git.Head)
	e.By = by
	if r.ID = s.b.Checks[0].ID; r.Result == fact.Pass || r.Result == fact.Fail {
		r.Output = "sha256:0"
	}
	r.Hash = s.b.Checks[0].Hash()
	e.Run.Checks[0] = r
	s.add(s.b, e, e.By)
}

func (s accepting) line() string {
	return "approve x/01 unshown " + recordDigest(&s.b.Events[len(s.b.Events)-1])
}

func TestTheCardSaysWhatAPersonTook(t *testing.T) {
	inCluster := fact.CheckResult{Result: fact.Pass}
	for name, c := range map[string]struct {
		is    fact.CheckResult
		class string
		take  bool
		code  string
	}{
		"it never ran":         {is: noLogin, take: true, code: cards.NotRun},
		"it never ran, no yes": {is: noLogin, code: "blocked"},
		"without its proof":    {is: inCluster, class: "cluster", take: true, code: cards.Unproven},
		"by a forged base":     {is: fact.CheckResult{Result: fact.Held, Base: fact.Fail, Blocker: noLogin.Blocker}, take: true, code: cards.NotRun},
		"it passed":            {is: fact.CheckResult{Result: fact.Pass, Base: fact.Fail}, code: cards.Passed},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAccepting()
			if c.class != "" {
				s.b.Checks[0].Class, c.is.Main = c.class, s.Git.Head
			}
			s.run(verifier, c.is)
			if c.take {
				s.say(s.b, ada, s.line())
			}
			got := New(s.Tree).Answers(s.b)[0]
			if got.Code != c.code || (got.By == "ada") != c.take || c.take && (got.Why == "" || got.Fell) {
				t.Errorf("%+v, want %s", got, c.code)
			}
			s.state(s.b, fact.Verified)
			want := map[bool][]string{true: {c.code}}[c.take]
			v, despite := New(s.Tree).Closure(s.b)
			if (v.Result == fact.Pass) != (c.take || c.code == cards.Passed) || codes(despite) != strings.Join(want, " ") {
				t.Errorf("the proof: %s (%s) in spite of %v", v.Result, codes(v.Reasons), despite)
			}
		})
	}
}

func TestARealRunEndsWhatAPersonTook(t *testing.T) {
	for name, c := range map[string]struct {
		by   fact.Actor
		is   fact.CheckResult
		code string
	}{
		"it passes without the work":    {verifier, fact.CheckResult{Result: fact.Pass, Base: fact.Pass}, "proves-nothing"},
		"nobody knows without the work": {verifier, fact.CheckResult{Result: fact.Pass}, "not-fail-first"},
		"held without the work":         {verifier, fact.CheckResult{Result: fact.Pass, Base: fact.Held}, "not-fail-first"},
		"it failed":                     {verifier, fact.CheckResult{Result: fact.Fail}, "check-fail"},
		"it did not start again":        {verifier, noLogin, "check-held"},
		"it counts":                     {verifier, fact.CheckResult{Result: fact.Pass, Base: fact.Fail}, ""},
		"a pass of the builder":         {builder, fact.CheckResult{Result: fact.Pass, Base: fact.Fail}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAccepting()
			s.run(verifier, noLogin)
			s.say(s.b, ada, s.line())
			judged(t, s.world, s.b, "")
			s.run(c.by, c.is)
			judged(t, s.world, s.b, c.code)
		})
	}
	// Nor does a second run that did not start bring an older word back.
	s := newAccepting()
	s.run(verifier, noLogin)
	s.run(verifier, fact.CheckResult{Result: fact.Pass, Base: fact.Pass})
	s.run(verifier, noLogin)
	s.say(s.b, ada, s.line())
	judged(t, s.world, s.b, "")
}

func TestOnlyWhatCountsEndsAFailure(t *testing.T) {
	failed, passed := fact.CheckResult{Result: fact.Fail}, fact.CheckResult{Result: fact.Pass, Base: fact.Fail}
	for name, c := range map[string]struct {
		do   func(s accepting)
		code string
	}{
		"a pass that counts":    {func(s accepting) { s.run(verifier, failed); s.run(verifier, passed) }, ""},
		"a pass of the builder": {func(s accepting) { s.run(verifier, failed); s.run(builder, passed) }, "check-held"},
		"a pass that shows nothing": {func(s accepting) {
			s.run(verifier, failed)
			s.run(verifier, fact.CheckResult{Result: fact.Pass, Base: fact.Pass})
		}, "check-held"},
		"nothing": {func(s accepting) { s.run(verifier, failed) }, "check-held"},
		"a failure without a word on any check": {func(s accepting) {
			s.run(verifier, failed)
			s.b.Events[len(s.b.Events)-1].Run.Checks = nil
		}, "check-held"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAccepting()
			c.do(s)
			s.run(verifier, noLogin)
			s.say(s.b, ada, s.line())
			judged(t, s.world, s.b, c.code)
		})
	}
}

// One line accepts a whole run, so whoever is asked for it hears which checks that is.
func TestAPersonHearsWhatOneLineAccepts(t *testing.T) {
	w := owned()
	b := w.brief("01", func(b *tree.Brief) {
		b.Checks[0].Class = "host"
		for _, id := range []string{"b", "c"} {
			c := b.Checks[0]
			c.ID = id
			b.Checks = append(b.Checks, c)
		}
	})
	w.push(builder)
	w.deliver(b, builder)
	w.state(b, fact.Implemented)
	e := w.result(b, fact.Held, w.Git.Head)
	for i, c := range b.Checks {
		e.Run.Checks[i] = noLogin
		e.Run.Checks[i].ID, e.Run.Checks[i].Hash = c.ID, c.Hash()
	}
	e.Run.Checks[2].Blocker = &fact.Blocker{Kind: "environment", Ref: "wait for it"}
	w.add(b, e, e.By)
	why := New(w.Tree).Decide(b.ID, fact.Verified).Reasons
	i := slices.IndexFunc(why, func(r Reason) bool { return strings.Contains(r.Detail, "unshown") })
	if i < 0 || !strings.Contains(why[i].Detail, b.Checks[0].ID+", b of") || strings.Contains(why[i].Detail, "b, c") {
		t.Errorf("%+v", why)
	}
}

// A check of the cluster has no run without the work. The refusal prints the line by which a person
// takes the run as it is, and that line as printed is enough, for this run alone. It is no proof:
// beside it a person must have signed off, or another command must have failed first.
func TestAPersonTakesWhatTheClusterCannotShow(t *testing.T) {
	another := strings.Repeat("0", len(fact.Sum(nil)))
	delivered := func(b *tree.Brief) int {
		return b.Events[slices.IndexFunc(b.Events, func(e fact.Event) bool { return e.Delivery != nil })].Delivery.PR
	}
	for name, c := range map[string]struct {
		class string
		base  fact.Result
		do    func(w *world, b *tree.Brief, line string, again func())
		code  string
	}{
		"the line as printed": {do: func(w *world, b *tree.Brief, line string, _ func()) { w.say(b, ada, line) }},
		"on the pull request": {do: func(w *world, b *tree.Brief, line string, _ func()) { w.on(delivered(b), ada, line) }},
		"in the second of two lines": {do: func(w *world, b *tree.Brief, line string, _ func()) {
			w.say(b, ada, "approve x/01 unshown "+another+"\n"+line)
		}},
		"several on one line": {do: func(w *world, b *tree.Brief, line string, _ func()) {
			w.say(b, ada, strings.Replace(line, "unshown", "unshown "+another, 1))
		}},
		"beside a no to another run": {do: func(w *world, b *tree.Brief, line string, _ func()) {
			w.say(b, ada, "reject x/01 unshown "+another)
			w.say(b, ada, "approve x/01 delivery") // which the no took back
			w.say(b, ada, line)
		}},
		"no sign-off": {do: func(w *world, b *tree.Brief, line string, _ func()) {
			w.Forge.Issues[7].Comments = tree.Read[tree.Comment]()
			w.say(b, ada, line)
		}, code: "no-difference"},
		"nobody":    {do: func(*world, *tree.Brief, string, func()) {}, code: "not-fail-first"},
		"an app":    {do: func(w *world, b *tree.Brief, line string, _ func()) { w.say(b, verifier, line) }, code: "not-fail-first"},
		"condition": {do: func(w *world, b *tree.Brief, line string, _ func()) { w.say(b, ada, line+" if it holds") }, code: "not-fail-first"},
		"no digest": {do: func(w *world, b *tree.Brief, _ string, _ func()) { w.say(b, ada, "approve x/01 unshown") }, code: "not-fail-first"},
		"no scope":  {do: func(w *world, b *tree.Brief, _ string, _ func()) { w.say(b, ada, "approve x/01") }, code: "not-fail-first"},
		"with a no in the same comment": {do: func(w *world, b *tree.Brief, line string, _ func()) {
			w.say(b, ada, line+"\nreject x/01 unshown")
		}, code: "approval-refused"},
		"a later no": {do: func(w *world, b *tree.Brief, line string, _ func()) {
			w.say(b, ada, line)
			w.say(b, ada, "reject x/01 unshown")
		}, code: "approval-refused"},
		"a later no on the pull request": {do: func(w *world, b *tree.Brief, line string, _ func()) {
			w.say(b, ada, line)
			w.on(delivered(b), ada, strings.Replace(line, "approve", "reject", 1))
		}, code: "approval-refused"},
		"the run itself is refused": {do: func(w *world, b *tree.Brief, line string, _ func()) {
			w.say(b, ada, line)
			w.on(delivered(b), ada, strings.Replace(strings.Replace(line, "approve", "reject", 1), "unshown", "run", 1))
		}, code: "approval-refused"},
		"a newer run": {do: func(w *world, b *tree.Brief, line string, again func()) {
			w.say(b, ada, line)
			w.push(builder, "tools/probe.sh")
			again()
		}, code: "not-fail-first"},
		"nobody knows who ran it": {do: func(w *world, b *tree.Brief, line string, _ func()) {
			w.say(b, ada, line)
			for _, c := range w.Forge.Commits {
				c.Verified = false
			}
		}, code: "runner-unconfirmed"},
		"not of the cluster":      {class: "ci", do: func(w *world, b *tree.Brief, line string, _ func()) { w.say(b, ada, line) }, code: "not-fail-first"},
		"passes without the work": {base: fact.Pass, do: func(w *world, b *tree.Brief, line string, _ func()) { w.say(b, ada, line) }, code: "proves-nothing"},
		"held without the work":   {base: fact.Held, do: func(w *world, b *tree.Brief, line string, _ func()) { w.say(b, ada, line) }, code: "not-fail-first"},
	} {
		t.Run(name, func(t *testing.T) {
			w := owned()
			b := w.brief("01", func(b *tree.Brief) {
				b.Checks[0].Class, b.Checks[0].Tags, b.Gate = cmp.Or(c.class, "cluster"), []string{"risk-bearing"}, "human"
			})
			w.push(builder)
			w.deliver(b, builder)
			w.state(b, fact.Implemented)
			w.say(b, ada, "approve x/01 delivery")
			run := func() {
				e := w.result(b, fact.Pass, w.Git.Head)
				if e.Run.Checks[0].Base = c.base; c.class == "" {
					e.Run.Checks[0].Main = w.Git.Head
				}
				w.add(b, e, e.By)
			}
			run()
			line := "approve x/01 unshown " + recordDigest(&b.Events[len(b.Events)-1])
			if v := New(w.Tree).Decide(b.ID, fact.Verified); c.class == "" && c.base == fact.Unknown && !slices.ContainsFunc(v.Reasons, func(r Reason) bool { return r.Owner == "human" && strings.Contains(r.Detail, `"`+line+`"`) }) {
				t.Fatalf("it does not print the line: %+v", v)
			}
			c.do(w, b, line, run)
			judged(t, w, b, c.code)
		})
	}
}

// Whoever moves a check into the cluster loses what was known of it, and the person who is asked to
// take it hears of that, also when the check got a new name.
func TestAPersonHearsWhatWasKnown(t *testing.T) {
	says := map[string]string{}
	for _, id := range []string{"1", "1b"} {
		for _, before := range []fact.Result{fact.Unknown, fact.Fail, fact.Pass} {
			w := owned()
			b := w.brief("01", func(b *tree.Brief) { b.Checks[0].Tags = []string{"risk-bearing"} })
			w.push(builder)
			w.deliver(b, builder)
			w.state(b, fact.Implemented)
			e := w.result(b, fact.Pass, w.Git.Head)
			e.Run.Checks[0].Base = before
			w.add(b, e, e.By)
			b.Checks[0].Class, b.Checks[0].ID = "cluster", id
			e = w.result(b, fact.Pass, w.Git.Head)
			e.Run.Checks[0].Main, e.Run.Checks[0].Base = w.Git.Head, fact.Unknown
			w.add(b, e, e.By)
			judged(t, w, b, "not-fail-first")
			why, _, _ := strings.Cut(New(w.Tree).Decide(b.ID, fact.Verified).Reasons[0].Detail, "Command")
			if says[id+why] != "" {
				t.Errorf("%s says the same as %s: %q", id+before.String(), says[id+why], why)
			}
			says[id+why] = id + before.String()
		}
	}
}

// A command that did not start, because nothing here can start it, may be taken by a person as well.
// It is no pass, and one that ran and failed is nobody's choice.
func TestAPersonTakesWhatDidNotRun(t *testing.T) {
	stopped := func(kind, lacks string) fact.CheckResult {
		return fact.CheckResult{Result: fact.Held, Blocker: &fact.Blocker{Kind: kind, Ref: "needs a cluster", Lacks: lacks}}
	}
	for name, c := range map[string]struct {
		class  string
		before *fact.CheckResult
		is     fact.CheckResult
		by     fact.Actor
		risk   bool
		signed bool
		code   string
	}{
		"no login":             {is: stopped("environment", fact.LacksLogin), by: ada},
		"no such machine":      {is: stopped("environment", fact.LacksMachine), by: ada},
		"after a pass":         {is: stopped("environment", fact.LacksLogin), before: &fact.CheckResult{Result: fact.Pass, Base: fact.Fail, Output: "sha256:0"}, by: ada},
		"after a failure":      {is: stopped("environment", fact.LacksLogin), before: &fact.CheckResult{Result: fact.Fail, Output: "sha256:0"}, by: ada, code: "check-held"},
		"an app":               {is: stopped("environment", fact.LacksLogin), by: verifier, code: "check-held"},
		"another run would do": {is: stopped("environment", ""), by: ada, code: "check-held"},
		"in its own words":     {is: stopped("environment", "patience"), by: ada, code: "check-held"},
		"it is wrong":          {is: stopped("check-definition", ""), by: ada, code: "check-held"},
		"nobody knows":         {is: fact.CheckResult{Blocker: &fact.Blocker{Kind: "environment", Lacks: fact.LacksLogin}}, by: ada, code: "check-unknown"},
		"it failed":            {is: fact.CheckResult{Result: fact.Fail, Output: "sha256:0", Blocker: &fact.Blocker{Kind: "environment", Lacks: fact.LacksLogin}}, by: ada, code: "check-fail"},
		"a model's":            {class: "model", is: stopped("environment", fact.LacksLogin), by: ada, code: "check-held"},
		"a risk":               {is: stopped("environment", fact.LacksLogin), by: ada, risk: true, code: "no-difference"},
		"a risk, signed off":   {is: stopped("environment", fact.LacksLogin), by: ada, risk: true, signed: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := owned()
			b := w.brief("01", func(b *tree.Brief) {
				if b.Checks[0].Class = cmp.Or(c.class, "host"); c.risk {
					b.Gate, b.Checks[0].Tags = "human", []string{"risk-bearing"}
				}
			})
			w.push(builder)
			w.deliver(b, builder)
			w.state(b, fact.Implemented)
			run := func(r fact.CheckResult) {
				e := w.result(b, r.Result, w.Git.Head)
				r.ID, r.Hash = b.Checks[0].ID, b.Checks[0].Hash()
				if c.class == "model" { // its command stopped, and the model spoke all the same
					r.Answer = &fact.Answer{Asked: b.Checks[0].Asked(), Path: "app/main.go", Lines: "1", Reason: "it is"}
				}
				e.Run.Checks[0] = r
				w.add(b, e, e.By)
			}
			if c.before != nil {
				run(*c.before)
			}
			run(c.is)
			if c.signed {
				w.say(b, ada, "approve x/01 delivery")
			}
			judged(t, w, b, "check-"+c.is.Result.String())
			line := "approve x/01 unshown " + recordDigest(&b.Events[len(b.Events)-1])
			if says := strings.Contains(New(w.Tree).Decide(b.ID, fact.Verified).Reasons[len(New(w.Tree).Decide(b.ID, fact.Verified).Reasons)-1].Detail, line); c.code == "" && !c.signed && !says {
				t.Error("it does not print the line")
			}
			mine := c.code == "" || c.code == "no-difference" || c.by.UID == verifier.UID
			if says := New(w.Tree).Untaken(b); strings.Contains(says, line) != mine || !mine && says != "" {
				t.Errorf("a person is asked %q", says)
			}
			w.say(b, c.by, line)
			taken := New(w.Tree).Taken(b, b.Checks[0])
			if says := New(w.Tree).Untaken(b); (says != "") != (mine && taken == nil) {
				t.Errorf("after the answer a person is asked %q", says)
			}
			if (taken != nil) != (c.code == "" || c.code == "no-difference") || taken != nil && (taken.By != "ada" || taken.NotRun == "") {
				t.Errorf("taken: %+v", taken)
			}
			if c.code != "" {
				judged(t, w, b, c.code)
				return
			}
			judged(t, w, b, "")
			if r, _ := New(w.Tree).Counted(b).Covered(); r == fact.Pass {
				t.Error("it reads as a pass")
			}
		})
	}
}

// A word that is no kind of approval narrows nothing: a no with it is a no to the brief.
func TestANoWithAnyOtherWord(t *testing.T) {
	w, b := ready()
	w.say(b, ada, "approve x/1 delivery")
	allowed(t, w, b.ID, fact.Done)
	w.say(b, ada, "reject x/01 unproven")
	refused(t, w, b.ID, fact.Done, "approval-refused")
}
