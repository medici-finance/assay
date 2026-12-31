package main

// looseconfig.go: what may be configured in a worktree before a removing arm starts git there.
//
// THE DEFECT. `git status` hashes a file whose times changed through the clean filter its
// configuration names, and `config.worktree` is written by whoever worked in the tree. The
// loose-file check started that status in every tree it judged, so a sweep, a dry run
// included, ran a program chosen by the tree it was only meant to look at.
//
// THE RULE. targetGit, the one launch behind those reads, asks worktreeConfigHold first, so
// the check before the delete is ordered as the first one is. Git is not started in a tree
// whose config.worktree sets any key but the ones listed here: a list of the keys known to
// name a program could never be complete. Programs named by the repository's shared
// configuration, the user's or the system's are the desk's own and are not judged.
//
// Review retirement asks the stricter reviewConfigHold: it also requires the transport to be
// exactly what deskwt wrote. That is not needed here, and would keep an ordinary home whose
// origin moved since: the reads made here reach no remote (targetGit allows no protocol), so a
// remote's address or its credential helper is never used.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/reviewhome"
)

// inertConfigKeys are further keys git, deskwt or a harness writes per worktree and a local
// status or index read runs nothing for: identity, sparse checkout, the switch that turns
// this file on, a path git does not interpret, and three settings targetGit overrides.
var inertConfigKeys = map[string]bool{
	"author.name": true, "author.email": true, "committer.name": true, "committer.email": true,
	"core.sparsecheckout": true, "core.sparsecheckoutcone": true, "index.sparse": true,
	"extensions.worktreeconfig": true, "codex.localenvironmentconfigpath": true,
	"core.worktree": true, "core.bare": true, "status.showuntrackedfiles": true,
}

// inertConfigKey reports whether a config.worktree key cannot make a local status or index
// read run a program. name is git's spelling; section and key names ignore case.
func inertConfigKey(name string) bool {
	if reviewhome.DataOnlyWorktreeKey(name) {
		return true
	}
	n := strings.ToLower(name)
	if inertConfigKeys[n] {
		return true
	}
	section, _, _ := strings.Cut(n, ".")
	switch key := n[strings.LastIndexByte(n, '.')+1:]; section {
	case "remote":
		return key == "url" || key == "pushurl" || key == "fetch"
	case "credential":
		return key == "helper" || key == "username"
	}
	return false
}

// configHoldError is a tree git was not started in. It is a hold, not a failed read.
type configHoldError struct{ why string }

func (e configHoldError) Error() string { return e.why }

// worktreeConfigHold returns the reason git must not be started in the worktree whose admin
// directory is admin, or nil.
func worktreeConfigHold(rt, admin string) error {
	path := filepath.Join(admin, "config.worktree")
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	// `git config --file` reads this one file, runs nothing and follows no include.
	out, err := reviewInventory(rt, "config", "--file", path, "--null", "--name-only", "--list")
	if err != nil {
		return err
	}
	if out != "" && !strings.HasSuffix(out, "\x00") {
		return errors.New("the list of its config.worktree settings is cut short")
	}
	for name := range strings.SplitSeq(out, "\x00") {
		if name != "" && !inertConfigKey(name) {
			return configHoldError{"its own configuration (config.worktree) sets " + strconv.Quote(name) +
				", which is not on the list of settings known to be harmless: git could run a program for it. " +
				"Its files were not checked. If the setting can go, run `git config --worktree --unset-all " + deskkit.ShellQuote(name) + "` in the worktree"}
		}
	}
	return nil
}

// linkedAdminDir is the admin directory rt's .git file names, required to be an entry of the
// registry of common. A .git file that points at another repository would lend that
// repository's configuration to every read.
func linkedAdminDir(common, rt string) (string, error) {
	admin, err := gitcore.GitDir(rt)
	if err != nil {
		return "", err
	}
	if resolvePath(filepath.Dir(admin)) != filepath.Join(common, "worktrees") {
		return "", errors.New("its .git file does not name an entry of this repository's worktree registry")
	}
	shared, err := gitcore.CommonDir(rt)
	if err != nil {
		return "", err
	}
	if resolvePath(shared) != common {
		return "", errors.New("its admin directory belongs to another repository")
	}
	back, err := os.ReadFile(filepath.Join(admin, "gitdir"))
	if err != nil {
		return "", err
	}
	pointer := strings.TrimSpace(string(back))
	if !filepath.IsAbs(pointer) {
		pointer = filepath.Join(admin, pointer)
	}
	if resolvePath(filepath.Dir(pointer)) != rt {
		return "", errors.New("the registry entry its .git file names belongs to another path")
	}
	return admin, nil
}
