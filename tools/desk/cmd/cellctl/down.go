package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cli"
)

// cmdDown tears the session (and this cell's deskd) down. What `up` opened in a non-tmux cockpit
// is closed where that cockpit offers a verb for it, and NAMED for you to close by hand where it
// does not — never left unsaid.
func cmdDown(cell string, v *cli.Values, extra []string, given bool) {
	c := loadCell(cell)

	if c.Kind == "container" {
		if given {
			die("container down does not accept host cockpit or deskd flags")
		}
		c.containerRun("down")
		return
	}
	if c.Kind == "scrubbed" {
		if given {
			die("scrubbed down does not accept host cockpit or deskd flags")
		}
		sockpath := filepath.Join(c.Dir, "run", "tmux.sock")
		sessname := c.Name + "-cell"
		if isSocket(sockpath) && exec.Command("tmux", "-S", sockpath, "has-session", "-t", tmuxTarget(sessname)).Run() == nil {
			_ = exec.Command("tmux", "-S", sockpath, "kill-session", "-t", tmuxTarget(sessname)).Run()
			fmt.Printf("[cell] %s killed (private socket)\n", sessname)
		} else {
			fmt.Printf("[cell] no session %s\n", sessname)
		}
		if err := c.closeHerdrWorkspace(); err != nil {
			die("scrubbed Herdr cleanup failed: %v", err)
		}
		// The lock is cleared HERE — never on the harness process's own exit — and the worktrees
		// under <cell>/worktrees/ are kept, exactly like every other kind's `down`.
		_ = os.RemoveAll(filepath.Join(c.Dir, "run", "lock.d"))
		return
	}

	if len(extra) > 0 {
		die("down: unexpected argument '%s'", extra[0])
	}
	keep := v.Bool("keep-deskd")
	needValue(v, "cockpit", "--cockpit needs a value (auto|tmux|herdr|orca)")
	cockpitFlag := v.String("cockpit")
	if c.Env.Get("DRY_RUN") == "1" {
		fmt.Println("[dry-run] down: would stop comms and role supervisors, then close owned cockpit surfaces")
		return
	}
	if err := c.stopComms(); err != nil {
		die("down comms: %v", err)
	}
	unsettled, err := c.downRoles(func() bool { return c.closeCockpits(cockpitFlag, v.Bool("only-desks")) })
	if err != nil {
		die("down: %v", err)
	}
	// Every surface the cell opened is gone with its session: no receipt may outlive it.
	c.removeAllSurfaceReceipts()
	if !keep && c.Deskd == "1" {
		if exec.Command("pkill", "-f", "deskd --config "+c.CellsCfg).Run() == nil {
			fmt.Println("[cell] deskd stopped")
		} else {
			fmt.Println("[cell] no deskd for this cell running")
		}
	}
	if len(unsettled) > 0 {
		die("down: %s", strings.Join(unsettled, "; "))
	}
}

// downOwnerWait bounds down's wait for the interactive owners its cockpit close signalled.
var downOwnerWait = cadenceStopWait

// settleFloor is the least time settling is given once a teardown's shared wait has been spent.
const settleFloor = 2 * time.Second

// downRoles stops the cell's roles around closeCockpit, which closes the cockpit surfaces and
// reports whether it closed any. Cadence supervisors are stopped first (their STOP file), so a
// close never kills a supervisor before it reaps its harness. The interactive owners are named
// before anything is signalled: the hangup the close delivers is what stops them, and each is
// then waited for, with one bound for them all, so the next `up` finds its checkpoint finished
// (#6116). Surfaces left for the operator to close by hand signalled nobody, and nothing is
// waited for.
//
// What each role session had started is listed before anything is signalled, and what is left of
// it is ended once that session is over (#7095); a session that is still live keeps it. It
// returns one line per interactive owner left unsettled and per role whose leftovers survived.
func (c *Cell) downRoles(closeCockpit func() bool) ([]string, error) {
	owners, err := c.interactiveOwners()
	if err != nil {
		return nil, err
	}
	sessions := c.recordRoleSessions(knownRoles)
	// The listing cannot be taken again once a supervisor has exited, so every way out from here
	// uses it: an error, and a close that leaves by die, which panics.
	finished := false
	defer func() {
		if !finished {
			for _, line := range sessions.end(time.Now().Add(settleFloor)) {
				fmt.Fprintf(os.Stderr, "[cell] %s\n", line)
			}
		}
	}()
	if err := c.stopCadences(); err != nil {
		return nil, err
	}
	closed := closeCockpit()
	deadline := time.Now()
	if closed {
		deadline = deadline.Add(downOwnerWait)
	}
	// Leftovers are ended before the owners are settled: a marked process still running would
	// keep its owner's checkpoint unfinished.
	left := sessions.end(deadline)
	finished = true
	switch {
	case closed:
		left = append(left, c.settleInteractiveOwners(owners, max(time.Until(deadline), settleFloor))...)
	case len(owners) > 0:
		fmt.Println("[cell] no cockpit surface was closed by down; the interactive roles stop when their surfaces are closed by hand")
	}
	c.reportLeftRunning(knownRoles)
	return left, nil
}

