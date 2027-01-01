package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const darwinGitDriver = "/Library/Developer/CommandLineTools/usr/bin/git"

// shimTemplate is the generated wrapper body. The format has ONE owner, deskkit, because the
// verifier's instrument pin check admits a shim only when it is byte-for-byte this template
// rendered for the fields it carries (assay#5288); its rationale is documented there.
const shimTemplate = deskkit.CellctlShimTemplate

// ghWrapTemplate is the cell's `gh` wrapper (assay#1631), written to <cell>/shim-gh/gh and put
// first on a shimmed verb's PATH only. It removes its own directory from PATH (every occurrence:
// a shimmed verb that runs another shimmed verb prepends it twice) so the `gh` it execs is the
// real one, never itself, and sets GH_TOKEN from CELLCTL_GH_AMBIENT only when the caller has no
// GH_TOKEN/GH_ENTERPRISE_TOKEN — a verb that hands its `gh` child its own role token keeps it.
const ghWrapTemplate = `#!/usr/bin/env bash
# cellctl gh wrapper (__CELL__): the ONE place the cell's ambient gh credential becomes GH_TOKEN,
# and only for gh itself (assay#1631). A desk verb's own code never sees it as GH_TOKEN.
wrap="__GH_WRAP__"
p=":$PATH:"
while [[ "$p" == *":$wrap:"* ]]; do p="${p//":$wrap:"/:}"; done
p="${p#:}"; p="${p%:}"
export PATH="$p"
# gh gets the credential as GH_TOKEN and nothing else: CELLCTL_GH_AMBIENT is dropped from its
# environment, and the value is exported rather than passed to env(1), so it is never in an argv.
ambient="${CELLCTL_GH_AMBIENT:-}"
unset CELLCTL_GH_AMBIENT
if [[ -z "${GH_TOKEN:-}" && -z "${GH_ENTERPRISE_TOKEN:-}" && -n "$ambient" ]]; then
  export GH_TOKEN="$ambient"
fi
unset ambient
exec gh "$@"
`

// hotfixShimPrelude is the layer-1 selection a hotfix shim runs before the ordinary shim body
// (shimTemplate, whose exec lines then run "$bin"). The expiry is compiled into the shim as an
// epoch; past it, or when the clock cannot be read, the shim runs the pinned binary with a
// one-line NOTICE. While the hotfix is live it exports DESK_HOTFIX_FALLBACK, the pinned path
// the binary's own self-check (layer 2) falls back to.
const hotfixShimPrelude = `# hotfix overlay (layer 1): __HOTFIX_TAG__ over pin __PIN_TAG__, expires __HOTFIX_EXPIRES__.
hotfix_bin="__HOTFIX_BIN__"
pinned_bin="__PINNED_BIN__"
bin="$hotfix_bin"
now="$(date +%s 2>/dev/null || true)"
if [[ ! "$now" =~ ^[0-9]+$ ]] || (( now >= __HOTFIX_EXPIRES_EPOCH__ )); then
  echo "cellctl NOTICE: hotfix __HOTFIX_TAG__ expired __HOTFIX_EXPIRES__; running pin __PIN_TAG__" >&2
  bin="$pinned_bin"
  unset DESK_HOTFIX_FALLBACK
else
  export DESK_HOTFIX_FALLBACK="$pinned_bin"
fi
`

// hotfixOwner and hotfixClock are the owner check and clock shim selection uses. Production
// keeps the real root-owner check and wall clock; only _test.go files, or a build carrying the
// test-only hotfixseam tag, reassign them.
var (
	hotfixOwner = deskkit.ActiveHotfixOwner
	hotfixClock = time.Now
)

// cellHotfixPin is the pin of the cell's repo checkout that tool's hotfix is checked against:
// statusgen's own pin line for statusgen, the desk-tools line for every other tool.
func (c *Cell) cellHotfixPin(tool string) string {
	tag, _ := deskkit.HotfixToolPin(c.Repo, tool, runtime.GOOS+"-"+runtime.GOARCH)
	return tag
}

// hotfixShimChoice decides one tool's shim target and prints the NOTICE for a retired hotfix.
func (c *Cell) hotfixShimChoice(tool, pinnedDir string, stderr io.Writer) deskkit.HotfixShimChoice {
	ch := deskkit.ChooseHotfixShim(deskkit.HotfixOverlayDir(), pinnedDir, tool, c.cellHotfixPin(tool), hotfixClock(), hotfixOwner())
	if ch.Notice != "" {
		fmt.Fprintln(stderr, "cellctl NOTICE: "+ch.Notice)
	}
	return ch
}

