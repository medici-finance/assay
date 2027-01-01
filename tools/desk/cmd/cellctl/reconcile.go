package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellscratch"
	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The reconcile preflight (`cellctl up`, and `cellctl desk` for its one role) turns the stale
// state a hand-closed or crashed session leaves behind into ONE inventory and, on a terminal,
// ONE question — instead of a refusal per role and a by-hand recovery.
//
// Evidence, never a pid alone:
//   - A role lease that a live process holds is "owned": a running window. It is listed for
//     context and never touched.
//   - With the lease free, the supervisor and role child named by the lease's surviving owner
//     record are each checked by pid AND start time. A pid that is gone, or that now belongs to a
//     process with a different start time (pid reuse), is evidence of death; the reused pid is
//     never signalled. A match is "alive". Anything unmeasured is "could-not-check", which is
//     never treated as dead.
//   - A process is an orphan candidate only when it carries this cell's marker (ASSAY_CELL,
//     ASSAY_CELL_DIR, ASSAY_CELL_ROLE, stamped on every child cellctl launches) for a role whose
//     lease is free, and it was re-parented to pid 1 (or descends, through marked parents, from
//     one that was). Paths and command lines are never ownership proof.
//
// Any alive or could-not-check record, a non-terminal stdin, or any answer but yes refuses as
// before — with the full inventory and the exact commands, rather than the first refusal hit.
// There is deliberately no --yes flag: clearing stays a human act, as --confirm-stopped intends.

const (
	reconcileOwned = cellcadence.ClassOwned
	reconcileDead  = cellcadence.ClassDead
	reconcileAlive = cellcadence.ClassAlive
	reconcileCNC   = cellcadence.ClassCouldNotCheck
)

// orphanGrace is how long a SIGTERMed orphan has before SIGKILL.
var orphanGrace = 5 * time.Second

type reconcileEntry struct {
	Role     string // a role name, or "comms"
	Class    string
	State    cellcadence.State
	HasState bool
	Start    string // the recorded supervisor start time, when an owner record survived
	PIDs     []int  // recorded processes that are still alive: never signalled
	Evidence []string
	Surface  *commsSurface
	// group is the recorded role child's process-group id once that child is proven gone: its
	// surviving members are the descendants the marker cannot always attribute.
	group int
	// unprobed: the lease itself could not be probed, so no verb that takes the lease (a plan's
	// apply, `cadence recover`, `comms recover`) can clear this record.
	unprobed bool
	// marked are the role's marked processes found running beside this record (orphans and owned
	// children). They are never ownership proof; a stale hint lists them as what must stop first.
	marked []int
}

// running is every pid a stale hint lists as still running for this record: its recorded pids and
// the role's marked processes.
func (e *reconcileEntry) running() []int {
	return append(append([]int(nil), e.PIDs...), e.marked...)
}

type reconcilePlan struct {
	Entries   []*reconcileEntry
	Orphans   []cellstop.Marked
	Watched   []cellstop.Marked // what only a killed supervisor's record proves; never a reason to refuse
	Kept      []keptReport      // what of that a stop would leave, or why it could not be told
	Live      []cellstop.Marked // marked processes that are not orphans: an owned child is alive
	ScanErr   error             // the orphan scan could not run: could-not-check
	unseen    error             // the same, also where there is no stale state that waits for it
	scanned   bool
	commsCfg  *deskCommsConfig
	protected []int
	// spare, when set, names the orphans that nobody agreed to end: before one is signalled, the
	// apply stops with errSpared. One of Watched is left running instead, and named. keepStops leaves
	// the STOP files that a person set.
	spare     func(cellstop.Marked) bool
	keepStops bool
}

type reconcileIO struct {
	DryRun bool
	TTY    bool
	In     io.Reader
	Out    io.Writer
}

func (c *Cell) cellMarker() cellstop.Marker { return cellstop.Marker{Cell: c.Name, Dir: c.Dir} }

