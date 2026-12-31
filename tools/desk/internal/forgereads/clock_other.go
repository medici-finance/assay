//go:build !linux && !darwin && !windows

package forgereads

// No clock known to be shared by all processes here: answers are revalidated, never joined.
func hostNow() (int64, bool) { return 0, false }

func bootID() string { return "" }
