package worker

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/api"
)

const rowOutput = 16 << 10

// check runs the frozen rows on the exact commit that would land. No model is involved. A row either
// passed or it did not: a row that could not be run, or whose expectation cannot be read, never passes.
func (w *worker) check(ctx context.Context) (*api.Result, error) {
	if len(w.spec.Checks) == 0 {
		return wrong("no checks"), nil
	}
	res := &api.Result{Outcome: "ok"}
	var failed []string
	fail := func(row *api.RowResult, why string) {
		failed = append(failed, row.ID+": "+why)
		row.Pass, row.Output = false, row.Output+"\n[fleet: "+why+"]"
	}
	began := time.Now()
	took := map[string]time.Duration{}
	for _, c := range w.spec.Checks { // every frozen row is reported
		start := time.Now()
		row, why, err := w.row(ctx, c, nil)
		took[c.ID] = time.Since(start)
		if err != nil {
			return nil, err
		}
		if row.Pass = why == ""; !row.Pass {
			fail(&row, why)
		}
		res.Rows = append(res.Rows, row)
	}
	if len(failed) > 0 {
		res.Outcome, res.Detail = "wrong", strings.Join(failed, "\n")
	} else if w.spec.Old != nil {
		res.Look = w.look(ctx, took, lookTime(time.Duration(w.spec.LimitSecs)*time.Second, time.Since(began)))
	}
	return res, ctx.Err()
}

// lookTime is what is left for look. A quarter of the attempt's time is kept for sending the result.
func lookTime(all, spent time.Duration) time.Duration { return all*3/4 - spent }

// look asks what the passes are worth: at least one row must fail without the change, and every row must pass with the scripts and
// tests as they were before it. It gives the reason why a person must look, "" when none must. It never makes a pass a failure.
func (w *worker) look(ctx context.Context, took map[string]time.Duration, limit time.Duration) string {
	old := w.spec.Old
	if w.spec.LimitSecs > 0 { // with none left there is no look: it must not use up the time of the attempt itself
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, limit)
		defer cancel()
	}
	rows := slices.Clone(w.spec.Checks)
	slices.SortStableFunc(rows, func(a, b api.Check) int { return cmp.Compare(took[a.ID], took[b.ID]) }) // the first failure is enough
	tells := false
	without := func() error { return w.gitAll(ctx, []string{"reset", "-q", "--hard", old.Parent}) }
	fails := func(why string) bool {
		return why != "" && !strings.HasPrefix(why, "not run") && !strings.HasPrefix(why, "no verdict: timed out")
	}
	noTime := func(err error) string {
		return "The checks pass, but there was no time to run them without the change (" + err.Error() + ")."
	}
	for _, c := range rows {
		_, why, err := w.row(ctx, c, without)
		if err != nil {
			return noTime(err)
		}
		if tells = fails(why); !tells {
			continue
		}
		// Once is chance: a check with a random result fails here too, now and then.
		if _, why, err = w.row(ctx, c, nil); err != nil {
			return noTime(err)
		}
		if why == "" {
			_, again, err := w.row(ctx, c, without)
			if err != nil {
				return noTime(err)
			}
			if fails(again) {
				break
			}
		}
		return "Check " + c.ID + " does not give the same result each time for the same files, so its pass says little."
	}
	if !tells {
		return "Every check passes without this change too, so they do not show that it works."
	}
	if len(old.Restore)+len(old.Drop) == 0 {
		return ""
	}
	before := func() error {
		cmds := [][]string{append([]string{"--literal-pathspecs", "rm", "-rfq", "--ignore-unmatch", "--"}, slices.Concat(old.Restore, old.Drop)...)}
		if len(old.Restore) > 0 {
			cmds = append(cmds, append([]string{"--literal-pathspecs", "checkout", "-q", old.Parent, "--"}, old.Restore...))
		}
		return w.gitAll(ctx, append(cmds, []string{"commit", "-q", "--allow-empty", "--no-verify", "-m", "the change, with the scripts and tests as they were"})...)
	}
	names := slices.Concat(old.Restore, old.Drop)
	if len(names) > 4 {
		names = append(names[:4:4], fmt.Sprintf("%d more", len(names)-4))
	}
	files := strings.Join(names, ", ")
	for _, c := range w.spec.Checks {
		_, why, err := w.row(ctx, c, before)
		if err != nil {
			return "The change edits or adds " + files + ", and there was no time to run the checks without that (" + err.Error() + ")."
		}
		if why != "" {
			return "Check " + c.ID + " passes only because the change also edits or adds " + files + ". With those as they were before, it fails (" + why + ")."
		}
	}
	return ""
}

func (w *worker) gitAll(ctx context.Context, cmds ...[]string) error {
	for _, args := range cmds {
		if _, err := w.git(ctx, nil, args...); err != nil {
			return err
		}
	}
	return nil
}

// row runs one check in a checkout, HOME, TMPDIR and GOCACHE of its own, so that nothing it does can change
// what a later row sees. arrange, if any, changes the checkout first. why is empty for a pass.
func (w *worker) row(ctx context.Context, c api.Check, arrange func() error) (row api.RowResult, why string, err error) {
	row = api.RowResult{ID: c.ID, Command: c.Command, ExitCode: -1, OutputSHA: sha(nil)}
	if why := commandRefused(c.Command); why != "" {
		return row, "not run: " + why, nil
	}
	if strings.HasPrefix(c.Class, "check:cluster") {
		return row, "not run: it needs a live cluster", nil
	}
	if err := w.freshRow(ctx); err != nil {
		if ctx.Err() != nil || !w.ran {
			return row, "", err
		}
		return row, "not run: no clean checkout after an earlier row: " + err.Error(), nil
	}
	w.ran = true
	if arrange != nil {
		if err := arrange(); err != nil {
			return row, "", err
		}
	}
	// The same shell the rows have been run with so far.
	res, err := w.procs.run(ctx, command{dir: w.repo, env: w.childEnv(), timeout: w.cfg.RowTimeout,
		argv: []string{"bash", "-o", "pipefail", "-c", c.Command}})
	if err != nil {
		return row, "", err
	}
	row.ExitCode, row.OutputSHA = res.exit, res.sha
	row.Output = lastBytes(redact(res.output), rowOutput)
	switch {
	case res.timedOut:
		row.ExitCode = -1
		return row, fmt.Sprintf("no verdict: timed out after %s", w.cfg.RowTimeout), nil
	case res.exit == 127:
		return row, "no verdict: command not found (exit 127)", nil
	case res.exit == 126:
		return row, "no verdict: command is not executable (exit 126)", nil
	}
	return row, parseExpect(c.Expect).judge(res.exit, res.output, res.complete), nil
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func lastBytes(b []byte, n int) string {
	return strings.ToValidUTF8(string(b[max(0, len(b)-n):]), "")
}
