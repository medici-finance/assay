package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// What cellctl may leave in <cell>/shim. deskboot's binary-pin step refuses to start a desk
// while that directory holds a program that is not a pinned (or proven hotfix) desk tool, so
// cellctl asks the step's own reading (deskkit's CellShim functions) before it links anything
// there, and clears what an earlier launch left that the step would refuse.

// shimEntry is one file name and why deskboot would refuse it as a shim.
type shimEntry struct{ name, why string }

func shimEntryNames(es []shimEntry) string {
	names := make([]string, len(es))
	for i, e := range es {
		names[i] = e.name
	}
	return strings.Join(names, ", ")
}

// shimBinChecked reports whether deskboot classifies this cell's shims. A scrubbed cell's window
// carries no cell marker, so the step finds no shim directory there and the cell's own bin
// directory is linked whole.
func (c *Cell) shimBinChecked() bool { return c.Kind != "scrubbed" }

// shimRefusal says why deskboot would refuse tool's shim given what the shim execs, or "".
func (c *Cell) shimRefusal(tool string, paths []string, err error) string {
	if err != nil {
		return err.Error()
	}
	bin, overlay := deskToolsBin(c.Env), deskkit.HotfixOverlayDir()
	for _, p := range paths {
		switch {
		case deskkit.WithinDir(p, overlay):
			// deskboot validates the overlay's own binary; shim generation's selection is the
			// same validation without the forge read.
			if filepath.Clean(p) != filepath.Clean(deskkit.HotfixBinaryPath(overlay, tool)) ||
				!deskkit.ChooseHotfixShim(overlay, bin, tool, c.cellHotfixPin(tool), hotfixClock(), hotfixOwner()).Hotfix {
				return "it runs " + p + ", which is not a valid hotfix of " + tool
			}
		case deskkit.WithinDir(p, bin):
		default:
			return "it runs " + p + ", outside the pinned desk tools in " + bin
		}
	}
	return ""
}

// cellBinShims splits the entries of <cell>/bin into those cellctl links into <cell>/shim and
// those it leaves out because deskboot would refuse the link.
func (c *Cell) cellBinShims() (linked []string, left []shimEntry) {
	cellBin := filepath.Join(c.Dir, "bin")
	es, err := os.ReadDir(cellBin)
	if err != nil {
		return nil, nil
	}
	for _, en := range es {
		p := filepath.Join(cellBin, en.Name())
		if c.shimBinChecked() && !strings.HasPrefix(en.Name(), ".") && !deskkit.CellShimNotRunnable(p) {
			paths, terr := deskkit.CellShimLinkTargets(p, cellBin, deskToolsBin(c.Env), deskkit.HotfixOverlayDir())
			if why := c.shimRefusal(en.Name(), paths, terr); why != "" {
				left = append(left, shimEntry{en.Name(), why})
				continue
			}
		}
		linked = append(linked, en.Name())
	}
	return linked, left
}

