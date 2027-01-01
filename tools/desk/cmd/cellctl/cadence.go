package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellrunner"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/tick"
)

type cadenceOptions struct{ Interval, Budget time.Duration }

// Cadence is opt-in for every harness. Keep resolution after model policy so
// explicit schedules retain the same per-role launch path.
func resolveDeskCadence(kind, harness, interval, budget string) *cadenceOptions {
	return resolveCadence(kind, interval, budget)
}

func resolveCadence(kind, interval, budget string) *cadenceOptions {
	if interval == "" || interval == "off" {
		if budget != "" && interval != "off" {
			die("--tick-budget requires --cadence (or CELL_CADENCE)")
		}
		return nil
	}
	if !houseMechanicsKind(kind) {
		die("cadence currently requires a house cell")
	}
	d, err := time.ParseDuration(interval)
	if err != nil || d < time.Second || d > 24*time.Hour || d%time.Second != 0 {
		die("cadence must be a whole-second duration between 1s and 24h")
	}
	if budget == "" {
		budget = "20m"
	}
	b, err := time.ParseDuration(budget)
	if err != nil || b < 61*time.Second || b > 24*time.Hour || b%time.Second != 0 {
		die("tick budget must be a whole-second duration between 61s and 24h (includes the exit reserve)")
	}
	return &cadenceOptions{Interval: d, Budget: b}
}

func (c *Cell) cadenceDir(role string) string { return filepath.Join(c.Dir, "run", "cadence", role) }

func (c *Cell) runInteractiveHarness(role string, argv, env []string, wt string) {
	if c.cadenceLease == nil {
		die("interactive launch requires the role ownership lease")
	}
	ctx, stop := cellrunner.NotifyContext(context.Background())
	defer stop()
	code := -1
	var strays *strayWatch
	err := c.cadenceLease.RunInteractive(ctx, c.Name, role, func(child context.Context) cellcadence.Result {
		var uncertain bool
		var err error
		scratch, childEnv, beginErr := c.beginScratch(role, env)
		if beginErr != nil {
			return cellcadence.Result{ExitCode: -1, Err: beginErr}
		}
		harness := ""
		for _, kv := range env {
			if strings.HasPrefix(kv, "ASSAY_HARNESS=") {
				harness = strings.TrimPrefix(kv, "ASSAY_HARNESS=")
			}
		}
		scratch.run.Worktree = wt
		scratch.run.Environment(childEnv)
		childArgs := scratchArgv(harness, argv, childEnv)
		// The terminal is the child's: maintenance logs to its file only.
		stopMaintenance := c.startScratchMaintenance(child, role, nil)
		defer c.startInstallNotice(child)()
		c.recordBundle(child, role, harness, env, wt)
		code, uncertain, err = cellrunner.RunInteractiveObserved(child, childArgs, childEnv, wt, os.Stdin, interactiveOutput(os.Stdout, scratch.tail), interactiveOutput(os.Stderr, scratch.tail), c.childStarted(scratch))
		c.stopStrays(scratch)
		stopMaintenance()
		c.recordRoleChild(0)
		result := cellcadence.Result{ExitCode: code, Uncertain: uncertain, Err: err}
		scratch.finish(&result)
		strays = scratch.strays
		return result
	})
	strays.say(os.Stderr) // the terminal is the supervisor's again
	if errors.Is(err, cellcadence.ErrUnfinished) {
		die("interactive cleanup: %v", err)
	}
	if code < 0 {
		if err != nil {
			die("interactive launch: %v", err)
		}
		code = 1
	}
	if err != nil && code == 0 {
		die("interactive ownership: %v", err)
	}
	exitWith(code)
}

