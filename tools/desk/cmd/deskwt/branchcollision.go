package main

import (
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Local-branch collisions on `deskwt add`.
//
// `git worktree add --track -b <br> <path> <base>` fails outright when a local branch of
// that name already exists — and every worktree of a repo shares ONE refs store, so a
// branch left behind by an abandoned dispatch (git worktree remove does NOT delete the
// branch it was checked out on) blocks every later dispatch that derives the same branch
// name. Before this file, that arrived as a bare "git worktree add failed" with git's
// stderr trailing behind the tool's own config echo, which reads as a stuck claim rather
// than as a stray ref, and the operator had to shell out to raw git to learn the cause.
//
// The collision has exactly three shapes, and they are NOT one failure:
//
//   - the branch is checked out in another registered worktree — that worktree OWNS it,
//     so this is a refusal (5) that names the path and reports the holder's safety checks
//     (holderverdict.go);
//   - the branch is checked out nowhere but carries commits its comparison ref does not —
//     unfinished work, so this too is a refusal (5) that names the count;
//   - the branch is checked out nowhere and is 0 commits ahead of its comparison ref —
//     a leftover ref carrying nothing, so it is RECLAIMED (deleted, then recreated by the
//     ordinary `worktree add`) with an audit line saying so.
//
// The delete is `git update-ref -d <ref> <sha>`: a compare-and-delete against the sha the
// 0-ahead proof was taken on, so a branch that moved between the proof and the delete is
// not deleted at all. That is deliberately weaker than `git branch -D` — this tool has no
// force verb anywhere, and the tool's OWN proof (0 ahead, held by nobody) is the safety
// gate, exactly as it is on the remove path.

// branchHolders maps a full branch ref (refs/heads/<name>) to the RESOLVED path of the
// registered worktree that has it checked out, for every worktree of the repo rooted at
// dir. A worktree in detached HEAD contributes nothing. A git error propagates so callers
// fail CLOSED — an unreadable worktree list is never read as "nobody holds it", because
// that reading is the one that would delete a branch out from under a live worktree.
//
// A `prunable` entry is NOT a holder. `git worktree list --porcelain` marks an entry
// `prunable <reason>` when its directory is gone (git ≥ 2.36) — the commonest way a
// dispatch dies is `rm -rf` of the worktree dir without `git worktree remove`, which leaves
// exactly such an entry still "on" its branch. That is stale bookkeeping, not a live owner:
// counting it as a holder makes `reclaimStaleBranch` refuse and name a path that no longer
// exists, so the operator clears the branch by hand and bypasses the 0-ahead proof. The
// bookkeeping entry itself is `deskwt prune`'s to drop (`git worktree prune`); the branch
// question is answered here by ignoring it. A `locked` attribute on a prunable entry does
// not change this — the lock protects a directory that is gone; the branch proof stays the
// 0-ahead check. The parse is deferred to end-of-entry because git emits the `branch` line
// BEFORE the `prunable` attribute line, so the attribute is not yet seen when the ref is
// read; each `worktree` line (and end of input) flushes the entry accumulated so far, which
// also keeps a `prunable` reading from leaking across into the next, live, entry.
func branchHolders(dir string) (map[string]string, error) {
	out, err := runGit(dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, deskkit.Unverifiable("cannot read `git worktree list` to find which worktree holds a branch", err)
	}
	holders := make(map[string]string)
	var curPath, curRef string
	var curPrunable bool
	flush := func() {
		if curPath != "" && curRef != "" && !curPrunable {
			holders[curRef] = curPath
		}
		curPath, curRef, curPrunable = "", "", false
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush() // close the previous entry before starting a new one
			curPath = resolvePath(strings.TrimSpace(strings.TrimPrefix(line, "worktree ")))
		case strings.HasPrefix(line, "branch "):
			curRef = strings.TrimSpace(strings.TrimPrefix(line, "branch "))
		case line == "prunable" || strings.HasPrefix(line, "prunable "):
			curPrunable = true
		}
	}
	flush() // close the final entry (no trailing `worktree` line follows it)
	return holders, nil
}

// resolveComparisonRef picks the ref a candidate stale branch is measured against, in this
// order: the branch's OWN remote counterpart (refs/remotes/<its remote>/<its own name>)
// when that resolves, else its configured upstream when THAT resolves, else the --base the
// caller asked to branch from.
//
// WHY THE OWN COUNTERPART COMES FIRST. A branch this tool created was made with
// `worktree add --track -b <br> … <base>`, so its configured upstream is the ref it was cut
// FROM — the mainline — and stays the mainline even after its work is pushed to
// `refs/remotes/origin/<br>`. Measuring against that upstream measures against main, and
// every real feature branch is ahead of main by construction: a branch byte-identical to
// its own pushed counterpart read as "unfinished work, not a leftover" and the collision
// was refused permanently, for the one case where reclaiming is provably safe. The branch's
// own counterpart is the ref that answers the question actually being asked — "does this
// branch carry anything that is not already safe on the forge?" — so it is consulted first,
// and the mainline is never the answer while it exists.
//
// The `<br>@{upstream}` arm is the SHORT branch name deliberately: git resolves @{upstream}
// only against a branch shorthand, and the full `refs/heads/<br>@{upstream}` spelling this
// code used before fails with `fatal: no such branch`, which made the whole upstream arm
// dead and silently collapsed every comparison onto --base.
//
// The --base fallback matters: a branch with neither a remote counterpart nor a resolvable
// upstream would otherwise be unmeasurable, and an unmeasurable branch is a permanently
// stuck dispatch — the exact failure this file exists to end. Reaching it means the branch
// has never been pushed under its own name, so whatever it carries beyond --base is by
// definition unpushed work and the refusal below is the right answer.
func resolveComparisonRef(dir, ref, base string) string {
	br := strings.TrimPrefix(ref, "refs/heads/")
	if own := ownRemoteRef(dir, br); own != "" {
		return own
	}
	up, err := runGit(dir, "rev-parse", "--abbrev-ref", "--symbolic-full-name", br+"@{upstream}")
	if err != nil || up == "" {
		return base
	}
	if _, verr := runGit(dir, "rev-parse", "--verify", "--quiet", up+"^{commit}"); verr != nil {
		return base
	}
	return up
}

