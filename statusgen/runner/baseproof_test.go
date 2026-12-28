package runner

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// Regression for #9527. The same exit can mean a defect or a check that never ran.
func TestFailFirstRefusalGuard(t *testing.T) {
	for _, tc := range []struct {
		run   string
		exit  int
		empty bool
		want  fact.Result
	}{
		{"statusgen --consumers --delivery abcdef0", 2, false, fact.Unknown},
		{"statusgen --consumers || exit 1", 1, false, fact.Unknown},
		{"go test -run TestMissing && false", 1, true, fact.Unknown},
		{"go test -run TestAdded . >/dev/null", 0, true, fact.Pass},
		{"test -f feature", 1, false, fact.Fail},
		{"statusgen --consumers", 0, false, fact.Pass},
	} {
		c := one("6", "ci", tc.run)
		e := evidence{Outcome: Outcome{Exit: tc.exit}, hollow: tc.empty}
		got := decideBase(c, e, true, nil, false)
		if got.result != tc.want || (tc.want == fact.Unknown && got.blocker == nil) {
			t.Errorf("%q: got %+v want %v", tc.run, got, tc.want)
		}
		if tc.exit != 0 && decide(c, e, true, nil, false).result != fact.Fail {
			t.Errorf("lost head failure for %q", tc.run)
		}
	}
}

func TestPodCannotSupplyConsumerFailure(t *testing.T) {
	c := one("6", "ci", "statusgen --consumers || exit 1")
	o := Order{Image: someImage}
	exit := 0
	res := fact.CheckResult{ID: c.ID, Hash: c.Hash(), Result: fact.Pass, Exit: &exit, Output: "sha256:" + someImage[len(someImage)-64:], Sandbox: Sealed{someImage}.Name()}
	asked := Ordered{Check: c, Base: true}
	if why := o.impossible(asked, res); why != "" {
		t.Fatal(why)
	}
	res.Base = fact.Fail
	if o.impossible(asked, res) == "" {
		t.Fatal("unproved consumer failure accepted from a pod")
	}
}
