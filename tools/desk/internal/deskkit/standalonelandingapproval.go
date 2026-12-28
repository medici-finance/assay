package deskkit

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// standalonelandingapproval.go: an approval of exactly one commit.
//
// GitHub keeps the commit with each review. GitLab checks a commit when it is given one with an approval, but what it shows
// afterwards is only who approved. On most settings such an approval outlives a push. So here an approval counts on GitLab only if
//
//   - the merge request is at the commit, and its newest version is that commit,
//   - the account is among those who approve now, and not since before that version, where GitLab tells the time (18.4),
//   - the account itself wrote down, after GitLab had accepted its approval of this very commit, which commit it was.
//
// The last one is needed because GitLab compares the commit first and records the approval a moment later. A push in between
// leaves an approval that is younger than the new version and was given for the old one. The system note "approved this merge
// request" can't tell either: GitLab writes it later, from a queue.

const landingApprovalMark = "<!-- assay:approved-commit %s -->"

func landingCommit(n int, sha string) error {
	if n <= 0 || !standaloneSHAPattern.MatchString(sha) {
		return fmt.Errorf("an approval needs a change number and a full commit id, not %d and %q", n, sha)
	}
	return nil
}

type landingReview struct {
	State  string `json:"state"`
	Commit string `json:"commit_id"`
	User   struct {
		Login string `json:"login"`
	} `json:"user"`
}

// Approved reports whether the account has an approval of exactly this commit. In doubt it says no.
func (c *StandaloneLanding) Approved(ctx context.Context, n int, sha, login string) (bool, error) {
	if err := landingCommit(n, sha); err != nil {
		return false, err
	}
	if login == "" {
		return false, errors.New("whose approval?")
	}
	if c.kind == ForgeGitLab {
		p, err := c.read(ctx, n)
		if err != nil {
			return false, err
		}
		state, err := c.gitlabApproval(ctx, p, sha, login)
		return state == approvesCommit, err
	}
	found := false
	err := landingList(ctx, c, c.change(n)+"/reviews", url.Values{}, nil, func(r landingReview) bool {
		found = r.State == "APPROVED" && r.Commit == sha && strings.EqualFold(r.User.Login, login)
		return found
	})
	return found && err == nil, err
}

type gitlabApprovals struct {
	By []struct {
		User struct {
			Username string `json:"username"`
		} `json:"user"`
		At *time.Time `json:"approved_at"`
	} `json:"approved_by"`
}

func (a gitlabApprovals) of(login string) (state gitlabApprovalState, at *time.Time) {
	for _, by := range a.By {
		if strings.EqualFold(by.User.Username, login) {
			state, at = approvesSomething, by.At
		}
	}
	return state, at
}

type gitlabApprovalState int

const (
	approvesNothing gitlabApprovalState = iota
	approvesSomething
	approvesCommit
)

func (c *StandaloneLanding) gitlabApproval(ctx context.Context, p landingChange, sha, login string) (gitlabApprovalState, error) {
	var approvals gitlabApprovals
	path := c.change(p.IID)
	_, err := c.send(ctx, http.MethodGet, path+"/approvals", nil, nil, &approvals)
	switch s := landingStatus(err); {
	case s == http.StatusNotFound || s == http.StatusForbidden, err == nil && approvals.By == nil:
		return approvesNothing, &landingError{kind: ErrStandaloneRefused, status: s, cause: err, text: fmt.Sprintf(
			"this GitLab doesn't show approvals of merge request %d to this account (HTTP %d), so nobody can tell whether it is approved", p.IID, cmp.Or(s, http.StatusOK))}
	case err != nil:
		return approvesNothing, err
	}
	state, at := approvals.of(login)
	if state == approvesNothing || p.SHA != sha {
		return state, nil
	}
	var versions []struct {
		Head string     `json:"head_commit_sha"`
		At   *time.Time `json:"created_at"`
	}
	if _, err := c.send(ctx, http.MethodGet, path+"/versions", url.Values{"per_page": {"1"}}, nil, &versions); err != nil {
		return state, err
	}
	if len(versions) == 0 || versions[0].Head != sha || versions[0].At == nil || at != nil && at.Before(*versions[0].At) {
		return state, nil
	}
	type note struct {
		Body   string `json:"body"`
		System bool   `json:"system"`
		Author struct {
			Username string `json:"username"`
		} `json:"author"`
		At time.Time `json:"created_at"`
	}
	mark := "\n" + fmt.Sprintf(landingApprovalMark, sha)
	q := url.Values{"order_by": {"created_at"}, "sort": {"desc"}}
	err = landingList(ctx, c, path+"/notes", q, nil, func(n note) bool {
		if n.At.Before(*versions[0].At) {
			return true // everything from here on is older than the commit's own arrival
		}
		// Only the end counts: the text before it may come from somebody else.
		if !n.System && strings.EqualFold(n.Author.Username, login) && strings.HasSuffix("\n"+strings.TrimSpace(n.Body), mark) {
			state = approvesCommit
			return true
		}
		return false
	})
	if err != nil {
		return approvesSomething, err
	}
	return state, nil
}