// The supervisor is the foreground cockpit command. Model completion returns here;
// no harness-specific prompt injection or shell timer is needed to start the next pass.
func (c *Cell) runCadencedHarness(role, harness string, argv, env []string, wt string) {
	if c.cadenceLease == nil {
		die("cadence requires the role ownership lease")
	}
	args, env, err := prepareTickLaunch(harness, argv, env, c.Cadence.Budget)
	if err != nil {
		die("cadence: %v", err)
	}
	ctx, stop := cellrunner.NotifyContext(context.Background())
	defer stop()
	fmt.Printf("[cadence] cell=%s role=%s interval=%s budget=%s state=%s; Go supervisor owns subsequent passes\n", c.Name, role, c.Cadence.Interval, c.Cadence.Budget, c.cadenceDir(role))
	stopMaintenance := c.startScratchMaintenance(ctx, role, os.Stderr)
	defer c.startInstallNotice(ctx)()
	err = c.cadenceLease.Run(ctx, c.cadenceConfig(role), func(pass context.Context) cellcadence.Result {
		return c.executeCadencePass(pass, role, harness, args, env, wt)
	})
	stopMaintenance()
	if err != nil && !errors.Is(err, context.Canceled) {
		die("cadence: %v", err)
	}
}

func (c *Cell) cadenceConfig(role string) cellcadence.Config {
	return cellcadence.Config{
		Cell: c.Name, Role: role, Interval: c.Cadence.Interval, Budget: c.Cadence.Budget,
		Guard:         func() error { return c.cadenceGuard(role) },
		BetweenPasses: c.cadenceCacheMaintenance,
	}
}

// childStarted records a pass's role child on the role lease, then in the scratch
// record. The lease record is what lets a blocked sibling launch tell a holder
// with a live role session (current) from one whose child has exited (stale).
func (c *Cell) childStarted(scratch *scratchLaunch) func(int) error {
	began := time.Now()
	return func(pid int) error {
		c.recordRoleChild(pid)
		c.watchStrays(scratch, pid)
		err := scratch.run.Started(pid)
		c.recordLaunchStep("launch-child-start", time.Since(began), err)
		if err == nil && !c.launchStarted.IsZero() {
			elapsed := time.Since(c.launchStarted)
			c.recordLaunchStep("launch-first-start", elapsed, nil)
			c.recordLaunchStep("launch-all-starts", elapsed, nil)
			c.launchStarted = time.Time{}
		}
		return err
	}
}

// recordRoleChild is diagnostic evidence only: a failed write leaves the holder
// reading as current or unknown, never as stale, so it is safe to ignore.
func (c *Cell) recordRoleChild(pid int) {
	c.roleChildStarted = c.roleChildStarted || pid > 0
	if c.cadenceLease != nil {
		_ = c.cadenceLease.RecordChild(pid)
	}
}

// errStoppedByFlag marks cadenceGuard's "a stop flag covers this role" answer, as distinct from
// a flag that could not be checked.
var errStoppedByFlag = errors.New("stopped by")

// cadenceStopPaths is every stop flag the cadence guard reads for role, in the order it reads them:
// the role's own cadence-directory STOP first, then the config-home flags.
func (c *Cell) cadenceStopPaths(role string) []string {
	paths := []string{filepath.Join(c.cadenceDir(role), "STOP"), filepath.Join(c.Config, "DISABLED"), filepath.Join(c.Config, "STOP"), filepath.Join(c.Config, "STOP."+role)}
	// The cell-scoped stop flags (STOP.cell.<cell>, STOP.cell.<cell>.<role>) stop the
	// supervisor between passes as the Guard stops a pass's own verbs. c.Name was held to
	// the cell-name rule by the loader, which is what makes a path built from it safe; a
	// name outside it (a hand-built Cell) builds no cell-flag path.
	if deskkit.ValidCellName(c.Name) {
		names := []string{role}
		if class, known := deskkit.LoopFlagNames(role); known {
			names = class // the role's whole name class, as the Guard reads it
		}
		paths = append(paths, filepath.Join(c.Config, deskkit.CellStopFlagName(c.Name, "")))
		for _, n := range names {
			paths = append(paths, filepath.Join(c.Config, deskkit.CellStopFlagName(c.Name, n)))
		}
	}
	return paths
}

