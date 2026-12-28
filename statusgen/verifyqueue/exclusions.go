package verifyqueue

import "strings"

// The dispatch exclusions a brief's own frontmatter carries: markers that keep
// an offline verifier run from producing the brief's Evidence. statusgen's
// board (row 0 of placeAwaiting's bucketing) and verifyloop's classifier read
// the same value sets here, so neither can drift from the other.

// onlineLanes is the set of `verify-lane:` values that mean "not this repo's
// offline tree". A value outside this set (or empty) is not an online lane.
var onlineLanes = map[string]bool{
	"online":       true,
	"live":         true,
	"live-session": true,
	"cluster":      true,
	"session":      true,
}

// notInRepair are the falsey `in-repair:` values, so an author can carry the
// field explicitly set to "no" without stranding the brief out of the queue.
var notInRepair = map[string]bool{
	"no":    true,
	"false": true,
	"none":  true,
	"":      true,
}

// OnlineLane reports whether a `verify-lane:` value names a lane an offline
// verifier run cannot reach. Case and surrounding space are ignored.
func OnlineLane(lane string) bool {
	return onlineLanes[strings.ToLower(strings.TrimSpace(lane))]
}

// InRepair reports whether an `in-repair:` value says an in-flight table-repair
// pipeline owns the brief's Verify table. Any value but a falsey one (no,
// false, none, empty) does. Case and surrounding space are ignored.
func InRepair(value string) bool {
	return !notInRepair[strings.ToLower(strings.TrimSpace(value))]
}