// ownRemoteRef returns the branch's own same-named remote-tracking ref when it resolves to
// a commit, else "". The remote is the branch's configured one (`branch.<br>.remote`) when
// that names a plain remote, else `origin` — the name every desk checkout's forge remote
// carries. A configured value holding a URL rather than a remote NAME (git permits it) is
// ignored rather than pasted into a ref path.
func ownRemoteRef(dir, br string) string {
	remote := "origin"
	if r, err := runGit(dir, "config", "--get", "branch."+br+".remote"); err == nil {
		if r = strings.TrimSpace(r); r != "" && !strings.ContainsAny(r, "/:") {
			remote = r
		}
	}
	ref := "refs/remotes/" + remote + "/" + br
	if _, err := runGit(dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err != nil {
		return ""
	}
	return ref
}

// reclaimStaleBranch resolves a local-branch collision BEFORE `git worktree add -b` can
// hit it. It returns the audit note for a reclaim (empty when there was no collision to
// resolve), or the named refusal / unverifiable for the two shapes that are not this
// tool's to clear. It NEVER creates or moves a branch: the ordinary `worktree add` still
// does that, on the same argv it always did.
func reclaimStaleBranch(guard *pathGuard, dir, br, base string) (string, error) {
	ref := "refs/heads/" + br
	sha, err := runGit(dir, "rev-parse", "--verify", "--quiet", ref)
	if err != nil || sha == "" {
		// No such local branch: nothing collides, and `worktree add` proceeds untouched.
		return "", nil
	}

	holders, herr := branchHolders(dir)
	if herr != nil {
		return "", herr
	}
	if wt, held := holders[ref]; held {
		return "", deskkit.Refused(heldBranchRefusal(br, wt) + holderReport(guard, dir, wt, ""))
	}

	cmp := resolveComparisonRef(dir, ref, base)
	ahead, aerr := runGit(dir, "rev-list", "--count", cmp+".."+ref)
	if aerr != nil {
		return "", deskkit.Unverifiable("branch "+br+" already exists and no worktree holds it, but its commits ahead of "+
			cmp+" could not be counted — refusing to delete a branch whose contents cannot be proven redundant. "+
			"Inspect it (`git log "+deskkit.ShellQuote(cmp+".."+br)+"`) and delete it deliberately, or dispatch under a different --branch", aerr)
	}
	if ahead != "0" {
		return "", deskkit.Refused("refused: branch " + br + " already exists, is checked out in NO worktree, and carries " +
			ahead + " commit(s) not in " + cmp + " — that is unfinished work, not a leftover, so this tool will not " +
			"delete it. Push it, or delete it deliberately (`git branch -D " + deskkit.ShellQuote(br) + "`), or dispatch under a different --branch.")
	}

	// Proven: no worktree holds it, and it carries nothing cmp does not. Compare-and-delete
	// against the sha the proof was taken on — a branch that moved in between is left alone.
	// --no-deref: a hand-planted refs/heads SYMREF must be deleted as itself (or refused),
	// never dereferenced into deleting its TARGET — update-ref -d dereferences by default.
	if _, derr := runGit(dir, "update-ref", "-d", "--no-deref", ref, sha); derr != nil {
		return "", deskkit.Unverifiable("branch "+br+" is a stale leftover (0 commits ahead of "+cmp+
			", checked out in no worktree) but deleting its ref failed — it may have moved since the check", derr)
	}
	// Prove it is gone rather than assume the delete took.
	if still, serr := runGit(dir, "rev-parse", "--verify", "--quiet", ref); serr == nil && still != "" {
		return "", deskkit.Unverifiable("branch "+br+" still resolves after its ref was deleted", nil)
	}
	note := "reclaimed stale local branch " + br + " (was " + shortSHA(sha) + ", 0 commits ahead of " + cmp +
		", checked out in no worktree)"
	if cmp != base {
		// The ref is about to be recreated somewhere OTHER than the ref that proved it
		// redundant — safe (every commit it held is on cmp) but not silent: an operator
		// reading this line can see the branch was re-pointed and at what.
		note += "; it is recreated at " + base
	}
	return note, nil
}

// heldBranchRefusal is the one wording of "another worktree owns this branch", shared by
// the collision check and add's --adopt-run arm (which appends why it did not adopt).
func heldBranchRefusal(br, wt string) string {
	return "refused: branch " + br + " already exists and is CHECKED OUT in the worktree " +
		wt + " — that worktree owns it, so it is not a leftover. Finish and remove that worktree " +
		"(`deskwt remove " + deskkit.ShellQuote(wt) + "`), or dispatch this item under a different --branch."
}

// shortSHA abbreviates a full object id for a human-readable audit line, leaving anything
// that is not a full-length id untouched.
func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}
