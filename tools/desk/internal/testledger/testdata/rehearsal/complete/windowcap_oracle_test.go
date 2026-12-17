package windowcap

import "testing"

// characterization: windowcap docs/investigations/2026-12-05-windowcap-oracle.md
func TestCharCapChangeMidWindow(t *testing.T) {
	w := New(1)
	w.Allow()
	w.Cap = 2
	if !w.Allow() {
		t.Fatal("a raised Cap admits nothing more in the same window")
	}
	if w.Allow() {
		t.Fatal("a write past the raised Cap is admitted")
	}
}

// characterization: windowcap docs/investigations/2026-12-05-windowcap-oracle.md
func TestCharNonPositiveCap(t *testing.T) {
	for _, limit := range []int{0, -1} {
		if New(limit).Allow() {
			t.Fatalf("a Cap of %d admits a write", limit)
		}
	}
}

// regression: class #8560
func TestG1RetriedRefusalsFree(t *testing.T) {
	w := New(2)
	w.Allow()
	w.Allow()
	for range 3 {
		w.Allow() // refused: the window is full
	}
	w.Cap = 5
	admitted := 0
	for range 3 {
		if w.Allow() {
			admitted++
		}
	}
	if admitted != 3 {
		t.Fatalf("after three refused retries a Cap of 5 admitted %d of the 3 writes left, want 3", admitted)
	}
}

// regression: class #8560
func TestG2RefusedBurstFree(t *testing.T) {
	w := New(0)
	for range 5 {
		w.Allow() // refused: a Cap of zero admits nothing
	}
	w.Cap = 2
	for range 2 {
		if !w.Allow() {
			t.Fatal("a refused burst at the start of the window left it exhausted")
		}
	}
}

// regression: class #8560
func TestG3RaisedCapAdmits(t *testing.T) {
	w := New(1)
	w.Allow()
	w.Allow() // refused
	w.Cap = 2
	if !w.Allow() {
		t.Fatal("after one refused attempt, raising Cap by one admitted no further write")
	}
}
