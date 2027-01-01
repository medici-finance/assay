package main

// branchgc.go — prune's LOCAL-BRANCH GC pass (Step C).
//
// The defect this pass exists for: `deskwt prune` reaps worktrees and the forge reaps
// remote branches on merge, but nothing reaps the LOCAL branches a worktree leaves behind
// (git worktree remove does not delete the branch it was checked out on). They accumulate
// without bound — thousands per stream-root checkout, the overwhelming majority of them
// proven residue: work that is already on the remote mainline, kept only because no tool
// ever asked the question.
//
// The pass collects a branch ONLY when its content is provably on refs/remotes/origin/main,
// by one of two proofs:
//
//	merged — the branch tip is an ancestor of the remote mainline (every commit it ever
//	  carried is reachable from main). This is the same question Step B asks of a
//	  worktree's HEAD, answered from the sweep's ONE already-walked ancestor set, and it
//	  covers the "fresh handle, never used" case exactly: a branch zero commits ahead of
//	  its fork point has its tip == merge-base(tip, main), which is precisely "tip is an
//	  ancestor of main" — no separate check can distinguish it, so none is made.
//	cherry-clean — the squash-merge case: the tip is NOT an ancestor, but every unique
//	  commit's patch-id is already present in the mainline's history, so each change the
//	  branch made landed under a different commit sha. (See the patch-id note below for
//	  how this differs from `git cherry` and why.)
//
// The NEVER list is absolute: `main` and `master` are never candidates; a branch checked
// out in ANY registered worktree is never a candidate; a branch carrying at least one
// patch the mainline lacks is KEPT, always — this GC targets proven residue, not
// judgement calls; and any branch whose proof cannot be COMPLETED (an unreadable
// mainline, an uncountable patch set, a delete that fails) is kept and reported, because
// an unreadable gate is not a passed one.
//
// The checked-out NEVER rule is enforced by the HOLDER SET (`branchHolders`, from
// `git worktree list --porcelain`) and by nothing else. It is read twice: once to filter
// candidates before classification, and RE-READ immediately before each delete, because
// the whole classification of every earlier candidate sits between the first read and a
// given branch's delete — a worktree created on a to-be-collected branch inside that
// window is invisible to a single snapshot. NOTE: git's ref-update layer carries NO
// checked-out refusal for linked worktrees — `git update-ref -d` on a branch a worktree
// has checked out EXITS 0 and deletes the ref (that refusal belongs to `git branch -d`,
// which cannot delete the cherry-clean class). There is no git-level backstop here; the
// re-read before each delete is the guard, which is exactly why it exists.
//
// The delete is `git update-ref -d --no-deref <ref> <sha-at-proof>` — a compare-and-delete
// against the sha the proof was taken on, so a branch that moved between proof and delete
// is left alone; --no-deref so a hand-planted refs/heads SYMREF is deleted as itself (or
// refused), never dereferenced into its target. It is deliberately NOT `git branch -d`
// (that refuses the cherry-clean class it just proved safe, because -d asks about
// ancestry and a squash-merged branch is not an ancestor) and NEVER `-D`: this tool has
// no force verb anywhere, and the tool's OWN proof is the safety gate, exactly as on the
// add-collision reclaim path (branchcollision.go).
//
// Patch-id proof, and why not `git cherry`. `git cherry origin/main <branch>` answers the
// right question but pays for it per branch: it computes patch-ids over the mainline
// history SINCE THE FORK for every candidate, so a checkout carrying thousands of
// never-merged branches re-diffs the same mainline thousands of times per sweep. This pass
// computes the patch-id of each commit ONCE (`git log -p --no-merges | git patch-id
// --stable`), keeps it between sweeps, and compares the candidates' unique commits with the
// mainline's in memory; branchproof.go has those reads and why a kept answer never deletes. The one
// semantic difference from `git cherry` is deliberate and in the safe direction for the
// stated invariant: the comparison set is the WHOLE mainline history rather than
// since-the-fork, so a branch whose commit re-applies a change main landed before the fork
// point reads as clean — the patch IS provably in origin/main, which is exactly the
// content-preservation bar the pass holds itself to.
//
// Two fail-closed guards sit inside the cherry proof:
//
//   - a branch with a MERGE commit ahead of the mainline is held: merge commits have no
//     patch-id, so a patch-id proof cannot see content a merge introduced (an evil merge,
//     or a merge whose conflict resolution added content). One `git rev-list --parents`
//     per candidate answers "any merges ahead?" and lists the non-merge commits in the
//     same call.
//   - the branch-side patch-id count must EQUAL its unique non-merge commit count. A
//     commit whose diff yields no patch-id (an empty commit, an unparseable hunk) breaks
//     the equality and the branch is held: "every commit's patch-id is present" cannot be
//     proven for a commit whose patch-id could not be computed.
//
// Output discipline follows the desk noise-floor contract: a live sweep prints COUNTS per
// class on the one summary line (and any warnings); --dry-run prints the per-branch COLLECT
// plan — what would be deleted, with the proof class — and deletes nothing. The KEEP rows
// are deliberately NOT printed: a checkout that needs this pass can carry thousands of held
// branches, and their aggregate is the held counts on the summary line.

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// mainlineRef is the remote mainline, spelled FULLY QUALIFIED everywhere for the reason
// issue #885 gives at length: refs/heads/ wins gitrevisions disambiguation, so the bare
// short name `origin/main` can silently resolve to a stray local decoy branch.
const mainlineRef = "refs/remotes/origin/main"

