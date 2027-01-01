package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A role session can leave processes running after it is gone: a background loop its harness
// started in a process group of its own outlives the harness, is re-parented to pid 1 and runs
// on (#7095). What ties a process to a session is its descent from the supervisor that holds
// the role lease, and that can only be read while the supervisor runs. So every verb that ends
// a role session records the list BEFORE it signals anything, and ends what is left of it once
// the session is over.

// roleSession is one role's running session: its verified supervisor and what that had started.
type roleSession struct {
	role  string
	pid   int
	start string
	procs []cellstop.Descendant
}

// roleSessions is the sessions one teardown is about to end.
type roleSessions struct {
	c        *Cell
	sessions []roleSession
}

// recordRoleSessions records what each of roles has started, for every role a verified live
// supervisor holds. Call it before anything is signalled.
func (c *Cell) recordRoleSessions(roles []string) *roleSessions {
	s := &roleSessions{c: c}
	if !c.houseMechanics() {
		return s
	}
	holders := c.liveLeaseHolders()
	for _, role := range roles {
		dir := c.cadenceDir(role)
		h, err := cellcadence.Holder(dir)
		if err != nil || h.PID <= 0 || h.Start == "" || h.Cell != c.Name || h.Role != role {
			continue
		}
		if busy, err := cellcadence.Probe(dir); err != nil || !busy {
			continue
		}
		start, gone, err := deskkit.ProcessStart(h.PID)
		if !cellcadence.JudgeProcess(h.Start, cellcadence.ProcessProbe{Start: start, Gone: gone, Err: err}).Alive() {
			continue
		}
		var others []int
		for _, pid := range holders {
			if pid != h.PID {
				others = append(others, pid)
			}
		}
		procs, err := cellstop.Descendants(c.cellMarker(), h.PID, others)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[cell] %s: could-not-check what the session started, so nothing it leaves running is ended: %v\n", role, err)
			continue
		}
		s.sessions = append(s.sessions, roleSession{role: role, pid: h.PID, start: h.Start, procs: procs})
	}
	return s
}

// sessionOver reports that the recorded supervisor has exited or let its role lease go. A reading that
// cannot be taken is not over: a session that may be live is left alone.
func (c *Cell) sessionOver(x roleSession) bool {
	start, gone, err := deskkit.ProcessStart(x.pid)
	if cellcadence.JudgeProcess(x.start, cellcadence.ProcessProbe{Start: start, Gone: gone, Err: err}).Departed() {
		return true
	}
	busy, err := cellcadence.Probe(c.cadenceDir(x.role))
	return err == nil && !busy
}

// end waits, until deadline, for the recorded sessions to be over, then ends what those that are
// over left running. A session that is still live is not touched and stays recorded, so a later
// call can end it. It returns one line per role whose leftovers could not be ended.
func (s *roleSessions) end(deadline time.Time) []string {
	var over, live []roleSession
	for {
		over, live = nil, nil
		for _, x := range s.sessions {
			if s.c.sessionOver(x) {
				over = append(over, x)
			} else {
				live = append(live, x)
			}
		}
		if len(live) == 0 || !time.Now().Before(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	s.sessions = live
	var recorded []cellstop.Descendant
	var roles []string
	role := map[int]string{}
	for _, x := range over {
		roles = append(roles, x.role)
		for _, d := range x.procs {
			recorded = append(recorded, d)
			role[d.PID] = x.role
		}
	}
	if len(recorded) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), orphanGrace+15*time.Second)
	defer cancel()
	ended, hosts, err := cellstop.EndDescendants(ctx, s.c.cellMarker(), recorded, s.c.liveLeaseHolders(), orphanGrace)
	for _, d := range ended {
		// A process born after the list was taken has no role of its own recorded.
		fmt.Printf("[cell] %s: ended pid %d (%s), left running by the session\n", orDefault(role[d.PID], strings.Join(roles, "/")), d.PID, d.Command)
	}
	for _, d := range hosts {
		fmt.Printf("[cell] %s: pid %d (%s) is left running: pid %d was running under it and is not this session's to end; stop pid %d by hand once nothing you need runs under it\n", orDefault(role[d.PID], strings.Join(roles, "/")), d.PID, d.Command, d.Hosts, d.PID)
	}
	if err != nil {
		return []string{fmt.Sprintf("%s: what the session left running was not all ended: %v", strings.Join(roles, "/"), err)}
	}
	return nil
}

// reportLeftRunning names every marked process of a role no window owns that is still running:
// it could not be tied to a session this teardown stopped, or it hosts something else.
func (c *Cell) reportLeftRunning(roles []string) {
	if !c.houseMechanics() {
		return
	}
	marked, _, err := cellstop.Scan(c.cellMarker(), c.liveLeaseHolders(), nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[cell] could-not-check which of the cell's processes are still running: %v\n", err)
		return
	}
	named := map[string]bool{}
	for _, role := range roles {
		busy, err := cellcadence.Probe(c.cadenceDir(role))
		named[role] = err == nil && !busy
	}
	for _, m := range marked {
		if !named[m.Role] {
			continue
		}
		under := ""
		if m.TopPID > 0 {
			under = fmt.Sprintf(" under top-level pid %d (%s)", m.TopPID, m.TopCommand)
		}
		fmt.Printf("[cell] %s: pid %d (%s)%s is still running; this command could not show that only a session it stopped needs it, so it is left running\n", m.Role, m.PID, m.Identity, under)
	}
}
