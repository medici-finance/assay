package cellcadence

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var errStop = errors.New("test stopped")

func testConfig() Config {
	return Config{Cell: "sample", Role: "worker-desk", Interval: 5 * time.Millisecond, Budget: time.Second, Heartbeat: 5 * time.Millisecond}
}
func take(t *testing.T, dir string) *Lease {
	t.Helper()
	l, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}
func good() Result {
	return Result{Outcome: "noop", Summary: "tick role=worker-desk outcome=noop swept=1 acted=0 filed=0 duration=1"}
}

// A test that passes never waits this long; the bounds are for what hangs, also on a machine at a third of
// its speed. A wait ends before the run that it looks at is cut off, so that the cut is not taken for
// what the test waits for.
const (
	waitBound = 20 * time.Second
	runBound  = 60 * time.Second
)

func waitState(t *testing.T, dir string, accept func(State) bool) State {
	t.Helper()
	deadline := time.Now().Add(waitBound)
	for time.Now().Before(deadline) {
		s, err := Read(dir)
		if err == nil && accept(s) {
			return s
		}
		time.Sleep(time.Millisecond)
	}
	s, err := Read(dir)
	t.Fatalf("checkpoint wait expired: %#v %v", s, err)
	return State{}
}

func TestSerialCadence(t *testing.T) {
	dir := t.TempDir()
	l := take(t, dir)
	cfg := testConfig()
	var count, active, max atomic.Int32
	var starts, finishes []time.Time
	cfg.Guard = func() error {
		s, err := Read(dir)
		if err == nil && s.Sequence == 3 && !s.Running {
			return errStop
		}
		return nil
	}
	err := l.Run(context.Background(), cfg, func(context.Context) Result {
		n := active.Add(1)
		if n > max.Load() {
			max.Store(n)
		}
		starts = append(starts, time.Now())
		count.Add(1)
		time.Sleep(15 * time.Millisecond)
		finishes = append(finishes, time.Now())
		active.Add(-1)
		return good()
	})
	if !errors.Is(err, errStop) || count.Load() != 3 || max.Load() != 1 {
		t.Fatalf("run=%v count=%d overlap=%d", err, count.Load(), max.Load())
	}
	for i := 1; i < len(starts); i++ {
		if starts[i].Sub(finishes[i-1]) < cfg.Interval {
			t.Fatal("interval measured before prior completion")
		}
	}
	s, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Running || s.Sequence != 3 || s.Outcome != "noop" || !s.NextDue.After(s.LastFinish) {
		t.Fatalf("wrong completion %#v", s)
	}
}

func TestRestartCheckpoint(t *testing.T) {
	dir := t.TempDir()
	l := take(t, dir)
	cfg := testConfig()
	cfg.Interval = time.Hour
	var calls atomic.Int32
	cfg.Guard = func() error {
		if calls.Load() > 0 {
			return errStop
		}
		return nil
	}
	if err := l.Run(context.Background(), cfg, func(context.Context) Result { calls.Add(1); return good() }); !errors.Is(err, errStop) {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	l = take(t, dir)
	cfg.Guard = nil
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	err := l.Run(ctx, cfg, func(context.Context) Result { t.Error("restarted ahead of stored due time"); return good() })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	s, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.NextDue = time.Now().Add(-24 * time.Hour)
	if err = write(dir, s); err != nil {
		t.Fatal(err)
	}
	calls.Store(0)
	cfg.Guard = func() error {
		if calls.Load() > 0 {
			return errStop
		}
		return nil
	}
	if err = l.Run(context.Background(), cfg, func(context.Context) Result { calls.Add(1); return good() }); !errors.Is(err, errStop) {
		t.Fatal(err)
	}
	s, err = Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 || s.Sequence != 2 {
		t.Fatal("restart replayed missed intervals")
	}
}

func TestRoleLeaseExclusion(t *testing.T) {
	dir := t.TempDir()
	l := take(t, dir)
	if other, err := Acquire(dir); !errors.Is(err, ErrBusy) {
		if other != nil {
			other.Close()
		}
		t.Fatalf("duplicate owner: %v", err)
	}
	cfg := testConfig()
	cfg.Interval = time.Hour
	started := make(chan struct{})
	release := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- l.Run(ctx, cfg, func(ctx context.Context) Result {
			close(started)
			<-ctx.Done()
			<-release
			return Result{Err: ctx.Err()}
		})
	}()
	<-started
	if err := l.Close(); err == nil {
		t.Fatal("released active lease")
	}
	cancel()
	if other, err := Acquire(dir); !errors.Is(err, ErrBusy) {
		if other != nil {
			other.Close()
		}
		t.Fatalf("cancellation released before reap: %v", err)
	}
	close(release)
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	_ = take(t, dir)
}