// branchGCVerdict is the pass's judgement for ONE branch, and the unit the --dry-run plan
// is printed from. reason is filled in BOTH directions — a KEEP with no reason is
// indistinguishable from a branch the sweep never looked at.
type branchGCVerdict struct {
	name    string
	collect bool
	class   string // "merged" or "cherry-clean" — the proof that made it collectible
	reason  string
}

// planLine is one row of the --dry-run plan: verdict, branch, why.
func (v branchGCVerdict) planLine() string {
	verdict := "KEEP"
	if v.collect {
		verdict = "COLLECT"
	}
	return fmt.Sprintf("  %s branch %s — %s", verdict, v.name, v.reason)
}

// branchGCResult is the branch-GC pass's half of a sweep result. The counts are per class
// by design: the summary line is how an operator tells a draining refs store from a stuck
// one, and a single merged number could not say WHICH proof is doing the work.
type branchGCResult struct {
	ran          bool // false when --no-branches skipped the pass — a zero count would mislead
	only         bool // --branches-only: the worktree arms did not run this sweep
	merged       int  // collected: tip an ancestor of the remote mainline
	cherry       int  // collected: every unique commit's patch-id already on the mainline
	heldUnique   int  // kept: at least one patch the mainline does not have
	heldUnproven int  // kept: a proof could not be completed (fail closed)
	protected    int  // never candidates: main / master
	checkedOut   int  // never candidates: held by a registered worktree
	deleted      []string
	plan         []branchGCVerdict
	warns        []string
}

// collected is the total number of branches the pass dropped (or, under --dry-run, would
// drop) — the number the noop verdict and the summary headline need.
func (r branchGCResult) collected() int { return r.merged + r.cherry }

// held is every branch the pass looked at and KEPT, for whatever reason.
func (r branchGCResult) held() int {
	return r.heldUnique + r.heldUnproven + r.protected + r.checkedOut
}

// localBranch is one refs/heads/ entry: full ref, short name, and the sha it pointed at
// when enumerated (the sha every proof — and the compare-and-delete — is taken against).
type localBranch struct {
	ref      string
	name     string
	sha      string
	symbolic bool // the ref points at another ref, not at a commit
}

// listLocalBranches enumerates every local branch in ONE git call. A checkout that needs
// this pass carries thousands of them; per-branch resolution would be a process per ref.
// The enumerate runs through the package's single argv seam like every other git call.
func listLocalBranches(dir string) ([]localBranch, error) {
	out, err := forEachRef(dir, "%(refname)%09%(objectname)%09%(symref)", "refs/heads/")
	if err != nil {
		return nil, deskkit.Unverifiable("cannot enumerate local branches (git for-each-ref refs/heads/ failed)", err)
	}
	var branches []localBranch
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		ref, rest, _ := strings.Cut(line, "\t")
		sha, target, _ := strings.Cut(rest, "\t")
		branches = append(branches, localBranch{
			ref:      ref,
			name:     strings.TrimPrefix(ref, "refs/heads/"),
			sha:      sha,
			symbolic: target != "",
		})
	}
	return branches, nil
}

