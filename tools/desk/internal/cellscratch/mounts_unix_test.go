//go:build darwin || linux

package cellscratch

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
)

// mountKinds are the tasks whose files a sweep takes, each ready to go.
var mountKinds = map[string]func(t *testing.T, s *Store) *Run{
	"dead desk":     expiredDesk,
	"finished task": func(t *testing.T, s *Store) *Run { return finishedOld(t, s, 1) },
	"acknowledged task": func(t *testing.T, s *Store) *Run {
		r := scratchRun(t, s)
		acknowledge(t, r)
		finish(t, r, 0)
		return r
	},
	"build output": func(t *testing.T, s *Store) *Run {
		r := deadDesk(t, s)
		s.sys.pidSpace = func() string { return "here" } // never proved dead
		rec, err := s.record(r.Record.ID)
		must(t, err)
		rec.Reaped = true
		rec.Created = rec.Created.Add(-30 * 24 * time.Hour)
		must(t, s.save(rec))
		return r
	},
}

// foreignAt makes the store take every name that ends in one of names for a mount.
func foreignAt(s *Store, names ...string) {
	real := s.sys.volume
	s.sys.volume = func(dir *os.File, name string) (volume, error) {
		full := path.Join(filepath.ToSlash(dir.Name()), name)
		for _, n := range names {
			if strings.HasSuffix(full, n) {
				return volume{mount: 1 << 40}, nil
			}
		}
		return real(dir, name)
	}
}

// What is mounted inside a task is not the task's: the entry that holds it stays and is
// named, whoever's task it is, and nothing under it goes.
//
// regression: #5353
func TestScratchMountKept(t *testing.T) {
	for kind, start := range mountKinds {
		for _, at := range []string{"go-build1/data", "go-build1/deep/er/file", "go-build1"} {
			t.Run(kind+" "+at, func(t *testing.T) {
				s := scratchStore(t)
				quietSystem(s)
				r := start(t, s)
				plantFiles(t, r.Work(), "go-build1/own", "go-build1/data/precious", "go-build1/deep/er/file", "go-build2/x")
				foreignAt(s, "/work/"+at)
				for _, apply := range []bool{false, true} {
					row := rowOf(t, s, r, apply)
					if len(row.Kept) != 1 || !strings.Contains(row.Kept[0], "mounted") || !strings.Contains(row.Kept[0], "go-build1") {
						t.Fatalf("apply=%v: not named: %+v", apply, row)
					}
				}
				for _, name := range []string{"own", "data/precious", "deep/er/file"} {
					if !exists(t, filepath.Join(r.Work(), "go-build1", name)) {
						t.Fatal("removed", name)
					}
				}
				if whole := kind == "acknowledged task"; exists(t, filepath.Join(r.Work(), "go-build2")) != whole {
					t.Fatal("the entry beside it: kept is", !whole)
				}
				s.sys.volume = volumeOf
				rowOf(t, s, r, true)
				if exists(t, filepath.Join(r.Work(), "go-build1")) {
					t.Fatal("still kept after the unmount")
				}
			})
		}
	}
}

// A mount at the work dir, or an answer that cannot be had, keeps the whole task.
//
// regression: #5353
func TestScratchMountWhole(t *testing.T) {
	for kind, start := range mountKinds {
		t.Run(kind, func(t *testing.T) {
			s := scratchStore(t)
			quietSystem(s)
			r := start(t, s)
			plantFiles(t, r.Work(), "go-build1/own")
			foreignAt(s, r.Record.ID+"/work")
			if row := rowOf(t, s, r, true); row.Action != "keep" || len(row.Kept) != 1 || !exists(t, filepath.Join(r.Work(), "go-build1/own")) {
				t.Fatalf("mounted work dir: %+v", row)
			}
			s.sys.volume = func(dir *os.File, name string) (volume, error) {
				if strings.HasSuffix(name, "own") {
					return volume{}, errors.New("no answer")
				}
				return volumeOf(dir, name)
			}
			if rep, err := s.Sweep(DefaultPolicy(), true); err == nil || rowsByID(rep)[r.Record.ID].Action != "keep" || !exists(t, filepath.Join(r.Work(), "go-build1/own")) {
				t.Fatalf("no answer about a file: %+v %v", rep, err)
			}
		})
	}
}

