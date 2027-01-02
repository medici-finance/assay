package cellcache

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// sizeWalkers is how many goroutines one measurement reads the disk with. The
// kernel does most of the work, and a busy machine shares its time out per
// thread.
var sizeWalkers = min(8, runtime.GOMAXPROCS(0))

// namesPerRead is how many names a listing takes at a time.
const namesPerRead = 512

// beforeSizeDir is the test seam between a folder's own stat and its opening:
// the window in which something else can take its name. Production code never
// sets it.
var beforeSizeDir = func(string) {}

// sizedFile is one regular file as the walk saw it. The device is not kept:
// checkEntry refuses every device but the root's.
type sizedFile struct {
	ino  uint64
	size int64
}

// sizeWalk measures one tree. It makes the checks deskkit.BoundedWalkDir and
// measure made together: checkEntry on every entry, no link followed, the entry
// and depth limits, and a folder refused that is no longer the one its own stat
// described. It asks the system less for them: every folder stays open while its
// entries are looked at, so an entry costs one call, where a path from the cache
// root costs two more for each folder above it. Independent folders are read
// side by side.
type sizeWalk struct {
	dev     uint64
	limit   int64
	entries atomic.Int64
	// busy holds one value for each goroutine that reads, the first included.
	busy  chan struct{}
	group sync.WaitGroup
	// stop is set with the first error. What is measured then does not count.
	stop atomic.Bool

	mu    sync.Mutex
	err   error
	files []sizedFile
}

// sizeTree returns the regular files of the tree name under r, or the error that
// makes the measurement incomplete. A tree that is not there has none.
func sizeTree(r *os.Root, name string, dev uint64, limit int) ([]sizedFile, error) {
	if _, err := r.Lstat(name); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	w := &sizeWalk{dev: dev, limit: int64(max(limit, 0)), busy: make(chan struct{}, max(sizeWalkers, 1))}
	w.busy <- struct{}{}
	var files []sizedFile
	st, err := w.look(r, name, name, 0, &files)
	if err == nil && st.IsDir() {
		err = w.open(r, name, name, st, 0, &files)
	}
	<-w.busy
	w.done(files, err)
	w.group.Wait()
	return w.files, w.err
}

// done adds what one goroutine found.
func (w *sizeWalk) done(files []sizedFile, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.files = append(w.files, files...)
	if err != nil && w.err == nil {
		w.err = err
	}
	if err != nil {
		w.stop.Store(true)
	}
}

// look counts and checks the entry name of parent, and adds it to files when it
// is a regular file. at is its path below the cache root, for an error.
func (w *sizeWalk) look(parent *os.Root, name, at string, depth int, files *[]sizedFile) (os.FileInfo, error) {
	if depth >= deskkit.MaintenanceDepth {
		return nil, deskkit.ErrScanDepth
	}
	if w.entries.Add(1) > w.limit {
		return nil, fmt.Errorf("%w: more than %d entries", deskkit.ErrScanLimit, w.limit)
	}
	st, err := parent.Lstat(name)
	if err != nil {
		return nil, atPath(err, at)
	}
	if err = checkEntry(st, w.dev); err != nil {
		return nil, err
	}
	if st.Mode().IsRegular() {
		_, ino, err := identity(st)
		if err != nil {
			return nil, err
		}
		*files = append(*files, sizedFile{ino, st.Size()})
	}
	return st, nil
}

// open opens the folder name of parent, which must still be the one st
// describes, and reads it: on another goroutine when one is free.
func (w *sizeWalk) open(parent *os.Root, name, at string, st os.FileInfo, depth int, files *[]sizedFile) error {
	beforeSizeDir(at)
	dir, err := parent.OpenRoot(name)
	if err != nil {
		return atPath(err, at)
	}
	if now, err := dir.Stat("."); err != nil || !os.SameFile(st, now) {
		_ = dir.Close()
		return fmt.Errorf("inventory directory identity changed: %s", at)
	}
	select {
	case w.busy <- struct{}{}:
		w.group.Add(1)
		go func() {
			defer w.group.Done()
			var own []sizedFile
			err := w.dir(dir, at, depth, &own)
			<-w.busy
			w.done(own, err)
		}()
		return nil
	default:
		return w.dir(dir, at, depth, files)
	}
}

// dir reads the open folder dir, then the folders in it, and closes it.
func (w *sizeWalk) dir(dir *os.Root, at string, depth int, files *[]sizedFile) error {
	defer func() { _ = dir.Close() }()
	type folder struct {
		name string
		st   os.FileInfo
	}
	var folders []folder
	list, err := dir.Open(".")
	if err != nil {
		return atPath(err, at)
	}
	defer func() { _ = list.Close() }()
	for {
		names, err := list.Readdirnames(namesPerRead)
		for _, name := range names {
			if w.stop.Load() {
				return nil
			}
			st, err := w.look(dir, name, path.Join(at, name), depth+1, files)
			if err != nil {
				return err
			}
			if st.IsDir() {
				folders = append(folders, folder{name, st})
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return atPath(err, at)
		}
	}
	// Closed before the folders below are read, so a level holds one descriptor.
	if err := list.Close(); err != nil {
		return atPath(err, at)
	}
	for _, f := range folders {
		if w.stop.Load() {
			return nil
		}
		if err := w.open(dir, f.name, path.Join(at, f.name), f.st, depth+1, files); err != nil {
			return err
		}
	}
	return nil
}

// atPath is err with the entry's path below the cache root, where the call that
// failed knew only its name in the open folder.
func atPath(err error, at string) error {
	var p *fs.PathError
	if errors.As(err, &p) {
		return &fs.PathError{Op: p.Op, Path: at, Err: p.Err}
	}
	return fmt.Errorf("%s: %w", at, err)
}

// sumSizes is the size of files, each inode counted once: one that was renamed
// during the walk can have been seen twice. It sorts files.
func sumSizes(files []sizedFile) (int64, error) {
	slices.SortFunc(files, func(a, b sizedFile) int {
		switch {
		case a.ino < b.ino:
			return -1
		case a.ino > b.ino:
			return 1
		}
		return 0
	})
	var total int64
	for i, f := range files {
		if i > 0 && files[i-1].ino == f.ino {
			continue
		}
		if total += f.size; total < 0 {
			return 0, errors.New("cache size overflow")
		}
	}
	return total, nil
}
