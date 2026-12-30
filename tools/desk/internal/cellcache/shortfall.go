package cellcache

import (
	"fmt"
	"math"
	"strings"
)

// LaunchShortfall says why a cache is outside a bounded launch's headroom
// margins and what can bring it back inside. A checked-clean pass carries one
// when its own measurement misses a margin: clean by measurement is not the
// same as admissible. It is a diagnostic only. It changes no outcome, margin,
// retention rule or authority to remove anything.
type LaunchShortfall struct {
	// SizeOverBytes is how far the logical size is above three quarters of
	// the budget.
	SizeOverBytes int64 `json:"size_over_bytes,omitempty"`
	// FreeShortBytes is how far available space is below the floor plus a
	// quarter of the budget.
	FreeShortBytes uint64 `json:"free_short_bytes,omitempty"`
	// OutsideBuildBytes is the measured size not under build/, which no trim
	// takes. Absent when no pass measured it.
	OutsideBuildBytes *int64 `json:"outside_build_bytes,omitempty"`
	Remedy            string `json:"remedy"`
}

const (
	cleanCommand = "cellctl cache <cell> clean"
	cleanFirst   = "run " + cleanCommand + " before retrying launch"
	cleanCannot  = "a clean alone cannot clear this"
	wipeOption   = ", or with no live consumer run cellctl cache <cell> wipe"
)

// freeNeed is the free space a bounded launch requires. It wraps when the
// configured floor is unsatisfiable; callers test need < Floor for that.
func (p Policy) freeNeed() uint64 { return p.Floor + uint64(p.Budget/4) }

// shortfall is the one place a headroom remedy is worded, so no refusal names
// a remedy without having judged whether it can reach the margin. size is the
// logical size, outside the bytes not under build/ (nil: not measured) and free
// the available bytes (nil: not read). It returns nil when neither margin is
// known to be missed.
func (p Policy) shortfall(size int64, outside *int64, free *uint64) *LaunchShortfall {
	s := &LaunchShortfall{OutsideBuildBytes: outside}
	if size > p.HighWater() {
		s.SizeOverBytes = size - p.HighWater()
	}
	need := p.freeNeed()
	if need < p.Floor {
		need = math.MaxUint64
	}
	if free != nil && *free < need {
		s.FreeShortBytes = need - *free
	}
	if s.SizeOverBytes == 0 && s.FreeShortBytes == 0 {
		return nil
	}
	// Only pressure lets a clean remove whole roots, mod/ included. Over the
	// high-water mark, or short of the free-space margin, a clean trims the
	// compiler cache only (see checkMode).
	pressed := size > p.Budget || (free != nil && *free < p.Floor)
	held := !pressed && outside != nil && *outside > p.HighWater()
	// removable is the most one clean could take, an upper bound.
	var removable int64
	switch {
	case pressed:
		removable = size
	case outside != nil:
		removable = size - *outside
	default:
		removable = size
	}
	cannot := (s.SizeOverBytes > 0 && held) || uint64(max(removable, 0)) < s.FreeShortBytes

	var options []string
	if s.SizeOverBytes > 0 {
		// The smallest budget whose three-quarter margin covers size.
		budget := (size/3 + min(size%3, 1)) * 4
		raise := fmt.Sprintf("raise CELL_GO_CACHE_BYTES to at least %d", budget)
		if more := p.Floor + uint64(budget/4); free != nil && more >= p.Floor && *free < more {
			raise += fmt.Sprintf(" (that budget also needs %d free bytes; %d are available)", more, *free)
		}
		switch {
		case pressed:
			options = append(options, raise)
		case held:
			options = append(options, fmt.Sprintf("%d bytes outside the compiler cache are over the %d-byte margin and a clean removes them only under disk or budget pressure: %s%s", *outside, p.HighWater(), raise, wipeOption))
		case outside == nil:
			options = append(options, raise+" (a clean keeps module data and young compiler-cache entries)")
		default:
			age := p.MinAge()
			if *outside > p.LowWater() {
				// Only the age trim runs: see checkMode.
				age = max(age, p.BuildAge())
			}
			options = append(options, fmt.Sprintf("wait until enough compiler-cache entries have been unused for %s and clean again (entries in use stay young), or %s", age, raise))
		}
	}
	if s.FreeShortBytes > 0 {
		free := fmt.Sprintf("free at least %s on the cache filesystem", sized(s.FreeShortBytes))
		if s.SizeOverBytes == 0 {
			if !pressed && cannot {
				free = "a clean trims only compiler-cache entries at this level, so " + free
			} else if !pressed {
				free += fmt.Sprintf(" (a clean takes only compiler-cache entries unused for %s)", p.MinAge())
			}
			if cannot && !pressed && size > 0 && uint64(size) >= s.FreeShortBytes {
				free += wipeOption
			}
		}
		options = append(options, free)
	}
	lead := cleanFirst + "; if it still refuses, "
	if cannot {
		lead = cleanCannot + ": "
	}
	s.Remedy = lead + strings.Join(options, "; ")
	return s
}
