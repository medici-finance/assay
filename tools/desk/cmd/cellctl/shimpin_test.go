//go:build unix

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// compiledProgram stands for a locally built executable: it has no #! line.
const compiledProgram = "\x7fELF\x02\x01\x01\x00compiled"

// shimPinCell is a cell with two pinned tools, and in its own bin directory a compiled deskd and
// deskcli, a wrapper script for a pinned tool and a hooks directory.
func shimPinCell(t *testing.T, kind string) (c *Cell, shim, bin, pinned string) {
	t.Helper()
	root := t.TempDir()
	pinned = filepath.Join(root, "pinned")
	dir := filepath.Join(root, "cells", "demo")
	shim, bin = filepath.Join(dir, "shim"), filepath.Join(dir, "bin")
	for _, d := range []string{pinned, shim, filepath.Join(bin, "hooks")} {
		must(t, os.MkdirAll(d, 0o755))
	}
	for _, tool := range []string{"deskboard", "deskpr"} {
		must(t, os.WriteFile(filepath.Join(pinned, tool), []byte("#!/bin/sh\necho pinned\n"), 0o755))
	}
	for _, own := range []string{"deskd", "deskcli"} {
		must(t, os.WriteFile(filepath.Join(bin, own), []byte(compiledProgram), 0o755))
	}
	must(t, os.WriteFile(filepath.Join(bin, "deskpr"), []byte(cellWrapper(filepath.Join(pinned, "deskpr"))), 0o755))
	t.Setenv(deskkit.HotfixOverlayEnv, filepath.Join(root, "overlay"))
	t.Setenv("PATH", "/usr/bin:/bin")
	env := newEnvFromProcess()
	env.Put(deskkit.DeskToolsBinEnv, pinned)
	c = &Cell{Name: "demo", Dir: dir, Home: filepath.Join(dir, "home"), Repo: root, Kind: kind, Harness: "claude", Env: env}
	return c, shim, bin, pinned
}

func cellWrapper(target string) string {
	return "#!/bin/sh\nexec env HOME=/cell/home \"" + target + "\" \"$@\"\n"
}

func wantLink(t *testing.T, link, target string) {
	t.Helper()
	if got, err := os.Readlink(link); err != nil || got != target {
		t.Errorf("%s links to %q (%v), want %s", link, got, err, target)
	}
}

