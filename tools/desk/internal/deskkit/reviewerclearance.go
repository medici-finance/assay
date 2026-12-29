package deskkit

import (
	"fmt"
	"strings"
	"time"
)

// reviewerclearance.go is the only way in which changes requested at a head stop to count without a new
// commit. deskflip and the driver's list both decide by it.

// ClearedAtHead is the cleared callback of ReduceCodeVerdict with the three exemptions. It answers nil
// for a review of the reviewer at head that is cleared. runsAtHead is asked only for the check-only one.
func ClearedAtHead(reviews []Review, reviewer Account, head string, live LiveBody, runsAtHead func() ([]CheckRun, error)) func(i int) error {
	return func(i int) error {
		r := reviews[i]
		switch {
		// The security lane's fail is routed BEFORE either correctness exemption: those are cleared by
		// correctness APPROVEs, and a correctness approval never clears a security fail (#5092).
		case HasSecurityReviewFail(r.Body):
			return securityBodyCRCleared(reviewer, r, reviews[i+1:], reviews, head, live)
		case BodyEditDeclared(r.Body):
			return bodyEditCRCleared(reviewer, r, reviews, head, live)
		}
		return checkOnlyCRCleared(reviewer, r, reviews, head, runsAtHead)
	}
}

// LiveBody is the PR body as read at the reviewer-approved gate, plus a reader for the
// forge's own record of when that body was last edited. The body-edit exemption needs both:
// the body to verify the reviewer's re-read digest against, and the edit time to establish
// that the body was edited after the CR at all. A nil EditedAt reads as "no edit reported",
// which refuses the class.
type LiveBody struct {
	Body     string
	EditedAt func() (string, error)
}

