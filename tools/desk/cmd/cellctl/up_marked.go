package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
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

// markedCadence is the reading of a role without a lease: a live desk process is a desk at work in
// its window.
func (c *Cell) markedCadence(role string) (cadenceReading, error) {
	live, err := c.markedRoles()
	if err != nil || live[role] == 0 {
		return cadenceReading{}, err
	}
	return cadenceReading{Held: true, Mode: "interactive", Child: live[role]}, nil
}

// markedHolder is that process as a lease would name it, nil when no desk runs.
func (c *Cell) markedHolder(role string) (*deskkit.LockHolder, error) {
	procs, err := cellstop.MarkedProcesses(c.cellMarker(), nil)
	if err != nil {
		return nil, err
	}
	var h *deskkit.LockHolder
	for _, p := range procs {
		if p.Role == role && !p.Orphan && (h == nil || p.PID < h.PID) {
			h = &deskkit.LockHolder{PID: p.PID, Start: p.Start, ChildPID: p.PID}
		}
	}
	return h, nil
}

// markedHelperTime is how long after its start a desk may bring up helpers. Nothing recorded them.
var markedHelperTime = 30 * time.Second

// desks names each desk that is there, by role, with the pid of its program and when the kernel started
// that. A program that a desk started is none.
func (c *Cell) desks() (map[string][]string, error) {
	procs, err := cellstop.MarkedProcesses(c.cellMarker(), nil)
	if err != nil {
		return nil, err
	}
	marked := map[int]bool{}
	for _, p := range procs {
		marked[p.PID] = true
	}
	desks := map[string][]string{}
	for _, p := range procs {
		if !p.Orphan && !marked[p.Parent] {
			desks[p.Role] = append(desks[p.Role], fmt.Sprintf("%s %d %s", p.Role, p.PID, p.Start))
		}
	}
	if !c.houseMechanics() {
		return desks, nil
	}
	for _, role := range knownRoles { // the record says it too, where a program does not show its marks
		if r, err := c.liveCadence(role); err != nil {
			return nil, err
		} else if r.Held && r.Mode == "interactive" {
			s, err := cellcadence.Read(c.cadenceDir(role))
			if err != nil {
				return nil, err
			}
			desks[role] = append(desks[role], fmt.Sprintf("%s %d %s", role, s.PID, s.LastStart.UTC().Format(time.RFC3339Nano)))
		}
	}
	return desks, nil
}

// markedWork is every process under the desks of a role that has no surface receipt, other than the
// helpers they brought up at their start.
func (c *Cell) markedWork(role string) ([]int, error) {
	procs, err := cellstop.MarkedProcesses(c.cellMarker(), nil)
	if err != nil {
		return nil, err
	}
	desks := map[int]bool{}
	for _, p := range procs {
		if p.Role == role && !p.Orphan {
			desks[p.PID] = true
		}
	}
	table, err := programTable()
	if err != nil {
		return nil, err
	}
	var work []int
	for root := range desks {
		if desks[table[root].parent] {
			continue // the desk is above it
		}
		for _, pid := range table.under(root) {
			if table[pid].since.Sub(table[root].since) > markedHelperTime {
				work = append(work, pid)
			}
		}
	}
	sort.Ints(work)
	return work, nil
}

// running is one line of the process table, for a person to read.
type running struct {
	parent int
	name   string
	since  time.Time
}

type programs map[int]running

func programTable() (programs, error) {
	cmd := exec.Command("ps", "-axo", "pid=,ppid=,stat=,lstart=,comm=")
	cmd.Env = append(os.Environ(), "LC_ALL=C", "TZ=UTC") // a local time is there twice when the clock goes back
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ps: %w", err)
	}
	table := programs{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 9 || strings.HasPrefix(f[2], "Z") {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		parent, err2 := strconv.Atoi(f[1])
		since, err3 := time.ParseInLocation("Mon Jan 2 15:04:05 2006", strings.Join(f[3:8], " "), time.UTC)
		if err1 != nil || err2 != nil || err3 != nil {
			return nil, fmt.Errorf("ps line %q", line)
		}
		table[pid] = running{parent: parent, name: filepath.Base(strings.Join(f[8:], " ")), since: since}
	}
	return table, nil
}

// under is the whole subtree of pid, without pid.
func (t programs) under(pid int) []int {
	var out []int
	for at := []int{pid}; len(at) > 0; at = at[1:] {
		for p, is := range t {
			if is.parent == at[0] && p != at[0] {
				out, at = append(out, p), append(at, p)
			}
		}
	}
	return out
}
