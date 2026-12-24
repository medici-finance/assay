package cellcache

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// The outcomes of a check.
const (
	Clean    = "checked-clean"
	Deferred = "storage-deferred" // still over budget, or too little space is free
	Unknown  = "could-not-check"
)

type Measurement struct {
	At             time.Time `json:"at"`
	LogicalBytes   *int64    `json:"logical_bytes"`
	AvailableBytes *uint64   `json:"available_bytes"`

	build int64 // of the compiler cache
}

// Report is what one check found and did. The last one of a cache is its report.json.
type Report struct {
	Schema            string         `json:"schema"`
	Policy            Policy         `json:"policy"`
	Filesystem        string         `json:"filesystem"`
	Outcome           string         `json:"outcome"`
	Reason            string         `json:"reason,omitempty"`
	DryRun            bool           `json:"dry_run"`
	Before            Measurement    `json:"before"`
	After             Measurement    `json:"after"`
	SkippedActive     []string       `json:"skipped_active"`
	SweptStale        []string       `json:"swept_stale,omitempty"`
	Reclaimed         int64          `json:"reclaimed_logical_bytes"`
	TrimmedBuild      int            `json:"trimmed_build_entries"`
	TrimmedBuildBytes int64          `json:"trimmed_build_bytes"`
	Failures          []string       `json:"failures"`
	LowWater          *lowWaterTrim  `json:"low_water_trim,omitempty"`
	Admission         string         `json:"admission,omitempty"`
	LaunchShortfall   *Shortfall     `json:"launch_shortfall,omitempty"`
	Tmp               *tmpSweep      `json:"tmp_sweep,omitempty"`
	Wipe              bool           `json:"wipe,omitempty"`
	Omitted           map[string]int `json:"omitted,omitempty"`

	Reclaimable, Stale bool `json:"-"` // of a refused launch: a check may help; the measurement was too old
}

// DeferredError is the refusal that comes with a report whose outcome is not Clean.
type DeferredError struct{ Report Report }

func (d *DeferredError) Error() string {
	advice := "; free space or wait for consumers"
	if s := d.Report.LaunchShortfall; s != nil && strings.Contains(d.Report.Reason, s.Remedy) {
		advice = ""
	}
	return fmt.Sprintf("storage-deferred: %s; inspect cellctl cache <cell> status%s, then retry the same item (nothing claimed)", d.Report.Reason, advice)
}

func (r Report) result() (Report, error) {
	if r.Outcome != Clean {
		return r, &DeferredError{r}
	}
	return r, nil
}

func (r *Report) fail(format string, args ...any) {
	r.Failures = append(r.Failures, fmt.Sprintf(format, args...))
}

const reportLimit = 64 << 10

