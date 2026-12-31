package main

// keepregistration.go — the registrations a repo-wide `git worktree prune` must not drop.
//
// git drops the registration of every worktree whose .git file is gone, all at once and
// without a look at what it held. The entry's HEAD can be the only thing that names a
// commit: a detached HEAD with a commit that was never pushed. So every prune in this tool
// goes through pruneRegistrations, which first LOCKS each such entry with a reason of its
// own. The lock stays, so the user's own `git worktree prune` and `git gc` keep the entry
// too. The next prune here takes it off again when the commit is on a ref or the worktree is
// whole. A crash in between leaves at worst that lock.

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

// keptRegistrationLock is that reason. lockedWorktrees leaves entries with it out: it marks
// a registration and is nobody's claim on the tree.
const keptRegistrationLock = "deskwt keeps this entry: its HEAD commit may be on no branch, tag or remote"

// registrationPrune is what one pruneRegistrations call did, or would do.
type registrationPrune struct {
	pruned int
	kept   []skipEntry     // held here, each with what the person can do
	lost   map[string]bool // path → dropped by this prune
	locked map[string]bool // held as well, but already behind somebody else's lock
}

// pruneRegistrations runs `git worktree prune` and keeps each entry whose HEAD commit would
// lose its last name. removed are the trees the caller has just deleted, whose commits its
// own gates have proven safe.
func pruneRegistrations(guard *pathGuard, dir string, removed []string, dryRun bool) (registrationPrune, error) {
	res := registrationPrune{lost: map[string]bool{}, locked: map[string]bool{}}
	registry := filepath.Join(guard.commonDir, "worktrees")
	entries, err := os.ReadDir(registry)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return res, deskkit.Unverifiable("cannot read the worktree admin registry", err)
	}
	deleted := map[string]bool{}
	for _, rt := range removed {
		deleted[rt] = true
	}
	proof := headProof(dir, guard.sharedCheckout)
	correction := 0 // git's dry-run count does not know the locks this call would change
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		admin := filepath.Join(registry, e.Name())
		lockFile := filepath.Join(admin, "locked")
		lock, lerr := os.ReadFile(lockFile)
		locked := !errors.Is(lerr, fs.ErrNotExist)
		ours := lerr == nil && strings.TrimSpace(string(lock)) == keptRegistrationLock
		path, why := danglingEntry(admin)
		hold := ""
		if why != "" && !deleted[path] {
			if hold = proof(admin); hold != "" {
				hold = "registration kept: " + why + ", and " + hold +
					". To give up both, run `git worktree unlock " + deskkit.ShellQuote(path) + "` and then `git worktree prune`"
			}
		}
		switch {
		case locked && !ours:
			if hold != "" {
				res.locked[path] = true
			}
			continue
		case hold != "":
			res.kept = append(res.kept, skipEntry{path, hold})
			if ours {
				continue
			}
			correction--
			if !dryRun {
				err = markKept(lockFile)
			}
		case why != "":
			res.lost[path] = true
			fallthrough
		default:
			if ours {
				if why != "" {
					correction++
				}
				if !dryRun {
					err = os.Remove(lockFile)
				}
			}
		}
		if err != nil {
			return res, deskkit.Unverifiable("cannot change the lock of the registration "+path+", so nothing is pruned", err)
		}
	}
	res.pruned, err = bookkeepingPrune(dir, dryRun)
	if dryRun {
		res.pruned += correction
	}
	return res, err
}

// settled is roots without the entries this prune has answered for: the kept ones, and in a
// dry run the ones without a folder, which a real prune drops.
func (r registrationPrune) settled(roots []string) []string {
	done := map[string]bool{}
	for _, k := range r.kept {
		done[k.path] = true
	}
	return slices.DeleteFunc(roots, func(rt string) bool {
		if r.lost[rt] {
			_, err := os.Lstat(rt)
			return err != nil
		}
		return done[rt]
	})
}

// markKept writes git's lock file. An entry that somebody locked meanwhile is safe as it is.
func markKept(lockFile string) error {
	f, err := os.OpenFile(lockFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.WriteString(keptRegistrationLock + "\n")
	return errors.Join(err, f.Close())
}

// danglingEntry says why git would drop the entry, "" when it would not: the .git file it
// points to cannot be found. The path is the worktree's, or the entry's own when it has none.
func danglingEntry(admin string) (path, why string) {
	raw, err := os.ReadFile(filepath.Join(admin, "gitdir"))
	link := strings.TrimSpace(string(raw))
	if err != nil || link == "" {
		return admin, "it names no worktree"
	}
	if !filepath.IsAbs(link) {
		link = filepath.Join(admin, link)
	}
	path = filepath.Dir(link)
	if _, err := os.Lstat(link); err == nil {
		return path, "" // the common case: one read and one stat per worktree
	}
	path = resolvePath(path)
	if _, err := os.Lstat(path); err == nil {
		return path, "its .git file is gone"
	}
	return path, "its folder is gone"
}

// savedOnRef says whether a branch, a tag or a remote-tracking ref still names head once the
// registration is gone. Other refs do not count: deskmerge deletes its temporary ones. A local
// branch does, because the branch clean-up that follows in the same sweep deletes one only
// when all of its changes are on origin/main (branchgc.go).
func savedOnRef(repo *gitcore.Repo, head string) (bool, error) {
	refs, err := sweepRefsContaining(repo, head)
	if err != nil || len(refs) > 0 {
		return err == nil, err
	}
	for _, prefix := range []string{"refs/heads/", "refs/tags/"} {
		if refs, err = repo.RefsContaining(head, prefix); err != nil || len(refs) > 0 {
			return err == nil, err
		}
	}
	return false, nil
}

// headProof returns the check of one admin entry's HEAD: "" when dropping the entry loses no
// commit, else what would be lost or could not be checked. The repository is opened at most
// once, through the first of checkouts that is still there, and only when an entry needs it.
func headProof(checkouts ...string) func(admin string) string {
	var repo *gitcore.Repo
	var openErr error
	return func(admin string) string {
		raw, err := os.ReadFile(filepath.Join(admin, "HEAD"))
		if errors.Is(err, fs.ErrNotExist) {
			return "" // it names no commit
		}
		if repo == nil && openErr == nil && err == nil {
			for _, dir := range checkouts {
				if repo, openErr = gitcore.Open(dir); openErr == nil {
					break
				}
			}
		}
		if err := errors.Join(err, openErr); err != nil {
			return "could-not-check its HEAD: " + errText(err)
		}
		head := strings.TrimSpace(string(raw))
		if ref, ok := strings.CutPrefix(head, "ref: "); ok {
			if _, err := repo.Resolve(ref); err != nil {
				return "could-not-check its branch " + ref + ": " + errText(err)
			}
			return ""
		}
		saved, err := savedOnRef(repo, head)
		if err != nil {
			return "could-not-check whether its commit " + head + " is on a ref: " + errText(err)
		}
		if !saved {
			return "its commit is on no branch, tag or remote. Save it with `git branch <name> " + head +
				"`, and the next prune clears the entry"
		}
		return ""
	}
}
