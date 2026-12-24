package repair

import (
	"testing"
	"time"
)

func TestMerge(t *testing.T) {
	a := Obligation{TS: "2026-12-01T00:00:00Z", State: "needs-assignment", Attempt: 1, ClaimID: "c1", RepairPR: "p1"}
	b := Obligation{TS: "2026-12-02T00:00:00Z", State: "repairing", ResponsibleRole: "worker", Attempt: 2, LeaseTS: "2026-12-02T00:00:00Z",
		RepairPR: "p2", Rows: []int{3}}
	for _, m := range []Obligation{a.merge(b), b.merge(a)} {
		if m.State != "repairing" || m.Attempt != 2 || m.ClaimID != "" || m.TS != b.TS || len(m.Rows) != 1 || m.ResponsibleRole != "worker" {
			t.Errorf("merge = %+v", m)
		}
	}
	if got := a.merge(b).RepairPR; got != "p1" {
		t.Errorf("the first repair change gave way to %s", got)
	}
}

func TestAssignable(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		kind, state, lease string
		want               bool
	}{
		{"implementation", "needs-assignment", "", true},
		{"check-definition", "needs-assignment", "", true},
		{"human-action", "needs-assignment", "", false},
		{"implementation", "awaiting-merge", "", false},
		{"implementation", "repairing", "not a time", true},
		{"implementation", "repairing", now.Format(time.RFC3339), false},
		{"implementation", "repairing", now.Add(-Lease).Format(time.RFC3339), true},
	} {
		if got := (Obligation{BlockerKind: c.kind, State: c.state, LeaseTS: c.lease}).Assignable(now); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
