package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// Old verifier snapshots in the user's cache are removed once nothing in them has changed for a week.

const keepFor = 7 * 24 * time.Hour

// cacheDir is a directory of ours in the user's cache.
func cacheDir(name string) (string, error) {
	cache, err := os.UserCacheDir()
	if err == nil && !filepath.IsAbs(cache) {
		err = fmt.Errorf("cache directory %q is not absolute", cache)
	}
	return filepath.Join(cache, "assay", name), err
}

func reportSnaps(claim string, dry bool) {
	base, err := cacheDir("verify-snap")
	if err != nil {
		return
	}
	limit, err := kit.MaintenanceEntryLimit()
	var lines []string
	if err == nil {
		lines, err = pruneSnaps(base, claim, limit, dry)
	}
	if err != nil {
		lines = []string{fmt.Sprintf("could-not-check %s — %v; nothing removed", base, err)}
	}
	for _, l := range lines {
		fmt.Fprintln(os.Stderr, "deskdispatch: verify-snap: "+l)
	}
}

func pruneSnaps(base, keep string, limit int, dry bool) (lines []string, err error) {
	root, err := openSnaps(base)
	if err != nil || root == nil {
		return nil, err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	entries, err := dir.ReadDir(-1)
	_ = dir.Close()
	if err != nil {
		return nil, err
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	now := time.Now()
	type judged struct {
		name, why    string
		idle, notify bool
	}
	var all []judged
	for _, e := range entries {
		j := judged{name: e.Name()}
		switch {
		case e.Type()&os.ModeSymlink != 0:
			j.why = "a symlink: never followed, never removed"
		case !e.IsDir():
			j.why = "not a directory: never removed"
		case e.Name() == keep:
			j.why = "the snapshot of the claim being dispatched now"
		case !ctimeKnown:
			j.why, j.notify = "could-not-check: this platform's build reads no inode change time, and modification time alone "+
				"cannot prove a snapshot idle: kept", true
		default:
			switch last, err := lastActivity(root, e.Name(), now.Add(-keepFor), limit); {
			case err != nil:
				j.why, j.notify = "could not read it in full ("+err.Error()+"): kept", true
			case !last.Before(now.Add(-keepFor)):
				j.why = fmt.Sprintf("in use or recent: changed %s ago, within the %s retention", ageOf(now, last), keepFor)
			default:
				j.idle = true
				j.why = fmt.Sprintf("idle: nothing in it changed for %s, past the %s retention", ageOf(now, last), keepFor)
			}
		}
		all = append(all, j)
	}
	for _, j := range all {
		verb := "keep"
		if j.idle && dry {
			verb = "would remove"
		} else if j.idle {
			if verb = "removed"; removeSnap(root, j.name, now, limit, &j.why) != nil {
				verb, j.notify = "keep", true
			}
		}
		if dry || verb == "removed" || j.notify {
			lines = append(lines, fmt.Sprintf("%s %s — %s", verb, filepath.Join(base, j.name), j.why))
		}
	}
	return lines, nil
}

// openSnaps opens the directory itself, not what a link in its place names. There may be none.
func openSnaps(base string) (*os.Root, error) {
	if _, err := realDir(filepath.Dir(base), false); err != nil {
		return nil, err
	}
	if exists, err := realDir(base, false); err != nil || !exists {
		return nil, err
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	opened, err := root.Stat(".")
	if err == nil {
		var now os.FileInfo
		if now, err = os.Lstat(base); err == nil && !os.SameFile(opened, now) {
			err = fmt.Errorf("%s changed while it was opened", base)
		}
	}
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	return root, nil
}

var errRecent = errors.New("recent entry")

// lastActivity is when anything in a snapshot last changed. It stops at the first change after the cutoff.
func lastActivity(root *os.Root, name string, cutoff time.Time, limit int) (last time.Time, err error) {
	err = kit.BoundedWalkDir(root.FS(), name, limit, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := root.Lstat(path)
		if err != nil {
			return err
		}
		at := fi.ModTime()
		if c := ctime(fi); c.After(at) {
			at = c
		}
		if at.After(last) {
			last = at
		}
		if !at.Before(cutoff) {
			return errRecent
		}
		return nil
	})
	if errors.Is(err, errRecent) {
		err = nil
	}
	return last, err
}

// removeSnap looks once more, makes the read-only directories writable and removes them. A failure is added to why.
func removeSnap(root *os.Root, name string, now time.Time, limit int, why *string) (err error) {
	defer func() {
		if err != nil {
			*why += "; removal failed: " + err.Error()
		}
	}()
	last, err := lastActivity(root, name, now.Add(-keepFor), limit)
	if err != nil {
		return err
	}
	if !last.Before(now.Add(-keepFor)) {
		return errors.New("it changed after it was judged idle")
	}
	err = kit.BoundedWalkDir(root.FS(), name, limit, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&os.ModeSymlink != 0 || !d.IsDir() {
			return err
		}
		return makeWritable(root, path)
	})
	if err != nil {
		return err
	}
	return root.RemoveAll(name)
}

func makeWritable(root *os.Root, path string) error {
	was, err := root.Lstat(path)
	if err != nil || !was.IsDir() {
		return err
	}
	f, err := root.OpenFile(path, os.O_RDONLY, 0)
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err == nil && fi.IsDir() && os.SameFile(fi, was) {
		err = f.Chmod(fi.Mode().Perm() | 0o700)
	}
	return errors.Join(err, f.Close())
}

func ageOf(now, t time.Time) string {
	d := max(now.Sub(t), 0)
	if d < time.Minute {
		return "under a minute"
	}
	return strings.TrimSuffix(d.Truncate(time.Minute).String(), "0s")
}
