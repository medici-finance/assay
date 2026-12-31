package cellstop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// What carries the desk's id, or was watched to descend from it, and still is not the desk's to
// stop, because something live that is not the desk's stands in between.

// A second desk opened from this one lives on; what one of its processes started, with an emptied
// environment, and detached is the second desk's.
func TestStrayOfOtherDeskLeft(t *testing.T) {
	d := startStrayDesk(t, `
cat > "$D/cellctl" <<'X'
#!/bin/bash
echo $$ > "$D/b.tmp"; mv "$D/b.tmp" "$D/b"
ASSAY_SCRATCH_ID=task-b bash -c 'env -i N=bstray D="$D" PATH="$PATH" setsid bash -c "$0" & sleep 3' "$loop"
while :; do sleep 0.2; done
X
chmod +x "$D/cellctl"; export loop
ASSAY_OUTLIVES_DESK=1 setsid "$D/cellctl" &
`)
	d.pid("b")
	d.pid("bstray")
	time.Sleep(4500 * time.Millisecond) // bstray's parent is gone, and was watched
	d.end()
	d.wantAlive("b", "bstray")
}

// Someone else uses the desk's tmux server. What they started there and detached, a second tmux
// server among it, stays with the server.
func TestStrayFromServerInUseLeft(t *testing.T) {
	tmux := tmuxFixture(t)
	d := startStrayDesk(t, `
tmux -S "$D/s1" -f /dev/null new-session -d 'N=pane; '"$loop"
tmux -S "$D/s1" display-message -p '#{pid}' > "$D/server"
`)
	d.pid("server")
	d.pid("pane")
	outside := func(args ...string) *exec.Cmd {
		c := exec.Command(tmux, append([]string{"-S", filepath.Join(d.dir, "s1")}, args...)...)
		c.Env = []string{"PATH=" + os.Getenv("PATH"), "TERM=xterm"}
		return c
	}
	w := outside("wait-for", "never")
	if err := w.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Process.Kill(); _ = w.Wait() })
	time.Sleep(2 * watchEvery)
	person := strayPrelude + `N=job setsid bash -c "$loop" </dev/null >/dev/null 2>&1 & disown
env -i N=cleared D="$D" PATH="$PATH" setsid bash -c "$loop" </dev/null >/dev/null 2>&1 & disown
tmux -S "$D/s2" -f /dev/null new-session -d "N=work; $loop"
tmux -S "$D/s2" display-message -p '#{pid}' > "$D/server2"
exec sleep 2`
	if out, err := outside("new-window", "-d", "-e", "D="+d.dir, "bash", "-c", person).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	names := []string{"server", "pane", "job", "cleared", "work", "server2"}
	for _, n := range names {
		d.pid(n)
	}
	time.Sleep(2*time.Second + 2*watchEvery) // the window they came from has closed
	r := d.end()
	d.wantAlive(names...)
	if len(r.Left) == 0 || !r.Holds() {
		t.Errorf("report %+v", r)
	}
	t.Log(strings.Join(r.Lines(), "\n"))
}

