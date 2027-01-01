package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/medici-finance/assay/tools/desk/internal/cellop"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/loopadmin/procstate"
	"github.com/medici-finance/assay/tools/desk/internal/cellcadence"
	"github.com/medici-finance/assay/tools/desk/internal/cellscratch"
	"github.com/medici-finance/assay/tools/desk/internal/cellstop"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The whole path with the built cellctl and a stub harness: the desk starts a loop, an
// environment-cleared loop and a tmux server that leave its process group, and ends in each way a
// desk ends.

type strayFixture struct {
	*policyFixture
	t   *testing.T
	dir string // pid files
}

const strayStub = `#!/bin/bash
case "$1" in
--version) echo '2.1.278 (stub)'; exit 0;;
plugin) exit 0;;
esac
D=@D@; export D
loop='echo $$ > "$D/$N.tmp"; mv "$D/$N.tmp" "$D/$N"; while :; do sleep 0.2; done'
if [ "$DESK_LOOP" = review-desk ]; then N=second; eval "$loop"; fi
echo $PPID > "$D/supervisor"
N=loop setsid bash -c "$loop" </dev/null >/dev/null 2>&1 &
env -i N=cleared D="$D" PATH="$PATH" setsid bash -c "$loop" </dev/null >/dev/null 2>&1 &
@EXTRA@
env -u TMUX tmux -S "$D/s" -f /dev/null new-session -d "N=pane; $loop"
sleep 2.5
echo x > "$D/ready"
@END@
`

func newStrayFixture(t *testing.T, extra, end, cellEnv string) *strayFixture {
	t.Helper()
	for _, tool := range []string{"setsid", "tmux"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	f := &strayFixture{policyFixture: newPolicyFixture(t, "2.1.278"), t: t}
	f.prepareLocalLaunch(t)
	var err error
	if f.dir, err = os.MkdirTemp("/tmp", "strays-"); err != nil { // short: a socket goes here
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(f.dir) })
	stub := strings.NewReplacer("@D@", bashQuote(f.dir), "@EXTRA@", extra, "@END@", end).Replace(strayStub)
	must(t, os.WriteFile(filepath.Join(f.binDir, "claude"), []byte(stub), 0o700))
	path := filepath.Join(f.cellDir, "cell.env")
	base, err := os.ReadFile(path)
	must(t, err)
	must(t, os.WriteFile(path, append(base, []byte("\n"+cellEnv)...), 0o600))
	return f
}

func (f *strayFixture) desk(args ...string) *exec.Cmd {
	cmd := exec.Command(cellctlBinary(f.t), append([]string{"desk", "example", "worker-desk"}, args...)...)
	cmd.Env = []string{"CELLS_ROOT=" + f.cellsRoot, "CLAUDE_CONFIG_DIR=" + f.cfgDir, "PATH=" + f.binDir + ":" + os.Getenv("PATH"),
		"HOME=" + f.cellDir, "TMPDIR=" + os.TempDir(), "TERM=xterm", "CELLCTL_DESKWT=0", "ZAI_API_KEY=fixture", "KIMI_API_KEY=fixture"}
	return cmd
}

// pids waits for each named process and ends it with the test, whatever the test finds.
func (f *strayFixture) pids(names ...string) map[string]int {
	f.t.Helper()
	got := map[string]int{}
	for deadline := time.Now().Add(30 * time.Second); len(got) < len(names); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			f.t.Fatalf("started only %v of %v", got, names)
		}
		for _, n := range names {
			b, err := os.ReadFile(filepath.Join(f.dir, n))
			if pid, bad := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && bad == nil && got[n] == 0 {
				got[n] = pid
				start, _, _ := deskkit.ProcessStart(pid)
				f.t.Cleanup(func() {
					if now, gone, err := deskkit.ProcessStart(pid); err == nil && !gone && now == start {
						_ = syscall.Kill(pid, syscall.SIGKILL)
					}
				})
			}
		}
	}
	return got
}

func (f *strayFixture) ready() {
	f.t.Helper()
	for deadline := time.Now().Add(30 * time.Second); !exists(filepath.Join(f.dir, "ready")); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			f.t.Fatal("the stub harness never got ready")
		}
	}
}

func strayRunning(pid int) bool {
	_, gone, err := deskkit.ProcessStart(pid)
	return err == nil && !gone
}

func (f *strayFixture) records() []cellscratch.Record {
	f.t.Helper()
	paths, _ := filepath.Glob(filepath.Join(f.cellDir, "run", "scratch", "*", "record.json"))
	var out []cellscratch.Record
	for _, p := range paths {
		b, err := os.ReadFile(p)
		must(f.t, err)
		var r cellscratch.Record
		must(f.t, json.Unmarshal(b, &r))
		out = append(out, r)
	}
	return out
}

var strayNames = []string{"loop", "cleared", "pane"}

func TestDeskEndStopsStrays(t *testing.T) {
	const wait = `while :; do sleep 0.1; done`
	for _, tc := range []struct {
		name, end string
		sig       syscall.Signal
		code      int
	}{
		{"exits 0", "exit 0", 0, 0},
		{"fails", "exit 7", 0, 7},
		{"SIGHUP", wait, syscall.SIGHUP, 3},
		{"SIGTERM", wait, syscall.SIGTERM, 3},
		{"SIGINT", wait, syscall.SIGINT, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newStrayFixture(t, "", tc.end, "")
			cmd := f.desk("--cadence", "off")
			var out bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &out
			must(t, cmd.Start())
			pids := f.pids(strayNames...)
			f.ready()
			if tc.sig != 0 {
				must(t, cmd.Process.Signal(tc.sig))
				time.Sleep(30 * time.Millisecond)
				_ = cmd.Process.Signal(tc.sig) // a second one does not cut the stopping short
			}
			began := time.Now()
			err := cmd.Wait()
			code := cmd.ProcessState.ExitCode()
			t.Logf("exit %d, %s after its end: %v", code, time.Since(began).Round(time.Millisecond), err)
			if code != tc.code {
				t.Errorf("exit %d, want %d\n%s", code, tc.code, out.String())
			}
			for n, pid := range pids {
				if strayRunning(pid) {
					t.Errorf("%s (pid %d) outlived its desk", n, pid)
				}
			}
			if strings.Contains(out.String(), "left running") {
				t.Errorf("said something was left:\n%s", out.String())
			}
			if r := f.records(); len(r) != 1 || !r[0].Reaped || (r[0].State == "complete") != (tc.code == 0) {
				t.Errorf("scratch records %+v", r)
			}
		})
	}
}

