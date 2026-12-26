package gate

import (
	"slices"
	"strings"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// OpenActions are what a person still has to do by the runs that answer the checks now, each once, in
// the order of the checks. On a brief that a person signs off such a run counts all the same, so
// whoever signs has to see them.
func (g *Gate) OpenActions(b *tree.Brief) (out []tree.OpenAction) {
	s := g.subject(b)
	if !s.flags.guarded() {
		return nil
	}
	for _, c := range s.b.Checks {
		e := s.restsOn(c)
		if e == nil || e.Run.Blocker == nil || e.Run.Blocker.Kind != "human-action" || s.actedOn(e) {
			continue
		}
		ref := e.Run.Blocker.Ref
		if own, ok := strings.CutPrefix(ref, g.t.Repo+"#"); ok {
			ref = "#" + own
		}
		i := slices.IndexFunc(out, func(a tree.OpenAction) bool { return a.Ref == ref })
		if i < 0 {
			i, out = len(out), append(out, tree.OpenAction{Ref: ref})
		}
		out[i].Checks = append(out[i].Checks, c.ID)
	}
	return out
}

// restsOn is the run that answers the check. A pass that is known not to count leaves the answer before it.
func (s *subject) restsOn(c fact.Check) (last *fact.Event) {
	for runs := s.runs(); ; {
		why, e := s.latest(c, runs)
		if e == nil {
			return last
		} else if last = e; len(why) == 0 || why[0].Result == fact.Unknown || !passes(e, c) {
			return e
		}
		runs = runs[slices.Index(runs, e)+1:]
	}
}

// actedOn: the run stopped checks for it, and each has passed since in a run that counts; or the card asks
// for it already. An item that stopped no check ends when no check rests on that run any more. That an
// issue was closed ends nothing: anybody may do that.
func (s *subject) actedOn(e *fact.Event) bool {
	stopped := false
	for _, r := range e.Run.Checks {
		c := fact.CheckOf(s.b.Checks, r.ID)
		if r.Result == fact.Pass || c == nil {
			continue
		} else if c.Class == "human" && r.Blocker != nil && *r.Blocker == *e.Run.Blocker {
			return true // the check itself, which is a question of the card
		}
		stopped = true
		if why, by := s.found(*c); len(why) > 0 || by == nil || !by.At.After(e.At) {
			return false
		}
	}
	return stopped
}

// seesActions: a yes is about the open items that its card named when it was given.
func (s *subject) seesActions(p proven) []Reason {
	open := s.OpenActions(s.b)
	if len(open) == 0 {
		return nil
	}
	body, edited, whole := s.card(p.ref.issue)
	switch {
	case !whole:
		return unknown("card-unread", "operator", "the forge did not say whether the card was edited, so what it showed is not known")
	case !edited.Before(p.at):
		return unknown("card-edited", "human", "the card was edited after the approval, so what it showed is not known; approve it again")
	}
	shown := before(spoken(body), func(l string) bool { return folds(l) || opensTag(l) })
	for _, a := range open {
		if !shows(shown, a.Line()) {
			return fail("card-incomplete", "human", "a run says that a person still has to do something, and the card does not name it: "+tree.Plain(a.Ref)+"; approve a card that does")
		}
	}
	return nil
}
