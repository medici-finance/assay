package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Layer 3 of the local hotfix overlay: the boot marker. deskboot is never a hotfix
// (cellctl hotfix install refuses it as a target), so this step is always the pinned
// release's code. It classifies every cell shim by the path the shim EXECS, never by what
// the binary it names prints, and re-checks every hotfix itself — root ownership, sha256,
// pin, expiry, the ruled ceiling, the ruled source rule and the forge — so a hotfix that
// slipped past shim generation (layer 1) or its own self-check (layer 2) is still refused
// at boot. It is a read: it runs no hotfix binary.

// The seams. Production keeps the real values; only _test.go files reassign them. A binary
// built with the test-only hotfixseam tag reads deskkit's environment seams through
// ActiveHotfixOwner / ActiveHotfixForge; the release build never passes that tag.
var (
	binaryPinOwner = deskkit.ActiveHotfixOwner
	binaryPinForge = deskkit.ActiveHotfixForge
	binaryPinClock = time.Now
	binaryPinOS    = runtime.GOOS
)

// cellShimDirs are the cell shim directories this session runs behind: the ASSAY_CELL
// marker names the cell, and its shim directory is on PATH (and under $CELLS_ROOT/<cell>).
func cellShimDirs() []string {
	cell := strings.TrimSpace(os.Getenv(deskkit.CellMarkerEnv))
	if cell == "" {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(d string) {
		d = filepath.Clean(d)
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	for _, e := range filepath.SplitList(os.Getenv("PATH")) {
		if e != "" && filepath.Base(e) == "shim" && filepath.Base(filepath.Dir(e)) == cell {
			add(e)
		}
	}
	if root := strings.TrimSpace(os.Getenv("CELLS_ROOT")); root != "" {
		add(filepath.Join(root, cell, "shim"))
	}
	return out
}

// binaryPinCheck is boot step `binary-pin`. It returns the lines to print (one per hotfix, or
// the single `all pinned` line) and whether any hotfix is running.
func binaryPinCheck(o bootOpts) (lines []string, hotfix bool, err error) {
	if binaryPinOS == "windows" {
		return []string{"all pinned (the hotfix overlay is not supported on Windows)"}, false, nil
	}
	pinDir := deskkit.DeskToolsBinDir()
	overlay := deskkit.HotfixOverlayDir()
	shimDirs := cellShimDirs()
	if len(shimDirs) == 0 {
		return []string{"all pinned (no cell shim directory: " + deskkit.CellMarkerEnv + " is unset, nothing shims a desk tool)"}, false, nil
	}
	pinRoot := deskkit.NearestPinRoot(o.root)
	pinTag, _, pinFound := deskkit.DeskToolsReleasePin(pinRoot, hostPlatform)
	pin := pinTag
	if i := strings.LastIndex(pin, "/"); i >= 0 {
		pin = pin[i+1:]
	}

	type hot struct{ tool, shim string }
	var hots []hot
	for _, dir := range shimDirs {
		es, rerr := os.ReadDir(dir)
		if rerr != nil {
			if os.IsNotExist(rerr) {
				continue
			}
			return nil, false, binaryPinShimRefusal("", "", pinDir, "shim directory %s unreadable: %v", dir, rerr)
		}
		for _, en := range es {
			if en.IsDir() || strings.HasPrefix(en.Name(), ".") {
				continue
			}
			tool, shim := en.Name(), filepath.Join(dir, en.Name())
			if deskkit.CellShimNotRunnable(shim) {
				continue
			}
			paths, terr := deskkit.CellShimTargets(shim, pinDir, overlay)
			if terr != nil {
				return nil, false, binaryPinShimRefusal(tool, shim, pinDir, "shim target outside the pinned and hotfix dirs: %v", terr)
			}
			isHot := false
			for _, p := range paths {
				switch {
				case deskkit.WithinDir(p, overlay):
					isHot = true
					if filepath.Clean(p) != filepath.Clean(deskkit.HotfixBinaryPath(overlay, tool)) {
						return nil, false, binaryPinRefusal(tool, "%s: shim %s targets %s, not the overlay's own %s",
							deskkit.HotfixReasonTampered, shim, p, deskkit.HotfixBinaryPath(overlay, tool))
					}
				case deskkit.WithinDir(p, pinDir):
				default:
					return nil, false, binaryPinShimRefusal(tool, shim, pinDir, "shim target outside the pinned and hotfix dirs: %s targets %s (pinned dir %s, hotfix dir %s)",
						shim, p, pinDir, overlay)
				}
			}
			if isHot {
				hots = append(hots, hot{tool: tool, shim: shim})
			}
		}
	}
	if own := deskkit.ReleaseTag; own != "" && ownTagVerdict(own, pin) == "refuse" {
		return nil, false, deskkit.Unverifiable(fmt.Sprintf("step %s: %s: this deskboot is stamped %s, a hotfix tag; deskboot is never a hotfix target (tool deskboot). "+
			"Install the pinned desk-tools release's deskboot and re-run it.", stepBinaryPin, deskkit.HotfixReasonTampered, own), nil)
	}
	binaryPinWarnLag(pin, pinRoot)
	if len(hots) == 0 {
		if !pinFound {
			return []string{"all pinned (no desk-tools pin line to compare against; no hotfix in use)"}, false, nil
		}
		return []string{"all pinned (" + pin + ")"}, false, nil
	}
	sort.Slice(hots, func(i, j int) bool { return hots[i].tool < hots[j].tool })
	// Each hotfix is checked against its own tool's pin line: statusgen's own line for
	// statusgen, the desk-tools line for every desk tool. A missing line refuses that tool.
	toolPin := func(tool string) (string, bool) {
		t, ok := deskkit.HotfixToolPin(pinRoot, tool, hostPlatform)
		if i := strings.LastIndex(t, "/"); i >= 0 {
			t = t[i+1:]
		}
		return t, ok
	}
	for _, h := range hots {
		if _, ok := toolPin(h.tool); !ok {
			name := deskkit.DeskToolsArtifact
			if h.tool == deskkit.StatusgenArtifact {
				name = deskkit.StatusgenArtifact
			}
			return nil, true, binaryPinRefusal(h.tool, "%s: no %s pin line at or above %s to compare the hotfix's base against", deskkit.HotfixReasonNoPin, name, o.root)
		}
	}
	owner, now, forge := binaryPinOwner(), binaryPinClock(), binaryPinForge()
	for _, h := range hots {
		hpin, _ := toolPin(h.tool)
		e, verr := deskkit.ValidateHotfix(overlay, h.tool, hpin, now, owner)
		if verr == nil && deskkit.HotfixNeverTarget(h.tool) {
			verr = &deskkit.HotfixError{Reason: deskkit.HotfixReasonTampered, Detail: h.tool + " is never a hotfix target", Code: 1}
		}
		if verr != nil {
			if errorsIsNoHotfix(verr) {
				verr = &deskkit.HotfixError{Reason: deskkit.HotfixReasonTampered, Detail: "shim " + h.shim + " execs the overlay but the overlay has no entry for " + h.tool, Code: 1}
			}
			return nil, true, binaryPinRefusal(h.tool, "%v", verr)
		}
		if ferr := forge.CheckSourceOnMain(e.SourceSHA); ferr != nil {
			return nil, true, binaryPinRefusal(h.tool, "%v", ferr)
		}
		lines = append(lines, fmt.Sprintf("running hotfix %s %s over pin %s (source %s, expires %s)",
			h.tool, e.Tag(), e.BasePin, e.SourceSHA[:12], e.Expires))
	}
	return lines, true, nil
}

// binaryPinStep runs boot step 10: the check, its perf record and its output. A running hotfix
// is never quieted (the marker is the point); otherwise the `all pinned` line follows --quiet.
func binaryPinStep(o bootOpts) error {
	began := time.Now()
	lines, hotfix, err := binaryPinCheck(o)
	if err := stepPerf(stepBinaryPin, began, err); err != nil {
		return err
	}
	if hotfix {
		for _, l := range lines {
			fmt.Printf("deskboot: %s: %s\n", stepBinaryPin, l)
		}
	} else {
		o.say("%s OK: %s", stepBinaryPin, lines[0])
	}
	return nil
}

func errorsIsNoHotfix(err error) bool { return err == deskkit.ErrNoHotfix }

// binaryPinRefusal is the exit-6 refusal naming the step and the tool.
func binaryPinRefusal(tool, format string, a ...any) error {
	who := ""
	if tool != "" {
		who = " (tool " + tool + ")"
	}
	return deskkit.Unverifiable(fmt.Sprintf("step %s: %s%s. A hotfix that cannot be proven is not run: "+
		"retire it with `sudo cellctl hotfix clear` and relaunch the desk so the shims point at the pinned release, then re-run deskboot.",
		stepBinaryPin, fmt.Sprintf(format, a...), who), nil)
}

// binaryPinShimRefusal is the exit-6 refusal for a shim that is not one cellctl generated for
// this window: a directory that cannot be read, or a target in neither the pinned nor the hotfix
// directory. No hotfix is in use for that tool, so the remedy never points at `hotfix clear`: the
// usual cause is a window whose DESK_TOOLS_BIN differs from the one the shims were generated
// against, and relaunching the desk regenerates them against this window's value. Two cases need
// more than that. A link into the cell's own bin directory is cleared by a relaunch only when
// nothing unpinned would run in its place, and an older cellctl makes it again every time;
// `cellctl check` decides which case it is. An entry no pinned tool replaces is not regenerated by
// any relaunch.
// shim is the refused entry, or "" when the directory itself could not be read.
func binaryPinShimRefusal(tool, shim, pinDir, format string, a ...any) error {
	who := ""
	if tool != "" {
		who = " (tool " + tool + ")"
	}
	if shim != "" && deskkit.CellShimLinksCellBin(shim) {
		return deskkit.Unverifiable(fmt.Sprintf("step %s: %s%s. %s is a link to the cell's own copy, and only the desk tools pinned in %s are run from there: "+
			"run `cellctl check` for this cell; it says whether a relaunch with `cellctl desk` clears the link or what to move first, then re-run deskboot. "+
			"A cellctl older than this deskboot puts the link back at every launch: install the pinned desk-tools release first.",
			stepBinaryPin, fmt.Sprintf(format, a...), who, shim, pinDir), nil)
	}
	again := ""
	if shim != "" {
		again = fmt.Sprintf(" If %s is refused again after a relaunch, that directory has no such tool: correct %s, or, if it is no desk tool at all, move it out of the shim directory.", shim, deskkit.DeskToolsBinEnv)
	}
	return deskkit.Unverifiable(fmt.Sprintf("step %s: %s%s. A shim aimed outside the pinned directory is not run: "+
		"this window's %s resolves to %s; relaunch the desk with `cellctl desk` so the shims regenerate against it "+
		"(set %s in one place, the cell config or the launching shell, not both), then re-run deskboot.%s",
		stepBinaryPin, fmt.Sprintf(format, a...), who, deskkit.DeskToolsBinEnv, pinDir, deskkit.DeskToolsBinEnv, again), nil)
}

// ownTagVerdict classifies this deskboot's own release tag against the worktree's pin:
// "refuse" for a hotfix-stamped deskboot (deskboot is never a hotfix, so one is a build or
// install that must not run), "pinned" for the same release, "warn" for anything else (an
// install behind or ahead of the pin, or a tag that is not a release's).
func ownTagVerdict(own, pin string) string {
	switch {
	case deskkit.IsHotfix(own):
		return "refuse"
	case deskkit.SameReleaseTag(own, pin):
		return "pinned"
	default:
		return "warn"
	}
}

// binaryPinWarnLag is the WARN-only line for a deskboot whose own release tag is not the
// worktree's pin. Several repos can share one install, so either side can be the older one, and
// each direction has its own remedy: an install behind the pin is reinstalled; an install ahead
// of it means the pin at root is re-pinned, never that the older release is installed. Tags with
// no release order get a neutral line that names no remedy. It never refuses (the hotfix-stamped
// case is refused by binaryPinCheck before this runs).
func binaryPinWarnLag(pin, root string) {
	own := deskkit.ReleaseTag
	if pin == "" || own == "" || ownTagVerdict(own, pin) != "warn" {
		return
	}
	order, ok := deskkit.CompareReleaseTags(own, pin)
	switch {
	case ok && order > 0:
		// upgrade-assay --to takes only the bare tag, so a `<artifact>/` prefix is dropped.
		bare := own[strings.LastIndex(own, "/")+1:]
		fmt.Fprintf(os.Stderr, "deskboot: WARN %s: the installed desk tools are %s, ahead of this repo's pin %s — the pin is behind the install; "+
			"re-pin this repo to %s (upgrade-assay --root %s --to %s --fetch), never reinstall the older release\n",
			stepBinaryPin, bare, pin, bare, deskkit.ShellQuote(root), bare)
	case ok && order < 0:
		fmt.Fprintf(os.Stderr, "deskboot: WARN %s: the installed deskboot is %s but the pin is %s — the installed desk tools lag the pin; install the pinned release\n",
			stepBinaryPin, own, pin)
	default:
		fmt.Fprintf(os.Stderr, "deskboot: WARN %s: the installed deskboot is %s and the pin is %s — the two tags differ and could not be ordered\n",
			stepBinaryPin, own, pin)
	}
}