// closeCockpits closes what `up` opened: the tmux session whichever cockpit resolves now, then
// the resolved cockpit's own surfaces. It reports whether anything was closed. onlyDesks leaves what
// else is open beside them.
func (c *Cell) closeCockpits(cockpitFlag string, onlyDesks bool) bool {
	want, src := c.cockpitWant(cockpitFlag)
	res := c.resolveCockpit(want, src)
	if res.Err == "" {
		fmt.Printf("[cockpit] %s (%s)\n", res.Cockpit, res.Why)
	} else {
		fmt.Fprintf(os.Stderr, "[cockpit] unresolved: %s — tearing down the tmux session and this cell's deskd only\n", res.Err)
		res.Cockpit = "tmux"
	}
	// The tmux session is torn down whichever cockpit resolves NOW: a cell brought up in tmux and
	// taken down after another cockpit was installed must still stop, and a kill-session on a
	// name that does not exist is a no-op, not an error.
	closed := false
	if exec.Command("tmux", "has-session", "-t", tmuxTarget(c.Session)).Run() == nil {
		_ = exec.Command("tmux", "kill-session", "-t", tmuxTarget(c.Session)).Run()
		fmt.Printf("[cell] %s killed\n", c.Session)
		closed = true
	} else {
		fmt.Printf("[cell] no session %s\n", c.Session)
	}
	switch {
	case onlyDesks && res.Cockpit != "tmux":
		all, err := c.closeDeskWindows(res.Cockpit)
		if err != nil {
			die("%s: %v", res.Cockpit, err)
		}
		closed = closed || all
	case res.Cockpit == "herdr":
		c.downHerdr()
		closed = true
	case res.Cockpit == "orca":
		closed = c.downOrca() || closed
	}
	return closed
}

// upRoles is the role list `up` opens: ROLES, with the-desk prepended when a hand-edited
// cell.env dropped it, or removed when --no-the-desk asked for the four loop roles alone.
func (c *Cell) upRoles(noTheDesk bool) []string {
	roles := c.Env.Get("ROLES")
	if !strings.Contains(" "+roles+" ", " the-desk ") {
		roles = "the-desk " + roles
	}
	if noTheDesk {
		roles = strings.ReplaceAll(roles, "the-desk", "")
	}
	return strings.Fields(roles)
}

func (c *Cell) downHerdr() {
	if err := c.closeHerdrWorkspace(); err != nil {
		die("herdr workspace: %v", err)
	}
	fmt.Printf("[cell] herdr: closed %s workspace\n", c.Name)
}

// downOrca closes the cell's orca terminals where the build offers a verb for it, and reports
// whether it did; otherwise it names them for the operator to close by hand.
func (c *Cell) downOrca() bool {
	closed := false
	roles := c.upRoles(false)
	dir := orDefault(c.Repo, c.Dir)
	// `orca terminal close --worktree <selector> --all` stops every terminal orca owns for that
	// worktree in one call; `up_orca` registers CELL_REPO via `orca repo add` before ever
	// creating a terminal there, so this is a real close whenever the build advertises it.
	h := helpText("orca", "terminal", "close")
	wtflag, hasWT := firstFlag(h, "--worktree")
	allflag, hasAll := firstFlag(h, "--all")
	if hasWT && hasAll {
		if exec.Command("orca", "terminal", "close", wtflag, "path:"+dir, allflag).Run() == nil {
			closed = true
			fmt.Printf("[cell] orca: closed every terminal for %s ('orca terminal close %s path:%s %s')\n", dir, wtflag, dir, allflag)
		} else {
			fmt.Fprintf(os.Stderr, "[cell] 'orca terminal close %s path:%s %s' failed — close the %s-<role> terminals by hand:\n", wtflag, dir, allflag, c.Name)
			for _, r := range append([]string{"cell"}, roles...) {
				fmt.Fprintf(os.Stderr, "  %s-%s\n", c.Name, r)
			}
		}
	} else {
		fmt.Printf("[cell] this orca build advertises no worktree-scoped terminal close — close the %s-<role> terminals by hand ('orca terminal list --worktree path:%s'):\n", c.Name, dir)
		for _, r := range append([]string{"cell"}, roles...) {
			fmt.Printf("  %s-%s\n", c.Name, r)
		}
	}
	// Scheduled automations OUTLIVE a `down` on purpose: `up --automate` is the run-while-away
	// shape, and taking the windows down is not the same act as cancelling the schedule. They
	// are named here so cancelling is one command away.
	if helpHas("delete", "orca", "automations") {
		fmt.Printf("[cell] scheduled automations are NOT removed by down — cancel with: orca automations delete --name %s-<role>\n", c.Name)
	} else {
		fmt.Printf("[cell] scheduled automations are NOT removed by down — cancel the %s-<role> automations in orca\n", c.Name)
	}
	return closed
}

func isSocket(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode()&os.ModeSocket != 0
}
