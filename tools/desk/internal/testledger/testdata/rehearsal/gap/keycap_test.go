package keycap

import "testing"

// characterization: keycap docs/investigations/2026-12-05-keycap-oracle.md
func TestCharAllowWithinCap(t *testing.T) {
	w := New(1)
	if !w.Allow("a") || !w.Allow("b") {
		t.Fatal("a key's first write is refused")
	}
}

// characterization: keycap docs/investigations/2026-12-05-keycap-oracle.md
func TestCharAllowRefusesOverCap(t *testing.T) {
	w := New(1)
	w.Allow("a")
	if w.Allow("a") {
		t.Fatal("a key's write past Cap is admitted")
	}
}

// characterization: keycap docs/investigations/2026-12-05-keycap-oracle.md
func TestCharResetOpensWindow(t *testing.T) {
	w := New(1)
	w.Allow("a")
	w.Reset()
	if !w.Allow("a") {
		t.Fatal("a key's write after Reset is refused")
	}
}

// characterization: keycap docs/investigations/2026-12-05-keycap-oracle.md
func TestCharKeyCaseFolded(t *testing.T) {
	w := New(1)
	w.Allow("Repo")
	if w.Allow("repo") {
		t.Fatal("keys differing only in case are counted apart")
	}
}

// characterization: keycap docs/investigations/2026-12-05-keycap-oracle.md
func TestCharKeysCountedApart(t *testing.T) {
	w := New(2)
	w.Allow("a")
	w.Allow("a")
	for i := 0; i < 2; i++ {
		if !w.Allow("b") {
			t.Fatal("one key's attempts spent another key's cap")
		}
	}
}

// characterization: keycap docs/investigations/2026-12-05-keycap-oracle.md
func TestCharEmptyKeyAdmitted(t *testing.T) {
	w := New(1)
	if !w.Allow("") {
		t.Fatal("the empty key is refused for its content")
	}
}

// characterization: keycap docs/investigations/2026-12-05-keycap-oracle.md
func TestCharZeroCapAdmitsNone(t *testing.T) {
	for _, limit := range []int{0, -1} {
		w := New(limit)
		if w.Allow("a") {
			t.Fatalf("Cap %d admitted a write", limit)
		}
	}
}

// characterization: keycap docs/investigations/2026-12-05-keycap-oracle.md
func TestCharCapChangeApplies(t *testing.T) {
	w := New(1)
	w.Allow("a")
	w.Cap = 2
	if !w.Allow("a") {
		t.Fatal("a raised Cap did not apply from the next Allow")
	}
	w.Reset()
	w.Cap = 3
	w.Allow("b")
	w.Allow("b")
	w.Cap = 1
	if w.Allow("b") {
		t.Fatal("a lowered Cap did not apply against the count the window already holds")
	}
}

// characterization: keycap docs/investigations/2026-12-05-keycap-oracle.md
func TestCharResetClearsEveryKey(t *testing.T) {
	w := New(1)
	w.Allow("a")
	w.Allow("b")
	w.Reset()
	if !w.Allow("a") || !w.Allow("b") {
		t.Fatal("Reset left a key's count in place")
	}
}

// regression: class #8564
func TestRefusedRetriesSpendNothing(t *testing.T) {
	// g1: two refused retries for `ingest` must not cost it two admitted writes.
	w := New(1)
	w.Allow("ingest")
	w.Allow("ingest")
	w.Allow("ingest")
	w.Cap = 3
	for i := 0; i < 2; i++ {
		if !w.Allow("ingest") {
			t.Fatal("refused retries were charged against the key's cap")
		}
	}
}

// regression: class #8564
func TestRefusedBurstLeavesBudget(t *testing.T) {
	// g2: a refused burst for `export` must leave its budget unspent.
	w := New(0)
	for i := 0; i < 5; i++ {
		w.Allow("export")
	}
	w.Cap = 2
	for i := 0; i < 2; i++ {
		if !w.Allow("export") {
			t.Fatal("a refused burst exhausted the key")
		}
	}
}

// regression: class #8564
func TestRaisedCapAdmitsAfterRefusal(t *testing.T) {
	// g3: after one refused attempt for `sync`, raising Cap by one admits one more write.
	w := New(1)
	w.Allow("sync")
	w.Allow("sync")
	w.Cap = 2
	if !w.Allow("sync") {
		t.Fatal("the refused attempt consumed the raised Cap")
	}
}
