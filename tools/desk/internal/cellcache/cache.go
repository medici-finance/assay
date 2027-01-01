package cellcache

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

type Measurement struct {
	At             time.Time `json:"at"`
	LogicalBytes   *int64    `json:"logical_bytes"`
	AvailableBytes *uint64   `json:"available_bytes"`
	// buildBytes is the share of LogicalBytes under build/, the only part a
	// trim can take. It is not serialized: the report's form is unchanged.
	buildBytes int64
}
type Report struct {
	Schema        string      `json:"schema"`
	Policy        Policy      `json:"policy"`
	Filesystem    string      `json:"filesystem"`
	Outcome       string      `json:"outcome"`
	Reason        string      `json:"reason,omitempty"`
	DryRun        bool        `json:"dry_run"`
	Before        Measurement `json:"before"`
	After         Measurement `json:"after"`
	SkippedActive []string    `json:"skipped_active"`
	// SweptStale names the consumer records this pass proved stale and
	// removed (a dry run: would remove): records whose child process group
	// had no process left and whose holder lock could be taken, so no process
	// that stayed in the group or kept the lock is alive. Absent when none.
	SweptStale []string `json:"swept_stale,omitempty"`
	Reclaimed  int64    `json:"reclaimed_logical_bytes"`
	// TrimmedBuild counts compiler-cache entries removed by the age trim, and
	// TrimmedBuildBytes their summed logical sizes. Unlike Reclaimed (a
	// before/after difference that concurrent builds can blur), these are
	// exactly what this pass deleted.
	TrimmedBuild      int      `json:"trimmed_build_entries"`
	TrimmedBuildBytes int64    `json:"trimmed_build_bytes"`
	Failures          []string `json:"failures"`
	// LowWater describes the low-water trim when this pass ran one, and is
	// absent otherwise, so a pass that trimmed nothing serializes exactly as
	// it did before the trim existed.
	LowWater *LowWaterTrim `json:"low_water_trim,omitempty"`
	// Admission says how Admit reached this verdict: "precheck" when the
	// lock-free test cleared it, "locked: <why>" when the full check ran
	// because the test could not. Empty for every other caller.
	Admission string `json:"admission,omitempty"`
	// LaunchShortfall is present when this report's size or free space is
	// outside the headroom a bounded launch requires, a checked-clean pass
	// included.
	LaunchShortfall *LaunchShortfall `json:"launch_shortfall,omitempty"`
	// Tmp is what this pass's GOTMPDIR sweep found and removed (sweepTmp). It
	// is absent when the policy exports no GOTMPDIR or the directory does not
	// exist yet, so such a pass serializes exactly as before the sweep existed.
	Tmp *TmpSweep `json:"tmp_sweep,omitempty"`
	// Wipe marks a pass run by an explicit wipe, so a launch refusing a wipe
	// that did not end clean can name the clean that must follow it. Absent
	// on every other pass, which serializes exactly as before.
	Wipe bool `json:"wipe,omitempty"`
	// Omitted counts, by JSON name, the list entries the recorded report left
	// out (see bounded). Absent when it left out none.
	Omitted map[string]int `json:"omitted,omitempty"`
	// reclaimable marks a bounded launch refusal that one explicit clean can
	// clear: the recorded size or free-space margin, or a measurement that is
	// aged, unstamped, future-dated, missing or overtaken by a top-level
	// change. It is not serialized.
	reclaimable bool
	// stale marks a bounded launch refusal whose reason is only that the
	// recorded measurement cannot be leaned on: aged, unstamped, future-dated
	// or missing. A stale refusal is also reclaimable. It is not serialized.
	stale bool
	// overtaken marks a refusal of the pre-check whose reason is a top-level
	// change since the recorded measurement. It is not serialized.
	overtaken bool
}

// Stale reports whether this bounded launch refusal is only that the recorded
// measurement is aged, unstamped, future-dated or missing, so that one fresh
// measurement (Check, not dry) decides the launch. Size or free-space pressure
// on a fresh measurement, and every refusal Reclaimable rejects, are not stale.
func (r Report) Stale() bool { return r.stale }

// Reclaimable reports whether this bounded launch refusal is one that a single
// clean (Check, not dry) may clear. Ownership, domain, corrupt or dirty
// accounting and an empty cache short of space are never reclaimable; those
// stay with the operator.
func (r Report) Reclaimable() bool { return r.reclaimable }

// LowWaterTrim is what one low-water trim set out to do and whether it got
// there. A trim that stops above its target says why in Reason: the entries
// left are younger than the safety floor, a refused entry, or bytes that are
// not compiler-cache entries at all (the module cache, which a trim never
// touches). A shortfall is reported, never forced: the floor is not relaxed
// to reach the target.
type LowWaterTrim struct {
	// Trigger is "pressure", "high-water", "margin" or "wipe".
	Trigger       string `json:"trigger"`
	TargetBytes   int64  `json:"target_bytes"`
	MinAgeSeconds int64  `json:"min_age_seconds"`
	Reached       bool   `json:"low_water_reached"`
	// ShortfallBytes is how far the re-measured size sits above TargetBytes.
	ShortfallBytes int64  `json:"shortfall_bytes,omitempty"`
	Reason         string `json:"reason,omitempty"`
}

type manager struct {
	p       Policy
	created bool
	r       *os.Root
	lock    *deskkit.HeldLock
	dev     uint64
	// Instance-local seams make unavailable measurements/removal deterministic
	// in fixtures without mutating globals or touching host caches.
	free          func(string) (uint64, error)
	refreshPolicy bool
	walks         uint64
	scanLimit     int
	remove        func(string) error
}

func open(p Policy, create bool) (*manager, error) { return openWithWait(p, create, LockWait) }

