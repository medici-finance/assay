package main

// outcomerecord.go — the `--outcome-record` landing shape (#882).
//
// Retires the whole-file append model for verify outcomes: instead of merging one more line
// into a single shared docs/streams/verify-outcomes.jsonl (server-side-merge CONFLICTING every
// sibling Evidence PR touching that path concurrently), this commits ONE brand-new file at the
// path deskkit.RecordName derives from the record's own bytes. Two concurrent landings only ever
// pick the same path when they carry byte-identical content — the same outcome — and two
// identical adds merge cleanly.
//
// Records are IMMUTABLE: an existing path with identical bytes is a noop; an existing path with
// different bytes is refused (a correction is a NEW record, never an edit).

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/evaluation"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// checkCompleteRecord holds a verify-wake-v1 record (or a failed/blocked one, which must be one)
// to "complete": WakeReceipt.Complete() true — refused naming the FIRST failing field, in
// Complete()'s own order — plus the join keys every new verify-wake-v1 record carries. The
// existing validateReceipt checks (blocker_ref included) run later, unchanged. An explicit
// recheck must also name its repo and verifier (checkRecheckIdentity).
func checkCompleteRecord(r deskkit.WakeReceipt, join deskkit.JoinInput) error {
	if field := r.FirstIncompleteField(); field != "" {
		why := "a " + r.Outcome + " record lands only as a complete " + deskkit.SchemaWakeV1 + " receipt"
		if field == "wake_schema" {
			why += " (carrying wake_schema: " + deskkit.SchemaWakeV1 + ")"
		}
		return deskkit.Refused("refused: " + field + " — " + why)
	}
	if err := checkRecheckIdentity(r); err != nil {
		return err
	}
	if r.Schema == deskkit.SchemaWakeV1 {
		return deskkit.CheckWakeV1RunFields(join)
	}
	return nil
}

// checkRecheckIdentity refuses an explicit-recheck receipt that names no repo or no verifier.
// `verifyloop plan` honours a recheck of a flagged brief only when both fields match, so a
// record without one would land and then never dispatch anything (#5112). A supplied receipt is
// validated as written, so the missing field is refused rather than filled.
func checkRecheckIdentity(r deskkit.WakeReceipt) error {
	if r.WakePredicate != deskkit.WakeExplicitRecheck {
		return nil
	}
	for _, f := range []struct{ name, value string }{{"repo", r.Repo}, {"verifier", r.Verifier}} {
		if strings.TrimSpace(f.value) == "" {
			return deskkit.Refused("refused: " + f.name + " — an " + deskkit.WakeExplicitRecheck +
				" receipt must name it, or the planner never honours the recheck")
		}
	}
	return nil
}

// receiptValidateFn is validateReceipt behind a seam so a test can drive the record-shape gates
// without staging the brief, git history and forge the three receipt checks read.
var receiptValidateFn = validateReceipt

// nowFn is the writer's clock, overridable in tests. #1803 SR-1803-2: cmdOutcomeRecordWrite
// refuses a record whose `ts` is more than deskkit.MaxClockSkew ahead of nowFn() — the same bound
// deskkit.LatestPerBrief applies on the read side, so a record this writer ever lands can never
// itself trip the reader's could-not-check classification.
var nowFn = time.Now

// recordShape is what the gates needing only a record's own bytes establish.
type recordShape struct {
	rec       deskkit.OutcomeRecord
	join      deskkit.JoinInput
	submitted deskkit.WakeReceipt
	target    string
}

