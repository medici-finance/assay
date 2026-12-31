//go:build darwin || linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellop"
)

// The cycle rows (assay#3859), driven in process on the lifecycle world (lifecycle_test.go) with
// the sync, restart, heartbeat and confirm effects faked.

type cycleFakes struct {
	w         *lcWorld
	restarts  []string
	restartAt []time.Time
	syncs     []string
	sync      map[string]syncReport
	staleBeat bool
	confirms  int
	// admits counts the cycle's own typed confirm; admitted is the plan it was shown, seenStops
	// and seenPaused what had already changed when it was asked, and refuse makes it decline.
	admits     int
	admitted   []cellop.Action
	seenStops  int
	seenPaused []string
	refuse     bool
}

func newCycleFakes(w *lcWorld) *cycleFakes {
	return &cycleFakes{w: w, sync: map[string]syncReport{}}
}

func (f *cycleFakes) ops() cycleOps {
	return cycleOps{
		admit: func(actions []cellop.Action) cellop.Result {
			f.admits++
			f.admitted = append(f.admitted, actions...)
			f.seenStops = len(f.w.stops)
			for _, role := range knownRoles {
				if p, _ := f.w.lc.Paused(role); p {
					f.seenPaused = append(f.seenPaused, role)
				}
			}
			r := cellop.NewResult("cycle", f.w.c.Name, f.w.clock)
			if f.refuse {
				r.Finish(cellop.Refused, cellop.ReasonConfirmMismatch, "the operator typed the wrong code", f.w.clock)
				return r
			}
			for _, a := range actions {
				d, err := runCycleAdmit(a)
				if err != nil {
					r.Finish(cellop.Failed, cellop.ReasonActionFailed, err.Error(), f.w.clock)
					return r
				}
				r.Actions = append(r.Actions, actionResult(f.w.c.Name, a.ID, cellop.ActionOK, d))
			}
			r.Finish(cellop.OK, "", "", f.w.clock)
			return r
		},
		confirm: func(actions []cellop.Action) cellop.Result {
			f.confirms++
			r := cellop.NewResult("cycle", f.w.c.Name, f.w.clock)
			for _, a := range actions {
				d, err := f.w.verbs().runAction(a)
				if err != nil {
					r.Actions = append(r.Actions, actionResult(f.w.c.Name, a.ID, cellop.ActionFailed, err.Error()))
					r.Finish(cellop.Failed, cellop.ReasonActionFailed, err.Error(), f.w.clock)
					return r
				}
				r.Actions = append(r.Actions, actionResult(f.w.c.Name, a.ID, cellop.ActionOK, d))
			}
			r.Finish(cellop.OK, "", "", f.w.clock)
			return r
		},
		sync: func(role string) syncReport {
			f.syncs = append(f.syncs, role)
			if s, ok := f.sync[role]; ok {
				return s
			}
			return syncReport{Harness: "claude", Pin: "1.0.45", Old: "1.0.30", New: "1.0.45", Outcome: syncOK, Detail: "moved"}
		},
		restart: func(role string) error {
			f.restarts = append(f.restarts, role)
			f.restartAt = append(f.restartAt, f.w.clock)
			return nil
		},
		heartbeat: func(role string) (time.Time, error) {
			if f.staleBeat {
				return f.w.clock.Add(-time.Hour), nil
			}
			return f.w.clock.Add(time.Second), nil
		},
	}
}

func cycleOptsFor(roles ...string) cycleOpts {
	return cycleOpts{Roles: roles, DrainTimeout: time.Minute, HandoffWait: 0, HeartbeatWait: 30 * time.Second}
}

func reportLine(t *testing.T, r cellop.Result, role string) string {
	t.Helper()
	for _, a := range r.Actions {
		if a.ID == "report:"+role && a.Detail != nil {
			return *a.Detail
		}
	}
	t.Fatalf("no report line for %s: %+v", role, r.Actions)
	return ""
}

// regression: cycle-waits-claim
func TestCycleWaitsForClaim(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	w.claim("worker-desk", "example--brief-1")
	w.onSleep = func(n int) {
		if n == 2 {
			w.claims = nil
		}
	}
	f := newCycleFakes(w)
	start := w.clock
	r := w.verbs().cycle(cycleOptsFor("worker-desk"), f.ops())
	if r.Outcome != cellop.OK {
		t.Fatalf("outcome %s: %v", r.Outcome, deref(r.Detail))
	}
	if len(w.sleeps) < 2 || len(f.restarts) != 1 {
		t.Fatalf("the cycle did not wait for the claim: sleeps=%v restarts=%v", w.sleeps, f.restarts)
	}
	if len(w.stopAt) != 1 || f.restartAt[0].Before(w.stopAt[0]) || !w.stopAt[0].After(start) {
		t.Fatalf("stopped before the claim was released: stops at %v", w.stopAt)
	}
	line := reportLine(t, r, "worker-desk")
	for _, want := range []string{"drained", "1.0.30 -> 1.0.45", "heartbeat 20"} {
		if !strings.Contains(line, want) {
			t.Errorf("report line %q lacks %q", line, want)
		}
	}
	if p, _ := w.lc.Paused("worker-desk"); p {
		t.Error("the cycle left its own stop behind")
	}
}

