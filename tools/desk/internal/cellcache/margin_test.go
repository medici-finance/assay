//go:build darwin || linux

package cellcache

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// marginBand is a cache under a 4096-byte budget (free-space margin: the
// floor plus 1024 bytes) with free space above the floor but 900 bytes inside
// the margin (or short bytes), size under the high-water mark: the band where a launch defers
// on the free-space margin and, before the margin trigger, a clean found no
// cause to act. The free-space read grows by whatever the trim removed, as a
// real volume would.
func marginBand(t *testing.T, files map[string]int, ages map[string]time.Duration, records bool, short uint64) (Policy, *manager) {
	t.Helper()
	const floor = uint64(1) << 30
	p := banded(t, files)
	p.Floor = floor
	if records {
		liveRecord(t, p)
	}
	for name, d := range ages {
		age(t, p, name, d)
	}
	m, _ := held(t, p, false)
	base := floor + 1024 - short
	m.free = func(string) (uint64, error) {
		gained := uint64(0)
		for name, n := range files {
			if _, err := os.Lstat(filepath.Join(p.Root, name)); os.IsNotExist(err) {
				gained += uint64(n)
			}
		}
		return base + gained, nil
	}
	return p, m
}

// A launch deferred on the free-space margin names a clean, and that clean
// trims compiler-cache entries oldest first, past the safety floor only,
// until the margin is met; the launch then admits. mod/ is never trimmed, and
// with no live record nothing is removed whole either: the margin is not
// pressure.
//
// regression: #8115
func TestCacheMarginTrim(t *testing.T) {
	for _, records := range []bool{true, false} {
		name := "no-records"
		if records {
			name = "records"
		}
		t.Run(name, func(t *testing.T) {
			files := map[string]int{"build/00/older-d": 1000, "build/01/old-a": 1400, "build/02/young-a": 500, "mod/a": 100}
			ages := map[string]time.Duration{"build/00/older-d": 10 * time.Hour, "build/01/old-a": 5 * time.Hour, "build/02/young-a": 30 * time.Minute}
			_, m := marginBand(t, files, ages, records, 900)
			// Record a fresh measurement with room to spare, so the launch
			// below refuses on the margin alone, with a judged remedy.
			short := m.free
			m.free = func(string) (uint64, error) { return bigFree, nil }
			if r, err := finish(m, m.check(false)); err != nil || r.TrimmedBuild != 0 {
				t.Fatalf("pass with room to spare: %+v %v", r, err)
			}
			m.free = short
			_, err := m.launchCheck()
			var d *Deferred
			if !errors.As(err, &d) {
				t.Fatalf("launch admitted inside the margin: %v", err)
			}
			got := err.Error()
			wantText(t, got, "within the margin of floor", defaultRemedy+"; if it still refuses", "free at least 900 bytes")
			refuseText(t, got, cannotClear, "trims no cache data")

			r, err := finish(m, m.check(false))
			if err != nil || r.Outcome != "checked-clean" {
				t.Fatalf("margin clean: %+v %v", r, err)
			}
			lw := r.LowWater
			if lw == nil || lw.Trigger != "margin" || !lw.Reached || lw.TargetBytes != 2100 {
				t.Fatalf("margin trim report: %+v", lw)
			}
			if exists(m.p, "build/00/older-d") || r.TrimmedBuild != 1 {
				t.Fatalf("the oldest entry was not trimmed: %+v", r)
			}
			for _, kept := range []string{"build/01/old-a", "build/02/young-a", "mod/a"} {
				if !exists(m.p, kept) {
					t.Fatalf("%s removed: the margin trim takes the oldest build/ entries first, and only build/", kept)
				}
			}
			if s := shortfallOf(t, r); s != nil {
				t.Fatalf("shortfall left after the margin trim: %+v", s)
			}
			if r, err := m.launchCheck(); err != nil {
				t.Fatalf("the named clean did not restore admission: %+v %v", r, err)
			}
		})
	}
}

// The margin trim never crosses the safety floor: with every entry young it
// removes nothing and reports the floor as the reason it stopped short.
//
// regression: #8115
func TestCacheMarginKeepsFloor(t *testing.T) {
	files := map[string]int{"build/00/young-a": 3000}
	_, m := marginBand(t, files, map[string]time.Duration{"build/00/young-a": 30 * time.Minute}, true, 900)
	r, err := finish(m, m.check(false))
	if err != nil || r.Outcome != "checked-clean" || r.TrimmedBuild != 0 || !exists(m.p, "build/00/young-a") {
		t.Fatalf("the margin trim crossed the safety floor: %+v %v", r, err)
	}
	if lw := r.LowWater; lw == nil || lw.Trigger != "margin" || lw.Reached || lw.ShortfallBytes != 900 {
		t.Fatalf("floor shortfall not reported: %+v", lw)
	}
}

// When the compiler cache could not cover the margin even emptied, a clean
// leaves it warm and the refusal says a clean alone cannot clear it.
//
// regression: #8115
func TestCacheMarginBuildTooSmall(t *testing.T) {
	files := map[string]int{"build/00/old-a": 500, "mod/a": 2500}
	_, m := marginBand(t, files, map[string]time.Duration{"build/00/old-a": 10 * time.Hour}, true, 900)
	r, err := finish(m, m.check(false))
	if err != nil || r.TrimmedBuild != 0 || r.LowWater != nil || !exists(m.p, "build/00/old-a") {
		t.Fatalf("a clean evicted a compiler cache too small to clear the margin: %+v %v", r, err)
	}
	s := shortfallOf(t, r)
	if s == nil || s.FreeShort != 900 {
		t.Fatalf("shortfall: %+v", s)
	}
	wantText(t, s.Remedy, cannotClear, "free at least 900 bytes")
	refuseText(t, s.Remedy, defaultRemedy)
}

// The margin trim takes exactly the bytes the margin is short and stops:
// not down to the low-water mark, and not every entry past the trim age.
//
// regression: #8115
func TestCacheMarginTrimDepth(t *testing.T) {
	for _, base := range []time.Duration{12 * time.Hour, 32 * time.Hour} {
		t.Run(base.String(), func(t *testing.T) {
			files := map[string]int{"mod/a": 100}
			ages := map[string]time.Duration{}
			for i := 0; i < 9; i++ {
				name := fmt.Sprintf("build/%02x/e%d-a", i, i)
				files[name] = 300
				ages[name] = base + time.Duration(9-i)*time.Hour
			}
			_, m := marginBand(t, files, ages, true, 100)
			r, err := finish(m, m.check(false))
			if err != nil || r.Outcome != "checked-clean" {
				t.Fatalf("margin clean: %+v %v", r, err)
			}
			if lw := r.LowWater; lw == nil || lw.Trigger != "margin" || lw.TargetBytes != 2700 || !lw.Reached {
				t.Fatalf("margin trim report: %+v", lw)
			}
			if r.TrimmedBuild != 1 || r.TrimmedBuildBytes != 300 || exists(m.p, "build/00/e0-a") {
				t.Fatalf("a 100-byte shortfall took %d entries (%d bytes); want the one oldest", r.TrimmedBuild, r.TrimmedBuildBytes)
			}
		})
	}
}
