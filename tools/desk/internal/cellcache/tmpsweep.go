package cellcache

import (
	"fmt"
	"os"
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
// when the sweep could not run or refused a directory: it is could-not-check for
// what it names, never a clean result.
type TmpSweep struct {
	Removed      []string `json:"removed,omitempty"`
	RemovedBytes int64    `json:"removed_bytes"`
	Kept         int      `json:"kept"`
	Held         []string `json:"held,omitempty"`
	HeldCount    int      `json:"held_count"`
	HeldBytes    int64    `json:"held_bytes"`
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

// sweepTmp removes the directories under tmp/ that no live consumer can hold. It runs under the root's custody lock, which is also the
// lock every consumer enrolls under, so the set of active records it reads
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
// directory well clear of the cut.
//
// Custody is the trim's: every member must pass checkEntry before anything is
// removed, a bad member refuses that one directory (named in Reason), and
// removal goes through removeTree. A directory its owner removes during the
// pass is neither kept nor refused (vanished). A refusal never fails the pass: tmp/ is
// outside the byte budget and must not hold admission hostage.
func (m *manager) sweepTmp(now time.Time, dry bool) *TmpSweep {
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
	ageCut := now.Add(-m.p.BuildAge())
	cut, holder, err := m.tmpCut(ageCut)
	if err != nil {
		return &TmpSweep{Reason: "could-not-check: consumer records: " + err.Error()}
	}
	names, err := m.subdirNames(tmpDir)
	if err != nil {
		return &TmpSweep{Reason: "could-not-check: " + err.Error()}
	}
	res := &TmpSweep{}
	var refused []string
	keep := func(other bool) {
		if other {
			res.Other.Kept++
		} else {
			res.Kept++
		}
	}
	refuse := func(name string, other bool, err error) {
		if m.vanished(tmpDir+"/"+name, err) {
			return
		}
		keep(other)
		if other {
			// One example, not a list: see TmpOther.
			if res.Other.Refused++; res.Other.Refused > 1 {
				return
			}
		}
		refused = append(refused, fmt.Sprintf("%s: %v", name, err))
	}
	for _, name := range names {
		other := !strings.HasPrefix(name, goBuildPrefix)
		path := tmpDir + "/" + name
		size, newest, removable, err := m.idleWorkDir(path, ageCut, other)
		switch {
		case err != nil:
			refuse(name, other, err)
			continue
		case !removable:
			keep(other)
			continue
		case !newest.Before(cut):
			keep(other)
			if other {
				res.Other.Held++
				res.Other.HeldBytes += size
				continue
			}
			res.HeldCount++
			res.HeldBytes += size
			res.Held = append(res.Held, fmt.Sprintf("%s: past the %s build trim age, but last changed after active record %s enrolled; kept until it is released", name, m.p.BuildAge(), holder))
			continue
		}
		if !dry {
			if err := m.removeTree(path); err != nil {
				refuse(name, other, fmt.Errorf("remove: %w", err))
				continue
			}
		}
		if other {
			res.Other.Removed++
			res.Other.RemovedBytes += size
			continue
		}
		res.Removed = append(res.Removed, name)
		res.RemovedBytes += size
	}
	if len(refused) > 0 {
		res.Reason = "could-not-check: refused " + strings.Join(refused, "; ")
	}
	return res
}

// tmpCut is the time before which a work directory may go: ageCut (now less
// the build trim age), or the earliest active record's enrollment less
// AdmitMtimeSlack when that is earlier, with that record's name and
// enrollment time as the holder ("" when no record lowers the cut). A
// record's enrollment is the earlier of its recorded timestamp and its
// modification time; one that cannot be read refuses the sweep.
func (m *manager) tmpCut(ageCut time.Time) (time.Time, string, error) {
	cut, holder := ageCut, ""
	active, err := m.active()
	if err != nil {
		return time.Time{}, "", err
	}
	for _, name := range active {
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

// idleWorkDir reports whether the work directory at path is past the build
// trim age: a directory whose own modification time and every member's are
// before ageCut, every member passing checkEntry (verifiedTreeSize, the
// trim's custody walk). It returns the directory's logical size and its
// newest member time, which the caller compares with the records' cut. With
// byChange the directory's own inode change time counts as a member time.
func (m *manager) idleWorkDir(path string, ageCut time.Time, byChange bool) (int64, time.Time, bool, error) {
	st, err := m.r.Lstat(path)
	if err != nil {
		return 0, time.Time{}, false, err
	}
	if err = checkEntry(st, m.dev); err != nil || !st.IsDir() {
		return 0, time.Time{}, false, fmt.Errorf("not an owned directory")
	}
	if !st.ModTime().Before(ageCut) {
		return 0, st.ModTime(), false, nil
	}
	total, newest, err := m.verifiedTreeSize(path)
	if err != nil {
		return 0, time.Time{}, false, err
	}
	if byChange {
		changed, err := changeTime(m.r, path)
		if err != nil {
			return 0, time.Time{}, false, err
		}
		if changed.After(newest) {
			newest = changed
		}
	}
	return total, newest, newest.Before(ageCut), nil
}

// sweepTmpLocked is sweepTmp for the lock-free maintenance path: it takes
// custody only when the policy exports GOTMPDIR and tmp/ exists, waits for
// the lock no longer than admission does, and reports a busy lock as
// could-not-check rather than waiting out a sibling's inventory.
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
	return m.sweepTmp(now, false)
}
