package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// scrubbedShellKeys is every registry key whose value the launching shell may put into a scrubbed
// launch, with the docs/cellctl.md statement that allows it. Any other key is a leak.
var scrubbedShellKeys = map[string]string{
	"TERM":              "passed through from the parent",
	"LANG":              "passed through from the parent",
	envAssayTelemetry:   "reduced to 0 or 1",
	"CELL_GO_CACHE":     "an explicitly set parent budget can cross",
	"MUHAR_LEASE_DIR":   "an explicitly set parent budget can cross",
	"MUHAR_TOTAL_SLOTS": "an explicitly set parent budget can cross",
}

// loadScrubbedDemo writes a scrubbed cell with extra appended to its cell.env.
func loadScrubbedDemo(t *testing.T, root, extra string) {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	writeCell(t, root, "demo", "CELL=demo\nCELL_KIND=scrubbed\nCELL_REPO="+cellEnvPathFor(runtime.GOOS, repo)+
		"\nCELL_REPO_SLUG=example-org/example-repo\n"+extra)
}

// plantedValue is what a test exports for key: a path nothing else has, or for a key with a
// closed set of values one a scrubbed cell accepts, since any other is only refused.
func plantedValue(key string) string {
	switch key {
	case "CELL_HARNESS":
		return "codex"
	case "CELL_FORGE":
		return "gitlab"
	case "CELL_GO_CACHE":
		if runtime.GOOS == "windows" { // no managed cache there
			return "off"
		}
		return "on"
	case "DESKD":
		return "0"
	case "CELL_KIND_OVERRIDE_INTERNAL":
		return "scrubbed"
	}
	return "/planted/by-the-shell"
}

// composeDemo loads the cell as every verb does and composes the launch environment of the
// harness the cell resolves; refused is true when cellctl refused instead, which hands the harness nothing.
func composeDemo() (pairs []string, refused bool) {
	code := dieRun(func() {
		c := loadCell("demo")
		pairs = c.scrubbedComposeEnv("worker-desk", c.Harness, "s").Pairs
	})
	return pairs, code != -1
}

// TestScrubbedIgnoresShellValues plants, one at a time, a value for every key the registry
// knows in the launching shell. No value may reach the composed environment of a cell that does
// not configure the key. The keys come from the registry, so a new one is planted without anyone
// adding it here.
//
// regression: #10076
func TestScrubbedIgnoresShellValues(t *testing.T) {
	root := defaultsRoot(t)
	stubHarnessesOnPath(t)
	loadScrubbedDemo(t, root, "")
	for _, k := range scrubbedOwnKeys {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	clean, refused := composeDemo()
	if refused {
		t.Fatal("fixture: the cell does not load with nothing planted")
	}
	for _, k := range envKeys {
		// The cells root finds the cell; PATH finds the harness and git.
		if k.key == "CELLS_ROOT" || k.key == "PATH" {
			continue
		}
		t.Run(k.key, func(t *testing.T) {
			t.Setenv(k.key, plantedValue(k.key))
			pairs, refused := composeDemo()
			if refused {
				t.Fatal("the planted launch was refused, so this case tests nothing: plant a value the cell accepts")
			}
			if got, want := envValue(pairs, "PATH"), envValue(clean, "PATH"); got != want {
				t.Errorf("PATH = %q with %s in the launching shell, want %q", got, k.key, want)
			}
			if scrubbedShellKeys[k.key] != "" {
				return
			}
			if got, want := strings.Join(pairs, "\n"), strings.Join(clean, "\n"); got != want {
				t.Errorf("%s from the launching shell changed the composed environment:\n%s\nwant:\n%s", k.key, got, want)
			}
		})
	}
}

// TestScrubbedHarnessFromCell: the resolved harness names a PATH element, so it too comes from
// the cell, or from the machine-wide defaults file, and never from the launching shell.
//
// regression: #10076
func TestScrubbedHarnessFromCell(t *testing.T) {
	for _, tc := range []struct{ name, shell, cellEnv, defaults, want string }{
		{"unset in the cell", "codex", "", "", "claude"},
		{"set in the cell", "claude", "CELL_HARNESS=codex\n", "", "codex"},
		{"set in the defaults file", "claude", "", "CELL_HARNESS=codex\n", "codex"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := defaultsRoot(t)
			bin := stubHarnessesOnPath(t)
			// Each harness in its own directory, so the PATH element tells them apart.
			other := t.TempDir()
			if err := os.Rename(filepath.Join(bin, "codex"), filepath.Join(other, "codex")); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", other+string(os.PathListSeparator)+os.Getenv("PATH"))
			dirs := map[string]string{"claude": bin, "codex": other}
			loadScrubbedDemo(t, root, tc.cellEnv)
			if tc.defaults != "" {
				writeDefaults(t, root, tc.defaults)
			}
			t.Setenv("CELL_HARNESS", tc.shell)
			pairs, refused := composeDemo()
			if refused {
				t.Fatal("the cell was refused")
			}
			if got := envValue(pairs, "PATH"); !valueIn(dirs[tc.want], filepath.SplitList(got)) {
				t.Errorf("PATH = %q, want the %s directory %q", got, tc.want, dirs[tc.want])
			}
		})
	}
}

