// Package windowcap admits at most Cap writes per window (rehearsal-complete, synthetic).
package windowcap

// Window counts admitted writes against a cap until Reset. A Window is not safe for
// concurrent use: callers serialize their calls.
//
// semantic: S-rehearsal-windowcap
type Window struct {
	Cap  int
	used int
}

// New returns a window that admits limit writes.
func New(limit int) *Window { return &Window{Cap: limit} }

// Allow reports whether one more write fits the window, and counts it when it does. A
// refused attempt consumes nothing from the window (DR-rehearsal-windowcap, amended).
func (w *Window) Allow() bool {
	if w.used >= w.Cap {
		return false
	}
	w.used++
	return true
}

// Reset opens a new window.
func (w *Window) Reset() { w.used = 0 }
