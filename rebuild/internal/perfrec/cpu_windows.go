package perfrec

// This build cannot measure processor time and says so, rather than reporting zero.
func cpuMillis() (int64, bool) { return 0, false }

const cpuNone = CPUUnsupported