// checkRecordShape runs the landing's first gates, the ones that read nothing but the record
// (and the clock). The landing and `deskevidence check` (#8548) both call it, so the offline
// check cannot drift from what the landing refuses.
func checkRecordShape(raw []byte, flipVerified bool) (recordShape, error) {
	var none recordShape
	rec, perr := deskkit.ParseRecord(raw)
	if perr != nil {
		return none, deskkit.Refused("refused: invalid --outcome-record JSON: " + perr.Error())
	}
	if kerr := deskkit.CheckRecordKeys(rec.Raw); kerr != nil {
		return none, kerr
	}
	// #1803 SR-1803-2: refuse a record whose ts is more than deskkit.MaxClockSkew ahead of the
	// writer's own clock, so an unbounded future ts can never land and later shadow every
	// genuine outcome for its brief under LatestPerBrief's newest-ts comparison.
	if deskkit.FutureTS(rec.TS, nowFn()) {
		return none, deskkit.Refused(fmt.Sprintf(
			"refused: --outcome-record ts %s is more than %s ahead of now", rec.TS, deskkit.MaxClockSkew))
	}
	// ParseJoinInput also runs deskkit.CheckAttempts (issue #4163): an `attempts` list
	// is validated here and then lands byte-for-byte with the rest of the record; a refused one
	// is exit 5 before anything is written. Its cause_ref is hidden like every other reference,
	// see deskkit.HideReferences.
	join, jerr := deskkit.ParseJoinInput(rec.Raw)
	if jerr != nil {
		return none, jerr
	}
	// The outcome word must be one every reader classifies identically (evaluation vocabulary).
	if oerr := deskkit.CheckOutcomeField(join); oerr != nil {
		return none, oerr
	}
	var submitted deskkit.WakeReceipt
	if uerr := json.Unmarshal(rec.Raw, &submitted); uerr != nil {
		return none, deskkit.Refused("refused: invalid --outcome-record JSON: " + uerr.Error())
	}
	if flipVerified && evaluation.ClassifyOutcome(submitted.Outcome) != evaluation.OutcomePass {
		return none, deskkit.Refused("refused: --flip-verified requires a verified outcome record")
	}
	// A record that already claims verify-wake-v1 is complete as submitted, whatever its outcome:
	// Complete() true (the first failing field named) plus the join keys every new such record
	// carries. A legacy-shape record is judged again after the receipt derivation below.
	if submitted.Schema == deskkit.SchemaWakeV1 {
		if cerr := checkCompleteRecord(submitted, join); cerr != nil {
			return none, cerr
		}
	}
	targetRepoPath, nerr := deskkit.RecordName(rec.Raw)
	if nerr != nil {
		return none, deskkit.Refused("refused: cannot name --outcome-record: " + nerr.Error())
	}
	// #1803 SR-1803-3: a second, independent check on the RESOLVED target, run after RecordName
	// has already computed it and sharing no code with RecordName/SplitBriefKey's own
	// validation, so a regression in either does not also blind this one.
	if perr := deskkit.UnderOutcomeRecordsDir(targetRepoPath); perr != nil {
		return none, deskkit.Refused("refused: --outcome-record target failed the path-prefix guard: " + perr.Error())
	}
	return recordShape{rec: rec, join: join, submitted: submitted, target: targetRepoPath}, nil
}