func openWithWait(p Policy, create bool, wait time.Duration) (*manager, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	created := false
	if create {
		// Only the final directory may be created: no adoption of arbitrary trees.
		if err := os.Mkdir(p.Root, 0700); err == nil {
			created = true
		} else if !os.IsExist(err) {
			return nil, err
		}
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	r, err := os.OpenRoot(p.Root)
	if err != nil {
		return nil, err
	}
	fail := func(e error) (*manager, error) { r.Close(); return nil, e }
	st, err := r.Stat(".")
	if err != nil {
		return fail(err)
	}
	dev, _, err := identity(st)
	if err != nil {
		return fail(err)
	}
	if created {
		f, e := r.OpenFile("owner", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return fail(e)
		}
		_, e = f.WriteString(schema + "\n" + p.Domain + "\n")
		e = errors.Join(e, f.Sync(), f.Close())
		if e != nil {
			return fail(e)
		}
	}
	st, err = r.Lstat("owner")
	if err != nil {
		return fail(fmt.Errorf("cache ownership not proven: %w", err))
	}
	if err = checkEntry(st, dev); err != nil || !st.Mode().IsRegular() || st.Size() > 1024 {
		return fail(fmt.Errorf("invalid cache owner file"))
	}
	b, err := r.ReadFile("owner")
	if err != nil || string(b) != schema+"\n"+p.Domain+"\n" {
		return fail(fmt.Errorf("cache root belongs to another trust domain or is unmarked"))
	}
	if st, e := r.Lstat("lock"); e == nil {
		if e = checkEntry(st, dev); e != nil || !st.Mode().IsRegular() {
			return fail(fmt.Errorf("invalid cache lock"))
		}
	} else if !os.IsNotExist(e) {
		return fail(e)
	}
	flags := os.O_RDWR | noFollow
	if create {
		flags |= os.O_CREATE
	}
	lock, err := r.OpenFile("lock", flags, 0600)
	if err != nil {
		return fail(err)
	}
	st, err = lock.Stat()
	if err == nil {
		err = checkEntry(st, dev)
	}
	if err != nil {
		lock.Close()
		return fail(err)
	}
	// Bounded wait, with backoff, for short measurement/cleanup transactions.
	// Busy is unknown, never permission to proceed without custody; a lasting
	// busy read names the lock and its holder and says it is retryable.
	held, err := deskkit.AcquireHeld(r, "lock", lock, deskkit.LockSpec{Name: "cell Go cache", Wait: wait, Log: os.Stderr})
	if err != nil {
		return fail(err)
	}
	m := &manager{p: p, created: created, r: r, lock: held, dev: dev, free: diskFree}
	m.remove = m.removeTree
	return m, nil
}
func (m *manager) close() {
	if m.lock != nil {
		m.lock.Release()
	}
	m.r.Close()
}

// dropCustody lets the lock go; takeCustody takes it again.
func (m *manager) dropCustody() {
	if m.lock != nil {
		_ = m.lock.Release()
		m.lock = nil
	}
}

func (m *manager) takeCustody() error {
	if m.lock != nil {
		m.lock.Release()
		m.lock = nil
		return errors.New("inventory retained admission custody")
	}
	f, err := m.r.OpenFile("lock", os.O_RDWR|noFollow, 0600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err == nil {
		err = checkEntry(st, m.dev)
	}
	if err != nil {
		f.Close()
		return err
	}
	held, err := deskkit.AcquireHeld(m.r, "lock", f, deskkit.LockSpec{Name: "cell Go cache", Wait: LockWait, Log: os.Stderr})
	if err != nil {
		return err
	}
	m.lock = held
	current, err := os.Lstat(m.p.Root)
	opened, rootErr := m.r.Stat(".")
	owner, ownerErr := readMetaBounded(m.r, m.dev, "owner", 1024)
	if err != nil || rootErr != nil || !os.SameFile(current, opened) || ownerErr != nil || string(owner) != schema+"\n"+m.p.Domain+"\n" {
		m.lock.Release()
		m.lock = nil
		return fmt.Errorf("cache root or ownership changed during inventory")
	}
	return nil
}

// LockWait bounds how long one cache transaction waits for a sibling's.
var LockWait = time.Minute

func (m *manager) measure() (Measurement, []string) {
	m.walks++
	epoch, epochErr := m.enrollmentEpoch()
	// Inventory observes bytes, never authorizes deletion. Releasing custody
	// keeps launches independent of historical size; active ownership is read
	// again only AFTER reacquiring custody in checkMode.
	if m.lock != nil {
		m.lock.Release()
		m.lock = nil
	}
	v := Measurement{At: time.Now().UTC()}
	var failures []string
	if epochErr != nil {
		failures = append(failures, epochErr.Error())
	}
	var total int64
	seen := map[[2]uint64]bool{}
	for _, name := range []string{"build", "mod"} {
		if _, err := m.r.Lstat(name); os.IsNotExist(err) {
			continue
		}
		err := deskkit.BoundedWalkDir(m.r.FS(), name, m.inventoryLimit(), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			st, err := m.r.Lstat(path)
			if err != nil {
				return err
			}
			if err = checkEntry(st, m.dev); err != nil {
				return err
			}
			dev, ino, err := identity(st)
			if err != nil {
				return err
			}
			key := [2]uint64{dev, ino}
			if !seen[key] && st.Mode().IsRegular() {
				total += st.Size()
				if total < 0 {
					return fmt.Errorf("cache size overflow")
				}
			}
			seen[key] = true
			return nil
		})
		if err != nil {
			failures = append(failures, fmt.Sprintf("measure %s: %v", name, err))
		}
		if name == "build" {
			v.buildBytes = total
		}
	}
	if len(failures) == 0 {
		v.LogicalBytes = &total
	}
	free, err := m.free(m.p.Root)
	if err != nil {
		failures = append(failures, "available bytes: "+err.Error())
	} else {
		v.AvailableBytes = &free
	}
	if err := m.takeCustody(); err != nil {
		failures = append(failures, "reacquire cache custody: "+err.Error())
	}
	if m.lock != nil {
		after, err := m.enrollmentEpoch()
		if err != nil || epoch != after {
			failures = append(failures, "consumer enrollment changed during inventory; retry maintenance")
		}
	}
	return v, failures
}

func (m *manager) active() ([]string, error) {
	f, err := m.r.Open(".")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := deskkit.ReadDirBounded(f, m.inventoryLimit())
	if err != nil {
		return nil, err
	}
	var active []string
	for _, d := range entries {
		if holderSidecar(d.Name()) {
			continue
		}
		if len(d.Name()) > 7 && d.Name()[:7] == "active-" {
			st, err := m.r.Lstat(d.Name())
			if err != nil {
				return nil, err
			}
			if err := checkEntry(st, m.dev); err != nil || !st.Mode().IsRegular() {
				return nil, fmt.Errorf("invalid active cache record")
			}
			active = append(active, d.Name())
		}
	}
	return active, nil
}
func pressure(v Measurement, p Policy) bool {
	return v.LogicalBytes != nil && v.AvailableBytes != nil && (*v.LogicalBytes > p.Budget || *v.AvailableBytes < p.Floor)
}
func (m *manager) check(dry bool) Report {
	return m.checkMode(dry, false)
}

func (m *manager) checkMode(dry, wipe bool) Report {
	r := Report{Schema: schema, Policy: m.p, Filesystem: filesystemName(m.dev), DryRun: dry, Outcome: "checked-clean", Wipe: wipe}
	if m.scanLimit == 0 {
		limit, err := entryLimit()
		if err != nil {
			r.Outcome = "could-not-check"
			r.Reason = err.Error()
			r.Failures = []string{err.Error()}
			return r
		}
		m.scanLimit = limit
		defer func() { m.scanLimit = 0 }()
	}
	// Leftover build work directories go first, because the sweep gives up
	// custody and every decision below needs it unbroken from measure's return.
	// They are outside the byte budget. Stale records go before them, so that a
	// released consumer holds nothing; an unreadable one fails the pass below.
	// The sweep goes by the policy as it was read under this same lock; one that a
	// launch records while the sweep runs is applied below, and by the next sweep.
	live, stale, recordsErr := m.liveRecords(dry)
	r.Tmp = m.sweepTmp(time.Now(), dry, wipe && recordsErr == nil && len(live) == 0, stale...)
	if dry {
		stale = nil // still there: the probe below reports it
	}
	r.Before, r.Failures = m.measure()
	if m.lock == nil {
		r.Outcome = "could-not-check"
		r.Reason = m.partial("cache custody unavailable after inventory", r)
		return r
	}
	if m.refreshPolicy {
		current, err := m.recordedPolicy()
		if err != nil {
			r.Failures = append(r.Failures, "current policy: "+err.Error())
		} else {
			m.p = *current
			r.Policy = *current
		}
	}
	// The filesystem floor is current at the destructive/admission boundary,
	// rather than a value cached before a potentially long inventory.
	if free, err := m.free(m.p.Root); err != nil {
		r.Before.AvailableBytes = nil
		r.Failures = append(r.Failures, "available bytes: "+err.Error())
	} else {
		r.Before.AvailableBytes = &free
	}
	var err error
	r.SkippedActive, r.SweptStale, err = m.liveRecords(dry)
	r.SweptStale = append(stale, r.SweptStale...)
	if err != nil {
		r.Failures = append(r.Failures, "active custody: "+err.Error())
	}
	removed := false
	// acted is set the moment any trim or removal is attempted, even one that
	// fails part way: a partial removal changes what a second measurement sees.
	acted := false
	pressed := pressure(r.Before, m.p)
	// whole is the inactive path: no consumer records, and pressure (or a
	// wipe). Whole build/ and mod/ roots go, exactly as before the trim
	// existed. Every other pass that has cause to act trims instead.
	whole := (wipe || pressed) && len(r.SkippedActive) == 0
	var tr trimResult
	// short is how far free space sits inside the launch's margin, counted
	// only when the compiler cache could cover it: below that, emptying
	// build/ cannot clear the margin, and the shortfall says so instead of a
	// clean evicting warm entries on every pass for nothing.
	short := m.p.marginShort(r.Before)
	if uint64(max(r.Before.buildBytes, 0)) < short {
		short = 0
	}
	trigger := ""
	switch {
	case wipe:
		trigger = "wipe"
	case pressed:
		trigger = "pressure"
	case highWater(r.Before, m.p):
		trigger = "high-water"
	case short > 0:
		// Free space above the floor but inside the launch margin (floor
		// plus a quarter of the budget): the same margin a bounded launch
		// refuses on, so the clean its refusal names acts on it. Only the
		// build trim ever runs for it, records or none.
		trigger = "margin"
	}
	if len(r.Failures) == 0 && trigger != "" && !whole && !dry {
		// Live consumer records protect mod/, gopath/ and whole-root removal,
		// so only the build trim may act here (and it is the only act the
		// high-water mark ever asks for, records or none): compiler-cache
		// entries go oldest first until the cache is at or under the
		// low-water mark (a wipe aims for zero), every entry past the
		// policy's trim age goes, and nothing younger than the safety floor
		// is ever touched — cmd/go's use stamp keeps an entry a running build
		// looked up within the last hour younger than that floor. mod/ and
		// gopath/ are left to the records.
		target := m.p.LowWater()
		trimTo := target
		aged := true
		switch {
		case trigger == "margin":
			// Free space alone is short: take exactly the bytes the margin
			// is short, oldest first, and stop there. Neither the low-water
			// mark nor the age trim applies, so a cache that is otherwise
			// within policy stays as warm as the margin allows.
			target = marginTarget(*r.Before.LogicalBytes, short)
			trimTo, aged = target, false
		case wipe:
			target, trimTo = 0, 0
		case *r.Before.LogicalBytes-r.Before.buildBytes > target:
			// What a trim can never take (mod/, chiefly) already holds the
			// cache above the low-water mark, so emptying build/ cannot reach
			// it. Chasing it anyway would evict every entry past the safety
			// floor on every pass; instead only the age trim runs (target =
			// the current size), and the report keeps the real target and
			// names the untrimmable bytes as the shortfall.
			trimTo = *r.Before.LogicalBytes
		}
		tr = m.trimBuild(time.Now(), *r.Before.LogicalBytes, trimTo, aged)
		r.TrimmedBuild, r.TrimmedBuildBytes = tr.n, tr.bytes
		removed = tr.n > 0
		// A pass that selected nothing and refused nothing changed nothing,
		// so it keeps the single walk (#2791).
		acted = tr.n > 0 || tr.err != nil
		if tr.err != nil {
			r.Failures = append(r.Failures, "trim build: "+tr.err.Error())
		}
		r.LowWater = &LowWaterTrim{Trigger: trigger, TargetBytes: target, MinAgeSeconds: int64(m.p.MinAge() / time.Second)}
	}
	if len(r.Failures) == 0 && whole && !dry {
		// Whole inactive roots only. Consumers are enrolled under this same lock;
		// no Go clean subprocess can race a build or module reader.
		acted = true
		for _, name := range []string{"build", "mod"} {
			if err := m.remove(name); err != nil {
				r.Failures = append(r.Failures, "remove "+name+": "+err.Error())
				break
			}
			removed = true
		}
	}
	if acted {
		var afterErrors []string
		r.After, afterErrors = m.measure()
		r.Failures = append(r.Failures, afterErrors...)
	} else {
		// Nothing was trimmed or removed, so a second full walk would only
		// re-read what the first just measured (assay#2791). The lock held
		// here is the reason that matters: it is held for the walk's length.
		r.After = r.Before
	}
	if removed && r.Before.LogicalBytes != nil && r.After.LogicalBytes != nil && *r.Before.LogicalBytes > *r.After.LogicalBytes {
		r.Reclaimed = *r.Before.LogicalBytes - *r.After.LogicalBytes
	}
	if r.LowWater != nil {
		r.LowWater.settle(r.After, tr)
	}
	// The outcome is decided by the final measurement alone, never by which
	// pass took it or by the consumer records it found (#8132): a wipe that
	// kept live consumers' data but left no pressure has measured a cache
	// within policy, and recording anything else makes admission refuse that
	// cache until a second, identical measurement replaces the record.
	if len(r.Failures) > 0 {
		r.Outcome = "could-not-check"
		r.Reason = m.partial("partial cache measurement or cleanup", r)
	} else if pressure(r.After, m.p) {
		r.Outcome = "storage-deferred"
		r.Reason = fmt.Sprintf("cache uses %d logical bytes (budget %d); filesystem has %d available bytes (floor %d); active consumers %d", *r.After.LogicalBytes, m.p.Budget, *r.After.AvailableBytes, m.p.Floor, len(r.SkippedActive))
	} else if r.After.LogicalBytes != nil && r.After.AvailableBytes != nil {
		if wipe && len(r.SkippedActive) > 0 {
			r.Reason = fmt.Sprintf("wipe kept module data and compiler-cache entries younger than the safety floor for %d active consumer record(s); the measurement after it is within policy", len(r.SkippedActive))
		}
		// Clean by measurement is not admissible by margin: say which.
		outside := *r.After.LogicalBytes - r.After.buildBytes
		r.LaunchShortfall = m.p.shortfall(*r.After.LogicalBytes, &outside, r.After.AvailableBytes)
	}
	return r
}

// Wipe is explicit disposal, independent of the configured pressure threshold.
// The same custody lock excludes enrollment and protects live consumers.
func Wipe(p Policy, dry bool) (Report, error) {
	m, err := open(p, false)
	if err != nil {
		return Report{Schema: schema, Policy: p, Outcome: "could-not-check", Reason: err.Error(), DryRun: dry}, err
	}
	defer m.close()
	return finish(m, m.checkMode(dry, true))
}

// trimBuild is the low-water trim. It selects what cmd/go's own trimSubdir
// selects: names ending "-a" (action) or "-d" (output) inside the 256
// two-hex-digit subdirectories of build/. A "-d" output is a regular file,
// or, for the executables `go run` and `go tool` cache, a directory; cmd/go
// removes an aged one of either shape, and so does this. Nothing else under
// build/ (README, trim.txt, a foreign file) and nothing outside it is ever
// selected.
//
// Order and stop: every selected entry is listed with its mtime first, then
// removed OLDEST FIRST while the running estimate (est, the pass's measured
// logical size less what this trim has removed) is above target — and, past
// the target, while the entry is still older than the policy's trim age, so
// everything the age trim always took still goes. The trim stops at the
// first entry younger than the safety floor (MinAge): sorted oldest first,
// everything after it is younger too. Stopping there above target is a
// SHORTFALL, reported by the caller, never a reason to dig further. The
// floor is re-checked against each entry's mtime at removal, so an entry a
// build touched after the listing is never removed.
//
// It is safe while consumers hold records because:
//   - cmd/go refreshes an entry's mtime when it looks up one stamped more than
//     an hour ago, so an entry a running build looked up is at most about an
//     hour old, and the floor is always above an hour;
//   - an entry missing at lookup is a cache miss that cmd/go rebuilds.
//
// Module directories have neither property (no use stamp, no refetch mid
// build), so mod/ is never trimmed.
//
// Custody: every directory and entry passes checkEntry, the discipline
// measurement uses. A directory entry is walked in full before anything in it
// is removed, and any foreign, linked, cross-device or other-writable member
// refuses the WHOLE directory. A refused entry is skipped, never followed,
// and the trim continues with the next one: each entry's verdict is its own,
// so skipping one cannot widen what another removal touches. Every refusal is
// returned in the error, so the pass still reports could-not-check. Removal
// goes through the verified root: Remove for a file (never follows a final
// symlink) and removeTree, the inactive-cleanup path, for a directory.
// With aged false the age trim is off: the trim stops as soon as the
// estimate reaches target, whatever the entries' age.
func (m *manager) trimBuild(now time.Time, est, target int64, aged bool) trimResult {
	const dir = "build"
	st, err := m.r.Lstat(dir)
	if os.IsNotExist(err) {
		return trimResult{}
	}
	if err != nil {
		return trimResult{err: err}
	}
	if err = checkEntry(st, m.dev); err != nil || !st.IsDir() {
		return trimResult{err: fmt.Errorf("invalid compiler cache directory")}
	}
	var cands []trimCandidate
	var refused []error
	for i := 0; i < 256; i++ {
		sub := fmt.Sprintf("%s/%02x", dir, i)
		names, err := m.subdirNames(sub)
		if err != nil {
			refused = append(refused, err)
			continue
		}
		for _, name := range names {
			if !strings.HasSuffix(name, "-a") && !strings.HasSuffix(name, "-d") {
				continue
			}
			// The listing reads only the entry's own mtime (Lstat never
			// follows it); custody is judged where it matters, at removal.
			fi, err := m.r.Lstat(sub + "/" + name)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				refused = append(refused, err)
				continue
			}
			if len(cands) >= m.inventoryLimit() {
				return trimResult{err: fmt.Errorf("%w: more than %d entries", deskkit.ErrScanLimit, m.inventoryLimit())}
			}
			cands = append(cands, trimCandidate{path: sub + "/" + name, mtime: fi.ModTime()})
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		if !cands[i].mtime.Equal(cands[j].mtime) {
			return cands[i].mtime.Before(cands[j].mtime)
		}
		return cands[i].path < cands[j].path
	})
	afterTrimListing()
	floorCut := now.Add(-m.p.MinAge())
	ageCut := now.Add(-m.p.BuildAge())
	var res trimResult
	for _, c := range cands {
		if !c.mtime.Before(floorCut) {
			res.floor = est > target
			break
		}
		if est <= target && (!aged || !c.mtime.Before(ageCut)) {
			break
		}
		size, removed, err := m.trimEntry(c.path, floorCut)
		if err != nil {
			refused = append(refused, err)
			continue
		}
		if removed {
			res.n++
			res.bytes += size
			est -= size
		}
	}
	res.err = errors.Join(refused...)
	return res
}

