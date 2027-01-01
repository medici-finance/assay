package main

// upgrade_ended.go — desks that ended by themselves: somebody closed the window, the program in it
// quit, or the whole terminal program is gone. `cellctl upgrade` clears what they left behind the way
// `cellctl up --apply` does. A program that such a desk left running is ended only when the person's yes
// was for it; one that shows up later is waited for.

import (
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
)

// leftover is a program whose desk is gone.
type leftover struct {
	cellstop.Marked
	what   string // the program in words
	orphan bool   // the one kind that this command may end
}

func (l leftover) key() string { return fmt.Sprintf("%d %s", l.PID, l.Start) }

// lookEnded finds them. What cannot be told goes on the person's list, with what settles it.
func (u *upgrade) lookEnded() (*reconcilePlan, *deskCommsConfig) {
	u.ended, u.left, u.unseen = nil, nil, nil
	if u.lookCockpit(); !u.c.houseMechanics() { // no record says that such a desk works
		return u.lookMarked(), nil
	}
	comms, _ := u.c.loadDeskComms() // `up` says what is wrong with it
	probes, plan := u.c.probeUpRoles(knownRoles, comms)
	if e := commsStale(plan); e != nil {
		probes = append(probes, upProbe{Role: "comms", Kind: probeStale, Entry: e, Running: e.running()})
	}
	if u.asked && plan.unseen != nil {
		u.unseen = plan.unseen
		return plan, comms
	}
	u.leftBy(plan)
	cellctl := "CELLS_ROOT=" + bashQuote(u.c.Root) + " cellctl "
	for _, p := range probes {
		switch {
		case p.Kind == probeStale && plan.ScanErr != nil:
			u.need("Whether %s still works cannot be told, because the programs of this machine cannot be listed: %v. This has to work: ps -A", p.Role, plan.ScanErr)
			return plan, comms
		case p.Kind == probeStale && p.planned() && p.Entry == nil: // its programs are all there is
		case p.Kind == probeStale && p.planned():
			u.ended = append(u.ended, p.Role)
		case p.Kind == probeStale && p.Entry.unprobed:
			u.need("Whether %s still works cannot be told: %s. Nobody but you may be in the way of its folder %s", p.Role, staleWhy(p.Entry.Evidence, p.class()), u.c.cadenceDir(p.Role))
		case p.Kind == probeStale && p.class() == reconcileAlive && len(p.Running) > 0:
			table, _ := programTable()
			var held []leftover
			for _, pid := range p.Running {
				if !slices.ContainsFunc(plan.Orphans, func(o cellstop.Marked) bool { return o.PID == pid }) {
					held = append(held, leftover{Marked: cellstop.Marked{PID: pid, Role: p.Role}, what: table.tell(pid, p.Running)})
				}
			}
			if u.asked { // it shows up now
				u.left = append(u.left, held...)
				continue
			}
			u.need("%s ended, but it left something running that I must not end, because something else may use it:%s\nWhen it has nothing left to do, end it with: kill %s", p.Role, lines(held), pids(held))
		case p.Kind == probeStale:
			recover := "cadence " + u.c.Name + " recover " + p.Role
			if p.Role == "comms" {
				recover = "comms " + u.c.Name + " recover"
			}
			u.need("Whether %s still works cannot be told: %s. When you see that it does not, say so with: %s%s --confirm-stopped", p.Role, staleWhy(p.Entry.Evidence, p.class()), cellctl, recover)
		case p.Kind == probeAbsent && exists(surfaceReceiptPath(u.c.cadenceDir(p.Role))): // it could finish its record, and nobody closed it
			u.ended = append(u.ended, p.Role)
		}
	}
	return plan, comms
}

// lookMarked is the same look for a cell whose desks keep no records.
func (u *upgrade) lookMarked() *reconcilePlan {
	plan := &reconcilePlan{}
	procs, err := cellstop.MarkedProcesses(u.c.cellMarker(), nil)
	if err != nil && u.asked {
		u.unseen = err
		return plan
	} else if err != nil {
		u.need("Which desks still work cannot be told, because the programs of this machine cannot be listed: %v. This has to work: ps -A", err)
		return plan
	}
	live := map[string]bool{}
	for _, p := range procs {
		live[p.Role] = live[p.Role] || !p.Orphan
	}
	for _, p := range procs {
		if !live[p.Role] {
			plan.Orphans = append(plan.Orphans, p)
		}
	}
	for _, role := range knownRoles {
		if !live[role] && exists(surfaceReceiptPath(u.c.cadenceDir(role))) { // nobody closed it
			u.ended = append(u.ended, role)
		}
	}
	u.leftBy(plan)
	return plan
}

