package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellop"
	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// `cellctl up` converges the cell (example-stream/17). Before it composes any window it classifies
// each targeted role from the same probes the reconcile preflight (#2880) already trusts:
//
//   - up:     a live process holds the role's cadence lease. The role is left alone: no second launch,
//     no window closed, no window re-created.
//   - stale:  the lease is free but the checkpoint still says running, or a marked orphan is left. Plain
//     `up` never reconciles it. A dead record (or orphans alone): `up --plan` writes ONE cell-op plan
//     for the whole cell and `up --apply <plan-id>` clears it on a terminal, after the typed confirm.
//     Any other class is refused by --plan; its row names its own recovery (staleRecovery).
//   - absent: nothing is running and nothing is left. The role is launched.
//
// Launches are serialized: the next role's window opens only once the previous role's launch has
// taken its lease and passed bounded scratch admission (the lease record then names the role child), or
// has failed.

// The final per-role states of the up table.
const (
	upStateUp           = "up"
	upStateAlreadyUp    = "already-up"
	upStateReconciledUp = "reconciled+up"
	upStateScheduled    = "scheduled"
	upStateFailed       = "failed"

	// Dry-run only: what a real run would do to a role it did not find up.
	upStateWouldStart = "would-start"
	upStateStale      = "stale"
)

// upDryRunRow is a role's dry-run state for --json, from the same probe the dry-run line shows.
func upDryRunRow(c *Cell, p upProbe) upRow {
	switch p.Kind {
	case probeUp:
		return upRow{Role: p.Role, State: upStateAlreadyUp, PID: p.PID}
	case probeStale:
		return upRow{Role: p.Role, State: upStateStale, Detail: c.staleHint(p)}
	}
	return upRow{Role: p.Role, State: upStateWouldStart, Detail: "no window is open; a real run opens one"}
}

// The classes a role is probed into.
const (
	probeUp     = cellcadence.KindUp
	probeStale  = cellcadence.KindStale
	probeAbsent = cellcadence.KindAbsent
)

// upPoll is how often a launch waits on the lease record of the role it just opened.
var upPoll = 100 * time.Millisecond

// upDefaultLeaseWait bounds the wait for one role's launch to take its lease and start its child.
const upDefaultLeaseWait = 2 * time.Minute

// upProbe is one role's classification.
type upProbe struct {
	Role    string
	Kind    string // probeUp, probeStale or probeAbsent
	PID     int    // the live holder, when Kind is probeUp and a holder record names one
	Since   time.Time
	Entry   *reconcileEntry   // the stale evidence, when there is a record
	Orphan  bool              // a marked orphan of a free role was found
	Watched []cellstop.Marked // what only its killed desk's record proves
	// Running are this stale role's processes still running: the record's live pids and the
	// marked processes of the role. A record --plan cannot clear names them, so the operator
	// knows what must stop before `cadence recover --confirm-stopped`.
	Running []int
}

// class is the reconcile class that decides whether a stale role can be planned: only a proven-dead
// record (or orphans alone) is.
func (p upProbe) class() string { return p.observation().Class() }

func (p upProbe) planned() bool { return p.observation().Plannable() }

// watchedTops are what the role's killed desk left and the apply also stops, without what runs beneath
// another of them: that goes with it.
func (p upProbe) watchedTops() (tops []cellstop.Marked) {
	for _, o := range p.Watched {
		if !slices.ContainsFunc(p.Watched, func(above cellstop.Marked) bool { return above.PID == o.Parent }) {
			tops = append(tops, o)
		}
	}
	return tops
}

// watchedToo names them for the operator. What the apply goes by is leftPreconditions.
func (p upProbe) watchedToo() string {
	var names []string
	for _, o := range p.watchedTops() {
		names = append(names, fmt.Sprintf("pid %d (%q)", o.PID, o.Identity))
	}
	if len(names) == 0 {
		return ""
	}
	return ", and what its killed desk left running: " + strings.Join(names, ", ") + ", with what runs beneath"
}

// leftKey is the key of a precondition about one process that a killed desk left; its value is the
// process's start time. Together they are the only list of what the apply may stop of these: the
// summary is for a person, and holds names that the processes chose.
func leftKey(role string) string { return roleKey(role, "left-running") + "/" }

