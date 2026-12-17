package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

const toolName = "deskflip"

// Condition names — the verb's contract. A refusal names exactly one of these, and a
// caller (a loop, a runbook, a human reading the line) keys on it. A name that drifts
// breaks every consumer, so these are constants.
const (
	condCallerRole         = "caller-role"
	condAppToken           = "app-token"
	condPROpenDraft        = "pr-open-draft"
	condHoldUntil          = deskkit.HoldUntilCondition
	condModelFloor         = "model-floor"
	condAuthoringStamp     = deskkit.AuthoringStampCondition
	condReviewerApproved   = "reviewer-approved"
	condChecksGreen        = "checks-green"
	condMergeable          = "mergeable"
	condSecurityVerdict    = "security-verdict"
	condLifecyclePreflight = "lifecycle-preflight"
	condDeskDecided        = deskkit.DeskDecidedCondition
	condNotReverted        = "not-reverted"
	condHeadStable         = "head-stable"
)

// flipConditions is the ordered condition list, pinned by a test so a condition cannot be
// silently dropped or reordered. The order is deliberate: the cheap, no-network refusals
// come first, and the head re-read comes LAST because its whole purpose is to be the final
// thing checked before the mutation.
//
// THE ORDER IS COST-ORDERED, AND THE COSTS WERE MEASURED. Every condition here is
// individually necessary — all nine must hold — so the order changes nothing about WHICH
// PRs flip. What it changes is how much a REFUSAL costs, and that is worth ordering for:
// measured over 2,704 recorded invocations on one operating desk host, 1,185 non-OK outcomes
// named a condition, and `checks-green` named 651 of them (54.9%) — more than
// `reviewer-approved` (224), `security-verdict` (148), `mergeable` (99), `pr-open-draft`
// (43) and `model-floor` (16) combined. It used to be evaluated sixth, so the commonest
// refusal was also the most expensive one to reach: every one of those 651 runs bought the
// model-floor read and the reviews read before learning a check was red.
//
// Per condition, why it sits where it does:
//
//   - caller-role, app-token — first, unchanged. The first is the no-network identity gate;
//     the second must precede the FIRST forge call so no read and no write can happen on an
//     ambient credential, and it is where the forge itself is resolved.
//   - pr-open-draft — third, unchanged. It performs the ONE read every condition below
//     consumes: the head, the base ref, the draft flag, the labels, the mergeable verdict.
//   - mergeable — MOVED UP, seventh to fourth. It costs NOTHING: it reads `pr.Mergeable`, a
//     field the pr-open-draft read already populated, and issues no forge call of its own. A
//     zero-read condition has no business sitting behind three that each cost at least one.
//   - reviewer-approved, then checks-green — this pair's relative order is UNCHANGED, and
//     deliberately so. Cost alone would put checks-green first, but checkonlycr_test.go
//     records the opposite rule for a reason that outranks cost: when a standing
//     CHANGES_REQUESTED claims the check-only exemption, the exemption must decide first, or
//     an operator rejected for a reason that was never about CI is sent to the CI gate to
//     look for it. Both read the SAME rollup, and since it is now read once (checksAtHeadOnce)
//     the second of the two is free anyway, so the cost argument for swapping them has
//     largely evaporated.
//   - model-floor — MOVED DOWN, fourth to seventh. It is the one that made a checks-green
//     refusal expensive: it buys a PAGINATED label-event timeline read, and a PR refused for a
//     red check or a conflict paid for that timeline and discarded it.
//   - security-verdict — kept near the end: it walks a PAGINATED changed-file list, the most
//     expensive read in the gate.
//   - head-stable — LAST, unchanged, because its whole purpose is to be the final thing
//     checked before the mutation.
//
// What this costs a REFUSAL, in forge reads: a `mergeable` refusal is now 1 (the PR document)
// rather than 4; a `checks-green` refusal is now 3 (PR, reviews, rollup) rather than 4, the
// one dropped being the paginated timeline. No condition was added, removed, weakened, or
// made conditional, and no refusal's condition NAME changed — callers key on those names, and
// a name that drifts breaks every one of them.
//
// desk-decided (attention-budget/19) is ADDITIVE to this measured ordering, not a
// re-derivation of it: it sits right after checks-green per the brief's own ground rules
// ("the new condition is additive and evaluated after the checks-green read"), reads only the
// PR's own labels/body (already in hand from pr-open-draft) and the reviews already read for
// reviewer-approved — no new paginated read — so it costs nothing extra ahead of model-floor
// and security-verdict, the two conditions the cost ordering above exists to protect.
//
// authoring-stamp (#6855) is ADDITIVE too, and sits right after model-floor because it reads
// the SAME label timeline model-floor already paid for (read once, shared). It applies only to
// a change whose description carries a `Worker-Attestation:` line; such a change must carry the
// dispatcher-applied authored-model / authored-tier pair its record selected, or the flip
// refuses and prints the `deskdispatch --stamp-only` line that lands it. Its one extra read is
// the attestation record, made only for an attested change. It never ADMITS anything: a change
// with no line passes exactly as before.
//
// not-reverted (medici-finance/assay#6253 review F2) is ADDITIVE too, and sits right before
// head-stable. It reads the change's comments once, for the post-flip backstop's revert marker
// at the current head: a head the backstop already returned to draft is never flipped again,
// or the revert would repeat on every tick. It runs only when there is a ready mutation to
// guard (a draft PR), and it never ADMITS anything: a match refuses, no match passes.
//
// hold-until (#8391) sits right after pr-open-draft: it reads the description that step
// already returned, and costs a forge read only when the description declares a hold. It
// refuses until every change a `Hold-until:` line names has merged, and never ADMITS anything.
var flipConditions = []string{
	condCallerRole,
	condAppToken,
	condPROpenDraft,
	condHoldUntil,
	condMergeable,
	condReviewerApproved,
	condChecksGreen,
	condDeskDecided,
	condModelFloor,
	condAuthoringStamp,
	condSecurityVerdict,
	condLifecyclePreflight,
	condNotReverted,
	condHeadStable,
}

// flipRole is the loop identity that OWNS the ready-flip: the role that watched the
// review. The flip stays with the desk that watched the review — a flip issued by a
// session that did not watch it is a flip whose preconditions nobody was tracking as they
// changed.
const flipRole = "review-desk"

// reviewerRole is the roster role whose App verdict governs the correctness gate. The
// login itself is NEVER a literal here: it is read from the roster binding, so a
// deployment's own App identity stays in configuration and out of published source.
const reviewerRole = "reviewer"

// The two queue-legibility labels. A PR carries exactly one of them, and the flip SWAPS
// them: before the flip the PR is waiting on the review lane, after it the PR is waiting
// on the human's merge. Keeping them mutually exclusive is what makes the queue readable
// at a glance — two labels, or none, and a human has to open the PR to find out who it is
// waiting on.
const (
	labelBeforeFlip = "authorization-needed"
	labelAfterFlip  = "approval-needed"
)

type flipOpts struct {
	pr     int
	repo   string
	root   string
	quiet  bool
	dryRun bool
	// flipped, when non-nil, is set true once the ready mutation itself has succeeded. It is
	// what lets audit tell a real flip from the success paths that write nothing (a dry run,
	// an already-ready PR), because only a real flip renews the HEARTBEAT lease (#6510).
	flipped *bool
}

func cmdFlip(args []string) error {
	fs := flag.NewFlagSet("deskflip", flag.ContinueOnError)
	fs.SetOutput(new(strings.Builder))
	repo := fs.String("repo", "", "owner/name the PR belongs to (default: derived from --root's origin)")
	root := fs.String("root", ".", "checkout whose origin names the repo, when --repo is omitted")
	quiet := fs.Bool("quiet", false, "suppress the per-condition OK lines")
	dryRun := fs.Bool("dry-run", false, "check every condition and stop before the mutation")
	applyOverride, _ := deskkit.RegisterOutboundOverride(fs, "deskflip", "flip")

	if len(args) == 0 {
		return deskkit.Refused("deskflip requires a PR number")
	}
	n, err := strconv.Atoi(args[0])
	if err != nil || n <= 0 {
		return deskkit.Refused("deskflip: first argument must be a positive PR number, got " + args[0])
	}
	if perr := fs.Parse(args[1:]); perr != nil {
		return deskkit.Refused("deskflip: bad flags: " + perr.Error())
	}
	if oerr := applyOverride(); oerr != nil {
		return oerr
	}
	if fs.NArg() != 0 {
		return deskkit.Refused("deskflip: unexpected extra arguments after <N>: " + strings.Join(fs.Args(), " "))
	}

	var flipped bool
	o := flipOpts{pr: n, repo: *repo, root: *root, quiet: *quiet, dryRun: *dryRun, flipped: &flipped}
	ferr := flip(o)
	audit(o, ferr)
	return ferr
}

