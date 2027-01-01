package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
)

// When a desk ends, its harness and the harness's process group are gone, but a process that left
// the group is not: a polling loop, a daemon, a test's tmux server. The desk's supervisor watches
// what its child starts, and stops what is still running once the child has ended. What counts as
// proof, and what is left alone, is decided in internal/cellstop (strays.go).

// strayWatch is one desk run's watch and, once the run ended, what became of its strays. A nil
// one says nothing and holds nothing: stopping strays is off, or this system cannot be watched.
type strayWatch struct {
	watch  *cellstop.Watch
	report cellstop.Report
}

// strayLogLimit bounds run/desk-strays.log; one older file is kept beside it.
const strayLogLimit = 1 << 20

// stopStraysOn reads CELL_STOP_STRAYS: on (the default) or off.
func (c *Cell) stopStraysOn() (bool, error) {
	if c.Env == nil {
		return true, nil
	}
	switch raw := c.Env.Get("CELL_STOP_STRAYS"); raw {
	case "", "on":
		return true, nil
	case "off":
		return false, nil
	default:
		return false, fmt.Errorf("CELL_STOP_STRAYS must be on or off, not %q", raw)
	}
}

func (c *Cell) keptStraysPath(role string) string {
	return filepath.Join(c.cadenceDir(role), "strays.json")
}

// watchStrays starts following the desk's child. It never fails a launch.
func (c *Cell) watchStrays(scratch *scratchLaunch, pid int) {
	path := ""
	if c.cadenceLease != nil {
		path = c.keptStraysPath(scratch.run.Record.Task)
		_ = os.Remove(path)
	}
	if on, err := c.stopStraysOn(); err != nil || !on {
		return
	}
	if w, err := cellstop.StartWatch(scratch.run.Record.ID, pid, path); err == nil {
		scratch.strays = &strayWatch{watch: w}
	}
}

// stopStrays runs right after the desk's child ended, before anything slower, because the
// supervisor may be on its way out with a closed terminal. While something of the desk still runs,
// its scratch is neither acknowledged nor recorded as reaped.
func (c *Cell) stopStrays(scratch *scratchLaunch) {
	s := scratch.strays
	if s == nil {
		return
	}
	s.report = s.watch.StopStrays(c.liveLeaseHolders, func() {
		// The runner has given the terminal back by now. A pipe is not written to: a closed one
		// would end the supervisor before it has recorded how the desk ended.
		if isTTY(os.Stderr) {
			_, _ = fmt.Fprintln(os.Stderr, "[desk] stopping what this desk left running")
		}
	})
	if s.holds() {
		scratch.ackOnClose = false
	}
	c.logStrays(scratch.run.Record.Task, s.report)
}

func (s *strayWatch) holds() bool { return s != nil && s.report.Holds() }

// say prints what was left running. A closed terminal takes the words with it; the log keeps them.
func (s *strayWatch) say(w io.Writer) {
	if s == nil {
		return
	}
	for _, line := range s.report.Lines() {
		_, _ = fmt.Fprintln(w, line)
	}
}

func (c *Cell) logStrays(role string, r cellstop.Report) {
	lines := r.Lines()
	if r.Stopped > 0 {
		lines = append([]string{fmt.Sprintf("[desk] stopped %d process(es) this desk left behind", r.Stopped)}, lines...)
	}
	if len(lines) == 0 {
		return
	}
	path := filepath.Join(c.Dir, "run", "desk-strays.log")
	if st, err := os.Stat(path); err == nil && st.Size() > strayLogLimit {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	for _, line := range lines {
		_, _ = fmt.Fprintf(f, "%s %s %s\n", time.Now().UTC().Format(time.RFC3339), role, line)
	}
}

// markOutlivesDesk is for a cellctl run from inside a desk: whatever it starts without composing
// an environment (a tmux server or window, a herdr or orca surface, deskd) is meant to outlive
// that desk, and says so in its environment. A desk and a managed task it starts are composed, and
// drop the mark again: what those leave behind is theirs.
func markOutlivesDesk() {
	if os.Getenv("ASSAY_SCRATCH_ID") != "" && os.Getenv("ASSAY_OUTLIVES_DESK") == "" {
		_ = os.Setenv(cellstop.EnvOutlivesDesk, cellstop.MarkedByCellctl)
	}
}

// withoutOwnMark takes cellctl's own mark off a command it runs for the caller, whose the command
// is. A mark the caller set by hand stays.
func withoutOwnMark(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		return kv == cellstop.EnvOutlivesDesk+"="+cellstop.MarkedByCellctl
	})
}

// nestedTaskEnv names the desk a `cellctl scratch run` belongs to. The task keeps its own id and
// lease. While its supervisor lives it is left alone; once that is gone, the desk stops the rest.
func nestedTaskEnv(env []string) []string {
	env = withoutOwnMark(env)
	parents := os.Getenv("ASSAY_SCRATCH_ID")
	if parents == "" {
		return envUnset(env, cellstop.EnvScratchParent)
	}
	if above := os.Getenv("ASSAY_SCRATCH_PARENT"); above != "" {
		parents = above + ":" + parents
	}
	return envSet(env, cellstop.EnvScratchParent, parents)
}

// stopKept stops what killed supervisors left. What it cannot stop, or cannot prove any more, never
// stands in a launch's way; say names what of it still runs by then.
func (c *Cell) stopKept(watched []cellstop.Marked) (say func()) {
	var reports []func()
	done := map[string]bool{}
	for _, w := range watched {
		if done[w.Role] {
			continue
		}
		done[w.Role] = true
		// A role that has a live owner again is that owner's business.
		if busy, err := cellcadence.Probe(c.cadenceDir(w.Role)); err != nil || busy {
			continue
		}
		report := cellstop.StopKept(c.keptStraysPath(w.Role), c.liveLeaseHolders)
		reports = append(reports, func() {
			for _, line := range report.StillRunning().Lines() {
				fmt.Println(strings.Replace(line, "[desk]", "[reconcile] "+w.Role+":", 1))
			}
		})
	}
	return func() {
		for _, report := range reports {
			report()
		}
	}
}

// addKeptStrays adds, for each role whose lease is free, what its killed supervisor had watched
// and left. That is proof as strong as the marker for a process whose environment cannot be read.
// A record that cannot be used adds nothing: the marker still speaks for the rest.
func (c *Cell) addKeptStrays(marked []cellstop.Marked, unattributed map[int][]cellstop.Unattributed, free map[string]*reconcileEntry, protect []int) ([]cellstop.Marked, map[int][]cellstop.Unattributed) {
	at := map[int]int{}
	for i, m := range marked {
		at[m.PID] = i
	}
	for role := range free {
		if role == "comms" {
			continue
		}
		strays, err := cellstop.KeptStrays(c.keptStraysPath(role), role, protect)
		if err != nil {
			continue
		}
		for _, s := range strays {
			if i, listed := at[s.PID]; listed {
				if !marked[i].Orphan { // the marker alone would have kept its record alive
					marked[i] = s
				}
				continue
			}
			at[s.PID] = len(marked)
			marked = append(marked, s)
		}
	}
	for group, members := range unattributed {
		var rest []cellstop.Unattributed
		for _, u := range members {
			if _, listed := at[u.PID]; !listed {
				rest = append(rest, u)
			}
		}
		unattributed[group] = rest
	}
	return marked, unattributed
}
