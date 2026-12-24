package forge

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

var glSourceMissing = regexp.MustCompile(`source branch.*does not exist|does not exist.*source branch|\{source_branch: \[[^\]]*does not exist`)

func (g *GitLab) CreateDraftChange(repo Repo, in DraftChangeInput) (*PullRef, error) {
	title := in.Title
	if _, marked := glUndraft(title); !marked {
		title = "Draft: " + title
	}
	path, branch := glPath(repo, "/merge_requests"), kit.StripControl(in.Head)
	opts := &gitlab.CreateMergeRequestOptions{Title: &title, Description: &in.Body, SourceBranch: &in.Head, TargetBranch: &in.Base}
	const attempts = 5
	for try := 0; ; try++ {
		mr, _, err := g.api().MergeRequests.CreateMergeRequest(repo.Slug(), opts)
		if err == nil {
			if err := whole(g, "POST", path, mr, nil); err != nil {
				return nil, err
			}
			if !mr.Draft {
				return nil, unknown("could-not-check: created merge request !%d in %s did not come back marked draft (title %q) — "+
					"the Draft: prefix is GitLab's only draft mechanism and it did not take", mr.IID, repo.Slug(), kit.StripControl(mr.Title))
			}
			return &PullRef{Number: int(mr.IID), NodeID: glChangeID(repo, mr.IID), URL: mr.WebURL}, nil
		}
		// GitLab may not see a branch yet that was only just pushed.
		err = g.fail("POST", path, err)
		var api *APIError
		if !errors.As(err, &api) || api.Status != http.StatusBadRequest || !glSourceMissing.MatchString(strings.ToLower(api.Body)) {
			return nil, err
		}
		if try == attempts-1 {
			return nil, because(err, "could-not-check: POST %s — GitLab still reported source branch %q absent after %d attempts over %s "+
				"following a successful push (post-push branch visibility did not converge)", path, branch, attempts, 30*time.Second)
		}
		time.Sleep(2 * time.Second << try)
		open, listErr := g.OpenChangeForBranch(repo, in.Head)
		if listErr != nil {
			return nil, because(err, "could-not-check: POST %s — not retried: could not confirm that no merge request is open on source branch %q (%v)",
				path, branch, listErr)
		}
		if open != nil {
			return nil, because(err, "could-not-check: POST %s — not retried: merge request !%d is already open on source branch %q; "+
				"this call did not open it and holds no merge-hold on it", path, open.Number, branch)
		}
	}
}

func (g *GitLab) PostComment(repo Repo, number int, body string) (*CommentRef, error) {
	is, err := g.either(repo, number)
	if err != nil {
		return nil, err
	}
	if is.IsPullRequest {
		return g.PostCommentTyped(repo, number, TargetChange, body)
	}
	return g.PostCommentTyped(repo, number, TargetIssue, body)
}

func (g *GitLab) PostCommentTyped(repo Repo, number int, kind Target, body string) (*CommentRef, error) {
	if err := g.ready(); err != nil {
		return nil, err
	}
	if err := checkKind(kind, "PostCommentTyped", repo, number); err != nil {
		return nil, err
	}
	path, note, err := g.note(repo, number, kind, body)
	if err := whole(g, "POST", path, note, err); err != nil {
		return nil, err
	}
	ref := &CommentRef{DatabaseID: note.ID}
	if kind == TargetChange {
		ref.ID = glNoteID(repo, number, note.ID)
	}
	return ref, nil
}

func (g *GitLab) note(repo Repo, number int, kind Target, body string) (path string, note *gitlab.Note, err error) {
	if kind == TargetIssue {
		note, _, err = g.api().Notes.CreateIssueNote(repo.Slug(), int64(number), &gitlab.CreateIssueNoteOptions{Body: &body})
	} else {
		note, _, err = g.api().Notes.CreateMergeRequestNote(repo.Slug(), int64(number), &gitlab.CreateMergeRequestNoteOptions{Body: &body})
	}
	return glPath(repo, "/%s/%d/notes", glKind(kind), number), note, err
}

// say posts a comment nothing will refer to, so the answer needs to name none.
func (g *GitLab) say(repo Repo, number int, kind Target, body string) error {
	path, _, err := g.note(repo, number, kind, body)
	return g.fail("POST", path, err)
}

