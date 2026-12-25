package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellop"
	"github.com/medici-finance/assay/tools/desk/internal/cli"
)

// `cellctl cycle <cell> [role...]`: drain each role window, bring its harness's plugin placement
// to the marketplace pin, check it, reopen the window as `up` does and confirm a fresh heartbeat.
// It is built on the lifecycle interface and its drain (drain.go): the stop of new work, the
// wait for idle, the handoff and the per-role stop are drain's, unchanged. What cycle adds is
// the sync, the restart, the heartbeat and the per-role report.

const (
	cycleDefaultDrainTimeout  = 30 * time.Minute
	cycleDefaultHeartbeatWait = 2 * time.Minute
	// cycleHeartbeatSkew is how far past now a checkpoint may be dated and still read as fresh.
	cycleHeartbeatSkew = 5 * time.Minute
)

// Sync outcomes. could-not-check is never reported as a success.
const (
	syncOK            = "ok"
	syncFailed        = "failed"
	syncCouldNotCheck = "could-not-check"
)

type cycleOpts struct {
	Roles         []string
	DrainTimeout  time.Duration
	HandoffWait   time.Duration
	HeartbeatWait time.Duration
	Force         bool // --force-after-timeout
	AllAtOnce     bool
}

// syncReport is one role's plugin placement before and after the sync. Old and New are empty
// when the record could not be read.
type syncReport struct {
	Harness, Pin, Old, New string
	Outcome                string
	Detail                 string
}

// cycleOps are cycle's effects past the drain, injectable so the tests drive it without a
// terminal, a harness CLI or a cockpit.
type cycleOps struct {
	// admit is the typed confirm the whole cycle takes before it changes anything: it shows the
	// cycle's plan (cycleAdmitActions) and applies it on the operator's terminal through the one
	// apply path. Anything but ok ends the cycle with nothing paused, drained, stopped or restarted.
	admit func(actions []cellop.Action) cellop.Result
	// confirm applies planned stops on the operator's confirm and returns that apply's result.
	confirm func(actions []cellop.Action) cellop.Result
	sync    func(role string) syncReport
	restart func(role string) error
	// heartbeat is the role's last recorded heartbeat.
	heartbeat func(role string) (time.Time, error)
}

// cycleRole is what cycle learned about one role.
type cycleRole struct {
	role      string
	state     lifeState
	drained   string // drained | forced | skipped
	sync      *syncReport
	heartbeat time.Time
	note      string
}

func (cr cycleRole) line() string {
	parts := []string{cr.drained}
	if cr.sync != nil {
		s := cr.sync
		parts = append(parts, fmt.Sprintf("%s plugin %s -> %s (%s)", s.Harness, orUnmeasured(s.Old), orUnmeasured(s.New), s.Outcome))
	}
	if !cr.heartbeat.IsZero() {
		parts = append(parts, "heartbeat "+cellop.Stamp(cr.heartbeat))
	} else if cr.drained != "skipped" {
		parts = append(parts, "heartbeat unconfirmed")
	}
	if cr.note != "" {
		parts = append(parts, cr.note)
	}
	return strings.Join(parts, "; ")
}

func (cr cycleRole) entry() cellop.Role {
	f := map[string]string{"drained": cr.drained}
	if cr.sync != nil {
		f["harness"], f["sync"] = cr.sync.Harness, cr.sync.Outcome
		for k, v := range map[string]string{"pin": cr.sync.Pin, "plugin_old": cr.sync.Old, "plugin_new": cr.sync.New} {
			if v != "" {
				f[k] = v
			}
		}
	}
	if !cr.heartbeat.IsZero() {
		f["heartbeat"] = cellop.Stamp(cr.heartbeat)
	}
	return roleEntry(cr.role, cr.state, f)
}

func orUnmeasured(s string) string {
	if s == "" {
		return "unmeasured"
	}
	return s
}