// branchCommitsAhead lists the commits in <mainline>..<rev> with their parents in ONE call
// (`git rev-list --parents`), returning the non-merge commit shas and whether ANY merge
// commit is ahead. The merge answer is a gate, not a statistic: a merge commit carries no
// patch-id, so a patch-id proof over the non-merge commits says nothing about content a
// merge introduced — a branch with one ahead is held, however clean its other commits are.
// Callers pass the candidate's ENUMERATED sha (not its live ref) so the answer refers to
// the same immutable position the compare-and-delete will.
func branchCommitsAhead(dir, rev string) (nonMerge []string, hasMerge bool, err error) {
	out, err := revList(dir, "", "--parents", mainlineRef+".."+rev)
	if err != nil {
		return nil, false, deskkit.Unverifiable(
			"cannot list "+rev+"'s commits ahead of "+mainlineRef, err)
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) > 2 { // commit + two or more parents = a merge
			hasMerge = true
			continue
		}
		nonMerge = append(nonMerge, fields[0])
	}
	return nonMerge, hasMerge, nil
}

// patchIDsForRange computes the set of patch-ids of every non-merge commit in <rangeSpec>
// by piping `git log -p` into `git patch-id --stable` — WITHOUT a shell: the two processes
// are joined by a real OS pipe whose ends are handed to the children as their stdout/stdin
// file descriptors, so no copy goroutine and no intermediate buffer exists at all. That
// choice is the hang guard, not a flourish: with a copied pipe (io.Pipe), a consumer that
// dies mid-stream leaves the producer's copy blocked on a reader that will never come and
// the sweep hangs with no timeout — on the desk-boot path. With an OS pipe, the parent
// closes its own ends right after both children start, so a dead patch-id leaves the pipe
// readerless and the NEXT write kills git log with SIGPIPE: a consumer crash surfaces as
// an ordinary Unverifiable error, never a hang. Both processes go through the package's
// single argv seam, so the recording tests (and the no-force-flag assertion) see them
// exactly as they see every other git call.
//
// --stable is spelled explicitly on every call: patch-id's default stability changed across
// git versions, and a set built under one algorithm compared against ids computed under the
// other would read every patch as absent — the fail-SAFE direction here (everything held),
// but a silently inert proof is still a defect, so the algorithm is pinned.
//
// The `--format=commit %H` line is LOAD-BEARING, not cosmetic. git patch-id ends one patch
// and starts the next at a `commit <sha>` line, not at a `diff --git` line: with an empty
// format the diffs of every commit in the range are summed into ONE patch-id, and the
// count check below (ids must equal the commit count) turns a formatting slip into every
// branch being held. This was found by a test, not by reading git's source — do not
// "simplify" the format away.
func patchIDsForRange(dir, rangeSpec string) (map[string]struct{}, error) {
	byCommit, err := patchIDPipe(dir, "", rangeSpec)
	if err != nil {
		return nil, err
	}
	ids := make(map[string]struct{}, len(byCommit))
	for _, id := range byCommit {
		ids[id] = struct{}{}
	}
	return ids, nil
}

