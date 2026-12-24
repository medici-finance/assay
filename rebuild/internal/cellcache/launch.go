package cellcache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	freshFor      = 5 * time.Minute // how long a measurement is believed without a second look
	admissionWait = 2 * time.Second

	// MtimeSlack is how coarse a file's time may be.
	MtimeSlack = 2 * time.Second
)

// doubt is why the last recorded check of a cache cannot stand for a new one.
type doubt struct {
	why       string
	reclaim   bool // a check may settle it
	stale     bool // the measurement is missing or too old
	shortfall *Shortfall
}

func no(format string, args ...any) *doubt { return &doubt{why: fmt.Sprintf(format, args...)} }

func old(format string, args ...any) *doubt {
	return &doubt{why: fmt.Sprintf(format, args...), reclaim: true, stale: true}
}

// stillClean gives the last recorded check, and why it does not hold any more. It takes no lock.
func stillClean(p Policy, bound time.Duration) (Report, string) {
	if bound <= 0 || bound > freshFor {
		bound = freshFor
	}
	r, d := precheck(p, bound)
	if d != nil {
		return Report{}, d.why
	}
	return r, ""
}

// precheck believes a measurement for bound, or for ever if that is zero.
func precheck(p Policy, bound time.Duration) (Report, *doubt) {
	if err := p.Validate(); err != nil {
		return Report{}, no("policy: %v", err)
	}
	r, err := openRoot(p.Root)
	if err != nil {
		return Report{}, no("cache root not readable: %v", err)
	}
	defer r.Close()
	if !r.ownedBy(p.Domain) {
		return Report{}, no("cache ownership not proven")
	}
	rep, d := r.measured(p)
	if d != nil {
		return Report{}, d
	}
	size, now := *rep.After.LogicalBytes, time.Now().UTC()
	age := now.Sub(rep.After.At)
	if rep.After.At.IsZero() || age < 0 {
		return Report{}, old("recorded measurement is unstamped or future-dated")
	}
	if bound > 0 && age > bound {
		return Report{}, old("recorded measurement is stale: %s old, over the freshness bound %s", age.Round(time.Second), bound)
	}
	changed := func(free *uint64, format string, args ...any) *doubt {
		if age > freshFor {
			return old(format+" (recorded measurement is stale: %s old)", append(args, age.Round(time.Second))...)
		}
		d := no(format, args...)
		d.reclaim = true
		if s := rep.LaunchShortfall; s != nil {
			d.shortfall = p.shortfall(size, s.OutsideBuildBytes, free)
		} else {
			d.shortfall = p.shortfall(size, nil, free)
		}
		return d
	}
	for _, name := range []string{"build", "mod"} {
		info, err := r.Lstat(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return Report{}, no("%s not readable: %v", name, err)
		}
		if checkEntry(info, r.dev) != nil || !info.IsDir() {
			return Report{}, no("%s is not an owned directory", name)
		}
		if !info.ModTime().Before(rep.After.At.Add(-MtimeSlack)) {
			d := changed(nil, "%s changed after the recorded measurement", name)
			d.shortfall = nil
			return Report{}, d
		}
	}
	free, err := diskFree(p.Root)
	if size > p.highWater() {
		known := &free
		if err != nil {
			known = nil
		}
		return Report{}, changed(known, "recorded size %d is within a quarter of budget %d", size, p.Budget)
	}
	if err != nil {
		return Report{}, no("available bytes: %v", err)
	}
	if need := p.freeNeed(); need < p.Floor || free < need {
		return Report{}, changed(&free, "free space %d is within the margin of floor %d", free, p.Floor)
	}
	v := Measurement{At: now, LogicalBytes: &size, AvailableBytes: &free}
	out := Report{Schema: schema, Policy: p, Filesystem: filesystemName(r.dev), Outcome: Clean, Admission: "precheck"}
	if age > freshFor {
		v.At, out.Admission, out.Stale = rep.After.At, "precheck-stale", true
		out.Reason = fmt.Sprintf("recorded measurement is stale: %s old (fresh within %s); admitted on its recorded size, free space read now",
			age.Round(time.Second), freshFor)
	}
	out.Before, out.After = v, v
	return out, nil
}

// measured is the recorded check, if it was a full one that ended clean.
func (r root) measured(p Policy) (Report, *doubt) {
	rep, unreadable, malformed := r.lastReport()
	switch size := rep.After.LogicalBytes; {
	case errors.Is(unreadable, fs.ErrNotExist):
		return rep, old("no readable recorded measurement: %v", unreadable)
	case unreadable != nil:
		return rep, no("no readable recorded measurement: %v", unreadable)
	case malformed != nil || rep.Schema != schema:
		return rep, no("recorded measurement not parseable")
	case rep.Policy.Domain != p.Domain || rep.Policy.Root != p.Root:
		return rep, no("recorded measurement belongs to another root or domain")
	case !rep.DryRun && rep.Outcome == Clean && len(rep.Failures) == 0:
		if size == nil || *size < 0 {
			return rep, no("recorded measurement has no size")
		}
		return rep, nil
	case !rep.Wipe:
		return rep, no("last recorded pass was not a clean full measurement")
	case rep.Outcome == Deferred && pressure(rep.After, p):
		if short := p.shortfall(*size, nil, rep.After.AvailableBytes); short != nil {
			d := no("last recorded pass was a wipe that left the cache under storage pressure (outcome %q)", rep.Outcome)
			d.shortfall = short
			return rep, d
		}
	}
	return rep, no("last recorded pass was a wipe that did not end in a clean full measurement (outcome %q), so a clean must follow the wipe", rep.Outcome)
}

