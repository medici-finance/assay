package kit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	ErrLockBusy = errors.New("deskkit: advisory lock is held by another process")

	errProcessGone   = errors.New("process is not running")
	errCouldNotCheck = errors.New("could not check on this platform")
)

func tryLock(f *os.File, how int) error {
	err := syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return ErrLockBusy
	}
	return err
}

func TryLockExclusive(f *os.File) error { return tryLock(f, syscall.LOCK_EX) }
func TryLockShared(f *os.File) error    { return tryLock(f, syscall.LOCK_SH) }
func UnlockFile(f *os.File) error       { return syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }

const (
	lockHolderSchema = "deskkit-lock-holder-v1"
	lockHolderSuffix = ".holder"
	lockHolderLimit  = 4096
)

// What is known about the process a lock's side file names.
const (
	holderUnknown    = "unknown"
	holderUnverified = "unverified"
	holderCurrent    = "current"
	holderStale      = "stale" // it holds the lock but the role session it was held for is gone
)

// LockHolder is the side file written next to a held lock.
type LockHolder struct {
	Schema     string    `json:"schema"`
	PID        int       `json:"pid"`
	Start      string    `json:"start"`
	Command    string    `json:"command"`
	Lock       string    `json:"lock"`
	Cell       string    `json:"cell,omitempty"`
	Role       string    `json:"role,omitempty"`
	Acquired   time.Time `json:"acquired"`
	ChildPID   int       `json:"child_pid,omitempty"`
	ChildStart string    `json:"child_start,omitempty"`
}

// Diagnosis is who holds a busy lock. Eligible means it is this cell's own stale holder, which may be ended.
type Diagnosis struct {
	Record        *LockHolder
	State, Reason string
	Eligible      bool
}

// LockSpec says what a lock is for and how long to wait for it.
type LockSpec struct {
	Name, Cell, Role string
	Wait             time.Duration
	Probe            bool   // fail at once, with ErrLockBusy
	EndStale         bool   // send SIGTERM to an eligible stale holder
	OptIn            string // the flag that would have allowed it
	Log              io.Writer
}

// BusyError is a lock that stayed busy for the whole wait.
type BusyError struct {
	Lock, Path string
	Waited     time.Duration
	Diagnosis  Diagnosis
	Action     string
}

func (e *BusyError) Unwrap() error { return ErrLockBusy }

func (e *BusyError) Error() string {
	current := map[string]string{holderCurrent: "yes", holderStale: "no (stale)", holderUnverified: "could not check",
		holderUnknown: "unknown"}[e.Diagnosis.State]
	holder := "unknown"
	if r := e.Diagnosis.Record; r != nil && e.Diagnosis.State != holderUnknown {
		holder = fmt.Sprintf("pid %d (%s", r.PID, r.Command)
		if r.Cell != "" {
			holder += ", cell " + strconv.Quote(r.Cell)
		}
		if r.Role != "" {
			holder += ", role " + strconv.Quote(r.Role)
		}
		if !r.Acquired.IsZero() {
			holder += ", holding since " + r.Acquired.UTC().Format(time.RFC3339)
		}
		holder += ")"
	}
	return fmt.Sprintf("lock %q (%s) is still busy after a bounded %s wait (retryable); holder: %s; holder current: %s — %s; action: %s",
		e.Lock, e.Path, e.Waited.Round(time.Millisecond), holder, current, e.Diagnosis.Reason, e.Action)
}

// HeldLock is a taken lock with its side file.
type HeldLock struct {
	mu   sync.Mutex
	root *os.Root
	name string
	f    *os.File
	rec  LockHolder
}

func (h *HeldLock) File() *os.File { return h.f }

// RecordChild names the role session the lock is held for; 0 clears it.
func (h *HeldLock) RecordChild(pid int) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.f == nil {
		return errors.New("lock already released")
	}
	h.rec.ChildPID, h.rec.ChildStart = 0, ""
	if pid > 0 {
		start, err := procStart(pid)
		if err != nil {
			return fmt.Errorf("child pid %d: %w", pid, err)
		}
		h.rec.ChildPID, h.rec.ChildStart = pid, start
	}
	return h.write()
}

func (h *HeldLock) write() error {
	b, err := json.Marshal(h.rec)
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s%s.%d.tmp", h.name, lockHolderSuffix, os.Getpid())
	if err = h.root.WriteFile(tmp, b, 0o600); err == nil {
		err = h.root.Rename(tmp, h.name+lockHolderSuffix)
	}
	if err != nil {
		_ = h.root.Remove(tmp)
	}
	return err
}

