//go:build unix

package main

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// startDesk runs a process that carries the cell's marker for role under this test process, as a
// role window's harness runs under its cellctl.
func startDesk(t *testing.T, c *Cell, role string) int {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = c.stampCellMarker([]string{"PATH=/usr/bin:/bin", "CELLCTL_RECONCILE_SLEEPER=1"}, role)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	return cmd.Process.Pid
}

func k8sCell(t *testing.T) *Cell {
	t.Helper()
	c := reconcileCell(t)
	c.Kind = "k8s"
	return c
}

func TestK8sUpLeavesARunningDeskAlone(t *testing.T) {
	c := k8sCell(t)
	pid := startDesk(t, c, "worker-desk")
	startOrphan(t, c, "review-desk") // what an ended desk left behind is not a desk
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		got := c.probeMarkedRoles([]string{"the-desk", "worker-desk", "review-desk"})
		if got[1].Kind == probeUp && got[1].PID == pid {
			if got[0].Kind != probeAbsent || got[2].Kind != probeAbsent {
				t.Fatalf("a role with no desk reads up: %+v", got)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the running desk was not seen: %+v", got)
		}
	}
	other := *c
	other.Dir = t.TempDir()
	if got := other.probeMarkedRoles([]string{"worker-desk"}); got[0].Kind != probeAbsent {
		t.Fatalf("another cell's desk was taken for this one's: %+v", got)
	}
}

func TestK8sUpReportsADeskThatDidNotStart(t *testing.T) {
	c := k8sCell(t)
	open := func(role string) error {
		if role == "worker-desk" {
			startDesk(t, c, role)
			c.noteSurface(role, surfaceReceipt{Cockpit: "herdr", Surface: "tab7"})
		}
		return nil
	}
	probes := []upProbe{{Role: "the-desk", Kind: probeAbsent}, {Role: "worker-desk", Kind: probeAbsent}}
	gate := c.roleGate(5 * time.Second)
	rows := c.convergeRoles(probes, nil, gate, open)
	if rows[0].State != upStateFailed || !strings.Contains(rows[0].Detail, "no desk process started") {
		t.Errorf("a launch that stopped is not a failed row: %+v", rows[0])
	}
	if rows[1].State != upStateUp {
		t.Errorf("a desk that started is not up: %+v", rows[1])
	}
	if rec, err := readSurfaceReceipt(c.cadenceDir("worker-desk")); err != nil || rec == nil || rec.Surface != "tab7" || rec.HarnessPID <= 0 {
		t.Errorf("its window is not recorded, so it cannot be closed alone: %+v %v", rec, err)
	}
}

// `up` learns from the launch itself why the desk of a k8s cell did not start.
func TestK8sDeskSaysWhyItDidNotStart(t *testing.T) {
	c := k8sCell(t)
	c.Env = newEnvFromProcess()
	func() {
		defer func() { _ = recover() }()
		cmdDesk(c, "the-desk", deskInputs{Cockpit: "nowhere"})
	}()
	if line := c.launchDied("the-desk", time.Time{}); !strings.Contains(line, "'nowhere'") {
		t.Errorf("record %q", line)
	}
}

// A launch that ended is a failed row at once; five of them do not take ten minutes.
func TestK8sUpDoesNotWaitForADeskThatEnded(t *testing.T) {
	for want, end := range map[string]func(){
		"exit code 3":   func() { exitWith(3) },
		"exit code 0":   func() { exitWith(0) },
		"no such model": func() { exitBecause(2, errors.New("no such model")) },
	} {
		c := k8sCell(t)
		open := func(role string) error {
			defer func() { _ = recover() }()
			defer c.noteLaunchDeath(role)
			end()
			return nil
		}
		began := time.Now()
		rows := c.convergeRoles([]upProbe{{Role: "the-desk", Kind: probeAbsent}}, nil, c.roleGate(time.Minute), open)
		if rows[0].State != upStateFailed || !strings.Contains(rows[0].Detail, want) || time.Since(began) > 30*time.Second {
			t.Errorf("after %s, no %q in %+v", time.Since(began), want, rows[0])
		}
	}
}

func TestADeskIsNotUpWhenProcessesCannotBeRead(t *testing.T) {
	c := k8sCell(t)
	c.Dir = "not/absolute" // the process list refuses such a cell
	if err := c.awaitMarkedRole("the-desk", time.Second, time.Now()); err == nil || !strings.Contains(err.Error(), "could not check") {
		t.Fatalf("an unreadable process table reads as a started desk: %v", err)
	}
}

// `up` asks for the marked process before it opens a window, and `check` for the host's tools.
func TestK8sCommandsUseTheirChecks(t *testing.T) {
	w := newUpWorld(t, "worker-desk", 0)
	w.writeHouseEnv(t, "ROLES=\"worker-desk\"\nCELL_KIND=k8s\nDESKD=0\n")
	c := w.cell()
	c.Kind = "k8s"
	startDesk(t, c, "worker-desk")
	for deadline := time.Now().Add(10 * time.Second); c.probeMarkedRoles([]string{"worker-desk"})[0].Kind != probeUp; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the running desk was not seen")
		}
	}
	r := w.up(t, "--role", "worker-desk")
	if states, _, _ := upTable(t, r.Stdout+r.Stderr); states["worker-desk"] != upStateAlreadyUp || slices.Contains(w.timeline(t), "start worker-desk") {
		t.Errorf("a running desk was opened again: %v %v\n%s", states, w.timeline(t), r.Stdout+r.Stderr)
	}
	if r := w.run(t, nil, "check", "example"); !strings.Contains(r.Stdout+r.Stderr, "host: dispatch claim tool installed") {
		t.Errorf("check does not look at the host's tools:\n%s", r.Stdout+r.Stderr)
	}
}