// regression: cycle-timeout-no-force
func TestCycleTimeoutLeavesRunning(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	w.claim("worker-desk", "example--brief-2")
	f := newCycleFakes(w)
	r := w.verbs().cycle(cycleOptsFor("worker-desk"), f.ops())
	if r.ExitCode() == 0 || r.Outcome != cellop.Partial {
		t.Fatalf("a drain timeout exited %d (%s)", r.ExitCode(), r.Outcome)
	}
	if r.Detail == nil || !strings.Contains(*r.Detail, "example--brief-2") {
		t.Fatalf("the held claim is not named: %v", r.Detail)
	}
	if len(f.restarts) != 0 || len(f.syncs) != 0 || len(w.stops) != 0 || len(w.closes()) != 0 {
		t.Fatalf("a timed-out role was touched: restarts=%v syncs=%v stops=%v closes=%v", f.restarts, f.syncs, w.stops, w.closes())
	}
	if p, _ := w.lc.Paused("worker-desk"); p {
		t.Error("a timed-out role was left paused, not running")
	}
}

// regression: cycle-force-after-timeout
func TestCycleForceAfterTimeout(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	w.claim("worker-desk", "example--brief-3")
	f := newCycleFakes(w)
	o := cycleOptsFor("worker-desk")
	o.Force = true
	r := w.verbs().cycle(o, f.ops())
	if r.Outcome != cellop.OK || f.confirms != 1 || len(f.restarts) != 1 {
		t.Fatalf("outcome %s confirms=%d restarts=%v", r.Outcome, f.confirms, f.restarts)
	}
	if line := reportLine(t, r, "worker-desk"); !strings.HasPrefix(line, "forced") {
		t.Errorf("report line %q does not say forced", line)
	}
}

// regression: cycle-sync-fail-down
func TestCycleSyncFailLeavesDown(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	w.cadenceRole("review-desk", "tmux")
	w.receipt("review-desk", "tmux", "@9")
	w.procs.kids[92] = []int{harnessPID}
	f := newCycleFakes(w)
	f.sync["worker-desk"] = syncReport{Harness: "claude", Pin: "1.0.45", Old: "1.0.30", New: "1.0.30", Outcome: syncFailed, Detail: "record 1.0.30, pin 1.0.45"}
	r := w.verbs().cycle(cycleOptsFor("worker-desk", "review-desk"), f.ops())
	if r.Outcome != cellop.Partial || len(f.restarts) != 0 {
		t.Fatalf("a failed check restarted: %s %v", r.Outcome, f.restarts)
	}
	if r.Detail == nil || !strings.Contains(*r.Detail, "left down") {
		t.Fatalf("the detail does not say why: %v", r.Detail)
	}
	if len(w.stops) != 1 || w.stops[0] != "worker-desk" {
		t.Fatalf("the cycle went on past the failed role: stops=%v", w.stops)
	}
}

// regression: cycle-unchecked-not-ok
func TestCycleUncheckedNotOK(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	f := newCycleFakes(w)
	f.sync["worker-desk"] = syncReport{Harness: "codex", Outcome: syncCouldNotCheck, Detail: "codex has no placement mode"}
	r := w.verbs().cycle(cycleOptsFor("worker-desk"), f.ops())
	if r.Outcome != cellop.CouldNotCheck || r.ExitCode() == 0 {
		t.Fatalf("an unchecked placement read %s", r.Outcome)
	}
	if len(f.restarts) != 1 {
		t.Fatalf("an unchecked placement was not restarted: %v", f.restarts)
	}
	if line := reportLine(t, r, "worker-desk"); !strings.Contains(line, "could-not-check") {
		t.Errorf("report line %q hides the could-not-check", line)
	}
}

// regression: cycle-heartbeat-fresh
func TestCycleNeedsFreshBeat(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	f := newCycleFakes(w)
	f.staleBeat = true
	r := w.verbs().cycle(cycleOptsFor("worker-desk"), f.ops())
	if r.Outcome == cellop.OK {
		t.Fatal("a stale heartbeat read ok")
	}
	if line := reportLine(t, r, "worker-desk"); !strings.Contains(line, "heartbeat unconfirmed") {
		t.Errorf("report line %q", line)
	}
}

