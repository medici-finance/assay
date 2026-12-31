package main

// edit.go — `deskpr edit`, the verb that corrects an OPEN pull request's own body text
// (and, optionally, its title) without touching a commit.
//
// WHY IT EXISTS. The rework cycle whose finding is "the PR body says X, it should say Y"
// — a provenance correction, a scope clarification, a stale Refs line — had no sanctioned
// path. `create` opens a PR and `update` pushes commits to one; neither can change the
// description GitHub already holds. A worker told to write through the desk verbs, and
// separately told never to route around an instruction with a different tool, was left
// with two bad exits: leave the body wrong, or fall back to a raw `gh pr edit` that runs
// none of the gates and leaves no audit row. This verb closes that with the SAME gates
// create runs over the text it publishes, so the escape hatch stays audited instead of
// becoming an unrecorded CLI call.
//
// WHAT IT IS NOT. It edits the two TEXT surfaces of an existing PR and nothing else. It
// cannot open a PR, cannot push, cannot flip ready, cannot close or merge, and cannot
// touch labels, reviewers or base. The git argv it never builds is the point: this file
// runs no git command at all past preflight's reads.
//
// THE TRAILER IS NOT EDITABLE. The body's one link trailer (`Brief: <stream>/<NN>`,
// `Authors: <stream>/<NN>[, …]` or `Issue: #<N>`) is the derived board's DATA EDGE from the PR to its work item. A verb
// that can rewrite the body could otherwise silently re-point a merged-tomorrow PR at a
// different brief, or drop the edge entirely, after every gate that checked it has run.
// So: the replacement body must carry exactly one trailer (the same grammar `create`
// enforces, resolved under --root), and when the PR's CURRENT body already carries one,
// the replacement's must be identical to it. The one asymmetry is deliberate — a PR whose
// current body carries NO trailer may gain one, because that is exactly the migration
// `update` tells the worker to perform by hand ("the worker edits the body, then re-runs
// update"), and refusing it here would leave that instruction with no verb to name.
//
// IT ANNOUNCES ITSELF. A body/title edit moves no head SHA, so a review monitor keyed on
// the head — which is how the review desk notices a PR needs another look — sees nothing
// at all happen. The verb therefore posts one short comment on the PR naming which
// surfaces changed. That comment IS the event; without it the correction is invisible to
// the loop that has to act on it.