func TestCrashRefusesOverlap(t *testing.T) {
	dir := t.TempDir()
	l := take(t, dir)
	cfg := testConfig()
	cfg.Guard = func() error {
		s, err := Read(dir)
		if err == nil && s.Sequence > 0 && !s.Running {
			return errStop
		}
		return nil
	}
	err := l.Run(context.Background(), cfg, func(context.Context) Result { return Result{Outcome: "noop", Summary: good().Summary, Uncertain: true} })
	if !errors.Is(err, ErrUnfinished) {
		t.Fatal(err)
	}
	s, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Running || s.Outcome != "could-not-check" {
		t.Fatalf("forgot surviving child %#v", s)
	}
	if err = l.Close(); err != nil {
		t.Fatal(err)
	}
	l = take(t, dir)
	err = l.Run(context.Background(), cfg, func(context.Context) Result { t.Error("crash caused overlapping launch"); return good() })
	if !errors.Is(err, ErrUnfinished) {
		t.Fatal(err)
	}
}

func TestHeartbeatAndCancel(t *testing.T) {
	dir := t.TempDir()
	l := take(t, dir)
	cfg := testConfig()
	cfg.Interval = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- l.Run(ctx, cfg, func(ctx context.Context) Result {
			<-ctx.Done()
			time.Sleep(10 * time.Millisecond)
			return Result{Err: ctx.Err()}
		})
	}()
	first := waitState(t, dir, func(s State) bool { return s.Running })
	_ = waitState(t, dir, func(s State) bool { return s.Running && s.Heartbeat.After(first.Heartbeat) })
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	s, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Running || s.Outcome != "could-not-check" {
		t.Fatalf("cancellation healthy %#v", s)
	}
}

// regression: #3194
func TestBudgetAndGuard(t *testing.T) {
	for _, mode := range []string{"budget", "guard"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			l := take(t, dir)
			cfg := testConfig()
			cfg.Interval = time.Hour
			cfg.Budget = 20 * time.Millisecond
			if mode == "guard" {
				cfg.Guard = func() error {
					s, err := Read(dir)
					if err == nil && s.Sequence == 1 && !s.Running {
						return errStop
					}
					return nil
				}
			}
			// Bound a missing guard without racing cancellation against its result.
			ctx, cancel := context.WithTimeout(context.Background(), runBound)
			defer cancel()
			done := make(chan error, 1)
			go func() {
				done <- l.Run(ctx, cfg, func(ctx context.Context) Result { <-ctx.Done(); return Result{Err: ctx.Err()} })
			}()
			s := waitState(t, dir, func(s State) bool { return s.Sequence == 1 && !s.Running })
			if s.Outcome != "could-not-check" {
				t.Fatalf("failed pass healthy %#v", s)
			}
			if mode == "budget" {
				cancel()
			}
			err := <-done
			if mode == "guard" && !errors.Is(err, errStop) {
				t.Fatal(err)
			}
		})
	}
}

