//go:build darwin || linux

package cellcache

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// must ends the test on err.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// lockFree reports whether another process could take p's custody lock now.
func lockFree(p Policy) bool {
	m, err := openWithWait(p, false, 0)
	if err != nil {
		return false
	}
	m.close()
	return true
}

// aged is the modification time of a leftover the age test lets go.
func aged(p Policy) time.Time { return time.Now().Add(-2 * p.BuildAge()) }

// setFor sets a package seam until the test ends.
func setFor[T any](t *testing.T, at *T, v T) {
	t.Helper()
	old := *at
	t.Cleanup(func() { *at = old })
	*at = v
}

// TestCacheTmpSweepLeavesTheLockFree: neither walking nor removing leftovers holds
// the lock a launch needs, dry or not.
func TestCacheTmpSweepLeavesTheLockFree(t *testing.T) {
	for _, dry := range []bool{true, false} {
		p := enrolled(t)
		dir := workDir(t, p, "go-build111", aged(p))
		walked, removals := 0, 0
		onTreeWalk(t, func(path string) {
			if walked++; !lockFree(p) {
				t.Errorf("dry %v: the lock is held while %s is walked", dry, path)
			}
		})
		m := managed(t, p)
		m.remove = func(name string) error {
			if removals++; !lockFree(p) {
				t.Errorf("the lock is held while %s is removed", name)
			}
			return m.removeTree(name)
		}
		r := m.check(dry)
		if len(r.Tmp.Removed) != 1 || walked != 1 || (removals == 1) == dry || present(t, dir) != dry {
			t.Fatalf("dry %v: walked %d, removals %d: %+v", dry, walked, removals, r.Tmp)
		}
	}
}

// TestCacheTmpSweepProvesAgainUnderTheLock: what the walk found is not enough. A
// directory that changed, was replaced, or whose holder enrolled after its walk
// stays.
func TestCacheTmpSweepProvesAgainUnderTheLock(t *testing.T) {
	for _, tc := range []struct {
		name, dir string
		after     func(t *testing.T, p Policy, dir string)
		held      int
	}{
		{"changed", "go-build111", func(t *testing.T, _ Policy, dir string) {
			must(t, os.WriteFile(filepath.Join(dir, "new"), nil, 0o600))
		}, 0},
		{"replaced", "go-build111", func(t *testing.T, p Policy, dir string) {
			st, err := os.Lstat(dir)
			must(t, err)
			must(t, os.Rename(dir, filepath.Join(p.Root, "aside")))
			workDir(t, p, filepath.Base(dir), st.ModTime())
		}, 0},
		{"changed, with its time set back", "TestLeft1", func(t *testing.T, _ Policy, dir string) {
			st, err := os.Lstat(dir)
			must(t, err)
			must(t, os.WriteFile(filepath.Join(dir, "new"), nil, 0o600))
			must(t, os.Chtimes(dir, st.ModTime(), st.ModTime()))
		}, 0},
		{"held by a record", "go-build111", func(t *testing.T, p Policy, _ string) {
			at := time.Now().Add(-3 * p.BuildAge())
			record := filepath.Join(p.Root, "active-late")
			must(t, os.WriteFile(record, []byte(at.UTC().Format(time.RFC3339Nano)+"\n"), 0o600))
			must(t, os.Chtimes(record, at, at))
		}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := enrolled(t)
			now := time.Now()
			mtime := aged(p)
			if !strings.HasPrefix(tc.dir, goBuildPrefix) {
				// Its change time cannot be set back: move the clock instead.
				mtime, now = now, now.Add(2*p.BuildAge())
			}
			dir := workDir(t, p, tc.dir, mtime)
			m := managed(t, p)
			d, removable, err := m.idleWorkDir(tc.dir, now.Add(-p.BuildAge()))
			if err != nil || !removable {
				t.Fatalf("walk: removable %v, %v", removable, err)
			}
			s := &tmpSweeper{m: m, res: &TmpSweep{}, ageCut: now.Add(-p.BuildAge()), batch: []idleDir{d}}
			s.cut, s.holder, err = m.tmpCut(s.ageCut)
			must(t, err)
			time.Sleep(10 * time.Millisecond) // a change time one tick later
			tc.after(t, p, dir)
			m.dropCustody()
			s.condemn()
			if kept := s.res.Kept + s.res.Other.Kept; kept != 1 || len(s.res.Removed) != 0 || s.res.HeldCount != tc.held || len(s.refused) != 0 || !present(t, dir) {
				t.Fatalf("%+v, refused %v, present %v", s.res, s.refused, present(t, dir))
			}
		})
	}
}