// stampCellMarker sets this cell's marker for role on a child environment, replacing any marker
// the launching shell carried (a cellctl run from inside another role inherits that role's). A mark
// set by hand to outlive a desk was meant for that shell's own helper: what is started here
// gets cellctl's own in its place.
func (c *Cell) stampCellMarker(env []string, role string) []string {
	for _, kv := range c.cellMarker().Env(role) {
		k, v, _ := strings.Cut(kv, "=")
		env = envSet(env, k, v)
	}
	if slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, cellstop.EnvOutlivesDesk+"=") }) {
		env = envSet(env, cellstop.EnvOutlivesDesk, cellstop.MarkedByCellctl)
	}
	return env
}

// dropInheritedCellMarker removes a cell marker this cellctl inherited (it was started from
// inside a role window) from its own environment, before anything is launched. Every process
// cellctl starts without composing an environment — a tmux server or window, a herdr or orca
// surface, deskd — inherits os.Environ, and a long-lived cockpit process carrying a role's
// marker would read as that role's orphan once the role's lease is free. Only the role child and
// the comms service are stamped, explicitly (stampCellMarker).
func dropInheritedCellMarker() {
	for _, k := range []string{cellstop.EnvCell, cellstop.EnvCellDir, cellstop.EnvCellRole} {
		_ = os.Unsetenv(k)
	}
	markOutlivesDesk()
}

// dropInheritedScratchID does the same for the scratch task id, at the start of the verbs
// that launch a desk or its cockpit. A live process carrying a task's id proves that task's
// desk is not finished, so a tmux server started from inside a desk would hold that desk's
// scratch for as long as the server runs. It is not dropped for every verb: `scratch ack`
// reads it.
func dropInheritedScratchID() { _ = os.Unsetenv(cellstop.EnvScratchID) }

// dropInheritedGitLabToken removes GITLAB_TOKEN from cellctl's own environment, before anything
// is launched. It is the owner's token that `deskgitlab create` asks for. In the usual
// setup the same shell then starts the desks, and a role window inherits that shell, so every
// agent would hold a credential that can push to main, merge, and approve as any account. No
// role needs it: each acts with the token file in its own store. cellctl does not read it either.
func dropInheritedGitLabToken() { _ = os.Unsetenv("GITLAB_TOKEN") }

// reconcilePreflight runs the preflight for a launch and dies on refusal. verb names the
// refusal ("up" or "desk"); refusal is the line the launch has always died with.
func (c *Cell) reconcilePreflight(verb string, roles []string, comms *deskCommsConfig, dryRun bool, refusal string) {
	err := c.reconcile(roles, comms, reconcileIO{DryRun: dryRun, TTY: isTTY(os.Stdin) && isTTY(os.Stdout), In: os.Stdin, Out: os.Stdout})
	if err != nil {
		if refusal != "" {
			die("%s", refusal)
		}
		die("%s: %v", verb, err)
	}
}

var errReconcileRefused = errors.New("stale cell state; reconcile before restarting (inventory and commands above)")

