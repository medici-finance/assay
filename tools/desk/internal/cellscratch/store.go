// Package cellscratch is the sole owner of disposable task scratch, never Git worktrees.
package cellscratch

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const Schema = "assay-scratch-v1"
const recordLimit = 16384
const TailLimit = 64 * 1024

type Record struct {
	Schema     string    `json:"schema"`
	Owner      string    `json:"owner"`
	ID         string    `json:"id"`
	Session    string    `json:"session"`
	Task       string    `json:"task"`
	Revision   string    `json:"revision"`
	Created    time.Time `json:"created"`
	Finished   time.Time `json:"finished"`
	State      string    `json:"state"`
	Evidence   string    `json:"evidence"`
	ExitCode   int       `json:"exit_code"`
	ChildGroup int       `json:"child_group"`
	Reaped     bool      `json:"reaped"`
}

type Store struct {
	root  *os.Root
	Path  string
	owner string
	// cell and role label the sweep lock's owner record so a busy launch can name
	// its holder; lockWait bounds how long a sibling's sweep may delay this one.
	cell, role string
	lockWait   time.Duration
	lockLog    io.Writer // late sweep-lock acquisitions; nil writes nothing
	waited     time.Duration
	walks      uint64
	files      int      // files and links the last measure counted
	mounts     []string // where it met another file system, slash paths from the root
	scanLimit  int
	// Tests inject deletion failure at this single destruction boundary.
	remove func(string, pins) error
	// ctx, when bound, stops a periodic sweep between filesystem steps; due and
	// ran carry SweepIfDue's interval through Sweep's maintenance lease.
	ctx context.Context
	due time.Duration
	ran bool
	// sys observes processes and the boot; use caches one process listing (holders).
	sys    system
	use    *cellstop.ScratchUse
	useErr error
	// neighbours are the scratch roots of other cells (NeighbourRoots).
	neighbours []string
	// watched says what of a run its supervisor saw start and still runs (Watched).
	watched func(Record) string
	// servers is set only by AskServers; redirects caches redirected for one sweep.
	servers   *serverAsker
	redirects map[string]bool
}

// sweepLockName is the cell-wide lock that serialises Open, Begin, Acknowledge
// and the short metadata transactions of Sweep across roles sharing one root.
const sweepLockName = "sweep.lock"
const maintenanceLockName = "maintenance.lock"

// maintenanceStampName records when periodic maintenance last finished cleanly, so
// the supervisors of every role sharing one root coalesce onto one finished sweep per
// interval.
const maintenanceStampName = "maintenance.stamp"

// maintenanceAttemptName records the last periodic sweep that ran but failed or ended
// partial, and how many did so in a row, so siblings also coalesce onto one retry.
// Its name shares the stamp's prefix, which keeps it out of the inventory.
const maintenanceAttemptName = maintenanceStampName + ".attempt"

// MaintenanceRetry is how long after a failed or partial periodic sweep the root waits
// before a sweep may run again, whichever supervisor runs it. Each further failure in a
// row doubles it, never above the sweep interval; a value that is not positive means
// the whole interval.
var MaintenanceRetry = 10 * time.Minute

// SweepLockWait bounds how long one launch waits for a sibling launch's scratch
// metadata transaction. Recursive maintenance never holds this lock.
var SweepLockWait = 2 * time.Minute

// MaintenanceLockWait bounds how long a periodic sweep waits for a sibling's scratch
// transaction before giving up until its next turn.
var MaintenanceLockWait = 10 * time.Second

// OpenMaintenance opens a handle for the supervisor's periodic sweep. Its maintenance
// stops at ctx's cancellation (Bind), each sweep-lock wait is bounded by
// MaintenanceLockWait so stopping the supervisor never waits on a sibling's launch,
// and it never writes lock-wait lines: the supervisor's stderr may be the child's
// interactive terminal, and the maintenance log records any failure.
func OpenMaintenance(ctx context.Context, path string) (*Store, error) {
	s, err := Open(path, func(s *Store) { s.lockWait, s.lockLog = MaintenanceLockWait, nil })
	if err != nil {
		return nil, err
	}
	s.Bind(ctx)
	return s, nil
}

// openOption adjusts a handle before Open takes its first sweep lock; only this
// package supplies one.
type openOption func(*Store)

// Open is the launch and operator form: a busy sweep lock waits up to SweepLockWait
// and a late acquisition is reported on stderr.
func Open(path string, opts ...openOption) (*Store, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("scratch root must be absolute")
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return nil, err
	}
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return nil, errors.New("scratch root must be a private real directory (0700)")
	}
	r, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	s := &Store{root: r, Path: path, lockWait: SweepLockWait, lockLog: os.Stderr, sys: liveSystem()}
	for _, opt := range opts {
		opt(s)
	}
	s.remove = s.removeConfined
	lock, err := s.sweepLock()
	if err != nil {
		r.Close()
		return nil, err
	}
	defer lock.Release()
	b, err := s.read("owner", 128)
	if os.IsNotExist(err) {
		token := make([]byte, 16)
		if _, err = rand.Read(token); err == nil {
			b = []byte(hex.EncodeToString(token))
			err = s.atomic("owner", b)
		}
	}
	if err != nil {
		r.Close()
		return nil, err
	}
	if len(b) != 32 {
		r.Close()
		return nil, errors.New("invalid scratch owner record")
	}
	s.owner = string(b)
	return s, nil
}

func (s *Store) Close() error            { return s.root.Close() }
func (s *Store) LockWait() time.Duration { return s.waited }

// Traversals reports this handle's explicit maintenance walks; admission stays zero.
func (s *Store) Traversals() uint64 { return s.walks }

// Bind makes this handle's maintenance stop at ctx's cancellation. A stopped sweep
// reports partial accounting and reclaims nothing further; it never half-decides.
func (s *Store) Bind(ctx context.Context) { s.ctx = ctx }

func (s *Store) stopped() error {
	if s.ctx == nil {
		return nil
	}
	return s.ctx.Err()
}

