package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellscratch"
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
	if on, err := c.stopStraysOn(); err != nil || !on {
		return
	}
	path := ""
	if c.cadenceLease != nil {
		role := scratch.run.Record.Task
		path = c.keptStraysPath(role)
		cut, _ := filepath.Glob(path + ".*") // a write that was cut off
		for _, p := range cut {
			_ = os.Remove(p)
		}
		// Only what has been named goes. The rest is put aside for the next launch to read.
		for _, p := range c.keptFiles(role) {
			if c.keptTold[p] && c.shelveKept(p) {
				_ = os.Remove(p)
			} else if p == path {
				_ = os.Rename(p, filepath.Join(c.cadenceDir(role), fmt.Sprintf("strays-unread-%d.json", time.Now().UnixNano())))
			}
			delete(c.keptTold, p)
		}
	}
	w, err := cellstop.StartWatch(scratch.run.Record.ID, pid, path)
	if errors.Is(err, errors.ErrUnsupported) {
		return // a Windows desk's job object ends everything
	}
	scratch.strays = &strayWatch{watch: w}
	if err != nil {
		scratch.strays.report.Err = err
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
	if s.watch != nil {
		s.stop(c)
	}
	if s.holds() {
		scratch.ackOnClose = false
	}
	if s.report.Err == nil {
		c.told(c.keptStraysPath(scratch.run.Record.Task)) // it is said below, and in the log
	}
	c.logStrays(scratch.run.Record.Task, s.report)
}

// keptFiles are the records of role's earlier runs: the last one's, and those no launch has been
// able to read yet.
func (c *Cell) keptFiles(role string) []string {
	files, _ := filepath.Glob(filepath.Join(c.cadenceDir(role), "strays-unread-*.json"))
	p := c.keptStraysPath(role)
	if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
		files = append(files, p)
	}
	return files
}

// shelveKept puts a record about something that still runs beside the scratch record of its run: no
// launch names it again, but that run has not ended. It reports that path may go.
func (c *Cell) shelveKept(path string) bool {
	id := cellstop.KeptRun(path)
	if !isRunID(id) {
		return true
	}
	if why, err := cellstop.KeptHolds(path, id, c.liveLeaseHolders()); why == "" && err == nil {
		return true
	}
	err := os.Rename(path, c.shelvedKept(id))
	return err == nil || errors.Is(err, os.ErrNotExist) // its scratch is gone
}

func (c *Cell) shelvedKept(id string) string {
	return filepath.Join(c.Dir, "run", "scratch", id, "strays.json")
}

// stillWatched says what of a desk's run still runs by the record its supervisor kept, or why that
// cannot be told. A record that names no run may be about any run of its role.
func (c *Cell) stillWatched(r cellscratch.Record) string {
	if !valueIn(r.Task, knownRoles) {
		return ""
	}
	for _, path := range append(c.keptFiles(r.Task), c.shelvedKept(r.ID)) { // in the order in which one moves
		what, err := cellstop.KeptHolds(path, r.ID, c.liveLeaseHolders())
		if err != nil {
			return "could-not-check what its desk left running: " + err.Error()
		}
		if what != "" {
			return "a process that its desk started still runs: " + what
		}
	}
	return ""
}

// told notes that all a kept file can say has been said, so it may go.
func (c *Cell) told(path string) {
	if c.keptTold == nil {
		c.keptTold = map[string]bool{}
	}
	c.keptTold[path] = true
}

