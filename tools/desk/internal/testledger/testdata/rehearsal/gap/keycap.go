// Package keycap admits at most Cap attempts per key per window (rehearsal-gap, synthetic).
package keycap

import "strings"

// Window counts each key's admitted attempts against a cap until Reset.
//
// semantic: S-rehearsal-keycap
type Window struct {
	Cap  int
	used map[string]int
}

// New returns a window that admits limit attempts per key.
func New(limit int) *Window { return &Window{Cap: limit, used: map[string]int{}} }

// Allow reports whether one more attempt for key fits the window. Only an admitted attempt is
// counted; a refused one consumes nothing (DR-rehearsal-keycap, amended 2026-12-05).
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
