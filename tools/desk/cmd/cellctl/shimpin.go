package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// What cellctl may leave out of <cell>/shim. deskboot's binary-pin step refuses to start a desk
// while that directory holds a program that is not a pinned (or proven hotfix) desk tool. That
// refusal is the only sign that such a program would run, so cellctl never makes it go away
// unless nothing unpinned takes the program's place: a file of the cell's own that is no desk
// tool, and of which the window's PATH holds no other copy, is left out and an old link to it
// cleared. Everything else the step refuses stays where it is and is named.

// shimEntry is one file name and why deskboot refuses it as a shim.
type shimEntry struct{ name, why string }

// quotedNames lists the entries' names quoted: a file name may hold control characters.
func quotedNames(es []shimEntry) string {
	names := make([]string, len(es))
	for i, e := range es {
		names[i] = fmt.Sprintf("%q", e.name)
	}
	return strings.Join(names, ", ")
}

func hasEntry(es []shimEntry, name string) bool {
	for _, e := range es {
		if e.name == name {
			return true
		}
	}
	return false
}

// shimBinChecked reports whether deskboot classifies this cell's shims. A scrubbed cell's window
// carries no cell marker, so the step finds no shim directory there, and the step does not run on
// Windows; both link the cell's own bin directory whole.
func (c *Cell) shimBinChecked() bool { return c.Kind != "scrubbed" && runtime.GOOS != "windows" }

// pinnedTools are the names in the pinned desk-tools directory a shim is generated for. An empty
// directory is an error: no desk tool can be told from any other program then.
func (c *Cell) pinnedTools() ([]string, error) {
	bin := deskToolsBin(c.Env)
	es, err := os.ReadDir(bin)
	if err != nil {
		return nil, err
	}
	var tools []string
	for _, en := range es {
		if st, serr := os.Stat(filepath.Join(bin, en.Name())); serr == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			tools = append(tools, en.Name())
		}
	}
	if len(tools) == 0 {
		return nil, fmt.Errorf("%s holds no program", bin)
	}
	return tools, nil
}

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

// notLeftOut says why the refusal of a program called name has to stay, or "" when nothing
// unpinned would run in its place. A desk tool's name always keeps it: the shim directory is
// shared by every window of the cell, and a codex window has the cell's bin first on its PATH,
// so the program would run there under the tool's name.
func (c *Cell) notLeftOut(name string, tools []string, toolsErr error) string {
	if toolsErr != nil {
		return "the pinned desk tools cannot be read"
	}
	for _, t := range append(strings.Fields(houseVerbs), tools...) {
		// Two names a case-insensitive file system holds as one file are one name here.
		if strings.EqualFold(t, name) {
			return "it has the name of a desk tool"
		}
	}
	for _, d := range filepath.SplitList(c.Env.Get("PATH")) {
		if !filepath.IsAbs(d) {
			return "the PATH has an element that is not an absolute path, so what would run instead is unknown"
		}
		if filepath.Clean(d) == filepath.Join(c.Dir, "shim") {
			continue
		}
		if st, err := os.Stat(filepath.Join(d, name)); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return filepath.Join(d, name) + " would run in its place"
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "it cannot be told whether " + d + " holds another one"
		}
	}
	return ""
}

// cellBinShims splits the entries of <cell>/bin into those deskboot admits as shims, those it
// refuses that a launch leaves out, and those it refuses that a launch links all the same, so
// that the refusal stays.
func (c *Cell) cellBinShims(tools []string, toolsErr error) (admitted []string, left, kept []shimEntry) {
	cellBin := filepath.Join(c.Dir, "bin")
	es, err := os.ReadDir(cellBin)
	if err != nil {
		return nil, nil, nil
	}
	for _, en := range es {
		p := filepath.Join(cellBin, en.Name())
		if !c.shimBinChecked() || strings.HasPrefix(en.Name(), ".") || deskkit.CellShimNotRunnable(p) {
			admitted = append(admitted, en.Name())
			continue
		}
		paths, terr := deskkit.CellShimLinkTargets(p, cellBin, deskToolsBin(c.Env), deskkit.HotfixOverlayDir())
		why := c.shimRefusal(en.Name(), paths, terr)
		if why == "" {
			admitted = append(admitted, en.Name())
		} else if stays := c.notLeftOut(en.Name(), tools, toolsErr); stays != "" {
			kept = append(kept, shimEntry{en.Name(), why + "; " + stays})
		} else {
			left = append(left, shimEntry{en.Name(), why})
		}
	}
	return admitted, left, kept
}