// TestScrubbedPinNotice: `set` says which model pins the next launch will not read, so it judges
// the harness that launch uses and not the one the launching shell exports.
//
// regression: #10076
func TestScrubbedPinNotice(t *testing.T) {
	for _, tc := range []struct{ name, cellEnv, dead string }{
		{"unset in the cell", "", "CODEX_MODEL_worker_desk"},
		{"set in the cell", "CELL_HARNESS=codex\n", "DESK_MODEL_worker_desk"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := defaultsRoot(t)
			stubHarnessesOnPath(t)
			loadScrubbedDemo(t, root, tc.cellEnv)
			shell := "codex"
			if tc.cellEnv != "" {
				shell = "claude"
			}
			t.Setenv("CELL_HARNESS", shell)
			for _, key := range []string{"DESK_MODEL_worker_desk", "CODEX_MODEL_worker_desk"} {
				code, _, errOut := setNotice(t, "demo", key+"=some-model")
				if code != 0 || strings.Contains(errOut, "could not check") {
					t.Fatalf("set %s: code=%d stderr=%q", key, code, errOut)
				}
				if got, want := strings.Contains(errOut, key+" is written but NOT read"), key == tc.dead; got != want {
					t.Errorf("%s: NOT read notice = %v, want %v; stderr=%q", key, got, want, errOut)
				}
			}
		})
	}
}

// TestScrubbedCellValuesArrive is the other half: a value the cell configures still
// arrives, and wins over the one the launching shell exports.
//
// regression: #10076
func TestScrubbedCellValuesArrive(t *testing.T) {
	for _, tc := range []struct{ key, into string }{
		{"CELL_PATH", "PATH"}, {"DESK_TOOLS_BIN", "PATH"}, {"CELL_ROOTS", "DESK_ROOTS"},
		{"CELL_DB_DSN", envCellDBDSN}, {"CELL_DB_PASSFILE", envCellDBPassfile},
	} {
		t.Run(tc.key, func(t *testing.T) {
			root := defaultsRoot(t)
			stubHarnessesOnPath(t)
			t.Setenv(tc.key, "/planted/by-the-shell")
			extra := tc.key + "=/configured/by-the-cell\n"
			if tc.key == "CELL_DB_PASSFILE" {
				extra += "CELL_DB_DSN=host=db.example.com\n"
			}
			loadScrubbedDemo(t, root, extra)
			pairs, refused := composeDemo()
			if refused {
				t.Fatal("the cell was refused")
			}
			got := envValue(pairs, tc.into)
			if !strings.Contains(got, "/configured/by-the-cell") || strings.Contains(got, "/planted/") {
				t.Errorf("%s = %q, want the cell's own %s", tc.into, got, tc.key)
			}
		})
	}
}

