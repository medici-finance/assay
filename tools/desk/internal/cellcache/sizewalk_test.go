//go:build darwin || linux

package cellcache

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func withSizeWalkers(t *testing.T, n int) {
	t.Helper()
	old := sizeWalkers
	sizeWalkers = n
	t.Cleanup(func() { sizeWalkers = old })
}

// sizeFixture is a cache with flat and deep folders, an empty one and a
// read-only one, as build/ and mod/ have them, and the size of its files.
func sizeFixture(t *testing.T) (*manager, int64) {
	t.Helper()
	p := warmed(t)
	want := int64(100)
	for i := range 40 {
		material(t, p, fmt.Sprintf("build/%02x/entry-%d-a", i%7, i), i)
		material(t, p, fmt.Sprintf("mod/host/org%d/repo%d@v1/pkg/file.go", i%3, i), 2*i)
		want += int64(3 * i)
	}
	if err := os.MkdirAll(filepath.Join(p.Root, "build/ff"), 0700); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(p.Root, "mod/host/org0/repo0@v1/pkg")
	if err := os.Chmod(locked, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0700) })
	m, err := open(p, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.close)
	return m, want
}

// Every walker count measures the same bytes, all of them.
func TestCacheSizeWalkWhole(t *testing.T) {
	for _, n := range []int{1, 2, 8} {
		withSizeWalkers(t, n)
		m, want := sizeFixture(t)
		v, failures := m.measure()
		if len(failures) != 0 || v.LogicalBytes == nil || *v.LogicalBytes != want {
			t.Fatalf("%d walkers: got %+v %v, want %d bytes", n, v, failures, want)
		}
		if build := int64(100 + 39*40/2); v.buildBytes != build {
			t.Fatalf("%d walkers: build/ holds %d bytes, want %d", n, v.buildBytes, build)
		}
	}
}

// A bad entry anywhere makes the measurement incomplete, whichever goroutine
// meets it, and the failure names the tree.
func TestCacheSizeWalkRefuses(t *testing.T) {
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cases := map[string]func(t *testing.T, dir string){
		"link to a file":   func(t *testing.T, dir string) { must(t, os.Symlink("/etc/hosts", filepath.Join(dir, "bad"))) },
		"link to a folder": func(t *testing.T, dir string) { must(t, os.Symlink("/", filepath.Join(dir, "bad"))) },
		"second name of a file": func(t *testing.T, dir string) {
			must(t, os.Link(filepath.Join(dir, "file.go"), filepath.Join(dir, "bad")))
		},
		"writable by others": func(t *testing.T, dir string) { must(t, os.Chmod(filepath.Join(dir, "file.go"), 0622)) },
		"folder writable by others": func(t *testing.T, dir string) {
			must(t, os.Chmod(dir, 0722))
		},
		"fifo": func(t *testing.T, dir string) { must(t, syscall.Mkfifo(filepath.Join(dir, "bad"), 0600)) },
		"another owner": func(t *testing.T, dir string) {
			if os.Getuid() != 0 {
				t.Skip("only root can give a file away")
			}
			must(t, os.Lchown(filepath.Join(dir, "file.go"), 12345, -1))
		},
		"folder that cannot be listed": func(t *testing.T, dir string) {
			if os.Getuid() == 0 {
				t.Skip("root reads every folder")
			}
			must(t, os.Chmod(dir, 0))
			t.Cleanup(func() { _ = os.Chmod(dir, 0700) })
		},
	}
	for name, plant := range cases {
		for _, n := range []int{1, 8} {
			t.Run(fmt.Sprintf("%s, %d walkers", name, n), func(t *testing.T) {
				withSizeWalkers(t, n)
				m, _ := sizeFixture(t)
				plant(t, filepath.Join(m.p.Root, "mod/host/org1/repo1@v1/pkg"))
				v, failures := m.measure()
				if v.LogicalBytes != nil || len(failures) != 1 || !strings.HasPrefix(failures[0], "measure mod: ") {
					t.Fatalf("measured %+v, failures %q", v, failures)
				}
			})
		}
	}
}