// cellBinPlan is what one launch does with <cell>/bin, read once so that it acts on one reading.
type cellBinPlan struct {
	tools    []string
	toolsErr error
	links    []string // linked into <cell>/shim, admitted there or not
	left     []shimEntry
}

func (c *Cell) readCellBin() cellBinPlan {
	var p cellBinPlan
	p.tools, p.toolsErr = c.pinnedTools()
	var kept []shimEntry
	p.links, p.left, kept = c.cellBinShims(p.tools, p.toolsErr)
	for _, e := range kept {
		p.links = append(p.links, e.name)
	}
	return p
}

// refusedShims lists the entries now in <cell>/shim that deskboot refuses.
func (c *Cell) refusedShims() (refused []shimEntry, err error) {
	if !c.shimBinChecked() {
		return nil, nil
	}
	shimDir := filepath.Join(c.Dir, "shim")
	es, err := os.ReadDir(shimDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, en := range es {
		p := filepath.Join(shimDir, en.Name())
		if en.IsDir() || strings.HasPrefix(en.Name(), ".") || deskkit.CellShimNotRunnable(p) {
			continue
		}
		paths, terr := deskkit.CellShimTargets(p, deskToolsBin(c.Env), deskkit.HotfixOverlayDir())
		if why := c.shimRefusal(en.Name(), paths, terr); why != "" {
			refused = append(refused, shimEntry{en.Name(), why})
		}
	}
	return refused, nil
}

// clearsShim reports whether a launch that generates shims removes the refused entry name: it is
// the link cellctl made to the file of that name in the cell's bin, and that file is left out now
// or is gone with nothing to run in its place.
func (c *Cell) clearsShim(name string, left []shimEntry, tools []string, toolsErr error) bool {
	p := filepath.Join(c.Dir, "shim", name)
	target, err := os.Readlink(p)
	if err != nil || filepath.Base(target) != name || !deskkit.CellShimLinksCellBin(p) {
		return false
	}
	if hasEntry(left, name) {
		return true
	}
	_, serr := os.Lstat(filepath.Join(c.Dir, "bin", name))
	return errors.Is(serr, os.ErrNotExist) && c.notLeftOut(name, tools, toolsErr) == ""
}

// clearLink removes the link at p. Another launch may put a shim there after p was read, so the
// entry is moved into staging first and goes back if it is no longer that link.
func clearLink(p, staging string) {
	want, err := os.Readlink(p)
	if err != nil {
		return
	}
	moved := filepath.Join(staging, filepath.Base(p))
	if os.Rename(p, moved) != nil {
		return
	}
	if got, err := os.Readlink(moved); err == nil && got == want {
		_ = os.Remove(moved)
		return
	}
	_ = os.Rename(moved, p)
}

// linkCellBin links the cell's own bin entries into <cell>/shim, clears the old links it now
// leaves out, and names on stderr what is not as an operator would expect. staging is this
// launch's own directory inside <cell>/shim.
func (c *Cell) linkCellBin(own cellBinPlan, staging string, link func(name string) error, stderr io.Writer) {
	for _, name := range own.links {
		if err := link(name); err != nil {
			_, _ = fmt.Fprintf(stderr, "cellctl NOTICE: cannot link %q into %s: %v\n",
				filepath.Join(c.Dir, "bin", name), filepath.Join(c.Dir, "shim"), err)
		}
	}
	refused, _ := c.refusedShims() // an unreadable directory is named by noticeRefusedShims
	for _, e := range refused {
		if c.clearsShim(e.name, own.left, own.tools, own.toolsErr) {
			clearLink(filepath.Join(c.Dir, "shim", e.name), staging) // one that stays is named below
		}
	}
	if len(own.left) > 0 {
		_, _ = fmt.Fprintf(stderr, "cellctl NOTICE: left out of this desk's PATH: %s from %s, not pinned desk tools; the files stay where they are (cellctl check %s says why)\n",
			quotedNames(own.left), filepath.Join(c.Dir, "bin"), c.Name)
	}
	c.noticeRefusedShims(stderr)
}

// noticeRefusedShims names what stops deskboot, in a launch that changes nothing about it.
func (c *Cell) noticeRefusedShims(stderr io.Writer) {
	if !c.shimBinChecked() {
		return
	}
	shimDir := filepath.Join(c.Dir, "shim")
	if _, err := c.pinnedTools(); err != nil {
		_, _ = fmt.Fprintf(stderr, "cellctl NOTICE: no pinned desk tools (%v): no shim in %s was generated or cleared, and a desk verb may run from elsewhere on the PATH; correct %s\n",
			err, shimDir, deskkit.DeskToolsBinEnv)
	}
	refused, err := c.refusedShims()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cellctl NOTICE: cannot read %s (%v); deskboot starts no desk until it can\n", shimDir, err)
	} else if len(refused) > 0 {
		_, _ = fmt.Fprintf(stderr, "cellctl NOTICE: deskboot refuses %s in %s and starts no desk that checks it (cellctl check %s says why and what to do)\n",
			quotedNames(refused), shimDir, c.Name)
	}
}

