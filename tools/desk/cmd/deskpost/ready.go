package main

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/medici-finance/assay/tools/desk/cmd/deskpost/internal/bodycheck"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// runReady flips a converged draft PR to ready-for-HUMAN-review. It re-verifies EVERY
// precondition in-tool immediately before acting — it never trusts the
// caller's claim of state. It has NO other power: no merge, no close, and no un-ready
// except the post-flip backstop's (below), which returns the PR to draft only when the forge
// reports it DIRTY right after the flip, or BLOCKED with a merge requirement unmet or
// unreadable (#6508: BLOCKED alone is viewer-relative) — ready means mergeable per the forge.
// The un-ready is never a verb of its own. Ruling:
// https://github.com/medici-finance/assay/issues/6242#issuecomment-6812384155
// The flip is not an approval and not a merge; the merge stays the owner's.
//
// Preconditions (all re-read here, in order):
//
//	(d) repo ∈ the fixed desk set
//	(a) PR is OPEN and draft
//	(t) trust gate: the PR author is a trusted desk identity (login+numeric id), or
//	    the PR carries a CURRENT blessing (deskkit/trust.go)
//	(b) the reviewer App's latest verdict is APPROVED, submitted at the CURRENT head
//	(c) the CI rollup at the head is green (per-repo policy for an empty rollup)
//	(c') no check suite at the head is unconcluded (deskkit.PendingCheckSuites, #6234)
//	(e) if the PR is risk-classed — repo visibility (a PUBLIC repo always is, the public-repo risk rule)
//	    or the repo's path triggers — an App review at the CURRENT head carries the
//	    literal `Security-Review: pass` line (#216)
//	(f) desk-decided (attention-budget/19, #1694): the SAME condition deskflip enforces —
//	    deskkit.DeskDecidedRefusal, one shared implementation
//	(g) authoring-stamp (#6855): the SAME condition deskflip enforces — a PR whose body names
//	    a `Worker-Attestation:` record must carry the matching stamp-authority authored-model /
//	    authored-tier pair; deskkit.AuthoringStampGate, one shared implementation
//	(h) not-reverted (#6254): the SAME condition deskflip enforces — a head the post-flip
//	    backstop already returned to draft is not flipped again while the cause its revert
//	    recorded still holds on a fresh requirement read (deskkit.NotRevertedHold, #7096). This
//	    is the ONE read of the comment surface `ready` makes, and it is refuse-only: a match can
//	    only stop the flip, nothing read there can admit one (#513)
//	TOCTOU: re-read the PR immediately before the flip; if the head moved, refuse; and
//	    re-run (f), (i) and (g) against the re-read body, labels and reviews, and (b), (e0) and
//	    (e) when the re-read reviews are not the ones first read
func runReady(owner, name string, pr int, args []string, opts postOpts) int {
	repo := owner + "/" + name

	return runOutward(args, opts, repo, pr, writeVerb{owner: owner, name: name, number: pr,
		evidence:  func(e *evidence, head string) { readyEvidence(e, repo, owner, name, pr, head) },
		lastReads: func(e *evidence) { lastChangeAndReviews(e, pr) }, rehearseLast: true,
	}.with(func(entries []deskkit.Entry, opts postOpts, at *attempt) writeResult {
		// (d) repo in set — cheap refusal, no network.
		if !deskkit.IsAllowedRepo(repo) {
			return refused("ready", repo, pr, "", "repo "+repo+" is not in the fixed desk repo set")
		}

		client, err := at.forge()
		if err != nil {
			return fromReadErr("ready", repo, pr, "", err)
		}

		info, err := client.getPR(pr)
		if err != nil {
			// A number that names an ISSUE is a refusal naming `comment`, not the generic
			// unverifiable (#296) — see requirePRErr.
			return fromReadErr("ready", repo, pr, "", requirePRErr(client, repo, pr, err))
		}
		head := info.Head.SHA

		// Idempotency is reconciled against LIVE GitHub state, not the ledger alone (#805).
		// An audit entry records that a flip was ATTEMPTED at this head — it is NOT proof the
		// GraphQL mutation landed. If the ledger says `ready` but GitHub still reports the PR
		// as a draft (the flip was recorded but never took — e.g. an earlier attempt whose
		// mutation silently failed), reporting a completed no-op strands the PR as a draft
		// forever while the review desk and drain-before-pull believe it flipped. So a prior
		// flip at this exact head is a no-op ONLY when the just-read live state (info.Draft,
		// from getPR above) agrees the PR is no longer a draft; when GitHub still shows draft,
		// fall through and RE-ISSUE the flip through every precondition below.
		if deskkit.AlreadyDoneIn(entries, repo, pr, head, "ready") && !info.Draft {
			return noop("ready", repo, pr, head, "already flipped ready at "+short(head)+" (idempotent no-op)")
		}

		// Model-capability floor. A ready-flip is an authority-bearing write, the SAME
		// class the `deskflip` verb gates — and this is the App-identity flip verb, the OTHER
		// live path that performs the identical markPullRequestReadyForReview mutation. Both
		// flip verbs MUST clear the same floor, or a below-tier session simply chooses the
		// ungated one: a floor on one of two equivalent flip verbs is only as strong as the
		// convention it replaces. The tier is read from the target PR's DISPATCHER-attested
		// stamp (applier-aware, so a self-applied stamp is worthless) and it fails CLOSED —
		// a below-tier or present-but-unreadable attestation refuses; an UNATTESTED PR
		// (human-driven or pre-attestation) proceeds with a NOTICE; the override is loud; an
		// unreadable timeline is could-not-check, never a cleared floor.
		tl, ferr := stampTimeline(client, pr)
		if ferr != nil {
			return fromReadErr("ready", repo, pr, head, ferr)
		}
		// The reviewer stamp this flip validates ages out when the REVIEW-dispatch claim behind
		// it (the "<short>--pr-<N>" family, not this PR's worker Brief: claim) is no longer held —
		// the review cycle is over, so the stamp attests nothing about this flip and the PR reads
		// unstamped (claimLiveness → deskkit review-claim family). This is the SAME shared reader
		// the verdict path uses (review.go), so a flip and a verdict clear the floor on identical
		// evidence; every uncertain path is Unknown, which leaves the stamp exactly as it stood.
		claim := client.claimLiveness(repo, pr)
		fd := deskkit.ModelCapabilityFloor(tl, deskkit.IsStampAuthorityLogin, deskkit.ModelFloorOverrideEngaged(), claim)
		fd.Message += claimReleaseNote(repo, pr, claim)
		switch fd.Outcome {
		case deskkit.FloorRefuse:
			return refused("ready", repo, pr, head, fd.Message)
		case deskkit.FloorOverrideAllow, deskkit.FloorNoticeAllow:
			fmt.Fprintln(stderr, "deskpost: "+fd.Message)
		case deskkit.FloorAllow:
			// Attested at/above the floor: proceed silently.
		}

		// (a) open + draft.
		if info.State != "open" || !info.Draft {
			return refused("ready", repo, pr, head,
				fmt.Sprintf("PR is not open+draft (state=%s, draft=%t) — nothing to flip", info.State, info.Draft))
		}

		// Trust gate (deskkit/trust.go): never flip unvetted third-party work
		// (exit 5, audited) — author login+id must be a desk identity, or the PR
		// must carry a CURRENT blessing.
		if terr := prTrustGate(client, pr, info.User.Login, info.User.ID); terr != nil {
			return fromReadErr("ready", repo, pr, head, terr)
		}

		// Public-repo gate: refuse an outward write unless the repo is authorized
		// (private, or a listed allowed-repos entry whose :public or :internal tag is at least
		// as exposed as the live visibility — see deskkit.PublicRepoGate).
		if gerr := deskkit.PublicRepoGate(client, owner, name); gerr != nil {
			return fromErr("ready", repo, pr, head, gerr)
		}

		// (b) latest App verdict APPROVED at the current head.
		reviews, err := client.listReviews(pr)
		if err != nil {
			return fromReadErr("ready", repo, pr, head, err)
		}
		grantReviews, stopped := correctnessVerdict(client, repo, pr, head, reviews)
		if stopped != nil {
			return *stopped
		}

		// (c) CI green at the head. BOTH rollups must be readable — an error on either
		// aborts, which is why the "fall back to check-runs when combined-status 403s"
		// hypothesis in #252 could not work: they are gated by two different App
		// permissions and #348 measured both closed at once.
		//
		// ciReadErr re-frames whatever came back so the refusal names the precondition
		// that was lost and, on a 403, the permission that lost it (#348/#252). The exit
		// code is unchanged — 6, fail-closed — because "we could not read CI" is exactly
		// what exit 6 means. What changes is that an operator can now tell a permanent
		// capability gap from a network blip WITHOUT four occurrences and an audit-log
		// archaeology session.
		cs, err := client.combinedStatusAt(head)
		if err != nil {
			return fromReadErr("ready", repo, pr, head, ciReadErr("combined commit status", head, err))
		}
		cr, err := client.checkRunsAt(head)
		if err != nil {
			return fromReadErr("ready", repo, pr, head, ciReadErr("check runs", head, err))
		}
		switch evalCI(cs, cr) {
		case ciRed:
			return refused("ready", repo, pr, head, "CI is not green at "+short(head)+" (a check failed/errored)")
		case ciPending:
			// Two causes, same fail-closed answer: a check has not completed, OR the rollup
			// came back shorter than the total GitHub reported (we did not see every
			// check, so we cannot call the head green). Both rollups WERE read successfully
			// (no error above) — this is a local determination from data in hand, not a
			// failed call, and it is made before the mutating flip is ever attempted:
			// unverifiableNoWrite, not unverifiable (#448).
			return unverifiableNoWrite("ready", repo, pr, head,
				"CI at "+short(head)+" is not positively green (a check is still pending, or the "+
					"rollup could not be read in full) — cannot verify green", nil)
		case ciEmpty:
			if ciRequired(repo) {
				return unverifiableNoWrite("ready", repo, pr, head,
					"no CI rollup at "+short(head)+" on CI-required repo "+repo+" — cannot verify green", nil)
			}
			// A repo with no PR CI at all (deskkit.CIRequired == false): an empty rollup is
			// everything there will ever be, so it is green. See deskkit/config.go.
		case ciGreen:
			// proceed
		}

		// (c') No check suite at the head holds the forge's merge gate (#6234). A suite with no
		// conclusion and no runs adds nothing to either rollup above, so they read green while
		// the forge reads BLOCKED. Which suites hold is deskkit.PendingCheckSuites, the rule
		// deskflip and deskautolane merge share.
		suites, err := client.checkSuitesAt(head)
		if err != nil {
			return fromReadErr("ready", repo, pr, head, ciReadErr("check suites", head, err))
		}
		if suites == nil || suites.TotalCount > len(suites.Suites) {
			return unverifiableNoWrite("ready", repo, pr, head,
				"the check suites at "+short(head)+" could not be read in full — a pending suite may be in "+
					"the part not read, so green cannot be verified", nil)
		}
		if held := deskkit.PendingCheckSuites(suites.Suites); len(held) > 0 {
			return unverifiableNoWrite("ready", repo, pr, head,
				"the rollups at "+short(head)+" read green, but check suite(s) at that head have not concluded ("+
					strings.Join(held, "; ")+") — the forge holds the merge gate on them, so green cannot be verified", nil)
		}

		// (e0) An explicit security FAIL at head blocks the flip, RISK-CLASSED OR NOT.
		//
		// This is unconditional on purpose. A `Security-Review: fail` is a reviewer's
		// deliberate retraction; whether the path triggers automatic risk-classification is
		// irrelevant to whether that retraction was made. It also closes the gap that the
		// lane split (b) would otherwise open: before the split, a security fail arrived as
		// CHANGES_REQUESTED and blocked at (b) by accident of the two lanes sharing one
		// reduction. Open-PR heads have relied on exactly that accident; splitting the
		// lanes without this check would have converted them from blocked to flippable on
		// any non-risk-classed path.
		secv := securityVerdictStanding(grantReviews, head)
		if secv == secFail {
			return securityRetracted(repo, pr, head)
		}

		// (e) security-review gate for risk-classed PRs (#216).
		prFiles, err := client.listFiles(pr)
		if err != nil {
			return fromReadErr("ready", repo, pr, head, err) // determination unverifiable → exit 6
		}
		// Reconcile the walk against GitHub's OWN count, exactly as evalCI reconciles the
		// CI rollups against total_count. A files walk that stops early otherwise
		// believes it saw the whole diff: 3000 pad files ahead of src/evil.go, and the
		// gate waives itself. Short read → the classification is UNVERIFIABLE, not clean —
		// and, like the CI determinations above, this is decided from files already read
		// successfully, before any mutating call: unverifiableNoWrite (#448).
		if info.ChangedFiles > 0 && len(prFiles) < info.ChangedFiles {
			return unverifiableNoWrite("ready", repo, pr, head,
				fmt.Sprintf("read %d changed files but GitHub reports %d for PR #%d — the diff could not be "+
					"read in full, so the risk-class determination is unverifiable", len(prFiles), info.ChangedFiles, pr), nil)
		}
		files := prFilePaths(prFiles)
		if deskkit.RiskPathTriggered(repo, files) {
			if secv != secPass {
				return securityMissing(repo, pr, head, files)
			}
		}

		// (f) desk-decided (attention-budget/19, #1694). deskflip refuses a PR whose
		// Desk-decided block does not parse, whose desk-decided label and block disagree, or
		// that carries a standing reviewer `Undeclared-desk-decision:` finding at head. This
		// verb performs the identical markPullRequestReadyForReview mutation, so it must clear
		// the identical condition — the same "both flip verbs MUST clear the same floor"
		// invariant the model floor above states. It is the ONE shared implementation
		// (deskkit.DeskDecidedRefusal), not a port, so the two verbs cannot drift apart. The
		// body and labels come from the getPR read above and the reviews from gate (b)'s
		// read; either read failing has already returned could-not-check, so this is never
		// evaluated on an unread label or block.
		if reason := deskDecidedRefusal(pr, info, reviews, head); reason != "" {
			return refused("ready", repo, pr, head, reason)
		}

		// (i) hold-until (#8391): the description may hold this change until another has merged.
		// The one shared gate deskflip and deskautolane run (deskkit.HoldUntilGate).
		fr := deskkit.ForgeRepo{Owner: owner, Name: name}
		if err := deskkit.HoldUntilGate(info.Body, fr, holdPulls{client}); err != nil {
			return holdResult(repo, pr, head, err)
		}

		// (g) authoring-stamp (#6855). `deskdispatch --stamp-only` refuses a merged change, so an
		// attested worker change that leaves draft unstamped can be merged past the only point its
		// stamp could land. deskflip holds ready on it; this verb performs the same mutation, so it
		// holds on the SAME shared condition (deskkit.AuthoringStampGate). The record is read at
		// most once per set of evidence, through the reviewer App's forge.
		readRecord := at.record
		if res, stop := authoringStamp(repo, pr, head, info.Head.Ref, fr, info.Body, tl, readRecord); stop {
			return res
		}

		// (h) not-reverted (#6254). A head the post-flip backstop already returned to draft would be
		// reverted again by the same flip, so refuse it here exactly as deskflip does (the shared
		// deskkit.NotRevertedHold). This is the ONLY place `ready` reads the comment surface, and the
		// read is REFUSE-ONLY (#513): the verdict, CI, security and stamp gates above are decided
		// from reviews, rollups and labels alone, and no comment can satisfy any of them. A thread
		// that cannot be read is could-not-check, never "not reverted". The thread is asked for only
		// here, once every check above has its answer: a marker posted while they were read counts.
		comments, err := client.listChangeComments(pr)
		if err != nil {
			return unverifiableNoWrite("ready", repo, pr, head,
				"PR #"+fmt.Sprint(pr)+"'s comments could not be read, so whether the post-flip check already "+
					"reverted this head is unknown: "+firstLineOf(err.Error()), err)
		}
		// The revert stops holding only when a fresh requirement read shows its recorded cause
		// cleared (#7096); that read can only release this refuse-only hold, never admit a gate.
		reread := func() (*deskkit.MergeRequirements, error) { return client.mergeRequirements(pr) }
		reason, held := deskkit.NotRevertedHold(comments, pr, head, short(head), reread)
		if held {
			return unverifiableNoWrite("ready", repo, pr, head, reason, nil)
		}
		if reason != "" {
			_, _ = fmt.Fprintf(stderr, "deskpost: not-reverted: %s\n", reason)
		}

		// Everything below is a last read or the write itself, so preparation stops here.
		if at.preparing {
			return prepared()
		}
		last := at.latest()

		// TOCTOU: re-read the PR immediately before the flip. If the head moved since the
		// checks above, refuse — the verified state is stale (GitHub's ready mutation has
		// no compare-and-swap).
		info2, err := last.getPR(pr)
		if err != nil {
			return fromReadErr("ready", repo, pr, head, err)
		}
		head2 := info2.Head.SHA
		if head2 != head {
			return refused("ready", repo, pr, head,
				"head moved during checks ("+short(head)+" -> "+short(head2)+") — no flip; re-run against the new head")
		}
		// The change may have left draft, or closed, while this run was preparing. When this
		// host's ledger has the flip at this head, another session made it: the same no-op as
		// above. Otherwise there is nothing to flip, as in (a).
		if deskkit.AlreadyDoneIn(entries, repo, pr, head, "ready") && !info2.Draft {
			return noop("ready", repo, pr, head, "already flipped ready at "+short(head)+" (idempotent no-op)")
		}
		if info2.State != "open" || !info2.Draft {
			return refused("ready", repo, pr, head,
				fmt.Sprintf("PR is not open+draft (state=%s, draft=%t) — nothing to flip", info2.State, info2.Draft))
		}
		// A stable head is not a stable desk-decided answer: an `Undeclared-desk-decision:`
		// finding posted at this same head during the checks, or a label/body edit between the
		// reads, moves no head. (f) is re-run against a fresh read of both, exactly as
		// deskflip's head-stable re-gate re-runs it (review finding F2 on attention-budget/19).
		reviews2, err := last.listReviews(pr)
		if err != nil {
			return fromReadErr("ready", repo, pr, head, err)
		}
		if reason := deskDecidedRefusal(pr, info2, reviews2, head); reason != "" {
			return refused("ready", repo, pr, head, reason)
		}
		// (i) again: a hold written into the description during the checks moves no head.
		if err := deskkit.HoldUntilGate(info2.Body, fr, holdPulls{last}); err != nil {
			return holdResult(repo, pr, head, err)
		}
		// (g) again on the re-read body and present labels: a line added, or a stamp removed,
		// between the reads moves no head. The attributed events are the first read's.
		tl2 := deskkit.StampTimeline{Present: info2.labelNames(), Events: tl.Events}
		if res, stop := authoringStamp(repo, pr, head, info2.Head.Ref, fr, info2.Body, tl2, readRecord); stop {
			return res
		}
		// (b), (e0) and (e) again when the reviews changed. They were first read beside the other
		// checks, not after them, so a verdict submitted while those were answering is only here.
		if !slices.Equal(reviews2, reviews) {
			grants2, stopped := correctnessVerdict(client, repo, pr, head, reviews2)
			if stopped != nil {
				return *stopped
			}
			switch secv2 := securityVerdictStanding(grants2, head); {
			case secv2 == secFail:
				return securityRetracted(repo, pr, head)
			case secv2 != secPass && deskkit.RiskPathTriggered(repo, files):
				return securityMissing(repo, pr, head, files)
			}
		}

		if opts.dryRun {
			return dryRun("ready", repo, pr, head,
				"DRY RUN: every ready precondition holds at "+short(head)+" (open+draft, trusted author, "+
					"App APPROVED at head, CI green, security-review gate satisfied, desk-decided clear, hold-until clear, authoring stamp clear, not reverted, head stable) — "+
					"stopped before markPullRequestReadyForReview")
		}
		if err := client.markReadyForReview(info.NodeID); err != nil {
			return fromErr("ready", repo, pr, head, err)
		}
		// The post-flip backstop (#6242): ready means mergeable per the forge.
		if out := readyBackstop(at.raw, repo, pr, info.NodeID, head); out.Err != nil {
			return fromErr("ready", repo, pr, head, out.Err)
		}
		return done("ready", repo, pr, head, "", "flipped PR #"+fmt.Sprint(pr)+" ready-for-human at "+short(head))
	}))
}

