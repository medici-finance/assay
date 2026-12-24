package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/gitkeep"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const sweepTTL = 10 * time.Minute

// span reads a duration flag. low is refused, and so is anything under it.
func (a *act) span(name, example, low string, zero bool) (time.Duration, error) {
	raw := a.String(name)
	d, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return 0, kit.Refused("refused: --" + name + " is not a valid duration (e.g. " + example + "): " + raw)
	}
	if d < 0 || d == 0 && !zero {
		return 0, kit.Refused("refused: --" + name + " must " + low + ": " + raw)
	}
	return d, nil
}

func (a *act) sweepOptions() (o sweepOptions, interval time.Duration, err error) {
	o = sweepOptions{reclaimLocks: a.Bool("reclaim-stale-locks"), reapDead: a.Bool("reap-dead-sessions"), dryRun: a.Bool("dry-run"),
		noBranches: a.Bool("no-branches"), branchesOnly: a.Bool("branches-only"), noMaintenance: a.Bool("no-maintenance"),
		noCache: a.Bool("no-cache"), recent: sweepTTL, idle: minIdle, cells: cellsRoot(a.String("cells-root"))}
	given := func(name string) bool { return strings.TrimSpace(a.String(name)) != "" }
	fail := func(why string) (sweepOptions, time.Duration, error) { return o, 0, kit.Refused("refused: " + why) }
	const only = "--branches-only runs no "
	switch {
	case o.reclaimLocks && o.reapDead:
		return fail("run --reap-dead-sessions without --reclaim-stale-locks to preserve named owner evidence")
	case o.branchesOnly && o.noBranches:
		return fail("--no-branches and --branches-only are contradictory")
	case o.branchesOnly && (o.reclaimLocks || o.reapDead):
		return fail(only + "worktree arm, so --reclaim-stale-locks and --reap-dead-sessions have no effect with it")
	case o.branchesOnly && o.noCache:
		return fail(only + "cache pressure pass, so --no-cache has no effect with it")
	case o.branchesOnly && a.String("cells-root") != "":
		return fail(only + "cache pressure pass, so --cells-root has no effect with it")
	case o.noCache && a.String("cells-root") != "":
		return fail("--cells-root scopes the cache pressure pass, which --no-cache skips")
	case o.branchesOnly && given("min-idle"):
		return fail(only + "worktree arm, so --min-idle has no effect with it")
	}
	if given("min-idle") {
		if o.idle, err = a.span("min-idle", "2h", "be positive (the activity gate tunes, never disables)", false); err != nil {
			return o, 0, err
		}
	}
	if given("singleton-ttl") {
		if o.recent, err = a.span("singleton-ttl", "10m", "not be negative", true); err != nil {
			return o, 0, err
		}
	}
	if a.Bool("no-singleton") {
		o.recent = 0
	}
	if given("lock-ttl") && strings.TrimSpace(a.String("lock-ttl")) != "0" {
		if o.lockLimit, err = a.span("lock-ttl", "24h", "not be negative", true); err != nil {
			return o, 0, err
		}
	}
	if o.lockLimit > 0 && !o.reclaimLocks && !o.reapDead {
		return fail("--lock-ttl has no effect without --reclaim-stale-locks or --reap-dead-sessions")
	}
	if raw := a.String("interval"); raw != "" {
		if interval, err = time.ParseDuration(raw); err != nil {
			return fail("--interval is not a valid duration (e.g. 30m): " + raw)
		}
		if interval <= 0 {
			return fail("--interval must be positive: " + raw)
		}
	}
	if o.dryRun && interval > 0 {
		return fail("--dry-run is one-shot only; it cannot be combined with --interval")
	}
	return o, interval, nil
}

func (a *act) prune() error {
	o, interval, err := a.sweepOptions()
	if err != nil {
		return err
	}
	if o.dryRun {
		line, err := kit.HookDryRunLine(kit.HookBeforeRemove)
		if err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, line)
	}
	dir, err := a.repoFlag()
	if err != nil {
		return err
	}
	a.row.Repo = slugOrEmpty(dir)
	r, err := openRepo(dir)
	if err != nil {
		return err
	}
	cwd := resolvedAbs(dir)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if interval > 0 {
		return a.pruneEvery(ctx, interval, r, cwd, o)
	}
	s, why, err := r.sweepOnce(cwd, o)
	if err != nil {
		return err
	}
	if s == nil {
		fmt.Fprintf(os.Stderr, "deskwt prune: %s — skipping this sweep\n", why)
		a.noop("singleton: " + why)
		r.keepObjects(ctx, o, os.Stderr)
		return nil
	}
	name, prefix := "deskwt prune: ", ""
	if o.dryRun {
		name, prefix = "deskwt prune --dry-run: ", "dry-run: "
	}
	fmt.Fprintln(os.Stderr, name+s.counts())
	for _, line := range s.details() {
		fmt.Fprintln(os.Stderr, line)
	}
	for _, k := range s.skips {
		fmt.Fprintf(os.Stderr, "  skipped %s — %s\n", k.path, k.reason)
	}
	r.keepObjects(ctx, o, os.Stderr)
	a.row.Detail = prefix + s.counts()
	switch {
	case o.dryRun:
		a.row.Result = kit.ResultDryRun
	case s.didNothing():
		a.row.Result = kit.ResultNoop
	}
	return nil
}