func (g *GitLab) EditComment(repo Repo, id, body string) error {
	named, iid, note, ok := parseGLID(id, true)
	if !ok {
		return refuse("not a GitLab comment id: %q (expected gitlab:<owner>/<name>!<iid>#note<id>, as minted by the "+
			"GitLab forge backend's ListComments)", kit.StripControl(id))
	}
	if !strings.EqualFold(named.Slug(), repo.Slug()) {
		return refuse("comment id %q names project %s but the call names %s — refusing to guess which is meant", kit.StripControl(id), named.Slug(), repo.Slug())
	}
	_, _, err := g.api().Notes.UpdateMergeRequestNote(repo.Slug(), iid, note, &gitlab.UpdateMergeRequestNoteOptions{Body: &body})
	return g.fail("PUT", glPath(repo, "/merge_requests/%d/notes/%d", iid, note), err)
}

func (g *GitLab) PostReview(repo Repo, number int, in ReviewInput) error {
	if err := g.ready(); err != nil {
		return err
	}
	event := strings.ToUpper(strings.TrimSpace(in.Event))
	if event != "APPROVE" && event != "REQUEST_CHANGES" && event != "COMMENT" {
		return refuse("unsupported review event %q — expected APPROVE, REQUEST_CHANGES or COMMENT", kit.StripControl(in.Event))
	}
	if in.Body != "" {
		if err := g.say(repo, number, TargetChange, in.Body); err != nil {
			return err
		}
	}
	n := int64(number)
	switch event {
	case "APPROVE":
		var opt *gitlab.ApproveMergeRequestOptions
		if in.HeadSHA != "" {
			opt = &gitlab.ApproveMergeRequestOptions{SHA: &in.HeadSHA}
		}
		path := glPath(repo, "/merge_requests/%d/approve", number)
		_, _, err := g.api().MergeRequestApprovals.ApproveMergeRequest(repo.Slug(), n, opt)
		if err = g.fail("POST", path, err); statusOf(err) == http.StatusUnauthorized {
			return g.whyApprove401(repo, n, path, err, in.Report)
		}
		return err
	case "REQUEST_CHANGES":
		_, err := g.api().MergeRequestApprovals.UnapproveMergeRequest(repo.Slug(), n)
		if err = g.fail("POST", glPath(repo, "/merge_requests/%d/unapprove", number), err); NotFound(err) {
			return nil
		}
		return err
	}
	if in.Body == "" {
		return kit.Refused("a COMMENT review with an empty body would post nothing")
	}
	return nil
}

// whyApprove401 tells a dead token from an approval that stands already and
// from a user who may not approve; GitLab answers 401 to all three.
func (g *GitLab) whyApprove401(repo Repo, number int64, path string, err error, report func(string)) error {
	var cause *APIError
	errors.As(err, &cause)
	const user = "/user"
	unclear := func(format string, args ...any) error {
		return because(cause, "could-not-check: POST %s returned HTTP 401, and whether that is a rejected "+
			"credential or an approval that already stands could not be classified: %s", path, fmt.Sprintf(format, args...))
	}
	also := func(err error, where string) error {
		if statusOf(err) == http.StatusUnauthorized {
			return because(cause, "could-not-check: POST %s — %s (confirmed: GET %s also returned HTTP 401)", path, glReason(http.StatusUnauthorized), where)
		}
		return unclear("%s", err)
	}
	me, _, err := g.api().Users.CurrentUser()
	if err != nil {
		return also(g.fail("GET", user, err), user)
	}
	if me == nil {
		return unclear("GET %s returned no user", user)
	}
	list := glPath(repo, "/merge_requests/%d/approvals", number)
	approvals, _, err := g.api().MergeRequests.GetMergeRequestApprovals(repo.Slug(), number)
	if err != nil {
		return also(g.fail("GET", list, err), list)
	}
	if approvals == nil {
		approvals = &gitlab.MergeRequestApprovals{}
	}
	who := fmt.Sprintf("%s (id %d)", kit.StripControl(me.Username), me.ID)
	for _, a := range approvals.ApprovedBy {
		if a != nil && a.User != nil && a.User.ID == me.ID {
			if report != nil {
				report(fmt.Sprintf("already approved by %s — POST %s answered HTTP 401 because this identity's "+
					"approval already stands (GET %s lists it in approved_by); the credential is valid and "+
					"nothing was re-posted", who, path, list))
			}
			return nil
		}
	}
	return because(cause, "could-not-check: POST %s — not an eligible approver (HTTP 401): the credential "+
		"is valid (GET %s answered 200 as %s) and GET %s does not list that user in approved_by, so the instance "+
		"refuses this user's approval on this merge request (self-approval by an author or committer, a role below "+
		"Developer, or an approver set that excludes it) — rotating the token will not change this", path, user, who, list)
}

