package deskkit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The pin-drift admission check offers the install advice only to an install that is behind.
// regression: #9622
func TestAdmitToolAheadRemedy(t *testing.T) {
	root := t.TempDir()
	line := "desk-tools v1.0.42 " + strings.Repeat("a", 64) + "\n"
	if err := os.WriteFile(filepath.Join(root, AssayVersionsFile), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	const install = "install the pinned desk-tools release"
	for running, behind := range map[string]bool{"v1.0.41": true, "v1.0.43": false, "v1.0.42+build.7": false} {
		_, c := admitTool(PreflightProbes{RunningTool: func() string { return running }}, root, "linux-amd64")
		if got := c.Remediation; strings.Contains(got, install) != behind {
			t.Errorf("running %s: remedy %q, want the install advice = %v", running, got, behind)
		}
	}
}
