//go:build darwin || linux

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellop"
)

// The session of a desk on a k8s cell has the short name of its role, and a claim names the session.
func TestClaimRoleOfEverySession(t *testing.T) {
	for holder, want := range map[string]string{
		"app-worker-desk-20260102T030405Z": "worker-desk", "app-worker": "worker-desk", "app-review-codex": "review-desk", "app-the-desk": "the-desk",
		"app-workers": "", "app": "", "app-comms": "", "other-worker": "", "app-worker-2": "",
	} {
		if got := claimRole("app", holder); got != want {
			t.Errorf("%s is of %q, want %q", holder, got, want)
		}
	}
	for _, role := range knownRoles {
		if got := claimRole("app", "app-"+shortRole(role)); got != role {
			t.Errorf("the session of %s is read as of %q", role, got)
		}
	}
}

// drain and down let a desk of a k8s cell finish: one that holds a claim, and one that only has a
// program running. One that is idle is closed, that one window alone.
func TestK8sDeskFinishesBeforeItIsClosed(t *testing.T) {
	was := markedHelperTime
	t.Cleanup(func() { markedHelperTime = was })
	for _, cockpit := range []string{"tmux", "herdr"} {
		for _, state := range []string{"claim", "program", "idle"} {
			t.Run(cockpit+" "+state, func(t *testing.T) {
				c := k8sCell(t)
				c.Session = "example-cell"
				line := "exec sleep 300"
				if markedHelperTime = was; state == "program" {
					markedHelperTime, line = -time.Second, "sleep 300 & wait"
				}
				desk := exec.Command("/bin/sh", "-c", line)
				desk.Env, desk.SysProcAttr = c.stampCellMarker([]string{"PATH=/usr/bin:/bin"}, "worker-desk"), &syscall.SysProcAttr{Setpgid: true}
				if err := desk.Start(); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _, _ = syscall.Kill(-desk.Process.Pid, syscall.SIGKILL), desk.Wait() })
				for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
					if work, _ := c.markedWork("worker-desk"); (state == "program") == (len(work) > 0) {
						if live, _ := c.markedRoles(); live["worker-desk"] != 0 {
							break
						}
					}
				}
				var closed []string
				probes := c.liveLifecycleProbes()
				probes.claims = func() ([]roleClaim, error) {
					if state == "claim" {
						return []roleClaim{{Key: "app--1", Repo: "acme/app", State: "dispatched", Holder: "example-worker"}}, nil
					}
					return nil, nil
				}
				probes.cockpit = liveCockpit{help: func(string, ...string) bool { return true }, run: func(name string, args ...string) ([]byte, error) {
					switch line := name + " " + strings.Join(args, " "); {
					case strings.HasPrefix(line, "tmux list-windows"):
						return fmt.Appendf(nil, "@7:%d:example-cell:example-worker-desk\n", desk.Process.Pid), nil
					case strings.HasPrefix(line, "herdr tab list"):
						return []byte(`{"result":{"tabs":[{"tab_id":"tab7","label":"` + surfaceLabel("herdr", "example", "worker-desk") + `"}]}}`), nil
					case strings.HasPrefix(line, "herdr pane process-info"):
						return json.Marshal(map[string]any{"result": map[string]any{"shell_pid": desk.Process.Pid}})
					case strings.HasPrefix(line, "tmux kill-window"), strings.HasPrefix(line, "herdr tab close"):
						closed = append(closed, line)
						return nil, nil
					}
					return nil, errors.New("not known")
				}}
				l := &interimLifecycle{c: c, probes: probes}
				v := lifecycleVerbs{lifecycle: l, cell: c.Name, now: time.Now, sleep: time.Sleep}
				c.noteSurface("worker-desk", surfaceReceipt{Cockpit: cockpit, Session: map[string]string{"tmux": c.Session}[cockpit], Surface: map[string]string{"tmux": "@7", "herdr": "tab7"}[cockpit], Workspace: "w1", Pane: "p1"})
				c.bindSurface("worker-desk")

				timeout := 300 * time.Millisecond
				if state == "idle" { // it ends as soon as that is seen
					timeout = time.Minute
				}
				rep := v.drain(drainOpts{Roles: []string{"worker-desk"}, Timeout: timeout})
				_, err := l.Stop("worker-desk", true, false) // `down`, after the person confirmed
				if state == "idle" {
					if rep.Result.Outcome != cellop.OK || len(rep.Confirm) != 1 || err != nil || len(closed) != 1 || !strings.HasSuffix(closed[0], "7") {
						t.Errorf("drain %+v, down %v, closed %v", rep, err, closed)
					}
					if _, err := l.Heartbeat("worker-desk"); err != nil {
						t.Errorf("no sign of life of a desk that runs: %v", err)
					}
					if _, err := l.Heartbeat("review-desk"); err == nil {
						t.Error("a sign of life of a desk that does not run")
					}
					return
				}
				if rep.Result.Reason == nil || *rep.Result.Reason != cellop.ReasonRoleBusy || len(rep.Confirm) > 0 {
					t.Errorf("drain does not wait: %+v", rep)
				}
				if reason, _ := refusalReason(err); reason != cellop.ReasonRoleBusy || len(closed) > 0 {
					t.Errorf("down %v, closed %v", err, closed)
				}
			})
		}
	}
}

// Since when a program runs does not depend on the time zone of this process.
func TestProgramTableReadsTheSameClock(t *testing.T) {
	for _, zone := range []string{"Asia/Tokyo", "America/New_York"} {
		t.Setenv("TZ", zone)
		table, err := programTable()
		if err != nil {
			t.Fatal(err)
		}
		if since := time.Since(table[os.Getpid()].since); since < -time.Minute || since > time.Hour {
			t.Errorf("in %s this test runs since %s", zone, since)
		}
	}
}
