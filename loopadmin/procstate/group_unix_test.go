//go:build unix

package procstate

import (
	"io"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// startGroup runs script in a new process group and returns once the shell has
// closed its stdout. The shell stays unreaped until the test ends.
func startGroup(t *testing.T, script string) int {
	t.Helper()
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pgid := cmd.Process.Pid
	t.Cleanup(func() {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		_ = cmd.Wait()
	})
	if _, err := io.Copy(io.Discard, out); err != nil {
		t.Fatal(err)
	}
	return pgid
}

// regression: #9215
func TestGroupEmptyZombie(t *testing.T) {
	pgid := startGroup(t, "exit 0")
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		empty, err := GroupEmpty(pgid)
		if empty && err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("group %d holding only a zombie: empty=%t err=%v, want empty", pgid, empty, err)
		}
	}
}

// A running member keeps the group non-empty even when its leader is a zombie.
func TestGroupEmptyLiveMember(t *testing.T) {
	pgid := startGroup(t, "sleep 300 >/dev/null 2>&1 & exit 0")
	// Give the leader time to become a zombie beside its running child.
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if empty, err := GroupEmpty(pgid); empty || err != nil {
			t.Fatalf("group %d with a running member: empty=%t err=%v", pgid, empty, err)
		}
	}
}