// Label names the cell and role this store serves; they go into the sweep lock's
// owner record so a sibling that waits on it can name the holder.
func (s *Store) Label(cell, role string) { s.cell, s.role = cell, role }
func (s *Store) lock(name string) (*os.File, error) {
	f, err := s.openLock(name)
	if err != nil {
		return nil, err
	}
	if err = deskkit.TryLockExclusive(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// sweepLock waits, with backoff, for a sibling's scratch transaction and names
// the lock and its holder when the wait runs out.
func (s *Store) sweepLock() (*deskkit.HeldLock, error) {
	f, err := s.openLock(sweepLockName)
	if err != nil {
		return nil, err
	}
	began := time.Now()
	held, err := deskkit.AcquireHeld(s.root, sweepLockName, f, deskkit.LockSpec{Name: "cell scratch sweep", Cell: s.cell, Role: s.role, Wait: s.lockWait, Log: s.lockLog})
	s.waited += time.Since(began)
	return held, err
}

func (s *Store) openLock(name string) (*os.File, error) {
	st, err := s.root.Lstat(name)
	if err == nil && !st.Mode().IsRegular() {
		return nil, errors.New("scratch lock is not regular")
	}
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	f, err := s.root.OpenFile(name, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil || st != nil && !os.SameFile(st, opened) {
		f.Close()
		return nil, errors.New("scratch lock identity changed")
	}
	return f, nil
}

var errRecordChanged = errors.New("scratch record identity changed")

func (s *Store) read(name string, limit int64) ([]byte, error) {
	for attempt := 0; attempt < 3; attempt++ {
		b, err := s.readOnce(name, limit)
		if !errors.Is(err, errRecordChanged) {
			return b, err
		}
	}
	return nil, errRecordChanged
}

func (s *Store) readOnce(name string, limit int64) ([]byte, error) {
	st, err := s.root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > limit {
		return nil, errors.New("invalid or oversized scratch record")
	}
	f, err := s.root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	got, err := f.Stat()
	if err != nil || !os.SameFile(st, got) {
		return nil, errRecordChanged
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if len(b) > int(limit) {
		return nil, errors.New("oversized scratch record")
	}
	return b, err
}
func (s *Store) atomic(name string, b []byte) error {
	token := make([]byte, 8)
	if _, err := rand.Read(token); err != nil {
		return err
	}
	tmp := name + "." + hex.EncodeToString(token) + ".tmp"
	f, err := s.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer s.root.Remove(tmp)
	_, err = f.Write(b)
	err = errors.Join(err, f.Sync(), f.Close())
	if err != nil {
		return err
	}
	return s.root.Rename(tmp, name)
}
func validID(id string) bool {
	kind, nonce, ok := strings.Cut(id, "-")
	if !ok || kind != "task" || len(nonce) != 16 {
		return false
	}
	_, err := hex.DecodeString(nonce)
	return err == nil
}
func (s *Store) record(id string) (Record, error) {
	var r Record
	if !validID(id) {
		return r, errors.New("invalid scratch id")
	}
	st, err := s.root.Lstat(id)
	if err != nil {
		return r, err
	}
	if !st.IsDir() {
		return r, errors.New("scratch entry is not a real directory")
	}
	b, err := s.read(id+"/record.json", recordLimit)
	if err != nil {
		return r, err
	}
	// Only this owner's canonical records authorize lifecycle actions. Reject duplicate,
	// missing and case-aliased fields rather than decoding optimistic zero values.
	if err = json.Unmarshal(b, &r); err != nil {
		return r, err
	}
	canonical, _ := json.Marshal(r)
	if string(b) != string(canonical) || r.Schema != Schema || r.Owner != s.owner || r.ID != id || r.Session == "" || r.Task == "" || r.Revision == "" || r.Created.IsZero() {
		return r, errors.New("unverified ownership record")
	}
	switch r.State {
	case "running", "pending", "failed", "complete", "recovered", "resumable":
	default:
		return r, errors.New("unknown lifecycle state")
	}
	return r, nil
}
func (s *Store) save(r Record) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if len(b) > recordLimit {
		return errors.New("scratch record exceeds limit")
	}
	return s.atomic(r.ID+"/record.json", b)
}

type Run struct {
	Store  *Store
	Record Record
	// Worktree is the checkout the task's child works in, outside its scratch. Set it before
	// Started: a leftover of the desk may sit there and show nothing of the task.
	Worktree string
	lease    *os.File
	git      *gitSettings
}

// Environment notes which Git configuration env, the child's environment, selects. Call it
// before Started: without it the sweep cannot tell where the child's Git sent things.
func (r *Run) Environment(env []string) { r.git = gitSettingsOf(env) }

func (s *Store) Begin(session, task, revision string) (*Run, error) {
	if session == "" || task == "" || revision == "" || len(session)+len(task)+len(revision) > 2048 {
		return nil, errors.New("session, task and source revision are required (2048 bytes maximum)")
	}
	lock, err := s.sweepLock()
	if err != nil {
		return nil, err
	}
	defer lock.Release()
	nonce := make([]byte, 8)
	if _, err = rand.Read(nonce); err != nil {
		return nil, err
	}
	id := fmt.Sprintf("task-%s", hex.EncodeToString(nonce))
	if err = s.root.Mkdir(id, 0700); err != nil {
		return nil, err
	}
	lease, err := s.lock(id + "/owner.lock")
	if err != nil {
		return nil, err
	}
	r := Record{Schema: Schema, Owner: s.owner, ID: id, Session: session, Task: task, Revision: revision, Created: time.Now().UTC(), State: "running", Evidence: "pending", ExitCode: -1}
	if err = s.saveProcesses(id, 0, "", nil); err == nil {
		err = s.save(r)
	}
	if err == nil {
		err = s.root.Mkdir(id+"/work", 0700)
	}
	if err != nil {
		lease.Close()
		return nil, err
	}
	return &Run{Store: s, Record: r, lease: lease}, nil
}
func (r *Run) Work() string { return filepath.Join(r.Store.Path, r.Record.ID, "work") }
func (r *Run) Close() error {
	if r.lease == nil {
		return nil
	}
	err := r.lease.Close()
	r.lease = nil
	return err
}

// Started records the role child, the leader of its own process group: its start
// identity first, so a record that names a child is never without it.
func (r *Run) Started(pid int) error {
	err := r.Store.saveProcesses(r.Record.ID, pid, r.Worktree, r.git)
	r.Record.ChildGroup = pid
	return errors.Join(err, r.Store.save(r.Record))
}
func (r *Run) Finish(code int, reaped bool) error {
	r.Record.ExitCode = code
	r.Record.Reaped = reaped
	r.Record.Finished = time.Now().UTC()
	if code == 0 {
		r.Record.State = "pending"
	} else {
		r.Record.State = "failed"
	}
	if _, err := r.Store.receipt(r.Record.ID); err == nil {
		r.Record.Evidence = "acknowledged"
		if code == 0 {
			r.Record.State = "complete"
		}
	}
	return r.Store.save(r.Record)
}
func (s *Store) receipt(id string) (string, error) {
	b, err := s.read(id+"/receipt", 4096)
	if err != nil {
		return "", err
	}
	if len(b) == 0 {
		return "", errors.New("empty evidence receipt")
	}
	return string(b), nil
}

// Acknowledge records a durable destination only AFTER the caller has read it back.
// It never treats elapsed time as evidence handoff. The launcher calls it on a zero
// exit only when CELL_SCRATCH_ACK_ON_CLOSE allows; this store never infers it.
func (s *Store) Acknowledge(id, receipt string, resumable bool) error {
	if strings.TrimSpace(receipt) == "" || len(receipt) > 4096 {
		return errors.New("a bounded canonical evidence receipt is required")
	}
	lock, err := s.sweepLock()
	if err != nil {
		return err
	}
	defer lock.Release()
	r, err := s.record(id)
	if err != nil {
		return err
	}
	if resumable {
		lease, err := s.lock(id + "/owner.lock")
		if err != nil {
			return err
		}
		defer lease.Close()
		r.State = "resumable"
		if err = s.save(r); err != nil {
			return err
		}
	}
	return s.atomic(id+"/receipt", []byte(receipt))
}

type Policy struct {
	MaxAge   time.Duration
	MaxBytes int64
}

func DefaultPolicy() Policy { return Policy{7 * 24 * time.Hour, 256 * 1024 * 1024} }

type Entry struct {
	ID        string `json:"id"`
	Action    string `json:"action"`
	Reason    string `json:"reason"`
	Bytes     int64  `json:"bytes"`
	Reclaimed int64  `json:"reclaimed"`
	// Kept names each work entry whose Git data keeps it although the rest of a dead
	// desk's work may go, as "<entry>: <why>".
	Kept []string `json:"kept,omitempty"`
	// Removes names the entries of a dead desk's work that go, at most removesShown.
	Removes []string `json:"removes,omitempty"`
	// LooseFiles and IgnoredFiles count what goes with a dead desk's work and no proof
	// covers: files outside any repository, evidence among them, and files a repository
	// ignores.
	LooseFiles   int `json:"loose_files,omitempty"`
	IgnoredFiles int `json:"ignored_files,omitempty"`
}
type Report struct {
	Apply      bool    `json:"apply"`
	Entries    []Entry `json:"entries"`
	Bytes      int64   `json:"bytes"`
	Reclaimed  int64   `json:"reclaimed"`
	Partial    bool    `json:"partial"`
	OverBudget bool    `json:"over_budget"`
	// Unread names what could not be read and may hide a repository that uses another task's
	// entries. It holds up its own task only.
	Unread []string `json:"unread,omitempty"`
	// Asked lists the servers a person's command asked about kept repositories.
	Asked []AskedServer `json:"asked,omitempty"`
}

// SweepIfDue is the periodic form of Sweep. It skips, reporting ran=false, when a
// sibling holds the maintenance lease, finished a sweep less than interval ago, or
// ran one that failed less than its retry delay ago (retryDelay); otherwise it sweeps
// exactly as Sweep does. Under the same lease, a sweep that completes without error
// or partial accounting stamps its end; one that fails or ends partial, and was not
// stopped, records the failed attempt instead. A zero interval never sweeps.
func (s *Store) SweepIfDue(p Policy, interval time.Duration, apply bool) (Report, bool, error) {
	if interval <= 0 {
		return Report{Apply: apply, Entries: []Entry{}}, false, nil
	}
	s.due, s.ran = interval, false
	defer func() { s.due, s.ran = 0, false }()
	rep, err := s.Sweep(p, apply)
	if !s.ran && errors.Is(err, deskkit.ErrLockBusy) {
		return rep, false, nil
	}
	return rep, s.ran, err
}

// lastSweep reads the periodic maintenance stamp; a missing or damaged stamp reads as due.
func (s *Store) lastSweep() (time.Time, error) {
	b, err := s.read(maintenanceStampName, 64)
	if err != nil {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339Nano, string(b))
}

// lastAttempt reads the failed-sweep record: when the last one ran and how many failed
// in a row. A missing or damaged record reads as no failure.
func (s *Store) lastAttempt() (time.Time, int, error) {
	b, err := s.read(maintenanceAttemptName, 64)
	if err != nil {
		return time.Time{}, 0, err
	}
	stamp, count, _ := strings.Cut(string(b), " ")
	n, err := strconv.Atoi(count)
	if err != nil || n < 1 {
		return time.Time{}, 0, errors.New("damaged maintenance attempt record")
	}
	at, err := time.Parse(time.RFC3339Nano, stamp)
	return at, n, err
}

// retryDelay is how long after the nth failed sweep in a row no supervisor may start
// another: MaintenanceRetry, doubled for each failure after the first, never above
// interval. The doubling saturates at interval before it can overflow, so no failure
// count or interval yields a zero, negative or spinning delay.
func retryDelay(n int, interval time.Duration) time.Duration {
	wait := MaintenanceRetry
	if wait <= 0 {
		return interval
	}
	for i := 1; i < n && wait < interval; i++ {
		if wait > interval/2 {
			return interval
		}
		wait *= 2
	}
	return min(wait, interval)
}

// Sweep holds a root lease and each candidate's execution lease across inspection and
// deletion. OpenRoot confines destructive operations to the scratch root, and
// removeConfined to the directories the sweep pinned while planning: a path that
// became a link, or names a different directory or file since, fails the removal.
// Age is retention policy, NEVER liveness proof. Missing child enrollment fails closed.
func (s *Store) Sweep(p Policy, apply bool) (rep Report, err error) {
	rep = Report{Apply: apply, Entries: []Entry{}}
	if p.MaxAge < 0 || p.MaxBytes < 0 {
		return rep, errors.New("negative scratch budget")
	}
	if s.scanLimit == 0 {
		limit, err := deskkit.MaintenanceEntryLimit()
		if err != nil {
			rep.Partial = true
			return rep, err
		}
		s.scanLimit = limit
		defer func() { s.scanLimit = 0 }()
	}
	s.dropHolders()
	s.redirects = nil
	if s.servers != nil {
		defer func() { rep.Asked = s.servers.asked }()
	}
	// Maintenance serializes other maintenance, never admission. Task leases
	// protect candidates while recursive accounting runs outside the root lock.
	maintenance, err := s.lock(maintenanceLockName)
	if err != nil {
		return rep, err
	}
	defer maintenance.Close()
	if s.due > 0 {
		last, lastErr := s.lastSweep()
		if lastErr == nil && !last.After(time.Now()) && time.Since(last) < s.due {
			return rep, nil
		}
		// A failed attempt older than the last finished sweep is stale: the stamp
		// supersedes it even if its removal below did not complete.
		failures := 0
		if at, n, attemptErr := s.lastAttempt(); attemptErr == nil && !at.After(time.Now()) && (lastErr != nil || at.After(last)) {
			if time.Since(at) < retryDelay(n, s.due) {
				return rep, nil
			}
			failures = n
		}
		s.ran = true
		// The stamp records a finished sweep, written under the same lease. A failed
		// or partial sweep leaves the previous stamp and records the attempt instead,
		// so no supervisor sweeps again before the retry delay, which grows with each
		// failure in a row up to the interval, and siblings never retry all at once.
		// The supervisor that ran the failing sweep itself waits a whole interval;
		// a sibling whose own wait ends first runs the retry. A stopped sweep records nothing: stopping is not a
		// failure of the tree, and the next supervisor's check simply finds it due.
		defer func() {
			now := time.Now().UTC().Format(time.RFC3339Nano)
			if err == nil && !rep.Partial {
				if err = s.atomic(maintenanceStampName, []byte(now)); err == nil {
					_ = s.root.Remove(maintenanceAttemptName)
				}
			} else if s.stopped() == nil {
				err = errors.Join(err, s.atomic(maintenanceAttemptName, []byte(now+" "+strconv.Itoa(failures+1))))
			}
		}()
	}
	lock, err := s.sweepLock()
	if err != nil {
		return rep, err
	}
	f, err := s.root.Open(".")
	var entries []fs.DirEntry
	if err == nil {
		entries, err = deskkit.ReadDirBounded(f, s.inventoryLimit())
		f.Close()
	}
	lock.Release()
	if err != nil {
		rep.Partial = true
		return rep, err
	}
	type candidate struct {
		r          Record
		observed   Record
		entry      int
		size, work int64
		growth     int64
		lease      *os.File
		// build lists the disposable build output of an abandoned unacknowledged
		// task; such a candidate loses only these paths, never its record or tail.
		build []string
		// whole marks a finished task whose every work entry without Git data is
		// reclaimed, not only its build output.
		whole bool
		// more marks a work dir wider than one bounded batch: this sweep plans the
		// first batch only and a later sweep takes the rest.
		more bool
		// git lists the entries of build that hold Git data proved to be elsewhere
		// (judgeGit); the proof is repeated right before removal.
		git []string
		// mounted counts the entries kept for a file system mounted inside them.
		mounted int
		// ignored counts, by entry, the files its repositories ignore.
		ignored map[string]int
		// used counts the entries a repository that stays needs.
		used int
		// dropped marks a candidate of which nothing may go.
		dropped bool
		// seen pins the identities planning observed at every path deletion opens.
		seen pins
	}
	var candidates []candidate
	var errs []error
	// contained names each entry whose inspection failed: too deep to walk, an
	// unreadable directory, or one that changed while it was read. Such an entry is
	// itself kept, and the sweep reports partial, but the rest of the plan stands, so
	// one bad task cannot stop every other task being reclaimed. That is sound because
	// no decision about a task reads another task's tree: each deletion rests on that
	// task's own lease, record and pinned identities, checked again at removal, and
	// the bytes a failed walk hides only lower the totals the budget rules read. A
	// stopped sweep and a fault of the root itself (rootIntact) are never contained.
	var contained []error
	for _, e := range entries {
		if e.Name() == "owner" || e.Name() == "preparation.json" || e.Name() == maintenanceLockName || strings.HasPrefix(e.Name(), maintenanceStampName) || e.Name() == sweepLockName || strings.HasPrefix(e.Name(), sweepLockName+".holder") {
			continue
		}
		// Identities are pinned before anything is measured, so deletion can prove it
		// opens the very directories this plan inspected.
		seen := pins{}
		pinErr := s.pin(seen, e.Name())
		size, _, sizeErr := s.measure(e.Name())
		mounts := s.mounts
		overLimit := pinErr == nil && errors.Is(sizeErr, deskkit.ErrScanLimit)
		sizeErr = errors.Join(sizeErr, pinErr)
		// An over-limit entry's bytes are what the walk counted before it stopped: a
		// lower bound, so the budget arithmetic below can only under-reclaim.
		row := Entry{ID: e.Name(), Action: "keep", Bytes: size}
		rep.Bytes += size
		r, readErr := s.record(e.Name())
		if readErr != nil {
			row.Reason = "unverified ownership; inventory only"
			if overLimit {
				row.Reason = overLimitReason
				contained = append(contained, fmt.Errorf("%s: %w", e.Name(), sizeErr))
			} else if sizeErr != nil {
				row.Reason = "could-not-check unverified tree"
				contained = append(contained, fmt.Errorf("%s: %w", e.Name(), sizeErr))
			}
		} else {
			lease, lockErr := s.lockTask(r)
			if errors.Is(lockErr, errNoLease) {
				row.Reason = "could-not-check: " + lockErr.Error()
			} else if lockErr != nil {
				row.Reason = "live or unavailable execution lease"
			} else {
				// A dead desk is recognised before its tree is judged, so an unreadable
				// tree never delays the start of its grace.
				alive, wouldRecognise := "", false
				_, receiptErr := s.receipt(e.Name())
				if r.State == "running" && receiptErr != nil {
					before := r
					var recogniseErr error
					if r, alive, recogniseErr = s.recognise(r, apply); recogniseErr != nil {
						alive = "the desk ended, but that could not be recorded: " + recogniseErr.Error()
						contained = append(contained, fmt.Errorf("%s: %w", e.Name(), recogniseErr))
					} else if alive == "" && !apply {
						alive = "the desk ended; an applied sweep records that and starts its handoff grace"
						wouldRecognise = true
					}
					if r != before {
						old, _ := json.Marshal(before)
						now, _ := json.Marshal(r)
						size += int64(len(now) - len(old))
						rep.Bytes, row.Bytes = rep.Bytes+size-row.Bytes, size
					}
				}
				// Removal opens a directory its owner had closed to itself (mode 0000);
				// measuring must too, or a task that may be removed stays for ever.
				if apply && pinErr == nil && errors.Is(sizeErr, fs.ErrPermission) && s.disposable(r, receiptErr == nil) {
					if openErr := s.openWork(r.ID); openErr != nil {
						sizeErr = errors.Join(sizeErr, openErr)
					} else {
						size, _, sizeErr = s.measure(e.Name())
						mounts = s.mounts
						rep.Bytes, row.Bytes = rep.Bytes+size-row.Bytes, size
						overLimit = errors.Is(sizeErr, deskkit.ErrScanLimit)
					}
				}
				var work int64
				walkErr := s.pin(seen, r.ID+"/work")
				if r.State != "resumable" {
					if _, e := s.receipt(r.ID); e == nil && sizeErr == nil {
						var measureErr error
						work, _, measureErr = s.measure(r.ID + "/work")
						walkErr = errors.Join(walkErr, measureErr)
					}
				}
				// Git data does not hold an acknowledged task: its owner attested the
				// handoff, so the whole tree goes, clones and worktrees included. An
				// unacknowledged task's Git data is judged by abandonedBuild.
				switch {
				case overLimit && walkErr == nil:
					row.Reason = overLimitReason
					contained = append(contained, fmt.Errorf("%s: %w", e.Name(), sizeErr))
				case sizeErr != nil || walkErr != nil:
					row.Reason = "could-not-check tree"
					if alive != "" {
						row.Reason += "; " + alive
					}
					contained = append(contained, fmt.Errorf("%s: %w", e.Name(), errors.Join(sizeErr, walkErr)))
				case r.State == "resumable":
					row.Reason = "resumable task"
				case receiptErr != nil && wouldRecognise:
					// The applied sweep takes nothing yet, so neither does its dry run.
					row.Reason = "unfinished task: " + alive
				case mountedElsewhere(mounts, r.ID+"/work") != "", receiptErr == nil && len(mounts) > 0:
					// Work may go entry by entry only without a receipt; anything else is
					// one removal, which the mount would be part of.
					row.Reason = "another file system is mounted in it; kept until that is unmounted"
					row.Kept = mountRows(r.ID, mounts)
				case receiptErr != nil:
					plan, buildErr := s.abandonedBuild(r, p, seen)
					row.Reason, row.Kept = plan.wait, plan.kept
					row.LooseFiles, row.IgnoredFiles = plan.loose, plan.ignored
					if r.State == "recovered" {
						for _, name := range plan.build[:min(len(plan.build), removesShown)] {
							row.Removes = append(row.Removes, strings.TrimPrefix(name, r.ID+"/work/"))
						}
					}
					if alive != "" {
						row.Reason = "unfinished task: " + alive
					}
					build := plan.build
					if errors.Is(buildErr, errNotRealDir) {
						row.Reason = "workspace is not a real directory; retained"
					} else if buildErr != nil {
						row.Reason = "could-not-check abandoned build output"
						contained = append(contained, fmt.Errorf("%s: %w", e.Name(), buildErr))
					} else if len(build) > 0 {
						candidates = append(candidates, candidate{r: r, observed: r, entry: len(rep.Entries), size: size, work: plan.bytes, lease: lease, build: build, whole: plan.whole, more: plan.more, git: plan.git, mounted: plan.mounted, ignored: plan.ignoredIn, seen: seen})
						rep.Entries = append(rep.Entries, row)
						continue
					}
				default:
					inactive := r.Reaped
					if !inactive {
						inactive, alive = s.ended(r)
					} else if r.State == "recovered" {
						inactive, alive = s.unused(r)
					}
					if !inactive {
						row.Reason = "acknowledged, but child inactivity unproved: " + alive
					} else {
						observed := r
						before, _ := json.Marshal(r)
						r.Reaped = true
						r.Evidence = "acknowledged"
						if r.State == "running" {
							r.State = "recovered"
							r.Finished = time.Now().UTC().Truncate(time.Second)
						}
						after, _ := json.Marshal(r)
						candidates = append(candidates, candidate{r: r, observed: observed, entry: len(rep.Entries), size: size, work: work, growth: int64(len(after) - len(before)), lease: lease, seen: seen})
						rep.Entries = append(rep.Entries, row)
						continue
					}
				}
				lease.Close()
			}
		}
		rep.Entries = append(rep.Entries, row)
	}
	defer func() {
		for _, c := range candidates {
			c.lease.Close()
		}
	}()
	// A stopped sweep and a fault of the scratch root itself grant no reclamation
	// authority, even for earlier fully observed candidates: their leases close
	// through the defer above. A failed inspection of one entry (contained) keeps
	// that entry alone.
	if err := s.stopped(); err != nil {
		errs = append(errs, err)
	}
	if len(contained) > 0 {
		if err := s.rootIntact(); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		rep.Partial = true
		return rep, errors.Join(append(errs, contained...)...)
	}
	// What a repository that stays needs stays with it. A task in the same plan counts as
	// staying: whether it goes is known only once it has gone.
	var scan *useScan
	if len(candidates) > 0 {
		scan = s.lookForUses()
		defer func() { rep.Unread = scan.notRead() }()
		for i := range candidates {
			c := &candidates[i]
			row := &rep.Entries[c.entry]
			keep := scan.used(c.r.ID, removalUnits(c.r.ID, c.build, c.git))
			if len(keep) == 0 {
				continue
			}
			for _, name := range sortedNames(keep) {
				row.Kept = append(row.Kept, keptRow(c.r.ID, name, keep[name]))
				c.used++
			}
			_, whole := keep[c.r.ID+"/work"]
			c.build = slices.DeleteFunc(c.build, func(name string) bool {
				if _, stays := keep[name]; !stays && !whole {
					return false
				}
				n, git, err := s.measure(name)
				if err != nil {
					errs = append(errs, err)
				}
				c.work -= n
				if !git {
					row.LooseFiles -= s.files
				}
				row.IgnoredFiles -= c.ignored[name]
				row.Removes = slices.DeleteFunc(row.Removes, func(shown string) bool { return c.r.ID+"/work/"+shown == name })
				return true
			})
			c.git = slices.DeleteFunc(c.git, func(name string) bool { _, stays := keep[name]; return stays || whole })
			if c.dropped = whole || len(c.build) == 0; c.dropped {
				row.Reason = "nothing reclaimed: " + keptNote(len(row.Kept), c.mounted, c.used)
			}
		}
	}
	// Oldest retained diagnostics leave first. Successful acknowledged tasks need no
	// local evidence; failed/recovered records retain exit status, receipt and bounded tail.
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].r.Created.Before(candidates[j].r.Created) })
	remaining := rep.Bytes
	for _, c := range candidates {
		if c.dropped {
			continue
		}
		remaining -= c.work
		if c.build != nil {
			continue
		}
		if c.r.ExitCode != 0 {
			remaining += c.growth
		}
		if c.r.ExitCode == 0 {
			remaining -= c.size - c.work
		}
	}
	var growthWritten int64
	for _, c := range candidates {
		if c.dropped {
			continue
		}
		row := &rep.Entries[c.entry]
		build := c.build != nil
		entire := !build && (c.r.ExitCode == 0 || time.Since(c.r.Created) > p.MaxAge || remaining > p.MaxBytes)
		target := c.r.ID + "/work"
		planned := c.work
		row.Action = "compact"
		row.Reason = "acknowledged failure; retain bounded diagnostics"
		if build {
			row.Action = "reclaim-build"
			row.Reason = "abandoned unacknowledged task; disposable build output only"
			if c.whole {
				row.Action = "reclaim-work"
				row.Reason = "finished unacknowledged task past its handoff grace; work reclaimed, record and tail kept"
				if c.r.State == "recovered" {
					row.Reason = "desk died without finishing and is past its handoff grace; work reclaimed, record and tail kept" +
						fmt.Sprintf("; with it %d files outside any repository and %d that a repository ignores", row.LooseFiles, row.IgnoredFiles) + s.unseen()
				}
				if len(row.Kept) > 0 {
					row.Reason += "; " + keptNote(len(row.Kept), c.mounted, c.used)
				}
			}
			if c.more {
				row.Reason += "; bounded batch, the rest on a later sweep"
			}
		}
		if entire {
			target = c.r.ID
			planned = c.size
			row.Action = "remove"
			row.Reason = "acknowledged success or expired/over-budget diagnostics"
			if c.r.ExitCode != 0 {
				remaining -= c.size - c.work + c.growth
			}
		}
		if !apply {
			continue
		}
		if err = s.stopped(); err != nil {
			row.Action, row.Reason = "keep", "maintenance stopped"
			errs = append(errs, err)
			continue
		}
		// Revalidate the tree under the task lease, outside admission's root
		// lock. No legitimate writer can acquire this task meanwhile. Every
		// planned path must still be inspectable. Git data keeps only the
		// build-output candidate of a task that never finished: an acknowledged
		// task, or a finished one past its handoff grace, loses its Git data too.
		recheck := []string{c.r.ID}
		if build {
			recheck = c.build
		}
		var git bool
		var checkErr error
		var mounts []string
		for _, next := range recheck {
			_, found, e := s.measure(next)
			git, checkErr = git || found, errors.Join(checkErr, e)
			mounts = append(mounts, s.mounts...)
		}
		if len(mounts) > 0 {
			row.Action, row.Reason = "keep", "another file system was mounted in it since the sweep planned it"
			row.Kept = append(row.Kept, mountRows(c.r.ID, mounts)...)
			continue
		}
		git = git && build && !c.whole
		if checkErr != nil || git {
			row.Action, row.Reason = "keep", "Git retention or unknown tree at deletion"
			if checkErr != nil {
				errs = append(errs, checkErr)
			}
			continue
		}
		// A dead desk's proofs are repeated too, whoever released it: a process of it may
		// have appeared only now, and a person may have come back to its repositories.
		if c.r.State == "recovered" || c.observed.State == "running" {
			s.dropHolders()
			if ok, why := s.unused(c.r); !ok {
				row.Action, row.Reason = "keep", "in use: "+why
				continue
			}
		}
		if build && c.whole && c.r.State == "recovered" {
			if keep, _ := s.judgeGit(c.r, c.git); len(keep) > 0 {
				row.Action, row.Reason = "keep", "a repository changed since the sweep planned it"
				for _, name := range sortedNames(keep) {
					row.Kept = append(row.Kept, keptRow(c.r.ID, name, keep[name]))
				}
				continue
			}
		}
		scan = scan.beforeRemoval(c.r.ID)
		if keep := scan.used(c.r.ID, removalUnits(c.r.ID, c.build, c.git)); len(keep) > 0 {
			row.Action, row.Reason = "keep", "a repository that stays came to use it since the sweep planned it"
			for _, name := range sortedNames(keep) {
				row.Kept = append(row.Kept, keptRow(c.r.ID, name, keep[name]))
			}
			continue
		}
		lock, lockErr := s.sweepLock()
		if lockErr != nil {
			errs = append(errs, lockErr)
			row.Action = "error"
			row.Reason = lockErr.Error()
			continue
		}
		current, readErr := s.record(c.r.ID)
		_, receiptErr := s.receipt(c.r.ID)
		owner, ownerErr := s.read("owner", 128)
		// An acknowledged candidate needs its receipt; an abandoned build candidate
		// is admitted only while it still has none (an ack hands it to the rule above).
		acknowledged := receiptErr == nil
		if readErr != nil || current != c.observed || current.State == "resumable" || acknowledged == build || ownerErr != nil || string(owner) != s.owner {
			lock.Release()
			row.Action, row.Reason = "keep", "ownership or evidence changed during maintenance"
			continue
		}
		// Every directory above a deletion target must still be real: a task whose
		// work became a link to a sibling's work would otherwise delete the sibling's
		// files under this task's lease. Every target and every directory above it must
		// also still be the one planning pinned, so a sibling's real directory renamed
		// into place is not deleted either. Both are checked before any record write or
		// removal, so such a task is kept with a reason. The lock is released before
		// removal; removeConfined repeats the identity proof on the handles it deletes
		// through, so a link or rename after this check fails the removal instead of
		// redirecting it.
		targets := []string{c.r.ID + "/work"}
		if entire {
			targets = append(targets, target)
		}
		if build {
			targets = c.build
		}
		var linkErr error
		for _, next := range targets {
			linkErr = errors.Join(linkErr, s.realDir(filepath.Dir(next)))
		}
		if linkErr != nil {
			lock.Release()
			row.Action, row.Reason = "keep", "workspace is not a real directory at deletion"
			continue
		}
		var movedErr error
		for _, next := range targets {
			movedErr = errors.Join(movedErr, s.pin(c.seen, next))
		}
		if movedErr != nil {
			lock.Release()
			row.Action, row.Reason = "keep", "workspace changed since the sweep planned it"
			errs = append(errs, movedErr)
			continue
		}
		if !entire && !build {
			if err = s.save(c.r); err != nil {
				row.Action = "error"
				row.Reason = err.Error()
				errs = append(errs, err)
				lock.Release()
				continue
			}
			growthWritten += c.growth
		}
		lock.Release()
		// Remove the workspace before retiring its ownership record and receipt.
		// RemoveAll(task) may otherwise unlink record.json first and fail on a
		// workspace file, leaving a large tree that no later sweep may authorize.
		for _, next := range targets {
			if next == targets[0] { // every proved Git entry gets its new name before anything goes
				if err = s.setAside(c.r.ID, c.git, c.build, c.seen); err != nil {
					break
				}
				next = targets[0] // the new name, if this is one of them
			}
			if err = s.remove(next, c.seen); err != nil {
				break
			}
		}
		if err != nil {
			var left int64
			var measureErr error
			for _, rest := range c.build {
				n, _, e := s.measure(rest)
				left, measureErr = left+n, errors.Join(measureErr, e)
			}
			if !build {
				left, _, measureErr = s.measure(target)
			}
			if measureErr == nil {
				row.Reclaimed = planned - left
				if row.Reclaimed < 0 {
					row.Reclaimed = 0
				}
			}
			row.Action = "error"
			row.Reason = err.Error()
			errs = append(errs, err)
		} else {
			row.Reclaimed = planned
		}
		rep.Reclaimed += row.Reclaimed
	}
	for i := range rep.Entries {
		if rep.Entries[i].Action == "keep" {
			rep.Entries[i].Removes = nil // planned, and then kept after all
		}
	}
	errs = append(errs, contained...)
	rep.Partial = len(errs) > 0
	if apply {
		rep.OverBudget = rep.Bytes+growthWritten-rep.Reclaimed > p.MaxBytes
	} else {
		rep.OverBudget = remaining > p.MaxBytes
	}
	return rep, errors.Join(errs...)
}
func (s *Store) measure(name string) (size int64, git bool, err error) {
	s.walks++
	s.mounts = nil
	st, err := s.root.Lstat(name)
	if os.IsNotExist(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return 0, false, nil
	}
	volumes, err := s.probeVolumes(s.root)
	if err != nil {
		return 0, false, err
	}
	defer func() { err = errors.Join(err, volumes.Close()) }()
	var n int64
	s.files = 0
	// The walk pages through the tree rather than giving up at the inventory bound:
	// it retains only a byte count, so a task holding a large build cache is measured
	// in full. Only the fixed depth bound still stops it (overLimitReason).
	err = deskkit.PagedWalkDir(s.root.FS(), name, s.inventoryLimit(), s.stopped, func(p string, d fs.DirEntry, err error) error {
		if os.IsNotExist(err) && p == name {
			return nil
		}
		if err != nil {
			return err
		}
		if err := s.stopped(); err != nil {
			return err
		}
		// What is mounted here is none of the task's: noted, not counted and not entered.
		if err := volumes.check(p); errors.Is(err, errMounted) {
			if s.mounts = append(s.mounts, p); d.IsDir() {
				return fs.SkipDir
			}
			return nil
		} else if err != nil {
			return err
		}
		marked, err := s.gitMarker(p, d.Name())
		if err != nil {
			return err
		}
		if marked {
			git = true
		}
		st, err := d.Info()
		if err != nil {
			return err
		}
		if st.Mode().IsRegular() {
			n += st.Size()
		}
		if !st.IsDir() {
			s.files++
		}
		return nil
	})
	return n, git, err
}

