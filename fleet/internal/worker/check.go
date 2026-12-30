package worker

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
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
	absent bool   // Unknown because what it runs or looks at is not there, which is what new work looks like without the change
	doubt  string // of a pass: why it may be none
}

const (
	noVerdict = "no verdict: "
	noTestRan = "no test ran"
)

func unknown(format string, a ...any) outcome {
	return outcome{result: fact.Unknown, why: noVerdict + fmt.Sprintf(format, a...)}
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
	if w.spec.Old != nil { // now, while nothing of the change has run
		var err error
		if w.mine, err = w.edits(ctx, w.spec.Old.Parent, w.spec.Subject); err != nil {
			return nil, err
		}
	}
	var failed, doubts []string
	fail := func(row *api.RowResult, why string) {
		failed = append(failed, row.ID+": "+why)
		row.Pass, row.Output = false, row.Output+"\n[fleet: "+why+"]"
	}
	began := time.Now()
	took := map[string]time.Duration{}
	for i, c := range w.spec.Checks { // every frozen row is reported
		start := time.Now()
		w.show.say("check %s (%d of %d): %s", c.ID, i+1, len(w.spec.Checks), c.Run)
		w.aloud = true
		row, o, err := w.row(ctx, c, nil)
		w.aloud = false
		took[c.ID] = time.Since(start)
		if err != nil {
			return nil, err
		}
		if row.Pass, row.Unknown = o.result == fact.Pass, o.result == fact.Unknown; !row.Pass {
			fail(&row, o.why)
			w.show.say("check %s did not pass after %s: %s", c.ID, took[c.ID].Round(time.Second), o.why)
		} else {
			w.show.say("check %s passed after %s", c.ID, took[c.ID].Round(time.Second))
		}
		if o.doubt != "" {
			doubts = append(doubts, "Check "+c.ID+" passes, but "+o.doubt+".")
		}
		res.Rows = append(res.Rows, row)
	}
	if len(failed) > 0 {
		res.Outcome, res.Detail = "wrong", strings.Join(failed, "\n")
	} else if w.spec.Old != nil {
		w.show.say("All passed. Now the checks run against wrong versions of the change, to see what their passes are worth. This can take a while.")
		limit := func() time.Duration { return lookTime(time.Duration(w.spec.LimitSecs)*time.Second, time.Since(began)) }
		look, notes := w.look(ctx, took, limit())
		for _, why := range []string{look, brief.OwnFiles(w.spec.Checks, w.mine.added), w.mine.leavesOut} {
			if why != "" {
				doubts = append([]string{why}, doubts...)
			}
		}
		res.Notes = strings.Join(notes, " ")
		res.Look = strings.Join(doubts[:min(len(doubts), 6)], " ")
		if w.spec.Old.Ask {
			if res.Idle = w.idle(ctx, limit()); len(res.Idle) == len(w.spec.Checks) {
				res.Idle = nil // then Look says so
			}
		}
	}
	return res, ctx.Err()
}

// lookTime is what is left for look. A quarter of the attempt's time is kept for sending the result.
func lookTime(all, spent time.Duration) time.Duration { return all*3/4 - spent }

// look asks what the passes are worth: at least one row must fail without the change, one must fail when the work gives wrong results, and
// every row must pass with the scripts and tests as they were before it. It gives the reason why a person must look, "" when none must, and
// what a reviewer should know. It never makes a pass a failure.
func (w *worker) look(ctx context.Context, took map[string]time.Duration, limit time.Duration) (string, []string) {
	began := time.Now()
	end := began.Add(limit)
	rows := slices.Clone(w.spec.Checks)
	slices.SortStableFunc(rows, func(a, b api.Check) int { return cmp.Compare(took[a.ID], took[b.ID]) }) // the first failure is enough
	first, cancel := w.within(ctx, limit)
	defer cancel()
	if why := w.tells(first, rows, took); why != "" {
		return why, nil
	}
	var spent time.Duration
	for _, t := range took {
		spent += t
	}
	soft := max(plantFloor, plantSoft*spent) - time.Since(began)
	limit = plantTime(spent)
	if w.spec.LimitSecs > 0 {
		limit = min(limit, time.Until(end))
	}
	p := w.plant(ctx, rows, took, limit, soft)
	aside, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	why := w.hidden(aside, rows, took)
	if p.ask != "" {
		why = append([]string{p.ask}, why...)
	}
	if len(why) > 0 {
		return strings.Join(why, " "), p.notes
	}
	last, cancel := w.within(ctx, time.Until(end))
	defer cancel()
	return w.asItWas(last, p.noticed), p.notes
}