// patchIDPipe is the pipeline itself: `git log <revs>` into `git patch-id --stable`, as commit
// -> patch-id. stdin, when not empty, is git log's.
//
// --full-index: the patch-id of a change to a binary file includes its blob names, which git
// otherwise shortens to a length that grows with the repository. A kept answer would then no
// longer match the same change diffed later. --encoding: under i18n.logOutputEncoding=UTF-16 the
// `commit` line would be one that patch-id cannot read, and no id would name its commit.
func patchIDPipe(dir, stdin string, revs ...string) (map[string]string, error) {
	logArgs := append([]string{"log", "--no-merges", "-p", "--full-index", "--encoding=UTF-8", "--format=commit %H"}, revs...)
	logCmd := execCommand("git", logArgs...)
	logCmd.Dir = dir
	if stdin != "" {
		logCmd.Stdin = strings.NewReader(stdin)
	}
	idCmd := execCommand("git", "patch-id", "--stable")
	idCmd.Dir = dir

	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, deskkit.Unverifiable("cannot open the log-to-patch-id pipe", err)
	}
	logCmd.Stdout = pw
	idCmd.Stdin = pr
	var idOut, logErrBuf, idErrBuf bytes.Buffer
	idCmd.Stdout = &idOut
	logCmd.Stderr = &logErrBuf
	idCmd.Stderr = &idErrBuf

	if err := idCmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return nil, deskkit.Unverifiable("cannot start git patch-id", err)
	}
	if err := logCmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		_ = idCmd.Wait()
		return nil, deskkit.Unverifiable("cannot start git log for the patch-id pass", err)
	}
	// The parent drops its own pipe ends IMMEDIATELY: afterwards the only writer is git
	// log and the only reader is git patch-id, so EOF propagates on producer exit and a
	// dead consumer costs the producer a SIGPIPE on its next write. Never reordered after
	// the Waits — closing late re-opens the hang this comment exists to foreclose.
	_ = pw.Close()
	_ = pr.Close()
	logErr := logCmd.Wait()
	idErr := idCmd.Wait()
	if logErr != nil {
		return nil, deskkit.Unverifiable("git log for the patch-id pass failed: "+
			strings.TrimSpace(logErrBuf.String()), logErr)
	}
	if idErr != nil {
		return nil, deskkit.Unverifiable("git patch-id failed: "+
			strings.TrimSpace(idErrBuf.String()), idErr)
	}

	ids := make(map[string]string)
	for _, line := range strings.Split(idOut.String(), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 { // "<patch-id> <commit>"
			continue
		}
		ids[fields[1]] = fields[0]
	}
	return ids, nil
}

// listBranchHolders is the seam through which the pass reads `branchHolders` — a package
// var so a test can watch a holder APPEAR between the candidate snapshot and the pre-delete
// re-verification, which is the window the re-verification exists to close.
var listBranchHolders = branchHolders

// deleteProvenBranch drops a local branch whose content was JUST proven redundant, by
// compare-and-delete: `git update-ref -d --no-deref <ref> <sha-at-proof>`. See the file
// header for why this is neither `git branch -d` (refuses the cherry-clean class it just
// proved safe) nor ever `-D` (no force verb exists in this tool), and for why --no-deref
// (a planted refs/heads symref must never be dereferenced into deleting its target).
func deleteProvenBranch(dir, ref, sha string) error {
	if _, err := runGit(dir, "update-ref", "-d", "--no-deref", ref, sha); err != nil {
		return deskkit.Unverifiable("git update-ref -d "+ref+" failed (the branch may have "+
			"moved since its proof)", err)
	}
	return nil
}

