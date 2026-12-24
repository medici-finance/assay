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
	made  bool          // it was not there before
	// recorded is set once the policy came from the report, which an inventory gives others the chance to change.
	recorded bool
}

func open(p Policy) (*cache, error) { return openWait(p, false, lockWait) }

// openWait makes the cache first if create is set and it is not there.
func openWait(p Policy, create bool, wait time.Duration) (*cache, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	c := &cache{p: p, limit: defaultEntries}
	if create {
		err := os.Mkdir(p.Root, 0o700)
		if c.made = err == nil; err != nil && !os.IsExist(err) {
			return nil, err
		}
		if err := p.Validate(); err != nil {
			return nil, err
		}
	}
	r, err := openRoot(p.Root)
	if err != nil {
		return nil, err
	}
	c.root = r
	if c.made {
		err = c.write("owner", marker(p.Domain))
	}
	if err == nil {
		err = c.prove(create, wait)
	}
	if err != nil {
		r.Close()
		return nil, err
	}
	return c, nil
}

// prove takes the lock of a cache that is its policy's own.
func (c *cache) prove(create bool, wait time.Duration) error {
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
	flags := os.O_RDWR | noFollow
	if create {
		flags |= os.O_CREATE
	}
	return c.takeLock(flags, wait)
}

func (c *cache) takeLock(flags int, wait time.Duration) error {
	f, err := c.OpenFile("lock", flags, 0o600)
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
	c.lock, err = kit.AcquireHeld(c.Root, "lock", f, kit.LockSpec{Name: "cell Go cache", Wait: wait, Log: os.Stderr})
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
	if err := c.takeLock(os.O_RDWR|noFollow, lockWait); err != nil {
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
	if r, why := stillClean(p, freshFor); why == "" {
		return r
	}
	r := unopened(p, dry)
	c, err := open(p)
	if err == nil {
		defer c.close()
		r.Filesystem = filesystemName(c.dev)
		err = c.refresh()
	}
	if err != nil {
		return r.refused(err)
	}
	return c.finish(c.check(dry, false))
}

func unopened(p Policy, dry bool) Report {
	now := Measurement{At: time.Now().UTC()}
	return Report{Schema: schema, Policy: p, DryRun: dry, Before: now, After: now}
}

func (r Report) refused(err error) Report {
	r.Outcome, r.Reason, r.Failures = Unknown, err.Error(), []string{err.Error()}
	return r
}

// Check measures a cache of the caller's own policy, and makes it first unless dry.
func Check(p Policy, dry bool) (Report, error) {
	c, err := openWait(p, !dry, lockWait)
	if err != nil {
		return unopened(p, dry).refused(err).result()
	}
	defer c.close()
	return c.finish(c.check(dry, false)).result()
}

// Wipe removes all that no consumer stands in the way of, needed or not.
func Wipe(p Policy, dry bool) (Report, error) {
	c, err := open(p)
	if err != nil {
		return Report{Schema: schema, Policy: p, Outcome: Unknown, Reason: err.Error(), DryRun: dry}, err
	}
	defer c.close()
	return c.finish(c.check(dry, true)).result()
}

func (c *cache) finish(r Report) Report {
	if !r.DryRun && c.lock != nil {
		if err := c.record(r); err != nil {
			r.Outcome, r.Reason = Unknown, "could not persist storage measurement"
			r.fail("%v", err)
		}
	}
	return r
}

// refresh takes the policy that is recorded now that the lock is held.
func (c *cache) refresh() error {
	c.recorded = true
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
func (c *cache) check(dry, wipe bool) (r Report) {
	r = Report{Schema: schema, Policy: c.p, Filesystem: filesystemName(c.dev), DryRun: dry, Outcome: Unknown, Wipe: wipe}
	limit, err := kit.MaintenanceEntryLimit()
	if err != nil {
		return r.refused(err)
	}
	c.limit = limit
	r.Before, r.Failures = c.measure()
	if c.lock == nil {
		r.Reason = "cache custody unavailable after inventory"
		return r
	}
	if c.recorded {
		if err := c.refresh(); err != nil {
			r.fail("current policy: %v", err)
		}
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
		if (wipe || pressure(r.Before, c.p)) && len(r.SkippedActive) == 0 {
			acted = true
			for _, name := range []string{"build", "mod"} {
				if err := c.remove(name); err != nil {
					r.fail("remove %s: %v", name, err)
					break
				}
				removed = true
			}
		} else if r.LowWater = c.trimPlan(r.Before, wipe); r.LowWater != nil {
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
		if wipe && len(r.SkippedActive) > 0 {
			r.Reason = fmt.Sprintf("wipe kept module data and compiler-cache entries younger than the safety floor for %d active consumer record(s); "+
				"the measurement after it is within policy", len(r.SkippedActive))
		}
		outside := *is - r.After.build
		r.Outcome, r.LaunchShortfall = Clean, c.p.shortfall(*is, &outside, r.After.AvailableBytes)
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
	return c.swap("report.json", string(b))
}

func randomName(before string) string {
	id := make([]byte, 16)
	rand.Read(id)
	return before + hex.EncodeToString(id)
}

// write makes a file that is not there yet.
func (r root) write(name, text string) error {
	f, err := r.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY|noFollow, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	return errors.Join(err, f.Sync(), f.Close())
}

// swap puts a new file in the place of an old one.
func (r root) swap(name, text string) error {
	tmp := randomName("report-") + ".tmp"
	defer r.Remove(tmp)
	if err := r.write(tmp, text); err != nil {
		return err
	}
	return r.Rename(tmp, name)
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
