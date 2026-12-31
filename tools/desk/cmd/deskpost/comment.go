package main

import (
	"fmt"
	"strings"

	"github.com/medici-finance/assay/tools/desk/cmd/deskpost/internal/bodycheck"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// runComment admits reviewer-role callers and posts AS THE REVIEWER APP on a PR or an
// issue (#296) — the number is resolved to its object kind by resolveTarget,
// never assumed. Comments get the size cap and the outbound-write check only, on both
// kinds — no verdict schema.
//
// Idempotency keys on (repo, number, head, verb). A PR keeps the pre-#296 key exactly —
// verb "comment:<digest>", head = the PR head — so existing audit history still suppresses
// a repeat. An issue has no head, so its key is (repo, number, verb) with the kind carried
// in the verb ("comment:issue:<digest>"); the two verbs never have to be told apart by the
// head field alone. Two DIFFERENT comments on one object are both legitimate; an identical
// re-post is a no-op.
//
// wantHead, when non-empty, is the caller's assertion of the PR head the comment was
// written against; it is verified against the live head and refuses on a mismatch
// (#513). Empty means "no assertion" — the pre-existing behaviour, which
// stamps whatever head is live at post time.
//
// forcedKind, when non-nil, is --kind's parsed value (#1091): it routes target resolution
// through resolveTargetKind instead of the automatic resolveTarget, and routes the WRITE
// through the typed deskkit.Forge.PostCommentTyped instead of PostComment. It exists for
// GitLab's separate issue/MR numbering, where a bare number resolved automatically can
// silently land on the wrong one of #N / !N when both exist (target.go's resolveTargetKind
// doc comment). nil means "no --kind given" — the pre-existing automatic behaviour,
// unchanged.
func runComment(owner, name string, num int, wantHead string, forcedKind *deskkit.TargetKind, body []byte, args []string, opts postOpts) int {
	repo := owner + "/" + name
	dig := deskkit.Sha256Hex(body)
	// preVerb labels audit lines for refusals raised BEFORE the object kind is known
	// (bad repo, bad body, unresolvable number). It is byte-identical to the PR verb, so
	// the PR idempotency key is unchanged from before #296; it is never an idempotency
	// key in its own right (AlreadyDoneIn matches ok/noop entries only, and every ok/noop
	// path below is reached after the kind is resolved).
	preVerb := "comment:" + dig

	// repo + num are the budget scope, known from argv with no network call — so the gate
	// runs upstream of the POST below rather than after it (writeflow.go, runOutward).
	verb := writeVerb{owner: owner, name: name, number: num,
		evidence: func(e *evidence, _ string, _ bool) { commentEvidence(e, owner, name, num, forcedKind) },
	}
	if wantHead != "" {
		// The caller pinned the comment to a head, so the head is read again right before the
		// post. Nothing else a comment depends on needs a second look.
		verb.lastReads = func(e *evidence) { start(e, keyPull(num), readPull(num)) }
	}
	return runOutward(args, opts, repo, num, verb.with(func(entries []deskkit.Entry, opts postOpts, at *attempt) writeResult {
		// This backend has reviewer custody on both forges. Resolve the caller at the
		// shared entry point before minting credentials or reading a target: ordinary
		// comments must never silently borrow another role's identity (#2202).
		role, loop, rerr := deskkit.SessionTokenRole("deskpost comment")
		if rerr != nil {
			return withDigest(fromReadErr(preVerb, repo, num, "", rerr), dig)
		}
		if role != "reviewer" {
			return withDigest(refused(preVerb, repo, num, "", fmt.Sprintf(
				"deskpost comment uses reviewer credentials, but loop %q acts as %q; refusing to post as another role. "+
					"For issue comments use deskfile attach -R %s --to %d --kind issue --body-file F; "+
					"for your own PR use deskreply %s %d --body-file F. Keep your own DESK_LOOP identity.",
				loop, role, repo, num, repo, num)), dig)
		}
		if !deskkit.IsAllowedRepo(repo) {
			return refused(preVerb, repo, num, "", "repo "+repo+" is not in the fixed desk repo set")
		}
		// Size cap, then the ONE outbound-write check (desktools-v2/10), BEFORE any network —
		// a bad body must refuse with zero side effects. Both run identically for both kinds:
		// they are a property of the BODY and the target repo, and nothing about targeting an
		// issue relaxes them. The check covers the credential arms and the impersonation
		// guard, personal data, and — on a target not stated private — the self-containment
		// scan (a private repo name, an absolute machine path, a session id) and the withheld
		// register. The checking Forge and the raw client re-run it at the write itself.
		if err := bodycheck.Comment(body); err != nil {
			deskkit.MaybeExplain(stderr, opts.explain, err)
			return withDigest(fromReadErr(preVerb, repo, num, "", err), dig)
		}
		if err := deskkit.OutboundCheck(deskkit.OutboundWrite{Repo: repo, Kind: deskkit.OutboundKindComment, NumberHint: num,
			Fields: []deskkit.OutboundField{{Name: "body", Text: string(body)}}}); err != nil {
			deskkit.MaybeExplain(stderr, opts.explain, err)
			return withDigest(fromReadErr(preVerb, repo, num, "", err), dig)
		}
		// On-behalf-of trailer (multi-principal/01): resolved BEFORE any network call, and
		// refuses (exit 5) rather than post without one. Appended to the POSTED body only —
		// `dig` above (and every idempotency/rate-limit key derived from it) stays keyed on
		// the CALLER-supplied body, so the same semantic comment retried from a different
		// session still dedupes; the trailer would otherwise make an identical retry look
		// like a new write.
		postBody, oerr := deskkit.AppendOnBehalfOf(body, "", repo)
		if oerr != nil {
			return withDigest(fromReadErr(preVerb, repo, num, "", oerr), dig)
		}

		client, err := at.forge()
		if err != nil {
			return withDigest(fromReadErr(preVerb, repo, num, "", err), dig)
		}
		view := client
		if wantHead != "" {
			view = at.latest()
		}
		var tgt *target
		if forcedKind != nil {
			tgt, err = resolveTargetKind(view, num, *forcedKind)
		} else {
			tgt, err = resolveTarget(view, num)
		}
		if err != nil {
			return withDigest(fromReadErr(preVerb, repo, num, "", err), dig)
		}

		verb := preVerb
		if tgt.kind == kindIssue {
			verb = "comment:issue:" + dig
		}
		// The head assertion runs BEFORE the idempotency read, so a stale --head can never
		// be answered with a success-shaped no-op: "an identical comment is already there"
		// is not an answer to "the commit you reviewed is no longer the head".
		if wantHead != "" {
			if tgt.kind == kindIssue {
				return withDigest(refused(verb, repo, num, "",
					fmt.Sprintf("--head was given but #%d is an ISSUE, which has no head — drop the flag", num)), dig)
			}
			if tgt.head != wantHead {
				return withDigest(refused(verb, repo, num, tgt.head, fmt.Sprintf(
					"--head %s != current head %s — the comment was written against a commit that is no longer "+
						"the head; re-read the PR at %s before posting", short(wantHead), short(tgt.head), short(tgt.head))), dig)
			}
		}
		if alreadyCommented(entries, repo, tgt, verb) {
			return withDigest(noop(verb, repo, num, tgt.head,
				fmt.Sprintf("identical comment already posted on %s (idempotent no-op)", describe(tgt))), dig)
		}
		// Trust gate — ISSUE comments only (exit 5, audited). The gate quarantines desk
		// writes on unvetted third-party TEXT until the blessing authority admits it, and an
		// issue in a PUBLIC repo is exactly that surface: any external user can open one and
		// fill its body with arbitrary prose the desk must not engage until it is blessed.
		//
		// A PR comment is deliberately EXEMPT from the author-trust/bless gate. A plain
		// comment carries no verdict and flips no state — unlike `deskpost review`
		// (approve/request-changes) and `deskpost ready`, which STAY gated on the very same
		// predicate via prTrustGate (review.go, ready.go) — so refusing informational review
		// feedback on an untrusted-author PR (a Dependabot bump, say) until a human blesses it
		// is friction with no security value (#943 protects the verdict/flip, not a comment).
		//
		// The loosening is scoped to the author-trust/bless dimension ONLY. Every OTHER
		// comment-path protection still runs on a PR comment: the size cap + body
		// secret/impersonation scan (bodycheck.Comment, above) and the public-repo write gate
		// (PublicRepoGate, below).
		//
		// Note the verdict-safety here does NOT come from bodycheck: bodycheck.Comment is
		// size cap + secret scan only, and does not reject a Verdict:/Security-Review:
		// line (that schema is REQUIRED by bodycheck.Review, never FORBIDDEN on the comment
		// path — a comment body containing such a line passes bodycheck.Comment and posts).
		// The reason a comment carries no verdict authority is structural: a comment and a
		// review are distinct GitHub objects (this verb posts an issue comment via
		// POST /issues/{n}/comments; the flip/verdict gates read the REVIEWS API, filtered
		// by reviewer-bot login + review state). No consumer scans comment BODIES for
		// verdict lines, so a comment's text is never interpreted as a verdict no matter
		// what it contains.
		//
		// ONE carve-out, and only on this path: a verify-gate sign-off CARD
		// (deskkit.VerifyGateCardCommentAdmitted — the reasoning lives there, next to the
		// predicate, so the audit is one read). Its author is `github-actions[bot]`,
		// because the repo's own verify-gate-open workflow files it under GITHUB_TOKEN,
		// and the gate refused every desk annotation on it — so nobody could mark a card
		// an inert duplicate, or warn that closing it will not flip the brief's row, and
		// the human closing it saw nothing. The carve-out is not reachable from `review`,
		// `security-review` or `ready`: those are PR-only verbs that refuse an issue
		// number outright (requirePRErr), and none of them calls the predicate.
		if tgt.kind == kindIssue && !deskkit.VerifyGateCardCommentAdmitted(tgt.authorLogin, tgt.labels) {
			if terr := trustGate(client, tgt.kind, num, tgt.authorLogin, tgt.authorID); terr != nil {
				return withDigest(fromReadErr(verb, repo, num, tgt.head, terr), dig)
			}
		}
		// Public-repo gate: refuse an outward write unless the repo is authorized
		// (private, or a listed allowed-repos entry whose :public or :internal tag is at least
		// as exposed as the live visibility — see deskkit.PublicRepoGate).
		if gerr := deskkit.PublicRepoGate(client, owner, name); gerr != nil {
			return withDigest(fromErr(verb, repo, num, tgt.head, gerr), dig)
		}
		if opts.dryRun {
			return withDigest(dryRun(verb, repo, num, tgt.head,
				"DRY RUN: comment body passed the size cap and secret scan, repo is in the desk set, "+
					"author-trust gate cleared (enforced on issue comments only), public-repo gate passed, "+
					"no identical comment on "+describe(tgt)+" — stopped before POST — trailer: "+
					lastLine(postBody)), dig)
		}
		// The actual mutating call is routed through deskkit.ForgeFor rather than
		// client.postComment directly — deskpost's proof-of-reachability wiring for the
		// forge resolution contract (forgeresolve.go): every read/precondition above this
		// point still runs on `client` (ghClient) unchanged, but the one write this verb
		// performs is now served by whatever backend the resolver constructs, authenticated
		// via the SAME custody path (init, github.go) deskpost already used. Other write
		// verbs' full migration is a later, separate change.
		// A forced --kind routes the WRITE through PostCommentTyped, not just the read
		// through resolveTargetKind: PostComment resolves its own routing via GetIssue
		// (forge_gitlab.go), which hits the SAME both-kinds refusal a forced read exists
		// to route around — so leaving the write untyped would silently defeat --kind
		// exactly when it matters (both #N and !N exist).
		if at.preparing {
			return prepared()
		}
		fr := deskkit.ForgeRepo{Owner: owner, Name: name}
		if err := withReviewerForge(fr, func(fg deskkit.Forge) (perr error) {
			if forcedKind != nil {
				_, perr = fg.PostCommentTyped(fr, num, *forcedKind, string(postBody))
			} else {
				_, perr = fg.PostComment(fr, num, string(postBody))
			}
			return perr
		}); err != nil {
			return withDigest(fromErr(verb, repo, num, tgt.head, err), dig)
		}
		return done(verb, repo, num, tgt.head, dig,
			"posted comment as "+reviewerBotDisplay()+" on "+describe(tgt))
	}))
}

// commentEvidence starts the reads runComment decides on: the target, by the kind the caller
// stated or as a pull request first (resolveTarget), and the repository's visibility.
func commentEvidence(e *evidence, owner, name string, num int, forcedKind *deskkit.TargetKind) {
	if forcedKind != nil && *forcedKind == deskkit.TargetIssue {
		start(e, keyIssueTyped(num, *forcedKind), readIssueTyped(num, *forcedKind))
	} else {
		start(e, keyPull(num), readPull(num))
	}
	start(e, keyVisibility, readVisibility(owner, name))
}

// lastLine returns the final non-empty line of body — used by the dry-run detail so the
// on-behalf-of trailer AppendOnBehalfOf added is visible in the rehearsal output (multi-
// principal/01, Verify row 5) without echoing the whole body.
func lastLine(body []byte) string {
	lines := strings.Split(strings.TrimRight(string(body), "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			return lines[i]
		}
	}
	return ""
}

// describe renders the target for the human-readable detail line (which also lands in the
// audit record), so a reader can tell at a glance WHICH object kind a write went to.
func describe(t *target) string {
	if t.kind == kindIssue {
		return fmt.Sprintf("issue #%d", t.number)
	}
	return fmt.Sprintf("PR #%d at %s", t.number, short(t.head))
}

// alreadyCommented is the idempotency read for both kinds. A PR delegates to deskkit's
// AlreadyDoneIn unchanged. An ISSUE cannot: AlreadyDoneIn requires a non-nil head_sha on
// the stored entry, and an issue write has no head to record — so the match here is on
// (repo, number, verb) plus "the entry recorded no head", which is exactly the shape an
// issue comment writes. It stays fail-closed in the same direction as AlreadyDoneIn: only
// ok/noop entries count, so a prior REFUSAL never suppresses a legitimate retry.
func alreadyCommented(entries []deskkit.Entry, repo string, t *target, verb string) bool {
	if t.kind == kindPR {
		return deskkit.AlreadyDoneIn(entries, repo, t.number, t.head, verb)
	}
	for i := range entries {
		e := &entries[i]
		if e.Repo == repo && e.Verb == verb &&
			e.PR != nil && *e.PR == t.number &&
			(e.HeadSHA == nil || *e.HeadSHA == "") &&
			(e.Result == deskkit.ResultOK || e.Result == deskkit.ResultNoop) {
			return true
		}
	}
	return false
}