func (p upProbe) leftPreconditions() (left []cellop.Precondition) {
	for _, o := range p.watchedTops() {
		left = append(left, cellop.Precondition{Key: leftKey(p.Role) + strconv.Itoa(o.PID), Value: o.Start})
	}
	return left
}

// plannedLeft reads them back from the action.
func plannedLeft(role string, a cellop.Action) (left []cellstop.ID) {
	for _, pc := range a.Preconditions {
		if pid, ok := strings.CutPrefix(pc.Key, leftKey(role)); ok {
			if n, err := strconv.Atoi(pid); err == nil {
				left = append(left, cellstop.ID{PID: n, Start: pc.Value})
			}
		}
	}
	return left
}

// measureLeft measures them again. One that has ended since needs no new plan; a pid that is another
// process's now does.
func measureLeft(role string, a cellop.Action) (now []cellop.Precondition, err error) {
	for _, id := range plannedLeft(role, a) {
		start, gone, err := deskkit.ProcessStart(id.PID)
		value := id.Start
		switch v := cellcadence.JudgeProcess(id.Start, cellcadence.ProcessProbe{Start: start, Gone: gone, Err: err}); {
		case v.Unknown():
			return nil, fmt.Errorf("pid %d cannot be told from another process: %w", id.PID, err)
		case v == cellcadence.ProcessReused:
			value = start
		}
		now = append(now, cellop.Precondition{Key: leftKey(role) + strconv.Itoa(id.PID), Value: value})
	}
	return now, nil
}

// plannedOnly spares what a killed desk left and the plan neither names nor has beneath one that it
// names.
func plannedOnly(planned []cellstop.ID, watched []cellstop.Marked) func(cellstop.Marked) bool {
	may := map[int]bool{}
	for range watched {
		for _, o := range watched {
			if may[o.Parent] || slices.Contains(planned, cellstop.ID{PID: o.PID, Start: o.Start}) {
				may[o.PID] = true
			}
		}
	}
	return func(o cellstop.Marked) bool { return o.Watched && !may[o.PID] }
}

// observation is the probe as the lifecycle model judges it.
func (p upProbe) observation() cellcadence.RoleObservation {
	o := cellcadence.RoleObservation{Kind: p.Kind, HasRecord: p.Entry != nil, Orphan: p.Orphan}
	if p.Entry != nil {
		o.RecordClass = p.Entry.Class
	}
	return o
}

// probeUpRoles classifies roles. comms, when configured, is inventoried too: a stale comms record
// is reported through the returned plan, not as a role.
func (c *Cell) probeUpRoles(roles []string, comms *deskCommsConfig) ([]upProbe, *reconcilePlan) {
	plan := c.reconcileInventory(roles, comms)
	entries := map[string]*reconcileEntry{}
	for _, e := range plan.Entries {
		entries[e.Role] = e
	}
	orphans := map[string]bool{}
	for _, o := range plan.Orphans {
		orphans[o.Role] = true
	}
	var out []upProbe
	for _, role := range roles {
		p := upProbe{Role: role}
		busy, err := cellcadence.Probe(c.cadenceDir(role))
		switch {
		case err != nil:
			p.Kind = probeStale
			p.Entry = &reconcileEntry{Role: role, Class: reconcileCNC, unprobed: true, Evidence: []string{"the lease could not be probed: " + err.Error()}}
		case busy:
			p.Kind = probeUp
			if h, herr := cellcadence.Holder(c.cadenceDir(role)); herr == nil && h != nil {
				p.PID, p.Since = h.PID, h.Acquired
			}
		case entries[role] != nil && entries[role].Class != reconcileOwned:
			p.Kind, p.Entry = probeStale, entries[role]
		case orphans[role]:
			p.Kind, p.Orphan = probeStale, true
		default:
			p.Kind = probeAbsent
		}
		for _, o := range plan.Watched {
			if o.Role == role {
				p.Watched = append(p.Watched, o)
			}
		}
		if p.Kind == probeStale && p.Entry != nil {
			p.Running = p.Entry.running()
		}
		out = append(out, p)
	}
	return out, plan
}

// commsStale reports a stale comms record in plan.
func commsStale(plan *reconcilePlan) *reconcileEntry {
	for _, e := range plan.Entries {
		if e.Role == "comms" && e.Class != reconcileOwned {
			return e
		}
	}
	return nil
}

// upRow is one line of the final table.
type upRow struct {
	Role   string
	State  string
	Detail string
	PID    int
}