// afterTrimListing is the test seam between the trim's listing and its
// removals: the window in which a running build can refresh an entry the
// listing saw as old. Production code never sets it.
var afterTrimListing = func() {}

// trimCandidate is one selected compiler-cache entry as the listing saw it.
type trimCandidate struct {
	path  string
	mtime time.Time
}

// trimResult is what one trimBuild pass did: entries and logical bytes
// removed, whether it stopped at the safety floor while still above its
// target, and every refusal joined.
type trimResult struct {
	n     int
	bytes int64
	floor bool
	err   error
}

// highWater reports a measured size above the policy's high-water mark.
func highWater(v Measurement, p Policy) bool {
	return v.LogicalBytes != nil && *v.LogicalBytes > p.HighWater()
}

// marginShort is how far measured free space sits below the free-space margin
// a bounded launch requires (the floor plus a quarter of the budget, the
// margin precheck refuses on), or zero when it does not, when free space or
// size is unknown, or when the configured floor makes the margin unsatisfiable.
func (p Policy) marginShort(v Measurement) uint64 {
	if v.LogicalBytes == nil {
		return 0
	}
	return p.freeShort(v.AvailableBytes)
}

// freeShort is marginShort for free space alone, whatever is known of the size.
func (p Policy) freeShort(free *uint64) uint64 {
	need := p.freeNeed()
	if free == nil || need < p.Floor || *free >= need {
		return 0
	}
	return need - *free
}

