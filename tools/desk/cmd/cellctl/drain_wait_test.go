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

// The drain's wait: one timeout over work in flight and handoff records together, with every
// desk waited for at once. Driven on the lifecycle world (lifecycle_test.go) and its fake clock.

// deskWrites is role's desk writing its own handoff record now.
func (w *lcWorld) deskWrites(role string) {
	w.t.Helper()
	p := w.lc.handoffPath(role)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("# Handoff\n\nwritten by "+role+"\n"), 0o600); err != nil {
		w.t.Fatal(err)
	}
	if err := os.Chtimes(p, w.clock, w.clock); err != nil {
		w.t.Fatal(err)
	}
}

func (w *lcWorld) record(role string) string {
	w.t.Helper()
	b, err := os.ReadFile(w.lc.handoffPath(role))
	if err != nil {
		w.t.Fatal(err)
	}
	return string(b)
}

// timedDrain runs the drain and returns how much of the fake clock it used.
func (w *lcWorld) timedDrain(o drainOpts) (drainReport, time.Duration) {
	began := w.clock
	rep := w.verbs().drain(o)
	return rep, w.clock.Sub(began)
}

func detailOf(r cellop.Result) string {
	if r.Detail == nil {
		return ""
	}
	return *r.Detail
}

// regression: drain-silent-desks-together
func TestDrainWaitsForEveryDeskAtOnce(t *testing.T) {
	w := newLCWorld(t)
	for _, role := range knownRoles {
		w.interactiveRole(role, "tmux")
	}
	rep, took := w.timedDrain(drainOpts{Timeout: 2 * time.Minute, HandoffWait: time.Minute})
	if took != time.Minute {
		t.Errorf("%d silent desks took %s, want the one handoff wait of 1m", len(knownRoles), took)
	}
	if rep.Result.Outcome != cellop.OK || len(rep.Confirm) != len(knownRoles) {
		t.Fatalf("drain: %s, %d stops to confirm, want ok and %d", rep.Result.Outcome, len(rep.Confirm), len(knownRoles))
	}
	for i, role := range knownRoles {
		if !strings.Contains(detailOf(rep.Result), role) {
			t.Errorf("the result does not name the silent %s: %q", role, detailOf(rep.Result))
		}
		if !strings.Contains(rep.Confirm[i].Summary, "wrote no handoff record in time") {
			t.Errorf("the operator is not told %s was silent: %s", role, rep.Confirm[i].Summary)
		}
		if !strings.Contains(w.record(role), "written-by: cellctl drain (fallback") {
			t.Errorf("%s has no fallback record", role)
		}
	}
}

// regression: drain-timeout-whole-wait
func TestDrainTimeoutCoversHandoffWait(t *testing.T) {
	t.Run("a handoff wait longer than the timeout", func(t *testing.T) {
		w := newLCWorld(t)
		w.cadenceRole("worker-desk", "tmux")
		rep, took := w.timedDrain(drainOpts{Roles: []string{"worker-desk"}, Timeout: time.Minute, HandoffWait: 10 * time.Minute})
		if took != time.Minute || rep.Result.Outcome != cellop.OK || len(w.stops) != 1 {
			t.Fatalf("took %s, outcome %s, stops %v; want 1m, ok, the one stop", took, rep.Result.Outcome, w.stops)
		}
		if strings.Join(rep.Silent, ",") != "worker-desk" {
			t.Fatalf("silent desks %v", rep.Silent)
		}
	})
	// Work that ends shortly before the timeout, and only by the last measurement.
	for _, ends := range []time.Duration{50 * time.Second, time.Minute} {
		t.Run("work that ends after "+ends.String(), func(t *testing.T) {
			w := newLCWorld(t)
			w.cadenceRole("worker-desk", "tmux")
			w.claim("worker-desk", "example-repo--7")
			began := w.clock
			w.onSleep = func(int) {
				if w.clock.Sub(began) >= ends {
					w.claims = nil
				}
			}
			rep, took := w.timedDrain(drainOpts{Roles: []string{"worker-desk"}, Timeout: time.Minute, HandoffWait: time.Minute})
			if took != time.Minute || rep.Result.Outcome != cellop.OK || strings.Join(rep.Silent, ",") != "worker-desk" {
				t.Fatalf("took %s, outcome %s, silent %v", took, rep.Result.Outcome, rep.Silent)
			}
		})
	}
}

