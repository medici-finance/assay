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
func TestCharRefusedWriteIsCounted(t *testing.T) {
	w := New(1)
	w.Allow("a")
	w.Allow("a") // refused, and counted today
	w.Cap = 2
	if w.Allow("a") {
		t.Fatal("the refused attempt was not counted")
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
	if !w.Allow("b") || !w.Allow("b") {
		t.Fatal("one key's attempts spent another key's cap")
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
	w.Cap = 1
	w.Reset()
	w.Allow("b")
	w.Cap = 0
	if w.Allow("c") {
		t.Fatal("a lowered Cap did not apply from the next Allow")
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
