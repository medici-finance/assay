// Package windowcap admits at most Cap writes per window (rehearsal-complete, synthetic).
package windowcap

// Window counts admitted writes against a cap until Reset.
type Window struct {
	Cap  int
	used int
}

// New returns a window that admits limit writes.
func New(limit int) *Window { return &Window{Cap: limit} }

// Allow reports whether one more write fits the window. Only an admitted write is counted; a
// refused attempt consumes nothing (DR-rehearsal-windowcap, amendment 2026-12-05).
// semantic: S-rehearsal-windowcap
func (w *Window) Allow() bool {
	if w.used >= w.Cap {
		return false
	}
	w.used++
	return true
}

// Reset opens a new window.
func (w *Window) Reset() { w.used = 0 }