// A silent desk and a busy one: the timeout ends both waits, the busy role stays up, and the
// result names the silent desk too.
// regression: drain-timeout-busy-stays
func TestDrainTimeoutKeepsBusyNamesSilent(t *testing.T) {
	w := newLCWorld(t)
	w.interactiveRole("review-desk", "tmux")
	w.cadenceRole("worker-desk", "tmux")
	w.claim("worker-desk", "example-repo--7")
	rep, took := w.timedDrain(drainOpts{Roles: []string{"review-desk", "worker-desk"}, Timeout: 2 * time.Minute, HandoffWait: time.Minute})
	r := rep.Result
	if took != 2*time.Minute || r.Outcome != cellop.Partial || r.Reason == nil || *r.Reason != cellop.ReasonRoleBusy {
		t.Fatalf("took %s: %+v", took, r)
	}
	if len(w.stops) != 0 || len(w.closes()) != 0 || len(w.claims) != 1 || len(rep.Confirm) != 0 {
		t.Fatalf("the busy role was touched: stops %v closes %v claims %v", w.stops, w.closes(), w.claims)
	}
	if d := detailOf(r); !strings.Contains(d, "with worker-desk in flight") || !strings.Contains(d, "no handoff record in time from review-desk") {
		t.Fatalf("detail %q", d)
	}
}

// A desk that takes work up again while its record is awaited is busy, whatever it wrote: the
// wait never turns an old idle reading into a stop.
// regression: drain-remeasure-after-handoff-wait
func TestDrainDeskBusyAgainStaysUp(t *testing.T) {
	for _, writes := range []bool{true, false} {
		w := newLCWorld(t)
		w.interactiveRole("worker-desk", "tmux")
		w.onSleep = func(n int) {
			if n == 2 {
				w.claim("worker-desk", "example-repo--7")
				if writes {
					w.deskWrites("worker-desk")
				}
			}
		}
		rep, took := w.timedDrain(drainOpts{Roles: []string{"worker-desk"}, Timeout: 3 * time.Minute, HandoffWait: time.Minute})
		if rep.Result.Outcome != cellop.Partial || len(rep.Confirm) != 0 || took != 3*time.Minute {
			t.Fatalf("record written %v: outcome %s after %s, %d stops to confirm", writes, rep.Result.Outcome, took, len(rep.Confirm))
		}
		if !writes && w.lc.HandoffWritten("worker-desk", rep.Since) {
			t.Fatal("a fallback record was written for a role that stays up")
		}
	}
}

// regression: drain-own-record
func TestDrainKeepsDesksOwnRecord(t *testing.T) {
	w := newLCWorld(t)
	w.interactiveRole("worker-desk", "tmux")
	w.interactiveRole("review-desk", "tmux")
	w.onSleep = func(n int) {
		switch n {
		case 1:
			w.deskWrites("worker-desk")
		case 3:
			w.deskWrites("review-desk")
		}
	}
	rep, took := w.timedDrain(drainOpts{Roles: []string{"worker-desk", "review-desk"}, Timeout: 20 * time.Minute, HandoffWait: time.Minute})
	if rep.Result.Outcome != cellop.OK || len(rep.Silent) != 0 || rep.Result.Detail != nil {
		t.Fatalf("drain: %+v, silent %v", rep.Result, rep.Silent)
	}
	if took >= time.Minute {
		t.Fatalf("the wait went on for %s after the last record", took)
	}
	for _, role := range []string{"worker-desk", "review-desk"} {
		if !strings.Contains(w.record(role), "written by "+role) {
			t.Fatalf("%s's own record was replaced:\n%s", role, w.record(role))
		}
	}
	for _, a := range rep.Confirm {
		if strings.Contains(a.Summary, "no handoff record") {
			t.Fatalf("a desk that wrote its record is reported silent: %s", a.Summary)
		}
	}
}

