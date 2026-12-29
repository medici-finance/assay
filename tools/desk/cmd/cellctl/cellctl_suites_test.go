//go:build darwin || linux

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/medici-finance/assay/gitquiet/goquiet"
	"github.com/medici-finance/assay/tools/desk/internal/confinement/testfixture"
)

// runCellctlSuite runs one tools/cellctl/tests suite against a binary built from this tree, under
// the minimal environment TestDownShellSuite uses, from a throwaway working directory, and
// returns its output once the suite printed its own OK line. tools names the executables the
// suite takes from the system PATH; a missing one skips the test.
func runCellctlSuite(t *testing.T, suite string, tools []string, args ...string) string {
	t.Helper()
	return runCellctlSuiteFrom(t, suiteStart{}, suite, tools, args...)
}

// suiteStart is what a suite run changes about how the suite is started: the folder it is started
// in ("" for the throwaway one), variables added to its environment, and the time it may take (0
// for 4 minutes).
type suiteStart struct {
	dir   string
	env   []string
	limit time.Duration
}

func runCellctlSuiteFrom(t *testing.T, start suiteStart, suite string, tools []string, args ...string) string {
	t.Helper()
	path := []string{}
	for _, tool := range tools {
		found, err := exec.LookPath(tool)
		if err != nil {
			t.Skipf("%s is not on PATH", tool)
		}
		path = append(path, filepath.Dir(found))
	}
	path = append(path, "/usr/bin", "/bin")
	script, err := filepath.Abs(filepath.Join("..", "..", "..", "cellctl", "tests", suite))
	if err != nil {
		t.Fatal(err)
	}
	if start.limit == 0 {
		start.limit = 4 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), start.limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", append([]string{script}, args...)...)
	// A suite that runs out of time is asked to end first, so that its EXIT trap still stops the
	// tmux servers and programs it started; it is killed if it has not ended a minute later.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = time.Minute
	tmp, err := os.MkdirTemp("", "cellctl-suite-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(tmp); err != nil {
			t.Errorf("removing the scratch folder: %v", err)
		}
	})
	cmd.Dir = tmp
	if start.dir != "" {
		cmd.Dir = start.dir
	}
	cmd.Env = []string{
		"PATH=" + strings.Join(path, string(os.PathListSeparator)),
		"CELLCTL=" + cellctlBinary(t), "TMPDIR=" + tmp, "HOME=" + tmp, "LC_ALL=C",
	}
	if suite == "scrubbed-cell.test.sh" && testfixture.MissingBubblewrap(t) {
		cmd.Env = append(cmd.Env, "CELLCTL_EXPECT_MISSING_BWRAP=1")
	}
	cmd.Env = append(cmd.Env, start.env...)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "\n"+suite+": OK\n") {
		t.Fatalf("%s %s: %v\n%s", suite, strings.Join(args, " "), err, out)
	}
	return string(out)
}

// TestHarnessShellSuite runs tools/cellctl/tests/harness.test.sh against the Go binary. No
// workflow named the suite, so its `check` rows kept the `codex config get` stub and label that
// f53fed97f retired, and its `set` refusal rows kept the two-harness wording, all red against
// this binary unnoticed (#6175).
//
// regression: #6175
func TestHarnessShellSuite(t *testing.T) {
	t.Parallel()
	out := runCellctlSuite(t, "harness.test.sh", []string{"bash", "git"})
	if n := strings.Count(out, "\n  ok    "); n < 40 {
		t.Fatalf("harness.test.sh ran only %d assertions:\n%s", n, out)
	}
}

// TestReviewDeskAliasShellSuite runs tools/cellctl/tests/review-desk-alias.test.sh against the Go
// binary, so the retired review name stays a working alias in the binary as well as the oracle.
func TestReviewDeskAliasShellSuite(t *testing.T) {
	t.Parallel()
	out := runCellctlSuite(t, "review-desk-alias.test.sh", []string{"bash", "git"})
	if n := strings.Count(out, "\n  ok    "); n < 7 {
		t.Fatalf("review-desk-alias.test.sh ran only %d assertions:\n%s", n, out)
	}
}

// TestProviderShellSuite runs tools/cellctl/tests/provider.test.sh against the Go binary. The
// suite asserted per-tier provider models (a glm flash variant for the mid tier, the
// --model-top/mid/fast flags, CELL_TIER_MODEL_<TIER>) that only the shell oracle carried, so it ran
// against the oracle alone. #6183 retired those from the oracle and the suite; a model per tier or
// role is model policy's job, and this run keeps the binary on the same rows.
//
// regression: #6183
func TestProviderShellSuite(t *testing.T) {
	t.Parallel()
	out := runCellctlSuite(t, "provider.test.sh", []string{"bash", "git"})
	if n := strings.Count(out, "\n  ok    "); n < 60 {
		t.Fatalf("provider.test.sh ran only %d assertions:\n%s", n, out)
	}
}

