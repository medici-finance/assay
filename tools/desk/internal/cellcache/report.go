package cellcache

import (
	"fmt"
	"strings"
)

const (
	// reportLimit is the largest report.json its readers accept. record never
	// writes one over it.
	reportLimit = 64 << 10
	// reportExamples and reportTextBytes bound each list and each free text in
	// a recorded report, so that what a pass accumulates cannot reach
	// reportLimit.
	reportExamples  = 8
	reportTextBytes = 512
)

// bounded is r as record writes it: each list cut to its first reportExamples
// entries, with the number left out counted in Omitted, and each list entry and
// reason cut to reportTextBytes. r itself is not changed, so what a command
// prints stays whole. A new list in Report or TmpSweep belongs here.
func (r Report) bounded() Report {
	omitted := map[string]int{}
	list := func(name string, in []string) []string {
		if n := len(in) - reportExamples; n > 0 {
			omitted[name] = n
			in = in[:reportExamples]
		}
		if in == nil {
			return nil
		}
		out := make([]string, len(in))
		for i, s := range in {
			out[i] = clip(s)
		}
		return out
	}
	r.Reason = clip(r.Reason)
	r.SkippedActive = list("skipped_active", r.SkippedActive)
	r.SweptStale = list("swept_stale", r.SweptStale)
	r.Failures = list("failures", r.Failures)
	if r.Tmp != nil {
		tmp := *r.Tmp
		tmp.Reason = clip(tmp.Reason)
		tmp.Removed = list("tmp_sweep.removed", tmp.Removed)
		tmp.Held = list("tmp_sweep.held", tmp.Held)
		r.Tmp = &tmp
	}
	r.Omitted = omitted
	return r
}

// clip cuts s to reportTextBytes, on a rune boundary, and says how much it cut.
func clip(s string) string {
	if len(s) <= reportTextBytes {
		return s
	}
	kept := strings.ToValidUTF8(s[:reportTextBytes], "")
	return fmt.Sprintf("%s [%d more bytes not recorded]", kept, len(s)-len(kept))
}
