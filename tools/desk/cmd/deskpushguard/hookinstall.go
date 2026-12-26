// hookinstall.go implements `deskpushguard hook-install`: it writes the git pre-push hook that runs
// the installed guard.
//
// The hook names the guard by its full path in the install folder. It never looks the guard up on
// PATH, where any program could carry the name; when the file is not there the hook refuses the
// push and names it. The published hook (tools/desk/hooks/pre-push, anchoredUnixShim) does the
// same for the standard Unix folder, so it is recognised as ours and kept.
//
// Git looks for a hook separately in every linked worktree. So the installer asks git, for each of
// them, which file it would run. Where git reads the hooks folder that all worktrees share, the
// hook is written there. Where a worktree still has no guard, the installer says so and refuses,
// instead of leaving the guard off without a word.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitexec"
)

// unixShim is the sh hook. It is written on every platform: Git for Windows runs it with its own sh.
func unixShim(guard string) string {
	return `#!/bin/sh
# Desk push guard -- git pre-push hook, written by ` + "`deskpushguard hook-install`" + `.
# Runs the installed guard by its full path, and refuses the push when it is not there.
guard='` + strings.ReplaceAll(guard, "'", `'\''`) + `'
if [ ! -x "$guard" ]; then
	echo "pre-push refused: the push guard $guard is missing. Install the desk tools, then run hook-install of that deskpushguard." >&2
	exit 1
fi
exec "$guard" "$@"
`
}

// windowsCmdShim is the .cmd pair, for a git that starts hooks through cmd.exe.
func windowsCmdShim(guard string) string {
	guard = strings.ReplaceAll(guard, "%", "%%")
	return `@echo off
rem Desk push guard -- git pre-push hook, written by deskpushguard hook-install.
if not exist "` + guard + `" (
	echo pre-push refused: the push guard "` + guard + `" is missing. Install the desk tools again. 1>&2
	exit /b 1
)
"` + guard + `" %*
`
}

// pathShims are the hooks this installer wrote before it named the guard by its path. They looked
// it up on PATH, so they are replaced without --force.
var pathShims = []string{`#!/bin/sh
# Desk push guard -- git pre-push hook shim.
# Committed by ` + "`deskpushguard hook-install`" + ` into .githooks/pre-push (core.hooksPath);
# covers all worktrees. Resolves the deskpushguard binary from PATH at run time -- no
# absolute install-location literal is baked into this shim, so it works regardless of
# where deskpushguard was installed.
set -e
exec "$(command -v deskpushguard)" "$@"
`, `@echo off
rem Desk push guard -- git pre-push hook shim (Windows .cmd pair for pre-push).
rem Written by deskpushguard hook-install; resolves deskpushguard.exe from PATH.
deskpushguard.exe %*
`}

// anchoredUnixShim is the exact formerly shipped hook (still the published static
// asset tools/desk/hooks/pre-push), not a tool-name ownership heuristic. Only
// line-ending conversion is accepted; local edits remain foreign.
const anchoredUnixShim = `#!/bin/sh
# Desk push guard — git pre-push hook shim.
# Committed into .githooks/pre-push (F-13 core.hooksPath); covers all worktrees.
# ` + "`make desk-install`" + ` refreshes it on each install run.
set -e
exec /opt/desk-tools/bin/deskpushguard "$@"
`