// abandonedPlan is what abandonedBuild lets a sweep take from one unacknowledged task.
type abandonedPlan struct {
	build []string // reclaimable work entries, slash paths from the root
	git   []string // those of build that hold Git data proved to be elsewhere
	kept  []string // entries kept for their Git data, for the report
	bytes int64    // size of build
	whole bool     // every entry is a candidate, not only build output
	more  bool     // work holds more entries than one sweep examines
	wait  string   // why nothing, or no more, is reclaimed
	// files that go unjudged: outside any repository, and ignored by one
	loose, ignored int
	ignoredIn      map[string]int // ignored, by entry
	mounted        int            // those of kept with another file system mounted inside
}

// abandonedBuild names the reclaimable work entries of a task that never reached an
// evidence receipt. The caller already holds the task's execution lease, so its owner is
// gone; its processes must be reaped or proved gone (ended). Three rules follow.
//
//   - A finished task (failed, or pending a handoff that never came) qualifies once
//     quiet past HandoffGrace, and every entry directly under work/ is a candidate
//     (whole), Git data included: verifier clones and scratch worktrees are disposable,
//     and work that mattered was pushed before the session ended.
//   - A dead desk (recovered: killed, or unable to record its end) qualifies past the same
//     grace, counted from its recognition. A crash is no handoff, so an entry that
//     holds Git data goes only when judgeGit proves everything in it pushed and clean.
//   - A task whose desk is not proved ended qualifies at the retention age, and only
//     entries whose name buildOutput accepts and that hold no Git data are candidates.
//
// Symlinked entries are skipped. An entry that cannot be inspected keeps the task. Each
// entry's identity is pinned in seen before it is measured, and work's identity is
// verified against seen. The record, the receipt and the output tail are never
// candidates.
//
// At most inventoryLimit entries are examined (pinned) per task per sweep, so the
// retained candidate state stays within the maintenance budget however wide work is.
// When work holds more, more is true: this sweep reclaims that bounded batch and a
// later sweep takes the rest.
func (s *Store) abandonedBuild(r Record, p Policy, seen pins) (abandonedPlan, error) {
	last := r.Created
	if r.Finished.After(last) {
		last = r.Finished
	}
	// The grace is its own floor: a zero retention age never skips it.
	dead := r.State == "recovered"
	plan := abandonedPlan{whole: r.State == "failed" || r.State == "pending" || dead}
	age := p.MaxAge
	if plan.whole {
		age = HandoffGrace
	}
	if time.Since(last) <= age {
		plan.wait = "pending evidence handoff; work kept until " + last.Add(age).UTC().Format(time.RFC3339)
		if dead {
			plan.wait = "desk died without finishing; work kept until " + last.Add(age).UTC().Format(time.RFC3339)
		}
		return plan, nil
	}
	quiet := r.Reaped
	if !quiet {
		quiet, plan.wait = s.ended(r)
		// A task still called running may lose build output although its supervisor is
		// not proved gone, but never to a process that may be using it.
		if !quiet && !plan.whole && r.ChildGroup > 0 {
			if empty, err := s.sys.group(r.ChildGroup); err == nil && empty {
				quiet, plan.wait = s.unused(r)
			}
		}
	} else if dead || r.State == "running" {
		quiet, plan.wait = s.unused(r)
	}
	if !quiet {
		plan.wait = "no evidence handoff, and its processes are not proved gone: " + plan.wait
		return plan, nil
	}
	plan.wait = "no evidence handoff; nothing reclaimable is left, record and tail kept"
	// os.Root follows a link that stays inside the root: a work that is a link to a
	// sibling's work must not list, measure or plan the sibling's build output.
	err := s.realDir(r.ID + "/work")
	if os.IsNotExist(err) {
		return plan, nil
	}
	if err == nil {
		err = s.pin(seen, r.ID+"/work")
	}
	if err != nil {
		return plan, err
	}
	f, err := s.root.Open(r.ID + "/work")
	if err != nil {
		return plan, err
	}
	defer f.Close()
	var repos []string
	sizes := map[string]int64{}
	rootRepo := false
	// work is listed a page at a time and at most limit entries are examined, so
	// the pins and names this plan retains stay within the maintenance budget. A
	// wider work dir is reclaimed one bounded batch per sweep.
	limit, examined := s.inventoryLimit(), 0
list:
	for {
		entries, err := f.ReadDir(limit)
		for _, e := range entries {
			if !plan.whole && !buildOutput(e.Name()) || e.Type()&fs.ModeSymlink != 0 {
				continue
			}
			if examined >= limit {
				plan.more = true
				break list
			}
			examined++
			name := r.ID + "/work/" + e.Name()
			if err := s.pin(seen, name); err != nil {
				return plan, err
			}
			n, git, err := s.measure(name)
			if err != nil {
				return plan, err
			}
			if len(s.mounts) > 0 {
				plan.kept = append(plan.kept, keptRow(r.ID, name, mountReason(strings.TrimPrefix(s.mounts[0], r.ID+"/work/"))))
				plan.mounted++
				continue
			}
			if git && !plan.whole {
				continue
			}
			if git && dead {
				repos = append(repos, name)
				sizes[name] = n
				continue
			}
			plan.build = append(plan.build, name)
			plan.bytes += n
			plan.loose += s.files
		}
		if err == io.EOF || err == nil && len(entries) == 0 {
			break
		}
		if err != nil {
			return plan, err
		}
		if err := s.stopped(); err != nil {
			return plan, err
		}
	}
	if plan.mounted > 0 {
		plan.wait = "no evidence handoff; " + keptNote(len(plan.kept), plan.mounted, 0)
	}
	if !dead {
		return plan, nil
	}
	// A work dir that is itself a repository is one unit: its files are that
	// repository's working tree, whichever batch lists its metadata.
	if rootRepo, err = s.rootRepo(r.ID + "/work"); err != nil {
		return plan, err
	}
	judged, entries := repos, repos
	if rootRepo {
		judged = []string{r.ID + "/work"}
	}
	keep, ignored := s.judgeGit(r, judged)
	plan.ignoredIn = ignored
	for _, name := range judged {
		if why := keep[name]; why != "" {
			plan.kept = append(plan.kept, keptRow(r.ID, name, why))
			continue
		}
		plan.git = append(plan.git, name)
		plan.ignored += ignored[name]
		if !rootRepo {
			plan.build = append(plan.build, name)
			plan.bytes += sizes[name]
		}
	}
	if rootRepo && len(plan.kept) > 0 {
		plan.build, plan.git, plan.bytes, plan.more, plan.loose = nil, nil, 0, false, 0
	} else if rootRepo {
		plan.loose = 0 // they are that repository's own files
		for _, name := range entries {
			plan.build = append(plan.build, name)
			plan.bytes += sizes[name]
		}
	}
	if len(plan.kept) > 0 {
		plan.wait = "desk died without finishing; " + keptNote(len(plan.kept), plan.mounted, 0) + " until a person deals with them"
	}
	return plan, nil
}