func (r upRow) ok() bool { return r.State != upStateFailed }

// firstOutLine is the first non-empty line of s, verbatim.
func firstOutLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(l); t != "" {
			return t
		}
	}
	return ""
}

// upTargets is the role set `up` converges: every --role given (in the cell's own order), else the
// ROLES of cell.env as --no-the-desk / --with-the-desk shape them. A role the cell does not run is
// refused by name.
func (c *Cell) upTargets(requested []string, noTheDesk bool) []string {
	all := c.upRoles(noTheDesk)
	if len(requested) == 0 {
		return all
	}
	want := map[string]bool{}
	for _, r := range requested {
		r = normalizeRole(r) // a retired role name (pr-review-desk) selects its renamed window
		if !valueIn(r, all) {
			die("up: --role %s is not a role of cell '%s' (roles: %s)", r, c.Name, strings.Join(all, " "))
		}
		want[r] = true
	}
	var out []string
	for _, r := range all {
		if want[r] {
			out = append(out, r)
		}
	}
	return out
}

// staleHint is the row detail for a stale role: the evidence, then the way out.
func (c *Cell) staleHint(p upProbe) string {
	why := "stale state from a previous session"
	if p.Entry != nil && len(p.Entry.Evidence) > 0 {
		why = staleWhy(p.Entry.Evidence, p.class())
	} else if p.Orphan {
		why = "a marked process of this role survived its window"
	}
	unprobed := p.Entry != nil && p.Entry.unprobed
	return "stale (" + why + "); not reconciled by up: " + c.staleRecovery(p.Role, p.class(), unprobed, p.Running)
}

// commsStaleHint is staleHint for the comms service's stale record.
func (c *Cell) commsStaleHint(e *reconcileEntry) string {
	why := "stale state from a previous session"
	if len(e.Evidence) > 0 {
		why = staleWhy(e.Evidence, e.Class)
	}
	return "stale (" + why + "); not reconciled by up: " + c.staleRecovery("comms", e.Class, e.unprobed, e.running())
}

// staleWhy is the evidence a stale hint shows. A proven-dead record shows its first line, as it
// always has. Any other class shows every line: the first alone ("no owner record survived ...")
// does not say what made the record alive or could-not-check, and the rest names the pids.
func staleWhy(evidence []string, class string) string {
	if class == reconcileDead {
		return evidence[0]
	}
	return strings.Join(evidence, "; ")
}

// staleRecovery names the way out of a stale role (or comms) record by the one verb that accepts
// its class (#6192). `up --plan` plans only a proven-dead record, so only that class is pointed at
// it. Any other record whose lease is free (alive, or could-not-check: no owner record survived
// with a start time, an unreadable or foreign checkpoint) is refused by --plan and cleared by
// `cadence recover --confirm-stopped` (`comms recover --confirm-stopped` for the service) once the
// operator has confirmed the prior harness stopped. A lease that could not be probed is refused by
// both, since each takes the lease; it is named as such, never pointed at either.
func (c *Cell) staleRecovery(role, class string, unprobed bool, running []int) string {
	if class == reconcileDead {
		return "cellctl up " + c.Name + " --plan"
	}
	recheckCmd := "check it with cellctl cadence " + c.Name + " status " + role + ", then run cellctl up " + c.Name + " --role " + role
	recoverCmd := "cellctl cadence " + c.Name + " recover " + role + " --confirm-stopped, then cellctl up " + c.Name + " --role " + role
	stopped := "the prior harness and all its children have stopped"
	if role == "comms" {
		recheckCmd = "run cellctl up " + c.Name
		recoverCmd = "cellctl comms " + c.Name + " recover --confirm-stopped, then cellctl up " + c.Name
		stopped = "the prior gateway, drain and every owned child have stopped"
	}
	if len(running) > 0 {
		stopped += " (still running: pid " + joinInts(running) + ")"
	}
	if unprobed {
		return "neither --plan nor a recover verb can clear it (" + class + ": its lease could not be probed, and both take the lease): once " + stopped + ", repair the lease file by hand, then " + recheckCmd
	}
	return "--plan does not clear it (" + class + "): once " + stopped + ", run " + recoverCmd
}

