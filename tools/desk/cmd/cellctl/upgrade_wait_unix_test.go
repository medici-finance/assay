//go:build darwin || linux

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// scripted is a cell whose looks say what the test wants.
type scripted struct {
	lifecycle
	looks  []idleReading // the last one stays
	claims error
}

func (s *scripted) Idle(string) idleReading {
	rd := s.looks[0]
	if len(s.looks) > 1 {
		s.looks = s.looks[1:]
	}
	return rd
}

func (s *scripted) Claims() ([]roleClaim, error) { return nil, s.claims }

func TestUpgradeTakesNoSilenceForIdle(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	away, busy := errors.New("the forge does not answer"), []string{"holds claim app--1"}
	silent, idle := idleReading{Err: away}, idleReading{Mode: "interactive", HarnessUnmeasured: true}
	for name, c := range map[string]struct {
		before []idleReading
		claims error
		read   bool // the claims, at the look at another desk
		work   bool // a program runs in it
		waits  bool
		says   string
	}{
		"it was at work":                      {before: []idleReading{{Busy: busy}}, claims: away, waits: true, says: "I look again"},
		"it was idle":                         {before: []idleReading{idle}, claims: away, waits: true, says: "I look again"},
		"only its record cannot be read":      {before: []idleReading{{Busy: busy}}, waits: true, says: "I look again"},
		"another one could be read":           {claims: away, read: true, waits: true, says: "I look again"},
		"never read":                          {claims: away, says: "They get"},
		"never read, and a program runs":      {claims: away, work: true, waits: true},
		"no receipt, and the claim says it":   {before: []idleReading{{Err: away, Busy: busy}}, waits: true},
		"no receipt, no claim and no program": {says: "They get"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			w.write("cells/acme/cell.env", strings.Replace(w.read("cells/acme/cell.env"), "CELL_KIND=house", "CELL_KIND=k8s", 1))
			if c.work {
				w.deskWithWork("worker-desk")
			}
			looks := append(c.before, silent)
			if len(c.before) == 1 && c.before[0].Err != nil {
				looks = c.before
			}
			out, err := os.Create(filepath.Join(w.dir, "out"))
			if err != nil {
				t.Fatal(err)
			}
			stdout := os.Stdout
			os.Stdout = out
			defer func() { os.Stdout = stdout }()
			upgradeGrace = time.Hour
			u := &upgrade{c: w.cell(), claimsRead: c.read}
			p := patient{&scripted{looks: looks, claims: c.claims}, u}
			for range c.before {
				p.Idle("worker-desk")
			}
			if rd := p.Idle("worker-desk"); rd.measuredIdle() || rd.Err != nil {
				t.Errorf("at once: %s", rd)
			}
			upgradeGrace = 0
			if rd := p.Idle("worker-desk"); rd.measuredIdle() == c.waits || rd.Err != nil {
				t.Errorf("after the grace: %s", rd)
			}
			if n := strings.Count(w.read("out"), "\n"); c.says == "" && n != 0 || c.says != "" && (n != 1 || !strings.Contains(w.read("out"), c.says)) {
				t.Errorf("said:\n%s", w.read("out"))
			}
		})
	}
	t.Run("one look that is cut off is not told", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		u := &upgrade{c: w.cell()}
		if rd := (patient{&scripted{looks: []idleReading{silent, idle}}, u}).Idle("worker-desk"); !rd.measuredIdle() || u.toldBlind || u.toldGrace {
			t.Errorf("%s, told %t %t", rd, u.toldBlind, u.toldGrace)
		}
	})
}