// correctnessVerdict is gate (b): the App's latest correctness verdict in reviews is an APPROVED at
// head. It returns the reviews whose grants count at head, or the result that stops the flip.
func correctnessVerdict(client postBackend, repo string, pr int, head string, reviews []reviewInfo) ([]reviewInfo, *writeResult) {
	stop := func(wr writeResult) *writeResult { return &wr }
	// #3093: the forge can re-anchor an older review's commit_id onto a newer head. Every
	// GRANT this verb reads (gate (b)'s APPROVED, the external-prerequisite exemption's
	// citing APPROVEs, gate (e)'s security pass) is decided on grantReviews — the same
	// list with each grant at head that was submitted BEFORE the head commit's committer
	// date removed. Blocks are never removed. An unreadable head date refuses here.
	grantReviews, err := withoutStaleGrants(client, reviews, head, stderr)
	if err != nil {
		return nil, stop(fromReadErr("ready", repo, pr, head, err))
	}
	state, vhead, found, noOpApproval := latestAppVerdict(grantReviews)
	if !found {
		return nil, stop(refused("ready", repo, pr, head,
			"no APPROVED/CHANGES_REQUESTED CORRECTNESS verdict from "+reviewerBotDisplay()+
				" — a security verdict alone does not satisfy the correctness gate"))
	}
	// #37: an APPROVED that immediately follows a CHANGES_REQUESTED at the SAME commit
	// (no push in between) is a no-op approval, not a re-verification — GitHub's
	// self-approval block only keys on the PR AUTHOR account and has nothing to say
	// about a third-party App re-posting a verdict at an unchanged head. Any session
	// that can mint the reviewer App's token can flip CHANGES_REQUESTED -> APPROVED
	// without a single new line of diff being read. Refuse loudly rather than let this
	// silently satisfy gate (b) as an ordinary APPROVED.
	if noOpApproval {
		// brief 21: the ONE narrow exemption to the unchanged-head refusal.
		// A standing CHANGES_REQUESTED whose declared, typed blockers are all external
		// prerequisites may clear at the unchanged head once EVERY prerequisite is
		// independently verified as changed AFTER the rejection — re-validated HERE, at
		// the ready boundary, from fresh evidence, never trusted from the citation.
		// securityFail is passed in so the exemption and gate (e0) cannot disagree about
		// the same retraction. A declared-but-unverified claim refuses WITH its reason;
		// an undeclared CR keeps the ordinary refusal verbatim.
		out := clearedByExternalPrereq(grantReviews, head, securityVerdictStanding(grantReviews, head) == secFail)
		if out.declared && out.decision.Cleared {
			_, _ = fmt.Fprintln(stderr, "deskpost: external-prerequisite exemption cleared the standing "+
				"CHANGES_REQUESTED at "+short(head)+" — "+out.decision.Reason)
			state, noOpApproval = "APPROVED", false
		} else {
			msg := "latest App correctness verdict at " + short(vhead) + " is an APPROVED that immediately follows " +
				"a CHANGES_REQUESTED at the SAME head, with no intervening push — that cannot be a " +
				"re-verification (#37); refusing to flip until a new commit lands, or a human clears the " +
				"standing rejection directly on GitHub"
			if out.declared {
				msg += ". The CR declared an external-prerequisite exemption but it did not clear: " + out.decision.Reason
			}
			return nil, stop(refused("ready", repo, pr, head, msg))
		}
	}
	if state != "APPROVED" {
		return nil, stop(refused("ready", repo, pr, head, "latest App correctness verdict is "+state+" — blocked (not APPROVED)"))
	}
	if vhead != head {
		return nil, stop(refused("ready", repo, pr, head,
			"App approval was submitted at "+short(vhead)+", not the current head "+short(head)+" — stale"))
	}
	return grantReviews, nil
}

