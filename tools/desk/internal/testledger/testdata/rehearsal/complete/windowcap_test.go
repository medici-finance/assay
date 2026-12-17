package windowcap

import "testing"

// characterization: tools/desk/internal/testledger/testdata/rehearsal/complete docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md
func TestCharAllowWithinCap(t *testing.T) {
	w := New(2)
	first, second := w.Allow(), w.Allow()
	if !first || !second {
		t.Fatal("the first Cap writes are refused")
	}
}

// characterization: tools/desk/internal/testledger/testdata/rehearsal/complete docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md
func TestCharAllowRefusesOverCap(t *testing.T) {
	w := New(1)
	w.Allow()
	if w.Allow() {
		t.Fatal("a write past Cap is admitted")
	}
}

// characterization: tools/desk/internal/testledger/testdata/rehearsal/complete docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md
func TestCharResetOpensWindow(t *testing.T) {
	w := New(1)
	w.Allow()
	w.Reset()
	if !w.Allow() {
		t.Fatal("a write after Reset is refused")
	}
}

// characterization: tools/desk/internal/testledger/testdata/rehearsal/complete docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md
func TestCharRefusedWriteIsCounted(t *testing.T) {
	w := New(1)
	w.Allow()
	w.Allow() // refused, and counted today
	w.Cap = 2
	if w.Allow() {
		t.Fatal("the refused attempt was not counted")
	}
}

// characterization: tools/desk/internal/testledger/testdata/rehearsal/complete docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md
func TestCharNewSetsCap(t *testing.T) {
	if got := New(3).Cap; got != 3 {
		t.Fatalf("New(3).Cap = %d, want 3", got)
	}
}

// characterization: tools/desk/internal/testledger/testdata/rehearsal/complete docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md
func TestCharZeroCapAdmitsNothing(t *testing.T) {
	for _, limit := range []int{0, -1} {
		if New(limit).Allow() {
			t.Fatalf("a Cap of %d admitted a write", limit)
		}
	}
}

// characterization: tools/desk/internal/testledger/testdata/rehearsal/complete docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md
func TestCharCapRaiseAppliesNext(t *testing.T) {
	w := New(1)
	w.Allow()
	w.Cap = 2
	if !w.Allow() {
		t.Fatal("a raised Cap did not admit the next write")
	}
	if w.Allow() {
		t.Fatal("a write past the raised Cap is admitted")
	}
}

// characterization: tools/desk/internal/testledger/testdata/rehearsal/complete docs/investigations/2026-12-17-tools-desk-internal-testledger-testdata-rehearsal-complete-oracle.md
func TestCharCapLowerAppliesNext(t *testing.T) {
	w := New(3)
	w.Allow()
	w.Allow()
	w.Cap = 1
	if w.Allow() {
		t.Fatal("a lowered Cap admitted a write past the count the window holds")
	}
}

// regression: class #9128
func TestRaiseAfterRetriesAdmits(t *testing.T) {
	w := New(2)
	w.Allow()
	w.Allow()
	for i := 0; i < 3; i++ {
		w.Allow() // a refused retry
	}
	w.Cap += 3
	for i := 0; i < 3; i++ {
		if !w.Allow() {
			t.Fatalf("raised Cap admitted %d of 3 writes after refused retries", i)
		}
	}
	if w.Allow() {
		t.Fatal("a write past the raised Cap is admitted")
	}
}

// regression: class #9128
func TestRaiseAfterBurstAdmits(t *testing.T) {
	w := New(0)
	for i := 0; i < 4; i++ {
		w.Allow() // a refused burst at the start of the window
	}
	w.Cap = 2
	for i := 0; i < 2; i++ {
		if !w.Allow() {
			t.Fatalf("raised Cap admitted %d of 2 writes after a refused burst", i)
		}
	}
}

// regression: class #9128
func TestRaiseByOneAfterRefusal(t *testing.T) {
	w := New(1)
	w.Allow()
	w.Allow() // refused
	w.Cap++
	if !w.Allow() {
		t.Fatal("raising Cap by one after a refusal admitted no write")
	}
}
