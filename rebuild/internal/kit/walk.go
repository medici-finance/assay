package kit

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
)

// ErrScanLimit ends an inventory that is larger than it may be.
var ErrScanLimit = errors.New("maintenance inventory limit exceeded; accounting incomplete")

// MaintenanceEntryLimit is how many entries one inventory may read.
func MaintenanceEntryLimit() (int, error) {
	raw := os.Getenv("ASSAY_MAINTENANCE_ENTRY_LIMIT")
	if raw == "" {
		return 1 << 18, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 1<<20 {
		return 0, errors.New("ASSAY_MAINTENANCE_ENTRY_LIMIT must be 1..1048576")
	}
	return n, nil
}

// ReadDirBounded reads a directory one entry at a time and stops at limit.
func ReadDirBounded(f fs.ReadDirFile, limit int) (out []fs.DirEntry, err error) {
	err = eachEntry(f, func(e fs.DirEntry) error {
		if len(out) >= limit {
			return ErrScanLimit
		}
		out = append(out, e)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func eachEntry(f fs.ReadDirFile, fn func(fs.DirEntry) error) error {
	for {
		batch, err := f.ReadDir(1)
		for _, e := range batch {
			if err := fn(e); err != nil {
				return err
			}
		}
		if err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
	}
}

// BoundedWalkDir is fs.WalkDir in directory order, over at most limit entries and a bounded depth. It refuses a
// directory that was replaced while it walked.
func BoundedWalkDir(fsys fs.FS, name string, limit int, fn fs.WalkDirFunc) error {
	return walkDir(fsys, name, func() error {
		if limit <= 0 {
			return ErrScanLimit
		}
		limit--
		return nil
	}, fn)
}

// PagedWalkDir is BoundedWalkDir without a limit, calling next after every page entries.
func PagedWalkDir(fsys fs.FS, name string, page int, next func() error, fn fs.WalkDirFunc) error {
	if page < 1 {
		return errors.New("paged walk needs a positive page size")
	}
	seen := 0
	return walkDir(fsys, name, func() error {
		if seen++; seen%page == 0 {
			return next()
		}
		return nil
	}, fn)
}

func walkDir(fsys fs.FS, name string, count func() error, fn fs.WalkDirFunc) error {
	const deepest = 64
	var visit func(string, fs.DirEntry, int) error
	visit = func(name string, d fs.DirEntry, depth int) error {
		if depth >= deepest {
			return ErrScanLimit
		}
		if err := count(); err != nil {
			return err
		}
		if err := fn(name, d, nil); err == fs.SkipDir && d.IsDir() {
			return nil
		} else if err != nil || !d.IsDir() {
			return err
		}
		f, err := fsys.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		before, errBefore := d.Info()
		after, errAfter := f.Stat()
		if errBefore != nil || errAfter != nil || !os.SameFile(before, after) {
			return fmt.Errorf("inventory directory identity changed: %s", name)
		}
		dir, ok := f.(fs.ReadDirFile)
		if !ok {
			return fmt.Errorf("inventory directory cannot stream: %s", name)
		}
		return eachEntry(dir, func(e fs.DirEntry) error { return visit(path.Join(name, e.Name()), e, depth+1) })
	}
	st, err := fs.Stat(fsys, name)
	if err != nil {
		return fn(name, nil, err)
	}
	if err := visit(name, fs.FileInfoToDirEntry(st), 0); err != fs.SkipAll {
		return err
	}
	return nil
}

// Place is a directory and what a message calls it.
type Place struct{ Label, Dir string }

// RefuseSessionWritable refuses a file that lies, whatever name it is reached by, in a place a role session of the
// cell can write: a role worktree, the cell's memory, or one of extra.
func RefuseSessionWritable(cellDir, file string, extra ...Place) error {
	place, err := sessionWritable(cellDir, file, extra)
	if err != nil {
		return fmt.Errorf("%s: cannot tell whether a role session can write it: %v", file, err)
	}
	if place != "" {
		return fmt.Errorf("%s resolves into %s, which a role session can write; keep the declaration and every file it names "+
			"outside the role worktrees and the memory directories", file, place)
	}
	return nil
}

func sessionWritable(cellDir, file string, extra []Place) (label string, err error) {
	real, err := filepath.EvalSymlinks(file)
	if err != nil {
		return "", err
	}
	if real, err = filepath.Abs(real); err != nil {
		return "", err
	}
	worktrees, memory := filepath.Join(cellDir, "worktrees"), filepath.Join(cellDir, "memory")
	entries, err := os.ReadDir(worktrees)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	var places []Place
	for _, e := range entries {
		dir := filepath.Join(worktrees, e.Name())
		places = append(places, Place{"the role worktree " + dir, dir})
	}
	places = append(append(places, Place{worktrees, worktrees}, Place{memory, memory}), extra...)
	infos := make([]os.FileInfo, len(places))
	for i, p := range places {
		if infos[i], err = os.Stat(p.Dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	for at := real; ; at = filepath.Dir(at) {
		info, err := os.Stat(at)
		if err != nil {
			return "", err
		}
		for i, p := range places {
			if infos[i] != nil && os.SameFile(info, infos[i]) {
				return p.Label, nil
			}
		}
		if filepath.Dir(at) == at {
			return "", nil
		}
	}
}