// A merge hold is a thread on the merge request that blocks the merge until it is resolved.
const (
	holdMark     = "assay-merge-hold: review pending — released by the reviewer's approve verdict at the current head"
	holdReleased = "assay-merge-hold: released"
	holdRearmed  = "assay-merge-hold: re-armed"
	holdHead     = "Head: "
)

func (g *GitLab) OpenMergeHold(repo Repo, number int) (string, error) {
	d, _, err := g.api().Discussions.CreateMergeRequestDiscussion(repo.Slug(), int64(number), &gitlab.CreateMergeRequestDiscussionOptions{Body: gitlab.Ptr(holdMark)})
	if err != nil {
		return "", g.fail("POST", glPath(repo, "/merge_requests/%d/discussions", number), err)
	}
	if d == nil || len(d.Notes) == 0 || d.Notes[0] == nil || !d.Notes[0].Resolvable {
		return "", unknown("could-not-check: the merge-hold marker thread opened on !%d in %s came back NOT resolvable — "+
			"the server cannot block the merge on it, so the gate this op exists to provide is not armed", number, repo.Slug())
	}
	return d.ID, nil
}

func (g *GitLab) ReadMergeHold(repo Repo, number int) (*MergeHold, error) {
	opt := &gitlab.ListMergeRequestDiscussionsOptions{}
	for page := int64(1); page <= glPagesMax; page++ {
		opt.ListOptions = gitlab.ListOptions{PerPage: perPage, Page: page}
		ds, resp, err := g.api().Discussions.ListMergeRequestDiscussions(repo.Slug(), int64(number), opt)
		if err != nil {
			return nil, g.fail("GET", glPath(repo, "/merge_requests/%d/discussions", number), err)
		}
		for _, d := range ds {
			if d == nil || len(d.Notes) == 0 || d.Notes[0] == nil || strings.TrimSpace(d.Notes[0].Body) != holdMark {
				continue
			}
			mark := d.Notes[0]
			if !mark.Resolved {
				return &MergeHold{State: HoldUnresolved, ID: d.ID}, nil
			}
			hold := &MergeHold{State: HoldResolved, ID: d.ID, ResolvedBy: mark.ResolvedBy.Username}
			for _, n := range d.Notes[1:] {
				if n == nil {
					continue
				}
				lines := strings.SplitN(n.Body+"\n", "\n", 3)
				head, ok := strings.CutPrefix(strings.TrimSpace(lines[1])+" ", holdHead)
				if ok && strings.TrimSpace(lines[0]) == holdReleased && SameActor(n.Author.Username, hold.ResolvedBy) {
					hold.Head = strings.TrimSpace(head)
				}
			}
			return hold, nil
		}
		if noMore(resp) {
			break
		}
	}
	return &MergeHold{State: HoldAbsent}, nil
}