// regression: cycle-skips-down-role
func TestCycleSkipsDownRole(t *testing.T) {
	w := newLCWorld(t)
	f := newCycleFakes(w)
	r := w.verbs().cycle(cycleOptsFor("verify-desk"), f.ops())
	if r.Outcome != cellop.OK || len(f.restarts) != 0 {
		t.Fatalf("a down role was cycled: %s %v", r.Outcome, f.restarts)
	}
}

// regression: cycle-all-at-once
func TestCycleAllAtOnce(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	w.cadenceRole("review-desk", "tmux")
	w.receipt("review-desk", "tmux", "@9")
	w.procs.kids[92] = []int{harnessPID}
	f := newCycleFakes(w)
	var order []string
	w.onStop = func(role string) { order = append(order, "stop:"+role) }
	o := cycleOptsFor("worker-desk", "review-desk")
	o.AllAtOnce = true
	ops := f.ops()
	restart := ops.restart
	ops.restart = func(role string) error { order = append(order, "restart:"+role); return restart(role) }
	if r := w.verbs().cycle(o, ops); r.Outcome != cellop.OK {
		t.Fatalf("outcome %s: %v", r.Outcome, deref(r.Detail))
	}
	want := "stop:worker-desk stop:review-desk restart:worker-desk restart:review-desk"
	if got := strings.Join(order, " "); got != want {
		t.Fatalf("order %q, want %q", got, want)
	}
}

// Under --all-at-once a drain timeout may already have stopped the roles that reached idle. Those
// are reported down with their own stops lifted and `up` named, never "left running".
// regression: cycle-all-at-once-timeout
func TestCycleAllAtOnceTimeoutStopped(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	w.cadenceRole("review-desk", "tmux")
	w.receipt("review-desk", "tmux", "@9")
	w.procs.kids[92] = []int{harnessPID}
	w.claim("review-desk", "example--brief-4")
	f := newCycleFakes(w)
	o := cycleOptsFor("worker-desk", "review-desk")
	o.AllAtOnce = true
	r := w.verbs().cycle(o, f.ops())
	if r.Outcome != cellop.Partial || r.ExitCode() == 0 || len(f.restarts) != 0 {
		t.Fatalf("outcome %s exit %d restarts %v", r.Outcome, r.ExitCode(), f.restarts)
	}
	if len(w.stops) != 1 || w.stops[0] != "worker-desk" {
		t.Fatalf("the fixture did not stop exactly the idle role: stops=%v", w.stops)
	}
	if p, _ := w.lc.Paused("worker-desk"); p {
		t.Error("the stopped role kept the cycle's stop, so a later up meets a paused role")
	}
	if p, _ := w.lc.Paused("review-desk"); p {
		t.Error("the timed-out role was left paused, not running")
	}
	if line := reportLine(t, r, "worker-desk"); !strings.Contains(line, "left down") || strings.Contains(line, "left running") {
		t.Errorf("the stopped role reads %q", line)
	}
	if line := reportLine(t, r, "review-desk"); !strings.Contains(line, "left running") {
		t.Errorf("the timed-out role reads %q", line)
	}
	if !valueIn("cellctl up "+w.c.Name+" --role worker-desk", r.Next) {
		t.Errorf("Next does not bring the stopped role back: %v", r.Next)
	}
	for _, e := range r.Roles {
		if e.Role == "worker-desk" && (e.State == nil || *e.State != string(stateStopped)) {
			t.Errorf("the stopped role's entry reads %v", deref(e.State))
		}
	}
}

// A pause the operator set before the cycle is not the cycle's to lift on a timeout.
// regression: cycle-timeout-keeps-operator-pause
func TestCycleTimeoutKeepsOperatorPause(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	w.claim("worker-desk", "example--brief-5")
	if _, err := w.lc.Pause([]string{"worker-desk"}); err != nil {
		t.Fatal(err)
	}
	f := newCycleFakes(w)
	r := w.verbs().cycle(cycleOptsFor("worker-desk"), f.ops())
	if r.Outcome != cellop.Partial {
		t.Fatalf("outcome %s", r.Outcome)
	}
	if p, _ := w.lc.Paused("worker-desk"); !p {
		t.Error("the timeout lifted the operator's own earlier pause")
	}
}