// The window is closed under the desk, as `tmux kill-session` and a closed terminal do. The
// supervisor is left alone long enough to stop everything.
func TestDeskWindowClosedStopsStrays(t *testing.T) {
	f := newStrayFixture(t, "", `while :; do sleep 0.1; done`, "")
	window := filepath.Join(f.dir, "w")
	desk := f.desk("--cadence", "off")
	tmux := func(args ...string) *exec.Cmd {
		cmd := exec.Command("tmux", append([]string{"-S", window, "-f", "/dev/null"}, args...)...)
		cmd.Env = desk.Env
		return cmd
	}
	if out, err := tmux(append([]string{"new-session", "-d", "-s", "desk"}, desk.Args...)...).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	t.Cleanup(func() { _ = tmux("kill-server").Run() })
	pids := f.pids(append([]string{"supervisor"}, strayNames...)...)
	f.ready()
	must(t, tmux("kill-session", "-t", "desk").Run())
	began := time.Now()
	for strayRunning(pids["supervisor"]) {
		if time.Since(began) > cadenceStopWait {
			t.Fatal("the supervisor outlasted the wait `cellctl down` gives it")
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Logf("the supervisor ended %s after the window closed", time.Since(began).Round(time.Millisecond))
	for n, pid := range pids {
		if strayRunning(pid) {
			b, _ := os.ReadFile(filepath.Join(f.cellDir, "run", "desk-strays.log"))
			t.Errorf("%s (pid %d) outlived its window; the log says:\n%s", n, pid, b)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(f.cellDir, "run", "desk-strays.log")); !strings.Contains(string(b), "worker-desk [desk] stopped ") {
		t.Errorf("log: %q", b)
	}
}

// Each cadence pass ends its own strays, while the supervisor goes on.
func TestCadencePassStopsStrays(t *testing.T) {
	f := newStrayFixture(t, "", `echo "tick role=worker-desk outcome=ok swept=1 acted=1 filed=0 duration=1"; exit 0`, "")
	cmd := f.desk("--cadence", "1h")
	must(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Process.Signal(syscall.SIGTERM); _ = cmd.Wait() })
	pids := f.pids(strayNames...)
	f.ready()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		r := f.records()
		if len(r) == 1 && r[0].State != "running" {
			if !r[0].Reaped {
				t.Errorf("record %+v", r[0])
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the pass never finished: %+v", r)
		}
	}
	for n, pid := range pids {
		if strayRunning(pid) {
			t.Errorf("%s (pid %d) outlived its pass", n, pid)
		}
	}
	if !strayRunning(cmd.Process.Pid) {
		t.Error("the supervisor ended with the pass")
	}
}

// What must be left is left, said in one line, and keeps the desk's scratch from being handed on.
// A helper marked to outlive the desk is not mentioned, and changes nothing.
func TestDeskLeavesWhatItMust(t *testing.T) {
	const service = `N=service ASSAY_OUTLIVES_DESK=1 setsid bash -c "$loop" </dev/null >/dev/null 2>&1 &
`
	const hosting = `printf '#!/bin/bash\necho $$ > "$D/live.tmp"; mv "$D/live.tmp" "$D/live"\nwhile :; do sleep 0.2; done\n' > "$D/cellctl"; chmod +x "$D/cellctl"
setsid bash -c 'echo $$ > "$D/host.tmp"; mv "$D/host.tmp" "$D/host"; "$D/cellctl"; :' </dev/null >/dev/null 2>&1 &
`
	for _, tc := range []struct {
		name, extra string
		alive       []string
		held        bool
	}{
		{"marked service", service, []string{"service"}, false},
		{"host of a live desk", hosting, []string{"host", "live"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newStrayFixture(t, tc.extra, "exit 0", "")
			cmd := f.desk("--cadence", "off")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			must(t, cmd.Start())
			pids := f.pids(append(tc.alive, strayNames...)...)
			if err := cmd.Wait(); err != nil {
				t.Fatalf("the exit code changed: %v\n%s", err, stderr.String())
			}
			for _, n := range tc.alive {
				if !strayRunning(pids[n]) {
					t.Errorf("%s was stopped", n)
				}
			}
			for _, n := range strayNames {
				if strayRunning(pids[n]) {
					t.Errorf("%s outlived the desk", n)
				}
			}
			said := strings.Count(stderr.String(), "[desk] left running: ")
			r := f.records()
			if len(r) != 1 || r[0].Reaped == tc.held || (r[0].Evidence == "acknowledged") == tc.held || (said == 1) != tc.held {
				t.Errorf("said %d, records %+v\n%s", said, r, stderr.String())
			}
			if _, line, ok := strings.Cut(stderr.String(), "[desk] left"); ok {
				t.Log("[desk] left" + line)
			}
		})
	}
}

// A desk opened with `cellctl up` from inside this one, tmux server and all, outlives it.
func TestDeskOpenedFromDeskSurvives(t *testing.T) {
	f := newStrayFixture(t, `export TMUX_TMPDIR="$D"
"$CELLCTL" up example --role review-desk --no-the-desk --cockpit tmux --no-attach --cadence off </dev/null > "$D/up.log" 2>&1
tmux display-message -p '#{pid}' > "$D/server"
`, "exit 0", "ROLES=\"worker-desk review-desk\"\n")
	cmd := f.desk("--cadence", "off")
	cmd.Env = append(cmd.Env, "CELLCTL="+cellctlBinary(t))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	must(t, cmd.Start())
	t.Cleanup(func() {
		b, _ := os.ReadFile(filepath.Join(f.dir, "up.log"))
		if t.Failed() {
			t.Logf("up: %s", b)
		}
	})
	pids := f.pids(append([]string{"server", "second"}, strayNames...)...)
	// The desk that survives writes in the cell until it has ended too: that comes before the clean-up.
	parent, err := exec.Command("ps", "-o", "ppid=", "-p", strconv.Itoa(pids["second"])).Output()
	must(t, err)
	second, err := strconv.Atoi(strings.TrimSpace(string(parent)))
	must(t, err)
	t.Cleanup(func() {
		_ = syscall.Kill(pids["second"], syscall.SIGKILL)
		for deadline := time.Now().Add(30 * time.Second); strayRunning(second); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Error("the surviving desk did not end")
				return
			}
		}
	})
	if err := cmd.Wait(); err != nil {
		t.Fatalf("%v\n%s", err, stderr.String())
	}
	for n, pid := range pids {
		if want := n == "server" || n == "second"; strayRunning(pid) != want {
			t.Errorf("%s (pid %d) running: %v, want %v", n, pid, !want, want)
		}
	}
	if strings.Contains(stderr.String(), "[desk] left running") {
		t.Errorf("a desk opened on purpose was reported:\n%s", stderr.String())
	}
}

// A nested managed task whose supervisor died with the harness is the desk's to end.
func TestNestedTaskEndsWithDesk(t *testing.T) {
	f := newStrayFixture(t, `"$CELLCTL" scratch example run --session s --task t --source "$REPO" --revision HEAD -- env N=nested bash -c "$loop" </dev/null >/dev/null 2>&1 &
`, "exit 0", "")
	cmd := f.desk("--cadence", "off")
	cmd.Env = append(cmd.Env, "CELLCTL="+cellctlBinary(t), "REPO="+f.repoDir)
	must(t, cmd.Start())
	pids := f.pids(append([]string{"nested"}, strayNames...)...)
	must(t, cmd.Wait())
	for n, pid := range pids {
		if strayRunning(pid) {
			t.Errorf("%s (pid %d) outlived its desk", n, pid)
		}
	}
}

// While a nested task's own supervisor lives, all of the task is left, what it detached too.
func TestNestedLiveTaskLeft(t *testing.T) {
	f := newStrayFixture(t, `export loop
setsid "$CELLCTL" scratch example run --session s --task t --source "$REPO" --revision HEAD -- bash -c '(N=daemon setsid bash -c "$loop" </dev/null >/dev/null 2>&1 &); N=task; eval "$loop"' </dev/null >/dev/null 2>&1 &
`, "exit 0", "")
	cmd := f.desk("--cadence", "off")
	cmd.Env = append(cmd.Env, "CELLCTL="+cellctlBinary(t), "REPO="+f.repoDir)
	must(t, cmd.Start())
	pids := f.pids(append([]string{"daemon", "task"}, strayNames...)...)
	must(t, cmd.Wait())
	for n, pid := range pids {
		if want := n == "daemon" || n == "task"; strayRunning(pid) != want {
			t.Errorf("%s (pid %d) running: %v, want %v", n, pid, !want, want)
		}
	}
}

const stubbornStray = `env -i N=stubborn D="$D" PATH="$PATH" setsid bash -c "trap '' TERM HUP INT; $loop" </dev/null >/dev/null 2>&1 &
`

// A supervisor killed in the middle of stopping has written down what it was stopping.
func TestDeskKilledWhileStopping(t *testing.T) {
	f := newStrayFixture(t, stubbornStray, "exit 0", "")
	cmd := f.desk("--cadence", "off")
	must(t, cmd.Start())
	pids := f.pids(append([]string{"stubborn"}, strayNames...)...)
	f.ready()
	for deadline := time.Now().Add(10 * time.Second); strayRunning(pids["loop"]) && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	must(t, cmd.Process.Kill())
	_ = cmd.Wait()
	if !strayRunning(pids["stubborn"]) {
		t.Skip("it was stopped before the supervisor could be killed")
	}
	c := &Cell{Name: "example", Dir: f.cellDir, Kind: "house"}
	var out bytes.Buffer
	if err := c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: strings.NewReader("y\n"), Out: &out}); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if strayRunning(pids["stubborn"]) {
		t.Errorf("the next launch did not find it:\n%s", out.String())
	}
}

// On a terminal, a stop that takes a while says so.
func TestDeskSaysItIsStopping(t *testing.T) {
	f := newStrayFixture(t, stubbornStray, "exit 0", "")
	desk := f.desk("--cadence", "off")
	tmux := func(args ...string) string {
		cmd := exec.Command("tmux", append([]string{"-S", filepath.Join(f.dir, "w"), "-f", "/dev/null"}, args...)...)
		cmd.Env = desk.Env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		return string(out)
	}
	tmux(append([]string{"new-session", "-d", "-x", "200", "-s", "desk"}, desk.Args...)...)
	t.Cleanup(func() { _ = exec.Command("tmux", "-S", filepath.Join(f.dir, "w"), "kill-server").Run() })
	tmux("set-option", "-t", "desk", "remain-on-exit", "on")
	pids := f.pids(append([]string{"supervisor", "stubborn"}, strayNames...)...)
	for deadline := time.Now().Add(20 * time.Second); strayRunning(pids["supervisor"]); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the desk never ended")
		}
	}
	if text := tmux("capture-pane", "-p", "-t", "desk"); strings.Count(text, "[desk] stopping what this desk left running") != 1 {
		t.Errorf("the terminal shows:\n%s", text)
	}
	if strayRunning(pids["stubborn"]) {
		t.Error("it was not stopped")
	}
}

