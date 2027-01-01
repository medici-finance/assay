package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The runner-lifecycle transitions behind `pause`, `resume`, `drain` and the per-role `down`.
// The VOCABULARY here is the design: the role states, the transitions and
// their invariants are amendment 21's (docs/proposals/non-ci-architecture/21-cell-operator-surface.md
// §Lifecycle states and transitions). The MECHANISM behind the lifecycle interface is INTERIM:
// today's cell-scoped stop flag (the cadence guard's), the cadence checkpoint, the per-role
// surface receipt and a handoff file under the cell. When the runner lifecycle contract ships,
// interimLifecycle is replaced by an implementation over it and the verbs do not change.

// lifeState is a role's lifecycle state.
type lifeState string

const (
	stateRunning  lifeState = "running"
	statePausing  lifeState = "pausing"
	statePaused   lifeState = "paused"
	stateDraining lifeState = "draining"
	stateDrained  lifeState = "drained"
	stateStopped  lifeState = "stopped"
)

// lifecycleEvent moves a role between states. pause, resume, drain, stop and start are the
// transitions; boundary (the loop reached its next iteration boundary) and idle (no in-flight
// work remains) are the observations that complete pausing and draining.
type lifecycleEvent string

const (
	evPause    lifecycleEvent = "pause"
	evBoundary lifecycleEvent = "boundary"
	evResume   lifecycleEvent = "resume"
	evDrain    lifecycleEvent = "drain"
	evIdle     lifecycleEvent = "idle"
	evStop     lifecycleEvent = "stop"
	evStart    lifecycleEvent = "start"
)

// errIllegalTransition is returned for a transition amendment 21 does not define from a state.
var errIllegalTransition = errors.New("illegal lifecycle transition")

// lifecycleStep is the state machine. A transition it does not list is refused and the state is
// unchanged: resume from stopped is a start, never a resume, and stop needs a paused or drained
// role.
func lifecycleStep(from lifeState, ev lifecycleEvent) (lifeState, error) {
	switch {
	case ev == evPause && from == stateRunning:
		return statePausing, nil
	case ev == evPause && (from == statePausing || from == statePaused):
		return from, nil // idempotent
	case ev == evBoundary && from == statePausing:
		return statePaused, nil
	case ev == evResume && (from == statePausing || from == statePaused || from == stateDraining || from == stateDrained):
		return stateRunning, nil
	case ev == evResume && from == stateRunning:
		return stateRunning, nil // idempotent
	case ev == evDrain && (from == stateRunning || from == statePausing || from == statePaused):
		return stateDraining, nil
	case ev == evIdle && from == stateDraining:
		return stateDrained, nil
	case ev == evStop && (from == statePaused || from == stateDrained):
		return stateStopped, nil
	case ev == evStart && from == stateStopped:
		return stateRunning, nil
	}
	return from, fmt.Errorf("%w: %s from %s", errIllegalTransition, ev, from)
}

// lifecycleRefusal is a transition the interface refused, with the cell-op reason it maps to.
type lifecycleRefusal struct {
	Reason string
	Detail string
}

func (e *lifecycleRefusal) Error() string { return e.Reason + ": " + e.Detail }

func refuseWith(reason, format string, args ...any) error {
	return &lifecycleRefusal{Reason: reason, Detail: fmt.Sprintf(format, args...)}
}

// refusalReason is err's cell-op reason when it is a lifecycle refusal.
func refusalReason(err error) (string, bool) {
	var r *lifecycleRefusal
	if errors.As(err, &r) {
		return r.Reason, true
	}
	return "", false
}

// roleClaim is one dispatch claim a role's session holds.
type roleClaim struct {
	Key, Repo, Item, State, Holder string
}

// idleReading is a role's idle signal, measured per mode. It is a work-safety precondition, not
// a security boundary.
type idleReading struct {
	Role   string
	Mode   string // cadence | interactive | down (no role process holds the lease)
	Busy   []string
	Claims []roleClaim
	// Programs are the processes under the desk that count as its work.
	Programs []int
	// HarnessUnmeasured is true for an interactive role: whether the harness itself has a tool
	// call in flight cannot be measured from outside it today. It is could-not-check, never idle.
	HarnessUnmeasured bool
	Err               error // the reading could not be taken; never idle
}

// measuredIdle: every part that can be measured reads idle.
func (r idleReading) measuredIdle() bool { return r.Err == nil && len(r.Busy) == 0 }

// idle: the whole signal reads idle, harness included. A recorded request needs this.
func (r idleReading) idle() bool { return r.measuredIdle() && !r.HarnessUnmeasured }

func (r idleReading) String() string {
	switch {
	case r.Err != nil:
		return "could-not-check: " + r.Err.Error()
	case len(r.Busy) > 0:
		return "busy: " + strings.Join(r.Busy, "; ")
	case r.HarnessUnmeasured:
		return "no claim and no extra harness child; harness idleness could-not-check (not measured)"
	}
	return "idle"
}

