package cellcache

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// tmpDir is the managed GOTMPDIR, beside build/, mod/ and gopath/.
const tmpDir = "tmp"

// goBuildPrefix is the name cmd/go gives each build's work directory
// (os.MkdirTemp(GOTMPDIR, "go-build")). Every other entry is counted in
// TmpOther and must also pass the change-time test in idleWorkDir.
const goBuildPrefix = "go-build"

// consumerDirs are the directories a consumer's environment names and
// enrollment creates: tmp/ only for a policy that exports GOTMPDIR, since
// cmd/go refuses a GOTMPDIR that does not exist.
func (p Policy) consumerDirs() []string {
	if p.GoTmp {
		return []string{"build", "mod", "gopath", tmpDir}
	}
	return []string{"build", "mod", "gopath"}
}

// TmpSweep is what one GOTMPDIR sweep did. Removed names the work
// directories removed (a dry run: those it would remove) and RemovedBytes
// their logical size. Kept counts the go-build directories left in place.
// Held names each one of those that is past the build trim age and is kept
// only because a live consumer record predates it, with the record that holds
// it: a standing window holds every work directory created after it enrolled,
// whoever created it, so the bound is the oldest live record's lifetime and
// the report says so. HeldCount and HeldBytes total them: the recorded report
// keeps only the first few of each list (see Report.bounded). Reason is set
// when the sweep could not run, refused a directory or stopped early: it is
// could-not-check for what it names, never a clean result. Unreached counts the
// entries a pass that stopped early did not look at, Condemned the directories
// set aside for removal that are still there, and Finished those that an earlier
// pass had set aside and this one removed; their size is not known.
type TmpSweep struct {
	Removed      []string `json:"removed,omitempty"`
	RemovedBytes int64    `json:"removed_bytes"`
	Kept         int      `json:"kept"`
	Held         []string `json:"held,omitempty"`
	HeldCount    int      `json:"held_count"`
	HeldBytes    int64    `json:"held_bytes"`
	Unreached    int      `json:"unreached,omitempty"`
	Condemned    int      `json:"condemned,omitempty"`
	Finished     int      `json:"finished,omitempty"`
	Reason       string   `json:"reason,omitempty"`
	Other        TmpOther `json:"other"`
}

// TmpOther is what the sweep did with the entries under tmp/ that are not
// go-build directories: the temporary directories go test creates there
// (testing.TB.TempDir), left behind when a test binary is killed. There can be
// hundreds, and the recorded report must stay under its readers' size bound, so
// they are counted, never named. Kept includes Held (past the trim age, kept
// for a live consumer record) and Refused (a custody check failed; TmpSweep's
// Reason names the first).
type TmpOther struct {
	Removed      int   `json:"removed"`
	RemovedBytes int64 `json:"removed_bytes"`
	Kept         int   `json:"kept"`
	Held         int   `json:"held"`
	HeldBytes    int64 `json:"held_bytes"`
	Refused      int   `json:"refused"`
}

// condemnedPrefix names a directory the sweep has set aside for removal: its
// proof was made under custody, and only the removal is left to do.
const condemnedPrefix = "cellcache-removing-"

// tmpSweepFor bounds one pass over tmp/, checked between directories, and
// tmpBatchFor how long a directory found removable waits until the pass goes for
// the lock. That too is checked between directories, so the walk of the next one
// can add to it, and so can the wait for the lock (LockWait at most).
// Package variables only as test seams.
var (
	tmpSweepFor = 30 * time.Second
	tmpBatchFor = time.Second
)

