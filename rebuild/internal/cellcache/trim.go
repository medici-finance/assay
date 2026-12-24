package cellcache

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// trimPlan says why a cache within its budget is trimmed all the same, and down to what. It is nil if it is not.
func (c *cache) trimPlan(v Measurement, wipe bool) *lowWaterTrim {
	lw := &lowWaterTrim{Trigger: "high-water", TargetBytes: c.p.lowWater(), MinAgeSeconds: int64(c.p.MinAge() / time.Second)}
	size, need := *v.LogicalBytes, c.p.freeNeed()
	switch {
	case wipe:
		lw.Trigger, lw.TargetBytes = "wipe", 0
	case pressure(v, c.p):
		lw.Trigger = "pressure"
	case size > c.p.highWater():
	case need >= c.p.Floor && *v.AvailableBytes < need && uint64(max(v.build, 0)) >= need-*v.AvailableBytes:
		lw.Trigger, lw.TargetBytes = "margin", size-int64(need-*v.AvailableBytes)
	default:
		return nil
	}
	return lw
}

type trimmed struct {
	n     int
	bytes int64
	young bool // it stopped at entries that are too young
	err   error
}

// trim removes compiler-cache entries, oldest first, until the caches are at the target. Unless only free space is short, all
// that are past the age limit go too; if the rest alone is over the target, nothing else does.
func (c *cache) trim(size, build int64, lw *lowWaterTrim) (t trimmed) {
	now, target, aged := time.Now(), lw.TargetBytes, lw.Trigger != "margin"
	if lw.Trigger != "wipe" && aged && size-build > target {
		target = size
	}
	type entry struct {
		path string
		at   time.Time
	}
	var entries []entry
	var refused []error
	refuse := func(err error) { refused = append(refused, err) }
	info, err := c.Lstat("build")
	if os.IsNotExist(err) {
		return t
	}
	if err != nil {
		return trimmed{err: err}
	}
	if checkEntry(info, c.dev) != nil || !info.IsDir() {
		return trimmed{err: errors.New("invalid compiler cache directory")}
	}
	for i := range 256 {
		dir := fmt.Sprintf("build/%02x", i)
		names, err := c.names(dir)
		if err != nil {
			refuse(err)
			continue
		}
		for _, name := range names {
			if !strings.HasSuffix(name, "-a") && !strings.HasSuffix(name, "-d") {
				continue
			}
			info, err := c.Lstat(dir + "/" + name)
			if err != nil {
				if !os.IsNotExist(err) {
					refuse(err)
				}
				continue
			}
			if len(entries) >= c.limit {
				return trimmed{err: kit.ErrScanLimit}
			}
			entries = append(entries, entry{dir + "/" + name, info.ModTime()})
		}
	}
	slices.SortFunc(entries, func(a, b entry) int {
		if n := a.at.Compare(b.at); n != 0 {
			return n
		}
		return strings.Compare(a.path, b.path)
	})
	safe, old := now.Add(-c.p.MinAge()), now.Add(-c.p.BuildAge())
	for _, e := range entries {
		if !e.at.Before(safe) {
			t.young = size > target
			break
		}
		if size <= target && (!aged || !e.at.Before(old)) {
			break
		}
		n, gone, err := c.trimEntry(e.path, safe)
		if err != nil {
			refuse(err)
		} else if gone {
			t.n++
			t.bytes += n
			size -= n
		}
	}
	t.err = errors.Join(refused...)
	return t
}

func (c *cache) trimEntry(path string, before time.Time) (size int64, gone bool, err error) {
	info, err := c.Lstat(path)
	if os.IsNotExist(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if checkEntry(info, c.dev) != nil {
		return 0, false, fmt.Errorf("invalid compiler cache entry %s", path)
	}
	if !info.ModTime().Before(before) {
		return 0, false, nil
	}
	if size = info.Size(); !info.IsDir() {
		err = c.Remove(path)
	} else if size, _, err = c.sizeOf(path); err != nil && !c.vanished(path, err) {
		return 0, false, fmt.Errorf("refused compiler cache directory %s: %w", path, err)
	} else if err == nil {
		err = c.remove(path)
	}
	if c.vanished(path, err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return size, true, nil
}

// vanished is for an error whose cause is that somebody else removed path meanwhile.
func (c *cache) vanished(path string, err error) bool {
	if !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	_, err = c.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// names lists a directory of the cache, or nothing for one that is not there.
func (c *cache) names(dir string) (names []string, err error) {
	info, err := c.Lstat(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if checkEntry(info, c.dev) != nil || !info.IsDir() {
		return nil, fmt.Errorf("invalid compiler cache subdirectory %s", dir)
	}
	f, err := c.OpenFile(dir, os.O_RDONLY|noFollow, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := kit.ReadDirBounded(f, c.limit)
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, err
}

func (c *cache) sizeOf(path string) (size int64, newest time.Time, err error) {
	err = c.each(path, func(_ string, info os.FileInfo) error {
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		if info.Mode().IsRegular() {
			size += info.Size()
		}
		return nil
	})
	return size, newest, err
}

// remove deletes a tree once every entry in it is proven to be the cache's own. The module cache is read-only until then.
func (c *cache) remove(path string) error {
	if _, err := c.Lstat(path); os.IsNotExist(err) {
		return nil
	}
	if err := c.each(path, func(path string, info os.FileInfo) error {
		if !info.IsDir() {
			return nil
		}
		f, err := c.OpenFile(path, os.O_RDONLY|noFollow, 0)
		if err != nil {
			return err
		}
		return errors.Join(f.Chmod(info.Mode().Perm()|0o700), f.Close())
	}); err != nil {
		return err
	}
	return c.RemoveAll(path)
}