// bounded is r with its lists and texts cut to what its readers take.
func (r Report) bounded() Report {
	const most = 8
	r.Omitted = map[string]int{}
	list := func(name string, in []string) (out []string) {
		if n := len(in) - most; n > 0 {
			r.Omitted[name], in = n, in[:most]
		}
		if in != nil {
			out = []string{}
		}
		for _, s := range in {
			out = append(out, clip(s))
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
	return r
}

func clip(s string) string {
	const most = 512
	if len(s) <= most {
		return s
	}
	kept := strings.ToValidUTF8(s[:most], "")
	return fmt.Sprintf("%s [%d more bytes not recorded]", kept, len(s)-len(kept))
}

// lowWaterTrim says how far a trim of the compiler cache got.
type lowWaterTrim struct {
	Trigger        string `json:"trigger"`
	TargetBytes    int64  `json:"target_bytes"`
	MinAgeSeconds  int64  `json:"min_age_seconds"`
	Reached        bool   `json:"low_water_reached"`
	ShortfallBytes int64  `json:"shortfall_bytes,omitempty"`
	Reason         string `json:"reason,omitempty"`
}

func (lw *lowWaterTrim) settle(after Measurement, t trimmed) {
	switch {
	case after.LogicalBytes == nil:
		lw.Reason = "the cache could not be re-measured after the trim; inspect failures"
		return
	case *after.LogicalBytes <= lw.TargetBytes:
		lw.Reached = true
		return
	case t.young:
		lw.Reason = fmt.Sprintf("every compiler-cache entry left is younger than the %s safety floor", time.Duration(lw.MinAgeSeconds)*time.Second)
	case t.err != nil:
		lw.Reason = "refused compiler-cache entries were skipped; inspect failures"
	default:
		lw.Reason = "what remains is not trimmable: module cache or files that are not compiler-cache entries"
	}
	lw.ShortfallBytes = *after.LogicalBytes - lw.TargetBytes
}

// Shortfall is why the next launch would be refused although the cache is within its policy, and what would help.
type Shortfall struct {
	SizeOverBytes     int64  `json:"size_over_bytes,omitempty"`
	FreeShortBytes    uint64 `json:"free_short_bytes,omitempty"`
	OutsideBuildBytes *int64 `json:"outside_build_bytes,omitempty"`
	Remedy            string `json:"remedy"`
}

const (
	cleanFirst = "run cellctl cache <cell> clean before retrying launch"
	wipeOption = ", or with no live consumer run cellctl cache <cell> wipe"
)

// shortfall takes nil for what is not known: the size of all but the compiler cache, and the free space.
func (p Policy) shortfall(size int64, outside *int64, freeNow *uint64) *Shortfall {
	high, need, free := p.highWater(), p.freeNeed(), uint64(math.MaxUint64)
	if freeNow != nil {
		free = *freeNow
	}
	if need < p.Floor {
		need = math.MaxUint64
	}
	s := &Shortfall{SizeOverBytes: max(size-high, 0), OutsideBuildBytes: outside}
	if free < need {
		s.FreeShortBytes = need - free
	}
	if s.SizeOverBytes == 0 && s.FreeShortBytes == 0 {
		return nil
	}
	pressed, held, removable := size > p.Budget || free < p.Floor, false, size
	if !pressed && outside != nil {
		held, removable = *outside > high, size-*outside
	}
	cannot := s.SizeOverBytes > 0 && held || uint64(max(removable, 0)) < s.FreeShortBytes
	var options []string
	if s.SizeOverBytes > 0 {
		budget := (size/3 + min(size%3, 1)) * 4
		raise := fmt.Sprintf("raise CELL_GO_CACHE_BYTES to at least %d", budget)
		if more := p.Floor + uint64(budget/4); more >= p.Floor && free < more {
			raise += fmt.Sprintf(" (that budget also needs %d free bytes; %d are available)", more, free)
		}
		switch {
		case pressed:
		case held:
			raise = fmt.Sprintf("%d bytes outside the compiler cache are over the %d-byte margin and a clean removes them only under "+
				"disk or budget pressure: %s%s", *outside, high, raise, wipeOption)
		case outside == nil:
			raise += " (a clean keeps module data and young compiler-cache entries)"
		default:
			age := p.MinAge()
			if *outside > p.lowWater() {
				age = max(age, p.BuildAge())
			}
			raise = fmt.Sprintf("wait until enough compiler-cache entries have been unused for %s and clean again (entries in use "+
				"stay young), or %s", age, raise)
		}
		options = append(options, raise)
	}
	if s.FreeShortBytes > 0 {
		option := fmt.Sprintf("free at least %d bytes on the cache filesystem", s.FreeShortBytes)
		switch {
		case s.SizeOverBytes > 0 || pressed:
		case !cannot:
			option += fmt.Sprintf(" (a clean takes only compiler-cache entries unused for %s)", p.MinAge())
		default:
			option = "a clean trims only compiler-cache entries at this level, so " + option
			if size > 0 && uint64(size) >= s.FreeShortBytes {
				option += wipeOption
			}
		}
		options = append(options, option)
	}
	lead := cleanFirst + "; if it still refuses, "
	if cannot {
		lead = "a clean alone cannot clear this: "
	}
	s.Remedy = lead + strings.Join(options, "; ")
	return s
}
