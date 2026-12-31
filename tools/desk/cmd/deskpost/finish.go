package main

// finish.go — `deskpost finish`: the ONE command a reviewer runs when its verdict is written.
//
//	deskpost finish review          <owner/repo> <pr> --verdict approve|request-changes --head <full sha> --body-file F --claim <claim key>
//	deskpost finish security-review <owner/repo> <pr> --verdict pass|fail              --head <full sha> --body-file F --claim <claim key>
//
// A reviewer's last three acts were three commands — post the verdict, look that it landed,
// release the dispatch claim — and a reviewer that stopped after the first left a claim held
// on a change nobody was reading any more. `finish` does the three in order and stops at the
// first one that does not succeed:
//
//  1. POST. It calls runReview / runSecurityReview — the functions `deskpost review` and
//     `deskpost security-review` call — with the arguments those verbs parse. There is no
//     second post path here: every gate, the identity, the budget, the audit row and every
//     refusal are theirs, in their order, with their text and their exit code. `finish`
//     refuses exactly where they refuse because it IS them for this step.
//  2. CONFIRM. It reads the change's reviews back and requires one by the reviewer identity,
//     at the reviewed head, in the state this verdict produces, of this verdict kind, with
//     this body. The match is appReviewExistsAt — the predicate the post path's forge-state
//     check uses before it posts — applied to one review at a time.
//  3. RELEASE. It releases the dispatch claim named by --claim, and writes an audit row
//     saying how that went.
//  4. One result line on stdout.
//
// THE ORDER IS LOAD-BEARING. The post path validates the reviewer's dispatch stamp, and that
// stamp stops counting once the review claim is released (claimliveness.go). Releasing first
// would make the tool refuse its own verdict; so the claim is released LAST, and only after
// the verdict has been read back.
//
// WHAT A STOP MEANS. Each stop names the step, says what did and did not happen, and leaves
// everything after it untouched: a refused post confirms and releases nothing; an unconfirmed
// post releases nothing; a failed release leaves a posted, confirmed verdict and a held claim.
//
// RUNNING THE SAME COMMAND AGAIN DOES NOT POST THE VERDICT A SECOND TIME, from this session
// or another one. Two checks stand in front of the post, both in the post path (review.go):
// this HOME's audit log (a row for this verdict, this body, this head), and the change's own
// reviews — one by the reviewer identity, at this head, in this state, of this kind, whose
// body equals this one once both are reduced by reviewComparableBody (line ends, the
// on-behalf-of lines the writer adds, surrounding whitespace). The second check is what
// covers a run whose log does not hold the row: another session, or a post the forge accepted
// and answered with an error. If the reviews cannot be read, the post path refuses; it does
// not post blind. A claim that is already gone is reported as such, not as a failure.
//
// A RE-RUN STILL DOES THE MERGE-HOLD STEP. On a forge with a merge-hold, a correctness
// verdict has a second half after the post: an approve releases the change's hold at the
// head, a request-changes re-arms it. A run can land the verdict and not complete that half
// — the hold write fails, or the forge accepts the post and its answer is lost, so the step
// is never reached. Either way that run exits non-zero. The run that then finds the verdict
// on the change posts nothing and checks the hold against it before it may exit 0
// (holdForRecordedVerdict, review.go). On that path it arms or confirms, and never releases:
//
//   - a request-changes that no later verdict by the reviewer identity follows: the hold
//     step runs again, a re-arm, as it does after a post;
//   - a hold resolved at a head other than this one: re-armed, whatever the verdict;
//   - an approve: exit 0 only if the hold reads released at this head by the reviewer
//     identity. A hold still up under a recorded approve is reported, non-zero, with what to
//     do; the release is sent only by a run that posts an approve;
//   - a request-changes that a later verdict follows, with the hold released: reported,
//     non-zero, naming the later review; no write;
//   - a hold that cannot be read, or a change with no hold thread: non-zero.
//
// A non-zero exit there is a stop at step 1: nothing is confirmed and the claim stays held.
// On a forge with no merge-hold the step does not apply and none of this runs.
//
// THE CLAIM KEY IS CHECKED BEFORE ANYTHING IS WRITTEN, TWICE. --claim must be a
// review-dispatch claim key of THIS change (deskkit.ValidateReviewClaimKey, the check review
// dispatch itself applies), so this verb cannot be pointed at another change's claim or at
// any other ref. And it must be THIS LANE'S key: `finish security-review` takes only a key
// with a `security` segment after `--pr-<N>`, `finish review` only a key without one
// (deskkit.ReviewClaimKeyIsSecurity, the one statement of the rule; the review dispatch
// packet reads the lane it lays out from the same function). A key that fails either check
// is an argument error (exit 2), like an abbreviated --head.
//
// THE LANE TIE IS BY CLAIM-KEY NAMING, and only that. Whoever dispatches a review chooses its
// key, and no record behind the key states a lane. A security review dispatched under a key
// with no `security` segment would be accepted by `finish review` and refused by
// `finish security-review`. The check stops a run from releasing the OTHER lane's
// conventionally named claim; it does not prove which lane a key was dispatched for.
//
// A held claim is released only when its holder and review-run field match the
// dispatch evidence in this checkout, at the revision the store returned.
//
//
// TWO AUDIT ROWS ON A FULL RUN. The first is the post step's, as for the plain verdict verbs;
// its argument digest is this invocation's. Confirm is a read and writes none. The second is
// the release step's (verb finishReleaseVerb): `ok` for a claim released, `noop` for one that
// was already gone, and the failure's own result otherwise, with the claim key in the detail.
// The release is not held back by the write budget — the verdict is already posted and the
// claim has to go — but a release that was sent is an outward write, and its row counts
// toward that budget afterwards like any other.

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/reviewhome"
)

