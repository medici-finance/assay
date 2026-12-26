package gate

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// stop records a run that a person's act held up, which left these checks without an answer.
func (w *world) stop(b *tree.Brief, basis fact.Basis, left ...string) *fact.Event {
	e := w.result(b, fact.Pass, w.Git.Head)
	e.Basis, e.Run.Verdict, e.Run.Blocker = basis, fact.Held, &fact.Blocker{Kind: "human-action", Ref: "acme/lib#7"}
	for i := range e.Run.Checks {
		for _, id := range left {
			if e.Run.Checks[i].ID == id {
				e.Run.Checks[i].Result = fact.Held
			}
		}
	}
	return w.add(b, e, verifier)
}

func TestApprovedSinceTheRun(t *testing.T) {
	one, two := testCheck("1"), testCheck("2")
	is := func(cs ...fact.Check) []fact.Check { return cs }
	approve := func(w *world, b *tree.Brief) { w.say(b, ada, checksRead(b)) }
	for name, c := range map[string]struct {
		was           []fact.Check // at the delivery
		left          []string
		before, after func(*world, *tree.Brief)
		day           bool // the run has no time
		want          bool
	}{
		"nobody has approved it":                {was: is(weak, two), left: []string{"1"}},
		"a person has, after the run":           {was: is(weak, two), left: []string{"1"}, after: approve, want: true},
		"and the run answered all":              {was: is(weak, two), after: approve, want: true},
		"a person had, before the run":          {was: is(weak, two), left: []string{"1"}, before: approve},
		"a stranger has":                        {was: is(weak, two), left: []string{"1"}, after: func(w *world, b *tree.Brief) { w.say(b, mallory, checksRead(b)) }},
		"a person has, for something else":      {was: is(weak, two), left: []string{"1"}, after: func(w *world, b *tree.Brief) { w.say(b, ada, "approve x/1 design") }},
		"another check was left":                {was: is(weak, two), left: []string{"2"}, after: approve},
		"no check was changed":                  {was: is(one, two), left: []string{"1"}, after: approve},
		"approved, maybe before that day's run": {was: is(weak, two), left: []string{"1"}, day: true, after: approve},
	} {
		w, b, _ := told(builder, c.was, c.was, is(one, two), nil)
		b.Events = b.Events[:len(b.Events)-1] // the pass
		w.fold()
		if c.before != nil {
			c.before(w, b)
		}
		run := w.stop(b, fact.Recorded, c.left...)
		if c.day {
			run.At, run.DateOnly = w.at(w.n), true
		}
		if c.after != nil {
			c.after(w, b)
		}
		if got := New(w.Tree).ApprovedSince(b, run); got != c.want {
			t.Errorf("%s: %t", name, got)
		}
	}
}

func TestTheConversionEndsWhatARunStoppedFor(t *testing.T) {
	two := testCheck("2")
	for name, c := range map[string]struct {
		basis fact.Basis
		do    func(e *fact.Event, merge *tree.Commit)
		want  bool
	}{
		"it names the check":    {fact.Imported, func(*fact.Event, *tree.Commit) {}, true},
		"the run came after it": {fact.Recorded, func(*fact.Event, *tree.Commit) {}, false},
		"it names another text": {fact.Imported, func(e *fact.Event, _ *tree.Commit) { e.Approval.Compared.Checks["1"] = weak.Asked() }, false},
		"it leaves one unread":  {fact.Imported, func(e *fact.Event, _ *tree.Commit) { delete(e.Approval.Compared.Checks, "2") }, false},
		"software merged it":    {fact.Imported, func(_ *fact.Event, m *tree.Commit) { m.Author = writer }, false},
	} {
		w, b, merge := rewritten()
		b.Gate = "human"
		b.Checks = append(b.Checks, two)
		now := []fact.Check{b.Checks[0], two}
		w.AroundBy(func(_ *tree.Brief, at *tree.Commit) ([]fact.Check, []fact.Check, error) {
			if at == w.Git.Converted {
				return now, now, nil
			}
			return nil, now, nil // the delivery brought both
		})
		e := rewriting(b)
		*e = fact.Event{V: 1, Brief: b.ID, Kind: fact.KApproval, Basis: fact.Imported, At: e.At, Src: e.Src, Approval: &fact.Approval{Scope: scopeCheckChange, Verdict: fact.Pass,
			Compared: &fact.Compared{List: "read.json sha256:1", Checks: map[string]string{"1": now[0].Asked(), "2": two.Asked()}}}}
		c.do(e, merge)
		b.Events = b.Events[:len(b.Events)-1] // the pass
		run := w.stop(b, c.basis, "1", "2")
		if got := New(w.Tree).ApprovedSince(b, run); got != c.want {
			t.Errorf("%s: %t", name, got)
		}
	}
}
