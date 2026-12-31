package cellscratch

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// This file decides whether a task that still says "running" belongs to a desk that has
// ended. A killed desk (kill -9, out of memory, power loss) and one whose disk was full
// never run Finish, so only the evidence they left can say so. Every rule needs proof; an
// observation that could not be made keeps the task and is reported in its row.

const processesSchema = "assay-scratch-processes-v1"

// processes is <task>/processes.json: who owned a run, as pid AND kernel start identity,
// because a pid alone may by now name another process. It is a file of its own, not new
// fields in record.json: a cellctl from before it compares record.json byte for byte with
// the fields it knows and would refuse to acknowledge or sweep a record with more. A task
// without this file is from such a cellctl and is judged by the other evidence.
type processes struct {
	Schema          string `json:"schema"`
	ID              string `json:"id"`
	Boot            string `json:"boot"`      // bootID of the kernel that ran it
	PIDSpace        string `json:"pid_space"` // pidSpace of the supervisor
	Supervisor      int    `json:"supervisor"`
	SupervisorStart string `json:"supervisor_start"`
	Child           int    `json:"child"` // also its process-group id
	ChildStart      string `json:"child_start"`
}

// StrayHold is how long after a task began a leftover process that hides its
// environment may still keep it. Such a process cannot be tied to a desk, so one that
// runs for ever would otherwise keep every older task for ever.
var StrayHold = 7 * 24 * time.Hour

func processesName(id string) string { return id + "/processes.json" }

// system is every observation the judgement makes outside the scratch root; tests
// replace single ones.
type system struct {
	probe    func(pid int) cellcadence.ProcessProbe
	group    func(id int) (bool, error)
	boot     func() (string, error)
	pidSpace func() string
	holders  func() (cellstop.ScratchUse, error)
	// wallStart says a process's start identity is a wall-clock time (macOS), so it can
	// be compared with a file's.
	wallStart bool
}

func liveSystem() system {
	return system{
		probe: func(pid int) cellcadence.ProcessProbe {
			start, gone, err := deskkit.ProcessStart(pid)
			return cellcadence.ProcessProbe{Start: start, Gone: gone, Err: err}
		},
		group: groupEmpty, boot: bootID, pidSpace: pidSpace, holders: cellstop.ScratchHolders,
		wallStart: runtime.GOOS == "darwin",
	}
}