import (
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// cmdEdit implements `deskpr edit`. Flow: validate flags → read + secret-scan the
// replacement body → trailer grammar on the replacement (local, before any network) →
// preflight → title scan → mint the App token → find the branch's OPEN PR (a merged or
// closed one is not found, and that is the refusal) → read its current body/title →
// trailer-immutability → public-repo self-containment on both published surfaces →
// idempotency noop → rate limit → public-repo gate → `gh pr edit` → the re-review comment.
func cmdEdit(args []string) (err error) {
	ac := &auditCtx{verb: "edit"}
	defer func() { ac.finalize(err) }()

	fs := flag.NewFlagSet("edit", flag.ContinueOnError)
	fs.SetOutput(new(strings.Builder)) // suppress flag's own output; we craft messages
	bodyFile := fs.String("body-file", "", "path to a file holding the replacement PR body (required)")
	title := fs.String("title", "", "replacement PR title (optional; the title is left alone when empty)")
	root := fs.String("root", ".", "repo root the Brief: trailer resolves against (docs/streams under it)")
	applyOverride, scanOverride := deskkit.RegisterOutboundOverride(fs, "deskpr", "edit")
	explain := fs.Bool("explain", false, "on a secret-scan refusal, also print a scan-explain line naming the rule id and line number (never the offending span)")
	decided := fs.String("decided", "", "path to a file declaring desk-taken decisions (decision:/alternative:/cost: triples, one item per numbered line) — writes/replaces the `## Desk-decided` block in the replacement body and applies the desk-decided label")
	prNum := fs.Int("pr", 0, "edit THIS open PR instead of the one whose head branch is this worktree's branch: admitted when this checkout is the PR's own (its branch is the PR's head branch, or its HEAD commit is exactly the PR's head commit — #1901), or, from any other feature branch or detached HEAD, when the PR's head branch is in this repository and its current body already carries a link trailer (#2085)")
	relinkFrom := fs.Int("relink-from", 0, "correct the PR's Issue:/Fixes: link: the issue number its CURRENT trailer names (with --relink-to and --relink-reason, all three or none — #5020)")
	relinkTo := fs.Int("relink-to", 0, "correct the PR's Issue:/Fixes: link: the issue number the replacement body's trailer names; that issue must exist, be open, pass the trust gate and carry no human or decision gate")
	relinkReason := fs.String("relink-reason", "", "correct the PR's Issue:/Fixes: link: one line saying why, recorded in an audit comment posted on the PR before the body edit")
	check := fs.Bool("check", false, "run every LOCAL gate (flags, the secret scan, the replacement body's Brief:/Authors:/Issue: trailer grammar, branch state) and stop BEFORE minting a token or opening any connection; the trailer-IMMUTABILITY compare and the self-containment scan's bare-#N hint both need the PR's CURRENT body from the forge and are reported not checked, by name")
	if perr := fs.Parse(args); perr != nil {
		// TIER TWO: `-h`/`--help` in any spelling reaches flag.Parse as flag.ErrHelp.
		// A help screen is not a refusal and writes no audit row — the finalizer
		// skips it (deskkit/helprequest.go).
		if deskkit.IsHelpRequest(perr) {
			return deskkit.ErrHelpRequested
		}
		return deskkit.Refused("refused: bad flags: " + perr.Error())
	}
	defer func() { explainScanRefusal(*explain, err) }()
	if fs.NArg() != 0 {
		return deskkit.Refused("refused: edit takes no positional arguments — it edits the OPEN PR of the branch this worktree is on (or the one --pr N names)")
	}
	if *prNum < 0 {
		return deskkit.Refused(fmt.Sprintf("refused: --pr must be a positive PR number, got %d", *prNum))
	}
	// Validate the override BEFORE anything else runs, so a malformed one refuses in
	// milliseconds rather than after a token mint and a remote read (same ordering as create).
	if *scanOverride != "" {
		if verr := deskkit.ValidateScanOverride(*scanOverride); verr != nil {
			return verr
		}
	}
	// #5914: hand the reason to the process outbound context too, so the checking Forge's
	// own scan of every write this verb makes honours the override this verb records.
	if aerr := applyOverride(); aerr != nil {
		return aerr
	}
	// --body-file only, deliberately: `create`'s --body-min exists so a one-line body can be
	// opened without a temp file, and a CORRECTION that fits on one line is not the case this
	// verb was asked for. A single input also means there is exactly one way a replacement
	// body reaches the gates below.
	if *bodyFile == "" {
		return deskkit.Refused("refused: --body-file is required — `deskpr edit` replaces the PR body with the contents of that file")
	}
	// #5020: the link-correction flags are all-or-none, validated before the body is even read
	// and long before any forge call.
	relinkGiven := false
	fs.Visit(func(fl *flag.Flag) {
		if strings.HasPrefix(fl.Name, "relink-") {
			relinkGiven = true
		}
	})
	rl, rlerr := parseRelink(relinkGiven, *relinkFrom, *relinkTo, *relinkReason)
	if rlerr != nil {
		return rlerr
	}
	body, berr := readBody(*bodyFile, "")
	if berr != nil {
		return berr
	}
	// --decided (attention-budget/19): fold the desk-decided block into the replacement body
	// BEFORE any scan or network call. Unlike create, edit REPLACES an existing
	// `## Desk-decided` section in place rather than refusing on one — see decided.go.
	body, dberr := injectDecidedBlock(body, *decided, "edit")
	if dberr != nil {
		return dberr
	}
	if serr := deskkit.HandleScanRefusal(deskkit.ScanOverride{
		Tool: "deskpr", Verb: "edit", Reason: *scanOverride,
		Surface: "PR body", Content: body,
	}, deskkit.ScanSurface("PR body", body)); serr != nil {
		return serr
	}
	if *title != "" {
		if serr := deskkit.HandleScanRefusal(deskkit.ScanOverride{
			Tool: "deskpr", Verb: "edit", Reason: *scanOverride,
			Surface: "PR title", Content: []byte(*title),
		}, deskkit.ScanSurface("PR title", []byte(*title))); serr != nil {
			return serr
		}
	}
	// The relink reason is published verbatim in the audit comment, so it faces the same scan.
	if rl != nil {
		if serr := deskkit.HandleScanRefusal(deskkit.ScanOverride{
			Tool: "deskpr", Verb: "edit", Reason: *scanOverride,
			Surface: "relink reason", Content: []byte(rl.reason),
		}, deskkit.ScanSurface("relink reason", []byte(rl.reason))); serr != nil {
			return serr
		}
	}
	// The branch NAME and the branch DIFF are not re-scanned here, and the reason is a
	// statement about what this verb publishes rather than an exemption. create and update
	// scan those two surfaces because a PUSH publishes them; edit pushes nothing — the
	// commits and the branch are already on the forge, unchanged by this call, and the only
	// bytes it puts on the forge are the body and the title, both scanned above. Refusing a
	// body CORRECTION on the grounds of code the branch already carries would aim the
	// #775 stranding shape squarely at the one verb whose job is to fix text.

	dir, gerr := getwd()
	if gerr != nil {
		return deskkit.Unverifiable("cannot resolve working directory", gerr)
	}

	// example-stream/02: the replacement body faces the full trailer grammar create runs —
	// exactly one link, and a `Brief:` value that resolves to a brief file under --root —
	// BEFORE any network call. A body that would land on the PR without a resolvable link
	// is refused while the refusal is still free.
	if _, terr := requireTrailer(body, *root, dir); terr != nil {
		return terr
	}

	// edit has no --base: it never opens a PR, so there is no base to open against. An
	// empty base keeps preflight's ahead-count pinned to origin/HEAD, exactly as update.
	// --pr (#1901) admits a detached HEAD: the PR is named, so no branch is needed to find it.
	// --pr (#2085) also drops the commits-ahead precondition: edit pushes nothing, so a worktree
	// with no work of its own (a desk window) may correct a PR whose branch another worktree holds.
	// Which PR such a checkout may write to is decided after the forge read, in findEditTarget.
	// The default-branch and staged-changes refusals still apply, --pr or not.
	facts, perr := preflightOpts(dir, "", *prNum > 0, editDetachedRefusal, *prNum == 0)
	if perr != nil {
		return perr
	}
	ac.repo, ac.head = facts.repo, facts.head
	if rl != nil {
		if rerr := rl.checkBody(body, facts.repo); rerr != nil {
			return rerr
		}
	}

	// --check stops HERE, before the token mint and before any forge call. Every gate
	// above it is local: flags, the secret scan of the replacement body/title, the
	// replacement body's own Brief:/Authors:/Issue: trailer grammar (requireTrailer), and branch
	// state (preflight). edit pushes no git command, so there is no push-transport gate
	// to run. Two things this verb checks are NOT decided here, because both need the
	// PR's CURRENT body/number from the forge: trailer-IMMUTABILITY (the replacement
	// must match the existing link, if any) and the self-containment scan's bare-#N
	// hint (which uses the PR's own number). Both are named rather than silently
	// skipped.
	if *check {
		ac.successResult = deskkit.ResultDryRun
		ac.detail = "check: every local gate passed"
		// With --pr N the forge read that is skipped is PR #N's own record (the admission
		// rules' inputs), not a by-branch lookup, so the line names that instead.
		prCheck := "whether an open PR exists for this branch"
		if *prNum > 0 {
			prCheck = fmt.Sprintf("PR #%d's state, head, repository and current link trailer (whether this checkout may edit it)", *prNum)
		}
		if rl != nil {
			prCheck += fmt.Sprintf(", --relink-from #%d against the PR's current trailer, issue #%d's existence, "+
				"state, trust and gates (--relink-to)", rl.from, rl.to)
		}
		fmt.Println("check: ok — every local gate passed; no connection opened, nothing pushed. " +
			"Not checked (needs the forge, not run here): trailer-immutability against the existing " +
			"PR's current body, the self-containment scan's bare-#N hint (which uses the PR's own " +
			"number), " + prCheck + ", the outward-write rate limit, and " +
			"the public-repo authorization gate.")
		return nil
	}

	if merr := mintWorkerToken(facts.repo); merr != nil {
		return deskkit.Unverifiable("cannot mint the App token", merr)
	}
	fg, fr, ferr := forgeForFn(facts.repo)
	if ferr != nil {
		return ferr
	}

	// Sent together, judged in the same places and order as before (reads.go).
	reads := startReads(fg)
	defer reads.Stop()
	fg = reads.Forge()
	target := reads.target(fr, facts.branch, *prNum)
	fetcher := reads.Visibility(fr)
	pr, cur, ferr2 := findEditTarget(fg, fr, facts, *prNum, rl != nil, target)
	if ferr2 != nil {
		return ferr2
	}
	ac.pr = &pr.Number

	// Trailer immutability. See the file header: the link is the board's data edge, and a
	// body-rewrite verb that could re-point or drop it would make the edge assertable
	// exactly once, at create time, and revocable silently forever after.
	oldLink, hadLink := trailerLink([]byte(cur.Body))
	newLink, _ := trailerLink(body)
	if rl != nil {
		// #5020: the one sanctioned link change. The flag must name the link the PR carries
		// now, and the new issue must pass the gates before anything is written.
		var aerr error
		if oldLink, newLink, aerr = rl.admit([]byte(cur.Body), body, facts.repo); aerr != nil {
			return aerr
		}
		if gerr := relinkIssueGate(fg, fr, rl.to); gerr != nil {
			return gerr
		}
	} else if hadLink && oldLink != newLink {
		return deskkit.Refused(fmt.Sprintf(
			"refused: the replacement body changes the PR's link trailer (%s → %s) — a work item link is not "+
				"editable after the fact. Keep `%s` in the body and re-run; a PR that genuinely delivers different "+
				"work is a different PR.", oldLink, newLink, oldLink))
	}

	// #203 public-repo self-containment, over the two surfaces this verb PUBLISHES. It runs
	// here rather than beside the secret scan because it needs the target repo, which only
	// preflight establishes, and the PR number, which only the listing above does. The
	// number is a real hint here in a way it never is for create: the PR exists on this
	// repo, so its own number bounds the bare-`#N` heuristic. The verdict routes through
	// HandleScanRefusal like every other scan on this path, so a refusal advertises the SAME
	// audited override rather than introducing a second bypass.
	scOpts := deskkit.SelfContainOpts{Repo: facts.repo, NumberHint: pr.Number}
	for _, sc := range []struct {
		surface string
		content []byte
	}{
		{"PR body", body},
		{"PR title", []byte(*title)},
		{"relink reason", relinkReasonBytes(rl)},
	} {
		if len(sc.content) == 0 {
			continue // --title omitted: nothing is published on that surface
		}
		if serr := deskkit.HandleScanRefusal(deskkit.ScanOverride{
			Tool: "deskpr", Verb: "edit", Repo: facts.repo, Reason: *scanOverride,
			Surface: sc.surface, Content: sc.content,
		}, deskkit.SelfContainCheck(sc.surface, sc.content, scOpts)); serr != nil {
			return serr
		}
	}

	// Idempotency. update keys its noop on the head SHA; an edit moves no head, so the
	// question "has this already been done" can only be answered by the CONTENT that is
	// already there. Identical body and (when asked for) identical title → noop, exit 0,
	// and in particular no second re-review comment on a PR nothing changed on.
	titleUnchanged := *title == "" || *title == cur.Title
	// The live body carries a PRIOR edit/create's on-behalf-of trailer (multi-principal/01);
	// strip it from both sides before the noop compare so an edit that is otherwise
	// byte-for-byte identical still noops instead of re-posting for a trailer-only delta.
	// GitLabText on both sides for the same reason: it is the form that GitLab holds.
	//
	// --decided (attention-budget/19, review finding F4): an unchanged body is still NOT a no-op
	// when the desk-decided label is missing — a prior run whose label write failed left the
	// PR block-without-label (a shape deskflip refuses), and re-running the same edit is the
	// remedy that failure names. So the no-op only fires when the label is already there; a
	// missing one falls through to the gates below and a label-only reconcile.
	bodyUnchanged := deskkit.GitLabText(deskkit.StripOnBehalfOfSuffix(cur.Body)) == deskkit.GitLabText(string(body)) && titleUnchanged
	labelMissing := *decided != "" && !slices.Contains(cur.Labels, deskkit.DeskDecidedLabel)
	if bodyUnchanged && !labelMissing {
		ac.successResult = deskkit.ResultNoop
		ac.detail = "body/title already match " + pr.URL
		fmt.Printf("noop: %s already carries this body/title\n", pr.URL)
		return nil
	}

	if werr := deskkit.AllowWrite("deskpr", facts.repo, pr.Number); werr != nil {
		return werr
	}

	// Public-repo gate: refuse an outward write unless the repo is authorized
	// (private, or a listed allowed-repos entry whose :public or :internal tag is at least
	// as exposed as the live visibility — see deskkit.PublicRepoGate).
	owner, name := splitOwnerRepo(facts.repo)
	// The gate's visibility read goes through the SAME forge backend already resolved above
	// (forgeForFn's fg) — never a second, hardcoded GitHub-only client (assay#1054): a
	// GitLab-resolved repo must have its visibility answered by GitLab's own API, not
	// GitHub's, and fg is already whichever backend the resolver picked.
	if gerr := publicRepoGateFn(fetcher, owner, name); gerr != nil {
		return gerr
	}

	// Label-only reconcile: the body already matches, only the desk-decided label is missing.
	// No EditChange (nothing to change) and no re-review notice (the notice announces a body
	// change, and none happened here — the run that changed the body posted its own).
	if bodyUnchanged {
		ac.writeAttempted = true
		if lerr := applyDeskDecidedLabel(fg, fr, pr.Number); lerr != nil {
			return deskDecidedLabelFailure(pr.URL, "the body already carried its Desk-decided block", lerr)
		}
		ac.detail = "reconciled the " + deskkit.DeskDecidedLabel + " label on " + pr.URL + " (body unchanged)"
		fmt.Printf("reconciled: %s already carried this body; applied the missing %s label\n", pr.URL, deskkit.DeskDecidedLabel)
		return nil
	}

	// EditChange replaces the body and, when --title is given, the title. Only the surfaces
	// this verb edits are sent — the body always, the title only when asked for — so an
	// omitted --title leaves the current title (and the `Draft:` prefix it may carry) untouched.
	// On-behalf-of trailer (multi-principal/01), appended to the body sent to the forge
	// only — the trailer grammar/self-contain scans above and the noop compare just above
	// both ran against the caller-supplied body.
	editBody, oerr := deskkit.AppendOnBehalfOf(body, "", facts.repo)
	if oerr != nil {
		return oerr
	}
	changed := []string{"body"}
	editIn := deskkit.EditChangeInput{Body: string(editBody)}
	if *title != "" {
		editIn.Title = *title
		changed = append(changed, "title")
	}
	ac.writeAttempted = true
	// #5020: the audit record is posted BEFORE the edit. A failed post stops here with nothing
	// edited, so a landed relink always has its record; the reverse (a record for an edit that
	// then failed) is named in the record itself and in the error below.
	if rl != nil {
		// Typed (#6264): the record lands on a PR; a bare number is ambiguous on GitLab.
		if _, aErr := fg.PostCommentTyped(fr, pr.Number, deskkit.TargetChange, relinkAudit(oldLink, newLink, rl.reason)); aErr != nil {
			return deskkit.Unverifiable("the link-correction audit comment could not be posted, so the body was NOT edited — "+
				"re-run once the forge is reachable", aErr)
		}
	}
	if eErr := fg.EditChange(fr, pr.Number, editIn); eErr != nil {
		if rl != nil {
			return deskkit.Unverifiable("edit change failed after the link-correction audit comment was posted — the PR "+
				"may still carry "+oldLink+"; check the PR body: if it still carries "+oldLink+", re-run this verb to land "+
				"the correction; if it already carries "+newLink+", the edit landed and nothing is left to do", eErr)
		}
		return deskkit.Unverifiable("edit change failed", eErr)
	}
	ac.detail = "edited " + strings.Join(changed, "+") + " of " + pr.URL
	if rl != nil {
		ac.detail += " (link " + oldLink + " -> " + newLink + ")"
	}

	// The announcement. A body/title edit moves no head SHA, so a head-keyed review monitor
	// records no event for it and the correction is invisible to the loop that must act on
	// it. This comment is that event. It is posted BEFORE the --decided label write (review
	// finding F4): a label failure must never swallow the one event that tells the review
	// loop the body changed.
	// Typed (#6264): the notice lands on the PR this verb just edited.
	_, cErr := fg.PostCommentTyped(fr, pr.Number, deskkit.TargetChange, reviewNotice(changed))
	if cErr != nil {
		ac.detail += " — re-review notice FAILED"
	}

	// --decided (attention-budget/19): the block is already IN the body the edit just
	// published — this mirrors it as the at-a-glance label. Applied only when --decided was
	// given, so an ordinary correction (no --decided) never touches labels.
	if *decided != "" {
		if lerr := applyDeskDecidedLabel(fg, fr, pr.Number); lerr != nil {
			noticeState := "the re-review notice WAS posted"
			if cErr != nil {
				noticeState = "the re-review notice could NOT be posted either (" + cErr.Error() +
					") — post it by hand"
			}
			return deskDecidedLabelFailure(pr.URL, "the edit landed and "+noticeState, lerr)
		}
	}

	if cErr != nil {
		// The edit LANDED. Say so plainly in the same breath as the failure, because a
		// caller that reads this as "the edit failed" would re-run — harmless (the
		// idempotency noop above catches it) but a wasted lap — while a caller that reads
		// exit 0 would never learn the review desk was not told. Exit 6 with both facts is
		// the only reading that leaves nothing silent.
		return deskkit.Unverifiable(
			"the body/title edit LANDED at "+pr.URL+", but the re-review notice comment could NOT be posted. "+
				"An edit moves no head SHA, so nothing else will tell the review desk this PR changed — post the "+
				"notice by hand, or re-run this verb once the forge is reachable", cErr)
	}
	fmt.Println(pr.URL)
	return nil
}

// trailerLink renders a body's single link trailer in one comparable form —
// `Brief: <value>`, `Authors: <value>`, `Cross-repo-brief: <value>`, `Issue: #<n>` or the
// resolving `Fixes: [owner/repo]#<n>` (any of Fixes:/Closes:/Resolves: renders as Fixes:) —
// and reports whether the body carries one at all.
//
// It is deliberately TOTAL where requireTrailer refuses: a body with no trailer, a
// multiplicity error, or the machine-written scan-carrier marker all come back
// (`""`, false), meaning "this body asserts no link". The caller pairs it with
// requireTrailer, which has already refused every one of those shapes on the REPLACEMENT
// body; here the false result can only describe the PR's CURRENT body, where it means the
// migration case (a pre-trailer PR may gain a link) rather than a violation.
func trailerLink(body []byte) (string, bool) {
	if isScanCarrierBody(body) {
		return "", false
	}
	trs, err := deskkit.ParseTrailers(body)
	if err != nil || len(trs) == 0 {
		return "", false
	}
	switch trs[0].Kind {
	case deskkit.TrailerIssue:
		// `Issue: #N` and the resolving `Fixes: #N` render differently, so switching
		// between them is a link change and is refused like any other.
		return trs[0].IssueLink(), true
	case deskkit.TrailerAuthors:
		return "Authors: " + trs[0].Value, true
	case deskkit.TrailerCrossRepoBrief:
		return "Cross-repo-brief: " + trs[0].Value, true
	}
	return "Brief: " + trs[0].Value, true
}

// reviewNotice builds the comment the verb posts after a successful edit.
//
// The text is a fixed template plus the literal words "body" and "title": no
// caller-supplied string reaches it — not the new title, not the old one, not the body.
// That is why it is not itself put through the body scan. A generated notice carrying no
// caller content has no surface to smuggle anything through, and running a NON-overridable
// scan over text the caller cannot change could only ever strand the verb on its own
// output.
func reviewNotice(changed []string) string {
	return fmt.Sprintf(
		"PR %s edited by %s — re-review requested.\n\n"+
			"A body/title edit moves no head SHA, so a review monitor keyed on the head records no event for it. "+
			"This comment is that event: the PR's description changed, the commits did not.\n\n"+
			"Posted by `deskpr edit`, which ran the same trailer, secret-scan, self-containment and public-repo "+
			"gates as `deskpr create` and wrote an audit row.\n",
		strings.Join(changed, " and "), editActor())
}

// editActor names the identity the comment is posted under, from the loop identity this
// session presents. Since the ambient `--as-app=false` path is retired, the edit always posts
// as the minted session-role App; on an unmapped loop it falls back to the neutral "the desk"
// rather than naming a role this session may not be acting as. A comment that misnames its own
// author is worse than one that is vague about it.
func editActor() string {
	if role, _, err := deskkit.SessionTokenRole("deskpr"); err == nil {
		return "the " + role + " App"
	}
	return "the desk"
}

// findEditTarget resolves the PR `deskpr edit` corrects, and reads its CURRENT body/title (the
// trailer-immutability check and the idempotency noop both key on that text).
//
// Without --pr the PR is found the way update finds it: the OPEN change whose source branch is
// this branch. OpenChangeForBranch returns none for a merged or closed PR — one refusal covers
// "no PR", "already merged" and "closed", and none of the three can be edited.
//
// With --pr N the named PR is read directly. It must be OPEN, and then one of two rules admits
// the checkout:
//
//   - rule 1 (#1901), the shared own-PR guard deskkit.CheckOwnPR: this checkout is the PR's own —
//     on its head branch, or with HEAD exactly at its head commit (a rework worker on a neutral
//     branch or detached HEAD at the head commit it pushed);
//   - rule 2 (#2085), requireLinkedSameRepoPR: from any other checkout, the PR's head branch is
//     in this repository and its current body already carries a link trailer, which trailer
//     immutability then holds fixed — so a desk window can correct a worker's PR, but a
//     trailer-less PR (a human's, a pre-trailer one) or a fork PR is editable only from its own
//     checkout.
//
// relink (#5020) is true when --relink-* asks to change the link. Rule 2 rests on the link
// being fixed, so a relink is admitted by rule 1 alone: only the PR's own checkout may move its
// link.
//
// read is reads.target's getter for the same branch and number.
func findEditTarget(fg deskkit.Forge, fr deskkit.ForgeRepo, facts *gitFacts, prNum int, relink bool,
	read func() (*deskkit.PullRequest, error)) (pr, cur *deskkit.PullRequest, err error) {
	if prNum > 0 {
		cur, terr := read()
		if terr != nil {
			return nil, nil, deskkit.Unverifiable(fmt.Sprintf("cannot read PR #%d", prNum), terr)
		}
		// The PR must be OPEN, whatever the checkout: checked FIRST, so neither admission rule
		// below can be read as licence to write to a merged or closed PR.
		if !strings.EqualFold(strings.TrimSpace(cur.State), "open") {
			return nil, nil, deskkit.Refused(fmt.Sprintf(
				"refused: PR #%d is %s, not OPEN — deskpr edit only writes to open PRs", prNum, cur.State))
		}
		// Rule 1 (#1901): this checkout is the PR's own — on its head branch, or with HEAD
		// exactly at its head commit (deskkit.CheckOwnPR, the guard deskreply shares).
		if _, oerr := deskkit.CheckOwnPR("deskpr edit",
			deskkit.OwnPRLocal{Branch: facts.branch, Head: facts.head},
			deskkit.OwnPRRemote{Number: prNum, State: cur.State, HeadRef: cur.HeadRef, HeadOid: cur.HeadSHA},
		); oerr == nil {
			return cur, cur, nil
		}
		if relink {
			return nil, nil, deskkit.Refused(fmt.Sprintf("refused: this worktree is not PR #%d's own (its branch is not "+
				"the PR's head branch and its HEAD is not the PR's head commit) — --relink-* changes a PR's link, so it "+
				"runs only from the PR's own checkout, never through the other-checkout admission that rests on the "+
				"link staying fixed", prNum))
		}
		// Rule 2 (#2085): from any other checkout (a desk window, a worktree on a neutral branch
		// with no commits ahead), the PR must be bound to its work item already — its head branch
		// in THIS repository and its current body carrying a link trailer. Trailer immutability
		// (cmdEdit) then pins the replacement body to that same link, so a mistyped --pr naming
		// an unrelated PR refuses unless that PR carries the very link the replacement carries.
		if lerr := requireLinkedSameRepoPR(cur, prNum); lerr != nil {
			return nil, nil, lerr
		}
		return cur, cur, nil
	}
	pr, lerr := read()
	if lerr != nil {
		return nil, nil, deskkit.Unverifiable("cannot look up the open PR for the branch", lerr)
	}
	if pr == nil {
		return nil, nil, deskkit.Refused("refused: no OPEN PR for " + facts.branch +
			" — `deskpr edit` corrects an existing open PR's text; a merged or closed PR is not editable through this verb, " +
			"and a branch with no PR yet wants `deskpr create` (a worktree at an open PR's head commit on another " +
			"branch name edits it with --pr N)")
	}
	cur, terr := wholeChange(fg, fr, pr, false)
	if terr != nil {
		return nil, nil, deskkit.Unverifiable("cannot read the PR's current body/title", terr)
	}
	return pr, cur, nil
}

// requireLinkedSameRepoPR is `deskpr edit --pr N`'s admission rule for a checkout that is NOT
// the PR's own (#2085): the PR's head branch must live in the base repository (a fork PR, or
// a PR whose head repository the forge did not report, is not admitted — the empty value is
// could-not-check, never "same"), and its CURRENT body must already carry a link trailer. A
// PR with no trailer — a human's PR, a pre-trailer PR — is editable only from its own
// checkout (rule 1), because without a link there is nothing binding the replacement to it.
func requireLinkedSameRepoPR(cur *deskkit.PullRequest, prNum int) error {
	own := "this worktree is not PR #" + strconv.Itoa(prNum) + "'s own (its branch is not the PR's head branch and its " +
		"HEAD is not the PR's head commit)"
	switch cur.CrossRepo {
	case deskkit.CrossRepoSame:
	case deskkit.CrossRepoFork:
		return deskkit.Refused("refused: " + own + ", and the PR's head branch lives in a fork — from another checkout " +
			"deskpr edit --pr writes only to a same-repository PR; run it from a checkout of the PR's head")
	default:
		return deskkit.Unverifiable("could-not-check: "+own+", and the forge did not report which repository the PR's "+
			"head branch lives in — from another checkout deskpr edit --pr writes only to a PR it has established "+
			"is in this repository", nil)
	}
	if _, linked := trailerLink([]byte(cur.Body)); !linked {
		return deskkit.Refused("refused: " + own + ", and the PR's current body carries no Brief:/Authors:/Issue: link " +
			"trailer — from another checkout deskpr edit --pr writes only to a PR already linked to its work item " +
			"(the link then cannot change). Run it from a checkout of the PR's head, or check the PR number")
	}
	return nil
}

// relinkReasonBytes is the reason surface for the self-containment loop; nil (skipped) without
// --relink-*.
func relinkReasonBytes(rl *relinkReq) []byte {
	if rl == nil {
		return nil
	}
	return []byte(rl.reason)
}