// semantic: S-review-verdict
func flip(o flipOpts) error {
	// --- caller-role -------------------------------------------------------------
	if err := checkCallerRole(); err != nil {
		return err
	}
	o.say("%s OK: caller presents %s", condCallerRole, flipRole)

	repo, err := o.resolveRepo()
	if err != nil {
		return err
	}
	if !deskkit.IsAllowedRepo(repo) {
		return deskkit.Refused(fmt.Sprintf(
			"condition %s: %s is not in the desk repo set — this verb flips only PRs in repos the desk is "+
				"rostered to act on.", condPROpenDraft, repo))
	}
	// The reviewer role must be BOUND before any verdict is read. Comparing an author
	// against an empty identity is how a review nobody wrote matches the reviewer App.
	if rerr := deskkit.RequireRole(reviewerRole); rerr != nil {
		return deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: %v", condReviewerApproved, rerr), nil)
	}
	reviewerLogin, _ := deskkit.RoleAppLogin(reviewerRole)
	fr, ferr := forgeRepoOf(repo)
	if ferr != nil {
		return ferr
	}

	// --- app-token ---------------------------------------------------------------
	// Before the FIRST forge call, so no read and no write can happen on the ambient
	// credential even if a later condition refuses. This step is also where the FORGE is
	// resolved: which forge serves this repo is the resolver's answer (roster binding, else
	// an unambiguous origin host, else a refusal), never this verb's assumption.
	fg, res, err := checkAppToken(o, fr)
	if err != nil {
		return err
	}

	// --- pr-open-draft -----------------------------------------------------------
	pr, err := readPR(o, fg, fr)
	if err != nil {
		return err
	}
	if !strings.EqualFold(pr.State, "OPEN") {
		return deskkit.Refused(fmt.Sprintf(
			"condition %s: PR #%d in %s is %s, not open — there is nothing to flip.",
			condPROpenDraft, o.pr, repo, strings.ToLower(pr.State)))
	}
	// alreadyReady marks the already-out-of-draft path (#987). It is deliberately NOT a
	// shortcut around the gate any more: every condition below still runs regardless of the
	// queue label's state, and only the mutation decided at the very bottom differs from the
	// still-draft path. relabelOnly is the narrower fact of whether that already-ready PR's
	// queue label needs a WRITE.
	//
	// WHY THE LABEL WRITE IS GATED, AND WHY "ALREADY READY" IS NO LONGER A FREE PASS (#987).
	// Writing `approval-needed` is not bookkeeping — it is an ASSERTION to every human
	// reading the queue that the review lane is finished with this PR and only a merge is
	// outstanding. On a PR that is no longer a draft that assertion can be false in TWO
	// distinct ways: (1) a human may have flipped it by hand and it was since pushed to —
	// the stale-label case this gate has always re-checked — or (2) the label already reads
	// correctly while a LANE'S last-seen verdict sits behind the PR's actual head: a security
	// pass pinned to an old commit, with a later, unrelated correctness re-review landing at
	// a new head that the security lane never saw. The PREVIOUS fast path treated
	// `isDraft == false && label correct` as proof the verdicts were current and returned
	// "nothing to do" without reading a single review or check — which is exactly how a PR
	// can sit ready-for-human-merge indefinitely while new, unreviewed content lands on it.
	// So every already-ready PR, whatever its label state, now runs the SAME full re-gate a
	// fresh flip runs — including the reviewer-approved and security-verdict lanes AT THE
	// CURRENT HEAD — and only once every condition below has held does it fall through to
	// "nothing to do" or "relabel" at the bottom of this function.
	alreadyReady := !pr.IsDraft
	relabelOnly := false
	if alreadyReady {
		if hasLabel(pr.Labels, labelAfterFlip) && !hasLabel(pr.Labels, labelBeforeFlip) {
			o.say("%s: PR #%d is already ready-for-human and its queue label is correct; re-gating every "+
				"lane before reporting nothing to do — a correct label is not proof the verdicts are still "+
				"current at this head", condPROpenDraft, o.pr)
		} else {
			relabelOnly = true
			o.say("%s: PR #%d is already ready-for-human but its queue label is stale; re-gating before the "+
				"label write", condPROpenDraft, o.pr)
		}
	}
	head := strings.TrimSpace(pr.HeadRefOid)
	if head == "" {
		return deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: PR #%d reports no head commit, so every at-head comparison below would go "+
				"vacuous at once — exactly when there is least reason to believe any of them.",
			condPROpenDraft, o.pr), nil)
	}
	if alreadyReady {
		o.say("%s OK: open, already flipped, at %s", condPROpenDraft, short(head))
	} else {
		o.say("%s OK: open + draft at %s", condPROpenDraft, short(head))
	}

	// The rollup at this head is read AT MOST ONCE for the whole flip, and two conditions
	// consume it: reviewer-approved's check-only-CR exemption and checks-green. The reader is
	// created here, where the head it is addressed by is first known, so neither consumer owns
	// it and neither can buy a second round trip for the same fact. Each wraps the same raw
	// outcome in its OWN condition's message (see checksAtHeadOnce).
	rollupAtHead := checksAtHeadOnce(fg, fr, head)

	// --- hold-until --------------------------------------------------------------
	if err := deskkit.HoldUntilGate(pr.Body, fr, fg); err != nil {
		return err
	}
	o.say("%s OK: no unlifted hold in the description", condHoldUntil)

	// --- mergeable ---------------------------------------------------------------
	rawMergeStatus := ""
	if pr.change != nil {
		rawMergeStatus = pr.change.GitLabMergeStatus
	}
	if err := checkMergeableCondition(o, o.pr, pr.Mergeable, rawMergeStatus); err != nil {
		return err
	}

	// --- reviewer-approved -------------------------------------------------------
	// One memoized reader serves BOTH calls to checkReviewerApproved — this one and the
	// post-TOCTOU re-check at the same head — so the exemption's rollup read happens at most
	// once per flip, and both calls decide on the same set of runs. Built unconditionally: it
	// costs nothing until a check-runs read actually happens inside it.
	runsAtHead := checkRunsAtHeadReader(o, rollupAtHead, head)
	// The head commit's committer date, read at most once and only when a grant at head
	// exists: a forge can re-anchor an older review onto a newer head (#3093), so an APPROVED
	// or security pass "at head" grants only when it was submitted at or after the head commit
	// existed. See withoutStaleGrants.
	headAt := headCommittedAtReader(fg, fr, head)
	// The body-edit exemption's "edited after the CR" clause is a FORGE fact — the PR body's
	// own last-edited time — read only when a standing CR has declared that class, and read
	// fresh on each call so the post-TOCTOU re-check sees an edit made in between.
	bodyEditedAt := bodyEditedAtReader(fg, fr, o.pr)

	// A forge that implements the merge-hold op set (the forge-gitlab merge-hold brief)
	// answers this read with the marker thread's own state; one that does not (GitHub, whose
	// twin control is server-side branch protection) answers the typed not-applicable, and
	// the ORIGINAL note/approval-based correctness lane below is the whole gate, exactly as
	// before this brief. The two lanes are never both consulted for the same forge, and this
	// read never touches the project approval-configuration route (`/projects/:id/approvals`)
	// that 403s on gitlab.com Free (#1091) — that route belongs to the note/approval lane's
	// OWN read (ReviewsAtHead), deferred below until it is known this forge needs it.
	hold, holdErr := fg.ReadMergeHold(fr, o.pr)
	if holdErr != nil {
		return deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: PR #%d's merge-hold could not be read: %v", condReviewerApproved, o.pr, holdErr), holdErr)
	}

	// reviews is every review as read; grantReviews is the same list with the STALE grants at
	// head removed (#3093) — the set the two GRANTING conditions (reviewer-approved,
	// security-verdict) decide on. desk-decided reads the unfiltered list: it refuses on
	// findings, and a finding on a stale review is still a finding.
	var reviews, grantReviews []reviewInfo
	if hold.State == deskkit.MergeHoldNotApplicable {
		reviews, err = readReviews(o, fg, fr)
		if err != nil {
			return err
		}
		if grantReviews, err = withoutStaleGrants(reviews, reviewerLogin, head, condReviewerApproved, headAt); err != nil {
			return err
		}
		if err := checkReviewerApproved(reviewerLogin, grantReviews, head, liveBodyRead{Body: pr.Body, EditedAt: bodyEditedAt}, o.pr, runsAtHead); err != nil {
			return err
		}
		o.say("%s OK: %s APPROVED at %s", condReviewerApproved, reviewerLogin, short(head))
	} else {
		if err := checkMergeHoldApproved(hold, fg, fr, reviewerLogin, o.pr, head); err != nil {
			return err
		}
		o.say("%s OK: merge-hold resolved by %s at %s", condReviewerApproved, reviewerLogin, short(head))
		// The security lane below still needs the review/note content (Security-Review
		// markers); that lane keeps its OWN gate and whatever pre-existing exposure it has to
		// the forge's review-read route (task 3: "the security lane keeps its own gate") —
		// unrelated to, and unchanged by, this brief's reviewer-approved condition.
		reviews, err = readReviews(o, fg, fr)
		if err != nil {
			return err
		}
		if grantReviews, err = withoutStaleGrants(reviews, reviewerLogin, head, condSecurityVerdict, headAt); err != nil {
			return err
		}
	}

	// --- checks-green ------------------------------------------------------------
	// Reduce to the LATEST run per check NAME first — branch protection's own rule — so a
	// superseded run (an older CANCELLED, a stale QUEUED left by a push+pull_request
	// double-trigger) does not count against a PR whose current run for that name is green.
	// The reduction changes only WHICH run is judged, never HOW: the reduced set flows
	// through the same evaluation, so a name whose LATEST run is red/pending still blocks.
	rollup, err := readChecks(o, rollupAtHead, head)
	if err != nil {
		return err
	}
	checks := latestPerRollupName(rollup)
	switch evalRollup(checks) {
	case ciFail:
		return deskkit.Refused(fmt.Sprintf(
			"condition %s: the latest run of a check at %s is not green — %s. Each check is judged by its "+
				"latest run at this head, so an earlier run a later one superseded is not counted here. A red "+
				"rollup outranks any local verification: CI runs the real toolchain and a local trace does not.",
			condChecksGreen, short(head), strings.Join(failedChecks(checks), ", ")))
	case ciPending:
		return deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: checks at %s are not positively green — %s. Not-yet-green is could-not-verify, "+
				"never green.", condChecksGreen, short(head), strings.Join(pendingChecks(checks), ", ")), nil)
	case ciEmpty:
		// An ABSENT rollup is the config-vs-reality fork. The roster's coarse ci-tag says
		// whether the repo "runs CI" — but a repo can run CI without REQUIRING any check to
		// merge (checks that never fire on App-authored PRs, or a branch with no required
		// checks at all), and GitHub itself would merge such a PR. So the gate keys on what the
		// forge ACTUALLY enforces: the required-status-check set on the PR's base branch.
		//
		//   required set NON-EMPTY  → the absent rollup means those checks have not reported;
		//                             that is not green (could-not-verify), so refuse.
		//   required set EMPTY      → nothing gates the merge on a check, so the absent rollup
		//                             is everything there will ever be — GREEN.
		//   could-not-read the set  → fail CLOSED: refuse rather than assume none required.
		required, rerr := readRequiredChecks(o, fg, fr, condChecksGreen, pr.BaseRef, head)
		if rerr != nil {
			return rerr
		}
		if len(required) > 0 {
			return deskkit.Unverifiable(fmt.Sprintf(
				"condition %s: no check rollup at %s, but %s requires %d status check(s) on %q (%s) — an absent "+
					"rollup when checks ARE required means they have not reported yet, which cannot be read as "+
					"green.", condChecksGreen, short(head), repo, len(required), pr.BaseRef,
				strings.Join(required, ", ")), nil)
		}
		// The base branch requires no status checks: an empty rollup is everything there will
		// ever be, and nothing GitHub enforces is missing. Flip is allowed on this condition.
		o.say("%s: no rollup at %s and %s requires no status checks on %q — nothing gates the merge on a check",
			condChecksGreen, short(head), repo, pr.BaseRef)
	case ciGreen:
		// A GREEN rollup reports only on the checks that ACTUALLY REPORTED. A required verdict
		// that never reported at all is not red or pending — it is ABSENT from the rollup
		// entirely, so evalRollup, which reads only present entries, calls the rollup green with
		// the missing gate simply not there. The leak-sweep disclosure gate is exactly this
		// shape: its verdict is a commit status posted OUT OF BAND (a separate control-based
		// sweep on its own schedule — leaksweep-pattern.yml, and the forge-neutral
		// leak-gate-shape reference doc), so a head that never received it shows a green rollup and a gate
		// that never ran. An absent required verdict is could-not-check, never "no objection":
		// the flip cross-checks that every branch-protection-required context is PRESENT in the
		// rollup and refuses when one is missing — the same three-state contract the empty-rollup
		// arm above applies, extended to a rollup that is non-empty but incomplete.
		required, rerr := readRequiredChecks(o, fg, fr, condChecksGreen, pr.BaseRef, head)
		if rerr != nil {
			return rerr
		}
		if missing := missingRequiredChecks(checks, required); len(missing) > 0 {
			return deskkit.Unverifiable(fmt.Sprintf(
				"condition %s: the rollup at %s is green but %s requires %d status check(s) that did not "+
					"report on this head at all (%s) — an absent required verdict is could-not-check, never a "+
					"pass. The leak-sweep disclosure gate posts its verdict out of band, so a head missing it "+
					"reads as green-with-the-gate-absent; absence is never 'no objection'.",
				condChecksGreen, short(head), repo, len(missing), strings.Join(missing, ", ")), nil)
		}
	}
	// A green reading of the rollup is not yet the forge's: a check suite with no conclusion and
	// no runs is invisible to the rollup yet holds the merge gate (#6234).
	if err := checkSuitesHold(o, fg, fr, head); err != nil {
		return err
	}
	o.say("%s OK: %d check(s) green at %s", condChecksGreen, len(checks), short(head))

	// --- desk-decided --------------------------------------------------------------
	// Attention-budget/19, option A (the driver's ruling on #1677): refuse the flip
	// ONLY on a FINDING — the reviewer's `Undeclared-desk-decision:` line at the current
	// head, or the label/block disagreeing with each other. Absence of a block, by itself,
	// is NEVER a refusal (Verify row 6) — this condition only ADDS a refusal path over the
	// pre-existing eight; it narrows nothing an existing PR could already do.
	if err := checkDeskDecided(o, pr, reviews, reviewerLogin, head); err != nil {
		return err
	}
	o.say("%s OK: label/block agree and no reviewer finding stands at %s", condDeskDecided, short(head))

	// --- model-floor -------------------------------------------------------------
	// The authority-bearing-write floor: a ready-flip requires a strong-tier dispatch. It
	// is read from the target PR's dispatcher-attested tier stamp (the applier-aware reader,
	// so a self-applied stamp is worthless), and it fails CLOSED — an attested below-tier
	// dispatch, or a stamp present-but-unreadable, refuses. An UNATTESTED PR (human-driven
	// or pre-attestation) is not bricked: it proceeds with a NOTICE. The override is loud.
	events, err := readLabelEvents(o, fg, fr)
	if err != nil {
		return err
	}
	if err := checkModelFloor(o, stampTimelineOf(pr.Labels, events)); err != nil {
		return err
	}

	// --- authoring-stamp ---------------------------------------------------------
	// An attested worker change (#6855) must carry the authoring stamp its record selected
	// before it leaves draft: `--stamp-only` refuses a merged change, so a stamp missing at
	// merge can never land. Reads the SAME timeline model-floor just read, plus the record.
	readRecord := onceWorkerRecord(fg)
	if err := checkAuthoringStamp(o, fr, pr.HeadRef, pr.Body, stampTimelineOf(pr.Labels, events), readRecord); err != nil {
		return err
	}

	// --- security-verdict --------------------------------------------------------
	// The changed-file list is read HERE, in full, and only here: it is the security
	// lane's input and nothing above needs it. Both calls to checkSecurityVerdict — this
	// one and the post-TOCTOU re-check below — are handed the SAME walked list, matching
	// how they share `pr`. The head is re-read between them, and a moved head refuses
	// before the second call, so a stale list can never be what a flip is decided on.
	files, err := readChangedFiles(o, fg, fr)
	if err != nil {
		return err
	}
	if err := checkSecurityVerdict(o, repo, pr, files, grantReviews, reviewerLogin, head); err != nil {
		return err
	}
	o.say("%s OK: %d changed file(s) read", condSecurityVerdict, len(files))

	// Adoption is read from the server, never assumed: the condition binds only where the
	// base branch's required status checks name lifecycle-preflight. Memoized so the
	// required set is read once for this flip.
	var (
		requiredRead bool
		requiredSet  []string
		requiredErr  error
	)
	requiredForLifecycle := func() ([]string, error) {
		if !requiredRead {
			requiredRead = true
			requiredSet, requiredErr = readRequiredChecks(o, fg, fr, condLifecyclePreflight, pr.BaseRef, head)
		}
		return requiredSet, requiredErr
	}
	lifecycleAdopted, err := checkLifecyclePreflight(pr.Body, files, checks, head, o.pr, lifecycleSubjectReader(fg, fr), requiredForLifecycle, bodyEditedAt)
	if err != nil {
		return err
	}
	if lifecycleAdopted {
		o.say("%s OK: delivery check succeeded at %s (check run by %s)", condLifecyclePreflight, short(head), lifecycleProducerApp)
	} else {
		o.say("%s OK: no Brief:/Cross-repo-brief: delivery declared, or %q does not require %s (not adopted)", condLifecyclePreflight, pr.BaseRef, condLifecyclePreflight)
	}

	if !alreadyReady {
		if err := checkNotReverted(o, fg, fr, head); err != nil {
			return err
		}
	}

	// --- head-stable (TOCTOU) ----------------------------------------------------
	// The ready mutation has no compare-and-swap, so the head is re-read HERE, after every
	// condition above and immediately before the mutation. A head that moved means each
	// verdict above was read against code that is no longer what would flip.
	head2, body2, labels2, err := readHead(o, fg, fr)
	if err != nil {
		return err
	}
	if head2 != head {
		return deskkit.Refused(fmt.Sprintf(
			"condition %s: the head moved during the checks (%s -> %s) — every condition above was verified "+
				"against code that is no longer current. No flip; re-run against the new head.",
			condHeadStable, short(head), short(head2)))
	}
	// A STABLE HEAD IS NOT A STABLE VERDICT. Re-reading only the head catches a push, and a
	// push is not the only thing that can invalidate the decision: a reviewer can post a
	// `Security-Review: fail` — a deliberate retraction — at the SAME head, between the
	// reviews read above and the mutation below. The head does not move for that, so a
	// head-only re-read reports "still current" and the flip proceeds over a live
	// retraction. The verdicts are therefore re-read too, and both gates re-run against the
	// fresh list.
	//
	// The window is small, but it is exactly the window a reviewer uses: they are looking at
	// the PR at the moment the desk is deciding about it. Cost is one extra read; the thing
	// it prevents is flipping a PR whose security verdict was withdrawn seconds earlier.
	reviews2, err := readReviews(o, fg, fr)
	if err != nil {
		return err
	}
	grantCond := condReviewerApproved
	if hold.State != deskkit.MergeHoldNotApplicable {
		grantCond = condSecurityVerdict // the hold, not a review, is reviewer-approved's grant there
	}
	grantReviews2, err := withoutStaleGrants(reviews2, reviewerLogin, head, grantCond, headAt)
	if err != nil {
		return err
	}
	if hold.State == deskkit.MergeHoldNotApplicable {
		// body2 is the body as re-read here, not the first read's: the body-edit exemption
		// binds the reviewer's documented re-read to the LIVE body, and a body edited between
		// the two reads is exactly the change that re-read must see.
		if err := checkReviewerApproved(reviewerLogin, grantReviews2, head, liveBodyRead{Body: body2, EditedAt: bodyEditedAt}, o.pr, runsAtHead); err != nil {
			return err
		}
	} else {
		hold2, herr := fg.ReadMergeHold(fr, o.pr)
		if herr != nil {
			return deskkit.Unverifiable(fmt.Sprintf(
				"condition %s: PR #%d's merge-hold could not be re-read: %v", condReviewerApproved, o.pr, herr), herr)
		}
		if err := checkMergeHoldApproved(hold2, fg, fr, reviewerLogin, o.pr, head); err != nil {
			return err
		}
	}
	if err := checkSecurityVerdict(o, repo, pr, files, grantReviews2, reviewerLogin, head); err != nil {
		return err
	}
	// desk-decided re-runs against the SAME re-read (review finding F2 on attention-budget/19's
	// PR): an `Undeclared-desk-decision:` line posted at this head during the checks, or a body
	// or label edited between the reads, is exactly the change this re-read exists to see.
	// The body can acquire a delivery trailer without a head change. The check observed
	// above judged the FIRST body; a changed body that declares (or declared) a delivery
	// is unjudged, so refuse before any mutation. An unchanged body was judged above.
	if body2 != pr.Body && (lifecycleDelivery(pr.Body) || lifecycleDelivery(body2)) {
		adopted, err := lifecycleAdoptedOn(requiredForLifecycle)
		if err != nil {
			return err
		}
		if adopted {
			return deskkit.Unverifiable(fmt.Sprintf("condition %s: the PR body changed during gating; rerun lifecycle-preflight for the current declaration", condLifecyclePreflight), nil)
		}
	}
	pr2 := pr
	pr2.Body = body2
	pr2.Labels = labels2
	if err := checkDeskDecided(o, pr2, reviews2, reviewerLogin, head); err != nil {
		return err
	}
	// hold-until re-runs against the re-read body: a hold added during the checks moves no head.
	if err := deskkit.HoldUntilGate(body2, fr, fg); err != nil {
		return err
	}
	// authoring-stamp re-runs against the re-read body and labels: a stamp removed, or a body
	// line edited, between the reads moves no head. The record read is reused, not repeated.
	if err := checkAuthoringStamp(o, fr, pr.HeadRef, body2, stampTimelineOf(labels2, events), readRecord); err != nil {
		return err
	}
	o.say("%s OK: still %s, and the verdicts at that head are unchanged", condHeadStable, short(head))

	if o.dryRun {
		obo, oerr := deskkit.OnBehalfOfLine("", repo)
		if oerr != nil {
			return oerr
		}
		fmt.Printf("deskflip: DRY RUN — every condition holds for %s#%d at %s (%d/%d); stopped before the "+
			"mutation. trailer: %s\n", repo, o.pr, short(head), len(flipConditions), len(flipConditions), obo)
		return nil
	}

	// alreadyReady: the PR is already out of draft, so there is no ready mutation to make.
	// Reaching here means every condition above — including the reviewer-approved and
	// security-verdict lanes AT THE CURRENT HEAD — just held on a full re-gate (#987), so
	// the only question left is whether the queue label needs reconciling.
	if alreadyReady {
		if relabelOnly {
			if err := ensureLabelSwap(o, fg, fr, pr); err != nil {
				return err
			}
			fmt.Printf("deskflip: RELABELLED %s#%d — already ready-for-human at %s, queue label reconciled "+
				"after a full re-gate.\n", repo, o.pr, short(head))
			return nil
		}
		fmt.Printf("deskflip: %s#%d is already ready-for-human at %s, its queue label is correct, and every "+
			"lane's verdict is confirmed current at this head — nothing to do.\n", repo, o.pr, short(head))
		return nil
	}

	// On-behalf-of trailer (multi-principal/01). The ready-flip mutation itself
	// (deskkit.ReadyFlip below) carries no body or commit message to stamp a trailer
	// onto — it is a pure state transition (draft → ready) with no text surface at all —
	// so this verb's write is: resolve the principal as a PRECONDITION of the mutation,
	// refusing (exit 5) rather than flip without one, and name it in the success line so
	// the record of WHO this flip was on behalf of survives in the same place every other
	// deskflip decision does (stdout, which the desk's audit capture already retains).
	obo, oerr := deskkit.OnBehalfOfLine("", repo)
	if oerr != nil {
		return oerr
	}

	// The mutation. The opaque change id is the one the PR READ returned — deskkit.ReadyFlip
	// takes the change rather than an id string precisely so this call site cannot compose
	// one, and refuses could-not-check (naming forge and operation, writing nothing) when the
	// resolved backend serves none.
	if err := deskkit.ReadyFlip(res, fg, pr.change); err != nil {
		msg := fmt.Sprintf("the ready mutation on %s#%d failed (%s) — the PR is still a draft.",
			repo, o.pr, firstLine(err.Error()))
		// The backend's own CLASS is preserved rather than flattened: a refusal (a change id
		// the backend will not act on) and a could-not-check (a transport or permission
		// failure) call for different operator responses, and collapsing both to one exit
		// code is how a settled state gets retried forever.
		if deskkit.ExitCodeOf(err) == deskkit.ExitRefused {
			return deskkit.Refused(msg)
		}
		return deskkit.Unverifiable(msg, err)
	}
	if o.flipped != nil {
		*o.flipped = true
	}
	// The post-flip backstop (#6242): ready means mergeable per the forge. A revert returns
	// here, before the queue label moves to the merge queue.
	if err := readyBackstop(fg, fr, o.pr, pr.change, head); err != nil {
		return err
	}
	if err := ensureLabelSwap(o, fg, fr, pr); err != nil {
		return err
	}
	fmt.Printf("deskflip: FLIPPED %s#%d ready-for-human at %s — the merge is the human's. (%s)\n",
		repo, o.pr, short(head), obo)
	return nil
}