// standingCRRefusal is rule 2's refusal, in the wording it has always had. It is a function
// rather than an inline literal because the exemption path below has to be able to emit it
// UNCHANGED for the common case and APPENDED-TO for a claim that was made and failed, and
// two copies of the sentence would drift.
func standingCRRefusal(reviewer Account, head, why string) error {
	msg := fmt.Sprintf(
		"condition reviewer-approved: a CHANGES_REQUESTED from %s stands at the current head %s. An APPROVED at an "+
			"unchanged head cannot be a re-verification — there is nothing new to verify. Only a new "+
			"commit clears this, or a human clearing the standing rejection directly on the PR.",
		reviewer.Login, shortSHA(head))
	if why != "" {
		msg += " " + why
	}
	return Refused(msg)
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
func checkOnlyCRCleared(reviewer Account, cr Review, reviews []Review, head string,
	runsAtHead func() ([]CheckRun, error)) error {
	// (a) No declaration, no exemption — and no diagnosis either. This is the ordinary CR
	// with real findings, so the refusal is rule 2's, verbatim and unadorned.
	check := BlockedOnCheckName(cr.Body)
	if check == "" {
		return standingCRRefusal(reviewer, head, "")
	}
	// From here the reviewer HAS claimed the exemption, so every refusal says which
	// condition the claim failed on. A claim that fails silently is a claim the reviewer
	// will make again the same way.
	crAt, err := time.Parse(time.RFC3339, strings.TrimSpace(cr.SubmittedAt))
	if err != nil {
		return standingCRRefusal(reviewer, head, fmt.Sprintf(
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
		if !reviewBy(r, reviewer) || r.CommitID != head {
			continue
		}
		if r.State != "APPROVED" || hasSecurityVerdictMarker(r.Body) {
			continue
		}
		at, perr := time.Parse(time.RFC3339, strings.TrimSpace(r.SubmittedAt))
		if perr != nil || !at.After(crAt) {
			continue
		}
		if id := ClearedCheckRunID(r.Body); id != "" {
			cited[id] = true
		}
	}
	if len(cited) == 0 {
		return standingCRRefusal(reviewer, head, fmt.Sprintf(
			"The CR declares `Blocked-On-Check: %s`, but no APPROVED from %s at this head, submitted after "+
				"the CR, cites a `Cleared-Check-Run: <id>`. The exemption requires the re-approve to name the "+
				"specific run that turned green; a re-approve that names none is the unchanged-head "+
				"re-approval rule 2 refuses.", check, reviewer.Login))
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
			return standingCRRefusal(reviewer, head, fmt.Sprintf(
				"The CR declares `Blocked-On-Check: %s` but the cited run %s is %q — a run other than the one "+
					"the CR named clears nothing about the CR's stated blocker.", check, run.ID, run.Name))
		}
		if !strings.EqualFold(strings.TrimSpace(run.Status), "COMPLETED") || !ConclusionGreen(run.Conclusion) {
			return standingCRRefusal(reviewer, head, fmt.Sprintf(
				"The cited run %s (%s) is status=%q conclusion=%q — the exemption turns on the check having "+
					"turned GREEN, and a run that has not completed green has not. Green here is the SAME set "+
					"the checks-green condition uses (success/neutral/skipped), so a check a human's skip label "+
					"turned green counts, and the two conditions cannot disagree about one run.",
				run.ID, run.Name, run.Status, run.Conclusion))
		}
		doneAt, perr := time.Parse(time.RFC3339, strings.TrimSpace(run.CompletedAt))
		if perr != nil {
			return standingCRRefusal(reviewer, head, fmt.Sprintf(
				"The cited run %s (%s) reports completion time %q, which is not readable as RFC3339 — whether "+
					"it went green after the CR cannot be established, and could-not-check is never cleared.",
				run.ID, run.Name, run.CompletedAt))
		}
		if !doneAt.After(crAt) {
			return standingCRRefusal(reviewer, head, fmt.Sprintf(
				"The cited run %s (%s) completed at %s, which is NOT after the CR at %s — the reviewer already "+
					"had that result in front of them when they blocked, so citing it re-verifies nothing.",
				run.ID, run.Name, run.CompletedAt, cr.SubmittedAt))
		}
		return nil // exempt: (a) declared, (b) cited + later + green, (c) at head, (d) the named check
	}
	return standingCRRefusal(reviewer, head, fmt.Sprintf(
		"The CR declares `Blocked-On-Check: %s` and an APPROVED cites a cleared run, but no run with that id "+
			"is in the check rollup at %s. A run the head does not carry is not evidence about this head.",
		check, shortSHA(head)))
}

// bodyEditCRCleared decides rule 2's SECOND exemption for a single standing
// CHANGES_REQUESTED at head that declares `Blocked-On-Body:` — the documented body-edit
// re-verification class. The decision itself is EvaluateBodyEditReverification, shared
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
func bodyEditCRCleared(reviewer Account, cr Review, reviews []Review, head string, live LiveBody) error {
	var approves []BodyEditApprove
	for _, r := range reviews {
		if !reviewBy(r, reviewer) || r.CommitID != head {
			continue
		}
		if r.State != "APPROVED" || hasSecurityVerdictMarker(r.Body) {
			continue
		}
		approves = append(approves, BodyEditApprove{Body: r.Body, SubmittedAt: r.SubmittedAt})
	}
	editedAt := ""
	if live.EditedAt != nil {
		var err error
		if editedAt, err = live.EditedAt(); err != nil {
			return Unverifiable(fmt.Sprintf(
				"condition reviewer-approved: a standing CHANGES_REQUESTED at %s declares the body-edit re-verification class, "+
					"but the PR body's last-edited time could not be read (%s) — whether the body was edited "+
					"after the CR is then could-not-check, and could-not-check never clears a rejection.",
				shortSHA(head), firstLineOf(err.Error())), err)
		}
	}
	dec := EvaluateBodyEditReverification(BodyEditInput{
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
	return standingCRRefusal(reviewer, head, "The CR declares the body-edit re-verification class, but "+
		dec.Reason+".")
}

// securityBodyCRCleared decides rule 2's THIRD exemption for a standing CHANGES_REQUESTED at
// head that carries `Security-Review: fail` (#5092). The decision is
// EvaluateSecurityBodyClearance, shared with deskboard; this function supplies what it
// cannot get for itself — the reviewer's security-marked reviews after the fail, the live
// body, and the forge's record of the body's last edit — and holds the lane line:
//
//   - an UNMARKED fail refuses with rule 2's refusal verbatim, exactly as before;
//   - a fail declaring `Blocked-On-Check:` / `External-Prereq-Only:` refuses: those classes
//     are cleared by correctness APPROVEs, and a correctness approval never clears a security
//     fail;
//   - each later review is handed over WITH its review state, so the shared decision admits a
//     pass only in a state SecurityPassStateStands allows (the same two states
//     `deskpost ready`'s own list holds): a DISMISSED or PENDING pass clears nothing;
//   - a fail or a pass whose body also carries a correctness verdict line refuses in the
//     shared decision. Rule 1 drops every security-marked body, so clearing such a CR here
//     would drop its correctness half unread;
//   - a marked fail clears only when the shared decision clears it AND the security lane's
//     standing verdict at head (ReduceSecurityVerdict, the reduction checkSecurityVerdict
//     reads) is a pass. The head binding comes from rule 2's head filter and the shared
//     decision, and after a head move from condition security-verdict itself; this second
//     check is a second layer that errs safe. When the decision clears, the reduction's last
//     verdict is already that pass, so on unmutated code it does not fire.
//
// later is reviews after cr in the forge's ascending order; reviews is the whole list.
func securityBodyCRCleared(reviewer Account, cr Review, later, reviews []Review, head string, live LiveBody) error {
	if !BodyEditDeclared(cr.Body) {
		if BlockedOnCheckName(cr.Body) != "" || ExternalPrereqOnlyDeclared(cr.Body) {
			return standingCRRefusal(reviewer, head, "The CR is a `Security-Review: fail`; the "+
				"check-only and external-prerequisite classes are cleared by a correctness APPROVE, which never "+
				"clears a security fail.")
		}
		return standingCRRefusal(reviewer, head, "")
	}
	var after []SecurityVerdictReview
	for _, r := range later {
		if !reviewBy(r, reviewer) || !hasSecurityVerdictMarker(r.Body) {
			continue
		}
		after = append(after, SecurityVerdictReview{Body: r.Body, CommitID: r.CommitID, State: r.State,
			SubmittedAt: r.SubmittedAt})
	}
	editedAt := ""
	if live.EditedAt != nil {
		var err error
		if editedAt, err = live.EditedAt(); err != nil {
			return Unverifiable(fmt.Sprintf(
				"condition reviewer-approved: a standing `Security-Review: fail` at %s declares `Blocked-On-Body:`, but the PR "+
					"body's last-edited time could not be read (%s) — whether the body was edited after the fail "+
					"is then could-not-check, and could-not-check never clears a rejection.",
				shortSHA(head), firstLineOf(err.Error())), err)
		}
	}
	dec := EvaluateSecurityBodyClearance(SecurityBodyInput{
		FailBody:        cr.Body,
		FailSubmittedAt: cr.SubmittedAt,
		Head:            head,
		Later:           after,
		LiveBody:        live.Body,
		BodyEditedAt:    editedAt,
	})
	if !dec.Cleared {
		return standingCRRefusal(reviewer, head, "The CR is a `Security-Review: fail` declaring "+
			"`Blocked-On-Body:`, but "+dec.Reason+".")
	}
	if ReduceSecurityVerdict(reviews, reviewer, head).Verdict != SecurityPass {
		return standingCRRefusal(reviewer, head, "The CR is a marked `Security-Review: fail` whose "+
			"clearance holds, but the security lane's standing verdict at head is not a pass.")
	}
	return nil
}