// TestCacheTmpSweepBatches: a removable directory does not wait for the whole walk.
func TestCacheTmpSweepBatches(t *testing.T) {
	setFor(t, &tmpBatchFor, 0)
	p := enrolled(t)
	names := []string{"go-build111", "go-build222", "go-build333"}
	for _, n := range names {
		workDir(t, p, n, aged(p))
	}
	walked := 0
	onTreeWalk(t, func(string) {
		left := 0
		for _, n := range names {
			if present(t, filepath.Join(p.Root, tmpDir, n)) {
				left++
			}
		}
		if left != len(names)-walked {
			t.Errorf("%d directories walked, %d left", walked, left)
		}
		walked++
	})
	if r := sweepAt(t, p, time.Now(), false); len(r.Removed) != 3 || walked != 3 {
		t.Fatalf("walked %d: %+v", walked, r)
	}
}

// TestCacheTmpSweepBatchAge: a removable directory does not wait for the ones after
// it that stay, whether they are refused, held or young.
func TestCacheTmpSweepBatchAge(t *testing.T) {
	setFor(t, &tmpBatchFor, 20*time.Millisecond)
	for name, stay := range map[string]func(t *testing.T, p Policy, name string){
		"refused": func(t *testing.T, p Policy, name string) {
			sub := filepath.Join(workDir(t, p, name, aged(p)), "b001")
			must(t, os.Symlink("x", filepath.Join(sub, "link")))
			must(t, os.Chtimes(sub, aged(p), aged(p)))
		},
		"held": func(t *testing.T, p Policy, name string) { workDir(t, p, name, aged(p)) },
		"young": func(t *testing.T, p Policy, name string) {
			dir := workDir(t, p, name, time.Now())
			must(t, os.Chtimes(dir, aged(p), aged(p))) // walked, and then found young
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := enrolled(t)
			goes := workDir(t, p, "go-build000", aged(p).Add(-p.BuildAge()))
			names := []string{"go-build000"}
			for _, n := range []string{"go-build111", "go-build222", "go-build333", "go-build444"} {
				stay(t, p, n)
				names = append(names, n)
			}
			if name == "held" {
				at := aged(p).Add(-p.BuildAge() / 2)
				record := filepath.Join(p.Root, "active-old")
				must(t, os.WriteFile(record, []byte(at.UTC().Format(time.RFC3339Nano)+"\n"), 0o600))
				must(t, os.Chtimes(record, at, at))
			}
			m := managed(t, p)
			s := &tmpSweeper{m: m, res: &TmpSweep{}, ageCut: time.Now().Add(-p.BuildAge())}
			var err error
			s.cut, s.holder, err = m.tmpCut(s.ageCut)
			must(t, err)
			m.dropCustody()
			walked := 0
			onTreeWalk(t, func(path string) {
				if walked++; walked > 2 && present(t, goes) {
					t.Errorf("still there at the walk of %s", path)
				}
				time.Sleep(2 * tmpBatchFor)
			})
			s.run(names, false)
			if walked != 5 || s.res.Kept != 4 || !slices.Equal(s.res.Removed, names[:1]) {
				t.Fatalf("walked %d: %+v", walked, s.res)
			}
		})
	}
}