// A pause the operator sets while the cycle waits is not the cycle's either, even though the flag
// path is the one the cycle paused: the operator lifted the cycle's stop and paused the role again.
// Only a flag recorded with the cycle's own invocation id is lifted.
// regression: cycle-keeps-pause-set-during-drain
func TestCycleKeepsPauseSetDuringDrain(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	w.claim("worker-desk", "example--brief-6")
	w.onSleep = func(n int) {
		if n != 1 {
			return
		}
		if _, _, err := w.lc.Resume(); err != nil {
			t.Fatal(err)
		}
		if _, err := w.lc.Pause([]string{"worker-desk"}); err != nil {
			t.Fatal(err)
		}
	}
	f := newCycleFakes(w)
	r := w.verbs().cycle(cycleOptsFor("worker-desk"), f.ops())
	if r.Outcome != cellop.Partial {
		t.Fatalf("outcome %s", r.Outcome)
	}
	if p, _ := w.lc.Paused("worker-desk"); !p {
		t.Error("the timeout lifted a pause the operator set while the cycle waited")
	}
}

// A pause the operator set before the cycle is kept, and a paused role cannot confirm a heartbeat
// (the cadence guard stops its supervisor before the first one is written), so the cycle syncs it,
// leaves it down, and says how to bring it back.
// regression: cycle-success-keeps-operator-pause
func TestCyclePausedRoleStaysDown(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	if _, err := w.lc.Pause([]string{"worker-desk"}); err != nil {
		t.Fatal(err)
	}
	f := newCycleFakes(w)
	r := w.verbs().cycle(cycleOptsFor("worker-desk"), f.ops())
	if r.Outcome != cellop.Partial || len(f.restarts) != 0 || len(f.syncs) != 1 {
		t.Fatalf("outcome %s restarts %v syncs %v: %v", r.Outcome, f.restarts, f.syncs, deref(r.Detail))
	}
	if p, _ := w.lc.Paused("worker-desk"); !p {
		t.Error("a completed cycle lifted the operator's own earlier pause")
	}
	if line := reportLine(t, r, "worker-desk"); !strings.Contains(line, "left down") || !strings.Contains(line, "paused") {
		t.Errorf("the paused role reads %q", line)
	}
	for _, want := range []string{"cellctl resume " + w.c.Name, "cellctl up " + w.c.Name + " --role worker-desk"} {
		if !valueIn(want, r.Next) {
			t.Errorf("Next lacks %q: %v", want, r.Next)
		}
	}
}

// Under --all-at-once --force-after-timeout a forced confirm may apply only in part: a role whose
// stop-now applied is down, and is reported so with `up` in Next, never "left running".
// regression: cycle-force-partial-confirm
func TestCycleForcePartialConfirm(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	w.cadenceRole("review-desk", "tmux")
	w.receipt("review-desk", "tmux", "@9")
	w.procs.kids[92] = []int{harnessPID}
	w.claim("worker-desk", "example--brief-7")
	w.claim("review-desk", "example--brief-8")
	f := newCycleFakes(w)
	ops := f.ops()
	full := ops.confirm
	ops.confirm = func(actions []cellop.Action) cellop.Result {
		var head []cellop.Action
		for _, a := range actions {
			if a.ID == "stop-now:review-desk" {
				break
			}
			head = append(head, a)
		}
		r := full(head)
		r.Actions = append(r.Actions, actionResult(w.c.Name, "stop-now:review-desk", cellop.ActionFailed, "the close was refused"))
		r.Finish(cellop.Failed, cellop.ReasonActionFailed, "the close was refused", w.clock)
		return r
	}
	o := cycleOptsFor("worker-desk", "review-desk")
	o.AllAtOnce, o.Force = true, true
	r := w.verbs().cycle(o, ops)
	if r.Outcome == cellop.OK || len(f.restarts) != 0 {
		t.Fatalf("outcome %s restarts %v", r.Outcome, f.restarts)
	}
	if line := reportLine(t, r, "worker-desk"); !strings.Contains(line, "left down") || strings.Contains(line, "left running") {
		t.Errorf("the stopped role reads %q", line)
	}
	if line := reportLine(t, r, "review-desk"); !strings.Contains(line, "left running") {
		t.Errorf("the role whose stop failed reads %q", line)
	}
	if !valueIn("cellctl up "+w.c.Name+" --role worker-desk", r.Next) {
		t.Errorf("Next does not bring the stopped role back: %v", r.Next)
	}
	if p, _ := w.lc.Paused("worker-desk"); p {
		t.Error("the stopped role kept the cycle's stop")
	}
}