func wantAbsent(t *testing.T, p string) {
	t.Helper()
	if _, err := os.Lstat(p); !os.IsNotExist(err) {
		t.Errorf("%s is still there (%v)", p, err)
	}
}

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
	goBin, err := exec.LookPath("go")
	must(t, err)
	b, err := os.ReadFile(envFile)
	must(t, err)
	cmd := exec.Command(goBin, "test", "-tags", "hotfixseam", "-count=1", "-v", "-run", "^TestBinaryPinE2EDriver$", "../deskboot")
	cmd.Env = append(os.Environ(), "HOTFIX_E2E_BINARYPIN="+root)
	seen := 0
	for _, kv := range strings.Split(string(b), "\n") {
		switch k, v, _ := strings.Cut(kv, "="); k {
		case "PATH":
			// The step looks for the shim directory here; the go command needs its own tools too.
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
// TestLaunchShimsPassBinaryPin: in a cell whose bin directory holds a compiled deskd and deskcli
// and whose shim directory still links deskd from an earlier launch, deskboot's own step passes
// after each launch and neither program is on the window's PATH. The last step is the control:
// the same step refuses the link when it is put back.
func TestLaunchShimsPassBinaryPin(t *testing.T) {
	w := newPinWorld(t, "claude")
	pinned := w.tools(t, "deskboard", "deskpr")
	must(t, os.MkdirAll(filepath.Join(w.bin, "hooks"), 0o755))
	must(t, os.MkdirAll(w.shim, 0o755))
	deskd := program(t, w.bin, "deskd")
	program(t, w.bin, "deskcli")
	must(t, os.WriteFile(filepath.Join(w.bin, "deskpr"), []byte(cellWrapper(filepath.Join(pinned, "deskpr"))), 0o755))
	must(t, os.Symlink(deskd, filepath.Join(w.shim, "deskd")))

	for range 2 {
		r := w.launch(t, pinned)
		if strings.Count(r.stderr, "cellctl NOTICE") != 1 || !strings.Contains(r.stderr, `left out of this desk's PATH: "deskcli", "deskd" from `+w.bin) {
			t.Errorf("the launch does not name the left-out programs once:\n%s", r.stderr)
		}
		w.wantPass(t)
		w.wantRuns(t, "deskd", "")
		w.wantRuns(t, "deskcli", "")
		w.wantRuns(t, "deskboard", filepath.Join(w.shim, "deskboard"))
	}
	wantLink(t, filepath.Join(w.shim, "deskpr"), filepath.Join(w.bin, "deskpr"))
	if got := readFile(t, w.bin, "deskd"); got != compiledProgram {
		t.Errorf("the cell's own deskd was changed: %q", got)
	}

	must(t, os.Symlink(deskd, filepath.Join(w.shim, "deskd")))
	w.wantRefused(t, "deskd")
}

// TestLaunchChangedDeskToolsBin: a second launch with another DESK_TOOLS_BIN never turns the
// step's refusal into a pass while an unpinned program takes a shim's place.
func TestLaunchChangedDeskToolsBin(t *testing.T) {
	for _, tc := range []struct {
		name    string
		tools   []string
		missing bool
		refused string
	}{
		{name: "missing", missing: true, refused: "deskpost"},
		{name: "empty", refused: "deskpost"},
		{name: "partial", tools: []string{"deskpr"}, refused: "deskpost"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newPinWorld(t, "claude")
			for _, n := range []string{"deskpr", "deskpost"} {
				program(t, w.elsewhere, n)
			}
			w.launch(t, w.tools(t, "deskpr", "deskpost"))
			w.wantPass(t)

			second := w.tools(t, tc.tools...)
			if tc.missing {
				must(t, os.Remove(second))
			}
			r := w.launch(t, second)
			w.wantRefused(t, tc.refused)
			w.wantRuns(t, "deskpost", filepath.Join(w.shim, "deskpost"))
			w.wantRuns(t, "deskpr", filepath.Join(w.shim, "deskpr"))
			if !strings.Contains(r.stderr, `cellctl NOTICE: deskboot refuses "deskpost"`) {
				t.Errorf("the launch does not name the refused shim:\n%s", r.stderr)
			}
			if got := strings.Contains(r.stderr, "no pinned desk tools ("); got != (len(tc.tools) == 0) {
				t.Errorf("says the pinned tools cannot be read = %v:\n%s", got, r.stderr)
			}
		})
	}
}

// TestLaunchKeepsRefusal: a program of the cell's own keeps the step's refusal when leaving it out
// would let something unpinned run: another copy on the PATH, or, under a desk tool's name, the
// file itself in the cell's codex windows.
func TestLaunchKeepsRefusal(t *testing.T) {
	t.Run("another copy on the PATH", func(t *testing.T) {
		w := newPinWorld(t, "claude")
		pinned := w.tools(t, "deskpr")
		program(t, w.bin, "deskd")
		other := program(t, w.elsewhere, "deskd")
		w.launch(t, pinned)
		w.wantRefused(t, "deskd")
		must(t, os.Remove(other))
		w.launch(t, pinned)
		w.wantPass(t)
		w.wantRuns(t, "deskd", "")
	})
	t.Run("a desk tool's name", func(t *testing.T) {
		w := newPinWorld(t, "claude")
		pinned := w.tools(t, "deskpr")
		own := program(t, w.bin, "deskpr")
		w.launch(t, pinned)
		w.wantRefused(t, "deskpr")
		w.launch(t, pinned, "--harness", "codex")
		w.wantRefused(t, "deskpr")
		must(t, os.Remove(own))
		w.launch(t, pinned)
		w.wantPass(t)
		w.wantRuns(t, "deskpr", filepath.Join(w.shim, "deskpr"))
		if isSymlink(filepath.Join(w.shim, "deskpr")) || exists(own) {
			t.Error("the generated shim did not replace the dangling link")
		}
	})
}

// TestCodexLaunchClearsNothing: a codex window runs <cell>/bin first, linked or not, so a codex
// launch leaves the link that makes the step refuse, and names the file either way.
func TestCodexLaunchClearsNothing(t *testing.T) {
	for _, name := range []string{"deskpr", "deskd"} {
		for _, linked := range []bool{true, false} {
			t.Run(name+map[bool]string{true: " linked", false: " not linked"}[linked], func(t *testing.T) {
				w := newPinWorld(t, "codex")
				own, link := program(t, w.bin, name), filepath.Join(w.shim, name)
				must(t, os.MkdirAll(w.shim, 0o755))
				if linked {
					must(t, os.Symlink(own, link))
				}
				r := w.launch(t, w.tools(t, "deskpr"))
				w.wantRuns(t, name, own)
				if linked {
					wantLink(t, link, own)
					w.wantRefused(t, name)
				} else {
					wantAbsent(t, link)
				}
				if !strings.Contains(r.stderr, `first on this codex desk's PATH and not pinned desk tools: "`+name+`" from `+w.bin) {
					t.Errorf("the launch does not name the program its window runs first:\n%s", r.stderr)
				}
				if got := strings.Contains(r.stderr, "deskboot refuses "); got != linked {
					t.Errorf("names a refusal = %v, want %v:\n%s", got, linked, r.stderr)
				}
			})
		}
	}
}

// TestCodexLaunchKeepsRunningDesksShims: a codex launch with another DESK_TOOLS_BIN leaves the
// shims a running desk of the cell uses as they are, and names them.
func TestCodexLaunchKeepsRunningDesksShims(t *testing.T) {
	w := newPinWorld(t, "claude")
	names := []string{"deskboard", "deskpost", "deskpr"}
	w.launch(t, w.tools(t, names...))
	before := map[string]string{}
	for _, n := range names {
		before[n] = readFile(t, w.shim, n)
	}
	r := w.launch(t, w.tools(t, names...), "--harness", "codex")
	for _, n := range names {
		if readFile(t, w.shim, n) != before[n] {
			t.Errorf("the codex launch changed shim/%s", n)
		}
	}
	w.wantRefused(t, "deskboard")
	if !strings.Contains(r.stderr, `deskboot refuses "deskboard", "deskpost", "deskpr" in `+w.shim) {
		t.Errorf("the launch does not name the refused shims:\n%s", r.stderr)
	}
}

// TestGenShimsAtOnce: while several launches write the shims, each one is there and whole at every
// moment, no launch reports a refusal, none writes into the cell's own files and nothing is left
// behind.
func TestGenShimsAtOnce(t *testing.T) {
	c, shim, bin, _ := shimPinCell(t, "house")
	c.genShims()
	want := readFile(t, shim, "deskboard")
	stop, broken := make(chan struct{}), make(chan string, 1)
	go func() {
		defer close(broken)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if b, err := os.ReadFile(filepath.Join(shim, "deskboard")); err != nil || string(b) != want {
				broken <- fmt.Sprintf("%q (%v)", b, err)
				return
			}
		}
	}()
	stderr := captureStderrOf(t, func() {
		var wg sync.WaitGroup
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 40 {
					c.genShims()
				}
			}()
		}
		wg.Wait()
	})
	close(stop)
	if got, bad := <-broken; bad {
		t.Errorf("shim/deskboard was seen as %s", got)
	}
	if strings.Contains(stderr, "deskboot refuses") || strings.Contains(stderr, "cannot link") {
		t.Errorf("a launch reports a refusal:\n%s", stderr)
	}
	es, err := os.ReadDir(shim)
	must(t, err)
	if len(es) != 3 || exists(filepath.Join(bin, "deskboard")) {
		t.Errorf("shim/ holds %v, want deskboard, deskpr and hooks", es)
	}
}