// hotfixShimBody is a hotfix tool's shim: the layer-1 prelude, then the ordinary shim body
// exec'ing "$bin".
func hotfixShimBody(c *Cell, ghWrapDir string, ch deskkit.HotfixShimChoice) string {
	expires, _ := time.Parse(time.RFC3339, ch.Entry.Expires)
	prelude := strings.NewReplacer(
		"__HOTFIX_TAG__", ch.Entry.Tag(),
		"__PIN_TAG__", ch.Entry.BasePin,
		"__HOTFIX_EXPIRES__", expires.UTC().Format(time.RFC3339),
		"__HOTFIX_EXPIRES_EPOCH__", strconv.FormatInt(expires.Unix(), 10),
		"__HOTFIX_BIN__", ch.Bin,
		"__PINNED_BIN__", ch.Pinned,
	).Replace(hotfixShimPrelude)
	body := strings.NewReplacer(
		"__CELL__", c.Name,
		"__CELL_HOME__", c.Home,
		"__GH_WRAP__", ghWrapDir,
		`"__BIN__"`, `"$bin"`,
	).Replace(c.shimTemplateFor())
	nl := strings.IndexByte(body, '\n')
	return body[:nl+1] + prelude + body[nl+1:]
}

// shimBody is the ordinary shim for one desk verb, exec'ing bin.
func shimBody(c *Cell, ghWrapDir, bin string) string {
	if c.Kind == "peer" {
		return deskkit.RenderCellctlPeerShim(c.Name, c.Home, bin)
	}
	return deskkit.RenderCellctlShim(c.Name, c.Home, ghWrapDir, bin)
}

// shimTemplateFor is the shim template for this cell's kind: a peer cell's shim never reads the
// operator's gh login (#5877); every other kind keeps the house template.
func (c *Cell) shimTemplateFor() string {
	if c.Kind == "peer" {
		return deskkit.CellctlPeerShimTemplate
	}
	return shimTemplate
}

// writeShim puts a wrapper there as a file of its own. A link in its place goes; what it leads to stays.
func writeShim(path, body string) error {
	if isSymlink(path) {
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return writeFileAtomic(path, []byte(body), 0o755)
}

// genShims writes one wrapper per installed desk verb into <cell>/shim, the cell's `gh` wrapper
// into <cell>/shim-gh, plus a symlink per entry of <cell>/bin except the cell's own deskd/deskcli
// (leavesOut). Substitution is by plain replacement, never sed: a bin path or CELL name containing
// `&` or a regex metacharacter would otherwise corrupt it.
func (c *Cell) genShims() {
	shimDir := filepath.Join(c.Dir, "shim")
	ghWrapDir := filepath.Join(c.Dir, "shim-gh")
	for _, d := range []string{shimDir, ghWrapDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			die("desk: cannot create %s: %v", d, err)
		}
	}
	// The CLI wrappers this cell writes, keyed by the file name each is installed under — one
	// today, the forge CLI the ambient credential is resolved for.
	for name, tmpl := range map[string]string{"gh": ghWrapTemplate} {
		wrap := strings.NewReplacer("__CELL__", c.Name, "__GH_WRAP__", ghWrapDir).Replace(tmpl)
		if werr := writeShim(filepath.Join(ghWrapDir, name), wrap); werr != nil {
			die("desk: cannot write the %s wrapper: %v", name, werr)
		}
	}
	bin := deskToolsBin(c.Env)
	entries, err := os.ReadDir(bin)
	if err == nil {
		for _, en := range entries {
			p := filepath.Join(bin, en.Name())
			st, serr := os.Stat(p)
			if serr != nil || st.IsDir() || st.Mode()&0o111 == 0 {
				continue
			}
			body := shimBody(c, ghWrapDir, p)
			if ch := c.hotfixShimChoice(en.Name(), bin, os.Stderr); ch.Hotfix {
				body = hotfixShimBody(c, ghWrapDir, ch)
			}
			if werr := writeShim(filepath.Join(shimDir, en.Name()), body); werr != nil {
				die("desk: cannot write shim %s: %v", en.Name(), werr)
			}
		}
	}
	if c.Kind == "scrubbed" && runtime.GOOS == "darwin" {
		// /usr/bin/git invokes xcrun, whose cache is outside the cell.
		// Link the direct driver inside the existing read-only shim path.
		if _, err := exec.LookPath(darwinGitDriver); err != nil {
			die("scrubbed launch needs the Command Line Tools Git driver: %v", err)
		}
		link := filepath.Join(shimDir, "git")
		if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
			die("cannot replace cell Git shim: %v", err)
		}
		if err := os.Symlink(darwinGitDriver, link); err != nil {
			die("cannot install cell Git shim: %v", err)
		}
	}
	cellBin := filepath.Join(c.Dir, "bin")
	var left []string
	if es, berr := os.ReadDir(cellBin); berr == nil {
		for _, en := range es {
			if c.leavesOut(en.Name()) {
				left = append(left, en.Name())
				continue
			}
			target := filepath.Join(cellBin, en.Name())
			link := filepath.Join(shimDir, en.Name())
			_ = os.Remove(link)
			_ = os.Symlink(target, link)
		}
	}
	if len(left) > 0 {
		_, _ = fmt.Fprintf(os.Stderr, "cellctl NOTICE: not linked into the desk shims: %s from %s (the cell's own programs, not desk tools)\n", strings.Join(left, ", "), cellBin)
	}
	for _, link := range c.oldOwnLinks() {
		_, _ = fmt.Fprintf(os.Stderr, "cellctl NOTICE: deskboot refuses the earlier launch's link %s unless it leads to a pinned desk tool; remove it once with: rm %s\n", link, bashQuote(link))
	}
}

