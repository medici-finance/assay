//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// compiledProgram stands for a locally built executable: it has no #! line.
const compiledProgram = "\x7fELF\x02\x01\x01\x00compiled"

// pinWorld is a cell cellctl really launches: a stub harness records the window's environment, and
// each window is judged by deskboot's own step and by the file a name resolves to on its PATH.
type pinWorld struct {
	*policyFixture
	bin, shim, elsewhere, overlay, windowEnv, windowArgs string
}

func newPinWorld(t *testing.T, harness string) *pinWorld {
	t.Helper()
	w := &pinWorld{policyFixture: newPolicyFixture(t, "2.1.278")}
	w.prepareLocalLaunch(t)
	tmp := t.TempDir()
	w.bin, w.shim = filepath.Join(w.cellDir, "bin"), filepath.Join(w.cellDir, "shim")
	w.elsewhere, w.overlay = filepath.Join(tmp, "elsewhere"), filepath.Join(tmp, "overlay")
	w.windowEnv, w.windowArgs = filepath.Join(tmp, "window.env"), filepath.Join(tmp, "window.args")
	for _, d := range []string{w.bin, w.elsewhere} {
		must(t, os.MkdirAll(d, 0o755))
	}
	must(t, os.WriteFile(filepath.Join(w.cellDir, "cell.env"), []byte("CELL=example\nCELL_KIND=house\nCELL_ROOTS=example-org/example-repo="+w.repoDir+
		"\nCELL_REPO="+w.repoDir+"\nCELL_HARNESS="+harness+"\n"), 0o600))
	script := "#!/bin/sh\ncase \"$1\" in\n--version) echo '2.1.278 (stub)'; exit 0;;\nplugin) exit 0;;\nesac\nenv > '" + w.windowEnv + "'\nprintf '%s\\n' \"$@\" > '" + w.windowArgs + "'\n"
	for _, h := range []string{"claude", "codex"} {
		must(t, os.WriteFile(filepath.Join(w.binDir, h), []byte(script), 0o755))
	}
	return w
}

// tools makes a pinned directory holding the named tools.
func (w *pinWorld) tools(t *testing.T, names ...string) string {
	t.Helper()
	d := t.TempDir()
	for _, n := range names {
		must(t, os.WriteFile(filepath.Join(d, n), []byte("#!/bin/sh\nexit 0\n"), 0o755))
	}
	return d
}

func (w *pinWorld) launch(t *testing.T, pinned string, extra ...string) runResult {
	t.Helper()
	must(t, os.RemoveAll(w.windowEnv))
	args := append([]string{"desk", "example", "worker-desk", "--cadence", "off"}, extra...)
	r := w.run(t, []string{"CELLCTL_DESKWT=0", "DESK_TOOLS_BIN=" + pinned, "DESK_TOOLS_HOTFIX=" + w.overlay,
		"PATH=" + w.binDir + ":" + w.elsewhere + ":/usr/bin:/bin"}, args...)
	if !exists(w.windowEnv) {
		t.Fatalf("no window opened: %+v", r)
	}
	return r
}

// windowPath is the PATH the window's commands get: for codex the one cellctl hands it.
func (w *pinWorld) windowPath(t *testing.T) string {
	t.Helper()
	args, err := os.ReadFile(w.windowArgs)
	must(t, err)
	for _, a := range strings.Split(string(args), "\n") {
		if v, ok := strings.CutPrefix(a, "shell_environment_policy.set.PATH="); ok {
			return strings.Trim(v, `"`)
		}
	}
	env, err := os.ReadFile(w.windowEnv)
	must(t, err)
	for _, kv := range strings.Split(string(env), "\n") {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			return v
		}
	}
	t.Fatal("the window recorded no PATH")
	return ""
}

// runs is the file name resolves to in the window, "" for none.
func (w *pinWorld) runs(t *testing.T, name string) string {
	t.Helper()
	for _, d := range filepath.SplitList(w.windowPath(t)) {
		if p := filepath.Join(d, name); isExecFile(p) {
			return p
		}
	}
	return ""
}

