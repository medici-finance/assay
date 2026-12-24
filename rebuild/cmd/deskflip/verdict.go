package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func hasSecurityMark(r forge.Review) bool {
	return forge.SecurityPassed(r.Body) || forge.SecurityFailed(r.Body)
}

func isDecisive(r forge.Review) bool { return r.State == "APPROVED" || r.State == "CHANGES_REQUESTED" }

func (g *gate) readReviews() (err error) {
	if g.reviews, err = g.forge.ReviewsAtHead(g.target, g.number); err != nil {
		return unknown(approved, err, "cannot read PR #%d's reviews (%s) — an unreadable review list is could-not-check, "+
			"and could-not-check is never an approval.", g.number, firstLine(err.Error()))
	}
	return nil
}

func (g *gate) byReviewer(r forge.Review) bool { return forge.SameActor(r.Author.Login, g.reviewer) }

func (g *gate) grantsAtHead(r forge.Review) bool {
	return r.CommitID == g.head && g.byReviewer(r) && !forge.SecurityFailed(r.Body) && (r.State == "APPROVED" || forge.SecurityPassed(r.Body))
}

// dropMoved fills grantable: a forge may move an old approval onto a new head, and such a one is older than the head.
func (g *gate) dropMoved() error {
	g.grantable = g.reviews
	if !slices.ContainsFunc(g.reviews, g.grantsAtHead) {
		return nil
	}
	at, err := g.headTime()
	if err != nil {
		condition := approved
		if g.held {
			condition = security
		}
		return unknown(condition, err, "%s has a grant (APPROVED or Security-Review pass) pinned at head %s, but the head "+
			"commit's committer date could not be read (%s) — whether that review was submitted AFTER the "+
			"head commit existed cannot be established, and a forge can re-anchor an older review onto a "+
			"newer head (#3093). could-not-check is never an approval.", g.reviewer, short(g.head), firstLine(err.Error()))
	}
	g.grantable = slices.DeleteFunc(slices.Clone(g.reviews), func(r forge.Review) bool {
		moved := g.grantsAtHead(r) && change.Predates(r, at)
		if moved {
			fmt.Fprintf(os.Stderr, "deskflip: NOTE: ignoring %s's %s review reported at head %s — it was "+
				"submitted %s, BEFORE the head commit's committer date %s, so the forge re-anchored it from an "+
				"older head and it verifies nothing at this one (#3093).\n",
				g.reviewer, r.State, short(g.head), r.SubmittedAt, at.UTC().Format(time.RFC3339))
		}
		return moved
	})
	return nil
}

func (g *gate) checkApproval() error {
	hold, err := g.forge.ReadMergeHold(g.target, g.number)
	if err != nil {
		return unknown(approved, err, "PR #%d's merge-hold could not be read: %v", g.number, err)
	}
	if g.held = hold.State != forge.HoldNotApplicable; g.held {
		if err := g.checkReleased(hold); err != nil {
			return err
		}
		g.say("%s OK: merge-hold resolved by %s at %s", approved, g.reviewer, short(g.head))
	}
	if err := g.readReviews(); err != nil {
		return err
	}
	if err := g.dropMoved(); err != nil || g.held {
		return err
	}
	if err := g.checkReviews(g.pr.Body); err != nil {
		return err
	}
	g.say("%s OK: %s APPROVED at %s", approved, g.reviewer, short(g.head))
	return nil
}

// approval checks the hold or the reviews once more, with the description as it now is.
func (g *gate) approval(body, reading string) error {
	if !g.held {
		return g.checkReviews(body)
	}
	hold, err := g.forge.ReadMergeHold(g.target, g.number)
	if err != nil {
		return unknown(approved, err, "PR #%d's merge-hold could not be %s: %v", g.number, reading, err)
	}
	return g.checkReleased(hold)
}