// cmdOutcomeRecordWrite implements `deskevidence <owner/repo> <branch> --outcome-record <file>`.
// localFile is the LOCAL path to a file holding exactly one JSON verify-outcome record.
//
// With --root (the verifier home) the record must be an absolute file OUTSIDE that home,
// mirroring the --brief-path fragment guard: a file inside the home is an untracked file there,
// which refuses verifier admission, so a relative path (it would resolve inside the home) or an
// absolute one pathWithin places inside it (symlink aliases included) is refused here, before
// the file is read or the forge is touched. The dispatcher names the directory to use in the
// verifier prompt. Without --root the path is read as given, unchanged.
//
// outcomeOnly (--outcome-only, #5759) lands a record that names no Evidence, accepted only for
// a non-decisive re-run of a verified or done brief whose Evidence append is refused
// (outcomeonly.go).
//
// dryRun (--dry-run, #4554) runs every gate below exactly as a real landing does, then prints
// the commits-API plan and stops before the write budget is spent and before any write. It is a
// required parameter so this route cannot be reached without the dry-run decision.
func cmdOutcomeRecordWrite(localFile, repoSlug, owner, name, branch, root string, outcomeOnly, flipVerified, dryRun bool, ac *auditCtx) error {
	if root != "" && (!filepath.IsAbs(localFile) || pathWithin(root, localFile)) {
		return deskkit.Refused("refused: with --root, --outcome-record must be an absolute file OUTSIDE --root " +
			"(the verifier home; a record inside it refuses admission) — write it to the dispatcher-named " +
			"outcome directory from the verifier prompt; got " + localFile)
	}
	readPath := localFile
	raw, rerr := os.ReadFile(readPath)
	if rerr != nil {
		return deskkit.Unverifiable("cannot read --outcome-record "+readPath, rerr)
	}

	shape, serr := checkRecordShape(raw, flipVerified)
	if serr != nil {
		return serr
	}
	rec, join, submitted, targetRepoPath := shape.rec, shape.join, shape.submitted, shape.target
	admittedBrief, admittedTS := rec.Brief, rec.TS
	// The record file is pinned by its bytes here and re-read in the write window, so a file
	// changed after preparation refuses instead of having been judged as one record and named
	// by another.
	ac.addRecheck(func() error {
		again, err := os.ReadFile(readPath)
		if err != nil {
			return changedSincePrep("the local --outcome-record "+readPath, deskkit.Unverifiable("cannot re-read it", err))
		}
		if !bytes.Equal(again, raw) {
			return changedSincePrep("the local --outcome-record "+readPath, nil)
		}
		return nil
	})

	// STEP ORDER — every refusal in steps 1-2 needs only the record's own
	// bytes, so none of them reads the forge on the record's behalf:
	//
	//  1. checkRecordShape (shared with `deskevidence check`): parse; key uniqueness (a repeated
	//     or case-variant key, anywhere); the future-ts check; every other input-shape check of
	//     the join keys;
	//  2. mint, forge handle and admission (admitLanding) on the SUBMITTED record's target;
	//  3. the verifier_tier cross-check against the admitted binding;
	//  4. the record-driven forge reads (dereference of prs, visibilities), then the redaction;
	//  5. RecordName on the REDACTED record, the path-prefix guard and the TARGET-TIE check, then
	//     everything below, all of which see the redacted record.
	ac.file = targetRepoPath
	// Mint, resolve the forge, then pre-work admission through that forge (admitLanding),
	// bound to this record's brief key: the record's target is derived from its brief, so an
	// attestation for another brief refuses here. The refusals above need only the record's
	// own bytes, so a record they refuse never mints; everything below reads or writes the
	// forge and runs only for an admitted landing.
	fg, fr, receipt, aerr := admitLanding(root, repoSlug, owner, name, targetRepoPath, branch, ac)
	if aerr != nil {
		return aerr
	}
	if terr := checkRecordTier(receipt, join); terr != nil {
		return terr
	}
	kind, kerr := forgeKindFn(owner, name)
	if kerr != nil {
		return kerr
	}
	if flipVerified && kind != deskkit.ForgeGitHub {
		return deskkit.Unverifiable("--flip-verified requires a forge with an atomic branch-head write precondition", nil)
	}
	facts, ferr := resolveJoinFacts(fg, fr, kind, join, submitted.SHA, rec.TS)
	if ferr != nil {
		return ferr
	}
	if err := checkAdmittedDeliveryPRs(fg, receipt, facts); err != nil {
		return err
	}
	unredacted, unredactedTS := rec.Raw, rec.TS
	redacted, rderr := redactOutcomeFn(rec.Raw, join, facts)
	if rderr != nil {
		return deskkit.Refused("refused: cannot redact --outcome-record for its register: " + rderr.Error())
	}
	// The join facts (the delivery PRs and their visibility) decide the redaction. They are
	// re-read in the write window and the record must redact to the same bytes.
	ac.addRecheck(func() error {
		again, err := resolveJoinFacts(ac.freshForge, fr, kind, join, submitted.SHA, unredactedTS)
		if err != nil {
			return changedSincePrep("the outcome record's join facts", err)
		}
		if err := checkAdmittedDeliveryPRs(ac.freshForge, receipt, again); err != nil {
			return changedSincePrep("the outcome record's delivery PRs", err)
		}
		reRedacted, err := redactOutcomeFn(unredacted, join, again)
		if err != nil || !bytes.Equal(reRedacted, redacted) {
			return changedSincePrep("the outcome record's redaction", err)
		}
		return nil
	})
	if !bytes.Equal(redacted, rec.Raw) {
		rrec, rperr := deskkit.ParseRecord(redacted)
		if rperr != nil {
			return deskkit.Refused("refused: redacted outcome record: " + rperr.Error())
		}
		rec = rrec
	}
	targetRepoPath, nerr := deskkit.RecordName(rec.Raw)
	if nerr != nil {
		return deskkit.Refused("refused: cannot name the redacted --outcome-record: " + nerr.Error())
	}
	if perr := deskkit.UnderOutcomeRecordsDir(targetRepoPath); perr != nil {
		return deskkit.Refused("refused: redacted --outcome-record target failed the path-prefix guard: " + perr.Error())
	}
	if terr := tieOutcomeTarget(receipt, admittedBrief, admittedTS, rec, targetRepoPath); terr != nil {
		return terr
	}
	ac.file = targetRepoPath
	commitContent := deskkit.CanonicalBytes(rec.Raw)

	if len(commitContent) > maxBytes {
		return deskkit.Refused(fmt.Sprintf("refused: outcome record exceeds %d bytes (%d)", maxBytes, len(commitContent)))
	}

	// Same admitted-source boundary as the conditional Evidence-file lane.
	if ierr := publishEvidenceIdentityGate(root, receipt); ierr != nil {
		return ierr
	}

	// verify-reset/03: every verify-fail / blocked record lands with a complete
	// verify-wake-v1 receipt the planner can hold it on. The receipt changes the record's
	// bytes, so its name is re-derived — same stream directory, same brief number, which
	// keeps the admission above bound to this brief.
	evidenceRoot := receipt.EvidenceRoot(root)
	if cerr := refuseConverted(evidenceRoot, receipt); cerr != nil {
		return cerr
	}
	// The root the gates below stage into is locked before anything reads it (enterPrep is a
	// no-op when it is the --root cmdEvidence already locked).
	if perr := ac.enterPrep(evidenceRoot); perr != nil {
		return perr
	}
	derived, derr := admittedOutcomeReceipt(rec.Raw, evidenceRoot, fg, fr, branch, receipt)
	if derr != nil {
		return derr
	}
	// adopt takes a rewritten record on, with the name its new bytes give it.
	adopt := func(raw []byte) error {
		if bytes.Equal(raw, rec.Raw) {
			return nil
		}
		drec, dperr := deskkit.ParseRecord(raw)
		if dperr != nil {
			return deskkit.Refused("refused: derived outcome record: " + dperr.Error())
		}
		dpath, dnerr := deskkit.RecordName(drec.Raw)
		if dnerr != nil {
			return deskkit.Refused("refused: cannot name the derived outcome record: " + dnerr.Error())
		}
		if gerr := deskkit.UnderOutcomeRecordsDir(dpath); gerr != nil {
			return deskkit.Refused("refused: derived outcome record target failed the path-prefix guard: " + gerr.Error())
		}
		if !sameBriefSlot(targetRepoPath, dpath) {
			return deskkit.Refused("refused: the derived outcome record moved from " + targetRepoPath + " to " + dpath)
		}
		if terr := tieOutcomeTarget(receipt, admittedBrief, admittedTS, drec, dpath); terr != nil {
			return terr
		}
		rec, targetRepoPath = drec, dpath
		ac.file = targetRepoPath
		commitContent = deskkit.CanonicalBytes(rec.Raw)
		if len(commitContent) > maxBytes {
			return deskkit.Refused(fmt.Sprintf("refused: outcome record exceeds %d bytes (%d)", maxBytes, len(commitContent)))
		}
		return nil
	}
	if err := adopt(derived); err != nil {
		return err
	}
	// The record about to land: a verify-fail / blocked record must by now be a complete
	// verify-wake-v1 receipt (derived above, or supplied), naming the FIRST failing field
	// otherwise; a record that now carries the schema also carries the join keys of one.
	var final deskkit.WakeReceipt
	if uerr := json.Unmarshal(rec.Raw, &final); uerr != nil {
		return deskkit.Refused("refused: invalid --outcome-record JSON: " + uerr.Error())
	}
	if final.IsFailedOrBlocked() || final.Schema == deskkit.SchemaWakeV1 {
		if cerr := checkCompleteRecord(final, join); cerr != nil {
			return cerr
		}
	}
	// Last, because everything above looks the references up. Whatever is judged below about the
	// run is judged on the clear record; what is staged, scanned and written is the hidden one.
	clear := rec.Raw
	hidden, err := deskkit.HideOutcomeReferences(clear, repoSlug, fg.RepoVisibility)
	if err != nil {
		return err
	}
	if err := adopt(hidden); err != nil {
		return err
	}
	ac.addRecheck(func() error {
		if again, err := deskkit.HideOutcomeReferences(clear, repoSlug, ac.freshForge.RepoVisibility); err != nil || !bytes.Equal(again, hidden) {
			return changedSincePrep("the repositories the outcome record may name", err)
		}
		return nil
	})

	remoteExists := false
	var remoteContent []byte
	cur, cerr := fg.ReadFile(fr, deskkit.ReadFileInput{File: targetRepoPath, Ref: branch})
	if cerr != nil {
		if !deskkit.IsForgeNotFound(cerr) {
			return cerr
		}
	} else {
		if kerr := plainFileRead(cur, fr, targetRepoPath, branch, "whether the outcome record is already recorded", true); kerr != nil {
			return kerr
		}
		remoteExists, remoteContent = cur.Exists, cur.Content
	}

	if remoteExists {
		if bytes.Equal(remoteContent, commitContent) {
			if flipVerified {
				landed, _, cleanup, err := pinLandedClosureTree(evidenceRoot, targetRepoPath, remoteContent, true, fg, fr, branch, receipt)
				if err != nil {
					return err
				}
				defer cleanup()
				if _, err := closureCheckFn(landed, rec.Brief, ac.options); err != nil {
					return err
				}
			}
			ac.successResult = deskkit.ResultNoop
			ac.detail = fmt.Sprintf("noop: %s already recorded on %s (sha %s)", targetRepoPath, branch, shortSHA(cur.SHA))
			fmt.Fprintln(stdout, ac.detail)
			return nil
		}
		return deskkit.Refused("refused: " + targetRepoPath + " already exists on " + branch +
			" with DIFFERENT bytes — verify-outcome records are immutable; a correction is a new record " +
			"(a fresh ts/digest), never an edit of an existing one")
	}
	// A refused Evidence append must not be followed by a receipt that makes
	// the next verifier pass hold unsupported results. Idempotent existing
	// records returned above; every NEW record needs this run's landed Evidence.
	var outcome deskkit.WakeReceipt
	if err := json.Unmarshal(clear, &outcome); err != nil {
		return deskkit.Refused("refused: invalid outcome record: " + err.Error())
	}
	landedRoot, landedHead, cleanup, err := landedClosureFn(evidenceRoot, targetRepoPath, nil, commitContent, false, fg, fr, branch, receipt)
	if err != nil {
		return err
	}
	defer cleanup()
	if perr := ac.refusePinnedDraft(landedHead); perr != nil {
		return perr
	}
	closureRef := branch
	if landedHead != "" {
		closureRef = landedHead
	}
	// Both bindings below read the named commit from evidenceRoot's object store.
	if err := outcomeEvidenceInRoot(evidenceRoot, receipt, fr, branch, outcome.SHA); err != nil {
		return err
	}
	// The Evidence binding, or under --outcome-only the check that this run's Evidence
	// append is exactly the one the verdict gate refuses (outcomeonly.go, #5759).
	if err := gateOutcomeEvidence(outcomeOnly, evidenceRoot, landedRoot, targetRepoPath, fg, fr, closureRef, receipt, outcome, commitContent, ac.options); err != nil {
		return err
	}
	if err := outcomeObservationBindingFn(evidenceRoot, fg, fr, closureRef, receipt, outcome); err != nil {
		return err
	}
	// Bound to a branch tip rather than a pinned landed commit, the Evidence and observation
	// bindings read a ref the write does not pin: they are re-checked in the write window.
	if landedHead == "" {
		ac.addRecheck(func() error {
			if err := gateOutcomeEvidence(outcomeOnly, evidenceRoot, landedRoot, targetRepoPath, ac.freshForge, fr, closureRef, receipt, outcome, commitContent, ac.options); err != nil {
				return changedSincePrep("the outcome record's Evidence binding", err)
			}
			if err := outcomeObservationBindingFn(evidenceRoot, ac.freshForge, fr, closureRef, receipt, outcome); err != nil {
				return changedSincePrep("the outcome record's observation binding", err)
			}
			return nil
		})
	}

	// A brand-new file: scan it whole (no base to diff against).
	if berr := evidenceOutboundCheck(repoSlug, targetRepoPath, commitContent, commitContent); berr != nil {
		return berr
	}

	// Public-repo write gate — see cmdEvidence's own call for the full rationale.
	fetcher := deskkit.ForgeRepoInfoFetcher{Forge: fg}
	if gerr := publicRepoGateFn(fetcher, owner, name); gerr != nil {
		return gerr
	}
	addVisibilityRecheck(ac, owner, name)

	bodyDig := deskkit.Sha256Hex(commitContent)
	ac.bodyDig = bodyDig

	lintRoot := evidenceRoot
	if lintRoot == "" {
		lintRoot = "."
	}

	writeInput := deskkit.WriteFileInput{
		File: targetRepoPath, Branch: branch, Content: commitContent, ExpectedHead: landedHead,
	}
	// The lint below can outlast the credential admission minted (#9484).
	if err := ac.renewCredential(); err != nil {
		return err
	}
	if flipVerified {
		paired, err := planOutcomeFlip(landedRoot, landedHead, branch, targetRepoPath, repoSlug, commitContent, fg, fr, receipt, outcome, ac.options)
		if err != nil {
			return err
		}
		writeInput = paired
	} else if err := checkOutcomeRecordClosure(lintRoot, landedRoot, targetRepoPath, commitContent, fg, fr, closureRef, ac.options); err != nil {
		return err
	}

	// Receipt validation (#882 Task step 3): a record carrying
	// wake_schema:verify-wake-v1 additionally refuses the three recurring defects reviewers
	// keep bouncing Evidence PRs for. A legacy-shape verified/verify-fail record (no
	// wake_schema) is not receipt-validated, as today.
	wr := outcome
	if wr.Schema == deskkit.SchemaWakeV1 {
		// It reads the forge after the lint above and before the write window (#9484).
		if err := ac.renewCredential(); err != nil {
			return err
		}
		if verr := receiptValidateFn(lintRoot, fg, fr, closureRef, repoSlug, wr); verr != nil {
			return verr
		}
	}

	// The on-behalf-of principal is resolved for dry-run as well as the write.
	resolveSuffix := func() (string, error) { return deskkit.OnBehalfOfCommitSuffix("", repoSlug) }
	commitSuffix, oerr := resolveSuffix()
	if oerr != nil {
		return oerr
	}
	ac.addRecheck(func() error {
		again, err := resolveSuffix()
		if err != nil || again != commitSuffix {
			return changedSincePrep("the on-behalf-of principal", err)
		}
		return nil
	})
	if dryRun {
		target, mode, action := targetRepoPath, "outcome record", "create"
		if outcomeOnly {
			mode = "outcome-only record"
		}
		if flipVerified {
			mode = "atomic verified flip and outcome record"
			target = writeInput.File + " and " + target
			action = "write"
		}
		ac.successResult = deskkit.ResultNoop
		ac.detail = fmt.Sprintf("dry-run: would %s %s on %s via conditional forge write for %s (%s, sha256 %s)", action, target, branch, repoSlug, mode, bodyDig)
		if _, err := fmt.Fprintf(stdout, "dry-run plan: conditional forge write to %s — %s %s on %s (%s for %s), "+
			"authenticated as the verifier App (%s); sha256 %s; no local `git commit` in this plan\n",
			repoSlug, action, target, ac.planBranch(branch, targetRepoPath, commitContent), mode, wr.Brief, deskkit.RoleAppLoginOrEmpty("verifier"), bodyDig); err != nil {
			return deskkit.Unverifiable("cannot report the outcome landing dry-run plan", err)
		}
		return nil
	}

	if werr := ac.enterWriteWindow(toolName, repoSlug, 0); werr != nil {
		return werr
	}

	// Never write the human-gated base: choose the side-branch lane first (#8550).
	if ac.draftRoute {
		return landOutcomeRecordAsChange(fg, fr, repoSlug, branch, targetRepoPath, commitContent, wr.Brief, ac)
	}

	writeInput.Message = "Evidence: verify-outcome record for " + wr.Brief + ac.attestationTrailer() + commitSuffix
	if flipVerified {
		writeInput.Message = "Evidence: verified transition and outcome for " + wr.Brief + ac.attestationTrailer() + commitSuffix
	}
	res, werr := landWrite(fg, fr, writeInput)
	if werr != nil {
		return werr
	}
	if flipVerified && (res == nil || !res.Changed) {
		return deskkit.Unverifiable("the verified transition and outcome commit was not confirmed; reconcile the target branch before retrying", nil)
	}

	if res.DefaultBranchNotWritable {
		if landedHead != "" {
			return deskkit.Unverifiable("pinned verified outcome cannot fall back to a different branch", nil)
		}
		return landOutcomeRecordAsChange(fg, fr, repoSlug, branch, targetRepoPath, commitContent, wr.Brief, ac)
	}

	if reportWriteNoop(res, targetRepoPath, ac) {
		return nil
	}

	if flipVerified {
		targetRepoPath = writeInput.File + " and " + targetRepoPath
	}
	attr, aerr := checkWriteAttribution(fg, fr, res)
	ac.detail = fmt.Sprintf("committed %s to %s on %s (sha %s) — %s", targetRepoPath, repoSlug, branch, string(res.CommitSHA), attr)
	if aerr != nil {
		return aerr
	}
	fmt.Fprintf(stdout, "committed %s to %s on %s (sha %s) — %s\n", targetRepoPath, repoSlug, branch, string(res.CommitSHA), attr)
	return nil
}