func (c *Cell) reconcile(roles []string, comms *deskCommsConfig, rio reconcileIO) error {
	if !c.houseMechanics() {
		return nil
	}
	plan := c.reconcileInventory(roles, comms)
	if !plan.actionable() {
		// A record is not needed to launch, so nothing is asked about these alone.
		plan.printKept(rio.Out)
		plan.printWatched(rio.Out, nil)
		return nil
	}
	plan.print(rio.Out, c)
	if rio.DryRun {
		fmt.Fprintln(rio.Out, "[reconcile] dry run: nothing was changed")
		return nil
	}
	// Orphans alone never blocked a launch before this preflight existed, so declining to stop
	// them (or having no terminal to ask on) keeps launching, as it always did.
	refusal := errReconcileRefused
	if !plan.staleRecords() {
		refusal = nil
	}
	if why := plan.blocked(); why != "" {
		fmt.Fprintf(rio.Out, "[reconcile] refusing to clear anything: %s\n", why)
		plan.printCommands(rio.Out, c)
		return errReconcileRefused
	}
	if !rio.TTY {
		fmt.Fprintln(rio.Out, "[reconcile] not a terminal: nothing is cleared without a human answer")
		plan.printCommands(rio.Out, c)
		return refusal
	}
	_, _ = fmt.Fprintf(rio.Out, "Clear stale state and stop %d orphaned processes? [y/N] ", len(plan.stoppable()))
	if !readYes(rio.In) {
		fmt.Fprintln(rio.Out, "[reconcile] not confirmed: nothing was changed")
		plan.printCommands(rio.Out, c)
		return refusal
	}
	if err := c.reconcileApply(plan, roles, comms, rio.Out); err != nil {
		fmt.Fprintf(rio.Out, "[reconcile] stopped: %v\n", err)
		after := c.reconcileInventory(roles, comms)
		if after.actionable() {
			after.print(rio.Out, c)
			after.printCommands(rio.Out, c)
		}
		return errReconcileRefused
	}
	fmt.Fprintln(rio.Out, "[reconcile] stale state cleared; continuing")
	return nil
}

// readYes reads one answer line byte by byte, so nothing past the newline is consumed from a
// stdin that the launch may hand on (a tmux attach).
func readYes(in io.Reader) bool {
	if in == nil {
		return false
	}
	var line []byte
	b := make([]byte, 1)
	for len(line) < 64 {
		n, err := in.Read(b)
		if n == 1 {
			if b[0] == '\n' {
				break
			}
			line = append(line, b[0])
		}
		if err != nil {
			break
		}
	}
	a := strings.ToLower(strings.TrimSpace(string(line)))
	return a == "y" || a == "yes"
}

func (p *reconcilePlan) actionable() bool {
	if len(p.Orphans) > 0 {
		return true
	}
	for _, e := range p.Entries {
		if e.Class != reconcileOwned {
			return true
		}
	}
	return false
}

// stoppable is every process a yes stops.
func (p *reconcilePlan) stoppable() []cellstop.Marked {
	return append(append([]cellstop.Marked(nil), p.Orphans...), p.Watched...)
}

// staleRecords reports a record a launch would refuse on (anything but a live owner).
func (p *reconcilePlan) staleRecords() bool {
	for _, e := range p.Entries {
		if e.Class != reconcileOwned {
			return true
		}
	}
	return false
}

// blocked names why nothing may be cleared, or "" when every stale record is proven dead.
func (p *reconcilePlan) blocked() string {
	var why []string
	for _, e := range p.Entries {
		switch e.Class {
		case reconcileAlive:
			why = append(why, e.Role+" is still running (alive means refuse, never kill)")
		case reconcileCNC:
			why = append(why, e.Role+" could not be checked (never treated as dead)")
		}
	}
	if p.ScanErr != nil {
		why = append(why, "the cell's processes could not be listed: "+p.ScanErr.Error())
	}
	return strings.Join(why, "; ")
}

func (c *Cell) reconcileInventory(roles []string, comms *deskCommsConfig) *reconcilePlan {
	return c.inventory(roles, comms, true)
}