// TestCacheTmpSweepWithoutCustody: a lock that stays busy removes nothing, and the
// report says so.
func TestCacheTmpSweepWithoutCustody(t *testing.T) {
	setFor(t, &LockWait, 20*time.Millisecond)
	setFor(t, &tmpBatchFor, 0)
	p := enrolled(t)
	workDir(t, p, "go-build111", aged(p))
	workDir(t, p, "go-build222", aged(p))
	m := managed(t, p)
	var other *manager
	onTreeWalk(t, func(string) { other = managed(t, p) })
	r := m.sweepTmp(time.Now(), false, false)
	if other == nil || len(r.Removed) != 0 || r.Kept != 1 || r.Unreached != 1 || !strings.HasPrefix(r.Reason, "could-not-check: custody not proven: ") {
		t.Fatalf("%+v", r)
	}
	if left, err := os.ReadDir(filepath.Join(p.Root, tmpDir)); err != nil || len(left) != 2 {
		t.Fatalf("left %v, %v", left, err)
	}
}

// TestCacheTmpSweepFinishesACondemnedDirectory: a directory a killed pass had set
// aside goes at the next pass whatever its times say; a dry run counts it, and so does
// a pass that meets another one removing it.
func TestCacheTmpSweepFinishesACondemnedDirectory(t *testing.T) {
	p := enrolled(t)
	dir := workDir(t, p, condemnedPrefix+"1", time.Now())
	if r := sweepAt(t, p, time.Now(), true); r.Condemned != 1 || !present(t, dir) || r.Other != (TmpOther{}) {
		t.Fatalf("dry: %+v", r)
	}
	m := managed(t, p)
	m.remove = func(string) error { return fs.ErrNotExist } // another pass is at it too
	if r := m.sweepTmp(time.Now(), false, false); r.Condemned != 1 || r.Finished != 0 || r.Reason != "" || r.Other != (TmpOther{}) {
		t.Fatalf("still being removed by another pass: %+v", r)
	}
	if r := sweepAt(t, p, time.Now(), false); r.Condemned != 0 || r.Finished != 1 || present(t, dir) || r.Reason != "" {
		t.Fatalf("%+v", r)
	}
}

// TestCacheTmpSweepRemovalFails: a condemned directory that cannot be removed is
// named and counted, never reported as removed. One that another pass is
// removing is not a failure, and counts as removed once it is gone.
func TestCacheTmpSweepRemovalFails(t *testing.T) {
	for _, tc := range []struct {
		err                       error
		gone                      bool
		removed, condemned, named int
	}{{fs.ErrPermission, false, 0, 1, 1}, {fs.ErrNotExist, false, 0, 1, 0}, {fs.ErrNotExist, true, 1, 0, 0}} {
		p := enrolled(t)
		dir := workDir(t, p, "go-build111", aged(p))
		m := managed(t, p)
		m.remove = func(name string) error {
			if tc.gone {
				must(t, os.RemoveAll(filepath.Join(p.Root, name)))
			}
			return tc.err
		}
		r := m.sweepTmp(time.Now(), false, false)
		if len(r.Removed) != tc.removed || r.Condemned != tc.condemned || r.Kept != tc.named || strings.Contains(r.Reason, "go-build111: remove: ") != (tc.named == 1) {
			t.Errorf("%v, gone %v: %+v", tc.err, tc.gone, r)
		}
		if present(t, dir) {
			t.Errorf("%v: the directory still has the name its consumers know", tc.err)
		}
	}
}

// TestCacheTmpSweepTimeLimit: a pass stops at its limit and says what it did not
// look at, and leftovers that never go do not keep later passes from the rest.
func TestCacheTmpSweepTimeLimit(t *testing.T) {
	p := enrolled(t)
	left := workDir(t, p, "go-build111", aged(p))
	for _, n := range []string{"go-build222", "go-build333", "go-build444"} {
		dir := workDir(t, p, n, aged(p))
		must(t, os.Symlink("x", filepath.Join(dir, "b001", "link")))
		must(t, os.Chtimes(filepath.Join(dir, "b001"), aged(p), aged(p)))
	}
	setFor(t, &tmpSweepFor, 0)
	r := sweepAt(t, p, time.Now(), false)
	if r.Unreached != 4 || r.Reason != "could-not-check: stopped after 0s, 4 entries not looked at; the next pass goes on" || !present(t, left) {
		t.Fatalf("%+v", r)
	}
	// Each pass now has time for one directory only.
	tmpSweepFor = 5 * time.Millisecond
	onTreeWalk(t, func(string) { time.Sleep(tmpSweepFor) })
	for pass := 0; pass < 200 && present(t, left); pass++ {
		if r = sweepAt(t, p, time.Now(), false); r.Unreached == 0 {
			t.Fatalf("a pass over its limit went on: %+v", r)
		}
	}
	if present(t, left) {
		t.Fatal("leftovers that are refused kept every pass from the one that can go")
	}
}