func (g *GitLab) SetMergeHold(repo Repo, number int, in MergeHoldUpdate) error {
	hold, err := g.ReadMergeHold(repo, number)
	if err != nil {
		return err
	}
	if hold.State == HoldAbsent {
		return refuse("!%d in %s carries no merge-hold marker thread to release or re-arm — OpenMergeHold never ran, "+
			"or the change predates this control", number, repo.Slug())
	}
	thread := glPath(repo, "/merge_requests/%d/discussions/%s", number, hold.ID)
	resolve := func(done bool) error {
		_, _, err := g.api().Discussions.ResolveMergeRequestDiscussion(repo.Slug(), int64(number), hold.ID, &gitlab.ResolveMergeRequestDiscussionOptions{Resolved: &done})
		return err
	}
	reply := func(body string) error {
		_, _, err := g.api().Discussions.AddMergeRequestDiscussionNote(repo.Slug(), int64(number), hold.ID, &gitlab.AddMergeRequestDiscussionNoteOptions{Body: &body})
		return err
	}
	if in.Resolved {
		head := strings.TrimSpace(in.Head)
		if head == "" {
			return kit.Refused("SetMergeHold: releasing a merge-hold requires a non-empty Head")
		}
		if err := reply(holdReleased + "\n" + holdHead + head); err != nil {
			return g.fail("POST", thread+"/notes", err)
		}
		if err := resolve(true); err != nil {
			return because(err, "could-not-check: the released reply posted on !%d in %s's merge-hold thread, but resolving "+
				"the thread failed — the server-side gate is still UP with a reply recorded that claims "+
				"otherwise: %v", number, repo.Slug(), g.fail("PUT", thread, err))
		}
		return nil
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return kit.Refused("SetMergeHold: re-arming a merge-hold requires a non-empty Reason")
	}
	if err := resolve(false); err != nil {
		return g.fail("PUT", thread, err)
	}
	if err := reply(holdRearmed + "\n" + reason); err != nil {
		return because(err, "could-not-check: !%d in %s's merge-hold thread was re-armed (the server-side gate is back up), "+
			"but posting the re-arm reply failed — the state is correct, its record is not: %v", number, repo.Slug(), g.fail("POST", thread+"/notes", err))
	}
	return nil
}

func (g *GitLab) updateMR(repo Repo, iid int64, opts *gitlab.UpdateMergeRequestOptions) (*gitlab.MergeRequest, error) {
	mr, _, err := g.api().MergeRequests.UpdateMergeRequest(repo.Slug(), iid, opts)
	return mr, g.fail("PUT", glPath(repo, "/merge_requests/%d", iid), err)
}

func (g *GitLab) retitle(repo Repo, iid int64, title string) (*gitlab.MergeRequest, error) {
	mr, err := g.updateMR(repo, iid, &gitlab.UpdateMergeRequestOptions{Title: &title})
	if err != nil {
		return nil, err
	}
	return mr, whole(g, "PUT", glPath(repo, "/merge_requests/%d", iid), mr, nil)
}

func (g *GitLab) updateIssue(repo Repo, number int, opts *gitlab.UpdateIssueOptions) error {
	_, _, err := g.api().Issues.UpdateIssue(repo.Slug(), int64(number), opts)
	return g.fail("PUT", glPath(repo, "/issues/%d", number), err)
}

func (g *GitLab) MarkReadyForReview(id string) error {
	repo, iid, err := parseChangeID(id)
	if err != nil {
		return err
	}
	mr, err := g.mr(repo, iid)
	if err != nil {
		return err
	}
	title, marked := glUndraft(mr.Title)
	if !marked {
		return nil
	}
	if title == "" {
		return refuse("merge request !%d in %s has no title beyond its draft marker, so clearing the marker would "+
			"leave it untitled — retitle it before flipping it ready", iid, repo.Slug())
	}
	mr, err = g.retitle(repo, iid, title)
	if err == nil && mr.Draft {
		return unknown("could-not-check: merge request !%d in %s is still marked draft after clearing its title marker", iid, repo.Slug())
	}
	return err
}

func (g *GitLab) ConvertToDraft(id string) error {
	repo, iid, err := parseChangeID(id)
	if err != nil {
		return err
	}
	mr, err := g.mr(repo, iid)
	if err != nil || mr.Draft {
		return err
	}
	mr, err = g.retitle(repo, iid, "Draft: "+mr.Title)
	if err == nil && !mr.Draft {
		return unknown("could-not-check: merge request !%d in %s is still not a draft after adding its title marker", iid, repo.Slug())
	}
	return err
}

func (g *GitLab) FileIssue(repo Repo, in IssueInput) (*IssueRef, error) {
	is, _, err := g.api().Issues.CreateIssue(repo.Slug(), &gitlab.CreateIssueOptions{Title: &in.Title, Description: &in.Body})
	if err := whole(g, "POST", glPath(repo, "/issues"), is, err); err != nil {
		return nil, err
	}
	return &IssueRef{Number: int(is.IID), URL: is.WebURL}, nil
}