func checkOutcomeRecordClosure(lintRoot, landedRoot, targetRepoPath string, commitContent []byte, fg deskkit.Forge, fr deskkit.ForgeRepo, closureRef string, options childOptions) error {
	// The verified-outcome closure gates apply to this record exactly as they apply to an
	// added log line today: "before" is empty (a brand-new file), "after" is the record's own
	// canonical bytes. isVerifyOutcomesSidecar recognises this per-file path, so the gates
	// activate for a `verified` record precisely as they did for an appended log line.
	if err := outcomeGuardFn(lintRoot, landedRoot, targetRepoPath, nil, commitContent, fg, fr, closureRef, options); err != nil {
		return err
	}
	introduced, lerr := lintDiffFn(landedRoot, targetRepoPath, commitContent, options)
	if lerr != nil {
		return lerr
	}
	if len(introduced) > 0 {
		return deskkit.Refused(fmt.Sprintf(
			"refused: landing %s would introduce %d new statusgen PROBLEM(s) not present in %s before this change:\n%s",
			targetRepoPath, len(introduced), lintRoot, strings.Join(introduced, "\n")))
	}
	return gateVerifiedSidecarLanding(targetRepoPath, landedRoot, nil, commitContent, false, options)
}

// landOutcomeRecordAsChange mirrors landEvidenceAsChange for the per-file record shape: on a
// base that takes no direct write, the record lands on a new side branch and a draft change is
// opened from it.
func landOutcomeRecordAsChange(fg deskkit.Forge, fr deskkit.ForgeRepo, repoSlug, base, target string, content []byte, brief string, ac *auditCtx) error {
	commitSuffix, oerr := deskkit.OnBehalfOfCommitSuffix("", repoSlug)
	if oerr != nil {
		return oerr
	}
	return landAsDraft(fg, fr, repoSlug, deskkit.WriteFileInput{
		File:        target,
		Branch:      sideBranchFor(target, content),
		Content:     content,
		Message:     "Evidence: verify-outcome record for " + brief + ac.attestationTrailer() + commitSuffix,
		StartBranch: base,
	}, "Verify-outcome record for `"+brief+"`", "", ac)
}

