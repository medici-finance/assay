package main

// savecommits.go — a name for the commits that a repo-wide `git worktree prune` would lose.
//
// git drops the registration of every worktree whose .git file is gone, all at once and
// without a look at what it held. The entry's HEAD can be the only thing that names a commit:
// a detached HEAD whose commit is on no branch, tag or remote. So before every prune in this
// tool such a commit gets a ref under savedRefs, and then git prunes as it always did. Which
// entries go is git's own answer, so nothing here deletes an entry.
//
// An entry whose commit cannot be saved gets a lock, the one thing that makes git's prune pass
// over it, and git drops the others. The lock stays until a later run saves the commit, so a
// crash, or another prune at the same moment, cannot lose it either.
//
// No default push or fetch touches the namespace, the branch clean-up reads refs/heads/ alone,
// and a proof that a commit is pushed reads refs/remotes/ alone. The reflog and the index of a
// dropped entry are not saved.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// savedRefs holds one ref per saved commit, named after the commit.
const savedRefs = "refs/assay/saved-worktrees/"

// notSavedLock is the reason of the lock on an entry whose commit could not be saved. It is how
// a later run knows the lock for ours.
const notSavedLock = "deskwt: the commit of this lost worktree may be on no branch, tag or remote, and could not be saved; the next deskwt prune tries again"

// errNotSaved is why no prune can run: a commit is not saved, and its entry cannot be locked.
var errNotSaved = errors.New("no missing worktree is pruned, because a commit that is on no branch, tag or remote could be lost")

// keptEntry is an entry that stays registered because its commit could not be saved.
type keptEntry struct {
	id, path string // path is "" when the entry names none
	why      error
	fresh    bool // first kept by this call
}

func (k keptEntry) String() string {
	name := k.path
	if name == "" {
		name = "worktrees/" + k.id
	}
	return "the entry of the lost worktree " + name + " is kept and locked, because its commit could not be saved: " + k.why.Error()
}

// pruneOutcome is what a prune did, or would do in a dry run.
type pruneOutcome struct {
	dropped int
	saved   []string // commits that got a ref
	kept    []keptEntry
}

// pruneRegistrations is the repo-wide `git worktree prune`, with the commits saved first.
// removed are the entries of the trees the caller has just deleted: its own gates have proven
// their commits safe.
//
// An entry that breaks between git's dry run and its prune is dropped unsaved, as every entry was
// before. An entry that comes back in that time stays: git looks again.
func pruneRegistrations(guard *pathGuard, dir string, removed []string, dryRun bool) (pruneOutcome, error) {
	out, err := secureCommits(guard, dir, removed, dryRun)
	if err != nil || dryRun || out.dropped == 0 {
		return out, err
	}
	ids, err := bookkeepingPrune(dir, false)
	out.dropped = len(ids)
	return out, err
}

// secureCommits makes the next `git worktree prune` safe and drops nothing: each commit it would
// lose has a ref, or its entry a lock. dropped is how many entries that prune will drop. An
// error means the prune must not run.
func secureCommits(guard *pathGuard, dir string, except []string, dryRun bool) (pruneOutcome, error) {
	var out pruneOutcome
	ids, err := bookkeepingPrune(dir, true)
	if err != nil {
		return out, err
	}
	ours := entriesWeLocked(guard)
	out.dropped = len(ids)
	ask := slices.DeleteFunc(slices.Concat(ids, ours), func(id string) bool { return slices.Contains(except, id) })
	if len(ask) == 0 {
		return out, nil
	}
	saved, failed := saveCommits(guard, dir, ask, dryRun)
	out.saved = saved
	for _, id := range ask {
		admin, mine := guard.adminEntry(id), slices.Contains(ours, id)
		path, _ := entryPath(admin) // "" when it names none
		switch why := failed[id]; {
		case why != nil:
			if !mine {
				out.dropped--
				if !dryRun {
					if err := lockUnsaved(admin); err != nil {
						out.dropped = 0
						return out, fmt.Errorf("%w: %w, and its entry cannot be locked: %w", errNotSaved, why, err)
					}
				}
			}
			out.kept = append(out.kept, keptEntry{id, path, why, !mine})
		case mine:
			if !dryRun {
				if err := os.Remove(filepath.Join(admin, "locked")); err != nil && !errors.Is(err, fs.ErrNotExist) {
					out.dropped = 0
					return out, err
				}
			}
			if _, err := os.Lstat(filepath.Join(path, ".git")); path == "" || err != nil {
				out.dropped++ // else the worktree is back, and git keeps it
			}
		}
	}
	return out, nil
}