func (g *GitLab) CloseIssueTyped(repo Repo, number int, kind Target, reason string) error {
	if err := checkClose(repo, number, kind, reason); err != nil {
		return err
	}
	event := gitlab.Ptr("close")
	if kind == TargetChange {
		_, err := g.updateMR(repo, int64(number), &gitlab.UpdateMergeRequestOptions{StateEvent: event})
		return err
	}
	if reason != "" {
		if err := g.say(repo, number, TargetIssue, "closed as: "+reason); err != nil {
			return err
		}
	}
	return g.updateIssue(repo, number, &gitlab.UpdateIssueOptions{StateEvent: event})
}

func (g *GitLab) ReopenIssue(repo Repo, number int) error {
	return g.updateIssue(repo, number, &gitlab.UpdateIssueOptions{StateEvent: gitlab.Ptr("reopen")})
}

func (g *GitLab) EditChange(repo Repo, number int, in EditChangeInput) error {
	opts := &gitlab.UpdateMergeRequestOptions{}
	if in.Title != "" {
		opts.Title = &in.Title
	}
	if in.Body != "" {
		opts.Description = &in.Body
	}
	if in.Title == "" && in.Body == "" {
		return unknown("could-not-check: EditChange was asked to change neither the title nor the description of %s!%d — nothing to write", repo.Slug(), number)
	}
	_, err := g.updateMR(repo, int64(number), opts)
	return err
}

func (g *GitLab) DeleteRef(repo Repo, ref string) error {
	clean, err := RefPath(ref)
	if err != nil {
		return err
	}
	branch, ok := strings.CutPrefix(clean, "heads/")
	if !ok {
		return unknown("could-not-check: GitLab exposes no general ref-delete endpoint, so DeleteRef cannot serve %q — "+
			"only the \"heads/<branch>\" namespace maps (the Branches API); a ref held outside refs/heads "+
			"has no CE equivalent and is NOT reported released. A dispatch claim belongs at refs/heads/dispatch/<key> "+
			"(deskkit.ClaimRefPath), which IS inside that namespace", ref)
	}
	_, err = g.api().Branches.DeleteBranch(repo.Slug(), branch)
	return g.fail("DELETE", glPath(repo, "/repository/branches/%s", url.PathEscape(branch)), err)
}

func (g *GitLab) ApplyLabels(repo Repo, number int, change LabelChange) (*LabelOutcome, error) {
	err := change.requireTarget()
	if err == nil {
		err = g.ready()
	}
	if err == nil {
		err = change.check()
	}
	if err != nil {
		return nil, err
	}
	for _, l := range change.Add {
		opts := &gitlab.CreateLabelOptions{Name: &l.Name}
		if l.Color != "" {
			color := strings.TrimSpace(l.Color)
			if color != "" && color[0] != '#' {
				color = "#" + color
			}
			opts.Color = &color
		}
		if l.Description != "" {
			opts.Description = &l.Description
		}
		_, _, err := g.api().Labels.CreateLabel(repo.Slug(), opts)
		err = g.fail("POST", glPath(repo, "/labels"), err)
		if st := statusOf(err); err != nil && st != http.StatusConflict && st != http.StatusBadRequest {
			return nil, err
		}
	}
	add, remove, err := change.plan(func() ([]string, error) {
		read := g.change
		if change.Target == TargetIssue {
			read = g.issue
		}
		is, err := read(repo, number)
		if err != nil {
			return nil, err
		}
		return is.Labels, nil
	})
	if err != nil {
		return nil, err
	}
	if len(add)+len(remove) == 0 {
		return &LabelOutcome{}, nil
	}
	list := func(names []string) *gitlab.LabelOptions {
		if len(names) == 0 {
			return nil
		}
		return (*gitlab.LabelOptions)(&names)
	}
	if change.Target == TargetIssue {
		err = g.updateIssue(repo, number, &gitlab.UpdateIssueOptions{AddLabels: list(add), RemoveLabels: list(remove)})
	} else {
		_, err = g.updateMR(repo, int64(number), &gitlab.UpdateMergeRequestOptions{AddLabels: list(add), RemoveLabels: list(remove)})
	}
	if err != nil {
		return nil, err
	}
	return &LabelOutcome{Added: append([]string{}, add...), Removed: append([]string{}, remove...)}, nil
}

func (g *GitLab) WriteFile(repo Repo, in WriteFileInput) (*WriteFileResult, error) {
	return g.writeOver(repo, in, nil, nil)
}

func (in WriteFileInput) basedOn() string {
	if in.StartBranch != "" {
		return in.StartBranch
	}
	return in.Branch
}