// cycle runs the whole cycle and returns its result. One role at a time by default: a role that
// does not come back stops the cycle there, so it never takes down more than that one role.
func (l *interimLifecycle) cycle(o cycleOpts, ops cycleOps) cellop.Result {
	cell := l.c.Name
	r := cellop.NewResult("cycle", cell, l.now())
	groups := make([][]string, 0, len(o.Roles))
	if o.AllAtOnce {
		groups = append(groups, o.Roles)
	} else {
		for _, role := range o.Roles {
			groups = append(groups, []string{role})
		}
	}
	var rows []cycleRole
	unchecked := false
	owner := newCycleOwner()
	finish := func(out cellop.Outcome, reason, detail string, next ...string) cellop.Result {
		for _, cr := range rows {
			r.Roles = append(r.Roles, cr.entry())
			r.Actions = append(r.Actions, actionResult(cell, "report:"+cr.role, cellop.ActionOK, cr.line()))
		}
		r.Finish(out, reason, detail, l.now())
		r.Next = append([]string{}, next...)
		return r
	}
	// The typed confirm comes first, on every path: the cycle restarts roles, and a restart is
	// applied only after the operator's confirm (spec/cell-op-v1.md §5, §6). Nothing below runs
	// unless the operator confirmed this plan.
	plan, err := l.cycleAdmitActions(o)
	if err != nil {
		r.Finish(cellop.CouldNotCheck, cellop.ReasonUnmeasured, err.Error(), l.now())
		return r
	}
	admitted := ops.admit(plan)
	if admitted.Outcome != cellop.OK {
		return admitted
	}
	r.PlanID = admitted.PlanID
	r.Actions = append(r.Actions, admitted.Actions...)
	for gi, group := range groups {
		// A role that is down before the cycle is not cycled: cycle reopens what was open.
		var live []string
		for _, role := range group {
			cr, err := l.probes.cadence(role)
			if err != nil {
				return finish(cellop.CouldNotCheck, cellop.ReasonUnmeasured, fmt.Sprintf("%s: cadence checkpoint: %v", role, err))
			}
			if !cr.Held {
				rows = append(rows, cycleRole{role: role, state: stateStopped, drained: "skipped", note: "down before the cycle; not cycled"})
				continue
			}
			live = append(live, role)
		}
		if len(live) == 0 {
			continue
		}
		drained, res, ok := l.cycleDrain(live, o, ops, owner)
		r.Actions = append(r.Actions, res.Actions...)
		if !ok {
			// A drain that did not finish may still have stopped some roles of the group (under
			// --all-at-once, every role that reached idle first). Those are down, not running: their
			// own stops are lifted so `up` can start them, and Next names it.
			var stopped, next []string
			for _, role := range live {
				if stoppedIn(res, role) {
					stopped = append(stopped, role)
				}
			}
			if len(stopped) > 0 {
				lifted := l.liftOwnStops(stopped, owner)
				r.Actions = append(r.Actions, lifted)
			}
			for _, role := range live {
				if valueIn(role, stopped) {
					rows = append(rows, cycleRole{role: role, state: stateStopped, drained: "drained", note: "left down: stopped by the drain before it ended; not restarted"})
					next = append(next, "cellctl up "+cell+" --role "+role)
					continue
				}
				note := "left running"
				if p, perr := l.Paused(role); perr != nil {
					note = "left running; whether it is paused could not be read: " + perr.Error()
				} else if p {
					note = "left running, paused"
				}
				rows = append(rows, cycleRole{role: role, state: stateRunning, drained: "not drained", note: note})
			}
			for _, n := range res.Next {
				if !valueIn(n, next) {
					next = append(next, n)
				}
			}
			next = append(next, cycleRemaining(cell, groups[gi+1:])...)
			reason := ""
			if res.Reason != nil {
				reason = *res.Reason
			}
			detail := ""
			if res.Detail != nil {
				detail = *res.Detail
			}
			return finish(res.Outcome, reason, detail, next...)
		}
		// notReached reports the roles of live after i down: under --all-at-once the drain stopped
		// every one of them, so a role the cycle ends before is down too, with `up` in Next.
		notReached := func(i int) []string {
			var next []string
			for _, rest := range live[i+1:] {
				rows = append(rows, cycleRole{role: rest, state: stateStopped, drained: drained, note: "left down: the cycle ended before reaching it; not restarted"})
				next = append(next, "cellctl up "+cell+" --role "+rest)
			}
			return next
		}
		for i, role := range live {
			cr := cycleRole{role: role, state: stateStopped, drained: drained}
			s := ops.sync(role)
			cr.sync = &s
			switch s.Outcome {
			case syncOK:
				r.Actions = append(r.Actions, actionResult(cell, "sync:"+role, cellop.ActionOK, s.Detail))
			case syncCouldNotCheck:
				unchecked = true
				r.Actions = append(r.Actions, actionResult(cell, "sync:"+role, cellop.ActionNotRun, "could-not-check: "+s.Detail))
			default:
				r.Actions = append(r.Actions, actionResult(cell, "sync:"+role, cellop.ActionFailed, s.Detail))
				cr.note = "left down: the placement check failed"
				rows = append(rows, cr)
				return finish(cellop.Partial, cellop.ReasonActionFailed, fmt.Sprintf("%s: the %s placement check failed, so the role is left down: %s", role, s.Harness, s.Detail),
					cycleNext([]string{"cellctl up " + cell + " --role " + role}, notReached(i), cycleRemaining(cell, groups[gi+1:]))...)
			}
			// A role under a stop the cycle did not create cannot confirm a heartbeat: the cadence
			// guard stops its supervisor before the first one is written. It is left down, with the
			// stop kept, and Next names the verb that clears the stop found (cycleBlockingStop).
			if flag, why, fix, berr := l.cycleBlockingStop(role, owner); berr != nil || flag != "" {
				if berr != nil {
					why, fix = "whether it is paused could not be read: "+berr.Error(), "cellctl status "+cell
				}
				r.Actions = append(r.Actions, actionResult(cell, "restart:"+role, cellop.ActionNotRun, "not restarted: "+why))
				cr.note = "left down: " + why + "; no heartbeat can be confirmed while it is paused"
				rows = append(rows, cr)
				return finish(cellop.Partial, cellop.ReasonActionFailed, fmt.Sprintf("%s: not restarted, %s", role, why),
					cycleNext([]string{fix, "cellctl up " + cell + " --role " + role}, notReached(i), cycleRemaining(cell, groups[gi+1:]))...)
			}
			since := l.now()
			if err := ops.restart(role); err != nil {
				r.Actions = append(r.Actions, actionResult(cell, "restart:"+role, cellop.ActionFailed, err.Error()))
				cr.note = "left down: the restart failed"
				rows = append(rows, cr)
				return finish(cellop.Partial, cellop.ReasonActionFailed, fmt.Sprintf("%s: the restart failed: %v", role, err),
					cycleNext([]string{"cellctl up " + cell + " --role " + role}, notReached(i), cycleRemaining(cell, groups[gi+1:]))...)
			}
			cr.state, _ = lifecycleStep(stateStopped, evStart)
			r.Actions = append(r.Actions, actionResult(cell, "restart:"+role, cellop.ActionOK, "reopened as up does"))
			hb, err := l.awaitHeartbeat(role, since, o.HeartbeatWait, ops)
			if err != nil {
				r.Actions = append(r.Actions, actionResult(cell, "heartbeat:"+role, cellop.ActionFailed, err.Error()))
				cr.note = "no fresh heartbeat"
				rows = append(rows, cr)
				return finish(cellop.Partial, cellop.ReasonActionFailed, fmt.Sprintf("%s: %v", role, err),
					cycleNext([]string{"cellctl status " + cell}, notReached(i), cycleRemaining(cell, groups[gi+1:]))...)
			}
			cr.heartbeat = hb
			r.Actions = append(r.Actions, actionResult(cell, "heartbeat:"+role, cellop.ActionOK, "fresh: "+cellop.Stamp(hb)))
			rows = append(rows, cr)
		}
	}
	if unchecked {
		return finish(cellop.CouldNotCheck, cellop.ReasonUnmeasured, "every role was cycled, but a harness placement could not be checked against the pin")
	}
	return finish(cellop.OK, "", "")
}