// keptNote words how many entries stay: mounted of them for a mount, used of them for a
// repository that stays.
func keptNote(kept, mounted, used int) string {
	var notes []string
	if git := kept - mounted - used; git > 0 {
		notes = append(notes, fmt.Sprintf("%d entries with Git data not proved pushed kept", git))
	}
	if mounted > 0 {
		notes = append(notes, fmt.Sprintf("%d entries with another file system mounted inside kept", mounted))
	}
	if used > 0 {
		notes = append(notes, fmt.Sprintf("%d entries that a repository which stays uses kept", used))
	}
	return strings.Join(notes, "; ")
}

func mountRows(id string, mounts []string) []string {
	var rows []string
	for _, m := range mounts[:min(len(mounts), removesShown)] {
		if work := id + "/work"; m != work && !strings.HasPrefix(m, work+"/") {
			rows = append(rows, "the task itself: "+mountReason(m))
		} else {
			rows = append(rows, keptRow(id, m, "another file system is mounted there; unmount it first"))
		}
	}
	return rows
}

// removalUnits are the paths one candidate takes, each of which stays whole if anything in
// it is needed: the entries of its plan, or the work dir, of a handed-off task and of one that is
// itself a repository.
func removalUnits(id string, build, git []string) []string {
	if build == nil || slices.Contains(git, id+"/work") {
		return []string{id + "/work"}
	}
	return build
}