// inventory is the reconcile's reading. kept adds what a killed supervisor's own record proves; a
// caller that only asks whether anything of the role still runs, and stops nothing, leaves it out.
func (c *Cell) inventory(roles []string, comms *deskCommsConfig, kept bool) *reconcilePlan {
	plan := &reconcilePlan{commsCfg: comms}
	eligible := map[string]*reconcileEntry{} // roles whose lease is free
	inventoried := map[string]bool{}
	add := func(role, dir string, isComms bool) {
		inventoried[role] = true
		e, free := c.inventoryRecord(role, dir, isComms)
		if e != nil {
			plan.Entries = append(plan.Entries, e)
		}
		if free {
			eligible[role] = e
		}
	}
	for _, role := range roles {
		add(role, c.cadenceDir(role), false)
	}
	if comms != nil {
		add("comms", c.commsDir(), true)
	}
	plan.protected = c.liveLeaseHolders()
	var groups []int
	byGroup := map[int]*reconcileEntry{}
	for _, e := range plan.Entries {
		if e.group > 1 {
			groups = append(groups, e.group)
			byGroup[e.group] = e
		}
	}
	marked, unattributed, err := cellstop.Scan(c.cellMarker(), plan.protected, groups)
	if err != nil {
		// Could-not-check matters only when there is stale state to clear: a clean launch was
		// never gated on a process listing and is not now.
		plan.unseen = err
		for _, e := range plan.Entries {
			if e.Class != reconcileOwned {
				plan.ScanErr = err
				break
			}
		}
		if kept {
			// What is kept does not need that listing to be named. The file stays for a launch that
			// has it, since without it nothing can be offered.
			plan.Watched, _, plan.Kept = c.addKeptStrays(nil, nil, eligible, plan.protected)
			for _, role := range slices.Sorted(maps.Keys(eligible)) {
				for _, path := range c.keptFiles(role) {
					if c.keptTold[path] {
						delete(c.keptTold, path)
						plan.Kept = append(plan.Kept, keptReport{role, cellstop.Report{Err: err}})
					}
				}
			}
		}
		return plan
	}
	if kept {
		marked, unattributed, plan.Kept = c.addKeptStrays(marked, unattributed, eligible, plan.protected)
	}
	plan.scanned = true
	// A live member of a dead role child's process group descends from that child, but without a
	// readable marker its ownership is not proven: it keeps the record alive (refuse, never kill).
	for g, members := range unattributed {
		e := byGroup[g]
		for _, u := range members {
			e.Class = reconcileAlive
			e.PIDs = append(e.PIDs, u.PID)
			e.Evidence = append(e.Evidence, fmt.Sprintf("pid %d (%q) is still in the dead role child's process group %d with no readable cell marker; it is never signalled", u.PID, u.Identity, g))
		}
	}
	recorded := map[int]bool{}
	for _, e := range plan.Entries {
		for _, pid := range e.PIDs {
			recorded[pid] = true
		}
	}
	for _, m := range marked {
		if !inventoried[m.Role] || recorded[m.PID] {
			continue
		}
		e, free := eligible[m.Role]
		if !free {
			continue // a live window owns the role: its processes are its own business
		}
		if m.Watched {
			plan.Watched = append(plan.Watched, m)
			continue
		}
		if m.Orphan {
			plan.Orphans = append(plan.Orphans, m) // listed on its role's record below, once every record exists
			continue
		}
		// A marked process whose parent is alive and not a cell orphan is an owned child still
		// running under something: the record cannot be dead, and it is never signalled.
		plan.Live = append(plan.Live, m)
		if e == nil {
			e = &reconcileEntry{Role: m.Role, Class: reconcileAlive}
			plan.Entries = append(plan.Entries, e)
			eligible[m.Role] = e
		}
		e.Class = reconcileAlive
		e.marked = append(e.marked, m.PID)
		why := fmt.Sprintf("is still running under live parent pid %d, so it is not proven orphaned (on a Linux host with a child subreaper a real orphan looks like this too)", m.Parent)
		if m.Shielded {
			why = "is still running and is shielded (it is, sits above, or is hosted alongside something live)"
		}
		e.Evidence = append(e.Evidence, fmt.Sprintf("marked process pid %d (%q) %s; the record cannot be dead while it runs, and it is never signalled", m.PID, m.Identity, why))
	}
	// Orphans join their role's record only after the scan: a live marked process above may create
	// that record after an orphan of the same role was already seen (the scan runs in pid order).
	for _, o := range plan.stoppable() {
		if e := eligible[o.Role]; e != nil {
			e.marked = append(e.marked, o.PID)
		}
	}
	return plan
}

