package keycap

import "testing"

// characterization: keycap oracle.md
func TestCharAllowWithinCap(t *testing.T) {
	w := New(1)
	if !w.Allow("a") || !w.Allow("b") {
		t.Fatal("a key's first write is refused")
	}
}

// characterization: keycap oracle.md
func TestCharAllowRefusesOverCap(t *testing.T) {
	w := New(1)
	w.Allow("a")
	if w.Allow("a") {
		t.Fatal("a key's write past Cap is admitted")
	}
}

// characterization: keycap oracle.md
func TestCharRefusedWriteIsFree(t *testing.T) {
	w := New(1)
	w.Allow("a")
	w.Allow("a") // refused
	w.Cap = 2
	if !w.Allow("a") {
		t.Fatal("the refused attempt was counted")
	}
}

// characterization: keycap oracle.md
func TestCharKeyCaseFolded(t *testing.T) {
	w := New(1)
	w.Allow("Repo")
	if w.Allow("repo") {
		t.Fatal("keys differing only in case are counted apart")
	}
}
