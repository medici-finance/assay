package main

// binary-pin (layer 3 of the local hotfix overlay). These tests run against temp dirs only:
// a throwaway pinned dir, overlay dir and cells root, an httptest forge, and the owner check
// seam bound to the test user's uid. They never read /opt/desk-tools or a real overlay.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/hotfixreaders"
)

const (
	pinBase  = "v1.0.41"
	pinNow   = "v1.0.42"
	srcSHA   = "0123456789abcdef0123456789abcdef01234567"
	pinStamp = "2026-10-25T10:00:00Z"
)

type pinFixture struct {
	root, cells, pinned, overlay, shimDir string
	forgeStatus                           *string
}

// newPinFixture builds the cell, the pinned dir and the repo root carrying a desk-tools pin
// line at pin, binds the environment to them and the seams to the test user.
func newPinFixture(t *testing.T, pin string) *pinFixture {
	t.Helper()
	base := t.TempDir()
	f := &pinFixture{
		root:    filepath.Join(base, "repo"),
		cells:   filepath.Join(base, "cells"),
		pinned:  filepath.Join(base, "pinned"),
		overlay: filepath.Join(base, "overlay"),
	}
	f.shimDir = filepath.Join(f.cells, "c1", "shim")
	for _, d := range []string{f.root, f.shimDir, f.pinned, filepath.Join(f.overlay, "bin")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writePins(t, f.root, "desk-tools "+pin+" 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n")
	t.Setenv(deskkit.CellMarkerEnv, "c1")
	t.Setenv("CELLS_ROOT", f.cells)
	t.Setenv("PATH", f.shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(deskkit.DeskToolsBinEnv, f.pinned)
	t.Setenv(deskkit.HotfixOverlayEnv, f.overlay)

	status := "behind"
	f.forgeStatus = &status
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"status":%q,"files":[]}`, *f.forgeStatus)
	}))
	t.Cleanup(srv.Close)

	oo, of, oc, os_ := binaryPinOwner, binaryPinForge, binaryPinClock, binaryPinOS
	t.Cleanup(func() { binaryPinOwner, binaryPinForge, binaryPinClock, binaryPinOS = oo, of, oc, os_ })
	binaryPinOwner = func() deskkit.HotfixOwnerCheck { return deskkit.HotfixOwnedBy(uint32(os.Getuid())) }
	binaryPinForge = func() deskkit.HotfixForge {
		return deskkit.HotfixForge{BaseURL: srv.URL, Repo: deskkit.HotfixRepoSlug, HTTP: srv.Client()}
	}
	binaryPinClock = func() time.Time { return mustTime(t, "2026-10-26T10:00:00Z") }
	binaryPinOS = "linux"
	return f
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// pinnedShim writes a generated-shape shim execing the pinned binary.
func (f *pinFixture) pinnedShim(t *testing.T, tool string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.pinned, tool), []byte("pinned\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf("#!/bin/sh\nexec \"%s\" \"$@\"\n", filepath.Join(f.pinned, tool))
	if err := os.WriteFile(filepath.Join(f.shimDir, tool), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// hotfixShim writes the overlay binary, a manifest entry for it and a hotfix-shaped shim.
func (f *pinFixture) hotfixShim(t *testing.T, tool string, edit func(*deskkit.HotfixEntry)) deskkit.HotfixEntry {
	t.Helper()
	f.pinnedShim(t, tool)
	bin := deskkit.HotfixBinaryPath(f.overlay, tool)
	content := []byte("hotfix build of " + tool + "\n")
	if err := os.WriteFile(bin, content, 0o755); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	e := deskkit.HotfixEntry{
		Tool: tool, SHA256: hex.EncodeToString(sum[:]), SourceSHA: srcSHA, BasePin: pinBase,
		BuiltAt: pinStamp, Expires: "2026-10-28T10:00:00Z", SourceRule: deskkit.HotfixSourceRule,
		Ack: "per the driver's ruling", InstalledBy: "operator", GoVersion: "go1.25.0", GoSumSHA256: "00",
	}
	if edit != nil {
		edit(&e)
	}
	m, err := deskkit.ReadHotfixManifest(f.overlay)
	if err != nil {
		m = &deskkit.HotfixManifest{Schema: deskkit.HotfixManifestSchema}
	}
	m.Entries = append(m.Entries, e)
	if err := deskkit.WriteHotfixManifest(f.overlay, m); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf("#!/bin/sh\nhotfix_bin=\"%s\"\npinned_bin=\"%s\"\nexec \"$hotfix_bin\" \"$@\"\n", bin, filepath.Join(f.pinned, tool))
	if err := os.WriteFile(filepath.Join(f.shimDir, tool), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return e
}

func (f *pinFixture) check() ([]string, bool, error) {
	return binaryPinCheck(bootOpts{role: "worker-desk", root: f.root})
}

func wantPinRefusal(t *testing.T, err error, phrases ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("binary-pin passed, want an exit-6 refusal naming %q", phrases)
	}
	if got := deskkit.ExitCodeOf(err); got != deskkit.ExitUnverifiable {
		t.Fatalf("exit = %d, want %d: %v", got, deskkit.ExitUnverifiable, err)
	}
	for _, p := range append(phrases, "binary-pin") {
		if !strings.Contains(err.Error(), p) {
			t.Errorf("refusal does not name %q:\n%v", p, err)
		}
	}
}

// Row 3: every shim pinned prints the pin; one hotfix prints the marker line, even quiet.
func TestBinaryPinStep(t *testing.T) {
	f := newPinFixture(t, pinNow)
	f.pinnedShim(t, "deskboard")
	lines, hot, err := f.check()
	if err != nil || hot || len(lines) != 1 || lines[0] != "all pinned (v1.0.42)" {
		t.Fatalf("all-pinned = %q hot=%v err=%v", lines, hot, err)
	}

}

// One hotfix among pinned shims prints the marker line naming tool, tag, base, source, expiry.
func TestBinaryPinStepHotfixLine(t *testing.T) {
	g := newPinFixture(t, pinBase)
	g.hotfixShim(t, "deskboard", nil)
	g.pinnedShim(t, "deskstatus")
	lines, hot, err := g.check()
	if err != nil || !hot || len(lines) != 1 {
		t.Fatalf("hotfix = %q hot=%v err=%v", lines, hot, err)
	}
	want := "running hotfix deskboard v1.0.41+hotfix-0123456789ab over pin v1.0.41 (source 0123456789ab, expires 2026-10-28T10:00:00Z)"
	if lines[0] != want {
		t.Errorf("marker line\n got %q\nwant %q", lines[0], want)
	}
}

// The step is wired into boot as the tenth, printed even under --quiet when a hotfix runs.
func TestBinaryPinIsBootStepTen(t *testing.T) {
	if n := len(bootSteps); n != 10 || bootSteps[n-1] != stepBinaryPin {
		t.Fatalf("bootSteps = %v, want binary-pin last of 10", bootSteps)
	}
}

// Row 6, layer 3 ALONE: layers 1 and 2 are bypassed (the shim still points at the overlay and
// no hotfix binary ever runs); the boot step refuses on the pin moving past the base.
func TestBinaryPinOutlived(t *testing.T) {
	f := newPinFixture(t, pinNow)
	f.hotfixShim(t, "deskboard", func(e *deskkit.HotfixEntry) { e.BasePin = pinBase })
	_, _, err := f.check()
	wantPinRefusal(t, err, deskkit.HotfixReasonOutlived, "deskboard")
}

// Row 21: the owner seam is NOT set — the real uid-0 check runs. A user-owned overlay with a
// consistently rewritten manifest and binary is refused.
func TestBinaryPinOverlayOwner(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the test user is root, so a user-owned overlay cannot be built")
	}
	f := newPinFixture(t, pinBase)
	binaryPinOwner = deskkit.HotfixRootOwned
	f.hotfixShim(t, "deskboard", nil)
	_, _, err := f.check()
	wantPinRefusal(t, err, deskkit.HotfixReasonNotRootOwned)
	// Shim generation's own refusal of the same overlay is layer 1's test, in cellctl
	// (TestHotfixShimOverlayOwner), so each layer's test exercises that layer alone.
}

// Row 22: with the upper layers bypassed, each bypass is refused by this layer on its own.
func TestBinaryPinBypass(t *testing.T) {
	t.Run("over the ceiling", func(t *testing.T) {
		f := newPinFixture(t, pinBase)
		f.hotfixShim(t, "deskboard", func(e *deskkit.HotfixEntry) { e.Expires = "2026-11-20T10:00:00Z" })
		_, _, err := f.check()
		wantPinRefusal(t, err, deskkit.HotfixReasonCeiling)
	})
	t.Run("another source rule", func(t *testing.T) {
		f := newPinFixture(t, pinBase)
		f.hotfixShim(t, "deskboard", func(e *deskkit.HotfixEntry) { e.SourceRule = "any-branch" })
		_, _, err := f.check()
		wantPinRefusal(t, err, deskkit.HotfixReasonSourceRule)
	})
	t.Run("expired", func(t *testing.T) {
		f := newPinFixture(t, pinBase)
		f.hotfixShim(t, "deskboard", func(e *deskkit.HotfixEntry) { e.Expires = "2026-10-25T20:00:00Z" })
		_, _, err := f.check()
		wantPinRefusal(t, err, deskkit.HotfixReasonExpired)
	})
	t.Run("overlay binary stamped with the bare pin tag is still a hotfix", func(t *testing.T) {
		// The classification is by the path the shim execs, never by what the binary prints.
		f := newPinFixture(t, pinBase)
		f.hotfixShim(t, "deskboard", nil)
		lines, hot, err := f.check()
		if err != nil || !hot || strings.Contains(strings.Join(lines, "\n"), "all pinned") {
			t.Fatalf("lines=%q hot=%v err=%v: an overlay-resident shim must be reported as a hotfix", lines, hot, err)
		}
	})
	t.Run("shim aimed outside both dirs", func(t *testing.T) {
		f := newPinFixture(t, pinBase)
		f.pinnedShim(t, "deskboard")
		stray := filepath.Join(t.TempDir(), "deskboard")
		if err := os.WriteFile(stray, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
		body := fmt.Sprintf("#!/bin/sh\nexec \"%s\" \"$@\"\n", stray)
		if err := os.WriteFile(filepath.Join(f.shimDir, "deskboard"), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		_, _, err := f.check()
		wantPinRefusal(t, err, "shim target outside the pinned and hotfix dirs")
	})
	t.Run("tampered binary", func(t *testing.T) {
		f := newPinFixture(t, pinBase)
		f.hotfixShim(t, "deskboard", nil)
		if err := os.WriteFile(deskkit.HotfixBinaryPath(f.overlay, "deskboard"), []byte("changed\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		_, _, err := f.check()
		wantPinRefusal(t, err, deskkit.HotfixReasonTampered, "sha256")
	})
	t.Run("source no longer on main", func(t *testing.T) {
		f := newPinFixture(t, pinBase)
		f.hotfixShim(t, "deskboard", nil)
		*f.forgeStatus = "diverged"
		_, _, err := f.check()
		wantPinRefusal(t, err, deskkit.HotfixReasonNotOnMain)
	})
	t.Run("never a hotfix target", func(t *testing.T) {
		f := newPinFixture(t, pinBase)
		f.hotfixShim(t, "deskboot", nil)
		_, _, err := f.check()
		wantPinRefusal(t, err, "never a hotfix target")
	})
	t.Run("overlay shim with no manifest entry", func(t *testing.T) {
		f := newPinFixture(t, pinBase)
		f.hotfixShim(t, "deskboard", nil)
		m := &deskkit.HotfixManifest{Schema: deskkit.HotfixManifestSchema}
		if err := deskkit.WriteHotfixManifest(f.overlay, m); err != nil {
			t.Fatal(err)
		}
		_, _, err := f.check()
		wantPinRefusal(t, err, deskkit.HotfixReasonTampered)
	})
}

// regression: #4405
// TestBinaryPinCellConfigBin: a cell whose pinned directory is set only in its config. cellctl
// exports the directory it generated the shims against into the window (cellctl's
// TestLaunchExportsDeskToolsBin), so an ordinary shim aimed there is pinned. A window that does
// not carry it reads the default directory and refuses, but a cell with no hotfix is never told
// to clear one: the remedy names the pinned directory and regenerating the shims.
func TestBinaryPinCellConfigBin(t *testing.T) {
	ordinary := func(t *testing.T, f *pinFixture, dir string) {
		t.Helper()
		bin := filepath.Join(dir, "deskboard")
		if err := os.WriteFile(bin, []byte("pinned\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		body := fmt.Sprintf("#!/bin/sh\nexec \"%s\" \"$@\"\n", bin)
		if err := os.WriteFile(filepath.Join(f.shimDir, "deskboard"), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("window carries the cell's directory", func(t *testing.T) {
		f := newPinFixture(t, pinNow)
		custom := filepath.Join(t.TempDir(), "custom", "bin")
		if err := os.MkdirAll(custom, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv(deskkit.DeskToolsBinEnv, custom)
		ordinary(t, f, custom)
		lines, hot, err := f.check()
		if err != nil || hot || len(lines) != 1 || lines[0] != "all pinned (v1.0.42)" {
			t.Fatalf("lines=%q hot=%v err=%v", lines, hot, err)
		}
	})
	t.Run("window without it is refused without a hotfix remedy", func(t *testing.T) {
		f := newPinFixture(t, pinNow)
		t.Setenv(deskkit.DeskToolsBinEnv, "")
		ordinary(t, f, t.TempDir())
		_, _, err := f.check()
		wantPinRefusal(t, err, "shim target outside the pinned and hotfix dirs", deskkit.DeskToolsBinEnv, "regenerate")
		if err != nil && strings.Contains(err.Error(), "hotfix clear") {
			t.Errorf("a refusal with no hotfix in use points at `hotfix clear`:\n%v", err)
		}
	})
}

// regression: #9798
// TestBinaryPinRefusalRemedy: a link to the cell's own compiled program is refused as strictly as
// any other shim, and the remedy fits the entry: for such a link it points at `cellctl check`; for
// any other entry it says what to correct when a relaunch does not help.
func TestBinaryPinRefusalRemedy(t *testing.T) {
	f := newPinFixture(t, pinNow)
	f.pinnedShim(t, "deskboard")
	cellBin := filepath.Join(filepath.Dir(f.shimDir), "bin")
	if err := os.MkdirAll(cellBin, 0o755); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(cellBin, "deskd")
	if err := os.WriteFile(own, []byte("\x7fELFcompiled"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.relink(t, "deskd", own)
	link := filepath.Join(f.shimDir, "deskd")
	for _, state := range []string{"compiled program", "target deleted"} {
		_, _, err := f.check()
		wantPinRefusal(t, err, "shim target outside the pinned and hotfix dirs", "(tool deskd)", link+" is a link to the cell's own copy",
			"run `cellctl check` for this cell", "A cellctl older than this deskboot puts the link back")
		if err != nil && strings.Contains(err.Error(), "regenerate") {
			t.Errorf("%s: the remedy promises a regenerated shim:\n%v", state, err)
		}
		if state == "compiled program" {
			if rerr := os.Remove(own); rerr != nil {
				t.Fatal(rerr)
			}
		}
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(link, []byte("#!/bin/sh\nexec \"/bin/sh\" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, _, err := f.check()
	wantPinRefusal(t, err, "regenerate", "If "+link+" is refused again after a relaunch", "correct "+deskkit.DeskToolsBinEnv)
}

// A forge that cannot be reached is could-not-check (exit 6), never a pass.
func TestBinaryPinForgeUnreachable(t *testing.T) {
	f := newPinFixture(t, pinBase)
	f.hotfixShim(t, "deskboard", nil)
	binaryPinForge = func() deskkit.HotfixForge {
		return deskkit.HotfixForge{BaseURL: "http://127.0.0.1:1", Repo: deskkit.HotfixRepoSlug}
	}
	_, _, err := f.check()
	wantPinRefusal(t, err, "could-not-check")
}

// No cell marker, no shim directory: nothing shims a desk tool, so there is nothing to
// classify and no hotfix can be running.
func TestBinaryPinNoCell(t *testing.T) {
	f := newPinFixture(t, pinNow)
	t.Setenv(deskkit.CellMarkerEnv, "")
	t.Setenv("PATH", "/usr/bin")
	lines, hot, err := f.check()
	if err != nil || hot || len(lines) != 1 || !strings.HasPrefix(lines[0], "all pinned") {
		t.Fatalf("lines=%q hot=%v err=%v", lines, hot, err)
	}
}

// regression: #4405
// TestDeskbootHotfixReaders: deskboot's own-tag check reaches the shared matrix's verdict on
// every tag, and a hotfix-stamped deskboot is refused by the step itself (not only classified).
func TestDeskbootHotfixReaders(t *testing.T) {
	m, err := hotfixreaders.Load("deskboot")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range m.Cases {
		t.Run(c.Tag, func(t *testing.T) {
			want := c.Verdicts["deskboot"]
			if got := ownTagVerdict(c.Tag, m.Pin); got != want {
				t.Errorf("deskboot reads its own tag %q as %s, matrix says %s", c.Tag, got, want)
			}
			f := newPinFixture(t, m.Pin)
			f.pinnedShim(t, "deskboard")
			old := deskkit.ReleaseTag
			deskkit.ReleaseTag = c.Tag
			defer func() { deskkit.ReleaseTag = old }()
			_, _, cerr := f.check()
			if (cerr != nil) != (want == "refuse") {
				t.Errorf("deskboot step with own tag %q: err=%v, matrix says %s", c.Tag, cerr, want)
			}
			if cerr != nil && !strings.Contains(cerr.Error(), "never a hotfix target") {
				t.Errorf("deskboot refusal for %q does not say why:\n%v", c.Tag, cerr)
			}
		})
	}
}

// regression: #4405
// TestBinaryPinStatusgen: a statusgen hotfix is checked against statusgen's own pin line, never
// the desk-tools line: over a statusgen pin that matches it runs (while desk-tools sits at
// another pin); once the statusgen line moves it is refused as outlived, and with no statusgen
// line at all it is could-not-check. The `all pinned` line keeps naming the desk-tools pin.
func TestBinaryPinStatusgen(t *testing.T) {
	sum := " 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n"
	f := newPinFixture(t, pinNow)
	writePins(t, f.root, "desk-tools "+pinNow+sum+"statusgen "+pinBase+sum)
	f.hotfixShim(t, "statusgen", nil)
	f.pinnedShim(t, "deskboard")
	lines, hot, err := f.check()
	if err != nil || !hot || len(lines) != 1 || !strings.Contains(lines[0], "running hotfix statusgen v1.0.41+hotfix-0123456789ab over pin v1.0.41") {
		t.Fatalf("statusgen over its own pin = %q hot=%v err=%v", lines, hot, err)
	}

	writePins(t, f.root, "desk-tools "+pinBase+sum+"statusgen "+pinNow+sum)
	_, _, err = f.check()
	wantPinRefusal(t, err, deskkit.HotfixReasonOutlived, "statusgen")

	writePins(t, f.root, "desk-tools "+pinBase+sum)
	_, _, err = f.check()
	wantPinRefusal(t, err, deskkit.HotfixReasonNoPin, "statusgen", "no statusgen pin line at or above")
}

// scrubbedCell lays out a scrubbed cell's shim directory: each shim/<tool> is a symlink to a
// wrapper script <cell>/bin/<tool> that execs the pinned binary under the cell's HOME, and the
// directory also holds a `hooks` symlink to <cell>/bin/hooks (a directory) and a stale,
// non-executable receipt.json.
func (f *pinFixture) scrubbedCell(t *testing.T, tools ...string) string {
	t.Helper()
	cellDir := filepath.Dir(f.shimDir)
	cellBin := filepath.Join(cellDir, "bin")
	if err := os.MkdirAll(filepath.Join(cellBin, "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cellBin, "hooks", "pre-push"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(cellBin, "hooks"), filepath.Join(f.shimDir, "hooks")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.shimDir, "receipt.json"), []byte(`{"release":"v1.0.40"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		bin := filepath.Join(f.pinned, tool)
		if err := os.WriteFile(bin, []byte("pinned\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		f.scrubbedWrapper(t, tool, bin)
	}
	return cellBin
}

// scrubbedWrapper writes <cell>/bin/<tool> as a wrapper execing target and links shim/<tool>
// to it, replacing any shim already there.
func (f *pinFixture) scrubbedWrapper(t *testing.T, tool, target string) {
	t.Helper()
	cellDir := filepath.Dir(f.shimDir)
	wrapper := filepath.Join(cellDir, "bin", tool)
	body := fmt.Sprintf("#!/bin/sh\nexec env HOME=%s \"%s\" \"$@\"\n", filepath.Join(cellDir, "home"), target)
	if err := os.WriteFile(wrapper, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	f.relink(t, tool, wrapper)
}

// relink points shim/<tool> at target as a symlink.
func (f *pinFixture) relink(t *testing.T, tool, target string) {
	t.Helper()
	link := filepath.Join(f.shimDir, tool)
	_ = os.Remove(link)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// regression: #8119
// TestBinaryPinScrubbedCell: a scrubbed cell's shim directory (symlinks to wrapper scripts in
// the cell's own bin/, a `hooks` link to a directory, a stale non-executable receipt) passes:
// each symlinked shim is classified by the path its wrapper execs, and the entries PATH can
// never run as a command are not tool shims.
func TestBinaryPinScrubbedCell(t *testing.T) {
	f := newPinFixture(t, pinNow)
	f.scrubbedCell(t, "cellctl", "deskboard")
	f.pinnedShim(t, "deskstatus") // a regular-file shim beside them still passes
	lines, hot, err := f.check()
	if err != nil || hot || len(lines) != 1 || lines[0] != "all pinned (v1.0.42)" {
		t.Fatalf("scrubbed cell = %q hot=%v err=%v", lines, hot, err)
	}
}

// regression: #8119
// TestBinaryPinScrubbedBypass: following a symlink to its wrapper never widens what passes.
// Every planted bad shim in a scrubbed layout is refused.
func TestBinaryPinScrubbedBypass(t *testing.T) {
	outside := "shim target outside the pinned and hotfix dirs"
	t.Run("cell wrapper execs a stray binary", func(t *testing.T) {
		f := newPinFixture(t, pinNow)
		f.scrubbedCell(t, "deskboard")
		stray := filepath.Join(t.TempDir(), "deskboard")
		if err := os.WriteFile(stray, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
		f.scrubbedWrapper(t, "deskboard", stray)
		_, _, err := f.check()
		wantPinRefusal(t, err, outside, stray)
	})
	t.Run("cell wrapper execs a sibling wrapper", func(t *testing.T) {
		// One hop only: a wrapper whose exec target is another cell file is outside the dirs.
		f := newPinFixture(t, pinNow)
		cellBin := f.scrubbedCell(t, "deskboard", "deskstatus")
		f.scrubbedWrapper(t, "deskboard", filepath.Join(cellBin, "deskstatus"))
		_, _, err := f.check()
		wantPinRefusal(t, err, outside)
	})
	t.Run("symlink escapes the cell to a wrapper", func(t *testing.T) {
		// The wrapper's exec line names the pinned binary, but it lives outside the cell:
		// only a wrapper inside the shim's own cell directory is read.
		f := newPinFixture(t, pinNow)
		f.scrubbedCell(t, "deskboard")
		far := filepath.Join(t.TempDir(), "deskboard")
		body := fmt.Sprintf("#!/bin/sh\nexec \"%s\" \"$@\"\n", filepath.Join(f.pinned, "deskboard"))
		if err := os.WriteFile(far, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		f.relink(t, "deskboard", far)
		_, _, err := f.check()
		wantPinRefusal(t, err, outside)
	})
	t.Run("symlink to a wrapper elsewhere in the cell", func(t *testing.T) {
		// Inside the cell but not in its bin/ directory: not a scrubbed-cell wrapper.
		f := newPinFixture(t, pinNow)
		f.scrubbedCell(t, "deskboard")
		home := filepath.Join(filepath.Dir(f.shimDir), "home")
		if err := os.MkdirAll(home, 0o755); err != nil {
			t.Fatal(err)
		}
		w := filepath.Join(home, "deskboard")
		body := fmt.Sprintf("#!/bin/sh\nexec \"%s\" \"$@\"\n", filepath.Join(f.pinned, "deskboard"))
		if err := os.WriteFile(w, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		f.relink(t, "deskboard", w)
		_, _, err := f.check()
		wantPinRefusal(t, err, outside)
	})
	t.Run("symlink escapes to an arbitrary binary", func(t *testing.T) {
		f := newPinFixture(t, pinNow)
		f.scrubbedCell(t, "deskboard")
		f.relink(t, "deskboard", "/bin/sh")
		_, _, err := f.check()
		wantPinRefusal(t, err, outside)
	})
	t.Run("cell file that is not a script", func(t *testing.T) {
		// Bytes that look like an exec line inside a non-#! executable are not a wrapper.
		f := newPinFixture(t, pinNow)
		cellBin := f.scrubbedCell(t, "deskboard")
		blob := filepath.Join(cellBin, "deskboard")
		body := fmt.Sprintf("\x7fELF\"%s\" \"$@\"\n", filepath.Join(f.pinned, "deskboard"))
		if err := os.WriteFile(blob, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		_, _, err := f.check()
		wantPinRefusal(t, err, outside, "no #! line")
	})
	t.Run("executable entry naming no binary", func(t *testing.T) {
		// Only an entry PATH can never run is skipped; an executable one is still a shim.
		f := newPinFixture(t, pinNow)
		f.scrubbedCell(t, "deskboard")
		if err := os.Chmod(filepath.Join(f.shimDir, "receipt.json"), 0o755); err != nil {
			t.Fatal(err)
		}
		_, _, err := f.check()
		wantPinRefusal(t, err, outside, "receipt.json")
	})
	t.Run("dangling symlink", func(t *testing.T) {
		f := newPinFixture(t, pinNow)
		f.scrubbedCell(t, "deskboard")
		f.relink(t, "deskboard", filepath.Join(filepath.Dir(f.shimDir), "bin", "gone"))
		_, _, err := f.check()
		wantPinRefusal(t, err, outside)
	})
	t.Run("symlinked hotfix wrapper is still validated", func(t *testing.T) {
		// A cell wrapper aimed at the overlay is a hotfix and gets every hotfix check.
		f := newPinFixture(t, pinBase)
		f.hotfixShim(t, "deskboard", func(e *deskkit.HotfixEntry) { e.Expires = "2026-10-25T20:00:00Z" })
		f.scrubbedCell(t)
		f.scrubbedWrapper(t, "deskboard", deskkit.HotfixBinaryPath(f.overlay, "deskboard"))
		_, hot, err := f.check()
		wantPinRefusal(t, err, deskkit.HotfixReasonExpired)
		if !hot {
			t.Errorf("a symlinked wrapper execing the overlay was not reported as a hotfix")
		}
	})
}

// regression: #9460
// TestBinaryPinWarnDirection: the step's WARN says which side is behind. An install ahead of the
// pin is told to re-pin this repo and never to install anything; one behind it is told to
// install the pinned release; tags with no release order name both and no remedy. None blocks.
func TestBinaryPinWarnDirection(t *testing.T) {
	for _, c := range []struct {
		name, own string
		want      []string // empty: nothing is printed
		not       []string
	}{
		{"ahead", "v1.0.43", []string{"ahead of this repo's pin v1.0.42", "--to v1.0.43 --fetch"}, []string{"install the pinned release", "lag the pin"}},
		{"ahead by number", "v1.0.100", []string{"ahead of this repo's pin v1.0.42", "--to v1.0.100 --fetch"}, []string{"install the pinned release", "lag the pin"}},
		{"ahead with a prefix", "desk-tools/v1.0.43", []string{"ahead of this repo's pin v1.0.42", "--to v1.0.43 --fetch"}, []string{"install the pinned release", "desk-tools/v"}},
		{"behind", "v1.0.41", []string{"the installed deskboot is v1.0.41 but the pin is v1.0.42", "lag the pin; install the pinned release"}, []string{"ahead of", "upgrade-assay"}},
		{"at the pin", pinNow, nil, nil},
		{"unstamped", "", nil, nil},
		{"malformed", "v1.0.43+build.7", []string{"v1.0.43+build.7", "v1.0.42", "could not be ordered"}, []string{"ahead of", "lag the pin", "install the pinned release", "upgrade-assay"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newPinFixture(t, pinNow)
			f.pinnedShim(t, "deskboard")
			old := deskkit.ReleaseTag
			deskkit.ReleaseTag = c.own
			defer func() { deskkit.ReleaseTag = old }()
			// Boot from a subdirectory: the remedy names the root that holds the pin file.
			sub := filepath.Join(f.root, "sub")
			if err := os.Mkdir(sub, 0o755); err != nil {
				t.Fatal(err)
			}
			var err error
			stderr := captureStderr(t, func() int {
				_, _, err = binaryPinCheck(bootOpts{role: "worker-desk", root: sub})
				return 0
			})
			if err != nil {
				t.Fatalf("a release tag that differs from the pin must never block boot: %v", err)
			}
			if len(c.want) == 0 {
				if strings.Contains(stderr, "WARN") {
					t.Fatalf("stderr = %q, want no WARN", stderr)
				}
				return
			}
			want := append([]string{"deskboot: WARN binary-pin: "}, c.want...)
			if strings.HasPrefix(c.name, "ahead") {
				want = append(want, "upgrade-assay --root "+f.root+" --to ")
			}
			for _, w := range want {
				if !strings.Contains(stderr, w) {
					t.Errorf("stderr does not contain %q:\n%s", w, stderr)
				}
			}
			for _, n := range c.not {
				if strings.Contains(stderr, n) {
					t.Errorf("stderr contains %q:\n%s", n, stderr)
				}
			}
			if n := strings.Count(stderr, "WARN"); n != 1 {
				t.Errorf("%d WARN lines, want 1:\n%s", n, stderr)
			}
		})
	}
}