// TestScrubbedOwnKeysIndependent plants each own key in the launching shell of a cell that
// configures all the others. One value can need another to be composed at all (PGPASSFILE needs
// the DSN), and a cell that sets nothing never shows that leak.
//
// regression: #10076
func TestScrubbedOwnKeysIndependent(t *testing.T) {
	configured := map[string]string{
		"CELL_PATH": "/configured/path", "DESK_TOOLS_BIN": "/configured/tools",
		"CELL_ROOTS": "example-org/example-repo=/configured/root", "CELL_DB_DSN": "host=db.example.com",
		"CELL_DB_PASSFILE": "/configured/passfile",
	}
	for k := range configured { // not scrubbedOwnKeys: a key missing from the list must fail here
		t.Run(k, func(t *testing.T) {
			root := defaultsRoot(t)
			stubHarnessesOnPath(t)
			var extra strings.Builder
			for other, value := range configured {
				if other != k {
					extra.WriteString(other + "=" + value + "\n")
				}
			}
			loadScrubbedDemo(t, root, extra.String())
			t.Setenv(k, "/planted/by-the-shell")
			pairs, refused := composeDemo()
			if refused {
				t.Fatal("the cell was refused")
			}
			if got := strings.Join(pairs, "\n"); strings.Contains(got, "/planted/") {
				t.Errorf("%s from the launching shell reached the composed environment:\n%s", k, got)
			}
		})
	}
}

// TestHouseKeepsShellToolsDir: the rule is the scrubbed kind's alone. The same
// export still reaches a house cell.
//
// regression: #10076
func TestHouseKeepsShellToolsDir(t *testing.T) {
	root := defaultsRoot(t)
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	path := cellEnvPathFor(runtime.GOOS, repo)
	writeCell(t, root, "demo", "CELL=demo\nCELL_KIND=house\nCELL_REPO="+path+"\nCELL_ROOTS=example-org/example-repo="+path+"\n")
	t.Setenv("DESK_TOOLS_BIN", "/exported/tools")
	if got := deskToolsBin(loadCell("demo").Env); got != "/exported/tools" {
		t.Errorf("house cell desk-tools bindir = %q, want the exported one", got)
	}
}

// composedEnvTable reads the variable names of the table under "### The composed environment".
func composedEnvTable(t *testing.T, doc string) []string {
	t.Helper()
	_, section, ok := strings.Cut(doc, "\n### The composed environment\n")
	if !ok {
		t.Fatal(`docs/cellctl.md has no "### The composed environment" section`)
	}
	section, _, _ = strings.Cut(section, "\n### ")
	_, table, ok := strings.Cut(section, "\n| Variable | Value |\n|---|---|\n")
	if !ok {
		t.Fatal("the composed environment section has no Variable/Value table")
	}
	table, _, _ = strings.Cut(table, "\n\n")
	var keys []string
	for _, m := range regexp.MustCompile("(?m)^\\| `?([A-Z][A-Z0-9_]*)`? \\|").FindAllStringSubmatch(table, -1) {
		keys = append(keys, m[1])
	}
	if rows := strings.Count(strings.TrimSpace(table), "\n") + 1; rows != len(keys) {
		t.Fatalf("read %d variables from %d table rows", len(keys), rows)
	}
	return keys
}

// TestScrubbedEnvTableMatchesCode holds the hand-written table to the code in both directions:
// every key the launch can compose has one row, and every row names a key it can compose. The
// managed Go cache's variables are the one group the section describes in prose instead.
//
// regression: #10076
func TestScrubbedEnvTableMatchesCode(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "cellctl.md"))
	if err != nil {
		t.Fatal(err)
	}
	inCode := append([]string(nil), scrubbedEnvKeys...)
	budget := &Cell{Env: envWith(map[string]string{"MUHAR_LEASE_DIR": "/lease", "MUHAR_TOTAL_SLOTS": "1"})}
	for _, kv := range budget.muharBudgetEnv(nil) {
		k, _, _ := strings.Cut(kv, "=")
		inCode = append(inCode, k)
	}
	inDocs := map[string]int{}
	for _, k := range composedEnvTable(t, string(raw)) {
		inDocs[k]++
		if inDocs[k] == 2 {
			t.Errorf("the table lists %s twice", k)
		}
		if !valueIn(k, inCode) {
			t.Errorf("the table lists %s, which the scrubbed launch never composes", k)
		}
	}
	for _, k := range inCode {
		if inDocs[k] == 0 {
			t.Errorf("the scrubbed launch can compose %s, which the table does not list", k)
		}
	}
}
