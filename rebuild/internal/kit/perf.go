package kit

import (
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/perfrec"
)

// perf is what the running measurement has counted, and what the command told it.
var perf struct {
	children, childWall, forgeCalls atomic.Int64
	active                          atomic.Bool
	verb                            atomic.Pointer[string]
	consent                         atomic.Pointer[bool]
}

func countChild(began time.Time) {
	perf.children.Add(1)
	perf.childWall.Add(int64(time.Since(began)))
}

// CountForgeCall adds one forge request to the running measurement.
func CountForgeCall() { perf.forgeCalls.Add(1) }

func PerfEnabled() bool {
	if c := perf.consent.Load(); c != nil && perf.active.Load() {
		return *c
	}
	return perfrec.Enabled()
}

// PerfSelectConsent lets a command that reads its own configuration switch the running measurement on or off.
func PerfSelectConsent(enabled bool) {
	if perf.active.Load() {
		perf.consent.Store(&enabled)
	}
}

// PerfCommand names the verb of the running measurement when the arguments alone do not show it.
func PerfCommand(roster []string, selected string) {
	if perf.active.Load() {
		verb := perfrec.Verb(roster, []string{selected})
		perf.verb.Store(&verb)
	}
}

// PerfRun runs a command and, when the operator opted in, appends one performance record for it.
func PerfRun(tool string, verbs, args []string, run func([]string) int) int {
	return PerfRunSelected(tool, verbs, args, perfrec.ResolveContext(perfrec.ContextInput{}), run)
}

// PerfRunSelected is PerfRun under a context the caller resolved.
func PerfRunSelected(tool string, verbs, args []string, ctx perfrec.Context, run func([]string) int) int {
	return PerfRunMeasured(tool, verbs, args, func(a []string, _ *perfrec.Session) (int, perfrec.Context) { return run(a), ctx })
}

// MeasuredRun receives the session (nil when nothing is recorded) and returns the context to record under.
type MeasuredRun func([]string, *perfrec.Session) (int, perfrec.Context)

func PerfRunMeasured(tool string, verbs, args []string, run MeasuredRun, phases ...string) int {
	if !PerfEnabled() {
		code, _ := run(args, nil)
		return code
	}
	return PerfRunMeasuredConfig(tool, verbs, args, run, phases...)
}

// PerfRunMeasuredConfig always measures, because the command may still opt in through PerfSelectConsent.
func PerfRunMeasuredConfig(tool string, verbs, args []string, run MeasuredRun, phases ...string) int {
	for _, c := range []*atomic.Int64{&perf.children, &perf.childWall, &perf.forgeCalls} {
		c.Store(0)
	}
	perf.verb.Store(nil)
	perf.consent.Store(nil)
	perf.active.Store(true)
	defer perf.active.Store(false)
	sess := perfrec.Begin(perfrec.ProcessEntry(), phases)
	code, ctx := run(args, sess)
	if !PerfEnabled() {
		return code
	}
	sess.SelectContext(ctx)
	sess.Add(perfrec.CounterSubprocess, perf.children.Load())
	sess.Add(perfrec.CounterSubprocessMs, time.Duration(perf.childWall.Load()).Milliseconds())
	sess.Add(perfrec.CounterHTTP, perf.forgeCalls.Load())
	verb := perfrec.Verb(verbs, args)
	if v := perf.verb.Load(); v != nil {
		verb = *v
	}
	sha, _ := Version()
	perfAppend(perfrec.WithRelease(sess.Finish(perfTool(tool), verb, perfRole(), code, sha), ReleaseTagOrDev()))
	return code
}

// PerfSteps are the steps of a desk boot, then of a launch, in the order they run. Each gets a record of its own.
var PerfSteps = strings.Fields(`loop-identity worktree-prune worktree-lock roster-set roster-preflight token-mint
	board-fetch worktree-current first-sweep-prereqs binary-pin launch-role-lease launch-storage-admission
	launch-plugin-enable launch-fetch-main launch-worktree launch-preparation launch-scratch-lock-wait
	launch-scratch-admission launch-cache-enrollment launch-child-start launch-first-start launch-all-starts`)

func PerfStep(tool, step string, d time.Duration, exit int) {
	if !PerfEnabled() {
		return
	}
	if !in(step, PerfSteps...) {
		step = perfrec.Other
	}
	sha, _ := Version()
	perfAppend(perfrec.New(perfTool(tool), "step:"+step, perfRole(), d, exit, sha, time.Now()))
}

func perfTool(raw string) string {
	c, _ := canonicalTool(raw)
	return or(c, perfrec.Other)
}

func perfRole() string {
	c, _ := CanonicalLoopName(strings.TrimSpace(os.Getenv(EnvLoop)))
	return or(c, perfrec.RoleNone)
}

// A record that cannot be written never fails the command it measured.
func perfAppend(rec perfrec.Record) {
	if dir, err := StateDir(); err == nil {
		_ = perfrec.Append(dir, rec, time.Now())
	}
}
