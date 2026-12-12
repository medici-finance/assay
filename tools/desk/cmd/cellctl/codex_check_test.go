//go:build darwin || linux

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/confinement/testfixture"
)

// codexCheckWorld puts the test harness on PATH as `codex`, gives the caller a HOME with no
// Codex home and no CODEX_HOME, and returns a codex cell of the given kind plus the file the
// harness records each run's CODEX_HOME, PATH and arguments to.
func codexCheckWorld(t *testing.T, kind string) (*Cell, string) {
	t.Helper()
	t.Setenv("PATH", filepath.Dir(buildTestHarness(t, "codex")))
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CODEX_HOME", "")
	record := filepath.Join(t.TempDir(), "calls")
	t.Setenv("CODEX_RECORD", record)
	t.Setenv("FEATURE_OUTPUT", "multi_agent stable true\n")
	c := &Cell{Name: "example-cell", Kind: kind, Harness: "codex", Home: t.TempDir(), Repo: t.TempDir(), Dir: t.TempDir(),
		Env: envWith(map[string]string{"CELL_PATH": "/usr/bin:/bin", "DESK_TOOLS_BIN": t.TempDir()})}
	writeTestFile(t, filepath.Join(c.Repo, "AGENTS.md"), "Assay resident operating rules\n")
	// A scrubbed probe is handed only the composed environment, so it reads this setting
	// from the cell's Codex home; a house probe reads FEATURE_OUTPUT above.
	harnessKnob(t, filepath.Join(c.Home, ".codex"), "FEATURE_OUTPUT", "multi_agent stable true\n")
	return c, record
}

// codexRuns reads every run the harness recorded: to CODEX_RECORD when the run inherited it,
// else to record under the Codex home it was given. Each run is its Codex home, PATH,
// arguments, and the comma-joined names of its environment.
func codexRuns(t *testing.T, files ...string) [][]string {
	t.Helper()
	var runs [][]string
	for _, p := range files {
		raw, err := os.ReadFile(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.TrimRight(string(raw), "\n"), "\n") {
			f := strings.SplitN(line, "\t", 4)
			if len(f) != 4 {
				t.Fatalf("malformed record line %q", line)
			}
			runs = append(runs, f)
		}
	}
	if len(runs) == 0 {
		t.Fatal("the harness recorded no runs")
	}
	return runs
}

// codexLogin gives a Codex home a saved login and the assay@assay plugin, as the harness reads them.
func codexLogin(t *testing.T, home string) {
	t.Helper()
	writeTestFile(t, filepath.Join(home, "auth.json"), "{}\n")
	writeTestFile(t, filepath.Join(home, "plugins.txt"), "assay@assay\n")
}

func writeTestFile(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runCodexRows(t *testing.T, c *Cell) (string, bool) {
	t.Helper()
	k := &checker{ok: true}
	out := captureStdout(t, func() { c.checkCodexHarness(k) })
	return out, k.ok
}

func missingCodexIsolation(t *testing.T, c *Cell, record, out string, ok bool) bool {
	t.Helper()
	if !testfixture.MissingBubblewrap(t) {
		return false
	}
	if ok || !strings.Contains(out, "MISS  codex --version") || !strings.Contains(out, "MISS  codex authenticated") {
		t.Fatalf("Codex rows passed without isolation: %s", out)
	}
	for _, path := range []string{record, filepath.Join(c.Home, ".codex", "record")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected harness run: %s (%v)", path, err)
		}
	}
	return true
}

