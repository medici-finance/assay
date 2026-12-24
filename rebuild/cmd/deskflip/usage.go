package main

const usage = `deskflip — the ready-flip gate (engine seam: LAND).

USAGE:
  deskflip <N> [--repo OWNER/NAME] [--root DIR] [--quiet] [--dry-run]
  deskflip --version

CONDITIONS. Every one is re-read here, in order; the first failure NAMES itself and
nothing is mutated:

  caller-role       $DESK_LOOP presents the review role's loop identity. The flip belongs
                    to the role that watched the review.
  app-token         the review role's App installation token is minted and readable, and
                    every forge call runs under it. There is NO ambient-credential
                    fallback: an unavailable token REFUSES (exit 5) naming the role and the
                    token path, because a flip written under an operator's own login reads
                    as a human decision and cannot be taken back.
  pr-open-draft     the PR is OPEN and still a draft. Anything else is nothing to flip.
  hold-until        the description holds the PR in draft with a line "Hold-until: #<number>",
                    naming a PR of the same repo that must merge first. Held until the forge
                    reports every named PR merged: one still open, closed unmerged or unreadable
                    is could-not-check (exit 6). A line that declares a hold but does not parse
                    refuses (exit 5). Removing the line is the only manual lift. Re-run by
                    head-stable against the re-read description.
  model-floor       the ready-flip is an authority-bearing write, so it requires a
                    strong-tier dispatch. The tier is read from the PR's DISPATCHER-ATTESTED
                    stamp (not a self-report): an attested below-tier dispatch, or a stamp
                    present-but-unreadable, is REFUSED with remediation. An UNATTESTED PR
                    (human-driven or pre-attestation) is not bricked — it proceeds with a
                    NOTICE. This is a floor, not a proof-of-model: it attests what the
                    dispatcher LAUNCHED, delegation downward stays legal, and escalating an
                    authority-bearing write upward does not. For incident recovery the env
                    toggle DESK_MODEL_FLOOR_OVERRIDE=1 bypasses the floor, and every bypass
                    is logged loudly (a silent one would nullify the layer). It is an env
                    toggle, never a wave-past-me flag on the verb.
  authoring-stamp   a PR whose description carries a "Worker-Attestation:" line must carry
                    the authored-model / authored-tier pair that record selected, applied by
                    a stamp authority. UNSTAMPED, MISMATCHED, or unattributable refuses and
                    prints the exact "deskdispatch --stamp-only ..." line (values read from
                    the record) that lands it; an unreadable record is could-not-check. A PR
                    with no such line is unaffected. Merge is human and --stamp-only refuses
                    a merged change, so ready is the last point the stamp can still land.
  reviewer-approved the reviewer App's latest CORRECTNESS verdict is APPROVED and was
                    submitted AT THE CURRENT HEAD. A verdict at an earlier head is STALE,
                    which is a distinct answer from "no verdict". A CHANGES_REQUESTED at
                    the current head BLOCKS whatever came after it — an APPROVE at an
                    unchanged head re-verifies nothing.
                    THREE EXEMPTIONS. (1) the CHECK-ONLY CR. A standing CHANGES_REQUESTED is
                    cleared without a code push only when ALL of: the CR body declares
                    "Blocked-On-Check: <check name>" as its sole finding; a later APPROVE
                    from the same reviewer at the same head cites "Cleared-Check-Run: <id>";
                    that run is in the rollup AT THAT HEAD, carries the check the CR named,
                    is a COMPLETED SUCCESS, and completed AFTER the CR was submitted.
                    Anything short of all five refuses exactly as before. Both lines are
                    read whole-line, emphasis-tolerant, and never from inside a fenced code
                    block; an ambiguous body (two lines disagreeing) reads as no claim.
                    (2) the DOCUMENTED BODY-EDIT RE-VERIFICATION. A CR whose sole blocker
                    is the PR body declares "Blocked-On-Body: <finding-id> <body-digest>";
                    it clears only when a later same-head correctness APPROVE carries all of
                    "Resolved-Body-Finding: <finding-id>" (the id the CR declared),
                    "Body-Reread-Digest: <digest>" (EQUAL to the live body's digest read by
                    this gate, and DIFFERENT from the CR's), and "CI-Green-At: <full head
                    sha>"; AND the forge's own record of the body's last edit (lastEditedAt,
                    read by this gate) is LATER than the CR — that, not the digests, is what
                    establishes the edit; absent refuses, unreadable is could-not-check.
                    A typed finding block on the CR
                    naming any other blocking finding, a CR also declaring another class,
                    or any clause short refuses. CI is still judged by checks-green. The
                    digest is SHA-256 of the body with carriage returns removed and
                    trailing newlines trimmed (shell recipe: tools/desk README).
                    (3) the MARKED SECURITY FAIL. A CR carrying "Security-Review: fail" is
                    never cleared by a correctness APPROVE. It clears at the same head only
                    when it also declares "Blocked-On-Body: <finding-id> <body-digest>", a
                    later "Security-Review: pass" from the same reviewer stands at that head
                    (a COMMENTED or APPROVED review, the states deskpost ready also admits
                    for a security pass; a DISMISSED or PENDING one clears nothing)
                    carrying "Body-Reread-Digest: <digest>" EQUAL to the live body's, the
                    forge records a body edit LATER than the fail, no later security fail
                    stands (a later unmarked fail blocks), and neither the fail, a later
                    fail, nor a pass at head after the fail also carries a correctness
                    "Verdict:" line, read as deskpost ready's lane classifier reads it.
                    The newest standing pass at head is the one read; a later DISMISSED or PENDING pass does not displace it. An
                    unmarked security fail standing at head blocks as before, until a new
                    commit; a security pass never clears a correctness CR.
  checks-green      every check at the head has completed successfully. A pending or
                    unreadable rollup is could-not-verify, never green.
  desk-decided      MECHANICAL: a Desk-decided body section, when present, must parse, and
                    the desk-decided label and the section must AGREE (one without the other
                    refuses). NOT mechanical, and read from the reviewer instead: the flip
                    refuses while a reviewer review AT THE CURRENT HEAD carries the fixed
                    line "Undeclared-desk-decision: <one line>" and no later decisive verdict
                    IN THE SAME LANE omits it — a security verdict never clears a
                    correctness finding, nor the reverse, and a COMMENTED note clears
                    nothing. Re-run by head-stable against the re-read. Absence of a
                    section alone, with no such finding and no label/section mismatch, is
                    NEVER refused.
  mergeable         the PR is mergeable. A conflicting PR is not flippable, and its
                    resolution is authored work that invalidates the approval anyway.
  security-verdict  on a RISK-CLASSED PR (a public repo is always one), an App review at
                    the CURRENT head carries the literal Security-Review: pass line. An
                    explicit fail at head blocks the flip whether risk-classed or not.
  lifecycle-preflight
                    binds only where the base branch's required status checks
                    include lifecycle-preflight (adoption is read from the server; an
                    unreadable required set refuses). There, a Brief: or
                    Cross-repo-brief: PR must carry a completed, successful
                    lifecycle-preflight CHECK RUN created by the github-actions App at
                    the current head. A commit status, a run from any other App, and a
                    missing, skipped, pending or failed run never grant a flip; a PR
                    that changes .github/workflows/ or .github/actions/ is refused
                    (its own job could produce the run). Authors:/Issue: PRs are
                    exempt; statusgen owns authoring-only, partial-delivery and
                    lifecycle policy. A Cross-repo-brief: PR is refused there with
                    the maintainer lane named: the check never judges it.
  not-reverted      the post-flip check (below) has not already returned the PR to draft at
                    the CURRENT head: its revert comment carries a hidden marker naming the
                    head and the cause it reverted for (mergeable, review, checks, rules,
                    coverage, unreadable), and a trusted comment carrying it for this head is
                    could-not-check (exit 6), naming the comment, while a fresh read of the
                    merge requirements shows that cause still holds. Once the read shows it
                    cleared, the revert no longer holds the head. A marker that records no
                    cause (written by an earlier release) or an unreadable read clears only
                    when the fresh read shows every requirement met. A failed read, an
                    unrecognised cause, or 3 reverts at one head keep holding. A new head
                    clears it. Read only for a draft PR.
  head-stable       the head AND the reviewer verdicts are re-read immediately before the
                    mutation. A moved head means the verified state is stale; an unchanged
                    head is not enough on its own, because a security verdict can be
                    RETRACTED at the same head while the checks above were running.

ON PASS it performs the ready mutation and swaps the queue-legibility labels: the PR stops
reading as waiting on the review lane and starts reading as waiting on the human.

AFTER THE FLIP it reads the forge's merge state (GitHub's mergeStateStatus) with the PR's
draft flag, re-reading an UNKNOWN or DRAFT state, or a PR that still reads as a draft, for up
to 30s: ready means mergeable per the forge. GitHub reports a draft as BLOCKED, so a read
that still shows the PR as a draft is never a revert.
  DIRTY             (and NOT a draft) the forge disagrees: the PR goes back to draft, one
                    comment names the state and the head and carries the not-reverted
                    marker (cause mergeable), the queue label is not swapped, and the exit is 5. If the
                    return to draft fails, the exit is 6 and nothing is retried.
  BLOCKED           (and NOT a draft) GitHub computes BLOCKED for the reader, so it then
                    reads the requirements every reader sees alike: no merge conflict
                    (mergeable), the review decision, and every required check at the
                    head. Any one unmet, a read that fails, or a base-branch rule the
                    read sees but does not evaluate (conversation resolution, signed
                    commits, a merge queue ...) reverts exactly as DIRTY does, the comment
                    naming each one and the marker recording its cause. A mergeable
                    verdict of UNKNOWN (the forge recomputing after the base moved) is
                    re-read within the same 30s bound; still UNKNOWN then, it is
                    could-not-check and never a recorded cause. All met, with no such
                    rule: the PR stays ready with a could-not-check comment and notice.
  CLEAN, HAS_HOOKS, UNSTABLE, BEHIND
                    (and NOT a draft) the PR stays ready.
  anything else     still unsettled at 30s (UNKNOWN, or still a draft), or unreadable: the
                    PR stays ready, one comment says the verdict could not be checked, and
                    a could-not-verify notice is printed.

There is NO override flag, no un-ready verb, and no merge verb. The return to draft above is
the only un-ready and is never a verb of its own (ruling: https://github.com/medici-finance/assay/issues/6242#issuecomment-6812384155).
The merge is the human's.

Exit: 0 flipped or already-flipped · 3 disabled · 5 refused (a condition failed, named, or
the forge's merge state reverted the flip) · 6 unverifiable (a condition could not be read,
or the revert failed).`
