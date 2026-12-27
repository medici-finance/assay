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
	"github.com/medici-finance/assay/fleet/internal/brief"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/runner"
)

const rowOutput = 16 << 10

// outcome is what a run says. Only Pass is a pass: a check that could not be run, or whose result says nothing, is Unknown.
type outcome struct {
	result fact.Result
	why    string // for anything but a pass
	absent bool   // Unknown because what it runs is not there, which is what a new test or script looks like without the change
}

func unknown(format string, a ...any) outcome {
	return outcome{result: fact.Unknown, why: "no verdict: " + fmt.Sprintf(format, a...)}
}

func (o outcome) absentHere() outcome { o.absent = true; return o }

// tells: without the change the check does not pass, so with it a pass says something. A run out of time says nothing either way.
func (o outcome) tells() bool { return o.result == fact.Fail || o.absent }

// check runs the frozen checks on the exact commit that would land. No model is involved. A check either
// passed or it did not: one that could not be run, or whose expectation cannot be judged, never passes.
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
		row, o, err := w.row(ctx, c, nil)
		took[c.ID] = time.Since(start)
		if err != nil {
			return nil, err
		}
		if row.Pass, row.Unknown = o.result == fact.Pass, o.result == fact.Unknown; !row.Pass {
			fail(&row, o.why)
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
	noTime := func(err error) string {
		return "The checks pass, but there was no time to run them without the change (" + err.Error() + ")."
	}
	for _, c := range rows {
		_, o, err := w.row(ctx, c, without)
		if err != nil {
			return noTime(err)
		}
		if tells = o.tells(); !tells {
			continue
		}
		// Once is chance: a check with a random result fails here too, now and then.
		if _, o, err = w.row(ctx, c, nil); err != nil {
			return noTime(err)
		}
		if o.result == fact.Pass {
			_, again, err := w.row(ctx, c, without)
			if err != nil {
				return noTime(err)
			}
			if again.tells() {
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
		_, o, err := w.row(ctx, c, before)
		if err != nil {
			return "The change edits or adds " + files + ", and there was no time to run the checks without that (" + err.Error() + ")."
		}
		if o.result != fact.Pass {
			return "Check " + c.ID + " passes only because the change also edits or adds " + files + ". With those as they were before, it does not (" + o.why + ")."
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
// what a later row sees. arrange, if any, changes the checkout first.
func (w *worker) row(ctx context.Context, c api.Check, arrange func() error) (row api.RowResult, o outcome, err error) {
	row = api.RowResult{ID: c.ID, Command: c.Run, ExitCode: -1, OutputSHA: sha(nil)}
	if why := brief.Cannot(c); why != "" { // the controller hands out none of these
		return row, unknown("not run: %s", why), nil
	}
	if err := w.freshRow(ctx); err != nil {
		if ctx.Err() != nil || !w.ran {
			return row, o, err
		}
		return row, unknown("not run: no clean checkout after an earlier row: %s", err), nil
	}
	w.ran = true
	if arrange != nil {
		if err := arrange(); err != nil {
			return row, o, err
		}
	}
	limit := w.cfg.RowTimeout
	if d, err := time.ParseDuration(c.Timeout); err == nil { // it may ask for more time, not for less
		limit = max(limit, d)
	}
	// The same shell that statusgen's runner uses.
	res, err := w.procs.run(ctx, command{dir: w.repo, env: w.childEnv(), timeout: limit, apart: true,
		argv: []string{"bash", "-o", "pipefail", "-c", c.Run}})
	if err != nil {
		return row, o, err
	}
	row.ExitCode, row.OutputSHA = res.exit, res.sha
	row.Output = lastBytes(redact(res.output), rowOutput)
	if res.timedOut {
		row.ExitCode = -1
		return row, unknown("timed out after %s", limit), nil
	}
	return row, judge(c, res, w.repo), nil
}

// judge asks statusgen whether the result is what the check wants. What comes before and after only takes a verdict away: it catches runs
// that measured nothing, by the same rules as statusgen's own runner.
func judge(c api.Check, res ran, dir string) outcome {
	got := runner.Outcome{Exit: res.exit, Stdout: res.stdout, Stderr: res.stderr}
	if missed := runner.ShellMissed(got); missed != "" {
		return unknown("%s", missed).absentHere()
	}
	if !res.complete && slices.ContainsFunc(c.Expect, func(x fact.Expect) bool { return x.Kind != "exit" }) {
		return unknown("its output is too large to judge")
	}
	switch runner.Judge(c, got, dir) {
	case fact.Pass:
		if runner.RanNoTests(c.Run, got) {
			return unknown("no test ran, or the output does not show that one did").absentHere()
		}
		return outcome{result: fact.Pass}
	case fact.Fail:
		return outcome{result: fact.Fail, why: fmt.Sprintf("exit %d, and expected was %s", res.exit, wants(c))}
	}
	return unknown("exit %d and this output answer nothing; expected was %s", res.exit, wants(c))
}

// wants says in words what a pass is.
func wants(c api.Check) string {
	out := []string{"exit 0"}
	if slices.ContainsFunc(c.Expect, func(x fact.Expect) bool { return x.Kind == "exit" && x.Op != "unknown" }) {
		out = nil
	}
	for _, x := range c.Expect {
		if x.Op == "unknown" {
			continue
		}
		if x.Kind == "exit" && cmp.Or(x.Op, "==") == "==" {
			out = append(out, "exit "+x.Value)
			continue
		}
		out = append(out, strings.Join(strings.Fields(fmt.Sprintf("%s %s %s %q", x.Kind, x.Path, cmp.Or(x.Op, "=="), x.Value)), " "))
	}
	return strings.Join(out, " and ")
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func lastBytes(b []byte, n int) string {
	return strings.ToValidUTF8(string(b[max(0, len(b)-n):]), "")
}
