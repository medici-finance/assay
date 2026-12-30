package board

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Work under way stays in the queue when something it waits for is not there, but its eligibility
// says so: the desks ask that before they send anybody.
func TestWorkUnderWayIsStillHeld(t *testing.T) {
	gate := func(b *tree.Brief) { b.Gates = []fact.Edge{{Ref: "a/01", Type: "soft"}} }
	missing := func(b *tree.Brief) { b.Gates = []fact.Edge{{Ref: "a/99", Type: "soft"}} }
	hint := func(b *tree.Brief) { b.Feathers = []fact.Edge{{Ref: "a/01", Type: "hint"}} }
	for name, c := range map[string]struct {
		edit           func(*tree.Brief)
		want           string
		holds, notices int
	}{
		"a dependency that is open": {depends("a/01"), "held", 1, 0},
		"a gate that is open":       {gate, "held", 1, 0},
		"a gate nobody can read":    {missing, "could-not-check", 1, 0},
		"a hint":                    {hint, "eligible", 0, 1},
		"one that is done":          {depends("a/03"), "eligible", 0, 0},
	} {
		b := Build(world(stream("a", "P1", brief("a/01", fact.Todo, 1), brief("a/02", fact.InProgress, 1, c.edit), brief("a/03", fact.Done, 1))), Options{})
		d := b.Decision("a/02")
		if e := b.Eligibility(d); e.Verdict != c.want || len(e.Holds) != c.holds || len(e.Notices) != c.notices || !d.Offered {
			t.Errorf("%s: %+v, offered %v; want %s", name, e, d.Offered, c.want)
		}
	}
}

// A brief that waits for a signature counts as passed for those that depend on it only when nothing
// stands against it: every check passing beside a recorded blocker is no pass of the brief.
func TestABlockerHoldsWhatDependsOnTheBrief(t *testing.T) {
	ci := fact.Check{ID: "1", Class: "ci", Run: "true"}
	signed := func(b *tree.Brief) { b.Gate = "human" }
	stop := &fact.Blocker{Kind: "check-definition", Ref: "o/r#3 the check is wrong"}
	person := &fact.Blocker{Kind: "human-action", Ref: "o/r#4 sign the contract"}
	tool := func(b *tree.Brief) { b.Events[len(b.Events)-1].Run.Tool = "statusgen" }
	const why = "a blocker is recorded that no later run has cleared (o/r#3)"
	for name, c := range map[string]struct {
		with []func(*tree.Brief)
		want string
	}{
		"passed":                        {[]func(*tree.Brief){ran(1, fact.Pass, nil)}, ""},
		"passed, and blocked":           {[]func(*tree.Brief){ran(1, fact.Pass, stop)}, why},
		"passed, and a person must act": {[]func(*tree.Brief){ran(1, fact.Pass, person)}, ""},
		"held for a person":             {[]func(*tree.Brief){ran(1, fact.Held, person)}, "no pass for check 1 and its last run is not a pass (o/r#4)"},
		"a later table that is typed":   {[]func(*tree.Brief){ran(2, fact.Pass, stop), ran(1, fact.Pass, nil)}, why},
		"a later run by a tool":         {[]func(*tree.Brief){ran(2, fact.Pass, stop), ran(1, fact.Pass, nil), tool}, ""},
		"the check it stopped passes":   {[]func(*tree.Brief){ran(2, fact.Held, stop), ran(1, fact.Pass, nil)}, ""},
	} {
		b := Build(world(stream("a", "P1", brief("a/01", fact.Implemented, 3, append([]func(*tree.Brief){signed, checks(ci)}, c.with...)...),
			brief("a/02", fact.Todo, 1, depends("a/01")))), Options{})
		d, got := b.Decision("a/02"), ""
		for _, r := range d.Reasons {
			got += r.Detail
		}
		if got != c.want || d.Offered != (c.want == "") {
			t.Errorf("%s: offered %v, %q, want %q", name, d.Offered, got, c.want)
		}
	}
}

// An issue settles what waits for it only when it was closed as completed. A forge without reasons
// gives none.
func TestAnIssueSettlesOnlyWhenItWasCompleted(t *testing.T) {
	closed := func(why string) tree.StateEvent { return tree.StateEvent{Closed: true, Reason: why} }
	for name, c := range map[string]struct {
		state  string
		states tree.List[tree.StateEvent]
		want   string
	}{
		"open":                       {"open", tree.Read[tree.StateEvent](), "fail the issue is open"},
		"completed":                  {"closed", tree.Read(closed("completed")), "pass "},
		"without a reason":           {"closed", tree.Read(closed("")), "pass "},
		"not planned":                {"closed", tree.Read(closed("not_planned")), "fail the issue was closed as not_planned, not as completed"},
		"a duplicate, once finished": {"closed", tree.Read(closed("completed"), tree.StateEvent{}, closed("duplicate")), "fail the issue was closed as duplicate, not as completed"},
		"closes not read":            {"closed", tree.List[tree.StateEvent]{}, "unknown how the issue was closed was not read"},
		"no close among them":        {"closed", tree.Read[tree.StateEvent](), "unknown how the issue was closed was not read"},
	} {
		w := world(stream("a", "P1"))
		w.Forge = &tree.Forge{Issues: map[int]*tree.Issue{4: {Number: 4, State: c.state, States: c.states}}}
		r, why := issueState(w, "#4")
		if got := r.String() + " " + why; got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