// pruneEvery sweeps until a signal, a stop flag or an error.
func (a *act) pruneEvery(ctx context.Context, interval time.Duration, r *repo, cwd string, o sweepOptions) (err error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	ticks, removed, locks, end := 0, 0, 0, ""
	stamp := func(format string, args ...any) {
		fmt.Println(time.Now().UTC().Format(time.RFC3339) + " deskwt prune" + fmt.Sprintf(format, args...))
	}
	defer func() {
		a.row.Detail = fmt.Sprintf("interval=%s: %d tick(s), %d removed, %d locks reclaimed, %s", interval, ticks, removed, locks, end)
	}()
	for {
		if err := kit.Guard(); err != nil {
			stamp(": halting loop — %v", err)
			end = "halted (" + err.Error() + ")"
			return err
		}
		s, why, err := r.sweepOnce(cwd, o)
		if err != nil {
			end = "aborted on sweep error"
			return err
		}
		ticks++
		if s == nil {
			stamp(" tick %d: %s — skipped", ticks, why)
		} else {
			removed += s.removed + s.reviews.retired
			locks += len(s.locksGone)
			stamp(" tick %d: %s", ticks, s.tick())
			for _, line := range s.details() {
				fmt.Println(line)
			}
		}
		r.keepObjects(ctx, o, os.Stdout)
		select {
		case <-ctx.Done():
			stamp(": shutdown signal — exiting after %d tick(s)", ticks)
			end = "stopped by signal"
			return nil
		case <-ticker.C:
		}
	}
}

// keepObjects runs the daily maintenance of the object store.
func (r *repo) keepObjects(ctx context.Context, o sweepOptions, w io.Writer) {
	if o.noMaintenance || o.branchesOnly {
		return
	}
	report, err := gitkeep.Run(ctx, r.dir, gitkeep.Options{DryRun: o.dryRun})
	if err != nil {
		fmt.Fprintf(w, "  maintenance could-not-check: %s\n", err)
		return
	}
	printObjects(w, report)
}

// sweepStamp is what the last sweep of a repository leaves in its lock file.
type sweepStamp struct {
	Schema     string `json:"schema"`
	RepoHash   string `json:"repoHash"`
	PID        int    `json:"pid"`
	StartedAt  string `json:"startedAt"`
	FinishedAt string `json:"finishedAt,omitempty"`
}

const stampSchema = "deskwt-prune-singleton-v1"

func readSweepStamp(path string) (s sweepStamp, ok bool) {
	raw, err := os.ReadFile(path)
	return s, err == nil && json.Unmarshal(raw, &s) == nil && s.Schema == stampSchema
}

// since is negative for a time that is missing, malformed or yet to come.
func since(stamp string) time.Duration {
	at, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return -1
	}
	return time.Since(at)
}

// sweepOnce sweeps unless another process is sweeping this repository or did so a moment ago: then why says so, and the sweep
// is nil. A dry run asks nobody.
func (r *repo) sweepOnce(cwd string, o sweepOptions) (s *sweep, why string, err error) {
	if o.dryRun {
		s, err = r.sweep(cwd, o)
		return s, "", err
	}
	sum := sha256.Sum256([]byte(r.common))
	stamp := sweepStamp{stampSchema, hex.EncodeToString(sum[:]), os.Getpid(), time.Now().UTC().Format(time.RFC3339), ""}
	f, trouble := openStamp(stamp.RepoHash)
	if f != nil {
		defer f.Close()
		if kit.TryLockExclusive(f) != nil {
			last, ok := readSweepStamp(f.Name())
			if !ok {
				return nil, "held by another sweep", nil
			}
			running := "unknown"
			if age := since(last.StartedAt); age >= 0 {
				running = roundAge(age)
			}
			return nil, fmt.Sprintf("held by pid %d, running %s", last.PID, running), nil
		}
		defer func() { _ = kit.UnlockFile(f) }()
		if last, ok := readSweepStamp(f.Name()); ok && last.PID != os.Getpid() {
			if age := since(last.FinishedAt); age >= 0 && age < o.recent {
				return nil, fmt.Sprintf("swept %s ago (under the %s singleton TTL)", roundAge(age), o.recent), nil
			}
		}
		stamp.write(f)
		defer func() {
			stamp.FinishedAt = time.Now().UTC().Format(time.RFC3339)
			stamp.write(f)
		}()
	}
	if s, err = r.sweep(cwd, o); trouble != "" {
		s.warn("prune singleton unavailable (%s — sweeping anyway (the singleton deduplicates work; it never gates it)", trouble)
	}
	return s, "", err
}

func openStamp(name string) (f *os.File, trouble string) {
	state, err := kit.StateDir()
	if err != nil {
		return nil, "cannot resolve the desk state directory): " + err.Error()
	}
	dir := filepath.Join(state, "prune")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, "cannot create " + dir + "): " + err.Error()
	}
	if f, err = os.OpenFile(filepath.Join(dir, name+".stamp"), os.O_RDWR|os.O_CREATE, 0o600); err != nil {
		return nil, "cannot open the stamp): " + err.Error()
	}
	return f, ""
}

// write never fails a sweep.
func (s sweepStamp) write(f *os.File) {
	raw, err := json.Marshal(s)
	if err != nil {
		return
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil || f.Truncate(0) != nil {
		return
	}
	if _, err := f.Write(append(raw, '\n')); err == nil {
		_ = f.Sync()
	}
}