// lifecycle is the one internal transition interface the verbs bind to. Its implementation today
// is interimLifecycle; the runner lifecycle contract replaces it.
type lifecycle interface {
	// PauseAs marks only stops this invocation creates, so that a cycle can
	// release them without lifting pauses set by the operator.
	PauseAs(roles []string, owner string) ([]string, error)
	// ReleaseOwned leaves all other pauses in place and reports roles still paused.
	ReleaseOwned(roles []string, owner string) (kept []string, err error)
	// ReleaseStopped clears matching pauses after a successful per-role stop.
	ReleaseStopped(stopped []string) error
	// cycleBlockingStop identifies any remaining barrier to restarting a role.
	cycleBlockingStop(role, owner string) (flag, why, fix string, err error)
	// Active reports whether the role is up, independently of work in flight.
	Active(role string) (bool, error)
	Claims() ([]roleClaim, error)
	Restart(role string) error
	Heartbeat(role string) (time.Time, error)

	// Pause stops new work for roles (none: the whole cell) from their next iteration boundary.
	// It only ever adds a stop, and is idempotent.
	Pause(roles []string) (created []string, err error)
	// Resume lifts exactly the stops Pause set whose identity still matches, and no other.
	Resume() (lifted, kept []string, err error)
	// ForeignStop validates a stop Pause did not set, for an operator plan naming it.
	ForeignStop(flag string) (string, error)
	// LiftForeign lifts that one named stop; it is reached only from an applied plan.
	LiftForeign(flag string) error
	// Paused reports whether a stop covers role.
	Paused(role string) (bool, error)
	// Idle measures role's idle signal per its mode.
	Idle(role string) idleReading
	// Stop is the per-role stop of a paused or drained role: stop its cadence, re-measure idle,
	// re-verify its surface identity, close that one surface. confirmed is true only on an
	// operator's applied plan, which is what may accept an interactive role's could-not-check
	// harness idleness. force (drain --now, applied) skips the idle re-measure: the plan already
	// listed what is abandoned.
	Stop(role string, confirmed, force bool) (string, error)
	// Handoff collects role's handoff record: the desk's own when it writes one by the deadline,
	// else a fallback naming what cellctl measured. own is false when the desk wrote none.
	Handoff(role string, since time.Time, wait time.Duration, claims []roleClaim, abandoned bool) (where string, own bool, err error)
	// HandoffWritten reports whether role's desk has written its own record since then. It never
	// waits, so one drain can watch every desk at once.
	HandoffWritten(role string, since time.Time) bool
}

// lifecycleProbes are the interim mechanism's outside readings and effects, injectable so tests
// drive the transitions without a live cockpit, forge or process table.
type lifecycleProbes struct {
	claims      func() ([]roleClaim, error)
	cadence     func(role string) (cadenceReading, error)
	stopCadence func(role string) error
	// interactiveOwner and settle are the cell-wide down's wait for an interactive owner the
	// close signals (#6116); nil skips the wait.
	interactiveOwner func(role string) (interactiveOwner, bool, error)
	settle           func(o interactiveOwner, deadline time.Time) error
	// recordSession lists what role's running session has started, before the stop signals
	// anything. The function it returns ends what is left once that session is over, waiting for
	// that until deadline, and returns one line per failure (#7095); nil skips both.
	recordSession func(role string) func(deadline time.Time) []string
	procs         procTable
	cockpit       surfaceCockpit
	now           func() time.Time
	sleep         func(time.Duration)
}

// cadenceReading is what the role's cadence directory says.
type cadenceReading struct {
	Held    bool   // a live process holds the role lease
	Mode    string // cadence | interactive | "" when no owner mode is recorded
	Running bool   // the checkpoint says a pass (or an interactive harness) is running
	Child   int    // the interactive harness child the lease holder recorded
}

// interimLifecycle is the INTERIM mechanism (amendment 21 §Interim mapping):
//   - pause / resume: the cell-scoped stop flag STOP.cell.<cell>[.<role>] in the cell's config
//     home (the flag the cadence guard reads), with every flag pause created recorded in
//     run/lifecycle/pause-record.json;
//   - drain: pause, then the idle signal per mode (the cadence checkpoint; the role's claims and
//     its harness's children);
//   - stop: the per-role `down <cell> <role...>`;
//   - the handoff record: run/handoff/<role>.md under the cell.
type interimLifecycle struct {
	c      *Cell
	probes lifecycleProbes
}

var _ lifecycle = (*interimLifecycle)(nil)

// lifecycleVerbs owns the command policy and clock, but no Cell, probe or stop
// path. Plan creation and application use the same transition contract.
type lifecycleVerbs struct {
	lifecycle
	cell  string
	now   func() time.Time
	sleep func(time.Duration)
}

func (c *Cell) lifecycleVerbs() lifecycleVerbs {
	return lifecycleVerbs{lifecycle: c.lifecycle(), cell: c.Name, now: time.Now, sleep: time.Sleep}
}

func (c *Cell) lifecycle() lifecycle {
	return &interimLifecycle{c: c, probes: c.liveLifecycleProbes()}
}

func (c *Cell) liveLifecycleProbes() lifecycleProbes {
	return lifecycleProbes{
		claims:           c.liveClaims,
		cadence:          c.liveCadence,
		stopCadence:      func(role string) error { return c.stopRoleCadence(role, cadenceStopWait) },
		interactiveOwner: c.interactiveOwner,
		settle:           c.settleInteractiveOwner,
		recordSession: func(role string) func(time.Time) []string {
			s := c.recordRoleSessions([]string{role})
			return func(deadline time.Time) []string {
				left := s.end(deadline)
				c.reportLeftRunning([]string{role})
				return left
			}
		},
		procs:   psTable{},
		cockpit: liveCockpit{},
		now:     time.Now,
		sleep:   time.Sleep,
	}
}