// gcLocalBranches is the whole pass: enumerate, classify, delete the proven. It deletes
// nothing under dryRun and never fails the sweep — a branch it cannot prove safe is KEPT,
// a branch it cannot delete is a warning, and a mainline it cannot read holds everything.
// sc supplies the sweep's ONE already-walked mainline ancestor set; when that set could not
// be built the pass holds every branch (fail closed, said out loud once).
func gcLocalBranches(sc *sweepCtx, dir string, dryRun bool) branchGCResult {
	res := branchGCResult{ran: true}

	branches, err := listLocalBranches(dir)
	if err != nil {
		res.warns = append(res.warns, "could-not-check: "+errText(err)+
			" — no branch can be classified, so the branch GC collected nothing this sweep")
		return res
	}
	// The holder set is the checked-out guard's FIRST read: a branch any registered
	// worktree has checked out is never classified. It is re-read immediately before each
	// delete below — git's ref-update layer carries no checked-out refusal, so these two
	// reads are the whole guard. A failure to read it fails CLOSED for the whole pass: an
	// unknown holder set is never read as "nobody holds anything", because that reading is
	// the one that would delete a branch out from under a live worktree.
	holders, herr := listBranchHolders(dir)
	if herr != nil {
		res.warns = append(res.warns, "could-not-check: "+errText(herr)+
			" — which branches are checked out is unknown, so the branch GC collected nothing this sweep")
		return res
	}
	if sc.mainAncestors == nil {
		res.warns = append(res.warns,
			"could-not-check: "+mainlineRef+" history unreadable, so no branch can be proven merged "+
				"— every branch is held and the branch GC collected nothing this sweep: "+errText(sc.ancestorErr))
		return res
	}

	var unmerged []string
	for _, b := range branches {
		if _, held := holders[b.ref]; held || b.name == "main" || b.name == "master" {
			continue
		}
		if _, ok := sc.mainAncestors[b.sha]; !ok {
			unmerged = append(unmerged, b.sha)
		}
	}
	// Everything the cherry-clean proof reads, for all candidates at once (branchproof.go).
	// The mainline patch-id set is still built LAZILY, on the first cherry candidate: a sweep
	// whose branches are all ancestry-merged (the drained steady state) never pays for it.
	proofs := newCherryProofs(sc, dir, unmerged)
	if !dryRun { // a dry run reads what was kept and writes nothing
		defer proofs.save()
	}
	upstreamWarned := false

	// proven is the branches one of the two proofs clears, in enumeration order; row is each
	// one's place in the plan, filled in when its delete is decided.
	type provenBranch struct {
		localBranch
		class string
		row   int
	}
	var proven []provenBranch

	for _, b := range branches {
		if b.name == "main" || b.name == "master" {
			res.protected++
			res.plan = append(res.plan, branchGCVerdict{name: b.name,
				reason: "protected name (main/master are never branch-GC candidates)"})
			continue
		}
		if wt, held := holders[b.ref]; held {
			res.checkedOut++
			res.plan = append(res.plan, branchGCVerdict{name: b.name,
				reason: "checked out in worktree " + wt})
			continue
		}
		class := "merged"
		if _, ok := sc.mainAncestors[b.sha]; !ok {
			class = "cherry-clean"
			// Cherry-clean proof: squash-merge-visible residue. The proof is pinned to the
			// ENUMERATED sha, not the live ref: b.sha is the immutable position the
			// compare-and-delete below will also name, so the proof and the delete can
			// never refer to two different positions of a branch that moved mid-pass.
			unique, why := cherryHold(proofs, dir, b.sha, func(err error) {
				if !upstreamWarned {
					upstreamWarned = true
					res.warns = append(res.warns, "could-not-check: the mainline patch-id set could "+
						"not be built, so no branch can be proven cherry-clean this sweep: "+errText(err))
				}
			})
			if why != "" {
				if unique {
					res.heldUnique++
				} else {
					res.heldUnproven++
				}
				res.plan = append(res.plan, branchGCVerdict{name: b.name, reason: why})
				continue
			}
		}
		proven = append(proven, provenBranch{localBranch: b, class: class, row: len(res.plan)})
		res.plan = append(res.plan, branchGCVerdict{name: b.name})
	}

	// A cherry-clean proof that rests on an answer kept from an earlier sweep is repeated from
	// the commits themselves before anything is collected on it.
	var tips []string
	for _, b := range proven {
		if b.class == "cherry-clean" {
			tips = append(tips, b.sha)
		}
	}
	unproven := proofs.reprove(tips)

	hold := func(b provenBranch, reason string) { res.plan[b.row].reason = reason }
	collect := func(b provenBranch, reason string) {
		if b.class == "merged" {
			res.merged++
		} else {
			res.cherry++
		}
		res.plan[b.row] = branchGCVerdict{name: b.name, collect: true, class: b.class, reason: reason}
	}
	// removeOne deletes one branch behind the checked-out guard's SECOND read, made immediately
	// before the delete. The snapshot above was taken before every branch was classified — and
	// before the lazy whole-mainline patch-id pass — so a worktree created on this branch inside
	// that window is invisible to it. Git's ref-update layer will NOT save us:
	// `git update-ref -d` on a branch a linked worktree has checked out exits 0 and
	// deletes the ref (the checked-out refusal belongs to `git branch -d`, which
	// cannot take the cherry-clean class). This re-read is the guard; a read failure
	// holds the branch (fail closed), and a branch now held is a skip, not an error.
	removeOne := func(b provenBranch) {
		fresh, ferr := listBranchHolders(dir)
		if ferr != nil {
			res.heldUnproven++
			res.warns = append(res.warns, "branch "+b.name+" was proven "+b.class+
				" but the checked-out set could not be re-read before its delete (left in place): "+errText(ferr))
			hold(b, "proven "+b.class+" but the pre-delete holder re-read failed: "+errText(ferr))
			return
		}
		if wt, held := fresh[b.ref]; held {
			res.checkedOut++
			hold(b, "checked out in worktree "+wt+" (appeared during this sweep)")
			return
		}
		if derr := deleteProvenBranch(dir, b.ref, b.sha); derr != nil {
			// A skip, never a sweep failure: the branch stays, the warning says why.
			res.heldUnproven++
			res.warns = append(res.warns, "branch "+b.name+" was proven "+b.class+
				" but its ref could not be deleted (left in place): "+errText(derr))
			hold(b, "proven "+b.class+" but the delete failed: "+errText(derr))
			return
		}
		collect(b, b.class)
		res.deleted = append(res.deleted, b.name)
	}
	// Branches go together where they can (branchdelete.go). Whatever keeps a batch from going
	// whole, it then goes one branch at a time, so each is judged and worded on its own.
	var batch []provenBranch
	flush := func() {
		refs := make([]localBranch, len(batch))
		for i, b := range batch {
			refs[i] = b.localBranch
		}
		together := deleteTogether(dir, refs)
		for _, b := range batch {
			if together {
				collect(b, b.class)
				res.deleted = append(res.deleted, b.name)
			} else {
				removeOne(b)
			}
		}
		batch = nil
	}
	for _, b := range proven {
		if why := unproven[b.sha]; why != "" && b.class == "cherry-clean" {
			res.heldUnproven++
			hold(b, "could-not-check: "+why)
			continue
		}
		// --dry-run stops here exactly as the worktree arms do: record the verdict,
		// delete nothing.
		if dryRun {
			collect(b, b.class+" [dry-run: not deleted]")
			continue
		}
		if b.symbolic {
			// What a symbolic branch says depends on its target, which an earlier delete may just
			// have taken: it is judged alone, after everything before it is gone.
			flush()
			removeOne(b)
			continue
		}
		if batch = append(batch, b); len(batch) == branchDeleteBatch {
			flush()
		}
	}
	flush()
	return res
}

