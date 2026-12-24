package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	tmpBase = "/private/tmp"
	leaf    = "tracker-"
	mainRef = "refs/remotes/origin/main"
	unread  = "could-not-check: "
	// addLock is the reason git itself gives a worktree that it is still creating.
	addLock = "initializing"
)

var (
	safeName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	safeRef    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)
	fullCommit = regexp.MustCompile("^[0-9a-f]{40}$|^[0-9a-f]{64}$")
)

func plainName(s string) bool { return safeName.MatchString(s) && !strings.Contains(s, "..") }

func plainRef(s string) bool { return safeRef.MatchString(s) && !strings.Contains(s, "..") }

func say(format string, args ...any) { fmt.Fprintf(os.Stderr, tool+": "+format+"\n", args...) }

func gitIn(dir string, args ...string) (string, error) {
	r := kit.Run(kit.ToolCall{Name: "git", Args: args, Dir: dir})
	if r.Failed() {
		return r.Stdout, r.Fail(kit.ExitUnverifiable, "git %s", forge.RedactArgs(args))
	}
	return r.Stdout, nil
}

// exitedWith reads git's own exit code from an error of gitIn.
func exitedWith(err error, code int) bool {
	var de *kit.DeskError
	return errors.As(err, &de) && de.ExitStatus == code
}

// bareEnv is this process's environment without git's variables, which could point git at another repository.
func bareEnv(extra ...string) []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(strings.ToUpper(kv), "GIT_") })
	return append(env, extra...)
}

// inventory asks git about a worktree's contents, whatever the environment says.
func inventory(dir string, args ...string) (string, error) {
	r := kit.Run(kit.ToolCall{Name: "git", Args: append([]string{"-c", "core.fsmonitor=false"}, args...), Dir: dir, Env: bareEnv()})
	if r.Failed() {
		return "", r.Fail(kit.ExitUnverifiable, "git review inventory")
	}
	return r.Stdout, nil
}

func ignoredFiles(rt string) (string, error) {
	return inventory(rt, "ls-files", "-z", "--others", "--ignored", "--exclude-standard")
}

func remoteCall(ctx context.Context, dir, name string, args ...string) kit.ToolRun {
	return kit.Run(kit.ToolCall{Name: name, Args: args, Dir: dir, Ctx: ctx,
		Env: bareEnv("GIT_TERMINAL_PROMPT=0", "GIT_SSH_COMMAND=ssh -o BatchMode=yes")})
}

// resolved follows the links of the part of p that exists.
func resolved(p string) string {
	p = filepath.Clean(p)
	for cur, tail := p, ""; ; {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, tail)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		cur, tail = parent, filepath.Join(filepath.Base(cur), tail)
	}
}

func resolvedAbs(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return resolved(p)
}

func inside(path, root string) bool { return strings.HasPrefix(path, root+string(filepath.Separator)) }

// repo is the repository whose worktrees are kept, with resolved paths.
type repo struct {
	dir    string // where git runs; not resolved
	shared string // the main checkout, which is never touched
	common string
	tmp    string
	trees  string // .claude/worktrees
}

func openRepo(dir string) (*repo, error) {
	common, err := git.CommonDir(dir)
	if err != nil || common == "" {
		return nil, kit.Unverifiable("cannot resolve the shared git-common-dir (are we in a git repo?)", err)
	}
	root := filepath.Dir(common)
	return &repo{dir: dir, shared: resolved(root), common: resolved(common), tmp: resolved(tmpBase),
		trees: resolved(filepath.Join(root, ".claude", "worktrees"))}, nil
}

func (r *repo) allowed(rt string) bool {
	return filepath.Dir(rt) == r.tmp && strings.HasPrefix(filepath.Base(rt), leaf) || inside(rt, r.trees)
}

