//go:build darwin || linux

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

// Descendants lists the processes descended from root, a role session's verified supervisor.
// The root itself is never listed. It leaves out, with everything below each: processes of
// another uid, any other cellctl, a process whose environment names another cell, the
// processes in protect (other live lease holders), and the invoking process. What the invoking
// process descends from is left out too, but not what else those have started. A process that
// hosts one of the others (any ancestor of it: a pane shell, a multiplexer, a pty wrapper) is
// listed with Hosts set and is never ended, because ending it would hang up what it hosts. An
// error is could-not-check, never "no descendants".
func Descendants(m Marker, root int, protect []int) ([]Descendant, error) {
	all, err := inventoryAll()
	if err != nil {
		return nil, err
	}
	if p, ok := all[root]; !ok || root <= 1 || p.foreign {
		return nil, fmt.Errorf("could-not-check: supervisor pid %d is not a listed process of this user", root)
	}
	pids, hosts, err := descendedFrom(all, m, []int{root}, ancestors(all), protect)
	if err != nil {
		return nil, err
	}
	return started(all, pids, hosts, nil)
}

// descendedFrom is the selection behind Descendants: the pids below roots that a teardown may
// end, and those it must not because each hosts a process that is left out (keyed by pid, with
// the process hosted). invoker is the invoking process and everything above it.
func descendedFrom(all map[int]process, m Marker, roots []int, invoker map[int]bool, protect []int) ([]int, map[int]int, error) {
	held, above, err := leftOut(all, m, protect)
	if err != nil {
		return nil, nil, err
	}
	kids := map[int][]int{}
	for pid, p := range all {
		kids[p.parent] = append(kids[p.parent], pid)
	}
	seen := map[int]bool{}
	var out []int
	hosts := map[int]int{}
	queue := append([]int(nil), roots...)
	for _, r := range roots {
		seen[r] = true
	}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		for _, pid := range kids[parent] {
			if pid <= 1 || seen[pid] || held[pid] {
				continue
			}
			seen[pid] = true
			queue = append(queue, pid)
			if invoker[pid] {
				continue
			}
			if hosted := above[pid]; hosted > 0 {
				hosts[pid] = hosted
				continue
			}
			out = append(out, pid)
		}
	}
	sort.Ints(out)
	return out, hosts, nil
}

// leftOut is the processes no teardown ends (held), and every process above one of them, with
// the one it hosts (above).
func leftOut(all map[int]process, m Marker, protect []int) (held map[int]bool, above map[int]int, err error) {
	held = map[int]bool{os.Getpid(): true}
	var live []int
	for _, pid := range protect {
		held[pid] = true
		if _, ok := all[pid]; ok { // one that has exited since hosts nothing
			live = append(live, pid)
		}
	}
	for pid, p := range all {
		if spared(p, m) {
			held[pid] = true
			live = append(live, pid)
		}
	}
	sort.Ints(live)
	above, err = withAncestors(all, live)
	return held, above, err
}

// endable splits recorded processes that are still running into those a teardown may signal
// now, by pid, and those that by this listing host a process that is left out. Anything that
// is itself left out is in neither.
func endable(all map[int]process, m Marker, live []Descendant, invoker map[int]bool, protect []int) (targets, hosts []Descendant, err error) {
	held, above, err := leftOut(all, m, protect)
	if err != nil {
		return nil, nil, err
	}
	for _, d := range live {
		if _, ok := all[d.PID]; !ok || invoker[d.PID] || held[d.PID] {
			continue
		}
		if hosted := above[d.PID]; hosted > 0 {
			d.Hosts = hosted
		}
		if d.Hosts > 0 {
			hosts = append(hosts, d)
			continue
		}
		targets = append(targets, d)
	}
	return targets, hosts, nil
}

// spared reports a process that is never ended as part of a session, whatever it descends from.
func spared(p process, m Marker) bool {
	return p.foreign || filepath.Base(p.comm) == "cellctl" ||
		p.envRead && p.env[EnvCell] != "" && !m.carries(p)
}

// started records the kernel start time of each of pids and hosts, dropping any that exited.
func started(all map[int]process, pids []int, hosts map[int]int, out []Descendant) ([]Descendant, error) {
	pids = append([]int(nil), pids...)
	for pid := range hosts {
		pids = append(pids, pid)
	}
	sort.Ints(pids)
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
		out = append(out, Descendant{PID: pid, Command: p.comm, Identity: p.identity, Start: start, Hosts: hosts[pid]})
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
// pid's kernel start time, so a reused pid is never signalled, and before each round the
// exclusions of Descendants are applied again to a fresh listing. It returns the processes it
// signalled that are now gone, the recorded ones still running because they host a process that
// is left out (Hosts set; never signalled once that is seen), and an error naming any other
// that is not gone.
func EndDescendants(ctx context.Context, m Marker, recorded []Descendant, protect []int, grace time.Duration) (ended, hosts []Descendant, err error) {
	signalled, hosting := map[int]Descendant{}, map[int]Descendant{}
	defer func() {
		left := map[int]bool{}
		for _, d := range stillRunning(sortedDescendants(signalled)) {
			left[d.PID] = true
		}
		for _, d := range sortedDescendants(signalled) {
			if !left[d.PID] {
				ended = append(ended, d)
			}
		}
		hosts = stillRunning(sortedDescendants(hosting))
	}()
	known := append([]Descendant(nil), recorded...)
	for _, round := range []struct {
		sig  signalKind
		wait time.Duration
	}{{sigTerm, grace}, {sigKill, 5 * time.Second}} {
		live := stillRunning(known)
		if len(live) == 0 {
			return nil, nil, nil
		}
		all, err := inventoryAll()
		if err != nil {
			return nil, nil, err
		}
		invoker := ancestors(all)
		targets, above, err := endable(all, m, live, invoker, protect)
		if err != nil {
			return nil, nil, err
		}
		for _, d := range above {
			hosting[d.PID] = d
		}
		var roots []int
		for _, d := range targets {
			roots = append(roots, d.PID)
		}
		// The roots are never re-listed, so this is only what they have started since. None of
		// it hosts anything left out: the target above it would too.
		since, _, err := descendedFrom(all, m, roots, invoker, protect)
		if err != nil {
			return nil, nil, err
		}
		if targets, err = started(all, since, nil, targets); err != nil {
			return nil, nil, err
		}
		known = targets
		for _, d := range targets {
			if err := signalStarted(d, round.sig); err != nil {
				return nil, nil, err
			}
			signalled[d.PID] = d
		}
		deadline := time.Now().Add(round.wait)
		for len(stillRunning(known)) > 0 && time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	if left := stillRunning(known); len(left) > 0 {
		pids := make([]int, len(left))
		for i, d := range left {
			pids[i] = d.PID
		}
		return nil, nil, fmt.Errorf("processes still running after SIGKILL: %v", pids)
	}
	return nil, nil, nil
}

func sortedDescendants(m map[int]Descendant) []Descendant {
	out := make([]Descendant, 0, len(m))
	for _, d := range m {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PID < out[j].PID })
	return out
}