// marginTarget is the logical size a trim must reach to take short bytes off
// a cache of size bytes, or size itself when nothing is short.
func marginTarget(size int64, short uint64) int64 {
	if short == 0 || size <= 0 {
		return max(size, 0)
	}
	if short >= uint64(size) {
		return 0
	}
	return size - int64(short)
}

// settle records, from the pass's final measurement, whether the trim reached
// its target and, when it did not, by how much and why.
func (lw *LowWaterTrim) settle(after Measurement, tr trimResult) {
	if after.LogicalBytes == nil {
		lw.Reason = "the cache could not be re-measured after the trim; inspect failures"
		return
	}
	if *after.LogicalBytes <= lw.TargetBytes {
		lw.Reached = true
		return
	}
	lw.ShortfallBytes = *after.LogicalBytes - lw.TargetBytes
	switch {
	case tr.floor:
		lw.Reason = fmt.Sprintf("every compiler-cache entry left is younger than the %s safety floor", time.Duration(lw.MinAgeSeconds)*time.Second)
	case tr.err != nil:
		lw.Reason = "refused compiler-cache entries were skipped; inspect failures"
	default:
		lw.Reason = "what remains is not trimmable: module cache or files that are not compiler-cache entries"
	}
}

// subdirNames lists one verified build/<xx> subdirectory; a missing one is empty.
func (m *manager) subdirNames(sub string) ([]string, error) {
	st, err := m.r.Lstat(sub)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err = checkEntry(st, m.dev); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("invalid compiler cache subdirectory %s", sub)
	}
	f, err := m.r.OpenFile(sub, os.O_RDONLY|noFollow, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := deskkit.ReadDirBounded(f, m.inventoryLimit())
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names, nil
}