// securityRetracted is gate (e0)'s refusal, securityMissing gate (e)'s.
func securityRetracted(repo string, pr int, head string) writeResult {
	return refused("ready", repo, pr, head,
		"an App review carries a standing 'Security-Review: fail' — the security verdict is "+
			"RETRACTED. This blocks the flip whether or not the PR is risk-classed, and a "+
			"content-preserving head move (a resync) does NOT clear it; clear it only with a "+
			"later 'Security-Review: pass' at the current head "+short(head))
}

func securityMissing(repo string, pr int, head string, files []string) writeResult {
	return refused("ready", repo, pr, head,
		"risk-classed PR ("+deskkit.RiskClassReason(repo, files)+"): no App review at head "+short(head)+
			" carries a 'Security-Review: pass' line — dispatch /security-review before the flip")
}

// readyEvidence starts the reads runReady decides on. The ones that name a commit wait for the
// change's own answer when head is not known yet.
func readyEvidence(e *evidence, repo, owner, name string, pr int, head string) {
	change := start(e, keyPull(pr), readPull(pr))
	start(e, keyReviews, readReviews(pr))
	start(e, keyEvents, readEvents(pr))
	start(e, keyLabels, readLabels(pr))
	start(e, keyVisibility, readVisibility(owner, name))
	start(e, keyClaim, readClaim(repo, pr))
	atHead := func(sha string) {
		start(e, keyFiles, readFiles(pr))
		start(e, keyCommitDate(sha), readCommitDate(sha))
		start(e, keyStatus(sha), readStatus(sha))
		start(e, keyRuns(sha), readRuns(sha))
		start(e, keySuites(sha), readSuites(sha))
	}
	if head != "" {
		atHead(head)
		return
	}
	e.then(change, func(v any) {
		// A change that is closed or already ready is refused (or a no-op) without these.
		if info := v.(*prInfo); info.State == "open" && info.Draft {
			atHead(info.Head.SHA)
		}
	})
}