func (l *interimLifecycle) now() time.Time { return l.probes.now() }

// --- pause / resume: the cell-scoped stop flag ---------------------------------------------

// pauseFlag is the interim stop flag for role ("" for the whole cell).
func (l *interimLifecycle) pauseFlag(role string) string {
	loop := ""
	if role != "" {
		loop = role
		if names, known := deskkit.LoopFlagNames(role); known && len(names) > 0 {
			loop = names[0]
		}
	}
	return filepath.Join(l.c.Config, deskkit.CellStopFlagName(l.c.Name, loop))
}

func (l *interimLifecycle) pauseRecordPath() string {
	return filepath.Join(l.c.Dir, "run", "lifecycle", "pause-record.json")
}

func (l *interimLifecycle) handoffPath(role string) string {
	return filepath.Join(l.c.Dir, "run", "handoff", role+".md")
}

// pauseRecord is every flag pause created, with the identity it had when created.
type pauseRecord struct {
	Schema string        `json:"schema"`
	Cell   string        `json:"cell"`
	Flags  []createdFlag `json:"flags"`
}

type createdFlag struct {
	Path    string `json:"path"`
	Inode   uint64 `json:"inode"`
	Ctime   string `json:"ctime"`
	Created string `json:"created"`
	// By is the creating invocation's own id when one asked to be told its flags apart (a cycle,
	// which lifts only the stops it created); empty for an operator's plain pause.
	By string `json:"by,omitempty"`
}

const pauseRecordSchema = "cellctl-pause-record-v1"

func (l *interimLifecycle) readPauseRecord() (pauseRecord, error) {
	rec := pauseRecord{Schema: pauseRecordSchema, Cell: l.c.Name}
	b, err := os.ReadFile(l.pauseRecordPath())
	if errors.Is(err, os.ErrNotExist) {
		return rec, nil
	}
	if err != nil {
		return rec, err
	}
	if err := json.Unmarshal(b, &rec); err != nil {
		return rec, fmt.Errorf("pause record: %w", err)
	}
	if rec.Schema != pauseRecordSchema || rec.Cell != l.c.Name {
		return rec, fmt.Errorf("pause record: not this cell's (%s, %s)", rec.Schema, rec.Cell)
	}
	return rec, nil
}

func (l *interimLifecycle) writePauseRecord(rec pauseRecord) error {
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return writePrivateFile(l.pauseRecordPath(), append(raw, '\n'))
}

// Pause creates each flag only if it is absent, and records each one it created.
func (l *interimLifecycle) Pause(roles []string) ([]string, error) { return l.PauseAs(roles, "") }

// PauseAs is Pause with each created flag's record stamped with by, the creating invocation's id.
func (l *interimLifecycle) PauseAs(roles []string, by string) ([]string, error) {
	targets := []string{l.pauseFlag("")}
	if len(roles) > 0 {
		targets = targets[:0]
		for _, r := range roles {
			targets = append(targets, l.pauseFlag(r))
		}
	}
	rec, err := l.readPauseRecord()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(l.c.Config, 0o700); err != nil {
		return nil, err
	}
	var created []string
	for _, p := range targets {
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue // a stop already in place, ours or anyone's: left exactly as it is
		}
		if err != nil {
			return created, err
		}
		why := fmt.Sprintf("cellctl pause %s at %s", l.c.Name, cellop.Stamp(l.now()))
		if by == upgradeOwner { // the desks print this line when they stop
			why = again(unfinished(l.c.Name))
		}
		_, werr := fmt.Fprintln(f, why)
		cerr := f.Close()
		if werr != nil || cerr != nil {
			return created, errors.Join(werr, cerr)
		}
		ino, ctime, err := fileIdentity(p)
		if err != nil {
			// Unrecordable: resume will not be able to prove this flag is ours, so it stays
			// until the operator lifts it (resume --foreign). Never a silent loss of a stop.
			fmt.Fprintf(os.Stderr, "NOTICE: pause created %s but cannot record its identity (%v); resume will leave it\n", p, err)
			continue
		}
		rec.Flags = append(rec.Flags, createdFlag{Path: p, Inode: ino, Ctime: ctime, Created: cellop.Stamp(l.now()), By: by})
		created = append(created, p)
	}
	if len(created) > 0 {
		if err := l.writePauseRecord(rec); err != nil {
			return created, err
		}
	}
	return created, nil
}

// Resume removes exactly the recorded flags whose (inode, ctime) still match; a flag that was
// replaced since (someone else's stop now) is kept and reported.
func (l *interimLifecycle) Resume() ([]string, []string, error) { return l.resumeOnly(nil) }

// resumeOnly is Resume limited to the recorded flags in allowed (nil: every recorded flag);
// a recorded flag outside allowed stays recorded and in place.
func (l *interimLifecycle) resumeOnly(allowed map[string]bool) ([]string, []string, error) {
	return l.resumeWhere(func(f createdFlag) bool { return allowed == nil || allowed[f.Path] })
}

