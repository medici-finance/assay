//go:build darwin || linux

package cellcache

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These controls cover the band where a measurement is checked-clean but a
// bounded launch still refuses it for headroom. They read the report's
// serialized form, the one `cellctl cache <cell> status` and `clean` print.

const (
	defaultRemedy = "run cellctl cache <cell> clean before retrying launch"
	cannotClear   = "a clean alone cannot clear this"
)

type shortJSON struct {
	SizeOver  int64  `json:"size_over_bytes"`
	FreeShort uint64 `json:"free_short_bytes"`
	Outside   *int64 `json:"outside_build_bytes"`
	Remedy    string `json:"remedy"`
}

func shortfallOf(t *testing.T, r Report) *shortJSON {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Shortfall *shortJSON `json:"launch_shortfall"`
	}
	if err = json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v.Shortfall
}

// banded is a cache under a 4096-byte budget (margin 3072) holding the named
// material, quiet at its top level so only the margins can refuse it.
func banded(t *testing.T, files map[string]int) Policy {
	t.Helper()
	p := fixture(t)
	p.Budget = 4096
	if _, err := Check(p, false); err != nil {
		t.Fatal(err)
	}
	for name, n := range files {
		material(t, p, name, n)
	}
	quiet(t, p)
	return p
}

// cleanBand runs the maintenance pass and requires the issue's state: clean
// by measurement, with a stated launch shortfall.
func cleanBand(t *testing.T, p Policy) (Report, *shortJSON) {
	t.Helper()
	r, err := Check(p, false)
	if err != nil || r.Outcome != "checked-clean" {
		t.Fatalf("pass in the band: %+v %v", r, err)
	}
	s := shortfallOf(t, r)
	if s == nil {
		t.Fatal("checked-clean report in the refusal band states no launch shortfall")
	}
	return r, s
}

// refusedLaunch requires Prepare to refuse and returns its text.
func refusedLaunch(t *testing.T, p Policy) string {
	t.Helper()
	r, err := Prepare(p)
	var d *Deferred
	if !errors.As(err, &d) {
		t.Fatalf("launch admitted inside the margin: %+v %v", r, err)
	}
	return err.Error()
}

func wantText(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Fatalf("missing %q in: %s", w, got)
		}
	}
}

func refuseText(t *testing.T, got string, banned ...string) {
	t.Helper()
	for _, w := range banned {
		if strings.Contains(got, w) {
			t.Fatalf("unwanted %q in: %s", w, got)
		}
	}
}

func admits(t *testing.T, p Policy) {
	t.Helper()
	if r, err := Prepare(p); err != nil {
		t.Fatalf("the stated remedy did not restore admission: %+v %v", r, err)
	}
}

// Module data alone holds the cache above the margin: no clean can reclaim
// it, and the refusal says so and names the remedies that can work.
//
// regression: #4180
func TestCacheModShortfall(t *testing.T) {
	p := banded(t, map[string]int{"mod/a": 3200})
	_, s := cleanBand(t, p)
	if s.SizeOver != 128 || s.Outside == nil || *s.Outside != 3200 {
		t.Fatalf("shortfall: %+v", s)
	}
	wantText(t, s.Remedy, cannotClear, "CELL_GO_CACHE_BYTES to at least 4268", "cellctl cache <cell> wipe")
	for range 2 {
		got := refusedLaunch(t, p)
		wantText(t, got, "within a quarter of budget", cannotClear, "CELL_GO_CACHE_BYTES to at least 4268", "cellctl cache <cell> wipe")
		refuseText(t, got, defaultRemedy, "free space or wait for consumers")
		cleanBand(t, p) // the clean reclaims nothing and the refusal stands
	}
	p.Budget = 4268
	admits(t, p)
}

// Compiler-cache entries too young to trim: the remedy is to wait for the age
// that applies, and once it passes, one clean restores admission.
//
// regression: #4180
func TestCacheYoungShortfall(t *testing.T) {
	cases := []struct {
		name          string
		files         map[string]int
		wait          string
		young, enough time.Duration
	}{
		{"floor-age", map[string]int{"build/00/x-a": 3200}, "2h0m0s", 0, 3 * time.Hour},
		// Module data above the low-water mark leaves only the age trim.
		{"build-age", map[string]int{"mod/a": 2500, "build/00/x-a": 700}, "24h0m0s", 3 * time.Hour, 25 * time.Hour},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := banded(t, tc.files)
			entry := filepath.Join(p.Root, "build/00/x-a")
			age := func(d time.Duration) {
				t.Helper()
				at := time.Now().Add(-d)
				if err := os.Chtimes(entry, at, at); err != nil {
					t.Fatal(err)
				}
			}
			age(tc.young)
			r, s := cleanBand(t, p)
			if r.TrimmedBuild != 0 {
				t.Fatalf("trimmed a young entry: %+v", r)
			}
			wantText(t, s.Remedy, tc.wait, "CELL_GO_CACHE_BYTES to at least 4268")
			got := refusedLaunch(t, p)
			wantText(t, got, defaultRemedy+"; if it still refuses", tc.wait, "CELL_GO_CACHE_BYTES to at least 4268")
			refuseText(t, got, cannotClear)
			age(tc.enough)
			after, err := Check(p, false)
			if err != nil || after.TrimmedBuild != 1 || shortfallOf(t, after) != nil {
				t.Fatalf("aged entry: %+v %v", after, err)
			}
			admits(t, p)
		})
	}
}