// sweepTmp removes the directories under tmp/ that no live consumer can hold.
// It is called with the root's custody lock held and gives it up: walking and
// removing leftovers takes as long as there are leftovers, and every launch
// needs the lock. Only the decision is made under it (condemn): the lock is the
// one every consumer enrolls under, so the set of active records read there
// cannot change while it decides.
//
// Liveness, proved rather than guessed. cmd/go creates a build's work
// directory after its consumer enrolled (enrollment is the last step before a
// supervised child starts), and a directory's modification time is never
// earlier than its creation. So a work directory whose own modification time
// is before the EARLIEST active record's enrollment (less AdmitMtimeSlack)
// was created before every live consumer existed: none of them can hold it.
// No PID or age is taken as proof a consumer exited — the records are the
// only liveness signal, exactly as for mod/ and gopath/.
//
// A test can set its temporary directory's modification time back, so for a
// directory cmd/go did not name the proof uses the inode change time as well,
// which no caller can set.
//
// On top of that proof, a directory is removed only when nothing in it — the
// directory and every member, walked through the verified root — changed
// within the policy's build trim age. That covers a GOTMPDIR user the records
// cannot see (a shell that copied the variables), and keeps a live build's
// directory well clear of the cut. wipe, which the caller sets only when no
// consumer is live, waives the age, as a wipe does for build/ and mod/, and
// never the proof.
//
// A condemned directory is renamed under the lock, so a consumer that enrolls
// afterwards cannot meet it under its old name, half removed or whole; it is
// removed after the lock is let go. One left behind by a killed pass keeps its
// condemned name and the next pass finishes it.
//
// Custody is the trim's: every member must pass checkEntry before anything is
// removed, a bad member refuses that one directory (named in Reason), and
// removal goes through removeTree. A directory its owner removes during the
// pass is neither kept nor refused (vanished). A refusal never fails the pass: tmp/ is
// outside the byte budget and must not hold admission hostage.
//
// A directory that is held or refused is walked again on every pass, so a pass
// has a time limit and takes the directories in random order: whatever stays
// cannot keep a later pass from the rest. With wipe there is no limit.
//
// stale names records that a dry pass found stale and left: a live pass removes
// them first, so they hold nothing here either.
func (m *manager) sweepTmp(now time.Time, dry, wipe bool, stale ...string) *TmpSweep {
	if !m.p.GoTmp {
		return nil
	}
	if m.lock == nil {
		return &TmpSweep{Reason: "could-not-check: cache custody unavailable"}
	}
	st, err := m.r.Lstat(tmpDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return &TmpSweep{Reason: "could-not-check: " + err.Error()}
	}
	if err = checkEntry(st, m.dev); err != nil || !st.IsDir() {
		return &TmpSweep{Reason: "could-not-check: invalid managed GOTMPDIR"}
	}
	s := &tmpSweeper{m: m, dry: dry, res: &TmpSweep{}, ageCut: now.Add(-m.p.BuildAge())}
	if wipe {
		s.ageCut = now
	}
	if s.cut, s.holder, err = m.tmpCut(s.ageCut, stale...); err != nil {
		return &TmpSweep{Reason: "could-not-check: consumer records: " + err.Error()}
	}
	names, err := m.subdirNames(tmpDir)
	if err != nil {
		return &TmpSweep{Reason: "could-not-check: " + err.Error()}
	}
	m.dropCustody()
	rand.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
	s.run(names, wipe)
	return s.res
}

// tmpSweeper is one pass of sweepTmp after it gave up custody.
type tmpSweeper struct {
	m       *manager
	dry     bool
	res     *TmpSweep
	ageCut  time.Time
	cut     time.Time
	holder  string
	batch   []idleDir
	refused []string
	stopped string
}

func (s *tmpSweeper) run(names []string, wipe bool) {
	began := time.Now()
	var oldest time.Time // when the batch's first directory was found removable
	for i, name := range names {
		// Whatever the last directory was: many that stay can follow one that goes.
		if len(s.batch) > 0 && time.Since(oldest) >= tmpBatchFor {
			s.condemn()
		}
		if s.stopped == "" && !wipe && time.Since(began) >= tmpSweepFor {
			s.stopped = fmt.Sprintf("stopped after %s", tmpSweepFor)
		}
		if s.stopped != "" {
			s.res.Unreached = len(names) - i
			break
		}
		if strings.HasPrefix(name, condemnedPrefix) {
			if s.dry {
				s.res.Condemned++
			} else if s.discard(name, name, true) {
				s.res.Finished++
			}
			continue
		}
		d, removable, err := s.m.idleWorkDir(name, s.ageCut)
		switch {
		case err != nil:
			s.refuse(name, d.other, err)
			continue
		case !removable:
			s.keep(d.other)
			continue
		case !d.newest.Before(s.cut):
			s.hold(d)
			continue
		case s.dry:
			s.removed(d)
			continue
		}
		if len(s.batch) == 0 {
			oldest = time.Now()
		}
		s.batch = append(s.batch, d)
	}
	s.condemn()
	slices.Sort(s.res.Removed)
	slices.Sort(s.res.Held)
	var why []string
	if len(s.refused) > 0 {
		slices.Sort(s.refused)
		why = append(why, "refused "+strings.Join(s.refused, "; "))
	}
	if s.stopped != "" {
		why = append(why, fmt.Sprintf("%s, %d entries not looked at; the next pass goes on", s.stopped, s.res.Unreached))
	}
	if len(why) > 0 {
		s.res.Reason = "could-not-check: " + strings.Join(why, "; ")
	}
}