// writeOver writes a file, over a version already read when p is given.
func (g *GitLab) writeOver(repo Repo, in WriteFileInput, p *gitlab.Project, prior *FileContent) (*WriteFileResult, error) {
	const only = " requires an atomic branch-head write precondition; this GitLab writer supports only file revisions"
	if in.Delete {
		return nil, unknown("a pinned removal" + only)
	}
	if in.ExpectedHead != "" {
		return nil, unknown("verified outcome" + only)
	}
	known := p != nil
	var err error
	if !known {
		if p, err = g.project(repo); err != nil {
			return nil, err
		}
	}
	if p.DefaultBranch != "" && in.Branch == p.DefaultBranch {
		return &WriteFileResult{DefaultBranchNotWritable: true}, nil
	}
	if !known {
		if prior, err = g.ReadFile(repo, ReadFileInput{File: in.File, Ref: in.basedOn()}); err != nil && !NotFound(err) {
			return nil, err
		}
	}
	exists, sha := prior != nil && prior.Exists, ""
	if exists {
		sha = prior.SHA
	}
	if err := in.checkVersion(exists, sha); err != nil {
		return nil, err
	}
	res, done, err := in.weigh(prior)
	if err != nil || done {
		return res, err
	}
	action := func(do gitlab.FileActionValue, file string, content []byte) *gitlab.CommitActionOptions {
		return &gitlab.CommitActionOptions{Action: &do, FilePath: &file, Content: gitlab.Ptr(base64.StdEncoding.EncodeToString(content)), Encoding: gitlab.Ptr("base64")}
	}
	entry := action(gitlab.FileCreate, in.File, in.Content)
	if exists {
		entry = action(gitlab.FileUpdate, in.File, in.Content)
		if sha != "" {
			entry.LastCommitID = &sha
		}
	}
	opt := &gitlab.CreateCommitOptions{Branch: &in.Branch, CommitMessage: &in.Message, Actions: []*gitlab.CommitActionOptions{entry}}
	if err := in.checkCompanions(); err != nil {
		return nil, err
	}
	extra, err := in.missing(g, repo, in.basedOn())
	if err != nil {
		return nil, err
	}
	for _, c := range extra {
		opt.Actions = append(opt.Actions, action(gitlab.FileCreate, c.File, c.Content))
	}
	if in.StartBranch != "" {
		opt.StartBranch = &in.StartBranch
	}
	c, _, err := g.api().Commits.CreateCommit(repo.Slug(), opt)
	if err := whole(g, "POST", glPath(repo, "/repository/commits"), c, err); err != nil {
		return nil, err
	}
	res.Changed, res.CommitSHA, res.ContentID = true, c.ID, c.ID
	return res, nil
}

func (g *GitLab) RunWorkflow(repo Repo, in RunWorkflowInput) (RunRef, error) {
	const file = ".gitlab-ci.yml"
	if wf := strings.TrimSpace(in.Workflow); wf != "" && wf != file {
		return RunRef{}, unknown("could-not-check: GitLab has one pipeline definition per project (%s), so workflow %q cannot be "+
			"selected — refusing rather than ignoring it; pass %q or nothing", file, kit.StripControl(wf), file)
	}
	ref, err := in.ref()
	if err != nil {
		return RunRef{}, err
	}
	if err := in.checkInputs(); err != nil {
		return RunRef{}, err
	}
	if err := g.ready(); err != nil {
		return RunRef{}, err
	}
	// A trigger token goes in the body and must not be sent as a login.
	cl, err := gitlab.NewAuthSourceClient(gitlab.Unauthenticated{}, g.options(g.transport())...)
	if err != nil {
		return RunRef{}, because(err, "cannot build GitLab trigger client")
	}
	opts := &gitlab.RunPipelineTriggerOptions{Ref: &ref, Token: &g.Token}
	if len(in.Inputs) > 0 {
		opts.Variables = in.Inputs
	}
	p, _, err := cl.PipelineTriggers.RunPipelineTrigger(repo.Slug(), opts)
	if err != nil {
		return RunRef{}, g.fail("POST", glPath(repo, "/trigger/pipeline"), err)
	}
	if p == nil || p.ID <= 0 {
		return RunRef{}, unknown("could-not-check: the trigger on %s answered without a pipeline id — the pipeline it started (if any) "+
			"cannot be named", repo.Slug())
	}
	return RunRef{ID: strconv.FormatInt(p.ID, 10), URL: p.WebURL}, nil
}