// secureBeforeDelete is secureCommits for a caller that is about to delete a worktree: what
// would keep git from dropping its entry afterwards is found while the worktree is whole. A full
// disk is no reason to stop, because the delete is what makes room; the prune asks again.
func secureBeforeDelete(guard *pathGuard, dir string, except []string) error {
	out, err := secureCommits(guard, dir, except, false)
	reportSecured(dir, out)
	if diskFull(err) {
		return nil
	}
	return err
}

// reportSecured tells the owner, outside a sweep's report, what was saved and what is newly kept.
func reportSecured(dir string, out pruneOutcome) {
	if len(out.saved) > 0 {
		_, _ = fmt.Fprintln(os.Stderr, "deskwt: "+savedCommitsLine(dir, len(out.saved), false))
	}
	for _, k := range out.kept {
		if k.fresh {
			_, _ = fmt.Fprintln(os.Stderr, "deskwt: "+k.String())
		}
	}
}

func diskFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}

// adminEntry is the folder of the entry id in the worktree registry.
func (g *pathGuard) adminEntry(id string) string {
	return filepath.Join(g.commonDir, "worktrees", id)
}

// entryOf is the id of the entry that the worktree rt belongs to, by rt's own .git file: a second
// entry can name the same path. It is "" when they do not name each other.
func entryOf(guard *pathGuard, rt string) string {
	admin, err := linkedAdminDir(guard.commonDir, rt)
	if err != nil {
		return ""
	}
	return filepath.Base(admin)
}

// lockUnsaved keeps one entry out of `git worktree prune`. `git worktree lock` takes a path, and
// an entry can share its path or have none, so this writes the file that gitrepository-layout
// documents: worktrees/<id>/locked. An entry that is gone, or locked already, needs nothing.
//
// A package var so a test can make it fail without a full disk; production never assigns it.
var lockUnsaved = func(admin string) error {
	file := filepath.Join(admin, "locked")
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if errors.Is(err, fs.ErrExist) || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.WriteString(notSavedLock)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(file) // a lock without its reason would never come off
	}
	return err
}

// entriesWeLocked lists the entries that lockUnsaved has locked.
func entriesWeLocked(guard *pathGuard) []string {
	var ids []string
	entries, _ := os.ReadDir(filepath.Join(guard.commonDir, "worktrees")) // no registry, no entries
	for _, e := range entries {
		if raw, err := os.ReadFile(filepath.Join(guard.adminEntry(e.Name()), "locked")); err == nil && strings.TrimSpace(string(raw)) == notSavedLock {
			ids = append(ids, e.Name())
		}
	}
	return ids
}

// saveCommits gives a ref to every commit that only the HEAD of one of these entries names, and
// returns those commits, and for each entry whose commit is not safe the reason. One bad commit
// does not stop the others. A dry run writes nothing; savedRefBlocked is what it foresees.
func saveCommits(guard *pathGuard, dir string, ids []string, dryRun bool) (saved []string, failed map[string]error) {
	failed = map[string]error{}
	byHead := map[string][]string{}
	for _, id := range ids {
		// A branch keeps its commits without the entry. A HEAD that is missing, empty or garbled,
		// or on a branch without a commit, names nothing to save.
		raw, err := os.ReadFile(filepath.Join(guard.adminEntry(id), "HEAD"))
		if head := strings.ToLower(strings.TrimSpace(string(raw))); isFullSHA(head) {
			byHead[head] = append(byHead[head], id)
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			failed[id] = err
		}
	}
	fail := func(head string, err error) {
		for _, id := range byHead[head] {
			failed[id] = err
		}
	}
	var asks [][]string
	for head := range byHead {
		asks = append(asks, []string{head})
	}
	slices.SortFunc(asks, slices.Compare)
	loose, errs := looseCommits(dir, asks)
	var updates []string
	for i, ask := range asks {
		head := ask[0]
		if errs[i] != nil {
			fail(head, errs[i])
		} else if loose[head] {
			if dryRun {
				if err := savedRefBlocked(guard, head); err != nil {
					fail(head, err)
					continue
				}
			}
			saved = append(saved, head)
			updates = append(updates, "create "+savedRefs+head+" "+head)
		}
	}
	if len(saved) == 0 || dryRun {
		return saved, failed
	}
	// One transaction, and only if it fails one for each.
	if _, err := runGitStdin(dir, updates, "update-ref", "--stdin"); err != nil {
		all := saved
		saved = nil
		for i, head := range all {
			if len(all) > 1 {
				_, err = runGitStdin(dir, updates[i:i+1], "update-ref", "--stdin")
			}
			if err != nil {
				// Another prune may have written the same ref meanwhile.
				if again, errs := looseCommits(dir, [][]string{{head}}); errs[0] != nil || again[head] {
					fail(head, err)
					continue
				}
			}
			saved = append(saved, head)
		}
	}
	return saved, failed
}