// removesShown bounds how many removed entries one row names.
const removesShown = 200

// setAside renames each proved Git entry of c right before its removal. A removal that is
// cut short leaves a repository no later sweep could judge; the new name and the task's
// record of it (finishing) carry the proof. Of a work dir that is itself a repository only
// its .git is renamed: without it the rest is ordinary work. The pins move with the names, so a file swapped in before
// the rename still fails its removal.
func (s *Store) setAside(id string, git, build []string, seen pins) error {
	names := slices.Clone(git)
	for i, name := range names {
		if name == id+"/work" {
			names[i] = name + "/.git"
			if _, err := s.root.Lstat(names[i]); errors.Is(err, os.ErrNotExist) {
				names[i] = name + "/HEAD" // bare: without these two the rest is no repository
				names = append(names, name+"/objects")
			}
		}
	}
	if len(names) > 0 {
		// On a full disk this fails. Then only a removal that is cut short is not finished later.
		_ = s.noteRemoving(id, names, seen)
	}
	for _, name := range names {
		if strings.HasSuffix(name, removingSuffix) {
			continue
		}
		if err := s.renameAside(name, seen); err != nil {
			return err
		}
		if st, ok := seen[name]; ok {
			seen[name+removingSuffix] = st
		}
		for i := range build {
			if build[i] == name {
				build[i] += removingSuffix
			}
		}
	}
	return nil
}