// resumeWhere is Resume limited to the recorded flags match selects; a recorded flag it does not
// select stays recorded and in place.
func (l *interimLifecycle) resumeWhere(match func(createdFlag) bool) ([]string, []string, error) {
	rec, err := l.readPauseRecord()
	if err != nil {
		return nil, nil, err
	}
	var lifted, kept []string
	var remain []createdFlag
	for _, f := range rec.Flags {
		if !match(f) {
			remain = append(remain, f)
			continue
		}
		if !l.ownFlagPath(f.Path) {
			kept = append(kept, f.Path+" (not this cell's pause flag; left)")
			continue
		}
		ino, ctime, err := fileIdentity(f.Path)
		if errors.Is(err, os.ErrNotExist) {
			continue // already gone: idempotent
		}
		if err != nil {
			kept = append(kept, f.Path+" (identity could not be read; left)")
			remain = append(remain, f)
			continue
		}
		if ino != f.Inode || ctime != f.Ctime {
			kept = append(kept, f.Path+" (replaced since pause; not ours, left)")
			continue
		}
		if err := os.Remove(f.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
			remain = append(remain, f)
			kept = append(kept, f.Path+" ("+err.Error()+")")
			continue
		}
		lifted = append(lifted, f.Path)
	}
	rec.Flags = remain
	if err := l.writePauseRecord(rec); err != nil {
		return lifted, kept, err
	}
	return lifted, kept, nil
}

// ownFlagPath: p is one of the flags this cell's pause can create — the record is a file any
// same-account process can write, so a path in it is checked before anything is removed.
func (l *interimLifecycle) ownFlagPath(p string) bool {
	if p == l.pauseFlag("") {
		return true
	}
	for _, r := range knownRoles {
		if p == l.pauseFlag(r) {
			return true
		}
	}
	return false
}

// ForeignStop resolves the flag the operator named to a stop file in this cell's config home.
func (l *interimLifecycle) ForeignStop(flag string) (string, error) {
	name := filepath.Base(flag)
	if name != flag && filepath.Clean(flag) != filepath.Join(l.c.Config, name) {
		return "", fmt.Errorf("--foreign names a flag in %s, by name", l.c.Config)
	}
	if name != "DISABLED" && name != "STOP" && !strings.HasPrefix(name, "STOP.") {
		return "", fmt.Errorf("%s is not a stop flag", name)
	}
	p := filepath.Join(l.c.Config, name)
	if _, err := os.Lstat(p); err != nil {
		return "", err
	}
	return p, nil
}