// writeHooks writes the hook that runs guard into dir: "pre-push", and on a windows target also
// "pre-push.cmd". targetOS is a parameter so that both halves can be tested on any host.
//
// Without force, a hook that this installer did not write is left alone and reported as an error.
func writeHooks(dir, targetOS, guard string, force bool) (installed []string, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("hook-install: cannot create %s: %w", dir, err)
	}

	type shim struct {
		path, content string
		mode          os.FileMode
	}
	shims := []shim{{filepath.Join(dir, "pre-push"), unixShim(guard), 0o755}}
	if targetOS == "windows" {
		// sh reads forward slashes; cmd.exe wants its own.
		shims[0].content = unixShim(strings.ReplaceAll(guard, `\`, "/"))
		shims = append(shims, shim{filepath.Join(dir, "pre-push.cmd"), windowsCmdShim(guard), 0o644})
	}
	// Check the whole pair before changing either half. A foreign Windows
	// partner must not leave a newly installed or migrated Unix half behind.
	var pending []shim
	for _, sh := range shims {
		write, err := shimNeedsWrite(sh.path, sh.content, targetOS, force)
		if err != nil {
			return nil, err
		}
		if write {
			pending = append(pending, sh)
		}
	}
	for _, sh := range pending {
		if err := os.WriteFile(sh.path, []byte(sh.content), sh.mode); err != nil {
			return installed, fmt.Errorf("hook-install: cannot write %s: %w", sh.path, err)
		}
		if err := os.Chmod(sh.path, sh.mode); err != nil {
			return installed, fmt.Errorf("hook-install: cannot set mode on %s: %w", sh.path, err)
		}
		installed = append(installed, sh.path)
	}

	return installed, nil
}

// guardForHook is the installed guard that a hook in repo should run: the one in this program's own
// folder, or, when this program is a build inside the repository (any branch could replace that
// file), the one in the standard install folder.
func guardForHook(ownFolder string, repo *hookRepo, targetOS string) (string, error) {
	if repo != nil {
		if own, err := openHookRepo(ownFolder); err == nil && own.common == repo.common {
			ownFolder = deskkit.DefaultDeskToolsBin
			if targetOS == "windows" {
				ownFolder = filepath.Join(os.Getenv("LOCALAPPDATA"), "Assay", "bin")
			}
		}
	}
	return deskkit.ProgramIn(ownFolder, "deskpushguard", targetOS)
}

// hookRepo is a repository with the folders of all its worktrees.
type hookRepo struct {
	common string   // the folder that all worktrees share
	trees  []string // every worktree that exists
}

func openHookRepo(dir string) (*hookRepo, error) {
	common, err := gitexec.Run("deskpushguard", dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	r := &hookRepo{common: canonical(common)}
	add := func(tree string) {
		tree = canonical(tree)
		if _, err := os.Stat(tree); err == nil && !slices.Contains(r.trees, tree) {
			r.trees = append(r.trees, tree)
		}
	}
	if top, err := gitexec.Run("deskpushguard", dir, "rev-parse", "--show-toplevel"); err == nil {
		add(top)
	}
	if filepath.Base(common) == ".git" {
		add(filepath.Dir(common))
	}
	links, err := filepath.Glob(filepath.Join(common, "worktrees", "*", "gitdir"))
	if err != nil {
		return nil, err
	}
	for _, l := range links {
		b, err := os.ReadFile(l)
		if err != nil {
			return nil, err
		}
		at := strings.TrimSpace(string(b))
		if !filepath.IsAbs(at) {
			at = filepath.Join(filepath.Dir(l), at)
		}
		add(filepath.Dir(at))
	}
	return r, nil
}

func canonical(p string) string {
	if q, err := filepath.EvalSymlinks(p); err == nil {
		return q
	}
	return filepath.Clean(p)
}

// cover makes sure that a push from every worktree meets the guard. It writes the shared hooks
// folder where git reads that one, and returns a line for every worktree that is left without one.
func (r *hookRepo) cover(targetOS, guard string, force bool) (installed, open []string, err error) {
	for _, tree := range r.trees {
		hook, err := gitexec.Run("deskpushguard", tree, "rev-parse", "--path-format=absolute", "--git-path", "hooks/pre-push")
		if err != nil {
			return installed, open, err
		}
		if canonical(filepath.Dir(hook)) == filepath.Join(r.common, "hooks") {
			wrote, err := writeHooks(filepath.Dir(hook), targetOS, guard, force)
			installed = append(installed, wrote...)
			if err != nil {
				return installed, open, err
			}
			continue
		}
		b, err := os.ReadFile(hook)
		text := strings.ReplaceAll(string(b), "\r\n", "\n")
		fi, serr := os.Stat(hook)
		idle := serr == nil && targetOS != "windows" && fi.Mode().Perm()&0o111 == 0 // git skips it
		if err != nil || idle || text != unixShim(guard) && text != unixShim(strings.ReplaceAll(guard, `\`, "/")) && text != anchoredUnixShim {
			open = append(open, fmt.Sprintf("%s: git looks for %s, and the guard is not there", tree, hook))
		}
	}
	return installed, open, nil
}

// runHookInstall parses `hook-install [--dir <githooks-dir>] [--force]` and writes the hooks for the
// host it runs on.
func runHookInstall(args []string, stderr io.Writer) int {
	dir := ".githooks"
	force := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--dir":
			i++
			if i >= len(args) {
				fmt.Fprintln(stderr, "deskpushguard hook-install: --dir requires a path argument")
				return deskkit.ExitRefused
			}
			dir = args[i]
		case "--force":
			force = true
		case "-h", "--help":
			fmt.Fprintln(stderr, "usage: deskpushguard hook-install [--dir <githooks-dir>] [--force]")
			return deskkit.ExitOK
		default:
			fmt.Fprintf(stderr, "deskpushguard hook-install: unknown argument %q\n", args[i])
			return deskkit.ExitRefused
		}
	}
	own, err := ownFolder()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "deskpushguard hook-install: %v\n", err)
		return deskkit.ExitUnverifiable
	}
	return installHooks(dir, own, runtime.GOOS, force, stderr)
}

// ownFolder is where this program is installed. A test replaces it.
var ownFolder = deskkit.OwnFolder

func installHooks(dir, own, targetOS string, force bool, stderr io.Writer) int {
	fail := func(err error) int {
		_, _ = fmt.Fprintf(stderr, "deskpushguard hook-install: refused: %s\n", strings.TrimPrefix(err.Error(), "hook-install: "))
		return deskkit.ExitRefused
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fail(err)
	}
	repo, err := openHookRepo(dir)
	if err != nil {
		return fail(fmt.Errorf("%s is not in a git repository that can be read, so nothing would run the hook: %w", dir, err))
	}
	guard, err := guardForHook(own, repo, targetOS)
	if err != nil {
		return fail(err)
	}
	installed, err := writeHooks(dir, targetOS, guard, force)
	var shared, open []string
	if err == nil {
		shared, open, err = repo.cover(targetOS, guard, force)
	}
	for _, p := range append(installed, shared...) {
		_, _ = fmt.Fprintf(stderr, "deskpushguard hook-install: wrote %s\n", p)
	}
	if err != nil {
		return fail(err)
	}
	if keepsAnchoredHook(dir, targetOS, force) {
		_, _ = fmt.Fprintf(stderr, "deskpushguard hook-install: kept %s: it runs the guard from %s; pass --force to replace it\n", filepath.Join(dir, "pre-push"), deskkit.DefaultDeskToolsBin)
	}
	if len(installed)+len(shared) == 0 {
		_, _ = fmt.Fprintf(stderr, "deskpushguard hook-install: %s already carries the deskpushguard hook(s) (idempotent skip)\n", dir)
	}
	if len(open) > 0 {
		abs, _ := filepath.Abs(dir)
		for _, o := range open {
			_, _ = fmt.Fprintf(stderr, "  %s\n", o)
		}
		return fail(fmt.Errorf("a push from the worktrees above does not meet the push guard. Commit %s and update them, or let all worktrees use this one folder: git config core.hooksPath %q",
			filepath.Join(dir, "pre-push"), abs))
	}
	return deskkit.ExitOK
}

// keepsAnchoredHook reports whether an install without --force on Unix left the published hook in
// place.
func keepsAnchoredHook(dir, targetOS string, force bool) bool {
	b, err := os.ReadFile(filepath.Join(dir, "pre-push"))
	return err == nil && !force && targetOS != "windows" &&
		strings.ReplaceAll(string(b), "\r\n", "\n") == anchoredUnixShim
}

// shimNeedsWrite tells our own hooks from others. The current hook and, on Unix, the published one
// stay; an older one of ours is replaced; any other hook is refused unless force is set.
func shimNeedsWrite(path, content, targetOS string, force bool) (bool, error) {
	existing, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("hook-install: cannot read %s: %w", path, err)
	}
	normalized := strings.ReplaceAll(string(existing), "\r\n", "\n")
	switch {
	case normalized == content:
		return false, nil
	case force || slices.Contains(pathShims, normalized):
		return true, nil
	case normalized == anchoredUnixShim && filepath.Base(path) == "pre-push":
		return targetOS == "windows", nil
	}
	firstLine := strings.SplitN(string(existing), "\n", 2)[0]
	return false, fmt.Errorf("hook-install: refusing to clobber unrecognised hook %s (%q) -- pass --force to overwrite", path, firstLine)
}