// deskWithWork starts a desk with a program in it, which it had not at its start, and returns both.
func (w *upgradeWorld) deskWithWork(role string) (desk *exec.Cmd, program int) {
	w.t.Helper()
	helper := markedHelperTime
	w.t.Cleanup(func() { markedHelperTime = helper })
	markedHelperTime = -time.Second
	desk = exec.Command("/bin/sh", "-c", "sleep 300 & echo $! > "+w.dir+"/work; wait; exec sleep 300")
	desk.Env = w.cell().stampCellMarker([]string{"PATH=/usr/bin:/bin"}, role)
	if err := desk.Start(); err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { _, _ = desk.Process.Kill(), desk.Wait() })
	for end := time.Now().Add(time.Minute); program == 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		_, _ = fmt.Sscan(w.read("work"), &program)
	}
	if program <= 0 {
		w.t.Fatal("the program did not start")
	}
	w.t.Cleanup(func() { _ = syscall.Kill(program, syscall.SIGKILL) })
	return desk, program
}

const claims = `#!/bin/sh
[ ! -f WORLD/mute ] || { echo the forge does not answer >&2; exit 1; }
c=; [ ! -f WORLD/claim ] || c='{"key":"app--1","repo":"acme/app","item":"1","state":"dispatched","holder":"acme-worker"}'
echo '{"schema":"x","claims":['"$c"']}'
`

// The forge does not answer for a while. The desk that held a claim before still holds it.
func TestUpgradeWaitsWhileTheClaimsCannotBeRead(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	w := newUpgradeWorld(t, "gitlab")
	_ = os.Remove(filepath.Join(w.dir, "running"))
	w.write("cells/acme/cell.env", strings.Replace(w.read("cells/acme/cell.env"), "CELL_KIND=house", "CELL_KIND=k8s", 1))
	upgradeGrace = 500 * time.Millisecond
	desk := startDesk(t, w.cell(), "worker-desk")
	w.write("at-down", fmt.Sprintf("kill %d\n", desk))
	w.write("claim", "")
	w.write("new/desksupervise", strings.ReplaceAll(claims, "WORLD", w.dir))
	closed := make(chan bool, 1)
	go func() {
		w.said1("Still at work: worker-desk.")
		w.write("mute", "")
		w.said1("I look again until it can")
		time.Sleep(3 * upgradeGrace)
		closed <- strings.Contains(w.steps(), "down") || !alive(desk)
		_, _ = os.Remove(filepath.Join(w.dir, "claim")), os.Remove(filepath.Join(w.dir, "mute"))
	}()
	if err := w.types("y\n", false); err != nil {
		t.Fatalf("%v\n%s", err, w.said)
	}
	if <-closed || strings.Count(w.said, "I look again until it can") != 1 || !strings.Contains(w.said, "(") {
		t.Errorf("closed at work, or not said once:\n%s", w.said)
	}
	w.upgraded()
}