func (l *interimLifecycle) LiftForeign(flag string) error {
	p, err := l.ForeignStop(flag)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

// Paused: a stop flag covers role — the same set the cadence guard reads.
func (l *interimLifecycle) Paused(role string) (bool, error) {
	err := l.c.cadenceGuard(role)
	if err == nil {
		return false, nil
	}
	if errors.Is(err, errStoppedByFlag) {
		return true, nil
	}
	return false, err
}

// --- the idle signal, per mode -------------------------------------------------------------

func (l *interimLifecycle) Idle(role string) idleReading {
	r := idleReading{Role: role}
	cr, err := l.probes.cadence(role)
	if err != nil {
		r.Err = fmt.Errorf("cadence checkpoint: %w", err)
		return r
	}
	claims, err := l.probes.claims()
	if err != nil {
		r.Err = fmt.Errorf("dispatch claims: %w", err)
		return r
	}
	for _, cl := range claims {
		if claimRole(l.c.Name, cl.Holder) == role {
			r.Claims = append(r.Claims, cl)
			r.Busy = append(r.Busy, "holds claim "+cl.Key)
		}
	}
	switch {
	case !cr.Held:
		r.Mode = "down"
		if cr.Running {
			r.Busy = append(r.Busy, "the checkpoint records an unfinished pass")
		}
	case cr.Mode == "cadence":
		r.Mode = "cadence"
		if cr.Running {
			r.Busy = append(r.Busy, "a cadence pass is running")
		}
	case cr.Mode == "interactive":
		// The checkpoint holds Running=true until the harness exits, so it says nothing about
		// idleness here: the claims, the harness's children and the harness itself do.
		r.Mode = "interactive"
		r.HarnessUnmeasured = true
		extra, err := l.extraChildren(role, cr.Child)
		if err != nil {
			r.Err = fmt.Errorf("harness children: %w", err)
			return r
		}
		r.Programs = extra
		for _, pid := range extra {
			r.Busy = append(r.Busy, fmt.Sprintf("harness child pid %d is running", pid))
		}
	default:
		r.Err = fmt.Errorf("the role lease is held but its owner mode %q is not recorded", cr.Mode)
	}
	return r
}

// extraChildren is every process under the role's harness (its whole subtree, so the agent's
// own tool calls are included) other than the harness child itself and the long-lived helpers
// its receipt recorded at launch. A helper started after launch reads as busy: the safe side.
func (l *interimLifecycle) extraChildren(role string, child int) ([]int, error) {
	if l.c.Kind == "k8s" { // no lease from which a receipt could take the helpers
		return l.c.markedWork(role)
	}
	rec, err := readSurfaceReceipt(l.c.cadenceDir(role))
	if err != nil {
		return nil, fmt.Errorf("surface receipt: %w", err)
	}
	if rec == nil {
		return nil, errors.New("no surface receipt names the harness")
	}
	desc, err := l.probes.procs.Descendants(rec.HarnessPID)
	if err != nil {
		return nil, err
	}
	helper := map[int]string{}
	for _, h := range rec.Helpers {
		helper[h.PID] = h.Start
	}
	var extra []int
	for _, pid := range desc {
		if pid == child {
			continue
		}
		if start, ok := helper[pid]; ok {
			now, gone, err := l.probes.procs.Start(pid)
			if err == nil && !gone && now == start {
				continue
			}
		}
		extra = append(extra, pid)
	}
	sort.Ints(extra)
	return extra, nil
}

// claimRole is the role a claim holder session belongs to in cell: sessions are named
// <cell>-<role>-<stamp>, and on a k8s cell <cell>-<short role>, with -codex on that harness (desk.go).
func claimRole(cell, holder string) string {
	for _, r := range knownRoles {
		if strings.HasPrefix(holder, cell+"-"+r+"-") || strings.TrimSuffix(holder, "-codex") == cell+"-"+shortRole(r) {
			return r
		}
	}
	return ""
}

// --- stop: the per-role interim stop -----------------------------------------------------

// Stop runs the per-role stop for one paused or drained role, in the brief's order.
func (l *interimLifecycle) Stop(role string, confirmed, force bool) (string, error) {
	paused, err := l.Paused(role)
	if err != nil {
		return "", refuseWith(cellop.ReasonUnmeasured, "%s: reading its stop: %v", role, err)
	}
	if !paused {
		return "", refuseWith(cellop.ReasonRoleBusy, "%s is not paused or drained; pause or drain it first", role)
	}
	cr, err := l.probes.cadence(role)
	if err != nil {
		return "", refuseWith(cellop.ReasonUnmeasured, "%s: cadence checkpoint: %v", role, err)
	}
	rec, err := readSurfaceReceipt(l.c.cadenceDir(role))
	if err != nil {
		return "", refuseWith(cellop.ReasonPerRoleCloseUnsupported, "%s: surface receipt unreadable: %v", role, err)
	}
	if !cr.Held && rec == nil {
		if l.probes.recordSession != nil {
			// Nothing to record; this names what an earlier session left running.
			l.probes.recordSession(role)(time.Time{})
		}
		return role + ": not running; nothing to close", nil
	}
	if rec == nil {
		return "", refuseWith(cellop.ReasonPerRoleCloseUnsupported, "%s has no surface receipt; only cell-wide `down` can close it", role)
	}
	if why := l.probes.cockpit.CloseUnsupported(*rec); why != "" {
		return "", refuseWith(cellop.ReasonPerRoleCloseUnsupported, "%s: %s", role, why)
	}
	// The identity is verified before anything is stopped, so a stale or foreign receipt stops
	// nothing at all, and again immediately before the close.
	if err := l.verifySurface(l.c, *rec, false); err != nil {
		return "", err
	}
	// The interactive owner the close will signal is named before anything is stopped.
	var owner *interactiveOwner
	if cr.Mode == "interactive" && l.probes.interactiveOwner != nil && l.probes.settle != nil {
		o, ok, err := l.probes.interactiveOwner(role)
		if err != nil {
			return "", refuseWith(cellop.ReasonUnmeasured, "%s: %v", role, err)
		}
		if ok {
			owner = &o
		}
	}
	// What the session started is listed before anything is signalled. A return that leaves the
	// session live ends none of it.
	var endSession func(time.Time) []string
	if l.probes.recordSession != nil {
		endSession = l.probes.recordSession(role)
		defer func() {
			if endSession != nil {
				for _, line := range endSession(time.Time{}) {
					fmt.Fprintf(os.Stderr, "[cell] %s\n", line)
				}
			}
		}()
	}
	// 1. that role's cadence alone.
	if err := l.probes.stopCadence(role); err != nil {
		if errors.Is(err, cellcadence.ErrUnfinished) {
			return "", refuseWith(cellop.ReasonRoleBusy, "%s: a cadence pass is unfinished", role)
		}
		return "", refuseWith(cellop.ReasonRoleBusy, "%s: %v", role, err)
	}
	// 2. the idle signal again, after that wait and immediately before the close.
	if !force {
		rd := l.Idle(role)
		if !rd.measuredIdle() || (rd.HarnessUnmeasured && !confirmed) {
			return "", refuseWith(cellop.ReasonRoleBusy, "%s re-measured %s", role, rd)
		}
	}
	// 3. the surface identity against the live cockpit. A cadence-mode supervisor exits on its
	// STOP file in step 1, so for it alone the recorded harness pid may now be gone.
	if err := l.verifySurface(l.c, *rec, cr.Mode == "cadence"); err != nil {
		return "", err
	}
	// 4. exactly that one surface.
	if err := l.probes.cockpit.Close(*rec); err != nil {
		return "", fmt.Errorf("%s: closing %s %s: %w", role, rec.Cockpit, rec.Surface, err)
	}
	// 5. the receipt.
	if err := removeSurfaceReceipt(l.c.cadenceDir(role)); err != nil {
		return "", fmt.Errorf("%s: closed, but removing its receipt: %w", role, err)
	}
	// 6. what the session left running, once it is over.
	deadline := time.Now().Add(downOwnerWait)
	var left []string
	if endSession != nil {
		left = endSession(deadline)
		endSession = nil
	}
	// 7. the interactive owner the close signalled, so the role's next launch finds its
	// checkpoint finished.
	if owner != nil {
		if floor := time.Now().Add(settleFloor); deadline.Before(floor) {
			deadline = floor
		}
		if err := l.probes.settle(*owner, deadline); err != nil {
			return "", fmt.Errorf("closed %s %s %s, but %w", rec.Cockpit, surfaceKind(rec.Cockpit), rec.Surface, err)
		}
	}
	if len(left) > 0 {
		return "", fmt.Errorf("closed %s %s %s, but %s", rec.Cockpit, surfaceKind(rec.Cockpit), rec.Surface, strings.Join(left, "; "))
	}
	return fmt.Sprintf("%s: closed %s %s %s", role, rec.Cockpit, surfaceKind(rec.Cockpit), rec.Surface), nil
}

// --- the handoff record --------------------------------------------------------------------

func (l *interimLifecycle) HandoffWritten(role string, since time.Time) bool {
	st, err := os.Stat(l.handoffPath(role))
	return err == nil && !st.ModTime().Before(since.Truncate(time.Second))
}

// Handoff waits (bounded) for the desk's own record, written after since, then falls back to
// one naming what cellctl measured. Abandoned claims are named either way.
func (l *interimLifecycle) Handoff(role string, since time.Time, wait time.Duration, claims []roleClaim, abandoned bool) (string, bool, error) {
	p := l.handoffPath(role)
	deadline := l.now().Add(wait)
	for {
		if l.HandoffWritten(role, since) {
			if !abandoned || len(claims) == 0 {
				return p + " (written by the desk)", true, nil
			}
			return p + " (written by the desk)", true, appendAbandoned(p, claims)
		}
		if !l.now().Before(deadline) {
			break
		}
		l.probes.sleep(drainPollCap(wait))
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", false, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Handoff: %s in cell %s\n\n", role, l.c.Name)
	fmt.Fprintf(&b, "- time: %s\n- written-by: cellctl drain (fallback: the desk wrote no record by the deadline)\n\n", cellop.Stamp(l.now()))
	b.WriteString(handoffClaims(claims, abandoned))
	b.WriteString("## Open PRs\n\nnot recorded (the desk wrote no record)\n\n")
	b.WriteString("## Pending decision\n\nnot recorded (the desk wrote no record)\n\n")
	b.WriteString("## Activity\n\nnot recorded: the desk did not write its handoff before it was stopped. Reconcile the claims above before new work.\n")
	if err := writePrivateFile(p, []byte(b.String())); err != nil {
		return "", false, err
	}
	return p + " (fallback: the desk wrote no record in time)", false, nil
}

func handoffClaims(claims []roleClaim, abandoned bool) string {
	var b strings.Builder
	b.WriteString("## Claims\n\n")
	if len(claims) == 0 {
		b.WriteString("none held at stop\n\n")
		return b.String()
	}
	for _, c := range claims {
		fmt.Fprintf(&b, "- %s (%s) state=%s", c.Key, c.Repo, c.State)
		if abandoned {
			b.WriteString(": abandoned at stop, an unknown outcome to reconcile")
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	return b.String()
}

func appendAbandoned(p string, claims []roleClaim) error {
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND|oNoFollow, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "\n## Abandoned at stop (added by cellctl drain --now)\n\n%s", strings.TrimPrefix(handoffClaims(claims, true), "## Claims\n\n"))
	return err
}

// --- recorded requests: an allowlist with a work-safety precondition -----------------------

// recordedRequest is a transition request read from a file under the cell. Any same-account
// process can write such a file, so it is a request and never authority: its fields say what is
// asked, and nothing it claims about the role's state is believed.
type recordedRequest struct {
	Transition string   `json:"transition"`
	Roles      []string `json:"roles"`
	Timeout    string   `json:"timeout"`
	Now        bool     `json:"now"`
	Foreign    string   `json:"foreign"`
	// State is what the record says about the roles (say "idle"). It is kept for the operator's
	// reading and never believed: the idle signal is always re-measured.
	State string `json:"state,omitempty"`
}

// recordedAllowed is the allowlist: the stop and no-new-work transitions. Anything not on it —
// resume, start, restart, drain --now, a foreign-stop lift, and any future verb — is refused.
func recordedAllowed(q recordedRequest) bool {
	if q.Foreign != "" || q.Now {
		return false
	}
	switch q.Transition {
	case "pause":
		return true
	case "drain":
		return q.Timeout != ""
	case "stop":
		return len(q.Roles) > 0
	}
	return false
}

// executeRecorded is the admission rule for a recorded transition (amendment 21: R3 executes
// from a record only stop / no-new-work transitions). It is the interim form of that rule; no
// cellctl verb reads requests yet, and the runner that does goes through this function.
func executeRecorded(lc lifecycle, raw []byte, drain func(roles []string, timeout time.Duration) error) error {
	var q recordedRequest
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if err := dec.Decode(&q); err != nil {
		return refuseWith(cellop.ReasonPlanInvalid, "recorded request: %v", err)
	}
	if !recordedAllowed(q) {
		return refuseWith(cellop.ReasonNotInteractive, "a recorded %q is not executed: only pause, a timed drain and a per-role stop are taken from a record; everything else needs the operator's terminal", q.Transition)
	}
	for _, r := range q.Roles {
		if !valueIn(r, knownRoles) {
			return refuseWith(cellop.ReasonPlanInvalid, "recorded request names an unknown role %q", r)
		}
	}
	switch q.Transition {
	case "pause":
		_, err := lc.Pause(q.Roles)
		return err
	case "drain":
		d, err := time.ParseDuration(q.Timeout)
		if err != nil || d <= 0 {
			return refuseWith(cellop.ReasonPlanInvalid, "recorded drain timeout %q", q.Timeout)
		}
		return drain(q.Roles, d)
	}
	// stop: only a role already paused or drained, as pause → re-measure → stop.
	for _, role := range q.Roles {
		paused, err := lc.Paused(role)
		if err != nil {
			return refuseWith(cellop.ReasonUnmeasured, "%s: %v", role, err)
		}
		if !paused {
			return refuseWith(cellop.ReasonRoleBusy, "a recorded stop for %s, which is not paused or drained", role)
		}
		if _, err := lc.Pause([]string{role}); err != nil {
			return err
		}
		if rd := lc.Idle(role); !rd.idle() {
			return refuseWith(cellop.ReasonRoleBusy, "a recorded stop for %s, which re-measured %s", role, rd)
		}
		if _, err := lc.Stop(role, false, false); err != nil {
			return err
		}
	}
	return nil
}

// --- live probes -----------------------------------------------------------------------------

func (c *Cell) liveCadence(role string) (cadenceReading, error) {
	if c.Kind == "k8s" {
		return c.markedCadence(role)
	}
	dir := c.cadenceDir(role)
	var r cadenceReading
	busy, err := cellcadence.Probe(dir)
	if err != nil {
		return r, err
	}
	r.Held = busy
	st, err := cellcadence.Read(dir)
	switch {
	case err == nil:
		if st.Cell != "" && (st.Cell != c.Name || st.Role != role) {
			return r, errors.New("foreign cadence checkpoint scope")
		}
		r.Running = st.Running
	case errors.Is(err, cellcadence.ErrNoState), errors.Is(err, os.ErrNotExist):
	default:
		return r, err
	}
	if !busy {
		return r, nil
	}
	mode, err := readRoleMode(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return r, err
	}
	r.Mode = mode
	if h, err := cellcadence.Holder(dir); err == nil && h != nil {
		r.Child = h.ChildPID
	}
	return r, nil
}

// liveClaims reads every dispatch claim held by this cell's sessions, through desksupervise
// status, one CELL_ROOTS repository at a time. Any repository that cannot be read makes the
// whole reading could-not-check: a blind claims read is never "no claims".
func (c *Cell) liveClaims() ([]roleClaim, error) {
	bin := filepath.Join(deskToolsBin(c.Env), "desksupervise")
	var out []roleClaim
	entries := rootEntries(c.Env.Get("CELL_ROOTS"))
	if len(entries) == 0 {
		return nil, errors.New("CELL_ROOTS is empty: no repository to read claims from")
	}
	for _, e := range entries {
		args := []string{"status", "--json", "--repo", e[0]}
		if e[1] != "" {
			args = append(args, "--root", e[1])
		}
		cmd := exec.Command(bin, args...)
		cmd.Stderr = nil
		// It lists as a role of this cell. A person's shell names none, and then it lists nothing.
		cmd.Env = c.deskHelperEnv(os.Environ(), "the-desk", c.Name+"-claims")
		raw, err := cmd.Output()
		var exit *exec.ExitError
		if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 6) {
			return nil, fmt.Errorf("desksupervise status --repo %s: %v", e[0], err)
		}
		var snap struct {
			Schema string `json:"schema"`
			Claims []struct {
				Key, Repo, Item, State, Holder string
			} `json:"claims"`
		}
		if jerr := json.Unmarshal(raw, &snap); jerr != nil || snap.Schema == "" {
			return nil, fmt.Errorf("desksupervise status --repo %s: unreadable snapshot (run it by hand to see why)", e[0])
		}
		for _, cl := range snap.Claims {
			if claimRole(c.Name, cl.Holder) != "" {
				out = append(out, roleClaim{Key: cl.Key, Repo: cl.Repo, Item: cl.Item, State: cl.State, Holder: cl.Holder})
			}
		}
	}
	return out, nil
}

// writePrivateFile writes b to p (0600) through an exclusive temporary name and an atomic
// rename, in a 0700 directory.
func writePrivateFile(p string, b []byte) error {
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp := filepath.Join(dir, fmt.Sprintf(".%s.%d.%d.tmp", filepath.Base(p), os.Getpid(), time.Now().UnixNano()))
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|oNoFollow, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func (l *interimLifecycle) Active(role string) (bool, error) {
	reading, err := l.probes.cadence(role)
	return reading.Held, err
}

func (l *interimLifecycle) Claims() ([]roleClaim, error) { return l.probes.claims() }

// ReleaseStopped may lift the cell-wide pause only after all other roles are
// known down. A just-closed role can still hold its lease while it exits.
func (l *interimLifecycle) ReleaseStopped(stopped []string) error {
	if len(stopped) == 0 {
		return nil
	}
	allowed := map[string]bool{}
	for _, role := range stopped {
		allowed[l.pauseFlag(role)] = true
	}
	up := false
	for _, role := range knownRoles {
		if valueIn(role, stopped) {
			continue
		}
		if active, err := l.Active(role); err != nil || active {
			up = true
		}
	}
	if !up {
		allowed[l.pauseFlag("")] = true
	}

	_, _, err := l.resumeOnly(allowed)
	return err
}

func (l *interimLifecycle) ReleaseOwned(roles []string, owner string) ([]string, error) {
	paths := map[string]bool{}
	for _, role := range roles {
		paths[l.pauseFlag(role)] = true
	}
	if _, _, err := l.resumeWhere(func(f createdFlag) bool { return owner != "" && f.By == owner && paths[f.Path] }); err != nil {
		return nil, err
	}
	var kept []string
	for _, role := range roles {
		if _, err := os.Lstat(l.pauseFlag(role)); !errors.Is(err, os.ErrNotExist) {
			kept = append(kept, role) // present, or unreadable: either way not provably lifted
		}
	}

	return kept, nil
}

// cycleBlockingStop finds the first stop flag the cadence guard would read for role
// (cadenceStopPaths), and says what set it and the verb that clears it. The role's own
// cadence-directory STOP whose body is downStopReason is skipped: the drain's `down` wrote it,
// and the launch removes it under the role lease (clearDownStop) before the supervisor reads its
// guard, by the one reading both use (readDownStop). Any other cadence STOP is an operator's,
// cleared by `cadence resume`. A config-home flag the pause record holds is cleared by `resume`,
// which lifts every pause recorded in the cell; one recorded with this cycle's own id is a stop
// the cycle failed to lift. Any other flag is lifted only by name (`resume --foreign`). An empty
// flag means no stop is found; err means one could not be read.
func (l *interimLifecycle) cycleBlockingStop(role, owner string) (flag, why, fix string, err error) {
	cell := l.c.Name
	own := filepath.Join(l.c.cadenceDir(role), "STOP")
	for _, p := range l.c.cadenceStopPaths(role) {
		if p == own {
			_, down, derr := readDownStop(p)
			if derr != nil {
				return p, "", "", fmt.Errorf("cannot check stop flag %s: %w", p, derr)
			}
			if down {
				continue
			}
		}
		if _, serr := os.Lstat(p); errors.Is(serr, os.ErrNotExist) {
			continue
		} else if serr != nil {
			return p, "", "", fmt.Errorf("cannot check stop flag %s: %w", p, serr)
		}
		if p == own {
			return p, "stopped by an operator's cadence STOP the cycle did not create", "cellctl cadence " + cell + " resume " + role, nil
		}
		rec, rerr := l.readPauseRecord()
		if rerr != nil {
			return p, "", "", rerr
		}
		for _, f := range rec.Flags {
			if f.Path != p {
				continue
			}
			if owner != "" && f.By == owner {
				return p, "paused by the cycle's own stop, which it could not lift (cellctl resume lifts every pause recorded in the cell)", "cellctl resume " + cell, nil
			}
			return p, "paused by an operator stop the cycle did not create (cellctl resume lifts every pause recorded in the cell, not only this one)", "cellctl resume " + cell, nil
		}
		name := filepath.Base(p)
		return p, "paused by " + name + ", a stop pause did not set", "cellctl resume " + cell + " --foreign " + name, nil
	}
	return "", "", "", nil
}

// Restart reopens role's window the way `up --role` does, and returns up's verdict. The child
// `up` runs with no stdin, so unless CELL_ATTENDED=1 is already in the environment it runs as an
// unattended `up` does even when cycle itself is on a terminal: the role window reopens, and a
// deskd that is down is not stood (standing it needs the operator's own attended `cellctl up`).
// cycle does not carry an affirmation it was not given into the child.
func (l *interimLifecycle) Restart(role string) error {
	c := l.c
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, "up", c.Name, "--role", role, "--no-attach", "--json")
	cmd.Stderr = os.Stderr
	out, runErr := cmd.Output()
	var doc cellop.Result
	if err := json.Unmarshal(bytes.TrimSpace(out), &doc); err != nil {
		if runErr != nil {
			return fmt.Errorf("up --role %s: %v", role, runErr)
		}
		return fmt.Errorf("up --role %s printed no result document: %v", role, err)
	}
	if doc.Outcome != cellop.OK {
		d := string(doc.Outcome)
		if doc.Detail != nil {
			d += ": " + *doc.Detail
		}
		return fmt.Errorf("up --role %s: %s", role, d)
	}
	return nil
}

// Heartbeat is the heartbeat role's own cadence checkpoint records.
func (l *interimLifecycle) Heartbeat(role string) (time.Time, error) {
	c := l.c
	if c.Kind == "k8s" { // no checkpoint: a live desk process is the sign of life
		live, err := c.markedRoles()
		if err == nil && live[role] == 0 {
			err = errors.New("no desk process runs")
		}
		if err != nil {
			return time.Time{}, err
		}
		return time.Now(), nil
	}
	st, err := cellcadence.Read(c.cadenceDir(role))
	if err != nil {
		return time.Time{}, err
	}
	if st.Cell != c.Name || st.Role != role {
		return time.Time{}, errors.New("foreign cadence checkpoint scope")
	}
	return st.Heartbeat, nil
}