// renameAside renames name inside its pinned parent, which it makes owner-writable when
// that is what refuses it, as removal does.
func (s *Store) renameAside(name string, seen pins) error {
	parts := strings.Split(name, "/")
	want := make([]os.FileInfo, len(parts)-1)
	for i := range want {
		want[i] = seen[strings.Join(parts[:i+1], "/")]
	}
	r, err := s.root.OpenRoot(".")
	if err != nil {
		return err
	}
	parent, err := descend(r, parts[:len(parts)-1], want)
	if err != nil {
		return err
	}
	leaf := parts[len(parts)-1]
	err = withWritableParent(parent, func() error { return parent.Rename(leaf, leaf+removingSuffix) })
	return errors.Join(err, parent.Close()) // either one stops the removal
}

// rootRepo reports that a work dir is itself a repository, plain or bare.
func (s *Store) rootRepo(work string) (bool, error) {
	for _, name := range []string{".git", "HEAD", "objects"} {
		if _, err := s.root.Lstat(work + "/" + name); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return false, err
		}
		if marked, err := s.gitMarker(work+"/"+name, name); marked || err != nil {
			return marked, err
		}
	}
	return false, nil
}

func keptRow(id, name, why string) string {
	if name == id+"/work" {
		return "the work dir itself: " + why
	}
	return strings.TrimPrefix(name, id+"/work/") + ": " + why
}

