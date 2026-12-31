package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/gitcore"
)

// identconfig.go — a new worktree's identity, written as one file.
//
// `git config` sets or removes one key per process, and a new worktree needed six of them. A
// worktree that has no config of its own yet needs no edit at all, only the file.

// worktreeConfigFile is where git keeps target's own config, or "" when its git dir cannot be told.
func worktreeConfigFile(target string) string {
	dir, err := gitcore.GitDir(target)
	if err != nil || !filepath.IsAbs(dir) {
		return ""
	}
	return filepath.Join(dir, "config.worktree")
}

// createWorktreeIdent writes target's config with just this identity and reports whether it did.
// It never touches a config that is there: `git worktree add` copies the one of the worktree it is
// run in, and a reused worktree has its own. false changes nothing, and the caller sets key by key.
func createWorktreeIdent(target, name, email string) bool {
	path := worktreeConfigFile(target)
	if path == "" {
		return false
	}
	for _, v := range []string{name, email} {
		if strings.ContainsFunc(v, func(r rune) bool { return r < ' ' || r == 0x7f }) {
			return false
		}
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return false
	}
	// git's own protocol for a config write: the lock file is made exclusively, filled, and
	// renamed into place.
	lock := path + ".lock"
	f, err := os.OpenFile(lock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return false
	}
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace
	_, err = f.WriteString("[user]\n\tname = \"" + quote(name) + "\"\n\temail = \"" + quote(email) + "\"\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		if _, serr := os.Lstat(path); !os.IsNotExist(serr) {
			err = os.ErrExist // written before the lock was ours
		}
	}
	if err == nil {
		err = os.Rename(lock, path)
	}
	if err != nil {
		_ = os.Remove(lock)
	}
	return err == nil
}
