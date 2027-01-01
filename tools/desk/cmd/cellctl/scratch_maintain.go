package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellscratch"
)

// scratchSweepDelay is how long a supervisor waits after its launch before its first
// periodic scratch sweep, so recursive maintenance never competes with admission.
var scratchSweepDelay = 10 * time.Minute

const (
	scratchSweepIntervalDefault = 6 * time.Hour
	scratchMaintenanceLogLimit  = 1 << 20
)

// scratchSweepIntervalFloor keeps a mistyped CELL_SCRATCH_SWEEP_INTERVAL from turning
// maintenance into a busy loop. Tests lower it to observe several sweeps.
var scratchSweepIntervalFloor = time.Minute

// scratchSweepInterval reads CELL_SCRATCH_SWEEP_INTERVAL from the existing cell.env:
// a duration of at least one minute, or 0 to turn periodic maintenance off.
func (c *Cell) scratchSweepInterval() (time.Duration, error) {
	if c.Env == nil {
		return scratchSweepIntervalDefault, nil
	}
	raw := c.Env.Get("CELL_SCRATCH_SWEEP_INTERVAL")
	if raw == "" {
		return scratchSweepIntervalDefault, nil
	}
	value, err := time.ParseDuration(raw)
	if err != nil || value < 0 || value > 0 && value < scratchSweepIntervalFloor {
		return 0, fmt.Errorf("CELL_SCRATCH_SWEEP_INTERVAL must be 0 (off) or a duration of at least %s", scratchSweepIntervalFloor)
	}
	return value, nil
}

// startScratchMaintenance is the only scheduler of scratch maintenance. It runs beside
// a supervised child, never on the launch path. It first records which desks died
// before this one started (recogniseEndedDesks walks no tree), so their handoff grace
// starts now; it looks again at every check between sweeps. The first sweep waits
// scratchSweepDelay, later ones follow the interval, and the stamp under the
// maintenance lease coalesces sibling supervisors onto one finished sweep per
// interval. After a sweep it ran, this supervisor waits a whole interval even when
// that sweep failed; a sibling checking sooner runs the retry once the store's
// retry delay has passed. stop
// cancels and waits, so no sweep outlives or follows the child it was started for.
// Failures are logged and recorded; they never stop the desk.
func (c *Cell) startScratchMaintenance(parent context.Context, role string, log io.Writer) (stop func()) {
	interval, err := c.scratchSweepInterval()
	if err != nil || interval == 0 {
		return func() {}
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = c.recogniseEndedDesks(ctx, role, log)
		// Between its sweeps the supervisor still looks for dead desks at every check, so
		// one that dies beside it does not wait for the next sweep to be noticed.
		var swept time.Time
		wait := scratchSweepDelay
		for {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			wait = min(scratchSweepDelay, interval)
			if swept.IsZero() || time.Since(swept) >= interval {
				if ran, _ := c.deferredScratchSweep(ctx, role, interval, log); ran {
					swept = time.Now()
					continue
				}
			}
			_, _ = c.recogniseEndedDesks(ctx, role, log)
		}
	}()
	return func() { cancel(); <-done }
}

// deferredScratchSweep runs one periodic sweep on its own store handle, so the
// launch's admission handle never walks history. The maintenance handle bounds its
// lock waits and writes no lock-wait lines to a terminal the child may own.
func (c *Cell) deferredScratchSweep(ctx context.Context, role string, interval time.Duration, log io.Writer) (ran bool, err error) {
	began := time.Now()
	var rep cellscratch.Report
	defer func() {
		if value := recover(); value != nil {
			err = fmt.Errorf("scratch maintenance panic: %v", value)
		}
		if ran || err != nil {
			c.recordLaunchStep("scratch-maintenance", time.Since(began), err)
			c.logScratchMaintenance(role, rep, ran, err, log)
		}
	}()
	p, err := c.scratchPolicy()
	if err != nil {
		return false, err
	}
	s, err := cellscratch.OpenMaintenance(ctx, filepath.Join(c.Dir, "run", "scratch"))
	if err != nil {
		return false, err
	}
	s.Label(c.Name, role)
	s.NeighbourRoots(c.scratchNeighbours()...)
	s.Watched(c.stillWatched)
	rep, ran, err = s.SweepIfDue(p, interval, true)
	return ran, errors.Join(err, s.Close())
}