func sortedNames(m map[string]string) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// disposable reports a task whose work this sweep may remove, by the same rules the
// plan applies, so a directory it closed to its owner may be opened for that.
func (s *Store) disposable(r Record, acknowledged bool) bool {
	if r.State == "resumable" || !acknowledged && (r.State == "running" || time.Since(r.Finished) <= HandoffGrace) {
		return false
	}
	if r.Reaped {
		return true
	}
	gone, _ := s.ended(r)
	return gone
}

// openWork gives the owner read and search access to every directory of a disposable
// task's work dir that denies it. Like removal it works through the confined root, follows
// no link, changes directories only and adds only the owner's bits.
func (s *Store) openWork(id string) error {
	if err := s.realDir(id + "/work"); err != nil {
		return err
	}
	volumes, err := s.probeVolumes(s.root)
	if err != nil {
		return err
	}
	return errors.Join(s.openDirs(volumes, id+"/work", 0), volumes.Close())
}

func (s *Store) openDirs(volumes *volumeProbe, name string, depth int) (err error) {
	if depth > 64 { // the walk that follows stops there too
		return deskkit.ErrScanDepth
	}
	if err := s.stopped(); err != nil {
		return err
	}
	st, err := s.root.Lstat(name)
	if err != nil || !st.IsDir() {
		return err
	}
	if err := volumes.check(name); errors.Is(err, errMounted) {
		return nil // not the task's; the walk that follows notes it
	} else if err != nil {
		return err
	}
	if st.Mode().Perm()&0o500 != 0o500 {
		if err := s.root.Chmod(name, ownerRWX(st.Mode())); err != nil {
			return err
		}
	}
	f, err := s.root.Open(name)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }() // an error keeps the task
	for {
		page, err := f.ReadDir(1024)
		for _, e := range page {
			if e.IsDir() {
				if err := s.openDirs(volumes, name+"/"+e.Name(), depth+1); err != nil {
					return err
				}
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// rootIntact proves that the scratch root still answers and that its path still names the
// directory this handle opened. Without that, a failed inspection may be the root's.
func (s *Store) rootIntact() error {
	open, err := s.root.Stat(".")
	if err != nil {
		return fmt.Errorf("scratch root: %w", err)
	}
	named, err := os.Lstat(s.Path)
	if err != nil {
		return fmt.Errorf("scratch root: %w", err)
	}
	if !os.SameFile(open, named) {
		return errors.New("scratch root was replaced during the sweep")
	}
	return nil
}

// HandoffGrace is how long a finished task's work dir waits for its owner's
// evidence handoff before maintenance reclaims it, whatever the retention age. For a
// dead desk it runs from the moment its end was recognised.
var HandoffGrace = 24 * time.Hour

// RemovalPages bounds how many pages of entries one removal empties from a single
// directory: up to RemovalPages × the inventory limit entries. A directory still not
// empty after that fails the removal with errRefilled, and a later sweep continues.
var RemovalPages = 64

var errRefilled = errors.New("scratch directory still not empty after the removal page bound; retried on a later sweep")

// overLimitReason keeps an entry whose walk ran past the fixed directory depth. Its
// size and Git content are unknown, so it is never reclaimed by this sweep. A wide
// tree is no longer a reason: measure pages through it.
const overLimitReason = "over the maintenance inventory limit (directory depth); not measured, retained (a tree past the depth limit needs owner-assisted layout correction)"

var errNotRealDir = errors.New("scratch path crosses a link or non-directory")

// realDir proves dir and every directory above it inside the scratch root is a real
// directory, one Lstat per component. os.Root confines a path to the root but follows
// a link that stays inside it, so without this one task's path can name a sibling's
// files. Abandoned-build planning and every deletion target's parent pass through it
// under the sweep lock; removeConfined repeats the proof on open handles after it,
// against the identities pin recorded.
func (s *Store) realDir(dir string) error {
	if dir == "." {
		return nil
	}
	parts := strings.Split(filepath.ToSlash(dir), "/")
	for i := range parts {
		st, err := s.root.Lstat(strings.Join(parts[:i+1], "/"))
		if err != nil {
			return err
		}
		if !st.IsDir() {
			return errNotRealDir
		}
	}
	return nil
}

// buildOutput is the closed set of compiler and binary output names an abandoned task
// may lose. Widening it needs its own retention decision. It is the Go toolchain's
// work directory, go-build plus decimal digits, and any <tool>-bin-<suffix> name with
// both parts non-empty, the shape of an os.MkdirTemp("", "<tool>-bin-") directory for
// built test or tool binaries. go-builder/, go-build-notes/, cellctl-bin-/ and
// -bin-x/ are ordinary work and stay. Git data inside a matching entry still keeps it.
func buildOutput(name string) bool {
	if digits, ok := strings.CutPrefix(name, "go-build"); ok && digits != "" && strings.Trim(digits, "0123456789") == "" {
		return true
	}
	tool, suffix, ok := strings.Cut(name, "-bin-")
	return ok && tool != "" && suffix != ""
}

// removeConfined is the single destruction boundary. It reaches target's parent one
// proved directory at a time from the scratch root (descend), each open handle
// required to be the directory seen pinned for it while planning, and removes the last
// component relative to that open directory, so it holds after the sweep lock is
// released. A component swapped for a link, or a different directory renamed onto a
// pinned name, fails the removal instead of redirecting it. The last component must
// be the file seen pinned: a directory is opened, proved by its handle and emptied
// through it, then removed only while empty; anything else, a link included, is
// unlinked itself, never followed. What the code does not prove: a file renamed onto
// the last name between its identity check and the unlink, or an empty directory
// renamed there before the final empty-only removal, is removed in its place, and
// entries moved into a pinned directory are emptied with it.
func (s *Store) removeConfined(target string, seen pins) (err error) {
	parts := strings.Split(filepath.ToSlash(filepath.Clean(target)), "/")
	want := make([]os.FileInfo, len(parts))
	for i := range parts {
		st, ok := seen[strings.Join(parts[:i+1], "/")]
		if !ok {
			return errors.New("removal target was not pinned while planning")
		}
		want[i] = st
	}
	r, err := s.root.OpenRoot(".")
	if err != nil {
		return err
	}
	if r, err = descend(r, parts[:len(parts)-1], want[:len(want)-1]); err != nil {
		return err
	}
	parent := r
	defer parent.Close()
	volumes, err := s.probeVolumes(parent)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, volumes.Close()) }()
	if err := volumes.check("."); err != nil {
		return err
	}
	leaf, pinned := parts[len(parts)-1], want[len(want)-1]
	st, err := parent.Lstat(leaf)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if pinned == nil || !os.SameFile(pinned, st) {
		return errChanged
	}
	// The directory is emptied a page at a time: a work dir wider than the
	// inventory bound is removed in full rather than refused at the bound. The
	// number of pages is bounded too, so a directory something keeps refilling
	// fails this removal (reported, retried by a later sweep) instead of looping.
	return s.removeTree(parent, volumes, leaf, st, RemovalPages)
}

// removeTree removes name, which st describes, from the open directory parent. It never
// leaves the scratch root's file system: each directory is opened first and the handle is
// asked where it lies, so a file system mounted on that name later is not what the handle
// empties. An unlink cannot cross one: it takes the name, never what is mounted there.
// Every step works on an open handle, so no link is followed. maxPages bounds how often the
// directory is listed again, 0 without a bound.
//
// Go's module cache marks its directories 0555 on purpose, and a tool may close one to its
// owner (0000), so a directory of the tree is made owner-writable when its mode would
// refuse the removal. A file's own mode never blocks its unlink.
func (s *Store) removeTree(parent *os.Root, volumes *volumeProbe, name string, st os.FileInfo, maxPages int) (err error) {
	if err := volumes.check(name); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if !st.IsDir() {
		return withWritableParent(parent, func() error { return parent.Remove(name) })
	}
	if st.Mode().Perm()&0o700 != 0o700 {
		if err := parent.Chmod(name, ownerRWX(st.Mode())); err != nil {
			return err
		}
	}
	dir, err := parent.OpenRoot(".")
	if err != nil {
		return err
	}
	if dir, err = descend(dir, []string{name}, []os.FileInfo{st}); err != nil {
		return err
	}
	if err = errors.Join(s.emptyDir(dir, maxPages), dir.Close()); err != nil {
		return err
	}
	return withWritableParent(parent, func() error { return removeEmptyDir(parent, name) })
}

// emptyDir removes everything in the open directory dir. One entry that cannot go does not
// stop the rest of its page, but a mount does.
func (s *Store) emptyDir(dir *os.Root, maxPages int) (err error) {
	volumes, err := s.probeVolumes(dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, volumes.Close()) }()
	if err := volumes.check("."); err != nil {
		return err
	}
	for pages := 0; ; pages++ {
		f, err := dir.Open(".")
		if err != nil {
			return err
		}
		page, err := f.ReadDir(s.inventoryLimit())
		err = errors.Join(err, f.Close())
		if errors.Is(err, io.EOF) || err == nil && len(page) == 0 {
			return nil
		}
		if err == nil && maxPages > 0 && pages >= maxPages {
			err = errRefilled
		}
		if err != nil {
			return err
		}
		var failed error
		for _, e := range page {
			st, err := dir.Lstat(e.Name())
			if os.IsNotExist(err) {
				continue
			}
			if err == nil {
				err = s.removeTree(dir, volumes, e.Name(), st, 0)
			}
			if errors.Is(err, errMounted) {
				return err
			}
			if err != nil && failed == nil {
				failed = err
			}
		}
		if err := errors.Join(failed, s.stopped()); err != nil {
			return err
		}
	}
}

