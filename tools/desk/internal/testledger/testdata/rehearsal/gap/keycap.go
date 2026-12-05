// Package keycap admits at most Cap writes per key per window (rehearsal-gap, synthetic).
package keycap

import "strings"

// Window counts each key's admitted writes against a cap until Reset.
type Window struct {
	Cap  int
	used map[string]int
}

// New returns a window that admits limit writes per key.
func New(limit int) *Window { return &Window{Cap: limit, used: map[string]int{}} }

// Allow reports whether one more write for key fits the window, and counts it if so.
func (w *Window) Allow(key string) bool {
	key = strings.ToLower(key)
	if w.used[key] >= w.Cap {
		return false
	}
	w.used[key]++
	return true
}

// Reset opens a new window for every key.
func (w *Window) Reset() { w.used = map[string]int{} }
