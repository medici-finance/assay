package gitkeep

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	DefaultInterval = 24 * time.Hour
	DefaultTimeout  = 2 * time.Minute
	maxTimeout      = 15 * time.Minute

	heldCoordinator = "another coordinator is running"
	heldCleanup     = "another temporary reference cleanup is running"
	borrowed        = "borrowed object stores require a separate maintenance window"
)

var tasks = []string{"pack-refs", "commit-graph", "loose-objects", "incremental-repack"}

type Options struct {
	DryRun               bool
	MinInterval, Timeout time.Duration
}

type Task struct {
	Name     string        `json:"name"`
	Status   string        `json:"status"`
	Duration time.Duration `json:"duration"`
}

type Report struct {
	Before        Inventory       `json:"before"`
	After         *Inventory      `json:"after,omitempty"`
	Tasks         []Task          `json:"tasks"`
	Skipped       string          `json:"skipped,omitempty"`
	DryRun        bool            `json:"dry_run"`
	TemporaryRefs []TempRefResult `json:"temporary_refs"`
}

func pending(rows []TempRefResult) bool {
	return slices.ContainsFunc(rows, func(r TempRefResult) bool { return r.CleanupPending })
}

// Run plans or does one maintenance pass. Report.Skipped says why nothing was done.
func Run(ctx context.Context, repo string, o Options) (report Report, err error) {
	if o.MinInterval < 0 || o.Timeout < 0 {
		return report, errors.New("maintenance: intervals and timeouts must not be negative")
	}
	if o.MinInterval == 0 {
		o.MinInterval = DefaultInterval
	}
	if o.Timeout == 0 {
		o.Timeout = DefaultTimeout
	}
	if o.Timeout > maxTimeout {
		return report, fmt.Errorf("maintenance: timeout exceeds %s", maxTimeout)
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return report, err
	}
	report.DryRun = o.DryRun
	if err := CheckHooks(ctx, repo); err != nil {
		return report, err
	}
	if o.DryRun {
		err = report.plan(ctx, repo)
		return report, err
	}
	common, err := commonDir(repo)
	if err != nil {
		return report, err
	}
	report.Before.CommonDir = common
	if report.Skipped, err = Preflight(ctx, repo); err != nil || report.Skipped != "" {
		return report, err
	}
	if _, err := lastSuccess(common); err != nil {
		return report, err
	}
	if _, err := lastAttempt(common); err != nil {
		return report, err
	}
	if err := checkHooks(ctx, filepath.Dir(common), common); err != nil {
		return report, err
	}
	others, err := alternates(ctx, filepath.Join(common, "objects"))
	if err != nil {
		return report, err
	}
	if len(others) != 0 {
		report.Before, err = inspect(ctx, repo)
		report.Skipped = borrowed
		return report, err
	}
	for _, lock := range locks {
		release, ok, err := tryLock(filepath.Join(common, lock.name))
		if err != nil {
			return report, err
		}
		if !ok {
			report.Skipped = lock.held
			return report, nil
		}
		defer release()
	}
	err = report.apply(ctx, repo, o.MinInterval)
	return report, err
}

func (r *Report) plan(ctx context.Context, repo string) (err error) {
	r.Skipped, err = settled(repo, func() (e error) {
		r.Before, e = inspect(ctx, repo)
		return e
	})
	if err != nil || r.Skipped != "" {
		return err
	}
	if pending(r.Before.TemporaryRefs) {
		if r.Skipped, _ = Preflight(ctx, repo); r.Skipped == "" {
			r.Skipped = "prior temporary reference cleanup requires operator confirmation"
		}
		return nil
	}
	if len(r.Before.Alternates) != 0 {
		r.Skipped = borrowed
		return nil
	}
	for _, task := range tasks {
		r.Tasks = append(r.Tasks, Task{Name: task, Status: "planned"})
	}
	return nil
}

// skip says why a repository is not due for maintenance, or may not have it.
func (inv Inventory) skip(interval time.Duration) string {
	recent := func(at *time.Time) bool { return at != nil && time.Since(*at) < interval }
	switch {
	case len(inv.Alternates) != 0:
		return borrowed
	case recent(inv.LastSuccess):
		return "minimum interval has not elapsed"
	case recent(inv.LastAttempt):
		return "minimum attempt interval has not elapsed"
	case inv.Objects.Loose+inv.Objects.Packed > 500000 || inv.Objects.PackBytes > 2<<30:
		return "object store exceeds the bounded maintenance window"
	}
	return ""
}

