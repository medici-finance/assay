package convert

import (
	"slices"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

func TestALostEntryStopsTheConversion(t *testing.T) {
	hold := tree.Hold{ID: "Q1", Why: "it is slow", State: tree.HoldOpen}
	check := fact.Check{ID: "1", Class: "ci", Run: "make x"}
	other := check
	other.Run = "make y"
	made := &tree.Brief{Checks: []fact.Check{check}}
	e := Rewrite{Brief: "demo/01", ID: "1", Do: "command"}
	for name, c := range map[string]struct {
		written tree.Brief
		lost    bool
	}{
		"all there":     {tree.Brief{Holds: []tree.Hold{hold}, Checks: made.Checks}, false},
		"no question":   {tree.Brief{Checks: made.Checks}, true},
		"another check": {tree.Brief{Holds: []tree.Hold{hold}, Checks: []fact.Check{other}}, true},
		"no check":      {tree.Brief{Holds: []tree.Hold{hold}}, true},
	} {
		r := &Report{}
		r.list(kindHolds, "demo/01 Q1", "", hasHold("demo/01", hold))
		r.list(kindChecks, "demo/01 1", "", hasChecks(made, e, []string{"1"}))
		r.list(kindChecks, "demo/01 2", notApplied, nil)
		err := r.again(&tree.Tree{ByID: map[fact.ID]*tree.Brief{"demo/01": &c.written}})
		if (err != nil) != c.lost {
			t.Errorf("%s: %v", name, err)
		}
		if want := (Fate{Kind: kindChecks, Given: 2, Found: 1, NotApplied: 1}); !c.lost && !slices.Contains(r.Fates, want) {
			t.Errorf("%s: %+v", name, r.Fates)
		}
	}
}

func TestNoSettingApprovesWhatNobodyCouldCompare(t *testing.T) {
	b := &tree.Brief{ID: "demo/01"}
	found, why := []gate.Unsettled{{Check: "1", Brought: true}, {Check: "2", Brought: true, Since: true}}, []gate.Reason{{Detail: "it cannot be read"}}
	for _, how := range []string{AlteredOpen, AlteredUnguarded, AlteredApproved} {
		if a := judge(b, found, why, how); a == nil || a.Approved || a.Why == "" || a.Brought != 2 || a.Since != 1 {
			t.Errorf("%s: %+v", how, a)
		}
	}
	if a := judge(b, nil, nil, AlteredApproved); a != nil {
		t.Errorf("nothing to approve: %+v", a)
	}
}
