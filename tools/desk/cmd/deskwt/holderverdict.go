package main

import (
	"fmt"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// The safety report on a worktree that holds the branch `add` was asked for (#4827).
//
// A session that died leaves its worktree on the PR branch, and the resume of that PR is
// refused. The refusal is right and stays: `add` removes, unlocks and resets nothing. What it
// adds is the evidence an operator otherwise collects by hand, for that ONE holder: clean,
// head pushed, unlocked, dispatch claim free. Only when all four pass does it print the
// `deskwt remove` line, and `remove` then applies its own gates again before deleting.
// A check that cannot be made counts against the holder, exactly like one that failed.
//
// The checks are the ones `remove` and --adopt-run already use, with one bar higher than
// `remove`'s for an unlocked tree: untracked files and an operation in progress count as
// not clean. None of them shows whether a process still has the directory open.

const (
	checkPass    = "pass"
	checkFail    = "FAIL"
	checkUnknown = "could-not-check"
)

type holderCheck struct{ name, state, why string }

func (c holderCheck) line() string {
	if c.why == "" {
		return c.name + ": " + c.state
	}
	return c.name + ": " + c.state + " (" + c.why + ")"
}

// holderReport is the text appended to a held-branch refusal. ownClaim is the claim key the
// caller holds (--adopt-run), "" outside a resume.
func holderReport(guard *pathGuard, dir, holder, ownClaim string) string {
	rt, err := guard.check(holder)
	if err != nil {
		return "\n" + deskkit.HolderKeptMarker + " `deskwt remove` does not accept " + holder +
			", so no removal is offered (" + errText(err) + ")." + strandedHolderLine(guard, dir, holder)
	}
	out := "\nHolder safety check of " + rt + " (read only; nothing was changed):"
	var unproven []string
	for _, c := range []holderCheck{
		holderClean(guard.commonDir, rt),
		holderPushed(rt),
		holderUnlocked(guard, dir, rt),
		holderClaimFree(guard, dir, rt, ownClaim),
	} {
		out += "\n  " + c.line()
		if c.state != checkPass {
			unproven = append(unproven, c.name)
		}
	}
	if len(unproven) > 0 {
		return out + "\n" + deskkit.HolderKeptMarker + " not proven: " + strings.Join(unproven, ", ") +
			". Do not remove that worktree until each of these is resolved."
	}
	return out + "\n" + deskkit.HolderRemovableMarker + ". These checks do not show whether a process is still " +
		"working there; once none is, run this from a checkout of this repository and then re-dispatch:" +
		"\n  deskwt remove " + deskkit.ShellQuote(rt)
}

func holderClean(common, rt string) holderCheck {
	const name = "clean"
	tracked, err := dirtyTracked(rt)
	if err != nil {
		return holderCheck{name, checkUnknown, errText(err)}
	}
	status, err := targetGitStatus(common, rt)
	if err != nil {
		return holderCheck{name, checkUnknown, errText(err)}
	}
	if tracked != "" || strings.TrimSpace(status) != "" {
		return holderCheck{name, checkFail, "uncommitted or untracked changes"}
	}
	// The status above does not enter a submodule, so one in use is not known to be clean.
	if admin, err := linkedAdminDir(common, rt); err != nil {
		return holderCheck{name, checkUnknown, errText(err)}
	} else if index, _, err := readLooseIndex(common, admin, rt); err != nil {
		return holderCheck{name, checkUnknown, errText(err)}
	} else if len(index.submodules) > 0 {
		return holderCheck{name, checkFail, "a submodule is checked out: " + nameSome(index.submodules)}
	}
	op, err := operationInProgress(rt)
	if err != nil {
		return holderCheck{name, checkUnknown, errText(err)}
	}
	if op != "" {
		return holderCheck{name, checkFail, "it has " + op}
	}
	return holderCheck{name, checkPass, ""}
}

// holderPushed is `remove`'s pushed-work gate for a tree on a branch.
func holderPushed(rt string) holderCheck {
	const name = "head pushed"
	repo, err := gitcore.Open(rt)
	if err != nil {
		return holderCheck{name, checkUnknown, errText(err)}
	}
	upstream, err := repo.UpstreamRef()
	if err != nil {
		return holderCheck{name, checkFail, "its branch has no upstream, so its commits cannot be proven pushed"}
	}
	ahead, err := repo.AheadCount(upstream, "HEAD")
	if err != nil {
		return holderCheck{name, checkUnknown, errText(err)}
	}
	if ahead != 0 {
		return holderCheck{name, checkFail, fmt.Sprintf("%d commit(s) ahead of %s", ahead, upstream)}
	}
	return holderCheck{name, checkPass, "0 commits ahead of " + upstream}
}

func holderUnlocked(guard *pathGuard, dir, rt string) holderCheck {
	const name = "unlocked"
	locked, err := guard.lockedWorktrees(dir)
	if err != nil {
		return holderCheck{name, checkUnknown, errText(err)}
	}
	if reason, ok := locked[rt]; ok {
		return holderCheck{name, checkFail, "locked " + lockReasonText(reason)}
	}
	return holderCheck{name, checkPass, ""}
}

// holderClaimFree reads the holder's own dispatch claim the way `remove` does. A resume holds
// ownClaim by the time `add` runs and claims are exclusive, so a holder stamped with that key
// belongs to a run that is over. A tree with no run key has no claim to read: not proven.
func holderClaimFree(guard *pathGuard, dir, rt, ownClaim string) holderCheck {
	const name = "claim free"
	claim, err := claimForRemove(guard, dir, rt, "")
	switch {
	case err != nil:
		return holderCheck{name, checkUnknown, errText(err)}
	case claim.key == "":
		return holderCheck{name, checkUnknown, "it records no dispatch run key (assay.runKey), so there is no claim to read"}
	case claim.state == claimUnknown:
		return holderCheck{name, checkUnknown, strings.TrimPrefix(claim.why, checkUnknown+": ")}
	case claim.state == claimFree:
		return holderCheck{name, checkPass, claim.why}
	case claim.key == ownClaim && claim.remote == originRemote:
		return holderCheck{name, checkPass, "dispatch claim " + claim.key + " is the one this resume holds"}
	}
	return holderCheck{name, checkFail, claim.why}
}