func (c *Cell) cadenceGuard(role string) error {
	paths := c.cadenceStopPaths(role)
	for _, p := range paths {
		_, err := os.Lstat(p)
		if err == nil {
			return fmt.Errorf("%w %s", errStoppedByFlag, p)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("cannot check stop flag %s: %w", p, err)
		}
	}
	return nil
}

func (c *Cell) executeCadencePass(ctx context.Context, role, harness string, args, env []string, wt string) (result cellcadence.Result) {
	// A verify window's per-session roots are brought to origin/main before every pass; a root
	// that cannot be is a pass that cannot check, never a sweep over a stale tree.
	if err := c.refreshSessionRootsPass(); err != nil {
		return cellcadence.Result{Outcome: "could-not-check", ExitCode: -1, Err: err}
	}
	scratch, env, scratchErr := c.beginScratch(role, env)
	if scratchErr != nil {
		return cellcadence.Result{Outcome: "could-not-check", ExitCode: -1, Err: scratchErr}
	}
	defer func() { scratch.strays.say(os.Stderr) }()
	defer scratch.finish(&result)
	scratch.run.Worktree = wt
	scratch.run.Environment(env)
	args = scratchArgv(harness, args, env)
	out := &tailWriter{limit: 64 * 1024}
	runArgs := append([]string(nil), args...)
	resultFile := ""
	if harness == "codex" {
		var capacityErr error
		runArgs, capacityErr = c.refreshCodexCapacity(role, runArgs)
		if capacityErr != nil {
			return cellcadence.Result{Outcome: "could-not-check", ExitCode: -1, Err: capacityErr}
		}
		f, err := os.CreateTemp(scratch.run.Work(), "last-message-*")
		if err != nil {
			return cellcadence.Result{Outcome: "could-not-check", ExitCode: -1, Err: err}
		}
		resultFile = f.Name()
		f.Close()
		runArgs = append(runArgs[:len(runArgs)-1], "--output-last-message", resultFile, runArgs[len(runArgs)-1])
	}
	c.recordBundle(ctx, role, harness, env, wt)
	exit, uncertain, err := cellrunner.RunObserved(ctx, runArgs, env, wt, io.MultiWriter(os.Stdout, out, scratch.tail), io.MultiWriter(os.Stderr, scratch.tail), c.childStarted(scratch))
	c.stopStrays(scratch)
	c.recordRoleChild(0)
	result = cellcadence.Result{Outcome: "could-not-check", ExitCode: exit, Uncertain: uncertain, Err: err}
	if err != nil || exit != 0 || uncertain {
		return result
	}
	final := out.String()
	if resultFile != "" {
		f, openErr := os.Open(resultFile)
		if openErr != nil {
			result.Err = openErr
			return result
		}
		b, readErr := io.ReadAll(io.LimitReader(f, 64*1024+1))
		f.Close()
		if readErr != nil || len(b) > 64*1024 {
			result.Err = fmt.Errorf("last message unreadable or exceeds 64 KiB")
			return result
		}
		final = string(b)
	}
	summary, outcome, validationErr := cadenceSummary(final, role)
	if validationErr != nil {
		result.Err = validationErr
		return result
	}
	result.Summary, result.Outcome = summary, outcome
	return result
}

