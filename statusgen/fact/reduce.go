package fact

import (
	"fmt"
	"slices"
	"time"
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

// Reduce folds events, in the order of Sort, against the brief's current checks.
// A run of an older version of a check is not an answer to the current one, and
// changes of state that Sort cannot order change nothing.
func Reduce(checks []Check, events []Event) State {
	s := State{Status: Todo, ByCheck: map[string]*Event{}, Result: map[string]CheckResult{}}
	hashes := map[string]string{}
	want := func(id string) string { // the hash of the check; most briefs have no run, and nobody asks
		h, ok := hashes[id]
		if !ok {
			for _, c := range slices.Backward(checks) {
				if c.ID == id && c.Waits == "" {
					h = c.Hash()
					break
				}
			}
			hashes[id] = h
		}
		return h
	}
	order, unclear := sorted(events)
	edited := map[string]time.Time{} // an answer to a run that had started by then is to the old text
	for _, e := range order {
		switch e.Kind {
		case KState:
			if !slices.Contains(unclear, e) {
				s.Status, s.Since = e.State.To, e
			}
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
				// Started is in whole seconds.
				before := !e.Run.Started.IsZero() && e.Run.Started.Add(time.Second).Before(edited[r.ID])
				if r.Hash != "" && want(r.ID) == r.Hash && !before {
					s.ByCheck[r.ID], s.Result[r.ID] = e, r
				}
			}
		case KCheckChange:
			c := e.Change
			if c == nil || want(c.Check) == "" {
				continue
			}
			// The hash does not see an edit of the text, which is the whole question of some checks.
			// And a check that was another one in between has to answer again, though it reads as before.
			to, from := c.New == want(c.Check), c.Old == want(c.Check)
			if to && (from || e.Basis == Imported) || from && !to {
				edited[c.Check] = e.At
				delete(s.ByCheck, c.Check)
				delete(s.Result, c.Check)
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
