// Package windowcap admits at most Cap attempts per window (rehearsal-complete, synthetic).
package windowcap

// Window counts attempts against a cap until Reset.
type Window struct {
	Cap  int
	used int
}

// New returns a window that admits limit attempts.
func New(limit int) *Window { return &Window{Cap: limit} }

// Allow reports whether one more attempt fits the window. Every attempt is counted, admitted
// or refused (DR-rehearsal-windowcap).
func (w *Window) Allow() bool {
	w.used++
	return w.used <= w.Cap
}

// Reset opens a new window.
func (w *Window) Reset() { w.used = 0 }
