package deskkit

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	gitlab "gitlab.com/gitlab-org/api/client-go"
)

// StandaloneCommentReaction adds one reaction to a single conversation comment
// on a change, at the change's reviewed head.
type StandaloneCommentReaction struct {
	Number int
	Head   string
	// CommentID is the comment's DatabaseID as Comments returns it: a GitHub
	// issue comment id or a GitLab merge request note id.
	CommentID int64
	// Content is one of the reactions AddReaction admits. +1 and -1 are refused.
	Content       string
	MaxVisibility string // operator-authorized private, internal or public
}

// errCommentNotOnChange refuses a GitHub comment id that names a comment on
// another issue or pull request of the same repository.
var errCommentNotOnChange = errors.New("comment is not on this change")

// AddCommentReaction reacts to one comment on a change after the same
// publication guard as AddReaction. A reaction this identity already gave on
// that comment counts as success.
func (c *StandaloneChanges) AddCommentReaction(in StandaloneCommentReaction) error {
	award, admitted := standaloneReactionAwards[in.Content]
	audit := StandaloneAuditRecord{Operation: AuditOpCommentReaction, Number: in.Number, Head: in.Head, CommentID: in.CommentID}
	return c.publishToChange(standaloneChangeWrite{
		number: in.Number, head: in.Head, maxVisibility: in.MaxVisibility,
		validate: func() error {
			if !admitted {
				return errors.New("reaction must be one of laugh, confused, heart, hooray, rocket or eyes")
			}
			if in.CommentID < 1 {
				return errors.New("comment id must be positive")
			}
			return nil
		},
		refused: c.singleRefusal(audit),
		write: func() error {
			var err error
			switch f := c.forge.(type) {
			case *GitHubForge:
				err = f.addNoteReaction(c.repo, in.Number, in.CommentID, in.Content)
			case *GitLabForge:
				err = f.addNoteAward(c.repo, in.Number, in.CommentID, award)
			default:
				return errors.New("forge cannot add a comment reaction")
			}
			if errors.Is(err, errCommentNotOnChange) {
				audit.Result, audit.Reason = AuditRefused, auditReason(err)
				c.record(audit)
				return err
			}
			if err != nil {
				err = standaloneOperationError("add comment reaction", err)
				audit.Result, audit.Reason = AuditFailed, auditReason(err)
				c.record(audit)
				return err
			}
			audit.Result = AuditPosted
			c.record(audit)
			return nil
		},
	})
}

// addNoteReaction posts one reaction to a pull request conversation comment.
// The comments reactions endpoint is scoped to the repository, not the pull
// request, so a read first checks that the comment belongs to this change.
// GitHub answers 201 for a new reaction and 200 with the existing one when this
// identity already gave it, so both are success.
func (g *GitHubForge) addNoteReaction(repo ForgeRepo, number int, comment int64, content string) error {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return Refused("comment reaction is outside the admitted repository")
	}
	path := fmt.Sprintf("/repos/%s/%s/issues/comments/%d", repo.Owner, repo.Name, comment)
	var found struct {
		ID       int64  `json:"id"`
		IssueURL string `json:"issue_url"`
	}
	if err := g.doJSON(http.MethodGet, path, nil, &found); err != nil {
		return err
	}
	owner := fmt.Sprintf("/repos/%s/%s/issues/%d", repo.Owner, repo.Name, number)
	if found.ID != comment || !strings.HasSuffix(strings.ToLower(found.IssueURL), strings.ToLower(owner)) {
		return errCommentNotOnChange
	}
	var out struct {
		ID      int64  `json:"id"`
		Content string `json:"content"`
	}
	if err := g.doJSON(http.MethodPost, path+"/reactions", map[string]string{"content": content}, &out); err != nil {
		return err
	}
	if out.ID < 1 || out.Content != content {
		return Unverifiable("forge did not confirm the reaction", nil)
	}
	return nil
}

// addNoteAward awards one emoji on a merge request note. GitLab refuses a
// repeat award from the same user with a 404, the same status it uses for a
// missing or deleted note. A refused award therefore counts as success only
// when a read of the note's awards shows this user's award of that name.
func (g *GitLabForge) addNoteAward(repo ForgeRepo, number int, note int64, name string) error {
	if g.onlyRepo != "" && !strings.EqualFold(g.onlyRepo, repo.Slug()) {
		return Refused("comment reaction is outside the admitted repository")
	}
	cl, err := g.client()
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d/notes/%d/award_emoji", g.projectPath(repo), number, note)
	award, _, perr := cl.AwardEmoji.CreateMergeRequestAwardEmojiOnNote(repo.Slug(), int64(number), note,
		&gitlab.CreateAwardEmojiOptions{Name: name})
	if perr == nil {
		if award == nil || award.ID < 1 || award.Name != name {
			return Unverifiable("forge did not confirm the award", nil)
		}
		return nil
	}
	mapped := g.mapErr(http.MethodPost, path, perr)
	var api *ForgeAPIError
	if !errors.As(mapped, &api) || (api.Status != http.StatusNotFound && api.Status != http.StatusConflict &&
		api.Status != http.StatusUnprocessableEntity) {
		return mapped
	}
	user, _, uerr := cl.Users.CurrentUser()
	if uerr != nil || user == nil || user.ID < 1 {
		return mapped
	}
	awards, _, lerr := cl.AwardEmoji.ListMergeRequestAwardEmojiOnNote(repo.Slug(), int64(number), note,
		&gitlab.ListAwardEmojiOptions{ListOptions: gitlab.ListOptions{PerPage: 100}})
	if lerr != nil {
		return mapped
	}
	for _, a := range awards {
		if a != nil && a.Name == name && a.User.ID == user.ID {
			return nil
		}
	}
	return mapped
}