// inventoryRecord classifies one role (or comms) record. free reports that no live process
// holds the lease. A nil entry means there is nothing stale to report.
func (c *Cell) inventoryRecord(role, dir string, isComms bool) (e *reconcileEntry, free bool) {
	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		return nil, true
	}
	// The owner record first: taking or even probing the lease the ordinary way rewrites it.
	holder, _ := cellcadence.Holder(dir)
	busy, probeErr := cellcadence.Probe(dir)
	state, stateErr := cellcadence.Read(dir)
	e = &reconcileEntry{Role: role}
	if stateErr == nil {
		e.State, e.HasState = state, true
	}
	switch {
	case probeErr != nil:
		e.Class, e.unprobed = reconcileCNC, true
		e.Evidence = append(e.Evidence, "the lease could not be probed: "+probeErr.Error())
		return e, false
	case busy:
		if stateErr != nil {
			return nil, false
		}
		e.Class = reconcileOwned
		e.Evidence = append(e.Evidence, "a live process holds the lease (a running window); left alone")
		return e, false
	}
	if errors.Is(stateErr, cellcadence.ErrNoState) {
		return nil, true
	}
	if stateErr != nil {
		e.Class = reconcileCNC
		e.Evidence = append(e.Evidence, "the checkpoint is unreadable: "+stateErr.Error())
		return e, true
	}
	if state.Cell != c.Name || state.Role != role {
		e.Class = reconcileCNC
		e.Evidence = append(e.Evidence, "the checkpoint belongs to another cell or role")
		return e, true
	}
	// Only an unfinished (running) record is stale custody. A finished record with a failed
	// outcome was written by a supervisor that reaped its own child; it never blocked a launch
	// and does not now.
	if !state.Running {
		return nil, true
	}
	if _, err := os.Lstat(c.commsLaunchDir()); isComms && err == nil {
		s, err := c.readCommsSurface()
		if err != nil {
			e.Class = reconcileCNC
			e.Evidence = append(e.Evidence, "the comms launch receipt is unreadable: "+err.Error())
			return e, true
		}
		e.Surface = s
		if s != nil && s.Handle == "" {
			e.Class = reconcileCNC
			e.Evidence = append(e.Evidence, "the comms surface "+s.Label+" has no recorded terminal identity, so it cannot be proven closed; close it by hand")
			return e, true
		}
	}
	// The judgment is cellcadence's (JudgeProcess, ClassifyProcesses); this closure is the adapter:
	// it reads the process table and words the evidence.
	var verdicts []cellcadence.ProcessVerdict
	check := func(what string, pid int, start string) {
		now, gone, err := deskkit.ProcessStart(pid)
		v := cellcadence.JudgeProcess(start, cellcadence.ProcessProbe{Start: now, Gone: gone, Err: err})
		verdicts = append(verdicts, v)
		switch v {
		case cellcadence.ProcessGone:
			e.Evidence = append(e.Evidence, fmt.Sprintf("%s pid %d has exited", what, pid))
		case cellcadence.ProcessUnreadable:
			e.Evidence = append(e.Evidence, fmt.Sprintf("%s pid %d could not be checked: %v", what, pid, err))
		case cellcadence.ProcessNoRecordedStart:
			e.Evidence = append(e.Evidence, fmt.Sprintf("%s pid %d is running and no start time was recorded to tell it from a reused pid", what, pid))
		case cellcadence.ProcessReused:
			e.Evidence = append(e.Evidence, fmt.Sprintf("%s pid %d now belongs to a different process (start time differs: pid reuse); it is never signalled", what, pid))
		case cellcadence.ProcessSame:
			e.PIDs = append(e.PIDs, pid)
			e.Evidence = append(e.Evidence, fmt.Sprintf("%s pid %d is still running (pid and start time match)", what, pid))
		}
	}
	if cellcadence.OwnsCheckpointPID(holder, state, c.Name, role) {
		e.Start = holder.Start
		check("supervisor", holder.PID, holder.Start)
		if holder.ChildPID > 0 {
			check("role child", holder.ChildPID, holder.ChildStart)
			if _, gone, err := deskkit.ProcessStart(holder.ChildPID); gone && err == nil {
				e.group = holder.ChildPID // the child led its own process group
			}
		}
	} else {
		e.Evidence = append(e.Evidence, "no owner record survived with a start time for the checkpoint's pid")
		check("supervisor", state.PID, "")
	}
	e.Class = cellcadence.ClassifyProcesses(verdicts...)
	return e, true
}