// A mount that appears after the plan is noticed before anything goes, and one that appears
// during the removal stops it at that name.
//
// regression: #5353
func TestScratchMountLate(t *testing.T) {
	t.Run("before the removal", func(t *testing.T) {
		s := scratchStore(t)
		quietSystem(s)
		r := expiredDesk(t, s)
		plantFiles(t, r.Work(), "a/data/precious", "a/own")
		remove := s.remove
		s.remove = func(string, pins) error { t.Error("removal began"); return nil }
		looks := 0
		real := s.sys.volume
		s.sys.volume = func(dir *os.File, name string) (volume, error) {
			if strings.HasSuffix(name, "a/data") {
				if looks++; looks > 2 { // the task's size, then the plan
					return volume{mount: 1 << 40}, nil
				}
			}
			return real(dir, name)
		}
		if row := rowOf(t, s, r, true); row.Action != "keep" || !strings.Contains(strings.Join(row.Kept, " "), "a/data") {
			t.Fatalf("row: %+v", row)
		}
		s.remove = remove
	})
	for _, at := range []string{"/a/data", "/a/data/precious", "/a", "/work"} {
		t.Run("during it "+at, func(t *testing.T) {
			s := scratchStore(t)
			quietSystem(s)
			r := expiredDesk(t, s)
			plantFiles(t, r.Work(), "a/data/precious")
			must(t, os.Remove(filepath.Join(r.Work(), "build")))
			remove := s.remove
			s.remove = func(name string, seen pins) error { foreignAt(s, at); return remove(name, seen) }
			if _, err := s.Sweep(DefaultPolicy(), true); !errors.Is(err, errMounted) || !exists(t, filepath.Join(r.Work(), "a/data/precious")) {
				t.Fatal("crossed into a mount", err)
			}
		})
	}
	t.Run("opened before the mount", func(t *testing.T) {
		// The name passes, then the handle turns out to lie elsewhere.
		s := scratchStore(t)
		quietSystem(s)
		r := expiredDesk(t, s)
		plantFiles(t, r.Work(), "a/data/precious")
		must(t, os.Remove(filepath.Join(r.Work(), "build")))
		real, remove := s.sys.volume, s.remove
		s.remove = func(name string, seen pins) error {
			s.sys.volume = func(dir *os.File, name string) (volume, error) {
				if name == "." && strings.HasSuffix(path.Clean(filepath.ToSlash(dir.Name())), "/data") {
					return volume{mount: 1 << 40}, nil
				}
				return real(dir, name)
			}
			return remove(name, seen)
		}
		if _, err := s.Sweep(DefaultPolicy(), true); !errors.Is(err, errMounted) || !exists(t, filepath.Join(r.Work(), "a/data/precious")) {
			t.Fatal("emptied a handle on a mount", err)
		}
	})
}

// A directory another system mounted there keeps its mode when the sweep opens a task's own.
//
// regression: #5353
func TestScratchMountModeUntouched(t *testing.T) {
	s := scratchStore(t)
	r := scratchRun(t, s)
	plantFiles(t, r.Work(), "own/x", "data/x")
	for _, name := range []string{"own", "data"} {
		must(t, os.Chmod(filepath.Join(r.Work(), name), 0))
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(r.Work(), "data"), 0700) })
	foreignAt(s, "/work/data")
	must(t, s.openWork(r.Record.ID))
	for name, want := range map[string]os.FileMode{"own": 0700, "data": 0} {
		if st, err := os.Lstat(filepath.Join(r.Work(), name)); err != nil || st.Mode().Perm() != want {
			t.Fatalf("%s: %v %v, want %v", name, st.Mode(), err, want)
		}
	}
}