// A scrubbed cell's launch runs Codex with CODEX_HOME=<cell home>/.codex and the composed PATH,
// so every Codex row of `check` must read that home: logged in there with assay@assay installed
// passes from a caller whose HOME has no Codex home, and every run the rows make carries the
// cell's CODEX_HOME and a PATH ending in CELL_PATH.
//
// regression: #8114
func TestCodexRowsReadCellHome(t *testing.T) {
	c, record := codexCheckWorld(t, "scrubbed")
	cellCodex := filepath.Join(c.Home, ".codex")
	codexLogin(t, cellCodex)
	out, ok := runCodexRows(t, c)
	if missingCodexIsolation(t, c, record, out, ok) {
		return
	}
	for _, row := range []string{
		"ok    codex --version",
		"ok    codex authenticated (codex login status, or equivalent) under CODEX_HOME=" + cellCodex,
		"ok    Codex multi_agent effective state is enabled",
		"ok    skills discoverable: marketplace plugin assay@assay, or .agents/skills/ placed (CODEX_HOME=" + cellCodex + ")",
		"still fail to refresh; cellctl smoke example-cell proves it answers",
	} {
		if !strings.Contains(out, row) {
			t.Errorf("missing %q in:\n%s", row, out)
		}
	}
	if !ok {
		t.Fatalf("a cell home with a login and the plugin was not clean:\n%s", out)
	}
	seen := map[string]bool{}
	var calls []string
	for _, f := range codexRuns(t, record, filepath.Join(cellCodex, "record")) {
		calls = append(calls, f[2])
		seen[f[2]] = true
		if f[0] != cellCodex {
			t.Errorf("codex %s ran with CODEX_HOME=%q, want the cell's %q", f[2], f[0], cellCodex)
		}
		if !strings.HasPrefix(f[1], filepath.Join(c.Dir, "shim")+":") || !strings.HasSuffix(f[1], ":/usr/bin:/bin") {
			t.Errorf("codex %s ran with PATH=%q, want the composed launch PATH", f[2], f[1])
		}
	}
	for _, verb := range []string{"--version", "login status", "features list", "plugin --help", "plugin list"} {
		if !seen[verb] {
			t.Errorf("no recorded run of codex %s; runs: %q", verb, calls)
		}
	}

	// The converse: the caller's own Codex home is logged in and the cell's is not. The rows
	// must not pass on the caller's login.
	for _, f := range []string{"auth.json", "plugins.txt"} {
		if err := os.Remove(filepath.Join(cellCodex, f)); err != nil {
			t.Fatal(err)
		}
	}
	codexLogin(t, filepath.Join(os.Getenv("HOME"), ".codex"))
	out, ok = runCodexRows(t, c)
	if ok || !strings.Contains(out, "MISS  codex authenticated") || !strings.Contains(out, "MISS  skills discoverable") {
		t.Fatalf("the caller's login answered for the cell home:\n%s", out)
	}
}

// A house cell's launch keeps the operator's own Codex home, so its rows read the checker's
// environment: no CODEX_HOME is imposed, and no smoke pointer is printed (smoke is scrubbed-only).
func TestCodexHouseRowsUseShell(t *testing.T) {
	c, record := codexCheckWorld(t, "house")
	codexLogin(t, filepath.Join(os.Getenv("HOME"), ".codex"))
	out, ok := runCodexRows(t, c)
	if !ok || strings.Contains(out, "cellctl smoke") {
		t.Fatalf("house rows:\n%s", out)
	}
	for _, f := range codexRuns(t, record) {
		if f[0] != "" {
			t.Errorf("house row imposed a Codex home: %q", f)
		}
	}
}

// A scrubbed cell's launch hands the harness only the composed allowlist, and its composed PATH
// starts in the cell's shim directory. So every Codex run `check` makes for a scrubbed cell must
// carry only allowlisted variables, never the checker's own environment: here a canary
// credential and an agent socket in the caller's environment must not reach any run. As in
// `cellctl smoke`, the probe's environment is the composed allowlist.
func TestCodexScrubbedProbeGetsComposedEnv(t *testing.T) {
	c, record := codexCheckWorld(t, "scrubbed")
	cellCodex := filepath.Join(c.Home, ".codex")
	codexLogin(t, cellCodex)
	t.Setenv("GH_TOKEN", "canary-not-a-credential")
	t.Setenv("SSH_AUTH_SOCK", filepath.Join(t.TempDir(), "agent"))
	out, ok := runCodexRows(t, c)
	if missingCodexIsolation(t, c, record, out, ok) {
		return
	}
	if !ok {
		t.Fatalf("a logged-in cell home was not clean:\n%s", out)
	}
	allowed := map[string]bool{}
	for _, k := range scrubbedEnvKeys {
		allowed[k] = true
	}
	for _, f := range codexRuns(t, record, filepath.Join(cellCodex, "record")) {
		for _, k := range strings.Split(f[3], ",") {
			if k != "" && !allowed[k] {
				t.Errorf("codex %s was handed %s, which the composed launch allowlist does not carry", f[2], k)
			}
		}
	}
}

