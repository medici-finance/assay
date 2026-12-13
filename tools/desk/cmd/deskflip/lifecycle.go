package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/workref/trailers"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// lifecycleProducerApp is the only App whose lifecycle-preflight check run this condition
// accepts: the staged workflow runs as a GitHub Actions job, and a check run records the
// App that created it. A commit status records no producer App at all, so a status with
// this context is never evidence (#4139 review S1).
const lifecycleProducerApp = "github-actions"

// lifecycleWorkflowFile is the workflow that produces the verdict, and lifecycleRunTitle the
// run-name it sets from the triggering event's PR number. Together with the pull_request
// event and the head SHA they bind a check run to the change it judged (#4139 review S6):
// statusgen judges the body of the PR the event names, and the run title records which.
const lifecycleWorkflowFile = ".github/workflows/lifecycle-preflight.yml"

func lifecycleRunTitle(pr int) string { return "lifecycle-preflight PR #" + strconv.Itoa(pr) }

// lifecycleSubjectRead reads what one workflow run ran for; nil means the forge cannot say.
type lifecycleSubjectRead func(runID string) (*deskkit.WorkflowRunSubject, error)

// lifecycleRunBound reports whether check run c is the lifecycle verdict for PR pr at head:
// true when its workflow run is the lifecycle workflow on a pull_request event at head with
// this PR's title; false when it is that workflow's run for ANOTHER PR at the same head. A
// run that cannot be bound at all — no run id, no subject read, a failed read, another
// workflow or event, another head — is could-not-check, never skipped into a pass.
func lifecycleRunBound(c rollupEntry, pr int, head string, subject lifecycleSubjectRead) (bool, error) {
	unbound := func(why string, err error) (bool, error) {
		return false, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: the %s check run at %s cannot be bound to PR #%d (%s) — a by-commit result whose "+
				"change is unproven is not this PR's verdict", condLifecyclePreflight, condLifecyclePreflight, short(head), pr, why), err)
	}
	if c.RunID == "" {
		return unbound("the forge reported no workflow run for it", nil)
	}
	if subject == nil {
		return unbound("this forge cannot read which change a workflow run ran for", nil)
	}
	s, err := subject(c.RunID)
	if err != nil {
		return unbound("its workflow run "+c.RunID+" could not be read", err)
	}
	if s == nil {
		return unbound("its workflow run "+c.RunID+" returned nothing", nil)
	}
	if s.Event != "pull_request" || s.Path != lifecycleWorkflowFile {
		return unbound(fmt.Sprintf("workflow run %s is %q on event %q, not %s on pull_request",
			c.RunID, deskkit.StripControl(s.Path), deskkit.StripControl(s.Event), lifecycleWorkflowFile), nil)
	}
	if !strings.EqualFold(s.HeadSHA, head) {
		return unbound(fmt.Sprintf("workflow run %s ran at %s, not at the head", c.RunID, short(deskkit.StripControl(s.HeadSHA))), nil)
	}
	return s.DisplayTitle == lifecycleRunTitle(pr), nil
}

// lifecycleDelivery classifies only whether the PR declares a delivery. Every Brief: or
// Cross-repo-brief: declaration counts; statusgen alone owns the authoring-only and
// declared-partial interpretation, and its successful preflight carries that exemption
// (#4139 review F8: deskflip no longer keeps a second copy of that meaning). A malformed
// or mixed declaration never grants an exemption.
func lifecycleDelivery(body string) bool {
	trailers, err := deskkit.ParseTrailers([]byte(body))
	if err != nil {
		return true
	}
	for _, tr := range trailers {
		switch tr.Kind {
		case deskkit.TrailerBrief, deskkit.TrailerCrossRepoBrief:
			return true
		}
	}
	return false
}

// lifecycleCrossRepo reports any Cross-repo-brief: trailer line. It scans leniently: the
// strict parse rejects a Cross-repo-brief: beside a Brief: as mixed, and that mixed body
// must still be refused with the maintainer lane named, as statusgen refuses it.
func lifecycleCrossRepo(body string) bool {
	for _, tr := range trailers.Scan([]byte(body)) {
		if tr.Kind == trailers.TrailerCrossRepoBrief {
			return true
		}
	}
	return false
}

// lifecycleAdoptedOn is the adoption predicate (#4139 review F3): the condition binds only
// where the base branch's required status checks name lifecycle-preflight. deskflip ships
// in one release to every adopter, so a repository that has not provisioned the workflow
// keeps today's behaviour until it requires the check. The required set is read from the
// server; a read that fails is could-not-check, never "not adopted".
func lifecycleAdoptedOn(required func() ([]string, error)) (bool, error) {
	set, err := required()
	if err != nil {
		return false, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: cannot read the base branch's required status checks, so whether %s is adopted "+
				"there cannot be established — could-not-check is never 'not adopted'",
			condLifecyclePreflight, condLifecyclePreflight), err)
	}
	for _, c := range set {
		if strings.TrimSpace(c) == condLifecyclePreflight {
			return true, nil
		}
	}
	return false, nil
}

// lifecycleWorkflowPath reports whether a changed path is a workflow or composite-action
// definition: a PR that edits one can run its own job named lifecycle-preflight under the
// expected App, so that run cannot vouch for the PR.
func lifecycleWorkflowPath(p string) bool {
	p = strings.TrimPrefix(strings.TrimSpace(p), "./")
	return strings.HasPrefix(p, ".github/workflows/") || strings.HasPrefix(p, ".github/actions/")
}