// ownMounts runs the test again in a mount namespace of its own, where the system allows one,
// and answers true there.
func ownMounts(t *testing.T) bool {
	t.Helper()
	const inside = "ASSAY_TEST_OWN_MOUNTS"
	if os.Getenv(inside) != "" {
		return true
	}
	if runtime.GOOS != "linux" {
		t.Skip("mount namespaces are Linux's")
	}
	if out, err := exec.Command("unshare", "-m", "mount", "-t", "tmpfs", "none", t.TempDir()).CombinedOutput(); err != nil {
		t.Skipf("no mount namespace here: %v %s", err, out)
	}
	cmd := exec.Command("unshare", "-m", os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
	cmd.Env = append(os.Environ(), inside+"=1")
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
		t.Fatalf("%v\n%s", err, out)
	}
	return false
}

func mount(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command("mount", args...).CombinedOutput(); err != nil {
		t.Fatalf("mount %v: %v %s", args, err, out)
	}
}

// A repository may know an entry by another path to the same directory.
//
// regression: #5353
func TestScratchUsedUnderAnotherName(t *testing.T) {
	if !ownMounts(t) {
		return
	}
	s := scratchStore(t)
	quietSystem(s)
	r := expiredDesk(t, s)
	plantFiles(t, r.Work(), "store/pack/x", "user/.git/HEAD")
	alias := t.TempDir()
	mount(t, "--bind", filepath.Join(r.Work(), "store"), alias)
	lend(t, filepath.Join(r.Work(), "user/.git/objects"), alias)
	row := rowOf(t, s, r, true)
	if out, err := exec.Command("umount", alias).CombinedOutput(); err != nil {
		t.Fatalf("umount: %v %s", err, out)
	}
	if len(row.Kept) != 2 || !exists(t, filepath.Join(r.Work(), "store/pack/x")) {
		t.Fatalf("row: %+v", row)
	}
}

// The same with real mounts, among them bind mounts that have the device of the scratch
// root. It runs again in a mount namespace of its own, where the system allows one.
//
// regression: #5353
func TestScratchRealMount(t *testing.T) {
	if !ownMounts(t) {
		return
	}
	for kind, start := range mountKinds {
		for _, how := range []string{"file system", "bind", "file", "work dir", "late"} {
			t.Run(kind+" "+how, func(t *testing.T) {
				s := scratchStore(t)
				quietSystem(s)
				r := start(t, s)
				plantFiles(t, r.Work(), "go-build1/own", "go-build1/data/under")
				outside := t.TempDir()
				plantFiles(t, outside, "precious")
				precious := filepath.Join(outside, "precious")
				at := filepath.Join(r.Work(), "go-build1/data")
				place := func() { mount(t, "--bind", outside, at) }
				switch how {
				case "file system":
					place = func() {
						mount(t, "-t", "tmpfs", "none", at)
						plantFiles(t, at, "precious")
						precious = filepath.Join(at, "precious")
					}
				case "file":
					at = filepath.Join(at, "under")
					place = func() { mount(t, "--bind", precious, at) }
				case "work dir":
					at = r.Work()
					plantFiles(t, outside, "go-build1/x")
				}
				if how == "late" {
					remove := s.remove
					once := sync.OnceFunc(place)
					s.remove = func(name string, seen pins) error { once(); return remove(name, seen) }
				} else {
					place()
				}
				rep, err := s.Sweep(DefaultPolicy(), true)
				row := rowsByID(rep)[r.Record.ID]
				if how == "late" && !errors.Is(err, errMounted) || how != "late" && (err != nil || len(row.Kept) != 1) {
					t.Fatalf("%v %+v", err, row)
				}
				if !exists(t, precious) {
					t.Fatal("deleted a file on the mount")
				}
				if out, err := exec.Command("umount", at).CombinedOutput(); err != nil {
					t.Fatalf("umount: %v %s", err, out)
				}
			})
		}
	}
}

// The row says how many processes of other users could not be looked into.
//
// regression: #5353
func TestScratchHiddenCountShown(t *testing.T) {
	s := scratchStore(t)
	quietSystem(s)
	r := expiredDesk(t, s)
	s.sys.holders = func(context.Context) (cellstop.ScratchUse, error) { return cellstop.ScratchUse{Unread: 3}, nil }
	if row := rowOf(t, s, r, true); row.Action != "reclaim-work" || !strings.Contains(row.Reason, "3 processes of other users") {
		t.Fatalf("row: %+v", row)
	}
}
