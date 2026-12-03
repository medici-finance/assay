//go:build darwin || linux

package cellcache

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// pressedUnderRecord builds a cache over its budget with a live consumer
// record: one compiler-cache entry past the safety floor (trimmable), one
// younger (kept), and module data (kept). Trimming the old entry clears the
// pressure and leaves the cache inside a launch's margins.
func pressedUnderRecord(t *testing.T) Policy {
	t.Helper()
	p := fixture(t)
	p.Budget = 900
	liveRecord(t, p)
	material(t, p, "build/00/old-a", 900)
	age(t, p, "build/00/old-a", 5*time.Hour)
	material(t, p, "build/01/young-a", 10)
	age(t, p, "build/01/young-a", 30*time.Minute)
	material(t, p, "mod/cache/keep", 50)
	// Quiet top-level directories, as a warm cache has: the launch's
	// lock-free test only leans on a measurement taken after them.
	for _, name := range []string{"build", "mod"} {
		age(t, p, name, time.Hour)
	}
	return p
}

// Every maintenance pass whose final measurement shows no pressure records a
// clean full measurement, whatever pass took it and whatever consumer records
// it found, so the next launch admits without another clean. The wipe row is
// the reported instance; the clean and sweep rows hold the class.
//
// regression: #8132
func TestCacheWipeThenLaunch(t *testing.T) {
	for _, c := range []struct {
		name string
		pass func(Policy) (Report, error)
	}{
		{"wipe", func(p Policy) (Report, error) { return Wipe(p, false) }},
		{"clean", func(p Policy) (Report, error) { return Check(p, false) }},
		{"sweep", func(p Policy) (Report, error) { return CheckRecorded(p.Root, false) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := pressedUnderRecord(t)
			r, err := c.pass(p)
			if err != nil || r.Outcome != "checked-clean" || len(r.SkippedActive) != 1 {
				t.Fatalf("%s cleared pressure under a live record but did not record clean: %+v %v", c.name, r, err)
			}
			if exists(p, "build/00/old-a") {
				t.Fatalf("%s left the entry past the safety floor", c.name)
			}
			if !exists(p, "build/01/young-a") || !exists(p, "mod/cache/keep") {
				t.Fatalf("%s removed data a live consumer record pins", c.name)
			}
			got, err := Prepare(p)
			if err != nil || got.Outcome != "checked-clean" {
				t.Fatalf("launch after %s refused without a second clean: %+v %v", c.name, got, err)
			}
		})
	}
}

// A wipe that cannot end clean (pressure remains) leaves a record a launch
// refuses; the refusal names the clean that must follow the wipe.
//
// regression: #8132
func TestCacheWipeDeferNamesClean(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(t *testing.T, p *Policy)
	}{
		{"records", func(t *testing.T, p *Policy) {
			// Only a young entry: nothing past the safety floor to trim.
			p.Budget = 100
			liveRecord(t, *p)
			material(t, *p, "build/00/young-a", 200)
			age(t, *p, "build/00/young-a", 30*time.Minute)
		}},
		{"no-records", func(t *testing.T, p *Policy) {
			// Whole roots go, but the filesystem floor stays out of reach.
			if _, err := Check(*p, false); err != nil {
				t.Fatal(err)
			}
			material(t, *p, "build/00/old-a", 10)
			p.Floor = 1 << 62
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := fixture(t)
			c.setup(t, &p)
			r, err := Wipe(p, false)
			var d *Deferred
			if !errors.As(err, &d) || r.Outcome != "storage-deferred" || !r.Wipe {
				t.Fatalf("want a storage-deferred wipe record, got %+v %v", r, err)
			}
			_, err = Prepare(p)
			if err == nil {
				t.Fatal("launch admitted a cache whose last wipe left pressure")
			}
			for _, want := range []string{"a clean must follow the wipe", "run cellctl cache <cell> clean before retrying launch"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("refusal %q does not name %q", err, want)
				}
			}
		})
	}
}
