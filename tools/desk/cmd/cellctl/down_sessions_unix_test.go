//go:build darwin || linux

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A role session's detached background loop (#7095), with real processes: the loop is a shell in
// a process group of its own, as a harness's background shell is, so ending the harness's group
// leaves it running. Every process here is one the test or its own fixture started, and each is
// ended by the pid and start time recorded for it.

const loopScript = "while :; do sleep 1; done"

// testLoop is one shell loop the test can tell apart from a reused pid.
type testLoop struct {
	pid   int
	start string
}

func (l testLoop) running() bool {
	start, gone, err := deskkit.ProcessStart(l.pid)
	return !gone && (err != nil || start == l.start)
}

func (l testLoop) gone(d time.Duration) bool {
	for until := time.Now().Add(d); l.running(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(until) {
			return false
		}
	}
	return true
}

func adoptLoop(t *testing.T, pid int) testLoop {
	t.Helper()
	start, gone, err := deskkit.ProcessStart(pid)
	if gone || err != nil {
		t.Fatalf("loop pid %d: gone=%t %v", pid, gone, err)
	}
	l := testLoop{pid: pid, start: start}
	t.Cleanup(func() {
		if l.running() {
			if err := syscall.Kill(l.pid, syscall.SIGKILL); err != nil {
				t.Logf("ending test loop pid %d: %v", l.pid, err)
			}
		}
	})
	return l
}

// startDetachedLoop starts the loop in its own process group and returns its pid.
func startDetachedLoop(env []string) (*exec.Cmd, error) {
	cmd := exec.Command("/bin/sh", "-c", loopScript)
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd, cmd.Start()
}

// sessionLoop reads the pid the role session's own fixture recorded for the loop it started.
func sessionLoop(t *testing.T, c *Cell, o *roundTripOwner) testLoop {
	t.Helper()
	var pid int
	waitFor(t, c, o, "the session's loop", func() bool {
		b, err := os.ReadFile(filepath.Join(c.Dir, "loop.pid"))
		if err != nil {
			return false
		}
		pid, err = strconv.Atoi(strings.TrimSpace(string(b)))
		return err == nil && pid > 0
	})
	return adoptLoop(t, pid)
}

// otherRole marks an unrelated loop where down goes on to settle roundTripRole's interactive
// owner: Linux can read a shell's environment, and settling rightly leaves a role's record
// unfinished while any process marked for that role still runs.
const otherRole = "intake-desk"

// unrelatedLoop is the same command line as the session's loop, started by no role session. It
// carries the cell's marker for role: the marker alone never gets a process ended.
func unrelatedLoop(t *testing.T, c *Cell, role string) testLoop {
	t.Helper()
	cmd, err := startDetachedLoop(append(fixtureProcessEnv(), c.cellMarker().Env(role)...))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	return adoptLoop(t, cmd.Process.Pid)
}

// regression: #7095
func TestDownEndsSessionLoop(t *testing.T) {
	c := roundTripCell(t)
	t.Setenv("CELL_ROUNDTRIP_LOOP", "1")
	owner := startRoundTripOwner(t, c, "interactive")
	waitFor(t, c, owner, "up", childStarted(c))
	loop, other := sessionLoop(t, c, owner), unrelatedLoop(t, c, otherRole)
	unsettled, err := c.downRoles(hangup(t, owner))
	if err != nil || len(unsettled) > 0 {
		t.Fatalf("down: %v %q", err, unsettled)
	}
	if !loop.gone(5 * time.Second) {
		t.Fatalf("down left the session's loop running (pid %d)", loop.pid)
	}
	if !other.running() {
		t.Fatalf("down ended a loop no role session started (pid %d)", other.pid)
	}
}

// A cadence supervisor is stopped by its STOP file, so its loop is ended even where no cockpit
// surface is closed.
// regression: #7095
func TestDownEndsCadenceLoop(t *testing.T) {
	c := roundTripCell(t)
	t.Setenv("CELL_ROUNDTRIP_LOOP", "1")
	owner := startRoundTripOwner(t, c, "cadence")
	loop, other := sessionLoop(t, c, owner), unrelatedLoop(t, c, roundTripRole)
	unsettled, err := c.downRoles(func() bool { return false })
	if err != nil || len(unsettled) > 0 {
		t.Fatalf("down: %v %q", err, unsettled)
	}
	if !loop.gone(5 * time.Second) {
		t.Fatalf("down left the session's loop running (pid %d)", loop.pid)
	}
	if !other.running() {
		t.Fatalf("down ended a loop no role session started (pid %d)", other.pid)
	}
}