func (s *strayWatch) stop(c *Cell) {
	s.report = s.watch.StopStrays(c.liveLeaseHolders, func() {
		// The runner has given the terminal back by now. A pipe is not written to: a closed one
		// would end the supervisor before it has recorded how the desk ended.
		if isTTY(os.Stderr) {
			_, _ = fmt.Fprintln(os.Stderr, "[desk] stopping what this desk left running")
		}
	})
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
	lines := r.AllLines()
	if r.Stopped > 0 {
		lines = append([]string{fmt.Sprintf("[desk] stopped %d process(es) this desk left behind", r.Stopped)}, lines...)
	}
	if len(lines) == 0 {
		return
	}
	path := filepath.Join(c.Dir, "run", "desk-strays.log")
	if st, err := os.Lstat(path); err == nil {
		if !st.Mode().IsRegular() {
			return // a link or a pipe put in its place is not written to
		}
		if st.Size() > strayLogLimit {
			_ = os.Rename(path, path+".1")
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY|oNoFollow, 0o600)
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

// keptReport is what a role's killed supervisor had watched and a stop would leave, or why that
// could not be told.
type keptReport struct {
	role   string
	report cellstop.Report
}

func (k keptReport) lines() []string {
	var out []string
	for _, line := range k.report.AllLines() { // it is the last time these are looked at
		line = strings.Replace(line, "[desk]", "[reconcile] "+k.role+":", 1)
		out = append(out, strings.Replace(line, "this desk", "an earlier desk", 1))
	}
	return out
}

// stopKept stops what killed supervisors left. What it cannot stop, or cannot prove any more, never
// stands in a launch's way; say names what of it still runs by then and the plan has not named,
// with what only the last look at the records found, when there was one. Nothing is stopped but what
// plan lists and does not spare, with what that starts meanwhile: the yes was for those.
func (c *Cell) stopKept(plan *reconcilePlan, out io.Writer) (say func(last *reconcilePlan)) {
	var reports []keptReport
	done, named, agreed := map[string]bool{}, map[cellstop.ID]bool{}, map[cellstop.ID]bool{}
	for _, k := range plan.Kept {
		for _, id := range k.report.Names() {
			named[id], agreed[id] = true, false // the person was told that it stays
		}
	}
	for _, o := range plan.stoppable() {
		agreed[cellstop.ID{PID: o.PID, Start: o.Start}] = plan.spare == nil || !plan.spare(o)
	}
	for _, w := range plan.Watched {
		if done[w.Role] {
			continue
		}
		done[w.Role] = true
		// A role that has a live owner again is that owner's business.
		if busy, err := cellcadence.Probe(c.cadenceDir(w.Role)); err != nil || busy {
			reports = append(reports, keptReport{w.Role, cellstop.Report{Err: errors.New("the role has a live owner again")}})
			continue
		}
		for _, path := range c.keptFiles(w.Role) {
			rep := cellstop.StopKept(path, c.ranAs(w.Role), agreed, c.liveLeaseHolders)
			if rep.Err != nil && saidAll(rep.Err) {
				continue // the plan has said so
			}
			reports = append(reports, keptReport{w.Role, rep})
		}
	}
	return func(last *reconcilePlan) {
		if last != nil {
			reports = append(reports, last.Kept...)
		}
		for _, k := range reports {
			k.report = k.report.Only(func(l cellstop.Left) bool { return !named[cellstop.ID{PID: l.PID, Start: l.Start}] })
			for _, line := range k.lines() {
				_, _ = fmt.Fprintln(out, line)
			}
			for _, id := range k.report.Names() {
				named[id] = true
			}
		}
		if last != nil {
			last.printWatched(out, named)
		}
	}
}

// isRunID: id can be the name of a run's folder, and of no other.
func isRunID(id string) bool {
	return id != "" && id != "." && id != ".." && id == filepath.Base(id)
}

// ranAs checks that an id is that of a desk run of role, by the run's own scratch record. A task
// nested in a desk has an id of its own, whatever it is called, so it cannot stand in for one.
func (c *Cell) ranAs(role string) func(id string) error {
	return func(id string) error {
		notOurs := fmt.Errorf("it is not about a run of this role: %w", cellstop.ErrUnusable)
		if !isRunID(id) {
			return notOurs
		}
		p := filepath.Join(c.Dir, "run", "scratch", id, "record.json")
		st, err := os.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w, its scratch record is gone", cellstop.ErrRunGone)
		}
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() || st.Size() > 1<<16 {
			return notOurs
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var r cellscratch.Record
		if json.Unmarshal(b, &r) != nil || r.ID != id || r.Task != role {
			return notOurs
		}
		return nil
	}
}

// saidAll reports whether nothing more will ever come of a kept file than err and what was named.
func saidAll(err error) bool {
	return err == nil || errors.Is(err, cellstop.ErrUnusable) || errors.Is(err, cellstop.ErrRunGone)
}

// addKeptStrays adds, for each role whose lease is free, what its killed supervisor had watched
// and left. That is proof as strong as the marker for a process whose environment cannot be read.
// What would be left, and a record that cannot be used or read, is reported. With CELL_STOP_STRAYS=off it is not read, and stays for a launch without that.
func (c *Cell) addKeptStrays(marked []cellstop.Marked, unattributed map[int][]cellstop.Unattributed, free map[string]*reconcileEntry, protect []int) ([]cellstop.Marked, map[int][]cellstop.Unattributed, []keptReport) {
	if on, err := c.stopStraysOn(); err != nil || !on {
		return marked, unattributed, nil
	}
	var reports []keptReport
	at := map[int]int{}
	for i, m := range marked {
		at[m.PID] = i
	}
	for _, role := range slices.Sorted(maps.Keys(free)) {
		if role == "comms" {
			continue
		}
		for _, path := range c.keptFiles(role) {
			strays, rep := cellstop.KeptStrays(path, role, c.ranAs(role), protect)
			if saidAll(rep.Err) {
				c.told(path) // every caller prints the plan, or asks again before a desk starts
			}
			// What carries the marker is listed with the orphans, or as what keeps a record alive.
			// What is beneath it is not, and is named for itself.
			rep = rep.Only(func(l cellstop.Left) bool { _, listed := at[l.PID]; return !listed })
			if len(rep.Left) > 0 || rep.Err != nil {
				reports = append(reports, keptReport{role, rep})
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
	}
	for group, members := range unattributed {
		var rest []cellstop.Unattributed
		for _, u := range members {
			_, listed := at[u.PID]
			// The command of a loop can have ended between that listing and this one.
			if !listed && !u.Ended() {
				rest = append(rest, u)
			}
		}
		unattributed[group] = rest
	}
	return marked, unattributed, reports
}
