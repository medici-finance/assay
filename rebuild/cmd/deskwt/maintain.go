package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/gitkeep"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// store counts what a common git directory holds.
type store struct {
	RefNamespaces   map[string]int `json:"refNamespaces"`
	Worktrees       int            `json:"worktrees"`
	LockedWorktrees int            `json:"lockedWorktrees"`
	Objects         string         `json:"objects"`
	ReflogRetention string         `json:"reflogRetentionOverrides"`
}

type indexReport struct {
	CommonDir   string   `json:"commonDir"`
	Status      string   `json:"status"`
	Tasks       []string `json:"tasks"`
	Reclamation string   `json:"objectReclamation"`
	Before      *store   `json:"before,omitempty"`
	After       *store   `json:"after,omitempty"`
}

// offline runs git so that it can reach no remote and starts no maintenance of its own.
func offline(ctx context.Context, dir string, args ...string) kit.ToolRun {
	return kit.Run(kit.ToolCall{Name: "git", Dir: dir, Ctx: ctx,
		Args: append([]string{"-c", "protocol.allow=never", "-c", "gc.auto=0", "-c", "maintenance.auto=false"}, args...),
		Env:  bareEnv("GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")})
}

// offlineRead takes any word on stderr for a failure.
func offlineRead(ctx context.Context, dir string, args ...string) (string, error) {
	r := offline(ctx, dir, args...)
	if r.Failed() || r.Stderr != "" {
		return "", r.Fail(kit.ExitUnverifiable, "maintenance inventory: git %s", forge.RedactArgs(args))
	}
	return r.Stdout, nil
}