// Approve gives an approval of exactly this commit, with a text.
func (c *StandaloneLanding) Approve(ctx context.Context, n int, sha, body string) error {
	if err := landingCommit(n, sha); err != nil {
		return err
	}
	if c.kind == ForgeGitLab {
		return c.gitlabApprove(ctx, n, sha, body)
	}
	var got landingReview
	_, err := c.send(ctx, http.MethodPost, c.change(n)+"/reviews", nil, map[string]string{"event": "APPROVE", "commit_id": sha, "body": body}, &got)
	if err == nil && (got.State != "APPROVED" || got.Commit != sha) {
		return landingDoubt("the review of change %d came back as %q of %q", n, StripControl(got.State), StripControl(got.Commit))
	}
	return err
}

// gitlabApprove takes more than one request, and each one is only sent after the one before was answered. An older approval of the
// account has to go first: GitLab takes no second one. Breaking off at any point leaves an approval that Approved doesn't count.
func (c *StandaloneLanding) gitlabApprove(ctx context.Context, n int, sha, body string) error {
	p, err := c.read(ctx, n)
	if err != nil {
		return err
	}
	if p.SHA == "" {
		return landingDoubt("GitLab has not prepared merge request %d yet: look again", n)
	}
	moved := &landingError{kind: ErrStandaloneMoved, text: fmt.Sprintf("merge request %d is no longer at %s", n, sha)}
	if p.SHA != sha {
		return moved
	}
	me, err := c.gitlabSelf(ctx)
	if err != nil {
		return err
	}
	state, err := c.gitlabApproval(ctx, p, sha, me)
	if err != nil || state == approvesCommit {
		return err
	}
	var got gitlabApprovals
	var note struct {
		ID int64 `json:"id"`
	}
	if state == approvesSomething {
		if _, err := c.send(ctx, http.MethodPost, c.change(n)+"/unapprove", nil, nil, nil); err != nil && landingStatus(err) != http.StatusNotFound {
			return err
		}
	}
	_, err = c.send(ctx, http.MethodPost, c.change(n)+"/approve", nil, map[string]string{"sha": sha}, &got)
	switch landingStatus(err) {
	case http.StatusConflict:
		return moved
	case http.StatusUnauthorized:
		return c.gitlabNoApprover(ctx, p, sha, err)
	}
	if err != nil {
		return err
	}
	if state, _ := got.of(me); state == approvesNothing {
		return landingDoubt("GitLab took the approval of merge request %d, but doesn't list %s", n, StripControl(me))
	}
	text := strings.TrimSpace(gitlabPlainText(body) + "\n\n" + fmt.Sprintf(landingApprovalMark, sha))
	_, err = c.send(ctx, http.MethodPost, c.change(n)+"/notes", nil, map[string]string{"body": text}, &note)
	var failed *landingError
	if errors.As(err, &failed) {
		failed.text = "the approval is given, but not the note that says for which commit, so it doesn't count: " + failed.text
	}
	if err == nil && note.ID == 0 {
		return landingDoubt("GitLab gave no number for the note on merge request %d", n)
	}
	return err
}

func (c *StandaloneLanding) gitlabSelf(ctx context.Context) (string, error) {
	var me struct {
		Username string `json:"username"`
	}
	if _, err := c.sendTo(ctx, http.MethodGet, "user", nil, nil, &me); err != nil {
		return "", err
	}
	if me.Username == "" {
		return "", landingDoubt("GitLab doesn't say whose credential this is")
	}
	return me.Username, nil
}

// gitlabNoApprover finds out what a 401 to an approval means: GitLab gives it for a bad credential, for an account that may not
// approve this change, and for one that has done so already.
func (c *StandaloneLanding) gitlabNoApprover(ctx context.Context, p landingChange, sha string, was error) error {
	me, err := c.gitlabSelf(ctx)
	if err != nil {
		return was
	}
	if state, err := c.gitlabApproval(ctx, p, sha, me); err != nil || state != approvesNothing {
		return landingDoubt("merge request %d was approved by somebody with the same account meanwhile: look again", p.IID)
	}
	return &landingError{kind: ErrStandaloneRefused, status: http.StatusUnauthorized, text: fmt.Sprintf(
		"GitLab accepts the credential of %s, but not its approval of merge request %d: the author's own approval, a role below Developer, "+
			"an approval that asks for a password, or a merge request that is merged", StripControl(me), p.IID)}
}