// trimEntry removes one selected entry if it is older than cutoff, returning
// the logical bytes it held. A concurrent removal (cmd/go's own trim) is not
// an error.
func (m *manager) trimEntry(path string, cutoff time.Time) (int64, bool, error) {
	st, err := m.r.Lstat(path)
	if os.IsNotExist(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if err = checkEntry(st, m.dev); err != nil || (!st.Mode().IsRegular() && !st.IsDir()) {
		return 0, false, fmt.Errorf("invalid compiler cache entry %s", path)
	}
	if !st.ModTime().Before(cutoff) {
		return 0, false, nil
	}
	if st.IsDir() {
		size, _, err := m.verifiedTreeSize(path)
		if m.vanished(path, err) {
			return 0, false, nil
		}
		if err != nil {
			return 0, false, fmt.Errorf("refused compiler cache directory %s: %w", path, err)
		}
		if err = m.removeTree(path); err != nil {
			if m.vanished(path, err) {
				return 0, false, nil
			}
			return 0, false, err
		}
		return size, true, nil
	}
	if err = m.r.Remove(path); err != nil {
		if os.IsNotExist(err) {
			return 0, false, nil
		}
		return 0, false, err
	}
	return st.Size(), true, nil
}

// vanished reports whether err means that path, a directory this pass listed,
// was removed by its owner while the pass handled it: err is "no such file" and
// path itself is gone now. A member missing from a directory still there, and
// every other error, stays a refusal.
func (m *manager) vanished(path string, err error) bool {
	if !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	_, err = m.r.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// beforeTreeWalk is the test seam between a listed directory's own stat and the
// walk of its members: the window in which its owner can remove it. Production
// code never sets it.
var beforeTreeWalk = func(string) {}

// verifiedTreeSize walks a directory entry through the verified root, applying
// checkEntry to every member, and sums its regular files. It also returns the
// latest modification time of the entry or any member. Any violation refuses
// the whole directory before a byte of it is removed.
func (m *manager) verifiedTreeSize(name string) (int64, time.Time, error) {
	beforeTreeWalk(name)
	var total int64
	var newest time.Time
	err := deskkit.BoundedWalkDir(m.r.FS(), name, m.inventoryLimit(), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		st, err := m.r.Lstat(path)
		if err != nil {
			return err
		}
		if err = checkEntry(st, m.dev); err != nil {
			return err
		}
		if st.ModTime().After(newest) {
			newest = st.ModTime()
		}
		if st.Mode().IsRegular() {
			total += st.Size()
		}
		return nil
	})
	return total, newest, err
}

// Go module directories are read-only. Open each verified directory and chmod
// that descriptor, never a path-following chmod. Root prevents symlink escape;
// checkEntry refuses cross-device, foreign and linked material before deletion.
func (m *manager) removeTree(name string) error {
	if _, err := m.r.Lstat(name); os.IsNotExist(err) {
		return nil
	}
	err := deskkit.BoundedWalkDir(m.r.FS(), name, m.inventoryLimit(), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		st, err := m.r.Lstat(path)
		if err != nil {
			return err
		}
		if err = checkEntry(st, m.dev); err != nil {
			return err
		}
		if st.IsDir() {
			f, err := m.r.OpenFile(path, os.O_RDONLY|noFollow, 0)
			if err != nil {
				return err
			}
			err = f.Chmod(st.Mode().Perm() | 0700)
			return errors.Join(err, f.Close())
		}
		return nil
	})
	if err != nil {
		return err
	}
	return m.r.RemoveAll(name)
}

func (m *manager) record(r Report) error {
	// Reports are bounded to the most recent two passes: disk control must not
	// introduce an unbounded measurement log. Rename makes each JSON complete.
	// Each report is bounded in size too, to what its readers accept.
	b, err := json.MarshalIndent(r.bounded(), "", "  ")
	if err != nil {
		return err
	}
	if size := len(b) + 1; size > reportLimit {
		return fmt.Errorf("cache report is %d bytes, over the %d its readers accept; the previous report is kept", size, reportLimit)
	}
	if err = m.r.Rename("report.json", "previous.json"); err != nil && !os.IsNotExist(err) {
		return err
	}
	return m.writeMeta("report.json", append(b, '\n'))
}

