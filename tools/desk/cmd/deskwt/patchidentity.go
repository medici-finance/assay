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
)

// patchidentity.go — what a kept patch-id depends on besides its commit.
//
// A commit's diff is text that git shapes by its settings and by the attributes in force in the
// checkout: `-diff` turns a file's change into one line, a textconv driver rewrites it. An answer
// kept under other settings would hold a branch that the same sweep, asked afresh, collects.

// otherConfigKeys are the settings that cannot change the text of a diff: they change from day to
// day, and some hold a secret. Every other setting counts, whether or not it is known to matter,
// because the ones that do are spread over many sections (color., submodule., i18n., ...).
var otherConfigKeys = []string{"branch.", "remote.", "url.", "http.", "credential.", "user.", "author.", "committer.", "assay."}

// patchEnv are the variables that can.
var patchEnv = []string{
	"GIT_ATTR_NOSYSTEM", "GIT_ATTR_SYSTEM", "GIT_ATTR_GLOBAL", "GIT_DIFF_OPTS", "GIT_NO_REPLACE_OBJECTS",
}

// elsewhereEnv are those that only name what shapes it: a tree, refs or a file, which can change
// under the same name. The setting attr.tree is one more.
var elsewhereEnv = []string{"GIT_ATTR_SOURCE", "GIT_REPLACE_REF_BASE", "GIT_GRAFT_FILE", "GIT_SHALLOW_FILE"}

// nestedWorktrees is where deskwt puts worktrees inside the checkout. Attributes there would shape
// a diff only of files that are tracked under that same folder.
const nestedWorktrees = ".claude/worktrees/"

// sweepNow is the clock behind the store's week.
var sweepNow = time.Now

// patchIdentity lists everything that shapes a diff in the checkout at dir. An error means it
// cannot be told in full, and then nothing may be kept.
func patchIdentity(sc *sweepCtx, dir string) ([]string, error) {
	for _, name := range elsewhereEnv {
		if os.Getenv(name) != "" {
			return nil, errors.New(name + " names what a diff also depends on")
		}
	}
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
	replaced, err := forEachRef(dir, "%(refname) %(objectname)", "refs/replace/")
	if err != nil {
		return nil, err
	}
	// What cannot be read off here, such as the program behind a textconv driver, costs a branch
	// a week at most: each week starts a store of its own.
	year, week := sweepNow().UTC().ISOWeek()
	id := []string{sc.commonDir, git, fmt.Sprint(program.Size()), fmt.Sprint(program.ModTime().UnixNano()), replaced, fmt.Sprint(year, week)}
	for _, name := range patchEnv {
		id = append(id, name+"="+os.Getenv(name))
	}
	// Told that a pager reads it, git colours what goes to a pipe too, except for a dumb terminal.
	if pager := os.Getenv("GIT_PAGER_IN_USE"); pager != "" {
		id = append(id, "pager "+pager+" on "+os.Getenv("TERM"))
	}
	for kv := range strings.SplitSeq(config, "\x00") {
		if !slices.ContainsFunc(otherConfigKeys, func(p string) bool { return strings.HasPrefix(kv, p) }) {
			id = append(id, kv)
		}
		if v, ok := strings.CutPrefix(kv, "diff.submodule\n"); ok && v != "short" {
			return nil, errors.New("a diff shows what the submodules' own checkouts hold")
		}
		if strings.HasPrefix(kv, "attr.tree\n") {
			return nil, errors.New("attr.tree names a tree that a diff also depends on")
		}
		if v, ok := strings.CutPrefix(kv, "core.attributesfile\n"); ok && strings.IndexAny(strings.TrimPrefix(v, "~/"), "~%:") == 0 {
			return nil, errors.New("only git can tell which file " + v + " is") // ~user/, %(prefix)/, :(optional)
		}
	}

	files := []string{
		filepath.Join(sc.commonDir, "shallow"), filepath.Join(sc.commonDir, "info", "grafts"), // where a commit's parents end
		filepath.Join(sc.commonDir, "info", "attributes"),
		"/etc/gitattributes", filepath.Join(filepath.Dir(git), "..", "etc", "gitattributes"),
	}
	if global := globalAttributes(config, dir); global != "" {
		files = append(files, global)
	}
	top, err := runGit(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	// Git reads .gitattributes in the folder of each path and in those above it, tracked or not,
	// and falls back to the index where the checkout has none. Which submodule changes a diff
	// leaves out is also in .gitmodules, read from the checkout, the index or HEAD. "**/" lists
	// each repository nested in the checkout, as a folder that ls-files does not look into.
	found, err := runGit(top, "--glob-pathspecs", "ls-files", "-s", "-o", "-z", "--", "**/.gitattributes", ".gitmodules", "**/")
	if err != nil {
		return nil, err
	}
	repo, err := sc.open(dir)
	if err != nil {
		return nil, err
	}
	modules, err := repo.EntryID("HEAD", ".gitmodules")
	if err != nil {
		return nil, err
	}
	id = append(id, modules)
	if replaced != "" { // git may read another commit or tree in HEAD's place, this read does not
		head, err := repo.HeadID()
		if err != nil {
			return nil, err
		}
		id = append(id, head)
	}
	for entry := range strings.SplitSeq(strings.TrimSuffix(found, "\x00"), "\x00") {
		name := entry
		if strings.HasSuffix(entry, "/") {
			if strings.HasPrefix(entry, nestedWorktrees) {
				continue
			}
			return nil, errors.New(entry + " is a repository of its own, whose attributes git reads too")
		}
		if _, tracked, ok := strings.Cut(entry, "\t"); ok {
			id, name = append(id, entry), tracked
		}
		if name != "" {
			files = append(files, filepath.Join(top, name))
		}
	}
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
