package main

import (
	"fmt"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// forgeclient.go — the forge-agnostic read+write seam for deskpost's verdict/comment/flip
// verbs (forge-gitlab brief 09 §1). Before this, `review`/`security-review`/`comment`/`ready`
// read every precondition through the GitHub-App-authenticated ghClient and failed CLOSED on
// a GitLab-resolved repo (`deskpost has no gitlab write backend … exit 6`, the #772 follow-up).
// The typed Forge surface (brief 02) already answers every one of those preconditions and lands
// every write on GitLab; this file is the adapter that lets the ONE verb body drive either
// backend, selected by the repo's resolved forge.
//
// WHY AN INTERFACE RATHER THAN A SECOND VERB BODY. The verdict path is a security control (the
// reviewer-approval gate). A GitLab fork of postVerdictReview would be a second place the head
// pin, the trust gate, the public-repo write gate, the model-capability floor and the non-author
// assertion could drift out of step — exactly the drift `security-review` was extracted to
// prevent. One body over an interface keeps every gate byte-identical across forges; only the
// transport (a GitHub REST client vs. a typed Forge) differs.
//
// WHAT STAYS ON ghClient. The GitHub path is unchanged: newPostBackend returns the same
// *ghClient for a GitHub-resolved (or not-positively-resolved, pre-772) repo, and requireGitHubForge
// still guards a DIRECT newGHClient call so a GitLab repo can never reach the GitHub App mint.
type postBackend interface {
	// RepoVisibility — the live-visibility read deskkit.PublicRepoGate consumes on the
	// comment/review/ready paths. It is the WHOLE of what that gate reads from a backend: the
	// retired per-item reaction check is gone (the allowed-repos write-gate change), and no
	// deskpost backend implements a reaction/award read (retiredreactiongate_test.go guards
	// the absence).
	deskkit.RepoInfoFetcher

	slug() (owner, name string)
	// fork returns a handle for one more simultaneous read (evidence.go).
	fork() (postBackend, error)
	getPR(pr int) (*prInfo, error)
	getIssue(n int) (*issueInfo, error)
	// getIssueTyped is getIssue for a caller that has STATED which kind `n` names (#1091 /
	// the sibling of assay#1087's deskfile attach --kind). It exists so `deskpost comment
	// --kind issue` can force the ISSUE-only typed read (deskkit.Forge.GetIssueTyped on a
	// GitLab-resolved repo) instead of the ambiguous bare-number resolution, which on
	// GitLab silently prefers whichever of #N / !N its own probe order finds first. Only
	// deskkit.TargetIssue is ever passed by this binary's one caller (resolveTargetKind);
	// the kind parameter is carried for parity with the Forge-level op it wraps, not
	// because a second value is exercised here.
	getIssueTyped(n int, kind deskkit.TargetKind) (*issueInfo, error)
	listReviews(pr int) ([]reviewInfo, error)
	listFiles(pr int) ([]prFile, error)
	// listLabelEvents and listLabels are the two halves stampTimeline pairs: who applied and
	// removed each label, and which labels are on the change now.
	listLabelEvents(pr int) ([]deskkit.LabelEvent, error)
	listLabels(pr int) ([]string, error)
	claimLiveness(repo string, pr int) deskkit.ClaimLiveness
	headCommitAuthor(sha string) (string, error)
	// headCommittedAt returns the commit's COMMITTER date as the forge reports it (RFC3339,
	// "" when none). `ready` compares it against a grant's submitted_at to refuse a review the
	// forge re-anchored onto a newer head (#3093).
	headCommittedAt(sha string) (string, error)
	prTrustPayload(n int) (*deskkit.TrustPayload, error)
	issueTrustPayload(n int) (*deskkit.TrustPayload, error)
	combinedStatusAt(sha string) (*combinedStatus, error)
	checkRunsAt(sha string) (*checkRunsResp, error)
	// checkSuitesAt reads the check SUITES at a commit (#6234): a suite with no conclusion and
	// no runs never reaches either rollup above, yet holds the forge's merge gate.
	checkSuitesAt(sha string) (*deskkit.CheckSuitesAtHead, error)
	// postReview lands the verdict. A non-empty note on success says the verdict is in force
	// by a route other than the plain POST (GitLab: the App's approval already stood, #1106);
	// it is empty on the ordinary path and never accompanies an error.
	postReview(pr int, head, event, body string) (note string, err error)
	markReadyForReview(nodeID string) error
	// convertToDraft and postComment serve ONE caller: `ready`'s post-flip backstop
	// (deskkit.ReadyBackstop, #6242), which returns a just-flipped PR to draft when the forge
	// reports it DIRTY, or BLOCKED with a merge requirement unmet or unreadable (#6508), and
	// explains why in one comment. Neither is a verb.
	convertToDraft(nodeID string) error
	postComment(pr int, body string) error
	// listChangeComments serves ONE caller: `ready`'s refuse-only not-reverted check
	// (deskkit.NotRevertedHold, medici-finance/assay#6254). It reads the change's whole comment
	// thread, with each comment's author, so the check can tell a trusted App's revert marker
	// from a stranger's. Nothing else may read it, and nothing admits through it (#513).
	listChangeComments(pr int) ([]deskkit.Comment, error)
	// mergeRequirements serves the same backstop: on a BLOCKED read it reads the requirements
	// every reader sees alike (deskkit.MergeRequirements, #6508). A failed read reverts.
	mergeRequirements(pr int) (*deskkit.MergeRequirements, error)
	// readMergeHold / setMergeHold: the forge-gitlab merge-hold brief. GitHub's ghClient path
	// is the typed not-applicable, unconditionally — its server-side twin is branch
	// protection. postVerdictReview's correctness lane reads and writes the hold AFTER the
	// verdict itself lands (release on approve, re-arm on request-changes or a resolve found
	// stale at this head); the security lane never touches it.
	readMergeHold(pr int) (*deskkit.MergeHold, error)
	setMergeHold(pr int, in deskkit.MergeHoldUpdate) error
	// openMergeHold opens the marker thread on a change that has none. Its one caller is
	// armHoldForRequestChanges: a request-changes verdict on a change opened outside the desk
	// tooling (a human-authored merge request carries no marker thread) arms the hold by
	// opening it, since a new thread is unresolved. GitHub's ghClient path is the typed
	// not-applicable.
	openMergeHold(pr int) error
	// verdictLabels applies the mechanical, ADVISORY verdict-time labels (size + surface). It
	// is post-write and gates nothing; a backend that cannot compute them returns a note, not
	// an error (see forgeBackend.verdictLabels).
	// files returns the change's files; the caller usually holds them already.
	verdictLabels(pr, reportedFiles int, files func() ([]prFile, error)) (verdictLabelOutcome, error)
}

var (
	_ postBackend = (*ghClient)(nil)
	_ postBackend = (*forgeBackend)(nil)
)

// forgeForReviewer resolves the typed Forge backend the reviewer App acts under for repo. It is
// a package var ONLY so in-package tests can inject a fake Forge without a live GitLab instance;
// production always resolves through deskkit.ForgeFor (the one sanctioned construction site),
// which reads the reviewer PAT from the custody file and NEVER falls back to an ambient identity
// (brief 03 / brief 07 auth parity).
var forgeForReviewer = func(repo deskkit.ForgeRepo) (deskkit.Forge, error) {
	return deskkit.ForgeFor(repo, "reviewer")
}

// newPostBackend selects the read+write backend for repo by its RESOLVED forge:
//
//   - a POSITIVELY non-GitHub resolution (a roster `…=gitlab` binding, or a gitlab.com origin)
//     routes through the typed Forge surface (forgeBackend), so the verb reads its preconditions
//     and lands its verdict/comment/flip through the resolved backend — the #772 fail-closed is
//     never reached for a GitLab repo;
//   - GitHub, or a forge this build cannot POSITIVELY resolve, keeps the exact pre-772 path: the
//     App-authenticated ghClient (newGHClient). A could-not-check resolution is never read as
//     "it is GitLab" — same fail-safe direction requireGitHubForge already took.
func newPostBackend(owner, name string) (postBackend, error) {
	res, err := deskkit.ForgeKindFor(deskkit.ForgeRepo{Owner: owner, Name: name})
	if err == nil && res.Kind != deskkit.ForgeGitHub {
		return asPostBackend(newForgeBackend(owner, name, string(res.Kind)))
	}
	return asPostBackend(newGHClient(owner, name))
}

// asPostBackend turns a constructor's result into the interface the verb bodies hold. A failed
// constructor returns a nil pointer, and a nil pointer stored in an interface is not nil: a caller
// that asks "is there a backend?" would hear yes and read through it. So a failure becomes a plain
// nil here, the one place a concrete backend turns into a postBackend.
func asPostBackend[B postBackend](b B, err error) (postBackend, error) {
	if err != nil {
		return nil, err
	}
	return b, nil
}

// forgeBackend adapts the typed deskkit.Forge to the postBackend surface the verb bodies drive.
type forgeBackend struct {
	fg    deskkit.Forge
	owner string
	name  string
	repo  deskkit.ForgeRepo
	kind  string // the resolved forge kind, for the advisory verdictLabels note
}

func newForgeBackend(owner, name, kind string) (*forgeBackend, error) {
	fr := deskkit.ForgeRepo{Owner: owner, Name: name}
	fg, err := forgeForReviewer(fr)
	if err != nil {
		return nil, err
	}
	return &forgeBackend{fg: fg, owner: owner, name: name, repo: fr, kind: kind}, nil
}

func (b *forgeBackend) slug() (string, string) { return b.owner, b.name }

func (b *forgeBackend) getPR(pr int) (*prInfo, error) {
	p, err := b.fg.GetPullRequest(b.repo, pr)
	if err != nil {
		return nil, err
	}
	out := &prInfo{
		Number:       p.Number,
		State:        p.State,
		Draft:        p.Draft,
		NodeID:       p.NodeID,
		Body:         p.Body,
		ChangedFiles: p.ChangedFiles,
		// The forge's merge verdict, read only by `ready`'s post-flip backstop (#6242).
		MergeableState: p.MergeStateStatus,
		// Read by the hold-until condition. MergeCommitSHA stays unset, so the external
		// prerequisite reader, which needs both, is unchanged.
		Merged:   p.Merged,
		MergedAt: p.MergedAt,
	}
	out.User.Login = p.Author.Login
	out.User.ID = p.Author.ID
	out.Head.SHA = p.HeadSHA
	out.Head.Ref = p.HeadRef // the authoring-stamp gate compares it with the record's branch (#8380)
	for _, l := range p.Labels {
		out.Labels = append(out.Labels, prLabel{Name: l})
	}
	return out, nil
}

func (b *forgeBackend) listFiles(pr int) ([]prFile, error) {
	// Risk-path detection reads only the PATHS (prFilePaths → RiskPathTriggered); the
	// Additions/Deletions the size label uses are advisory and not carried on this read, which
	// is fine because verdictLabels (the only size-label consumer) is a no-op on this backend.
	cf, err := b.fg.ListChangedFiles(b.repo, pr)
	if err != nil {
		return nil, err
	}
	out := make([]prFile, 0, len(cf))
	for _, f := range cf {
		out = append(out, prFile{Filename: f.Filename, PreviousFilename: f.PreviousFilename, Status: f.Status})
	}
	return out, nil
}

func (b *forgeBackend) getIssue(n int) (*issueInfo, error) {
	iss, err := b.fg.GetIssue(b.repo, n)
	if err != nil {
		return nil, err
	}
	out := &issueInfo{Number: iss.Number, State: iss.State}
	out.User.Login = iss.Author.Login
	out.User.ID = iss.Author.ID
	if iss.IsPullRequest {
		// The PullRequest sub-object is the object-kind discriminator resolveTarget /
		// requirePRErr read; only its presence matters, its URL is carried for parity.
		out.PullRequest = &struct {
			URL string `json:"url"`
		}{URL: iss.URL}
	}
	return out, nil
}

// getIssueTyped mirrors getIssue's mapping, sourced from the typed forge op
// (deskkit.Forge.GetIssueTyped) instead of the ambiguous GetIssue. On the GitLab backend
// this reads exactly ONE endpoint for the stated kind, so a number carrying both an issue
// and a merge request no longer refuses — see GetIssueTyped's own doc comment (forge.go).
func (b *forgeBackend) getIssueTyped(n int, kind deskkit.TargetKind) (*issueInfo, error) {
	iss, err := b.fg.GetIssueTyped(b.repo, n, kind)
	if err != nil {
		return nil, err
	}
	out := &issueInfo{Number: iss.Number, State: iss.State}
	out.User.Login = iss.Author.Login
	out.User.ID = iss.Author.ID
	if iss.IsPullRequest {
		out.PullRequest = &struct {
			URL string `json:"url"`
		}{URL: iss.URL}
	}
	return out, nil
}

func (b *forgeBackend) listReviews(pr int) ([]reviewInfo, error) {
	rs, err := b.fg.ReviewsAtHead(b.repo, pr)
	if err != nil {
		return nil, err
	}
	out := make([]reviewInfo, 0, len(rs))
	for _, r := range rs {
		ri := reviewInfo{ID: r.ID, State: r.State, CommitID: r.CommitID, Body: r.Body, SubmittedAt: r.SubmittedAt}
		ri.User.Login = r.Author.Login
		out = append(out, ri)
	}
	return out, nil
}

// fork builds a second backend: a typed Forge value caches its client and what it looked up in
// plain maps, so two reads must not share one. Building it reads the custody file and makes no
// request.
func (b *forgeBackend) fork() (postBackend, error) {
	return asPostBackend(newForgeBackend(b.owner, b.name, b.kind))
}

func (b *forgeBackend) listLabelEvents(pr int) ([]deskkit.LabelEvent, error) {
	return b.fg.ListLabelEvents(b.repo, pr)
}

func (b *forgeBackend) listLabels(pr int) ([]string, error) {
	p, err := b.fg.GetPullRequest(b.repo, pr)
	if err != nil {
		return nil, err
	}
	return p.Labels, nil
}

func (b *forgeBackend) claimLiveness(repo string, pr int) deskkit.ClaimLiveness {
	// Mirrors ghClient.claimLiveness exactly, reading the review-claim family through this
	// backend's OWN resolved Forge rather than a second ForgeFor construction. Every uncertain
	// path is Unknown, which changes nothing; only ALL candidate families positively empty age a stamp out.
	return deskkit.ReadReviewClaims(repo, pr, func(prefix string) ([]string, error) {
		return b.fg.MatchingRefs(b.repo, prefix)
	})
}

func (b *forgeBackend) headCommitAuthor(sha string) (string, error) {
	// On GitLab the commit payload carries the raw git author but resolves no instance account,
	// so RepoCommit.AuthorLogin is EMPTY — a per-field could-not-check the non-author verdict
	// check reads as "unattributed" and falls back to the PR author (review.go), never a silent
	// pass. On GitHub it is the resolved login.
	c, err := b.fg.GetCommit(b.repo, sha)
	if err != nil {
		return "", err
	}
	return c.AuthorLogin, nil
}

func (b *forgeBackend) headCommittedAt(sha string) (string, error) {
	c, err := b.fg.GetCommit(b.repo, sha)
	if err != nil {
		return "", err
	}
	if c == nil {
		return "", nil // no commit, no date: the caller reads "" as could-not-check
	}
	return c.CommittedDate, nil
}

func (b *forgeBackend) prTrustPayload(n int) (*deskkit.TrustPayload, error) {
	return b.fg.PRTrustEvents(b.repo, n)
}

func (b *forgeBackend) issueTrustPayload(n int) (*deskkit.TrustPayload, error) {
	return b.fg.IssueTrustEvents(b.repo, n)
}

func (b *forgeBackend) combinedStatusAt(sha string) (*combinedStatus, error) {
	ch, err := b.fg.ChecksAtHead(b.repo, sha)
	if err != nil {
		return nil, err
	}
	cs := &combinedStatus{State: ch.CombinedState, TotalCount: ch.StatusTotalCount}
	for _, s := range ch.Statuses {
		cs.Statuses = append(cs.Statuses, struct {
			State   string `json:"state"`
			Context string `json:"context"`
		}{State: s.State, Context: s.Context})
	}
	return cs, nil
}

func (b *forgeBackend) checkRunsAt(sha string) (*checkRunsResp, error) {
	ch, err := b.fg.ChecksAtHead(b.repo, sha)
	if err != nil {
		return nil, err
	}
	cr := &checkRunsResp{TotalCount: ch.CheckRunsTotalCount}
	for _, r := range ch.CheckRuns {
		cr.CheckRuns = append(cr.CheckRuns, struct {
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		}{Name: r.Name, Status: r.Status, Conclusion: r.Conclusion})
	}
	return cr, nil
}

func (b *forgeBackend) checkSuitesAt(sha string) (*deskkit.CheckSuitesAtHead, error) {
	return b.fg.CheckSuitesAtHead(b.repo, sha)
}

func (b *forgeBackend) postReview(pr int, head, event, body string) (string, error) {
	// The shipping consumer of the typed reviewer verdict-write op on the GitLab backend: the
	// forge-neutral event (APPROVE / REQUEST_CHANGES / COMMENT) maps to a head-pinned approval +
	// verdict note that ReviewsAtHead reads at head (brief 02). No `glab` shell, no
	// arbitrary-endpoint method — the write goes through the enumerated Forge op or it does not
	// ship (brief 08's ban / no-passthrough test).
	var note string
	err := b.fg.PostReview(b.repo, pr, deskkit.ReviewInput{HeadSHA: head, Event: event, Body: body,
		Report: func(n string) { note = n }})
	if err != nil {
		return "", err
	}
	return note, nil
}

func (b *forgeBackend) markReadyForReview(nodeID string) error {
	return b.fg.MarkReadyForReview(nodeID)
}

func (b *forgeBackend) mergeRequirements(pr int) (*deskkit.MergeRequirements, error) {
	return b.fg.MergeRequirements(b.repo, pr)
}

func (b *forgeBackend) convertToDraft(nodeID string) error {
	return b.fg.ConvertToDraft(nodeID)
}

func (b *forgeBackend) postComment(pr int, body string) error {
	// Typed (#6264): the only caller is the ready backstop, commenting on a pull request.
	_, err := b.fg.PostCommentTyped(b.repo, pr, deskkit.TargetChange, body)
	return err
}

func (b *forgeBackend) listChangeComments(pr int) ([]deskkit.Comment, error) {
	return b.fg.ListCommentsTyped(b.repo, pr, deskkit.TargetChange)
}

func (b *forgeBackend) readMergeHold(pr int) (*deskkit.MergeHold, error) {
	return b.fg.ReadMergeHold(b.repo, pr)
}

func (b *forgeBackend) setMergeHold(pr int, in deskkit.MergeHoldUpdate) error {
	return b.fg.SetMergeHold(b.repo, pr, in)
}

func (b *forgeBackend) openMergeHold(pr int) error {
	_, err := b.fg.OpenMergeHold(b.repo, pr)
	return err
}

func (b *forgeBackend) RepoVisibility(owner, repo string) (string, error) {
	return b.fg.RepoVisibility(deskkit.ForgeRepo{Owner: owner, Name: repo})
}

func (b *forgeBackend) verdictLabels(pr, reportedFiles int, _ func() ([]prFile, error)) (verdictLabelOutcome, error) {
	// The size/surface labels are a mechanical, advisory merge-queue triage aid that GATES
	// NOTHING (label.go), and their GitHub form leans on the go-gh files/contents reads and the
	// timeline. Rather than fork that ghClient-shaped machinery onto every forge, the non-GitHub
	// path records a could-not-check note (reported as itself, C4) and applies no label: an
	// absent advisory label changes no gate, and the verdict — the actual control — has already
	// landed through the typed Forge op above.
	return verdictLabelOutcome{notes: []string{fmt.Sprintf(
		"verdict-time size/surface labels not applied on the %s backend (advisory; gates nothing)", b.kind)}}, nil
}