// A helper marked by hand keeps running, and nothing it is tied to makes the next launch refuse:
// not a script that still waits for it, nor the process group of a harness that is gone.
func TestMarkedHelperNeverRefusesLaunch(t *testing.T) {
	launch := func(t *testing.T, c *Cell, pids map[string]int) {
		var out bytes.Buffer
		if err := c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: strings.NewReader("y\n"), Out: &out}); err != nil {
			t.Errorf("the launch was refused: %v\n%s", err, out.String())
		}
		if strings.Contains(out.String(), "orphan pid="+strconv.Itoa(pids["helper"])+" ") || !strayRunning(pids["helper"]) {
			t.Errorf("the helper was offered or stopped:\n%s", out.String())
		}
	}
	t.Run("starter waits", func(t *testing.T) {
		f := newStrayFixture(t, `export loop; setsid bash -c 'echo $$ > "$D/starter.tmp"; mv "$D/starter.tmp" "$D/starter"; N=helper ASSAY_OUTLIVES_DESK=1 bash -c "$loop" & wait' </dev/null >/dev/null 2>&1 &
`, "exit 0", "")
		cmd := f.desk("--cadence", "off")
		must(t, cmd.Start())
		pids := f.pids(append([]string{"starter", "helper"}, strayNames...)...)
		must(t, cmd.Wait())
		launch(t, &Cell{Name: "example", Dir: f.cellDir, Kind: "house"}, pids)
	})
	t.Run("group of a dead harness", func(t *testing.T) {
		f := newStrayFixture(t, `N=helper ASSAY_OUTLIVES_DESK=1 bash -c "$loop" </dev/null >/dev/null 2>&1 &
`, `while :; do sleep 0.1; done`, "")
		cmd := f.desk("--cadence", "off")
		must(t, cmd.Start())
		pids := f.pids(append([]string{"helper"}, strayNames...)...)
		f.ready()
		must(t, cmd.Process.Kill())
		_ = cmd.Wait()
		harness := f.records()[0].ChildGroup
		must(t, syscall.Kill(harness, syscall.SIGKILL)) // the leader alone, not its group
		for deadline := time.Now().Add(5 * time.Second); strayRunning(harness); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("the harness never ended")
			}
		}
		time.Sleep(300 * time.Millisecond) // the command it was waiting for ends too
		launch(t, &Cell{Name: "example", Dir: f.cellDir, Kind: "house"}, pids)
	})
}

// What one step leaves and the next one stops is not said to run on.
func TestReconcileNamesOnlyWhatStillRuns(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	f := newStrayFixture(t, `setsid python3 -c 'import os,socket,time
s=socket.socket(); s.bind(("127.0.0.1",0)); s.listen(1)
p=os.environ["D"]+"/listener"
open(p+".tmp","w").write(str(os.getpid())); os.rename(p+".tmp",p)
time.sleep(300)' </dev/null >/dev/null 2>&1 &
`, `while :; do sleep 0.1; done`, "")
	c, pids := f.killedDesk("listener")
	var out bytes.Buffer
	said := captureStdout(t, func() {
		if err := c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: strings.NewReader("y\n"), Out: &out}); err != nil {
			t.Fatalf("%v\n%s", err, out.String())
		}
	})
	if strayRunning(pids["listener"]) {
		t.Fatal("the marked listener was not stopped, as an orphan is")
	}
	if strings.Contains(said, "left running") {
		t.Errorf("said of a process that was stopped:\n%s", said)
	}
}

// A mark set by hand is for one helper, not for the services and desks a marked shell starts.
func TestStampDropsHandSetMark(t *testing.T) {
	c := &Cell{Name: "fixture", Dir: "/cells/fixture"}
	for _, role := range []string{"comms", "worker-desk"} {
		for _, kv := range c.stampCellMarker([]string{"ASSAY_OUTLIVES_DESK=1"}, role) {
			if v, ok := strings.CutPrefix(kv, "ASSAY_OUTLIVES_DESK="); ok && v != cellstop.MarkedByCellctl {
				t.Errorf("%s: %s", role, kv)
			}
		}
		if env := c.stampCellMarker(nil, role); len(env) != 3 {
			t.Errorf("%s: a mark out of nothing: %v", role, env)
		}
	}
}

// A listener whose environment names no cell is the only thing the kept record still proves. It is
// left, and named, whether or not there is a record to clear: the file goes with the launch.
func TestKeptListenerAloneIsNamed(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	f := newStrayFixture(t, `env -i D="$D" PATH="$PATH" setsid python3 -c 'import os,socket,time
s=socket.socket(); s.bind(("127.0.0.1",0)); s.listen(1)
p=os.environ["D"]+"/listener"
open(p+".tmp","w").write(str(os.getpid())); os.rename(p+".tmp",p)
time.sleep(300)' </dev/null >/dev/null 2>&1 &
`, `while :; do sleep 0.1; done`, "")
	c, pids := f.killedDesk("listener")
	_ = exec.Command("tmux", "-S", filepath.Join(f.dir, "s"), "kill-server").Run()
	for _, n := range strayNames {
		_ = syscall.Kill(pids[n], syscall.SIGKILL)
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if p := c.reconcileInventory([]string{"worker-desk"}, nil); len(p.stoppable()) == 0 {
			break // and so have the commands they were waiting for
		}
		if time.Now().After(deadline) {
			t.Fatal("the others did not end")
		}
	}
	want := "[reconcile] worker-desk: left running: \"python3\" (pid " + strconv.Itoa(pids["listener"]) + "), started by an earlier desk: "
	kept := c.keptStraysPath("worker-desk")
	good, err := os.ReadFile(kept)
	must(t, err)
	launch := func(state string) string {
		t.Helper()
		var out bytes.Buffer
		said := captureStdout(t, func() {
			if err := c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: strings.NewReader("y\n"), Out: &out}); err != nil {
				t.Fatalf("%s: %v\n%s", state, err, out.String())
			}
		})
		if !strayRunning(pids["listener"]) {
			t.Fatalf("%s: the listener was stopped", state)
		}
		return out.String() + said
	}
	if said := launch("a record to clear"); strings.Count(said, want) != 1 {
		t.Errorf("with a record to clear:\n%s", said)
	}
	must(t, os.WriteFile(kept, good, 0o600))
	if said := launch("nothing to clear"); strings.Count(said, want) != 1 {
		t.Errorf("with nothing to clear:\n%s", said)
	}
	// A file that cannot be used is not passed over either.
	must(t, os.WriteFile(kept, good[:len(good)/2], 0o600))
	if said := launch("a damaged file"); !strings.Contains(said, "[reconcile] worker-desk: could not check what an earlier desk left running: ") {
		t.Errorf("with a damaged file:\n%s", said)
	}
	other := f.records()[0]
	id := other.ID
	other.ID, other.Task = "task-of-another-role", "review-desk"
	record, err := json.Marshal(other)
	must(t, err)
	must(t, os.Mkdir(filepath.Join(f.cellDir, "run", "scratch", other.ID), 0o700))
	must(t, os.WriteFile(filepath.Join(f.cellDir, "run", "scratch", other.ID, "record.json"), record, 0o600))
	must(t, os.WriteFile(kept, []byte(strings.Replace(string(good), id, other.ID, 1)), 0o600))
	if said := launch("another run's file"); !strings.Contains(said, "not about a run of this role") {
		t.Errorf("with another run's file:\n%s", said)
	}
}

// endOthers ends what the kept record does not prove alone, and clears the record when told to.
func (f *strayFixture) endOthers(c *Cell, pids map[string]int, clearRecord bool) {
	f.t.Helper()
	_ = exec.Command("tmux", "-S", filepath.Join(f.dir, "s"), "kill-server").Run()
	for _, n := range strayNames {
		if n != "cleared" {
			_ = syscall.Kill(pids[n], syscall.SIGKILL)
		}
	}
	for deadline := time.Now().Add(10 * time.Second); len(c.reconcileInventory([]string{"worker-desk"}, nil).Orphans) > 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			f.t.Fatal("the others did not end")
		}
	}
	c.keptTold = nil // that was this test's look, not a launch's
	if clearRecord {
		must(f.t, c.clearCadence("worker-desk", true, true))
	}
}

func launchSays(t *testing.T, c *Cell) string {
	t.Helper()
	var out bytes.Buffer
	return captureStdout(t, func() {
		if err := c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: strings.NewReader("y\n"), Out: &out}); err != nil {
			t.Fatalf("%v\n%s", err, out.String())
		}
	}) + out.String()
}

const rawName = "x\x1b[2J" // clears the screen where it is printed as it is