// A cockpit close that fails leaves by die. The sessions that are over by then still have their
// loops ended: a second down could no longer list them.
// regression: #7095
func TestDownEndsLoopFailedClose(t *testing.T) {
	for mode, closing := range map[string]func(t *testing.T, c *Cell, o *roundTripOwner) func() bool{
		"cadence": func(t *testing.T, c *Cell, _ *roundTripOwner) func() bool {
			must(t, os.MkdirAll(c.herdrDir(), 0700))
			must(t, os.WriteFile(filepath.Join(c.herdrDir(), "workspace.json"), []byte("not a receipt"), 0600))
			return func() bool { c.downHerdr(); return true }
		},
		// The tmux session was closed first, so its owner is still exiting when the close fails.
		"interactive": func(t *testing.T, _ *Cell, o *roundTripOwner) func() bool {
			hup := hangup(t, o)
			return func() bool { hup(); die("fixture close failed"); return true }
		},
	} {
		t.Run(mode, func(t *testing.T) {
			c := roundTripCell(t)
			t.Setenv("CELL_ROUNDTRIP_LOOP", "1")
			owner := startRoundTripOwner(t, c, mode)
			loop := sessionLoop(t, c, owner)
			closeCockpit := closing(t, c, owner)
			if code := dieRun(func() { _, _ = c.downRoles(closeCockpit) }); code != 3 {
				t.Fatalf("a failed close left with %d, want 3", code)
			}
			if !loop.gone(5 * time.Second) {
				t.Fatalf("a failed close left the stopped session's loop running (pid %d)", loop.pid)
			}
		})
	}
}

// What a stopped session left running that hosts a process down must not end is named, with the
// hosted process, and left running.
// regression: #7095
func TestDownNamesHostLeftRunning(t *testing.T) {
	c := roundTripCell(t)
	host, hosted := unrelatedLoop(t, c, otherRole), unrelatedLoop(t, c, otherRole)
	over := exec.Command("/bin/sh", "-c", "exit 0")
	must(t, over.Run()) // a supervisor that has exited
	s := &roleSessions{c: c, sessions: []roleSession{{role: roundTripRole, pid: over.Process.Pid, start: "over",
		procs: []cellstop.Descendant{{PID: host.pid, Start: host.start, Command: "tmux", Hosts: hosted.pid}}}}}
	var left []string
	out := captureStdout(t, func() { left = s.end(time.Time{}) })
	want := fmt.Sprintf("%s: pid %d (tmux) is left running: pid %d was running under it", roundTripRole, host.pid, hosted.pid)
	if len(left) > 0 || !strings.Contains(out, want) {
		t.Errorf("down said %q (unsettled %q), want %q", out, left, want)
	}
	if !host.running() {
		t.Error("down ended a process that hosts another")
	}
}

// A session down does not stop (its surface is left to be closed by hand) keeps its loop.
func TestDownKeepsLiveLoop(t *testing.T) {
	c := roundTripCell(t)
	t.Setenv("CELL_ROUNDTRIP_LOOP", "1")
	owner := startRoundTripOwner(t, c, "interactive")
	waitFor(t, c, owner, "up", childStarted(c))
	loop := sessionLoop(t, c, owner)
	if _, err := c.downRoles(func() bool { return false }); err != nil {
		t.Fatal(err)
	}
	if !loop.running() || owner.exited(0) {
		t.Fatalf("down ended a process of a session it did not stop (loop pid %d)", loop.pid)
	}
}

// hangupSurface is the per-role stop's cockpit, over one fixture owner.
type hangupSurface struct {
	rec   surfaceReceipt
	close func() bool
}

func (hangupSurface) CloseUnsupported(surfaceReceipt) string { return "" }
func (s hangupSurface) Live(surfaceReceipt) (liveSurface, error) {
	return liveSurface{Found: true, Name: s.rec.Name, Session: s.rec.Session, Roots: []int{s.rec.HarnessPID}}, nil
}
func (s hangupSurface) Close(surfaceReceipt) error { s.close(); return nil }