// holdPulls answers the hold-until condition's one read through this verb's own backend.
type holdPulls struct{ client postBackend }

func (h holdPulls) GetPullRequest(_ deskkit.ForgeRepo, n int) (*deskkit.PullRequest, error) {
	p, err := h.client.getPR(n)
	if err != nil {
		return nil, err
	}
	return &deskkit.PullRequest{Number: p.Number, State: p.State, Merged: p.Merged, MergedAt: p.MergedAt}, nil
}

// holdResult maps the hold-until gate's error: a line that cannot be read is a refusal, and a
// named change that is unmerged or unread is could-not-check.
func holdResult(repo string, pr int, head string, err error) writeResult {
	if deskkit.ExitCodeOf(err) == deskkit.ExitRefused {
		return refused("ready", repo, pr, head, err.Error())
	}
	return unverifiableNoWrite("ready", repo, pr, head, err.Error(), err)
}

// deskDecidedRefusal lifts this verb's PR and review shapes into the shared desk-decided
// condition (deskkit.DeskDecidedRefusal) and returns its refusal reason, or "" when the
// condition holds. The reviewer identity is the bound reviewer role's login — the same
// identity gate (b) reads verdicts from; gate (b) has already refused when that role is
// unbound, so an empty login never reaches here as "no finding can stand".
func deskDecidedRefusal(pr int, info *prInfo, reviews []reviewInfo, head string) string {
	rs := make([]deskkit.DeskDecidedReview, 0, len(reviews))
	for _, r := range reviews {
		rs = append(rs, deskkit.DeskDecidedReview{Login: r.User.Login, State: r.State, CommitID: r.CommitID, Body: r.Body})
	}
	return deskkit.DeskDecidedRefusal(pr, info.labelNames(), info.Body, rs, reviewerBotDisplay(), head)
}