// The programs of the machine cannot be listed for a while. The one that a desk left still runs.
func TestUpgradeWaitsWhileThePsFails(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	for _, kind := range []string{"house", "k8s"} {
		t.Run(kind, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			ps, err := exec.LookPath("ps")
			if err != nil {
				t.Fatal(err)
			}
			w.write("bin/ps", "#!/bin/sh\n[ ! -f "+w.dir+"/mute ] || exit 1\nexec "+ps+` "$@"`+"\n")
			w.write("cells/acme/cell.env", strings.Replace(w.read("cells/acme/cell.env"), "CELL_KIND=house", "CELL_KIND="+kind, 1))
			t.Cleanup(func() {
				if pid := w.orphan(); pid > 0 {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			})
			w.write("at-down", w.orphanOf("worker-desk"))
			early := make(chan string, 1)
			go func() {
				w.said1("I wait for this")
				w.write("mute", "")
				w.said1("I look again until it can")
				time.Sleep(300 * time.Millisecond)
				early <- w.steps()
				_ = os.Remove(filepath.Join(w.dir, "mute"))
				time.Sleep(200 * time.Millisecond)
				if pid := w.orphan(); pid > 0 {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			}()
			if err := w.types("y\n", false); err != nil {
				t.Fatalf("%v\n%s", err, w.said)
			}
			if steps := <-early; strings.Contains(steps, "root") || strings.Contains(steps, "merges") || strings.Count(w.said, "I look again until it can") != 1 {
				t.Errorf("%s\n%s", steps, w.said)
			}
			w.upgraded()
		})
	}
}

// houseDesk is a desk of a house cell as `up` leaves it: a lease, a mode and a receipt that names its program.
func (w *upgradeWorld) houseDesk(role string, harness int) (end func()) {
	w.t.Helper()
	at := filepath.Join(w.dir, "cells/acme/run/cadence", role)
	lease, err := cellcadence.Acquire(at)
	if err != nil {
		w.t.Fatal(err)
	}
	start, _, err := deskkit.ProcessStart(harness)
	if err != nil {
		w.t.Fatal(err)
	}
	now := time.Now().UTC()
	raw, _ := json.Marshal(cellcadence.State{Schema: cellcadence.Schema, Mode: "interactive", Cell: "acme", Role: role, PID: os.Getpid(), Running: true, Sequence: 1, NextDue: now, Heartbeat: now, LastStart: now, Outcome: "running"})
	w.write("cells/acme/run/cadence/"+role+"/checkpoint.json", string(raw))
	if err := errors.Join(writeRoleMode(at, "interactive"), writeSurfaceReceipt(at, surfaceReceipt{Cell: "acme", Role: role, Name: surfaceName("acme", role), Cockpit: "tmux", Session: "acme-cell", Surface: "@1", HarnessPID: harness, HarnessStart: start})); err != nil {
		w.t.Fatal(err)
	}
	return func() {
		_, _ = os.RemoveAll(at), lease.Close()
	}
}

// A helper such as a language server never ends by itself, so the person hears its name.
func TestUpgradeNamesTheProgramsInADesk(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	for _, kind := range []string{"house", "k8s"} {
		t.Run(kind, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			_ = os.Remove(filepath.Join(w.dir, "running"))
			w.write("cells/acme/cell.env", strings.Replace(w.read("cells/acme/cell.env"), "CELL_KIND=house", "CELL_KIND="+kind, 1))
			w.write("new/desksupervise", strings.ReplaceAll(claims, "WORLD", w.dir))
			upgradeGrace = 200 * time.Millisecond
			desk, program := w.deskWithWork("worker-desk")
			end := func() {}
			if kind == "house" {
				end = w.houseDesk("worker-desk", desk.Process.Pid)
			} else {
				upgradeGrace = 2 * time.Second
				w.write("at-down", fmt.Sprintf("kill %d\n", desk.Process.Pid))
			}
			closed := make(chan bool, 1)
			go func() {
				w.said1(fmt.Sprintf("kill %d\n  - sleep, pid %d, since ", program, program))
				time.Sleep(3 * upgradeGrace)
				var st upgradeState // what a way back would find, if this were broken off now
				cell := w.cell()
				cell.Config = filepath.Join(w.dir, "cells/acme/home/.config/assay")
				if err := json.Unmarshal([]byte(w.read("cells/acme/upgrade/state.json")), &st); err != nil || (&upgrade{c: cell, st: st}).reopened() {
					t.Errorf("a desk that worked before the pause is taken for a refused one: %v, %q", err, st.Known)
				}
				if on, err := cell.lifecycle().Paused("worker-desk"); !on || err != nil {
					t.Errorf("not paused: %v", err)
				}
				closed <- strings.Contains(w.steps(), "down")
				_ = syscall.Kill(program, syscall.SIGKILL)
				if kind == "house" {
					_ = desk.Process.Kill()
				}
				end()
			}()
			if err := w.types("y\n", false); err != nil {
				t.Fatalf("%v\n%s", err, w.said)
			}
			if <-closed || strings.Count(w.said, fmt.Sprintf("kill %d\n", program)) != 1 || !strings.Contains(w.said, "from worker-desk\n") {
				t.Errorf("it is not named once, or was closed at work:\n%s", w.said)
			}
			w.upgraded()
		})
	}
}

