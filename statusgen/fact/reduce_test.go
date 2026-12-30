package fact

import (
	"testing"
	"time"
)

// An answer from before a change that the hash cannot see, or that a conversion made, is not one to
// the changed check.
func TestReduceAfterAnEdit(t *testing.T) {
	c := Check{ID: "1", Class: "human", Target: "look"}
	at := func(m int) time.Time { return time.Date(2030, 1, 1, 0, m, 0, 0, time.UTC) }
	ran := func(m int) Event {
		return Event{Kind: KRun, At: at(m), Run: &Run{Checks: []CheckResult{{ID: "1", Hash: c.Hash(), Result: Pass}}}}
	}
	edit := func(b Basis, old, now string) Event {
		return Event{Kind: KCheckChange, Basis: b, At: at(2), Change: &CheckChange{Check: "1", Old: old, New: now}}
	}
	for name, x := range map[string]struct {
		events []Event
		want   Result
	}{
		"no edit":                 {[]Event{ran(1)}, Pass},
		"an edit of the text":     {[]Event{ran(1), edit(Recorded, c.Hash(), c.Hash())}, Unknown},
		"and it ran again":        {[]Event{ran(1), edit(Recorded, c.Hash(), c.Hash()), ran(3)}, Pass},
		"a conversion changed it": {[]Event{ran(1), edit(Imported, "x", c.Hash())}, Unknown},
		"recorded after the run":  {[]Event{ran(1), edit(Recorded, "x", c.Hash())}, Pass},
		"it was another between":  {[]Event{ran(1), edit(Imported, c.Hash(), "x")}, Unknown},
		"and recorded so":         {[]Event{ran(1), edit(Recorded, c.Hash(), "x")}, Unknown},
		"and ran since":           {[]Event{ran(1), edit(Imported, c.Hash(), "x"), ran(3)}, Pass},
		"another version":         {[]Event{ran(1), edit(Imported, "x", "y")}, Pass},
	} {
		if got := Reduce([]Check{c}, x.events).Result["1"].Result; got != x.want {
			t.Errorf("%s: %v, want %v", name, got, x.want)
		}
	}
}

func TestARecordedCheckChangeSaysWhy(t *testing.T) {
	for why, ok := range map[string]bool{"": false, " \n": false, "it was wrong": true} {
		for _, b := range []Basis{Recorded, Imported} {
			e := Event{V: 1, Kind: KCheckChange, Brief: "x/01", At: time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC), Basis: b, Change: &CheckChange{Check: "1", Why: why}}
			if err := e.Validate(); (err == nil) != (ok || b == Imported) {
				t.Errorf("%q, %s: %v", why, b, err)
			}
		}
	}
}

func TestARunStartsBeforeItEnds(t *testing.T) {
	at := time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC)
	for started, ok := range map[time.Time]bool{{}: true, at: true, at.Add(-time.Hour): true, at.Add(time.Second): false} {
		e := Event{V: 1, Kind: KRun, Brief: "x/01", At: at, Basis: Recorded, Run: &Run{Started: started}}
		if err := e.Validate(); (err == nil) != ok {
			t.Errorf("%v: %v", started, err)
		}
	}
}

func TestAFailedCheckIsAFailedRun(t *testing.T) {
	for _, c := range []struct {
		calls, check, want Result
	}{{Pass, Fail, Fail}, {Held, Fail, Fail}, {Unknown, Fail, Fail}, {Held, Pass, Held}, {Unknown, Held, Unknown}, {Fail, Pass, Fail}, {Pass, Held, Pass}} {
		if got := (&Run{Verdict: c.calls, Checks: []CheckResult{{Result: Pass}, {Result: c.check}}}).Outcome(); got != c.want {
			t.Errorf("a run that calls itself %s, with a check that is %s: %s, want %s", c.calls, c.check, got, c.want)
		}
	}
}