// liveLeaseHolders is every verified live holder of any of this cell's leases (every role, the
// comms service and its launch receipt). Their process trees are never orphan candidates, even
// when they inherited another role's marker (a cellctl launched from inside a role window).
func (c *Cell) liveLeaseHolders() []int {
	dirs := []string{c.commsDir(), c.commsLaunchDir()}
	for _, r := range knownRoles {
		dirs = append(dirs, c.cadenceDir(r))
	}
	var pids []int
	for _, d := range dirs {
		busy, err := cellcadence.Probe(d)
		if err != nil || !busy {
			continue
		}
		if h, err := cellcadence.Holder(d); err == nil {
			start, gone, err := deskkit.ProcessStart(h.PID)
			if cellcadence.JudgeProcess(h.Start, cellcadence.ProcessProbe{Start: start, Gone: gone, Err: err}).Alive() {
				pids = append(pids, h.PID)
			}
		}
	}
	return pids
}

// stopOrphans ends them, as the inventory just listed them.
func (c *Cell) stopOrphans(orphans []cellstop.Marked) error {
	if len(orphans) == 0 {
		return nil
	}
	m := c.cellMarker()
	// Re-prove each orphan's role lease is still free right before any signal.
	for _, o := range orphans {
		dir := c.cadenceDir(o.Role)
		if o.Role == "comms" {
			dir = c.commsDir()
		}
		if busy, err := cellcadence.Probe(dir); err != nil || busy {
			return fmt.Errorf("role %s gained a live owner; nothing further was signalled", o.Role)
		}
	}
	// Immediately before EACH signal, the whole shield is recomputed from scratch: the
	// orphans' role leases must still be free, and a fresh listing over every live holder
	// (this cell's leases, plus every other cell's cellctl and every readable process that
	// is not this cell's) must still name the target as the same orphan.
	reprove := func() ([]cellstop.Marked, error) {
		for _, o := range orphans {
			dir := c.cadenceDir(o.Role)
			if o.Role == "comms" {
				dir = c.commsDir()
			}
			if busy, err := cellcadence.Probe(dir); err != nil || busy {
				return nil, fmt.Errorf("role %s gained a live owner", o.Role)
			}
		}
		marked, _, err := cellstop.Scan(m, c.liveLeaseHolders(), nil)
		return marked, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), orphanGrace+15*time.Second)
	defer cancel()
	return cellstop.StopMarked(ctx, m, orphans, orphanGrace, reprove)
}

// errSpared: a program runs that nobody agreed to end.
var errSpared = errors.New("another program of this cell still runs")