// TestClearLink: only the link that was read is removed.
func TestClearLink(t *testing.T) {
	dir, staging := t.TempDir(), t.TempDir()
	link, shim := filepath.Join(dir, "deskd"), filepath.Join(dir, "deskpr")
	must(t, os.Symlink("/cell/bin/deskd", link))
	must(t, os.WriteFile(shim, []byte("#!/bin/sh\n"), 0o755))
	clearLink(link, staging)
	clearLink(shim, staging)
	wantAbsent(t, link)
	if readFile(t, dir, "deskpr") != "#!/bin/sh\n" {
		t.Error("a file was removed")
	}
}

// TestCheckCommandShimRows: `cellctl check` itself prints the rows and exits by them.
func TestCheckCommandShimRows(t *testing.T) {
	w := newPinWorld(t, "claude")
	pinned := w.tools(t, "deskboard")
	check := func() runResult {
		return w.run(t, []string{"DESK_TOOLS_BIN=" + pinned, "DESK_TOOLS_HOTFIX=" + w.overlay, "PATH=" + w.binDir + ":/usr/bin:/bin"}, "check", "example")
	}
	program(t, w.bin, "deskd")
	if r := check(); !strings.Contains(r.stdout, fmt.Sprintf("  n/a   %q — left out of a desk's PATH", filepath.Join(w.bin, "deskd"))) || strings.Contains(r.stdout, "MISS  desk shims") {
		t.Errorf("check has no row for the left-out program:\n%s", r.stdout)
	}
	program(t, w.bin, "deskboard")
	if r := check(); r.code == 0 || !strings.Contains(r.stdout, fmt.Sprintf("  MISS  desk shims: deskboot starts no desk with %q", filepath.Join(w.bin, "deskboard"))) {
		t.Errorf("check does not miss on what stops the boot (exit %d):\n%s", r.code, r.stdout)
	}
}