// The process id of a watched group leader, taken again by an unrelated process.
func TestStrayGroupIDReused(t *testing.T) {
	d := startStrayDesk(t, `N=lead setsid bash -c 'echo $$ > "$D/lead.tmp"; mv "$D/lead.tmp" "$D/lead"; while [ ! -e "$D/end" ]; do sleep 0.02; done' &`)
	lead := d.pid("lead")
	time.Sleep(2 * watchEvery)
	if err := os.WriteFile(filepath.Join(d.dir, "end"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200 && runs(lead); i++ {
		time.Sleep(5 * time.Millisecond)
	}
	var innocent *exec.Cmd
	for i := 0; i < 200 && innocent == nil; i++ {
		_ = os.WriteFile("/proc/sys/kernel/ns_last_pid", []byte(strconv.Itoa(lead-1)), 0o600)
		c := exec.Command("/bin/sleep", "60")
		c.Env = []string{"PATH=/bin"}
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		if c.Process.Pid == lead {
			innocent = c
			continue
		}
		_ = c.Process.Kill()
		_ = c.Wait()
	}
	if innocent == nil {
		t.Skip("this system did not hand the pid out again")
	}
	t.Cleanup(func() { _ = innocent.Process.Kill(); _ = innocent.Wait() })
	time.Sleep(watchEvery + 200*time.Millisecond)
	if d.end(); !runs(lead) {
		t.Errorf("an unrelated process (pid %d) was stopped", lead)
	}
}

const strayListener = `python3 -c 'import os,socket,sys,time
s=socket.socket(socket.AF_UNIX if sys.argv[1]=="unix" else socket.AF_INET)
s.bind(sys.argv[2] if sys.argv[1]=="unix" else ("127.0.0.1",0)); s.listen(1)
d=os.environ["D"]+"/"+os.environ["N"]
open(d+".tmp","w").write(str(os.getpid())); os.rename(d+".tmp",d)
time.sleep(600)'`

// A process that listens where others can reach it may be serving them.
func TestStrayListenerLeft(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	d := startStrayDesk(t, `
mkdir -p "$D/$ASSAY_SCRATCH_ID/work"
N=tcp setsid `+strayListener+` tcp &
N=unix setsid `+strayListener+` unix "$D/shared.sock" &
N=own setsid `+strayListener+` unix "$D/$ASSAY_SCRATCH_ID/work/own.sock" &
N=loop setsid bash -c "$loop" &
`)
	for _, n := range []string{"tcp", "unix", "own", "loop"} {
		d.pid(n)
	}
	r := d.end()
	d.wantAlive("tcp", "unix")
	d.wantGone("own", "loop")
	if len(r.Left) != 2 {
		t.Errorf("report %+v", r)
	}
	t.Log(strings.Join(r.Lines(), "\n"))
}

// Helpers known by name, which need not listen at the moment.
func TestStrayNamedHelpersLeft(t *testing.T) {
	names := []string{"adb", "emacs", "catatonit", "gvproxy", "vfkit", "qemu-system-x86", "tmate", "ollama", "gopls", "dbus-daemon", "syncthing", "VBoxHeadless", "gnome-keyring-d", "code"}
	script := ""
	for _, n := range names {
		script += fmt.Sprintf("cp /bin/bash \"$D/%s\"; N=p-%s setsid \"$D/%s\" -c \"$loop\" &\n", n, n, n)
	}
	d := startStrayDesk(t, script)
	for _, n := range names {
		d.pid("p-" + n)
	}
	d.end()
	for _, n := range names {
		d.wantAlive("p-" + n)
	}
}

// Many strays on a busy host are all stopped, inside the bound.
func TestStopManyStrays(t *testing.T) {
	const others, strays = 600, 200
	crowd := exec.Command("/bin/bash", "-c", fmt.Sprintf("for i in $(seq %d); do sleep 300 & done; wait", others))
	crowd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := crowd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-crowd.Process.Pid, syscall.SIGKILL); _ = crowd.Wait() })
	d := startStrayDesk(t, fmt.Sprintf(`for i in $(seq %d); do setsid sleep 299 & echo $! >> "$D/all"; done; sleep 1`, strays))
	r := d.end()
	b, _ := os.ReadFile(filepath.Join(d.dir, "all"))
	alive := 0
	for _, f := range strings.Fields(string(b)) {
		if pid, _ := strconv.Atoi(f); runs(pid) {
			alive++
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
	if alive > 0 || len(r.Left) > 0 || r.Stopped < strays {
		t.Errorf("%d of %d still ran; stopped %d, left %d", alive, strays, r.Stopped, len(r.Left))
	}
}

// Out of time, the report tells what was asked to stop and did not from what was never reached,
// and what is left stays provable for the next launch.
func TestStopStraysReportsTruthfully(t *testing.T) {
	d := startStrayDesk(t, `N=stubborn setsid bash -c "trap '' TERM; $loop" &`)
	d.pid("stubborn")
	d.w.bound = 300 * time.Millisecond
	r := d.end()
	d.wantAlive("stubborn")
	if text := strings.Join(r.Lines(), "\n"); !strings.Contains(text, "it did not stop") {
		t.Errorf("said %q", text)
	}
	if got, err := KeptStrays(d.kept, "worker-desk", nil); err != nil || len(got) == 0 {
		t.Errorf("the next launch finds %v, %v", got, err)
	}

	d = startStrayDesk(t, `N=loop setsid bash -c "$loop" &`)
	d.pid("loop")
	d.w.bound = -1
	r = d.end()
	d.wantAlive("loop")
	if text := strings.Join(r.Lines(), "\n"); !strings.Contains(text, "no time was left to stop it") || strings.Contains(text, "it did not stop") {
		t.Errorf("said %q", text)
	}
}

func TestKeptStraysFile(t *testing.T) {
	// A write that fails leaves nothing behind.
	dir := t.TempDir()
	w := newWatch("task-x", newTrace(os.Getpid(), "1"))
	w.path = filepath.Join(dir, "strays.json")
	if err := os.Mkdir(w.path, 0o700); err != nil { // the rename onto it cannot succeed
		t.Fatal(err)
	}
	w.save(true)
	if got, _ := filepath.Glob(filepath.Join(dir, "strays.json.*")); len(got) != 0 {
		t.Errorf("left behind %v", got)
	}
	// A file no supervisor wrote is refused, not read into memory.
	big := filepath.Join(dir, "big")
	if err := os.WriteFile(big, []byte(`{"nonce":"task-x","boot":"`+strings.Repeat("x", keptLimit)+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := KeptStrays(big, "worker-desk", nil); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Errorf("an oversized file was accepted: %v", err)
	}
	_, _, _ = deskkit.ProcessStart(1)
}

// A reading of the process table that does not add up is taken again, not given up on: the
// reconcile asks this right before each signal.
func TestKeptStraysOnBusyHost(t *testing.T) {
	churn := exec.Command("/bin/bash", "-c", `cp /bin/bash "$D/cellctl"; for i in 1 2 3; do (while :; do bash -c '"$D/cellctl" -c :'; done) & done; wait`)
	churn.Env = []string{"PATH=" + os.Getenv("PATH"), "D=" + shortDir(t)}
	churn.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	d := startStrayDesk(t, `N=loop setsid bash -c "$loop" &`)
	pid := d.pid("loop")
	d.w.once.Do(func() { close(d.w.quit) })
	<-d.w.done
	d.w.save(true)
	_ = syscall.Kill(-d.cmd.Process.Pid, syscall.SIGKILL)
	_ = d.cmd.Wait()
	if err := churn.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-churn.Process.Pid, syscall.SIGKILL); _ = churn.Wait() })
	for i := range 150 {
		got, err := KeptStrays(d.kept, "worker-desk", nil)
		if err != nil || !slices.ContainsFunc(got, func(m Marked) bool { return m.PID == pid }) {
			t.Fatalf("reading %d: %v, %v", i, got, err)
		}
	}
}