// A process chooses its name. Wherever the question, the commands or the evidence show it, it is quoted.
func TestReconcileQuotesNames(t *testing.T) {
	c := reconcileCell(t)
	o := cellstop.Marked{PID: 1 << 29, Start: "1", Role: "worker-desk", Parent: 1, Orphan: true, Identity: "Fri Jan 1 10:00:00 2027 " + rawName}
	w := o
	w.PID, w.Watched = o.PID+1, true
	plan := &reconcilePlan{Orphans: []cellstop.Marked{o}, Watched: []cellstop.Marked{w}}
	for name, show := range map[string]func(io.Writer){
		"the question": func(out io.Writer) { plan.print(out, c) },
		"the commands": func(out io.Writer) { plan.printCommands(out, c) },
	} {
		var out bytes.Buffer
		show(&out)
		if strings.Contains(out.String(), "\x1b") || strings.Count(out.String(), `"Fri Jan 1 10:00:00 2027 x\x1b[2J"`) != 2 {
			t.Errorf("%s: %q", name, out.String())
		}
	}
	// What keeps a record alive is named as evidence. ps, as macOS has it, shows a name as it is.
	ps, err := exec.LookPath("ps")
	must(t, err)
	bin := t.TempDir()
	must(t, os.WriteFile(filepath.Join(bin, "ps"), []byte("#!/bin/sh\n"+ps+" \"$@\" | sed 's/ sleep$/ x\x1b[2J/'\n"), 0o700))
	leader := exec.Command("/bin/sh", "-c", "sleep 60 >/dev/null 2>&1 & echo $!")
	leader.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	member, err := leader.Output()
	must(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(member)))
	must(t, err)
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	child := exec.Command("sleep", "60")
	child.Env = append(os.Environ(), c.cellMarker().Env("worker-desk")...)
	must(t, child.Start())
	t.Cleanup(func() { _, _ = child.Process.Kill(), child.Wait() })
	time.Sleep(200 * time.Millisecond) // past exec
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	writeStale(t, c, "worker-desk", deadPID(t), "1.000000", leader.Process.Pid, "2.000000")
	var out bytes.Buffer
	c.reconcileInventory([]string{"worker-desk"}, nil).print(&out, c)
	if strings.Contains(out.String(), "\x1b") || strings.Count(out.String(), `x\x1b[2J")`) != 2 {
		t.Errorf("the evidence: %q", out.String())
	}
}

// The name of a run's folder is one name: "." and ".." are folders, and no run's.
func TestRunIDIsNoOtherFolder(t *testing.T) {
	c := reconcileCell(t)
	for id, dir := range map[string]string{".": "run/scratch", "..": "run"} {
		must(t, os.MkdirAll(filepath.Join(c.Dir, "run", "scratch"), 0o700))
		must(t, os.WriteFile(filepath.Join(c.Dir, dir, "record.json"), []byte(`{"id":"`+id+`","task":"worker-desk"}`), 0o600))
		if err := c.ranAs("worker-desk")(id); !errors.Is(err, cellstop.ErrUnusable) {
			t.Errorf("%q passes for a run: %v", id, err)
		}
	}
	keptOf(t, c, keptLoop, "/bin/bash")
	kept := c.keptStraysPath("worker-desk")
	b, err := os.ReadFile(kept)
	must(t, err)
	must(t, os.WriteFile(kept, bytes.Replace(b, []byte("task-killed"), []byte("."), 1), 0o600))
	if !c.shelveKept(kept) || exists(filepath.Join(c.Dir, "run", "scratch", "strays.json")) {
		t.Error("its record was put beside the runs")
	}
}

// A listener whose environment is empty runs beneath a shell that carries the marker. The shell is
// stopped as an orphan; the listener runs on and is named for itself.
func TestKeptStrayBeneathMarkedIsNamed(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	f := newStrayFixture(t, `cat > "$D/listen.py" <<X
import os,socket,time
s=socket.socket(); s.bind(("127.0.0.1",0)); s.listen(1)
p="$D/listener"
open(p+".tmp","w").write(str(os.getpid())); os.rename(p+".tmp",p)
time.sleep(300)
X
setsid bash -c 'echo $$ > "$D/top.tmp"; mv "$D/top.tmp" "$D/top"; env -i `+python+` "$D/listen.py"; :' </dev/null >/dev/null 2>&1 &
`, `while :; do sleep 0.1; done`, "")
	c, pids := f.killedDesk("listener", "top")
	said := launchSays(t, c)
	if strayRunning(pids["top"]) || !strayRunning(pids["listener"]) {
		t.Fatalf("top runs %v, listener runs %v\n%s", strayRunning(pids["top"]), strayRunning(pids["listener"]), said)
	}
	if !strings.Contains(said, "left running: ") || !strings.Contains(said, "(pid "+strconv.Itoa(pids["listener"])+")") {
		t.Errorf("the listener is not named:\n%s", said)
	}
}

// ps cannot be run. What is kept is named all the same, and the record outlives the launch.
func TestKeptStraysWithoutProcessListing(t *testing.T) {
	f := newStrayFixture(t, "", `while :; do sleep 0.1; done`, "")
	c, pids := f.killedDesk()
	f.endOthers(c, pids, true)
	path := os.Getenv("PATH")
	t.Setenv("PATH", "/nonexistent")
	said := launchSays(t, c)
	if !strings.Contains(said, "worker-desk: could not check what an earlier desk left running") || !strings.Contains(said, "pid "+strconv.Itoa(pids["cleared"])+" ") {
		t.Errorf("without a process listing:\n%s", said)
	}
	t.Setenv("PATH", path)
	watchOnce(t, c)
	c.keptTold = nil
	if said := launchSays(t, c); !strings.Contains(said, "pid "+strconv.Itoa(pids["cleared"])+" ") {
		t.Errorf("the next launch does not find it any more:\n%s", said)
	}
	watchOnce(t, c)
	if files := c.keptFiles("worker-desk"); len(files) > 1 {
		t.Errorf("records that were read stay: %v", files)
	}
}

// watchOnce starts the watch of a desk of worker-desk, which is what takes the old record's place.
func watchOnce(t *testing.T, c *Cell) {
	t.Helper()
	lease, err := c.admitRole("worker-desk", false)
	must(t, err)
	c.cadenceLease = lease
	defer func() { _ = lease.Close(); c.cadenceLease = nil }()
	scratch, _, err := c.beginScratch("worker-desk", []string{"ASSAY_SOURCE_REVISION=r"})
	must(t, err)
	child := exec.Command("/bin/sleep", "60")
	must(t, child.Start())
	c.watchStrays(scratch, child.Process.Pid)
	_ = child.Process.Kill()
	_ = child.Wait()
	c.stopStrays(scratch)
	must(t, scratch.run.Close())
	must(t, scratch.store.Close())
}

// A process may give itself a blank name, and ps then does not list it.
func TestKeptStrayWithBlankNameIsListed(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	f := newStrayFixture(t, `cat > "$D/blank.py" <<X
import os,ctypes,time
ctypes.CDLL(None).prctl(15,b" ",0,0,0)
p="$D/blank"
open(p+".tmp","w").write(str(os.getpid())); os.rename(p+".tmp",p)
time.sleep(300)
X
env -i PATH="$PATH" setsid python3 "$D/blank.py" </dev/null >/dev/null 2>&1 &
`, `while :; do sleep 0.1; done`, "")
	c, pids := f.killedDesk("blank")
	said := launchSays(t, c)
	if !strings.Contains(said, "orphan pid="+strconv.Itoa(pids["blank"])+" ") || strayRunning(pids["blank"]) {
		t.Errorf("runs %v\n%s", strayRunning(pids["blank"]), said)
	}
}

// A task nested in the desk may carry the role's name, and is younger than the desk's own run.
func TestKeptStraysBesideTaskNamedAsRole(t *testing.T) {
	f := newStrayFixture(t, "", `while :; do sleep 0.1; done`, "")
	c, pids := f.killedDesk()
	out, err := exec.Command(cellctlBinary(t), "--cells-root", f.cellsRoot, "scratch", "example", "run", "--session", "s", "--task", "worker-desk",
		"--source", f.repoDir, "--revision", "HEAD", "--", "true").CombinedOutput()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if said := launchSays(t, c); strayRunning(pids["cleared"]) {
		t.Errorf("not stopped:\n%s", said)
	}
}

// The record cannot be read when the question is asked, and can once it is answered. What only the
// last look found is named too, before the record goes.
func TestKeptStraysFoundAfterTheAnswer(t *testing.T) {
	f := newStrayFixture(t, "", `while :; do sleep 0.1; done`, "")
	c, pids := f.killedDesk()
	f.endOthers(c, pids, false)
	kept := c.keptStraysPath("worker-desk")
	must(t, os.Rename(kept, kept+"-away"))
	var out bytes.Buffer
	said := captureStdout(t, func() {
		in := &answer{text: strings.NewReader("y\n"), first: func() { must(t, os.Rename(kept+"-away", kept)) }}
		if err := c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: in, Out: &out}); err != nil {
			t.Fatalf("%v\n%s", err, out.String())
		}
	}) + out.String()
	if !strayRunning(pids["cleared"]) || !strings.Contains(said, "left running: pid "+strconv.Itoa(pids["cleared"])+" ") {
		t.Errorf("runs %v, and is not named:\n%s", strayRunning(pids["cleared"]), said)
	}
}

// twoKept is a killed desk that left two loops only its record proves: cleared, and top with sub
// beneath it.
func twoKept(t *testing.T) (*strayFixture, *Cell, map[string]int) {
	t.Helper()
	f := newStrayFixture(t, `env -i D="$D" PATH="$PATH" setsid bash -c 'echo $$ > "$D/top.tmp"; mv "$D/top.tmp" "$D/top"; bash -c "echo \$\$ > $D/sub.tmp; mv $D/sub.tmp $D/sub; while :; do sleep 0.2; done" & while :; do sleep 0.2; done' </dev/null >/dev/null 2>&1 &
`, `while :; do sleep 0.1; done`, "")
	c, pids := f.killedDesk("top", "sub")
	f.endOthers(c, pids, false)
	return f, c, pids
}