// TestCacheWipeEmptiesTmp: a wipe with no live consumer takes tmp/'s content of any
// age, without a time limit, and leaves tmp/ itself and what custody refuses.
// With a live consumer it takes no more than any other pass.
func TestCacheWipeEmptiesTmp(t *testing.T) {
	p := enrolled(t)
	young := time.Now().Add(-time.Minute)
	build := workDir(t, p, "go-build111", young)
	other := workDir(t, p, "TestLeft1", young)
	linked := workDir(t, p, "TestLinked2", young)
	must(t, os.Symlink("x", filepath.Join(linked, "link")))
	must(t, os.Chtimes(linked, young, young))

	l, err := Acquire(p.Env())
	must(t, err)
	r, err := Wipe(p, false)
	must(t, err)
	if r.Tmp.Kept != 1 || r.Tmp.Other.Kept != 2 || r.Tmp.Unreached != 0 || !present(t, build) || !present(t, other) {
		t.Fatalf("wipe under a live consumer: %+v", r.Tmp)
	}
	must(t, l.Finish(true))

	setFor(t, &tmpSweepFor, 0)
	for _, dry := range []bool{true, false} {
		r, err = Wipe(p, dry)
		must(t, err)
		if !slices.Equal(r.Tmp.Removed, []string{"go-build111"}) || r.Tmp.Other.Removed != 1 || r.Tmp.Other.Refused != 1 || present(t, build) != dry || present(t, other) != dry {
			t.Fatalf("wipe, dry %v: %+v", dry, r.Tmp)
		}
	}
	if !present(t, linked) || !present(t, filepath.Join(p.Root, tmpDir)) {
		t.Fatal("the wipe removed a refused directory or tmp/ itself")
	}
}

// TestCacheTmpSweepAfterStaleRecords: a record its consumer left behind is swept
// first, so it holds nothing in that same pass, and the report still names it. A dry
// run says the same and leaves the record.
func TestCacheTmpSweepAfterStaleRecords(t *testing.T) {
	p := enrolled(t)
	l, err := Acquire(p.Env())
	must(t, err)
	record := filepath.Join(p.Root, l.record)
	at := time.Now().Add(-3 * p.BuildAge())
	b, err := os.ReadFile(record)
	must(t, err)
	_, rest, _ := strings.Cut(string(b), "\n")
	must(t, os.WriteFile(record, []byte(at.UTC().Format(time.RFC3339Nano)+"\n"+rest), 0o600))
	must(t, os.Chtimes(record, at, at))
	must(t, l.holder.Close()) // the consumer dies without a Finish
	l.holder = nil
	dir := workDir(t, p, "go-build111", aged(p))
	for _, look := range []func(Policy, bool) (Report, error){Check, Wipe} {
		r, err := look(p, true)
		must(t, err)
		if !slices.Equal(r.Tmp.Removed, []string{"go-build111"}) || r.Tmp.HeldCount != 0 || !slices.Equal(r.SweptStale, []string{l.record}) || !present(t, record) {
			t.Fatalf("a dry run says otherwise: stale %v, tmp %+v", r.SweptStale, r.Tmp)
		}
	}
	r, err := Check(p, false)
	must(t, err)
	if !slices.Equal(r.SweptStale, []string{l.record}) || present(t, dir) {
		t.Fatalf("swept %v, tmp %+v", r.SweptStale, r.Tmp)
	}
}