func (u *upgrade) leftBy(plan *reconcilePlan) {
	orphans := plan.stoppable() // what only a killed desk's own record proves is named and ended alike
	if len(orphans) == 0 {
		return
	}
	table, _ := programTable()
	var all []int
	for _, o := range orphans {
		all = append(all, o.PID)
	}
	for _, o := range orphans {
		u.left = append(u.left, leftover{o, table.tell(o.PID, all), true})
	}
}

// tell names a program for the person, and what else would end with it, other than the known ones.
func (t programs) tell(pid int, known []int) string {
	is, ok := t[pid]
	if !ok {
		return fmt.Sprintf("the program with the pid %d", pid)
	}
	what := fmt.Sprintf("%s, pid %d, since %s", is.name, pid, is.since.Local().Format("2 Jan 15:04"))
	var others []string
	for _, p := range t.under(pid) {
		if !slices.Contains(known, p) {
			others = append(others, fmt.Sprintf("%s (%d)", t[p].name, p))
		}
	}
	if len(others) > 0 {
		slices.Sort(others)
		what += "; these run in it and would end with it: " + listed(others)
	}
	return what
}

func lines(ls []leftover) string {
	out := ""
	for _, l := range ls {
		out += "\n  - " + l.what + ", from " + l.Role
	}
	return out
}

func pids(ls []leftover) string {
	var out []string
	for _, l := range ls {
		out = append(out, strconv.Itoa(l.PID))
	}
	return strings.Join(out, " ")
}

// tellLeftovers says, before the question, what the yes ends besides.
func (u *upgrade) tellLeftovers() {
	if len(u.left) > 0 {
		say("These programs still run, though their desks are gone, and your yes ends them. To let one finish, answer no and come back later.%s", lines(u.left))
	}
	if len(u.ended) == 0 && !u.running() {
		say("The desks of this cell are closed now. They are started at the end.")
	}
}

// late are the programs that run without their desk and that no yes was for. may are those one was for.
func (u *upgrade) late() (late []leftover, may map[string]bool) {
	may = map[string]bool{}
	for range u.left {
		for _, l := range u.left {
			above := slices.IndexFunc(u.left, func(o leftover) bool { return o.PID == l.Parent })
			may[l.key()] = l.orphan && (slices.Contains(u.st.Ends, l.key()) || above >= 0 && may[u.left[above].key()])
		}
	}
	for _, l := range u.left {
		if !may[l.key()] && !l.Watched { // that one is left: see tellStays
			late = append(late, l)
		}
	}
	return late, may
}

// tellStays names once what only a killed desk's record proves and no yes was for. Nothing waits for it.
func (u *upgrade) tellStays(may map[string]bool) {
	var stays []leftover
	for _, l := range u.left {
		if l.Watched && !may[l.key()] && !slices.Contains(u.toldLate, l.key()) {
			stays, u.toldLate = append(stays, l), append(u.toldLate, l.key())
		}
	}
	if len(stays) > 0 {
		say("I leave these running, because your yes was not for them. Their desk is gone. To end them, type: kill %s%s", pids(stays), lines(stays))
	}
}

// newLate: one of them is not told yet.
func (u *upgrade) newLate() bool {
	late, _ := u.late()
	return slices.ContainsFunc(late, func(l leftover) bool { return !slices.Contains(u.toldLate, l.key()) })
}

// lookCockpit: `up` could open no window for the desks.
func (u *upgrade) lookCockpit() {
	if u.cockpit == nil { // it says on the screen what it tries
		want, src := u.c.cockpitWant("")
		at := u.c.deskCockpit()
		if at == "" { // they are closed
			at = u.st.Cockpit
		}
		if u.known = at != "" || want != "auto"; want == "auto" && at != "" {
			want, src = at, "the desks have their windows there"
		}
		res := u.c.resolveCockpit(want, src)
		u.cockpit, u.st.Cockpit = &res, res.Cockpit
	}
	switch res := *u.cockpit; {
	case res.Err != "":
		u.need("The desks would get no window: %s", res.Err)
	case res.Cockpit == "herdr" && exec.Command("herdr", "workspace", "list").Run() != nil && !u.known:
		u.need("Herdr is installed, so the desks would open there, and it is not running here. Start it in a terminal with: herdr\nOr let them open in tmux: %scellctl set %s --cockpit tmux", "CELLS_ROOT="+bashQuote(u.c.Root)+" ", u.c.Name)
	case res.Cockpit == "herdr" && exec.Command("herdr", "workspace", "list").Run() != nil:
		u.need("The desks run in Herdr, and Herdr is not running here. Start it in a terminal with: herdr")
	}
}

