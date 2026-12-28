//go:build unix

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	switch {
	case os.Getenv("FLEET_TEST_MAIN") != "":
		main()
		os.Exit(0)
	case os.Getenv("FLEET_TEST_INIT") == "":
		os.Exit(m.Run())
	case os.Getpid() == 1:
		os.Exit(asInit())
	}
	os.Exit(underInit())
}

// underInit stands for the controller: it makes orphans while it waits for children of its own.
func underInit() int {
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	for i := range 100 {
		err := exec.Command("sh", "-c", fmt.Sprintf("(sleep 0.01 &) ; exit %d", i%2)).Run()
		if (err == nil) != (i%2 == 0) || err != nil && err.Error() != "exit status 1" {
			fmt.Println("exit status lost:", err)
			return 1
		}
	}
	for end := time.Now().Add(time.Minute); ; time.Sleep(20 * time.Millisecond) {
		left := ""
		stats, _ := filepath.Glob("/proc/[0-9]*/stat")
		for _, f := range stats {
			if b, _ := os.ReadFile(f); bytes.Contains(b, []byte(") Z ")) || bytes.Contains(b, []byte("(sleep)")) {
				left += string(b)
			}
		}
		if left == "" {
			break
		}
		if time.Now().After(end) {
			fmt.Printf("not gone: %s", left)
			return 1
		}
	}
	_ = syscall.Kill(1, syscall.SIGTERM)
	select {
	case <-term:
		return 7
	case <-time.After(time.Minute):
		fmt.Println("no SIGTERM")
		return 1
	}
}

func TestControllerAsPID1(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root for a new PID namespace")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("unshare", "--mount", "--pid", "--fork", "--kill-child", "--mount-proc", self)
	cmd.Env = append(os.Environ(), "FLEET_TEST_INIT=1")
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 7 {
		t.Fatalf("exit %d, want the child's 7: %s", code, out)
	}
}