// cycleAdmitActions is the plan the operator confirms before the cycle changes anything: one
// action per targeted role, saying what the cycle will do to it, with the role's cadence lease
// (running or down) as the precondition the apply re-measures.
func (l *interimLifecycle) cycleAdmitActions(o cycleOpts) ([]cellop.Action, error) {
	var out []cellop.Action
	for _, role := range o.Roles {
		state, err := l.cycleAdmitState(role)
		if err != nil {
			return nil, err
		}
		summary := "skip " + role + ": it is down, and the cycle reopens only what was open"
		if state == "running" {
			summary = "cycle " + role + ": pause it, drain it (bounded by --drain-timeout), stop it, sync its plugin " +
				"placement to the pin and check it, restart it and wait for a fresh heartbeat; an interactive " +
				"role's stop is confirmed again when the drain reaches it"
			if o.Force {
				summary += ", and so is a stop forced after a drain timeout, which abandons the claims still held"
			} else {
				summary += "; on a drain timeout it is left running"
			}
		}
		out = append(out, cellop.Action{
			ID: "cycle:" + role, Cell: l.c.Name, Summary: summary,
			Preconditions: []cellop.Precondition{{Key: "cadence:" + role, Value: state}},
		})
	}
	return out, nil
}

// cycleAdmitState is the admit plan's precondition for role: whether its cadence lease is held.
func (l *interimLifecycle) cycleAdmitState(role string) (string, error) {
	cr, err := l.probes.cadence(role)
	if err != nil {
		return "", fmt.Errorf("%s: cadence checkpoint: %v", role, err)
	}
	if cr.Held {
		return "running", nil
	}
	return "down", nil
}

// cycleAdmitRole is the role a stored admit action names, checked against the known roles: the
// plan store is writable by any same-account process.
func cycleAdmitRole(a cellop.Action) (string, error) {
	kind, role, _ := strings.Cut(a.ID, ":")
	if kind != "cycle" || !valueIn(role, knownRoles) {
		return "", fmt.Errorf("cycle: %q is not a cycle action naming a known role", a.ID)
	}
	return role, nil
}

// measureCycleAdmit re-measures one admit action's precondition.
func (l *interimLifecycle) measureCycleAdmit(a cellop.Action) ([]cellop.Precondition, error) {
	role, err := cycleAdmitRole(a)
	if err != nil {
		return nil, err
	}
	state, err := l.cycleAdmitState(role)
	if err != nil {
		return nil, err
	}
	return []cellop.Precondition{{Key: "cadence:" + role, Value: state}}, nil
}

// runCycleAdmit has no effect of its own: the confirmed plan admits the cycle, which then does
// what each action says.
func runCycleAdmit(a cellop.Action) (string, error) {
	if _, err := cycleAdmitRole(a); err != nil {
		return "", err
	}
	return "confirmed; the cycle changes this role only when it reaches it", nil
}