// checkNotReverted refuses a head the post-flip backstop already returned to draft
// (medici-finance/assay#6253 review F2). The backstop's revert comment carries a hidden marker
// naming the head and the causes it reverted for (deskkit.ReadyBackstopRevertMarkerFor); a
// trusted comment carrying it for the CURRENT head means this flip would be reverted again,
// so the flip stops as could-not-check and names the comment, until a fresh read of the merge
// requirements shows the recorded cause no longer holds (#7096, deskkit.NotRevertedHold). A
// new head clears it too. An unreadable comment thread, or a fresh read that fails, is
// could-not-check: the condition cannot be shown to hold.
func checkNotReverted(o flipOpts, fg deskkit.Forge, fr deskkit.ForgeRepo, head string) error {
	comments, err := fg.ListCommentsTyped(fr, o.pr, deskkit.TargetChange)
	if err != nil {
		return deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: PR #%d's comments could not be read, so whether the post-flip check already "+
				"reverted this head is unknown: %s", condNotReverted, o.pr, firstLine(err.Error())), err)
	}
	reread := func() (*deskkit.MergeRequirements, error) { return fg.MergeRequirements(fr, o.pr) }
	reason, held := deskkit.NotRevertedHold(comments, o.pr, head, short(head), reread)
	if held {
		return deskkit.Unverifiable(fmt.Sprintf("condition %s: %s", condNotReverted, reason), nil)
	}
	if reason != "" {
		o.say("%s OK: %s", condNotReverted, reason)
		return nil
	}
	o.say("%s OK: no post-flip revert recorded at %s", condNotReverted, short(head))
	return nil
}

// checkCallerRole enforces the ownership ruling: the ready-flip belongs to the role that
// watched the review.
//
// An UNRECOGNISED loop name is could-not-check, not "some other role": the same
// distinction the kill switch makes, for the same reason — a name nothing recognises tells
// you nothing, and reading it as an answer is how a silent failure gets reported as clean.
func checkCallerRole() error {
	raw := strings.TrimSpace(os.Getenv("DESK_LOOP"))
	if raw == "" {
		return deskkit.Refused(fmt.Sprintf(
			"condition %s: $DESK_LOOP is unset. The ready-flip belongs to the %s role — the desk that "+
				"WATCHED the review — so a session that does not present that identity does not flip. "+
				"Run `export DESK_LOOP=%s` in the review window, or let that window make the flip.",
			condCallerRole, flipRole, flipRole))
	}
	names, known := deskkit.LoopFlagNames(raw)
	if !known {
		return deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: $DESK_LOOP=%q is not a loop name the kill switch recognises, so which role is "+
				"calling CANNOT be established — that is could-not-check, never 'the right one'.",
			condCallerRole, raw), nil)
	}
	if names[0] != flipRole {
		return deskkit.Refused(fmt.Sprintf(
			"condition %s: this session presents loop %q, but the ready-flip belongs to %s — the desk that "+
				"watched the review. Hand the flip to that window rather than issuing it from here.",
			condCallerRole, names[0], flipRole))
	}
	return nil
}

// checkAppToken resolves the App installation token this verb's writes are made under, and
// REFUSES rather than proceeding on the ambient credential when it cannot.
//
// WHICH IDENTITY, AND WHY IT IS DERIVED. The flip belongs to the loop named by flipRole, so
// the App it acts as is that loop's App role — read from the one shared loop-to-role table
// rather than spelled again here, so the window a session presents and the identity its
// writes carry cannot drift apart.
//
// EXIT 5, NOT 6. A missing App credential is not "the tool could not tell": it is a
// completely determined state — the credential is not there — and the correct response is
// to stop, not to write under someone else's name. The refusal names the role and the token
// path so the operator can fix the credential rather than guess at it. The token VALUE is
// never printed.
func checkAppToken(o flipOpts, fr deskkit.ForgeRepo) (deskkit.Forge, deskkit.ForgeResolution, error) {
	role, ok := deskkit.TokenRoleForLoop(flipRole)
	if !ok {
		return nil, deskkit.ForgeResolution{}, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: loop %s has no App role, so which identity this flip would be written under "+
				"cannot be established.", condAppToken, flipRole), nil)
	}
	// WHICH forge serves this repo is resolved BEFORE any credential is fetched, because the
	// two forges keep custody in DIFFERENT places: a GitHub App installation token is MINTED
	// (mintTokenFn, below), a GitLab PAT is a provisioned file the resolver READS. The pre-772
	// code minted a GitHub App token here UNCONDITIONALLY, so a GitLab adopter's flip died with
	// `no App ID for role "reviewer": set REVIEWER_APP_ID` — a GitHub credential error on a repo
	// that authenticates with a PAT, sending the operator hunting apps.env (medici-finance/assay#772).
	// A could-not-check resolution is NOT "it is GitLab": it falls through to the GitHub mint,
	// keeping every repo whose forge this build cannot positively resolve byte-identical to before.
	if fk, fkErr := deskkit.ForgeKindFor(fr); fkErr == nil && fk.Kind != deskkit.ForgeGitHub {
		// A non-GitHub forge does not mint a GitHub App token. ResolveForge obtains the role's
		// credential from THAT forge's own custody path (GitLab: the provisioned PAT file) and
		// refuses — naming that file and the search path — when it is missing, so there is no
		// ambient-credential fallback on this branch any more than on the GitHub one below.
		fg, res, rerr := deskkit.ResolveForge(fr, role)
		if rerr != nil {
			return nil, deskkit.ForgeResolution{}, rerr
		}
		o.say("%s OK: writes authenticate as the %s App on %s (%s)",
			condAppToken, role, res.Kind, res.Source)
		return fg, res, nil
	}
	// GitHub (or a forge this build could not positively resolve). The mint runs HERE, before
	// the resolver, so the refusal can name the role and the token PATH — which is what an
	// operator needs and what a generic custody failure from inside the resolver would not carry.
	_, path, err := mintTokenFn(role, fr.Slug())
	if err != nil {
		return nil, deskkit.ForgeResolution{}, deskkit.Refused(fmt.Sprintf(
			"condition %s: the %s App installation token for %s could not be minted or read (%s): %v. "+
				"deskflip does NOT fall back to an ambient forge-CLI credential — a ready-flip and its queue "+
				"labels written under an operator's own login read as a human decision and cannot be "+
				"taken back. Restore the credential and re-run.",
			condAppToken, role, fr.Owner, tokenPathForMessage(path), err))
	}
	// WHICH FORGE, and under WHOSE custody, is one question answered in one place. The
	// resolver reads the repo's configured forge (else an unambiguous origin host) and hands
	// the backend the role's already-minted token; there is no forge flag, no host default,
	// and no ambient-credential fallback anywhere below this line.
	fg, res, rerr := deskkit.ResolveForge(fr, role)
	if rerr != nil {
		return nil, deskkit.ForgeResolution{}, rerr
	}
	o.say("%s OK: writes authenticate as the %s App on %s (%s; token file %s)",
		condAppToken, role, res.Kind, res.Source, path)
	return fg, res, nil
}

// forgeRepoOf splits an owner/name slug into the coordinate the forge seam addresses repos
// by. A slug that does not split is could-not-check, never half-parsed.
func forgeRepoOf(repo string) (deskkit.ForgeRepo, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" {
		return deskkit.ForgeRepo{}, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: %q does not parse to owner/name", condPROpenDraft, repo), nil)
	}
	return deskkit.ForgeRepo{Owner: owner, Name: name}, nil
}

// tokenPathForMessage renders the token file path for a refusal. The PATH is what an
// operator needs and is safe to print; the token VALUE never is, and never reaches a
// message from anywhere in this verb.
func tokenPathForMessage(path string) string {
	if strings.TrimSpace(path) == "" {
		return "the minter named no token path"
	}
	return "token path " + path
}

// checkModelFloor enforces the model-capability floor on the ready-flip: an authority-
// bearing write requires a strong-tier dispatch. It reads the target PR's dispatcher-
// attested tier stamp from the label timeline and delegates the DECISION to the shared
// deskkit floor, so deskflip and the verdict verb apply one wording of the rule and one
// remediation.
//
// FAIL-CLOSED. A below-tier or present-but-unreadable attestation REFUSES (exit 5). A
// timeline that cannot be READ is could-not-check, never a pass — it refuses UNVERIFIABLE
// (exit 6). Only a genuinely UNATTESTED PR proceeds, and it says so (NOTICE), so a
// human-driven or pre-attestation lane is not bricked. The override line is always printed,
// regardless of --quiet, because a silent bypass would nullify the layer.
func checkModelFloor(o flipOpts, tl deskkit.StampTimeline) error {
	// COULD-NOT-CHECK on the stamp age-out, stated as itself. A stamp whose dispatch claim has
	// been released ages out (deskkit/stampage.go), but establishing that needs a ref-PRESENCE
	// read, and the frozen Forge surface this verb writes through carries none — adding an
	// operation to it is an inventory-gated decision of its own, not a side effect of this
	// change. So this verb passes ClaimLivenessUnknown, which is the zero value and leaves the
	// stamp standing exactly as it stood: no loosening, and no silent claim to have looked.
	// deskpost's floor sites DO resolve it (cmd/deskpost/claimliveness.go), so the age-out is
	// live on the verdict verb and on the App-identity ready-flip.
	d := deskkit.ModelCapabilityFloor(tl, deskkit.IsStampAuthorityLogin, deskkit.ModelFloorOverrideEngaged(),
		deskkit.ClaimLivenessUnknown)
	switch d.Outcome {
	case deskkit.FloorOverrideAllow:
		fmt.Fprintf(os.Stderr, "deskflip: %s\n", d.Message)
		return nil
	case deskkit.FloorNoticeAllow:
		o.say("%s: %s", condModelFloor, d.Message)
		return nil
	case deskkit.FloorAllow:
		o.say("%s OK: %s", condModelFloor, d.Message)
		return nil
	default: // FloorRefuse
		return deskkit.Refused(fmt.Sprintf("condition %s: %s", condModelFloor, d.Message))
	}
}

// stampTimelineOf joins the PR read's PRESENT labels with the attributed label events. The
// present set comes from the PR read, not from the events: a truncated timeline must never make
// a standing stamp look ABSENT, because absent proceeds on model-floor's NOTICE path. A present
// label the events cannot attribute is could-not-check instead.
func stampTimelineOf(labels []labelInfo, events []deskkit.LabelEvent) deskkit.StampTimeline {
	present := make([]string, 0, len(labels))
	for _, l := range labels {
		present = append(present, l.Name)
	}
	return deskkit.StampTimeline{Present: present, Events: events}
}

// onceWorkerRecord binds the record reader to fg and memoises it, so the head-stable re-gate
// re-decides the condition on the re-read body and labels without re-reading the record.
func onceWorkerRecord(fg deskkit.Forge) deskkit.WorkerRecordReader {
	type key struct {
		repo string
		n    int
	}
	type val struct {
		r   deskkit.WorkerReceipt
		err error
	}
	seen := map[key]val{}
	return func(repo deskkit.ForgeRepo, n int) (deskkit.WorkerReceipt, error) {
		k := key{repo.Slug(), n}
		if v, ok := seen[k]; ok {
			return v.r, v.err
		}
		r, err := readWorkerRecordFn(fg, repo, n)
		seen[k] = val{r, err}
		return r, err
	}
}