// saveProcesses records the supervisor (this process) and, once started, its child. An
// identity that cannot be read is left empty and later reads as could-not-check.
func (s *Store) saveProcesses(id string, child int) error {
	p := processes{Schema: processesSchema, ID: id, PIDSpace: s.sys.pidSpace(), Supervisor: os.Getpid(), Child: child}
	p.Boot, _ = s.sys.boot()
	p.SupervisorStart = s.sys.probe(p.Supervisor).Start
	if child > 0 {
		p.ChildStart = s.sys.probe(child).Start
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return s.atomic(processesName(id), b)
}

// readProcesses returns nil without an error for a task that has no such file.
func (s *Store) readProcesses(id string) (*processes, error) {
	b, err := s.read(processesName(id), recordLimit)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p processes
	if err = json.Unmarshal(b, &p); err != nil {
		return nil, err
	}
	if p.Schema != processesSchema || p.ID != id {
		return nil, errors.New("process record belongs to another task")
	}
	return &p, nil
}

// ended reports whether nothing of r's run is left, and otherwise why that is not proved.
// The caller holds the task's execution lease, which proves that the supervisor no longer
// runs this task. The rest of the proof, in order:
//
//   - the machine has restarted since: every process of the run is gone;
//   - the recorded supervisor is gone by pid and start identity (a task still "running");
//   - the child's process group emptied (groupEnded);
//   - no live process carries the task's id, wherever it moved to.
//
// Age is never proof.
func (s *Store) ended(r Record) (bool, string) {
	p, err := s.readProcesses(r.ID)
	if err != nil {
		return false, "could-not-check: its process record is unreadable: " + err.Error()
	}
	if p != nil {
		here := s.sys.pidSpace()
		// Another boot of this machine, not another machine: a container on the same
		// host shares these files under a kernel of its own.
		if kind, _, _ := strings.Cut(here, " "); kind != strings.Split(p.PIDSpace, " ")[0] {
			return false, "could-not-check: the desk ran on another system (" + p.PIDSpace + ")"
		}
		if boot, err := s.sys.boot(); err == nil && boot != "" && p.Boot != "" && boot != p.Boot {
			return true, ""
		}
		if p.PIDSpace != here {
			return false, "could-not-check: the desk ran in another process namespace"
		}
		if r.State == "running" {
			switch v := cellcadence.JudgeProcess(p.SupervisorStart, s.sys.probe(p.Supervisor)); {
			case v.Alive():
				return false, fmt.Sprintf("its supervisor, pid %d, is still running", p.Supervisor)
			case !v.Departed():
				return false, fmt.Sprintf("could-not-check: pid %d is running and cannot be told from its supervisor", p.Supervisor)
			}
		}
	}
	if ok, why := s.groupEnded(r, p); !ok {
		return false, why
	}
	return s.unused(r)
}

// groupEnded proves the child's process group emptied. An empty group is proof. So is a
// leader with another start identity: a kernel hands out no pid that a group still uses,
// so the pid could be reused only after the old group had emptied.
func (s *Store) groupEnded(r Record, p *processes) (bool, string) {
	child, start := r.ChildGroup, ""
	if p != nil && child == 0 {
		child = p.Child
	}
	if p != nil && p.Child == child {
		start = p.ChildStart
	}
	if child <= 0 {
		return false, "could-not-check: no child process was recorded"
	}
	empty, err := s.sys.group(child)
	if err == nil && empty {
		return true, ""
	}
	leader := s.sys.probe(child)
	switch cellcadence.JudgeProcess(start, leader) {
	case cellcadence.ProcessReused:
		return true, ""
	case cellcadence.ProcessSame:
		return false, fmt.Sprintf("its child, pid %d, is still running", child)
	case cellcadence.ProcessNoRecordedStart:
		// A record without a start identity was last written when its child had already
		// started. macOS keeps start times by the same clock as file times, so a process
		// that began clearly later is another one. Linux derives a start time from a boot
		// time that moves when the clock is set, so there this proves nothing.
		if st, err := s.root.Lstat(r.ID + "/record.json"); err == nil && s.sys.wallStart {
			if at, err := cellstop.WallStart(leader.Start); err == nil && at.After(st.ModTime().Add(time.Minute)) {
				return true, ""
			}
		}
		return false, fmt.Sprintf("could-not-check: pid %d is running and no start time was recorded to tell it from the desk's child", child)
	}
	if err != nil {
		return false, fmt.Sprintf("could-not-check: process group %d: %v", child, err)
	}
	return false, fmt.Sprintf("a process is still running in its process group %d", child)
}

// unused proves that no live process carries the task's id. A process that hides its
// environment cannot answer, so one that may be a leftover of this desk (a stray: see
// cellstop.ScratchUse) holds the task when it started during the task's life, up to
// StrayHold. The row of a later removal still names it (unseen).
func (s *Store) unused(r Record) (bool, string) {
	use, err := s.holders()
	if err != nil {
		return false, "could-not-check: the process list: " + err.Error()
	}
	if pids := use.Carriers[r.ID]; len(pids) > 0 {
		return false, fmt.Sprintf("a process it started is still running: pid %v", pids)
	}
	for _, stray := range use.Strays {
		// A finished task ended through its own supervisor, which ran down its
		// children: a guess about a stranger adds nothing to that.
		if r.State != "running" && r.State != "recovered" {
			break
		}
		if time.Since(r.Created) > StrayHold {
			break
		}
		// Once the desk was recognised as ended, a newer stray cannot be its.
		if !stray.Started.IsZero() && (stray.Started.Before(r.Created.Truncate(time.Second)) || r.State == "recovered" && stray.Started.After(r.Finished)) {
			continue
		}
		return false, fmt.Sprintf("could-not-check: pid %d (%s) lost its parent and hides its environment, so it may be this desk's; the task is kept until it ends, at the latest until %s", stray.PID, stray.Program, r.Created.Add(StrayHold).Format(time.RFC3339))
	}
	return true, ""
}

// holders reads the process table once per sweep; dropHolders makes the next call read
// it again.
func (s *Store) holders() (cellstop.ScratchUse, error) {
	if s.use == nil {
		use, err := s.sys.holders()
		s.use, s.useErr = &use, err
	}
	return *s.use, s.useErr
}

func (s *Store) dropHolders() { s.use, s.useErr = nil, nil }

// unseen words what the last process listing could not see, for a row that relied on it.
func (s *Store) unseen() string {
	if s.use == nil || s.use.Hidden == 0 {
		return ""
	}
	note := fmt.Sprintf("; %d running processes hide their environment and were not matched to a task", s.use.Hidden)
	for _, stray := range s.use.Strays[:min(len(s.use.Strays), 5)] {
		note += fmt.Sprintf(", leftover pid %d (%s) among them", stray.PID, stray.Program)
	}
	return note
}

// recognise turns a "running" record whose desk provably ended into "recovered" and
// starts its handoff grace now: the time of death itself is not known, only that it has
// passed. The state is one every earlier cellctl knows, and which none of them treats as
// a finished task: they reclaim no more of it than of a running one. The caller holds
// the task's lease. Without apply nothing is written. A write that fails (a full disk)
// leaves the record "running", so the next look tries again.
func (s *Store) recognise(r Record, apply bool) (next Record, why string, err error) {
	ok, why := s.ended(r)
	if !ok || !apply {
		return r, why, nil
	}
	next = r
	next.State, next.Reaped, next.Finished = "recovered", true, time.Now().UTC().Round(0)
	lock, err := s.sweepLock()
	if err != nil {
		return r, "", err
	}
	defer func() { err = errors.Join(err, lock.Release()) }()
	if current, err := s.record(r.ID); err != nil || current != r {
		return r, "", errors.Join(errRecordChanged, err)
	}
	if err = s.save(next); err != nil {
		return r, "", err
	}
	return next, "", nil
}

// RecogniseEnded starts the grace of every task whose desk provably ended. It reads
// records and the process list only: no task tree is walked and nothing is removed, so a
// starting desk can afford it. It returns the ids it recorded. A sibling's running
// maintenance does the same work, so a busy maintenance lease is a quiet skip.
func (s *Store) RecogniseEnded() (ids []string, err error) {
	maintenance, err := s.lock(maintenanceLockName)
	if errors.Is(err, deskkit.ErrLockBusy) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, maintenance.Close()) }()
	s.dropHolders()
	f, err := s.root.Open(".")
	if err != nil {
		return nil, err
	}
	entries, err := deskkit.ReadDirBounded(f, s.inventoryLimit())
	err = errors.Join(err, f.Close())
	if err != nil {
		return nil, err
	}
	var errs []error
	for _, e := range entries {
		if err := s.stopped(); err != nil {
			return ids, errors.Join(append(errs, err)...)
		}
		r, recordErr := s.record(e.Name())
		if recordErr != nil || r.State != "running" {
			continue
		}
		if _, receiptErr := s.receipt(r.ID); receiptErr == nil {
			continue // handed off: the sweep releases it without a grace
		}
		lease, leaseErr := s.lock(r.ID + "/owner.lock")
		if leaseErr != nil {
			continue // a live desk
		}
		next, _, recogniseErr := s.recognise(r, true)
		if recogniseErr != nil {
			errs = append(errs, fmt.Errorf("%s: %w", r.ID, recogniseErr))
		} else if next.State == "recovered" {
			ids = append(ids, r.ID)
		}
		if closeErr := lease.Close(); closeErr != nil {
			errs = append(errs, closeErr)
		}
	}
	slices.Sort(ids)
	return ids, errors.Join(errs...)
}
