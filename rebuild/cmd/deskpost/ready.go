package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// readiness is one check of whether a draft may be marked ready.
type readiness struct {
	*act
	pr        *forge.PullRequest
	stamps    change.Timeline
	reviews   []forge.Review // all of them
	grantable []forge.Review // without the grants the forge moved here from an older head
	workers   map[int]workerAnswer
}

type workerAnswer struct {
	run change.WorkerRun
	err error
}

func (a *act) ready() (out outcome) {
	a.verb = "ready"
	if !kit.IsAllowedRepo(a.repo) {
		return a.notAllowed()
	}
	var err error
	if a.forge, err = connect(a.target); err != nil {
		return failed(err)
	}
	r := &readiness{act: a, workers: map[int]workerAnswer{}}
	if r.pr, err = a.pullRequest(); err != nil {
		return failed(err)
	}
	a.head = r.pr.HeadSHA
	flipped := a.head != "" && a.postedBefore(func(e kit.Entry) bool { return e.Result == kit.ResultOK || e.Result == kit.ResultNoop })
	if flipped && !r.pr.Draft {
		return noop("already flipped ready at " + short(a.head) + " (idempotent no-op)")
	}
	if r.stamps, out = a.checkFloor(nil); out.err != nil {
		return out
	}
	if r.pr.State != "open" || !r.pr.Draft {
		return refuse("PR is not open+draft (state=%s, draft=%t) — nothing to flip", r.pr.State, r.pr.Draft)
	}
	if out := a.writeGates(forge.TargetChange, r.pr.Author); out.err != nil {
		return out
	}
	for _, check := range []func() outcome{r.approved, r.green, r.secure, r.promised, r.notReverted, r.again} {
		if out := check(); out.err != nil {
			return out
		}
	}
	if a.dry {
		return rehearsed("every ready precondition holds at " + short(a.head) + " (open+draft, trusted author, " +
			"App APPROVED at head, CI green, security-review gate satisfied, desk-decided clear, hold-until clear, authoring stamp clear, not reverted, head stable) — " +
			"stopped before markPullRequestReadyForReview")
	}
	if err := a.forge.MarkReadyForReview(r.pr.NodeID); err != nil {
		return failedAfter(err)
	}
	notice, err := r.backstop().Run()
	if notice != "" {
		note(": %s", notice)
	}
	if err != nil {
		return failedAfter(err)
	}
	return done(fmt.Sprintf("flipped PR #%d ready-for-human at %s", a.number, short(a.head)))
}

func (r *readiness) backstop() change.Backstop {
	return change.Backstop{Forge: r.forge, Repo: r.target, Number: r.number, NodeID: r.pr.NodeID, Head: r.head}
}

func (r *readiness) approved() outcome {
	var err error
	if r.reviews, err = r.forge.ReviewsAtHead(r.target, r.number); err == nil {
		r.grantable, err = r.withoutMoved(r.reviews)
	}
	if err != nil {
		return failed(err)
	}
	state, at, reapproved := latestVerdict(r.grantable)
	if state == "" {
		return refuse("no APPROVED/CHANGES_REQUESTED CORRECTNESS verdict from %s"+
			" — a security verdict alone does not satisfy the correctness gate", reviewerName())
	}
	if reapproved {
		declared, stands := r.prerequisite()
		if !declared || stands != "" {
			if declared {
				stands = ". The CR declared an external-prerequisite exemption but it did not clear: " + stands
			}
			return refuse("latest App correctness verdict at %s is an APPROVED that immediately follows "+
				"a CHANGES_REQUESTED at the SAME head, with no intervening push — that cannot be a "+
				"re-verification (#37); refusing to flip until a new commit lands, or a human clears the "+
				"standing rejection directly on GitHub%s", short(at), stands)
		}
		note(": external-prerequisite exemption cleared the standing CHANGES_REQUESTED at %s — "+
			"every declared external prerequisite independently verified as changed after the rejection, at the unchanged head", short(r.head))
		state = "APPROVED"
	}
	if state != "APPROVED" {
		return refuse("latest App correctness verdict is %s — blocked (not APPROVED)", state)
	}
	if at != r.head {
		return refuse("App approval was submitted at %s, not the current head %s — stale", short(at), short(r.head))
	}
	return outcome{}
}