// The guard trips only while a pass is running, so only the heartbeat-time
// call inside the running-pass loop can stop the run. The loop-top call always
// sees a checkpoint that is not running and returns nil.
//
// regression: #3383
func TestCadenceHeartbeatGuard(t *testing.T) {
	dir := t.TempDir()
	l := take(t, dir)
	cfg := testConfig()
	cfg.Interval = time.Hour
	cfg.Budget = time.Hour // the budget must not be what ends the pass
	cfg.Guard = func() error {
		if s, err := Read(dir); err == nil && s.Running {
			return errStop
		}
		return nil
	}
	// Bound a missing heartbeat guard; the healthy path returns in a few beats.
	ctx, cancel := context.WithTimeout(context.Background(), runBound)
	defer cancel()
	var launches atomic.Int32
	passErr := make(chan error, 1)
	err := l.Run(ctx, cfg, func(pass context.Context) Result {
		launches.Add(1)
		<-pass.Done()
		passErr <- pass.Err()
		return Result{Err: pass.Err()}
	})
	if !errors.Is(err, errStop) {
		t.Fatalf("heartbeat guard did not stop the run: %v", err)
	}
	if got := <-passErr; !errors.Is(got, context.Canceled) {
		t.Fatalf("pass context was not cancelled by the guard: %v", got)
	}
	if launches.Load() != 1 {
		t.Fatalf("launches=%d", launches.Load())
	}
	s, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Running || s.Sequence != 1 || s.Outcome != "could-not-check" || s.Summary != "" {
		t.Fatalf("guard-stopped pass recorded healthy %#v", s)
	}
}

// The guard trips only while between-pass maintenance is running. The loop-top
// call and the running-pass heartbeat call never see that state, so only the
// heartbeat-time call inside the maintenance wait loop can stop the run.
//
// regression: #3383
func TestCadenceMaintenanceHeartbeatGuard(t *testing.T) {
	dir := t.TempDir()
	l := take(t, dir)
	cfg := testConfig()
	cfg.Interval = time.Hour
	cfg.Budget = time.Hour
	var inMaintenance atomic.Bool
	cfg.Guard = func() error {
		if inMaintenance.Load() {
			return errStop
		}
		return nil
	}
	var entries atomic.Int32
	maintenanceErr := make(chan error, 1)
	cfg.BetweenPasses = func(ctx context.Context) error {
		entries.Add(1)
		inMaintenance.Store(true)
		defer inMaintenance.Store(false)
		<-ctx.Done()
		maintenanceErr <- ctx.Err()
		return ctx.Err()
	}
	// Bound a missing maintenance guard; the healthy path returns in a few beats.
	ctx, cancel := context.WithTimeout(context.Background(), runBound)
	defer cancel()
	var launches atomic.Int32
	err := l.Run(ctx, cfg, func(context.Context) Result { launches.Add(1); return good() })
	if !errors.Is(err, errStop) {
		t.Fatalf("maintenance heartbeat guard did not stop the run: %v", err)
	}
	if got := <-maintenanceErr; !errors.Is(got, context.Canceled) {
		t.Fatalf("maintenance context was not cancelled by the guard: %v", got)
	}
	if launches.Load() != 1 || entries.Load() != 1 {
		t.Fatalf("launches=%d maintenance entries=%d", launches.Load(), entries.Load())
	}
	s, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Running || s.Sequence != 1 || s.Maintenance != "could-not-check" {
		t.Fatalf("guard-stopped maintenance recorded healthy %#v", s)
	}
}

func TestMissingSummaryDegrades(t *testing.T) {
	for _, result := range []Result{{Outcome: "ok"}, {Outcome: "noop", Summary: good().Summary, ExitCode: 1}, {Outcome: "ok", Summary: good().Summary, Err: errors.New("secret-must-not-persist")}} {
		dir := t.TempDir()
		l := take(t, dir)
		cfg := testConfig()
		var count atomic.Int32
		cfg.Guard = func() error {
			s, err := Read(dir)
			if err == nil && s.Sequence > 0 && !s.Running {
				return errStop
			}
			return nil
		}
		if err := l.Run(context.Background(), cfg, func(context.Context) Result { count.Add(1); return result }); !errors.Is(err, errStop) {
			t.Fatal(err)
		}
		s, err := Read(dir)
		if err != nil {
			t.Fatal(err)
		}
		if s.Outcome != "could-not-check" || s.Summary != "" {
			t.Fatalf("false health %#v", s)
		}
		b, _ := os.ReadFile(filepath.Join(dir, "checkpoint.json"))
		if strings.Contains(string(b), "secret-must-not-persist") {
			t.Fatal("raw error persisted")
		}
	}
}