func runsAndNamed(t *testing.T, pids map[string]int, said string, left ...string) {
	t.Helper()
	for _, n := range []string{"cleared", "top", "sub"} {
		want := slices.Contains(left, n)
		if strayRunning(pids[n]) != want {
			t.Errorf("%s (pid %d) running: %v, want %v\n%s", n, pids[n], !want, want, said)
		}
		if want && !strings.Contains(said, "(pid "+strconv.Itoa(pids[n])+")") {
			t.Errorf("%s (pid %d) is not named:\n%s", n, pids[n], said)
		}
	}
}

// Nobody agreed to end cleared, nor sub, which runs beneath one that was agreed to. Both are left
// and named, in what the caller gave to write to, and the rest is cleared.
func TestKeptStraysNobodyAgreedToAreLeft(t *testing.T) {
	_, c, pids := twoKept(t)
	plan := c.reconcileInventory([]string{"worker-desk"}, nil)
	plan.spare = func(o cellstop.Marked) bool { return o.PID == pids["cleared"] || o.PID == pids["sub"] }
	var out bytes.Buffer
	stdout := captureStdout(t, func() { must(t, c.reconcileApply(plan, []string{"worker-desk"}, nil, &out)) })
	runsAndNamed(t, pids, out.String(), "cleared", "sub")
	if stdout != "" {
		t.Errorf("written past the given writer:\n%s", stdout)
	}
}

// An orphan that nobody agreed to end stops the apply before anything kept is signalled.
func TestSparedOrphanComesBeforeKeptStrays(t *testing.T) {
	_, c, pids := twoKept(t)
	plan := c.reconcileInventory([]string{"worker-desk"}, nil)
	plan.Orphans = append(plan.Orphans, cellstop.Marked{PID: 1 << 29, Start: "1", Role: "worker-desk", Orphan: true})
	plan.spare = func(o cellstop.Marked) bool { return !o.Watched }
	if err := c.reconcileApply(plan, []string{"worker-desk"}, nil, io.Discard); !errors.Is(err, errSpared) {
		t.Errorf("%v", err)
	}
	for n := range map[string]int{"cleared": 0, "top": 0, "sub": 0} {
		if !strayRunning(pids[n]) {
			t.Errorf("%s was stopped", n)
		}
	}
}

// The record proves one of them only once the question is answered: that one was not in it.
func TestKeptStrayProvenAfterTheAnswerIsLeft(t *testing.T) {
	_, c, pids := twoKept(t)
	kept := c.keptStraysPath("worker-desk")
	whole, err := os.ReadFile(kept)
	must(t, err)
	var record map[string]any
	must(t, json.Unmarshal(whole, &record))
	record["seen"] = slices.DeleteFunc(record["seen"].([]any), func(e any) bool {
		b, _ := json.Marshal(e)
		return strings.Contains(string(b), `"pid":`+strconv.Itoa(pids["cleared"])+",") || strings.Contains(string(b), `"pid":`+strconv.Itoa(pids["cleared"])+"}")
	})
	part, err := json.Marshal(record)
	must(t, err)
	must(t, os.WriteFile(kept, part, 0o600))
	var out bytes.Buffer
	in := &answer{text: strings.NewReader("y\n"), first: func() {
		if asked := out.String(); strings.Contains(asked, "pid="+strconv.Itoa(pids["cleared"])+" ") || !strings.Contains(asked, "pid="+strconv.Itoa(pids["top"])+" ") {
			t.Errorf("the question is not about top alone:\n%s", asked)
		}
		must(t, os.WriteFile(kept, whole, 0o600))
	}}
	if err := c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: in, Out: &out}); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	runsAndNamed(t, pids, out.String(), "cleared")
}

// The summary of an up plan names what its apply stops, and the apply stops no other.
func TestUpPlanNamesKeptStrays(t *testing.T) {
	_, c, pids := twoKept(t)
	probes, plan := c.probeUpRoles([]string{"worker-desk"}, nil)
	actions, _ := c.upActions(probes, commsStale(plan))
	if len(actions) != 1 {
		t.Fatalf("actions %+v", actions)
	}
	a := actions[0]
	for _, n := range []string{"cleared", "top"} {
		if !strings.Contains(a.Summary, "pid "+strconv.Itoa(pids[n])+" (") {
			t.Errorf("%s (pid %d) is not in %q", n, pids[n], a.Summary)
		}
	}
	cleared := leftKey("worker-desk") + strconv.Itoa(pids["cleared"])
	with := len(a.Preconditions)
	a.Preconditions = slices.DeleteFunc(a.Preconditions, func(p cellop.Precondition) bool { return p.Key == cleared })
	if len(a.Preconditions) != with-1 {
		t.Fatalf("the action does not carry %s: %+v", cleared, a.Preconditions)
	}
	said := captureStdout(t, func() {
		if _, err := upVerb(nil, false).Run(c, a); err != nil {
			t.Error(err)
		}
	})
	runsAndNamed(t, pids, said, "cleared")
}

// A process chooses its name. One whose name reads like the mention of another puts that one into no
// plan: what the plan carries counts, and not its words.
func TestUpPlanIsNotReadFromNames(t *testing.T) {
	c := reconcileCell(t)
	kept := c.keptStraysPath("worker-desk")
	late := keptOf(t, c, keptLoop, "/bin/bash")[0]
	both, err := os.ReadFile(kept)
	must(t, err)
	liar := filepath.Join(t.TempDir(), fmt.Sprintf("pid %d (", late)) // at most 15 letters, as the kernel keeps
	bash, err := os.ReadFile("/bin/bash")
	must(t, err)
	must(t, os.WriteFile(liar, bash, 0o700))
	named := keptOf(t, c, keptLoop, liar)[0]
	probes, plan := c.probeUpRoles([]string{"worker-desk"}, nil)
	actions, _ := c.upActions(probes, commsStale(plan))
	if len(actions) != 1 || !strings.Contains(actions[0].Summary, fmt.Sprintf("pid %d (", late)) {
		t.Fatalf("the name is not in the plan: %+v", actions)
	}
	// Only now does the record prove the other one too.
	start, _, err := deskkit.ProcessStart(named)
	must(t, err)
	must(t, os.WriteFile(kept, bytes.Replace(both, []byte(`"seen":[`), fmt.Appendf(nil, `"seen":[{"pid":%d,"start":%q},`, named, start), 1), 0o600))
	said := captureStdout(t, func() {
		_, err := upVerb(nil, false).Run(c, actions[0])
		must(t, err)
	})
	if strayRunning(named) || !strayRunning(late) || !strings.Contains(said, "(pid "+strconv.Itoa(late)+")") {
		t.Errorf("the named one runs %v, the other %v:\n%s", strayRunning(named), strayRunning(late), said)
	}
}

// A leftover that ends before the apply makes no plan stale; a pid that is another process's does.
func TestUpPlanMeasuresLeftovers(t *testing.T) {
	c := reconcileCell(t)
	pid := keptOf(t, c, keptLoop, "/bin/bash")[0]
	probes, plan := c.probeUpRoles([]string{"worker-desk"}, nil)
	actions, _ := c.upActions(probes, commsStale(plan))
	if len(actions) != 1 || len(plannedLeft("worker-desk", actions[0])) != 1 {
		t.Fatalf("actions %+v", actions)
	}
	same := func(when string, want bool) {
		t.Helper()
		now, err := upVerb(nil, false).Measure(c, actions[0])
		if must(t, err); slices.Equal(now, actions[0].Preconditions) != want {
			t.Errorf("%s: measured %v, planned %v", when, now, actions[0].Preconditions)
		}
	}
	same("it runs", true)
	_ = syscall.Kill(pid, syscall.SIGKILL)
	for strayRunning(pid) {
		time.Sleep(10 * time.Millisecond)
	}
	same("it has ended", true)
	actions[0].Preconditions = append(actions[0].Preconditions[:2], cellop.Precondition{Key: leftKey("worker-desk") + strconv.Itoa(os.Getpid()), Value: "1"})
	same("its pid is another's", false)
}

// What only the record proves is in the question of an upgrade. One that no yes was for is waited
// for and not ended, as any other program there.
func TestUpgradeNamesKeptStrays(t *testing.T) {
	a := cellstop.Marked{PID: 1 << 29, Start: "1", Role: "worker-desk", Orphan: true, Watched: true}
	b := a
	b.PID++
	u := &upgrade{}
	u.leftBy(&reconcilePlan{Watched: []cellstop.Marked{a, b}})
	if len(u.left) != 2 {
		t.Fatalf("the question names %v", u.left)
	}
	u.st.Ends = []string{u.left[0].key()}
	late, may := u.late()
	if len(late) != 1 || late[0].PID != b.PID || !may[u.left[0].key()] || may[late[0].key()] {
		t.Errorf("late %v, may %v", late, may)
	}
}