// regression: #9798
// TestGenShimsLeavesOutUnpinned: per checked kind, what of <cell>/bin reaches <cell>/shim, and
// that no generated shim is written through a link into the cell's own files.
func TestGenShimsLeavesOutUnpinned(t *testing.T) {
	for _, kind := range []string{"house", "k8s", "peer"} {
		t.Run(kind, func(t *testing.T) {
			c, shim, bin, pinned := shimPinCell(t, kind)
			must(t, os.WriteFile(filepath.Join(bin, "helper"), []byte(cellWrapper("/bin/sh")), 0o755))
			// What an earlier launch left: links to all of them and to files since deleted.
			for _, n := range []string{"deskboard", "deskd", "helper", "deskpr", "gone"} {
				must(t, os.Symlink(filepath.Join(bin, n), filepath.Join(shim, n)))
			}
			wrapper := readFile(t, bin, "deskpr")

			stderr := captureStderrOf(t, func() { c.genShims() })
			if want := `left out of this desk's PATH: "deskcli", "deskd", "helper" from ` + bin; strings.Count(stderr, want) != 1 || strings.Count(stderr, "NOTICE") != 1 {
				t.Errorf("stderr = %q, want one NOTICE with %q", stderr, want)
			}
			for _, n := range []string{"deskd", "deskcli", "helper", "gone"} {
				wantAbsent(t, filepath.Join(shim, n))
			}
			wantLink(t, filepath.Join(shim, "deskpr"), filepath.Join(bin, "deskpr"))
			wantLink(t, filepath.Join(shim, "hooks"), filepath.Join(bin, "hooks"))
			if body := readFile(t, shim, "deskboard"); body != shimBody(c, filepath.Join(c.Dir, "shim-gh"), filepath.Join(pinned, "deskboard")) || isSymlink(filepath.Join(shim, "deskboard")) {
				t.Errorf("shim/deskboard is not the generated shim for the pinned tool:\n%s", body)
			}
			if exists(filepath.Join(bin, "deskboard")) || readFile(t, bin, "deskpr") != wrapper {
				t.Error("a generated shim was written through an old link into the cell's bin")
			}
			if refused, err := c.refusedShims(); err != nil || len(refused) != 0 {
				t.Errorf("deskboot would still refuse %v (%v)", refused, err)
			}
		})
	}
}