func (g *gate) checkReleased(hold *forge.MergeHold) error {
	marker := fmt.Sprintf("PR #%d's merge-hold marker thread ", g.number)
	switch {
	case hold.State == forge.HoldAbsent:
		return refuse(approved, "PR #%d carries no merge-hold marker thread — the server-side merge gate has "+
			"nothing to release. Every desk verb that opens a change (`deskpr create`, and `deskevidence`'s "+
			"draft lane) opens one when the change is created; if this change predates "+
			"that, open one by hand or re-create the change.", g.number)
	case hold.State == forge.HoldUnresolved:
		return refuse(approved, marker+"is still unresolved — no reviewer has approved at the current head %s.", short(g.head))
	case hold.State != forge.HoldResolved:
		return unknown(approved, nil, marker+"reports an unrecognised state %q", hold.State)
	case !forge.SameActor(hold.ResolvedBy, g.reviewer):
		return refuse(approved, marker+"was resolved by %s, not the reviewer %s — a hand-resolved thread is not a reviewer verdict.", hold.ResolvedBy, g.reviewer)
	case hold.Head == g.head:
		return nil
	}
	err := g.forge.SetMergeHold(g.target, g.number, forge.MergeHoldUpdate{Reason: "new head " + g.head})
	failed := ""
	if err != nil {
		failed = fmt.Sprintf(" (re-arm also failed: %v — the server-side gate may still read resolved)", err)
	}
	return refuse(approved, marker+"was resolved at %s, but the current head is "+
		"%s — the code advanced past the reviewed commit. Re-armed the marker thread so the "+
		"server-side gate is back up; re-review at %[2]s.%s", short(hold.Head), short(g.head), failed)
}

// stands refuses for a rejection at the head that nothing cleared.
func (g *gate) stands(why string) error {
	if why != "" {
		why = " " + why
	}
	return refuse(approved, "a CHANGES_REQUESTED from %s stands at the current head %s. An APPROVED at an "+
		"unchanged head cannot be a re-verification — there is nothing new to verify. Only a new "+
		"commit clears this, or a human clearing the standing rejection directly on the PR.%s", g.reviewer, short(g.head), why)
}

// checkReviews wants the reviewer's last correctness verdict to approve the head, and every rejection there cleared.
func (g *gate) checkReviews(body string) error {
	for i, r := range g.grantable {
		if !g.byReviewer(r) || r.CommitID != g.head || r.State != "CHANGES_REQUESTED" {
			continue
		}
		var err error
		switch {
		case forge.SecurityFailed(r.Body):
			err = g.securityCleared(r, g.grantable[i+1:], body)
		case change.BlockedOnBody(r.Body):
			err = g.bodyCleared(r, body)
		default:
			err = g.checkCleared(r)
		}
		if err != nil {
			return err
		}
	}
	var last *forge.Review
	for i, r := range g.grantable {
		if !hasSecurityMark(r) && g.byReviewer(r) && isDecisive(r) {
			last = &g.grantable[i]
		}
	}
	switch {
	case last == nil:
		return refuse(approved, "%s has posted no APPROVED/CHANGES_REQUESTED correctness verdict on PR #%d. A "+
			"security verdict alone does not satisfy the correctness gate.", g.reviewer, g.number)
	case last.CommitID != g.head:
		at := "an unknown commit"
		if last.CommitID != "" {
			at = short(last.CommitID)
		}
		return refuse(approved, "%s's latest correctness verdict on PR #%d is pinned at %s, but the PR's current "+
			"head is %s — the PR advanced past the reviewed code. A verdict that is not at this code is "+
			"stale; re-review at %[4]s.", g.reviewer, g.number, at, short(g.head))
	case last.State != "APPROVED":
		return refuse(approved, "the latest correctness verdict from %s at %s is CHANGES_REQUESTED — blocked.", g.reviewer, short(g.head))
	}
	return nil
}

// approvals are the reviewer's correctness approvals of the head.
func (g *gate) approvals() []forge.Review {
	return slices.DeleteFunc(slices.Clone(g.grantable), func(r forge.Review) bool {
		return !g.byReviewer(r) || r.CommitID != g.head || r.State != "APPROVED" || hasSecurityMark(r)
	})
}

