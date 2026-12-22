//go:build unix

package process

import (
	"io"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// plantZombie starts a child in its own process group that exits at once and
// stays unreaped until the test ends, so the group holds only a zombie.
func plantZombie(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("true")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cmd.Wait(); err != nil {
			t.Errorf("reap planted zombie: %v", err)
		}
	})
	// EOF: the child has closed its stdout on the way out.
	if _, err := io.Copy(io.Discard, out); err != nil {
		t.Fatal(err)
	}
	// Positive control: an unreaped child still answers signal 0.
	if err := syscall.Kill(cmd.Process.Pid, 0); err != nil {
		t.Fatalf("fixture: signal 0 to the unreaped child: %v", err)
	}
	return cmd.Process.Pid
}

// regression: #9215
func TestTreeZombieIsEmpty(t *testing.T) {
	pid := plantZombie(t)
	// The exit closes stdout a moment before the process reads as a zombie.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		empty, err := (unixTree{}).empty(&os.Process{Pid: pid})
		if empty && err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("group %d holding only a zombie: empty=%t err=%v, want empty", pid, empty, err)
		}
	}
}
