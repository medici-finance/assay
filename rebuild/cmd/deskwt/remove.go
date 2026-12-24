package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/cli"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func beforeRemove(dir, rt string) error {
	_, err := kit.RunHook(kit.HookBeforeRemove, kit.HookEnv{RunKey: filepath.Base(rt), Worktree: rt, Repo: slugOrEmpty(dir)})
	return err
}

func (a *act) remove() error {
	path, named := a.args[0], a.String("claim-repo")
	if named != "" && !kit.ValidRepoSlug(named) {
		return &kit.DeskError{Code: cli.ExitUsage, Msg: fmt.Sprintf("deskwt remove: --claim-repo takes <owner>/<name>, got %q", named)}
	}
	if a.Bool("dry-run") {
		return a.planOnly(kit.HookBeforeRemove, "remove "+path)
	}
	dir, err := workingDir()
	if err != nil {
		return err
	}
	r, err := openRepo(dir)
	if err != nil {
		return err
	}
	rt, err := r.check(path)
	if err != nil {
		return err
	}
	set, err := r.registered()
	if err != nil {
		return err
	}
	if !set[rt] {
		return kit.Refused("refused: " + path + " is not a registered worktree (`git worktree list`)")
	}
	if _, err := os.Lstat(filepath.Join(rt, ".git")); !os.IsNotExist(err) {
		admin, err := r.ownAdmin(rt)
		if err != nil {
			return err
		}
		if hasReceipt(admin) {
			if here := resolved(dir); here == rt || inside(here, rt) {
				return kit.Refused("cannot retire the current review checkout")
			}
			if why := r.history().retire(rt, admin, "", minIdle, false); why != "" {
				return kit.Refused("review retirement held: " + why)
			}
			a.row.Repo, a.row.Detail = slugOrEmpty(dir), reviewRetired
			fmt.Println(reviewRetired)
			return nil
		}
		if a.row.Detail, err = a.removeTree(r, rt, named); err != nil {
			return err
		}
	} else {
		if a.row.Detail, err = r.removeHusk(rt); err != nil {
			return err
		}
		a.row.Repo = slugOrEmpty(dir)
	}
	note, err := r.dropParent(rt)
	a.row.Detail += note
	if err != nil {
		return err
	}
	fmt.Println("removed " + path)
	return nil
}

// mustBePushed refuses a worktree whose contents or commits exist nowhere else. detached judges one that is on no branch.
func mustBePushed(rt, what string, detached func() error) error {
	dirty, err := trackedChanges(rt)
	if err != nil {
		return err
	}
	if dirty != "" {
		return kit.Refused("refused: " + what + " has uncommitted TRACKED changes — commit or discard them first:\n" + dirty)
	}
	checkout, err := git.Open(rt)
	branch := ""
	if err == nil {
		branch, err = branchOf(checkout)
	}
	if err != nil {
		return kit.Unverifiable("cannot resolve the worktree's branch", err)
	}
	if branch == "" {
		return detached()
	}
	upstream, err := checkout.Upstream()
	if err != nil {
		return kit.Refused("refused: branch " + branch + " has no upstream (cannot prove its commits are pushed) — refusing to remove")
	}
	ahead, err := checkout.AheadCount(upstream, "HEAD")
	if err != nil {
		return kit.Unverifiable("cannot count unpushed commits", err)
	}
	if ahead != 0 {
		return kit.Refusedf("refused: branch %s has %d unpushed commit(s) ahead of its upstream — refusing to remove", branch, ahead)
	}
	return nil
}

// branchOf is "" on a detached HEAD.
func branchOf(checkout *git.Repo) (string, error) {
	branch, err := checkout.Branch()
	if branch == "HEAD" {
		branch = ""
	}
	return branch, err
}

func detachedOnRemote(rt string) error {
	const what = "cannot resolve the detached HEAD commit"
	checkout, err := git.Open(rt)
	if err != nil {
		return kit.Unverifiable(what, err)
	}
	head, err := checkout.Resolve("HEAD")
	if err != nil {
		return kit.Unverifiable(what, err)
	}
	refs, err := checkout.RefsContaining(head, "refs/remotes/")
	if err != nil {
		return kit.Unverifiable("cannot check whether the detached HEAD commit is present on any remote", err)
	}
	if len(refs) == 0 {
		return kit.Refused("refused: worktree is in detached HEAD whose commit is on no remote (cannot prove it is pushed) — refusing to remove")
	}
	return nil
}

