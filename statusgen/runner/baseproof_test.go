package runner

import (
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// The same exit can mean a defect or a check that never ran.
// regression: #9527
func TestFailFirstRefusalGuard(t *testing.T) {
	for _, tc := range []struct {
		run   string
		exit  int
		empty []string
		want  fact.Result
	}{
		{"statusgen --consumers --delivery abcdef0", 2, nil, fact.Unknown},
		{"statusgen --consumers || exit 1", 1, nil, fact.Unknown},
		{"go test -run TestMissing && false", 1, []string{"TestMissing"}, fact.Unknown},
		{"go test -run TestAdded . >/dev/null", 0, []string{"TestAdded"}, fact.Pass},
		{"/tmp/statusgen-fn22 --root . --consumers --brief forge-neutral/22", 2, nil, fact.Unknown},
		{`"$d/sg" --root . --consumers`, 2, nil, fact.Unknown},
		{"go test -v -run TestAdded . | grep -F -- '--- PASS: TestAdded '", 1, []string{"TestAdded"}, fact.Fail},
		{"test -f feature", 1, nil, fact.Fail},
		{"statusgen --consumers", 0, nil, fact.Pass},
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

// A check that asks for the PASS line of a test which the work adds fails before the work, and that is
// its answer. So is a file that is missing beside an empty go test.
// regression: #9527
func TestNamedTestBeforeTheWork(t *testing.T) {
	needNetns(t)
	rp := newRepo(t)
	rp.commit(map[string]string{"go.mod": "module example.test/m\n\ngo 1.21\n", "a.go": "package m\n"})
	delivery := rp.commit(map[string]string{"feature": "x\n", "a_test.go": "package m\n\nimport \"testing\"\n\nfunc TestNew(*testing.T) {}\n"})
	want := map[string]fact.Result{"1": fact.Fail, "2": fact.Fail, "3": fact.Fail, "4": fact.Unknown}
	e, err := testRunner(t, rp).Run(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{
		one("1", "ci", `o=$(mktemp) && go test -count=1 -v -run '^TestNew$' . > "$o" 2>&1 && grep -F -- '--- PASS: TestNew ' "$o"`),
		one("2", "ci", `f=$(mktemp) && go test -count=1 -v . -run '^TestNew$' > "$f" 2>&1; test "$(grep -c -F -e "--- PASS: TestNew " "$f")" -eq 1`),
		one("3", "ci", "go test -v -run '^TestNew$' . >/dev/null 2>&1; test -f feature"),
		one("4", "ci", "go test -v -run '^TestNew$' . | grep -e '=== RUN'"),
	}, Commit: delivery, Delivery: delivery, Base: []string{"1", "2", "3", "4"}, By: verifier})
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range e.Run.Checks {
		if got.Result != fact.Pass || got.Base != want[got.ID] {
			t.Errorf("%s: %v, and before the work %v, want %v", got.ID, got.Result, got.Base, want[got.ID])
		}
	}
}
