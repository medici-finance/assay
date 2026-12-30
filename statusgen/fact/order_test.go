package fact

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

var six = time.Date(2030, 1, 2, 6, 0, 0, 0, time.UTC)

func moved(from, to Status, by int64) Event {
	return Event{V: 1, Kind: KState, Brief: "x/01", At: six, By: Actor{UID: by}, Basis: Recorded, State: &StateChange{From: from, To: to}}
}

// byName is the order in which files are read.
func byName(events []Event) []Event {
	out := slices.Clone(events)
	slices.SortFunc(out, func(a, b Event) int { return strings.Compare(a.FileName(), b.FileName()) })
	return out
}

func TestStatesAtOneTime(t *testing.T) {
	start := moved(Todo, Implemented, 1)
	start.At = six.Add(-time.Hour)
	for name, c := range map[string]struct {
		moves []Status // from, to, from, to
		want  Status
		clear bool
	}{
		"two in a row":        {[]Status{Implemented, Verified, Verified, Done}, Done, true},
		"there and back":      {[]Status{Implemented, Verified, Verified, Implemented}, Implemented, true},
		"four in a row":       {[]Status{Implemented, Todo, Todo, InProgress, InProgress, Blocked, Blocked, Withdrawn}, Withdrawn, true},
		"from somewhere else": {[]Status{Blocked, Todo, Todo, InProgress}, InProgress, true},
		"two ways":            {[]Status{Implemented, Verified, Implemented, Todo}, Implemented, false},
		"the same twice":      {[]Status{Implemented, Verified, Implemented, Verified}, Implemented, false},
		"a gap":               {[]Status{Implemented, Verified, Done, Todo}, Implemented, false},
		"two circles":         {[]Status{Implemented, Todo, Todo, Implemented, Implemented, Blocked, Blocked, Implemented}, Implemented, false},
		"from nowhere":        {[]Status{"", Todo, "", Done}, Implemented, false},
	} {
		wrong := 0
		for by := range int64(64) {
			events := []Event{start}
			for i := 0; i < len(c.moves); i += 2 {
				events = append(events, moved(c.moves[i], c.moves[i+1], by))
			}
			events = byName(events)
			naive := events[len(events)-1].State.To
			if naive != c.want {
				wrong++
			}
			s := Reduce(nil, events)
			if s.Status != c.want {
				t.Fatalf("%s, by %d: %s, want %s", name, by, s.Status, c.want)
			}
			if bad := Sort(events); (len(bad) == 0) != c.clear {
				t.Fatalf("%s, by %d: unclear %v", name, by, bad)
			} else if c.clear && events[len(events)-1].State.To != c.want {
				t.Fatalf("%s, by %d: last is %s", name, by, events[len(events)-1].State.To)
			}
		}
		if wrong == 0 {
			t.Errorf("%s: the order of the names is always right, so this shows nothing", name)
		}
	}
}

func TestTooManyStatesAtOneTime(t *testing.T) {
	var events []Event
	for i := range 200 {
		events = append(events, moved(Todo, Todo, int64(i)))
	}
	if bad := Sort(events); len(bad) != len(events) {
		t.Errorf("%d of %d are unclear", len(bad), len(events))
	}
}