// The plan of a stop that does not wait for idle says which desks a fallback record stands in for.
// regression: drain-now-names-silent
func TestDrainNowNamesSilent(t *testing.T) {
	w := newLCWorld(t)
	w.interactiveRole("worker-desk", "tmux")
	w.interactiveRole("review-desk", "tmux")
	w.onSleep = func(n int) {
		if n == 1 {
			w.deskWrites("worker-desk")
		}
	}
	actions, err := w.verbs().drainNowPlan([]string{"worker-desk", "review-desk", "verify-desk"}, w.clock, time.Minute, "")
	if err != nil || len(actions) != 3 {
		t.Fatalf("plan %+v, %v", actions, err)
	}
	// verify-desk is down, so nobody waited for a record of its.
	for i, silent := range []bool{false, true, false} {
		if got := strings.Contains(actions[i].Summary, "wrote no handoff record in time"); got != silent {
			t.Errorf("%s named silent: %v, want %v: %s", actions[i].ID, got, silent, actions[i].Summary)
		}
	}
}

// A supervised role may end on the drain's own stop while its record is awaited. It was asked for a
// record all the same, so it gets the fallback and is named, unless it wrote its own.
// regression: drain-ended-while-asked
func TestDrainRoleEndsWhileAsked(t *testing.T) {
	for _, writes := range []bool{false, true} {
		w := newLCWorld(t)
		w.cadenceRole("worker-desk", "tmux")
		w.onSleep = func(n int) {
			if n == 1 {
				w.cad["worker-desk"] = cadenceReading{}
				if writes {
					w.deskWrites("worker-desk")
				}
			}
		}
		rep, _ := w.timedDrain(drainOpts{Roles: []string{"worker-desk"}, Timeout: 2 * time.Minute, HandoffWait: time.Minute})
		if rep.Result.Outcome != cellop.OK {
			t.Fatalf("record written %v: drain %+v", writes, rep.Result)
		}
		if named := strings.Contains(detailOf(rep.Result), "worker-desk"); named == writes {
			t.Errorf("record written %v, named silent %v: %q", writes, named, detailOf(rep.Result))
		}
		if fallback := strings.Contains(w.record("worker-desk"), "written-by: cellctl drain (fallback"); fallback == writes {
			t.Errorf("record written %v, fallback %v", writes, fallback)
		}
	}
}

// A record left by an earlier drain is not this drain's.
// regression: drain-old-record
func TestDrainOldRecordIsNotNew(t *testing.T) {
	w := newLCWorld(t)
	w.interactiveRole("worker-desk", "tmux")
	w.deskWrites("worker-desk")
	w.clock = w.clock.Add(time.Hour)
	rep, _ := w.timedDrain(drainOpts{Roles: []string{"worker-desk"}, Timeout: 2 * time.Minute, HandoffWait: time.Minute})
	if strings.Join(rep.Silent, ",") != "worker-desk" || !strings.Contains(w.record("worker-desk"), "written-by: cellctl drain (fallback") {
		t.Fatalf("silent %v, record:\n%s", rep.Silent, w.record("worker-desk"))
	}
}

// Once a role cannot be read, no stop is offered for confirm, also not that of a role read before.
// regression: drain-unreadable-offers-none
func TestDrainUnreadableOffersNoStop(t *testing.T) {
	w := newLCWorld(t)
	w.interactiveRole("worker-desk", "tmux")
	w.interactiveRole("review-desk", "tmux")
	cadence := w.lc.probes.cadence
	w.lc.probes.cadence = func(role string) (cadenceReading, error) {
		if role == "review-desk" {
			return cadenceReading{}, errors.New("unreadable")
		}
		return cadence(role)
	}
	rep, _ := w.timedDrain(drainOpts{Roles: []string{"worker-desk", "review-desk"}, Timeout: time.Minute})
	if rep.Result.Outcome != cellop.CouldNotCheck || len(rep.Confirm) != 0 || len(w.stops) != 0 {
		t.Fatalf("outcome %s, offered %+v, stops %v", rep.Result.Outcome, rep.Confirm, w.stops)
	}
}

// A role that was down from the start was asked for nothing: no record is written for it, and it is
// not named silent.
// regression: drain-down-gets-no-record
func TestDrainDownRoleGetsNoRecord(t *testing.T) {
	w := newLCWorld(t)
	rep, took := w.timedDrain(drainOpts{Roles: []string{"worker-desk"}, Timeout: time.Minute, HandoffWait: time.Minute})
	if rep.Result.Outcome != cellop.OK || len(rep.Silent) != 0 || took != 0 {
		t.Fatalf("outcome %s after %s, silent %v", rep.Result.Outcome, took, rep.Silent)
	}
	if _, err := os.Stat(w.lc.handoffPath("worker-desk")); !os.IsNotExist(err) {
		t.Fatalf("a record was written for a role that was down (%v)", err)
	}
}