// refusedShims lists the entries now in <cell>/shim that deskboot would refuse: those cellctl
// made on an earlier launch, which the next one clears, and those it did not make, which stay.
func (c *Cell) refusedShims() (ours, foreign []shimEntry, err error) {
	if !c.shimBinChecked() {
		return nil, nil, nil
	}
	shimDir := filepath.Join(c.Dir, "shim")
	es, err := os.ReadDir(shimDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	for _, en := range es {
		p := filepath.Join(shimDir, en.Name())
		if en.IsDir() || strings.HasPrefix(en.Name(), ".") || deskkit.CellShimNotRunnable(p) {
			continue
		}
		paths, terr := deskkit.CellShimTargets(p, deskToolsBin(c.Env), deskkit.HotfixOverlayDir())
		why := c.shimRefusal(en.Name(), paths, terr)
		switch {
		case why == "":
		case cellctlMadeShim(p):
			ours = append(ours, shimEntry{en.Name(), why})
		default:
			foreign = append(foreign, shimEntry{en.Name(), why})
		}
	}
	return ours, foreign, nil
}

// cellctlMadeShim reports whether the shim-directory entry at p is one cellctl wrote: a link into
// the cell's own bin directory (its target may be gone), the scrubbed cell's Git driver link, or
// a file carrying the generated shim's marker.
func cellctlMadeShim(p string) bool {
	if isSymlink(p) {
		return deskkit.CellShimLinksCellBin(p) || linkText(p) == darwinGitDriver
	}
	b, err := readShimCandidate(p)
	return err == nil && bytes.HasPrefix(b, []byte("#!")) && bytes.Contains(b, []byte("\n"+deskkit.CellctlShimMarker))
}

func linkText(p string) string {
	t, _ := os.Readlink(p) // "" (no link, or unreadable) matches no target
	return t
}

// clearRefusedShims removes every entry cellctl made on an earlier launch that deskboot would now
// refuse, and names on stderr what it cannot clear.
func (c *Cell) clearRefusedShims(stderr io.Writer) {
	shimDir := filepath.Join(c.Dir, "shim")
	ours, foreign, err := c.refusedShims()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cellctl NOTICE: cannot read %s (%v); deskboot will not start a desk until it can\n", shimDir, err)
		return
	}
	for _, e := range ours {
		if rerr := os.Remove(filepath.Join(shimDir, e.name)); rerr != nil && !os.IsNotExist(rerr) {
			foreign = append(foreign, e)
		}
	}
	if len(foreign) > 0 {
		_, _ = fmt.Fprintf(stderr, "cellctl NOTICE: deskboot will not start a desk while %s holds %s, which cellctl did not put there or cannot remove; move it out of that directory (cellctl check %s says why)\n",
			shimDir, shimEntryNames(foreign), c.Name)
	}
}

// noticeLeftOut is the one line a launch prints about the cell bin entries it did not link.
func (c *Cell) noticeLeftOut(left []shimEntry, stderr io.Writer) {
	if len(left) == 0 {
		return
	}
	_, _ = fmt.Fprintf(stderr, "cellctl NOTICE: not on this desk's PATH: %s from %s. A desk starts only with the pinned desk tools there; the files stay where they are (cellctl check %s says why)\n",
		shimEntryNames(left), filepath.Join(c.Dir, "bin"), c.Name)
}

// checkShims reports, before a launch, what deskboot's binary-pin step would make of the cell's
// shims. It prints no row when there is nothing to say.
func (c *Cell) checkShims(k *checker) {
	shimDir := filepath.Join(c.Dir, "shim")
	linked, left := c.cellBinShims()
	for _, e := range left {
		k.na("%s — not put on a desk's PATH: %s (deskboot starts a desk only with the pinned desk tools there; the file stays where it is)",
			filepath.Join(c.Dir, "bin", e.name), e.why)
	}
	ours, foreign, err := c.refusedShims()
	if err != nil {
		k.chk(false, "desk shims readable: %v", err)
		return
	}
	for _, e := range ours {
		k.warn("%s — left by an earlier launch, and deskboot refuses it: %s (the next `cellctl desk` or `cellctl up` clears it)", filepath.Join(shimDir, e.name), e.why)
	}
	replaced := map[string]bool{}
	for _, n := range linked {
		replaced[n] = true
	}
	for _, e := range foreign {
		if replaced[e.name] || (isExecFile(filepath.Join(deskToolsBin(c.Env), e.name)) && c.Harness != "codex") {
			k.warn("%s — deskboot refuses it: %s (the next `cellctl desk` or `cellctl up` replaces it)", filepath.Join(shimDir, e.name), e.why)
			continue
		}
		k.chk(false, "desk shims: %s was not put there by cellctl and deskboot refuses it, so no desk starts: %s (move it out of that directory)", filepath.Join(shimDir, e.name), e.why)
	}
}