const (
	finishClaimReleased        = "released"
	finishClaimAlreadyReleased = "already-released"

	// finishReleaseVerb is the audit verb of the release step's own row. No verdict verb
	// starts with it and the row carries no body digest, so no duplicate check that reads the
	// log for a posted verdict can take a release row for one.
	finishReleaseVerb = "finish:release"

	finishSecurityVerb = "security-review"
)

// finishLane is one of the two verdict verbs `finish` can end with.
type finishLane struct {
	verb          string // "review" | "security-review" — the verb whose post path runs
	verdictValues string
	shapeFor      func(verdictFlag string) (reviewShape, bool)
	post          func(owner, name string, pr int, verdictFlag, head string, body []byte, args []string, opts postOpts) int
	// recipeOnRateLimit mirrors cmdReview / cmdSecurityReview: only the correctness verb
	// prints the raw-command fallback on exit 4 (see cmdSecurityReview for why not both).
	recipeOnRateLimit bool
}

func finishLaneFor(verb string) (finishLane, bool) {
	switch verb {
	case "review":
		return finishLane{verb: verb, verdictValues: "approve|request-changes",
			shapeFor: correctnessShapeFor, post: runReview, recipeOnRateLimit: true}, true
	case finishSecurityVerb:
		return finishLane{verb: verb, verdictValues: "pass|fail",
			shapeFor: securityShapeFor, post: runSecurityReview}, true
	}
	return finishLane{}, false
}

// releaseReviewClaimFn is a seam so a test can fail the release without a forge.
var releaseReviewClaimFn = releaseReviewClaim

