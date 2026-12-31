package main

import (
	"fmt"
	"os"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
)

// A k8s cell's desks run on this host but hold no role lease, so `up` had nothing to read: it
// reported every role up two seconds after opening a window, whether or not the desk started, and
// a second `up` opened a second desk for a role already running. Every role child carries the
// cell marker (stampCellMarker), which names its cell and role, so that is what is read here.

// markedRoles lists the roles of this cell with a live desk process. An orphan is what an ended
// desk left behind, not a desk.
func (c *Cell) markedRoles() (map[string]int, error) {
	procs, err := cellstop.MarkedProcesses(c.cellMarker(), nil)
	if err != nil {
		return nil, err
	}
	live := map[string]int{}
	for _, p := range procs {
		if p.Orphan {
			continue
		}
		if pid, seen := live[p.Role]; !seen || p.PID < pid {
			live[p.Role] = p.PID
		}
	}
	return live, nil
}

// probeMarkedRoles classifies the roles of a cell with no role lease. Only a k8s cell's desks are
// marked processes of this host; every other kind reads absent, as before. A process table that
// cannot be read is said, and the roles read absent.
func (c *Cell) probeMarkedRoles(roles []string) []upProbe {
	var live map[string]int
	if c.Kind == "k8s" {
		var err error
		if live, err = c.markedRoles(); err != nil {
			fmt.Fprintf(os.Stderr, "[up] could not check which desks already run (%v); a role already running gets a second window\n", err)
		}
	}
	out := make([]upProbe, len(roles))
	for i, r := range roles {
		out[i] = upProbe{Role: r, Kind: probeAbsent}
		if pid := live[r]; pid != 0 {
			out[i].Kind, out[i].PID = probeUp, pid
		}
	}
	return out
}

// awaitMarkedRole waits for the role's desk process, so a window whose launch stopped is a failed
// row and not an up one. A launch that ended and said so (launch_death.go) is not waited for.
func (c *Cell) awaitMarkedRole(role string, wait time.Duration, since time.Time) error {
	deadline := time.Now().Add(wait)
	for {
		live, err := c.markedRoles()
		if err != nil {
			return fmt.Errorf("could not check whether the desk started: %w", err)
		}
		if live[role] != 0 {
			return nil
		}
		if line := c.launchDied(role, since); line != "" {
			return fmt.Errorf("the desk ended at once: %s", line)
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("no desk process started within %s: read the role's window for the error", wait)
		}
		time.Sleep(upMarkedPoll)
	}
}

// upMarkedPoll is slower than the lease poll: each read lists the host's processes.
var upMarkedPoll = 500 * time.Millisecond