// A checkpoint dated in the future is not a fresh heartbeat: freshness is bounded above as well.
// regression: cycle-heartbeat-upper-bound
func TestCycleFutureBeatNotFresh(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	f := newCycleFakes(w)
	ops := f.ops()
	ops.heartbeat = func(string) (time.Time, error) { return w.clock.Add(24 * time.Hour), nil }
	r := w.verbs().cycle(cycleOptsFor("worker-desk"), ops)
	if r.Outcome != cellop.Partial {
		t.Fatalf("a future-dated checkpoint read as fresh: outcome %s", r.Outcome)
	}
}

// A declined confirm stops nothing, so the role keeps running: the cycle's own stop is lifted, not
// left behind with nothing in Next to undo it.
// regression: cycle-declined-confirm-lifts
func TestCycleDeclinedConfirmLifts(t *testing.T) {
	w := newLCWorld(t)
	w.interactiveRole("worker-desk", "tmux")
	f := newCycleFakes(w)
	ops := f.ops()
	ops.confirm = func([]cellop.Action) cellop.Result {
		f.confirms++
		r := cellop.NewResult("cycle", w.c.Name, w.clock)
		r.Finish(cellop.Refused, cellop.ReasonConfirmMismatch, "the operator declined", w.clock)
		return r
	}
	r := w.verbs().cycle(cycleOptsFor("worker-desk"), ops)
	if f.confirms != 1 || r.Outcome == cellop.OK || len(f.restarts) != 0 || len(w.stops) != 0 {
		t.Fatalf("confirms=%d outcome %s restarts %v stops %v", f.confirms, r.Outcome, f.restarts, w.stops)
	}
	if p, _ := w.lc.Paused("worker-desk"); p {
		t.Error("a declined confirm left the cycle's own stop on a running role")
	}
	if line := reportLine(t, r, "worker-desk"); !strings.Contains(line, "left running") || strings.Contains(line, "paused") {
		t.Errorf("the declined role reads %q", line)
	}
}

// The pin is read from a worktree the role's session can write and goes into a shell remedy, so
// only a strict release version passes.
// regression: cycle-pin-strict
func TestMarketplacePinStrict(t *testing.T) {
	for _, ref := range []string{"1.0.45; touch x", "1.0.45 && id", "$(id)", "1.0", "1.0.45-rc1", "01.0.45", "main"} {
		if pin, err := marketplacePin(pinnedWorktree(t, ref)); err == nil {
			t.Errorf("pin %q accepted as %q", ref, pin)
		}
	}
	for ref, want := range map[string]string{"v1.0.45": "1.0.45", "0.13.0": "0.13.0"} {
		if pin, err := marketplacePin(pinnedWorktree(t, ref)); err != nil || pin != want {
			t.Errorf("pin %q read %q, %v", ref, pin, err)
		}
	}
	s := claudeSync(pinnedWorktree(t, "1.0.45`id`"), pluginCLI{list: func() ([]byte, error) { return nil, errors.New("not reached") }})
	if s.Outcome != syncCouldNotCheck || strings.Contains(s.Detail, "remedy") {
		t.Errorf("an invalid pin reached the sync: %+v", s)
	}
}

// --- the claude and cursor syncs ---------------------------------------------------------------