func noTime(err error) string {
	return "The checks pass, but there was no time to run them without the change (" + err.Error() + ")."
}

// tells says why the checks do not show that the change did anything.
func (w *worker) tells(ctx context.Context, rows []api.Check, took map[string]time.Duration) string {
	tells := false
	var mute []string // no answer without the change, which shows nothing either way
	for _, c := range rows {
		o, err := w.without(ctx, c)
		if err != nil {
			return noTime(err)
		}
		if tells = o.tells(); !tells {
			if o.result == fact.Unknown {
				mute = append(mute, c.ID+": "+tail(strings.TrimPrefix(o.why, noVerdict), 100))
			}
			continue
		}
		if took[c.ID] > plantSlow {
			break // it is run again anyway, to see what it notices
		}
		// Once is chance: a check with a random result fails here too, now and then.
		if _, o, err = w.row(ctx, c, nil); err != nil {
			return noTime(err)
		}
		if o.result == fact.Pass {
			again, err := w.without(ctx, c)
			if err != nil {
				return noTime(err)
			}
			if again.tells() {
				break
			}
		}
		return "Check " + c.ID + " does not give the same result each time for the same files, so its pass says little."
	}
	if !tells && len(mute) > 0 {
		return "Every check passes without this change too, or gives no answer there (" + strings.Join(mute[:min(len(mute), 4)], "; ") + "), so they do not show that it works."
	}
	if !tells {
		return "Every check passes without this change too, so they do not show that it works."
	}
	return ""
}

// putBack undoes a part of the change: back are files as they were, gone those that were not there.
func (w *worker) putBack(ctx context.Context, back, gone []string) error {
	cmds := [][]string{append([]string{"--literal-pathspecs", "rm", "-rfq", "--ignore-unmatch", "--"}, slices.Concat(back, gone)...)}
	if len(back) > 0 {
		cmds = append(cmds, append([]string{"--literal-pathspecs", "checkout", "-q", w.spec.Old.Parent, "--"}, back...))
	}
	return w.gitAll(ctx, append(cmds, []string{"commit", "-q", "--allow-empty", "--no-verify", "-m", "the change, with a part as it was"})...)
}

// asItWas runs the checks with the old scripts, tests and lists, and says why a person must look when that gives another answer.
//
// If a check has noticed wrong results of the work (noticed, by file), it measures with what the change made of these files, and then less is
// asked about: not a new file, and not a file that is itself such work. A named old test counts against the work only when it finds a wrong
// value, and not when it lacks the new case or cannot be built with the new names.
func (w *worker) asItWas(ctx context.Context, noticed map[string]string) string {
	back, gone := w.spec.Old.Restore, w.spec.Old.Drop
	foreign := brief.Foreign(w.spec.Brief, slices.Concat(back, gone))
	if len(noticed) > 0 {
		gone = nil
		back = slices.DeleteFunc(slices.Clone(back), func(p string) bool {
			return noticed[p] != "" && !brief.LikeTest(p) && !slices.Contains(foreign, p)
		})
		foreign = brief.Foreign(w.spec.Brief, back)
	}
	if len(back)+len(gone) == 0 {
		return ""
	}
	files := short(slices.Concat(back, gone), 4)
	for _, c := range w.spec.Checks {
		row, o, err := w.row(ctx, c, func() error { return w.putBack(ctx, back, gone) })
		if err != nil {
			return "The change edits or adds " + files + ", and there was no time to run the checks without that (" + err.Error() + ")."
		}
		if o.result == fact.Pass || len(foreign) == 0 && (notYet(row, o) || len(noticed) > 0 && lacks(row, o, back)) {
			continue
		}
		return "Check " + c.ID + " passes only because the change also edits or adds " + files + ". With those as they were before, it does not (" + o.why + ")."
	}
	return ""
}

var noTarget = regexp.MustCompile("(?m)^make(?:\\[\\d+\\])?: \\*\\*\\* No rule to make target [`'][^']+'\\.  Stop\\.$")

// notYet: the check fails with the old files because the test that it asks for, or the target of the makefile, is not in them.
func notYet(row api.RowResult, o outcome) bool {
	return o.tells() && (noTarget.MatchString(row.Output) || strings.Contains(o.why, noTestRan))
}

// lacks: the check fails with the old files, but not because they find a wrong value.
func lacks(row api.RowResult, o outcome, old []string) bool {
	tests := !slices.ContainsFunc(old, func(p string) bool { return !brief.IsTest(p) })
	return o.absent || broke(row.Output) || tests && (row.ExitCode == 0 || !asserted.MatchString(row.Output))
}

