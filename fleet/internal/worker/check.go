package worker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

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
	for _, c := range w.spec.Checks { // every frozen row is reported
		row, why, err := w.row(ctx, c)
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
	}
	return res, nil
}

// row runs one check in a checkout, HOME, TMPDIR and GOCACHE of its own, so that nothing it does can change
// what a later row sees. why is empty for a pass.
func (w *worker) row(ctx context.Context, c api.Check) (row api.RowResult, why string, err error) {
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