// A file system may keep whole seconds, so a record of the second in which the drain began is new.
// regression: drain-same-second-record
func TestDrainSameSecondRecordCounts(t *testing.T) {
	w := newLCWorld(t)
	w.clock = w.clock.Truncate(time.Second)
	w.interactiveRole("worker-desk", "tmux")
	w.deskWrites("worker-desk")
	w.clock = w.clock.Add(900 * time.Millisecond)
	rep, _ := w.timedDrain(drainOpts{Roles: []string{"worker-desk"}, Timeout: time.Minute, HandoffWait: time.Minute})
	if len(rep.Silent) != 0 || !strings.Contains(w.record("worker-desk"), "written by worker-desk") {
		t.Fatalf("silent %v, record:\n%s", rep.Silent, w.record("worker-desk"))
	}
}

// Once a stop has failed, no other stop is offered for confirm.
// regression: drain-failed-stop-offers-none
func TestDrainFailedStopOffersNoStop(t *testing.T) {
	w := newLCWorld(t)
	w.interactiveRole("worker-desk", "tmux")
	w.cadenceRole("review-desk", "tmux")
	w.receipt("review-desk", "tmux", "@99") // a window that is not there
	rep, _ := w.timedDrain(drainOpts{Roles: []string{"worker-desk", "review-desk"}, Timeout: time.Minute})
	if rep.Result.Outcome == cellop.OK || len(rep.Confirm) != 0 {
		t.Fatalf("outcome %s, offered %+v", rep.Result.Outcome, rep.Confirm)
	}
}

// A desk's wait ends when it is over, not at the next poll after it.
// regression: drain-wait-ends-on-time
func TestDrainWaitEndsOnTime(t *testing.T) {
	w := newLCWorld(t)
	w.interactiveRole("worker-desk", "tmux")
	const wait = 105 * time.Second // the poll is every 10s here
	if _, took := w.timedDrain(drainOpts{Roles: []string{"worker-desk"}, Timeout: 20 * time.Minute, HandoffWait: wait}); took != wait {
		t.Fatalf("the drain took %s, want the desk's %s", took, wait)
	}
}

// The result after the operator's confirm still names the desks that wrote no record.
// regression: drain-confirmed-names-silent
func TestDrainConfirmedNamesSilent(t *testing.T) {
	for outcome, named := range map[cellop.Outcome]bool{cellop.OK: true, cellop.Refused: false} {
		w := newLCWorld(t)
		w.interactiveRole("worker-desk", "tmux")
		rep, _ := w.timedDrain(drainOpts{Roles: []string{"worker-desk"}, Timeout: time.Minute, HandoffWait: 10 * time.Second})
		r := cellop.NewResult("drain", w.c.Name, w.clock)
		r.Finish(outcome, "", "", w.clock)
		w.verbs().afterDrainConfirm(rep, &r)
		if got := strings.Contains(detailOf(r), "from worker-desk"); got != named || len(r.Roles) != 1 {
			t.Errorf("%s: detail %q, roles %v; want the silent desk named: %v", outcome, detailOf(r), r.Roles, named)
		}
	}
}

// A caller that drains the same roles again and again, because a desk is still at work, says since
// when; the desk that wrote its record in an earlier one is not waited for again.
func TestDrainCountsARecordOfAnEarlierDrain(t *testing.T) {
	w := newLCWorld(t)
	w.interactiveRole("worker-desk", "tmux")
	since := w.clock
	w.deskWrites("worker-desk")
	w.clock = w.clock.Add(time.Hour)
	rep, took := w.timedDrain(drainOpts{Roles: []string{"worker-desk"}, Since: since, Timeout: 2 * time.Minute, HandoffWait: time.Minute})
	if rep.Result.Outcome != cellop.OK || took != 0 || len(rep.Silent) != 0 || !strings.Contains(w.record("worker-desk"), "written by worker-desk") {
		t.Fatalf("outcome %s after %s, silent %v", rep.Result.Outcome, took, rep.Silent)
	}
}
