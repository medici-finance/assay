//go:build darwin || linux

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcache"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func readCacheReport(t *testing.T, p cellcache.Policy) cellcache.Report {
	t.Helper()
	b, err := os.ReadFile(p.ReportPath())
	if err != nil {
		t.Fatal(err)
	}
	var rep cellcache.Report
	if err := json.Unmarshal(b, &rep); err != nil {
		t.Fatal(err)
	}
	return rep
}

func editCacheReport(t *testing.T, p cellcache.Policy, edit func(*cellcache.Report)) {
	t.Helper()
	rep := readCacheReport(t, p)
	edit(&rep)
	b, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.ReportPath(), b, 0600); err != nil {
		t.Fatal(err)
	}
}

// oldCell is a cell whose cache was measured at 100 bytes long ago. Nothing else
// is wrong with it.
func oldCell(t *testing.T, cells string) cellcache.Policy {
	t.Helper()
	p := warmedCell(t, cells, 100)
	makeOld(t, p)
	return p
}

func makeOld(t *testing.T, p cellcache.Policy) {
	t.Helper()
	editCacheReport(t, p, func(r *cellcache.Report) { r.After.At = time.Now().Add(-40 * time.Minute).UTC() })
}

// growDeep fills the cache past its budget in a folder that exists already, so
// that the top of the cache does not change.
func growDeep(t *testing.T, p cellcache.Policy) string {
	t.Helper()
	name := "build/00/late"
	before, err := os.Stat(filepath.Join(p.Root, "build"))
	if err != nil {
		t.Fatal(err)
	}
	cacheMaterial(t, p, name, 2<<20)
	if err := os.Chtimes(filepath.Join(p.Root, "build"), before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(p.Root, name)
}

// A dry run does not wait for a measurement of a cache whose numbers are only
// old. It says how old they are, and changes nothing.
func TestPruneCacheDryRunOld(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	p := oldCell(t, withCellsRoot(t))
	before := readCacheReport(t, p)
	if rc, errout := runCapErr(t, []string{"prune", "--dry-run"}); rc != deskkit.ExitOK {
		t.Fatalf("prune rc = %d; stderr:\n%s", rc, errout)
	}
	if after := readCacheReport(t, p); !after.After.At.Equal(before.After.At) {
		t.Error("the dry run rewrote the report")
	}
	holdCellCacheLock(t, p)

	rc, errout := runCapErr(t, []string{"prune", "--dry-run"})
	if rc != deskkit.ExitOK {
		t.Fatalf("prune rc = %d; stderr:\n%s", rc, errout)
	}
	if !strings.Contains(errout, "cache root "+p.Root+": last measured 40m") ||
		!strings.Contains(errout, "ago at 100 of 1048576 budget bytes, and not measured again in a dry run") {
		t.Errorf("the dry run does not say how old the measurement is:\n%s", errout)
	}
	if strings.Contains(errout, "could-not-check: cache") || strings.Contains(errout, "cache-checked") {
		t.Errorf("the dry run took the cache lock, or counted the cache:\n%s", errout)
	}
}

// --no-cache measures nothing early either.
func TestPruneCacheNoCacheNotAhead(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	p := oldCell(t, withCellsRoot(t))
	before := readCacheReport(t, p)
	if rc, errout := runCapErr(t, []string{"prune", "--no-cache"}); rc != deskkit.ExitOK {
		t.Fatalf("prune rc = %d; stderr:\n%s", rc, errout)
	}
	// A measurement that was started would still be running.
	time.Sleep(200 * time.Millisecond)
	if after := readCacheReport(t, p); !after.After.At.Equal(before.After.At) {
		t.Error("the cache was measured")
	}
}

// The early measurement finds the cells under a linked cells root too.
func TestPruneCacheAheadLinkedRoot(t *testing.T) {
	cells := withCellsRoot(t)
	p := oldCell(t, cells)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(cells, link); err != nil {
		t.Fatal(err)
	}
	if a, ok := measureAhead(link, nil)()[p.Root]; !ok || a.err != nil {
		t.Errorf("not measured: %+v", a)
	}
}

// A live sweep measures such a cache while it goes through the worktrees, not
// after them: the measurement is there before a worktree is removed.
func TestPruneCacheMeasuredBeside(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	target := addWorktree(t, "merged")
	writeFile(t, filepath.Join(work, "mainline.txt"), "marched forward\n")
	mustGit(t, work, "add", "mainline.txt")
	mustGit(t, work, "commit", "-m", "advance mainline")
	mustGit(t, work, "update-ref", "refs/remotes/origin/main", mustGit(t, work, "rev-parse", "HEAD"))
	p := oldCell(t, withCellsRoot(t))

	// The registrations are read again once the worktree is deleted, which is
	// before the cache pass.
	read := worktreePathsFn
	t.Cleanup(func() { worktreePathsFn = read })
	asked, measured := false, false
	worktreePathsFn = func(g *pathGuard, dir string) (map[string]bool, error) {
		asked = true
		for deadline := time.Now().Add(5 * time.Second); !measured && time.Now().Before(deadline); time.Sleep(time.Millisecond) {
			measured = time.Since(readCacheReport(t, p).After.At) < time.Minute
		}
		return read(g, dir)
	}

	rc, errout := runCapErr(t, []string{"prune"})
	if rc != deskkit.ExitOK {
		t.Fatalf("prune rc = %d; stderr:\n%s", rc, errout)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) || !asked {
		t.Fatalf("the worktree was not removed, so nothing was proved: %v\n%s", err, errout)
	}
	if !measured {
		t.Errorf("the cache was not measured while the worktrees were gone through:\n%s", errout)
	}
	if strings.Contains(errout, "cache") {
		t.Errorf("a clean cache is not silent:\n%s", errout)
	}
	if rep := readCacheReport(t, p); rep.Outcome != "checked-clean" || time.Since(rep.After.At) > time.Minute {
		t.Errorf("no fresh measurement was recorded: %+v", rep)
	}
}

// What grew since an old measurement is seen by the next live sweep, although
// nothing at the top of the cache shows it.
func TestPruneCacheOldGrown(t *testing.T) {
	work := newRepo(t)
	withEnv(t, work)
	p := warmedCell(t, withCellsRoot(t), 100)
	if err := os.MkdirAll(filepath.Join(p.Root, "build/00"), 0700); err != nil {
		t.Fatal(err)
	}
	late := growDeep(t, p)
	old := time.Now().Add(-3 * time.Hour)
	if err := os.Chtimes(filepath.Join(p.Root, "build"), old, old); err != nil {
		t.Fatal(err)
	}
	makeOld(t, p)
	if !cellcache.OnlyOld(p.Root) {
		t.Fatal("the fixture shows its growth at the top")
	}

	rc, errout := runCapErr(t, []string{"prune"})
	if rc != deskkit.ExitOK || !strings.Contains(errout, "cache-reclaimed 1 (2097252 logical bytes)") {
		t.Fatalf("rc = %d; the grown cache was not reclaimed:\n%s", rc, errout)
	}
	if _, err := os.Stat(late); !os.IsNotExist(err) {
		t.Fatal("the cache is still over its budget", err)
	}
}

// Only a cache that is well inside its limits is measured early. One that may be
// near them, or whose record cannot be leaned on, gets its turn after the
// worktrees, and is measured then.
func TestPruneCacheNearLimitNotAhead(t *testing.T) {
	cases := map[string]func(t *testing.T, p cellcache.Policy){
		"size": func(t *testing.T, p cellcache.Policy) {
			editCacheReport(t, p, func(r *cellcache.Report) { *r.After.LogicalBytes = (1<<20)/4*3 + 1 })
		},
		"free space": func(t *testing.T, p cellcache.Policy) {
			editCacheReport(t, p, func(r *cellcache.Report) { r.Policy.Floor = 1 << 62 })
		},
		"future-dated": func(t *testing.T, p cellcache.Policy) {
			editCacheReport(t, p, func(r *cellcache.Report) { r.After.At = time.Now().Add(time.Hour) })
		},
		"failed": func(t *testing.T, p cellcache.Policy) {
			editCacheReport(t, p, func(r *cellcache.Report) { r.Outcome = "could-not-check" })
		},
		"cut report": func(t *testing.T, p cellcache.Policy) {
			if err := os.Truncate(p.ReportPath(), 200); err != nil {
				t.Fatal(err)
			}
		},
		"unreadable report": func(t *testing.T, p cellcache.Policy) {
			if os.Getuid() == 0 {
				t.Skip("root reads every file")
			}
			if err := os.Chmod(p.ReportPath(), 0); err != nil {
				t.Fatal(err)
			}
		},
		"fresh": func(t *testing.T, p cellcache.Policy) {
			editCacheReport(t, p, func(r *cellcache.Report) { r.After.At = time.Now().UTC() })
		},
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			cells := withCellsRoot(t)
			p := oldCell(t, cells)
			edit(t, p)
			if got := measureAhead(cells, nil)(); len(got) != 0 {
				t.Errorf("measured early: %+v", got)
			}
			if name == "fresh" {
				return
			}
			holdCellCacheLock(t, p)
			res, warns := sweepCellCaches(cells, false, nil, nil)
			if len(warns) != 1 || !strings.Contains(warns[0], "could-not-check") {
				t.Errorf("passed without a measurement: %+v %v", res, warns)
			}
		})
	}
}