// TestCellSetShellSuite runs tools/cellctl/tests/cell-set.test.sh against the Go binary. f78a1c5db
// dropped the CELL_CONTAINER_LAUNCHER key from the launcher refusals, and `up` has waited for each
// role to start since ea4d3339c, so the suite's record-only tmux stub ran it into its timeout.
//
// regression: #6185
func TestCellSetShellSuite(t *testing.T) {
	t.Parallel()
	out := runCellctlSuite(t, "cell-set.test.sh", []string{"bash", "git"})
	if n := strings.Count(out, "\n  ok    "); n < 95 {
		t.Fatalf("cell-set.test.sh ran only %d assertions:\n%s", n, out)
	}
}

// TestHerdrOrcaLaunchShellSuite runs tools/cellctl/tests/herdr-orca-launch.test.sh against the Go
// binary: the per-cell herdr workspace (74b06e2f4) and its refusals, and orca's up and down, with
// windows that really start their role.
//
// regression: #6185
func TestHerdrOrcaLaunchShellSuite(t *testing.T) {
	t.Parallel()
	out := runCellctlSuite(t, "herdr-orca-launch.test.sh", []string{"bash", "git"})
	if n := strings.Count(out, "\n  ok    "); n < 36 {
		t.Fatalf("herdr-orca-launch.test.sh ran only %d assertions:\n%s", n, out)
	}
}

// TestHouseCellShellSuite runs tools/cellctl/tests/house-cell.test.sh against the Go binary. The
// suite stopped at its refusing-deskwt case, whose boot 29488116b made a refusal.
//
// regression: #6185
func TestHouseCellShellSuite(t *testing.T) {
	t.Parallel()
	out := runCellctlSuite(t, "house-cell.test.sh", []string{"bash", "git"})
	if n := strings.Count(out, "\n  ok    "); n < 55 {
		t.Fatalf("house-cell.test.sh ran only %d assertions:\n%s", n, out)
	}
}

// TestModelOverrideShellSuite runs tools/cellctl/tests/model-override.test.sh against the Go binary.
//
// regression: #6185
func TestModelOverrideShellSuite(t *testing.T) {
	t.Parallel()
	out := runCellctlSuite(t, "model-override.test.sh", []string{"bash", "git"})
	if n := strings.Count(out, "\n  ok    "); n < 22 {
		t.Fatalf("model-override.test.sh ran only %d assertions:\n%s", n, out)
	}
}

// TestRootDriftShellSuite runs tools/cellctl/tests/root-drift.test.sh against the Go binary.
//
// regression: #6185
func TestRootDriftShellSuite(t *testing.T) {
	t.Parallel()
	out := runCellctlSuite(t, "root-drift.test.sh", []string{"bash", "git"})
	if n := strings.Count(out, "\n  ok    "); n < 14 {
		t.Fatalf("root-drift.test.sh ran only %d assertions:\n%s", n, out)
	}
}

// scrubbedCases maps every case of scrubbed-cell.test.sh to whether it needs the REAL tmux
// binary: a scrubbed cell's `check` has a tmux row, and `desk` (dry run included), `lock`,
// `status` and `down` drive a private-socket tmux server, which the suite never stubs because
// proving that isolation needs a real session. The other cases run anywhere.
var scrubbedCases = map[string]bool{
	"new": false, "check-pass": true, "check-pem": false, "check-roster": false,
	"check-home-mode": false, "env-scrub": true, "plan-grammar": true, "smoke-ready": false,
	"smoke-not-ready": false, "lock": true, "status": true, "down": true, "legacy-kinds": false,
	"deskwt-canary": true,
}

var scrubbedCaseArmRE = regexp.MustCompile(`(?m)^\s+([a-z][a-z-]*)\) case_[a-z_]+ ;;$`)

// scrubbedCaseDefRE reads each case_<name>() definition, so a case whose dispatch arm is written
// in a shape scrubbedCaseArmRE does not see is still counted.
var scrubbedCaseDefRE = regexp.MustCompile(`(?m)^case_([a-z][a-z_]*)\(\)\s*\{`)