// draftChangeLabel names a draft change in an audit detail: "draft change #N" when the forge
// returned a number, else its URL, else a plain statement that the forge returned no number.
func draftChangeLabel(pr *deskkit.PullRef) string {
	switch {
	case pr.Number > 0:
		return fmt.Sprintf("draft change #%d", pr.Number)
	case pr.URL != "":
		return "draft change " + pr.URL
	}
	return "a draft change the forge returned no number for"
}

// outcomeReceiptFn derives a non-pass record's verify-wake-v1 receipt; a seam so the behavioural
// suite (plain directories, no git history) can land records without one.
var outcomeReceiptFn = deriveOutcomeReceipt

// deriveOutcomeReceipt returns raw with its receipt (deskkit.BuildOutcomeRecord): the declared
// inputs are read from the LOCAL checkout at the admitted observation Source, and the brief's own
// revision from the brief as it lands on branch. A pass record passes through. A non-pass record
// that already carries a verify-wake-v1 receipt passes through unchanged only when that receipt
// is complete (deskkit.CheckSuppliedReceipt; validateReceipt then runs its three checks); an
// incomplete one is refused, naming the field, and never lands.
func deriveOutcomeReceipt(raw []byte, root string, fg deskkit.Forge, fr deskkit.ForgeRepo, branch, observedSource string) ([]byte, error) {
	var wr deskkit.WakeReceipt
	if err := json.Unmarshal(raw, &wr); err != nil {
		return nil, deskkit.Refused("refused: invalid --outcome-record JSON: " + err.Error())
	}
	if !wr.IsFailedOrBlocked() {
		return raw, nil
	}
	if wr.Schema == deskkit.SchemaWakeV1 {
		if err := deskkit.CheckSuppliedReceipt(wr); err != nil {
			return nil, err
		}
		return raw, nil
	}
	if root == "" {
		root = "."
	}
	stream, num, kerr := deskkit.SplitBriefKey(wr.Brief)
	if kerr != nil {
		return nil, deskkit.Refused("refused: brief key " + wr.Brief + " is invalid: " + kerr.Error())
	}
	briefPath, perr := localBriefPath(root, stream, num)
	if perr != nil {
		return nil, deskkit.Unverifiable("cannot resolve the brief file for "+wr.Brief+" under "+root, perr)
	}
	landed, rerr := fg.ReadFile(fr, deskkit.ReadFileInput{File: briefPath, Ref: branch})
	if rerr != nil {
		return nil, deskkit.Unverifiable("cannot read "+briefPath+" on "+branch+" to hash the receipt's brief revision", rerr)
	}
	if kerr := plainFileRead(landed, fr, briefPath, branch, "the receipt's brief revision", true); kerr != nil {
		return nil, kerr
	}
	if len(observedSource) != 40 {
		return nil, deskkit.Refused("refused: outcome receipt needs its admitted observation commit")
	}
	if _, err := hex.DecodeString(observedSource); err != nil {
		return nil, deskkit.Refused("refused: outcome observation revision is not a full commit SHA")
	}
	// The record SHA identifies landed Evidence. Deliverable hashes describe
	// the separately admitted observation, even when repairs landed in between.
	tree, terr := newGitOutcomeTree(root, observedSource)
	if terr != nil {
		return nil, terr
	}
	return deskkit.BuildOutcomeRecord(raw, deskkit.OutcomeReceiptInput{
		BriefPath: briefPath, LandedBrief: landed.Content, ToolVersion: deskkit.ReleaseTagOrDev(),
		Repo: fr.Slug(),
	}, tree)
}

