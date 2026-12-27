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

// regression: #9798
// TestLaunchShimsPassBinaryPin is the whole path: `cellctl desk` launches a window in a cell whose
// bin directory holds a compiled deskd and deskcli and whose shim directory still links deskd
// from an earlier launch, and deskboot's own binary-pin step, run in that window's environment,
// passes. The last step is the control: the same step refuses the link when it is put back.
func TestLaunchShimsPassBinaryPin(t *testing.T) {
	f := newPolicyFixture(t, "2.1.278")
	f.prepareLocalLaunch(t)
	pinned, overlay := filepath.Join(t.TempDir(), "pinned"), filepath.Join(t.TempDir(), "overlay")
	bin, shim := filepath.Join(f.cellDir, "bin"), filepath.Join(f.cellDir, "shim")
	for _, d := range []string{pinned, shim, filepath.Join(bin, "hooks")} {
		must(t, os.MkdirAll(d, 0o755))
	}
	for _, tool := range []string{"deskboard", "deskpr"} {
		must(t, os.WriteFile(filepath.Join(pinned, tool), []byte("#!/bin/sh\nexit 0\n"), 0o755))
	}
	for _, own := range []string{"deskd", "deskcli"} {
		must(t, os.WriteFile(filepath.Join(bin, own), []byte(compiledProgram), 0o755))
	}
	must(t, os.WriteFile(filepath.Join(bin, "deskpr"), []byte(cellWrapper(filepath.Join(pinned, "deskpr"))), 0o755))
	must(t, os.Symlink(filepath.Join(bin, "deskd"), filepath.Join(shim, "deskd")))
	windowEnv := filepath.Join(t.TempDir(), "window.env")
	script := "#!/bin/sh\ncase \"$1\" in\n--version) echo '2.1.278 (stub)'; exit 0;;\nplugin) exit 0;;\nesac\nenv > '" + windowEnv + "'\n"
	must(t, os.WriteFile(filepath.Join(f.binDir, "claude"), []byte(script), 0o755))

	for _, launch := range []string{"first", "second"} {
		r := f.run(t, []string{"CELLCTL_DESKWT=0", "DESK_TOOLS_BIN=" + pinned, "DESK_TOOLS_HOTFIX=" + overlay}, "desk", "example", "worker-desk", "--cadence", "off")
		if r.code != 0 {
			t.Fatalf("%s launch exit=%d\nstdout=%s\nstderr=%s", launch, r.code, r.stdout, r.stderr)
		}
		if n := strings.Count(r.stderr, "not on this desk's PATH: deskcli, deskd from "+bin); n != 1 {
			t.Errorf("%s launch names the left-out programs %d times, want once:\n%s", launch, n, r.stderr)
		}
		if out := binaryPinInWindow(t, windowEnv, f.repoDir); !strings.Contains(out, "deskboot: exit=0") {
			t.Fatalf("%s launch: deskboot's binary-pin step does not pass:\n%s", launch, out)
		}
	}
	wantAbsent(t, filepath.Join(shim, "deskd"))
	wantLink(t, filepath.Join(shim, "deskpr"), filepath.Join(bin, "deskpr"))
	if got := readFile(t, bin, "deskd"); got != compiledProgram {
		t.Errorf("the cell's own deskd was changed: %q", got)
	}

	must(t, os.Symlink(filepath.Join(bin, "deskd"), filepath.Join(shim, "deskd")))
	if out := binaryPinInWindow(t, windowEnv, f.repoDir); !strings.Contains(out, "deskboot: exit=6") || !strings.Contains(out, "removes the link") {
		t.Errorf("control: the step accepts a link to a compiled program:\n%s", out)
	}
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
		switch k, _, _ := strings.Cut(kv, "="); k {
		case deskkit.CellMarkerEnv, "CELLS_ROOT", "PATH", deskkit.DeskToolsBinEnv, deskkit.HotfixOverlayEnv:
			cmd.Env = append(cmd.Env, kv)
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
// TestGenShimsLeavesOutUnpinned: per checked kind, what of <cell>/bin reaches <cell>/shim, and
// that no generated shim is written through a link into the cell's own files.
func TestGenShimsLeavesOutUnpinned(t *testing.T) {
	for _, kind := range []string{"house", "k8s", "peer"} {
		t.Run(kind, func(t *testing.T) {
			c, shim, bin, pinned := shimPinCell(t, kind)
			// A compiled program with a pinned tool's name, and a script that runs something else.
			must(t, os.WriteFile(filepath.Join(bin, "deskboard"), []byte(compiledProgram), 0o755))
			must(t, os.WriteFile(filepath.Join(bin, "helper"), []byte(cellWrapper("/bin/sh")), 0o755))
			// What an earlier launch left: links to all of them and to a file since deleted.
			for _, n := range []string{"deskboard", "deskd", "helper", "deskpr", "gone"} {
				must(t, os.Symlink(filepath.Join(bin, n), filepath.Join(shim, n)))
			}
			wrapper := readFile(t, bin, "deskpr")

			stderr := captureStderrOf(t, func() { c.genShims() })
			if want := "not on this desk's PATH: deskboard, deskcli, deskd, helper from " + bin; strings.Count(stderr, want) != 1 || strings.Count(stderr, "NOTICE") != 1 {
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
			if readFile(t, bin, "deskboard") != compiledProgram || readFile(t, bin, "deskpr") != wrapper {
				t.Error("a generated shim was written through an old link into the cell's bin")
			}
			if ours, foreign, err := c.refusedShims(); err != nil || len(ours)+len(foreign) != 0 {
				t.Errorf("deskboot would still refuse %v %v (%v)", ours, foreign, err)
			}
		})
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

// regression: #9798
// Entries of <cell>/shim that no longer have a source: what cellctl wrote goes, and what it did
// not write stays, is named, and is a MISS before a launch.
func TestClearRefusedShims(t *testing.T) {
	c, shim, bin, _ := shimPinCell(t, "house")
	must(t, os.WriteFile(filepath.Join(shim, "deskold"), []byte(shimBody(c, filepath.Join(c.Dir, "shim-gh"), "/earlier/bin/deskold")), 0o755))
	must(t, os.Symlink(darwinGitDriver, filepath.Join(shim, "git")))
	must(t, os.Symlink(filepath.Join(bin, "deskd"), filepath.Join(shim, "deskd")))
	must(t, os.WriteFile(filepath.Join(shim, "mine"), []byte(cellWrapper("/bin/sh")), 0o755))
	must(t, os.WriteFile(filepath.Join(shim, "receipt.json"), []byte("{}\n"), 0o644))

	k := &checker{ok: true}
	out := captureStdout(t, func() { c.checkShims(k) })
	for _, want := range []string{
		"  n/a   " + filepath.Join(bin, "deskd") + " — not put on a desk's PATH",
		"  n/a   " + filepath.Join(bin, "deskcli") + " — not put on a desk's PATH",
		"  warn  " + filepath.Join(shim, "deskd") + " — left by an earlier launch",
		"  warn  " + filepath.Join(shim, "deskold") + " — left by an earlier launch",
		"  warn  " + filepath.Join(shim, "git") + " — left by an earlier launch",
		"  MISS  desk shims: " + filepath.Join(shim, "mine") + " was not put there by cellctl",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("check lacks %q:\n%s", want, out)
		}
	}
	if k.ok || strings.Contains(out, "receipt.json") || strings.Contains(out, "deskpr") || strings.Contains(out, "hooks") {
		t.Errorf("ok=%v, want a MISS and no row for an entry deskboot admits:\n%s", k.ok, out)
	}
	if !isSymlink(filepath.Join(shim, "deskd")) {
		t.Error("check changed the shim directory")
	}

	stderr := captureStderrOf(t, func() { c.clearRefusedShims(os.Stderr) })
	for _, n := range []string{"deskold", "git", "deskd"} {
		wantAbsent(t, filepath.Join(shim, n))
	}
	if !exists(filepath.Join(shim, "mine")) || strings.Count(stderr, "NOTICE") != 1 || !strings.Contains(stderr, shim+" holds mine,") {
		t.Errorf("the operator's own file must stay and be named once: %q", stderr)
	}

	// With it moved out, only what the next launch leaves out remains, and nothing misses.
	must(t, os.Remove(filepath.Join(shim, "mine")))
	k = &checker{ok: true}
	if out := captureStdout(t, func() { c.checkShims(k) }); !k.ok || strings.Contains(out, "warn") || strings.Count(out, "n/a") != 2 {
		t.Errorf("ok=%v:\n%s", k.ok, out)
	}
}

// regression: #9798
// A codex window gets no shims, but deskboot still reads the directory an earlier launch filled.
func TestCodexLaunchClearsRefusedShims(t *testing.T) {
	f := newPolicyFixture(t, "2.1.278")
	f.prepareLocalLaunch(t)
	must(t, os.WriteFile(filepath.Join(f.cellDir, "cell.env"), []byte("CELL=example\nCELL_KIND=house\nCELL_ROOTS=example-org/example-repo="+f.repoDir+
		"\nCELL_REPO="+f.repoDir+"\nCELL_HARNESS=codex\nDESK_TOOLS_BIN="+t.TempDir()+"\n"), 0o600))
	must(t, os.WriteFile(filepath.Join(f.binDir, "codex"), []byte("#!/bin/sh\nexit 0\n"), 0o755))
	bin, shim := filepath.Join(f.cellDir, "bin"), filepath.Join(f.cellDir, "shim")
	must(t, os.MkdirAll(bin, 0o755))
	must(t, os.MkdirAll(shim, 0o755))
	must(t, os.WriteFile(filepath.Join(bin, "deskd"), []byte(compiledProgram), 0o755))
	must(t, os.Symlink(filepath.Join(bin, "deskd"), filepath.Join(shim, "deskd")))
	r := f.run(t, []string{"CELLCTL_DESKWT=0"}, "desk", "example", "worker-desk", "--cadence", "off")
	if !strings.Contains(r.stdout, "[launch] example/worker-desk") || !strings.Contains(r.stdout, "harness=codex") {
		t.Fatalf("no codex launch: %+v", r)
	}
	wantAbsent(t, filepath.Join(shim, "deskd"))
}