// condemn takes custody, proves every directory of the batch again and renames
// the ones that still pass, then lets custody go and removes them. The records
// are read anew, so a consumer that enrolled since the walk counts. The walk is
// not repeated under the lock: the directory must be the one that was walked,
// with the times it had then.
func (s *tmpSweeper) condemn() {
	batch := s.batch
	s.batch = nil
	if len(batch) == 0 {
		return
	}
	m := s.m
	err := m.takeCustody()
	if err == nil {
		s.cut, s.holder, err = m.tmpCut(s.ageCut)
	}
	if err != nil {
		m.dropCustody()
		s.stopped = "custody not proven: " + err.Error()
		for _, d := range batch {
			s.keep(d.other)
		}
		return
	}
	type condemned struct {
		idleDir
		as string
	}
	var gone []condemned
	for _, d := range batch {
		same, err := m.unchanged(d)
		switch {
		case err != nil:
			s.refuse(d.name, d.other, err)
			continue
		case !same:
			s.keep(d.other)
			continue
		case !d.newest.Before(s.cut):
			s.hold(d)
			continue
		}
		as := fmt.Sprintf("%s%016x", condemnedPrefix, rand.Uint64())
		if err := m.r.Rename(tmpDir+"/"+d.name, tmpDir+"/"+as); err != nil {
			s.refuse(d.name, d.other, fmt.Errorf("set aside: %w", err))
			continue
		}
		gone = append(gone, condemned{d, as})
	}
	m.dropCustody()
	for _, d := range gone {
		if s.discard(d.as, d.name, d.other) {
			s.removed(d.idleDir)
		}
	}
}

// discard removes the condemned directory as, reported under name, and says
// whether it is gone. Another pass may be removing it too: a member that is gone
// is that pass's work and no failure, but the directory counts as removed only
// when it is not there any more.
func (s *tmpSweeper) discard(as, name string, other bool) bool {
	path := tmpDir + "/" + as
	err := s.m.remove(path)
	if err == nil || s.m.vanished(path, err) {
		return true
	}
	s.res.Condemned++
	if !errors.Is(err, fs.ErrNotExist) {
		s.refuse(name, other, fmt.Errorf("remove: %w", err))
	}
	return false
}

func (s *tmpSweeper) keep(other bool) {
	if other {
		s.res.Other.Kept++
	} else {
		s.res.Kept++
	}
}

func (s *tmpSweeper) refuse(name string, other bool, err error) {
	if s.m.vanished(tmpDir+"/"+name, err) {
		return
	}
	s.keep(other)
	if other {
		// One example, not a list: see TmpOther.
		if s.res.Other.Refused++; s.res.Other.Refused > 1 {
			return
		}
	}
	s.refused = append(s.refused, fmt.Sprintf("%s: %v", name, err))
}

func (s *tmpSweeper) hold(d idleDir) {
	s.keep(d.other)
	if d.other {
		s.res.Other.Held++
		s.res.Other.HeldBytes += d.size
		return
	}
	s.res.HeldCount++
	s.res.HeldBytes += d.size
	s.res.Held = append(s.res.Held, fmt.Sprintf("%s: past the %s build trim age, but last changed after active record %s enrolled; kept until it is released", d.name, s.m.p.BuildAge(), s.holder))
}

func (s *tmpSweeper) removed(d idleDir) {
	if d.other {
		s.res.Other.Removed++
		s.res.Other.RemovedBytes += d.size
		return
	}
	s.res.Removed = append(s.res.Removed, d.name)
	s.res.RemovedBytes += d.size
}