// held is a manager whose free-space read is the returned variable, so the
// free margin is exercised without depending on the host filesystem.
func held(t *testing.T, p Policy, create bool) (*manager, *uint64) {
	t.Helper()
	m, err := open(p, create)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.close)
	free := bigFree
	m.free = func(string) (uint64, error) { return free, nil }
	return m, &free
}

// The free-space margin: above the floor no clean trims anything, so the
// refusal states the bytes to free, and freeing them restores admission.
//
// regression: #4180
func TestCacheFreeShortfall(t *testing.T) {
	const floor = uint64(1) << 30
	setup := func(t *testing.T, files map[string]int) (Policy, *manager, *uint64) {
		p := banded(t, files)
		p.Floor = floor
		m, free := held(t, p, false)
		return p, m, free
	}
	pass := func(t *testing.T, m *manager) (Report, *shortJSON) {
		t.Helper()
		r, err := finish(m, m.check(false))
		if err != nil || r.Outcome != "checked-clean" {
			t.Fatalf("pass in the band: %+v %v", r, err)
		}
		return r, shortfallOf(t, r)
	}
	launch := func(t *testing.T, m *manager) string {
		t.Helper()
		r, err := m.launchCheck()
		var d *Deferred
		if !errors.As(err, &d) {
			t.Fatalf("launch admitted inside the margin: %+v %v", r, err)
		}
		return err.Error()
	}
	admitted := func(t *testing.T, m *manager) {
		t.Helper()
		if r, err := m.launchCheck(); err != nil {
			t.Fatalf("freeing disk did not restore admission: %+v %v", r, err)
		}
	}

	t.Run("above-floor", func(t *testing.T) {
		_, m, free := setup(t, map[string]int{"mod/a": 100})
		*free = floor + 100
		r, s := pass(t, m)
		if s == nil || s.FreeShort != 924 || s.SizeOver != 0 || r.Reclaimed != 0 {
			t.Fatalf("shortfall: %+v reclaimed %d", s, r.Reclaimed)
		}
		got := launch(t, m)
		wantText(t, got, "free space", cannotClear, "free at least 924 bytes")
		// 100 bytes of cache cannot cover 924, so a wipe is not offered.
		refuseText(t, got, defaultRemedy, "wipe", "CELL_GO_CACHE_BYTES", "free space or wait for consumers")
		*free = floor + 1024
		admitted(t, m)
	})
	t.Run("wipe-covers", func(t *testing.T) {
		_, m, free := setup(t, map[string]int{"mod/a": 2000})
		*free = floor + 100
		pass(t, m)
		wantText(t, launch(t, m), cannotClear, "free at least 924 bytes", "cellctl cache <cell> wipe")
	})
	// Below the floor a clean reclaims under pressure: it is named only when
	// what it can remove covers the shortfall.
	t.Run("below-floor", func(t *testing.T) {
		_, m, free := setup(t, map[string]int{"mod/a": 2000})
		if _, s := pass(t, m); s != nil {
			t.Fatalf("shortfall with room to spare: %+v", s)
		}
		*free = floor - 1
		got := launch(t, m)
		wantText(t, got, defaultRemedy+"; if it still refuses", "free at least 1025 bytes")
		refuseText(t, got, cannotClear)
		// The clean removes the 2000 bytes; the volume then has them.
		m.free = func(string) (uint64, error) {
			if _, err := os.Stat(filepath.Join(m.p.Root, "mod/a")); err == nil {
				return floor - 1, nil
			}
			return floor - 1 + 2000, nil
		}
		pass(t, m)
		admitted(t, m)
	})
	t.Run("below-floor-short", func(t *testing.T) {
		_, m, free := setup(t, map[string]int{"mod/a": 100})
		pass(t, m)
		*free = floor - 1
		got := launch(t, m)
		wantText(t, got, cannotClear, "free at least 1025 bytes")
		refuseText(t, got, defaultRemedy)
	})
	t.Run("raise-needs-free", func(t *testing.T) {
		_, m, free := setup(t, map[string]int{"mod/a": 3200})
		*free = floor + 1024
		pass(t, m)
		wantText(t, launch(t, m), "CELL_GO_CACHE_BYTES to at least 4268",
			fmt.Sprintf("that budget also needs %d free bytes", floor+1067))
	})
}

// An empty cache short of space is the same margin: it states the bytes to
// free and does not suggest waiting for consumers that hold nothing.
//
// regression: #4180
func TestCacheEmptyShortfall(t *testing.T) {
	p := fixture(t)
	p.Budget = 4096
	p.Floor = 1 << 30
	m, free := held(t, p, true)
	*free = p.Floor + 100
	r, err := m.launchCheck()
	var d *Deferred
	if !errors.As(err, &d) || r.Outcome != "storage-deferred" || d.Report.Reclaimable() {
		t.Fatalf("empty cache short of space: %+v %v", r, err)
	}
	if s := shortfallOf(t, r); s == nil || s.FreeShort != 924 {
		t.Fatalf("shortfall: %+v", s)
	}
	got := err.Error()
	wantText(t, got, "empty cache has insufficient available space", "free at least 924 bytes")
	refuseText(t, got, "wait for consumers", "wipe")
}