// awaitRoleLease waits for the window just opened for role to take the role lease and start its
// child. The lease record names the child only after the launch passed lease acquisition and the
// bounded scratch admission, so that is the gate the next window waits on. A launch that took the lease and
// released it without a child failed; one that never took it within wait failed too. A launch that
// died and left its error line (launch_death.go) failed at once, and with that line.
//
// A cadenced role relaunched less than one interval after its last pass holds the lease and idles
// until its next pass is due, so it never names a child. That is a healthy launch, not a failed
// one: a live holder whose checkpoint is idle (not running), whose next pass is still in the future
// and whose heartbeat is newer than the launch (since) is scheduled. The returned string is the
// scheduled detail, empty when a child started.
func (c *Cell) awaitRoleLease(role string, wait time.Duration, since time.Time) (string, error) {
	dir := c.cadenceDir(role)
	deadline := time.Now().Add(wait)
	sawLease := false
	for {
		busy, err := cellcadence.Probe(dir)
		if err != nil {
			return "", fmt.Errorf("the role lease could not be probed: %v", err)
		}
		if busy {
			sawLease = true
			if h, herr := cellcadence.Holder(dir); herr == nil && h != nil && h.ChildPID > 0 {
				return "", nil
			}
			if st, serr := cellcadence.Read(dir); serr == nil && st.Mode == "" && !st.Running &&
				st.Cell == c.Name && st.Role == role &&
				!st.Heartbeat.Before(since) && st.NextDue.After(time.Now()) {
				return "holds the role lease; next pass due " + st.NextDue.UTC().Format(time.RFC3339), nil
			}
		} else if line := c.launchDied(role, since); line != "" {
			return "", fmt.Errorf("the launch ended before a role child started: %s", line)
		} else if sawLease {
			return "", errors.New("the role lease was released before a role child started: the launch failed after taking it")
		}
		if !time.Now().Before(deadline) {
			if sawLease {
				return "", fmt.Errorf("the role lease is held but no role child started within %s", wait)
			}
			return "", fmt.Errorf("no role lease was taken within %s: the window did not start the role", wait)
		}
		time.Sleep(upPoll)
	}
}

// convergeRoles brings every probed role to its final state, one launch at a time. open starts the
// role's window and returns the window's first error line. reconciled names the roles whose stale
// state was just cleared by an applied plan.
func (c *Cell) convergeRoles(probes []upProbe, reconciled map[string]bool, gate func(role string, since time.Time) (string, error), open func(role string) error) []upRow {
	var rows []upRow
	began := c.launchStarted
	if began.IsZero() {
		began = time.Now()
	}
	confirmed := 0
	requested := 0
	for _, p := range probes {
		if p.Kind == probeAbsent {
			requested++
		}
	}
	for _, p := range probes {
		switch p.Kind {
		case probeUp:
			d := "a live process holds the role lease; left alone"
			if p.PID > 0 {
				d = "pid " + strconv.Itoa(p.PID)
				if !p.Since.IsZero() {
					d += " since " + p.Since.UTC().Format(time.RFC3339)
				}
			}
			rows = append(rows, upRow{Role: p.Role, State: upStateAlreadyUp, Detail: d, PID: p.PID})
		case probeStale:
			rows = append(rows, upRow{Role: p.Role, State: upStateFailed, Detail: c.staleHint(p)})
		default:
			c.clearLaunchDeath(p.Role)
			launched := time.Now().UTC().Add(-time.Second)
			if err := open(p.Role); err != nil {
				rows = append(rows, upRow{Role: p.Role, State: upStateFailed, Detail: firstOutLine(err.Error())})
				continue
			}
			sched, err := gate(p.Role, launched)
			if err != nil {
				rows = append(rows, upRow{Role: p.Role, State: upStateFailed, Detail: firstOutLine(err.Error())})
				continue
			}
			if sched == "" && (c.houseMechanics() || c.Kind == "k8s") {
				// The lease holder, or the desk process, running in the window completes the role's surface receipt.
				c.bindSurface(p.Role)
			}
			if sched == "" {
				confirmed++
				if confirmed == 1 {
					c.recordLaunchStep("launch-first-start", time.Since(began), nil)
				}
			}
			state := upStateUp
			if reconciled[p.Role] {
				state = upStateReconciledUp
			}
			if sched != "" {
				state = upStateScheduled
			}
			rows = append(rows, upRow{Role: p.Role, State: state, Detail: sched})
		}
	}
	if requested > 0 && confirmed == requested {
		c.recordLaunchStep("launch-all-starts", time.Since(began), nil)
	}
	return rows
}