// pauses holds a desk back as the upgrade does before it waits.
func (w *upgradeWorld) pauses(role string) {
	w.t.Helper()
	w.edit(func(st *upgradeState) {
		u := &upgrade{c: w.cell(), st: *st}
		u.dir, u.c.Config = upgradeDir(u.c), filepath.Join(w.dir, "cells/acme/home/.config/assay")
		if err := u.know([]string{role}); err != nil {
			w.t.Fatal(err)
		}
		if _, err := u.c.lifecycle().PauseAs([]string{role}, upgradeOwner); err != nil {
			w.t.Fatal(err)
		}
		*st = u.st
	})
}

// Before anything is merged, the way back has nothing to close and nothing to wait for.
func TestUpgradeBackBeforeTheMerge(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	for _, kind := range []string{"house", "k8s"} {
		for _, requested := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s requested=%t", kind, requested), func(t *testing.T) {
				w := newUpgradeWorld(t, "gitlab")
				w.installed("v1.0.0")
				w.write("cells/acme/cell.env", strings.Replace(w.read("cells/acme/cell.env"), "CELL_KIND=house", "CELL_KIND="+kind, 1))
				w.write("new/desksupervise", strings.ReplaceAll(claims, "WORLD", w.dir))
				main, env := w.main(""), w.read("cells/acme/cell.env")
				func() {
					defer func() { _ = recover() }()
					w.onRequest = func() { panic("window closed") }
					_ = w.types("y\n", false)
				}()
				if !requested { // it was broken off while it waited for the desk
					w.edit(func(st *upgradeState) { st.Number, st.URL, st.Changes = 0, "", nil })
				}
				w.write("running", "")
				w.write("log", "")
				w.write("claim", "")
				desk, program := w.deskWithWork("worker-desk")
				if kind == "house" {
					defer w.houseDesk("worker-desk", desk.Process.Pid)()
				}
				w.pauses("worker-desk")
				w.merge = false
				if err := w.types("y\n", true); err != nil {
					t.Fatalf("%v\n%s", err, w.said)
				}
				stops, _ := filepath.Glob(filepath.Join(w.dir, "cells/acme/home/.config/assay/STOP*"))
				if len(stops) != 0 || w.steps() != "" || !alive(program) {
					t.Errorf("stops %v, alive %t, steps:\n%s\nsaid:\n%s", stops, alive(program), w.steps(), w.said)
				}
				if w.main("") != main || w.read("cells/acme/cell.env") != env || exists(filepath.Join(w.dir, "cells/acme/upgrade/state.json")) {
					t.Error("something is left of the upgrade")
				}
				if c := w.gl.Changes[1]; requested && c.State != "closed" || strings.Contains(w.said, "still run, though") || !strings.Contains(w.said, "The upgrade is withdrawn.") || strings.Contains(w.said, "opens the desks a second time") != (kind == "k8s") ||
					!strings.Contains(w.said, "its desks run, but not the-desk. To start what is missing: cellctl "+map[string]string{"house": "up", "k8s": "down"}[kind]+" acme") {
					t.Errorf("the request is %s\n%s", c.State, w.said)
				}
			})
		}
	}
	// The person merges it after the look, before or after the yes.
	for looks := range 2 {
		t.Run(fmt.Sprintf("merged after look %d", looks+1), func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			w.installed("v1.0.0")
			func() {
				defer func() { _ = recover() }()
				w.onRequest = func() { panic("window closed") }
				_ = w.types("y\n", false)
			}()
			w.merge = false
			merges := func() { w.merge, w.late = true, true }
			if w.onRequest = merges; looks == 1 {
				w.onRequest = func() { w.onRequest = merges }
			}
			if err := w.types("y\n", true); err == nil || !strings.Contains(err.Error(), "merged just now") || strings.Contains(err.Error(), "--back") || w.pin() != "assay v2.0.0" {
				t.Fatalf("%v, main pins %s\n%s", err, w.pin(), w.said)
			}
			if err := w.types("y\n", true); err != nil || w.pin() != "assay v1.0.0" {
				t.Fatalf("%v, main pins %s\n%s", err, w.pin(), w.said)
			}
			w.startedOld()
		})
	}
	t.Run("one desk was closed already", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		func() {
			defer func() { _ = recover() }()
			w.onRequest = func() { panic("window closed") }
			_ = w.types("y\n", false)
		}()
		w.edit(func(st *upgradeState) { st.Stopped = []string{"review-desk"} })
		w.write("running", "")
		w.write("log", "")
		w.merge = false
		if err := w.types("y\n", true); err != nil || w.steps() != "cellctl-v1.0.0 up" {
			t.Errorf("%v\n%s\n%s", err, w.steps(), w.said)
		}
		w.startedOld()
	})
}

