package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// GitLab has no review that blocks a merge, so an open thread, the merge hold, does it there. A request for changes
// arms the hold, an approval releases it for its head.

const holdOpened = "the PR carried no merge-hold thread, so one was opened; a new thread is unresolved, so the merge is held"

func (a *act) setHold(in forge.MergeHoldUpdate) error {
	return a.forge.SetMergeHold(a.target, a.number, in)
}

// arm opens the hold when there is none.
func (a *act) arm(hold *forge.MergeHold) error {
	if hold.State != forge.HoldAbsent {
		return a.setHold(forge.MergeHoldUpdate{Reason: "request-changes"})
	}
	_, err := a.forge.OpenMergeHold(a.target, a.number)
	return err
}

func (a *act) released(hold *forge.MergeHold) (elsewhere bool) {
	return hold.State == forge.HoldResolved && hold.Head != "" && hold.Head != a.head
}

// syncHold follows a correctness verdict that was just posted. It returns what to tell of it.
func (a *act) syncHold() (string, error) {
	hold, err := a.forge.ReadMergeHold(a.target, a.number)
	fail := func(cause error, format string, args ...any) (string, error) {
		return "", kit.Unverifiable(fmt.Sprintf(format, args...), cause)
	}
	switch {
	case errors.Is(err, forge.ErrHoldNotApplicable), err == nil && hold.State == forge.HoldNotApplicable:
		return "", nil
	case err != nil:
		return fail(err, "the %s verdict posted, but reading PR #%d's merge-hold to release/re-arm it failed: %v — "+
			"the verdict landed; the server-side gate may be out of step with it", a.shape.event, a.number, err)
	}
	if a.released(hold) {
		if err := a.setHold(forge.MergeHoldUpdate{Reason: "new head " + a.head}); err != nil {
			return fail(err, "the %s verdict posted, but re-arming PR #%d's merge-hold — resolved at %s, now at %s — "+
				"failed: %v — the verdict landed; the server-side gate is still resolved at the STALE head",
				a.shape.event, a.number, short(hold.Head), short(a.head), err)
		}
	}
	if a.shape.flag == "approve" {
		if err := a.setHold(forge.MergeHoldUpdate{Resolved: true, Head: a.head}); err != nil {
			return fail(err, "the approve verdict posted on PR #%d, but releasing its merge-hold at %s failed: %v — the "+
				"verdict landed; the server-side gate is still UP", a.number, short(a.head), err)
		}
		return "", nil
	}
	err = a.arm(hold)
	switch absent := hold.State == forge.HoldAbsent; {
	case err != nil && absent:
		return fail(err, "the request-changes verdict posted on PR #%d, which carries no merge-hold thread, but opening "+
			"one failed: %v — the verdict landed; the server-side gate is NOT armed", a.number, err)
	case err != nil:
		return fail(err, "the request-changes verdict posted on PR #%d, but re-arming its merge-hold failed: %v — the "+
			"verdict landed; the server-side gate may still read released", a.number, err)
	case absent:
		return holdOpened, nil
	}
	return "", nil
}

// supersededBy is the first later correctness verdict of the reviewer.
func supersededBy(later []forge.Review) (id int64, found bool) {
	for _, r := range later {
		if lane, err := laneOfVerdict(r.Body); byReviewer(r) && (r.State == "APPROVED" || r.State == "CHANGES_REQUESTED") &&
			(err != nil || lane != securityLn) {
			return r.ID, true
		}
	}
	return 0, false
}