// looseCommits says which of the commits in asks are on no branch, tag or remote and have no
// saved ref. errs has an entry for each of asks: why git could not tell. One that git cannot
// answer does not stop the others.
//
// Other refs do not count: deskmerge deletes its temporary ones. A local branch does, because the
// branch clean-up deletes one only when all of its changes are on origin/main. A commit that is
// no longer in the store is not loose: nothing of it is left to lose.
func looseCommits(dir string, asks [][]string) (loose map[string]bool, errs []error) {
	loose, errs = map[string]bool{}, make([]error, len(asks))
	ask := func(commits []string) error {
		if len(commits) == 0 {
			return nil
		}
		out, err := runGitStdin(dir, commits, "rev-list", "--ignore-missing", "--stdin",
			"--not", "--branches", "--tags", "--remotes", "--glob="+savedRefs+"*")
		for sha := range strings.FieldsSeq(out) {
			loose[sha] = true
		}
		return err
	}
	if err := ask(slices.Concat(asks...)); err != nil {
		for i := range asks {
			if len(asks) > 1 {
				err = ask(asks[i])
			}
			errs[i] = err
		}
	}
	return loose, errs
}

// savedRefBlocked is why git cannot write the saved ref of this commit, as far as a dry run can
// tell from the files.
func savedRefBlocked(guard *pathGuard, sha string) error {
	parent := filepath.Dir(savedRefs) // without the slash at its end
	for _, ref := range []string{filepath.Dir(parent), parent} {
		if fi, err := os.Lstat(filepath.Join(guard.commonDir, ref)); err == nil && fi.Mode().IsRegular() {
			return fmt.Errorf("there is a ref named %s, so git can write none below it", filepath.ToSlash(ref))
		}
	}
	lock := filepath.Join(guard.commonDir, savedRefs+sha+".lock")
	if _, err := os.Lstat(lock); err == nil {
		return fmt.Errorf("%s exists: git is writing that ref, or a crash left the file", lock)
	}
	return nil
}

// runGitStdin is runGit with lines on the child's standard input.
func runGitStdin(dir string, lines []string, args ...string) (string, error) {
	stdout, _, err := runGitCall(deskkit.ToolCall{Args: args, Dir: dir, Start: func(name string, args ...string) *exec.Cmd {
		cmd := execCommand(name, args...)
		cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
		return cmd
	}})
	return stdout, err
}

// savedCommitsLine tells the owner how many saved commits there are and what to do with them,
// "" when there are none. now is how many of them this run saved, or would save in a dry run.
func savedCommitsLine(dir string, now int, dryRun bool) string {
	out, err := runGit(dir, "for-each-ref", "--format=%(objectname)", savedRefs)
	if err != nil {
		return "could-not-check for saved commits: " + errText(err)
	}
	total := len(strings.Fields(out))
	if total == 0 && now == 0 {
		return ""
	}
	verb := "saved now"
	if dryRun {
		verb = "would be saved now"
	}
	return fmt.Sprintf("commits of lost worktrees: %d saved, %d %s. `git log --no-walk --glob='%s*'` lists them, "+
		"`git branch <name> <commit>` takes one up, `git update-ref -d %s<commit>` deletes one", total, now, verb, savedRefs, savedRefs)
}