// A member of a dead harness's group that has ended since it was listed keeps no record alive.
func TestEndedGroupMemberKeepsNoRecordAlive(t *testing.T) {
	runs := liveChild(t).Process.Pid
	_, rest, _ := reconcileCell(t).addKeptStrays(nil, map[int][]cellstop.Unattributed{9: {{PID: deadPID(t)}, {PID: runs}}}, nil, nil)
	if len(rest[9]) != 1 || rest[9][0].PID != runs {
		t.Errorf("left %v, want only %d", rest[9], runs)
	}
}

// keptOf is what a killed desk of worker-desk left: processes that only its record proves, one for
// each program, which runs script.
func keptOf(t *testing.T, c *Cell, script string, programs ...string) (pids []int) {
	t.Helper()
	writeStale(t, c, "worker-desk", deadPID(t), "1.000000", deadPID(t), "2.000000")
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	must(t, err)
	var seen []cellstop.Seen
	for _, program := range programs {
		cmd := exec.Command(program, "-c", script)
		cmd.Env = []string{"PATH=/usr/bin:/bin"}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		must(t, cmd.Start())
		ended := make(chan struct{})
		go func() { _ = cmd.Wait(); close(ended) }()
		t.Cleanup(func() { _ = cmd.Process.Kill(); <-ended })
		start, _, err := deskkit.ProcessStart(cmd.Process.Pid)
		must(t, err)
		pids = append(pids, cmd.Process.Pid)
		seen = append(seen, cellstop.Seen{PID: cmd.Process.Pid, Start: start})
	}
	time.Sleep(200 * time.Millisecond) // past exec
	raw, err := json.Marshal(map[string]any{"nonce": "task-killed", "boot": strings.TrimSpace(string(boot)), "seen": seen})
	must(t, err)
	must(t, os.WriteFile(c.keptStraysPath("worker-desk"), raw, 0o600))
	run := filepath.Join(c.Dir, "run", "scratch", "task-killed")
	must(t, os.MkdirAll(run, 0o700))
	must(t, os.WriteFile(filepath.Join(run, "record.json"), []byte(`{"id":"task-killed","task":"worker-desk"}`), 0o600))
	return pids
}

// Neither the plan of up nor an upgrade names a helper known by name that stays. The next launch
// does, also when nothing else was left.
func TestKeptHelperIsNamedAfterApply(t *testing.T) {
	const loop = `while :; do sleep 0.2; done`
	path := os.Getenv("PATH")
	for name, apply := range map[string]func(t *testing.T, programs ...string) (*Cell, []int){
		"up": func(t *testing.T, programs ...string) (*Cell, []int) {
			c := reconcileCell(t)
			pids := keptOf(t, c, loop, programs...)
			probes, plan := c.probeUpRoles([]string{"worker-desk"}, nil)
			actions, _ := c.upActions(probes, commsStale(plan))
			if len(actions) != 1 {
				t.Fatalf("actions %+v", actions)
			}
			_, err := upVerb(nil, false).Run(c, actions[0])
			must(t, err)
			return c, pids
		},
		"upgrade": func(t *testing.T, programs ...string) (*Cell, []int) {
			w := newUpgradeWorld(t, "gitlab")
			w.programs()
			pids := keptOf(t, w.cell(), loop, programs...)
			if err := w.types("y\n", false); err != nil {
				t.Fatalf("%v\n%s", err, w.said)
			}
			return w.cell(), pids
		},
	} {
		t.Run(name, func(t *testing.T) {
			agent := filepath.Join(t.TempDir(), "gpg-agent")
			bash, err := os.ReadFile("/bin/bash")
			must(t, err)
			must(t, os.WriteFile(agent, bash, 0o700))
			c, pids := apply(t, "/bin/bash", agent)
			if strayRunning(pids[0]) || !strayRunning(pids[1]) {
				t.Fatalf("the loop runs %v, the helper runs %v", strayRunning(pids[0]), strayRunning(pids[1]))
			}
			t.Setenv("PATH", path)
			c.keptTold = nil // the launch is another process
			if said := launchSays(t, c); !strings.Contains(said, "(pid "+strconv.Itoa(pids[1])+")") {
				t.Errorf("the helper is never named:\n%s", said)
			}
		})
	}
}

// A loop that only the record proves shows up after the yes of an upgrade. It is waited for, and
// named once with what ends it, however many commands it starts meanwhile.
func TestUpgradeNamesLateLoopOnce(t *testing.T) {
	w := newUpgradeWorld(t, "gitlab")
	w.programs()
	pids := keptOf(t, w.cell(), `while :; do sleep 0.05; done`, "/bin/bash")
	w.sh(w.dir, "mv", "cells/acme/run/cadence/worker-desk", "ends-at-cellctl-down")
	said := make(chan string, 1)
	go func() {
		w.said1("I wait for this")
		time.Sleep(2 * time.Second)
		said <- w.read("out")
		_ = syscall.Kill(pids[0], syscall.SIGKILL)
	}()
	if err := w.types("y\n", false); err != nil {
		t.Fatalf("%v\n%s", err, w.said)
	}
	loop := strconv.Itoa(pids[0])
	if out := <-said; strings.Count(out, "I wait for this") != 1 || !strings.Contains(out, "kill "+loop+"\n") || !strings.Contains(out, "pid "+loop+", since ") {
		t.Errorf("said:\n%s", out)
	}
}

// keptOfDead is keptOf with the scratch task of that desk, which still says "running".
func keptOfDead(t *testing.T, c *Cell, script string, programs ...string) (id string, pids []int) {
	t.Helper()
	root := filepath.Join(c.Dir, "run", "scratch")
	must(t, os.MkdirAll(root, 0o700))
	id, pids = plantDeadDesk(t, root), keptOf(t, c, script, programs...)
	kept := c.keptStraysPath("worker-desk")
	b, err := os.ReadFile(kept)
	must(t, err)
	must(t, os.WriteFile(kept, bytes.Replace(b, []byte("task-killed"), []byte(id), 1), 0o600))
	return id, pids
}

const keptLoop = `while :; do sleep 0.2; done`

// A process that only the kept record proves names no task and uses no file of one. Its desk is not
// recorded as ended while it runs, and a released task is not swept: not before the next launch
// has named it, and not after that launch has put the record away.
func TestKeptStrayHoldsItsDesksScratch(t *testing.T) {
	c := reconcileCell(t)
	id, pids := keptOfDead(t, c, keptLoop, "/bin/bash")
	root := filepath.Join(c.Dir, "run", "scratch")
	holds := func(when, want string) {
		t.Helper()
		_, err := c.recogniseEndedDesks(t.Context(), "review-desk", nil)
		must(t, err)
		if got := scratchState(t, root, id); got != want {
			t.Fatalf("%s: the desk is %s, want %s", when, got, want)
		}
	}
	holds("before the next launch", "running")
	lease, err := cellcadence.Acquire(c.cadenceDir("worker-desk"))
	must(t, err)
	t.Cleanup(func() { _ = lease.Close() })
	c.cadenceLease = lease
	c.told(c.keptStraysPath("worker-desk")) // as the question of that launch does
	next := exec.Command("sleep", "60")
	must(t, next.Start())
	t.Cleanup(func() { _, _ = next.Process.Kill(), next.Wait() })
	l := &scratchLaunch{run: &cellscratch.Run{Record: cellscratch.Record{ID: "task-next", Task: "worker-desk"}}}
	c.watchStrays(l, next.Process.Pid)
	t.Cleanup(func() { _ = l.strays.watch.StopStrays(c.liveLeaseHolders, nil) })
	holds("after it", "running")
	s, err := cellscratch.Open(root)
	must(t, err)
	t.Cleanup(func() { _ = s.Close() })
	must(t, s.Acknowledge(id, "forge.example/pr/1#evidence", false))
	rep, err := c.sweepScratch(s, cellscratch.DefaultPolicy(), true)
	must(t, err)
	if !scratchExists(t, filepath.Join(root, id, "work")) {
		t.Fatalf("its work went while the loop ran: %+v", rep.Entries)
	}
	_ = syscall.Kill(pids[0], syscall.SIGKILL)
	for deadline := time.Now().Add(10 * time.Second); scratchExists(t, filepath.Join(root, id, "work")); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("kept after the loop had ended")
		}
		_, err = c.sweepScratch(s, cellscratch.DefaultPolicy(), true)
		must(t, err)
	}
}

// A record that cannot be read may be about any run of its role, and about none of another.
func TestUnreadableKeptStraysHoldTheirRole(t *testing.T) {
	c := reconcileCell(t)
	id, pids := keptOfDead(t, c, keptLoop, "/bin/bash")
	_ = syscall.Kill(pids[0], syscall.SIGKILL)
	kept := c.keptStraysPath("worker-desk")
	must(t, os.WriteFile(kept, []byte(`{"nonce":`), 0o600))
	run := cellscratch.Record{ID: id, Task: "worker-desk"}
	if why := c.stillWatched(run); !strings.Contains(why, "could-not-check") {
		t.Errorf("said %q of a run of the role", why)
	}
	if run.Task = "review-desk"; c.stillWatched(run) != "" {
		t.Errorf("held another role: %s", c.stillWatched(run))
	}
	must(t, os.Remove(kept))
	if run.Task = "worker-desk"; c.stillWatched(run) != "" {
		t.Errorf("held without a record: %s", c.stillWatched(run))
	}
}