func (w *pinWorld) wantPass(t *testing.T) {
	t.Helper()
	if out := binaryPinInWindow(t, w.windowEnv, w.repoDir); !strings.Contains(out, "deskboot: exit=0") {
		t.Errorf("deskboot's binary-pin step does not pass:\n%s", out)
	}
}

func (w *pinWorld) wantRefused(t *testing.T, name string) {
	t.Helper()
	if out := binaryPinInWindow(t, w.windowEnv, w.repoDir); !strings.Contains(out, "deskboot: exit=6") || !strings.Contains(out, "(tool "+name+")") {
		t.Errorf("deskboot's binary-pin step does not refuse %s:\n%s", name, out)
	}
}

func (w *pinWorld) wantRuns(t *testing.T, name, want string) {
	t.Helper()
	if got := w.runs(t, name); got != want {
		t.Errorf("%s resolves to %q in the window, want %q", name, got, want)
	}
}

func program(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	must(t, os.WriteFile(p, []byte(compiledProgram), 0o755))
	return p
}

// binaryPinInWindow runs deskboot's binary-pin step through its existing test driver (tag
// hotfixseam) with the cell variables the launched window recorded in envFile.
func binaryPinInWindow(t *testing.T, envFile, root string) string {
	t.Helper()
	driver := builtOnce(t, "deskboot.test", "test", "-c", "-tags", "hotfixseam", "../deskboot")
	b, err := os.ReadFile(envFile)
	must(t, err)
	cmd := exec.Command(driver, "-test.v", "-test.run=^TestBinaryPinE2EDriver$")
	cmd.Dir = filepath.Join("..", "deskboot")
	cmd.Env = append(os.Environ(), "HOTFIX_E2E_BINARYPIN="+root)
	seen := 0
	for _, kv := range strings.Split(string(b), "\n") {
		switch k, v, _ := strings.Cut(kv, "="); k {
		case "PATH":
			// The step looks for the shim directory here; the driver's own start needs git too.
			cmd.Env = append(cmd.Env, kv+":"+os.Getenv("PATH"))
			seen++
		case deskkit.CellMarkerEnv, "CELLS_ROOT", deskkit.DeskToolsBinEnv, deskkit.HotfixOverlayEnv:
			cmd.Env = append(cmd.Env, k+"="+v)
			seen++
		}
	}
	if seen != 5 {
		t.Fatalf("the window recorded %d of the 5 variables the step reads:\n%s", seen, b)
	}
	out, _ := cmd.CombinedOutput() // the driver prints the step's exit; the caller reads it
	return string(out)
}

// regression: #9798
// TestLaunchLeavesOutOwnPrograms: a cell with a compiled bin/deskd and bin/deskcli passes
// deskboot's own step after each launch. A link from an earlier launch stays and is refused, the
// launch and check name it with the rm command, and that command ends it.
func TestLaunchLeavesOutOwnPrograms(t *testing.T) {
	w := newPinWorld(t, "claude")
	pinned := w.tools(t, "deskboard")
	deskd, link := program(t, w.bin, "deskd"), filepath.Join(w.shim, "deskd")
	program(t, w.bin, "deskcli")
	check := func() string {
		return w.run(t, []string{"DESK_TOOLS_BIN=" + pinned, "PATH=" + w.binDir + ":/usr/bin:/bin"}, "check", "example").stdout
	}
	for range 2 {
		r := w.launch(t, pinned)
		if strings.Count(r.stderr, "cellctl NOTICE") != 1 || !strings.Contains(r.stderr, "not linked into the desk shims: deskcli, deskd from "+w.bin) {
			t.Errorf("the launch does not name the left-out programs once:\n%s", r.stderr)
		}
		w.wantPass(t)
		w.wantRuns(t, "deskd", "")
		w.wantRuns(t, "deskboard", filepath.Join(w.shim, "deskboard"))
	}
	if out := check(); strings.Contains(out, "desk shims") {
		t.Errorf("check reports a link that is not there:\n%s", out)
	}

	must(t, os.Symlink(deskd, link))
	r := w.launch(t, pinned)
	w.wantRefused(t, "deskd")
	remedy := "deskboot refuses the earlier launch's link " + link + " unless it leads to a pinned desk tool; remove it once with: rm " + link + "\n"
	if !strings.Contains(r.stderr, remedy) || !strings.Contains(check(), "  ?     could-not-check: desk shims: "+remedy) {
		t.Errorf("the launch or check does not name the old link:\n%s", r.stderr)
	}
	must(t, os.Remove(link))
	w.launch(t, pinned)
	w.wantPass(t)
	if got := readFile(t, w.bin, "deskd"); got != compiledProgram {
		t.Errorf("the cell's own deskd was changed: %q", got)
	}
}

