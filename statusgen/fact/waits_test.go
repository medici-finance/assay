package fact

import (
	"testing"
	"time"
)

// A check that waits keeps no answer, not even one to the check as it reads now, so whoever repeats
// what passed before leaves it out.
func TestACheckThatWaitsHasNoAnswer(t *testing.T) {
	for _, waits := range []string{"", "a second fixture"} {
		c := Check{ID: "1", Class: "ci", Run: "true", Waits: waits}
		s := Reduce([]Check{c}, []Event{{Kind: KState, At: time.Unix(1, 0), State: &StateChange{To: Done}},
			{Kind: KRun, At: time.Unix(2, 0), Run: &Run{Verdict: Pass, Checks: []CheckResult{{ID: "1", Hash: c.Hash(), Result: Pass}}}}})
		if passed := s.Result["1"].Result == Pass; passed != (waits == "") || (s.ByCheck["1"] != nil) != passed || s.Status != Done {
			t.Errorf("waits %q: %+v", waits, s)
		}
	}
}

// Runs on record name a check by these digests.
func TestTheWordChangesOnlyTheChecksThatHaveIt(t *testing.T) {
	c := Check{ID: "1", Class: "ci", Run: "true", Expect: []Expect{{Kind: "exit", Op: "==", Value: "0"}}}
	const hash, asked = "54e9fbe970c1979ee5f4b4f3e0533e5b1a1a8ab3", "f55afe44b7a1b89ca9af2e770814ec21625155c4"
	if c.Hash() != hash || c.Asked() != asked {
		t.Errorf("%s %s", c.Hash(), c.Asked())
	}
	if c.Waits = "a second fixture"; c.Hash() == hash || c.Asked() == asked {
		t.Error("the word is no part of the check")
	}
}
