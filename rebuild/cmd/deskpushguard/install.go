package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const unixShim = `#!/bin/sh
# Desk push guard -- git pre-push hook shim.
# Committed by ` + "`deskpushguard hook-install`" + ` into .githooks/pre-push (core.hooksPath);
# covers all worktrees. Resolves the deskpushguard binary from PATH at run time -- no
# absolute install-location literal is baked into this shim, so it works regardless of
# where deskpushguard was installed.
set -e
exec "$(command -v deskpushguard)" "$@"
`

const windowsShim = `@echo off
rem Desk push guard -- git pre-push hook shim (Windows .cmd pair for pre-push).
rem Written by deskpushguard hook-install; resolves deskpushguard.exe from PATH.
deskpushguard.exe %*
`

// anchoredShim is what an older installer wrote. It still works on unix, so it is kept there.
const anchoredShim = `#!/bin/sh
# Desk push guard — git pre-push hook shim.
# Committed into .githooks/pre-push (F-13 core.hooksPath); covers all worktrees.
# ` + "`make desk-install`" + ` refreshes it on each install run.
set -e
exec /opt/desk-tools/bin/deskpushguard "$@"
`

func installSay(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "deskpushguard hook-install: "+format+"\n", a...)
}

func hookInstall(args []string) error {
	dir, force := ".githooks", false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--dir":
			if i++; i >= len(args) {
				installSay("--dir requires a path argument")
				return kit.Exit(kit.ExitRefused)
			}
			dir = args[i]
		case "--force":
			force = true
		case "-h", "--help":
			fmt.Fprintln(os.Stderr, "usage: deskpushguard hook-install [--dir <githooks-dir>] [--force]")
			return nil
		default:
			installSay("unknown argument %q", args[i])
			return kit.Exit(kit.ExitRefused)
		}
	}
	return writeShims(dir, force)
}

type shim struct {
	path, content string
	mode          os.FileMode
}

func writeShims(dir string, force bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return installFail("cannot create %s: %w", dir, err)
	}
	hook := filepath.Join(dir, "pre-push")
	shims := []shim{{hook, unixShim, 0o755}}
	if runtime.GOOS == "windows" {
		shims = append(shims, shim{hook + ".cmd", windowsShim, 0o644})
	}
	var pending []shim
	kept := false
	for _, s := range shims {
		raw, err := os.ReadFile(s.path)
		have := strings.ReplaceAll(string(raw), "\r\n", "\n")
		first, _, _ := strings.Cut(string(raw), "\n")
		anchored := s.path == hook && have == anchoredShim
		switch {
		case err != nil && !os.IsNotExist(err):
			return installFail("cannot read %s: %w", s.path, err)
		case err == nil && have == s.content:
		case err != nil || force || anchored && runtime.GOOS == "windows":
			pending = append(pending, s)
		case anchored:
			kept = true
		default:
			return installFail("refusing to clobber unrecognised hook %s (%q) -- pass --force to overwrite", s.path, first)
		}
	}
	for _, s := range pending {
		if err := os.WriteFile(s.path, []byte(s.content), s.mode); err != nil {
			return installFail("cannot write %s: %w", s.path, err)
		}
		if err := os.Chmod(s.path, s.mode); err != nil {
			return installFail("cannot set mode on %s: %w", s.path, err)
		}
		installSay("wrote %s", s.path)
	}
	if kept {
		installSay("kept %s: it runs the guard by its absolute install path; pass --force to replace it with the PATH-resolving shim", hook)
	}
	if len(pending) == 0 {
		installSay("%s already carries the deskpushguard hook(s) (idempotent skip)", dir)
	}
	return nil
}

func installFail(format string, a ...any) error {
	return &kit.DeskError{Code: kit.ExitRefused, Msg: fmt.Errorf("hook-install: "+format, a...).Error()}
}