func cmdFinish(argv []string) int {
	if len(argv) < 2 {
		fmt.Fprintln(stderr, "usage: deskpost finish review|security-review <owner/repo> <pr> --verdict <…> --head <full-40-or-64-char-sha> --body-file F --claim <claim key>")
		return 2
	}
	lane, ok := finishLaneFor(argv[1])
	if !ok {
		fmt.Fprintf(stderr, "deskpost finish: the first argument names the verdict to post — `review` or `security-review` — got %q\n", argv[1])
		return 2
	}

	// The SAME parse the verdict verb runs, plus --claim. argv[1:] is exactly what that verb
	// is handed, so the positionals, the three required flags, the full-sha rule and the
	// shared modifiers are parsed once, in one place.
	var claim, home, attempt *string
	a, code, ok := parseVerdictArgs(lane.verb, lane.verdictValues, argv[1:], func(fs *flag.FlagSet) {
		home = fs.String("review-home", "", "dispatched checkout for retirement")
		attempt = fs.String("dispatch-ref", "", "exact checkout dispatch attempt")
		claim = fs.String("claim", "", "the dispatch claim key to release once the verdict is confirmed (required)")
	})
	if !ok {
		if code == 2 {
			fmt.Fprintf(stderr, "deskpost finish: `finish %s` takes `deskpost %s`'s arguments plus --claim <claim key>\n", lane.verb, lane.verb)
		}
		return code
	}
	repo := a.owner + "/" + a.name
	key := strings.TrimSpace(*claim)
	if key == "" {
		fmt.Fprintln(stderr, "deskpost finish: --claim <claim key> is required — it is the dispatch claim this command releases once the verdict is confirmed (the key your assignment names). Nothing was posted")
		return 2
	}
	if err := deskkit.ValidateReviewClaimKey(key, repo, a.pr); err != nil {
		// An argument that does not name this change's claim is a FORM error, like an
		// abbreviated --head: exit 2, before any check that writes an audit row.
		fmt.Fprintf(stderr, "deskpost finish: --claim: %s. Nothing was posted\n", err.Error())
		return 2
	}
	// The key must also be THIS LANE'S. Without this a security-lane finish could release the
	// correctness lane's claim on the same change (or the reverse) while that review is still
	// running. Same place, same exit, same reason as the check above. The lane is read from
	// the key's NAME (deskkit.ReviewClaimKeyIsSecurity) — there is nothing else to read it from.
	if keyIsSecurity, laneIsSecurity := deskkit.ReviewClaimKeyIsSecurity(key, a.pr), lane.verb == finishSecurityVerb; keyIsSecurity != laneIsSecurity {
		if laneIsSecurity {
			fmt.Fprintf(stderr, "deskpost finish: --claim: %q is not the security lane's claim key for %s#%d — it has no `--%s` segment after `--pr-%d`, so it is the correctness lane's. "+
				"`finish security-review` releases only the security lane's claim. Nothing was posted and no claim was released\n",
				key, repo, a.pr, deskkit.ReviewClaimSecuritySegment, a.pr)
		} else {
			fmt.Fprintf(stderr, "deskpost finish: --claim: %q is the security lane's claim key for %s#%d (a `--%s` segment after `--pr-%d`). "+
				"`finish review` releases only the correctness lane's claim. Nothing was posted and no claim was released\n",
				key, repo, a.pr, deskkit.ReviewClaimSecuritySegment, a.pr)
		}
		return 2
	}
	if (*home == "") != (*attempt == "") || (*attempt != "" && !deskkit.ValidDispatchRef(key, *attempt)) {
		_, _ = fmt.Fprintln(stderr, "deskpost finish: --review-home and its matching --dispatch-ref are required together")
		return 2
	}
	// A reviewer invoking the legacy spelling from its dispatched checkout also
	// hands off its own attempt. Other working directories retain the plain finish:
	// a directory whose review stamp cannot be read proves no handoff, so it posts
	// without one (the checkout then keeps its ordinary cleanup rules), and only a
	// stamp that IS read binds the strict checks below.
	if *home == "" {
		if top, err := gitcore.Toplevel("."); err == nil {
			admin, err := gitcore.GitDir(top)
			var stamp reviewhome.Stamp
			if err == nil {
				stamp, err = reviewhome.ReadStamp(admin)
			}
			if err != nil {
				_, _ = fmt.Fprintf(stderr, "deskpost finish: no checkout handoff (the review stamp in %s cannot be read: %v)\n", top, err)
			} else if stamp.ReviewAttempt != "" {
				*home, *attempt = top, stamp.Attempt
			}
		}
	}
	var checkout reviewhome.Receipt
	if *home != "" {
		rt, err := filepath.EvalSymlinks(*home)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return deskkit.ExitUnverifiable
		}
		checkout = reviewhome.Receipt{Home: rt, Repo: repo, PR: a.pr, Key: key, Attempt: *attempt, Head: a.head}
		if _, _, err := checkout.Identity(); err != nil {
			_, _ = fmt.Fprintf(stderr, "deskpost finish: checkout handoff: %v\n", err)
			return deskkit.ExitUnverifiable
		}
	}
	shape, ok := lane.shapeFor(a.verdict)
	if !ok {
		// Hand the bad value to the verb's own writer so the message and exit code are its.
		return lane.post(a.owner, a.name, a.pr, a.verdict, a.head, a.body, argv, a.opts)
	}

	// Step 1 — post, through the verdict verb's own function. Its success line is sent to
	// stderr for this call so that stdout carries exactly ONE line: the result line below.
	code = finishPost(lane, a, argv)
	if code == deskkit.ExitRateLimited && lane.recipeOnRateLimit {
		fmt.Fprint(stderr, fallbackRecipe(a.owner, a.name, a.pr, a.verdict, a.head, a.bodyFile))
	}
	if code != deskkit.ExitOK {
		fmt.Fprintf(stderr, "deskpost finish: STOPPED at step 1 of 3 (post) — `deskpost %s` exited %d; its message is above. "+
			"Nothing was confirmed and the claim %s is still held. A refusal posted nothing: fix what the message names and run this command again. "+
			"A failure after the write was sent may have left the verdict on the change: running this command again does not post it a second time, "+
			"and where the forge has a merge-hold it checks the hold against the recorded verdict before it exits 0\n",
			lane.verb, code, key)
		return code
	}
	if a.opts.dryRun {
		fmt.Fprintf(stderr, "deskpost finish: dry run — the post step was rehearsed and nothing was posted, so nothing was confirmed and the claim %s is still held\n", key)
		return deskkit.ExitOK
	}

	// Step 2 — confirm the verdict is recorded at the reviewed head.
	posted, err := finishConfirm(a, repo, shape)
	if err != nil {
		fmt.Fprintf(stderr, "deskpost finish: STOPPED at step 2 of 3 (confirm) — %s. The claim %s was NOT released. "+
			"Run this command again: a verdict already on the change is found there and is not posted a second time\n", err.Error(), key)
		return deskkit.ExitUnverifiable
	}

	if *home != "" {
		checkout.Review = finishReviewRef(repo, a.pr, posted)
		if err := checkout.Confirm(); err != nil {
			_, _ = fmt.Fprintf(stderr, "deskpost finish: verdict confirmed, checkout handoff failed before claim release: %v\n", err)
			return deskkit.ExitUnverifiable
		}
	}

	// Step 3 — release the dispatch claim.
	state, err := releaseReviewClaimFn(a.owner, a.name, key)
	finishReleaseAudit(argv, repo, a.pr, a.head, key, state, err)
	if err != nil {
		fmt.Fprintf(stderr, "deskpost finish: STOPPED at step 3 of 3 (release) — the verdict IS posted and confirmed (%s, %s at %s), "+
			"but the claim %s is STILL HELD: %s. Retry from the original review checkout for a transient failure. If ownership is unproven, leave the claim with the dispatching desk\n",
			finishReviewRef(repo, a.pr, posted), posted.State, a.head, key, firstLineOf(err.Error()))
		if c := deskkit.ExitCodeOf(err); c != deskkit.ExitOK {
			return c
		}
		return deskkit.ExitUnverifiable
	}

	fmt.Fprintf(stdout, "deskpost finish: review=%s state=%s head=%s claim=%s\n",
		finishReviewRef(repo, a.pr, posted), posted.State, a.head, state)
	return deskkit.ExitOK
}

