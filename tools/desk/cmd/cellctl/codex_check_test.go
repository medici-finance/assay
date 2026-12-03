//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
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
	return c, record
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
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	calls := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	seen := map[string]bool{}
	for _, line := range calls {
		f := strings.SplitN(line, "\t", 3)
		if len(f) != 3 {
			t.Fatalf("malformed record line %q", line)
		}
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
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimRight(string(raw), "\n"), "\n") {
		if !strings.HasPrefix(line, "\t") {
			t.Errorf("house row imposed a Codex home: %q", line)
		}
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
