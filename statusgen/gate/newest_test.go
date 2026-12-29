package gate

import (
	"slices"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Where the newest pass does not count, the gate says why it does not, and with which comment it would:
// what an older run said is only told with it, and makes nothing better.
func TestTheNewestPassSaysWhyItDoesNotCount(t *testing.T) {
	type doing func(w *world, b *tree.Brief)
	run := func(by fact.Actor, res fact.Result, change func(*fact.Event)) doing {
		return func(w *world, b *tree.Brief) {
			e := w.result(b, res, w.Git.Head)
			e.By = by
			if change != nil {
				change(&e)
			}
			w.add(b, e, by)
		}
	}
	passed := run(verifier, fact.Pass, nil)
	around := func(before, after bool) doing { // whether the check read then as it does now
		return func(w *world, b *tree.Brief) {
			other := b.Checks[0]
			other.Run = "true"
			at := func(same bool) []fact.Check {
				if same {
					return b.Checks
				}
				return []fact.Check{other}
			}
			w.AroundBy(func(*tree.Brief, *tree.Commit) ([]fact.Check, []fact.Check, error) { return at(before), at(after), nil })
		}
	}
	const comment = "approve x/1 check-change "
	refusals := map[string]struct {
		do   []doing
		code string
		says string
	}{
		"changed since":      {[]doing{around(false, false), passed}, "changed-since", comment},
		"written with it":    {[]doing{around(false, true), passed}, "author-added", comment},
		"the builder's own":  {[]doing{run(builder, fact.Pass, nil)}, "own-work", "wrote the delivery"},
		"a weak model":       {[]doing{func(_ *world, b *tree.Brief) { b.Risk.Irreversible = true }, run(verifier, fact.Pass, func(e *fact.Event) { e.Run.Model = "small" })}, "weak-tier", "small"},
		"shows nothing":      {[]doing{func(_ *world, b *tree.Brief) { b.Risk.Irreversible = true }, run(verifier, fact.Pass, func(e *fact.Event) { e.Run.Checks[0].Base = fact.Pass })}, "proves-nothing", "without the delivery"},
		"on older code":      {[]doing{passed, func(w *world, b *tree.Brief) { w.deliver(b, builder) }}, "wrong-code", "latest delivery"},
		"without its output": {[]doing{run(verifier, fact.Pass, func(e *fact.Event) { e.Run.Checks[0].Output = "" })}, "no-witness", "output"},
	}
	older := map[string]struct {
		do   doing
		res  fact.Result
		says string
	}{
		"failed":     {run(verifier, fact.Fail, nil), fact.Fail, "the answer before that run was fail"},
		"held":       {run(verifier, fact.Held, nil), fact.Held, "the answer before that run was held"},
		"unreadable": {run(verifier, fact.Unknown, nil), fact.Unknown, "the answer before that run was unknown"},
		"fell as a whole": {run(verifier, fact.Fail, func(e *fact.Event) { e.Run.Checks = nil }), fact.Fail,
			"the answer before that run was fail"},
		"blocked": {run(verifier, fact.Held, func(e *fact.Event) { stop(e, fact.Held) }), fact.Held, "before that run it was blocked: environment"},
		"blocked as it read before": {run(verifier, fact.Held, func(e *fact.Event) { stop(e, fact.Held); e.Run.Checks[0].Hash = "sha256:before" }), fact.Held,
			"before that run it was blocked: environment"},
	}
	for what, r := range refusals {
		for was, o := range older {
			t.Run(was+", then a pass, "+what, func(t *testing.T) {
				judge := func(first doing) (*world, *tree.Brief, []Reason) {
					w := newWorld()
					b := w.brief("1", nil)
					w.deliver(b, builder)
					for _, do := range append([]doing{first}, r.do...) {
						do(w, b)
					}
					return w, b, New(w.Tree).subject(b).answer(b.Checks[0])
				}
				_, _, alone := judge(func(*world, *tree.Brief) {})
				w, b, got := judge(o.do)
				if len(alone) == 0 || alone[0].Code != r.code || !strings.Contains(alone[0].Detail, r.says) {
					t.Fatalf("without the older run: %+v", alone)
				}
				if len(got) != len(alone) || got[0].Code != alone[0].Code || got[0].Owner != alone[0].Owner || !strings.HasPrefix(got[0].Detail, alone[0].Detail) {
					t.Fatalf("%+v, want %+v first", got, alone)
				}
				known := alone[0].Result != fact.Unknown
				if (known || strings.HasPrefix(was, "blocked")) && !strings.Contains(got[0].Detail, o.says) {
					t.Errorf("it does not say what was before: %s", got[0].Detail)
				}
				if worse(alone[0].Result, got[0].Result) || known && worse(o.res, got[0].Result) {
					t.Errorf("%s, though the pass alone is %s and the older run %s", got[0].Result, alone[0].Result, o.res)
				}
				if v, _ := New(w.Tree).Closure(b); known && !slices.ContainsFunc(v.Reasons, func(x Reason) bool { return x.Code == alone[0].Code }) {
					t.Errorf("the proof: %s", codes(v.Reasons))
				}
				if r.says == comment {
					approveNow(w, b, ada)
					allowed(t, w, b.ID, fact.Verified)
				}
			})
		}
	}
}

// The card says that a check failed, and what a person was asked to do stays open, for as long as the passes
// since are known not to count. Where the newest of them may count, that is not known.
func TestARefusedPassHidesNothingBeforeIt(t *testing.T) {
	bare := func(w *world, b *tree.Brief) {
		e := w.result(b, fact.Pass, w.Git.Head)
		e.Run.Checks[0].Output = ""
		w.add(b, e, verifier)
	}
	own := func(w *world, b *tree.Brief) { w.ran(b, builder, "1") }
	for name, c := range map[string]struct {
		since []func(*world, *tree.Brief)
		want  bool
	}{
		"nothing":                            {nil, true},
		"the builder's pass":                 {[]func(*world, *tree.Brief){own}, true},
		"two of them":                        {[]func(*world, *tree.Brief){own, own}, true},
		"one without its output before that": {[]func(*world, *tree.Brief){bare, own}, true},
		"one without its output":             {[]func(*world, *tree.Brief){own, bare}, false},
		"a pass that counts":                 {[]func(*world, *tree.Brief){func(w *world, b *tree.Brief) { w.ran(b, verifier, "1") }}, false},
	} {
		for how, first := range map[string]func(*fact.Event){
			"a check":             func(*fact.Event) {},
			"all of it":           func(e *fact.Event) { e.Run.Checks = nil },
			"blocked, as it read": func(e *fact.Event) { stop(e, fact.Fail); e.Run.Checks[0].Hash = "sha256:before" },
			"blocked as a whole, as it read": func(e *fact.Event) {
				e.Run.Checks[0].Hash, e.Run.Blocker = "sha256:before", &fact.Blocker{Kind: "implementation"}
			},
			"held for a human act": func(e *fact.Event) {
				e.Run.Verdict, e.Run.Checks[0].Result, e.Run.Blocker = fact.Held, fact.Held, &fact.Blocker{Kind: "human-action", Ref: "#7"}
			},
		} {
			w := newWorld()
			b := w.brief("1", func(b *tree.Brief) { b.Gate = "human" })
			w.deliver(b, builder)
			e := w.result(b, fact.Fail, w.Git.Head)
			first(&e)
			then := *w.add(b, e, verifier)
			w.push(ada)
			for _, do := range c.since {
				do(w, b)
			}
			g := New(w.Tree)
			if then.Run.Verdict == fact.Held {
				if open := g.OpenActions(b); (len(open) == 1) != c.want {
					t.Errorf("%s, since it was %s: open are %v", name, how, open)
				}
			} else if name == "nothing" && then.Run.Checks != nil && then.Run.Checks[0].Hash == "sha256:before" {
				continue // it answers nothing that is asked now
			} else if got := g.Answers(b); len(got) != 1 || got[0].Failed != c.want || c.want && !got[0].At.Equal(then.At) {
				t.Errorf("%s, since %s failed: %+v, and that was on %s", name, how, got, then.At)
			}
		}
	}
}

// A run that held the check since is the answer, and no failure.
func TestAHeldRunEndsAFailure(t *testing.T) {
	for _, whole := range []bool{false, true} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		w.add(b, w.result(b, fact.Fail, w.Git.Head), verifier)
		e := w.result(b, fact.Held, w.Git.Head)
		if whole {
			e.Run.Checks = nil
		}
		w.add(b, e, verifier)
		w.ran(b, builder, "1")
		if got := New(w.Tree).Answers(b); len(got) != 1 || got[0].Failed {
			t.Errorf("whole %v: %+v", whole, got)
		}
	}
}