// What is left is named first. Then the desks that have ended are recorded, and its own is not one.
func TestKeptStraysAreNamedBeforeEndedDesks(t *testing.T) {
	c := reconcileCell(t)
	id, pids := keptOfDead(t, c, keptLoop, "/bin/bash")
	root := filepath.Join(c.Dir, "run", "scratch")
	other := plantDeadDesk(t, root)
	plan := c.reconcileInventory([]string{"worker-desk"}, nil)
	plan.spare = func(cellstop.Marked) bool { return true }
	var out bytes.Buffer
	must(t, c.reconcileApply(plan, []string{"worker-desk"}, nil, &out))
	named, recorded := strings.Index(out.String(), "(pid "+strconv.Itoa(pids[0])+")"), strings.Index(out.String(), "ended desks recorded ("+other+")")
	if named < 0 || recorded < named || scratchState(t, root, id) != "running" {
		t.Errorf("named at %d, recorded at %d, its desk is %s\n%s", named, recorded, scratchState(t, root, id), out.String())
	}
	// Once it is stopped, the same answer records its desk too.
	writeStale(t, c, "worker-desk", deadPID(t), "1.000000", deadPID(t), "2.000000")
	out.Reset()
	must(t, c.reconcileApply(c.reconcileInventory([]string{"worker-desk"}, nil), []string{"worker-desk"}, nil, &out))
	if strayRunning(pids[0]) || scratchState(t, root, id) != "recovered" {
		t.Errorf("it runs %v, its desk is %s\n%s", strayRunning(pids[0]), scratchState(t, root, id), out.String())
	}
}

// A helper that is marked to outlive its desk still carries that desk's scratch id, and may use its
// files: a killed desk's are kept until it ends. Without the id it holds nothing.
func TestMarkedHelperHoldsAKilledDesksScratch(t *testing.T) {
	c := reconcileCell(t)
	root := filepath.Join(c.Dir, "run", "scratch")
	must(t, os.MkdirAll(root, 0o700))
	with, without := plantDeadDesk(t, root), plantDeadDesk(t, root)
	for _, env := range [][]string{{cellstop.EnvScratchID + "=" + with, cellstop.EnvOutlivesDesk + "=1"}, {cellstop.EnvOutlivesDesk + "=1"}} {
		helper := exec.Command("sleep", "60")
		helper.Env = env
		must(t, helper.Start())
		t.Cleanup(func() { _, _ = helper.Process.Kill(), helper.Wait() })
	}
	time.Sleep(200 * time.Millisecond) // past exec
	_, err := c.recogniseEndedDesks(t.Context(), "review-desk", nil)
	must(t, err)
	if a, b := scratchState(t, root, with), scratchState(t, root, without); a != "running" || b != "recovered" {
		t.Errorf("with its id %s, without %s", a, b)
	}
}

// The dead run's scratch record is gone. What the kept record proves is named, and not stopped.
func TestKeptStraysOfReclaimedRunAreNamed(t *testing.T) {
	f := newStrayFixture(t, "", `while :; do sleep 0.1; done`, "")
	c, pids := f.killedDesk()
	f.endOthers(c, pids, false)
	must(t, os.RemoveAll(filepath.Join(f.cellDir, "run", "scratch", f.records()[0].ID)))
	said := launchSays(t, c)
	if !strayRunning(pids["cleared"]) || !strings.Contains(said, "(pid "+strconv.Itoa(pids["cleared"])+")") ||
		!strings.Contains(said, "can no longer be checked") || strings.Contains(said, "not about a run of this role") {
		t.Errorf("runs %v\n%s", strayRunning(pids["cleared"]), said)
	}
}

// Switched off, a desk runs, switched on again: the record has waited.
func TestKeptStraysWaitWhileOff(t *testing.T) {
	f := newStrayFixture(t, "", `while :; do sleep 0.1; done`, "")
	c, pids := f.killedDesk()
	f.endOthers(c, pids, true)
	c.Env = &Env{vals: map[string]string{"CELL_STOP_STRAYS": "off"}}
	if said := launchSays(t, c); strings.Contains(said, "left running") {
		t.Errorf("looked at with the switch off:\n%s", said)
	}
	watchOnce(t, c)
	c.Env = nil
	if said := launchSays(t, c); !strings.Contains(said, "pid "+strconv.Itoa(pids["cleared"])+" ") {
		t.Errorf("not found once it is on again:\n%s", said)
	}
}

// With the switch off the next launch neither lists nor stops what a killed desk had kept.
func TestStopStraysOffInPreflight(t *testing.T) {
	f := newStrayFixture(t, "", `while :; do sleep 0.1; done`, "")
	c, pids := f.killedDesk()
	c.Env = &Env{vals: map[string]string{"CELL_STOP_STRAYS": "off"}}
	var out bytes.Buffer
	if err := c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: strings.NewReader("y\n"), Out: &out}); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if !strayRunning(pids["cleared"]) || strings.Contains(out.String(), "pid="+strconv.Itoa(pids["cleared"])+" ") {
		t.Errorf("listed or stopped with the switch off:\n%s", out.String())
	}
	if _, err := os.Lstat(c.keptStraysPath("worker-desk")); err != nil {
		t.Errorf("the record is gone: %v", err)
	}
}

// The log is a file of the cell's own: nothing is written through a link in its place.
func TestStrayLogFollowsNoLink(t *testing.T) {
	c := &Cell{Name: "fixture", Dir: t.TempDir()}
	must(t, os.MkdirAll(filepath.Join(c.Dir, "run"), 0o700))
	target := filepath.Join(c.Dir, "target")
	must(t, os.Symlink(target, filepath.Join(c.Dir, "run", "desk-strays.log")))
	c.logStrays("worker-desk", cellstop.Report{Stopped: 1})
	if _, err := os.Lstat(target); err == nil {
		t.Error("the log was written through a link")
	}
}

func TestStopStraysOff(t *testing.T) {
	f := newStrayFixture(t, "", "exit 0", "CELL_STOP_STRAYS=off\n")
	cmd := f.desk("--cadence", "off")
	must(t, cmd.Start())
	pids := f.pids(strayNames...)
	must(t, cmd.Wait())
	for n, pid := range pids {
		if !strayRunning(pid) {
			t.Errorf("%s was stopped with CELL_STOP_STRAYS=off", n)
		}
	}
	c := &Cell{Name: "fixture", Dir: t.TempDir(), Env: &Env{vals: map[string]string{"CELL_STOP_STRAYS": "yes"}}}
	if _, _, err := c.beginScratch("worker-desk", []string{"ASSAY_SOURCE_REVISION=r"}); err == nil || !strings.Contains(err.Error(), "CELL_STOP_STRAYS") {
		t.Errorf("invalid CELL_STOP_STRAYS accepted: %v", err)
	}
}

// killedDesk is a desk whose supervisor was killed with -9 once it had kept each of names, and
// whose harness then ended too. What it left runs on.
func (f *strayFixture) killedDesk(names ...string) (*Cell, map[string]int) {
	t := f.t
	t.Helper()
	cmd := f.desk("--cadence", "off")
	must(t, cmd.Start())
	pids := f.pids(append(names, strayNames...)...)
	f.ready()
	c := &Cell{Name: "example", Dir: f.cellDir, Kind: "house"}
	kept := func() bool {
		b, _ := os.ReadFile(c.keptStraysPath("worker-desk"))
		for _, n := range append(names, "cleared") {
			if !strings.Contains(string(b), `"pid":`+strconv.Itoa(pids[n])+",") {
				return false
			}
		}
		return true
	}
	for deadline := time.Now().Add(20 * time.Second); !kept(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("nothing was kept")
		}
	}
	var harness int
	for _, r := range f.records() {
		harness = r.ChildGroup
	}
	must(t, cmd.Process.Kill())
	_ = cmd.Wait()
	// While the harness itself still runs the record is alive: nothing is offered or signalled.
	var out bytes.Buffer
	if err := c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: strings.NewReader("y\n"), Out: &out}); !errors.Is(err, errReconcileRefused) {
		t.Fatalf("a live harness was accepted: %v\n%s", err, out.String())
	}
	_ = syscall.Kill(-harness, syscall.SIGKILL)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if empty, err := procstate.GroupEmpty(harness); err == nil && empty {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the harness never ended")
		}
	}
	for n, pid := range pids {
		if !strayRunning(pid) {
			t.Fatalf("%s was stopped before anyone was asked", n)
		}
	}
	return c, pids
}