// checkAuthoringStamp is the authoring-stamp condition (#6855), decided by the ONE shared
// implementation `deskpost ready` also calls (deskkit.AuthoringStampGate), so the two flip
// verbs cannot drift. A refusal names the condition and carries the exact `--stamp-only` line.
func checkAuthoringStamp(o flipOpts, fr deskkit.ForgeRepo, headRef, body string, tl deskkit.StampTimeline,
	read deskkit.WorkerRecordReader) error {
	msg, err := deskkit.AuthoringStampGate(fr, o.pr, headRef, body, tl, read)
	if err != nil {
		return err
	}
	o.say("%s OK: %s", condAuthoringStamp, msg)
	return nil
}

// readLabelEvents reads the target PR's label timeline — BOTH `labeled` and `unlabeled`
// events, each with the login that performed it — which is what the applier-aware stamp
// reader needs to tell a dispatcher attestation from a self-applied one. It walks every page.
//
// THE REMOVALS ARE NOT OPTIONAL. A GitHub timeline is append-only, so without the
// `unlabeled` events a stamp applied once by a foreign login is unrepairable: the dispatcher
// can remove and re-apply the labels under its own identity and the reader still sees only
// the original foreign application. Dropping them here would silently restore that defect.
//
// An EMPTY timeline is not an error: it is a PR with no labels, which the floor reads as
// UNATTESTED (a NOTICE, not a refusal). A failed READ is could-not-check and refuses
// unverifiable at the caller.
func readLabelEvents(o flipOpts, fg deskkit.Forge, fr deskkit.ForgeRepo) ([]deskkit.LabelEvent, error) {
	events, err := fg.ListLabelEvents(fr, o.pr)
	if err != nil {
		return nil, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: cannot read PR #%d's label timeline (%s) — the dispatch tier could not be "+
				"established, and could-not-check is never a cleared floor.",
			condModelFloor, o.pr, firstLine(err.Error())), err)
	}
	return events, nil
}

// checkReviewerApproved is the correctness gate: the reviewer App's latest correctness
// verdict must be APPROVED, AT THE CURRENT HEAD.
//
// THE REDUCTION IS DELIBERATELY NARROWER-GRANTING THAN THE WRITE PATH'S, and never wider.
// Three rules, each in the fail-closed direction:
//
//  1. A body carrying a security marker is EXCLUDED from the correctness lane. The two
//     verdicts are separate artifacts; a security pass must never satisfy the correctness
//     gate, which is the one direction of that confusion that fails OPEN.
//  2. ANY App CHANGES_REQUESTED at the current head blocks, whatever came after it. An
//     APPROVED at an unchanged head cannot be a re-verification — there is nothing new to
//     verify — and the forge's self-approval block only keys on the PR AUTHOR account, so
//     it has nothing to say about a third-party App re-posting a verdict at an unchanged
//     head. Only a NEW commit can clear a standing block.
//  3. STALE and NONE are reported as DIFFERENT refusals. "There is a verdict, just not at
//     this code" and "nobody has reviewed this" call for different actions, and collapsing
//     them sends the operator after the wrong one.
//  4. A RE-ANCHORED grant is not at head (#3093). The forge can report an older review's
//     commit_id at a newer head; an APPROVED whose submitted_at predates the head commit's
//     committer date verified nothing there. cmdFlip hands this function reviews with those
//     stale grants already removed (withoutStaleGrants — CRs are never removed), so such an
//     APPROVED neither satisfies the reduction nor clears a CR at an earlier commit as if
//     it were a fresh verdict after a genuine push, nor is it a citing APPROVE for either
//     exemption below.
//
// RULE 2 HAS EXACTLY THREE EXEMPTIONS, and all live in this function rather than in a caller
// so the grant and the refusal cannot drift apart: the CHECK-ONLY CR (see
// checkOnlyCRCleared), the DOCUMENTED BODY-EDIT RE-VERIFICATION (see bodyEditCRCleared), and
// the MARKED SECURITY FAIL cleared by a later same-head pass (see securityBodyCRCleared,
// #5092). A standing CR is routed by its LANE first and then by what it DECLARES — a
// `Security-Review: fail` goes to the security-lane decision whatever else it carries, a
// `Blocked-On-Body:` line to the body-edit decision, anything else to the check-only one,
// whose undeclared path is rule 2's refusal verbatim. Each correctness exemption is cleared
// only by correctness-lane APPROVEs and the security one only by security-lane passes. runsAtHead supplies the check-run rollup at head that the check-only
// exemption needs; it is a FUNCTION, not a slice, because the read is a forge round-trip that
// the overwhelmingly common path — no standing CR at all — must not pay for. It is called at
// most once, only when a standing CR has already DECLARED itself check-only. live is the PR
// body as read at this gate plus the reader for the forge's record of its last edit; only
// the body-edit exemption consults it.
func checkReviewerApproved(reviewerLogin string, reviews []reviewInfo, head string, live liveBodyRead, pr int,
	runsAtHead func() ([]deskkit.CheckRun, error)) error {
	// Rule 2 first: a standing block at head is decisive whatever else is present.
	for i, r := range reviews {
		if !deskkit.SameActor(r.User.Login, reviewerLogin) || r.CommitID != head {
			continue
		}
		if r.State == "CHANGES_REQUESTED" {
			// The security lane's fail is routed BEFORE either correctness exemption: those
			// are cleared by correctness APPROVEs, and a correctness approval never clears a
			// security fail (#5092).
			if deskkit.HasSecurityReviewFail(r.Body) {
				if err := securityBodyCRCleared(reviewerLogin, r, reviews[i+1:], reviews, head, live); err != nil {
					return err
				}
				continue
			}
			if deskkit.BodyEditDeclared(r.Body) {
				if err := bodyEditCRCleared(reviewerLogin, r, reviews, head, live); err != nil {
					return err
				}
				continue
			}
			if err := checkOnlyCRCleared(reviewerLogin, r, reviews, head, runsAtHead); err != nil {
				return err
			}
		}
	}

	// Rule 1: build the CORRECTNESS lane only.
	lane := make([]deskkit.AppReview, 0, len(reviews))
	for _, r := range reviews {
		if hasSecurityMarker(r.Body) {
			continue
		}
		lane = append(lane, deskkit.AppReview{
			AuthorLogin: r.User.Login,
			State:       r.State,
			CommitID:    r.CommitID,
			SubmittedAt: r.SubmittedAt,
		})
	}
	switch deskkit.ReduceAppVerdict(reviewerLogin, lane, head) {
	case deskkit.AppVerdictApproved:
		return nil
	case deskkit.AppVerdictChangesRequested:
		return deskkit.Refused(fmt.Sprintf(
			"condition %s: the latest correctness verdict from %s at %s is CHANGES_REQUESTED — blocked.",
			condReviewerApproved, reviewerLogin, short(head)))
	case deskkit.AppVerdictStale:
		// Both commits are named, unambiguously — #987's required shape for a stale-lane
		// refusal: which lane, the commit its last verdict is pinned at, and the PR's actual
		// current head.
		staleAt := "an unknown commit"
		if last, ok := deskkit.LastAppDecisiveReview(reviewerLogin, lane); ok && last.CommitID != "" {
			staleAt = short(last.CommitID)
		}
		return deskkit.Refused(fmt.Sprintf(
			"condition %s: %s's latest correctness verdict on PR #%d is pinned at %s, but the PR's current "+
				"head is %s — the PR advanced past the reviewed code. A verdict that is not at this code is "+
				"stale; re-review at %s.",
			condReviewerApproved, reviewerLogin, pr, staleAt, short(head), short(head)))
	default:
		return deskkit.Refused(fmt.Sprintf(
			"condition %s: %s has posted no APPROVED/CHANGES_REQUESTED correctness verdict on PR #%d. A "+
				"security verdict alone does not satisfy the correctness gate.",
			condReviewerApproved, reviewerLogin, pr))
	}
}

// checkMergeableCondition evaluates condition `mergeable` against the forge's tri-state
// verdict PLUS, on the UNKNOWN path, the raw GitLab status carried on
// PullRequest.GitLabMergeStatus (empty on GitHub and on any read that predates it).
//
// The forge-gitlab merge-hold brief's task 4b: two named GitLab policy holds this flip's OWN
// progress is about to release are NOT refused here — `discussions_not_resolved`, which
// condition reviewer-approved (evaluated immediately after this one, in cmdFlip) independently
// re-derives from the merge-hold's own state, and `draft_status`, which this flip's own
// ready-mutation clears once every condition below has held. Refusing on either would make
// every GitLab draft this desk ever opens permanently unflippable, since EVERY change starts in
// exactly this state (#1091). The leniency grants the flip nothing by itself: reviewer-approved
// runs next and refuses independently should the hold not actually be resolved by the reviewer
// at head, so it is sound WITHOUT needing to run after that condition — either both conditions
// hold, or the flip refuses at whichever one does not, unaffected by what mergeable said here.
// gitlabMergeableState's shared mapping stays untouched (Verify row 7); this leniency lives
// only here, in the one condition it is sound for. Every OTHER raw value —
// checking/unchecked/empty/anything else — still refuses, exactly as gitlabMergeableState
// documents.
func checkMergeableCondition(o flipOpts, pr int, mergeable, rawGitLabStatus string) error {
	switch strings.ToUpper(strings.TrimSpace(mergeable)) {
	case "MERGEABLE":
	case "CONFLICTING":
		return deskkit.Refused(fmt.Sprintf(
			"condition %s: PR #%d is CONFLICTING — a conflicting PR is not flippable, and its resolution "+
				"touches the PR's own files, which is authored work that invalidates the approval and "+
				"requires a re-review.", condMergeable, pr))
	default:
		raw := strings.ToLower(strings.TrimSpace(rawGitLabStatus))
		if raw != "draft_status" && raw != "discussions_not_resolved" {
			return deskkit.Unverifiable(fmt.Sprintf(
				"condition %s: PR #%d reports mergeable=%q — the forge has not computed it yet. Unknown is not "+
					"mergeable; re-run once it settles.", condMergeable, pr, mergeable), nil)
		}
		o.say("%s: forge reports mergeable=%q (%s) — non-blocking here; condition %s evaluates the real gate",
			condMergeable, mergeable, raw, condReviewerApproved)
	}
	o.say("%s OK", condMergeable)
	return nil
}

// checkMergeHoldApproved is condition reviewer-approved's gate on a forge that implements the
// merge-hold op set (the forge-gitlab merge-hold brief, task 4a) — GitLab today. It reads the
// marker thread's OWN resolved/resolved-by/head state, a signal independent of the verdict
// note lane checkReviewerApproved parses: a thread resolved by hand, by a non-reviewer, or at
// a head the PR has since moved past never satisfies it, however a verdict note reads. It
// consults no approval route of any kind — only the merge-hold read/write ops.
//
// A hold resolved at a STALE head is RE-ARMED here, as part of the refusal, so the
// server-side gate (`only_allow_merge_if_all_discussions_are_resolved`) is back up before the
// next tick reads it — the same "leave the server-side layer correct even on a refusal"
// property deskpost review's own stale-head handling keeps (task 3).
func checkMergeHoldApproved(hold *deskkit.MergeHold, fg deskkit.Forge, fr deskkit.ForgeRepo, reviewerLogin string, pr int, head string) error {
	switch hold.State {
	case deskkit.MergeHoldAbsent:
		return deskkit.Refused(fmt.Sprintf(
			"condition %s: PR #%d carries no merge-hold marker thread — the server-side merge gate has "+
				"nothing to release. Every desk verb that opens a change (`deskpr create`, and `deskevidence`'s "+
				"draft lane) opens one when the change is created; if this change predates "+
				"that, open one by hand or re-create the change.",
			condReviewerApproved, pr))
	case deskkit.MergeHoldUnresolved:
		return deskkit.Refused(fmt.Sprintf(
			"condition %s: PR #%d's merge-hold marker thread is still unresolved — no reviewer has approved "+
				"at the current head %s.", condReviewerApproved, pr, short(head)))
	case deskkit.MergeHoldResolved:
		if !deskkit.SameActor(hold.ResolvedBy, reviewerLogin) {
			return deskkit.Refused(fmt.Sprintf(
				"condition %s: PR #%d's merge-hold marker thread was resolved by %s, not the reviewer %s — "+
					"a hand-resolved thread is not a reviewer verdict.",
				condReviewerApproved, pr, hold.ResolvedBy, reviewerLogin))
		}
		if hold.Head != head {
			rerr := fg.SetMergeHold(fr, pr, deskkit.MergeHoldUpdate{
				Reason: fmt.Sprintf("new head %s", head),
			})
			msg := fmt.Sprintf(
				"condition %s: PR #%d's merge-hold marker thread was resolved at %s, but the current head is "+
					"%s — the code advanced past the reviewed commit. Re-armed the marker thread so the "+
					"server-side gate is back up; re-review at %s.",
				condReviewerApproved, pr, short(hold.Head), short(head), short(head))
			if rerr != nil {
				msg += fmt.Sprintf(" (re-arm also failed: %v — the server-side gate may still read resolved)", rerr)
			}
			return deskkit.Refused(msg)
		}
		return nil
	default:
		return deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: PR #%d's merge-hold marker thread reports an unrecognised state %q",
			condReviewerApproved, pr, hold.State), nil)
	}
}

// standingCRRefusal is rule 2's refusal, in the wording it has always had. It is a function
// rather than an inline literal because the exemption path below has to be able to emit it
// UNCHANGED for the common case and APPENDED-TO for a claim that was made and failed, and
// two copies of the sentence would drift.
func standingCRRefusal(reviewerLogin, head, why string) error {
	msg := fmt.Sprintf(
		"condition %s: a CHANGES_REQUESTED from %s stands at the current head %s. An APPROVED at an "+
			"unchanged head cannot be a re-verification — there is nothing new to verify. Only a new "+
			"commit clears this, or a human clearing the standing rejection directly on the PR.",
		condReviewerApproved, reviewerLogin, short(head))
	if why != "" {
		msg += " " + why
	}
	return deskkit.Refused(msg)
}