// ciReadErr wraps a failed CI rollup read so the refusal names the precondition that was
// lost, not just the URL that failed (#348, #252).
//
// The 403 case is the one that mattered: `GET .../commits/<sha>/status returned HTTP 403`
// is indistinguishable from a transient API problem, so a recurring run of them read as
// bad luck rather than as "the installation does not hold statuses: read". Each was
// re-run through a raw `gh pr ready`, which flips with none of these preconditions — the
// gate did not fail closed in practice, it fail-closed into an ungated path. Naming the
// cause is what makes the difference actionable at occurrence one.
//
// It is a MESSAGE change only: the error keeps its exit code (6 for an apiError, via
// deskkit.ExitCodeOf's fail-closed default), and no 403 is ever treated as green.
func ciReadErr(what, head string, err error) error {
	// The cause is appended by DeskError.Error(), so the message must NOT repeat it.
	var ae *apiError
	if errors.As(err, &ae) && ae.status == http.StatusForbidden {
		return deskkit.Unverifiable(fmt.Sprintf(
			"cannot verify CI at %s: the %s rollup is not readable by the reviewer App, so `ready` has "+
				"no working CI check at all. Do NOT flip by hand as a workaround — the hand path "+
				"verifies nothing, which is how a fail-CLOSED gate became an ungated flip",
			short(head), what), err)
	}
	return deskkit.Unverifiable(fmt.Sprintf(
		"cannot verify CI at %s: the %s rollup could not be read", short(head), what), err)
}

