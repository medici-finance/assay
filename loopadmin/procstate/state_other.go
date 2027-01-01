//go:build unix && !linux && !darwin

package procstate

// zombiesOnly cannot read process states here, so signal 0 stands.
func zombiesOnly(int) bool { return false }
