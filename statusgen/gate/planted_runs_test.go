package gate

import (
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// As in planted_test.go, for what a run shows and who may say so.

func TestWhichRunsAPersonTakes(t *testing.T) {
	asks := fact.Check{ID: "1", Class: "cluster", Run: "kubectl get pods", Tags: []string{"live"}}
	here, plain, words := asks, asks, asks
	here.Run, here.Class, plain.Tags, words.Class = "go test ./...", "ci", nil, "human"
	passed := fact.CheckResult{ID: "1", Result: fact.Pass, Base: fact.Unknown}
	with := func(f func(*fact.CheckResult)) fact.CheckResult { r := passed; f(&r); return r }
	for name, c := range map[string]struct {
		c     fact.Check
		r     fact.CheckResult
		basis fact.Basis
		want  bool
	}{
		"nothing there can show the proof":  {asks, passed, fact.Recorded, true},
		"it had no login":                   {asks, noLogin, fact.Recorded, true},
		"no login, and it ran nothing here": {here, noLogin, fact.Recorded, true},
		"it failed":                         {asks, with(func(r *fact.CheckResult) { r.Result = fact.Fail }), fact.Recorded, false},
		"its proof is there":                {asks, with(func(r *fact.CheckResult) { r.Base = fact.Fail }), fact.Recorded, false},
		"it proved nothing":                 {asks, with(func(r *fact.CheckResult) { r.Base = fact.Pass }), fact.Recorded, false},
		"it owes no proof":                  {plain, passed, fact.Recorded, false},
		"the proof can be had":              {here, passed, fact.Recorded, false},
		"it is no command":                  {words, passed, fact.Recorded, false},
		"from before the conversion":        {asks, passed, fact.Imported, false},
		"it was held for something else":    {asks, fact.CheckResult{ID: "1", Result: fact.Held, Blocker: &fact.Blocker{Kind: "environment"}}, fact.Recorded, false},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		s := New(w.Tree).subject(b)
		if got := s.byPerson(&fact.Event{Basis: c.basis}, c.c, c.r); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// Only a command that passed with the work and failed without it was seen to fall.
func TestWhatWasSeenToFall(t *testing.T) {
	c := fact.Check{ID: "1", Class: "ci", Run: "go test ./..."}
	judge, none := c, c
	judge.Class, none.Run = "model", ""
	fell := fact.CheckResult{ID: "1", Result: fact.Pass, Base: fact.Fail}
	other, failed, still := fell, fell, fell
	other.ID, failed.Result, still.Base = "2", fact.Fail, fact.Pass
	for name, x := range map[string]struct {
		c     fact.Check
		r     fact.CheckResult
		basis fact.Basis
		want  bool
	}{
		"it fell":                              {c, fell, fact.Imported, true},
		"another check did":                    {c, other, fact.Imported, false},
		"it fails with the work too":           {c, failed, fact.Imported, false},
		"it passes without the work":           {c, still, fact.Imported, false},
		"a model's answer":                     {judge, fell, fact.Imported, false},
		"no command":                           {none, fell, fact.Imported, false},
		"recorded, without a commit before it": {c, fell, fact.Recorded, false},
	} {
		w := newWorld()
		s := New(w.Tree).subject(w.brief("1", nil))
		if got := s.fell(x.c, &fact.Event{Basis: x.basis, Run: &fact.Run{Checks: []fact.CheckResult{x.r}}}); got != x.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestWhoIsStrongEnough(t *testing.T) {
	model := fact.Actor{Login: "v[bot]", UID: 13, Kind: "app", For: "ada"}
	for name, c := range map[string]struct {
		by          fact.Actor
		tier, model string
		basis       fact.Basis
		code        string
	}{
		"a listed model, dispatched as strong": {model, "strong", "big-one", fact.Recorded, ""},
		"a listed model, dispatched as weak":   {model, "weak", "big-one", fact.Recorded, "weak-tier"},
		"a model that is not listed":           {model, "strong", "small-one", fact.Recorded, "weak-tier"},
		"a model without a name":               {model, "strong", "", fact.Recorded, "tier-unknown"},
		"nothing was said":                     {model, "", "", fact.Recorded, "tier-unknown"},
		"an old record that says nothing":      {model, "", "", fact.Imported, ""},
		"an old record that says weak":         {model, "weak", "", fact.Imported, "weak-tier"},
		"a person":                             {ada, "", "", fact.Recorded, ""},
		"a person of no number":                {fact.Actor{Login: "eve-login", Kind: "human"}, "", "", fact.Recorded, "tier-unknown"},
	} {
		w := newWorld()
		w.Config.Strong = []string{"big-one"}
		w.Config.Humans["eve"] = fact.Actor{Login: "eve-login", Kind: "human"}
		s := New(w.Tree).subject(w.brief("1", guardedBrief))
		if got := codes(s.strongEnough(&fact.Event{By: c.by, Basis: c.basis, Run: &fact.Run{Tier: c.tier, Model: c.model}}, "")); got != c.code {
			t.Errorf("%s: %q, want %q", name, got, c.code)
		}
	}
}

// A run that failed because of one check says nothing of the others.
func TestAFailureIsOfItsCheck(t *testing.T) {
	w := newWorld()
	b := w.brief("1", func(b *tree.Brief) { b.Checks = []fact.Check{testCheck("1"), testCheck("2")} })
	w.deliver(b, builder)
	e := w.result(b, fact.Pass, w.Git.Head)
	e.Run.Checks[1].Result, e.Run.Verdict = fact.Fail, fact.Fail
	w.add(b, e, e.By)
	s := New(w.Tree).subject(b)
	for i, want := range []bool{false, true} {
		if got := s.failedBefore(b.Checks[i], s.runs()); got != want {
			t.Errorf("check %s failed before: %v", b.Checks[i].ID, got)
		}
	}
}

func TestWhoMayReview(t *testing.T) {
	w := newWorld()
	w.Config.Humans["eve"], w.Config.Bots["reviewer"] = fact.Actor{Login: "eve-login", Kind: "human"}, fact.Actor{Login: "r[bot]"}
	g := New(w.Tree)
	for a, want := range map[fact.Actor]bool{ada: true, {Login: "eve-login", Kind: "human"}: false, {Login: "r[bot]"}: false, mallory: false} {
		if g.mayReview(a) != want {
			t.Errorf("%s: not %v", a.Login, want)
		}
	}

	// A roster that knows no person still has its reviewer.
	w = newWorld()
	b := w.brief("1", nil)
	w.deliver(b, builder)
	w.review(b, reviewer)
	w.Config.Humans = nil
	allowed(t, w, b.ID, fact.Implemented)
}

// Another agent may approve a changed check where no person decides, and where it comes without work.
func TestWhoseChecksAnAgentMayApprove(t *testing.T) {
	for name, c := range map[string]struct {
		guarded bool
		files   []string
		want    bool
	}{
		"the page alone":     {false, nil, true},
		"and its script":     {false, []string{"docs/streams/x/verify.d/a.sh"}, true},
		"and some work":      {false, []string{"app/main.go"}, false},
		"and a study":        {false, []string{"docs/streams/x/study.md"}, false},
		"of a guarded brief": {true, nil, false},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) {
			if c.guarded {
				guardedBrief(b)
			}
		})
		w.deliver(b, builder)
		w = w.branch()
		w.push(builder, append(c.files, b.Path)...)
		if got := New(w.Tree).subject(w.ByID[b.ID]).agentsMay([]fact.CheckChange{{Check: "1"}}); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// Whoever opened the change that carries the record of an edit made that edit too.
func TestAnEditIsAlsoOfWhoOpenedItsChange(t *testing.T) {
	for opener, code := range map[fact.Actor]string{ada: "own-approval", writer: ""} {
		w := newWorld()
		b := w.brief("1", nil)
		w.add(b, reworded("1"), builder)
		c := w.Git.ByHash[w.Git.Head]
		c.PR = 60
		w.Forge.PRs[60] = &tree.PR{Number: 60, State: "closed", Merge: c.Hash, Author: opener, MergedAt: c.At, BodyRead: true, Comments: tree.Read[tree.Comment]()}
		w.squashed(c, opener)
		approveNow(w, b, ada)
		if got := codes(New(w.Tree).subject(b).editsHeld()); got != code {
			t.Errorf("opened by %s: %q, want %q", opener.Login, got, code)
		}
	}
}

// Whoever reads the card sees the last failure of this check, and not one of another check or of other words.
func TestTheLastFailureIsOfThisCheck(t *testing.T) {
	one, two := testCheck("1"), testCheck("2")
	stopped := &fact.Blocker{Kind: "environment", Ref: "no disk"}
	old := func(b *fact.Blocker) fact.CheckResult {
		return fact.CheckResult{ID: "1", Hash: two.Hash(), Result: fact.Fail, Blocker: b}
	}
	is := func(c fact.Check, r fact.Result) fact.CheckResult {
		return fact.CheckResult{ID: c.ID, Hash: c.Hash(), Result: r}
	}
	for name, c := range map[string]struct {
		runs []fact.Run // oldest first
		want int        // of them, from 1; 0 is none
	}{
		"it failed":                       {[]fact.Run{{Checks: []fact.CheckResult{is(one, fact.Fail)}}}, 1},
		"another did":                     {[]fact.Run{{Checks: []fact.CheckResult{is(two, fact.Fail)}}}, 0},
		"another did since":               {[]fact.Run{{Checks: []fact.CheckResult{is(one, fact.Fail)}}, {Checks: []fact.CheckResult{is(two, fact.Fail)}}}, 1},
		"another was held since":          {[]fact.Run{{Checks: []fact.CheckResult{is(one, fact.Fail)}}, {Checks: []fact.CheckResult{is(two, fact.Held)}}}, 1},
		"another stopped":                 {[]fact.Run{{Checks: []fact.CheckResult{{ID: "2", Hash: two.Hash(), Result: fact.Fail, Blocker: stopped}}}}, 0},
		"it was held since":               {[]fact.Run{{Checks: []fact.CheckResult{is(one, fact.Fail)}}, {Checks: []fact.CheckResult{is(one, fact.Held)}}}, 0},
		"it passed since":                 {[]fact.Run{{Checks: []fact.CheckResult{is(one, fact.Fail)}}, {Verdict: fact.Pass, Checks: []fact.CheckResult{is(one, fact.Pass)}}}, 1},
		"in other words":                  {[]fact.Run{{Checks: []fact.CheckResult{old(nil)}}}, 0},
		"in other words, stopped":         {[]fact.Run{{Checks: []fact.CheckResult{old(stopped)}}}, 1},
		"in other words, the run stopped": {[]fact.Run{{Blocker: stopped, Checks: []fact.CheckResult{old(nil)}}}, 1},
	} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Checks = []fact.Check{one, two} })
		for i := range c.runs {
			w.add(b, fact.Event{Kind: fact.KRun, By: verifier, Run: &c.runs[i]}, verifier)
		}
		got := 0
		if e := New(w.Tree).subject(b).failedLast(one); e != nil {
			got = 1 + slices.IndexFunc(c.runs, func(r fact.Run) bool { return &r.Checks[0] == &e.Run.Checks[0] })
		}
		if got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

func TestWhichRunPasses(t *testing.T) {
	one, two := testCheck("1"), testCheck("2")
	run := func(v fact.Result, rs ...fact.CheckResult) *fact.Event {
		return &fact.Event{Kind: fact.KRun, Run: &fact.Run{Verdict: v, Checks: rs}}
	}
	for name, c := range map[string]struct {
		e    *fact.Event
		want bool
	}{
		"it passed":      {run(fact.Pass, fact.CheckResult{ID: "1", Hash: one.Hash(), Result: fact.Pass}), true},
		"no run":         {nil, false},
		"it failed":      {run(fact.Fail, fact.CheckResult{ID: "1", Hash: one.Hash(), Result: fact.Fail}), false},
		"in other words": {run(fact.Pass, fact.CheckResult{ID: "1", Hash: two.Hash(), Result: fact.Pass}), false},
		"another check":  {run(fact.Pass, fact.CheckResult{ID: "2", Hash: one.Hash(), Result: fact.Pass}), false},
		"the run failed": {run(fact.Fail, fact.CheckResult{ID: "1", Hash: one.Hash(), Result: fact.Pass}), false},
	} {
		if got := passes(c.e, one); got != c.want {
			t.Errorf("%s: %t", name, got)
		}
	}
}