func (c *Cell) reconcileApply(plan *reconcilePlan, roles []string, comms *deskCommsConfig, out io.Writer) error {
	if plan.spare != nil && slices.ContainsFunc(plan.Orphans, plan.spare) {
		return errSpared
	}
	var last *reconcilePlan
	// Said at the end: the steps below may still stop some of it, and the last look may find what
	// the first could not.
	say := c.stopKept(plan, out)
	tell := sync.OnceFunc(func() { say(last) })
	defer tell()
	if len(plan.Watched) > 0 {
		next := c.reconcileInventory(roles, comms)
		next.spare, next.keepStops = plan.spare, plan.keepStops
		if plan = next; plan.blocked() != "" {
			return fmt.Errorf("after stopping what was left running: %s", plan.blocked())
		}
	}
	for round := 0; ; round++ {
		if plan.spare != nil && slices.ContainsFunc(plan.Orphans, plan.spare) {
			return errSpared
		}
		if err := c.stopOrphans(plan.Orphans); err != nil {
			return err
		}
		next := c.reconcileInventory(roles, comms)
		next.spare, next.keepStops = plan.spare, plan.keepStops
		if why := next.blocked(); why != "" {
			return fmt.Errorf("after stopping orphans: %s", why)
		}
		if len(next.Orphans) == 0 {
			plan = next
			break
		}
		if round >= 1 {
			return fmt.Errorf("%d orphaned processes reappeared after two rounds", len(next.Orphans))
		}
		plan = next
	}
	for _, e := range plan.Entries {
		if e.Class != reconcileDead {
			continue
		}
		if e.Role == "comms" {
			if e.Surface != nil && e.Surface.Handle != "" {
				// The existing rule: a recorded surface is closed only if its identity still matches.
				if err := c.closeCommsSurface(e.Surface); err != nil {
					return fmt.Errorf("comms surface close: %w", err)
				}
			}
			if err := c.recoverComms(comms); err != nil {
				return err
			}
			_, _ = fmt.Fprintln(out, "[reconcile] comms: recovery recorded")
			continue
		}
		_, ours, _ := readDownStop(filepath.Join(c.cadenceDir(e.Role), "STOP"))
		if err := c.clearCadence(e.Role, true, ours || !plan.keepStops); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(out, "[reconcile] %s: recovery recorded\n", e.Role)
	}
	if last = c.reconcileInventory(roles, comms); last.actionable() {
		return fmt.Errorf("stale state remains after recovery")
	}
	tell() // what still runs, before the desks that have ended: its own is not one of them
	// The same finding for the desks' scratch tasks. It is judged on the tasks' own
	// evidence, not on this inventory's, and a failure is no reason to refuse the launch:
	// the started desk looks again.
	ended, err := c.recogniseEndedDesks(context.Background(), "reconcile", nil)
	if len(ended) > 0 {
		_, _ = fmt.Fprintf(out, "[reconcile] scratch: %d ended desks recorded (%s)\n", len(ended), strings.Join(ended, " "))
	}
	if err != nil {
		_, _ = fmt.Fprintf(out, "[reconcile] scratch: could-not-check which desks have ended: %v\n", err)
	}
	return nil
}