// withWritableParent runs an unlink in parent, making parent (the root it is held
// through, never a path) owner-writable and retrying once if a read-only parent
// refused it, so a 0555 work dir does not fail the same entry every sweep.
func withWritableParent(parent *os.Root, unlink func() error) error {
	err := unlink()
	if err == nil || !errors.Is(err, fs.ErrPermission) {
		return err
	}
	st, statErr := parent.Stat(".")
	if statErr != nil || st.Mode().Perm()&0o700 == 0o700 {
		return err
	}
	if chErr := parent.Chmod(".", ownerRWX(st.Mode())); chErr != nil {
		return errors.Join(err, chErr)
	}
	return unlink()
}

// ownerRWX is m with owner rwx added and setuid, setgid and sticky kept: Perm()
// alone would clear those bits on a chmod.
func ownerRWX(m fs.FileMode) fs.FileMode {
	return m&(fs.ModePerm|fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky) | 0o700
}

// gitMarker is a conservative filesystem classifier, not repository admission.
// Partial/damaged repositories still contain required data. Do not run Git,
// follow metadata links or require config parsing to decide whether to retain it.
func (s *Store) gitMarker(path, name string) (bool, error) {
	if metadataPath(name) || foreignRepo(name) {
		return true, nil
	}
	if name == "objects" {
		return s.headless(path)
	}
	if !strings.EqualFold(name, "HEAD") {
		return false, nil
	}
	// HEAD plus repository storage/reference markers identifies bare repositories
	// and detached Git directories independently of their enclosing directory name.
	for _, sibling := range []string{"objects", "refs", "packed-refs", "reftable", "commondir"} {
		_, err := s.root.Lstat(filepath.Join(filepath.Dir(path), sibling))
		if err == nil {
			return true, nil
		}
		if !os.IsNotExist(err) {
			return false, err
		}
	}
	return false, nil
}

// headless reports that objects is the store of a bare repository that lost its HEAD.
func (s *Store) headless(objects string) (bool, error) {
	dir := filepath.Dir(objects)
	there := func(name string) (bool, error) {
		_, err := s.root.Lstat(filepath.Join(dir, name))
		if os.IsNotExist(err) {
			return false, nil
		}
		return err == nil, err
	}
	head, err := there("HEAD")
	refs, refsErr := there("refs")
	packed, packedErr := there("packed-refs")
	if err = errors.Join(err, refsErr, packedErr); err != nil || head || !refs && !packed {
		return false, err
	}
	f, err := s.root.Open(objects)
	if err != nil {
		return false, err
	}
	entries, err := f.ReadDir(-1)
	return slices.ContainsFunc(entries, storeName), errors.Join(err, f.Close())
}

// Inventory is intentionally read-only and has no adoption or deletion flag. Legacy
// directories have no enrollment proof and cannot be promoted by age or a matching name.
func Inventory(path string) ([]Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	limit, err := deskkit.MaintenanceEntryLimit()
	if err != nil {
		return nil, err
	}
	entries, err := deskkit.ReadDirBounded(f, limit)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, e := range entries {
		out = append(out, Entry{ID: e.Name(), Action: "keep", Reason: "legacy/unmarked; verified ownership required"})
	}
	return out, nil
}

func (s *Store) inventoryLimit() int {
	if s.scanLimit > 0 {
		return s.scanLimit
	}
	return deskkit.MaintenanceEntries
}