// TestNotLeftOut: each reason that keeps a refusal, and the one state that lets it go.
func TestNotLeftOut(t *testing.T) {
	c, _, _, _ := shimPinCell(t, "house")
	other := t.TempDir()
	program(t, other, "deskd")
	must(t, os.WriteFile(filepath.Join(other, "notes"), nil, 0o644))
	for _, tc := range []struct{ name, path, want string }{
		{"deskd", "/usr/bin:/bin", ""},
		{"notes", "/usr/bin:" + other, ""},
		{"deskd", filepath.Join(c.Dir, "shim") + ":/usr/bin", ""},
		{"deskd", "/usr/bin:" + other, "would run in its place"},
		{"deskd", "/usr/bin::/bin", "not an absolute path"},
		{"deskd", "tools:/usr/bin", "not an absolute path"},
		{"deskpr", "/usr/bin", "the name of a desk tool"},
		{"DeskPR", "/usr/bin", "the name of a desk tool"},
		{"deskpost", "/usr/bin", "the name of a desk tool"}, // a desk verb the pinned directory lacks
	} {
		c.Env.Put("PATH", tc.path)
		tools, err := c.pinnedTools()
		if got := c.notLeftOut(tc.name, tools, err); (got == "") != (tc.want == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s on %s = %q, want %q", tc.name, tc.path, got, tc.want)
		}
	}
	c.Env.Put(deskkit.DeskToolsBinEnv, t.TempDir())
	tools, err := c.pinnedTools()
	if got := c.notLeftOut("deskd", tools, err); got == "" {
		t.Error("an empty pinned directory lets a refusal go")
	}
}

// regression: #9798
// A scrubbed cell's bin directory is linked whole, as before; its wrappers are not overwritten.
func TestGenShimsScrubbedLinksWhole(t *testing.T) {
	c, shim, bin, _ := shimPinCell(t, "house")
	c.Kind = "scrubbed"
	wrapper := readFile(t, bin, "deskpr")
	if _, err := os.Stat(darwinGitDriver); err != nil && runtime.GOOS == "darwin" {
		t.Skip("no Command Line Tools Git driver on this host")
	}
	for range 2 {
		if stderr := captureStderrOf(t, func() { c.genShims() }); stderr != "" {
			t.Errorf("stderr = %q, want none", stderr)
		}
	}
	for _, n := range []string{"deskd", "deskcli", "deskpr", "hooks"} {
		wantLink(t, filepath.Join(shim, n), filepath.Join(bin, n))
	}
	if readFile(t, bin, "deskpr") != wrapper {
		t.Error("the second launch wrote a generated shim through the link into the cell's wrapper")
	}
}

