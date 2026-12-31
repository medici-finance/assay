package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/medici-finance/assay/gitcore"
)

// patchidentity.go — what a kept patch-id depends on besides its commit.
//
// A commit's diff is text that git shapes by its settings and by the attributes in force in the
// checkout: `-diff` turns a file's change into one line, a textconv driver rewrites it. An answer
// kept under other settings would hold a branch that the same sweep, asked afresh, collects.

// patchConfigKeys are the settings that can change the text of a diff, and so a patch-id.
var patchConfigKeys = []string{"diff.", "log.", "core.", "attr."}

// patchEnv are the variables that can.
var patchEnv = []string{"GIT_ATTR_SOURCE", "GIT_ATTR_NOSYSTEM", "GIT_DIFF_OPTS", "GIT_NO_REPLACE_OBJECTS", "GIT_REPLACE_REF_BASE", "GIT_GRAFT_FILE", "GIT_SHALLOW_FILE"}

// sweepNow is the clock behind the store's week.
var sweepNow = time.Now

// patchIdentity lists everything that shapes a diff in the checkout at dir. An error means it
// cannot be told in full, and then nothing may be kept.
func patchIdentity(commonDir, dir string) ([]string, error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, err
	}
	program, err := os.Stat(git)
	if err != nil {
		return nil, err
	}
	config, err := gitConfigZ(dir)
	if err != nil {
		return nil, err
	}
	replaced, err := runGit(dir, "for-each-ref", "--format=%(refname) %(objectname)", "refs/replace/")
	if err != nil {
		return nil, err
	}
	// What cannot be read off here, such as the program behind a textconv driver, costs a branch
	// a week at most: each week starts a store of its own.
	year, week := sweepNow().UTC().ISOWeek()
	id := []string{commonDir, git, fmt.Sprint(program.Size()), fmt.Sprint(program.ModTime().UnixNano()), replaced, fmt.Sprint(year, week)}
	for _, name := range patchEnv {
		id = append(id, name+"="+os.Getenv(name))
	}
	for _, kv := range strings.Split(config, "\x00") {
		if slices.ContainsFunc(patchConfigKeys, func(p string) bool { return strings.HasPrefix(kv, p) }) {
			id = append(id, kv)
		}
	}

	files := []string{
		filepath.Join(commonDir, "shallow"), filepath.Join(commonDir, "info", "grafts"), // where a commit's parents end
		filepath.Join(commonDir, "info", "attributes"),
		"/etc/gitattributes", filepath.Join(filepath.Dir(git), "..", "etc", "gitattributes"),
	}
	if global := globalAttributes(config, dir); global != "" {
		files = append(files, global)
	}
	top, err := gitcore.Toplevel(dir)
	if err != nil {
		return nil, err
	}
	// Git reads .gitattributes in the folder of each path and in those above it, and falls back
	// to the index where the checkout has none.
	index, _, err := runGitStreams(top, "ls-files", "-s", "-z")
	if err != nil {
		return nil, err
	}
	folders := map[string]bool{"": true}
	for entry := range strings.SplitSeq(index, "\x00") {
		_, name, _ := strings.Cut(entry, "\t")
		folder, base := "", name
		if at := strings.LastIndexByte(name, '/'); at >= 0 {
			folder, base = name[:at], name[at+1:]
		}
		if base == ".gitattributes" {
			id = append(id, entry)
		}
		for !folders[folder] {
			folders[folder] = true
			folder = folder[:max(strings.LastIndexByte(folder, '/'), 0)]
		}
	}
	first := len(files)
	for folder := range folders {
		files = append(files, filepath.Join(top, folder, ".gitattributes"))
	}
	slices.Sort(files[first:])
	for _, f := range files {
		raw, err := os.ReadFile(f)
		switch {
		case err == nil:
			id = append(id, f, string(raw))
		case !os.IsNotExist(err) && !errors.Is(err, syscall.ENOTDIR): // a file where the index has a folder
			return nil, err
		}
	}
	return id, nil
}

// globalAttributes is the operator's own attributes file: core.attributesFile, or git's default
// place for it. "" when there is neither.
func globalAttributes(config, dir string) string {
	home, _ := os.UserHomeDir()
	set := ""
	for _, kv := range strings.Split(config, "\x00") {
		if v, ok := strings.CutPrefix(kv, "core.attributesfile\n"); ok {
			set = v
		}
	}
	switch rest, tilde := strings.CutPrefix(set, "~/"); {
	case tilde:
		return filepath.Join(home, rest)
	case filepath.IsAbs(set):
		return set
	case set != "":
		return filepath.Join(dir, set)
	case os.Getenv("XDG_CONFIG_HOME") != "":
		return filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "git", "attributes")
	case home != "":
		return filepath.Join(home, ".config", "git", "attributes")
	}
	return ""
}