func cadenceSummary(output, role string) (string, string, error) {
	output = strings.ReplaceAll(output, "\r\n", "\n")
	if err := tick.Check(output); err != nil {
		return "", "", fmt.Errorf("tick did not provide valid completion evidence: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(output), "\n")
	line := lines[len(lines)-1]
	fields := strings.Fields(line)
	if fields[1] != "role="+role {
		return "", "", fmt.Errorf("tick summary belongs to a different role")
	}
	return line, strings.TrimPrefix(fields[2], "outcome="), nil
}

// Bounded capture: harness progress can be arbitrarily large; only its tail is evidence.
type tailWriter struct {
	mu    sync.Mutex
	buf   []byte
	limit int
}

func (w *tailWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	if n >= w.limit {
		w.buf = append(w.buf[:0], p[n-w.limit:]...)
		return n, nil
	}
	w.buf = append(w.buf, p...)
	if len(w.buf) > w.limit {
		w.buf = append(w.buf[:0], w.buf[len(w.buf)-w.limit:]...)
	}
	return n, nil
}
func (w *tailWriter) String() string { w.mu.Lock(); defer w.mu.Unlock(); return string(w.buf) }

func cmdCadence(cell string, args []string) {
	c := loadCell(cell)
	if !c.houseMechanics() {
		die("cadence is only defined for house cells")
	}
	if len(args) == 0 {
		die("cadence <cell> status|stop|resume|recover [role] [--confirm-stopped]")
	}
	action := args[0]
	roles := knownRoles
	confirmed := false
	if len(args) > 1 {
		if !valueIn(args[1], knownRoles) {
			die("cadence: unknown role %q", args[1])
		}
		roles = []string{args[1]}
	}
	if len(args) > 2 {
		if len(args) != 3 || args[2] != "--confirm-stopped" || action != "recover" {
			die("cadence: unexpected arguments")
		}
		confirmed = true
	}
	for _, role := range roles {
		dir := c.cadenceDir(role)
		switch action {
		case "status":
			c.printCadenceStatus(role)
		case "stop":
			if err := os.MkdirAll(dir, 0700); err != nil {
				die("cadence stop: %v", err)
			}
			if err := os.WriteFile(filepath.Join(dir, "STOP"), []byte("operator requested stop\n"), 0600); err != nil {
				die("cadence stop: %v", err)
			}
			fmt.Printf("[cadence] %s stop requested; active pass cancellation is bounded by the heartbeat\n", role)
		case "resume", "recover":
			if action == "recover" && !confirmed {
				die("cadence recover requires --confirm-stopped after checking that the prior harness and all its children have stopped")
			}
			if err := c.clearCadence(role, action == "recover", true); err != nil {
				die("%v", err)
			}
			fmt.Printf("[cadence] %s %s recorded; start the role to run it\n", role, action)
		default:
			die("cadence: unknown action %q", action)
		}
	}
}

// clearCadence is `cadence resume` and, with recover, `cadence recover --confirm-stopped`: the
// one code path that clears a role's retained checkpoint under its lease; with stop, its STOP file
// goes too. The caller has established that the prior harness and all its children have stopped — the
// operator's word on the CLI, or the reconcile preflight's pid-and-start-time evidence.
func (c *Cell) clearCadence(role string, recover, stop bool) error {
	dir := c.cadenceDir(role)
	lease, err := cellcadence.Acquire(dir)
	if err != nil {
		return fmt.Errorf("cadence: cannot change active role: %w", err)
	}
	defer lease.Close()
	if recover {
		if err := os.Remove(filepath.Join(dir, "checkpoint.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("cadence recover: %w", err)
		}
	}
	if !stop {
		return nil
	}
	if err := os.Remove(filepath.Join(dir, "STOP")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("cadence resume: %w", err)
	}
	return nil
}

func (c *Cell) printCadenceStatus(role string) {
	dir := c.cadenceDir(role)
	s, err := cellcadence.Read(dir)
	if errors.Is(err, cellcadence.ErrNoState) {
		fmt.Printf("[cadence] role=%s not-configured\n", role)
		return
	}
	if err != nil {
		fmt.Printf("[cadence] role=%s could-not-check: %v\n", role, err)
		return
	}
	if s.Cell != c.Name || s.Role != role {
		fmt.Printf("[cadence] role=%s could-not-check: foreign checkpoint scope\n", role)
		return
	}
	health := "stopped"
	lease, lockErr := cellcadence.Acquire(dir)
	if lockErr == nil {
		lease.Close()
		if s.Running {
			health = "unfinished"
		}
	} else if errors.Is(lockErr, cellcadence.ErrBusy) {
		health = "active"
		if mode, modeErr := readRoleMode(dir); modeErr != nil {
			health = "could-not-check"
		} else if mode != "cadence" {
			health = mode
		}
		if health == "active" && time.Since(s.Heartbeat) > 15*time.Second {
			health = "stale"
		}
	} else {
		health = "could-not-check"
	}
	fmt.Printf("[cadence] role=%s supervisor=%s last=%s running=%t next=%s heartbeat=%s maintenance=%s\n", role, health, s.Outcome, s.Running, s.NextDue.UTC().Format(time.RFC3339), s.Heartbeat.UTC().Format(time.RFC3339), s.Maintenance)
}

// Request cancellation before closing cockpit panes, which otherwise could kill
// the supervisor before it reaps its active harness. No PID is used as authority.
func (c *Cell) stopCadences() error {
	if !c.houseMechanics() {
		return nil
	}
	for _, role := range knownRoles {
		if err := c.stopRoleCadence(role, cadenceStopWait); err != nil {
			return err
		}
	}
	return nil
}

// cadenceStopWait bounds how long a stop waits for a cadence-mode role's lease after writing its
// STOP file.
const cadenceStopWait = 20 * time.Second

// stopRoleCadence is the per-role part of stopCadences: an idle lease is checked for an
// unfinished pass; a busy cadence-mode lease gets the role's STOP file (downStopReason, which the
// role's next launch removes) and up to wait for the supervisor to let go; a busy interactive-mode
// lease is left to the caller (its harness holds the lease until the cockpit's close stops it;
// cell-wide `down` then waits for it). The per-role `down <cell> <role...>` calls it for one role
// alone.
func (c *Cell) stopRoleCadence(role string, wait time.Duration) error {
	dir := c.cadenceDir(role)
	_, err := cellcadence.Read(dir)
	if err != nil && !errors.Is(err, cellcadence.ErrNoState) {
		return err
	}
	lease, err := cellcadence.Acquire(dir)
	if err == nil {
		state, readErr := cellcadence.Read(dir)
		lease.Close()
		if readErr == nil && (state.Cell != c.Name || state.Role != role) {
			return fmt.Errorf("foreign cadence checkpoint scope")
		}
		if readErr != nil && !errors.Is(readErr, cellcadence.ErrNoState) {
			return readErr
		}
		if state.Running {
			return cellcadence.ErrUnfinished
		}
		return nil
	}
	if !errors.Is(err, cellcadence.ErrBusy) {
		return err
	}
	mode, err := readRoleMode(dir)
	if err != nil {
		return err
	}
	if mode == "interactive" {
		return nil
	}
	if err := writeDownStop(dir); err != nil {
		return err
	}
	deadline := time.Now().Add(wait)
	for {
		lease, err := cellcadence.Acquire(dir)
		if err == nil {
			state, readErr := cellcadence.Read(dir)
			lease.Close()
			if readErr == nil && (state.Cell != c.Name || state.Role != role) {
				return fmt.Errorf("foreign cadence checkpoint scope")
			}
			if readErr != nil && !errors.Is(readErr, cellcadence.ErrNoState) {
				return readErr
			}
			if state.Running {
				return cellcadence.ErrUnfinished
			}
			return nil
		}
		if !errors.Is(err, cellcadence.ErrBusy) {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("cadence %s has not stopped; cockpit left open for inspection", role)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func writeRoleMode(dir, mode string) error {
	f, err := os.CreateTemp(dir, ".owner-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.WriteString(mode); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(dir, "owner-mode"))
}
func readRoleMode(dir string) (string, error) {
	b, err := os.ReadFile(filepath.Join(dir, "owner-mode"))
	if err != nil {
		return "", err
	}
	if string(b) != "cadence" && string(b) != "interactive" {
		return "", fmt.Errorf("unrecognized role owner mode")
	}
	return string(b), nil
}
