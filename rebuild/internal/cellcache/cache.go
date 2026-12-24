package cellcache

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	lockWait       = time.Minute
	defaultEntries = 1 << 18
	tmpDir         = "tmp"
)

// cache is an open cache under its lock.
type cache struct {
	root
	p     Policy
	lock  *kit.HeldLock // nil while an inventory runs, and after one that could not take it back
	limit int           // most entries that one inventory reads
}

func open(p Policy) (*cache, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	r, err := openRoot(p.Root)
	if err != nil {
		return nil, err
	}
	c := &cache{root: r, p: p, limit: defaultEntries}
	if err := c.prove(); err != nil {
		r.Close()
		return nil, err
	}
	return c, nil
}

// prove takes the lock of a cache that is its policy's own.
func (c *cache) prove() error {
	info, err := c.Lstat("owner")
	if err != nil {
		return fmt.Errorf("cache ownership not proven: %w", err)
	}
	if checkEntry(info, c.dev) != nil || !info.Mode().IsRegular() || info.Size() > 1024 {
		return errors.New("invalid cache owner file")
	}
	if b, err := c.ReadFile("owner"); err != nil || string(b) != marker(c.p.Domain) {
		return errors.New("cache root belongs to another trust domain or is unmarked")
	}
	if info, err := c.Lstat("lock"); err == nil {
		if checkEntry(info, c.dev) != nil || !info.Mode().IsRegular() {
			return errors.New("invalid cache lock")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return c.takeLock()
}

func (c *cache) takeLock() error {
	f, err := c.OpenFile("lock", os.O_RDWR|noFollow, 0o600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err == nil {
		err = checkEntry(info, c.dev)
	}
	if err != nil {
		f.Close()
		return err
	}
	c.lock, err = kit.AcquireHeld(c.Root, "lock", f, kit.LockSpec{Name: "cell Go cache", Wait: lockWait, Log: os.Stderr})
	return err
}

func (c *cache) dropLock() {
	if c.lock != nil {
		_ = c.lock.Release()
		c.lock = nil
	}
}

func (c *cache) close() {
	c.dropLock()
	c.Close()
}

// retakeLock takes the lock after an inventory, if the directory is still the same cache.
func (c *cache) retakeLock() error {
	if err := c.takeLock(); err != nil {
		return err
	}
	now, err := os.Lstat(c.p.Root)
	opened, err2 := c.Stat(".")
	if err != nil || err2 != nil || !os.SameFile(now, opened) || !c.ownedBy(c.p.Domain) {
		c.dropLock()
		return errors.New("cache root or ownership changed during inventory")
	}
	return nil
}

// enrollment changes whenever a consumer starts to use the cache.
func (c *cache) enrollment() (string, error) {
	b, err := c.meta("enrollment", 128)
	if os.IsNotExist(err) {
		return "", nil
	}
	return string(b), err
}

// each walks a tree of the cache and gives fn every entry, once it is proven to be the cache's own.
func (c *cache) each(name string, fn func(path string, info os.FileInfo) error) error {
	return kit.BoundedWalkDir(c.FS(), name, c.limit, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := c.Lstat(path)
		if err == nil {
			err = checkEntry(info, c.dev)
		}
		if err != nil {
			return err
		}
		return fn(path, info)
	})
}

// measure counts the caches. It gives the lock up meanwhile, so that consumers need not wait for it.
func (c *cache) measure() (v Measurement, failures []string) {
	fail := func(format string, args ...any) { failures = append(failures, fmt.Sprintf(format, args...)) }
	before, err := c.enrollment()
	if err != nil {
		fail("%v", err)
	}
	c.dropLock()
	v.At = time.Now().UTC()
	var total int64
	seen := map[[2]uint64]bool{}
	for _, name := range []string{"build", "mod"} {
		if _, err := c.Lstat(name); os.IsNotExist(err) {
			continue
		}
		if err := c.each(name, func(_ string, info os.FileInfo) error {
			dev, file, err := identity(info)
			if err != nil {
				return err
			}
			if id := [2]uint64{dev, file}; !seen[id] {
				seen[id] = true
				if info.Mode().IsRegular() {
					total += info.Size()
				}
			}
			if total < 0 {
				return errors.New("cache size overflow")
			}
			return nil
		}); err != nil {
			fail("measure %s: %v", name, err)
		}
		if name == "build" {
			v.build = total
		}
	}
	if len(failures) == 0 {
		v.LogicalBytes = &total
	}
	c.readFree(&v, fail)
	if err := c.retakeLock(); err != nil {
		fail("reacquire cache custody: %v", err)
	} else if after, err := c.enrollment(); err != nil || after != before {
		fail("consumer enrollment changed during inventory; retry maintenance")
	}
	return v, failures
}

func (c *cache) readFree(v *Measurement, fail func(string, ...any)) {
	free, err := diskFree(c.p.Root)
	if v.AvailableBytes = &free; err != nil {
		v.AvailableBytes = nil
		fail("available bytes: %v", err)
	}
}

func pressure(v Measurement, p Policy) bool {
	return v.LogicalBytes != nil && v.AvailableBytes != nil && (*v.LogicalBytes > p.Budget || *v.AvailableBytes < p.Floor)
}

// Admit checks a cache and takes it back under its budget. A cache measured clean a moment ago is not measured again.
func Admit(p Policy, dry bool) Report {
	if stillClean(p) {
		return Report{Outcome: Clean}
	}
	now := Measurement{At: time.Now().UTC()}
	r := Report{Schema: schema, Policy: p, DryRun: dry, Outcome: Unknown, Before: now, After: now}
	c, err := open(p)
	if err == nil {
		defer c.close()
		r.Filesystem = filesystemName(c.dev)
		err = c.refresh()
	}
	if err != nil {
		r.Reason, r.Failures = err.Error(), []string{err.Error()}
		return r
	}
	r = c.check(dry)
	if !dry && c.lock != nil {
		if err := c.record(r); err != nil {
			r.Outcome, r.Reason = Unknown, "could not persist storage measurement"
			r.fail("%v", err)
		}
	}
	return r
}

// stillClean says whether the last recorded check still holds without the lock. Any doubt is a no.
func stillClean(p Policy) bool {
	const fresh, slack = 5 * time.Minute, 2 * time.Second
	if p.Validate() != nil {
		return false
	}
	r, err := openRoot(p.Root)
	if err != nil {
		return false
	}
	defer r.Close()
	if !r.ownedBy(p.Domain) {
		return false
	}
	rep, unreadable, malformed := r.lastReport()
	size, at := rep.After.LogicalBytes, rep.After.At
	if unreadable != nil || malformed != nil || rep.Schema != schema || rep.Policy.Domain != p.Domain || rep.Policy.Root != p.Root ||
		rep.DryRun || rep.Outcome != Clean || len(rep.Failures) > 0 || size == nil || *size < 0 || *size > p.highWater() || at.IsZero() {
		return false
	}
	if age := time.Since(at); age < 0 || age > fresh {
		return false
	}
	for _, name := range []string{"build", "mod"} {
		info, err := r.Lstat(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || checkEntry(info, r.dev) != nil || !info.IsDir() || !info.ModTime().Before(at.Add(-slack)) {
			return false
		}
	}
	free, err := diskFree(p.Root)
	need := p.freeNeed()
	return err == nil && need >= p.Floor && free >= need
}

// refresh takes the policy that is recorded now that the lock is held.
func (c *cache) refresh() error {
	rep, unreadable, malformed := c.lastReport()
	if unreadable != nil {
		return fmt.Errorf("no recorded policy readable under the root's lock: %v", unreadable)
	}
	if malformed != nil || rep.Schema != schema {
		return errors.New("cache report is not parseable or not in this schema")
	}
	p, err := rep.adopt(c.p.Root, c.p.Domain)
	if err == nil {
		c.p = *p
	}
	return err
}

// check measures, and removes what the policy says must go: all of both caches under pressure that no consumer stands in the
// way of, otherwise old compiler-cache entries only.
func (c *cache) check(dry bool) (r Report) {
	r = Report{Schema: schema, Policy: c.p, Filesystem: filesystemName(c.dev), DryRun: dry, Outcome: Unknown}
	limit, err := kit.MaintenanceEntryLimit()
	if err != nil {
		r.Reason, r.Failures = err.Error(), []string{err.Error()}
		return r
	}
	c.limit = limit
	r.Before, r.Failures = c.measure()
	if c.lock == nil {
		r.Reason = "cache custody unavailable after inventory"
		return r
	}
	if err := c.refresh(); err != nil {
		r.fail("current policy: %v", err)
	}
	r.Policy = c.p
	c.readFree(&r.Before, r.fail)
	if r.SkippedActive, r.SweptStale, err = c.consumers(dry); err != nil {
		r.fail("active custody: %v", err)
	}
	r.Tmp = c.sweepTmp(time.Now(), dry)

	var t trimmed
	acted, removed := false, false
	if len(r.Failures) == 0 && !dry {
		if pressure(r.Before, c.p) && len(r.SkippedActive) == 0 {
			acted = true
			for _, name := range []string{"build", "mod"} {
				if err := c.remove(name); err != nil {
					r.fail("remove %s: %v", name, err)
					break
				}
				removed = true
			}
		} else if r.LowWater = c.trimPlan(r.Before); r.LowWater != nil {
			t = c.trim(*r.Before.LogicalBytes, r.Before.build, r.LowWater)
			r.TrimmedBuild, r.TrimmedBuildBytes = t.n, t.bytes
			removed, acted = t.n > 0, t.n > 0 || t.err != nil
			if t.err != nil {
				r.fail("trim build: %v", t.err)
			}
		}
	}
	if r.After = r.Before; acted {
		var failures []string
		r.After, failures = c.measure()
		r.Failures = append(r.Failures, failures...)
	}
	was, is := r.Before.LogicalBytes, r.After.LogicalBytes
	if removed && was != nil && is != nil {
		r.Reclaimed = max(*was-*is, 0)
	}
	if r.LowWater != nil {
		r.LowWater.settle(r.After, t)
	}
	switch {
	case len(r.Failures) > 0:
		r.Reason = "partial cache measurement or cleanup; inspect failures"
	case pressure(r.After, c.p):
		r.Outcome = Deferred
		r.Reason = fmt.Sprintf("cache uses %d logical bytes (budget %d); filesystem has %d available bytes (floor %d); active consumers %d",
			*is, c.p.Budget, *r.After.AvailableBytes, c.p.Floor, len(r.SkippedActive))
	default:
		r.Outcome, r.LaunchShortfall = Clean, c.p.shortfall(r.After)
	}
	return r
}

func (c *cache) record(r Report) error {
	b, err := json.MarshalIndent(r.bounded(), "", "  ")
	if err != nil {
		return err
	}
	if b = append(b, '\n'); len(b) > reportLimit {
		return fmt.Errorf("cache report is %d bytes, over the %d its readers accept; the previous report is kept", len(b), reportLimit)
	}
	if err := c.Rename("report.json", "previous.json"); err != nil && !os.IsNotExist(err) {
		return err
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return err
	}
	name := "report-" + hex.EncodeToString(id) + ".tmp"
	f, err := c.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY|noFollow, 0o600)
	if err != nil {
		return err
	}
	defer c.Remove(name)
	_, err = f.Write(b)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return c.Rename(name, "report.json")
}

// Reap removes a cache whose cell is gone, unless a consumer still uses it. It returns false when there was nothing to remove.
func Reap(p Policy) (bool, error) {
	if _, err := os.Lstat(p.Root); os.IsNotExist(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	c, err := open(p)
	if err != nil {
		return false, err
	}
	defer c.close()
	active, _, err := c.consumers(false)
	if err != nil {
		return false, err
	}
	if len(active) > 0 {
		return false, fmt.Errorf("cache root has %d active consumer record(s); reaping an orphaned root requires none", len(active))
	}
	for _, name := range []string{"build", "mod", "gopath", tmpDir} {
		if err := c.remove(name); err != nil {
			return false, err
		}
	}
	if err := os.RemoveAll(c.p.Root); err != nil {
		return false, err
	}
	return true, nil
}
