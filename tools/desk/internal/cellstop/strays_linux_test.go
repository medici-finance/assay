package cellstop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// These run real processes: a shell stands in for the harness, is watched as a desk's child is,
// and its process group is killed at the end as the process runner does.

type strayDesk struct {
	t    *testing.T
	dir  string
	cmd  *exec.Cmd
	w    *Watch
	kept string
}

// shortDir is a test directory a socket path fits in, however long TMPDIR is.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "stray")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// strayPrelude: note records the calling shell's pid under a name.
const strayPrelude = `note() { echo $$ > "$D/$1.tmp"; mv "$D/$1.tmp" "$D/$1"; }
export D
loop='echo $$ > "$D/$N.tmp"; mv "$D/$N.tmp" "$D/$N"; while :; do sleep 0.2; done'
`

func startStrayDesk(t *testing.T, script string, extraEnv ...string) *strayDesk {
	t.Helper()
	if _, err := exec.LookPath("setsid"); err != nil {
		t.Skip("setsid is not installed")
	}
	d := &strayDesk{t: t, dir: shortDir(t)}
	d.kept = filepath.Join(d.dir, "strays.json")
	nonce := "task-" + filepath.Base(d.dir)
	d.cmd = exec.Command("/bin/bash", "-c", strayPrelude+script+"\nnote ready\nwhile :; do sleep 0.1; done")
	d.cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "D=" + d.dir, EnvScratchID + "=" + nonce, "HOME=" + d.dir}, extraEnv...)
	d.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := d.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-d.cmd.Process.Pid, syscall.SIGKILL)
		_ = d.cmd.Wait()
	})
	w, err := StartWatch(nonce, d.cmd.Process.Pid, d.kept)
	if err != nil {
		t.Fatal(err)
	}
	d.w = w
	d.pid("ready")
	return d
}

// pid waits for a name a process of the desk recorded, and ends that process with the test.
func (d *strayDesk) pid(name string) int {
	d.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		b, err := os.ReadFile(filepath.Join(d.dir, name))
		if err != nil || len(strings.TrimSpace(string(b))) == 0 {
			continue // not there, or not written yet
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil {
			d.t.Fatal(err)
		}
		start, _, err := deskkit.ProcessStart(pid)
		if err != nil {
			d.t.Fatal(err)
		}
		d.t.Cleanup(func() { _ = signalWatched(pid, start, syscall.SIGKILL) })
		return pid
	}
	d.t.Fatalf("%s never started", name)
	return 0
}

// end closes the desk as the process runner does and stops its strays.
func (d *strayDesk) end(protect ...int) Report {
	d.t.Helper()
	_ = syscall.Kill(-d.cmd.Process.Pid, syscall.SIGKILL)
	_ = d.cmd.Wait()
	began := time.Now()
	r := d.w.StopStrays(func() []int { return protect }, nil)
	if took := time.Since(began); took > StrayBound+2*time.Second {
		d.t.Errorf("stopping took %s", took)
	}
	return r
}

func runs(pid int) bool {
	_, gone, err := deskkit.ProcessStart(pid)
	return err == nil && !gone
}

func (d *strayDesk) wantGone(names ...string) {
	d.t.Helper()
	for _, n := range names {
		if pid := d.pidOf(n); runs(pid) {
			d.t.Errorf("%s (pid %d) still runs", n, pid)
		}
	}
}
func (d *strayDesk) wantAlive(names ...string) {
	d.t.Helper()
	for _, n := range names {
		if pid := d.pidOf(n); !runs(pid) {
			d.t.Errorf("%s (pid %d) was stopped", n, pid)
		}
	}
}
func (d *strayDesk) pidOf(name string) int {
	b, _ := os.ReadFile(filepath.Join(d.dir, name))
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return pid
}

func TestStopStrays(t *testing.T) {
	d := startStrayDesk(t, `
N=setsid setsid bash -c "$loop" &
( N=double setsid bash -c "$loop" </dev/null >/dev/null 2>&1 & )
bash -c 'set -m; N=group bash -c "$0" & disown' "$loop"
N=cleared env -i N=cleared D="$D" PATH="$PATH" setsid bash -c "$loop" &
N=stubborn setsid bash -c "trap '' TERM; $loop" &
`)
	names := []string{"setsid", "double", "group", "cleared", "stubborn"}
	for _, n := range names {
		d.pid(n)
	}
	time.Sleep(2 * watchEvery) // the cleared one can only be known by having been watched
	_ = syscall.Kill(-d.cmd.Process.Pid, syscall.SIGKILL)
	_ = d.cmd.Wait()
	d.wantAlive(names...) // the group kill reaches none of them
	began := time.Now()
	r := d.end()
	d.wantGone(names...)
	if r.Err != nil || len(r.Left) != 0 || r.Holds() || r.Stopped < len(names) {
		t.Errorf("report %+v", r)
	}
	if took := time.Since(began); took < StrayGrace {
		t.Errorf("the stubborn one was killed after %s, before its grace", took)
	}
}