// checkCleared clears a rejection that waited for one named check only: a later approval must cite the run that
// turned green after it.
func (g *gate) checkCleared(cr forge.Review) error {
	check := change.BlockedOnCheck(cr.Body)
	if check == "" {
		return g.stands("")
	}
	parse := func(s string) (time.Time, error) { return time.Parse(time.RFC3339, strings.TrimSpace(s)) }
	declares := "The CR declares `Blocked-On-Check: " + check + "`"
	at, err := parse(cr.SubmittedAt)
	if err != nil {
		return g.stands(fmt.Sprintf(declares+", but its own submission time %q is not readable as "+
			"RFC3339 — the exemption turns on the check having gone green AFTER the CR, and an "+
			"unreadable CR timestamp makes that unanswerable.", cr.SubmittedAt))
	}
	cited := map[string]bool{}
	for _, r := range g.approvals() {
		if t, err := parse(r.SubmittedAt); err == nil && t.After(at) {
			cited[change.ClearedCheckRun(r.Body)] = true
		}
	}
	delete(cited, "")
	if len(cited) == 0 {
		return g.stands(declares + ", but no APPROVED from " + g.reviewer + " at this head, submitted after " +
			"the CR, cites a `Cleared-Check-Run: <id>`. The exemption requires the re-approve to name the " +
			"specific run that turned green; a re-approve that names none is the unchanged-head " +
			"re-approval rule 2 refuses.")
	}
	all, err := g.checksAtHead()
	if err != nil {
		return unknown(approved, err, "a standing CHANGES_REQUESTED at %s claims the check-only exemption, but the "+
			"check rollup at that head could not be read (%s) — the claim rests on a run having gone "+
			"green, and a rollup that could not be read establishes no such thing.", short(g.head), firstLine(err.Error()))
	}
	if all.CheckRunsTotalCount > len(all.CheckRuns) {
		return unknown(approved, nil, "read %d/%d check runs at %s — the forge asserts more than it served, so the "+
			"cited run may simply be in the part that was not read. A short rollup cannot clear a "+
			"standing rejection.", len(all.CheckRuns), all.CheckRunsTotalCount, short(g.head))
	}
	i := slices.IndexFunc(all.CheckRuns, func(r forge.CheckRun) bool { return cited[r.ID] })
	if i < 0 {
		return g.stands(declares + " and an APPROVED cites a cleared run, but no run with that id " +
			"is in the check rollup at " + short(g.head) + ". A run the head does not carry is not evidence about this head.")
	}
	run := all.CheckRuns[i]
	done, err := parse(run.CompletedAt)
	switch {
	case !strings.EqualFold(run.Name, check):
		return g.stands(fmt.Sprintf(declares+" but the cited run %s is %q — a run other than the one "+
			"the CR named clears nothing about the CR's stated blocker.", run.ID, run.Name))
	case !strings.EqualFold(strings.TrimSpace(run.Status), "completed") || !change.GreenConclusion(run.Conclusion):
		return g.stands(fmt.Sprintf("The cited run %s (%s) is status=%q conclusion=%q — the exemption turns on the check having "+
			"turned GREEN, and a run that has not completed green has not. Green here is the SAME set "+
			"the checks-green condition uses (success/neutral/skipped), so a check a human's skip label "+
			"turned green counts, and the two conditions cannot disagree about one run.", run.ID, run.Name, run.Status, run.Conclusion))
	case err != nil:
		return g.stands(fmt.Sprintf("The cited run %s (%s) reports completion time %q, which is not readable as RFC3339 — whether "+
			"it went green after the CR cannot be established, and could-not-check is never cleared.", run.ID, run.Name, run.CompletedAt))
	case !done.After(at):
		return g.stands(fmt.Sprintf("The cited run %s (%s) completed at %s, which is NOT after the CR at %s — the reviewer already "+
			"had that result in front of them when they blocked, so citing it re-verifies nothing.", run.ID, run.Name, run.CompletedAt, cr.SubmittedAt))
	}
	return nil
}

func (g *gate) bodyCleared(cr forge.Review, body string) error {
	edited, err := g.bodyEditedAt()
	if err != nil {
		return unknown(approved, err, "a standing CHANGES_REQUESTED at %s declares the body-edit re-verification class, "+
			"but the PR body's last-edited time could not be read (%s) — whether the body was edited "+
			"after the CR is then could-not-check, and could-not-check never clears a rejection.", short(g.head), firstLine(err.Error()))
	}
	if why := change.BodyBlockStands(cr, g.approvals(), g.head, change.Description{Text: body, EditedAt: edited}); why != "" {
		return g.stands("The CR declares the body-edit re-verification class, but " + why + ".")
	}
	return nil
}