// recogniseEndedDesks starts the handoff grace of every task whose desk provably ended.
// It reads records and the process list, walks no task tree and removes nothing. What it
// recorded, or could not, goes to the maintenance log.
func (c *Cell) recogniseEndedDesks(ctx context.Context, role string, log io.Writer) (ids []string, err error) {
	defer func() {
		if value := recover(); value != nil {
			err = fmt.Errorf("scratch recognition panic: %v", value)
		}
		if len(ids) == 0 && err == nil {
			return
		}
		line := struct {
			Time  string   `json:"time"`
			Role  string   `json:"role"`
			Ended []string `json:"ended_desks"`
			Error string   `json:"error,omitempty"`
		}{time.Now().UTC().Format(time.RFC3339), role, ids, ""}
		if err != nil {
			line.Error = err.Error()
		}
		c.appendMaintenanceLog(line, log)
	}()
	root := filepath.Join(c.Dir, "run", "scratch")
	if _, err := os.Lstat(root); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	s, err := cellscratch.OpenMaintenance(ctx, root)
	if err != nil {
		return nil, err
	}
	s.Label(c.Name, role)
	s.Watched(c.stillWatched)
	ids, err = s.RecogniseEnded()
	return ids, errors.Join(err, s.Close())
}

// scratchNeighbours are the scratch roots of the cells beside this one, one or two levels
// below the cells root. A repository there may use what this cell's sweep would take, so one
// that cannot be looked at is in the list too: the sweep then says so.
func (c *Cell) scratchNeighbours() []string {
	root, _ := c.reenter()
	var out []string
	var look func(dir string, deeper bool)
	look = func(dir string, deeper bool) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			out = append(out, dir)
			return
		}
		for _, e := range entries {
			if !e.IsDir() && e.Type()&os.ModeSymlink == 0 || e.Name() == "lost+found" {
				continue
			}
			cell := filepath.Join(dir, e.Name())
			scratch := filepath.Join(cell, "run", "scratch")
			if _, err := os.Stat(scratch); err == nil || !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
				out = append(out, scratch)
			} else if info, err := os.Stat(cell); deeper && err == nil && info.IsDir() {
				look(cell, false)
			}
		}
	}
	look(root, true)
	return out
}

// scratchKeptLimit bounds how many kept Git entries one log line names.
const scratchKeptLimit = 50

// logScratchMaintenance appends one summary line to run/scratch-maintenance.log, beside
// (not inside) the scratch root, and copies it to log when the supervisor owns its
// stream. An interactive terminal belongs to the child, so it gets nothing.
func (c *Cell) logScratchMaintenance(role string, rep cellscratch.Report, ran bool, err error, log io.Writer) {
	actions := map[string]int{}
	var kept []string
	for _, e := range rep.Entries {
		actions[e.Action]++
		for _, why := range e.Kept {
			if len(kept) < scratchKeptLimit {
				kept = append(kept, e.ID+"/work/"+why)
			}
		}
	}
	line := struct {
		Time       string         `json:"time"`
		Role       string         `json:"role"`
		Ran        bool           `json:"ran"`
		Bytes      int64          `json:"bytes"`
		Reclaimed  int64          `json:"reclaimed"`
		Partial    bool           `json:"partial"`
		OverBudget bool           `json:"over_budget"`
		Actions    map[string]int `json:"actions"`
		Kept       []string       `json:"kept_git,omitempty"`
		Unread     []string       `json:"unread,omitempty"`
		Error      string         `json:"error,omitempty"`
	}{time.Now().UTC().Format(time.RFC3339), role, ran, rep.Bytes, rep.Reclaimed, rep.Partial, rep.OverBudget, actions, kept, rep.Unread, ""}
	if err != nil {
		line.Error = err.Error()
	}
	c.appendMaintenanceLog(line, log)
}

func (c *Cell) appendMaintenanceLog(line any, log io.Writer) {
	b, _ := json.Marshal(line)
	b = append(b, '\n')
	path := filepath.Join(c.Dir, "run", "scratch-maintenance.log")
	if st, statErr := os.Stat(path); statErr == nil && st.Size() > scratchMaintenanceLogLimit {
		_ = os.Rename(path, path+".1") // one previous generation bounds the log
	}
	if f, openErr := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600); openErr == nil {
		_, _ = f.Write(b)
		_ = f.Close()
	}
	if log != nil {
		_, _ = fmt.Fprintf(log, "scratch-maintenance %s", b)
	}
}