// checkLifecyclePreflight judges the delivery condition. It reports adopted=true when the
// condition bound (a delivery declared on a base that requires the check) and passed.
//
// checks comes exclusively from the complete rollup fetched by commit SHA in flip. A
// previous-head run is absent from this observation, never evidence for this head. Unlike
// checks-green, skipped/neutral are not successes: this mandatory check must run. Because
// that rollup is keyed by commit, not by change, the accepted run must also be bound to PR
// pr through subject (lifecycleRunBound).
func checkLifecyclePreflight(body string, files []fileInfo, checks []rollupEntry, head string, pr int, subject lifecycleSubjectRead, required func() ([]string, error), editedAt func() (string, error)) (bool, error) {
	if !lifecycleDelivery(body) {
		return false, nil
	}
	adopted, err := lifecycleAdoptedOn(required)
	if err != nil || !adopted {
		return false, err
	}
	// statusgen judges only this repository's board, so it reports a Cross-repo-brief:
	// delivery (alone or beside a Brief:) as could-not-check by design and the check can
	// never succeed for it. Refuse with the maintainer lane named rather than a generic
	// "no successful run" (#4139 review N1): a maintainer confirms the brief's lifecycle in
	// its own repository, then flips and merges by hand.
	if lifecycleCrossRepo(body) {
		return false, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: the PR declares a Cross-repo-brief: delivery, which this repository's %s never "+
				"judges — maintainer lane: confirm the brief's lifecycle in its own repository, then flip by hand "+
				"(docs/lifecycle-preflight.md)", condLifecyclePreflight, condLifecyclePreflight), nil)
	}
	for _, f := range files {
		if lifecycleWorkflowPath(f.Path) || lifecycleWorkflowPath(f.PreviousFilename) {
			return false, deskkit.Unverifiable(fmt.Sprintf(
				"condition %s: the PR changes %s, a workflow or action definition — a %s run at %s may come from "+
					"the PR's own workflow, so it cannot vouch for this PR; a maintainer must verify the delivery",
				condLifecyclePreflight, f.Path, condLifecyclePreflight, short(head)), nil)
		}
	}
	runs := make([]rollupEntry, 0, len(checks))
	sawStatus := false
	for _, c := range checks {
		if c.groupKey() != condLifecyclePreflight {
			continue
		}
		if c.Name == "" {
			sawStatus = true // a commit status names no producer App: never evidence
			continue
		}
		runs = append(runs, c)
	}
	// Newest first. The rollup is read by commit SHA, so it holds the run of EVERY change
	// whose head is this commit; only a run bound to THIS PR is its verdict (#4139 review
	// S6). A run bound to another PR is passed over, never accepted and never decisive.
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].recencyKey() > runs[j].recencyKey() })
	otherPR := 0
	for _, c := range runs {
		if c.AppSlug != lifecycleProducerApp {
			return false, deskkit.Unverifiable(fmt.Sprintf(
				"condition %s: the latest %s check run at %s was created by App %q, not %s — a check run "+
					"from any other producer is not the lifecycle verdict",
				condLifecyclePreflight, condLifecyclePreflight, short(head), deskkit.StripControl(c.AppSlug), lifecycleProducerApp), nil)
		}
		bound, err := lifecycleRunBound(c, pr, head, subject)
		if err != nil {
			return false, err
		}
		if !bound {
			otherPR++
			continue
		}
		if !strings.EqualFold(c.Status, "completed") || !strings.EqualFold(c.Conclusion, "success") {
			return false, deskkit.Unverifiable(fmt.Sprintf("condition %s: the mandatory lifecycle check at %s has not completed successfully; statusgen must validate the proposed implementation transition before ready-flip", condLifecyclePreflight, short(head)), nil)
		}
		if editedAt != nil {
			stamp, err := editedAt()
			if err != nil {
				return false, deskkit.Unverifiable(fmt.Sprintf("condition %s: cannot read the current PR body edit time", condLifecyclePreflight), err)
			}
			if stamp != "" {
				edited, err := time.Parse(time.RFC3339Nano, stamp)
				started, startErr := time.Parse(time.RFC3339Nano, c.StartedAt)
				if err != nil || startErr != nil || started.Before(edited) {
					return false, deskkit.Unverifiable(fmt.Sprintf("condition %s: the successful check predates the current delivery declaration, or its time cannot be proven; rerun lifecycle-preflight after the PR body edit", condLifecyclePreflight), nil)
				}
			}
		}
		return true, nil
	}
	if otherPR > 0 {
		return false, deskkit.Unverifiable(fmt.Sprintf(
			"condition %s: the %d %s run(s) at %s judged another PR at the same head commit, not PR #%d — "+
				"a by-commit result for a different change is not this PR's verdict; rerun lifecycle-preflight for this PR",
			condLifecyclePreflight, otherPR, condLifecyclePreflight, short(head), pr), nil)
	}
	note := ""
	if sawStatus {
		note = " (a commit status with that context is not accepted: only a check run created by " + lifecycleProducerApp + ")"
	}
	return false, deskkit.Unverifiable(fmt.Sprintf("condition %s: delivering PR has no successful %s check run at %s%s; an absent or previous-head result is not a pass", condLifecyclePreflight, condLifecyclePreflight, short(head), note), nil)
}