// Prepare says whether a launch may use the cache, and makes it if it is not there. It never measures.
func Prepare(p Policy) (Report, error) {
	if r, why := stillClean(p, p.believed()); why == "" {
		return r, nil
	}
	c, err := openWait(p, true, admissionWait)
	if err != nil {
		return Report{}, err
	}
	defer c.close()
	return c.admitLaunch()
}

func (p Policy) dirs() []string {
	dirs := []string{"build", "mod", "gopath"}
	if p.GoTmp {
		dirs = append(dirs, tmpDir)
	}
	return dirs
}

func (c *cache) admitLaunch() (Report, error) {
	if c.made {
		for _, name := range c.p.dirs() {
			if err := c.Mkdir(name, 0o700); err != nil {
				return Report{}, err
			}
		}
		return c.admitEmpty()
	}
	r, d := precheck(c.p, c.p.believed())
	if d == nil {
		return r, nil
	}
	if strings.Contains(d.why, "changed after the recorded measurement") {
		if empty, err := c.empty(); err == nil && empty {
			return c.admitEmpty()
		}
	}
	remedy := cleanFirst
	if d.shortfall != nil {
		remedy = d.shortfall.Remedy
	}
	return Report{Schema: schema, Policy: c.p, Outcome: Unknown, Admission: "bounded-refusal", Reason: d.why + "; " + remedy,
		LaunchShortfall: d.shortfall, Reclaimable: d.reclaim, Stale: d.stale}.result()
}

func (c *cache) empty() (bool, error) {
	for _, name := range []string{"build", "mod"} {
		info, err := c.Lstat(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return false, err
		}
		if checkEntry(info, c.dev) != nil || !info.IsDir() {
			return false, fmt.Errorf("invalid cache directory %s", name)
		}
		f, err := c.OpenFile(name, os.O_RDONLY|noFollow, 0)
		if err != nil {
			return false, err
		}
		names, err := f.Readdirnames(1)
		if closed := f.Close(); closed != nil || len(names) > 0 || !errors.Is(err, io.EOF) {
			return false, closed
		}
	}
	return true, nil
}

func (c *cache) admitEmpty() (Report, error) {
	free, err := diskFree(c.p.Root)
	if err != nil {
		return Report{}, err
	}
	zero := int64(0)
	v := Measurement{At: time.Now().UTC(), LogicalBytes: &zero, AvailableBytes: &free}
	r := Report{Schema: schema, Policy: c.p, Filesystem: filesystemName(c.dev), Outcome: Clean, Admission: "bounded-empty", Before: v, After: v}
	if need := c.p.freeNeed(); need < c.p.Floor || free < need {
		r.Outcome, r.Reason = Deferred, "empty cache has insufficient available space"
		if r.LaunchShortfall = c.p.shortfall(0, nil, &free); r.LaunchShortfall != nil {
			r.Reason += "; " + r.LaunchShortfall.Remedy
		}
	}
	return c.finish(r).result()
}

// Maintain is the check between two passes of a loop. Its two seconds let the last pass's writes become older than the check.
func Maintain(ctx context.Context, p Policy) (Report, error) {
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if r, why := stillClean(p, freshFor); why == "" {
		r.Tmp = sweepTmp(p)
		return r, nil
	}
	select {
	case <-ctx.Done():
		return Report{}, ctx.Err()
	case <-time.After(MtimeSlack):
	}
	return Check(p, false)
}

func sweepTmp(p Policy) *tmpSweep {
	if _, err := os.Lstat(p.Root + "/" + tmpDir); !p.GoTmp || os.IsNotExist(err) {
		return nil
	}
	c, err := openWait(p, false, admissionWait)
	if err == nil {
		defer c.close()
		c.limit, err = kit.MaintenanceEntryLimit()
	}
	if err != nil {
		return &tmpSweep{Reason: "could-not-check: " + err.Error()}
	}
	return c.sweepTmp(time.Now(), false)
}

// Recover forgets every consumer. The caller has made sure that none runs.
func Recover(p Policy) error {
	c, err := open(p)
	if err != nil {
		return err
	}
	defer c.close()
	names, err := c.records()
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := c.Remove(name); err != nil {
			return err
		}
		if err := c.Remove(name + ".holder"); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// Recorded reads the last report of a cache.
func Recorded(p Policy) (rep Report, err error) {
	if err = p.Validate(); err != nil {
		return rep, err
	}
	r, err := openRoot(p.Root)
	if err != nil {
		return rep, err
	}
	defer r.Close()
	b, err := r.meta("report.json", reportLimit)
	if errors.Is(err, fs.ErrNotExist) {
		return rep, err
	}
	if err != nil {
		return rep, fmt.Errorf("recorded cache report not readable: %w", err)
	}
	if json.Unmarshal(b, &rep) != nil || rep.Schema != schema {
		return Report{}, errors.New("recorded cache report is not parseable or not in this schema")
	}
	return rep, nil
}
