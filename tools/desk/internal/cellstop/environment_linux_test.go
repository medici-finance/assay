package cellstop

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

// An environment of any length is read whole.
func TestLongEnvironmentIsReadWhole(t *testing.T) {
	cmd := exec.Command("sleep", "60")
	cmd.Env = []string{"A=" + strings.Repeat("a", 100<<10), "B=" + strings.Repeat("b", 100<<10), EnvCell + "=example"}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = cmd.Process.Kill(), cmd.Wait() })
	var env map[string]string
	for end := time.Now().Add(5 * time.Second); env[EnvCell] == "" && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		env, _, _ = processEnvironmentRead(cmd.Process.Pid)
	}
	if env[EnvCell] != "example" {
		t.Errorf("read %v", env)
	}
}