// cherryHold is why an unmerged branch at tip is KEPT, or "" when it is cherry-clean. unique
// says the reason is a patch the mainline lacks, as opposed to a proof that could not be made.
func cherryHold(proofs *cherryProofs, dir, tip string, mainlineFailed func(error)) (unique bool, why string) {
	// Any merge commit ahead holds the branch outright — patch-ids cannot see what a merge
	// introduced.
	nonMerge, hasMerge, lerr := proofs.commitsAhead(dir, tip)
	switch {
	case lerr != nil:
		return false, "could-not-check: " + errText(lerr)
	case hasMerge:
		return false, "merge commit(s) ahead of the mainline — a patch-id proof cannot see " +
			"merge-introduced content, so the branch is kept"
	case len(nonMerge) == 0:
		// Unreachable in principle (a branch with NOTHING ahead is an ancestor and took the
		// merged arm); held rather than collected, because an empty proof set proving anything
		// would be a bug, not a case.
		return false, "could-not-check: no commits ahead of the mainline yet not an ancestor of it"
	}
	upstreamIDs, uerr := proofs.mainline(dir)
	if uerr != nil {
		mainlineFailed(uerr)
		return false, "could-not-check: the mainline patch-id set is unavailable"
	}
	branchIDs, perr := proofs.branchIDs(dir, tip, nonMerge)
	if perr != nil {
		return false, "could-not-check: " + errText(perr)
	}
	if len(branchIDs) != len(nonMerge) {
		return false, fmt.Sprintf(
			"could-not-check: %d unique commit(s) ahead but only %d patch-id(s) computed — "+
				"a commit whose patch-id cannot be computed cannot be proven redundant",
			len(nonMerge), len(branchIDs))
	}
	for id := range branchIDs {
		if _, ok := upstreamIDs[id]; !ok {
			return true, "unique patch(es) the mainline does not have — kept, always"
		}
	}
	return false, ""
}