// check resolves a path and refuses any that this tool must not touch.
func (r *repo) check(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", kit.Unverifiable("cannot make path absolute: "+path, err)
	}
	rt := resolved(abs)
	if rt == r.shared {
		return "", kit.Refused("refused: " + path + " is the shared checkout (" + r.shared + ") — refused by identity, never removed")
	}
	if !r.allowed(rt) {
		return "", kit.Refused("refused: " + path + " resolves to " + rt +
			", outside the sanctioned worktree prefixes (/private/tmp/tracker-* or <repo-root>/.claude/worktrees/)")
	}
	return rt, nil
}

func (r *repo) target(leaf string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(r.trees, leaf)
	}
	return filepath.Join(tmpBase, leaf)
}

// protected says why a sweep passes a worktree by, or "".
func (r *repo) protected(cwd, rt string) string {
	switch {
	case rt == r.shared:
		return "shared checkout (refused by identity — never removed)"
	case rt == cwd:
		return "current worktree"
	case !r.allowed(rt):
		return outOfPrefix
	}
	return ""
}

const outOfPrefix = "not under a sanctioned prefix"

// tree is one entry of git worktree list.
type tree struct {
	path, branch, reason string
	locked, prunable     bool
}

// list is told in why what the caller wanted, for its error.
func (r *repo) list(why string) (trees []tree, err error) {
	out, err := gitIn(r.dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, kit.Unverifiable("cannot read `git worktree list`"+why, err)
	}
	for line := range strings.SplitSeq(out, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		value = strings.TrimSpace(value)
		if key == "worktree" && value != "" {
			trees = append(trees, tree{path: resolved(value)})
		}
		if len(trees) == 0 {
			continue
		}
		switch t := &trees[len(trees)-1]; key {
		case "branch":
			t.branch = value
		case "prunable":
			t.prunable = true
		case "locked":
			t.locked, t.reason = true, value
		}
	}
	return trees, nil
}

func (r *repo) roots() (roots []string, err error) {
	trees, err := r.list("")
	for _, t := range trees {
		roots = append(roots, t.path)
	}
	return roots, err
}

func (r *repo) registered() (map[string]bool, error) {
	roots, err := r.roots()
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, rt := range roots {
		set[rt] = true
	}
	return set, nil
}

// locks maps each locked worktree to its reason.
func (r *repo) locks() (map[string]string, error) {
	trees, err := r.list(" for lock state")
	if err != nil {
		return nil, err
	}
	locks := map[string]string{}
	for _, t := range trees {
		if t.locked {
			locks[t.path] = t.reason
		}
	}
	return locks, nil
}

// holders maps each checked-out branch to its worktree, unless git would drop that worktree's entry.
func (r *repo) holders() (map[string]string, error) {
	trees, err := r.list(" to find which worktree holds a branch")
	if err != nil {
		return nil, err
	}
	holders := map[string]string{}
	for _, t := range trees {
		if t.branch != "" && !t.prunable {
			holders[t.branch] = t.path
		}
	}
	return holders, nil
}

func (r *repo) lock(reason, rt string) error {
	_, err := gitIn(r.dir, "worktree", "lock", "--reason", reason, rt)
	return err
}

func (r *repo) unlock(rt string) error {
	_, err := gitIn(r.dir, "worktree", "unlock", rt)
	return err
}

// after is where git can still run once these worktrees are gone.
func (r *repo) after(removed []string) string {
	for _, rt := range removed {
		if here := resolved(r.dir); here == rt || inside(here, rt) {
			return r.common
		}
	}
	if _, err := os.Stat(r.dir); err != nil {
		return r.common
	}
	return r.dir
}

// deregister drops git's entries of deleted worktrees and returns those it still lists.
func (r *repo) deregister(paths []string) (still []string, err error) {
	from := *r
	from.dir = r.after(paths)
	if _, err := gitIn(from.dir, "worktree", "prune"); err != nil {
		return nil, kit.Unverifiable("git worktree prune failed after removing "+strings.Join(paths, ", "), err)
	}
	set, err := from.registered()
	return slices.DeleteFunc(slices.Clone(paths), func(rt string) bool { return !set[rt] }), err
}