// writeMeta is the existing bounded atomic metadata writer, shared by full
// reports and the enrollment invalidation token. It never measures payloads.
func (m *manager) writeMeta(target string, b []byte) error {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return err
	}
	name := "report-" + hex.EncodeToString(id) + ".tmp"
	f, err := m.r.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY|noFollow, 0600)
	if err != nil {
		return err
	}
	defer m.r.Remove(name)
	_, err = f.Write(b)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	return m.r.Rename(name, target)
}
func (m *manager) enrollmentEpoch() (string, error) {
	b, err := readMetaBounded(m.r, m.dev, "enrollment", 128)
	if os.IsNotExist(err) {
		return "", nil
	}
	return string(b), err
}

func finish(m *manager, r Report) (Report, error) {
	if !r.DryRun && m.lock != nil {
		if err := m.record(r); err != nil {
			r.Outcome = "could-not-check"
			r.Reason = "could not persist storage measurement"
			r.Failures = append(r.Failures, err.Error())
		}
	}
	if r.Outcome != "checked-clean" {
		return r, &Deferred{r}
	}
	return r, nil
}

// Check measures and, unless dry, reclaims only under storage pressure. A dry
// run does not initialize a root or write a report (missing roots are unknown).
func Check(p Policy, dry bool) (Report, error) {
	m, err := open(p, !dry)
	if err != nil {
		now := time.Now().UTC()
		r := Report{Schema: schema, Policy: p, DryRun: dry, Outcome: "could-not-check", Reason: err.Error(), Failures: []string{err.Error()}, Before: Measurement{At: now}, After: Measurement{At: now}}
		return r, &Deferred{r}
	}
	defer m.close()
	return finish(m, m.check(dry))
}

