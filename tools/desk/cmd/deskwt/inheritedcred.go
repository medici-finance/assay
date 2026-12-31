package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// inheritedcred.go: the credential settings of a role worktree's own config.
//
// `git worktree add` run inside a linked worktree COPIES that tree's config.worktree, so a new
// role worktree used to start with its parent's credential.<url>.* keys. One under another
// spelling of the role's host (https://<host>:443) survived the wiring: it kept answering for
// whichever role it was written, and review retirement held every checkout that carried it.
//
// ORDER IS MEANING. Git reads the helpers top to bottom, and an empty credential.helper throws
// away every one above it. A key set or unset where it happens to stand can therefore switch
// the role's login off. So the credential part of the file is always worked out as one list and
// written as one block, with the role's helper last, and the file is replaced in one step: a
// step that fails leaves the login the worktree had.

// credentialSetting is one credential.* entry of a config file, in file order.
type credentialSetting struct {
	key, value string
	bare       bool // a key written with no "=": git tells it from an empty value
}

var credentialReset = credentialSetting{key: "credential.helper"}

// readCredentialSettings lists file's credential.* entries. Includes are not followed.
func readCredentialSettings(dir, file string) ([]credentialSetting, error) {
	out, err := runGit(dir, "config", "--file", file, "-z", "--get-regexp", `^credential\.`)
	if err != nil {
		var de *deskkit.DeskError
		if errors.As(err, &de) && de.ExitStatus == 1 { // no such key
			return nil, nil
		}
		return nil, err
	}
	var all []credentialSetting
	for rec := range strings.SplitSeq(out, "\x00") {
		if rec != "" {
			key, value, hasValue := strings.Cut(rec, "\n")
			all = append(all, credentialSetting{key, value, !hasValue})
		}
	}
	return all, nil
}

// render writes s as a config entry under a header of its own, so it is read exactly where it
// is put whatever other sections of the same name the file has.
func (s credentialSetting) render() string {
	name := strings.TrimPrefix(s.key, "credential.")
	head := "[credential]\n"
	if i := strings.LastIndex(name, "."); i >= 0 {
		head = `[credential "` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name[:i]) + "\"]\n"
		name = name[i+1:]
	}
	if s.bare {
		return head + "\t" + name + "\n"
	}
	return head + "\t" + name + ` = "` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`, "\b", `\b`).Replace(s.value) + "\"\n"
}

// editCredentialSettings replaces the credential.* entries of target's own config with what
// change makes of them. It is git's own protocol for a config write: the lock file is made
// exclusively, filled with a copy, edited, read back, and renamed into place. Nothing else in
// the file changes, and any failure leaves the file as it was.
func editCredentialSettings(target string, change func([]credentialSetting) []credentialSetting) (err error) {
	defer func() {
		if err != nil {
			err = deskkit.Unverifiable("cannot rewrite the worktree-scoped credential settings at "+target, err)
		}
	}()
	gitDir, err := gitcore.GitDir(target)
	if err != nil {
		return err
	}
	path := filepath.Join(gitDir, "config.worktree")
	lock := path + ".lock"
	f, err := os.OpenFile(lock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	placed := false
	defer func() {
		if !placed {
			_ = os.Remove(lock)
		}
	}()
	text, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	} else if err == nil {
		var fi os.FileInfo
		if fi, err = os.Lstat(path); err == nil && !fi.Mode().IsRegular() {
			err = errors.New("config.worktree is not a regular file")
		}
		if err == nil {
			err = os.Chmod(lock, fi.Mode().Perm())
		}
	}
	if err == nil {
		_, err = f.Write(text)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	have, err := readCredentialSettings(target, lock)
	if err != nil {
		return err
	}
	want := change(have)
	if slices.Equal(have, want) {
		return nil
	}
	done := map[string]bool{}
	for _, s := range have {
		if !done[s.key] {
			done[s.key] = true
			if _, err := runGit(target, "config", "--file", lock, "--unset-all", s.key); err != nil {
				return err
			}
		}
	}
	if text, err = os.ReadFile(lock); err != nil {
		return err
	}
	if len(text) > 0 && text[len(text)-1] != '\n' {
		text = append(text, '\n')
	}
	for _, s := range want {
		text = append(text, s.render()...)
	}
	if err := os.WriteFile(lock, text, 0o666); err != nil {
		return err
	}
	if got, err := readCredentialSettings(target, lock); err != nil {
		return err
	} else if !slices.Equal(got, want) {
		return errors.New("the settings do not read back as written")
	}
	if err := os.Rename(lock, path); err != nil {
		return err
	}
	placed = true
	return nil
}

// resetHelperChain gives all one empty credential.helper and no other unscoped helper. The
// reset stands where the last one stood, or above everything when there was none, so every
// host-scoped helper that answered before still does.
func resetHelperChain(all []credentialSetting) []credentialSetting {
	at := 0
	for i, s := range all {
		if s == credentialReset {
			at = i
		}
	}
	unscoped := func(s credentialSetting) bool { return s.key == credentialReset.key }
	above, below := slices.Clone(all[:at]), slices.Clone(all[at:])
	return slices.Concat(slices.DeleteFunc(above, unscoped), []credentialSetting{credentialReset}, slices.DeleteFunc(below, unscoped))
}

// resetInheritedHelpers makes the inherited unscoped helper chain answer nothing in target.
func resetInheritedHelpers(target string) error {
	return editCredentialSettings(target, resetHelperChain)
}

// setRoleHelper makes helper the one credential setting target's own config has for host, and
// puts it last. Settings the worktree has for other hosts stay.
func setRoleHelper(target, host, helper string) error {
	return editCredentialSettings(target, func(all []credentialSetting) []credentialSetting {
		all = slices.DeleteFunc(resetHelperChain(all), func(s credentialSetting) bool { return namesHost(s.key, host) })
		return append(all, credentialSetting{key: roleHelperKey(host), value: helper})
	})
}

// namesHost reports whether key is a credential setting for the https service of host as a
// whole, however it is spelled: with or without the scheme, the default port or a final slash.
// A key for one path or one user of the host is narrower than that, and is not one.
func namesHost(key, host string) bool {
	sub := strings.TrimPrefix(key, "credential.")
	i := strings.LastIndex(sub, ".")
	if i < 0 {
		return false
	}
	sub = strings.ToLower(sub[:i])
	sub = strings.TrimSuffix(strings.TrimPrefix(sub, "https://"), "/")
	return strings.TrimSuffix(sub, ":443") == strings.ToLower(host)
}

// dropCopiedCredentials empties the credential part of a worktree deskwt has just created:
// whatever is there was copied from the worktree it was cut from.
func dropCopiedCredentials(target string) error {
	return editCredentialSettings(target, func([]credentialSetting) []credentialSetting { return nil })
}