// finishPost runs the verdict verb's own post function with stdout pointed at stderr, so the
// post path's own "posted …" line is still shown but does not share stdout with the result
// line. args is the WHOLE finish invocation: it is what the audit row's digest records.
func finishPost(lane finishLane, a verdictArgs, args []string) int {
	saved := stdout
	stdout = stderr
	defer func() { stdout = saved }()
	return lane.post(a.owner, a.name, a.pr, a.verdict, a.head, a.body, args, a.opts)
}

// finishConfirm reads the change's reviews and returns the one that IS this verdict: by the
// reviewer identity, at head, in shape's state, of shape's kind, with this body.
//
// The predicate is appReviewExistsAt — the same one, with the same body comparison
// (reviewBodyDigest), that the post path asks before it posts — asked about one review at a
// time so the caller learns WHICH review matched. Nothing is rendered here and no principal
// is resolved.
func finishConfirm(a verdictArgs, repo string, shape reviewShape) (reviewInfo, error) {
	want := reviewBodyDigest(a.body)

	client, err := newPostBackend(a.owner, a.name)
	if err != nil {
		return reviewInfo{}, fmt.Errorf("the reviews of %s#%d could not be read back: %s", repo, a.pr, firstLineOf(err.Error()))
	}
	reviews, err := client.listReviews(a.pr)
	if err != nil {
		return reviewInfo{}, fmt.Errorf("the reviews of %s#%d could not be read back: %s", repo, a.pr, firstLineOf(err.Error()))
	}
	// Newest first: a forge lists reviews oldest first, and the one just posted is the last.
	for i := len(reviews) - 1; i >= 0; i-- {
		if dup, _ := appReviewExistsAt(reviews[i:i+1], a.head, shape.state, shape.wantKind, want); dup {
			return reviews[i], nil
		}
	}
	return reviewInfo{}, fmt.Errorf("no %s review by %s with this body is recorded on %s#%d at head %s (%d review(s) read)",
		shape.state, reviewerBotDisplay(), repo, a.pr, a.head, len(reviews))
}