// ownPrograms are the programs docs/cellctl.md has the operator put in <cell>/bin. Neither is a
// desk tool: cellctl runs deskd by its path, and deskboot refuses a shim directory that holds one.
var ownPrograms = []string{"deskd", "deskcli"}

// leavesOut reports whether a launch keeps <cell>/bin/<name> out of <cell>/shim. A scrubbed cell's
// bin is linked whole, as its window's shims are not checked by deskboot.
func (c *Cell) leavesOut(name string) bool {
	return c.Kind != "scrubbed" && slices.Contains(ownPrograms, name)
}

// oldOwnLinks are the links to ownPrograms that an earlier launch left in <cell>/shim.
// deskboot refuses them unless they lead to a pinned tool, and skips one whose target is not
// executable, which is left out here. cellctl names them and removes none.
func (c *Cell) oldOwnLinks() (links []string) {
	for _, name := range ownPrograms {
		link := filepath.Join(c.Dir, "shim", name)
		if !c.leavesOut(name) || !isSymlink(link) {
			continue
		}
		if _, err := os.Stat(link); err != nil || isExecFile(link) {
			links = append(links, link)
		}
	}
	return links
}

// ensureCodexResidentRules keeps the resident-rules block in the WORKTREE's AGENTS.md current
// at boot. codex has no Claude-style SessionStart hook to carry the resident operating rules, so
// on that arm they travel in AGENTS.md instead. The fragment comes from the Assay plugin bundle
// installed in the session's Codex home, never from the cell's repository. A block whose version
// stamp is older than the fragment's is replaced; a current one is left as it is.
func (c *Cell) ensureCodexResidentRules(wt string) {
	target := filepath.Join(wt, "AGENTS.md")
	home, err := c.codexLaunchHome()
	if err != nil {
		fmt.Fprintf(os.Stderr, "NOTICE: no Codex home to find the Assay plugin in (%v) — %s not updated\n", err, target)
		return
	}
	frag := codexResidentFragment(home)
	fragBody, err := os.ReadFile(frag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "NOTICE: no resident-rules fragment in the installed Assay plugin at %s — %s not updated\n", frag, target)
		return
	}
	cur, rerr := os.ReadFile(target)
	if rerr != nil && !os.IsNotExist(rerr) {
		fmt.Fprintf(os.Stderr, "NOTICE: could not read %s: %v\n", target, rerr)
		return
	}
	out, action, merr := mergeResidentRules(cur, fragBody)
	if merr != nil {
		fmt.Fprintf(os.Stderr, "NOTICE: %s not updated from %s: %v\n", target, frag, merr)
		return
	}
	if action == "" {
		return
	}
	if werr := os.WriteFile(target, out, 0o644); werr != nil {
		fmt.Fprintf(os.Stderr, "NOTICE: could not write the resident-rules block to %s: %v\n", target, werr)
		return
	}
	fmt.Printf("[codex] resident-rules block %s in %s (from %s)\n", action, target, frag)
}

// pluginEnabled reports whether the assay@assay plugin is enabled for the checkout, as
// `claude plugin list` reports it. Run from CELL_REPO because a project-scoped enable is keyed
// to the project path.
func (c *Cell) pluginEnabled(cfg string) bool {
	if _, err := exec.LookPath("claude"); err != nil {
		return false
	}
	cmd := exec.Command("claude", "plugin", "list", "--json")
	cmd.Dir = c.Repo
	cmd.Env = append(os.Environ(), "CLAUDE_CONFIG_DIR="+cfg)
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return pluginListHasAssay(out)
}