func (g *GitLab) ApproveGate(repo Repo, run RunRef, in ApproveGateInput) error {
	id, err := RunID(run)
	if err != nil {
		return err
	}
	gate, err := in.name()
	if err != nil {
		return err
	}
	const mismatch = "shape does not match what the read finds; refusing, and not trying the other shape"
	switch in.Shape {
	case GateManualJob:
		jobs, _, err := g.api().Jobs.ListPipelineJobs(repo.Slug(), id,
			&gitlab.ListJobsOptions{ListOptions: gitlab.ListOptions{PerPage: perPage}, Scope: &[]gitlab.BuildStateValue{gitlab.Manual}})
		if err != nil {
			return g.fail("GET", glPath(repo, "/pipelines/%d/jobs", id), err)
		}
		var hits []int64
		var all []string
		for _, j := range jobs {
			if j != nil && j.Status == string(gitlab.Manual) {
				if all = append(all, j.Name); j.Name == gate {
					hits = append(hits, j.ID)
				}
			}
		}
		if len(hits) != 1 {
			return unknown("could-not-check: pipeline %d on %s has %d manual jobs named %q (its manual jobs: %s) — the declared %q "+mismatch,
				id, repo.Slug(), len(hits), gate, quoted(all), GateManualJob)
		}
		_, _, err = g.api().Jobs.PlayJob(repo.Slug(), hits[0], nil)
		return g.fail("POST", glPath(repo, "/jobs/%d/play", hits[0]), err)
	case GateEnvironment:
		ds, _, err := g.api().Deployments.ListProjectDeployments(repo.Slug(), &gitlab.ListProjectDeploymentsOptions{
			ListOptions: gitlab.ListOptions{PerPage: perPage}, Environment: &gate, Status: gitlab.Ptr("blocked")})
		if err != nil {
			return g.fail("GET", glPath(repo, "/deployments"), err)
		}
		var hits []int64
		for _, d := range ds {
			if d != nil && d.Deployable.Pipeline.ID == id && (d.Environment == nil || d.Environment.Name == gate) {
				hits = append(hits, d.ID)
			}
		}
		if len(hits) != 1 {
			return unknown("could-not-check: pipeline %d on %s has %d blocked deployments to environment %q — the declared %q "+mismatch,
				id, repo.Slug(), len(hits), gate, GateEnvironment)
		}
		_, err = g.api().Deployments.ApproveOrRejectProjectDeployment(repo.Slug(), hits[0],
			&gitlab.ApproveOrRejectProjectDeploymentOptions{Status: gitlab.Ptr(gitlab.DeploymentApprovalStatusApproved)})
		return g.fail("POST", glPath(repo, "/deployments/%d/approval", hits[0]), err)
	case "":
		return unknown("could-not-check: GitLab has two gate shapes (%q, %q) and no endpoint that unifies them, and no shape "+
			"was stated for %s — declare it in the run-credential binding; refusing to guess", GateManualJob, GateEnvironment, repo.Slug())
	}
	return unknown("could-not-check: %q is not a GitLab gate shape", in.Shape)
}

func (g *GitLab) RetryRun(repo Repo, run RunRef) error {
	id, err := RunID(run)
	if err != nil {
		return err
	}
	jobs, err := g.jobs(repo, id)
	if err != nil {
		return err
	}
	var done []string
	failed := false
	for _, j := range jobs {
		if j.Status != string(gitlab.Failed) {
			continue
		}
		failed = true
		if _, _, err := g.api().Jobs.RetryJob(repo.Slug(), j.ID); err != nil {
			e := *g.fail("POST", glPath(repo, "/jobs/%d/retry", j.ID), err).(*kit.DeskError)
			e.Msg = fmt.Sprintf("retrying job %s failed after retrying %d job(s) (%s): ", strconv.Quote(kit.StripControl(j.Name)), len(done), quoted(done)) + e.Msg
			return &e
		}
		done = append(done, j.Name)
	}
	if !failed {
		return unknown("could-not-check: pipeline %d on %s has no failed job to retry — nothing was written", id, repo.Slug())
	}
	return nil
}