// finishReleaseAudit writes the release step's audit row: what was asked (the claim key),
// and how it went — `ok` released, `noop` already gone, otherwise the failure's own result
// and first line. The row is written here rather than through finishAudit because that
// function also prints the invocation's result line, and `finish` prints its own.
func finishReleaseAudit(args []string, repo string, pr int, head, key, state string, err error) {
	e := deskkit.Entry{
		Tool:       toolName,
		Verb:       finishReleaseVerb,
		ArgsDigest: deskkit.ArgsDigest(args),
		Repo:       repo,
		PR:         &pr,
		HeadSHA:    &head,
	}
	switch {
	case err != nil:
		e.Result = resultForErr(err)
		e.Detail = "claim " + key + " NOT released (it may still be held): " + firstLineOf(err.Error())
	case state == finishClaimAlreadyReleased:
		e.Result = deskkit.ResultNoop
		e.Detail = "claim " + key + " was already released; nothing was deleted"
	default:
		e.Result = deskkit.ResultOK
		e.Detail = "claim " + key + " released as " + reviewerBotDisplay()
	}
	if lerr := deskkit.Log(e); lerr != nil {
		fmt.Fprintf(stderr, "deskpost: WARNING: could not write the release step's audit line: %v\n", lerr)
	}
}

// finishReviewRef names the confirmed review for a human: the forge's own link when the
// listing carries one, otherwise the change and the review id. It never builds a link.
func finishReviewRef(repo string, pr int, r reviewInfo) string {
	if u := strings.TrimSpace(r.HTMLURL); u != "" && !strings.ContainsAny(u, " \t\r\n") {
		return u
	}
	return fmt.Sprintf("%s#%d/review-%d", repo, pr, r.ID)
}

