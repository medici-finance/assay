package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// worktreeBase is where the project's worktree tooling may remove a worktree again.
func worktreeBase(root string) (string, error) {
	if runtime.GOOS != "windows" {
		const base = "/private/tmp"
		if fi, err := os.Stat(base); err != nil || !fi.IsDir() {
			return "", kit.Refused("scanloop: the sanctioned scan worktree base " + base +
				" is not a directory on this host, so no default scan worktree can be cut under it. " +
				"Pass --worktree-base <abs dir>")
		}
		return base, nil
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", kit.Unverifiable("scanloop: cannot resolve --root "+root, err)
	}
	common, err := git.CommonDir(abs)
	if err != nil || common == "" {
		return "", kit.Unverifiable("scanloop: cannot resolve the git-common-dir of --root "+root+
			" to place the scan worktrees under <repo-root>/.claude/worktrees", err)
	}
	base := filepath.Join(filepath.Dir(common), ".claude", "worktrees")
	if within(base, abs) || within(base, resolved(abs)) {
		return "", kit.Refused("scanloop: --root " + abs + " is the main checkout, and the sanctioned scan " +
			"worktree prefix on this host (" + base + ") sits inside it, where the isolation guard refuses a scan " +
			"worktree. Run from a linked worktree of the repo, or pass --worktree-base <abs dir>")
	}
	return base, nil
}