func (h *HeldLock) Release() error {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.f == nil {
		return nil
	}
	err := h.root.Remove(h.name + lockHolderSuffix)
	if os.IsNotExist(err) {
		err = nil
	}
	err = errors.Join(err, UnlockFile(h.f), h.f.Close())
	h.f = nil
	return err
}

// AcquireHeld takes the lock on f, the file called name in root, or explains who holds it. It owns f from here on.
func AcquireHeld(root *os.Root, name string, f *os.File, spec LockSpec) (*HeldLock, error) {
	began := time.Now()
	delay := 10 * time.Millisecond
	var observed *LockHolder
	path := f.Name()
	if p, err := filepath.Abs(path); err == nil {
		path = p
	}
	hold := func() *HeldLock {
		h := &HeldLock{root: root, name: name, f: f, rec: LockHolder{Schema: lockHolderSchema, PID: os.Getpid(), Lock: spec.Name,
			Cell: spec.Cell, Role: spec.Role, Acquired: time.Now().UTC()}}
		h.rec.Start, _ = procStart(h.rec.PID)
		var err error
		if h.rec.Command, err = procCommand(h.rec.PID); err != nil {
			h.rec.Command = filepath.Base(os.Args[0])
		}
		_ = h.write()
		return h
	}
	for {
		err := TryLockExclusive(f)
		waited := time.Since(began)
		if err == nil {
			if observed != nil && spec.Log != nil && waited >= time.Second {
				fmt.Fprintf(spec.Log, "deskkit: lock %q (%s) taken after a %s wait; it was held by pid %d (%s)\n",
					spec.Name, path, waited.Round(time.Millisecond), observed.PID, observed.Command)
			}
			return hold(), nil
		}
		if spec.Probe || !errors.Is(err, ErrLockBusy) {
			f.Close()
			return nil, err
		}
		if observed == nil {
			observed, _ = readLockHolder(root, name)
		}
		if waited >= spec.Wait {
			break
		}
		time.Sleep(min(delay, spec.Wait-waited))
		delay = min(2*delay, 500*time.Millisecond)
	}
	busy := &BusyError{Lock: spec.Name, Path: path, Waited: time.Since(began), Diagnosis: diagnose(root, name, f, spec)}
	busy.Action = busy.Diagnosis.advice(spec)
	if busy.Diagnosis.Eligible && spec.EndStale && endStale(root, name, f, spec, busy) {
		return hold(), nil
	}
	f.Close()
	return nil, busy
}

func (d Diagnosis) advice(spec LockSpec) string {
	switch {
	case d.State == holderCurrent:
		return "none — a current holder is a correct refusal; retry after it finishes"
	case d.Eligible && spec.OptIn != "":
		return fmt.Sprintf("none taken — rerun with %s to send SIGTERM to stale pid %d (bounded wait, then the lock is re-checked; SIGKILL is never sent)",
			spec.OptIn, d.Record.PID)
	case d.Eligible:
		return "none — this caller has no recovery path; retry, or end the stale holder yourself"
	case d.State == holderStale:
		return "none — the stale holder is not this cell's own cellctl for this lock, so it is reported, never signalled"
	}
	return "none — an unidentified holder is reported, never signalled; retry, or inspect the lock yourself"
}

// endStale asks a stale holder to exit after a second look agrees with the first, and reports whether the lock is ours.
func endStale(root *os.Root, name string, f *os.File, spec LockSpec, busy *BusyError) bool {
	const grace, termWait = 2 * time.Second, 10 * time.Second
	first := busy.Diagnosis.Record
	time.Sleep(grace)
	if TryLockExclusive(f) == nil {
		return true
	}
	again := diagnose(root, name, f, spec)
	if r := again.Record; !again.Eligible || r.PID != first.PID || r.Start != first.Start || r.ChildPID != first.ChildPID {
		busy.Diagnosis = again
		busy.Action = "none — the holder changed between the two stale readings, so nothing was signalled"
		return false
	}
	say := func(format string, a ...any) {
		if spec.Log != nil {
			fmt.Fprintf(spec.Log, "deskkit: lock %q"+format+"\n", append([]any{spec.Name}, a...)...)
		}
	}
	say(" (%s): sending SIGTERM to stale holder pid %d — %s", busy.Path, first.PID, again.Reason)
	if err := syscall.Kill(first.PID, syscall.SIGTERM); err != nil {
		busy.Action = fmt.Sprintf("SIGTERM to stale pid %d failed: %v; nothing else was sent", first.PID, err)
		return false
	}
	exited := false
	for until := time.Now().Add(termWait); ; time.Sleep(50 * time.Millisecond) {
		if TryLockExclusive(f) == nil {
			say(": stale holder pid %d ended; lock taken", first.PID)
			return true
		}
		start, err := procStart(first.PID)
		exited = exited || errors.Is(err, errProcessGone) || err == nil && start != first.Start
		if !time.Now().Before(until) {
			break
		}
	}
	busy.Diagnosis = diagnose(root, name, f, spec)
	busy.Action = fmt.Sprintf("sent SIGTERM to stale pid %d; it did not exit within %s — not escalated (SIGKILL is never sent)", first.PID, termWait)
	if exited {
		busy.Action = fmt.Sprintf("sent SIGTERM to stale pid %d; it exited but the lock is still busy — not escalated", first.PID)
	}
	return false
}

