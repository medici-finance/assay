package deskkit

import (
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

type walkRecord struct {
	visits []string
	dirs   int
	err    string
}

func recordWalk(t *testing.T, root string, walk func(string, string, func(string, bool) error) error, stopAt int) walkRecord {
	t.Helper()
	var r walkRecord
	old := activationWork
	activationWork = func(event string) {
		if event != "dir" {
			t.Errorf("unexpected event %q", event)
		}
		r.dirs++
	}
	defer func() { activationWork = old }()
	err := walk(root, "dir", func(path string, nested bool) error {
		if len(r.visits) == stopAt {
			return errors.New("stop")
		}
		r.visits = append(r.visits, fmt.Sprintf("%s nested=%v", path, nested))
		return nil
	})
	r.err = fmt.Sprint(err)
	return r
}

// The scan reports exactly what the plain walk reports, in the same order, after every kind of
// change a checkout can see: manifests and nested checkouts added, edited, renamed and removed
// at any depth. Nothing is remembered, so each change is seen by the very next scan.
func TestManifestScanMatchesSerialWalk(t *testing.T) {
	for seed := range int64(6) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			rng := rand.New(rand.NewSource(seed))
			root := t.TempDir()
			// Names chosen to separate path order from plain string order.
			names := []string{"a", "a-b", "a.b", "a b", "ab", "B", "component.yaml", "component.yaml.d", ".github", ".gitignore", "z", "é"}
			dirs := []string{root}
			pick := func() string { return dirs[rng.Intn(len(dirs))] }
			for step := range 120 {
				switch rng.Intn(9) {
				case 0, 1, 2:
					d := filepath.Join(pick(), names[rng.Intn(len(names))])
					if os.Mkdir(d, 0o700) == nil {
						dirs = append(dirs, d)
					}
				case 3, 4:
					_ = os.WriteFile(filepath.Join(pick(), "component.yaml"), []byte("component: x\n"), 0o600)
				case 5:
					_ = os.WriteFile(filepath.Join(pick(), names[rng.Intn(len(names))]), nil, 0o600)
				case 6: // a nested checkout appears: a clone, or a linked worktree
					if d := pick(); d != root {
						if rng.Intn(2) == 0 {
							_ = os.Mkdir(filepath.Join(d, ".git"), 0o700)
						} else {
							_ = os.WriteFile(filepath.Join(d, ".git"), []byte("gitdir: x\n"), 0o600)
						}
					}
				case 7:
					_ = os.RemoveAll(filepath.Join(pick(), []string{".git", "component.yaml", "a"}[rng.Intn(3)]))
				case 8:
					_ = os.Symlink(root, filepath.Join(pick(), []string{"link", "component.yaml"}[rng.Intn(2)]))
				}
				live := dirs[:0]
				for _, d := range dirs {
					if info, err := os.Lstat(d); err == nil && info.IsDir() {
						live = append(live, d)
					}
				}
				dirs = live
				if _, _, ok := scanManifestTree(root); !ok {
					t.Fatalf("step %d: a readable tree fell back to the plain walk", step)
				}
				got, want := recordWalk(t, root, walkManifestTree, -1), recordWalk(t, root, walkManifestTreeSerial, -1)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("step %d:\nscan  %+v\nplain %+v", step, got, want)
				}
			}
			final := recordWalk(t, root, walkManifestTree, -1)
			if len(final.visits) < 3 {
				t.Fatalf("fixture too small to mean anything: %+v", final)
			}
			// A visitor's error stops the walk at the same place.
			got, want := recordWalk(t, root, walkManifestTree, 2), recordWalk(t, root, walkManifestTreeSerial, 2)
			if !reflect.DeepEqual(got.visits, want.visits) || got.err != want.err {
				t.Fatalf("stopped walk: scan %+v plain %+v", got, want)
			}
		})
	}
}

// Roots and directories the scan does not list itself are answered by the plain walk.
func TestManifestScanUnusualTrees(t *testing.T) {
	base := t.TempDir()
	tree := filepath.Join(base, "tree")
	snapshotFile(t, filepath.Join(tree, "sub", "component.yaml"), "component: x\n")
	link := filepath.Join(base, "link")
	if err := os.Symlink(tree, link); err != nil {
		t.Skipf("symlink fixture unavailable: %v", err)
	}
	gitDir := filepath.Join(base, ".git")
	snapshotFile(t, filepath.Join(gitDir, "component.yaml"), "component: x\n")
	for _, root := range []string{link, gitDir} {
		if _, _, ok := scanManifestTree(root); ok {
			t.Errorf("%s: scan did not hand over to the plain walk", root)
		}
		got, want := recordWalk(t, root, walkManifestTree, -1), recordWalk(t, root, walkManifestTreeSerial, -1)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: scan %+v plain %+v", root, got, want)
		}
	}
	for _, root := range []string{filepath.Join(base, "absent"), filepath.Join(tree, "sub", "component.yaml")} {
		if err := walkManifestTree(root, "dir", func(string, bool) error { return nil }); err == nil {
			t.Errorf("%s: walk of a root that is not a directory succeeded", root)
		}
	}
}