func pinnedWorktree(t *testing.T, ref string) string {
	t.Helper()
	wt := t.TempDir()
	if err := os.MkdirAll(filepath.Join(wt, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"extraKnownMarketplaces":{"assay":{"source":{"source":"github","repo":"example-org/example-repo","ref":"` + ref + `"}}}}`
	if err := os.WriteFile(filepath.Join(wt, ".claude", "settings.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return wt
}

func pluginList(wt, version string) []byte {
	return []byte(`[{"id":"assay@assay","version":"9.9.9","scope":"project","projectPath":"/elsewhere"},` +
		`{"id":"assay@assay","version":"` + version + `","scope":"project","projectPath":"` + wt + `"}]`)
}

// regression: cycle-claude-sync
func TestClaudeSyncToPin(t *testing.T) {
	wt := pinnedWorktree(t, "v1.0.45")
	settings := filepath.Join(wt, ".claude", "settings.json")
	before, _ := os.ReadFile(settings)
	rec := "1.0.30"
	updates := 0
	cli := pluginCLI{
		list: func() ([]byte, error) { return pluginList(wt, rec), nil },
		update: func() error {
			updates++
			rec = "1.0.45"
			return os.WriteFile(settings, []byte(`{"rewritten":true}`), 0o644)
		},
	}
	s := claudeSync(wt, cli)
	if s.Outcome != syncOK || s.Old != "1.0.30" || s.New != "1.0.45" || updates != 1 {
		t.Fatalf("sync %+v updates=%d", s, updates)
	}
	if after, _ := os.ReadFile(settings); string(after) != string(before) {
		t.Fatalf("the settings were not restored: %s", after)
	}
	if s := claudeSync(wt, cli); s.Outcome != syncOK || updates != 1 {
		t.Fatalf("a current record was updated again: %+v", s)
	}
}

// regression: cycle-claude-stale
func TestClaudeSyncStaysStale(t *testing.T) {
	wt := pinnedWorktree(t, "v1.0.45")
	cli := pluginCLI{
		list:   func() ([]byte, error) { return pluginList(wt, "1.0.30"), nil },
		update: func() error { return nil },
	}
	s := claudeSync(wt, cli)
	if s.Outcome != syncFailed || !strings.Contains(s.Detail, "uninstall") {
		t.Fatalf("a record still behind the pin: %+v", s)
	}
	cli.list = func() ([]byte, error) { return nil, errors.New("exit status 1") }
	if s := claudeSync(wt, cli); s.Outcome != syncCouldNotCheck {
		t.Fatalf("an unreadable record read %s", s.Outcome)
	}
	bare := pinnedWorktree(t, "")
	cli.list = func() ([]byte, error) { return pluginList(bare, "1.0.30"), nil }
	if s := claudeSync(bare, cli); s.Outcome != syncCouldNotCheck {
		t.Fatalf("an unreadable pin read %s", s.Outcome)
	}
}

// regression: cycle-cursor-sync
func TestCursorSyncChecks(t *testing.T) {
	var calls []string
	codes := []int{1, 0, 0}
	run := func(_, pin string, check bool) (int, string) {
		calls = append(calls, map[bool]string{true: "check", false: "place"}[check])
		c := codes[0]
		codes = codes[1:]
		return c, "out"
	}
	if s := cursorSync("/wt", "1.0.45", run); s.Outcome != syncOK || strings.Join(calls, " ") != "check place check" {
		t.Fatalf("drift then place: %+v %v", s, calls)
	}
	codes = []int{2}
	if s := cursorSync("/wt", "1.0.45", run); s.Outcome != syncCouldNotCheck {
		t.Fatalf("an unrunnable check read %s", s.Outcome)
	}
	codes = []int{1, 0, 1}
	if s := cursorSync("/wt", "1.0.45", run); s.Outcome != syncFailed {
		t.Fatalf("drift after placing read %s", s.Outcome)
	}
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// The restore keeps the settings file's own mode even when the update replaced the file.
// regression: cycle-settings-mode
func TestClaudeSyncRestoresMode(t *testing.T) {
	wt := pinnedWorktree(t, "v1.0.45")
	settings := filepath.Join(wt, ".claude", "settings.json")
	if err := os.Chmod(settings, 0o600); err != nil {
		t.Fatal(err)
	}
	rec := "1.0.30"
	cli := pluginCLI{
		list: func() ([]byte, error) { return pluginList(wt, rec), nil },
		update: func() error {
			rec = "1.0.45"
			if err := os.Remove(settings); err != nil {
				return err
			}
			return os.WriteFile(settings, []byte(`{"rewritten":true}`), 0o644)
		},
	}
	if s := claudeSync(wt, cli); s.Outcome != syncOK {
		t.Fatalf("sync %+v", s)
	}
	fi, err := os.Stat(settings)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the restored settings mode is %v (%v), want 0600", fi.Mode().Perm(), err)
	}
}

// A record AHEAD of the pin fails the check too, and the message does not call it behind.
// regression: cycle-claude-ahead
func TestClaudeSyncAheadOfPin(t *testing.T) {
	wt := pinnedWorktree(t, "v1.0.45")
	cli := pluginCLI{
		list:   func() ([]byte, error) { return pluginList(wt, "1.0.50"), nil },
		update: func() error { return nil },
	}
	s := claudeSync(wt, cli)
	if s.Outcome != syncFailed || !strings.Contains(s.Detail, "differs from the pin") || strings.Contains(s.Detail, "behind") {
		t.Fatalf("a record ahead of the pin: %+v", s)
	}
}

// The drain's own `down` writes the role's cadence STOP with downStopReason, and the launch
// removes it under the role lease. It is not an operator's pause: the role is restarted.
// regression: cycle-down-stop-not-pause
func TestCycleDownStopNotPause(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	w.onStop = func(role string) {
		dir := w.c.cadenceDir(role)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := writeDownStop(dir); err != nil {
			t.Fatal(err)
		}
	}
	f := newCycleFakes(w)
	r := w.verbs().cycle(cycleOptsFor("worker-desk"), f.ops())
	if r.Outcome != cellop.OK || len(f.restarts) != 1 {
		t.Fatalf("the drain's own down STOP read as a pause: outcome %s restarts %v: %v", r.Outcome, f.restarts, deref(r.Detail))
	}
}

// An operator's cadence STOP is not one `resume` lifts: Next names `cadence resume`.
// regression: cycle-cadence-stop-verb
func TestCycleCadenceStopVerb(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	w.onStop = func(role string) {
		dir := w.c.cadenceDir(role)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "STOP"), []byte("operator requested stop\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f := newCycleFakes(w)
	r := w.verbs().cycle(cycleOptsFor("worker-desk"), f.ops())
	if r.Outcome != cellop.Partial || len(f.restarts) != 0 {
		t.Fatalf("an operator cadence STOP was restarted past: outcome %s restarts %v", r.Outcome, f.restarts)
	}
	if want := "cellctl cadence " + w.c.Name + " resume worker-desk"; !valueIn(want, r.Next) {
		t.Errorf("Next lacks %q: %v", want, r.Next)
	}
	if valueIn("cellctl resume "+w.c.Name, r.Next) {
		t.Errorf("Next names resume, which does not clear a cadence STOP: %v", r.Next)
	}
}

// A stop recorded with the cycle's own id is a lift that failed, not an operator's pause.
// regression: cycle-own-stop-unlifted
func TestCycleOwnStopUnlifted(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	if _, err := w.lc.PauseAs([]string{"worker-desk"}, "cycle-test"); err != nil {
		t.Fatal(err)
	}
	flag, why, fix, err := w.lc.cycleBlockingStop("worker-desk", "cycle-test")
	if err != nil || flag == "" {
		t.Fatalf("no stop found: %q %v", flag, err)
	}
	if !strings.Contains(why, "could not lift") || strings.Contains(why, "operator") || fix != "cellctl resume "+w.c.Name {
		t.Errorf("the cycle's own unlifted stop reads %q, fix %q", why, fix)
	}
	if _, why, _, _ := w.lc.cycleBlockingStop("worker-desk", "cycle-other"); !strings.Contains(why, "every pause recorded") {
		t.Errorf("the resume hint does not say it lifts every recorded pause: %q", why)
	}
}

// Under --all-at-once the drain stopped every role, so a role the cycle ends before reaching is
// down: it has a row, and Next brings it back.
// regression: cycle-all-at-once-not-reached
func TestCycleAllAtOnceNotReached(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	w.cadenceRole("review-desk", "tmux")
	w.receipt("review-desk", "tmux", "@9")
	w.procs.kids[92] = []int{harnessPID}
	f := newCycleFakes(w)
	f.sync["worker-desk"] = syncReport{Harness: "claude", Pin: "1.0.45", Old: "1.0.30", New: "1.0.30", Outcome: syncFailed, Detail: "record 1.0.30, pin 1.0.45"}
	o := cycleOptsFor("worker-desk", "review-desk")
	o.AllAtOnce = true
	r := w.verbs().cycle(o, f.ops())
	if r.Outcome != cellop.Partial || len(f.restarts) != 0 || len(w.stops) != 2 {
		t.Fatalf("outcome %s restarts %v stops %v", r.Outcome, f.restarts, w.stops)
	}
	if line := reportLine(t, r, "review-desk"); !strings.Contains(line, "left down") {
		t.Errorf("the role not reached reads %q", line)
	}
	if !valueIn("cellctl up "+w.c.Name+" --role review-desk", r.Next) {
		t.Errorf("Next does not bring the role not reached back: %v", r.Next)
	}
}

// An update that replaces the settings file with the same bytes and a new mode is still restored
// to the original mode.
// regression: cycle-settings-mode-same-bytes
func TestClaudeSyncModeSameBytes(t *testing.T) {
	wt := pinnedWorktree(t, "v1.0.45")
	settings := filepath.Join(wt, ".claude", "settings.json")
	if err := os.Chmod(settings, 0o600); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(settings)
	rec := "1.0.30"
	cli := pluginCLI{
		list: func() ([]byte, error) { return pluginList(wt, rec), nil },
		update: func() error {
			rec = "1.0.45"
			if err := os.Remove(settings); err != nil {
				return err
			}
			return os.WriteFile(settings, before, 0o644)
		},
	}
	if s := claudeSync(wt, cli); s.Outcome != syncOK {
		t.Fatalf("sync %+v", s)
	}
	if fi, err := os.Stat(settings); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the settings mode after a same-bytes replace is %v (%v), want 0600", fi.Mode().Perm(), err)
	}
}

// The cycle takes its typed confirm before it changes anything, on every path: one role, a role
// that is down, an interactive role, --all-at-once, --force-after-timeout.
// regression: #6607
func TestCycleConfirmsFirst(t *testing.T) {
	cases := map[string]func(w *lcWorld, o *cycleOpts){
		"running": func(w *lcWorld, o *cycleOpts) { w.cadenceRole("worker-desk", "tmux") },
		"down":    func(w *lcWorld, o *cycleOpts) {},
		"interactive": func(w *lcWorld, o *cycleOpts) {
			w.interactiveRole("worker-desk", "tmux")
		},
		"all-at-once": func(w *lcWorld, o *cycleOpts) {
			w.cadenceRole("worker-desk", "tmux")
			w.cadenceRole("review-desk", "tmux")
			o.Roles = append(o.Roles, "review-desk")
			o.AllAtOnce = true
		},
		"force": func(w *lcWorld, o *cycleOpts) {
			w.cadenceRole("worker-desk", "tmux")
			w.claim("worker-desk", "example--brief-3")
			o.Force = true
		},
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			w := newLCWorld(t)
			o := cycleOptsFor("worker-desk")
			set(w, &o)
			f := newCycleFakes(w)
			w.verbs().cycle(o, f.ops())
			if f.admits != 1 {
				t.Fatalf("the cycle asked for its confirm %d times, want 1", f.admits)
			}
			if f.seenStops != 0 || len(f.seenPaused) != 0 {
				t.Fatalf("the confirm came after the cycle acted: stops=%d paused=%v", f.seenStops, f.seenPaused)
			}
			if len(f.admitted) != len(o.Roles) {
				t.Fatalf("the plan shown names %d actions for %d roles: %+v", len(f.admitted), len(o.Roles), f.admitted)
			}
			for i, a := range f.admitted {
				if a.ID != "cycle:"+o.Roles[i] || a.Summary == "" || len(a.Preconditions) != 1 {
					t.Errorf("plan action %d is %+v", i, a)
				}
			}
		})
	}
}

// A wrong or absent confirm ends the cycle with nothing paused, drained, stopped or restarted.
// regression: #6607
func TestCycleDeclineDrainsNone(t *testing.T) {
	for _, allAtOnce := range []bool{false, true} {
		w := newLCWorld(t)
		w.cadenceRole("worker-desk", "tmux")
		w.interactiveRole("review-desk", "tmux")
		f := newCycleFakes(w)
		f.refuse = true
		o := cycleOptsFor("worker-desk", "review-desk")
		o.AllAtOnce = allAtOnce
		o.Force = true
		r := w.verbs().cycle(o, f.ops())
		if r.Outcome != cellop.Refused || r.ExitCode() != 5 || r.Reason == nil || *r.Reason != cellop.ReasonConfirmMismatch {
			t.Fatalf("all-at-once=%v: a declined cycle read %s (exit %d)", allAtOnce, r.Outcome, r.ExitCode())
		}
		if f.confirms != 0 || len(w.stops) != 0 || len(f.syncs) != 0 || len(f.restarts) != 0 || len(w.sleeps) != 0 {
			t.Fatalf("all-at-once=%v: a declined cycle acted: confirms=%d stops=%v syncs=%v restarts=%v sleeps=%v",
				allAtOnce, f.confirms, w.stops, f.syncs, f.restarts, w.sleeps)
		}
		for _, role := range []string{"worker-desk", "review-desk"} {
			if p, _ := w.lc.Paused(role); p {
				t.Errorf("all-at-once=%v: a declined cycle paused %s", allAtOnce, role)
			}
		}
		if got := w.stopFiles(); len(got) != 0 {
			t.Errorf("all-at-once=%v: a declined cycle left stop files %v", allAtOnce, got)
		}
	}
}

// A cadence probe the plan cannot read stops the cycle before its confirm: nothing is shown as
// planned that was not measured.
// regression: #6607
func TestCycleUnmeasuredAsksNone(t *testing.T) {
	w := newLCWorld(t)
	w.cadenceRole("worker-desk", "tmux")
	w.lc.probes.cadence = func(role string) (cadenceReading, error) {
		if role == "review-desk" {
			return cadenceReading{}, errors.New("lease unreadable")
		}
		return w.cad[role], nil
	}
	f := newCycleFakes(w)
	r := w.verbs().cycle(cycleOptsFor("worker-desk", "review-desk"), f.ops())
	if r.Outcome != cellop.CouldNotCheck || f.admits != 0 || len(w.stops) != 0 {
		t.Fatalf("outcome %s admits=%d stops=%v", r.Outcome, f.admits, w.stops)
	}
}
