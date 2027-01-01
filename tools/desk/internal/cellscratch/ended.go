package cellscratch

import (
	"context"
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
	Machine         string `json:"machine"`   // machineID of the machine it ran on
	PIDSpace        string `json:"pid_space"` // pidSpace of the supervisor
	Supervisor      int    `json:"supervisor"`
	SupervisorStart string `json:"supervisor_start"`
	Child           int    `json:"child"` // also its process-group id
	ChildStart      string `json:"child_start"`
	Worktree        string `json:"worktree,omitempty"` // where the child worked, links resolved
	// Recognised is this machine's process clock (now) when the desk was recognised as
	// ended: a process that started later is none of its.
	Recognised string `json:"recognised,omitempty"`
	// Git is which Git configuration the child was given; without it that is unknown.
	Git *gitSettings `json:"git,omitempty"`
}

func processesName(id string) string { return id + "/processes.json" }

// system is every observation the judgement makes outside the scratch root; tests
// replace single ones.
type system struct {
	probe    func(pid int) cellcadence.ProcessProbe
	group    func(id int) (bool, error)
	boot     func() (string, error)
	machine  func() string
	pidSpace func() string
	// startedAt is the wall-clock time of a Linux start identity, by the clock as set now.
	startedAt func(start string) (time.Time, bool)
	now       func() string // the current moment in the form of a start identity, "" if unknown
	holders   func(ctx context.Context) (cellstop.ScratchUse, error)
	// wallStart says a process's start identity is a wall-clock time (macOS), so it can
	// be compared with a file's.
	wallStart bool
	volume    func(dir *os.File, name string) (volume, error)
}

func liveSystem() system {
	return system{
		probe: func(pid int) cellcadence.ProcessProbe {
			start, gone, err := deskkit.ProcessStart(pid)
			return cellcadence.ProcessProbe{Start: start, Gone: gone, Err: err}
		},
		group: groupEmpty, boot: bootID, machine: machineID, pidSpace: pidSpace, now: processClock, startedAt: startedAt, holders: cellstop.ScratchHolders,
		wallStart: runtime.GOOS == "darwin", volume: volumeOf,
	}
}

// saveProcesses records the supervisor (this process) and, once started, its child. An
// identity that cannot be read is left empty and later reads as could-not-check.
func (s *Store) saveProcesses(id string, child int, worktree string, git *gitSettings) error {
	p := processes{Schema: processesSchema, ID: id, PIDSpace: s.sys.pidSpace(), Supervisor: os.Getpid(), Child: child, Git: git}
	p.Boot, _ = s.sys.boot()
	p.Machine = s.sys.machine()
	if worktree != "" {
		p.Worktree = resolved(worktree)
	}
	p.SupervisorStart = s.sys.probe(p.Supervisor).Start
	if child > 0 {
		p.ChildStart = s.sys.probe(child).Start
	}
	return s.writeProcesses(p)
}

func (s *Store) writeProcesses(p processes) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return s.atomic(processesName(p.ID), b)
}

var errNoLease = errors.New("its execution lease is missing, so nothing shows whether its desk still runs")