// apply does the pass; Run holds both locks. The active mark stays behind when a child may still be running.
func (r *Report) apply(ctx context.Context, repo string, interval time.Duration) (err error) {
	common := r.Before.CommonDir
	if r.Before, err = inspect(ctx, repo); err != nil {
		return err
	}
	if pending(r.Before.TemporaryRefs) {
		return errCleanupUnknown
	}
	if r.Skipped = r.Before.skip(interval); r.Skipped != "" {
		return nil
	}
	if err := CheckHooks(ctx, repo); err != nil {
		return err
	}
	if err := checkHooks(ctx, filepath.Dir(common), common); err != nil {
		return err
	}
	if err := kit.Guard(); err != nil {
		return err
	}
	if err := replaceJSON(filepath.Join(common, attemptName), ".assay-maintenance-attempt-*", attemptStamp{1, time.Now().UTC()}); err != nil {
		return err
	}
	if err := beginActive(common); err != nil {
		return err
	}
	err = r.work(ctx, repo, common)
	if errors.Is(err, errCleanupUnknown) {
		return err
	}
	if ended := endActive(common); err != nil || ended != nil {
		return errors.Join(err, ended)
	}
	after, err := inspect(ctx, repo)
	if err != nil {
		return err
	}
	r.After = &after
	done := time.Now().UTC()
	if err := replaceJSON(filepath.Join(common, successName), ".assay-maintenance-*", successStamp{1, done}); err != nil {
		return err
	}
	r.After.LastSuccess = &done
	return nil
}

func (r *Report) work(ctx context.Context, repo, common string) (err error) {
	if err := kit.Guard(); err != nil {
		return err
	}
	if r.TemporaryRefs, err = cleanTempRefs(ctx, repo, false); err != nil {
		return err
	}
	if pending(r.TemporaryRefs) {
		return errCleanupUnknown
	}
	for _, name := range tasks {
		if err := CheckHooks(ctx, repo); err != nil {
			return err
		}
		if err := kit.Guard(); err != nil {
			return err
		}
		began := time.Now()
		err := runTask(ctx, common, name)
		status := "completed"
		if err != nil {
			status = "failed"
		}
		r.Tasks = append(r.Tasks, Task{Name: name, Status: status, Duration: time.Since(began)})
		if err != nil {
			return err
		}
	}
	return nil
}

var locks = []struct{ name, held string }{{coordinatorLock, heldCoordinator}, {TempRefLock, heldCleanup}}

// Preflight says who is at work on the repository, if someone is, and refuses when an earlier run left it unsettled.
func Preflight(ctx context.Context, repo string) (held string, err error) {
	return settled(repo, func() error { return checkCustody(ctx, repo) })
}

// settled repeats a read that failed with both locks held: what it saw may have been another run's work.
func settled(repo string, read func() error) (held string, err error) {
	refusal := read()
	if refusal == nil {
		return "", nil
	}
	common, err := commonDir(repo)
	if err != nil {
		return "", refusal
	}
	for _, lock := range locks {
		path := filepath.Join(common, lock.name)
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return "", errors.Join(refusal, err)
		}
		f, err := OpenLock(path)
		if err != nil {
			return "", errors.Join(refusal, err)
		}
		defer f.Close()
		if err := kit.TryLockShared(f); errors.Is(err, kit.ErrLockBusy) {
			return lock.held, nil
		} else if err != nil {
			return "", errors.Join(refusal, err)
		}
		defer kit.UnlockFile(f)
	}
	return "", read()
}

// checkCustody refuses while a process that an earlier run could not account for may hold the repository.
func checkCustody(ctx context.Context, repo string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	common, err := commonDir(repo)
	if err != nil {
		return err
	}
	if err := checkActive(common); err != nil {
		return err
	}
	entries, err := receipts(ctx, common, "maintenance: receipt custody exceeds inventory budget")
	if err != nil {
		return err
	}
	if st, err := os.Lstat(filepath.Dir(receiptDir(common))); err == nil && !st.IsDir() {
		return errors.New("maintenance: receipt parent is not a real directory")
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if strings.HasPrefix(e.Name(), unpublished) {
			continue
		}
		data, err := readFile(filepath.Join(receiptDir(common), e.Name()), receiptLimit)
		if err != nil {
			return err
		}
		r, ok := parseReceipt(e.Name(), data)
		if !ok {
			return fmt.Errorf("maintenance: receipt custody is unreadable or unregistered")
		}
		if r.CleanupPending {
			return errCleanupUnknown
		}
	}
	return nil
}