// edit changes what an upgrade that was broken off left behind.
func (w *upgradeWorld) edit(change func(*upgradeState)) {
	w.t.Helper()
	var st upgradeState
	if err := json.Unmarshal([]byte(w.read("cells/acme/upgrade/state.json")), &st); err != nil {
		w.t.Fatal(err)
	}
	change(&st)
	raw, _ := json.Marshal(st)
	w.write("cells/acme/upgrade/state.json", string(raw))
}

// `cellctl up` does not get far while an upgrade has closed the desks or paused them.
func TestUpNamesAnUnfinishedUpgrade(t *testing.T) {
	cellctlBinary(t) // the world has no compiler
	w := newUpgradeWorld(t, "gitlab")
	w.write("cells/acme/cell.env", w.read("cells/acme/cell.env")+"CELL_ROOTS=acme/app="+w.app+"\n")
	up := func() string {
		out, _ := exec.Command(cellctlBinary(t), "up", "acme", "--cockpit", "nowhere").CombinedOutput()
		return string(out)
	}
	line := "An upgrade of this cell is unfinished. To go on with it: cellctl upgrade acme   To go back: cellctl upgrade acme --back\n"
	if out := up(); strings.Contains(out, "unfinished") {
		t.Errorf("there is none:\n%s", out)
	}
	w.write("cells/acme/upgrade/state.json", "{}")
	if out := up(); !strings.HasSuffix(out, line) {
		t.Errorf("said:\n%s", out)
	}
}

// kubernetes makes the cell one of kind k8s.
func (w *upgradeWorld) kubernetes() {
	w.write("cells/acme/cell.env", strings.Replace(w.read("cells/acme/cell.env"), "CELL_KIND=house", "CELL_KIND=k8s", 1))
}

// breaksAtTheRequest is an upgrade whose window is closed while it waits for the merge.
func (w *upgradeWorld) breaksAtTheRequest() {
	defer func() { _ = recover() }()
	w.onRequest = func() { panic("window closed") }
	_ = w.types("y\n", false)
}