// What came after that pass is the answer, whatever the pass lacks.
func TestAnAnswerAfterThePassIsTheAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		last func(e *fact.Event)
		code string
	}{
		"it failed":          {func(*fact.Event) {}, "check-fail"},
		"it was blocked":     {func(e *fact.Event) { stop(e, fact.Held) }, "blocked"},
		"it fell as a whole": {func(e *fact.Event) { e.Run.Checks[0].Result, e.Run.Checks[0].Output = fact.Pass, "" }, "blocked"},
		"blocked, as it read before": {func(e *fact.Event) {
			stop(e, fact.Held)
			e.Run.Checks[0].Hash = "sha256:before"
		}, "blocked"},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		if c.code == "blocked" { // and that is what stands
			e := w.result(b, fact.Held, w.Git.Head)
			stop(&e, fact.Held)
			w.add(b, e, verifier)
		}
		own := w.result(b, fact.Pass, w.Git.Head)
		own.By = builder
		w.add(b, own, builder)
		e := w.result(b, fact.Fail, w.Git.Head)
		c.last(&e)
		w.add(b, e, verifier)
		if got := New(w.Tree).subject(b).answer(b.Checks[0]); got[0].Code != c.code {
			t.Errorf("%s: %s", name, codes(got))
		}
	}
}

