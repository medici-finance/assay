package main

// keepregistration.go — the registrations a repo-wide `git worktree prune` must not drop.
//
// git drops the registration of every worktree whose .git file is gone, all at once and
// without a look at what it held. The entry's HEAD can be the only thing that names a commit:
// a detached HEAD whose commit is on no ref. So every prune in this tool goes through
// pruneRegistrations. When there is such an entry, it drops the others one by one, as git
// does, and leaves that one. It writes nothing to keep an entry, so a full disk is no
// obstacle; the price is that a plain `git worktree prune` still drops the entry.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// registrationPrune is what one pruneRegistrations call did, or would do.
type registrationPrune struct {
	pruned int
	kept   []skipEntry     // each with what the person can do
	lost   map[string]bool // path → dropped by this prune
	locked map[string]bool // would be kept, and is behind a lock already
	admins map[string]bool // the admin directories of kept and lost
	// commitHold says why dropping an entry would lose its detached HEAD commit, "" when it
	// would not. In a sweep it knows the commits of the locked broken entries too.
	commitHold func(head string) string
}

// brokenEntry is a registration that git would drop, a lock aside.
type brokenEntry struct {
	admin, path, why string
	head             string // the detached HEAD's commit; "" when HEAD names none
	headErr          error  // HEAD is there and cannot be read
	locked           bool
}

// pruneRegistrations is `git worktree prune`, less the entries whose HEAD commit would lose
// its last name. removed are the trees the caller has just deleted, nil in a sweep: its own
// gates have proven their commits safe, so they cost no look at any commit.
func pruneRegistrations(guard *pathGuard, dir string, removed []string, dryRun bool) (registrationPrune, error) {
	res := registrationPrune{lost: map[string]bool{}, locked: map[string]bool{}, admins: map[string]bool{}}
	var broken, drop []brokenEntry
	var heads []string
	for _, e := range brokenEntries(guard) {
		if e.locked && removed != nil {
			continue
		}
		if slices.Contains(removed, e.path) {
			e.head, e.headErr = "", nil
		}
		if e.head != "" {
			heads = append(heads, e.head)
		}
		broken = append(broken, e)
	}
	res.commitHold = commitHolds(dir, heads)
	for _, e := range broken {
		res.admins[e.admin] = !e.locked
		hold := ""
		if e.headErr != nil {
			hold = "could-not-check its HEAD: " + errText(e.headErr)
		} else if e.head != "" {
			hold = res.commitHold(e.head)
		}
		switch {
		case e.locked:
			res.locked[e.path] = hold != ""
		case hold != "":
			res.kept = append(res.kept, skipEntry{e.path, "registration kept: " + e.why + ", and " + hold +
				" (`git worktree prune` gives it up)"})
		default:
			drop = append(drop, e)
			res.lost[e.path] = true
		}
	}
	if len(res.kept) == 0 {
		var err error
		res.pruned, err = bookkeepingPrune(dir, dryRun)
		return res, err
	}
	for _, e := range drop {
		if dryRun || os.RemoveAll(e.admin) == nil {
			res.pruned++
		} // else it is still registered, and the caller's listing shows it
	}
	return res, nil
}

// settled is roots without the entries this prune has answered for: the kept ones, and in a
// dry run the ones without a folder, which a real prune drops.
func (r registrationPrune) settled(roots []string) []string {
	return slices.DeleteFunc(roots, func(rt string) bool {
		if r.lost[rt] {
			_, err := os.Lstat(rt)
			return err != nil
		}
		return slices.ContainsFunc(r.kept, func(k skipEntry) bool { return k.path == rt })
	})
}

// brokenEntries lists the registrations whose .git file cannot be found. One read and one stat
// per worktree is all that a whole one costs. A registry that cannot be read has none: git
// reports that itself.
func brokenEntries(guard *pathGuard) []brokenEntry {
	registry := filepath.Join(guard.commonDir, "worktrees")
	dirs, _ := os.ReadDir(registry)
	var out []brokenEntry
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		e := brokenEntry{admin: filepath.Join(registry, d.Name())}
		raw, _ := os.ReadFile(filepath.Join(e.admin, "gitdir"))
		if link := strings.TrimSpace(string(raw)); link == "" {
			e.path, e.why = e.admin, "it names no worktree"
		} else {
			if !filepath.IsAbs(link) {
				link = filepath.Join(e.admin, link)
			}
			if _, err := os.Lstat(link); err == nil {
				continue
			}
			e.path, e.why = resolvePath(filepath.Dir(link)), "its folder is gone"
			if _, err := os.Lstat(e.path); err == nil {
				e.why = "its .git file is gone"
			}
		}
		_, err := os.Lstat(filepath.Join(e.admin, "locked"))
		e.locked = err == nil
		// A branch keeps its commits without the entry. A HEAD that is missing, empty or
		// garbled names no commit, so there is nothing to keep the entry for.
		head, err := os.ReadFile(filepath.Join(e.admin, "HEAD"))
		if text := strings.TrimSpace(string(head)); isFullSHA(text) {
			e.head = text
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			e.headErr = err
		}
		out = append(out, e)
	}
	return out
}

// commitsPerAsk keeps one git command line under the 32 KiB that Windows allows.
const commitsPerAsk = 500

// commitHolds asks git, for all heads together, which of them no branch, tag or remote-tracking
// ref holds. Other refs do not count: deskmerge deletes its temporary ones. A local branch
// does, because the branch clean-up in the same sweep deletes one only when all of its changes
// are on origin/main (branchgc.go). A commit that is no longer in the store has nothing to save.
func commitHolds(dir string, heads []string) func(head string) string {
	holds := map[string]string{}
	for ask := range slices.Chunk(heads, commitsPerAsk) {
		args := append([]string{"rev-list", "--ignore-missing"}, ask...)
		out, err := runGit(dir, append(args, "--not", "--branches", "--tags", "--remotes")...)
		for _, head := range ask {
			holds[head] = ""
			if err != nil {
				holds[head] = "could-not-check whether its commit " + head + " is on a branch, tag or remote: " + errText(err)
			}
		}
		for line := range strings.FieldsSeq(out) {
			if _, asked := holds[line]; asked && err == nil {
				holds[line] = "its commit is on no branch, tag or remote-tracking ref. Save it with `git branch <name> " + line +
					"`, and a later prune can clear the entry"
			}
		}
	}
	return func(head string) string {
		hold, asked := holds[head]
		if !asked {
			return "could-not-check whether its commit " + head + " is on a ref: the entry changed meanwhile"
		}
		return hold
	}
}