// A directory that cannot be listed makes the walk an error, never a shorter list of manifests.
func TestManifestScanFailedListingIsNeverPartial(t *testing.T) {
	check := func(t *testing.T, root string) {
		t.Helper()
		if hits, _, ok := scanManifestTree(root); ok || hits != nil {
			t.Fatalf("scan of an unlistable tree returned %v ok=%v", hits, ok)
		}
		got, want := recordWalk(t, root, walkManifestTree, -1), recordWalk(t, root, walkManifestTreeSerial, -1)
		if got.err == "<nil>" || !reflect.DeepEqual(got, want) {
			t.Fatalf("scan %+v plain %+v", got, want)
		}
		if manifests, _, err := DiscoverManifests(root); err == nil || manifests != nil {
			t.Fatalf("discovery returned %v, %v", manifests, err)
		}
	}
	t.Run("path too long to open", func(t *testing.T) { // fails for every user, root included
		root := t.TempDir()
		snapshotFile(t, filepath.Join(root, "a", "component.yaml"), "component: x\n")
		dir, err := os.OpenRoot(root)
		if err != nil {
			t.Fatal(err)
		}
		for range 25 {
			name := strings.Repeat("d", 200)
			if err := dir.Mkdir(name, 0o700); err != nil {
				t.Skipf("could-not-check: deep fixture unavailable: %v", err)
			}
			next, err := dir.OpenRoot(name)
			_ = dir.Close()
			if err != nil {
				t.Fatal(err)
			}
			dir = next
		}
		_ = dir.Close()
		check(t, root)
	})
	t.Run("permission denied", func(t *testing.T) {
		root := t.TempDir()
		snapshotFile(t, filepath.Join(root, "a", "component.yaml"), "component: x\n")
		locked := filepath.Join(root, "locked")
		if err := os.Mkdir(locked, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
		if _, err := os.ReadDir(locked); err == nil {
			t.Skip("could-not-check: this user can list a mode-0 directory")
		}
		check(t, root)
	})
}

// Listing a directory and looking a name up in it are separate rights, and separate length limits.
// The plain walk calls a directory a nested checkout only when the lookup of its .git succeeds,
// so a listed .git that cannot be looked up must not end the walk there.
func TestManifestScanGitListedButNotReachable(t *testing.T) {
	compare := func(t *testing.T, root string) walkRecord {
		t.Helper()
		got, want := recordWalk(t, root, walkManifestTree, -1), recordWalk(t, root, walkManifestTreeSerial, -1)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("scan  %+v\nplain %+v", got, want)
		}
		return want
	}
	t.Run("lookup path too long", func(t *testing.T) { // fails for every user, root included
		if runtime.GOOS != "linux" {
			t.Skip("the path length limit used here is linux's")
		}
		const openLimit = 4095 // PATH_MAX without its terminator
		root := t.TempDir()
		dir, err := os.OpenRoot(root)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = dir.Close() }()
		for left := openLimit - len(root); left > 0; {
			size := min(left-1, 200)
			if rest := left - 1 - size; rest == 1 { // never leave room for a separator alone
				size--
			}
			name := strings.Repeat("d", size)
			if err := dir.Mkdir(name, 0o700); err != nil {
				t.Skipf("could-not-check: deep fixture unavailable: %v", err)
			}
			next, err := dir.OpenRoot(name)
			if err != nil {
				t.Fatal(err)
			}
			_ = dir.Close()
			dir = next
			left -= size + 1
		}
		for _, name := range []string{".git", "component.yaml"} {
			if err := dir.WriteFile(name, []byte("component: x\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if want := compare(t, root); len(want.visits) != 1 || !strings.HasSuffix(want.visits[0], "component.yaml nested=false") {
			t.Fatalf("fixture does not separate listing from lookup: %+v", want)
		}
	})
	t.Run("directory not searchable", func(t *testing.T) {
		root := t.TempDir()
		nested := filepath.Join(root, "n")
		snapshotFile(t, filepath.Join(nested, "sub", "component.yaml"), "component: x\n")
		if err := os.Mkdir(filepath.Join(nested, ".git"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(nested, 0o400); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(nested, 0o700) })
		if hasGitEntry(nested) {
			t.Skip("could-not-check: this user can search a mode-0400 directory")
		}
		if want := compare(t, root); want.err == "<nil>" {
			t.Fatalf("plain walk of an unsearchable tree succeeded: %+v", want)
		}
	})
	t.Run("random modes", func(t *testing.T) {
		probe := t.TempDir()
		if err := os.Chmod(probe, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := os.ReadDir(probe); err == nil {
			t.Skip("could-not-check: this user is not bound by directory modes")
		}
		rng := rand.New(rand.NewSource(1))
		modes := []os.FileMode{0o700, 0o700, 0o700, 0o500, 0o400, 0o600, 0o300, 0o100, 0}
		failed, listed := 0, 0
		for range 300 {
			root := t.TempDir()
			dirs := []string{root}
			for range 12 {
				d := filepath.Join(dirs[rng.Intn(len(dirs))], []string{"a", "a-b", "b", ".GIT", "é"}[rng.Intn(5)])
				if os.Mkdir(d, 0o700) == nil {
					dirs = append(dirs, d)
				}
				at := dirs[rng.Intn(len(dirs))]
				switch rng.Intn(4) {
				case 0:
					_ = os.Mkdir(filepath.Join(at, ".git"), 0o700)
				case 1:
					_ = os.WriteFile(filepath.Join(at, ".git"), nil, 0o600)
				case 2:
					_ = os.WriteFile(filepath.Join(at, "component.yaml"), nil, 0o600)
				}
			}
			for i := len(dirs) - 1; i >= 0; i-- { // children before the directory that holds them
				if rng.Intn(4) == 0 {
					_ = os.Chmod(dirs[i], modes[rng.Intn(len(modes))])
				}
			}
			t.Cleanup(func() { // so that the fixture can be removed
				for _, d := range dirs {
					_ = os.Chmod(d, 0o700)
				}
			})
			want := compare(t, root)
			if want.err == "<nil>" {
				listed++
			} else {
				failed++
			}
		}
		if failed < 20 || listed < 20 {
			t.Fatalf("fixture too one-sided to mean anything: %d walks failed, %d succeeded", failed, listed)
		}
	})
}

// A root may be spelled any way a caller likes. The plain walk cleans the paths below it, and
// so does the scan.
func TestManifestScanRootSpelling(t *testing.T) {
	base := t.TempDir()
	tree := filepath.Join(base, "tree")
	snapshotFile(t, filepath.Join(tree, "component.yaml"), "component: x\n")
	snapshotFile(t, filepath.Join(tree, "a", "b", "component.yaml"), "component: y\n")
	snapshotFile(t, filepath.Join(tree, "a-b", ".git"), "gitdir: x\n")
	t.Chdir(tree)
	sep := string(filepath.Separator)
	for _, root := range []string{tree, ".", "." + sep, ".." + sep + "tree", tree + sep, tree + sep + sep,
		tree + sep + ".", base + sep + sep + "tree", tree + sep + "a" + sep + ".."} {
		if _, _, ok := scanManifestTree(root); !ok {
			t.Errorf("%q: fell back to the plain walk", root)
		}
		got, want := recordWalk(t, root, walkManifestTree, -1), recordWalk(t, root, walkManifestTreeSerial, -1)
		if !reflect.DeepEqual(got, want) || len(want.visits) != 3 {
			t.Errorf("%q:\nscan  %+v\nplain %+v", root, got, want)
		}
	}
}

// "a/x" is reached before "a-b/x" although '-' sorts before '/'.
func TestWalkOrder(t *testing.T) {
	ordered := []string{"r/B", "r/a", "r/a/z", "r/a b/x", "r/a-b/x", "r/a.b/x", "r/ab"}
	for i, a := range ordered {
		for j, b := range ordered {
			a, b := filepath.FromSlash(a), filepath.FromSlash(b)
			if got := walkOrderLess(a, b); got != (i < j) {
				t.Errorf("walkOrderLess(%q, %q) = %v", a, b, got)
			}
		}
	}
}

func TestGitLookalike(t *testing.T) {
	for _, name := range []string{".git", ".GIT", ".Git", ".git.", ".git ", "GIT~1", "git~1", ".g\u200cit", ".git::$INDEX_ALLOCATION"} {
		if !gitLookalike([]byte(name)) {
			t.Errorf("%q: some filesystem resolves .git to it, so it must be looked up", name)
		}
	}
	for _, name := range []string{".github", ".gitignore", "gi", "", ".", "digit", "component.yaml"} {
		if gitLookalike([]byte(name)) {
			t.Errorf("%q: needs no lookup", name)
		}
	}
}

// The cost of the walk is paid by every run of every desk command. Allocations stand in for it:
// unlike a time, they do not depend on the machine's load.
func TestManifestScanStaysCheap(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the ceiling is for the linux lister")
	}
	root := t.TempDir()
	const size = 200
	for i := range size {
		snapshotFile(t, filepath.Join(root, fmt.Sprintf("d%04d", i), "leaf.txt"), "x")
		snapshotFile(t, filepath.Join(root, fmt.Sprintf("d%04d", i), strings.Repeat("y", 60)), "x")
	}
	walk := func(f func(string, string, func(string, bool) error) error) float64 {
		return testing.AllocsPerRun(5, func() {
			if err := f(root, "dir", func(string, bool) error { return nil }); err != nil {
				t.Fatal(err)
			}
		})
	}
	scan, serial := walk(walkManifestTree), walk(walkManifestTreeSerial)
	t.Logf("allocations for %d directories: scan %.0f, plain walk %.0f", size, scan, serial)
	if scan > 6*size {
		t.Fatalf("scan allocates %.0f times for %d directories", scan, size)
	}
}
