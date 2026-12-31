package deskkit

// activationwalk.go — how every desk command enumerates the checkout's component.yaml files.
//
// This runs at the start of every run of every desk command, and before every agent tool call
// through writeguard, so its cost is paid tens of thousands of times a day. The membership rule
// has not moved: EVERY directory of the tree is opened and listed on EVERY run. Neither HEAD,
// ignore rules nor a remembered path list proves complete membership, so nothing is remembered.
// Only the cost of one listing changed:
//
//   - directories are listed by a few goroutines at once, not one after another;
//   - <dir>/.git is looked up only where the listing already in hand shows an entry that the
//     lookup could find (gitLookalike covers the names a case-folding or normalising
//     filesystem could resolve to .git). The lookup still decides: a directory can be listed
//     and yet not be searchable, or be too deep for the longer path, and then the plain walk
//     goes on below it;
//   - nothing is allocated for the entries that are neither a directory nor a manifest.
//
// walkManifestTreeSerial is the rule in its plain form. The scan hands over to it, whole, for
// any tree it does not list cleanly from end to end, so every error and every unusual root is
// still reported by the plain walk; TestManifestScanMatchesSerialWalk compares the two.

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
)

// manifestScanWorkers bounds the goroutines listing one tree. Many desk commands run at once
// on a host, so one of them does not claim every processor of a large machine.
const manifestScanWorkers = 8

// walkManifestTree calls visit for every component.yaml under root, and with nested=true for
// every directory below root that carries its own .git (which is not descended into), in the
// lexical order of filepath.WalkDir.
func walkManifestTree(root, event string, visit func(path string, nested bool) error) error {
	info, err := os.Stat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("root %s is not a directory", root)
	}
	hits, dirs, ok := scanManifestTree(root)
	if !ok {
		return walkManifestTreeSerial(root, event, visit)
	}
	for ; dirs > 0; dirs-- {
		activationWork(event)
	}
	for _, h := range hits {
		if err := visit(h.path, h.nested); err != nil {
			return err
		}
	}
	return nil
}

// walkManifestTreeSerial is the membership rule in its plain form.
func walkManifestTreeSerial(root, event string, visit func(path string, nested bool) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			activationWork(event)
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			if path != root && hasGitEntry(path) {
				if err := visit(path, true); err != nil {
					return err
				}
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "component.yaml" {
			return visit(path, false)
		}
		return nil
	})
}

type manifestHit struct {
	path   string
	nested bool
}

// manifestDir is what one listing says that the membership rule needs.
type manifestDir struct {
	subdirs  []string // names of child directories, .git excluded
	gitDirs  int      // child directories named .git
	manifest bool     // a non-directory entry named component.yaml
	maybeGit bool     // an entry named .git, or one the filesystem might resolve as .git
}

// add records one directory entry.
func (d *manifestDir) add(name []byte, isDir bool) {
	if gitLookalike(name) {
		d.maybeGit = true
	}
	switch {
	case string(name) == ".git":
		if isDir {
			d.gitDirs++
		}
	case isDir:
		d.subdirs = append(d.subdirs, string(name))
	case string(name) == "component.yaml":
		d.manifest = true
	}
}

// gitLookalike reports whether a lookup of ".git" could resolve to an entry listed as name on
// some filesystem: .git itself, in any case (case-folding), any non-ASCII byte (normalising
// filesystems drop or fold code points), and the short (8.3) and trailing-dot or -space forms of
// Windows. It may say yes wrongly; the caller then asks the filesystem, as the plain walk always
// does.
func gitLookalike(name []byte) bool {
	for _, c := range name {
		if c >= 0x80 {
			return true
		}
	}
	at := 0
	if len(name) > 0 && name[0] == '.' {
		at = 1
	}
	return len(name) >= at+3 && name[at]|0x20 == 'g' && name[at+1]|0x20 == 'i' && name[at+2]|0x20 == 't' &&
		(len(name) == at+3 || name[at+3] == '~' || name[at+3] == '.' || name[at+3] == ' ' || name[at+3] == ':')
}

// scanManifestTree lists the whole tree and returns its manifests and nested checkouts in walk
// order, with the number of directories the plain walk would have entered. ok is false when any
// directory could not be listed completely, or root is one the plain walk treats specially (a
// symlink, or a directory itself named .git): the caller then runs the plain walk.
func scanManifestTree(root string) (hits []manifestHit, dirs int, ok bool) {
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Name() == ".git" {
		return nil, 0, false
	}
	var (
		mu      sync.Mutex
		wake    = sync.NewCond(&mu)
		pending = []string{root}
		active  int
		failed  bool
	)
	worker := func() {
		list := newManifestLister()
		mu.Lock()
		defer mu.Unlock()
		for {
			for len(pending) == 0 && active > 0 && !failed {
				wake.Wait()
			}
			if failed || len(pending) == 0 {
				wake.Broadcast()
				return
			}
			dir := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			active++
			mu.Unlock()

			found, err := list.list(dir)
			nested := err == nil && dir != root && found.maybeGit && hasGitEntry(dir)

			mu.Lock()
			active--
			if err != nil {
				failed = true
				continue
			}
			dirs++
			if nested {
				hits = append(hits, manifestHit{dir, true})
				continue
			}
			dirs += found.gitDirs
			if found.manifest {
				hits = append(hits, manifestHit{childPath(root, dir, "component.yaml"), false})
			}
			for _, name := range found.subdirs {
				pending = append(pending, childPath(root, dir, name))
			}
			if len(found.subdirs) > 1 {
				wake.Broadcast()
			}
		}
	}
	var wg sync.WaitGroup
	for n := min(runtime.GOMAXPROCS(0), manifestScanWorkers); n > 1; n-- {
		wg.Go(worker)
	}
	worker()
	wg.Wait()
	if failed {
		return nil, 0, false
	}
	sort.Slice(hits, func(i, j int) bool { return walkOrderLess(hits[i].path, hits[j].path) })
	return hits, dirs, true
}

// childPath is filepath.Join(dir, name) for a directory of the tree at root and one entry name.
// Only root can be spelled in a way that Join would clean; every path below it is Join's result.
func childPath(root, dir, name string) string {
	if dir == root {
		return filepath.Join(dir, name)
	}
	return dir + string(os.PathSeparator) + name
}

// walkOrderLess orders two paths of one tree as filepath.WalkDir reaches them: by name, one
// path component at a time, so "a/x" comes before "a-b/x".
func walkOrderLess(a, b string) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			switch {
			case os.IsPathSeparator(a[i]):
				return true
			case os.IsPathSeparator(b[i]):
				return false
			}
			return a[i] < b[i]
		}
	}
	return len(a) < len(b)
}

// listManifestDir lists dir through the os package.
func listManifestDir(dir string) (manifestDir, error) {
	var found manifestDir
	f, err := os.Open(dir)
	if err != nil {
		return found, err
	}
	entries, err := f.ReadDir(-1)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	for _, e := range entries {
		found.add([]byte(e.Name()), e.IsDir())
	}
	return found, err
}
