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

// worktreeConfigHold returns the reason git must not be started in the worktree of common whose
// admin directory is admin, or nil. It reads the config.worktree git will read: targetGit
// gives git the same admin directory.
func worktreeConfigHold(common, admin string) error {
	path := filepath.Join(admin, "config.worktree")
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	// `git config --file` reads this one file, runs nothing and follows no include. It is
	// started in the repository's own directory, never in the tree that is being judged.
	out, err := reviewInventory(common, "config", "--file", path, "--null", "--name-only", "--list")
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

// linkedAdminDir returns the admin directory of the worktree rt: a real directory directly in
// common/worktrees, where common is the repository's own common Git directory, already
// resolved. It is an error when rt's .git file, or that directory's commondir or gitdir file,
// leads anywhere else.
//
// Git resolves those files itself, by rules of its own: it strips only line ends, and follows
// `link/..` as the disk does. A second resolution here that differed in anything would approve
// one repository and let git read another. So each path is handed to the operating system as
// it is written, and compared by file identity; and targetGit then gives git the two
// directories checked here, so that git reads none of these files.
func linkedAdminDir(common, rt string) (string, error) {
	dotGit := filepath.Join(rt, ".git")
	link, err := readLink(dotGit)
	if err != nil {
		return "", err
	}
	link, ok := strings.CutPrefix(link, "gitdir: ")
	if !ok {
		return "", errors.New("its .git file is not a link to an admin directory")
	}
	registry := filepath.Join(common, "worktrees")
	admin := filepath.Join(registry, filepath.Base(link))
	for _, dir := range []string{registry, admin} {
		if fi, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
			return "", errors.New("its .git file names another repository, or an entry this one does not have")
		} else if err != nil {
			return "", err
		} else if !fi.IsDir() {
			return "", errors.New("the repository's worktree registry holds no directory of its own for it")
		}
	}
	if filepath.Dir(admin) != registry {
		return "", errors.New("its .git file names no single entry of the worktree registry")
	}
	if !samePlace(rt, link, admin) {
		return "", errors.New("its .git file names another repository")
	}
	shared, err := readLink(filepath.Join(admin, "commondir"))
	if err != nil {
		return "", err
	}
	if !samePlace(admin, shared, common) {
		return "", errors.New("its admin directory names another repository")
	}
	back, err := readLink(filepath.Join(admin, "gitdir"))
	if err != nil {
		return "", err
	}
	if !samePlace(admin, back, dotGit) {
		return "", errors.New("the registry entry its .git file names belongs to another path")
	}
	// The gates before the file check read the tree through gitcore, which cleans a path and
	// trims white space first. A link it reads otherwise would have the commits judged in one
	// repository and the files in another.
	for _, reading := range []struct {
		resolve func(string) (string, error)
		want    string
	}{{gitcore.GitDir, admin}, {gitcore.CommonDir, common}} {
		if got, err := reading.resolve(rt); err != nil {
			return "", err
		} else if !samePlace(rt, got, reading.want) {
			return "", errors.New("its links can be read as naming another repository")
		}
	}
	return admin, nil
}

// readLink returns the path one of git's link files holds, without the line ends git strips
// and with nothing else changed. The file must be a regular one. Git reads up to a NUL byte,
// so one that holds any is refused.
func readLink(file string) (string, error) {
	fi, err := os.Lstat(file)
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() {
		return "", errors.New(filepath.Base(file) + " is not a regular file")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	text := strings.TrimRight(string(raw), "\r\n")
	if text == "" || strings.ContainsRune(text, 0) {
		return "", errors.New(filepath.Base(file) + " does not hold one path")
	}
	return text, nil
}

// samePlace reports whether written, a path as git's link file in dir has it, and want are one
// file or directory. The path is not cleaned: `link/..` is the parent of what link leads to.
func samePlace(dir, written, want string) bool {
	if !filepath.IsAbs(written) {
		written = dir + string(filepath.Separator) + written
	}
	a, err := os.Stat(written)
	if err != nil {
		return false
	}
	b, err := os.Lstat(want)
	return err == nil && os.SameFile(a, b)
}

// startedInsideHold is the one more question asked when a command is started inside the tree
// it is to delete. The repository is then known only through that tree's own links, so a tree
// redirected into another repository is an ordinary worktree of it, and that repository's
// configuration is no longer certain to be the desk's own. A filter is the one program its
// configuration can name that targetGit does not turn off, so a repository that names one
// holds, and the command has to be started somewhere else. nil means go on.
func startedInsideHold(guard *pathGuard, dir, rt string) error {
	start := resolvePath(dir)
	if start != rt && !strings.HasPrefix(start, rt+string(filepath.Separator)) {
		return nil
	}
	admin, err := linkedAdminDir(guard.commonDir, rt)
	if err != nil {
		return deskkit.Unverifiable("cannot confirm the links of "+rt, err)
	}
	// Includes are followed, as git follows them when it looks for the filter.
	out, _, err := targetGit(guard.commonDir, admin, rt, "config", "--local", "--includes", "--null", "--name-only", "--list")
	if hold := (configHoldError{}); errors.As(err, &hold) {
		return deskkit.Refused("refused: " + rt + " was not removed: " + hold.why)
	}
	if err != nil {
		return deskkit.Unverifiable("cannot read the configuration of the repository "+guard.commonDir, err)
	}
	for name := range strings.SplitSeq(out, "\x00") {
		if strings.HasPrefix(strings.ToLower(name), "filter.") {
			return deskkit.Refused("refused: this was started inside " + rt + ", and the configuration of its repository (" +
				guard.commonDir + ") sets " + strconv.Quote(name) + ", which git would run. " +
				"From inside, only the tree's own links say which repository that is. Start it from the main checkout instead")
		}
	}
	return nil
}