// lockTask takes a task's execution lease. For a task without a recorded end the lease file
// must already be there: a new file would always be free, and a desk may hold the one
// that was removed.
func (s *Store) lockTask(r Record) (*os.File, error) {
	name := r.ID + "/owner.lock"
	if r.State == "running" || r.State == "recovered" {
		if _, err := s.root.Lstat(name); errors.Is(err, os.ErrNotExist) {
			return nil, errNoLease
		}
	}
	return s.lock(name)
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
//   - the same machine has restarted since: every process of the run is gone. Another
//     boot of another machine, or of a container, says nothing about this one;
//   - the recorded supervisor is gone by pid and start identity (a task still "running");
//   - the child's process group emptied (groupEnded);
//   - no live process carries the task's id or uses its files, wherever it moved to.
//
// Age is never proof.
func (s *Store) ended(r Record) (bool, string) {
	p, err := s.readProcesses(r.ID)
	if err != nil {
		return false, "could-not-check: its process record is unreadable: " + err.Error()
	}
	if p != nil {
		here := s.sys.pidSpace()
		if p.PIDSpace != here {
			return false, "could-not-check: the desk ran where its processes cannot be seen from here (" + p.PIDSpace + "): another system, or a container"
		}
		if s.restarted(p) {
			return true, ""
		}
		boot, err := s.sys.boot()
		if err != nil || boot == "" || p.Boot == "" {
			return false, "could-not-check: this machine's boot, or the desk's, is unknown"
		}
		if boot != p.Boot {
			return false, "could-not-check: the desk ran under another boot, and it is not proved to be this machine's"
		}
		// A supervisor of 0 was not recorded: the file is from a recognition of an earlier
		// cellctl's task that was cut short before it wrote the record.
		if r.State == "running" && p.Supervisor > 0 {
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

// Watched gives the store what supervisors wrote down about the processes of their desks. still
// answers for one run what of it still runs, or why that cannot be told, and "" for nothing. Such a
// process may carry no id and use no file of the task.
func (s *Store) Watched(still func(Record) string) { s.watched = still }

// unused proves that no live process is left of r's desk: its supervisor saw none start that
// still runs, none carries the task's id, none
// has its directory, program or an open file inside the task, and none that hides both
// could be a leftover (a stray: see cellstop.ScratchUse). A stray is excused only by
// evidence that it started before the desk or after its end was recognised, never by age.
func (s *Store) unused(r Record) (bool, string) {
	if s.watched != nil {
		if why := s.watched(r); why != "" {
			return false, why
		}
	}
	use, err := s.holders()
	if err != nil {
		return false, "could-not-check: the process list: " + err.Error()
	}
	if users := use.Users[r.ID]; len(users) > 0 {
		return false, "a process still belongs to it or uses its files: " + describe(users)
	}
	if r.State != "running" && r.State != "recovered" {
		// A finished task ended through its own supervisor, which ran down its
		// children: a guess about a stranger adds nothing to that.
		return true, ""
	}
	p, err := s.readProcesses(r.ID)
	if err != nil {
		return false, "could-not-check: its process record is unreadable: " + err.Error()
	}
	if p != nil && s.restarted(p) {
		return true, "" // whoever is left started after the desk
	}
	var held, near []cellstop.ScratchUser
	for _, stray := range use.Strays {
		if s.inLife(r, p, stray.Start) {
			held = append(held, stray)
		}
	}
	if len(held) > 0 {
		return false, "could-not-check: a process hides both its environment and its files and may be a leftover of this desk: " +
			describe(held) + ". Find out what it is; the task is kept until it ends"
	}
	if p != nil && p.Worktree != "" {
		for _, other := range use.Others {
			if slices.ContainsFunc(other.Paths, func(at string) bool { return inside(p.Worktree, at) }) && s.inLife(r, p, other.Start) {
				near = append(near, other.ScratchUser)
			}
		}
	}
	if len(near) > 0 {
		return false, "could-not-check: a process works in the desk's worktree, names no task and may be a leftover of this desk: " +
			describe(near) + ". The task is kept until it ends or leaves the worktree"
	}
	return true, ""
}

// restarted reports that the machine p was recorded on is this one and has restarted
// since, in the same process namespace.
func (s *Store) restarted(p *processes) bool {
	boot, err := s.sys.boot()
	m := s.sys.machine()
	return err == nil && boot != "" && p.Boot != "" && boot != p.Boot && p.PIDSpace == s.sys.pidSpace() && m != "" && m == p.Machine
}

// oldProcess is how much earlier than an earlier cellctl's record a Linux process must have
// started to be excused. That record holds no start identity, only a wall-clock time, and
// Linux derives a process's from the clock as it is set now. A clock is wrong by whole
// hours when it was read in the wrong time zone, at most 26; beyond that it is not.
const oldProcess = 26 * time.Hour

// inLife reports that a process with start identity start may have begun while r's desk
// lived: not excused by evidence that it is older than the desk, or began after the desk was
// recognised as ended. An unreadable start excuses nothing.
func (s *Store) inLife(r Record, p *processes, start string) bool {
	if p != nil && cellstop.StartedBefore(p.Recognised, start) {
		return false
	}
	if p != nil && p.SupervisorStart != "" {
		return !cellstop.StartedBefore(start, p.SupervisorStart)
	}
	if s.sys.wallStart {
		if r.State == "recovered" && cellstop.StartedBefore(fmt.Sprintf("%d.000000", r.Finished.Unix()+1), start) {
			return false
		}
		return !cellstop.StartedBefore(start, fmt.Sprintf("%d.000000", r.Created.Unix()))
	}
	at, ok := s.sys.startedAt(start)
	return !ok || !at.Before(r.Created.Add(-oldProcess))
}

func describe(users []cellstop.ScratchUser) string {
	var out []string
	for i, u := range users {
		if i == 5 {
			out = append(out, fmt.Sprintf("and %d more", len(users)-i))
			break
		}
		out = append(out, fmt.Sprintf("pid %d (%s)", u.PID, u.Program))
	}
	return strings.Join(out, ", ")
}

// holders reads the process table once per sweep; dropHolders makes the next call read
// it again.
func (s *Store) holders() (cellstop.ScratchUse, error) {
	if s.use == nil {
		ctx := s.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		use, err := s.sys.holders(ctx)
		s.use, s.useErr = &use, err
	}
	return *s.use, s.useErr
}

func (s *Store) dropHolders() { s.use, s.useErr = nil, nil }

// unseen words what the last process listing could not see, for a row that relied on it.
func (s *Store) unseen() string {
	if s.use == nil {
		return ""
	}
	note := ""
	if s.use.Hidden > 0 {
		note = fmt.Sprintf("; %d running processes showed neither their environment nor their files", s.use.Hidden)
	}
	if s.use.Unread > 0 {
		note += fmt.Sprintf("; %d processes of other users could not be looked into", s.use.Unread)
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
	// First the moment, then the state: a recovered task without the moment would treat
	// every later stranger as a possible leftover.
	p, err := s.readProcesses(r.ID)
	if err != nil {
		return r, "", err
	}
	if p == nil { // an earlier cellctl's task: what was seen here and now is all there is
		p = &processes{Schema: processesSchema, ID: r.ID, PIDSpace: s.sys.pidSpace(), Machine: s.sys.machine()}
		p.Boot, _ = s.sys.boot()
	}
	p.Recognised = s.sys.now()
	if err = s.writeProcesses(*p); err != nil {
		return r, "", err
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
		lease, leaseErr := s.lockTask(r)
		if leaseErr != nil {
			continue // a live desk, or no lease to tell by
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