func (a *act) removeTree(r *repo, rt, named string) (detail string, err error) {
	if err := mustBePushed(rt, "worktree", func() error { return detachedOnRemote(rt) }); err != nil {
		return "", err
	}
	locks, err := r.locks()
	if err != nil {
		return "", err
	}
	reason, locked := locks[rt]
	c, err := r.claimOf(rt, named)
	if err != nil {
		return "", err
	}
	if c.holds() {
		if c.state == claimUnknown {
			return "", kit.Unverifiable("cannot remove "+rt+": "+c.why, nil)
		}
		return "", kit.Refused("refused: " + rt + " belongs to a live dispatched run: " + c.why +
			" — release the claim first, or let `deskwt prune --reap-dead-sessions` clear it after release")
	}
	detail = "removed " + rt
	if locked {
		mine, why := r.callersLock(rt, reason, false)
		if !mine && c.released() && strings.TrimSpace(reason) != addLock {
			mine, why = true, c.why
		}
		if !mine {
			return "", lockedByOther(rt, reason, why)
		}
		status, err := fullStatus(rt)
		if err != nil {
			return "", kit.Unverifiable("cannot check "+rt+" for untracked files before retiring its lock", err)
		}
		if rows := strings.Trim(status, "\r\n"); strings.TrimSpace(rows) != "" {
			return "", kit.Refused("refused: " + rt + " holds untracked or uncommitted files that removing it would delete — commit or move them first:\n" +
				firstRows(rows, 10))
		}
		detail += "; lock retired: " + why
	}
	if c.released() {
		if why := r.retaken(c); why != "" {
			return "", kit.Unverifiable("cannot remove "+rt+": "+why, nil)
		}
	}
	a.row.Repo = slugOrEmpty(r.dir)
	if err := beforeRemove(r.dir, rt); err != nil {
		say("before_remove hook failed (deletion proceeds): %v", err)
	}
	if locked {
		if err := r.unlock(rt); err != nil {
			return "", kit.Unverifiable("could not unlock "+rt+" before removing it", err)
		}
	}
	err = r.deleteWorktree(rt)
	if err != nil && locked {
		left := *r
		left.dir = r.after([]string{rt})
		if failed := left.lock(reason, rt); failed != nil {
			return "", kit.Unverifiable("could not remove "+rt+" and could not restore its lock: "+err.Error(), failed)
		}
		say("removal failed; the original lock on %s was restored", rt)
	}
	return detail, err
}

func lockedByOther(rt, reason, why string) error {
	return kit.Refused("refused: " + rt + " is locked (" + quoteReason(reason) + ") and " + why)
}

func firstRows(rows string, n int) string {
	lines := strings.Split(rows, "\n")
	if len(lines) <= n {
		return rows
	}
	return fmt.Sprintf("%s\n... and %d more (git status --porcelain)", strings.Join(lines[:n], "\n"), len(lines)-n)
}

// removeHusk clears the entry of a worktree that has no .git file, if its directory is empty or gone.
func (r *repo) removeHusk(rt string) (detail string, err error) {
	entries, err := os.ReadDir(rt)
	gone := os.IsNotExist(err)
	switch {
	case len(entries) > 0 && err == nil:
		return "", kit.Unverifiable(fmt.Sprintf("refused: %s has no .git link and its directory holds %d entr(ies) — remove only clears an EMPTY "+
			"husk, because those files exist nowhere else; inspect and clear the directory by hand first", rt, len(entries)), nil)
	case err != nil && !gone:
		return "", kit.Unverifiable("cannot read the husk directory "+rt, err)
	}
	if !gone {
		users, err := openIn(rt)
		if err != nil {
			return "", kit.Unverifiable("cannot prove no process holds "+rt+" open (could-not-check): "+err.Error(), err)
		}
		if len(users) > 0 {
			return "", kit.Refused("refused: " + rt + " is held open by process(es) " + strings.Join(users, ", "))
		}
	}
	if err := r.mustKeepHead(rt, "cannot clear the registration of "+rt, "refused: "); err != nil {
		return "", err
	}
	locks, err := r.locks()
	if err != nil {
		return "", err
	}
	reason, locked := locks[rt]
	retired := ""
	if locked {
		ok, why := r.callersLock(rt, reason, true)
		if !ok {
			return "", lockedByOther(rt, reason, why)
		}
		retired = "; lock retired: " + why
	}
	if !gone {
		if err := beforeRemove(r.dir, rt); err != nil {
			say("before_remove hook failed (deletion proceeds): %v", err)
		}
	}
	if locked {
		if err := r.unlock(rt); err != nil {
			return "", kit.Unverifiable("could not unlock the husk registration "+rt, err)
		}
	}
	if err := r.mustDeregister(rt); err != nil {
		if locked {
			if failed := r.lock(reason, rt); failed != nil {
				return "", kit.Unverifiable("could not clear the husk registration and could not restore its lock: "+err.Error(), failed)
			}
			say("clearing failed; the original lock on %s was restored", rt)
		}
		return "", err
	}
	shape := "directory already gone"
	if !gone {
		shape = "empty husk"
		if err := os.Remove(rt); err != nil && !os.IsNotExist(err) {
			say("registration cleared but the empty directory %s was not removed: %v", rt, err)
		}
	}
	return "cleared registration of " + rt + " (" + shape + ", no .git link)" + retired, nil
}

// openIn lists the processes that have a directory open.
func openIn(rt string) ([]string, error) {
	const limit = 10 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	out, err := exec.CommandContext(ctx, "lsof", "-t", "--", rt).Output()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("lsof timed out after %s", limit)
	}
	users := strings.Fields(string(out))
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 && len(users) == 0 && strings.TrimSpace(string(exit.Stderr)) == "" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return users, nil
}

