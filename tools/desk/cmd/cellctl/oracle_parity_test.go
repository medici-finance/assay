//go:build darwin || linux

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/confinement/testfixture"
)

// insideSandbox is how the suite says that it copes without a sandbox of its own.
const insideSandbox = "parity: inside a sandbox"

// onlyScrubbed: nothing but cells that need a sandbox went wrong, so one that cannot work explains it,
// unless the suite already did without one.
func onlyScrubbed(only, out string) bool {
	if strings.Contains(out, insideSandbox) {
		return false
	}
	if only != "" {
		return strings.HasPrefix(only, "scrubbed/")
	}
	cells := strings.Split(out, "DIVERGENT  ")[1:]
	for _, cell := range cells {
		if !strings.HasPrefix(cell, "scrubbed/") {
			return false
		}
	}
	return len(cells) > 0
}

// A cell that diverges where the suite copes without a sandbox is a fault, and nothing may explain it away.
func TestOnlyScrubbed(t *testing.T) {
	suite, err := os.ReadFile("../../../cellctl/tests/parity.test.sh")
	if err != nil || !strings.Contains(string(suite), `echo "`+insideSandbox) {
		t.Fatalf("the suite does not say %q: %v", insideSandbox, err)
	}
	const scrubbed, other = "DIVERGENT  scrubbed/claude/tmux/desk\n", "DIVERGENT  house/claude/tmux/check\n"
	for _, c := range []struct {
		only, out string
		want      bool
	}{
		{"", scrubbed, true},
		{"", scrubbed + other, false},
		{"", "parity: 200 cells, 0 divergent\n", false},
		{"scrubbed/claude/tmux/desk", scrubbed, true},
		{"house/claude/tmux/check", other, false},
		{"", insideSandbox + ", so\n" + scrubbed, false},
		{"scrubbed/claude/tmux/desk", insideSandbox + ", so\n" + scrubbed, false},
	} {
		if got := onlyScrubbed(c.only, c.out); got != c.want {
			t.Errorf("%q, %q: %v, want %v", c.only, c.out, got, c.want)
		}
	}
}

// regression: #6455
// regression: #9132
func TestShellOracleParity(t *testing.T) {
	t.Parallel()
	suite, err := filepath.Abs("../../../cellctl/tests/parity.test.sh")
	if err != nil {
		t.Fatal(err)
	}
	oracle, err := filepath.Abs("../../../cellctl/testdata/cellctl-shell-oracle.sh")
	if err != nil {
		t.Fatal(err)
	}
	binary := cellctlBinary(t)
	run := func(t *testing.T, impl, only, want string, code int) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "bash", suite)
		cmd.Dir = t.TempDir()
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "CELLCTL_A=" + oracle, "CELLCTL_B=" + impl, "PARITY_ONLY=" + only, "KUBECONFIG=/dev/null",
			"ASSAY_REQUIRE_BWRAP=" + os.Getenv("ASSAY_REQUIRE_BWRAP")}
		out, err := cmd.CombinedOutput()
		got := 0
		if err != nil {
			if e, ok := err.(*exec.ExitError); ok {
				got = e.ExitCode()
			} else {
				t.Fatal(err)
			}
		}
		if got != code || !strings.Contains(string(out), want) {
			t.Errorf("parity exit=%d want=%d: %v\n%s", got, code, err, out)
			if onlyScrubbed(only, string(out)) {
				testfixture.MissingBubblewrap(t) // the suite knows a missing one; this names one that cannot work
			}
			t.FailNow()
		}
		t.Log(want)
	}
	t.Run("matrix", func(t *testing.T) { t.Parallel(); run(t, binary, "", "parity: 200 cells, 0 divergent", 0) })
	// A second site or extension must not inherit an exemption from the known labels row.
	// These wrappers change the real binary's output, never the expected oracle output.
	for _, tc := range []struct{ name, only, mutation string }{
		{"unknown-label-text", "house/claude/tmux/check", `sed 's/labels: the cell/labels: unexpected the cell/'`},
		{"label-state", "house/claude/tmux/check", `sed 's/?     could-not-check: labels:/MISS  labels:/'`},
		{"false-clean-summary", "house/claude/tmux/check", `sed 's/^\[check\] every checked.*/[check] all preconditions met/'`},
		{"new-label-state", "house/github/-/new", `sed 's/labels: NOT ENSURED/labels: ensured/'`},
		{"other-diagnostic", "house/claude/tmux/check", `cat; printf 'unexpected diagnostic\n'`},
		{"exit-status", "house/claude/tmux/check", `cat`},
		{"unknown-set-notice", "k8s/codex/tmux/set", `cat; printf '[set] notice: unexpected extension\n'`},
		{"second-site", "container/claude/tmux/status", `cat; printf '  ?     could-not-check: labels: unexpected second site\n'`},
		{"scrubbed-claude-probe", "scrubbed/claude/tmux/check", `sed 's/harness login under the cell home/unexpected probe/'`},
		{"scrubbed-codex-probe", "scrubbed/codex/tmux/check", `sed 's/codex --version/unexpected probe/'`},
		{"plan-bytes", "scrubbed/claude/tmux/desk", `awk '$0 == "[plan] env KUBECONFIG=/dev/null" { $0 = "[plan] env KUBECONFIG=wrong" } { print }'`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			impl := filepath.Join(t.TempDir(), "cellctl-mutant")
			script := "#!/bin/bash\nout=$(" + strconv.Quote(binary) + " \"$@\" 2>&1); rc=$?\nprintf '%s\\n' \"$out\" | { " + tc.mutation + "; }\n"
			if tc.name == "exit-status" {
				script += "exit 7\n"
			} else {
				script += "exit \"$rc\"\n"
			}
			control := "#!/bin/bash\nexec " + strconv.Quote(binary) + " \"$@\"\n"
			if err := os.WriteFile(impl, []byte(control), 0o700); err != nil {
				t.Fatal(err)
			}
			run(t, impl, tc.only, "parity: 1 cells, 0 divergent", 0)
			if err := os.WriteFile(impl, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			run(t, impl, tc.only, "DIVERGENT  "+tc.only, 1)
		})
	}
}

