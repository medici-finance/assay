// Package windowcap admits at most Cap writes per window (rehearsal-complete, synthetic).
package windowcap

// Window counts writes against a cap until Reset.
type Window struct {
	Cap  int
	used int
}

// New returns a window that admits limit writes.
func New(limit int) *Window { return &Window{Cap: limit} }

// Allow reports whether one more write fits the window.
func (w *Window) Allow() bool {
	w.used++ // counts the attempt, admitted or refused (class rehearsal-complete g1)
	return w.used <= w.Cap
}

// Reset opens a new window.
func (w *Window) Reset() { w.used = 0 }