// mustKeepHead refuses to drop the entry of a worktree that is gone while its HEAD may be a commit that nothing else holds.
func (r *repo) mustKeepHead(rt, unknown, refused string) error {
	admin, err := r.index().confirm(rt)
	if err != nil {
		return err
	}
	hold := r.headHold(r.dir, admin, func(head string) string {
		checkout, err := git.Open(r.dir)
		if err != nil {
			return unread + "cannot open the repository to prove the detached HEAD is on a remote: " + err.Error()
		}
		refs, err := checkout.RefsContaining(head, "refs/remotes/")
		if err != nil {
			return unread + "cannot check whether the detached HEAD is on a remote: " + err.Error()
		}
		if len(refs) == 0 {
			return "detached HEAD " + head[:12] + " is on no remote-tracking ref" + wouldStrand
		}
		return ""
	})
	switch {
	case strings.HasPrefix(hold, unread):
		return kit.Unverifiable(unknown+": "+hold, nil)
	case hold != "":
		return kit.Refused(refused + hold)
	}
	return nil
}

const wouldStrand = " — clearing the registration would strand possibly-unpushed commits"

// check is one line of the report on a worktree that holds a branch. state is one of these three.
type check struct{ name, state, why string }

const (
	pass    = "pass"
	failed  = "FAIL"
	unknown = "could-not-check"
)

// holderReport tells whoever wants a branch whether the worktree that has it could be removed. ownClaim is the caller's.
func (r *repo) holderReport(holder, ownClaim string) string {
	const kept, stranded = "\nHolder kept:", "\nStranded holder:"
	rt, err := r.check(holder)
	if err != nil {
		out := kept + " `deskwt remove` does not accept " + holder + ", so no removal is offered (" + err.Error() + ")."
		rt = resolvedAbs(holder)
		if locks, err := r.locks(); err == nil && r.strandedLock(locks, rt) && judgeStranded(rt).why == "" {
			out += stranded + " " + rt + " is clean, its HEAD equals its upstream, and its lock names no session. No desk verb removes a tree " +
				"outside the sanctioned prefixes; `deskwt stranded` prints the git commands a person runs to clear it."
		}
		return out
	}
	out := "\nHolder safety check of " + rt + " (read only; nothing was changed):"
	var open []string
	for _, c := range []check{cleanCheck(rt), pushedCheck(rt), r.unlockedCheck(rt), r.claimCheck(rt, ownClaim)} {
		out += "\n  " + c.name + ": " + c.state
		if c.why != "" {
			out += " (" + c.why + ")"
		}
		if c.state != pass {
			open = append(open, c.name)
		}
	}
	if open != nil {
		return out + kept + " not proven: " + strings.Join(open, ", ") + ". Do not remove that worktree until each of these is resolved."
	}
	return out + "\nAll four holder checks passed. These checks do not show whether a process is still working there; once none is, run this from a " +
		"checkout of this repository and then re-dispatch:\n  deskwt remove " + rt
}

func cleanCheck(rt string) check {
	tracked, err := trackedChanges(rt)
	status, op := "", ""
	if err == nil {
		status, err = fullStatus(rt)
	}
	if err == nil {
		if tracked != "" || strings.TrimSpace(status) != "" {
			return check{"clean", failed, "uncommitted or untracked changes"}
		}
		op, err = operation(rt)
	}
	switch {
	case err != nil:
		return check{"clean", unknown, err.Error()}
	case op != "":
		return check{"clean", failed, "it has " + op}
	}
	return check{"clean", pass, ""}
}

func pushedCheck(rt string) check {
	const name = "head pushed"
	checkout, err := git.Open(rt)
	if err != nil {
		return check{name, unknown, err.Error()}
	}
	upstream, err := checkout.Upstream()
	if err != nil {
		return check{name, failed, "its branch has no upstream, so its commits cannot be proven pushed"}
	}
	ahead, err := checkout.AheadCount(upstream, "HEAD")
	switch {
	case err != nil:
		return check{name, unknown, err.Error()}
	case ahead != 0:
		return check{name, failed, strconv.Itoa(ahead) + " commit(s) ahead of " + upstream}
	}
	return check{name, pass, "0 commits ahead of " + upstream}
}

func (r *repo) unlockedCheck(rt string) check {
	locks, err := r.locks()
	if err != nil {
		return check{"unlocked", unknown, err.Error()}
	}
	if reason, locked := locks[rt]; locked {
		return check{"unlocked", failed, "locked " + quoteReason(reason)}
	}
	return check{"unlocked", pass, ""}
}

func (r *repo) claimCheck(rt, own string) check {
	const name = "claim free"
	c, err := r.claimOf(rt, "")
	switch {
	case err != nil:
		return check{name, unknown, err.Error()}
	case c.key == "":
		return check{name, unknown, "it records no dispatch run key (assay.runKey), so there is no claim to read"}
	case c.state == claimUnknown:
		return check{name, unknown, strings.TrimPrefix(c.why, unread)}
	case c.state == claimFree:
		return check{name, pass, c.why}
	case c.key == own && c.remote == "origin":
		return check{name, pass, "dispatch claim " + c.key + " is the one this resume holds"}
	}
	return check{name, failed, c.why}
}
