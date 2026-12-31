package deskkit

import (
	"context"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// startupAllocCeiling bounds what this package allocates before main runs. Every desk command
// pays it on every run. It was about 54,400 when each pattern was compiled at start and about
// 1,250 once they were not; the count, unlike a time, does not depend on the machine's load.
const startupAllocCeiling = 5000

// A pattern (or table) added to this package must not go back to costing every command's start.
// Declare package-level patterns with lazyRegexp.
func TestPackageStartupStaysCheap(t *testing.T) {
	desk, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "writeguard")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-o", bin, "./cmd/writeguard")
	build.Dir = desk
	if out, err := offlineFixtureGo(t, build).CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	run := exec.CommandContext(ctx, bin)
	run.Dir = t.TempDir()
	home := t.TempDir()
	run.Env = []string{"HOME=" + home, "USERPROFILE=" + home, "GODEBUG=inittrace=1"}
	out, _ := run.CombinedOutput() // the exit code belongs to the empty hook payload
	line := regexp.MustCompile(`(?m)^init \S+/internal/deskkit @.* (\d+) allocs$`).FindSubmatch(out)
	if line == nil {
		t.Fatalf("no init trace for deskkit in:\n%s", out)
	}
	allocs, err := strconv.Atoi(string(line[1]))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("deskkit package init: %d allocations", allocs)
	if allocs > startupAllocCeiling {
		t.Fatalf("deskkit allocates %d times before main, want at most %d", allocs, startupAllocCeiling)
	}
}
