package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The --bottleneck-out tests drive the built CLI, because the defect they pin
// is a CLI one: a Verify row ran `statusgen --root <fixture> --bottleneck` on a
// read-only tree and the run failed (`mkdir .../docs/reports: read-only file
// system`, exit 1) before printing its report.

// runBottleneckCLI runs the built statusgen with args and returns stdout,
// stderr and the exit code (-1 when the process did not start).
func runBottleneckCLI(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(buildStatusgenBinary(t), args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("statusgen %v did not run: %v", args, err)
		}
		code = ee.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

// blockReportsDir makes <root>/docs/reports unwritable for every user: a
// regular file sits where the directory would be created, so the default
// write fails whatever the privileges (a chmod would not stop root).
func blockReportsDir(t *testing.T, root string) {
	t.Helper()
	writeTemp(t, filepath.Join(root, "docs"), "reports", "not a directory\n")
}

// onlyReport returns the single dated .md report in dir, failing otherwise.
func onlyReport(t *testing.T, dir string) string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("want exactly one report in %s, got %v (err %v)", dir, matches, err)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// regression: graph-execution/07 Verify row 4 on a read-only tree
func TestBottleneckOutUnwritableRoot(t *testing.T) {
	root := bottleneckFixtureRepo(t)
	blockReportsDir(t, root)

	// Positive control: without the flag the default write fails, so the
	// fixture really is the unwritable case.
	_, stderr, code := runBottleneckCLI(t, "--root", root, "--bottleneck")
	if code == 0 || !strings.Contains(stderr, "statusgen: bottleneck:") {
		t.Fatalf("control: default run on a blocked root exited %d, want non-zero bottleneck error; stderr:\n%s", code, stderr)
	}

	out := t.TempDir()
	stdout, stderr, code := runBottleneckCLI(t, "--root", root, "--bottleneck", "--bottleneck-out", out)
	if code != 0 {
		t.Fatalf("--bottleneck-out exited %d, want 0; stderr:\n%s", code, stderr)
	}
	if !strings.Contains(stdout, "**Likely constraint:**") {
		t.Fatalf("stdout carries no report:\n%s", stdout)
	}
	if got := onlyReport(t, out); got != stdout {
		t.Errorf("report file differs from stdout:\nfile:\n%s\nstdout:\n%s", got, stdout)
	}
}

// regression: graph-execution/07 shift history stays the root's
func TestBottleneckOutShiftReadsRoot(t *testing.T) {
	root := bottleneckFixtureRepo(t)
	reports := filepath.Join(root, "docs", "reports", "factory-floor")
	mustMkdirAll(t, reports)
	prior := time.Now().UTC().AddDate(0, 0, -2).Format("2006-01-02")
	writeTemp(t, reports, prior+".md", "**Likely constraint:** `verified`\n")

	out := t.TempDir()
	stdout, stderr, code := runBottleneckCLI(t, "--root", root, "--bottleneck", "--bottleneck-out", out)
	if code != 0 {
		t.Fatalf("--bottleneck-out exited %d; stderr:\n%s", code, stderr)
	}
	if !strings.Contains(stdout, "**Shift detected:**") {
		t.Errorf("shift against the root's prior report not detected:\n%s", stdout)
	}
	onlyReport(t, out)
	if names, _ := filepath.Glob(filepath.Join(reports, "*.md")); len(names) != 1 {
		t.Errorf("--bottleneck-out wrote into the root's report dir: %v", names)
	}
}

// regression: graph-execution/07 default location unchanged
func TestBottleneckOutDefaultKept(t *testing.T) {
	root := bottleneckFixtureRepo(t)
	stdout, stderr, code := runBottleneckCLI(t, "--root", root, "--bottleneck")
	if code != 0 {
		t.Fatalf("default --bottleneck exited %d; stderr:\n%s", code, stderr)
	}
	if got := onlyReport(t, filepath.Join(root, "docs", "reports", "factory-floor")); got != stdout {
		t.Errorf("default report file differs from stdout:\nfile:\n%s\nstdout:\n%s", got, stdout)
	}
}

// regression: graph-execution/07 orphan flag is a usage error
func TestBottleneckOutNeedsMode(t *testing.T) {
	root := bottleneckFixtureRepo(t)
	_, stderr, code := runBottleneckCLI(t, "--root", root, "--bottleneck-out", t.TempDir())
	if code != 2 || !strings.Contains(stderr, "--bottleneck-out requires --bottleneck") {
		t.Fatalf("orphan --bottleneck-out exited %d, want 2 with a usage error; stderr:\n%s", code, stderr)
	}
}