// TestScrubbedCellShellSuite runs each case of tools/cellctl/tests/scrubbed-cell.test.sh against
// the Go binary. Cases that need a real tmux skip, by name, where tmux is not installed; every
// other case runs on every host. Its check-pass case kept the retired `codex config get` stub
// and its plan-grammar KEY-set row read ASSAY_TELEMETRY from the launching shell (#6175).
//
// regression: #6175
// regression: #9132
func TestScrubbedCellShellSuite(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "cellctl", "tests", "scrubbed-cell.test.sh"))
	if err != nil {
		t.Fatal(err)
	}
	var arms, defs, known []string
	for _, m := range scrubbedCaseArmRE.FindAllStringSubmatch(string(src), -1) {
		arms = append(arms, m[1])
	}
	for _, m := range scrubbedCaseDefRE.FindAllStringSubmatch(string(src), -1) {
		defs = append(defs, strings.ReplaceAll(m[1], "_", "-"))
	}
	for name := range scrubbedCases {
		known = append(known, name)
	}
	sort.Strings(arms)
	sort.Strings(defs)
	sort.Strings(known)
	if strings.Join(arms, " ") != strings.Join(known, " ") || strings.Join(defs, " ") != strings.Join(known, " ") {
		t.Fatalf("scrubbed-cell.test.sh arms %v, case functions %v, scrubbedCases %v: classify every case", arms, defs, known)
	}
	for _, name := range known {
		t.Run(name, func(t *testing.T) {
			tools := []string{"bash", "git"}
			if scrubbedCases[name] {
				if _, err := exec.LookPath("tmux"); err != nil {
					t.Skipf("case %s needs a real tmux binary, and tmux is not on PATH", name)
				}
				tools = append(tools, "tmux")
			}
			runCellctlSuite(t, "scrubbed-cell.test.sh", tools, "--case", name)
		})
	}
}

// desksuperviseBinary builds desksupervise from this tree: the drain reads its claims through it.
func desksuperviseBinary(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "desksupervise")
	cmd := exec.Command("go", "build", "-o", out, "./cmd/desksupervise")
	cmd.Dir = filepath.Join("..", "..")
	if b, err := goquiet.Cmd(cmd).CombinedOutput(); err != nil {
		t.Fatalf("building desksupervise: %v\n%s", err, b)
	}
	return out
}

// unwaitedInScript is a program bash starts and does not wait for: a process substitution, or a
// lone "&" ("&&", "&>" and ">&" are something else).
var unwaitedInScript = regexp.MustCompile(`[<>]\(|(^|[^&<>])&([^&>]|$)`)

// Bash does not wait for a process substitution or a background program. The live suite looks through /proc again and again,
// so one started per entry piles up where the machine's first process takes no note of ended
// programs: each leftover is an entry, and gets one of its own on the next look.
//
// regression: drain-live-leaves-nothing-behind
func TestDrainLiveSuiteStartsNothingUnwaited(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "cellctl", "tests", "drain-live.test.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "\nowned_pids(){") {
		t.Fatal("the suite's process search is not where this test looks for it")
	}
	for line, want := range map[string]bool{
		"x < <(y)": true, "tee >(y)": true, "sleep 9 &": true, "x & y": true, "(x &)": true, "x&": true,
		"x && y": false, "x 2>&1": false, "x &>log": false, "x >&2 || y": false, "f <<<$(y)": false,
	} {
		if unwaitedInScript.MatchString(line) != want {
			t.Errorf("%q read as unwaited: %v, want %v", line, !want, want)
		}
	}
	for i, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") && unwaitedInScript.MatchString(line) {
			t.Errorf("drain-live.test.sh:%d starts a process nobody waits for: %s", i+1, strings.TrimSpace(line))
		}
	}
}

// TestDrainLiveShellSuite runs tools/cellctl/tests/drain-live.test.sh against the Go binary: a
// drain of a really running house cell in a tmux server of the suite's own, with stand-in desks
// and one fixture claim, then `up` again (#5472). It runs twice: started from a
// throwaway folder without a UTF-8 locale, and from inside this checkout with one. This checkout
// turns the desk tools on, so a desksupervise started in it wants the checkout's own roster.
//
// regression: #5472
func TestDrainLiveShellSuite(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, dir, locale string }{
		{"throwaway folder, C locale", "", "C"},
		{"inside the checkout, UTF-8 locale", ".", "C.UTF-8"},
	} {
		t.Run(c.name, func(t *testing.T) {
			start := suiteStart{dir: c.dir, limit: 8 * time.Minute, env: []string{
				"DESKSUPERVISE=" + desksuperviseBinary(t), "DRAIN_LIVE_HOLD=5", "DRAIN_LIVE_LOCALE=" + c.locale}}
			out := runCellctlSuiteFrom(t, start, "drain-live.test.sh", []string{"bash", "git", "tmux", "ps"})
			if n := strings.Count(out, "\n  ok    "); n < 52 {
				t.Fatalf("drain-live.test.sh ran only %d assertions:\n%s", n, out)
			}
		})
	}
}
