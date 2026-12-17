package windowcap

import "testing"

// characterization: windowcap docs/investigations/2026-12-05-windowcap-oracle.md
func TestCharAllowWithinCap(t *testing.T) {
	w := New(2)
	first, second := w.Allow(), w.Allow()
	if !first || !second {
		t.Fatal("the first Cap writes are refused")
	}
}

// characterization: windowcap docs/investigations/2026-12-05-windowcap-oracle.md
func TestCharAllowRefusesOverCap(t *testing.T) {
	w := New(1)
	w.Allow()
	if w.Allow() {
		t.Fatal("a write past Cap is admitted")
	}
}

// characterization: windowcap docs/investigations/2026-12-05-windowcap-oracle.md
func TestCharResetOpensWindow(t *testing.T) {
	w := New(1)
	w.Allow()
	w.Reset()
	if !w.Allow() {
		t.Fatal("a write after Reset is refused")
	}
}
