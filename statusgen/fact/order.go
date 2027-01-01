package fact

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// Skew is how far apart two honest clocks may be.
const Skew = 10 * time.Minute

// ParkDays is how many days ahead a finding may be parked at a time, whoever allows it.
const ParkDays = 90

// tick is the least time between two events of one brief that were recorded one after the other.
const tick = time.Millisecond

// ties says which of two recorded kinds comes first when their times are the same. A change of a
// check comes after a run, so that the run is no answer to the new text.
var ties = map[Kind]int{KDelivery: 1, KReview: 2, KApproval: 3, KRun: 4, KCheckChange: 5, KState: 6, KNote: 7}

// worse puts a pass first: of runs at the same time the one that found something is the last word.
var worse = map[Result]int{Pass: 0, Unknown: 1, Held: 2, Fail: 3}

// Sort puts the events of one brief in the order in which they happened. Where several recorded
// ones have the same time, their content decides, never how they are stored: what each change of
// state goes from and to, and for other kinds what counts least in favour of the brief. Converted
// events keep the order they were written in, before the recorded ones. It returns the changes of
// state that fit no order, or more than one: nobody can tell from them where the brief stands.
func Sort(events []Event) (unclear []*Event) {
	order, unclear := sorted(events)
	out := make([]Event, len(order))
	for i, e := range order {
		out[i] = *e
	}
	for i, e := range unclear {
		c := *e
		unclear[i] = &c
	}
	copy(events, out)
	return unclear
}

func sorted(events []Event) (order, unclear []*Event) {
	order = make([]*Event, len(events))
	for i := range events {
		order[i] = &events[i]
	}
	slices.SortStableFunc(order, func(a, b *Event) int { return a.At.Compare(b.At) })
	now := Todo
	for from := 0; from < len(order); {
		to := from + 1
		for to < len(order) && order[to].At.Equal(order[from].At) {
			to++
		}
		same := order[from:to]
		if len(same) > 1 {
			slices.SortStableFunc(same, compare)
			at := slices.IndexFunc(same, func(e *Event) bool { return e.Basis == Recorded && e.Kind == KState })
			if at >= 0 {
				end := at
				for end < len(same) && same[end].Kind == KState {
					end++
				}
				for _, e := range same[:at] {
					if e.Kind == KState {
						now = e.State.To
					}
				}
				if !chain(same[at:end], now) {
					unclear = append(unclear, same[at:end]...)
				}
			}
		}
		for _, e := range same {
			if e.Kind == KState && !slices.Contains(unclear, e) {
				now = e.State.To
			}
		}
		from = to
	}
	return order, unclear
}

// compare is the order of two events at the same time.
func compare(a, b *Event) int {
	if a.Basis != Recorded || b.Basis != Recorded {
		return cmp.Compare(btoi(a.Basis == Recorded), btoi(b.Basis == Recorded))
	}
	if c := cmp.Compare(ties[a.Kind], ties[b.Kind]); c != 0 {
		return c
	}
	if a.Run != nil && b.Run != nil {
		if c := cmp.Compare(worse[a.Run.Verdict], worse[b.Run.Verdict]); c != 0 {
			return c
		}
	}
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Compare(x, y)
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// chain puts changes of state at the same time in the one order in which each starts where the one
// before it ended, the first at now if that is possible. It is false when there is not exactly one.
func chain(states []*Event, now Status) bool {
	const most = 8 // so many at once are no history, and every order is tried
	if len(states) < 2 {
		return true
	}
	if len(states) > most {
		return false
	}
	var found, cur []*Event
	n := 0
	var try func(at Status, any bool)
	try = func(at Status, any bool) {
		if len(cur) == len(states) {
			if n++; n == 1 {
				found = slices.Clone(cur)
			}
			return
		}
		for _, e := range states {
			if n > 1 || slices.Contains(cur, e) || !any && e.State.From != "" && e.State.From != at {
				continue
			}
			cur = append(cur, e)
			try(e.State.To, false)
			cur = cur[:len(cur)-1]
		}
	}
	if try(now, false); n == 0 {
		try(now, true)
	}
	if n == 1 {
		copy(states, found)
	}
	return n == 1
}

// After is e dated so that every reader sees it after all that the brief has. Only a time that the
// writer took from its own clock moves, and by no more than two honest clocks may differ. When
// something landed, was approved, ordered or signed is not the writer's to say.
func After(have []Event, e Event) (Event, error) {
	if e.Kind != KState && e.Kind != KCheckChange && e.Kind != KNote && (e.Kind != KRun || e.Run.Order != "" || e.Run.Signed != "") {
		return e, nil
	}
	at := e.At
	for _, h := range have {
		if e.At.After(h.At) {
			continue
		}
		if h.At.Sub(at) > Skew {
			return e, errors.New("its last event is dated " + h.At.UTC().Format(time.RFC3339) + ", long after this one, " + at.UTC().Format(time.RFC3339) + ": check the clock, or read the records again")
		}
		e.At = h.At.Add(tick)
	}
	return e, nil
}