// A supervisor killed with -9 stops nothing. The next launch asks once, as before, and now also
// finds what names no cell in its environment, because the supervisor had kept what it watched.
// The command a loop is waiting for is younger than what was kept, and moves to pid 1 when the
// loop is stopped: that is no reason to refuse.
func TestKilledDeskStraysReconciled(t *testing.T) {
	sleeping := func(env string) string {
		return env + ` setsid bash -c 'echo $$ > "$D/$N.tmp"; mv "$D/$N.tmp" "$D/$N"; while :; do sleep 4; done' </dev/null >/dev/null 2>&1 &`
	}
	for name, extra := range map[string]string{
		"short commands":                 "",
		"long sleep without environment": sleeping(`env -i N=poll D="$D" PATH="$PATH"`),
		"long sleep with the marker":     sleeping(`N=poll`),
	} {
		t.Run(name, func(t *testing.T) {
			f := newStrayFixture(t, extra, `while :; do sleep 0.1; done`, "")
			var names []string
			if extra != "" {
				names = []string{"poll"}
			}
			c, pids := f.killedDesk(names...)
			if extra != "" {
				time.Sleep(4500 * time.Millisecond) // the kept sleep has been replaced by another
			}
			var out bytes.Buffer
			if err := c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: strings.NewReader("y\n"), Out: &out}); err != nil {
				t.Fatalf("%v\n%s", err, out.String())
			}
			for n, pid := range pids {
				if strayRunning(pid) {
					t.Errorf("%s (pid %d) survived the reconcile\n%s", n, pid, out.String())
				}
			}
		})
	}
}

// answer is a person who takes a moment, in which something happens.
type answer struct {
	first func()
	text  *strings.Reader
}

func (a *answer) Read(p []byte) (int, error) {
	if a.first != nil {
		a.first()
		a.first = nil
	}
	return a.text.Read(p)
}

// What only the kept record proves is stopped when it can be, and named when it cannot. Either
// way the launch goes on, as it does without that record.
func TestKeptStraysNeverRefuseLaunch(t *testing.T) {
	f := newStrayFixture(t, `printf '#!/bin/bash\necho $$ > "$D/live.tmp"; mv "$D/live.tmp" "$D/live"\nwhile :; do sleep 0.2; done\n' > "$D/cellctl"; chmod +x "$D/cellctl"
env -i N=host D="$D" PATH="$PATH" setsid bash -c 'echo $$ > "$D/$N.tmp"; mv "$D/$N.tmp" "$D/$N"; while [ ! -e "$D/open" ]; do sleep 0.1; done; "$D/cellctl"; :' </dev/null >/dev/null 2>&1 &
`, `while :; do sleep 0.1; done`, "")
	c, pids := f.killedDesk("host")
	opened := &answer{text: strings.NewReader("y\n"), first: func() {
		must(t, os.WriteFile(filepath.Join(f.dir, "open"), nil, 0o600))
		pids["live"] = f.pids("live")["live"]
	}}
	var out bytes.Buffer
	said := captureStdout(t, func() {
		if err := c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: opened, Out: &out}); err != nil {
			t.Fatalf("the launch was refused: %v\n%s", err, out.String())
		}
	})
	if !strings.Contains(said+out.String(), "[reconcile] worker-desk: left running: \"bash\" (pid "+strconv.Itoa(pids["host"])+")") {
		t.Errorf("not named:\n%s", said)
	}
	for n, pid := range pids {
		if want := n == "host" || n == "live"; strayRunning(pid) != want {
			t.Errorf("%s (pid %d) running: %v, want %v", n, pid, !want, want)
		}
	}
	// With no record to clear there is nothing to ask: they are named, and the launch goes on.
	_ = syscall.Kill(pids["live"], syscall.SIGKILL)
	_ = syscall.Kill(pids["host"], syscall.SIGKILL)
	f = newStrayFixture(t, "", `while :; do sleep 0.1; done`, "")
	c, pids = f.killedDesk()
	must(t, c.clearCadence("worker-desk", true, true))
	for _, n := range []string{"loop", "pane"} {
		_ = syscall.Kill(pids[n], syscall.SIGKILL) // those two carry the marker, and are asked about
	}
	_ = exec.Command("tmux", "-S", filepath.Join(f.dir, "s"), "kill-server").Run()
	for deadline := time.Now().Add(5 * time.Second); strayRunning(pids["pane"]) || strayRunning(pids["loop"]); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the marked ones did not end")
		}
	}
	time.Sleep(300 * time.Millisecond) // nor the command either was waiting for
	out.Reset()
	if err := c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: strings.NewReader(""), Out: &out}); err != nil || strings.Contains(out.String(), "[y/N]") {
		t.Errorf("%v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "left running: pid "+strconv.Itoa(pids["cleared"])) || !strayRunning(pids["cleared"]) {
		t.Errorf("not left and named:\n%s", out.String())
	}
}

// The documented way to keep a shell script on macOS, where neither its environment can be read
// nor setsid exists. cellctl stays above the script, and its environment can be read.
func TestHelperKeptThroughCacheRun(t *testing.T) {
	if _, err := exec.LookPath("perl"); err != nil {
		t.Skip("perl is not installed")
	}
	f := newStrayFixture(t, `printf '#!/bin/bash\necho "$TMPDIR" > "$D/tmpdir"; echo $$ > "$D/helper.tmp"; mv "$D/helper.tmp" "$D/helper"\nwhile :; do sleep 0.2; done\n' > "$D/my-helper"; chmod +x "$D/my-helper"
ln -s "$CELLCTL" "$D/cellctl"; PATH="$D:$PATH"; cd "$D"
ASSAY_OUTLIVES_DESK=1 env -u ASSAY_GO_CACHE_POLICY TMPDIR=/tmp perl -MPOSIX -e 'setsid; exec @ARGV' \
  cellctl cache-run ./my-helper </dev/null >my-helper.log 2>&1 &
`, "exit 0", "")
	cmd := f.desk("--cadence", "off")
	cmd.Env = append(cmd.Env, "CELLCTL="+cellctlBinary(t))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	must(t, cmd.Start())
	pids := f.pids(append([]string{"helper"}, strayNames...)...)
	must(t, cmd.Wait())
	for n, pid := range pids {
		if want := n == "helper"; strayRunning(pid) != want {
			t.Errorf("%s (pid %d) running: %v, want %v", n, pid, !want, want)
		}
	}
	if strings.Contains(stderr.String(), "left running") {
		t.Errorf("a helper kept on purpose was reported:\n%s", stderr.String())
	}
	if b, err := os.ReadFile(filepath.Join(f.dir, "tmpdir")); err != nil || string(b) != "/tmp\n" {
		t.Errorf("the helper's temporary files are in %q, which goes with the desk: %v", b, err)
	}
	// Nor is it what the next launch asks about, or refuses for.
	c := &Cell{Name: "example", Dir: f.cellDir, Kind: "house"}
	var out bytes.Buffer
	if err := c.reconcile([]string{"worker-desk"}, nil, reconcileIO{TTY: true, In: strings.NewReader(""), Out: &out}); err != nil || out.Len() != 0 {
		t.Errorf("the next launch: %v\n%s", err, out.String())
	}
}

func TestStrayEnvironment(t *testing.T) {
	c := &Cell{Name: "fixture", Dir: t.TempDir()}
	get := func(env []string, k string) string {
		for _, kv := range env {
			if v, ok := strings.CutPrefix(kv, k+"="); ok {
				return v
			}
		}
		return ""
	}
	t.Setenv("ASSAY_SCRATCH_ID", "")
	t.Setenv("ASSAY_OUTLIVES_DESK", "")
	markOutlivesDesk()
	if os.Getenv("ASSAY_OUTLIVES_DESK") != "" {
		t.Error("marked outside a desk")
	}
	t.Setenv("ASSAY_SCRATCH_ID", "task-b")
	t.Setenv("ASSAY_SCRATCH_PARENT", "task-a")
	markOutlivesDesk()
	if os.Getenv("ASSAY_OUTLIVES_DESK") != cellstop.MarkedByCellctl {
		t.Error("what cellctl starts from inside a desk is not marked to outlive it")
	}
	if env := nestedTaskEnv(os.Environ()); get(env, "ASSAY_SCRATCH_PARENT") != "task-a:task-b" || get(env, "ASSAY_OUTLIVES_DESK") != "" {
		t.Error("a nested task does not name the desk above it")
	}
	t.Setenv("ASSAY_OUTLIVES_DESK", "1") // set by hand, on this very command
	markOutlivesDesk()
	if get(nestedTaskEnv(os.Environ()), "ASSAY_OUTLIVES_DESK") != "1" || get(withoutOwnMark(os.Environ()), "ASSAY_OUTLIVES_DESK") != "1" {
		t.Error("a mark set by hand was dropped")
	}
	scratch, env, err := c.beginScratch("worker-desk", envSet(os.Environ(), "ASSAY_SOURCE_REVISION", "r"))
	must(t, err)
	defer func() { _, _ = scratch.run.Close(), scratch.store.Close() }()
	if get(env, "ASSAY_SCRATCH_PARENT") != "" || get(env, "ASSAY_OUTLIVES_DESK") != "" || get(env, "ASSAY_SCRATCH_ID") != scratch.run.Record.ID {
		t.Error("a new desk belongs to the one it was opened from")
	}
}
