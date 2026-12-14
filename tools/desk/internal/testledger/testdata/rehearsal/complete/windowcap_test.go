package windowcap

import "testing"

// characterization: windowcap oracle.md
func TestCharAllowWithinCap(t *testing.T) {
	w := New(2)
	first, second := w.Allow(), w.Allow()
	if !first || !second {
		t.Fatal("the first Cap writes are refused")
	}
}

// characterization: windowcap oracle.md
func TestCharAllowRefusesOverCap(t *testing.T) {
	w := New(1)
	w.Allow()
	if w.Allow() {
		t.Fatal("a write past Cap is admitted")
	}
}

// characterization: windowcap oracle.md
func TestCharResetOpensWindow(t *testing.T) {
	w := New(1)
	w.Allow()
	w.Reset()
	if !w.Allow() {
		t.Fatal("a write after Reset is refused")
	}
}

// characterization: windowcap oracle.md
func TestCharRefusedWriteIsCounted(t *testing.T) {
	w := New(1)
	w.Allow()
	w.Allow() // refused, and counted today
	w.Cap = 2
	if w.Allow() {
		t.Fatal("the refused attempt was not counted")
	}
}