// A cache in a registered worktree, or owned by one, is left for its turn: this
// sweep may remove the worktree, and then reaps the cache.
func TestPruneCacheOfWorktreeNotAhead(t *testing.T) {
	cells := withCellsRoot(t)
	p := oldCell(t, cells)
	cell := filepath.Dir(p.Root)
	owner := t.TempDir()
	editCacheReport(t, p, func(r *cellcache.Report) { r.Policy.Domain = cellcache.DomainFor(owner) })
	marker := filepath.Join(p.Root, "owner")
	b, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	b = []byte(strings.Replace(string(b), p.Domain, cellcache.DomainFor(owner), 1))
	if err := os.WriteFile(marker, b, 0600); err != nil {
		t.Fatal(err)
	}
	for name, worktrees := range map[string][]string{
		"owner":   {"/elsewhere", owner},
		"lies in": {"/elsewhere", cell},
		"other":   {cell + "-other", strings.TrimSuffix(cell, "e")},
	} {
		got := measureAhead(cells, worktrees)()
		if early := len(got) == 1; early != (name == "other") {
			t.Errorf("%s: measured early: %v", name, early)
		}
		makeOld(t, p)
	}
}

// The early answer is used only when it is clean and the free space has not
// fallen since. Otherwise the cache is measured at its turn.
func TestPruneCacheAheadAnswers(t *testing.T) {
	clean := func(p cellcache.Policy) cellcache.Report {
		size, free := int64(100), uint64(math.MaxInt64)
		return cellcache.Report{Policy: p, Outcome: "checked-clean", After: cellcache.Measurement{At: time.Now(), LogicalBytes: &size, AvailableBytes: &free}}
	}
	cases := []struct {
		name   string
		answer func(cellcache.Policy) cacheAnswer
		again  bool
		bytes  int64
	}{
		{name: "clean", answer: func(p cellcache.Policy) cacheAnswer { return cacheAnswer{rep: clean(p)} }},
		{name: "clean after a trim", bytes: 7, answer: func(p cellcache.Policy) cacheAnswer {
			r := clean(p)
			r.Reclaimed = 7
			return cacheAnswer{rep: r}
		}},
		{name: "free space fell", again: true, answer: func(p cellcache.Policy) cacheAnswer {
			p.Floor = 1 << 62
			return cacheAnswer{rep: clean(p)}
		}},
		{name: "a launch voided it", again: true, bytes: 7, answer: func(p cellcache.Policy) cacheAnswer {
			r := cellcache.Report{Policy: p, Outcome: "could-not-check", Reclaimed: 7}
			return cacheAnswer{rep: r, err: &cellcache.Deferred{Report: r}}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cells := withCellsRoot(t)
			p := oldCell(t, cells)
			res, warns := sweepCellCaches(cells, false, nil, map[string]cacheAnswer{p.Root: c.answer(p)})
			if len(warns) != 0 || res.checked != 1 || res.reclaimedBytes != c.bytes {
				t.Errorf("%+v %v", res, warns)
			}
			if again := time.Since(readCacheReport(t, p).After.At) < time.Minute; again != c.again {
				t.Errorf("measured again: %v, want %v", again, c.again)
			}
		})
	}
}