// A scrubbed cell whose launch environment cannot be composed (an unresolvable Go cache policy,
// a forge endpoint that cannot be exported) is a row in `check`, never an exit: one MISS row
// names why, the Codex rows fail, and no run reaches the harness with any environment at all.
func TestCodexUncomposableEnvIsARow(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		set          func(c *Cell)
	}{
		{"go cache policy", "Go cache policy: CELL_GO_CACHE must be on or off", func(c *Cell) {
			c.Env.putFrom("CELL_GO_CACHE", "bogus", layerCellEnv)
		}},
		{"forge endpoint", "desk: cell forge endpoint must be parseable", func(c *Cell) {
			c.Forge = "gitlab"
			c.Env.putFrom("GITLAB_API_BASE", "https://gitlab.example.com/api/v4?ref=x", layerCellEnv)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, record := codexCheckWorld(t, "scrubbed")
			cellCodex := filepath.Join(c.Home, ".codex")
			codexLogin(t, cellCodex)
			tc.set(c)
			var out string
			var ok bool
			if code := dieRun(func() { out, ok = runCodexRows(t, c) }); code != -1 { // -1: did not exit
				t.Fatalf("check exited %d instead of reporting a row", code)
			}
			if ok || strings.Count(out, "MISS  codex probe environment") != 1 ||
				!strings.Contains(out, "MISS  codex probe environment composes for this cell: "+tc.reason) {
				t.Fatalf("want one MISS row naming %q:\n%s", tc.reason, out)
			}
			for _, row := range []string{"MISS  codex --version", "MISS  codex authenticated", "MISS  Codex multi_agent"} {
				if !strings.Contains(out, row) {
					t.Errorf("missing %q in:\n%s", row, out)
				}
			}
			for _, p := range []string{record, filepath.Join(cellCodex, "record")} {
				if _, err := os.Stat(p); err == nil {
					t.Errorf("codex ran although the cell's environment could not be composed (%s)", p)
				}
			}
		})
	}
}

// codexCmdOn resolves codex only on the composed PATH it is given. A harness on this process's
// PATH but not on the composed one fails the run as not found and is never started.
func TestCodexCmdOnIgnoresProcessPath(t *testing.T) {
	_, record := codexCheckWorld(t, "scrubbed")
	env := []string{"CODEX_RECORD=" + record}
	err := codexCmdOn(context.Background(), "", t.TempDir(), env, "--version").Run()
	if !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("codex missing from the composed PATH: got %v, want not found", err)
	}
	if _, err := os.Stat(record); err == nil {
		t.Fatal("codex was resolved on this process's PATH instead of the composed one")
	}
	// Positive control: the same harness on the composed PATH runs.
	if err := codexCmdOn(context.Background(), "", os.Getenv("PATH"), env, "--version").Run(); err != nil {
		t.Fatalf("codex on the composed PATH: %v", err)
	}
	if _, err := os.Stat(record); err != nil {
		t.Fatal("positive control: the harness on the composed PATH did not run")
	}
}

// codexLiteralRun matches a Codex CLI run spelled with the literal program name.
var codexLiteralRun = regexp.MustCompile(`exec\.Command(Context)?\(([^,()]+,\s*)?"codex"`)

// The class #8114 closes: a cellctl site that runs the Codex CLI by name builds its own
// environment, not the launch's. codexProbe is the one place cellctl runs it; a literal
// `exec.Command("codex", …)` anywhere else in the package is refused.
func TestCodexRunsGoThroughProbe(t *testing.T) {
	if !codexLiteralRun.MatchString(`cmd := exec.Command("codex", "login", "status")`) ||
		!codexLiteralRun.MatchString(`exec.CommandContext(ctx, "codex", "features", "list")`) {
		t.Fatal("positive control: the matcher no longer flags a planted literal Codex run")
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if codexLiteralRun.MatchString(line) {
				t.Errorf("%s:%d runs codex outside codexProbe: %s", f, i+1, strings.TrimSpace(line))
			}
		}
	}
}