// TestLaunchKeepsRefusal: only the two own programs are left out. Any other program in <cell>/bin
// is linked and refused as before, also one named like a desk tool that DESK_TOOLS_BIN
// lacks, and an earlier shim stays refused when a launch has another DESK_TOOLS_BIN.
func TestLaunchKeepsRefusal(t *testing.T) {
	for _, name := range []string{"deskboard", "deskclaim", "helper"} {
		t.Run(name, func(t *testing.T) {
			w := newPinWorld(t, "claude")
			pinned := w.tools(t, "deskboard")
			program(t, w.bin, name)
			w.launch(t, pinned)
			w.wantRefused(t, name)
			w.launch(t, pinned, "--harness", "codex")
			w.wantRefused(t, name)
		})
	}
	for _, second := range []string{"missing", "empty", "partial"} {
		t.Run(second+" DESK_TOOLS_BIN", func(t *testing.T) {
			w := newPinWorld(t, "claude")
			w.launch(t, w.tools(t, "deskpost"))
			w.wantPass(t)
			pinned := map[string]string{"missing": filepath.Join(w.shim, "none"), "empty": w.tools(t), "partial": w.tools(t, "deskboard")}[second]
			w.launch(t, pinned)
			w.wantRefused(t, "deskpost")
			w.wantRuns(t, "deskpost", filepath.Join(w.shim, "deskpost"))
		})
	}
}

// TestOwnProgramsLinks: a scrubbed cell's bin is linked whole, a link whose target is not
// executable is not named, and neither own program is a tool this repository builds.
func TestOwnProgramsLinks(t *testing.T) {
	dir := t.TempDir()
	bin, shim := filepath.Join(dir, "bin"), filepath.Join(dir, "shim")
	must(t, os.MkdirAll(bin, 0o755))
	program(t, bin, "deskd")
	env := newEnvFromProcess()
	env.Put(deskkit.DeskToolsBinEnv, t.TempDir())
	c := &Cell{Name: "demo", Dir: dir, Home: filepath.Join(dir, "home"), Repo: dir, Kind: "scrubbed", Harness: "claude", Env: env}
	if runtime.GOOS != "darwin" { // there the launch needs Apple's Git driver
		c.genShims()
		if got, err := os.Readlink(filepath.Join(shim, "deskd")); err != nil || got != filepath.Join(bin, "deskd") {
			t.Errorf("a scrubbed cell's deskd links to %q (%v)", got, err)
		}
		if got := c.oldOwnLinks(); got != nil {
			t.Errorf("a scrubbed cell's links are named: %v", got)
		}
		c.Kind = "house"
		if got := c.oldOwnLinks(); len(got) != 1 {
			t.Errorf("old links = %v, want one", got)
		}
		must(t, os.Chmod(filepath.Join(bin, "deskd"), 0o644))
		if got := c.oldOwnLinks(); got != nil {
			t.Errorf("a link deskboot skips is named: %v", got)
		}
	}
	for _, n := range ownPrograms {
		if exists(filepath.Join("..", n)) {
			t.Errorf("%s is a tool this repository builds; it cannot be left out", n)
		}
	}
}