// checkOnlyCRCleared decides rule 2's CHECK-ONLY exemption for a single standing CHANGES_REQUESTED
// at head: it returns nil when that CR has been legitimately cleared without a code push,
// and the refusal otherwise.
//
// THE CASE. A CR whose only blocker was a required CHECK being red, where the check then
// turned green at the SAME head with no code change — a human applying `changelog:skip`, a
// re-run of a flaked job. Nothing in the diff moved, so rule 2's "only a new commit clears
// this" had no path for it, and the alternatives were both bad: a no-op push, which games
// the very head-move rule rule 2 exists to enforce, or a human dismissing the review by hand
// on every such PR.
//
// THE FOUR CONDITIONS, all required. Each maps to one clause of the authorization, and each
// is checked in the fail-closed direction — a fact that cannot be established is a refusal,
// never a pass:
//
//	(a) the CR DECLARES itself check-only, naming the check, in the fixed
//	    `Blocked-On-Check:` form. Prose is never read: see deskkit/checkonlycr.go for why
//	    inferring "names no other finding" from English is how the hole reopens.
//	(b) an APPROVE from the same reviewer CITES a specific check-RUN id, and that run
//	    COMPLETED SUCCESSFULLY at a time AFTER the CR was submitted. "After" is what makes
//	    the re-approve a statement about a changed fact rather than a restatement of one the
//	    reviewer already had in front of them when they blocked.
//	(c) the run is at the SAME head as both reviews. This one is structural rather than
//	    compared: runsAtHead reads the rollup AT head, and both the CR and the APPROVE are
//	    filtered to CommitID == head before they get here, so a run on another head is
//	    simply not in the set and the citation finds nothing.
//	(d) the run is the check the CR NAMED. Not in the authorization's letter, and added
//	    deliberately: without it a reviewer could clear a CR blocked on `changelog` by citing
//	    any other green run on the head. It only ever NARROWS the grant, which is the one
//	    direction this exemption may be adjusted in.
//
// WHAT IS NOT EXEMPTED. Clearing rule 2 is not an approval. The reduction below (rule 1 +
// ReduceAppVerdict) still has to find an APPROVED as the governing verdict at head, so a
// check-only CR followed by a citing APPROVE followed by a second CR still refuses — the
// exemption removes a block, it does not manufacture a verdict.
func checkOnlyCRCleared(reviewerLogin string, cr reviewInfo, reviews []reviewInfo, head string,
	runsAtHead func() ([]deskkit.CheckRun, error)) error {
	// (a) No declaration, no exemption — and no diagnosis either. This is the ordinary CR
	// with real findings, so the refusal is rule 2's, verbatim and unadorned.
	check := deskkit.BlockedOnCheckName(cr.Body)
	if check == "" {
		return standingCRRefusal(reviewerLogin, head, "")
	}
	// From here the reviewer HAS claimed the exemption, so every refusal says which
	// condition the claim failed on. A claim that fails silently is a claim the reviewer
	// will make again the same way.
	crAt, err := time.Parse(time.RFC3339, strings.TrimSpace(cr.SubmittedAt))
	if err != nil {
		return standingCRRefusal(reviewerLogin, head, fmt.Sprintf(
			"The CR declares `Blocked-On-Check: %s`, but its own submission time %q is not readable as "+
				"RFC3339 — the exemption turns on the check having gone green AFTER the CR, and an "+
				"unreadable CR timestamp makes that unanswerable.", check, cr.SubmittedAt))
	}

	// (b) Gather the citing APPROVEs: same reviewer, same head, submitted after the CR,
	// correctness lane only, each carrying a run id. A security-marked body is excluded for
	// rule 1's reason — a security artifact must never act in the correctness lane, and
	// clearing a correctness block is acting in it.
	cited := map[string]bool{}
	for _, r := range reviews {
		if !deskkit.SameActor(r.User.Login, reviewerLogin) || r.CommitID != head {
			continue
		}
		if r.State != "APPROVED" || hasSecurityMarker(r.Body) {
			continue
		}
		at, perr := time.Parse(time.RFC3339, strings.TrimSpace(r.SubmittedAt))
		if perr != nil || !at.After(crAt) {
			continue
		}
		if id := deskkit.ClearedCheckRunID(r.Body); id != "" {
			cited[id] = true
		}
	}
	if len(cited) == 0 {
		return standingCRRefusal(reviewerLogin, head, fmt.Sprintf(
			"The CR declares `Blocked-On-Check: %s`, but no APPROVED from %s at this head, submitted after "+
				"the CR, cites a `Cleared-Check-Run: <id>`. The exemption requires the re-approve to name the "+
				"specific run that turned green; a re-approve that names none is the unchanged-head "+
				"re-approval rule 2 refuses.", check, reviewerLogin))
	}

	// The forge read happens HERE and only here — after a declaration and a citation both
	// exist. An unreadable rollup is could-not-check, and could-not-check never clears a
	// standing block.
	runs, err := runsAtHead()
	if err != nil {
		return err
	}

	// (c) + (d) + the green-and-later test. runs is the rollup AT head, so membership is
	// condition (c).
	for _, run := range runs {
		if run.ID == "" || !cited[run.ID] {
			continue
		}
		if !strings.EqualFold(run.Name, check) {
			return standingCRRefusal(reviewerLogin, head, fmt.Sprintf(
				"The CR declares `Blocked-On-Check: %s` but the cited run %s is %q — a run other than the one "+
					"the CR named clears nothing about the CR's stated blocker.", check, run.ID, run.Name))
		}
		if !checkRunGreen(run) {
			return standingCRRefusal(reviewerLogin, head, fmt.Sprintf(
				"The cited run %s (%s) is status=%q conclusion=%q — the exemption turns on the check having "+
					"turned GREEN, and a run that has not completed green has not. Green here is the SAME set "+
					"the checks-green condition uses (success/neutral/skipped), so a check a human's skip label "+
					"turned green counts, and the two conditions cannot disagree about one run.",
				run.ID, run.Name, run.Status, run.Conclusion))
		}
		doneAt, perr := time.Parse(time.RFC3339, strings.TrimSpace(run.CompletedAt))
		if perr != nil {
			return standingCRRefusal(reviewerLogin, head, fmt.Sprintf(
				"The cited run %s (%s) reports completion time %q, which is not readable as RFC3339 — whether "+
					"it went green after the CR cannot be established, and could-not-check is never cleared.",
				run.ID, run.Name, run.CompletedAt))
		}
		if !doneAt.After(crAt) {
			return standingCRRefusal(reviewerLogin, head, fmt.Sprintf(
				"The cited run %s (%s) completed at %s, which is NOT after the CR at %s — the reviewer already "+
					"had that result in front of them when they blocked, so citing it re-verifies nothing.",
				run.ID, run.Name, run.CompletedAt, cr.SubmittedAt))
		}
		return nil // exempt: (a) declared, (b) cited + later + green, (c) at head, (d) the named check
	}
	return standingCRRefusal(reviewerLogin, head, fmt.Sprintf(
		"The CR declares `Blocked-On-Check: %s` and an APPROVED cites a cleared run, but no run with that id "+
			"is in the check rollup at %s. A run the head does not carry is not evidence about this head.",
		check, short(head)))
}

// bodyEditCRCleared decides rule 2's SECOND exemption for a single standing
// CHANGES_REQUESTED at head that declares `Blocked-On-Body:` — the documented body-edit
// re-verification class. The decision itself is deskkit.EvaluateBodyEditReverification, shared
// with deskboard so the advisory board and this gate cannot disagree about what the class is;
// this function supplies only what the decision cannot get for itself:
//
//   - the candidate APPROVEs, filtered to the REVIEWER identity, APPROVED, at THIS head, and
//     the correctness lane only (a security-marked body never acts in the correctness lane,
//     and clearing a correctness block is acting in it — rule 1's reason); and
//   - the LIVE PR body as read at this gate, against which the reviewer's documented re-read
//     digest is verified rather than trusted; and
//   - the FORGE's own record of when that body was last edited, which is what establishes
//     "the body was edited after the CR". The CR's recorded digest is the reviewer's own
//     value and is never checked against the body as it stood at the CR, so it only narrows;
//     an edit time that could not be read is could-not-check, and one the forge does not
//     report (never edited) refuses.
//
// CI green at head is NOT decided here: the APPROVE must cite it, but whether it is true is
// condition checks-green's, which runs on every flip regardless — the ruling's "the flip gate
// keeps its own mechanical check".
func bodyEditCRCleared(reviewerLogin string, cr reviewInfo, reviews []reviewInfo, head string, live liveBodyRead) error {
	var approves []deskkit.BodyEditApprove
	for _, r := range reviews {
		if !deskkit.SameActor(r.User.Login, reviewerLogin) || r.CommitID != head {
			continue
		}
		if r.State != "APPROVED" || hasSecurityMarker(r.Body) {
			continue
		}
		approves = append(approves, deskkit.BodyEditApprove{Body: r.Body, SubmittedAt: r.SubmittedAt})
	}
	editedAt := ""
	if live.EditedAt != nil {
		var err error
		if editedAt, err = live.EditedAt(); err != nil {
			return deskkit.Unverifiable(fmt.Sprintf(
				"condition %s: a standing CHANGES_REQUESTED at %s declares the body-edit re-verification class, "+
					"but the PR body's last-edited time could not be read (%s) — whether the body was edited "+
					"after the CR is then could-not-check, and could-not-check never clears a rejection.",
				condReviewerApproved, short(head), firstLine(err.Error())), err)
		}
	}
	dec := deskkit.EvaluateBodyEditReverification(deskkit.BodyEditInput{
		CRBody:        cr.Body,
		CRSubmittedAt: cr.SubmittedAt,
		Head:          head,
		Approves:      approves,
		LiveBody:      live.Body,
		BodyEditedAt:  editedAt,
	})
	if dec.Cleared {
		return nil
	}
	return standingCRRefusal(reviewerLogin, head, "The CR declares the body-edit re-verification class, but "+
		dec.Reason+".")
}

// securityBodyCRCleared decides rule 2's THIRD exemption for a standing CHANGES_REQUESTED at
// head that carries `Security-Review: fail` (#5092). The decision is
// deskkit.EvaluateSecurityBodyClearance, shared with deskboard; this function supplies what it
// cannot get for itself — the reviewer's security-marked reviews after the fail, the live
// body, and the forge's record of the body's last edit — and holds the lane line:
//
//   - an UNMARKED fail refuses with rule 2's refusal verbatim, exactly as before;
//   - a fail declaring `Blocked-On-Check:` / `External-Prereq-Only:` refuses: those classes
//     are cleared by correctness APPROVEs, and a correctness approval never clears a security
//     fail;
//   - each later review is handed over WITH its review state, so the shared decision admits a
//     pass only in a state deskkit.SecurityPassStateStands allows (the same two states
//     `deskpost ready`'s own list holds): a DISMISSED or PENDING pass clears nothing;
//   - a fail or a pass whose body also carries a correctness verdict line refuses in the
//     shared decision. Rule 1 drops every security-marked body, so clearing such a CR here
//     would drop its correctness half unread;
//   - a marked fail clears only when the shared decision clears it AND the security lane's
//     standing verdict at head (securityVerdictStanding, the reduction checkSecurityVerdict
//     reads) is a pass. The head binding comes from rule 2's head filter and the shared
//     decision, and after a head move from condition security-verdict itself; this second
//     check is a second layer that errs safe. When the decision clears, the reduction's last
//     verdict is already that pass, so on unmutated code it does not fire.
//
// later is reviews after cr in the forge's ascending order; reviews is the whole list.
func securityBodyCRCleared(reviewerLogin string, cr reviewInfo, later, reviews []reviewInfo, head string, live liveBodyRead) error {
	if !deskkit.BodyEditDeclared(cr.Body) {
		if deskkit.BlockedOnCheckName(cr.Body) != "" || deskkit.ExternalPrereqOnlyDeclared(cr.Body) {
			return standingCRRefusal(reviewerLogin, head, "The CR is a `Security-Review: fail`; the "+
				"check-only and external-prerequisite classes are cleared by a correctness APPROVE, which never "+
				"clears a security fail.")
		}
		return standingCRRefusal(reviewerLogin, head, "")
	}
	var after []deskkit.SecurityVerdictReview
	for _, r := range later {
		if !deskkit.SameActor(r.User.Login, reviewerLogin) || !hasSecurityMarker(r.Body) {
			continue
		}
		after = append(after, deskkit.SecurityVerdictReview{Body: r.Body, CommitID: r.CommitID, State: r.State,
			SubmittedAt: r.SubmittedAt})
	}
	editedAt := ""
	if live.EditedAt != nil {
		var err error
		if editedAt, err = live.EditedAt(); err != nil {
			return deskkit.Unverifiable(fmt.Sprintf(
				"condition %s: a standing `Security-Review: fail` at %s declares `Blocked-On-Body:`, but the PR "+
					"body's last-edited time could not be read (%s) — whether the body was edited after the fail "+
					"is then could-not-check, and could-not-check never clears a rejection.",
				condReviewerApproved, short(head), firstLine(err.Error())), err)
		}
	}
	dec := deskkit.EvaluateSecurityBodyClearance(deskkit.SecurityBodyInput{
		FailBody:        cr.Body,
		FailSubmittedAt: cr.SubmittedAt,
		Head:            head,
		Later:           after,
		LiveBody:        live.Body,
		BodyEditedAt:    editedAt,
	})
	if !dec.Cleared {
		return standingCRRefusal(reviewerLogin, head, "The CR is a `Security-Review: fail` declaring "+
			"`Blocked-On-Body:`, but "+dec.Reason+".")
	}
	if securityVerdictStanding(reviews, reviewerLogin, head) != secPass {
		return standingCRRefusal(reviewerLogin, head, "The CR is a marked `Security-Review: fail` whose "+
			"clearance holds, but the security lane's standing verdict at head is not a pass.")
	}
	return nil
}

// liveBodyRead is the PR body as read at the reviewer-approved gate, plus a reader for the
// forge's own record of when that body was last edited. The body-edit exemption needs both:
// the body to verify the reviewer's re-read digest against, and the edit time to establish
// that the body was edited after the CR at all. A nil EditedAt reads as "no edit reported",
// which refuses the class.
type liveBodyRead struct {
	Body     string
	EditedAt func() (string, error)
}

// bodyEditedAtReader returns a reader for the PR body's last-edited time as the FORGE records
// it (GitHub's lastEditedAt, via the trust-events read), rendered RFC3339, or "" when the
// forge reports no edit. It is NOT memoized: the pre-mutation re-check must see an edit made
// after the first read, and the read only happens when a standing CR has declared the
// body-edit class — the common path never pays for it.
// lifecycleSubjectReader returns the workflow-run subject read for the lifecycle condition.
// On a forge that cannot serve it the read answers could-not-check, which that condition
// refuses on.
func lifecycleSubjectReader(fg deskkit.Forge, fr deskkit.ForgeRepo) lifecycleSubjectRead {
	return func(runID string) (*deskkit.WorkflowRunSubject, error) {
		return deskkit.ReadWorkflowRunSubject(fg, fr, deskkit.RunRef{ID: runID})
	}
}

func bodyEditedAtReader(fg deskkit.Forge, fr deskkit.ForgeRepo, pr int) func() (string, error) {
	return func() (string, error) {
		tp, err := fg.PRTrustEvents(fr, pr)
		if err != nil {
			return "", err
		}
		if tp == nil || tp.BodyEdited.IsZero() {
			return "", nil
		}
		return tp.BodyEdited.UTC().Format(time.RFC3339), nil
	}
}