// cycleNext joins the Next lines of an early return, in order.
func cycleNext(parts ...[]string) []string {
	var next []string
	for _, p := range parts {
		next = append(next, p...)
	}
	return next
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

// cycleRemaining names the cycle of the roles not reached.
func cycleRemaining(cell string, groups [][]string) []string {
	var roles []string
	for _, g := range groups {
		roles = append(roles, g...)
	}
	if len(roles) == 0 {
		return nil
	}
	return []string{"cellctl cycle " + cell + " " + strings.Join(roles, " ")}
}

// cycleDrain is drain over roles, plus what cycle decides at its edges: interactive stops go to
// the operator's confirm; on timeout without force the cycle's own stops are lifted so the roles
// keep running, and with force the held claims are planned abandoned for the confirm. ok is true
// when every role is stopped and its stops lifted. owner is this invocation's id: drain stamps the
// pause flags it creates with it, and every lift here (success, decline, timeout) lifts only
// those, so a stop the cycle did not create (an operator's own pause, set before the cycle or
// while it waits) is never lifted. Roles stopped are read from the applied result (stoppedRoles).
func (l *interimLifecycle) cycleDrain(roles []string, o cycleOpts, ops cycleOps, owner string) (string, cellop.Result, bool) {
	rep := l.drain(drainOpts{Roles: roles, Timeout: o.DrainTimeout, HandoffWait: o.HandoffWait, Owner: owner})
	res := rep.Result
	timedOut := res.Outcome == cellop.Partial && res.Reason != nil && *res.Reason == cellop.ReasonRoleBusy
	switch {
	case res.Outcome == cellop.OK && len(rep.Confirm) == 0:
		res.Actions = append(res.Actions, l.liftOwnStops(stoppedRoles(&res), owner))
		return "drained", res, true
	case res.Outcome == cellop.OK:
		c := ops.confirm(rep.Confirm)
		res.Actions = append(res.Actions, c.Actions...)
		if c.Outcome != cellop.OK {
			return "", l.cycleDeclined(res, c, roles, owner), false
		}
		res.Actions = append(res.Actions, l.liftOwnStops(stoppedRoles(&res), owner))
		return "drained", res, true
	case !timedOut:
		return "", res, false
	}
	var held []string
	var left []string
	for _, role := range roles {
		if !stoppedIn(res, role) {
			left = append(left, role)
		}
	}
	claims, cerr := l.probes.claims()
	for _, role := range left {
		for _, cl := range claimsOf(l.c.Name, role, claims) {
			held = append(held, fmt.Sprintf("%s holds claim %s (%s)", role, cl.Key, cl.Repo))
		}
	}
	heldText := strings.Join(held, "; ")
	if cerr != nil {
		heldText = "the claims could not be read: " + cerr.Error()
	} else if heldText == "" {
		heldText = "no claim is held; the harness is still busy"
	}
	if !o.Force {
		res.Actions = append(res.Actions, l.liftOwnStops(left, owner))
		res.Finish(cellop.Partial, cellop.ReasonRoleBusy, fmt.Sprintf("the drain timed out after %s; not restarted, left running: %s", o.DrainTimeout, heldText), l.now())
		res.Next = nil // drain's own Next (drain --now, resume) is not what a cycle timeout leaves
		return "", res, false
	}
	actions, err := l.drainNowPlan(left, l.now(), o.HandoffWait, owner)
	if err != nil {
		finishErr(&res, err, l.now())
		return "", res, false
	}
	c := ops.confirm(actions)
	res.Actions = append(res.Actions, c.Actions...)
	if c.Outcome != cellop.OK {
		return "", l.cycleDeclined(res, c, roles, owner), false
	}
	res.Actions = append(res.Actions, l.liftOwnStops(stoppedRoles(&res), owner))
	res.Actions = append(res.Actions, actionResult(l.c.Name, "force:"+strings.Join(left, ","), cellop.ActionOK, "stopped after the timeout: "+heldText))
	return "forced", res, true
}

// cycleDeclined is a confirm that did not apply (declined, refused or failed): the roles it did
// not stop keep running, so the cycle's own stops of those are lifted here, and the verdict is
// the confirm's. The roles it did stop are lifted by the caller, which reports them down.
func (l *interimLifecycle) cycleDeclined(res, c cellop.Result, roles []string, owner string) cellop.Result {
	var running []string
	for _, role := range roles {
		if !stoppedIn(res, role) {
			running = append(running, role)
		}
	}
	if len(running) > 0 {
		res.Actions = append(res.Actions, l.liftOwnStops(running, owner))
	}
	return foldInto(res, c)
}

// newCycleOwner is a per-invocation id the cycle stamps on the pause flags it creates. The id
// only has to differ from every other invocation's on this host; it is not a secret.
func newCycleOwner() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("cycle-%d-%d", os.Getpid(), time.Now().UnixNano())
	}
	return "cycle-" + hex.EncodeToString(b[:])
}