// prerequisite looks at the reviewer's last rejection of the head that says it waits for something outside the change
// only, and says why it still stands.
func (r *readiness) prerequisite() (declared bool, stands string) {
	var last *forge.Review
	var own, approvals []forge.Review
	for i, rv := range r.grantable {
		if !byReviewer(rv) {
			continue
		}
		own = append(own, rv)
		if rv.CommitID == r.head && rv.State == "CHANGES_REQUESTED" && change.PrereqOnly(rv.Body) {
			last = &r.grantable[i]
		}
	}
	if last == nil {
		return false, ""
	}
	rejected := change.CommitTime(last.SubmittedAt)
	for _, rv := range own {
		if at := change.CommitTime(rv.SubmittedAt); rv.CommitID == r.head && rv.State == "APPROVED" && laneOf(rv.Body) == correctness && at.After(rejected) {
			approvals = append(approvals, rv)
		}
	}
	p := change.ReadPrereqRejection(*last, r.head)
	now := map[string]change.PrereqState{}
	for _, c := range p.Conditions {
		now[c.ID] = observe(c.Object)
	}
	return true, p.Stands(approvals, now, securityStanding(r.grantable, r.head) == failedMark, change.OpenDefect(own, laneOf))
}

var changeRef = regexp.MustCompile(`^([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)#([0-9]+)$`)

// observe reads whether the pull request that a prerequisite names, owner/name#number, is merged.
func observe(object string) (now change.PrereqState) {
	m := changeRef.FindStringSubmatch(object)
	if m == nil {
		return now
	}
	n, err := strconv.Atoi(m[2])
	if err != nil {
		return now
	}
	f, err := connect(forge.RepoOf(m[1]))
	if err != nil {
		return now
	}
	if f.github == nil { // no merge on GitLab was ever seen here
		_, err = f.GetPullRequest(f.repo, n)
		return change.PrereqState{Readable: err == nil}
	}
	var pr prInfo
	if f.github.get(&pr, "/pulls/%d", n) != nil {
		return now
	}
	now.Readable = true
	commit := strings.TrimSpace(pr.MergeCommitSHA)
	if strings.TrimSpace(pr.MergedAt) != "" && commit != "" {
		now.Ref, now.At = commit, change.CommitTime(pr.MergedAt)
	}
	return now
}

type colour int

const (
	green colour = iota
	red
	pending
	empty
)

func colourOf(at *forge.ChecksAtHead) colour {
	counted, waiting := 0, len(at.Statuses) < at.StatusTotalCount || len(at.CheckRuns) < at.CheckRunsTotalCount
	for _, s := range at.Statuses {
		counted++
		if s.State == "failure" || s.State == "error" {
			return red
		}
		waiting = waiting || s.State != "success"
	}
	concluded := map[string]bool{} // checks with a finished run that was not cancelled
	for _, run := range at.CheckRuns {
		if run.Status == "completed" && run.Conclusion != "" && run.Conclusion != "cancelled" {
			concluded[run.Name] = true
		}
	}
	for _, run := range at.CheckRuns {
		conclusion := run.Conclusion
		if run.Status != "completed" {
			conclusion = "not completed"
		}
		switch conclusion {
		case "neutral", "skipped":
		case "cancelled":
			if !concluded[run.Name] {
				return red
			}
		case "failure", "timed_out", "action_required", "stale":
			return red
		default:
			counted++
			waiting = waiting || conclusion != "success"
		}
	}
	switch {
	case waiting:
		return pending
	case counted == 0:
		return empty
	}
	return green
}

// checks reads the statuses and the check runs; what says which of them could not be read.
func (b *backend) checks(sha string) (at *forge.ChecksAtHead, what string, err error) {
	const statuses, runs = "combined commit status", "check runs"
	if g := b.github; g != nil {
		at, err = g.ChecksAtHead(b.repo, sha) // past the wrapper, which would log the checks
		if strings.Contains(g.last, "/check-runs?") {
			return at, runs, err
		}
		return at, statuses, err
	}
	if at, err = b.ChecksAtHead(b.repo, sha); err != nil {
		return nil, statuses, err
	}
	again, err := b.ChecksAtHead(b.repo, sha)
	if err != nil {
		return nil, runs, err
	}
	at.CheckRuns, at.CheckRunsTotalCount = again.CheckRuns, again.CheckRunsTotalCount
	return at, "", nil
}