func tmuxFixture(t *testing.T) string {
	t.Helper()
	tmux, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("tmux is not installed")
	}
	return tmux
}

func TestStopStrayTmux(t *testing.T) {
	tmuxFixture(t)
	d := startStrayDesk(t, `
tmux -S "$D/s1" -f /dev/null new-session -d 'N=pane; '"$loop"
env -i PATH="$PATH" TERM=xterm D="$D" TMPDIR="$D/$ASSAY_SCRATCH_ID/work/test" bash -c 'tmux -S "$D/s2" -f /dev/null new-session -d "N=pane2; $0"; sleep 0.6' "$loop"
tmux -S "$D/s1" display-message -p '#{pid}' > "$D/server"
tmux -S "$D/s2" display-message -p '#{pid}' > "$D/server2"
rm -f "$D/s2"
`)
	for _, n := range []string{"server", "server2", "pane", "pane2"} {
		d.pid(n)
	}
	r := d.end()
	d.wantGone("server", "server2", "pane", "pane2")
	if len(r.Left) != 0 {
		t.Errorf("left %+v", r.Left)
	}
}

// A server the desk started that something else uses now is left, and named.
func TestStrayTmuxInUseLeft(t *testing.T) {
	tmux := tmuxFixture(t)
	d := startStrayDesk(t, `
tmux -S "$D/s1" -f /dev/null new-session -d 'N=pane; '"$loop"
tmux -S "$D/s1" display-message -p '#{pid}' > "$D/server"
`)
	d.pid("server")
	d.pid("pane")
	client := exec.Command(tmux, "-S", filepath.Join(d.dir, "s1"), "wait-for", "never")
	client.Env = []string{"PATH=" + os.Getenv("PATH")}
	if err := client.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * watchEvery)
	_ = client.Process.Kill() // gone again before the desk ends, as a person who detached
	_ = client.Wait()
	r := d.end()
	d.wantAlive("server", "pane")
	if len(r.Left) != 1 || r.Left[0].PID != d.pidOf("server") || !r.Holds() || len(r.Lines()) != 1 {
		t.Errorf("report %+v %q", r, r.Lines())
	}
	t.Log(r.Lines())
}

// A tmux server of the desk's that hosts a live window (its cellctl supervisor, or a lease holder
// under another name) is left whole; an unrelated stray is still stopped.
func TestStrayHostOfLiveWindowLeft(t *testing.T) {
	tmuxFixture(t)
	for _, how := range []string{"cellctl", "lease"} {
		t.Run(how, func(t *testing.T) {
			d := startStrayDesk(t, `
printf '#!/bin/bash\necho $$ > "$D/window.tmp"; mv "$D/window.tmp" "$D/window"\nwhile :; do sleep 0.2; done\n' > "$D/$HOW"
chmod +x "$D/$HOW"
tmux -S "$D/s1" -f /dev/null new-session -d 'N=pane; '"$loop"
tmux -S "$D/s1" new-window -d "$D/$HOW"
tmux -S "$D/s1" display-message -p '#{pid}' > "$D/server"
N=plain setsid bash -c "$loop" &
`, "HOW="+how)
			for _, n := range []string{"server", "pane", "window", "plain"} {
				d.pid(n)
			}
			var protect []int
			if how == "lease" {
				protect = []int{d.pidOf("window")}
			}
			r := d.end(protect...)
			d.wantAlive("server", "pane", "window")
			d.wantGone("plain")
			if len(r.Left) != 1 || r.Left[0].PID != d.pidOf("server") {
				t.Errorf("report %+v", r)
			}
			t.Log(r.Lines())
		})
	}
}

