package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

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
			t.Errorf("%s (pid %d) outlived its window", n, pid)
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

// A supervisor killed with -9 stops nothing. The next launch asks once, as before, and now also
// finds the one whose environment names no cell, because the supervisor had kept what it watched.
func TestKilledDeskStraysReconciled(t *testing.T) {
	f := newStrayFixture(t, "", `while :; do sleep 0.1; done`, "")
	cmd := f.desk("--cadence", "off")
	must(t, cmd.Start())
	pids := f.pids(strayNames...)
	f.ready()
	c := &Cell{Name: "example", Dir: f.cellDir, Kind: "house"}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		b, _ := os.ReadFile(c.keptStraysPath("worker-desk"))
		if strings.Contains(string(b), `"pid":`+strconv.Itoa(pids["cleared"])+",") {
			break
		}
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
	yes := func() reconcileIO { return reconcileIO{TTY: true, In: strings.NewReader("y\n"), Out: &out} }
	if err := c.reconcile([]string{"worker-desk"}, nil, yes()); !errors.Is(err, errReconcileRefused) {
		t.Fatalf("a live harness was accepted: %v\n%s", err, out.String())
	}
	_ = syscall.Kill(-harness, syscall.SIGKILL)
	for deadline := time.Now().Add(5 * time.Second); strayRunning(harness) && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}
	for n, pid := range pids {
		if !strayRunning(pid) {
			t.Fatalf("%s was stopped before anyone was asked", n)
		}
	}
	out.Reset()
	if err := c.reconcile([]string{"worker-desk"}, nil, yes()); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	t.Log(out.String())
	for n, pid := range pids {
		if strayRunning(pid) {
			t.Errorf("%s (pid %d) survived the reconcile", n, pid)
		}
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
	defer scratch.store.Close()
	defer scratch.run.Close()
	if get(env, "ASSAY_SCRATCH_PARENT") != "" || get(env, "ASSAY_OUTLIVES_DESK") != "" || get(env, "ASSAY_SCRATCH_ID") != scratch.run.Record.ID {
		t.Error("a new desk belongs to the one it was opened from")
	}
}