// sameBriefSlot reports whether two record paths share their stream directory and brief number
// (the "<NN>-" prefix of the file name).
func sameBriefSlot(a, b string) bool {
	nn := func(p string) string { n, _, _ := strings.Cut(path.Base(p), "-"); return n }
	return path.Dir(a) == path.Dir(b) && nn(a) == nn(b)
}

// gitOutcomeTree is a deskkit.OutcomeTree over the local checkout at root, at one commit.
type gitOutcomeTree struct{ root, sha string }

func newGitOutcomeTree(root, sha string) (gitOutcomeTree, error) {
	sha = strings.TrimSpace(sha)
	if sha == "" || strings.HasPrefix(sha, "-") {
		return gitOutcomeTree{}, deskkit.Refused("refused: sha " + strconv.Quote(sha) + " is not a commit")
	}
	if err := outcomeGit(root, "cat-file", "-e", sha+"^{commit}").Run(); err != nil {
		return gitOutcomeTree{}, deskkit.Unverifiable("could-not-check: commit "+sha+" is not in the local checkout at "+root, err)
	}
	return gitOutcomeTree{root: root, sha: sha}, nil
}

func (g gitOutcomeTree) PathKind(rel string) (string, error) {
	fields, err := g.entry(rel)
	if err != nil || fields == nil {
		return "", err
	}
	return fields[1], nil
}