// liftOwnStops lifts the per-role stops of roles that this invocation (owner) created, and
// reports what it did as one action. A stop flag of one of those roles that some other pause
// created (an operator's, before the cycle or during it) is left in place and named.
func (l *interimLifecycle) liftOwnStops(roles []string, owner string) cellop.ActionResult {
	id := "resume:" + strings.Join(roles, ",")
	if len(roles) == 0 {
		return actionResult(l.c.Name, id, cellop.ActionOK, "no stop of the cycle's to lift")
	}
	paths := map[string]bool{}
	for _, role := range roles {
		paths[l.pauseFlag(role)] = true
	}
	if _, _, err := l.resumeWhere(func(f createdFlag) bool { return owner != "" && f.By == owner && paths[f.Path] }); err != nil {
		return actionResult(l.c.Name, id, cellop.ActionFailed, err.Error())
	}
	var kept []string
	for _, role := range roles {
		if _, err := os.Lstat(l.pauseFlag(role)); !errors.Is(err, os.ErrNotExist) {
			kept = append(kept, role) // present, or unreadable: either way not provably lifted
		}
	}
	detail := "lifted the cycle's own stops of " + strings.Join(roles, ", ")
	if len(kept) > 0 {
		detail = "lifted the cycle's own stops; kept a pause the cycle did not create for " + strings.Join(kept, ", ")
	}
	return actionResult(l.c.Name, id, cellop.ActionOK, detail)
}

// stoppedIn reports whether the applied result stopped role: a stop or a stop-now action of it
// that is ok (stoppedRoles, drain's own reading), so a forced plan's partly applied confirm counts.
func stoppedIn(r cellop.Result, role string) bool {
	return valueIn(role, stoppedRoles(&r))
}

// foldInto carries a confirm's verdict into the drain's result.
func foldInto(res, c cellop.Result) cellop.Result {
	reason, detail := "", ""
	if c.Reason != nil {
		reason = *c.Reason
	}
	if c.Detail != nil {
		detail = *c.Detail
	}
	o := c.Outcome
	if o == cellop.OK {
		o = cellop.Partial
	}
	res.Outcome, res.Reason, res.Detail = o, nil, nil
	if reason != "" {
		res.Reason = &reason
	}
	if detail != "" {
		res.Detail = &detail
	}
	res.PlanID = c.PlanID
	return res
}

// awaitHeartbeat waits, bounded, for a heartbeat newer than since.
func (l *interimLifecycle) awaitHeartbeat(role string, since time.Time, wait time.Duration, ops cycleOps) (time.Time, error) {
	deadline := since.Add(wait)
	var lastErr error
	for {
		hb, err := ops.heartbeat(role)
		lastErr = err
		// Bounded below by the restart and above by now plus a clock skew, so a checkpoint dated
		// in the future is not a fresh heartbeat.
		if err == nil && !hb.Before(since) && !hb.After(l.now().Add(cycleHeartbeatSkew)) {
			return hb, nil
		}
		if !l.now().Before(deadline) {
			if lastErr != nil {
				return time.Time{}, fmt.Errorf("no fresh heartbeat within %s: %v", wait, lastErr)
			}
			return time.Time{}, fmt.Errorf("no heartbeat newer than the restart within %s", wait)
		}
		step := drainPollCap(wait)
		if left := deadline.Sub(l.now()); left < step {
			step = left
		}
		l.probes.sleep(step)
	}
}

// --- the live effects ---------------------------------------------------------------------

func (c *Cell) liveCycleOps(cmd *cobra.Command) cycleOps {
	return cycleOps{
		admit:     func(actions []cellop.Action) cellop.Result { return c.cycleAdmit(cmd, actions) },
		confirm:   func(actions []cellop.Action) cellop.Result { return c.cycleConfirm(cmd, actions) },
		sync:      c.cycleSync,
		restart:   c.cycleRestart,
		heartbeat: c.cycleHeartbeat,
	}
}

// cycleAdmit stores the cycle's own plan and applies it on this terminal through the one apply
// session (cellopApplyResult): the operator sees what the cycle will do to each role and types the
// confirm code before anything is paused.
func (c *Cell) cycleAdmit(cmd *cobra.Command, actions []cellop.Action) cellop.Result {
	p := cellopNewPlan(c, "cycle", actions)
	lc := c.lifecycle()
	v := cellopVerb{
		Verb:    "cycle",
		Measure: func(_ *Cell, a cellop.Action) ([]cellop.Precondition, error) { return lc.measureCycleAdmit(a) },
		Run:     func(_ *Cell, a cellop.Action) (string, error) { return runCycleAdmit(a) },
	}
	return cellopApplyResult(cmd, c, v, p.ID)
}

// cycleConfirm stores the planned stops and applies them on this terminal, through the one
// apply session (cellopApplyResult, which holds every gate cellopApply does), returning the
// result instead of exiting.
func (c *Cell) cycleConfirm(cmd *cobra.Command, actions []cellop.Action) cellop.Result {
	p := cellopNewPlan(c, "cycle", actions)
	lc := c.lifecycle()
	v := cellopVerb{
		Verb:    "cycle",
		Measure: func(_ *Cell, a cellop.Action) ([]cellop.Precondition, error) { return lc.measureAction(a) },
		Run:     func(_ *Cell, a cellop.Action) (string, error) { return lc.runAction(a) },
	}
	return cellopApplyResult(cmd, c, v, p.ID)
}