// recordedPolicy re-reads the root's recorded policy through the verified
// root, under the root's lock, bound to the marker's trust domain and to this
// root's path. It is the under-lock half of CheckRecorded.
func (m *manager) recordedPolicy() (*Policy, error) {
	b, err := readMetaBounded(m.r, m.dev, "report.json", reportLimit)
	if err != nil {
		return nil, fmt.Errorf("no recorded policy readable under the root's lock: %v", err)
	}
	var rep Report
	if err := json.Unmarshal(b, &rep); err != nil || rep.Schema != schema {
		return nil, fmt.Errorf("cache report is not parseable or not in this schema")
	}
	p := rep.Policy
	if p.Domain != m.p.Domain {
		return nil, fmt.Errorf("recorded policy's trust domain does not match the root's ownership marker")
	}
	root, rerr := filepath.EvalSymlinks(m.p.Root)
	recorded, perr := filepath.EvalSymlinks(p.Root)
	if rerr != nil || perr != nil || filepath.Clean(root) != filepath.Clean(recorded) {
		return nil, fmt.Errorf("recorded policy names a different cache root")
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

// betweenLockAndReread is the test seam CheckRecorded calls between taking
// the root's lock and re-reading the recorded policy. See
// TestCheckRecordedInterleave.
var betweenLockAndReread = func() {}

// CheckRecorded is Check for a caller that DISCOVERED the root (a sweep
// walking a cells root) rather than resolved it from a cell's environment.
// The policy enforced is the one the root itself last recorded, re-read under
// the root's own lock in the same transaction as the check.
//
// Why the re-read is not optional: a caller that reads report.json first and
// checks second enforces a snapshot, and record() then writes the ENFORCED
// policy back — so a launch that recorded a new budget between the two reads
// is silently overwritten with the old one, and every later pass restores it
// again. Reading and enforcing in one transaction keeps the convergence the
// report provides: the newest recorded policy is the one applied, and the one
// written back.
//
// The root is never created: a sweep initializes nothing. A dry run still
// writes no report.
func CheckRecorded(root string, dry bool) (Report, error) {
	advisory, err := LoadMarkedPolicy(root)
	if err == nil && advisory == nil {
		err = fmt.Errorf("no marked cache root at %s", root)
	}
	if err != nil {
		now := time.Now().UTC()
		r := Report{Schema: schema, DryRun: dry, Outcome: "could-not-check", Reason: err.Error(), Failures: []string{err.Error()}, Before: Measurement{At: now}, After: Measurement{At: now}}
		return r, &Deferred{r}
	}
	m, err := open(*advisory, false)
	if err != nil {
		now := time.Now().UTC()
		r := Report{Schema: schema, Policy: *advisory, DryRun: dry, Outcome: "could-not-check", Reason: err.Error(), Failures: []string{err.Error()}, Before: Measurement{At: now}, After: Measurement{At: now}}
		return r, &Deferred{r}
	}
	defer m.close()
	// betweenLockAndReread is a test seam between the lock acquisition and the
	// under-lock policy re-read — the only window in which a launch can record
	// a newer policy that a stale enforcement would then write back over.
	// Production code never sets it.
	betweenLockAndReread()
	fresh, err := m.recordedPolicy()
	if err != nil {
		now := time.Now().UTC()
		r := Report{Schema: schema, Policy: *advisory, Filesystem: filesystemName(m.dev), DryRun: dry, Outcome: "could-not-check", Reason: err.Error(), Failures: []string{err.Error()}, Before: Measurement{At: now}, After: Measurement{At: now}}
		return r, &Deferred{r}
	}
	m.p = *fresh
	m.refreshPolicy = true
	return finish(m, m.check(dry))
}

// Lease is durable custody, even if the supervisor crashes: while any live
// record is held, mod/ and gopath/ are never reclaimed and no root is removed
// whole; only compiler-cache entries older than the policy's trim age may be
// trimmed under pressure (trimBuild). No PID or age is accepted as proof that
// consumers exited.
//
// The record file carries an exclusive holder lock (flock) taken before its
// content is written. The supervisor keeps it open for the consumer's whole
// lifetime and hands it to the child (Inherit) without close-on-exec, so the
// child, its exec chain and plain fork/exec descendants that keep the
// descriptor share it. The kernel drops the lock only when the last
// descriptor sharing it is closed, or when any holder unlocks it (they share
// one open file description).
//
// A descendant a runtime spawns with only stdio (Python subprocess, Node/Bun
// child_process) or one that closes the descriptor does not hold the lock, so
// the record also names the child's process group (process.Starter): the
// runner starts the child as the leader of a new group, and every descendant
// stays in it unless it moves itself to another group or session. A record
// is stale only when its lock can be taken AND that group has no process
// left (liveRecords).
type Lease struct {
	policy Policy
	record string
	stale  string
	holder *os.File
	// held is the holder lock as deskkit.AcquireHeld took it, and root the
	// lease's own handle on the cache root, which its Release needs after
	// the enrolling manager has closed.
	held *deskkit.HeldLock
	root *os.Root
	// size is the record's length: Starting and Started append at it with
	// positioned writes, never at the descriptor's offset, which the child
	// tree shares.
	size int64
}

// recordLockName is the lock name a consumer record's holder lock carries in
// its owner record and in any busy-lock report.
const recordLockName = "cell Go cache consumer record"

// holderSidecar reports whether name is the owner record deskkit.AcquireHeld
// writes beside a consumer record it locks: "<record>.holder", or that file's
// in-flight "<record>.holder.<pid>.tmp". It is diagnostic evidence about who
// took the lock, never a consumer record, so the record listing skips it.
func holderSidecar(name string) bool {
	rec, rest, ok := strings.Cut(name, ".holder")
	if !ok || !recordName(rec) {
		return false
	}
	if rest == "" {
		return true
	}
	pid, ok := strings.CutSuffix(strings.TrimPrefix(rest, "."), ".tmp")
	if !ok || pid == "" || !strings.HasPrefix(rest, ".") {
		return false
	}
	for _, c := range pid {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// recordName reports whether name is one Acquire gives a consumer record:
// "active-" and 32 lower-case hex digits.
func recordName(name string) bool {
	id, ok := strings.CutPrefix(name, "active-")
	if !ok || len(id) != 32 {
		return false
	}
	for _, c := range id {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// recordMarker is the second line of a record whose file carries a holder
// lock. A record without it (written before the lock existed) has no lock a
// sweep could read, so it is never proved stale: it stays pinned until
// `recover --confirm-stopped`.
const recordMarker = "holder-lock-v1"

// recordStarting is the third line of a marked record, appended before the
// child starts; recordGroup prefixes the fourth, appended once it has: the
// child's process group. A record that says starting but names no group
// (the supervisor stopped in between) is never proved stale: a child may
// have started, in a group no record names.
const (
	recordStarting = "starting"
	recordGroup    = "group "
)

// recordLimit bounds a record read: a timestamp, the marker, the starting
// line and the group line.
const recordLimit = 128

// record is a parsed consumer record. group is 0 until the child's process
// group is recorded.
type record struct {
	at       time.Time
	marked   bool
	starting bool
	group    int
}

// parseRecord reads a consumer record. A timestamp-only record is a legacy
// one. A record past its marker must end in a newline, so a read that races
// the group line's append fails here instead of naming a cut-off group.
func parseRecord(b []byte) (record, error) {
	bad := fmt.Errorf("unreadable consumer record")
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	at, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(lines[0]))
	if err != nil || len(lines) > 4 || (len(lines) > 2 && !strings.HasSuffix(string(b), "\n")) {
		return record{}, bad
	}
	r := record{at: at, marked: len(lines) > 1, starting: len(lines) > 2}
	if (r.marked && lines[1] != recordMarker) || (r.starting && lines[2] != recordStarting) {
		return record{}, bad
	}
	if len(lines) == 4 {
		g, ok := strings.CutPrefix(lines[3], recordGroup)
		n, err := strconv.Atoi(g)
		if !ok || err != nil || n <= 1 || strconv.Itoa(n) != g {
			return record{}, bad
		}
		r.group = n
	}
	return r, nil
}

// Starting records, before the child starts, that a child may be about to
// (see process.Starter). From here until Started names its group, a crashed
// supervisor leaves a record pinned until recovery.
func (l *Lease) Starting() error { return l.appendLine(recordStarting) }

// Started records the started child's pid, which is its process group.
func (l *Lease) Started(pid int) error {
	if pid <= 1 {
		return fmt.Errorf("invalid child pid %d", pid)
	}
	return l.appendLine(recordGroup + strconv.Itoa(pid))
}

func (l *Lease) appendLine(line string) error {
	if l == nil {
		return nil
	}
	if l.holder == nil {
		return fmt.Errorf("cache lease already finished")
	}
	n, err := l.holder.WriteAt([]byte(line+"\n"), l.size)
	l.size += int64(n)
	return errors.Join(err, l.holder.Sync())
}

// Inherit is the holder lock the supervised child inherits (see
// process.Inheritor). Nil once the lease has finished, and for a nil lease.
func (l *Lease) Inherit() []*os.File {
	if l == nil || l.holder == nil {
		return nil
	}
	return []*os.File{l.holder}
}

// retained keeps the holder lock of every lease whose finish was not proven
// clean open until this supervisor exits. Without it the file's finalizer
// could close it at the next collection and unpin a record while this
// process, still the supervisor, has not proved its tree stopped.
var retained struct {
	sync.Mutex
	files []*os.File
}

func (l *Lease) retain() {
	if l == nil || l.holder == nil {
		return
	}
	retained.Lock()
	retained.files = append(retained.files, l.holder)
	retained.Unlock()
	l.holder, l.held = nil, nil
	if l.root != nil {
		_ = l.root.Close()
		l.root = nil
	}
}

// release closes the supervisor's share of the holder lock once its record
// is gone.
func (l *Lease) release() error {
	if l.holder == nil {
		return nil
	}
	err := l.held.Release()
	if l.root != nil {
		err = errors.Join(err, l.root.Close())
	}
	l.holder, l.held, l.root = nil, nil, nil
	return err
}

// Stale is the enrollment's stale-measurement report, or "" when the
// measurement it admitted on was fresh (or the cache is disabled). Enrollment
// admits on a measurement whose only defect is age; this says so, with the
// age, so the launch owner can tell the operator.
func (l *Lease) Stale() string {
	if l == nil {
		return ""
	}
	return l.stale
}

func Acquire(env []string) (*Lease, error) {
	p, err := FromEnv(env)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, nil
	}
	for _, want := range p.Env() {
		key, _, _ := strings.Cut(want, "=")
		count := 0
		for _, kv := range env {
			k, _, _ := strings.Cut(kv, "=")
			if k == key {
				count++
				if kv != want {
					return nil, fmt.Errorf("cache environment differs from policy: %s", key)
				}
			}
		}
		if count != 1 {
			return nil, fmt.Errorf("cache environment needs exactly one %s", key)
		}
	}
	m, err := openWithWait(*p, true, admissionWait)
	if err != nil {
		return nil, err
	}
	defer m.close()
	admitted, err := m.launchCheck()
	if err != nil {
		return nil, err
	}
	stale := ""
	if admitted.Admission == "precheck-stale" {
		stale = admitted.Reason
	}
	for _, name := range p.consumerDirs() {
		if err = m.r.MkdirAll(name, 0700); err != nil {
			return nil, err
		}
		st, err := m.r.Lstat(name)
		if err != nil {
			return nil, err
		}
		if err = checkEntry(st, m.dev); err != nil || !st.IsDir() {
			return nil, fmt.Errorf("invalid cache directory %s", name)
		}
	}
	id := make([]byte, 16)
	if _, err = rand.Read(id); err != nil {
		return nil, err
	}
	name := "active-" + hex.EncodeToString(id)
	// The lease's own handle on the validated root outlives this manager.
	lr, err := m.r.OpenRoot(".")
	if err != nil {
		return nil, err
	}
	f, err := lr.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR|noFollow, 0600)
	if err != nil {
		return nil, errors.Join(err, lr.Close())
	}
	// The lock is taken before the marker is written, so a record that
	// carries the marker always had a holder. A crash before the write leaves
	// a record no sweep can prove stale. A fresh record cannot be busy; if it
	// ever is, AcquireHeld names the lock and its holder.
	held, err := deskkit.AcquireHeld(lr, name, f, deskkit.LockSpec{Name: recordLockName})
	if err != nil {
		return nil, errors.Join(err, lr.Remove(name), lr.Close())
	}
	l := &Lease{policy: *p, record: name, stale: stale, holder: f, held: held, root: lr}
	n, err := f.WriteString(time.Now().UTC().Format(time.RFC3339Nano) + "\n" + recordMarker + "\n")
	l.size = int64(n)
	if err = errors.Join(err, f.Sync()); err != nil {
		return nil, errors.Join(err, l.release())
	}
	// A new enrollment invalidates an in-flight inventory even if the child
	// exits and releases its active record before that inventory reacquires.
	if err = m.writeMeta("enrollment", []byte(name)); err != nil {
		return nil, errors.Join(err, l.release())
	}
	return l, nil
}

// Finish releases only after the process supervisor proves its entire child
// tree has stopped. Uncertain completion deliberately retains the record, and
// this supervisor's share of its holder lock until the supervisor exits; the
// record becomes stale only after that, once no descendant still holds the
// lock (each exited or closed it, or one unlocked it) and no process is left
// in the child's process group.
func (l *Lease) Finish(clean bool) error {
	if l == nil || !clean {
		l.retain()
		return nil
	}
	m, err := open(l.policy, false)
	if err != nil {
		l.retain()
		return err
	}
	defer m.close()
	if err = m.r.Remove(l.record); err != nil {
		l.retain()
		return err
	}
	return l.release()
}

// Recover requires an operator's external proof that ALL cache consumers have
// stopped. It never kills a task. It clears crash custody, not cache contents.
func Recover(p Policy, confirmed bool) error {
	if !confirmed {
		return fmt.Errorf("cache recovery requires --confirm-stopped after checking all consumers")
	}
	m, err := open(p, false)
	if err != nil {
		return err
	}
	defer m.close()
	active, err := m.active()
	if err != nil {
		return err
	}
	for _, name := range active {
		if err = m.r.Remove(name); err != nil {
			return err
		}
		// The record's lock owner record, if a holder ever took it.
		if err = m.r.Remove(name + ".holder"); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// liveRecords is the one way a deletion path reads the consumer records. It
// returns the records that still protect the cache and the ones it proved
// stale; unless dry, each stale record is removed while its lock is held.
// A record is stale ONLY when it carries the holder-lock marker, the process
// group it names (if any) has no process left, and its holder lock can be
// taken, which means no process still holds it. A descendant that both
// dropped the lock and left the child's process group is not seen (see
// Lease). A timestamp-only (legacy) or unreadable record is live, and so is
// one that says starting but names no group: nothing proves its consumer
// gone. Age is never read, and a pid only as the group the record names. A
// probe that fails for any reason other than a busy lock or a live group
// fails the whole read.
func (m *manager) liveRecords(dry bool) (live, swept []string, err error) {
	names, err := m.active()
	if err != nil {
		return nil, nil, err
	}
	for _, name := range names {
		stale, err := m.sweepRecord(name, dry)
		if err != nil {
			return nil, nil, fmt.Errorf("consumer record %s: %w", name, err)
		}
		if stale {
			swept = append(swept, name)
		} else {
			live = append(live, name)
		}
	}
	return live, swept, nil
}

// sweepRecord probes one record's process group and holder lock under the
// cache lock (which excludes enrollment, Finish and Recover) and, when it is
// stale and the pass is not dry, removes it before the probe's lock is let
// go. The group is probed first and the lock second: a descendant that keeps
// the lock is seen by the lock probe even if it has left the group.
//
// The probe is deskkit.AcquireHeld in Probe mode: a busy lock comes back at
// once as ErrLockBusy, which is read here as "live", never shown as an error.
// A lock taken is held, with its owner record, until the record is gone.
func (m *manager) sweepRecord(name string, dry bool) (bool, error) {
	f, err := m.r.OpenFile(name, os.O_RDONLY|noFollow|noBlock, 0)
	if err != nil {
		return false, err
	}
	r, ok, err := m.probeable(f, name)
	if err != nil || !ok {
		return false, errors.Join(err, f.Close())
	}
	if r.group != 0 {
		empty, err := groupEmpty(r.group)
		if err != nil {
			return false, errors.Join(fmt.Errorf("probe process group %d: %w", r.group, err), f.Close())
		}
		if !empty {
			return false, f.Close()
		}
	}
	// AcquireHeld owns f from here: it closes it on every failure.
	held, err := deskkit.AcquireHeld(m.r, name, f, deskkit.LockSpec{Name: recordLockName, Probe: true})
	switch {
	case errors.Is(err, deskkit.ErrLockBusy):
		return false, nil
	case err != nil:
		return false, err
	}
	if !dry {
		if err = m.r.Remove(name); err != nil {
			return false, errors.Join(err, held.Release())
		}
	}
	return true, held.Release()
}

// probeable checks that f is still the regular record name points to, reads
// it, and reports whether it can be probed at all: it carries the
// holder-lock marker and, if it says starting, names the child's group. Any
// other record (legacy, unreadable, or started without a group) is never
// probed: it is live.
func (m *manager) probeable(f *os.File, name string) (record, bool, error) {
	st, err := f.Stat()
	if err == nil {
		err = checkEntry(st, m.dev)
	}
	if err != nil {
		return record{}, false, fmt.Errorf("invalid active cache record: %w", err)
	}
	if !st.Mode().IsRegular() {
		return record{}, false, fmt.Errorf("invalid active cache record")
	}
	if cur, err := m.r.Lstat(name); err != nil || !os.SameFile(st, cur) {
		return record{}, false, fmt.Errorf("active cache record changed during the probe")
	}
	b, err := io.ReadAll(io.LimitReader(f, recordLimit+1))
	if err != nil {
		return record{}, false, err
	}
	r, perr := parseRecord(b)
	if perr != nil || len(b) > recordLimit || !r.marked || (r.starting && r.group == 0) {
		return record{}, false, nil
	}
	return r, true, nil
}

// Paths are diagnostic only, never an invitation to adopt host cache locations.
func (p Policy) ReportPath() string { return filepath.Join(p.Root, "report.json") }

func (m *manager) inventoryLimit() int {
	if m.scanLimit > 0 {
		return m.scanLimit
	}
	return deskkit.MaintenanceEntriesMax
}