// upDryRunLine is a role's line of the dry-run plan from the same probe a real run acts on. An
// absent role keeps the line it always had: the command its window would run.
func (c *Cell) upDryRunLine(p upProbe, cmd string) string {
	switch p.Kind {
	case probeUp:
		d := "already-up"
		if p.PID > 0 {
			d += " (pid " + strconv.Itoa(p.PID) + ")"
		}
		return "[dry-run] " + p.Role + ": " + d + "; left alone, no window opened"
	case probeStale:
		return "[dry-run] " + p.Role + ": " + c.staleHint(p)
	}
	return "[dry-run] " + p.Role + ": " + cmd
}

// printUpTable writes the final table, one row per targeted role.
func printUpTable(w io.Writer, rows []upRow) {
	width := len("ROLE")
	for _, r := range rows {
		if len(r.Role) > width {
			width = len(r.Role)
		}
	}
	fmt.Fprintf(w, "[up] %-*s  %-13s  %s\n", width, "ROLE", "STATE", "DETAIL")
	for _, r := range rows {
		fmt.Fprintf(w, "[up] %-*s  %-13s  %s\n", width, r.Role, r.State, r.Detail)
	}
}

func upRowsOK(rows []upRow) bool {
	for _, r := range rows {
		if !r.ok() {
			return false
		}
	}
	return true
}

// upResult is the cell-op-result for a launch run: one entry per targeted role.
func upResult(cell string, started time.Time, rows []upRow) cellop.Result {
	r := cellop.NewResult("up", cell, started)
	r.Finish(cellop.OK, "", "", time.Now())
	withRoles(&r, rows)
	return r
}

// --- the machine seam: up --plan, up --apply ---------------------------------------------------

func roleKey(role, what string) string { return "role/" + role + "/" + what }

// planPreconditions is the ONE place a role's state and class preconditions are built, for the plan
// `up --plan` stores and for the fresh measurement `up --apply` compares it with, so the two
// cannot disagree about what a role's class is. The values are the lifecycle model's.
func planPreconditions(role string, obs cellcadence.RoleObservation) []cellop.Precondition {
	state, class := obs.Preconditions()
	return []cellop.Precondition{{Key: roleKey(role, "state"), Value: state}, {Key: roleKey(role, "class"), Value: class}}
}

const reconcilePrefix = "reconcile-"

// upActions is the ONE reconcile plan's action list for the whole cell: one action per stale role
// (and the comms service) whose record is proven dead. Alive and could-not-check records are never
// planned; they are named so the operator sees why.
func (c *Cell) upActions(probes []upProbe, comms *reconcileEntry) (actions []cellop.Action, notPlanned []string) {
	for _, p := range probes {
		if p.Kind != probeStale {
			continue
		}
		if !p.planned() {
			notPlanned = append(notPlanned, p.Role+": "+c.staleHint(p))
			continue
		}
		actions = append(actions, cellop.Action{
			ID: reconcilePrefix + p.Role, Cell: c.Name,
			Summary:       "clear " + p.Role + "'s stale checkpoint and stop its marked orphans" + p.watchedToo() + " (never a live process)",
			Preconditions: append(planPreconditions(p.Role, p.observation()), p.leftPreconditions()...),
		})
	}
	if comms != nil {
		if comms.Class == reconcileDead {
			actions = append(actions, cellop.Action{
				ID: reconcilePrefix + "comms", Cell: c.Name,
				Summary:       "clear the comms service's stale checkpoint (never a live process)",
				Preconditions: planPreconditions("comms", cellcadence.RoleObservation{Kind: probeStale, HasRecord: true, RecordClass: comms.Class}),
			})
		} else {
			notPlanned = append(notPlanned, "comms: "+c.commsStaleHint(comms))
		}
	}
	return actions, notPlanned
}