// checkSecurityVerdict runs the security lane.
//
// TWO RULES, and the first is unconditional. An explicit `Security-Review: fail` is a
// reviewer's deliberate RETRACTION, and whether the diff happens to trigger automatic
// risk-classification has nothing to do with whether that retraction was made — so it
// blocks every flip, risk-classed or not. It also STANDS across a content-preserving head
// move (#361): the fail is read from securityVerdictStanding, which does not key a fail to
// the current head, so a resync that leaves the flagged code unchanged cannot launder it.
// The second rule is the risk-classed requirement: a PR that IS risk-classed needs an
// affirmative pass AT THE CURRENT head, and absence is never a pass.
//
// ONE VERDICT FOR THE LANE (#5092). A fail and a later pass at the SAME head read here as the
// pass, and rule 2 of checkReviewerApproved reads the same fail, as a CHANGES_REQUESTED at
// head, through securityBodyCRCleared. That function clears it only when the shared marked
// body-only decision holds, which needs a standing pass from the reviewer at head with no fail
// after it; it also checks securityVerdictStanding — this condition's reduction — as a
// second layer. So the two conditions cannot read the lane differently in the grant direction: an
// unmarked same-head fail is refused there, and a marked one clears in both or neither. A
// clearance binds to its head like any pass: once the head moves, the fail stands again
// here (#361) and the clearing pass, pinned at the old head, clears nothing.
//
// RISK CLASSIFICATION IS UNIONED, AND EVERY TERM ONLY WIDENS (#361 item 3). A PR is
// risk-classed if its repo visibility risk-classes it (a public repo always does — no diff
// reading required), OR it carries the security-surface label (surface:core), OR a changed
// path hits the compiled trigger set. Adding the label term is safe precisely because it is
// additive: the label's PRESENCE can only ADD scrutiny, and its ABSENCE never waives the
// gate (the path and visibility terms still decide). That is the one direction the label
// signal may be used in — riskpath.go warns that a label read that could WAIVE the gate
// fails open on a mislabeled PR; a term that only tightens has no such failure mode.
//
// The changed-file list arrives as an EXPLICIT PARAMETER rather than as a field of
// prInfo, and that is the shape of the fix for the truncating read. `gh pr view --json
// files` answers from a single unpaginated page, so on a PR with more changed files than
// that page holds it returns a prefix of the diff while reporting the true `changedFiles`
// total alongside it. Whichever way that prefix was then used, the outcome was wrong: the
// reconcile below refused every larger PR as unverifiable, and had the reconcile not been
// there, a risky path sitting past the page boundary would have been invisible. Carrying
// the list on prInfo is what made the truncated read reachable at all, so the type no
// longer has the field: the only value that can reach this gate is the one the caller
// walked to completion (readChangedFiles), and the compiler is what enforces it.
func checkSecurityVerdict(o flipOpts, repo string, pr prInfo, files []fileInfo, reviews []reviewInfo, reviewerLogin, head string) error {
	verdict := securityVerdictStanding(reviews, reviewerLogin, head)
	if verdict == secFail {
		return deskkit.Refused(fmt.Sprintf(
			"condition %s: an App review carries a standing `Security-Review: fail` — the security verdict is "+
				"RETRACTED. This blocks the flip whether or not the PR is risk-classed, and a content-preserving "+
				"head move (a resync) does NOT clear it; clear it only with a later `Security-Review: pass` at the "+
				"current head %s.", condSecurityVerdict, short(head)))
	}

	riskClassed := deskkit.VisibilityRiskClassed(repo)
	reason := "repo visibility"
	if !riskClassed && surfaceCoreLabeled(pr.Labels) {
		riskClassed = true
		reason = "carries the " + deskkit.SurfaceCoreLabel + " security-surface label"
	}
	// The owning brief's OWN declaration is a risk term (only widens, like the label above):
	// a PR delivering a `gate: human` / `risk: … yes` brief is risk-classed even when its
	// changed paths hit no compiled trigger, because the sensitivity is declared in the brief
	// rather than in a touched path. A brief that is DECLARED (a `Brief:` trailer is present)
	// but cannot be resolved or read is UNVERIFIABLE, not clean — it too risk-classes, fail
	// closed, so a declared brief we could not read cannot flip past the gate. Only a body
	// with NO `Brief:` trailer leaves this term silent and the path/visibility terms deciding.
	if !riskClassed {
		if br := deskkit.BriefRiskFromBody(repo, pr.Body); br.RiskClassed {
			riskClassed = true
			reason = br.Reason
		}
	}
	// #587: a role-App-authored PR carrying NO Brief:/Issue: trailer is an anomaly by
	// construction — deskpr makes trailers MANDATORY for App-authored PRs, so such a PR is a
	// change the desk cannot tie to a brief or an issue. BriefRiskFromBody above is silent on a
	// trailer-less body, so this term catches exactly that case for App authors: it FAILS
	// CLOSED, risk-classing the PR (Unverifiable) so the flip refuses until a Security-Review
	// pass stands at head. It only widens (like the label and brief terms), and it sits BEFORE
	// the file-list read so a short diff read cannot waive it. A trailer-less HUMAN-authored PR
	// is NOT caught here — it keeps the path/visibility terms, so maintainer PRs bear no new
	// cost. The author test is the roster's own App-slug resolution, never a hard-coded login.
	if !riskClassed && deskkit.TrailerAbsentAppAnomaly(pr.AuthorLogin, []byte(pr.Body)) {
		riskClassed = true
		reason = "trailer absent on App-authored PR"
	}
	if !riskClassed {
		// Reconcile the files walk against the forge's OWN count. A walk that stopped
		// early otherwise believes it saw the whole diff — pad the PR with enough files
		// ahead of the risky one and the gate waives itself. A short read is UNVERIFIABLE,
		// not clean. This branch STAYS after the paginated read lands: a forge that
		// asserts more files than it will serve is still a diff nobody read in full. It
		// guards BOTH of the diff-reading terms below it (Authors: and the risk-path
		// trigger), since a short read could make either one falsely waive the gate.
		if pr.ChangedFiles > 0 && len(files) < pr.ChangedFiles {
			return deskkit.Unverifiable(fmt.Sprintf(
				"condition %s: read %d changed files but the forge reports %d for PR #%d — the diff could not "+
					"be read in full, so the risk-class determination is unverifiable.",
				condSecurityVerdict, len(files), pr.ChangedFiles, o.pr), nil)
		}
		// Authors: is a distinct claim from Brief: — "this PR authors, and delivers none of,
		// the named briefs" — so BriefRiskFromBody above never matches it (by design: no
		// reader that keys on Brief: should treat an authoring PR as a delivery). But the
		// claim itself needs checking, not just the trailer's shape: deskpr create's
		// authoringTrailerGate is a client-side gate on the SAME diff-authoring-only test,
		// and this is the binding half that does not trust it (#1339 review F1). An
		// Authors: body whose (now-reconciled-complete) diff is not provably
		// authoring-only for every listed id is risk-classed here, fail closed, so a
		// bypassed or pre-existing writer gate cannot switch off the security lane for a
		// brief this PR actually delivers.
		if br := deskkit.AuthorsRiskFromBody(pr.Body, asChangedFiles(files)); br.RiskClassed {
			riskClassed = true
			reason = br.Reason
		}
	}
	if !riskClassed {
		paths := make([]string, 0, len(files))
		for _, f := range files {
			paths = append(paths, f.Path)
		}
		if deskkit.RiskPathTriggered(repo, paths) {
			riskClassed = true
			reason = deskkit.RiskClassReason(repo, paths)
		}
	}
	if !riskClassed {
		return nil
	}
	if verdict != secPass {
		// Name BOTH commits when there IS a prior verdict to point at — #987's required shape:
		// which lane is stale, the commit its last verdict is pinned at, and the PR's current
		// head. A PR that has never carried a security-marked review at all still gets the
		// plain absence message, since there is no stale commit to name.
		detail := fmt.Sprintf("no App review at head %s carries a `Security-Review: pass` line", short(head))
		if last, ok := lastSecurityVerdictCommit(reviews, reviewerLogin, head); ok && last != head {
			detail = fmt.Sprintf(
				"the last `Security-Review` verdict from %s is pinned at %s, which is behind the PR's "+
					"current head %s — the PR advanced past the reviewed code and nobody re-ran the security "+
					"lane there", reviewerLogin, short(last), short(head))
		}
		return deskkit.Refused(fmt.Sprintf(
			"condition %s: this is a RISK-CLASSED PR (%s) and %s. Absence is never a pass — run the security "+
				"review at the current head %s before the flip.", condSecurityVerdict, reason, detail, short(head)))
	}
	return nil
}

// lastSecurityVerdictCommit returns the commit to name in a stale-verdict refusal. It shares
// reduceSecurityVerdict with securityVerdictStanding, so the two can never disagree about
// which review is decisive: when the reduction reached a verdict (secFail or secPass — a fail
// at any commit, or a pass pinned at the current head), the commit returned is THAT decisive
// review's commit — never a later, non-decisive review's. Only when the reduction never
// became decisive at all (secNone: no fail was ever posted, and no pass ever landed at head)
// does it fall back to the last review carrying either marker, purely so a stale-verdict
// message still has SOME commit to point at ("the only verdict anyone posted is stale").
//
// Before this shared reduction, this function separately tracked "the last review carrying
// EITHER marker" with no head filter on the pass case, so a LATER off-head pass could
// silently overwrite the commit a standing fail had already set — reporting a plain staleness
// framing ("pinned at B, behind head") when the real reason to refuse was a retraction pinned
// at an earlier commit A that securityVerdictStanding was actually keying off of (#988).
func lastSecurityVerdictCommit(reviews []reviewInfo, reviewerLogin, head string) (string, bool) {
	red := reduceSecurityVerdict(reviews, reviewerLogin, head)
	if red.verdict != secNone {
		return red.commit, true
	}
	return red.lastMarked, red.lastMarkedFound
}

// secVerdict is the security lane's reduction.
type secVerdict int

const (
	secNone secVerdict = iota
	secPass
	secFail
)

// surfaceCoreLabeled reports whether the PR carries the security-surface label
// (deskkit.SurfaceCoreLabel, "surface:core") — applied when a changed path matched a
// declared core surface. It is the label half of risk classification (#361 item 3): a
// security-sensitive PR must be risk-classed even when its sensitive paths are not in the
// compiled path-trigger set.
//
// ADDITIVE ONLY. This is read exclusively to ADD risk classification (more scrutiny). The
// ABSENCE of the label is never consulted to waive the gate — the visibility and path terms
// still decide — so the fail-open direction riskpath.go warns of (a label read that could
// WAIVE the gate on a mislabeled PR) is not reachable here. surface:std, the "no core
// surface touched" label, deliberately does NOT risk-class: it merely declines to add,
// never subtracts.
func surfaceCoreLabeled(labels []labelInfo) bool {
	for _, l := range labels {
		if strings.EqualFold(strings.TrimSpace(l.Name), deskkit.SurfaceCoreLabel) {
			return true
		}
	}
	return false
}

// hasSecurityMarker reports whether a body carries EITHER security marker, using the
// canonical readers. It is deliberately not a third parser: a re-implemented marker read
// is how two tools came to disagree about whether a retraction existed.
func hasSecurityMarker(body string) bool {
	return deskkit.HasSecurityReviewPass(body) || deskkit.HasSecurityReviewFail(body)
}

// securityVerdictStanding reduces every reviewer-App security verdict to one governing
// verdict, with a DELIBERATE ASYMMETRY between the two verdict kinds across a head move
// (#361).
//
// A `Security-Review: fail` is a reviewer's retraction of the reviewed CODE, not of a
// particular commit sha. A content-preserving head move — a resync, a merge-from-main, any
// re-trigger that leaves the flagged code byte-identical — moves the head sha WITHOUT
// touching what the reviewer flagged, so it must NOT launder the fail. A fail therefore
// STANDS regardless of the commit it was posted against: the only things that clear it are
// a later `Security-Review: pass` AT THE CURRENT HEAD, or a genuine content change that
// makes a reviewer re-review and pass. A bare head-sha change clears nothing. This is the
// factor-1 fix: before it, a fail whose commit_id predated the current head was silently
// treated as not-current and the standing retraction was flipped past.
//
// A `pass`, in contrast, GRANTS only by binding to the CURRENT head. New code needs a fresh
// review, so a pass whose commit predates the head neither stands as a pass nor clears a
// standing fail — the empty string is not a commit either. The asymmetry is the whole
// point: a head move is fail-SAFE for a pass (it stops granting) and must be fail-safe for a
// fail too (it must keep blocking).
//
// Reviews arrive in ascending submitted order, so the reduction is ORDER-SENSITIVE: the last
// applicable verdict governs, and a `pass` at head later retracted by a `fail` is NOT green.
// Returning the verdict rather than a bool keeps "nobody spoke" and "the verdict is fail"
// distinguishable — collapsing both to false is what made an explicit retraction
// indistinguishable from silence.
//
// This is a thin wrapper over reduceSecurityVerdict, the single walk shared with
// lastSecurityVerdictCommit — see that function's doc for why the verdict and its diagnostic
// commit are computed together rather than by two independently-maintained loops.
func securityVerdictStanding(reviews []reviewInfo, reviewerLogin, head string) secVerdict {
	return reduceSecurityVerdict(reviews, reviewerLogin, head).verdict
}

// securityVerdictReduction is one reduction's result: the governing verdict and the commit
// the DECISIVE review — the one that produced that verdict — was pinned at, plus a weaker
// fallback commit for when no review was decisive at all (see lastMarked below).
type securityVerdictReduction struct {
	verdict secVerdict
	// commit is the decisive review's commit — set on exactly the same case that moves
	// verdict away from secNone (a fail, unconditionally; a pass, only at head) — so it is
	// meaningful only when verdict != secNone.
	commit string
	// lastMarked/lastMarkedFound track the commit of the LAST review carrying either marker
	// at all, decisive or not — the one fallback case this reduction still needs: a history
	// with an off-head pass and NO fail ever posted has no decisive review (verdict stays
	// secNone, since an off-head pass never governs), yet a stale-verdict refusal still needs
	// a commit to name for "the only verdict anyone posted, and it's stale." That off-head
	// pass never governs anything, so it must never be allowed to eclipse a standing fail's
	// commit (#988) — which is exactly why it is tracked separately from `commit` rather than
	// folded into the same field.
	lastMarked      string
	lastMarkedFound bool
}

// reduceSecurityVerdict is the ONE walk over a reviewer App's security-marked reviews that
// both securityVerdictStanding and lastSecurityVerdictCommit read from. Splitting the verdict
// and its diagnostic commit into two separately-maintained loops is exactly what let them
// diverge (#988): a loop tracking "the last review carrying either marker" with no head
// filter on the pass case let a later off-head pass overwrite a commit that a standing fail
// had set, even though the fail — not that pass — is what governs. Folding both into one
// switch, updating `commit` on the SAME case that moves `verdict`, makes that divergence
// unrepresentable: whichever branch decides the verdict is the only branch allowed to move the
// decisive commit. `lastMarked` is tracked alongside, unconditionally, purely as a fallback
// for callers that still want SOME commit to point at when the reduction never became
// decisive (secNone) — it never feeds `verdict` or the decisive `commit`.
func reduceSecurityVerdict(reviews []reviewInfo, reviewerLogin, head string) securityVerdictReduction {
	out := securityVerdictReduction{verdict: secNone}
	for _, r := range reviews {
		if !deskkit.SameActor(r.User.Login, reviewerLogin) {
			continue
		}
		switch {
		case deskkit.HasSecurityReviewFail(r.Body):
			// A fail STANDS whatever commit it names: a head move that did not touch the
			// reviewed code cannot clear a retraction. Every reason to doubt a fail is a
			// reason to keep blocking — and the commit it names is the one worth reporting.
			out.verdict = secFail
			out.commit = r.CommitID
			out.lastMarked, out.lastMarkedFound = r.CommitID, true
		case deskkit.HasSecurityReviewPass(r.Body):
			// A pass GRANTS only at the current head; an empty head is not a commit, and a
			// pass at an earlier head neither grants nor clears a standing fail — so it must
			// not overwrite the DECISIVE commit either. It still updates the fallback: an
			// off-head pass is real diagnostic evidence when nothing else ever governed.
			if head != "" && r.CommitID == head {
				out.verdict = secPass
				out.commit = r.CommitID
			}
			out.lastMarked, out.lastMarkedFound = r.CommitID, true
		}
	}
	return out
}

