package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/medici-finance/assay/tools/desk/internal/cellrunner"
	"github.com/medici-finance/assay/tools/desk/internal/cellscratch"
	"github.com/medici-finance/assay/tools/desk/internal/cli"
)

// scratch is cell-scoped but task-granular: the long-lived role worktree remains
// with deskwt, while each bounded invocation receives its own TMPDIR and lease.
func cmdScratch(name, action string, v *cli.Values, command []string) {
	c := loadCell(name)
	defaults, policyErr := c.scratchPolicy()
	if policyErr != nil {
		die("scratch: %v", policyErr)
	}
	apply := v.Bool("apply")
	if v.Bool("ask-servers") && action != "sweep" {
		die("scratch %s does not take --ask-servers; it belongs to sweep", action)
	}
	maxAge, maxBytes := defaults.MaxAge, defaults.MaxBytes
	if v.IsSet("max-age") {
		maxAge = v.Duration("max-age")
	}
	if v.IsSet("max-bytes") {
		maxBytes = int64(v.Int("max-bytes"))
	}
	task, session, source, revision := v.String("task"), v.String("session"), v.String("source"), v.String("revision")
	snapshot, snapshotBytes := v.Bool("snapshot"), int64(v.Int("snapshot-bytes"))
	inputs := v.Strings("input")
	id, receipt, resumable, legacy := v.String("id"), v.String("receipt"), v.Bool("resumable"), v.String("path")
	if action == "inventory" {
		if legacy == "" || len(command) > 0 {
			die("scratch inventory requires --path")
		}
		rows, err := cellscratch.Inventory(legacy)
		scratchJSON(rows)
		if err != nil {
			die("scratch inventory: %v", err)
		}
		return
	}
	root := filepath.Join(c.Dir, "run", "scratch")
	s, err := cellscratch.Open(root)
	if err != nil {
		die("scratch: %v", err)
	}
	defer s.Close()
	policy := cellscratch.Policy{MaxAge: maxAge, MaxBytes: maxBytes}
	switch action {
	case "sweep":
		if len(command) != 0 {
			die("scratch sweep takes no command")
		}
		if v.Bool("ask-servers") {
			ctx, stop := cellrunner.NotifyContext(context.Background())
			defer stop()
			s.Bind(ctx)
			s.AskServers(func(address string) error { // before the first contact
				if discarded(os.Stderr) {
					return errors.New("standard error is the null device")
				}
				_, err := fmt.Fprintf(os.Stderr, "[scratch] asking %s\n", address)
				return err
			})
		}
		report, err := c.sweepScratch(s, policy, apply)
		scratchJSON(report)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			exitWith(1)
		}
		if report.OverBudget {
			exitWith(2)
		}
	case "ack":
		if len(command) != 0 {
			die("scratch ack takes no command")
		}
		if err = s.Acknowledge(id, receipt, resumable); err != nil {
			die("scratch acknowledgment: %v", err)
		}
	case "run":
		if source == "" || len(command) == 0 {
			die("scratch run requires --source and -- command [args]")
		}
		if policy.MaxAge < 0 || policy.MaxBytes < 0 || snapshotBytes <= 0 {
			die("scratch budgets must be nonnegative; snapshot budget must be positive")
		}
		// Admit the working-tree root before resolving the immutable revision.
		abs, sha, err := cellscratch.SourceRevision(source, revision)
		if err != nil {
			die("scratch source: %v", err)
		}
		r, err := s.Begin(session, task, sha)
		if err != nil {
			die("scratch begin: %v", err)
		}
		defer r.Close()
		ctx, stop := cellrunner.NotifyContext(context.Background())
		defer stop()
		code, uncertain := -1, false
		runErr := error(nil)
		if snapshot {
			runErr = r.Snapshot(ctx, abs, snapshotBytes)
		}
		if runErr == nil && len(inputs) > 0 {
			runErr = r.Inputs(abs, inputs, snapshotBytes)
		}
		r.Worktree = abs
		tail := r.Tail()
		if runErr == nil {
			env := c.telemetryEnv(os.Environ())
			cellsRoot, cellName := c.reenter()
			env = taskTempEnv(env, r.Work())
			for k, v := range map[string]string{"ASSAY_SCRATCH_ID": r.Record.ID, "ASSAY_SCRATCH_ROOT": root, "ASSAY_SCRATCH_CELL": cellName, "CELLS_ROOT": cellsRoot, "ASSAY_SOURCE_ROOT": abs, "ASSAY_SOURCE_REVISION": sha} {
				env = envSet(env, k, v)
			}
			fmt.Fprintf(os.Stderr, "[scratch] id=%s work=%s source=%s revision=%s; evidence pending\n", r.Record.ID, r.Work(), abs, sha)
			r.Environment(env)
			code, uncertain, runErr = cellrunner.RunObserved(ctx, command, env, r.Work(), io.MultiWriter(os.Stdout, tail), io.MultiWriter(os.Stderr, tail), r.Started)
		}
		if runErr != nil {
			fmt.Fprintln(os.Stderr, "scratch task:", runErr)
		}
		if tail.Err() != nil {
			uncertain = true
		}
		if err = r.Finish(code, !uncertain); err != nil {
			die("scratch finish: %v", err)
		}
		// Release ownership promptly; maintenance remains with the store.
		if err = r.Close(); err != nil {
			die("scratch release: %v", err)
		}
		// Finalization retains the record and evidence. The scratch sweep, explicit
		// or a supervisor's periodic one, owns all recursive accounting and
		// reclamation, outside the task critical path.
		if code < 0 {
			code = 1
		}
		if code == 0 && runErr != nil {
			code = 1
		}
		exitWith(code)
	default:
		die("unknown scratch operation %q", action)
	}
}
func scratchJSON(v any) {
	if err := json.NewEncoder(os.Stdout).Encode(v); err != nil {
		die("scratch output: %v", err)
	}
}

// This explicit maintenance boundary is cellctl's only direct caller of Sweep. The
// other route to reclamation is the supervisor's periodic SweepIfDue
// (scratch_maintain.go); neither runs on the launch or completion path.
func (c *Cell) sweepScratch(s *cellscratch.Store, p cellscratch.Policy, apply bool) (cellscratch.Report, error) {
	s.NeighbourRoots(c.scratchNeighbours()...)
	return s.Sweep(p, apply)
}

// discarded reports that f is the null device, or that this could not be told: a print to it
// succeeds and nobody can read it. Go opens that device in place of a standard error that was
// closed. Windows cannot tell: the null device and a console have no file identity there, so
// they would compare as equal, and a null device goes unnoticed.
func discarded(f *os.File) bool {
	if runtime.GOOS == "windows" {
		return false
	}
	st, err := f.Stat()
	null, nullErr := os.Stat(os.DevNull)
	return err != nil || nullErr != nil || os.SameFile(st, null)
}