func (p *reconcilePlan) print(w io.Writer, c *Cell) {
	fmt.Fprintf(w, "[reconcile] cell=%s: state left by a previous session\n", c.Name)
	for _, e := range p.Entries {
		line := fmt.Sprintf("[reconcile] %s class=%s", e.Role, e.Class)
		if e.HasState {
			s := e.State
			rec := "unfinished"
			if !s.Running {
				rec = "failed(" + s.Outcome + ")"
			}
			start := e.Start
			if start == "" {
				start = "unrecorded"
			}
			line += fmt.Sprintf(" record=%s pid=%d start=%s heartbeat=%s", rec, s.PID, start, s.Heartbeat.UTC().Format(time.RFC3339))
		}
		if e.Surface != nil {
			line += fmt.Sprintf(" surface=%s:%s(%s)", e.Surface.Cockpit, orDefault(e.Surface.Handle, "unknown"), e.Surface.Label)
		}
		fmt.Fprintln(w, line)
		for _, ev := range e.Evidence {
			fmt.Fprintf(w, "[reconcile]   %s\n", ev)
		}
	}
	for _, o := range p.stoppable() {
		_, _ = fmt.Fprintf(w, "[reconcile] orphan pid=%d role=%s parent=%d started=%q\n", o.PID, o.Role, o.Parent, o.Identity)
	}
	p.printKept(w)
	if p.ScanErr != nil {
		fmt.Fprintf(w, "[reconcile] process listing could-not-check: %v\n", p.ScanErr)
	}
	var clear []string
	surfaces := 0
	for _, e := range p.Entries {
		if e.Class == reconcileDead {
			clear = append(clear, e.Role)
			if e.Surface != nil && e.Surface.Handle != "" {
				surfaces++
			}
		}
	}
	fmt.Fprintf(w, "[reconcile] plan: stop %d orphaned processes (SIGTERM, %s grace, SIGKILL, re-checked by pid and start time); close %d recorded surfaces; clear %d records (%s)\n",
		len(p.stoppable()), orphanGrace, surfaces, len(clear), orDefault(strings.Join(clear, " "), "none"))
	fmt.Fprintln(w, "[reconcile] untouched: live lease holders, comms messages, keys, configuration, worktrees, branches and the Go cache")
	if len(clear) > 0 {
		_, _ = fmt.Fprintf(w, "[reconcile] scratch: nothing is deleted here; clearing also records which desks have ended, which starts the %s wait after which the scratch sweep takes their work\n", cellscratch.HandoffGrace)
	}
	if len(p.stoppable()) > 0 || len(clear) > 0 {
		root, name := c.reenter()
		sh := operatorShell()
		fmt.Fprintf(w, "[reconcile] Go cache consumer records are never cleared here: if `cellctl --cells-root %s cache %s status` names a process this run proved dead, recover it with `cache %s recover --confirm-stopped`\n",
			sh.quote(root), sh.quote(name), sh.quote(name))
	}
}

// printWatched names what a yes would have stopped, where nothing is asked, except for those named.
func (p *reconcilePlan) printWatched(w io.Writer, named map[cellstop.ID]bool) {
	for _, o := range p.Watched {
		if !named[cellstop.ID{PID: o.PID, Start: o.Start}] {
			_, _ = fmt.Fprintf(w, "[reconcile] left running: pid %d (%q), started by an earlier %s; stop it by hand if it is not wanted\n", o.PID, o.Identity, o.Role)
		}
	}
}

// printKept names what the kept records prove and nothing will stop.
func (p *reconcilePlan) printKept(w io.Writer) {
	for _, k := range p.Kept {
		for _, line := range k.lines() {
			_, _ = fmt.Fprintln(w, line)
		}
	}
}

// printCommands is the by-hand recovery: every command the preflight would have run, exact.
func (p *reconcilePlan) printCommands(w io.Writer, c *Cell) {
	root, name := c.reenter()
	sh := operatorShell()
	prefix := "cellctl --cells-root " + sh.quote(root)
	fmt.Fprintln(w, "[reconcile] to recover by hand, first confirm every process named above has stopped, then run:")
	for _, o := range p.stoppable() {
		_, _ = fmt.Fprintf(w, "  kill -TERM %d    # orphan role=%s started %q — check it is still that process first\n", o.PID, o.Role, o.Identity)
	}
	for _, e := range p.Entries {
		if e.Class == reconcileOwned {
			continue
		}
		note := ""
		if len(e.PIDs) > 0 {
			note = fmt.Sprintf("    # only after pid %s has exited", joinInts(e.PIDs))
		}
		if e.Role == "comms" {
			fmt.Fprintf(w, "  %s comms %s recover --confirm-stopped%s\n", prefix, sh.quote(name), note)
			continue
		}
		fmt.Fprintf(w, "  %s cadence %s recover %s --confirm-stopped%s\n", prefix, sh.quote(name), e.Role, note)
	}
}

// operatorShell is the shell the operator reading a refusal types the recovery commands into.
func operatorShell() paneShell {
	if runtime.GOOS == "windows" {
		return shellPowerShell
	}
	return shellPOSIX
}

func joinInts(v []int) string {
	s := make([]string, len(v))
	for i, n := range v {
		s[i] = fmt.Sprint(n)
	}
	return strings.Join(s, ", ")
}