// cycleHarness is the harness role runs under: the model policy's route when one is set, else
// the cell's CELL_HARNESS. Under a policy it asks for the cell's harness the way desk and up do,
// so a cursor cell resolves the policy's cursor provider rather than the role's own assignment.
func (c *Cell) cycleHarness(role string) (string, error) {
	policy, _, err := c.cellModelPolicy()
	if err != nil {
		return "", err
	}
	if policy != nil {
		route, err := policy.Resolve(role, "", "", policyHarnessRequest(c.Harness, ""))
		if err != nil {
			return "", err
		}
		return route.Harness, nil
	}
	if c.Harness == "" {
		return "claude", nil
	}
	return c.Harness, nil
}

func (c *Cell) cycleSync(role string) syncReport {
	wt := roleStatePath(filepath.Join(c.Dir, "worktrees"), role)
	harness, err := c.cycleHarness(role)
	if err != nil {
		return syncReport{Harness: "unknown", Outcome: syncCouldNotCheck, Detail: "the role's harness could not be resolved: " + err.Error()}
	}
	switch harness {
	case "claude":
		cfg, err := claudeConfigDirFor(runtime.GOOS, c.Env)
		if err != nil {
			return syncReport{Harness: harness, Outcome: syncCouldNotCheck, Detail: "the Claude config directory could not be resolved: " + err.Error()}
		}
		return claudeSync(wt, claudePluginCLI(wt, cfg))
	case "cursor":
		pin, err := marketplacePin(wt)
		if err != nil {
			return syncReport{Harness: harness, Outcome: syncCouldNotCheck, Detail: err.Error()}
		}
		return cursorSync(wt, pin, deskinstallCursor(filepath.Join(deskToolsBin(c.Env), "deskinstall"), c.Forge))
	}
	return syncReport{Harness: harness, Outcome: syncCouldNotCheck, Detail: harness + " has no placement mode to check against the pin"}
}