func (r *repo) mustDeregister(rt string) error {
	still, err := r.deregister([]string{rt})
	if err == nil && len(still) > 0 {
		return kit.Unverifiable("worktree removed from disk but "+rt+" is still registered after prune", nil)
	}
	return err
}

func deleteTree(rt string) error {
	if err := os.RemoveAll(rt); err != nil {
		return kit.Unverifiable("failed to remove the worktree directory "+rt, err)
	}
	return nil
}

func (r *repo) deleteWorktree(rt string) error {
	if err := deleteTree(rt); err != nil {
		return err
	}
	return r.mustDeregister(rt)
}

// origin reads the URL of a checkout's origin and the repository that it names.
func origin(dir string) (url, slug string, err error) {
	checkout, err := git.Open(dir)
	if err != nil || !checkout.InsideWorkTree() {
		return "", "", kit.Unverifiable("not inside a git worktree", err)
	}
	url, err = forge.SlugURL(checkout, "origin", false)
	if errors.Is(err, git.ErrScopeUnmerged) {
		return "", "", kit.Unverifiable("origin could be changed by worktree-scope or include config", err)
	}
	if err != nil {
		return "", "", kit.Unverifiable("cannot read remote.origin.url", err)
	}
	if slug, err = forge.RemoteSlug(url); err != nil {
		return "", "", kit.Unverifiable("cannot parse origin repo", err)
	}
	return url, slug, nil
}

func slugOf(dir string) (string, error) {
	_, slug, err := origin(dir)
	return slug, err
}

func slugOrEmpty(dir string) string {
	slug, _ := slugOf(dir)
	return slug
}

// trackedChanges lists what a tracked file or the index of a worktree differs in.
func trackedChanges(rt string) (string, error) {
	const what = "cannot check the worktree's tracked status"
	checkout, err := git.Open(rt)
	if err != nil {
		return "", kit.Unverifiable(what, err)
	}
	out, err := checkout.Dirty(false)
	if err != nil {
		return "", kit.Unverifiable(what, err)
	}
	return out, nil
}

// fullStatus is git's own view of a worktree, with what a submodule or an untracked directory hides.
func fullStatus(rt string) (string, error) {
	cmd := exec.Command("git", "-c", "core.fsmonitor=false", "status", "--porcelain", "--untracked-files=normal", "--ignore-submodules=none")
	cmd.Dir, cmd.Env = rt, bareEnv()
	out, err := cmd.Output()
	return string(out), err
}

// operation names the merge, pick, revert or rebase that a worktree is in the middle of.
func operation(rt string) (string, error) {
	for _, op := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD"} {
		if _, err := gitIn(rt, "rev-parse", "-q", "--verify", op); err == nil {
			return "a " + op + " in progress", nil
		}
	}
	for _, dir := range []string{"rebase-merge", "rebase-apply"} {
		p, err := gitIn(rt, "rev-parse", "--git-path", dir)
		if err != nil {
			return "", kit.Unverifiable("cannot locate the rebase state of "+rt, err)
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(rt, p)
		}
		if _, err := os.Stat(p); err == nil {
			return "a rebase in progress", nil
		}
	}
	return "", nil
}

func workingDir() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", kit.Unverifiable("cannot resolve working directory", err)
	}
	return dir, nil
}

// repoFlag is the directory that --repo names, or the working directory.
func (a *act) repoFlag() (string, error) {
	dir := a.String("repo")
	if dir == "" {
		return workingDir()
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", kit.Unverifiable("--repo path does not exist or is unreadable: "+dir, err)
	}
	if !info.IsDir() {
		return "", kit.Refused("refused: --repo path is not a directory: " + dir)
	}
	return dir, nil
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

func shortID(id string) string { return id[:min(len(id), 8)] }