func TestStraysOfOthersUntouched(t *testing.T) {
	d := startStrayDesk(t, `N=mine setsid bash -c "$loop" &`)
	d.pid("mine")
	// The same command line and folder, as another run of the same role would have.
	other := exec.Command("/bin/bash", "-c", strayPrelude+`N=other exec setsid bash -c "$loop"`)
	other.Env = []string{"PATH=" + os.Getenv("PATH"), "D=" + d.dir, EnvScratchID + "=task-another-run"}
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Process.Kill(); _ = other.Wait() })
	d.pid("other")
	// A pid the desk once had: the record has another start time.
	d.w.mu.Lock()
	d.w.trace.seen[d.pidOf("other")] = Seen{PID: d.pidOf("other"), Start: "1"}
	d.w.mu.Unlock()
	d.end()
	d.wantAlive("other")
	d.wantGone("mine")
	if err := signalWatched(d.pidOf("other"), "1", syscall.SIGKILL); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("signalled a reused pid: %v", err)
	}
	d.wantAlive("other")
}

func TestStrayMarkedToOutliveSurvives(t *testing.T) {
	d := startStrayDesk(t, `
N=service ASSAY_OUTLIVES_DESK=1 setsid bash -c "$loop" &
N=mine setsid bash -c "$loop" &
`)
	d.pid("service")
	d.pid("mine")
	r := d.end()
	d.wantAlive("service")
	d.wantGone("mine")
	if len(r.Left) != 0 || r.Holds() {
		t.Errorf("report %+v", r)
	}
}

// A polling loop that calls cellctl now and then is not a host of a live desk for good.
func TestStrayLoopCallingCellctlStopped(t *testing.T) {
	d := startStrayDesk(t, `
printf '#!/bin/sh\nsleep 0.1\n' > "$D/cellctl"; chmod +x "$D/cellctl"
N=poll setsid bash -c 'echo $$ > "$D/poll.tmp"; mv "$D/poll.tmp" "$D/poll"; while :; do "$D/cellctl"; sleep 0.3; done' &
`)
	d.pid("poll")
	d.end()
	d.wantGone("poll")
}

// After a supervisor killed with -9, what it kept proves a survivor whose environment says
// nothing; nothing is proven for a reused pid or another boot.
func TestKeptStrays(t *testing.T) {
	d := startStrayDesk(t, `N=cleared env -i N=cleared D="$D" PATH="$PATH" setsid bash -c "$loop" &`)
	pid := d.pid("cleared")
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if b, err := os.ReadFile(d.kept); err == nil && strings.Contains(string(b), fmt.Sprintf(`"pid":%d,`, pid)) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the watched process was never kept")
		}
	}
	_ = syscall.Kill(-d.cmd.Process.Pid, syscall.SIGKILL)
	_ = d.cmd.Wait()
	d.w.once.Do(func() { close(d.w.quit) })
	<-d.w.done // as if the supervisor had been killed: nothing is stopped or removed
	has := func() bool {
		got, rep := KeptStrays(d.kept, "worker-desk", only(d.w.nonce), nil)
		if rep.Err != nil {
			t.Fatal(rep.Err)
		}
		for _, m := range got {
			if m.PID == pid {
				return m.Orphan && m.Watched && m.Role == "worker-desk"
			}
		}
		return false
	}
	if !has() {
		t.Fatal("the survivor is not proven")
	}
	good, _ := os.ReadFile(d.kept)
	boot, _ := bootID()
	_ = os.WriteFile(d.kept, []byte(strings.Replace(string(good), boot, "another-boot", 1)), 0o600)
	if has() {
		t.Error("proven across a reboot")
	}
	start, _, _ := deskkit.ProcessStart(pid)
	_ = os.WriteFile(d.kept, []byte(strings.Replace(string(good), `"`+start+`"`, `"1"`, 1)), 0o600)
	if has() {
		t.Error("a reused pid was proven")
	}
	d.wantAlive("cleared")
}

// The end of a desk that left nothing: what every desk pays.
func BenchmarkStopNothing(b *testing.B) {
	for b.Loop() {
		w := newWatch("task-bench", newTrace(1<<30, "no such process")) // never this process's own tree
		close(w.done)
		if r := w.StopStrays(func() []int { return nil }, nil); len(r.Left) > 0 || r.Stopped > 0 || r.Err != nil {
			b.Fatalf("%+v", r)
		}
	}
}

func BenchmarkWatch(b *testing.B) {
	table, err := processTable()
	if err != nil {
		b.Fatal(err)
	}
	b.ReportMetric(float64(len(table)), "processes")
	w := newWatch("task-bench", newTrace(1<<30, "no such process"))
	for b.Loop() {
		if _, err := w.look(); err != nil {
			b.Fatal(err)
		}
	}
}
