// Package keycap admits at most Cap attempts per key per window (rehearsal-gap, synthetic).
package keycap

import "strings"

// Window counts each key's attempts against a cap until Reset.
type Window struct {
	Cap  int
	used map[string]int
}

// New returns a window that admits limit attempts per key.
func New(limit int) *Window { return &Window{Cap: limit, used: map[string]int{}} }

// Allow reports whether one more attempt for key fits the window. Every attempt is counted,
// admitted or refused (DR-rehearsal-keycap).
func (w *Window) Allow(key string) bool {
	key = strings.ToLower(key)
	w.used[key]++
	return w.used[key] <= w.Cap
}

// Reset opens a new window for every key.
func (w *Window) Reset() { w.used = map[string]int{} }
