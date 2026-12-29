package board

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Rerun is a dependency with checks whose pass no longer counts, or cannot be tied to the text the
// check has now. Until they run again
// nothing that depends on it can start.
type Rerun struct {
	ID     fact.ID   `json:"id"`
	Checks []string  `json:"checks"`          // run these again
	Also   string    `json:"also,omitempty"`  // what stays in the way after that
	Holds  []fact.ID `json:"holds"`           // open briefs that wait on it
	Frees  int       `json:"frees,omitempty"` // of those, the ones nothing else holds
}

// lapsed is p's unanswered checks: those that passed and were edited since, those whose pass does
// not say which text it answered, so that nobody can tell, and those that did not pass.
type lapsed struct{ edited, unlinked, rest []string }

func (l lapsed) again() []string { return slices.Concat(l.edited, l.unlinked) }

func (l lapsed) String() string {
	var out []string
	if len(l.edited) > 0 {
		out = append(out, checkList(l.edited)+" changed after passing; run again")
	}
	if len(l.unlinked) > 0 {
		out = append(out, "the pass of "+checkList(l.unlinked)+" is not linked to the check; run it again")
	}
	return strings.Join(out, "; ")
}

func lapses(p *tree.Brief) (l lapsed) {
	_, _, runs := verdict(p)
	last := map[string]fact.CheckResult{}
	for _, e := range runs {
		for _, r := range e.Run.Checks {
			last[r.ID] = r
		}
	}
	_, unanswered := p.State.Covered(p.Checks)
	for _, id := range unanswered {
		switch r := last[id]; {
		case r.Result != fact.Pass || fact.CheckOf(p.Checks, id).Waits != "":
			l.rest = append(l.rest, id)
		case r.Hash == "":
			l.unlinked = append(l.unlinked, id)
		default:
			l.edited = append(l.edited, id)
		}
	}
	return l
}

// unready says why work that depends on p cannot start, and which checks to run again.
func unready(p gate.Counted) (state fact.Result, detail string, again []string) {
	if p.Gate != "human" || p.State.Status != fact.Implemented {
		return fact.Fail, "it is " + string(p.State.Status), nil
	}
	l := lapses(p.Brief)
	also := alsoOwed(p.Brief)
	switch again = l.again(); {
	case len(again) == 0 && also == "":
		if r, open := p.Covered(); r == fact.Unknown {
			return r, strings.Join(open, "; "), nil
		}
		return fact.Fail, "a check passed on files that no commit holds", nil
	case len(again) == 0:
		return fact.Fail, also, nil
	case also == "":
		return fact.Fail, l.String(), again
	}
	return fact.Fail, l.String() + "; still in the way: " + also, again
}

// alsoOwed is what keeps p from counting as passed besides its lapsed checks.
func alsoOwed(p *tree.Brief) string {
	var out []string
	if len(p.Checks) == 0 {
		out = append(out, "it has no checks")
	}
	if rest := lapses(p).rest; len(rest) > 0 {
		out = append(out, "no pass for "+checkList(rest))
	}
	if last, blocker, _ := verdict(p); last == fact.Fail {
		out = append(out, "its last answer was a failure"+cite(blocker))
	} else if last != fact.Pass {
		out = append(out, "its last run is not a pass"+cite(blocker))
	} else if stops(blocker) {
		out = append(out, "a blocker is recorded that no later run has cleared"+cite(blocker))
	}
	return strings.Join(out, " and ")
}

func cite(b *fact.Blocker) string {
	if b == nil || b.Ref == "" || strings.EqualFold(b.Ref, "none") {
		return ""
	}
	at, _, _ := strings.Cut(b.Ref, " ")
	return " (" + at + ")"
}

func checkList(ids []string) string {
	if len(ids) == 1 {
		return "check " + ids[0]
	}
	return "checks " + strings.Join(ids, ", ")
}

// reruns lists those dependencies, the ones that free the most first.
func reruns(b *Board) []Rerun {
	at := map[string]*Rerun{}
	for _, d := range b.Decisions {
		if !open(d.brief.State.Status) {
			continue
		}
		var on []*Rerun
		holds := 0
		for _, r := range d.Reasons {
			if r.Advisory || r.isCap() {
				continue
			}
			holds++
			if len(r.Rerun) == 0 {
				continue
			}
			x := at[r.Ref]
			if x == nil {
				x = &Rerun{ID: fact.ID(r.Ref), Checks: r.Rerun, Also: alsoOwed(b.gate.Counted(b.t.ByID[fact.ID(r.Ref)]).Brief)}
				at[r.Ref] = x
			}
			x.Holds = append(x.Holds, d.ID)
			on = append(on, x)
		}
		if holds == 1 && len(on) == 1 && on[0].Also == "" {
			on[0].Frees++
		}
	}
	var out []Rerun
	for _, x := range at {
		out = append(out, *x)
	}
	slices.SortFunc(out, func(x, y Rerun) int {
		return cmp.Or(y.Frees-x.Frees, len(y.Holds)-len(x.Holds), cmp.Compare(x.ID, y.ID))
	})
	return out
}

func rerunSection(b *Board, w *md) {
	if len(b.Reruns) == 0 {
		return
	}
	w.heading(2, "Checks to run again (%d)", len(b.Reruns))
	w.line("These checks passed, but were edited since or their pass does not say which text it answered, so work that depends on their brief is held. _Frees_ counts the briefs that nothing else holds.")
	table(w, []column[Rerun]{
		{"Dependency", func(r Rerun) string { return string(r.ID) }},
		{"Run again", func(r Rerun) string { return strings.Join(r.Checks, ", ") }},
		{"Frees", func(r Rerun) string { return fmt.Sprint(r.Frees) }},
		{"Holds", func(r Rerun) string { return fmt.Sprint(len(r.Holds)) }},
		{"Also in the way", func(r Rerun) string { return r.Also }},
		{"Briefs held", func(r Rerun) string { return strings.Join(strs(r.Holds), ", ") }},
	}, b.Reruns)
}