// A Verify row runs the harness as `sh parity.test.sh`. Under dash, or bash in POSIX mode
// (macOS sh), the bash body must still run, and a divergence must still exit 1, not 0 or 2.
// regression: #7068
func TestParityRunsUnderSh(t *testing.T) {
	t.Parallel()
	suite, err := filepath.Abs("../../../cellctl/tests/parity.test.sh")
	if err != nil {
		t.Fatal(err)
	}
	oracle, err := filepath.Abs("../../../cellctl/testdata/cellctl-shell-oracle.sh")
	if err != nil {
		t.Fatal(err)
	}
	mutant := filepath.Join(t.TempDir(), "oracle-mutant")
	body := "#!/bin/bash\nout=$(" + strconv.Quote(oracle) + " \"$@\" 2>&1); rc=$?\nprintf '%s\\nunexpected diagnostic\\n' \"$out\"\nexit \"$rc\"\n"
	if err := os.WriteFile(mutant, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	shells := [][]string{{"sh"}, {"bash", "--posix"}}
	if _, err := exec.LookPath("dash"); err == nil {
		shells = append(shells, []string{"dash"})
	}
	const only = "house/claude/tmux/check"
	for _, sh := range shells {
		for _, tc := range []struct {
			impl, want string
			code       int
		}{
			{oracle, "parity: 1 cells, 0 divergent", 0},
			{mutant, "DIVERGENT  " + only, 1},
		} {
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
			cmd := exec.CommandContext(ctx, sh[0], append(sh[1:], suite)...)
			cmd.Dir = t.TempDir()
			cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "CELLCTL_A=" + oracle, "CELLCTL_B=" + tc.impl, "PARITY_ONLY=" + only, "KUBECONFIG=/dev/null",
				"ASSAY_REQUIRE_BWRAP=" + os.Getenv("ASSAY_REQUIRE_BWRAP")}
			out, err := cmd.CombinedOutput()
			cancel()
			got := 0
			if err != nil {
				e, ok := err.(*exec.ExitError)
				if !ok {
					t.Fatal(err)
				}
				got = e.ExitCode()
			}
			if got != tc.code || !strings.Contains(string(out), tc.want) {
				t.Fatalf("%v parity exit=%d want=%d (%s)\n%s", sh, got, tc.code, tc.want, out)
			}
		}
	}
}

// The parity suite copies its fixture repository with a strict `cp -pRP`. A commit that forks
// `git maintenance run --auto` leaves a detached process creating and removing
// objects/maintenance.lock under that copy, so no commit in the suite may start one.
// regression: #9740
func TestParityFixtureQuiet(t *testing.T) {
	t.Parallel()
	suite, err := filepath.Abs("../../../cellctl/tests/parity.test.sh")
	if err != nil {
		t.Fatal(err)
	}
	oracle, err := filepath.Abs("../../../cellctl/testdata/cellctl-shell-oracle.sh")
	if err != nil {
		t.Fatal(err)
	}
	trace := filepath.Join(t.TempDir(), "git.trace")
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", suite)
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "CELLCTL_A=" + oracle, "CELLCTL_B=" + oracle, "PARITY_ONLY=house/claude/tmux/check",
		"KUBECONFIG=/dev/null", "ASSAY_REQUIRE_BWRAP=" + os.Getenv("ASSAY_REQUIRE_BWRAP"), "GIT_TRACE=" + trace}
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "parity: 1 cells, 0 divergent") {
		t.Fatalf("parity: %v\n%s", err, out)
	}
	body, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	// Control: without the fixture's commit in the trace, a clean trace says nothing.
	if !strings.Contains(string(body), "commit -qm init") {
		t.Fatalf("could not check: the trace does not show the fixture commit:\n%s", body)
	}
	for _, line := range strings.Split(string(body), "\n") {
		if strings.Contains(line, "maintenance run --auto") || strings.Contains(line, "gc --auto") {
			t.Fatalf("a parity fixture commit started automatic maintenance: %s", line)
		}
	}
}

// Shared expectations belong to transcript comparisons, not package startup:
// helper subprocesses re-execute this binary from arbitrary fixture directories.
// regression: #6455
func TestParityFixtureInit(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "-test.run=^$")
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"HOME=" + t.TempDir(), "PATH=" + os.Getenv("PATH"), "KUBECONFIG=/dev/null"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("test-binary startup outside its package: %v\n%s", err, out)
	}
}