type finishLease interface {
	Read(string) (deskkit.ClaimStoreRecord, deskkit.ClaimReadStatus)
	RemoveFrom(string, string) deskkit.ClaimWriteOutcome
	TransportCause() string
}

var checkoutReviewIdentity = deskkit.WorktreeReviewLeaseIdentity

var reviewerLease = func(repo deskkit.ForgeRepo) (finishLease, error) {
	lease, err := deskkit.ReviewerClaimLease(repo)
	if err != nil {
		return nil, err // not the nil pointer: inside the interface it would not compare as nil
	}
	return lease, nil
}

func releaseReviewClaim(owner, name, key string) (string, error) {
	repo := deskkit.ForgeRepo{Owner: owner, Name: name}
	res, err := deskkit.ResolveClaimStore(repo.Slug())
	if err != nil {
		return "", err
	}
	var lease finishLease = res.Store
	if lease == nil {
		if !res.Legacy {
			return "", deskkit.Unverifiable(fmt.Sprintf("the %s claim store is configured for %s but this tool was given no handle to it", res.Label(), repo.Slug()), nil)
		}
		lease, err = reviewerLease(repo)
		if err != nil {
			return "", err
		}
	}
	rec, status := lease.Read(key)
	switch status {
	case deskkit.ClaimReadFree:
		return finishClaimAlreadyReleased, nil
	case deskkit.ClaimReadHeld:
	default:
		return "", deskkit.Unverifiable(fmt.Sprintf("could not read %s from %s: %s", key, res.Label(), lease.TransportCause()), nil)
	}
	holder, run := checkoutReviewIdentity(repo.Slug(), key)
	if rec.Version == "" || !reviewLeaseMatches(rec.Msg, key, holder, run) {
		dir, err := os.Getwd()
		if err != nil {
			return "", deskkit.Unverifiable("could not identify the current review directory; run finish from the assigned review checkout", err)
		}
		return "", deskkit.Refused(fmt.Sprintf("directory %q and the held review lease do not identify the same dispatch run and holder; run finish from the review checkout named in your assignment", dir))
	}
	switch lease.RemoveFrom(key, rec.Version) {
	case deskkit.ClaimWriteApplied:
		return finishClaimReleased, nil
	case deskkit.ClaimWriteRejected:
		return "", deskkit.Refused("the lease changed after its holder and dispatch run were read; the current claim was preserved")
	default:
		return "", deskkit.Unverifiable(fmt.Sprintf("could not conditionally release %s from %s: %s", key, res.Label(), lease.TransportCause()), nil)
	}
}

// The claim writer emits the holder, state, branch, an optional cell marker (written in a
// cell window that sets ASSAY_CELL) and the review-run, in this order. Ignore a free-form
// note only after all the structural fields.
func reviewLeaseMatches(message, key, holder, run string) bool {
	if holder == "" || holder == "unknown" || !deskkit.ValidDispatchRef(key, run) {
		return false
	}
	body, _, _ := strings.Cut(message, " note=")
	fields := strings.Fields(body)
	if len(fields) == 7 {
		cell, ok := strings.CutPrefix(fields[5], "cell=")
		if !ok || cell == "" {
			return false
		}
		fields = append(fields[:5:5], fields[6])
	}
	return len(fields) == 6 && fields[0] == "dispatch-claim" && fields[1] == key &&
		fields[2] == "owner="+holder && (fields[3] == "state=claimed" || fields[3] == "state=dispatched") &&
		strings.HasPrefix(fields[4], "branch=") && len(fields[4]) > len("branch=") && fields[5] == "review-run="+run
}

// firstLineOf is the first line of a possibly multi-line message, for a one-line stop.
func firstLineOf(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}
