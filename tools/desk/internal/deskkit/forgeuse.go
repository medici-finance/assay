package deskkit

import (
	"net/http"
	"strconv"
	"sync/atomic"
)

// forgeLeft is one more than the fewest requests the forge said are left, 0 while it said nothing.
var forgeLeft atomic.Int64

// ForgeUse is what this process has asked of the forge so far, repeats included, and what the
// forge says is left this hour. The two limits a read can meet, for plain requests and for
// queries, count as one: the one that is nearer.
func ForgeUse() (requests, left int64, said bool) {
	l := forgeLeft.Load()
	return perfForgeCalls.Load(), l - 1, l > 0
}

// forgeAlone counts the items and commits that a shared request did not give whole.
var forgeAlone atomic.Int64

// ForgeAlone is how many of them this process has read by themselves.
func ForgeAlone() int64 { return forgeAlone.Load() }

// ResetForgeUse starts the count for a new run.
func ResetForgeUse() {
	perfForgeCalls.Store(0)
	forgeLeft.Store(0)
	forgeAlone.Store(0)
	ResetLabelsAlone()
}

func noteForgeLimit(h http.Header) {
	switch h.Get("X-RateLimit-Resource") {
	case "core", "graphql":
	default:
		return
	}
	n, err := strconv.ParseInt(h.Get("X-RateLimit-Remaining"), 10, 64)
	if err != nil || n < 0 {
		return
	}
	for {
		old := forgeLeft.Load()
		if old != 0 && old <= n+1 || forgeLeft.CompareAndSwap(old, n+1) {
			return
		}
	}
}