// Two sweeps at once over one cache that has grown past its budget: both end, the
// cache is within its budget, and the record is clean.
func TestPruneCacheTwoSweeps(t *testing.T) {
	cells := withCellsRoot(t)
	for range 5 {
		p := oldCell(t, cells)
		late := growDeep(t, p)
		old := time.Now().Add(-3 * time.Hour)
		for _, d := range []string{"build", "mod"} {
			if err := os.Chtimes(filepath.Join(p.Root, d), old, old); err != nil {
				t.Fatal(err)
			}
		}
		makeOld(t, p)
		var reclaimed int
		var mu sync.Mutex
		var both sync.WaitGroup
		for range 2 {
			both.Go(func() {
				res, warns := sweepCellCaches(cells, false, nil, measureAhead(cells, nil)())
				mu.Lock()
				defer mu.Unlock()
				reclaimed += res.reclaimed
				if len(warns) != 0 || res.checked != 1 {
					t.Errorf("%+v %v", res, warns)
				}
			})
		}
		both.Wait()
		if _, err := os.Stat(late); !os.IsNotExist(err) || reclaimed == 0 {
			t.Fatalf("still over the budget: %v, reclaimed %d", err, reclaimed)
		}
		if rep := readCacheReport(t, p); rep.Outcome != "checked-clean" {
			t.Fatalf("recorded %+v", rep)
		}
		if err := os.RemoveAll(filepath.Dir(p.Root)); err != nil {
			t.Fatal(err)
		}
	}
}

