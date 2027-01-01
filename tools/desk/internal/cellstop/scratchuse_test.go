//go:build darwin || linux

package cellstop

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
	"testing"
	"time"
)

func TestScratchUseFixture(t *testing.T) {
	if os.Getenv("SCRATCH_USE_FIXTURE") == "1" {
		time.Sleep(time.Minute)
	}
}

// A live process is found by the scratch task id it carries, in whatever process group.
// The fixture is this test binary: macOS hides the environment of its own programs.
//
// regression: #5353
func TestScratchHolders(t *testing.T) {
	const id = "task-00000000000fade5"
	cmd := exec.Command(os.Args[0], "-test.run=^TestScratchUseFixture$")
	cmd.Env = append(os.Environ(), "SCRATCH_USE_FIXTURE=1", EnvScratchID+"="+id)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Wait() }()
	defer func() { _ = cmd.Process.Kill() }()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		use, err := ScratchHolders(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if u := use.Users[id]; len(u) == 1 && u[0].PID == cmd.Process.Pid {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("carriers of %s: %v, want %d", id, use.Users[id], cmd.Process.Pid)
		}
	}
}

// A process without the id is still found by where it works and what it holds open, and one
// of another user by what can be read of it.
//
// regression: #5353
func TestScratchHoldersByUse(t *testing.T) {
	const id = "task-00000000000fade6"
	dir := filepath.Join(t.TempDir(), id, "work")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	log, err := os.Create(filepath.Join(dir, "log"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = log.Close() }()
	want := map[int]string{}
	start := func(what string, set func(*exec.Cmd)) {
		cmd := exec.Command("/bin/sleep", "60")
		cmd.Env, cmd.Dir = []string{}, "/"
		set(cmd)
		if err := cmd.Start(); err != nil {
			t.Fatal(what, err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		want[cmd.Process.Pid] = what
	}
	start("works there", func(c *exec.Cmd) { c.Dir = dir })
	start("has a file open", func(c *exec.Cmd) { c.Stdin = log })
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		start("another user's", func(c *exec.Cmd) {
			c.Env = []string{EnvScratchID + "=" + id}
			c.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}
		})
	}
	start("elsewhere", func(c *exec.Cmd) {})
	use, err := ScratchHolders(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range use.Users[id] {
		if want[u.PID] == "elsewhere" {
			t.Fatalf("a process with nothing of the task was tied to it: %+v", u)
		}
		if u.PID != os.Getpid() {
			delete(want, u.PID)
		}
	}
	if len(want) != 1 {
		t.Fatalf("not found: %v", want)
	}
	// The one with nothing of a task is listed with where it works.
	for pid := range want {
		if !slices.ContainsFunc(use.Others, func(o ScratchPlace) bool {
			return o.PID == pid && o.Start != "" && slices.Contains(o.Paths, "/")
		}) {
			t.Fatalf("pid %d not listed with its place", pid)
		}
	}
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ScratchHolders(stopped); err == nil {
		t.Fatal("a stopped listing passed for an answer")
	}
}

// Only a hidden process that nothing living explains may be a leftover.
//
// regression: #5353
func TestHiddenStrays(t *testing.T) {
	all := map[int]process{
		10: {pid: 10, parent: 1, comm: "/bin/bash"},                     // a loop its desk left behind
		11: {pid: 11, parent: 10, comm: "/bin/sleep"},                   // and what it runs
		12: {pid: 12, parent: 1, comm: "/usr/libexec/trustd"},           // a system service
		13: {pid: 13, parent: 1, comm: "/usr/bin/ssh-agent"},            // a job of launchd
		14: {pid: 14, parent: 20, comm: "/bin/zsh"},                     // under a visible program
		15: {pid: 15, parent: 21, comm: "/bin/zsh"},                     // a login shell under root's login
		16: {pid: 16, parent: 999, comm: "/usr/bin/tail"},               // its parent has just gone
		17: {pid: 17, parent: 1, comm: "/opt/tool"},                     // not only the system's own programs
		20: {pid: 20, parent: 1, comm: "/opt/t"},                        //
		21: {pid: 21, parent: 1, comm: "/usr/bin/login", foreign: true}, //
	}
	hidden := map[int]bool{10: true, 11: true, 12: true, 13: true, 14: true, 15: true, 16: true, 17: true}
	jobs := func() map[int]bool {
		return parseLaunchdJobs("PID\tStatus\tLabel\n13\t0\tcom.openssh.ssh-agent\n-\t0\tcom.example.idle\n")
	}
	own := func(pid int) int { return pid }
	if got := hiddenStrays(all, hidden, true, own, jobs); !slices.Equal(got, []int{10, 11, 16, 17}) {
		t.Fatalf("strays %v", got)
	}
	if got := hiddenStrays(all, hidden, true, own, func() map[int]bool { return nil }); !slices.Contains(got, 13) {
		t.Fatalf("launchd could not be asked and a process was excused: %v", got)
	}
	// Where any process may adopt an orphan, a visible parent excuses only what shares
	// its session.
	if got := hiddenStrays(all, hidden, false, own, jobs); !slices.Contains(got, 14) || !slices.Contains(got, 15) {
		t.Fatalf("an adopted leftover was excused: %v", got)
	}
	if got := hiddenStrays(all, hidden, false, func(int) int { return 7 }, jobs); slices.Contains(got, 14) || !slices.Contains(got, 10) {
		t.Fatalf("a login's own child was held, or an orphan excused: %v", got)
	}
}

func TestParseLsof(t *testing.T) {
	const id = "task-00000000000fade5"
	got := lsofFileUse("p10\nfcwd\nn/cells/a/run/scratch/" + id + "/work\nftxt\nn/bin/bash\n" +
		"p11\nfcwd\nn/\nf3\nn/x/" + id + "/work/log\np12\nfcwd\nnpermission denied\np13\nf4\nn/y/" + id + "x/z\n")
	if !got[10].read || !slices.Equal(got[10].ids, []string{id}) || !got[11].read || !slices.Equal(got[11].ids, []string{id}) {
		t.Fatalf("%+v", got)
	}
	if got[12].read || got[13].read || len(got[13].ids) != 0 || got[14].read {
		t.Fatalf("an unread process passed as read: %+v", got)
	}
}

func TestStartedBefore(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"9", "10", true}, {"10", "10", false}, {"9.000002", "9.000010", true}, {"9.5", "10", false}, {"", "1", false}, {"1", "", false}, {"x", "9", false}} {
		if got := StartedBefore(c.a, c.b); got != c.want {
			t.Fatalf("StartedBefore(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestWallStart(t *testing.T) {
	if at, err := WallStart("1700000000.000250"); err != nil || !at.Equal(time.Unix(1700000000, 250000)) {
		t.Fatal(at, err)
	}
	for _, bad := range []string{"", "12345", "1.x", "x.1"} { // the second is a Linux identity
		if _, err := WallStart(bad); err == nil {
			t.Fatalf("%q read as a time", bad)
		}
	}
}