// holdForRecorded follows a correctness verdict that an earlier run posted. It may arm the hold but never releases one.
func (a *act) holdForRecorded(later []forge.Review, found string, gates func() outcome) outcome {
	hold, err := a.forge.ReadMergeHold(a.target, a.number)
	if errors.Is(err, forge.ErrHoldNotApplicable) {
		return noop(found)
	}
	recorded := fmt.Sprintf("the %s verdict is already recorded on PR #%d at %s and was not posted again", a.shape.flag, a.number, short(a.head))
	if err != nil {
		return unsure(err, "%s, but the PR's merge-hold could not be read: %v — whether the server-side gate agrees with "+
			"the recorded verdict is unknown. Run the command again.", recorded, err)
	}
	rejects := a.shape.flag == "request-changes"
	laterID, superseded := supersededBy(later)
	switch hold.State {
	case forge.HoldNotApplicable:
		return noop(found)
	case forge.HoldUnresolved, forge.HoldResolved:
	case forge.HoldAbsent:
		if !rejects {
			return unsure(nil, "%s, but the PR has no merge-hold thread, so "+
				"there is no server-side gate to bring into step with it. An approve does not open one; a "+
				"request-changes, or the command that opens a change, does.", recorded)
		}
		if superseded {
			return unsure(nil, "%s, but the PR has no merge-hold thread and a later verdict by %s (review id %d) follows "+
				"this one, so this run did not open one.", recorded, reviewerName(), laterID)
		}
		if out := gates(); out.err != nil {
			return out
		}
		if a.dry {
			return rehearsed(recorded + "; the PR has no merge-hold thread and a real run would open one — stopped before any write")
		}
		if err := a.arm(hold); err != nil {
			return unsureAfter(err, "%s, but the PR has no merge-hold thread and opening one failed: %v — the server-side gate "+
				"is NOT armed. Run the command again.", recorded, err)
		}
		return done(found + "; the verdict was not posted again; " + holdOpened)
	default:
		return unsure(nil, "%s, but the PR's merge-hold reports an unrecognised state %q.", recorded, hold.State)
	}
	stale := a.released(hold)
	var reasons []string
	if stale {
		reasons = append(reasons, "new head "+a.head)
	}
	if rejects && !superseded {
		reasons = append(reasons, "request-changes")
	}
	if len(reasons) > 0 {
		if out := gates(); out.err != nil {
			return out
		}
		if a.dry {
			return rehearsed(recorded + "; a real run would re-arm the PR's merge-hold — stopped before any write")
		}
	}
	for _, reason := range reasons {
		if err := a.setHold(forge.MergeHoldUpdate{Reason: reason}); err != nil {
			return unsureAfter(err, "%s, but re-arming the PR's merge-hold (%s) failed: %v — the server-side gate may still "+
				"read released. Run the command again.", recorded, reason, err)
		}
	}
	rearmed := "merge-hold re-armed (" + strings.Join(reasons, "; ") + ")"
	switch {
	case !rejects:
		return a.releasedForApproval(hold, stale, found, recorded, rearmed)
	case len(reasons) > 0:
		return done(found + "; the verdict was not posted again; " + rearmed)
	case hold.State == forge.HoldUnresolved:
		return noop(fmt.Sprintf("%s; merge-hold is armed, as a request-changes requires (no hold write was sent: review id %d "+
			"by %s follows this verdict)", found, laterID, reviewerName()))
	}
	return unsure(nil, "%s, but the PR's merge-hold reads released and a later verdict by %s (review id %d) follows "+
		"this one, so this run cannot tell which of the two the hold should follow and did not "+
		"change it. If the request-changes is the verdict that stands, post it again with a body "+
		"that says so: a body that differs is posted as a new review, and its hold step re-arms.", recorded, reviewerName(), laterID)
}

func (a *act) releasedForApproval(hold *forge.MergeHold, stale bool, found, recorded, rearmed string) outcome {
	login, bound := kit.RoleAppLogin(reviewer)
	state, end := "", unsure
	switch {
	case stale:
		state, end = fmt.Sprintf("its merge-hold stood resolved at %s, not at this head — %s", short(hold.Head), rearmed), unsureAfter
	case hold.State == forge.HoldUnresolved:
		state = "its merge-hold is still up"
	case hold.Head == "":
		state = "its merge-hold is resolved but names no head, so it was not released by an approve at this head"
	case !bound || !forge.SameActor(hold.ResolvedBy, login):
		state = fmt.Sprintf("its merge-hold was resolved by %q, not by the reviewer identity", hold.ResolvedBy)
	default:
		return noop(found + "; merge-hold reads released at this head by " + login)
	}
	return end(nil, "%s, but %s. A run that finds its verdict already recorded does not release a "+
		"hold; only a run that posts an approve does. To release it, post the approve again with a body "+
		"that says the release is being retried: a body that differs is posted as a new review, and its "+
		"hold step releases.", recorded, state)
}