// The per-role `down <cell> <role>` ends its role's loop too.
// regression: #7095
func TestRoleStopEndsSessionLoop(t *testing.T) {
	c := roundTripCell(t)
	c.Session = "sample-cell"
	t.Setenv("CELL_ROUNDTRIP_LOOP", "1")
	owner := startRoundTripOwner(t, c, "interactive")
	waitFor(t, c, owner, "up", childStarted(c))
	loop, other := sessionLoop(t, c, owner), unrelatedLoop(t, c, otherRole)

	probes := c.liveLifecycleProbes()
	start, _, err := probes.procs.Start(owner.cmd.Process.Pid)
	must(t, err)
	rec := surfaceReceipt{Cell: c.Name, Role: roundTripRole, Cockpit: "tmux", Session: c.Session, Surface: "@1",
		Name: surfaceName(c.Name, roundTripRole), HarnessPID: owner.cmd.Process.Pid, HarnessStart: start}
	must(t, writeSurfaceReceipt(c.cadenceDir(roundTripRole), rec))
	probes.cockpit = hangupSurface{rec: rec, close: hangup(t, owner)}
	lc := &interimLifecycle{c: c, probes: probes}
	must(t, os.MkdirAll(filepath.Dir(lc.pauseFlag(roundTripRole)), 0700))
	must(t, os.WriteFile(lc.pauseFlag(roundTripRole), nil, 0600))

	if _, err := lc.Stop(roundTripRole, true, true); err != nil {
		t.Fatalf("per-role down: %v", err)
	}
	if !loop.gone(5 * time.Second) {
		t.Fatalf("per-role down left the session's loop running (pid %d)", loop.pid)
	}
	if !other.running() {
		t.Fatalf("per-role down ended a loop no role session started (pid %d)", other.pid)
	}
}

// The refusal for a marked process under a live parent names the top-level process and the
// command that stops it: on macOS the loop itself carries no readable marker.
// regression: #7095
func TestReconcileNamesTopParent(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only macOS withholds a shell's environment; elsewhere the loop is itself a listed orphan")
	}
	c := roundTripCell(t)
	exe, err := os.Executable()
	must(t, err)
	// A shell whose own parent has exited (so its parent is pid 1), and under it one marked
	// compiled process, as a background loop's current command is. The trailing ':' keeps the
	// shell from replacing itself with that command.
	dir := t.TempDir()
	topFile := filepath.Join(dir, "top.pid")
	cmd := exec.Command("/bin/sh", "-c",
		`/bin/sh -c 'echo $$ > "$1"; "$2" -test.run=^TestDownRoundTripFixture$; :' loop "$1" "$2" </dev/null >/dev/null 2>&1 &`,
		"start", topFile, exe)
	cmd.Env = append(roundTripEnv("CELL_ROUNDTRIP_FIXTURE=child", "CELL_ROUNDTRIP_DIR="+dir), c.cellMarker().Env(roundTripRole)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	must(t, cmd.Run())
	kid := adoptLoop(t, readPID(t, waitPIDFile(t, filepath.Join(dir, "child.pid"))))
	top := adoptLoop(t, readPID(t, waitPIDFile(t, topFile)))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var out strings.Builder
	for {
		out.Reset()
		plan := c.reconcileInventory([]string{roundTripRole}, nil)
		if len(plan.Live) > 0 {
			plan.print(&out, c)
			plan.printCommands(&out, c)
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("the marked process %d was never listed as live: %+v", kid.pid, plan)
		case <-time.After(100 * time.Millisecond):
		}
	}
	got := out.String()
	for _, want := range []string{"top-level parent", "pid " + strconv.Itoa(top.pid), "kill -TERM " + strconv.Itoa(top.pid)} {
		if !strings.Contains(got, want) {
			t.Fatalf("the refusal does not name the top-level process (%q missing):\n%s", want, got)
		}
	}
	if !top.running() || !kid.running() {
		t.Fatal("reconcile signalled a process under a live parent")
	}
}

func waitPIDFile(t *testing.T, p string) string {
	t.Helper()
	for until := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if b, err := os.ReadFile(p); err == nil && strings.TrimSpace(string(b)) != "" {
			return p
		}
		if time.Now().After(until) {
			t.Fatalf("%s was never written", p)
		}
	}
}

func readPID(t *testing.T, p string) int {
	t.Helper()
	b, err := os.ReadFile(p)
	must(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	must(t, err)
	return pid
}