// pinVersion is the only pin form the sync accepts: a strict X.Y.Z, the form deskinstall's
// --release takes (with its v). The pin is read from the role worktree, which the role's own
// session can write, and it is spliced into a remedy the operator is told to run in a shell, so
// anything else is refused before it reaches a comparison or that text.
var pinVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// marketplacePin is the plugin pin a role worktree's project settings name:
// extraKnownMarketplaces.assay.source.ref, without a leading v, validated against pinVersion.
func marketplacePin(wt string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(wt, ".claude", "settings.json"))
	if err != nil {
		return "", fmt.Errorf("the marketplace pin could not be read: %v", err)
	}
	var s struct {
		Markets map[string]struct {
			// Src, not Source: a selector named Source reads as an Env reader to the env-key guard.
			Src struct {
				Ref string `json:"ref"`
			} `json:"source"`
		} `json:"extraKnownMarketplaces"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", fmt.Errorf("the marketplace pin could not be read: %v", err)
	}
	ref := strings.TrimPrefix(strings.TrimSpace(s.Markets["assay"].Src.Ref), "v")
	if ref == "" {
		return "", errors.New("the project settings name no assay marketplace pin (extraKnownMarketplaces.assay.source.ref)")
	}
	if !pinVersion.MatchString(ref) {
		return "", fmt.Errorf("the assay marketplace pin %q is not a release version (vX.Y.Z), so it is not checked or printed", ref)
	}
	return ref, nil
}

// pluginCLI is the slice of the claude plugin CLI the sync uses.
type pluginCLI struct {
	list   func() ([]byte, error)
	update func() error
}

func claudePluginCLI(wt, cfg string) pluginCLI {
	run := func(args ...string) ([]byte, error) {
		cmd := exec.Command("claude", args...)
		cmd.Dir = wt
		cmd.Env = append(os.Environ(), "CLAUDE_CONFIG_DIR="+cfg)
		return cmd.Output()
	}
	return pluginCLI{
		list:   func() ([]byte, error) { return run("plugin", "list", "--json") },
		update: func() error { _, err := run("plugin", "update", "assay@assay", "-s", "project"); return err },
	}
}

// projectRecord is the version of the assay@assay project-scope record for wt.
func projectRecord(raw []byte, wt string) (string, error) {
	var ps []struct {
		ID, Version, Scope, ProjectPath string
	}
	if err := json.Unmarshal(raw, &ps); err != nil {
		return "", fmt.Errorf("the plugin list is not the expected shape: %v", err)
	}
	want := cleanPath(wt)
	for _, p := range ps {
		if p.ID == "assay@assay" && p.Scope == "project" && cleanPath(p.ProjectPath) == want && p.Version != "" {
			return strings.TrimPrefix(p.Version, "v"), nil
		}
	}
	return "", fmt.Errorf("no assay@assay project record for the role worktree")
}

func cleanPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// claudeSync brings the role worktree's project record to the pin with the plugin CLI's own
// update (restoring the settings bytes it rewrites, and their mode) and reads it back. It never
// uninstalls: a record that still differs from the pin, behind it or ahead, fails the check and
// names the remedy.
func claudeSync(wt string, cli pluginCLI) syncReport {
	s := syncReport{Harness: "claude"}
	pin, err := marketplacePin(wt)
	if err != nil {
		s.Outcome, s.Detail = syncCouldNotCheck, err.Error()
		return s
	}
	s.Pin = pin
	read := func() (string, error) {
		raw, err := cli.list()
		if err != nil {
			return "", fmt.Errorf("claude plugin list: %v", err)
		}
		return projectRecord(raw, wt)
	}
	if s.Old, err = read(); err != nil {
		s.Outcome, s.Detail = syncCouldNotCheck, err.Error()
		return s
	}
	if s.Old == pin {
		s.New, s.Outcome, s.Detail = s.Old, syncOK, "the project record already equals the pin "+pin
		return s
	}
	settings := filepath.Join(wt, ".claude", "settings.json")
	before, err := os.ReadFile(settings)
	if err != nil {
		s.Outcome, s.Detail = syncCouldNotCheck, "the project settings could not be read: "+err.Error()
		return s
	}
	fi, err := os.Stat(settings)
	if err != nil {
		s.Outcome, s.Detail = syncCouldNotCheck, "the project settings mode could not be read: "+err.Error()
		return s
	}
	mode := fi.Mode().Perm()
	uerr := cli.update()
	if after, rerr := os.ReadFile(settings); rerr != nil || !bytes.Equal(after, before) {
		if werr := os.WriteFile(settings, before, mode); werr != nil {
			s.Outcome, s.Detail = syncFailed, "the project settings could not be restored after the update: "+werr.Error()
			return s
		}
	}
	// The update may have replaced the file, with the same bytes or not, so the original mode is
	// set again whether or not the bytes needed restoring.
	if now, serr := os.Stat(settings); serr != nil || now.Mode().Perm() != mode {
		if cerr := os.Chmod(settings, mode); cerr != nil {
			s.Outcome, s.Detail = syncFailed, "the project settings mode could not be restored after the update: "+cerr.Error()
			return s
		}
	}
	if s.New, err = read(); err != nil {
		s.Outcome, s.Detail = syncCouldNotCheck, err.Error()
		return s
	}
	if s.New == pin {
		s.Outcome, s.Detail = syncOK, fmt.Sprintf("the project record moved %s -> %s", s.Old, s.New)
		return s
	}
	s.Outcome = syncFailed
	s.Detail = fmt.Sprintf("the project record %s differs from the pin %s", s.New, pin)
	if uerr != nil {
		s.Detail += fmt.Sprintf(" (the update failed: %v)", uerr)
	}
	s.Detail += "; remedy, in the role worktree: re-point the marketplace to the pin first (claude plugin marketplace add medici-finance/assay@v" + pin + ", as upgrade-assay prints it), then claude plugin uninstall assay@assay -s project --keep-data && claude plugin install assay@assay -s project"
	return s
}

// deskinstallCursor runs deskinstall's Cursor placement against wt; check is its --check. bin is
// the cell's own desk-tools deskinstall (deskToolsBin, as liveClaims reaches desksupervise), never
// the first one on PATH, so the bundle's sha256 and attestation are checked by the pinned build.
// forge is the cell's CELL_FORGE, which deskinstall requires. The run returns deskinstall's exit
// code (0 clean or placed, 1 drift, anything else could-not-check).
func deskinstallCursor(bin, forge string) func(wt, pin string, check bool) (int, string) {
	return func(wt, pin string, check bool) (int, string) {
		args := deskinstallCursorArgs(forge, wt, pin, check)
		cmd := exec.Command(bin, args...)
		out, err := cmd.CombinedOutput()
		last := lastLine(out)
		var ee *exec.ExitError
		switch {
		case err == nil:
			return 0, last
		case errors.As(err, &ee):
			return ee.ExitCode(), last
		}
		return 2, err.Error()
	}
}

func deskinstallCursorArgs(forge, wt, pin string, check bool) []string {
	args := []string{"--harness", "cursor", "--forge", forge, "--repo", wt, "--release", "v" + pin}
	if check {
		args = append(args, "--check")
	}
	return args
}

func lastLine(b []byte) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// cursorSync places the pinned Cursor bundle with deskinstall and proves it with --check.
func cursorSync(wt, pin string, run func(wt, pin string, check bool) (int, string)) syncReport {
	s := syncReport{Harness: "cursor", Pin: pin}
	code, out := run(wt, pin, true)
	switch code {
	case 0:
		s.Old, s.New, s.Outcome, s.Detail = pin, pin, syncOK, "deskinstall --check: the placement already equals "+pin
		return s
	case 1:
		s.Old = "drift"
	default:
		s.Outcome, s.Detail = syncCouldNotCheck, "deskinstall --check could not check: "+out
		return s
	}
	if code, out = run(wt, pin, false); code != 0 {
		s.Outcome, s.Detail = syncFailed, fmt.Sprintf("deskinstall --release v%s failed (exit %d): %s", pin, code, out)
		return s
	}
	switch code, out = run(wt, pin, true); code {
	case 0:
		s.New, s.Outcome, s.Detail = pin, syncOK, "placed "+pin+"; deskinstall --check is clean"
	case 1:
		s.New, s.Outcome, s.Detail = "drift", syncFailed, "deskinstall --check still reports drift after the placement: "+out
	default:
		s.Outcome, s.Detail = syncCouldNotCheck, "deskinstall --check could not check after the placement: "+out
	}
	return s
}

// cycleRestart reopens role's window the way `up --role` does, and returns up's verdict. The child
// `up` runs with no stdin, so unless CELL_ATTENDED=1 is already in the environment it runs as an
// unattended `up` does even when cycle itself is on a terminal: the role window reopens, and a
// deskd that is down is not stood (standing it needs the operator's own attended `cellctl up`).
// cycle does not carry an affirmation it was not given into the child.
func (c *Cell) cycleRestart(role string) error {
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

// cycleHeartbeat is the heartbeat role's own cadence checkpoint records.
func (c *Cell) cycleHeartbeat(role string) (time.Time, error) {
	st, err := cellcadence.Read(c.cadenceDir(role))
	if err != nil {
		return time.Time{}, err
	}
	if st.Cell != c.Name || st.Role != role {
		return time.Time{}, errors.New("foreign cadence checkpoint scope")
	}
	return st.Heartbeat, nil
}

// --- the cobra verb -----------------------------------------------------------------------

func cycleCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cycle <cell> [role...]",
		Short: "drain each role window, sync its plugin placement to the pin, check it, restart it, confirm a heartbeat",
		Long: "Before it changes anything, the cycle shows its plan (one line per targeted role, running or down) and\n" +
			"takes the typed confirm code on the terminal; a wrong or absent code ends it with nothing paused, drained,\n" +
			"stopped or restarted. Then, for each targeted role (default: the cell's roles), one at a time: drain it (drain's stop of new work, wait\n" +
			"for idle and the handoff record, both within --drain-timeout, and per-role stop); bring its harness's plugin placement to the\n" +
			"marketplace pin and check it (claude: the worktree's project record against\n" +
			"extraKnownMarketplaces.assay.source.ref; cursor: deskinstall --release <pin>, proved by --check; codex has\n" +
			"no placement mode and reports could-not-check); reopen its window as `up --role` does; and wait for a\n" +
			"heartbeat newer than the restart. One report line per role names drained or forced, the plugin version\n" +
			"before and after, and the heartbeat.\n\n" +
			"On a drain timeout the role is not restarted: its stops are lifted so it keeps running, the held claims\n" +
			"are named, and the exit is non-zero — unless --force-after-timeout, which plans the stop with every held\n" +
			"claim abandoned for the operator's confirm. A failed placement check leaves the role down and says why;\n" +
			"a could-not-check one restarts it and the outcome is could-not-check. A role down before the cycle is\n" +
			"skipped. --all-at-once drains every targeted role together. The mechanism is interim (docs/cellctl.md\n" +
			"§Lifecycle).",
		Annotations: map[string]string{leadingArgsKey: "1"},
		Args:        cobra.MinimumNArgs(1),
	}
	set := declare(cmd,
		bBool("json", "print the cell-op-v1 document and nothing else on stdout"),
		cli.Binding{Key: "drain-timeout", Kind: cli.Duration, Flag: "drain-timeout", Default: cycleDefaultDrainTimeout, Usage: "how long each drain may wait, handoff records included (a role still busy then keeps running)"},
		cli.Binding{Key: "handoff-wait", Kind: cli.Duration, Flag: "handoff-wait", Default: drainDefaultHandoffWait, Usage: "how long an idle desk has to write its own handoff record, inside --drain-timeout"},
		cli.Binding{Key: "heartbeat-wait", Kind: cli.Duration, Flag: "heartbeat-wait", Default: cycleDefaultHeartbeatWait, Usage: "how long to wait for a heartbeat newer than the restart"},
		bBool("force-after-timeout", "on a drain timeout, plan the stop with every held claim abandoned (interactive confirm only)"),
		bBool("all-at-once", "drain every targeted role together instead of one at a time"),
	)
	markStateChanging(cmd)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		v := resolve(set, nil)
		c := lifecycleCell("cycle", args)
		roles := args[1:]
		if len(roles) == 0 {
			roles = append([]string(nil), c.Roles...)
		}
		if len(roles) == 0 {
			die("cycle: cell %s names no roles", c.Name)
		}
		// Named or defaulted from cell.env ROLES, every name is allowlisted before a path or the
		// child `up` argv is built from it.
		checkRoles("cycle", roles)
		o := cycleOpts{Roles: roles, DrainTimeout: v.Duration("drain-timeout"), HandoffWait: v.Duration("handoff-wait"),
			HeartbeatWait: v.Duration("heartbeat-wait"), Force: v.Bool("force-after-timeout"), AllAtOnce: v.Bool("all-at-once")}
		if o.DrainTimeout <= 0 || o.HeartbeatWait <= 0 || o.HandoffWait < 0 {
			die("cycle: --drain-timeout and --heartbeat-wait must be positive and --handoff-wait not negative")
		}
		emitAndExit(cmd, c.lifecycle().cycle(o, c.liveCycleOps(cmd)))
		return nil
	}
	return cmd
}