// latestAppVerdict returns the reviewer App's latest CORRECTNESS verdict (APPROVED or
// CHANGES_REQUESTED, ignoring COMMENTED / PENDING / DISMISSED) and the head it was
// submitted at. Reviews arrive in ascending submitted order, so the last matching one
// wins. found is false when the App has posted no correctness verdict.
//
// noOpApproval (#37 — "Reviewer-App gate is forgeable — approve→flip→merge
// in 14s") is true when the returned state is CHANGES_REQUESTED specifically because the
// reduction SUPPRESSED an APPROVED that immediately followed a CHANGES_REQUESTED at the
// SAME commit_id, with no intervening push. "Un-forgeable because a PR author cannot
// approve its own PR" (methodology/brief-17) only defends against the AUTHOR account —
// GitHub's self-approval block has no opinion on a third-party App re-posting a verdict.
// Any session that can read the reviewer App's private key can mint its token and post an
// APPROVED over a standing CHANGES_REQUESTED at an unchanged head — LIVE EVIDENCE on
// two pull requests, seconds apart: both flipped APPROVED at an
// unchanged head with a blocking review still standing, one of them over the repo owner's
// own direct instruction. "An approval at an unchanged head cannot be a re-verification — there is
// nothing new to verify." Once a commit carries a CHANGES_REQUESTED, only a NEW commit_id
// (a genuine push) can produce a verdict this gate accepts as APPROVED; a same-commit
// APPROVED — including a retried one — keeps reading as the standing CHANGES_REQUESTED.
// KEEP IN SYNC with deskboard/board.go's reduceReviews, which mirrors this same reduction
// for the advisory board (the board must never report FLIP/MERGE-NOW on a no-op approval
// either — that is exactly what would have hidden the live-evidence forgeries from a human
// reading the board instead of the raw review timeline by hand). Both reductions also skip a
// STALE grant — an APPROVED at head submitted before the head commit's committer date, which
// the forge re-anchored from an older head (#3093): in both tools the CALLER removes it
// before the reduction runs (withoutStaleGrants here, its twin in deskboard's
// classifyPRFrom). NOT AN EXACT MIRROR: this
// reduction is lane-filtered (correctness only, see classifyLane below) and the board's is
// not, so the board can raise SUSPECT-APPROVAL on a cross-lane sequence this gate treats as
// an ordinary block. The divergence flags on an advisory surface rather than granting on a
// mutating one, so it is the safe direction; see the note at reduceReviews for the detail.
//
// IT MUST DISCRIMINATE THE VERDICT KIND (#238, direction 3). Both kinds are
// submitted as the same GitHub event — a `Security-Review: pass` is `--verdict approve` →
// APPROVED, a `Security-Review: fail` is CHANGES_REQUESTED. Filtering on login+state
// alone therefore let the two lanes overwrite each other in one reduction, and in one
// direction that is FAIL-OPEN:
//
//	correctness CHANGES_REQUESTED @head, then security pass @head
//	  → last verdict = APPROVED → gate (b) satisfied
//
// i.e. a security PASS silently satisfied the correctness gate over a live blocking
// correctness verdict, and the PR flipped with its correctness findings unaddressed. The
// mirror case (a security `fail` reading as the correctness verdict) blocks rather than
// flips, but it is equally wrong about which lane spoke.
//
// The two lanes are now separate: this reduction is the CORRECTNESS lane, and
// securityPassAtHead (gate (e)) is the security lane. On a risk-classed PR both must be
// satisfied at the same head, from their own artifacts.
//
// A body whose kind CANNOT be determined counts toward the CORRECTNESS lane, never the
// security lane. That is deliberate, not a shrug: many App review
// bodies do not parse to a kind, and they
// are overwhelmingly prose correctness reviews. Dropping them would refuse nearly every
// real flip; admitting them to the SECURITY lane would let an unreadable body satisfy a
// security gate, which is the direction that must never be guessed. Fail-closed here means
// "an unreadable verdict blocks a flip it should have blocked", not "it grants one".
// semantic: S-review-verdict
func latestAppVerdict(reviews []reviewInfo) (state, head string, found, noOpApproval bool) {
	var lastCommit string
	var commitBlocked bool // a CHANGES_REQUESTED stands at lastCommit with no push since
	for _, r := range reviews {
		if !isReviewerBot(r.User.Login) {
			continue
		}
		if r.State != "APPROVED" && r.State != "CHANGES_REQUESTED" {
			continue
		}
		switch classifyLane(r.Body) {
		case laneSecurity:
			continue // the security lane is gate (e), not this one
		case laneBoth:
			// Ambiguous: one body claiming both required artifacts. It may BLOCK but it
			// may never GRANT — see classifyLane.
			if r.State != "CHANGES_REQUESTED" {
				continue
			}
		}

		// #37: a NEW commit_id is a genuine push — it clears any standing block. Reviews
		// arrive in ascending submitted order, so seeing a commit_id different from the
		// one just tracked means the PR head moved since the last decisive review.
		//
		// HOW MUCH THIS ASKS OF commit_id, given what `statusgen mergecheck`
		// establishes about that field. mergecheck reports approval currency as
		// could-not-check because commit_id was observed ONCE to disagree with the head
		// a review body named, and the direction and frequency of that error are
		// unmeasured. That correctly disqualifies it there, because there the question is
		// ABSOLUTE — "is this approval at the current head?" — and an unmeasured error
		// direction cannot be trusted either way.
		//
		// This reduction asks a strictly weaker, RELATIVE question: did commit_id CHANGE
		// between two consecutive decisive reviews read from the same payload? And the one
		// error direction anyone has observed — commit_id drifting TOWARD head — makes two
		// genuinely-different commits read as the SAME one, which suppresses the approval
		// and REFUSES the flip. That is the fail-closed direction. The error that would
		// fail this gate OPEN is the opposite one (commit_id differing when no push
		// happened) — and #3093 OBSERVED it: an APPROVED submitted while A was the head,
		// later reported at a merge commit B, read here as "a new verdict after a genuine
		// push" and cleared a standing CHANGES_REQUESTED at A. commit_id alone therefore
		// cannot carry this reduction. The independent second signal is time, applied by
		// the caller BEFORE this reduction runs: withoutStaleGrants removes every grant at
		// head whose submitted_at predates the head commit's committer date (fail closed
		// when that date cannot be read), so a re-anchored APPROVED never reaches this loop
		// as a grant. The residual is the committer date itself, which is client-set — see
		// deskkit/reanchor.go.
		if r.CommitID != lastCommit {
			lastCommit = r.CommitID
			commitBlocked = false
		}

		if r.State == "CHANGES_REQUESTED" {
			commitBlocked = true
			state, head, found, noOpApproval = r.State, r.CommitID, true, false
			continue
		}

		// r.State == "APPROVED" here.
		if commitBlocked {
			// No push since the standing CHANGES_REQUESTED at this exact commit — this
			// APPROVED verifies nothing new. Keep reporting the standing rejection, and
			// leave commitBlocked set so a retried forgery at the same commit is refused
			// too (it does not matter how many APPROVED reviews pile up at this commit;
			// none of them clear the block).
			state, head, found, noOpApproval = "CHANGES_REQUESTED", r.CommitID, true, true
			continue
		}
		state, head, found, noOpApproval = r.State, r.CommitID, true, false
	}
	return state, head, found, noOpApproval
}

