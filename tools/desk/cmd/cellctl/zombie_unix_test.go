//go:build darwin || linux

package main

import (
	"os/exec"
	"strconv"
	"testing"
	"time"
)

// regression: #9215
func TestPidAliveZombie(t *testing.T) {
	cmd := exec.Command("/bin/sleep", "300")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := strconv.Itoa(cmd.Process.Pid)
	t.Cleanup(func() { _ = cmd.Wait() }) // reaps the zombie this test leaves
	if !pidAlive(pid) {
		t.Fatalf("running child %s read not alive", pid)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	// Not reaped: the killed child stays a zombie until cmd.Wait.
	for deadline := time.Now().Add(5 * time.Second); pidAlive(pid); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("zombie %s read as a running lock holder", pid)
		}
	}
}
