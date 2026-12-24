package fact

import (
	"fmt"
	"slices"
)

func badEnum(what, got string) error { return fmt.Errorf("unknown %s %q", what, got) }

// State is everything the events of one brief say about where it stands.
type State struct {
	Status    Status
	Since     *Event // the event that set Status
	Delivery  *Event
	LastRun   *Event                 // latest run, whatever it said
	ByCheck   map[string]*Event      // latest run that answered each check at its current hash
	Result    map[string]CheckResult // that answer
	Review    *Event
	Approvals []*Event
}

// Reduce folds events, oldest first, against the brief's current checks.
// A run of an older version of a check is not an answer to the current one.
func Reduce(checks []Check, events []Event) State {
	s := State{Status: Todo, ByCheck: map[string]*Event{}, Result: map[string]CheckResult{}}
	want := map[string]string{}
	for _, c := range checks {
		want[c.ID] = c.Hash()
	}
	order := make([]*Event, len(events))
	for i := range events {
		order[i] = &events[i]
	}
	slices.SortStableFunc(order, func(a, b *Event) int { return a.At.Compare(b.At) })
	for _, e := range order {
		switch e.Kind {
		case KState:
			s.Status, s.Since = e.State.To, e
		case KDelivery:
			if e.Basis != Inferred { // somebody's list says it landed; nothing may build on that
				s.Delivery = e
			}
		case KReview:
			s.Review = e
		case KApproval:
			s.Approvals = append(s.Approvals, e)
		case KRun:
			s.LastRun = e
			for _, r := range e.Run.Checks {
				if r.Hash != "" && want[r.ID] == r.Hash {
					s.ByCheck[r.ID], s.Result[r.ID] = e, r
				}
			}
		}
	}
	return s
}

// Covered is Pass only when every current check has a passing current answer; otherwise the
// worst of what is known, with the ids that hold it back.
func (s State) Covered(checks []Check) (Result, []string) {
	var held []string
	out := Pass
	if len(checks) == 0 {
		return Unknown, nil
	}
	for _, c := range checks {
		r := s.Result[c.ID].Result
		if r == Pass {
			continue
		}
		held = append(held, c.ID)
		if out == Pass || r == Fail {
			out = r
		}
	}
	return out, held
}