// tmpCut is the time before which a work directory may go: ageCut (now less
// the build trim age), or the earliest active record's enrollment less
// AdmitMtimeSlack when that is earlier, with that record's name and
// enrollment time as the holder ("" when no record lowers the cut). A
// record's enrollment is the earlier of its recorded timestamp and its
// modification time; one that cannot be read refuses the sweep. The records in
// stale do not count.
func (m *manager) tmpCut(ageCut time.Time, stale ...string) (time.Time, string, error) {
	cut, holder := ageCut, ""
	active, err := m.active()
	if err != nil {
		return time.Time{}, "", err
	}
	for _, name := range active {
		if slices.Contains(stale, name) {
			continue
		}
		st, err := m.r.Lstat(name)
		if err != nil {
			return time.Time{}, "", err
		}
		b, err := readMetaBounded(m.r, m.dev, name, 128)
		if err != nil {
			return time.Time{}, "", err
		}
		rec, err := parseRecord(b)
		at := rec.at
		if err != nil {
			return time.Time{}, "", fmt.Errorf("unreadable enrollment time in %s", name)
		}
		if st.ModTime().Before(at) {
			at = st.ModTime()
		}
		if held := at.Add(-AdmitMtimeSlack); held.Before(cut) {
			cut = held
			holder = fmt.Sprintf("%s (at %s)", name, at.UTC().Format(time.RFC3339))
		}
	}
	return cut, holder, nil
}

// idleDir is a directory under tmp/ as the walk of it found it: the
// directory's own state before the walk, its logical size, and the newest time
// in it, which the caller compares with the records' cut. other marks one that
// cmd/go did not name; its own inode change time counts in newest.
type idleDir struct {
	name   string
	other  bool
	st     os.FileInfo
	size   int64
	newest time.Time
}

// idleWorkDir reports whether the work directory name is past the build trim
// age: a directory whose own modification time and every member's are before
// ageCut, every member passing checkEntry (verifiedTreeSize, the trim's custody
// walk).
func (m *manager) idleWorkDir(name string, ageCut time.Time) (idleDir, bool, error) {
	path := tmpDir + "/" + name
	d := idleDir{name: name, other: !strings.HasPrefix(name, goBuildPrefix)}
	st, err := m.r.Lstat(path)
	if err != nil {
		return d, false, err
	}
	d.st = st
	if err = checkEntry(st, m.dev); err != nil || !st.IsDir() {
		return d, false, fmt.Errorf("not an owned directory")
	}
	if !st.ModTime().Before(ageCut) {
		return d, false, nil
	}
	if d.size, d.newest, err = m.verifiedTreeSize(path); err != nil {
		return d, false, err
	}
	if d.other {
		changed, err := changeTime(m.r, path)
		if err != nil {
			return d, false, err
		}
		if changed.After(d.newest) {
			d.newest = changed
		}
	}
	return d, d.newest.Before(ageCut), nil
}

// unchanged reports whether d's name still leads to the directory that was
// walked, with the times it had then.
func (m *manager) unchanged(d idleDir) (bool, error) {
	path := tmpDir + "/" + d.name
	st, err := m.r.Lstat(path)
	if err != nil {
		return false, err
	}
	if !os.SameFile(st, d.st) || !st.ModTime().Equal(d.st.ModTime()) {
		return false, nil
	}
	if d.other {
		changed, err := changeTime(m.r, path)
		if err != nil || changed.After(d.newest) {
			return false, err
		}
	}
	return true, nil
}

// sweepTmpLocked is sweepTmp for the lock-free maintenance path: it takes
// custody only when the policy exports GOTMPDIR and tmp/ exists. It waits for the
// lock at first no longer than admission does, and reports a busy lock as
// could-not-check rather than waiting out a sibling's inventory. Later, with
// directories found removable, condemn waits for it up to LockWait; no launch
// waits on that.
func sweepTmpLocked(p Policy, now time.Time) *TmpSweep {
	if !p.GoTmp {
		return nil
	}
	if _, err := os.Lstat(p.Root + "/" + tmpDir); os.IsNotExist(err) {
		return nil
	}
	m, err := openWithWait(p, false, admissionWait)
	if err != nil {
		return &TmpSweep{Reason: "could-not-check: " + err.Error()}
	}
	defer m.close()
	if m.scanLimit == 0 {
		limit, err := deskkit.MaintenanceEntryLimit()
		if err != nil {
			return &TmpSweep{Reason: "could-not-check: " + err.Error()}
		}
		m.scanLimit = limit
	}
	return m.sweepTmp(now, false, false)
}
