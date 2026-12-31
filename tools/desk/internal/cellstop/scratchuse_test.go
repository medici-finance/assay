//go:build darwin || linux

package cellstop

import (
	"os"
	"os/exec"
	"slices"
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
		use, err := ScratchHolders()
		if err != nil {
			t.Fatal(err)
		}
		if slices.Equal(use.Carriers[id], []int{cmd.Process.Pid}) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("carriers of %s: %v, want %d", id, use.Carriers[id], cmd.Process.Pid)
		}
	}
}

// Only a hidden, orphaned user command that launchd did not start may be a leftover. The
// table is a Mac's: most hidden processes are the system's own and never hold a task.
//
// regression: #5353
func TestHiddenStrays(t *testing.T) {
	seen := map[string]string{"HOME": "/h"}
	all := map[int]process{
		10: {pid: 10, parent: 1, comm: "/bin/bash"},                        // a loop its desk left behind
		11: {pid: 11, parent: 10, comm: "/bin/sleep"},                      // and what it runs
		12: {pid: 12, parent: 1, comm: "/usr/libexec/trustd"},              // a system service
		13: {pid: 13, parent: 1, comm: "/usr/bin/ssh-agent"},               // a job of launchd
		14: {pid: 14, parent: 20, comm: "/bin/zsh"},                        // a shell in a readable terminal
		15: {pid: 15, parent: 21, comm: "/bin/zsh"},                        // a login shell under root's login
		16: {pid: 16, parent: 999, comm: "/usr/bin/tail"},                  // its parent has just gone
		17: {pid: 17, parent: 1, comm: "/bin/bash", foreign: true},         // another user's
		18: {pid: 18, parent: 1, comm: "/bin/bash", envRead: true},         // readable: its id answers
		19: {pid: 19, parent: 1, comm: "/usr/bin/time"},                    // this process
		20: {pid: 20, parent: 1, comm: "/opt/t", envRead: true, env: seen}, //
		21: {pid: 21, parent: 1, comm: "/usr/bin/login", foreign: true},    //
	}
	jobs := func() map[int]bool {
		return parseLaunchdJobs("PID\tStatus\tLabel\n13\t0\tcom.openssh.ssh-agent\n-\t0\tcom.example.idle\n")
	}
	if got := hiddenStrays(all, 19, jobs); !slices.Equal(got, []int{10, 11, 16}) {
		t.Fatalf("strays %v", got)
	}
	if got := hiddenStrays(all, 19, func() map[int]bool { return nil }); !slices.Contains(got, 13) {
		t.Fatalf("launchd could not be asked and a process was excused: %v", got)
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