func diagnose(root *os.Root, name string, f *os.File, spec LockSpec) Diagnosis {
	rec, err := readLockHolder(root, name)
	if err != nil {
		return Diagnosis{State: holderUnknown, Reason: "no readable owner record (" + err.Error() + ")"}
	}
	say := func(state, format string, a ...any) Diagnosis {
		return Diagnosis{Record: rec, State: state, Reason: fmt.Sprintf("pid %d "+format, append([]any{rec.PID}, a...)...)}
	}
	start, err := procStart(rec.PID)
	switch {
	case errors.Is(err, errProcessGone):
		return Diagnosis{Record: rec, State: holderUnknown, Reason: fmt.Sprintf("the owner record names pid %d, which is not running — "+
			"the record is stale, the real holder is unknown, and the recorded pid is never acted on", rec.PID)}
	case err != nil:
		return Diagnosis{Record: rec, State: holderUnverified, Reason: fmt.Sprintf("could not read pid %d's start time: %v", rec.PID, err)}
	case start != rec.Start:
		return say(holderUnknown, "is running but is not the recorded process (start time %s, recorded %s: pid reuse) — "+
			"the real holder is unknown and pid %d is never acted on", start, rec.Start, rec.PID)
	}
	cmd, err := procCommand(rec.PID)
	if err != nil {
		return Diagnosis{Record: rec, State: holderUnverified, Reason: fmt.Sprintf("could not read pid %d's command: %v", rec.PID, err)}
	}
	if cmd != rec.Command {
		return say(holderUnknown, "now runs %q, not the recorded %q — the real holder is unknown", cmd, rec.Command)
	}
	holds, err := procHoldsFile(rec.PID, f)
	if err != nil {
		return say(holderUnverified, "is alive with a matching start time, but whether it holds the lock file could not be checked: %v", err)
	}
	if !holds {
		return say(holderUnknown, "is alive but does not have the lock file open — the real holder is unknown")
	}
	const verified = "is alive, its start time and command match the record and it holds the lock file; "
	if rec.ChildPID <= 0 {
		return say(holderCurrent, verified+"no role child is recorded (a short transaction, or between passes)")
	}
	childStart, err := procStart(rec.ChildPID)
	switch {
	case errors.Is(err, errProcessGone) || err == nil && childStart != rec.ChildStart:
		d := say(holderStale, verified+"its recorded role child pid %d has exited, so it owns no live role session", rec.ChildPID)
		d.Eligible = rec.Command == "cellctl" && spec.Cell != "" && rec.Cell == spec.Cell && rec.Role == spec.Role &&
			rec.Lock == spec.Name && rec.PID != os.Getpid()
		return d
	case err != nil:
		return say(holderUnverified, verified+"whether its role child pid %d is alive could not be checked: %v", rec.ChildPID, err)
	}
	return say(holderCurrent, verified+"its role child pid %d is alive", rec.ChildPID)
}

func readLockHolder(root *os.Root, name string) (*LockHolder, error) {
	st, err := root.Lstat(name + lockHolderSuffix)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > lockHolderLimit {
		return nil, errors.New("owner record is not a small regular file")
	}
	f, err := root.Open(name + lockHolderSuffix)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, lockHolderLimit+1))
	if err != nil {
		return nil, err
	}
	var rec LockHolder
	if len(b) > lockHolderLimit || json.Unmarshal(b, &rec) != nil || rec.Schema != lockHolderSchema || rec.PID <= 0 || rec.Command == "" {
		return nil, errors.New("owner record is malformed")
	}
	return &rec, nil
}

func readProc(pid int, name string) (string, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/%s", pid, name))
	if !errors.Is(err, os.ErrNotExist) {
		return string(b), err
	}
	if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		return "", errProcessGone
	}
	return "", fmt.Errorf("%w: pid %d exists but /proc does not show it", errCouldNotCheck, pid)
}