// The entry limit counts every entry of a tree, the top folder included, and the
// depth limit every level: at the limit a tree is measured, past it it is not.
func TestCacheSizeWalkLimits(t *testing.T) {
	for _, n := range []int{1, 8} {
		withSizeWalkers(t, n)
		dir := t.TempDir()
		for i := range 12 {
			if err := os.MkdirAll(filepath.Join(dir, fmt.Sprintf("tree/%d", i%3)), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("tree/%d/%d", i%3, i)), []byte("x"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		// The top folder is level 0, so its deepest folder is level 63.
		deep := filepath.Join(dir, "deep", strings.Repeat("d/", deskkit.MaintenanceDepth-1))
		if err := os.MkdirAll(deep, 0700); err != nil {
			t.Fatal(err)
		}
		r, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = r.Close() })
		st, err := r.Stat(".")
		if err != nil {
			t.Fatal(err)
		}
		dev, _, err := identity(st)
		if err != nil {
			t.Fatal(err)
		}
		const entries = 1 + 3 + 12
		if files, err := sizeTree(r, "tree", dev, entries); err != nil || len(files) != 12 {
			t.Errorf("%d walkers: at the limit: %d files, %v", n, len(files), err)
		}
		if _, err := sizeTree(r, "tree", dev, entries-1); err == nil ||
			err.Error() != fmt.Sprintf("%v: more than %d entries", deskkit.ErrScanLimit, entries-1) {
			t.Errorf("%d walkers: past the limit: %v", n, err)
		}
		if _, err := sizeTree(r, "deep", dev, 1000); err != nil {
			t.Errorf("%d walkers: at the depth limit: %v", n, err)
		}
		if err := os.Mkdir(filepath.Join(deep, "d"), 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := sizeTree(r, "deep", dev, 1000); err != deskkit.ErrScanDepth {
			t.Errorf("%d walkers: past the depth limit: %v", n, err)
		}
		if files, err := sizeTree(r, "none", dev, 1000); err != nil || len(files) != 0 {
			t.Errorf("%d walkers: a tree that is not there: %v %v", n, files, err)
		}
	}
}

// A folder replaced between its own stat and its opening is not read as the one
// that was checked.
func TestCacheSizeWalkSwappedFolder(t *testing.T) {
	m, _ := sizeFixture(t)
	old := beforeSizeDir
	t.Cleanup(func() { beforeSizeDir = old })
	beforeSizeDir = func(at string) {
		if at != "build/03" {
			return
		}
		dir := filepath.Join(m.p.Root, at)
		if err := os.Rename(dir, filepath.Join(m.p.Root, "aside")); err != nil {
			t.Error(err)
		}
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Error(err)
		}
	}
	v, failures := m.measure()
	if v.LogicalBytes != nil || len(failures) != 1 || failures[0] != "measure build: inventory directory identity changed: build/03" {
		t.Fatalf("a replaced folder was measured: %+v %q", v, failures)
	}
}

// Folders are read side by side: each of two folders is opened while the other
// has not been read yet.
func TestCacheSizeWalkSideBySide(t *testing.T) {
	withSizeWalkers(t, 2)
	p := warmed(t)
	for _, dir := range []string{"build/00/sub", "build/01/sub"} {
		if err := os.MkdirAll(filepath.Join(p.Root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	m, err := open(p, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.close)
	var both sync.WaitGroup
	both.Add(2)
	met := make(chan struct{})
	go func() { both.Wait(); close(met) }()
	old := beforeSizeDir
	t.Cleanup(func() { beforeSizeDir = old })
	beforeSizeDir = func(at string) {
		if filepath.Base(at) != "sub" {
			return
		}
		both.Done()
		select {
		case <-met:
		case <-time.After(5 * time.Second):
			t.Errorf("%s was read alone", at)
		}
	}
	if _, failures := m.measure(); len(failures) != 0 {
		t.Fatal(failures)
	}
}

// A file that was renamed during the walk can be seen under both names. It is one
// file.
func TestCacheSizeWalkCountsInodeOnce(t *testing.T) {
	got, err := sumSizes([]sizedFile{{ino: 7, size: 10}, {ino: 3, size: 1}, {ino: 7, size: 10}})
	if err != nil || got != 11 {
		t.Fatalf("got %d %v, want 11", got, err)
	}
	if _, err := sumSizes([]sizedFile{{1, 1 << 62}, {2, 1 << 62}}); err == nil {
		t.Fatal("a size past the largest number was accepted")
	}
}

// An error names the entry's path below the cache root.
func TestCacheSizeWalkErrorPath(t *testing.T) {
	err := atPath(&fs.PathError{Op: "statat", Path: "x", Err: fs.ErrNotExist}, "build/00/x")
	if err.Error() != "statat build/00/x: file does not exist" {
		t.Fatal(err)
	}
}