func TestCorruptCheckpointRefused(t *testing.T) {
	dir := t.TempDir()
	l := take(t, dir)
	cfg := testConfig()
	var calls atomic.Int32
	cfg.Guard = func() error {
		if calls.Load() > 0 {
			return errStop
		}
		return nil
	}
	if err := l.Run(context.Background(), cfg, func(context.Context) Result { calls.Add(1); return good() }); !errors.Is(err, errStop) {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "checkpoint.json"))
	if err != nil {
		t.Fatal(err)
	}
	variants := []string{"{}", string(b) + "{}", strings.Replace(string(b), `"running":false`, `"running":true,"running":false`, 1), strings.Replace(string(b), `"running":false`, `"Running":false`, 1), strings.Replace(string(b), `"running":false`, `"running":null`, 1), strings.Replace(string(b), `"cell":"sample"`, `"cell":"foreign"`, 1)}
	cfg.Guard = nil
	for _, raw := range variants {
		if err = os.WriteFile(filepath.Join(dir, "checkpoint.json"), []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		if err = l.Run(context.Background(), cfg, func(context.Context) Result {
			t.Error("launched from corrupt/foreign checkpoint")
			return Result{Uncertain: true}
		}); err == nil {
			t.Fatal("corrupt checkpoint accepted")
		}
		got, _ := os.ReadFile(filepath.Join(dir, "checkpoint.json"))
		if string(got) != raw {
			t.Fatal("corrupt checkpoint overwritten")
		}
	}
}

// regression: #3054
func TestCheckpointConcurrentPublication(t *testing.T) {
	for _, name := range []string{"stable", "published", "published-again", "malformed-publication"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			now := time.Now().UTC()
			state := State{Schema: Schema, Mode: "interactive", Cell: "fixture", Role: "comms", PID: 123,
				Sequence: 1, Running: true, LastStart: now, NextDue: now, Heartbeat: now, Outcome: "running"}
			publish := func() {
				t.Helper()
				if err := write(dir, state); err != nil {
					t.Fatal(err)
				}
			}
			publish()
			samples := 0
			// Use the real atomic writer at precise observation boundaries.
			inspect := func(path string) (os.FileInfo, error) {
				samples++
				if samples == 2 && name == "published-again" {
					// Model a third publication's directory entry. Windows cannot
					// rename over an open handle, so obtain its real file identity
					// from an independent publication directory on every platform.
					next := t.TempDir()
					state.Sequence++
					if err := write(next, state); err != nil {
						t.Fatal(err)
					}
					return os.Lstat(filepath.Join(next, "checkpoint.json"))
				}
				info, err := os.Lstat(path)
				if err == nil && samples == 1 && name != "stable" {
					state.Sequence++
					if name == "malformed-publication" {
						state.Schema = "unknown-fixture-schema"
					}
					publish()
				}
				return info, err
			}
			got, err := readCheckpoint(dir, inspect)
			switch name {
			case "stable", "published":
				if err != nil || got.Sequence != state.Sequence {
					t.Fatalf("read sequence %d, want %d: %v", got.Sequence, state.Sequence, err)
				}
			case "published-again":
				if err == nil || err.Error() != "cadence checkpoint identity changed" || samples != 2 {
					t.Fatalf("unstable checkpoint must stay held after one reinspection: samples=%d err=%v", samples, err)
				}
			case "malformed-publication":
				if err == nil || err.Error() != "invalid cadence checkpoint fields" {
					t.Fatalf("published content did not go through validation: %v", err)
				}
			}
		})
	}
}