// lane is which of the two required artifacts a review body is.
type lane int

const (
	laneCorrectness lane = iota // a correctness verdict, or no readable verdict at all
	laneSecurity                // a security verdict and nothing else
	laneBoth                    // both markers in one body — grants nothing
)

// classifyLane assigns a review body to a lane on the SAME emphasis-tolerant reading both
// lanes use.
//
// WHY NOT VerdictKind (#238 direction 3, R2 on PR #399): the first cut of the
// lane split excluded a body from the correctness lane only when the STRICT
// bodycheck.VerdictKind called it security, while gate (e) admitted it on the TOLERANT
// read. `**Security-Review: pass**` — the form BOTH live fixtures use — therefore fell
// through the crack: unreadable to the strict parse, so it stayed in the correctness lane
// as an APPROVED and masked a live correctness CHANGES_REQUESTED at the same head, while
// simultaneously satisfying gate (e). That is verbatim the defect #238 is closed on, so
// the split has to be made on one reading or it is not a split at all.
//
// The three answers, and why each falls the way it does:
//
//   - a security marker and NO correctness verdict line → laneSecurity. A pure security
//     artifact never speaks for the correctness gate.
//   - a security marker AND a correctness verdict line → laneBoth. This is one review
//     claiming to be both of the two artifacts a risk-classed PR requires at one head,
//     which defeats "both must be satisfied at the same head, from their own artifacts".
//     deskpost's own write path refuses such a body (VerdictKind), so it can only arrive
//     out-of-band through the raw `gh pr review` fallback — the path #197 documents as the
//     COMMON one under a saturated budget. It is admitted to NEITHER lane as a GRANT: it
//     cannot be the correctness APPROVED (latestAppVerdict skips it) and it cannot be the
//     security pass (securityVerdictStanding skips it). It CAN still block, in both lanes: a
//     CHANGES_REQUESTED still counts, and a `fail` marker still retracts. Ambiguity
//     resolves toward blocking in every direction, never toward a grant.
//   - anything else → laneCorrectness, including a body with no readable verdict of any
//     kind. That is deliberate and measured, not a shrug: most live App review bodies do
//     not parse to a kind and are overwhelmingly prose correctness reviews. Dropping them
//     would refuse nearly every real flip; admitting them to the SECURITY lane would let
//     an unreadable body satisfy a security gate, which is the direction that must never
//     be guessed.
func classifyLane(body string) lane {
	sec := classifySecurityBody(body)
	if sec == secNone {
		return laneCorrectness
	}
	if bodycheck.CorrectnessVerdictLine(body) {
		return laneBoth
	}
	return laneSecurity
}

// secVerdict is one review body's security-review verdict.
type secVerdict int

const (
	secNone secVerdict = iota // the body carries no Security-Review line
	secPass
	secFail
)

// classifySecurityBody reduces a single review body to its security verdict. A body
// carrying BOTH a pass line and a fail line is ambiguous and classifies as FAIL — the
// gate fails closed, so a `pass` line smuggled alongside a `fail` cannot read as green
// (#216).
func classifySecurityBody(body string) secVerdict {
	pass := bodycheck.HasSecurityReviewPass(body)
	fail := bodycheck.HasSecurityReviewFail(body)
	switch {
	case fail:
		return secFail
	case pass:
		return secPass
	default:
		return secNone
	}
}

// securityVerdictStanding reduces every App security verdict to ONE governing verdict —
// secPass, secFail, or secNone when nobody spoke — with a DELIBERATE ASYMMETRY between the
// two verdict kinds across a content-preserving head move (#361, and its deskflip twin PR
// #529: this is the companion fix on deskpost's ready path).
//
// A `Security-Review: fail` is a reviewer's retraction of the reviewed CODE, not of a
// particular commit sha. A content-preserving head move — a resync, a merge-from-main, any
// re-trigger that leaves the flagged code byte-identical — moves the head sha WITHOUT
// touching what the reviewer flagged, so it must NOT launder the fail. A fail therefore
// STANDS regardless of the commit it was posted against: the only things that clear it are a
// later `Security-Review: pass` AT THE CURRENT head, or a genuine content change that makes
// a reviewer re-review and pass. A bare head-sha change clears nothing. Before this fix the
// loop skipped every review whose `r.CommitID != head`, so a fail whose commit predated the
// current head was silently treated as not-current and the standing retraction was flipped
// past — a security-gate laundering bypass via a no-op resync.
//
// A `pass`, in contrast, GRANTS only by binding to the CURRENT head. New code needs a fresh
// review, so a pass whose commit predates the head neither stands as a pass nor clears a
// standing fail — and the empty string is not a commit either (gate (a) refuses a malformed
// PR payload before this is reachable, but head-binding is the property gate (e) rests on,
// so it must not silently hold only for non-empty inputs). The asymmetry is the whole point:
// a head move is fail-SAFE for a pass (it stops granting) and must be fail-safe for a fail
// too (it must keep blocking).
//
// Reviews arrive in ascending submitted order, so the reduction is ORDER-SENSITIVE:
// per author, the LAST applicable security verdict governs, and every author that has
// spoken must end on `pass` for the result to be secPass. A `pass` at head later retracted
// by a `fail` is therefore NOT green (#216) — the old any-pass-wins reduction could not see
// a retraction at all, because `fail` was never parsed.
//
// The per-author reduction is deliberate even though the loop currently admits only
// reviewerBotDisplay(): the "last verdict wins" property must belong to the reduction, not
// to the accident of there being exactly one admitted author.
//
// Returning the VERDICT rather than a bool is what lets runReady distinguish the two
// answers that are not the same: "no security verdict" (blocks a risk-classed flip only)
// and "the security verdict is FAIL" (blocks every flip — see gate (e0)). Collapsing both
// to `false`, as the old securityPassAtHead did, is what made an explicit retraction
// indistinguishable from silence.
func securityVerdictStanding(reviews []reviewInfo, head string) secVerdict {
	last := map[string]secVerdict{}
	var authors []string
	for _, r := range reviews {
		if !isReviewerBot(r.User.Login) {
			continue
		}
		v := securityGrantOf(r)
		switch v {
		case secFail:
			// A fail STANDS whatever commit it names: a content-preserving head move (a
			// resync) that did not touch the reviewed code cannot launder a retraction.
			// Every reason to doubt a fail is a reason to keep blocking, so it is admitted
			// regardless of r.CommitID — this is the factor-1 fix.
		case secPass:
			// A pass GRANTS only at the CURRENT head; an empty head is not a commit, and a
			// pass at an earlier head neither grants nor clears a standing fail. If head
			// ever reads empty, admitting a pass would make every head comparison in the
			// gate go vacuous at once — exactly when there is least reason to believe a
			// grant — so the empty head is refused here too.
			if head == "" || r.CommitID != head {
				continue
			}
		default: // secNone — a review with no security line neither grants nor retracts
			continue
		}
		if _, seen := last[r.User.Login]; !seen {
			authors = append(authors, r.User.Login)
		}
		last[r.User.Login] = v
	}
	if len(authors) == 0 {
		return secNone
	}
	for _, a := range authors {
		if last[a] == secFail {
			return secFail // any standing retraction governs the whole reduction
		}
	}
	return secPass
}