// noticeCodexShims is what a codex launch says. It generates and clears nothing in <cell>/shim:
// its window has the cell's own bin first on PATH, where a file runs whether or not it is linked.
func (c *Cell) noticeCodexShims(stderr io.Writer) {
	_, left, kept := c.cellBinShims(c.pinnedTools())
	if own := append(left, kept...); len(own) > 0 {
		_, _ = fmt.Fprintf(stderr, "cellctl NOTICE: first on this codex desk's PATH and not pinned desk tools: %s from %s (cellctl check %s says why)\n",
			quotedNames(own), filepath.Join(c.Dir, "bin"), c.Name)
	}
	c.noticeRefusedShims(stderr)
}

// checkShims reports, before a launch, what deskboot's binary-pin step would make of the cell's
// shims. codex says that a role of the cell runs on codex. It prints no row when there is nothing
// to say.
func (c *Cell) checkShims(k *checker, codex bool) {
	if !c.shimBinChecked() {
		return
	}
	bin, shimDir := filepath.Join(c.Dir, "bin"), filepath.Join(c.Dir, "shim")
	tools, toolsErr := c.pinnedTools()
	if toolsErr != nil {
		k.chk(false, "pinned desk tools readable: %v (a launch then generates and clears no shim; correct %s)", toolsErr, deskkit.DeskToolsBinEnv)
	}
	admitted, left, kept := c.cellBinShims(tools, toolsErr)
	refused, err := c.refusedShims()
	if err != nil {
		k.chk(false, "desk shims readable: %v", err)
	}
	for _, e := range left {
		if codex {
			k.warn("%q is first on a codex desk's PATH and is not a pinned desk tool: %s", filepath.Join(bin, e.name), e.why)
		} else {
			k.na("%q — left out of a desk's PATH: %s (the file stays where it is; a codex desk would have it first on its PATH)", filepath.Join(bin, e.name), e.why)
		}
	}
	for _, e := range kept {
		if codex && !hasEntry(refused, e.name) {
			k.warn("%q is first on a codex desk's PATH and is not a pinned desk tool: %s (move it out of that directory)", filepath.Join(bin, e.name), e.why)
			continue
		}
		k.chk(false, "desk shims: deskboot starts no desk with %q: %s (move it out of that directory)", filepath.Join(bin, e.name), e.why)
	}
	for _, e := range refused {
		p := filepath.Join(shimDir, e.name)
		next := ""
		switch {
		case hasEntry(kept, e.name):
			continue // the row above
		case c.clearsShim(e.name, left, tools, toolsErr):
			next = "clears"
		case hasName(admitted, e.name) || hasName(tools, e.name):
			next = "replaces"
		}
		switch {
		case next != "" && !codex:
			k.warn("%q — left by an earlier launch, and deskboot refuses it: %s (the next `cellctl desk` or `cellctl up` %s it)", p, e.why, next)
		case next != "":
			k.chk(false, "desk shims: deskboot starts no desk with %q: %s (a codex launch leaves it; a launch on another harness %s it, or remove that entry)", p, e.why, next)
		default:
			k.chk(false, "desk shims: deskboot starts no desk with %q: %s (for a desk tool correct %s; anything else move out of that directory)", p, e.why, deskkit.DeskToolsBinEnv)
		}
	}
}

func hasName(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}