// tellEnded names them once.
func (u *upgrade) tellEnded() {
	var roles []string
	for _, role := range append(slices.Clone(knownRoles), "comms") {
		if slices.Contains(u.ended, role) && !slices.Contains(u.toldEnded, role) {
			roles = append(roles, role)
		}
	}
	if u.toldEnded = append(u.toldEnded, roles...); len(roles) == 1 {
		say("%s ended by itself; I clear what it left behind. Its worktrees and branches stay.", roles[0])
	} else if len(roles) > 1 {
		say("%s ended by themselves; I clear what they left behind. Their worktrees and branches stay.", listed(roles))
	}
}

func listed(names []string) string {
	last := len(names) - 1
	if last < 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// clearEnded clears what they left behind. The person said yes before. A program that the yes was not
// for is named and left alone; as long as one runs, late is true and nothing is cleared.
func (u *upgrade) clearEnded() (late bool, err error) {
	plan, comms := u.lookEnded()
	for n := 0; n < 5 && (len(u.person) > 0 || u.newLate()) || u.unseen != nil; n++ { // a window that closes right now needs a moment
		if n == 5 && u.unseen != nil {
			u.tellBlind(u.unseen)
		}
		time.Sleep(upgradePoll / 10)
		u.person = nil
		plan, comms = u.lookEnded()
	}
	if err := u.onlyYou(); err != nil {
		return false, err
	}
	wait, may := u.late()
	if len(wait) > 0 {
		if u.newLate() {
			say("I wait for this as for running work, though its desk is gone. To end it sooner, type in another window: kill %s%s", pids(wait), lines(wait))
			for _, l := range wait {
				u.toldLate = append(u.toldLate, l.key())
			}
		}
		return true, nil
	}
	u.tellStays(may)
	if len(u.ended) == 0 && !slices.ContainsFunc(plan.stoppable(), func(o cellstop.Marked) bool { return may[leftover{Marked: o}.key()] }) {
		return false, nil
	}
	u.tellEnded()
	plan.keepStops, plan.spare = true, func(o cellstop.Marked) bool { return !may[leftover{Marked: o}.key()] }
	if u.c.houseMechanics() {
		err = u.c.reconcileApply(plan, knownRoles, comms, io.Discard)
	} else {
		err = u.c.stopOrphans(plan.Orphans)
	}
	ended := u.ended
	for _, role := range ended {
		if err == nil && role != "comms" {
			err = removeSurfaceReceipt(u.c.cadenceDir(role))
		}
	}
	if err == nil {
		return false, nil
	}
	u.lookEnded()
	u.person = nil
	if wait, _ = u.late(); len(wait) > 0 { // it came up just now; the next look names it
		return true, nil
	}
	return false, plainf("What %s left behind could not be cleared: %v. Type `cellctl upgrade` again.", orWord(listed(ended), "a desk"), err)
}

// outlast clears what is left of the desks that are gone, when their programs have ended. waited: one had not.
func (u *upgrade) outlast() (waited bool, err error) {
	for ; ; waited = true {
		if late, err := u.clearEnded(); err != nil || !late {
			return waited, err
		}
		time.Sleep(upgradePoll / 4)
	}
}

// working lists the desks whose program lives.
func (u *upgrade) working() []string {
	if u.c.Kind == "k8s" {
		live, err := u.c.markedRoles()
		if err != nil {
			return u.c.upRoles(false)
		}
		var out []string
		for _, role := range knownRoles {
			if live[role] != 0 {
				out = append(out, role)
			}
		}
		return out
	}
	var out []string
	for _, role := range knownRoles {
		if r, err := u.c.liveCadence(role); err != nil || r.Held {
			out = append(out, role)
		}
	}
	return out
}

// watchStart says which desk is there and which one failed, while `cellctl up` brings them up one
// after the other. It ends when done is closed, with those that
// ran.
func (u *upgrade) watchStart(done <-chan struct{}) (ran []string) {
	isUp := u.c.roleGate(0) // what `up` itself looks at, without the wait
	began, seen, quiet := time.Now().Add(-time.Second), map[string]bool{}, time.Now()
	for last := false; !last; {
		select {
		case <-done:
			last = true
		case <-time.After(upgradePoll / 10):
		}
		var open []string
		for _, role := range u.c.upRoles(false) {
			if seen[role] {
				continue
			}
			switch _, err := isUp(role, began); {
			case err == nil:
				say("  %s runs.", role)
				ran = append(ran, role)
			case u.c.launchDied(role, began) != "": // `up` says why, when it ends
				say("  %s did not start.", role)
			default:
				open = append(open, role)
				continue
			}
			seen[role], quiet = true, time.Now()
		}
		if len(open) > 0 && !last && time.Since(quiet) > 3*upgradePoll {
			quiet = time.Now()
			say("  Still waiting for the program of %s to show up in its window. Each gets %.0f minutes.", strings.Join(open, ", then "), upDefaultLeaseWait.Minutes())
		}
	}
	return ran
}