// What counts least in favour of the brief is the last word, however the files are named.
func TestOtherKindsAtOneTime(t *testing.T) {
	c := Check{ID: "1", Class: "human", Target: "look"}
	ran := func(r Result, by int64) Event {
		return Event{V: 1, Kind: KRun, Brief: "x/01", At: six, By: Actor{UID: by}, Basis: Recorded, Run: &Run{Verdict: r, Checks: []CheckResult{{ID: "1", Hash: c.Hash(), Result: r}}}}
	}
	edit := Event{V: 1, Kind: KCheckChange, Brief: "x/01", At: six, Basis: Recorded, Change: &CheckChange{Check: "1", Old: c.Hash(), New: c.Hash()}}
	merged := func(pr int, by int64) Event {
		return Event{V: 1, Kind: KDelivery, Brief: "x/01", At: six, By: Actor{UID: by}, Basis: Recorded, Delivery: &Delivery{PR: pr}}
	}
	for by := range int64(64) {
		for name, x := range map[string]struct {
			events []Event
			want   Result
		}{
			"pass and fail":            {[]Event{ran(Pass, by), ran(Fail, by+1)}, Fail},
			"pass and no answer":       {[]Event{ran(Pass, by), ran(Unknown, by+1)}, Unknown},
			"pass and an edit":         {[]Event{ran(Pass, by), edit}, Unknown},
			"pass and two deliveries":  {[]Event{ran(Pass, by), merged(1, by), merged(2, by+1)}, Pass},
			"fail, pass and no answer": {[]Event{ran(Fail, by), ran(Pass, by+1), ran(Unknown, by+2)}, Fail},
		} {
			first := Reduce([]Check{c}, byName(x.events))
			if got := first.Result["1"].Result; got != x.want {
				t.Fatalf("%s, by %d: %s, want %s", name, by, got, x.want)
			}
			for range 4 {
				rand.Shuffle(len(x.events), func(i, j int) { x.events[i], x.events[j] = x.events[j], x.events[i] })
				if again := Reduce([]Check{c}, x.events); fmt.Sprint(again.LastRun, again.Delivery) != fmt.Sprint(first.LastRun, first.Delivery) {
					t.Fatalf("%s, by %d: the order they are given in decides", name, by)
				}
			}
		}
	}
}

// The old text is what a run answers that had started before an edit, whenever it ended.
func TestAnEditDuringARun(t *testing.T) {
	c := Check{ID: "1", Class: "human", Target: "look"}
	for started, want := range map[time.Duration]Result{-time.Hour: Unknown, 0: Pass, time.Second: Pass} {
		s := Reduce([]Check{c}, []Event{
			{Kind: KCheckChange, Basis: Recorded, At: six.Add(time.Second / 2), Change: &CheckChange{Check: "1", Old: c.Hash(), New: c.Hash()}},
			{Kind: KRun, Basis: Recorded, At: six.Add(time.Hour), Run: &Run{Started: six.Add(started), Checks: []CheckResult{{ID: "1", Hash: c.Hash(), Result: Pass}}}}})
		if got := s.Result["1"].Result; got != want {
			t.Errorf("started %v: %s, want %s", started, got, want)
		}
	}
}

func TestConvertedEventsKeepTheirOrder(t *testing.T) {
	a, b, c := moved("", Verified, 1), moved("", Todo, 2), moved(Todo, InProgress, 3)
	a.Basis, b.Basis = Imported, Inferred
	for _, events := range [][]Event{{a, b, c}, {c, a, b}} {
		if s := Reduce(nil, events); s.Status != InProgress || len(Sort(events)) > 0 || events[0].By.UID != 1 {
			t.Errorf("%s, first %d", s.Status, events[0].By.UID)
		}
	}
}

func TestAfter(t *testing.T) {
	last := []Event{{At: six}, {At: six.Add(-time.Hour)}}
	run := func(order string) Event { return Event{Kind: KRun, Run: &Run{Order: order}} }
	for name, c := range map[string]struct {
		e       Event
		at      time.Duration // before the last one
		stays   bool
		refused bool
	}{
		"a later clock":          {e: Event{Kind: KState}, at: -time.Second, stays: true},
		"the same time":          {e: Event{Kind: KState}},
		"a clock behind":         {e: Event{Kind: KCheckChange}, at: Skew},
		"a clock far behind":     {e: Event{Kind: KState}, at: Skew + time.Second, refused: true},
		"a run":                  {e: run(""), at: time.Minute},
		"a run that was ordered": {e: run("x"), at: time.Hour, stays: true},
		"a merge":                {e: Event{Kind: KDelivery}, at: time.Hour, stays: true},
		"a yes":                  {e: Event{Kind: KApproval}, at: time.Hour, stays: true},
	} {
		c.e.At = six.Add(-c.at)
		got, err := After(last, c.e)
		if (err != nil) != c.refused || err == nil && got.At.Equal(c.e.At) != c.stays || err == nil && !c.stays && !got.At.After(six) {
			t.Errorf("%s: %v, %v", name, got.At, err)
		}
	}
	if _, err := After([]Event{{At: six.Add(Skew)}, {At: six.Add(2 * Skew)}}, Event{Kind: KState, At: six}); err == nil {
		t.Error("two steps lead further than one may")
	}
}
