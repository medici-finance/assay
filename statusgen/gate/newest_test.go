package gate

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Where the newest run passed and only the approval of a changed check is missing, the gate names
// that approval and the comment that gives it, not what an older run said. The brief stands no better.
func TestTheMissingApprovalComesBeforeOlderRuns(t *testing.T) {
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
	contradicts := run(verifier, fact.Pass, func(e *fact.Event) { stop(e, fact.Pass) })
	other := func(b *tree.Brief) []fact.Check {
		c := b.Checks[0]
		c.Run = "true"
		return []fact.Check{c}
	}
	changes := map[string]struct {
		before, after bool // whether the check read then as it does now
		code          string
	}{
		"changed since":   {false, false, "changed-since"},
		"written with it": {false, true, "author-added"},
	}
	for what, ch := range changes {
		judge := func(t *testing.T, do ...doing) (*world, *tree.Brief, []Reason) {
			w := newWorld()
			b := w.brief("1", nil)
			w.deliver(b, builder)
			w.AroundBy(func(*tree.Brief, *tree.Commit) ([]fact.Check, []fact.Check, error) {
				sides := [2][]fact.Check{other(b), other(b)}
				for i, same := range []bool{ch.before, ch.after} {
					if same {
						sides[i] = b.Checks
					}
				}
				return sides[0], sides[1], nil
			})
			for _, d := range do {
				d(w, b)
			}
			return w, b, New(w.Tree).subject(b).answer(b.Checks[0])
		}
		for was, older := range map[string]struct {
			do  []doing
			res fact.Result
		}{
			"nothing":         {nil, fact.Held},
			"failed":          {[]doing{run(verifier, fact.Fail, nil)}, fact.Fail},
			"held":            {[]doing{run(verifier, fact.Held, nil)}, fact.Held},
			"unknown":         {[]doing{run(verifier, fact.Unknown, nil)}, fact.Unknown},
			"fell as a whole": {[]doing{run(verifier, fact.Fail, func(e *fact.Event) { e.Run.Checks = nil })}, fact.Fail},
			"blocked":         {[]doing{run(verifier, fact.Held, func(e *fact.Event) { stop(e, fact.Held) })}, fact.Held},
			"blocked as it read before": {[]doing{run(verifier, fact.Held, func(e *fact.Event) {
				stop(e, fact.Held)
				e.Run.Checks[0].Hash = "sha256:before"
			})}, fact.Held},
			"failed, then a pass that names a blocker": {[]doing{run(verifier, fact.Fail, nil), contradicts}, fact.Fail},
		} {
			t.Run(what+", "+was, func(t *testing.T) {
				w, b, got := judge(t, append(older.do, passed)...)
				if len(got) != 1 || got[0].Code != ch.code || got[0].Owner != "human" || got[0].Result != older.res ||
					!strings.Contains(got[0].Detail, `"`+ApproveChecks(b)+`"`) || strings.Contains(got[0].Detail, "older run") != (older.res == fact.Fail) {
					t.Fatalf("%+v", got)
				}
				a := New(w.Tree).Answers(b)[0]
				if last := b.Events[len(b.Events)-1]; a.Code != ch.code || !a.At.Equal(last.At) {
					t.Errorf("the card: %+v", a)
				}
				if v, _ := New(w.Tree).Closure(b); !strings.Contains(codes(v.Reasons), ch.code) || strings.Contains(codes(v.Reasons), "check-") {
					t.Errorf("the proof: %s", codes(v.Reasons))
				}
				approveNow(w, b, ada)
				allowed(t, w, b.ID, fact.Verified)
			})
		}
		for name, c := range map[string]struct {
			do   []doing
			code string
		}{
			"it failed after the pass":            {[]doing{passed, run(verifier, fact.Fail, nil)}, "check-fail"},
			"it was blocked after the pass":       {[]doing{passed, run(verifier, fact.Held, func(e *fact.Event) { stop(e, fact.Held) })}, "blocked"},
			"the pass is the builder's":           {[]doing{run(verifier, fact.Fail, nil), run(builder, fact.Pass, nil)}, "check-fail"},
			"the pass names a blocker":            {[]doing{run(verifier, fact.Fail, nil), contradicts}, "blocked"},
			"nobody can read whether it was said": {[]doing{run(verifier, fact.Held, func(e *fact.Event) { stop(e, fact.Held) }), passed, func(w *world, _ *tree.Brief) { w.Forge = nil }}, "forge-unread"},
		} {
			if _, _, got := judge(t, c.do...); got[0].Code != c.code {
				t.Errorf("%s, %s: %+v", what, name, got)
			}
		}
	}
}