func within(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

// resolved is where a path leads, or the path when it leads nowhere.
func resolved(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// isolated refuses a scan inside the checkout it was started from.
func isolated(root, worktree string) error {
	const lane = "scan-carrier lane: "
	if strings.TrimSpace(worktree) == "" {
		return kit.Refused(lane + "no scan worktree path — refusing to run in the current directory")
	}
	if !filepath.IsAbs(worktree) {
		return kit.Refused(lane + "the scan worktree path must be ABSOLUTE (" + worktree +
			"); a relative path resolves against whatever directory the step happens to run in")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return kit.Unverifiable(lane+"cannot resolve the target checkout "+root, err)
	}
	worktree = filepath.Clean(worktree)
	if worktree == abs {
		return kit.Refused(lane + "the scan worktree IS the target checkout — " +
			"the scan runs in its own linked worktree, never rooted at a shared checkout")
	}
	if within(worktree, abs) {
		return kit.Refused(lane + "the scan worktree " + worktree + " is nested inside the target checkout " +
			abs + " — that is a shared-checkout scan under another name")
	}
	return nil
}

// holder finds the worktree that has the branch checked out in the list git prints.
func holder(list, branch string) (path string, prunable bool) {
	for block := range strings.SplitSeq(strings.ReplaceAll(list, "\r\n", "\n"), "\n\n") {
		holds, at, stale := false, "", false
		for line := range strings.SplitSeq(block, "\n") {
			if p, ok := strings.CutPrefix(line, "worktree "); ok {
				at = p
			}
			holds = holds || line == "branch refs/heads/"+branch
			stale = stale || line == "prunable" || strings.HasPrefix(line, "prunable ")
		}
		if holds && at != "" {
			return at, stale
		}
	}
	return "", false
}

// retained is the worktree in which an earlier pass left the branch, "" for none. It is used again only when it is
// provably that worktree, untouched, at the commit the pull request is at.
func (s *scan) retained() (string, error) {
	root := s.o.root
	unknown := func(what string, err error) (string, error) {
		return "", kit.Unverifiable("scan-carrier lane: cannot read "+what, err)
	}
	list, err := s.output(root, "git", "worktree", "list", "--porcelain")
	if err != nil {
		return unknown("`git worktree list` to check whether "+s.branch+" is already checked out", err)
	}
	held, prunable := holder(list, s.branch)
	if held == "" {
		return "", nil
	}
	refuse := func(why string) (string, error) {
		return "", kit.Refused("scan-carrier lane: " + s.branch + " is already checked out in the worktree " + held +
			", and " + why + ". It is left exactly as it is: inspect it, then remove it through the project's " +
			"sanctioned worktree tooling (never with --force) and the next pass will coalesce")
	}
	leaf, beside, parent := filepath.Base(held), filepath.Dir(filepath.Clean(held)), filepath.Dir(filepath.Clean(root))
	if !strings.HasPrefix(leaf, leafName) && !(strings.HasPrefix(leaf, oldLeafName) && (beside == parent || resolved(beside) == resolved(parent))) {
		return refuse("that worktree is not a scan worktree this loop cut, so it is not reused")
	}
	err = isolated(root, held)
	if err == nil {
		err = isolated(resolved(root), resolved(held))
	}
	if err != nil {
		return refuse("it fails the scan worktree isolation guard (" + err.Error() + ")")
	}
	const missing = "its directory is missing (git lists the registration prunable), so it is never reused"
	if prunable {
		return refuse(missing)
	}
	common, err := git.CommonDir(root)
	if err != nil || common == "" {
		return "", kit.Unverifiable("scan-carrier lane: cannot resolve the git-common-dir of --root "+root+
			" to find the registration of the retained worktree "+held, err)
	}
	admin := filepath.Join(common, "worktrees")
	regs, err := registrations(admin, held)
	if err != nil {
		return unknown("the worktree registrations under "+admin, err)
	}
	if len(regs) != 1 {
		return refuse(fmt.Sprintf("%d registrations under %s name that path, so it cannot be proved to be the "+
			"registered worktree", len(regs), admin))
	}
	head, err := os.ReadFile(filepath.Join(regs[0], "HEAD"))
	if err != nil {
		return unknown("the HEAD of the registration "+regs[0], err)
	}
	if strings.TrimSpace(string(head)) != "ref: refs/heads/"+s.branch {
		return refuse("the registration that names that path (" + regs[0] + ") does not hold " + s.branch +
			", so the path is not the registered worktree that does")
	}
	fi, err := os.Lstat(held)
	switch {
	case os.IsNotExist(err):
		return refuse(missing)
	case err != nil:
		return "", kit.Unverifiable("scan-carrier lane: cannot lstat the retained worktree "+held, err)
	case fi.Mode()&os.ModeSymlink != 0:
		return refuse("the path is a symlink, not the registered worktree's own directory")
	case !fi.IsDir():
		return refuse("the path is not a directory, so it is not the registered worktree")
	}
	if err := checkOwner(fi); err != nil {
		return refuse(err.Error() + ", so it is not the registered worktree this loop cut")
	}
	dir, err := s.output(held, "git", "rev-parse", "--absolute-git-dir")
	if err != nil {
		return unknown("the git dir of the retained worktree "+held, err)
	}
	if got, want := resolved(filepath.Clean(strings.TrimSpace(dir))), resolved(regs[0]); got != want {
		return refuse("it does not point back to its registration: git resolves its git dir to " + got +
			", not the registration's own " + want + ", so it is not the registered worktree")
	}
	status, err := s.output(held, "git", "status", "--porcelain")
	if err != nil {
		return unknown("the status of the retained worktree "+held, err)
	}
	if strings.TrimSpace(status) != "" {
		return refuse("it has uncommitted or untracked changes")
	}
	at, err := s.output(held, "git", "rev-parse", "--verify", "HEAD")
	if err != nil {
		return unknown("HEAD of the retained worktree "+held, err)
	}
	tip, err := s.output(root, "git", "rev-parse", "--verify", "refs/remotes/origin/"+s.pr.branch)
	if err != nil {
		return unknown("the remote carrier tip origin/"+s.pr.branch, err)
	}
	if at, tip = strings.TrimSpace(at), strings.TrimSpace(tip); at == "" || at != tip {
		return refuse("its HEAD " + at + " is not the remote carrier tip " + tip)
	}
	return held, nil
}

// registrations are git's own records of a worktree at held.
func registrations(admin, held string) (out []string, err error) {
	entries, err := os.ReadDir(admin)
	if err != nil {
		return nil, err
	}
	held = filepath.Clean(held)
	for _, e := range entries {
		reg := filepath.Join(admin, e.Name())
		raw, err := os.ReadFile(filepath.Join(reg, "gitdir"))
		p := strings.TrimSpace(string(raw))
		if !e.IsDir() || err != nil || p == "" {
			continue
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(reg, p)
		}
		if p = filepath.Clean(p); filepath.Base(p) == ".git" {
			p = filepath.Dir(p)
		}
		if p == held || filepath.Base(p) == filepath.Base(held) && resolved(filepath.Dir(p)) == resolved(filepath.Dir(held)) {
			out = append(out, reg)
		}
	}
	return out, nil
}
