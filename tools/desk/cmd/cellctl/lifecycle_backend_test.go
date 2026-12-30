//go:build darwin || linux

package main

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellop"
)

// Pin the production seam as well as exercising both commands below.
var _ func(*Cell) lifecycle = (*Cell).lifecycle

// memoryRole is a single role with no Cell, process table or filesystem.
// Any unexpected transition (including a blanket resume) fails the test.
type memoryRole struct {
	clock   time.Time
	owner   string
	blocked bool
	written bool // the desk's own handoff record
	events  []string
}

func (m *memoryRole) PauseAs(_ []string, owner string) ([]string, error) {
	m.events = append(m.events, "pause")
	m.owner = owner
	return nil, nil
}
func (m *memoryRole) ReleaseStopped(roles []string) error {
	if m.owner != "" || !slices.Equal(roles, []string{"worker-desk"}) {
		panic("wrong drain release")
	}
	m.events = append(m.events, "release stopped")
	return nil
}
func (m *memoryRole) ReleaseOwned(roles []string, owner string) ([]string, error) {
	if owner == "" || owner != m.owner || !slices.Equal(roles, []string{"worker-desk"}) {
		panic("wrong cycle release")
	}
	m.events = append(m.events, "release owned")
	return nil, nil
}
func (m *memoryRole) cycleBlockingStop(role, owner string) (string, string, string, error) {
	m.events = append(m.events, "check restart")
	if m.blocked {
		return "", "", "", errors.New("restart state unknown")
	}
	return "", "", "", nil
}
func (m *memoryRole) Active(string) (bool, error) { return true, nil }
func (m *memoryRole) Idle(role string) idleReading {
	m.events = append(m.events, "idle")
	return idleReading{Role: role, Mode: "cadence"}
}
func (m *memoryRole) Handoff(string, time.Time, time.Duration, []roleClaim, bool) (string, bool, error) {
	m.events = append(m.events, "handoff")
	return "memory", m.written, nil
}
func (m *memoryRole) HandoffWritten(string, time.Time) bool { return m.written }
func (m *memoryRole) Stop(role string, confirmed, force bool) (string, error) {
	if confirmed || force || role != "worker-desk" {
		panic("unexpected stop")
	}
	m.events = append(m.events, "stop")
	return "stopped", nil
}
func (m *memoryRole) Restart(string) error {
	m.events = append(m.events, "restart")
	return nil
}
func (m *memoryRole) Heartbeat(string) (time.Time, error) {
	m.events = append(m.events, "heartbeat")
	return m.clock, nil
}
func (*memoryRole) Claims() ([]roleClaim, error)        { return nil, errors.New("claims unavailable") }
func (*memoryRole) Pause([]string) ([]string, error)    { panic("unexpected pause") }
func (*memoryRole) Paused(string) (bool, error)         { panic("unexpected pause check") }
func (*memoryRole) Resume() ([]string, []string, error) { panic("unexpected resume") }
func (*memoryRole) ForeignStop(string) (string, error)  { panic("unexpected foreign stop") }
func (*memoryRole) LiftForeign(string) error            { panic("unexpected foreign lift") }

// regression: #10161
func TestLifecycleBackendReplacement(t *testing.T) {
	m := &memoryRole{clock: time.Unix(1700000000, 0)}
	// The one wait is the drain's, for the desk's record; it ends once the backend has one.
	sleep := func(d time.Duration) {
		if m.written {
			t.Fatal("unexpected wait")
		}
		m.events = append(m.events, "wait")
		m.clock, m.written = m.clock.Add(d), true
	}
	verbs := lifecycleVerbs{lifecycle: m, cell: "sample", now: func() time.Time { return m.clock }, sleep: sleep}
	roles := []string{"worker-desk"}
	r := verbs.drain(drainOpts{Roles: roles, Timeout: time.Minute, HandoffWait: 30 * time.Second})
	if r.Result.Outcome != cellop.OK || len(r.Silent) != 0 || !slices.Equal(m.events, []string{"pause", "idle", "wait", "idle", "handoff", "stop", "release stopped"}) {
		t.Fatalf("drain: %v, events %v", r.Result, m.events)
	}
	m.events = nil
	if _, err := verbs.drainNowPlan(roles, m.clock, time.Second, ""); err == nil || !slices.Equal(m.events, []string{"pause"}) {
		t.Fatalf("unreadable claims: %v, events %v", err, m.events)
	}
	// Use the production restart and heartbeat wiring. Fake only the operator
	// conversation and the plugin sync, which sit outside the lifecycle.
	ops := (&Cell{Name: "sample"}).liveCycleOps(nil, verbs)
	ops.admit = func([]cellop.Action) cellop.Result {
		m.events = append(m.events, "admit")
		return cellop.Result{Outcome: cellop.OK}
	}
	ops.sync = func(string) syncReport { return syncReport{Outcome: syncOK} }
	want := []string{"admit", "pause", "idle", "handoff", "stop", "release owned", "check restart"}
	for _, blocked := range []bool{true, false} {
		m.events = nil
		m.blocked = blocked
		outcome := cellop.Partial
		if !blocked {
			outcome = cellop.OK
			want = append(want, "restart", "heartbeat")
		}
		result := verbs.cycle(cycleOptsFor(roles...), ops)
		if result.Outcome != outcome || !slices.Equal(m.events, want) {
			t.Fatalf("cycle, blocked=%v: %v, events %v, want %v", blocked, result, m.events, want)
		}
	}
}