func (g *gate) securityCleared(cr forge.Review, later []forge.Review, body string) error {
	if !change.BlockedOnBody(cr.Body) {
		if change.BlockedOnCheck(cr.Body) != "" || change.PrereqOnly(cr.Body) {
			return g.stands("The CR is a `Security-Review: fail`; the " +
				"check-only and external-prerequisite classes are cleared by a correctness APPROVE, which never " +
				"clears a security fail.")
		}
		return g.stands("")
	}
	edited, err := g.bodyEditedAt()
	if err != nil {
		return unknown(approved, err, "a standing `Security-Review: fail` at %s declares `Blocked-On-Body:`, but the PR "+
			"body's last-edited time could not be read (%s) — whether the body was edited after the fail "+
			"is then could-not-check, and could-not-check never clears a rejection.", short(g.head), firstLine(err.Error()))
	}
	later = slices.DeleteFunc(slices.Clone(later), func(r forge.Review) bool { return !g.byReviewer(r) || !hasSecurityMark(r) })
	if why := change.SecurityBlockStands(cr, later, g.head, change.Description{Text: body, EditedAt: edited}); why != "" {
		return g.stands("The CR is a `Security-Review: fail` declaring `Blocked-On-Body:`, but " + why + ".")
	}
	if standing, _ := g.securityVerdict(); standing != securityPass {
		return g.stands("The CR is a marked `Security-Review: fail` whose clearance holds, but the security lane's standing verdict at head is not a pass.")
	}
	return nil
}

type verdict int

const (
	noVerdict verdict = iota
	securityPass
	securityFail
)

// securityVerdict is the reviewer's standing one: a fail stands at any head, a pass only at this one. lastAt is the
// commit of the last marked review, whatever it says.
func (g *gate) securityVerdict() (v verdict, lastAt *string) {
	for i, r := range g.grantable {
		if !g.byReviewer(r) || !hasSecurityMark(r) {
			continue
		}
		lastAt = &g.grantable[i].CommitID
		if forge.SecurityFailed(r.Body) {
			v = securityFail
		} else if r.CommitID == g.head {
			v = securityPass
		}
	}
	return v, lastAt
}

func (g *gate) checkSecurity() error {
	standing, lastAt := g.securityVerdict()
	if standing == securityFail {
		return refuse(security, "an App review carries a standing `Security-Review: fail` — the security verdict is "+
			"RETRACTED. This blocks the flip whether or not the PR is risk-classed, and a content-preserving "+
			"head move (a resync) does NOT clear it; clear it only with a later `Security-Review: pass` at the "+
			"current head %s.", short(g.head))
	}
	why, err := g.risk()
	if err != nil || why == "" || standing == securityPass {
		return err
	}
	detail := "no App review at head " + short(g.head) + " carries a `Security-Review: pass` line"
	if lastAt != nil && *lastAt != g.head {
		detail = fmt.Sprintf("the last `Security-Review` verdict from %s is pinned at %s, which is behind the PR's "+
			"current head %s — the PR advanced past the reviewed code and nobody re-ran the security lane there", g.reviewer, short(*lastAt), short(g.head))
	}
	return refuse(security, "this is a RISK-CLASSED PR (%s) and %s. Absence is never a pass — run the security "+
		"review at the current head %s before the flip.", why, detail, short(g.head))
}

// risk says why the pull request needs a security review, or "".
func (g *gate) risk() (string, error) {
	if kit.VisibilityRiskClassed(g.repo) {
		return "repo visibility", nil
	}
	if slices.ContainsFunc(g.pr.Labels, func(l string) bool { return strings.EqualFold(strings.TrimSpace(l), "surface:core") }) {
		return "carries the surface:core security-surface label", nil
	}
	if why := change.BriefRisk(g.repo, g.pr.Body); why != "" {
		return why, nil
	}
	if change.TrailerAbsentAppAnomaly(g.pr.Author.Login, g.pr.Body) {
		return "trailer absent on App-authored PR", nil
	}
	if g.pr.ChangedFiles > 0 && len(g.files) < g.pr.ChangedFiles {
		return "", unknown(security, nil, "read %d changed files but the forge reports %d for PR #%d — the diff could not "+
			"be read in full, so the risk-class determination is unverifiable.", len(g.files), g.pr.ChangedFiles, g.number)
	}
	if why := change.AuthorsRisk(g.pr.Body, g.files); why != "" {
		return why, nil
	}
	var paths []string
	for _, f := range g.files {
		paths = append(paths, f.Filename)
	}
	why := change.PathRisk(g.repo, paths)
	if why != "" {
		why = change.PathRisk(g.repo, paths) // the operator's classifier is asked once for the class and once for the reason
		if why == "" {
			why = "not risk-classed"
		}
	}
	return why, nil
}