func (r *readiness) green() outcome {
	head := short(r.head)
	unread := func(what string, err error) outcome {
		why := "could not be read"
		if hasStatus(err, 403) {
			why = "is not readable by the reviewer App, so `ready` has " +
				"no working CI check at all. Do NOT flip by hand as a workaround — the hand path " +
				"verifies nothing, which is how a fail-CLOSED gate became an ungated flip"
		}
		return failed(kit.Unverifiablef(err, "cannot verify CI at %s: the %s rollup %s", head, what, why))
	}
	at, what, err := r.forge.checks(r.head)
	if err != nil {
		return unread(what, err)
	}
	switch colourOf(at) {
	case red:
		return refuse("CI is not green at %s (a check failed/errored)", head)
	case pending:
		return unsure(nil, "CI at %s is not positively green (a check is still pending, or the rollup could not be read in full) — cannot verify green", head)
	case empty:
		if kit.CIRequired(r.repo) {
			return unsure(nil, "no CI rollup at %s on CI-required repo %s — cannot verify green", head, r.repo)
		}
	}
	suites, err := r.forge.CheckSuitesAtHead(r.target, r.head)
	if err != nil {
		return unread("check suites", err)
	}
	if suites == nil || suites.TotalCount > len(suites.Suites) {
		return unsure(nil, "the check suites at %s could not be read in full — a pending suite may be in "+
			"the part not read, so green cannot be verified", head)
	}
	if held := change.PendingSuites(suites.Suites); len(held) > 0 {
		return unsure(nil, "the rollups at %s read green, but check suite(s) at that head have not concluded (%s)"+
			" — the forge holds the merge gate on them, so green cannot be verified", head, strings.Join(held, "; "))
	}
	return outcome{}
}

func (r *readiness) secure() outcome {
	standing := securityStanding(r.grantable, r.head)
	if standing == failedMark {
		return refuse("an App review carries a standing 'Security-Review: fail' — the security verdict is "+
			"RETRACTED. This blocks the flip whether or not the PR is risk-classed, and a "+
			"content-preserving head move (a resync) does NOT clear it; clear it only with a "+
			"later 'Security-Review: pass' at the current head %s", short(r.head))
	}
	paths, err := r.changedPaths(r.pr.ChangedFiles, "the risk-class determination")
	if err != nil {
		return failed(err)
	}
	if change.PathRisk(r.repo, paths) != "" && standing != passed {
		why := change.PathRisk(r.repo, paths) // the operator's classifier is asked once for the class and once for the reason
		if why == "" {
			why = "not risk-classed"
		}
		return refuse("risk-classed PR (%s): no App review at head %s"+
			" carries a 'Security-Review: pass' line — dispatch /security-review before the flip", why, short(r.head))
	}
	return outcome{}
}

// promised holds the change to what its description and labels say of it.
func (r *readiness) promised() outcome {
	if why := change.DecidedRefusal(r.number, r.pr.Labels, r.pr.Body, r.reviews, reviewerName(), r.head); why != "" {
		return refuse("%s", why)
	}
	said := func(err error) outcome {
		if kit.IsRefused(err) {
			return refuse("%s", err)
		}
		return unsure(err, "%s", err)
	}
	if err := change.CheckHolds(r.pr.Body, r.target, r.forge); err != nil {
		return said(err)
	}
	msg, err := change.CheckAuthored(r.target, r.pr, r.stamps, r.worker)
	if err != nil {
		return said(err)
	}
	note(": authoring-stamp OK: %s", msg)
	return outcome{}
}

func (r *readiness) worker(issue int) (change.WorkerRun, error) {
	w, ok := r.workers[issue]
	if !ok {
		f, err := open(r.target)
		if err != nil {
			w.err = kit.Unverifiable(fmt.Sprintf("cannot resolve the forge to read worker attestation %s#%d", r.repo, issue), err)
		} else {
			w.run, w.err = change.ReadWorkerRun(f, r.target, issue)
		}
		r.workers[issue] = w
	}
	return w.run, w.err
}

func (r *readiness) notReverted() outcome {
	comments, err := r.forge.ListCommentsTyped(r.target, r.number, forge.TargetChange)
	if err != nil {
		return unsure(err, "PR #%d's comments could not be read, so whether the post-flip check already "+
			"reverted this head is unknown: %s", r.number, firstLine(err))
	}
	why, held := r.backstop().RevertStands(comments, short(r.head))
	if held {
		return unsure(nil, "%s", why)
	}
	if why != "" {
		note(": not-reverted: %s", why)
	}
	return outcome{}
}

// again repeats, just before the flip, what may have changed since it was read.
func (r *readiness) again() outcome {
	now, err := r.forge.GetPullRequest(r.target, r.number)
	if err != nil {
		return failed(err)
	}
	if now.HeadSHA != r.head {
		return refuse("head moved during checks (%s -> %s) — no flip; re-run against the new head", short(r.head), short(now.HeadSHA))
	}
	if r.reviews, err = r.forge.ReviewsAtHead(r.target, r.number); err != nil {
		return failed(err)
	}
	now.Number, now.NodeID = r.number, r.pr.NodeID
	r.pr, r.stamps.Present = now, now.Labels
	return r.promised()
}