// What a person still has to do stays on the card while no pass that counts came after it.
func TestARefusedPassEndsNoOpenAction(t *testing.T) {
	for by, open := range map[fact.Actor]int{builder: 1, verifier: 0} {
		w := newWorld()
		b := w.brief("1", func(b *tree.Brief) { b.Gate = "human" })
		w.deliver(b, builder)
		e := w.result(b, fact.Held, w.Git.Head)
		e.Run.Blocker = &fact.Blocker{Kind: "human-action", Ref: "#31"}
		w.add(b, e, verifier)
		for range 2 {
			e = w.result(b, fact.Pass, w.Git.Head)
			e.By = by
			w.add(b, e, by)
		}
		if got := New(w.Tree).OpenActions(b); len(got) != open {
			t.Errorf("after passes of %s: %v", by.Login, got)
		}
	}
}

// A person can take a run that did not start, whatever the builder ran after it, and hears with which line.
func TestTheBuildersPassHidesNoLineToTake(t *testing.T) {
	s := newAccepting()
	s.run(verifier, noLogin)
	line := s.line()
	s.run(builder, fact.CheckResult{Result: fact.Pass, Base: fact.Fail})
	why := New(s.Tree).subject(s.b).answer(s.b.Checks[0])
	if codes(why) != "blocked,check-held" || !strings.Contains(why[1].Detail, "wrote the delivery") || !strings.Contains(why[1].Detail, line) || !strings.Contains(New(s.Tree).Untaken(s.b), line) {
		t.Errorf("%+v, want the line that takes the run: %s", why, line)
	}
}
