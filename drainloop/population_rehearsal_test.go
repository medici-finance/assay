package drainloop

import (
	"context"
	"reflect"
	"testing"
	"time"
)

// Two independent refill decisions share a stale view, not a slot counter.
func TestPopulationRefillPreview(t *testing.T) {
	now := cellNow()
	var peers []*RoleCapacity
	for _, id := range []string{"w1", "w2"} {
		gauge, err := NewRoleCapacity(CapacityConfig{Cell: "cell", Role: "worker-desk", Instance: id, Target: 2, Burst: 1, MaxAge: time.Minute, Now: func() time.Time { return now }})
		if err != nil {
			t.Fatal(err)
		}
		peers = append(peers, gauge)
	}
	observe := func(active [3]int, wantActive, wantRefill int) {
		t.Helper()
		now = now.Add(time.Second)
		for i, g := range peers {
			for j, id := range []string{"old-worker", "w1", "w2"} {
				err := g.Observe(CapacityObservation{Source: id, Cell: "cell", Role: "worker-desk", Instance: id, Generation: "1", Active: active[j], Draining: j == 0, ObservedAt: now})
				if err != nil {
					t.Fatal(err)
				}
			}
			est := g.Estimate()
			if !est.Known || est.Active != wantActive || est.Draining != active[0] || est.Own != active[i+1] || est.Target != 2 || g.Refill(est.Own, 1) != wantRefill {
				t.Fatalf("unexpected estimate %+v", est)
			}
			if g.Refill(est.Own, 0) != wantRefill {
				t.Fatal("role-wide correction hidden by instance cap")
			}
		}
		t.Logf("observed active=%d including draining=%d, role target=2, each peer offers %d", wantActive, active[0], wantRefill)
	}
	store, err := NewFileClaim(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	claim := func(id string, want bool) {
		t.Helper()
		ok, err := store.Claim(id)
		if err != nil || ok != want {
			t.Fatalf("claim %s: got %v / %v", id, ok, err)
		}
	}
	claim("item-7", true)
	observe([3]int{1, 0, 0}, 1, 1)
	claim("item-7", false)
	claim("item-8", true)
	claim("item-8", false)
	claim("item-9", true)
	observe([3]int{1, 1, 1}, 3, 0)
	if err := store.Release("item-7"); err != nil {
		t.Fatal(err)
	}
	observe([3]int{0, 1, 1}, 2, 0)
	t.Log("item-7 retained until completion. Competing item-8 refused. Independent refill converged after refresh and completion.")
}

func TestPopulationBrakePreview(t *testing.T) {
	d, c, a := cellFixture(t)
	ctx := context.Background()
	first := cellRequest(t, d, c, "7", 90)
	if err := a.Commit(ctx, first); err != nil {
		t.Fatal(err)
	}
	extra := cellRequest(t, d, c, "8", 1)
	before := cellRead(t, d)
	if err := a.Commit(ctx, extra); err == nil || err.Error() != "budget exhausted" {
		t.Fatalf("unexpected admission result: %v", err)
	}
	if !reflect.DeepEqual(before, cellRead(t, d)) {
		t.Fatal("rejected admission mutated durable fixture state")
	}
	if err := a.CheckEffect(ctx, first.Permit); err != nil {
		t.Fatal(err)
	}
	t.Log("CellAuthority held one extra unit with 90 reserved and 10 protected. Original permit still valid.")
}