// securityGrantOf reduces ONE review — body and GitHub review STATE together — to what it
// contributes to the security lane. It is the asymmetric half of the reduction: what it
// takes to GRANT a pass is strictly more than what it takes to record a FAIL.
//
// A pass requires all three of: a readable `Security-Review: pass` marker, a body that is
// not also claiming the correctness lane (laneBoth), and a review STATE from the SUBMITTED
// allow-list below. Two of those are new:
//
//   - STATE (NB2 on PR #399): the reduction filtered on login and commit only, so ANY App
//     review containing the marker satisfied gate (e) — including a PENDING draft the App
//     had never submitted. See securityPassStates for what the allow-list is and is not.
//   - laneBoth (NB3): one body cannot be both of the two artifacts a risk-classed PR
//     requires at the same head. See classifyLane.
//
// A FAIL is subject to neither. It counts from ANY review state and from a laneBoth body,
// because a retraction that is not heard is the failure this whole cluster exists to
// prevent — and because every reason to doubt a fail is a reason to keep blocking, not a
// reason to flip.
func securityGrantOf(r reviewInfo) secVerdict {
	v := classifySecurityBody(r.Body)
	if v != secPass {
		return v // secFail and secNone are unconditional
	}
	if classifyLane(r.Body) == laneBoth {
		return secNone
	}
	if !securityPassStates[r.State] {
		return secNone
	}
	return secPass
}

// securityPassStates is the allow-list of GitHub review STATES a `Security-Review: pass`
// may be carried on. It is an allow-list, not a deny-list, so a state GitHub adds later
// grants nothing until someone decides it should.
//
// APPROVED is the legacy shape (`deskpost review --verdict approve` with a security body).
// COMMENTED is the shape `deskpost security-review --verdict pass` posts, and the reason
// this is a set rather than the single `== "APPROVED"` NB2 installed
// (#513 / #438).
//
// WHY COMMENTED IS ADMITTED, since NB2 excluded it deliberately. NB2's rule was derived
// from the convention of the day — "the convention posted a pass as `--approve`, so a
// non-APPROVED state is not that artifact" — and the convention is what #513 changed. The
// review-desk skill required the clean security pass to be posted in a shape that does
// NOT flip the board's review state to APPROVED while correctness findings stand, and the
// only shape it had was an issue COMMENT, which no review reader can see. gate (e)
// therefore could not be satisfied by the artifact it exists for, on any risk-classed PR.
// A COMMENT-event REVIEW is the shape that satisfies
// both constraints at once: GitHub records it in GET /pulls/{n}/reviews with a commit_id
// this reduction can head-pin on, and its state is COMMENTED, which never enters GitHub's
// approval reduction. The commit_id is caller-supplied on POST, not server-derived — what
// makes it truthful is that deskpost verifies it against the live head before submitting
// (see postVerdictReview in review.go). The pin is real; the guarantee is this tool's.
//
// It is NOT a widening of who may grant. Every review in this loop has already been
// filtered to reviewerBotLogin, so the only identity that can produce one is the reviewer
// App itself — the same identity that could post `--approve`. The state was never an
// authorization boundary; it was a ceremony check, and the ceremony moved.
//
// What the allow-list still excludes, and why each matters:
//
//   - PENDING — an unsubmitted draft review. GitHub returns PENDING reviews on this
//     endpoint TO THEIR AUTHOR, and deskpost reads as the author, so an abandoned draft
//     carrying the marker is visible here. It was never submitted; it asserts nothing.
//   - DISMISSED — an approval a maintainer explicitly dismissed. Reading a dismissal as a
//     standing grant inverts it.
//
// It also closes a divergence rather than opening one: deskboard's review reduction
// has never filtered on state at all, so a
// COMMENTED marker already counted there while deskpost refused it. The two now agree on
// the shape the desk actually posts.
var securityPassStates = map[string]bool{
	"APPROVED":  true, // legacy: `deskpost review --verdict approve`, security body
	"COMMENTED": true, // `deskpost security-review --verdict pass`
}

// securityPassAtHead reports whether the governing security verdict is a pass at the
// current head. Absence is never a pass, and a pass grants only at head (a standing fail,
// by contrast, blocks regardless of the commit it names — see securityVerdictStanding).
func securityPassAtHead(reviews []reviewInfo, head string) bool {
	return securityVerdictStanding(reviews, head) == secPass
}