func readStore(ctx context.Context, dir string) (*store, error) {
	refs, err := offlineRead(ctx, dir, "for-each-ref", "--format=%(refname)")
	if err != nil {
		return nil, err
	}
	s := &store{RefNamespaces: map[string]int{}}
	for ref := range strings.SplitSeq(refs, "\n") {
		if ref == "" {
			continue
		}
		parts := strings.Split(ref, "/")
		if len(parts) < 2 || parts[0] != "refs" || parts[1] == "" {
			return nil, kit.Unverifiable("malformed ref inventory", nil)
		}
		s.RefNamespaces["refs/"+parts[1]]++
	}
	trees, err := offlineRead(ctx, dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	for line := range strings.SplitSeq(trees, "\x00") {
		switch key, _, valued := strings.Cut(line, " "); {
		case key == "worktree" && valued:
			s.Worktrees++
		case key == "locked":
			s.LockedWorktrees++
		}
	}
	if s.Objects, err = offlineRead(ctx, dir, "count-objects", "-v"); err != nil {
		return nil, err
	}
	keep := offline(ctx, dir, "config", "--get-regexp", `^gc\.(.*\.)?reflogexpire(unreachable)?$`)
	if keep.Failed() && keep.ExitCode != 1 || keep.Stderr != "" {
		return nil, keep.Fail(kit.ExitUnverifiable, "read reflog retention")
	}
	s.ReflogRetention = keep.Stdout
	return s, nil
}

// take locks a file of the common directory. The file is nil when another process has it.
func take(path, open, lock string) (*os.File, error) {
	f, err := gitkeep.OpenLock(path)
	if err != nil {
		return nil, kit.Unverifiable(open, err)
	}
	if err := kit.TryLockExclusive(f); err != nil {
		f.Close()
		if errors.Is(err, kit.ErrLockBusy) {
			return nil, nil
		}
		return nil, kit.Unverifiable(lock, err)
	}
	return f, nil
}

func release(f *os.File) {
	_ = kit.UnlockFile(f)
	_ = f.Close()
}

// startAttempt takes the maintenance lock and notes the time in it. The file is nil when status says that now is no time to run.
func startAttempt(common string, interval time.Duration) (f *os.File, status string, err error) {
	f, err = take(filepath.Join(common, "assay-maintenance.lock"), "open repository maintenance lock", "lock repository maintenance")
	if f == nil {
		return nil, "held", err
	}
	defer func() {
		if err != nil || status != "run" {
			release(f)
			f = nil
		}
	}()
	var last time.Time
	if err := json.NewDecoder(f).Decode(&last); err != nil {
		if info, failed := f.Stat(); failed != nil || info.Size() != 0 {
			return f, "", kit.Unverifiable("unreadable maintenance attempt timestamp", err)
		}
	} else if age := time.Since(last); age < 0 {
		return f, "", kit.Unverifiable("maintenance attempt timestamp is in the future", nil)
	} else if age < interval {
		return f, "recent", nil
	}
	_, err = f.Seek(0, io.SeekStart)
	if err == nil {
		err = f.Truncate(0)
	}
	if err == nil {
		err = json.NewEncoder(f).Encode(time.Now().UTC())
	}
	if err == nil {
		err = f.Sync()
	}
	if err != nil {
		return f, "", kit.Unverifiable("record maintenance attempt", err)
	}
	return f, "run", nil
}

func badBudget(interval, timeout time.Duration) bool {
	return interval < time.Hour || timeout < time.Second || timeout > 5*time.Minute
}

func (a *act) maintain() (err error) {
	interval, timeout := a.Duration("min-interval"), a.Duration("timeout")
	if badBudget(interval, timeout) {
		return kit.Refused("maintain requires no positional args, min-interval >=1h and timeout between 1s and 5m")
	}
	dir := a.String("repo")
	if dir == "" {
		if dir, err = os.Getwd(); err != nil {
			return kit.Unverifiable("resolve current directory", err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	common, err := offlineRead(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	if common, err = filepath.EvalSymlinks(common); err != nil {
		return kit.Unverifiable("resolve common Git directory", err)
	}
	a.row.Repo = common
	report := indexReport{CommonDir: common, Status: "plan", Tasks: []string{"pack-refs", "commit-graph"},
		Reclamation: "held: reverse borrower inventory unavailable; no object deletion or reflog expiry"}
	defer func() {
		if err != nil {
			report.Status = "could-not-check"
		}
		if failed := json.NewEncoder(os.Stdout).Encode(report); err == nil {
			err = failed
		}
	}()
	if err := gitkeep.CheckHooks(ctx, dir); err != nil {
		return err
	}
	held, err := gitkeep.Preflight(ctx, dir)
	if err != nil {
		return err
	}
	if held != "" {
		report.Status = "held"
		a.noop(held)
		return nil
	}
	if a.Bool("apply") {
		lock, status, err := startAttempt(common, interval)
		if err != nil {
			return err
		}
		report.Status = status
		if lock == nil {
			a.noop(status)
			return nil
		}
		defer release(lock)
		refs, err := take(filepath.Join(common, gitkeep.TempRefLock), "open temporary reference custody lock", "lock temporary reference custody")
		if err != nil {
			return err
		}
		if refs == nil {
			report.Status = "held"
			a.noop("temporary reference cleanup is running")
			return nil
		}
		defer release(refs)
	}
	if report.Before, err = readStore(ctx, dir); err != nil {
		return err
	}
	if !a.Bool("apply") {
		a.row.Detail = "read-only plan"
		return nil
	}
	if err := gitkeep.RunIndexes(ctx, dir); err != nil {
		return kit.Unverifiable("offline repository maintenance", err)
	}
	if report.After, err = readStore(ctx, dir); err != nil {
		return err
	}
	report.Status = "completed"
	a.row.Detail = fmt.Sprintf("offline indexes complete: worktrees=%d namespaces=%d; reclamation held", report.After.Worktrees,
		len(report.After.RefNamespaces))
	return nil
}

func (a *act) objects() error {
	if a.Bool("apply") && a.Bool("dry-run") {
		return kit.Refused("refused: maintenance takes no positional arguments; --apply and --dry-run are contradictory")
	}
	o := gitkeep.Options{DryRun: !a.Bool("apply"), MinInterval: a.Duration("min-interval"), Timeout: a.Duration("timeout")}
	if badBudget(o.MinInterval, o.Timeout) {
		return kit.Refused("refused: --min-interval must be at least 1h; --timeout must be between 1s and 5m")
	}
	dir := a.String("repo")
	if dir == "" {
		var err error
		if dir, err = workingDir(); err != nil {
			return err
		}
	}
	a.row.Repo = slugOrEmpty(dir)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	report, err := gitkeep.Run(ctx, dir, o)
	if !a.Bool("json") {
		printObjects(os.Stdout, report)
	} else if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
		return kit.Unverifiable("cannot write maintenance report", err)
	}
	if err != nil {
		return kit.Unverifiable("offline repository maintenance could not complete", err)
	}
	if a.row.Detail = objectSummary(report); report.DryRun || report.Skipped != "" {
		a.row.Result = kit.ResultNoop
	}
	return nil
}

func objectSummary(r gitkeep.Report) string {
	b := r.Before.Objects
	switch {
	case r.Skipped != "":
		return "maintenance held: " + r.Skipped
	case r.After == nil && !r.DryRun:
		return "maintenance incomplete: no completed after-inventory"
	case r.After == nil:
		return fmt.Sprintf("maintenance plan: refs=%d worktrees=%d packs=%d pack_bytes=%d loose=%d", r.Before.Refs, len(r.Before.Worktrees),
			b.Packs, b.PackBytes, b.Loose)
	}
	a := r.After.Objects
	return fmt.Sprintf("maintenance completed: packs=%d->%d pack_bytes=%d->%d loose=%d->%d", b.Packs, a.Packs, b.PackBytes, a.PackBytes,
		b.Loose, a.Loose)
}

func printObjects(w io.Writer, r gitkeep.Report) {
	fmt.Fprintln(w, "deskwt "+objectSummary(r))
	b := r.Before
	if b.CommonDir == "" {
		return
	}
	line := func(format string, args ...any) { fmt.Fprintf(w, "  "+format+"\n", args...) }
	line("common Git directory: %s", b.CommonDir)
	line("recovery: %s", b.Recovery)
	for _, t := range r.Tasks {
		line("%s: %s (%s)", t.Name, t.Status, t.Duration.Round(time.Millisecond))
	}
	refs := func(rows []gitkeep.TempRefResult) {
		for _, ref := range rows {
			line("temporary ref: %s %s — %s", ref.Ref, ref.State, ref.Reason)
		}
	}
	refs(r.TemporaryRefs)
	if !r.DryRun {
		return
	}
	for _, name := range sortedKeys(b.RefNamespaces) {
		line("namespace: %s refs=%d", name, b.RefNamespaces[name])
	}
	for _, name := range sortedKeys(b.ReflogRecovery) {
		line("recovery setting: %s=%s (unchanged)", name, b.ReflogRecovery[name])
	}
	for _, t := range b.Worktrees {
		line("holder: %s head=%s branch=%s locked=%t prunable=%t", t.Path, t.HEAD, t.Branch, t.Locked, t.Prunable)
	}
	for _, ref := range b.DispatchRefs {
		line("claim held: %s (claim protocol owns release)", ref)
	}
	for _, dir := range b.Alternates {
		line("alternate: %s (all object IDs retained)", dir)
	}
	refs(b.TemporaryRefs)
}