// without runs a check as things were before the change, and notes what it said.
func (w *worker) without(ctx context.Context, c api.Check) (outcome, error) {
	_, o, err := w.row(ctx, c, func() error { return w.gitAll(ctx, []string{"reset", "-q", "--hard", w.spec.Old.Parent}) })
	if err == nil {
		if w.before == nil {
			w.before = map[string]fact.Result{}
		}
		w.before[c.ID] = o.result
	}
	return o, err
}

// idle names the checks that pass without the change too, for the owner. look stops at the first check that tells something, so the
// others are run here, for as long as there is time. It decides nothing.
func (w *worker) idle(ctx context.Context, limit time.Duration) (ids []string) {
	ctx, cancel := w.within(ctx, limit)
	defer cancel()
	for _, c := range w.spec.Checks {
		if _, done := w.before[c.ID]; !done {
			if _, err := w.without(ctx, c); err != nil {
				break
			}
		}
	}
	for _, c := range w.spec.Checks {
		if w.before[c.ID] == fact.Pass {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

// within gives what is asked beside the checks its time. With none left it is not asked: it must not use up the time of the attempt itself.
func (w *worker) within(ctx context.Context, limit time.Duration) (context.Context, context.CancelFunc) {
	if w.spec.LimitSecs > 0 {
		return context.WithTimeout(ctx, limit)
	}
	return ctx, func() {}
}

func (w *worker) gitAll(ctx context.Context, cmds ...[]string) error {
	for _, args := range cmds {
		if _, err := w.git(ctx, nil, args...); err != nil {
			return err
		}
	}
	return nil
}

// row runs one check in a checkout, HOME, TMPDIR and GOCACHE of its own. What an earlier row left in files, processes, shared memory,
// semaphores and message queues is gone before it starts (freshRow). arrange, if any, changes the checkout first.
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
	if w.rowCap > 0 {
		limit = min(limit, w.rowCap)
	}
	// The same shell that statusgen's runner uses.
	var live io.Writer
	if w.aloud {
		live = &w.show
	}
	res, err := w.procs.run(ctx, command{dir: w.repo, env: w.childEnv(), timeout: limit, apart: true, live: live,
		argv: []string{"bash", "-o", "pipefail", "-c", c.Run}})
	if err != nil {
		return row, o, err
	}
	row.ExitCode, row.OutputSHA = res.exit, res.sha
	row.Output = lastBytes(res.output, rowOutput)
	if res.timedOut {
		row.ExitCode = -1
		return row, unknown("timed out after %s", limit), nil
	}
	if o = judge(c, res, w.repo); o.result == fact.Pass {
		o.doubt = doubt(c, res)
	}
	return row, o, nil
}

// judge asks statusgen whether the result is what the check wants. What comes before and after only takes a verdict away: it catches runs
// that measured nothing, by the same rules as statusgen's own runner.
func judge(c api.Check, res ran, dir string) outcome {
	got := runner.Outcome{Exit: res.exit, Stdout: res.stdout, Stderr: res.stderr}
	if missed := runner.ShellMissed(got); missed != "" {
		o := unknown("%s", missed)
		if noProgram.Match(res.output) || noProgram.Match(res.stderr) { // not this repository's: nothing about the change
			return o
		}
		return o.absentHere()
	}
	if !res.complete && slices.ContainsFunc(c.Expect, func(x fact.Expect) bool { return x.Kind != "exit" }) {
		return unknown("its output is too large to judge")
	}
	switch runner.Judge(c, got, dir) {
	case fact.Pass:
		if runner.RanNoTests(c.Run, got) {
			return unknown(noTestRan + ", or the output does not show that one did").absentHere()
		}
		if res.complete && allSkipped(c.Run, res.output) {
			return unknown("every test was skipped").absentHere()
		}
		if res.complete && endedEarly(c.Run, res.output) {
			return unknown("its output does not end as that of a test run, so it does not show that a test ran").absentHere()
		}
		if x := noNumber(c, res); x != "" {
			return unknown("%s", x).absentHere()
		}
		return outcome{result: fact.Pass}
	case fact.Fail:
		return outcome{result: fact.Fail, why: fmt.Sprintf("exit %d, and expected was %s", res.exit, wants(c))}
	}
	o := unknown("exit %d and this output answer nothing; expected was %s", res.exit, wants(c))
	if saysUnknown(c, res.exit) || tooMuch(c, dir) {
		return o
	}
	return o.absentHere() // a matcher found nothing to compare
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
