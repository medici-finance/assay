package wiring

import (
	"os"
	"os/exec"
	"testing"
)

// TestMainRerun runs the tests of the nightly repeat of checks: its script against a stand-in for
// statusgen, and its workflow file. Without --cases that also plants faults, which takes minutes.
func TestMainRerun(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("SKIP (could-not-check, not a pass): no python3 on this host")
	}
	cmd := exec.Command("python3", "-I", "../.github/scripts/main-rerun.test.py", "--cases")
	cmd.Env = append(os.Environ(), "TMPDIR="+t.TempDir())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