// ensureLabelSwap makes the queue-legibility labels say who the PR is waiting on now.
//
// It is IDEMPOTENT and never fails the flip. The flip itself is the state change that
// matters; a label the forge would not accept (most often because the repo has never been
// provisioned with it) is a provisioning gap to report, not a reason to leave a converged
// PR sitting as a draft. So a label failure is a loud warning and exit 0, and the
// mutation's own failure — above — is what fails.
func ensureLabelSwap(o flipOpts, fg deskkit.Forge, fr deskkit.ForgeRepo, pr prInfo) error {
	if o.dryRun {
		return nil
	}
	if hasLabel(pr.Labels, labelAfterFlip) && !hasLabel(pr.Labels, labelBeforeFlip) {
		return nil // already swapped
	}
	change := deskkit.LabelChange{
		Target: deskkit.TargetChange,
		Add: []deskkit.LabelSpec{{
			Name:        labelAfterFlip,
			Color:       queueLabelColor,
			Description: "Queue: the review lane is finished; this change is waiting on a human merge",
		}},
	}
	if hasLabel(pr.Labels, labelBeforeFlip) {
		change.Remove = []string{labelBeforeFlip}
	}
	if _, err := fg.ApplyLabels(fr, o.pr, change); err != nil {
		fmt.Fprintf(os.Stderr, "deskflip: WARNING: could not swap the queue labels on %s#%d (%s) — the flip "+
			"stands; the queue label is a provisioning gap to file.\n", fr.Slug(), o.pr, firstLine(err.Error()))
	}
	return nil
}

// queueLabelColor is the cosmetic colour the queue label is CREATED with if the repo does
// not already carry it. Bare hex digits: each backend renders its own form (GitHub forbids a
// leading `#`, GitLab requires one), so this value stays forge-agnostic.
const queueLabelColor = "0e8a16"

func hasLabel(labels []labelInfo, want string) bool {
	for _, l := range labels {
		if strings.EqualFold(l.Name, want) {
			return true
		}
	}
	return false
}

// checkDeskDecided is the desk-decided condition (attention-budget/19, option A — the
// driver's ruling on #1677: refuse the flip ONLY on a finding). The condition itself —
// block parses, label and block agree, no reviewer `Undeclared-desk-decision:` finding
// stands at head, per lane — is deskkit.DeskDecidedRefusal, the ONE implementation both
// ready-flip verbs call (#1694: `deskpost ready` performs the identical mutation and must
// clear the identical condition). This adapter only lifts deskflip's wire shapes into the
// shared ones and wraps a refusal reason as ExitRefused.
func checkDeskDecided(o flipOpts, pr prInfo, reviews []reviewInfo, reviewerLogin, head string) error {
	labels := make([]string, 0, len(pr.Labels))
	for _, l := range pr.Labels {
		labels = append(labels, l.Name)
	}
	rs := make([]deskkit.DeskDecidedReview, 0, len(reviews))
	for _, r := range reviews {
		rs = append(rs, deskkit.DeskDecidedReview{Login: r.User.Login, State: r.State, CommitID: r.CommitID, Body: r.Body})
	}
	if reason := deskkit.DeskDecidedRefusal(o.pr, labels, pr.Body, rs, reviewerLogin, head); reason != "" {
		return deskkit.Refused(reason)
	}
	return nil
}

func (o flipOpts) say(format string, args ...any) {
	if o.quiet {
		return
	}
	fmt.Fprintf(os.Stderr, "deskflip: "+format+"\n", args...)
}

func short(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}

// resolveRepo returns the owner/name: --repo, else --root's origin.
func (o flipOpts) resolveRepo() (string, error) {
	if strings.TrimSpace(o.repo) != "" {
		return strings.TrimSpace(o.repo), nil
	}
	r := runCmd(o.root, "git", "remote", "get-url", "origin")
	if r.err != nil {
		return "", deskkit.Unverifiable(fmt.Sprintf(
			"cannot read origin's URL in %s (%s) — pass --repo <owner/name>.", o.root, firstLine(r.stderr)), r.err)
	}
	slug := repoSlugFromURL(r.stdout)
	if slug == "" {
		return "", deskkit.Unverifiable(fmt.Sprintf(
			"origin %q does not parse to an owner/name — pass --repo <owner/name>.", deskkit.RedactRemoteUserinfo(r.stdout)), nil)
	}
	return slug, nil
}

// --- the gate's view of what the forge returned ----------------------------------

// prInfo is the gate's view of the change: the fields every condition below reads, plus the
// change the forge actually returned.
//
// It carries ChangedFiles — the forge's own total — but deliberately NOT the file list. A
// single unpaginated read returns a PREFIX on any PR larger than one page while ChangedFiles
// beside it stays true. A field holding that prefix is a loaded gun pointed at the
// risk-class determination, and having no such field is what makes a truncated value
// unreachable rather than merely unused. The complete list comes from readChangedFiles and is
// passed explicitly.
//
// `change` is the deskkit.PullRequest the forge returned, kept whole so the ready mutation
// can be handed the change rather than an id: the opaque id is the BACKEND's encoding, and a
// call site that held only a string could compose one. Nothing else reads it.
type prInfo struct {
	Number       int
	State        string
	IsDraft      bool
	Mergeable    string
	HeadRefOid   string
	HeadRef      string // source branch; authoring-stamp compares it with the record's (#8380)
	BaseRef      string
	ChangedFiles int
	Labels       []labelInfo
	// Body is the change description, carrying the one link trailer. The security lane
	// resolves the owning brief from it and consults the brief's own gate/risk frontmatter
	// as an additive risk-classification term (checkSecurityVerdict).
	Body string
	// AuthorLogin is the change author's login. It feeds the trailer-absent-App risk term
	// (#587): a role-App-authored PR carrying no Brief:/Issue: trailer is an anomaly deskpr
	// cannot produce, so the security gate risk-classes it and refuses the flip until a
	// Security-Review pass stands at head.
	AuthorLogin string

	change *deskkit.PullRequest
}

// fileInfo is one entry of the reconciled changed-file list.
type fileInfo struct {
	Path string
	// Status and PreviousFilename mirror deskkit.ChangedFile — carried so the security lane
	// can run deskkit.BriefAuthoringOnly against the same list (#1339 review F1, the Authors:
	// self-check). RiskPathTriggered still reads Path alone against the DESTINATION path only
	// (see readChangedFiles); these two fields are for the authoring-shape check exclusively.
	Status           string
	PreviousFilename string
}

// asChangedFiles converts the reconciled file list back to deskkit.ChangedFile, the shape
// deskkit.BriefAuthoringOnly (and AuthorsRiskFromBody, which calls it per listed id) takes.
func asChangedFiles(files []fileInfo) []deskkit.ChangedFile {
	out := make([]deskkit.ChangedFile, 0, len(files))
	for _, f := range files {
		out = append(out, deskkit.ChangedFile{
			Filename:         f.Path,
			PreviousFilename: f.PreviousFilename,
			Status:           f.Status,
		})
	}
	return out
}

type labelInfo struct {
	Name string
}

// rollupEntry is one status-check rollup element. The forge renders two different shapes
// here — a check run (status + conclusion) and a status context (state) — and a reader
// that understands only one silently sees an empty rollup for the other, which on a
// CI-less policy reads as green. Both shapes are carried.
//
// The three timestamp fields are the recency signal the latest-run-per-name reduction
// needs. A CheckRun carries StartedAt/CompletedAt; a StatusContext carries only CreatedAt.
// The forge serves all of them in `statusCheckRollup` already — the fields were simply not
// decoded before — so reducing by them costs no extra read.
type rollupEntry struct {
	// ID is the forge's per-EXECUTION run id, carried through from deskkit.CheckRun. The
	// checks-green reduction does not use it — that reduction keys on NAME, which is what
	// branch protection keys on — but it is part of what a rollup entry IS, and dropping it
	// here would make this the one view of a run that cannot answer "which run was that".
	ID          string
	Name        string
	Context     string
	Status      string
	Conclusion  string
	State       string
	StartedAt   string
	CompletedAt string
	CreatedAt   string
	// AppSlug is the App that created a check run (deskkit.CheckRun.AppSlug); "" for a
	// status context or a forge that reports no producer. checks-green ignores it; the
	// lifecycle-preflight condition binds its verdict to it.
	AppSlug string
	// RunID is the workflow run that owns a GitHub Actions check run (deskkit.CheckRun.RunID);
	// lifecycle-preflight reads it to bind the verdict to the change it judged.
	RunID string
}

func (e rollupEntry) label() string {
	if e.Name != "" {
		return e.Name
	}
	if e.Context != "" {
		return e.Context
	}
	return "(unnamed check)"
}

// groupKey is the identity a check is reduced BY: its NAME for a check run, its CONTEXT for
// a status context. Branch protection keys "latest run per context" on exactly this name,
// which is why grouping by it reproduces the platform's own rule. An entry with NEITHER a
// name nor a context has no identity to group on, so it returns "" and the reducer keeps it
// standalone — collapsing every nameless entry into one bucket would be a reduction the
// forge never made.
func (e rollupEntry) groupKey() string {
	if e.Name != "" {
		return e.Name
	}
	return e.Context
}

// recencyKey returns the entry's best available recency stamp for the latest-run-per-name
// reduction. The forge renders RFC3339 timestamps, which sort lexicographically in
// chronological order, so a plain string compare orders two runs of one name by age.
//
// CompletedAt is preferred — a finished run's true end — then StartedAt (a run that began
// but has not finished: an in-progress run, or the moment a queued run was picked up), then
// CreatedAt (a status context's only stamp). An entry that carries none — a freshly QUEUED
// check run the forge has not stamped yet, the #282-class orphan left by a double-trigger —
// returns "" and sorts OLDEST, so it loses to any run that actually ran. That is the
// fail-SAFE direction: a stampless queued run does not get to supersede a completed one, and
// a run whose LATEST is genuinely pending or failing is never reduced away by this rule.
func (e rollupEntry) recencyKey() string {
	switch {
	case e.CompletedAt != "":
		return e.CompletedAt
	case e.StartedAt != "":
		return e.StartedAt
	default:
		return e.CreatedAt
	}
}

// latestPerRollupName reduces the rollup to one entry per check NAME — the LATEST run for
// each — before the green/pending/fail evaluation runs over it. It delegates to the SHARED
// deskkit.LatestRunPerName so this ready-flip gate and deskboard's CI render reduce by
// identical semantics and cannot drift: a flip that fires on a push+pull_request
// double-triggered PR while the board still renders it CI-fail is exactly the divergence a
// second, local copy of this rule would reintroduce. The rollupEntry methods above
// (groupKey, recencyKey) are this type's adapters into the generic reducer.
//
// The reduction NEVER relaxes the gate: it changes only WHICH run of a name is evaluated,
// never how a run is judged — the reduced set still flows through evalRollup/failedChecks
// unchanged, so a name whose latest run is red, cancelled, or pending still reddens or
// blocks the flip exactly as before.
func latestPerRollupName(entries []rollupEntry) []rollupEntry {
	return deskkit.LatestRunPerName(entries, rollupEntry.groupKey, rollupEntry.recencyKey)
}

type reviewInfo struct {
	User        struct{ Login string }
	State       string
	CommitID    string
	Body        string
	SubmittedAt string
}

// --- forge reads: every one served by the resolved Forge backend ------------------
//
// Each read below states the CONDITION it belongs to in its refusal, because a read that
// fails is not a neutral fact: it is that condition returning could-not-check, and a
// could-not-check is never the cleared answer.

// readPR reads the change's state, draft flag, mergeability, head, changed-file count and
// current labels, and keeps the change itself for the ready mutation.
//
// It NO LONGER requests a status-check rollup alongside the PR. The rollup is a separate
// operation (readChecks) for two reasons: the already-flipped-and-correctly-labelled no-op
// path returns before the checks matter, so the common re-run makes one fewer read; and the
// rollup this gate judges is now the one at the head it verified, addressed by SHA, rather
// than whatever the PR document happened to embed.
func readPR(o flipOpts, fg deskkit.Forge, fr deskkit.ForgeRepo) (prInfo, error) {
	ch, err := fg.GetPullRequest(fr, o.pr)
	if err != nil {
		return prInfo{}, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: cannot read PR #%d in %s (%s) — a PR whose state could not be read is not a PR "+
				"that may be flipped.", condPROpenDraft, o.pr, fr.Slug(), firstLine(err.Error())), err)
	}
	labels := make([]labelInfo, 0, len(ch.Labels))
	for _, l := range ch.Labels {
		labels = append(labels, labelInfo{Name: l})
	}
	return prInfo{
		Number:       ch.Number,
		State:        ch.State,
		IsDraft:      ch.Draft,
		Mergeable:    ch.Mergeable,
		HeadRefOid:   ch.HeadSHA,
		HeadRef:      ch.HeadRef,
		BaseRef:      ch.BaseRef,
		ChangedFiles: ch.ChangedFiles,
		Labels:       labels,
		Body:         ch.Body,
		AuthorLogin:  ch.Author.Login,
		change:       ch,
	}, nil
}

// checksAtHeadOnce returns a MEMOIZED reader of the RAW check rollup at head — the forge
// response and the forge error, wrapped in nothing.
//
// WHY RAW, AND WHY ONE. Two conditions need this rollup: `checks-green` judges it, and
// `reviewer-approved`'s check-only-CR exemption reads the check RUNS out of it. They used to
// buy two round trips for it, and the reason given was a good one — "a refusal has to name
// the condition it belongs to or it sends the operator to the wrong gate". But that reason
// argues for two WRAPPERS, not two reads. So the read happens at most once per flip and each
// consumer wraps the same raw outcome in its OWN condition's message and its own short-read
// reconcile. The property the two-function split protected is preserved exactly; what is
// removed is the second round trip, not the second message.
//
// The error is cached with the value, deliberately: a read that failed once is
// could-not-check for this flip, not something to retry into.
func checksAtHeadOnce(fg deskkit.Forge, fr deskkit.ForgeRepo, head string) func() (*deskkit.ChecksAtHead, error) {
	var (
		done   bool
		checks *deskkit.ChecksAtHead
		err    error
	)
	return func() (*deskkit.ChecksAtHead, error) {
		if !done {
			done = true
			checks, err = fg.ChecksAtHead(fr, head)
		}
		return checks, err
	}
}