// TestCheckShims: every refused entry has a row before a launch, and a MISS is one the next launch
// does not clear.
func TestCheckShims(t *testing.T) {
	c, shim, bin, _ := shimPinCell(t, "house")
	program(t, bin, "deskpost")
	must(t, os.WriteFile(filepath.Join(shim, "deskold"), []byte(shimBody(c, filepath.Join(c.Dir, "shim-gh"), "/earlier/bin/deskold")), 0o755))
	must(t, os.WriteFile(filepath.Join(shim, "deskboard"), []byte(shimBody(c, filepath.Join(c.Dir, "shim-gh"), "/earlier/bin/deskboard")), 0o755))
	must(t, os.Symlink(filepath.Join(bin, "deskd"), filepath.Join(shim, "deskd")))
	must(t, os.WriteFile(filepath.Join(shim, "receipt.json"), []byte("{}\n"), 0o644))
	fake := "x\r\x1b[2K\nfake"
	must(t, os.WriteFile(filepath.Join(shim, fake), []byte(cellWrapper("/bin/sh")), 0o755))
	must(t, syscall.Mkfifo(filepath.Join(shim, "pipe"), 0o755))
	row := func(kind, format string, a ...any) string { return "  " + kind + fmt.Sprintf(format, a...) }
	q := func(dir, name string) string { return fmt.Sprintf("%q", filepath.Join(dir, name)) }
	rows := func(codex bool) (string, bool) {
		k := &checker{ok: true}
		return captureStdout(t, func() { c.checkShims(k, codex) }), k.ok
	}

	for codex, want := range map[bool][]string{
		false: {
			row("n/a   ", "%s — left out of a desk's PATH", q(bin, "deskd")),
			row("n/a   ", "%s — left out of a desk's PATH", q(bin, "deskcli")),
			row("warn  ", "%s — left by an earlier launch", q(shim, "deskd")),
			row("warn  ", "%s — left by an earlier launch", q(shim, "deskboard")),
			row("MISS  ", "desk shims: deskboot starts no desk with %s", q(bin, "deskpost")),
			row("MISS  ", "desk shims: deskboot starts no desk with %s", q(shim, "deskold")),
			row("MISS  ", "desk shims: deskboot starts no desk with %s", q(shim, fake)),
			row("MISS  ", "desk shims: deskboot starts no desk with %s", q(shim, "pipe")),
		},
		true: {
			row("warn  ", "%s is first on a codex desk's PATH", q(bin, "deskd")),
			row("warn  ", "%s is first on a codex desk's PATH", q(bin, "deskpost")),
			row("MISS  ", "desk shims: deskboot starts no desk with %s", q(shim, "deskd")),
			row("MISS  ", "desk shims: deskboot starts no desk with %s", q(shim, "deskold")),
		},
	} {
		out, ok := rows(codex)
		for _, r := range want {
			if !strings.Contains(out, r) {
				t.Errorf("codex=%v: check lacks %q:\n%s", codex, r, out)
			}
		}
		if ok || strings.Contains(out, "receipt.json") || strings.Contains(out, "deskpr\"") || strings.Contains(out, "hooks") || strings.ContainsAny(out, "\r\x1b") {
			t.Errorf("codex=%v ok=%v: want a MISS, no row for an entry deskboot admits and no raw control character:\n%q", codex, ok, out)
		}
	}
	if !isSymlink(filepath.Join(shim, "deskd")) {
		t.Error("check changed the shim directory")
	}

	// The launch does what the rows say.
	stderr := captureStderrOf(t, func() { c.genShims() })
	wantAbsent(t, filepath.Join(shim, "deskd"))
	refused, err := c.refusedShims()
	if want := `"deskold", "deskpost", "pipe", "x\r\x1b[2K\nfake"`; err != nil || quotedNames(refused) != want || !strings.Contains(stderr, "deskboot refuses "+want+" in "+shim) {
		t.Errorf("still refused %s (%v), stderr %q", quotedNames(refused), err, stderr)
	}

	// With those moved out only the left-out rows remain, and nothing misses.
	for _, n := range []string{"deskold", "deskpost", "pipe", fake} {
		must(t, os.Remove(filepath.Join(shim, n)))
	}
	must(t, os.Remove(filepath.Join(bin, "deskpost")))
	if out, ok := rows(false); !ok || strings.Contains(out, "warn") || strings.Count(out, "n/a") != 2 {
		t.Errorf("ok=%v:\n%s", ok, out)
	}
	c.Env.Put(deskkit.DeskToolsBinEnv, filepath.Join(c.Dir, "nowhere"))
	if out, ok := rows(false); ok || !strings.Contains(out, "  MISS  pinned desk tools readable: ") {
		t.Errorf("an unreadable pinned directory is not a MISS: ok=%v\n%s", ok, out)
	}
}
