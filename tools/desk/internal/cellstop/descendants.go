package cellstop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Descendant is one process started, directly or through others, by a role session's
// supervisor. Descent is what ties it to the session, so it is read while the supervisor
// still runs: a process whose parents have exited is re-parented to pid 1 and reads as
// anyone's. It does not rest on the cell marker, which macOS withholds for its platform
// binaries (a background shell loop is one), nor on paths or command lines.
type Descendant struct {
	PID      int
	Command  string // the process table's command name
	Identity string // start time and command, as the process table reports them
	Start    string // the kernel's start time, re-checked immediately before any signal
}

// Descendants lists the processes descended from root, a role session's verified supervisor.
// The root itself is never listed. It leaves out, with everything below each: processes of
// another uid, any other cellctl, a process whose environment names another cell, the
// processes in protect (other live lease holders), and the invoking process. What the invoking
// process descends from is left out too, but not what else those have started. An error is
// could-not-check, never "no descendants".
func Descendants(m Marker, root int, protect []int) ([]Descendant, error) {
	all, err := inventoryAll()
	if err != nil {
		return nil, err
	}
	if _, ok := all[root]; !ok {
		return nil, fmt.Errorf("could-not-check: supervisor pid %d is not in the process listing", root)
	}
	return started(all, descendedFrom(all, m, []int{root}, ancestors(all), protect), nil)
}

// descendedFrom is the selection behind Descendants: the pids below roots that a teardown may
// end. invoker is the invoking process and everything above it.
func descendedFrom(all map[int]process, m Marker, roots []int, invoker map[int]bool, protect []int) []int {
	held := map[int]bool{os.Getpid(): true}
	for _, pid := range protect {
		held[pid] = true
	}
	kids := map[int][]int{}
	for pid, p := range all {
		kids[p.parent] = append(kids[p.parent], pid)
	}
	seen := map[int]bool{}
	var out []int
	queue := append([]int(nil), roots...)
	for _, r := range roots {
		seen[r] = true
	}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		for _, pid := range kids[parent] {
			if pid <= 1 || seen[pid] || held[pid] || spared(all[pid], m) {
				continue
			}
			seen[pid] = true
			queue = append(queue, pid)
			if !invoker[pid] {
				out = append(out, pid)
			}
		}
	}
	sort.Ints(out)
	return out
}

// spared reports a process that is never ended as part of a session, whatever it descends from.
func spared(p process, m Marker) bool {
	return p.foreign || filepath.Base(p.comm) == "cellctl" ||
		p.envRead && p.env[EnvCell] != "" && !m.carries(p)
}

// started records each pid's kernel start time, dropping any that exited.
func started(all map[int]process, pids []int, out []Descendant) ([]Descendant, error) {
	for _, pid := range pids {
		start, gone, err := deskkit.ProcessStart(pid)
		// Nothing is recorded yet, so the verdict is only whether there is a start time to record.
		switch v := cellcadence.JudgeProcess("", cellcadence.ProcessProbe{Start: start, Gone: gone, Err: err}); {
		case v.Departed():
			continue
		case v == cellcadence.ProcessUnreadable:
			return nil, fmt.Errorf("could-not-check pid %d's start time: %w", pid, err)
		}
		p := all[pid]
		out = append(out, Descendant{PID: pid, Command: p.comm, Identity: p.identity, Start: start})
	}
	return out, nil
}

// stillRunning is those of ds whose pid still names the process that was recorded. A start time
// that cannot be read keeps the entry: unknown is never "exited".
func stillRunning(ds []Descendant) []Descendant {
	var out []Descendant
	for _, d := range ds {
		start, gone, err := deskkit.ProcessStart(d.PID)
		if cellcadence.JudgeProcess(d.Start, cellcadence.ProcessProbe{Start: start, Gone: gone, Err: err}).Departed() {
			continue
		}
		out = append(out, d)
	}
	return out
}

// EndDescendants ends those of recorded that are still running, together with what they have
// started since: SIGTERM, a bounded grace, SIGKILL. Each signal is preceded by a read of the
// pid's kernel start time, so a reused pid is never signalled, and the exclusions of
// Descendants are applied again. It returns the processes it signalled that are now gone, and
// an error naming any that are not.
func EndDescendants(ctx context.Context, m Marker, recorded []Descendant, protect []int, grace time.Duration) ([]Descendant, error) {
	signalled := map[int]Descendant{}
	ended := func() (gone []Descendant) {
		left := map[int]bool{}
		for _, d := range stillRunning(sortedDescendants(signalled)) {
			left[d.PID] = true
		}
		for _, d := range sortedDescendants(signalled) {
			if !left[d.PID] {
				gone = append(gone, d)
			}
		}
		return gone
	}
	known := append([]Descendant(nil), recorded...)
	for _, round := range []struct {
		sig  signalKind
		wait time.Duration
	}{{sigTerm, grace}, {sigKill, 5 * time.Second}} {
		live := stillRunning(known)
		if len(live) == 0 {
			return ended(), nil
		}
		all, err := inventoryAll()
		if err != nil {
			return ended(), err
		}
		invoker := ancestors(all)
		held := map[int]bool{}
		for _, pid := range protect {
			held[pid] = true
		}
		var targets []Descendant
		var roots []int
		for _, d := range live {
			p, ok := all[d.PID]
			if !ok || invoker[d.PID] || held[d.PID] || spared(p, m) {
				continue
			}
			targets = append(targets, d)
			roots = append(roots, d.PID)
		}
		// The roots are never re-listed, so this is only what they have started since.
		if targets, err = started(all, descendedFrom(all, m, roots, invoker, protect), targets); err != nil {
			return ended(), err
		}
		known = targets
		for _, d := range targets {
			if err := signalStarted(d, round.sig); err != nil {
				return ended(), err
			}
			signalled[d.PID] = d
		}
		deadline := time.Now().Add(round.wait)
		for len(stillRunning(known)) > 0 && time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return ended(), ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	if left := stillRunning(known); len(left) > 0 {
		pids := make([]int, len(left))
		for i, d := range left {
			pids[i] = d.PID
		}
		return ended(), fmt.Errorf("processes still running after SIGKILL: %v", pids)
	}
	return ended(), nil
}

func sortedDescendants(m map[int]Descendant) []Descendant {
	out := make([]Descendant, 0, len(m))
	for _, d := range m {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PID < out[j].PID })
	return out
}