// readChecks reads the two CI rollups AT THE HEAD the gate verified and flattens them into
// the single entry list the reduction and the green/pending/fail evaluation run over.
//
// It FAILS CLOSED on a short read. Each rollup carries the forge's OWN asserted total, and a
// walk that returned fewer entries than the head claims is a rollup nobody read in full —
// which on this gate would mean judging a head green on a partial view, the exact fail-open
// the paginated reads exist to prevent. That is could-not-check, never green.
func readChecks(o flipOpts, read func() (*deskkit.ChecksAtHead, error), head string) ([]rollupEntry, error) {
	checks, err := read()
	if err != nil {
		return nil, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: cannot read the check rollups at %s (%s) — a rollup that could not be read is "+
				"could-not-check, and could-not-check is never green.",
			condChecksGreen, short(head), firstLine(err.Error())), err)
	}
	if checks.StatusTotalCount > len(checks.Statuses) || checks.CheckRunsTotalCount > len(checks.CheckRuns) {
		return nil, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: read %d/%d status contexts and %d/%d check runs at %s — the forge asserts more "+
				"than it served, so the rollup was not read in full and cannot be judged green.",
			condChecksGreen, len(checks.Statuses), checks.StatusTotalCount,
			len(checks.CheckRuns), checks.CheckRunsTotalCount, short(head)), nil)
	}
	out := make([]rollupEntry, 0, len(checks.Statuses)+len(checks.CheckRuns))
	for _, s := range checks.Statuses {
		out = append(out, rollupEntry{Context: s.Context, State: s.State, CreatedAt: s.CreatedAt})
	}
	for _, c := range checks.CheckRuns {
		out = append(out, rollupEntry{
			ID:   c.ID,
			Name: c.Name, Status: c.Status, Conclusion: c.Conclusion,
			StartedAt: c.StartedAt, CompletedAt: c.CompletedAt,
			AppSlug: c.AppSlug, RunID: c.RunID,
		})
	}
	return out, nil
}

// readRequiredChecks reads the status checks branch protection REQUIRES on the change's base
// branch — the set that decides whether an ABSENT rollup is green or could-not-verify.
//
// It FAILS CLOSED in both directions the gate cares about. An empty base branch is refused
// before the read (a required-set read against no branch is meaningless, and meaningless is
// could-not-check). A read error is could-not-check and refuses UNVERIFIABLE, so a permission
// or transport failure NEVER lets an absent rollup pass as green — the whole point of keying
// on the real required set rather than the roster tag is undone if "could not read it" reads
// as "nothing required". A 404 (no protection / no required checks) is NOT an error at the
// backend; it comes back as an empty set, which the caller reads as green.
//
// cond names the condition the read serves (checks-green, or lifecycle-preflight's adoption
// predicate), so a refusal sends the operator to the gate that actually asked (#4139 review A4).
func readRequiredChecks(o flipOpts, fg deskkit.Forge, fr deskkit.ForgeRepo, cond, base, head string) ([]string, error) {
	if strings.TrimSpace(base) == "" {
		return nil, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: at %s PR #%d reports no base branch, so which branch's required "+
				"checks apply cannot be established — could-not-check is never a pass.",
			cond, short(head), o.pr), nil)
	}
	required, err := fg.RequiredStatusChecks(fr, base)
	if err != nil {
		return nil, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: cannot read the required status checks on %q (%s) — the flip "+
				"depends on knowing what is required, and a required-set that could not be read is "+
				"could-not-check, never 'nothing required'.",
			cond, base, firstLine(err.Error())), err)
	}
	return required, nil
}

// checkRunsAtHeadReader returns a MEMOIZED reader of the check-RUN rollup at head, for
// checkReviewerApproved's check-only-CR exemption.
//
// It is separate from readChecks, and deliberately: the two reads answer to different
// CONDITIONS, and a refusal has to name the condition it belongs to or it sends the operator
// to the wrong gate. readChecks failing is condChecksGreen going could-not-check; this one
// failing is condReviewerApproved going could-not-check, on a PR whose checks may be green.
//
// Memoized because checkReviewerApproved runs TWICE — once in the main pass and once in the
// post-TOCTOU re-check at the same head — and the second call must not buy a second round
// trip to learn the same fact. The error is cached with the value for the same reason: a
// read that failed once is could-not-check for this flip, not something to retry into.
func checkRunsAtHeadReader(o flipOpts, read func() (*deskkit.ChecksAtHead, error), head string) func() ([]deskkit.CheckRun, error) {
	var (
		done bool
		runs []deskkit.CheckRun
		err  error
	)
	return func() ([]deskkit.CheckRun, error) {
		if done {
			return runs, err
		}
		done = true
		var checks *deskkit.ChecksAtHead
		checks, err = read()
		if err != nil {
			err = deskkit.Unverifiable(fmt.Sprintf(
				"condition %s: a standing CHANGES_REQUESTED at %s claims the check-only exemption, but the "+
					"check rollup at that head could not be read (%s) — the claim rests on a run having gone "+
					"green, and a rollup that could not be read establishes no such thing.",
				condReviewerApproved, short(head), firstLine(err.Error())), err)
			return nil, err
		}
		if checks.CheckRunsTotalCount > len(checks.CheckRuns) {
			err = deskkit.Unverifiable(fmt.Sprintf(
				"condition %s: read %d/%d check runs at %s — the forge asserts more than it served, so the "+
					"cited run may simply be in the part that was not read. A short rollup cannot clear a "+
					"standing rejection.",
				condReviewerApproved, len(checks.CheckRuns), checks.CheckRunsTotalCount, short(head)), nil)
			return nil, err
		}
		runs = checks.CheckRuns
		return runs, nil
	}
}

func readReviews(o flipOpts, fg deskkit.Forge, fr deskkit.ForgeRepo) ([]reviewInfo, error) {
	reviews, err := fg.ReviewsAtHead(fr, o.pr)
	if err != nil {
		return nil, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: cannot read PR #%d's reviews (%s) — an unreadable review list is could-not-check, "+
				"and could-not-check is never an approval.", condReviewerApproved, o.pr, firstLine(err.Error())), err)
	}
	out := make([]reviewInfo, 0, len(reviews))
	for _, r := range reviews {
		var ri reviewInfo
		ri.User.Login = r.Author.Login
		ri.State = r.State
		ri.CommitID = r.CommitID
		ri.Body = r.Body
		ri.SubmittedAt = r.SubmittedAt
		out = append(out, ri)
	}
	return out, nil
}

// readChangedFiles reads the COMPLETE changed-file list for the PR — the backend walks the
// listing to exhaustion.
//
// It intentionally does NOT decide anything about the length it got. Reconciling the count
// against the forge's asserted `changedFiles` belongs to checkSecurityVerdict, where the
// fail-closed refusal already lives; a reader that also judged would give the gate two
// places to be lenient in.
//
// The pre-rename path is not read. On a rename the forge reports the DESTINATION path, and
// that is the path the risk-class determination has always been given — widening it to the
// source path too would change what counts as risk-classed, which is policy and not this
// read's business.
func readChangedFiles(o flipOpts, fg deskkit.Forge, fr deskkit.ForgeRepo) ([]fileInfo, error) {
	files, err := fg.ListChangedFiles(fr, o.pr)
	if err != nil {
		return nil, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: cannot read PR #%d's changed files (%s) — a diff that could not be read is "+
				"could-not-check, and could-not-check is never a clean risk classification.",
			condSecurityVerdict, o.pr, firstLine(err.Error())), err)
	}
	out := make([]fileInfo, 0, len(files))
	for _, f := range files {
		out = append(out, fileInfo{Path: f.Filename, Status: f.Status, PreviousFilename: f.PreviousFilename})
	}
	return out, nil
}

func readHead(o flipOpts, fg deskkit.Forge, fr deskkit.ForgeRepo) (string, string, []labelInfo, error) {
	ch, err := fg.GetPullRequest(fr, o.pr)
	if err != nil {
		return "", "", nil, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: cannot re-read PR #%d's head immediately before the flip (%s) — without the "+
				"re-read there is no way to know the verified state is still current, so the flip does not "+
				"happen.", condHeadStable, o.pr, firstLine(err.Error())), err)
	}
	labels := make([]labelInfo, 0, len(ch.Labels))
	for _, l := range ch.Labels {
		labels = append(labels, labelInfo{Name: l})
	}
	return strings.TrimSpace(ch.HeadSHA), ch.Body, labels, nil
}

// --- CI reduction ----------------------------------------------------------------

type ciState int

const (
	ciEmpty ciState = iota
	ciGreen
	ciPending
	ciFail
)

// conclusionGreen is the ONE accepted set of green check-run conclusions, shared by the
// checks-green reduction (evalRollup) and by the check-only-CR exemption's test of the run a
// reviewer cited.
//
// SHARED ON PURPOSE, and the exemption is why. NEUTRAL and SKIPPED are green here because
// GitHub reports them for a check that deliberately did not need to do work — and that is
// precisely the shape the exemption exists to serve: a required `changelog` check that a
// human's `changelog:skip` label turns green reports SKIPPED, not SUCCESS. An exemption that
// insisted on a literal SUCCESS would have refused the exact case it was authorized for,
// while checks-green called the same run green — two readers disagreeing about the same
// fact, which is the defect class #408 closed for verdict markers.
//
// The set itself now lives in deskkit.ConclusionGreen, so the auto-approve lane's
// ci-nonsuccess signal judges a run by this same implementation; this wrapper keeps the
// name every caller and test in this package reads.
func conclusionGreen(conclusion string) bool {
	return deskkit.ConclusionGreen(conclusion)
}

// checkRunGreen reports whether one check RUN has finished and finished green. A run that has
// not COMPLETED is not green whatever else it carries — "still running" is could-not-check,
// and the exemption never reads could-not-check as cleared.
func checkRunGreen(run deskkit.CheckRun) bool {
	return strings.EqualFold(strings.TrimSpace(run.Status), "COMPLETED") &&
		conclusionGreen(run.Conclusion)
}

// entryVerdict is one rollup entry judged: its state, and the fact the forge reported that
// decided it, in the words a refusal names it by ("cancelled", "status queued", "state
// pending", "completed with no conclusion").
type entryVerdict struct {
	state  ciState // ciGreen, ciPending or ciFail — never ciEmpty
	reason string
}

// judgeEntry is the ONE classifier of a rollup entry. evalRollup folds its verdicts into the
// rollup's state, and failedChecks/pendingChecks render its reasons into the refusal, so the
// text of a refusal is always the fact that produced it (#6124: a refusal that read "a check
// has not completed" over runs that had all completed, naming none of them).
//
// It fails CLOSED. A check run's conclusion is green only in deskkit.ConclusionGreen's set;
// every other conclusion, including one this reader has never seen, is a failure. A status
// context is green only on SUCCESS, waiting on PENDING/EXPECTED, and failed on anything
// else. An entry with neither — a run still queued or in progress, or a completed run the
// forge served no conclusion for — is not green, and its reason says which.
func judgeEntry(e rollupEntry) entryVerdict {
	lower := func(v string) string { return strings.ToLower(strings.TrimSpace(v)) }
	switch {
	case e.Conclusion != "":
		if conclusionGreen(e.Conclusion) {
			return entryVerdict{ciGreen, lower(e.Conclusion)}
		}
		return entryVerdict{ciFail, lower(e.Conclusion)}
	case e.State != "":
		switch strings.ToUpper(strings.TrimSpace(e.State)) {
		case "SUCCESS":
			return entryVerdict{ciGreen, "state " + lower(e.State)}
		case "PENDING", "EXPECTED":
			return entryVerdict{ciPending, "state " + lower(e.State)}
		default:
			return entryVerdict{ciFail, "state " + lower(e.State)}
		}
	case strings.EqualFold(strings.TrimSpace(e.Status), "COMPLETED"):
		return entryVerdict{ciPending, "completed with no conclusion"}
	case strings.TrimSpace(e.Status) == "":
		return entryVerdict{ciPending, "no status reported"}
	default:
		return entryVerdict{ciPending, "status " + lower(e.Status)}
	}
}

// evalRollup reduces the (already latest-per-name) rollup to one state: any failed entry
// makes it ciFail, else any not-yet-green entry makes it ciPending, else ciGreen. An empty
// rollup is ciEmpty, which the caller decides against the base branch's required checks.
func evalRollup(entries []rollupEntry) ciState {
	if len(entries) == 0 {
		return ciEmpty
	}
	state := ciGreen
	for _, e := range entries {
		switch judgeEntry(e).state {
		case ciFail:
			return ciFail
		case ciPending:
			state = ciPending
		}
	}
	return state
}

// missingRequiredChecks returns the branch-protection required contexts that are ABSENT from
// the reduced rollup — required verdicts that never reported on this head. A required context
// matches a rollup entry by label (a check run's Name or a status context's Context), the same
// name branch protection keys "latest run per context" on. The comparison is
// case-insensitive: forge status contexts and required-context strings are compared without
// regard to case, and the trim guards a stray-whitespace mismatch. An empty required set (the
// common no-protection case) returns nothing missing, so this changes the green-path verdict
// only where the forge actually enforces a required check that did not report.
func missingRequiredChecks(present []rollupEntry, required []string) []string {
	have := make(map[string]bool, len(present))
	for _, e := range present {
		have[strings.ToLower(strings.TrimSpace(e.label()))] = true
	}
	var missing []string
	for _, r := range required {
		if key := strings.ToLower(strings.TrimSpace(r)); key != "" && !have[key] {
			missing = append(missing, r)
		}
	}
	return missing
}

// failedChecks names every entry judgeEntry failed, each with the conclusion or state that
// failed it: "prompt (cancelled)".
func failedChecks(entries []rollupEntry) []string {
	return checksIn(entries, ciFail, "(the rollup reports a failure but names no check)")
}

// pendingChecks names every entry judgeEntry found not yet green, each with what the forge
// reported for it: "prompt (status queued)", "leak-sweep (state pending)".
func pendingChecks(entries []rollupEntry) []string {
	return checksIn(entries, ciPending, "(the rollup reports a pending check but names none)")
}

func checksIn(entries []rollupEntry, want ciState, none string) []string {
	var out []string
	for _, e := range entries {
		if v := judgeEntry(e); v.state == want {
			out = append(out, e.label()+" ("+v.reason+")")
		}
	}
	if len(out) == 0 {
		return []string{none}
	}
	return out
}

// renewsLease reports whether this invocation's audit row records a ready mutation the forge
// confirmed: no error, not a dry run, and the mutation itself ran (o.flipped).
func renewsLease(o flipOpts, err error) bool {
	return err == nil && !o.dryRun && o.flipped != nil && *o.flipped
}

func audit(o flipOpts, err error) {
	result := deskkit.ResultOK
	detail := fmt.Sprintf("flipped PR #%d", o.pr)
	if o.dryRun {
		detail = fmt.Sprintf("dry-run PR #%d", o.pr)
	}
	if err != nil {
		switch deskkit.ExitCodeOf(err) {
		case deskkit.ExitRefused:
			result = deskkit.ResultRefused
		default:
			result = deskkit.ResultUnverifiable
		}
		detail = firstLine(err.Error())
	}
	// A real ready flip is an outward mutating act and renews a fresh HEARTBEAT lease on
	// success (#6510). A dry run and an already-ready PR are also logged ResultOK here but
	// made no ready mutation, so they go through plain Log: only a flip that happened renews.
	logRow := deskkit.Log
	if renewsLease(o, err) {
		logRow = deskkit.LogOutwardAct
	}
	if lerr := logRow(deskkit.Entry{
		Tool:   toolName,
		Verb:   "flip",
		Result: result,
		Detail: detail,
		Title:  fmt.Sprintf("%s#%d", o.repo, o.pr),
	}); lerr != nil {
		fmt.Fprintf(os.Stderr, "deskflip: WARNING: could not write audit line: %v\n", lerr)
	}
}
