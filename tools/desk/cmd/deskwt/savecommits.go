package main

// savecommits.go — a name for the commits that a repo-wide `git worktree prune` would lose.
//
// git drops the registration of every worktree whose .git file is gone, all at once and
// without a look at what it held. The entry's HEAD can be the only thing that names a commit:
// a detached HEAD whose commit is on no branch, tag or remote. So before every prune in this
// tool such a commit gets a ref under savedRefs, and then git prunes as it always did. Which
// entries go is git's own answer, so nothing here deletes an entry. When the commits cannot be
// saved, that prune does not run.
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

// commitsNotSaved is why a prune did not run. It is no failure of git's prune: a sweep reports
// it and goes on.
type commitsNotSaved struct{ cause error }

func (e *commitsNotSaved) Error() string {
	return "no missing worktree is pruned, because a commit that is on no branch, tag or remote could be lost: " + e.cause.Error()
}
func (e *commitsNotSaved) Unwrap() error { return e.cause }

// pruneRegistrations is the repo-wide `git worktree prune`, with the commits saved first. It
// returns how many entries were dropped and which commits were saved, or would be in a dry run.
// removed are the trees the caller has just deleted: its own gates have proven their commits safe.
//
// An entry that breaks between git's dry run and its prune is dropped unsaved, as every entry was
// before. An entry that comes back in that time stays: git looks again.
func pruneRegistrations(guard *pathGuard, dir string, removed []string, dryRun bool) (pruned int, saved []string, err error) {
	ids, err := bookkeepingPrune(dir, true)
	if err != nil || len(ids) == 0 { // nothing to drop: git has nothing to do
		return 0, nil, err
	}
	var admins []string
	for _, id := range ids {
		admin := filepath.Join(guard.commonDir, "worktrees", id)
		if link, _ := os.ReadFile(filepath.Join(admin, "gitdir")); !slices.Contains(removed, resolvePath(filepath.Dir(strings.TrimSpace(string(link))))) {
			admins = append(admins, admin)
		}
	}
	if saved, err = saveCommits(dir, admins, dryRun); err != nil {
		return 0, nil, err
	}
	if dryRun {
		return len(ids), saved, nil
	}
	ids, err = bookkeepingPrune(dir, false)
	return len(ids), saved, err
}

// saveCommits gives a ref to every commit that only the HEAD of one of these admin entries
// names, all in one transaction, and returns those commits. A dry run writes nothing.
func saveCommits(dir string, admins []string, dryRun bool) ([]string, error) {
	var heads []string
	asked := map[string]bool{}
	for _, admin := range admins {
		// A branch keeps its commits without the entry. A HEAD that is missing, empty or garbled,
		// or on a branch without a commit, names nothing to save.
		raw, err := os.ReadFile(filepath.Join(admin, "HEAD"))
		if head := strings.ToLower(strings.TrimSpace(string(raw))); isFullSHA(head) {
			heads = append(heads, head)
			asked[head] = true
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			return nil, &commitsNotSaved{err}
		}
	}
	if len(heads) == 0 {
		return nil, nil
	}
	// Other refs do not count: deskmerge deletes its temporary ones. A local branch does, because
	// the branch clean-up deletes one only when all of its changes are on origin/main. A commit
	// that is no longer in the store has nothing to save.
	loose, err := runGitStdin(dir, heads, "rev-list", "--ignore-missing", "--stdin",
		"--not", "--branches", "--tags", "--remotes", "--glob="+savedRefs+"*")
	if err != nil {
		return nil, &commitsNotSaved{err}
	}
	var saved, updates []string
	for sha := range strings.FieldsSeq(loose) {
		if asked[sha] {
			saved = append(saved, sha)
			updates = append(updates, "update "+savedRefs+sha+" "+sha)
		}
	}
	if len(saved) == 0 || dryRun {
		return saved, nil
	}
	if _, err := runGitStdin(dir, updates, "update-ref", "--stdin"); err != nil {
		return nil, &commitsNotSaved{err}
	}
	return saved, nil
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