// PathMode is rel's git file mode (100644, 120000, 160000, ...), "" when absent.
func (g gitOutcomeTree) PathMode(rel string) (string, error) {
	fields, err := g.entry(rel)
	if err != nil || fields == nil {
		return "", err
	}
	return fields[0], nil
}

// entry is rel's ls-tree mode, type and object fields; nil when rel is absent.
func (g gitOutcomeTree) entry(rel string) ([]string, error) {
	// ls-tree distinguishes a successful absent lookup from a read failure.
	out, err := outcomeGit(g.root, "ls-tree", "-z", g.sha, "--", ":(literal)"+rel).Output()
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	fields := strings.Fields(strings.SplitN(string(out), "\t", 2)[0])
	if len(fields) != 3 {
		return nil, fmt.Errorf("unreadable input kind")
	}
	return fields, nil
}

func (g gitOutcomeTree) ReadFile(rel string) ([]byte, error) { return gitShowAt(g.root, g.sha, rel) }

func (g gitOutcomeTree) ListFiles(rel string) ([]string, error) {
	args := []string{"ls-tree", "-rz", "--name-only", g.sha}
	if rel != "." {
		args = append(args, "--", ":(literal)"+strings.TrimSuffix(rel, "/")+"/")
	}
	out, err := outcomeGit(g.root, args...).Output()
	if err != nil {
		return nil, err
	}
	var files []string
	for _, l := range strings.Split(string(out), "\x00") {
		if l != "" {
			files = append(files, l)
		}
	}
	return files, nil
}