// `cellctl up` of an old version opens the desks of a k8s cell a second time, so no end of a run with
// that version sends the person there.
func TestUpgradeNamesTheWindowOfOldDesks(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	const window = "To look at them: tmux attach -t '=acme-cell:'\nDon't type `cellctl up` on v1.0.0, it opens the desks a second time."
	for _, end := range []string{"back", "closed request"} {
		t.Run(end, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			w.installed("v1.0.0")
			w.kubernetes()
			w.close = end != "back"
			err := w.types("y\n", false)
			if end == "back" && err == nil {
				err = w.types("y\n", true)
			}
			if err != nil || !strings.Contains(w.said, window) || strings.Contains(w.said, "look at them: cellctl up") {
				t.Errorf("%v\n%s", err, w.said)
			}
			w.startedOld()
		})
	}
	for _, c := range []struct{ kind, from, cockpit, want string }{
		{"house", "v1.0.99", "tmux", ""},
		{"k8s", "v1.0.113", "tmux", ""},
		{"k8s", "v1.0.112", "herdr", "the tabs of the workspace acme in Herdr"},
		{"k8s", "v1.0.99", "orca", "the terminals acme-<role> in Orca"},
	} {
		u := &upgrade{c: &Cell{Name: "acme", Kind: c.kind}, st: upgradeState{From: c.from, Cockpit: c.cockpit}}
		if got := u.atOldDesks(); (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

// Only the desks at work are named, and once, in whatever order the looks find them.
func TestUpgradeNamesOnlyTheDesksAtWork(t *testing.T) {
	act := func(id, o string) cellop.ActionResult { return actionResult("acme", id, o, "") }
	stopped, busy := drained(cellop.Result{Actions: []cellop.ActionResult{act("pause", cellop.ActionOK), act("stop:the-desk", cellop.ActionOK), act("wait:worker-desk", cellop.ActionNotRun),
		act("wait:review-desk", cellop.ActionNotRun), act("stop:verify-desk", cellop.ActionNotRun), act("stop:intake-desk", cellop.ActionFailed)}})
	if fmt.Sprint(stopped, busy) != "[the-desk] [intake-desk review-desk worker-desk]" {
		t.Error(stopped, busy)
	}
	u := &upgrade{c: &Cell{Name: "acme"}}
	said := captureStdout(t, func() {
		for _, roles := range [][]string{{"review-desk", "worker-desk"}, nil, {"review-desk", "worker-desk"}, {"worker-desk"}} {
			u.tellBusy(roles)
		}
	})
	if strings.Count(said, "Still at work: review-desk worker-desk.") != 1 || strings.Count(said, "Still at work") != 2 {
		t.Errorf("said:\n%s", said)
	}
}

// Whoever breaks off the wait hears that the desks are paused, and a desk that stops says why.
func TestUpgradeSaysThatTheDesksArePaused(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	cell := w.cell()
	cell.Config = filepath.Join(w.dir, "config")
	u := &upgrade{c: cell}
	flag := func() string {
		return w.read("config/" + filepath.Base((&interimLifecycle{c: cell}).pauseFlag("worker-desk")))
	}
	if _, err := cell.lifecycle().PauseAs([]string{"worker-desk"}, ""); err != nil || !strings.HasPrefix(flag(), "cellctl pause acme at ") || u.closedNow() != "" {
		t.Errorf("%v, a pause of the person: %q, flag %q", err, u.closedNow(), flag())
	}
	if _, _, err := cell.lifecycle().Resume(); err != nil {
		t.Fatal(err)
	}
	if _, err := cell.lifecycle().PauseAs([]string{"worker-desk"}, upgradeOwner); err != nil || flag() != unfinished("acme")+"\n" {
		t.Errorf("%v, flag %q", err, flag())
	}
	const paused = "\nUntil then the desks of this cell are paused and take nothing new."
	if got := u.closedNow(); got != paused+" The same command with --back at its end lifts that." {
		t.Errorf("forward: %q", got)
	}
	if u.back = true; u.closedNow() != paused {
		t.Errorf("on the way back: %q", u.closedNow())
	}
	if u.closed = true; u.closedNow() != "\nUntil then the desks of this cell are closed." {
		t.Errorf("closed, on the way back: %q", u.closedNow())
	}
}

// The way back closes the request that this upgrade opened, and no other.
func TestUpgradeBackClosesOnlyItsOwnRequest(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	for name, found := range map[string]bool{"found": true, "opened": false, "opened and broken off right after": false} {
		t.Run(name, func(t *testing.T) {
			w := newUpgradeWorld(t, "gitlab")
			w.installed("v1.0.0")
			w.breaksAtTheRequest()
			if found { // for this cell it is a request of another one
				if err := os.RemoveAll(filepath.Join(w.dir, "cells/acme/upgrade")); err != nil {
					t.Fatal(err)
				}
			} else if name != "opened" {
				w.edit(func(st *upgradeState) { st.Number, st.URL, st.Changes = 0, "", st.Changes[:0] })
			}
			if name != "opened" {
				w.breaksAtTheRequest()
			}
			w.merge = false
			if err := w.types("y\n", true); err != nil || len(w.gl.Changes) != 1 {
				t.Fatalf("%v, %d requests\n%s", err, len(w.gl.Changes), w.said)
			}
			if c := w.gl.Changes[1]; (c.State == "opened") != found || strings.Contains(w.said, "/merge_requests/1 stays open") != found {
				t.Errorf("the request is %s\n%s", c.State, w.said)
			}
			w.startedOld()
		})
	}
	t.Run("the forge refuses", func(t *testing.T) {
		w := newUpgradeWorld(t, "gitlab")
		w.installed("v1.0.0")
		w.breaksAtTheRequest()
		w.merge, w.refuses = false, true
		if err := w.types("y\n", true); err == nil || !strings.Contains(err.Error(), "403 Forbidden\nClose it in the browser, then type `cellctl upgrade --back` again.") {
			t.Fatalf("%v\n%s", err, w.said)
		}
		w.gl.Changes[1].State = "closed"
		if err := w.types("y\n", true); err != nil {
			t.Fatalf("%v\n%s", err, w.said)
		}
		w.startedOld()
	})
}

// A program that was killed says nothing, so no line above says why.
func TestUpgradeSaysThatAProgramWasKilled(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.write("at-down", "kill -9 $$\n")
	if err := w.types("y\n", false); err == nil || !strings.HasPrefix(err.Error(), "The desks could not be closed; the program was killed; the machine may have too little memory. When") {
		t.Errorf("%v\n%s", err, w.said)
	}
	for script, want := range map[string]bool{"kill -9 $$": true, "sh -c 'kill -9 $$'; exit $?": true, "kill -TERM $$": false, "exit 1": false} {
		_, err := sh("", "sh", "-c", script)
		if err == nil || strings.Contains(err.Error(), tooLittle) != want || (whyNot(err) == tooLittle) != want {
			t.Errorf("%s: %v", script, err)
		}
	}
}

// The upgrade closed the desks and was broken off. A desk that the person opens then is refused by the
// pause and stands still, so whatever ends the upgrade closes it and starts it again.
func TestUpgradeStartsADeskThatWasRefused(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	for _, kind := range []string{"house", "k8s"} {
		for _, end := range []string{"back", "closed request", "back is closed"} {
			t.Run(kind+" "+end, func(t *testing.T) {
				w := newUpgradeWorld(t, "gitlab")
				w.installed("v1.0.0")
				upgradeGrace = time.Second
				_ = os.Remove(filepath.Join(w.dir, "running"))
				if kind == "k8s" {
					w.kubernetes()
				}
				w.write("new/desksupervise", strings.ReplaceAll(claims, "WORLD", w.dir))
				_ = os.Remove(filepath.Join(w.dir, "beside/desksupervise")) // the first line of docs/cellctl.md brings none
				// opens is a desk that runs until `cellctl down`.
				var desk int
				opens := func() {
					closes := func() {}
					desk = startDesk(t, w.cell(), "worker-desk")
					w.write("at-down", fmt.Sprintf("kill %d\n", desk))
					if kind == "house" {
						closes = w.houseDesk("worker-desk", desk)
						const record = "cells/acme/run/cadence/worker-desk/checkpoint.json"
						w.write(record, strings.Replace(w.read(record), `"running":true`, `"running": true`, 1)) // the stub closes it then
					}
					downs := strings.Count(w.steps(), " down")
					go func() {
						for ; strings.Count(w.steps(), " down") <= downs; time.Sleep(5 * time.Millisecond) {
							if _, err := os.Stat(w.dir); err != nil {
								return
							}
						}
						closes()
					}()
				}
				opens()
				w.breaksAtTheRequest()
				cell := w.cell()
				cell.Config = filepath.Join(w.dir, "cells/acme/home/.config/assay")
				if on, err := cell.lifecycle().Paused("worker-desk"); !on || err != nil || !strings.Contains(w.read("cells/acme/upgrade/state.json"), `"worker-desk"`) {
					t.Fatalf("not paused, or it is not written that the desk was closed: %t, %v\n%s", on, err, w.said)
				}
				if end == "back is closed" {
					if err := w.types("", false); err != nil {
						t.Fatalf("%v\n%s", err, w.said)
					}
					w.write("log", "")
					w.close = true
					w.onRequest = func() {
						if _, err := cell.lifecycle().PauseAs([]string{"worker-desk"}, upgradeOwner); err != nil {
							t.Error(err)
						}
						opens()
					}
				} else {
					w.write("log", "")
					w.merge, w.close = false, end != "back"
					opens()
				}
				err := w.types("y\n", end != "closed request")
				want, want2 := "cellctl-v2.0.0 down\ncellctl-v1.0.0 up", "its desks run."
				switch end {
				case "closed request":
					want2 = "The old version stays."
				case "back is closed":
					want, want2 = "cellctl-v2.0.0 down\ncellctl-v2.0.0 down\ncellctl-v2.0.0 up", "I close the desks and start them again."
				}
				if (err != nil) != (end == "back is closed") || w.steps() != want || !strings.Contains(w.said, want2) || strings.Contains(w.said, "cannot be read") || alive(desk) {
					t.Errorf("%v, the refused desk lives: %t\n%s\nsaid:\n%s", err, alive(desk), w.steps(), w.said)
				}
				if on, err := cell.lifecycle().Paused("worker-desk"); on || err != nil {
					t.Errorf("still paused: %v", err)
				}
			})
		}
	}
}

// An old `cellctl up` would open the desks of a k8s cell that run a second time.
func TestUpgradeBackOpensNoDeskTwice(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.installed("v1.0.0")
	w.kubernetes()
	w.write("new/desksupervise", strings.ReplaceAll(claims, "WORLD", w.dir))
	w.write("beside/desksupervise", w.read("new/desksupervise"))
	w.breaksAtTheRequest()
	w.edit(func(st *upgradeState) { st.Stopped = []string{"review-desk"} })
	w.write("at-down", fmt.Sprintf("kill %d\n", startDesk(t, w.cell(), "worker-desk")))
	w.write("log", "")
	w.merge = false
	if err := w.types("y\n", true); err != nil || w.steps() != "cellctl-v2.0.0 down\ncellctl-v1.0.0 up" {
		t.Errorf("%v\n%s\n%s", err, w.steps(), w.said)
	}
}

// What a desk starts while it is paused is no desk that was opened.
func TestUpgradeTakesNoProgramForADesk(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.kubernetes()
	cell := w.cell()
	cell.Kind, cell.Config = "k8s", filepath.Join(w.dir, "config")
	desk := exec.Command("/bin/sh", "-c", "while [ ! -f "+w.dir+"/paused ]; do sleep 0.05; done; sleep 300 & echo $! > "+w.dir+"/work; wait")
	desk.Env = cell.stampCellMarker([]string{"PATH=/usr/bin:/bin"}, "worker-desk")
	if err := desk.Start(); err != nil {
		t.Fatal(err)
	}
	program := 0
	t.Cleanup(func() {
		if _, _ = desk.Process.Kill(), desk.Wait(); program > 0 {
			_ = syscall.Kill(program, syscall.SIGKILL)
		}
	})
	u := &upgrade{c: cell, dir: filepath.Join(w.dir, "state")}
	if err := u.know([]string{"worker-desk"}); err != nil {
		t.Fatal(err)
	}
	if _, err := cell.lifecycle().PauseAs([]string{"worker-desk"}, upgradeOwner); err != nil {
		t.Fatal(err)
	}
	w.write("paused", "")
	for end := time.Now().Add(time.Minute); program == 0 && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		_, _ = fmt.Sscan(w.read("work"), &program)
	}
	if program == 0 || u.reopened() {
		t.Errorf("program %d is taken for a desk", program)
	}
	if startDesk(t, cell, "worker-desk"); !u.reopened() {
		t.Error("a desk that was opened is not seen")
	}
	if err := u.know([]string{"worker-desk"}); err != nil || !u.reopened() {
		t.Errorf("a later look takes a refused desk for one that worked: %v", err)
	}
}