// A launch during the sweep gets its lease, keeps its files, and leaves a clean
// record behind, whenever it comes.
func TestPruneCacheLaunchDuringSweep(t *testing.T) {
	cells := withCellsRoot(t)
	p := oldCell(t, cells)
	for i := range 2000 {
		cacheMaterial(t, p, fmt.Sprintf("build/%02x/%04d-d", i%256, i), 10)
	}
	old := time.Now().Add(-time.Hour)
	for _, d := range []string{"build", "mod"} {
		if err := os.Chtimes(filepath.Join(p.Root, d), old, old); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 20 {
		makeOld(t, p)
		wait := measureAhead(cells, nil)
		time.Sleep(time.Duration(i) * 500 * time.Microsecond)
		lease, err := cellcache.Acquire(p.Env())
		if err != nil {
			t.Fatalf("round %d: the launch was refused: %v", i, err)
		}
		res, warns := sweepCellCaches(cells, false, nil, wait())
		if len(warns) != 0 || res.notable() {
			t.Fatalf("round %d: %+v %v", i, res, warns)
		}
		if rep := readCacheReport(t, p); rep.Outcome != "checked-clean" || time.Since(rep.After.At) > time.Minute {
			t.Fatalf("round %d: recorded %+v", i, rep)
		}
		if err := lease.Finish(true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build/07/0007-d")); err != nil {
		t.Fatal("a file of the cache went away", err)
	}
}
