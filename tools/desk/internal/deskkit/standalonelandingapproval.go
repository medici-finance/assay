package deskkit

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// standalonelandingapproval.go: an approval of exactly one commit.
//
// GitHub keeps the commit with each review. GitLab checks a commit when it is given one with an approval, but what it shows
// afterwards is only who approved, and such an approval can outlive a push. So here an approval counts on GitLab only if
//
//   - the merge request is at the commit, and its newest version is that commit,
//   - the account is among those who approve now, and not since before that version, where GitLab tells the time (18.4),
//   - the account itself wrote down which commit it approves, in the note that brings the text of the approval.
//
// The last one is needed because GitLab compares the commit first and records the approval a moment later. A push in between can
// leave an approval that is younger than the new version and was given for the old one.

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

// Approved reports whether the account has an approval of exactly this commit. In doubt it says no. It doesn't look whether the change
// is open, comes from a fork or goes to main.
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
		since, err := c.gitlabStands(ctx, n, login)
		if err != nil || since == nil || p.SHA != sha {
			return false, err
		}
		came, err := c.gitlabCame(ctx, n, sha)
		if err != nil || came == nil || since.Before(*came) {
			return false, err
		}
		return c.gitlabNoted(ctx, n, sha, login, *came)
	}
	found := false
	err := landingList(ctx, c, c.change(n)+"/reviews", url.Values{}, nil, func(r landingReview) bool {
		// GitHub lists the oldest first and still shows an approval that the account took back with a later review.
		switch {
		case !strings.EqualFold(r.User.Login, login):
		case r.State == "APPROVED" && r.Commit == sha:
			found = true
		case !slices.Contains([]string{"APPROVED", "COMMENTED", "PENDING"}, r.State): // also one that nobody knows
			found = false
		}
		return false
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

// since tells when the account's approval was given, nil when it has none. A GitLab that names no time gets the benefit of the
// doubt here: then the note alone says for which commit it was.
func (a gitlabApprovals) since(login string) *time.Time {
	for _, by := range a.By {
		if strings.EqualFold(by.User.Username, login) {
			if by.At == nil {
				return &endOfTime
			}
			return by.At
		}
	}
	return nil
}

var endOfTime = time.Unix(1<<40, 0)

// gitlabStands asks whether the account approves the merge request now, of whatever commit.
func (c *StandaloneLanding) gitlabStands(ctx context.Context, n int, login string) (*time.Time, error) {
	var approvals gitlabApprovals
	_, err := c.send(ctx, http.MethodGet, c.change(n)+"/approvals", nil, nil, &approvals)
	switch s := landingStatus(err); {
	case s == http.StatusNotFound || s == http.StatusForbidden, err == nil && approvals.By == nil:
		return nil, &landingError{kind: ErrStandaloneRefused, status: s, text: fmt.Sprintf(
			"this GitLab doesn't show approvals of merge request %d to this account (HTTP %d), so nobody can tell whether it is approved", n, cmp.Or(s, http.StatusOK))}
	case err != nil:
		return nil, err
	}
	return approvals.since(login), nil
}

// gitlabCame tells when the newest version of the merge request came, nil when that isn't this commit. GitLab works a push off some
// seconds later, and until then shows the old version, or none right after opening.
func (c *StandaloneLanding) gitlabCame(ctx context.Context, n int, sha string) (*time.Time, error) {
	var versions []struct {
		Head string     `json:"head_commit_sha"`
		At   *time.Time `json:"created_at"`
	}
	_, err := c.send(ctx, http.MethodGet, c.change(n)+"/versions", url.Values{"per_page": {"1"}}, nil, &versions)
	if err != nil || len(versions) == 0 || versions[0].Head != sha {
		return nil, err
	}
	return versions[0].At, nil
}

// gitlabNoted looks for the account's own note about this commit, among those that came after it.
func (c *StandaloneLanding) gitlabNoted(ctx context.Context, n int, sha, login string, came time.Time) (found bool, err error) {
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
	err = landingList(ctx, c, c.change(n)+"/notes", q, nil, func(m note) bool {
		older := m.At.Before(came)
		// Only the end counts: the text before it may come from somebody else.
		found = !older && !m.System && strings.EqualFold(m.Author.Username, login) && strings.HasSuffix("\n"+strings.TrimSpace(m.Body), mark)
		return found || older
	})
	return found && err == nil, err
}

// Approve gives an approval of exactly this commit, with a text. It neither scans the text nor looks at who can see the repository, and
// doesn't look whether the change is open, comes from a fork or goes to main: all that is up to the caller.
func (c *StandaloneLanding) Approve(ctx context.Context, n int, sha, body string) error {
	if err := landingCommit(n, sha); err != nil {
		return err
	}
	p, err := c.read(ctx, n)
	if err != nil {
		return err
	}
	if p.at() != sha {
		return c.moved(ctx, p, sha)
	}
	if c.kind == ForgeGitLab {
		return c.gitlabApprove(ctx, p, sha, body)
	}
	// A push that comes now isn't noticed: GitHub takes a review of an older commit. The review keeps the commit, so it only counts there.
	var got landingReview
	_, err = c.send(ctx, http.MethodPost, c.change(n)+"/reviews", nil, map[string]string{"event": "APPROVE", "commit_id": sha, "body": body}, &got)
	if err == nil && (got.State != "APPROVED" || got.Commit != sha) {
		return landingDoubt("the review of change %d came back as no approval, or of another commit", n)
	}
	return err
}

// gitlabApprove takes more than one request, and each one is only sent after the one before was answered. An older approval of the
// account has to go first: GitLab takes no second one. Breaking off at any point leaves an approval that Approved doesn't count, and
// a repeat puts it right without a second note.
func (c *StandaloneLanding) gitlabApprove(ctx context.Context, p landingChange, sha, body string) error {
	n := p.IID
	came, err := c.gitlabCame(ctx, n, sha)
	if err != nil {
		return err
	}
	if came == nil {
		return landingDoubt("GitLab has not worked off the push to merge request %d yet: look again", n)
	}
	me, err := c.gitlabSelf(ctx)
	if err != nil {
		return err
	}
	since, err := c.gitlabStands(ctx, n, me.Login)
	if err != nil {
		return err
	}
	noted, err := c.gitlabNoted(ctx, n, sha, me.Login, *came)
	if err != nil || noted && since != nil && !since.Before(*came) {
		return err
	}
	if since != nil {
		if _, err := c.send(ctx, http.MethodPost, c.change(n)+"/unapprove", nil, nil, nil); err != nil && landingStatus(err) != http.StatusNotFound {
			return err
		}
	}
	var got gitlabApprovals
	_, err = c.send(ctx, http.MethodPost, c.change(n)+"/approve", nil, map[string]string{"sha": sha}, &got)
	switch landingStatus(err) {
	case http.StatusConflict:
		why := c.moved(ctx, p, sha)
		var doubt *landingError
		if errors.As(why, &doubt) && doubt.looked && !strings.Contains(err.Error(), "SHA does not match") {
			return err // the commit isn't what GitLab objects to, so looking again wouldn't help
		}
		return why
	case http.StatusUnauthorized:
		return c.gitlabNoApprover(ctx, n, err)
	}
	if err != nil {
		return err
	}
	if got.since(me.Login) == nil {
		return landingDoubt("GitLab took the approval of merge request %d, but doesn't list it", n)
	}
	if noted {
		return nil
	}
	var note struct {
		ID int64 `json:"id"`
	}
	text := gitlabPlainText(strings.TrimSpace(body + "\n\n" + fmt.Sprintf(landingApprovalMark, sha)))
	_, err = c.send(ctx, http.MethodPost, c.change(n)+"/notes", nil, map[string]string{"body": text}, &note)
	var failed *landingError
	if errors.As(err, &failed) {
		failed.text = "the approval is given, but not the note with its text and commit, so it doesn't count: " + failed.text
	}
	if err == nil && note.ID == 0 {
		return landingDoubt("GitLab gave no number for the note on merge request %d", n)
	}
	return err
}

// moved sorts out why a change isn't at the commit. For some seconds after a push it can still show the old one, though
// the branch is there already. Only when the branch is elsewhere has it moved.
func (c *StandaloneLanding) moved(ctx context.Context, p landingChange, sha string) error {
	if !c.ownBranch(p) {
		return &landingError{looked: true, text: fmt.Sprintf("change %d comes from a fork and is not at %s", p.number(), sha)}
	}
	at, err := c.Ref(ctx, p.branch())
	if err != nil {
		return err
	}
	if at == sha {
		return &landingError{looked: true, text: fmt.Sprintf("the forge has not worked off the push to change %d yet: look again", p.number())}
	}
	return &landingError{kind: ErrStandaloneMoved, text: fmt.Sprintf("the branch of change %d is not at %s", p.number(), sha)}
}

// Who asks the forge whose credential this is, and when it ends. On GitHub only a user has an account to ask for: the credential of
// an App is refused.
func (c *StandaloneLanding) Who(ctx context.Context) (StandaloneLandingAccount, error) {
	if c.kind == ForgeGitLab {
		me, err := c.gitlabSelf(ctx)
		if err != nil {
			return me, err
		}
		var self struct {
			Ends string `json:"expires_at"`
		}
		_, err = c.sendTo(ctx, http.MethodGet, "personal_access_tokens/self", nil, nil, &self)
		if errors.Is(err, ErrStandaloneRefused) { // another kind of token, or one that may not ask
			return me, nil
		}
		me.Ends, _ = time.Parse(time.DateOnly, self.Ends) // it ends at midnight UTC, when that day begins
		return me, err
	}
	var me struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
	}
	h, err := c.sendTo(ctx, http.MethodGet, "/user", nil, nil, &me)
	if err == nil && (me.Login == "" || me.ID <= 0) {
		err = landingDoubt("GitHub doesn't say whose credential this is")
	}
	if err != nil {
		return StandaloneLandingAccount{}, err
	}
	who := StandaloneLandingAccount{Login: me.Login, Number: me.ID}
	for _, layout := range []string{"2006-01-02 15:04:05 MST", "2006-01-02 15:04:05 -0700"} {
		if t, err := time.Parse(layout, h.Get("Github-Authentication-Token-Expiration")); err == nil {
			who.Ends = t
		}
	}
	return who, nil
}

func (c *StandaloneLanding) gitlabSelf(ctx context.Context) (StandaloneLandingAccount, error) {
	var me struct {
		Username string `json:"username"`
		ID       int64  `json:"id"`
	}
	_, err := c.sendTo(ctx, http.MethodGet, "user", nil, nil, &me)
	if err == nil && (me.Username == "" || me.ID <= 0) {
		err = landingDoubt("GitLab doesn't say whose credential this is")
	}
	if err != nil {
		return StandaloneLandingAccount{}, err
	}
	return StandaloneLandingAccount{Login: me.Username, Number: me.ID}, nil
}

// gitlabNoApprover finds out what a 401 to an approval means: GitLab gives it for a bad credential, for an account that may not
// approve this change, and for one that has done so already.
func (c *StandaloneLanding) gitlabNoApprover(ctx context.Context, n int, was error) error {
	me, err := c.gitlabSelf(ctx)
	if err != nil {
		return was
	}
	if since, err := c.gitlabStands(ctx, n, me.Login); err != nil || since != nil {
		return landingDoubt("merge request %d was approved by somebody with the same account meanwhile: look again", n)
	}
	return &landingError{kind: ErrStandaloneRefused, status: http.StatusUnauthorized, text: fmt.Sprintf(
		"GitLab accepts the credential, but not its approval of merge request %d: it is merged, the account's role is too low, "+
			"it may not approve its own, or an approval needs a password", n)}
}