// upPlan is `up --plan [--json]`: one plan for the whole cell, or an ok result saying there is
// nothing stale to plan. It changes nothing but the plan store.
func upPlan(cmd *cobra.Command, c *Cell, roles []string) {
	if !c.houseMechanics() {
		die("up: --plan is for house cells; '%s' is a %s cell", c.Name, c.Kind)
	}
	commsCfg, err := c.loadDeskComms()
	if err != nil {
		commsCfg = nil
	}
	probes, plan := c.probeUpRoles(roles, commsCfg)
	actions, notPlanned := c.upActions(probes, commsStale(plan))
	for _, n := range notPlanned {
		fmt.Fprintf(os.Stderr, "[up] not planned: %s\n", n)
	}
	if len(actions) == 0 {
		r := cellop.NewResult("up", c.Name, time.Now())
		detail := "no stale role to reconcile; cellctl up " + c.Name + " starts the roles that are not running"
		outcome := cellop.OK
		reason := ""
		if len(notPlanned) > 0 {
			outcome, reason = cellop.CouldNotCheck, cellop.ReasonUnmeasured
			detail = "nothing can be planned: " + strings.Join(notPlanned, "; ")
		}
		r.Finish(outcome, reason, detail, time.Now())
		emitResult(cmd, r)
		exitWith(r.ExitCode())
	}
	cellopPlan(cmd, c, "up", actions)
}

// upVerb is the verb the adapter applies a stored up plan with.
func upVerb(comms *deskCommsConfig, dry bool) cellopVerb {
	return cellopVerb{
		Verb: "up",
		Measure: func(c *Cell, a cellop.Action) ([]cellop.Precondition, error) {
			role := strings.TrimPrefix(a.ID, reconcilePrefix)
			if role == a.ID || role == "" {
				return nil, fmt.Errorf("action %s is not a reconcile action", a.ID)
			}
			if role == "comms" {
				if comms == nil {
					return nil, errors.New("comms is not configured for this cell")
				}
				plan := c.reconcileInventory(nil, comms)
				e := commsStale(plan)
				obs := cellcadence.RoleObservation{Kind: probeAbsent}
				if e != nil {
					obs = cellcadence.RoleObservation{Kind: probeStale, HasRecord: true, RecordClass: e.Class}
				}
				return planPreconditions(role, obs), nil
			}
			probes, _ := c.probeUpRoles([]string{role}, nil)
			left, err := measureLeft(role, a)
			return append(planPreconditions(role, probes[0].observation()), left...), err
		},
		Run: func(c *Cell, a cellop.Action) (string, error) {
			if dry {
				return "dry run: stale state left in place", nil
			}
			role := strings.TrimPrefix(a.ID, reconcilePrefix)
			var plan *reconcilePlan
			var roles []string
			var cfg *deskCommsConfig
			if role == "comms" {
				cfg = comms
				plan = c.reconcileInventory(nil, cfg)
			} else {
				roles = []string{role}
				plan = c.reconcileInventory(roles, nil)
			}
			if why := plan.blocked(); why != "" {
				return "", errors.New(why)
			}
			plan.spare = plannedOnly(plannedLeft(role, a), plan.Watched)
			if err := c.reconcileApply(plan, roles, cfg, os.Stdout); err != nil {
				return "", err
			}
			return "stale state cleared", nil
		},
	}
}

// reconciledRoles are the roles whose reconcile action completed in an applied result.
func reconciledRoles(r cellop.Result) map[string]bool {
	out := map[string]bool{}
	for _, a := range r.Actions {
		if a.Outcome == cellop.ActionOK && strings.HasPrefix(a.ID, reconcilePrefix) {
			out[strings.TrimPrefix(a.ID, reconcilePrefix)] = true
		}
	}
	return out
}

// withRoles folds the table into a result: one entry per targeted role, and the outcome lowered to
// partial when a role failed after the plan was applied.
func withRoles(r *cellop.Result, rows []upRow) {
	for _, row := range rows {
		state := row.State
		fields := map[string]*string{}
		if row.Detail != "" {
			d := row.Detail
			fields["detail"] = &d
		}
		if row.PID > 0 {
			p := strconv.Itoa(row.PID)
			fields["pid"] = &p
		}
		r.Roles = append(r.Roles, cellop.Role{Role: row.Role, State: &state, Fields: fields})
	}
	if !upRowsOK(rows) && r.Outcome == cellop.OK {
		failed := 0
		for _, row := range rows {
			if !row.ok() {
				failed++
			}
		}
		// Partial once anything completed (an applied action, or a role that came up); failed otherwise.
		o := cellop.Failed
		if len(r.Actions) > 0 || failed < len(rows) {
			o = cellop.Partial
		}
		what := fmt.Sprintf("%d of %d roles failed", failed, len(rows))
		if len(r.Actions) > 0 {
			what += " after the plan was applied"
		}
		r.Finish(o, cellop.ReasonActionFailed, what, time.Now())
	}
}