// procStart is a process's start time in clock ticks; with the pid it identifies the process for good.
func procStart(pid int) (string, error) {
	s, err := readProc(pid, "stat")
	if err != nil {
		return "", err
	}
	// The command, in parentheses, may itself hold spaces and parentheses.
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return "", errors.New("unparseable /proc stat")
	}
	fields := strings.Fields(s[i+1:])
	if len(fields) < 20 {
		return "", errors.New("short /proc stat")
	}
	threads, err := strconv.Atoi(fields[17])
	if err != nil {
		return "", errors.New("unparseable /proc stat")
	}
	if in(fields[0], "Z", "X") && threads <= 1 {
		return "", errProcessGone
	}
	return fields[19], nil
}

func procCommand(pid int) (string, error) {
	s, err := readProc(pid, "comm")
	return strings.TrimSpace(s), err
}

func procHoldsFile(pid int, f *os.File) (bool, error) {
	want, err := f.Stat()
	if err != nil {
		return false, err
	}
	dir := fmt.Sprintf("/proc/%d/fd/", pid)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, fmt.Errorf("%w: %v", errCouldNotCheck, err)
	}
	for _, e := range entries {
		if st, err := os.Stat(dir + e.Name()); err == nil && os.SameFile(st, want) {
			return true, nil
		}
	}
	return false, nil
}

const (
	auditLockLabel = "desk audit lock"
	AuditLockName  = "audit.lock"
	AuditLockWait  = 60 * time.Second
)

// AuditLock serialises everything that reads the audit log and then writes on the strength of it.
type AuditLock struct {
	held *HeldLock
	root *os.Root
}

func (l *AuditLock) Release() {
	if l != nil {
		_ = l.held.Release()
		_ = l.root.Close()
	}
}

func AcquireAuditLock(dir string, wait time.Duration) (*AuditLock, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, Unverifiable("cannot create the desk state dir", err)
	}
	return acquireAudit(dir, LockSpec{Name: auditLockLabel, Wait: wait})
}

func acquireAudit(dir string, spec LockSpec) (*AuditLock, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, Unverifiable("cannot open the desk state dir", err)
	}
	f, err := root.OpenFile(AuditLockName, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		root.Close()
		return nil, Unverifiable("cannot open the audit lock", err)
	}
	held, err := AcquireHeld(root, AuditLockName, f, spec)
	if err == nil {
		return &AuditLock{held: held, root: root}, nil
	}
	root.Close()
	var busy *BusyError
	if errors.As(err, &busy) {
		return nil, AuditLockContended(auditBusyMessage(busy))
	}
	return nil, Unverifiable("cannot acquire the audit lock", err)
}

func AuditLockContended(msg string) *DeskError {
	return &DeskError{Code: ExitUnverifiable, Msg: msg, Contended: true}
}

func auditBusyMessage(b *BusyError) string {
	d := b.Diagnosis
	head := fmt.Sprintf("the desk audit lock %s stayed busy for the bounded %s wait (retryable)", b.Path, b.Waited.Round(time.Second))
	inspect := "list the processes holding it with `lsof " + b.Path + "`"
	const released = "a lock whose holder has exited is released by the operating system, so a stale lock file never needs deleting. Action: "
	if d.Record == nil {
		return head + "; no owner record is readable (" + d.Reason + "), so the holder is unknown. It is a live process: " +
			released + inspect + "; a human ends the right process if it is stuck"
	}
	r := d.Record
	holder := fmt.Sprintf("pid %d (%s", r.PID, r.Command)
	if r.Start != "" {
		holder += ", process start " + r.Start
	}
	if !r.Acquired.IsZero() {
		holder += ", holding since " + r.Acquired.UTC().Format(time.RFC3339) + ", age " + time.Since(r.Acquired).Round(time.Second).String()
	}
	holder += ")"
	switch d.State {
	case holderCurrent, holderStale:
		return head + "; held by " + holder + ", which is running and has the lock file open — " +
			"a live writer, not a stale lock. Action: wait and retry; if that process is stuck, a human ends pid " +
			strconv.Itoa(r.PID) + " (nothing here signals it) and the lock frees at once"
	case holderUnverified:
		return head + "; the owner record names " + holder + " but whether it is alive and holds the lock " +
			"could not be checked here (" + d.Reason + "). Action: " + inspect + "; a human ends the holder if it is stuck"
	}
	return head + "; the owner record names " + holder + " but it does not check out (" + d.Reason +
		"). The lock is still held by an unrecorded process, such as a child that inherited the lock file or a writer " +
		"from a build that records no owner. A" + released[1:] + inspect + "; a human ends the right process"
}
