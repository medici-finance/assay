package deskkit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/forgeread/adapters"
)

// StandaloneIssue is one issue read through the standalone client. Digest is
// IssueDigest(Title, Body); PublishIssueComment binds a comment to it.
type StandaloneIssue struct {
	Number int               `json:"number"`
	State  string            `json:"state"`
	Title  string            `json:"title"`
	Body   string            `json:"body"`
	Author StandaloneAccount `json:"author"`
	// CreatedAt and UpdatedAt are RFC 3339 as the forge reports them; empty when it reported none.
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
	URL       string `json:"url"`
	// Confidential is GitLab's confidential-issue flag. It is always false on GitHub.
	Confidential bool   `json:"confidential"`
	Digest       string `json:"digest"`
}

// StandaloneIssuePublication is the input to PublishIssueComment.
type StandaloneIssuePublication struct {
	Number int
	// Digest is IssueDigest of the title and body the comment answers, taken when the
	// issue was read. The comment is refused when the issue no longer has that digest.
	Digest        string
	Body          string
	MaxVisibility string // operator-authorized private, internal or public
	// AlreadyPosted records a prior success under IssueCommentKey(Number, Digest, Body).
	// The caller serializes the lookup and records successful writes.
	AlreadyPosted       bool
	HumanLogins         []string
	PrivateRepositories []string
	WithheldIdentifiers []string
}

var standaloneDigestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

// IssueDigest is the SHA-256 of an issue's title and body, each length-prefixed so
// that no split of the same bytes between the two fields gives the same digest.
func IssueDigest(title, body string) string {
	sum := sha256.Sum256([]byte("assay-issue-v1\x00" + strconv.Itoa(len(title)) + ":" + title +
		strconv.Itoa(len(body)) + ":" + body))
	return hex.EncodeToString(sum[:])
}

// IssueCommentKey is the receipt key for one issue comment answering one issue digest.
func IssueCommentKey(number int, digest, body string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{"assay-issue-comment-v1", strconv.Itoa(number), digest, body}, "\x00")))
	return hex.EncodeToString(sum[:12])
}

// Issue reads one issue. A pull request or merge request number is refused: on GitHub the
// read reports which kind the number is, and on GitLab only the issue endpoint is asked.
func (c *StandaloneChanges) Issue(number int) (StandaloneIssue, error) {
	if number < 1 {
		return StandaloneIssue{}, errors.New("issue number must be positive")
	}
	iss, err := c.forge.GetIssueTyped(c.repo, number, TargetIssue)
	if err != nil {
		return StandaloneIssue{}, standaloneOperationError("read issue", err)
	}
	if iss == nil {
		return StandaloneIssue{}, errors.New("forge returned a mismatched or incomplete issue")
	}
	if iss.IsPullRequest {
		return StandaloneIssue{}, errors.New("number names a pull request, not an issue")
	}
	if iss.Number != number || iss.URL != fmt.Sprintf("%s%d", c.issueURL, number) {
		return StandaloneIssue{}, errors.New("forge returned a mismatched or incomplete issue")
	}
	return StandaloneIssue{
		Number: iss.Number, State: strings.ToLower(iss.State), Title: iss.Title, Body: iss.Body,
		Author: standaloneAccount(iss.Author), CreatedAt: iss.CreatedAt, UpdatedAt: iss.UpdatedAt,
		URL: iss.URL, Confidential: iss.Confidential, Digest: IssueDigest(iss.Title, iss.Body),
	}, nil
}

// IssuesUpdatedSince reads the issues updated at or after q.Since in every lifecycle state.
// Pull and merge requests are not included. Store ObservedUpTo as the next Since only when
// the result is complete; an Incomplete result has a zero ObservedUpTo and must not move a
// stored bound. Records carry no comments and no confidential flag: read the issue with
// Issue before acting on it.
func (c *StandaloneChanges) IssuesUpdatedSince(ctx context.Context, q adapters.UpdateQuery) (adapters.IssueUpdates, error) {
	source, err := NewMirrorReadSource(c.forge, ForgeResolution{Kind: c.kind, Repo: c.repo})
	if err != nil {
		return adapters.IssueUpdates{}, standaloneOperationError("list updated issues", err)
	}
	read, err := source.Read(ctx, MirrorIssues, q)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return adapters.IssueUpdates{}, ctxErr
		}
		return adapters.IssueUpdates{}, standaloneOperationError("list updated issues", err)
	}
	return adapters.IssueUpdates{UpdateCoverage: read.UpdateCoverage, Records: read.Issues}, nil
}

// IssueComments reads an issue's whole conversation, oldest first. GitLab system notes and
// internal notes are left out. The number is first read as an issue, so a pull request or
// merge request number is refused before its conversation is asked for.
func (c *StandaloneChanges) IssueComments(number int) ([]StandaloneChangeComment, error) {
	if _, err := c.Issue(number); err != nil {
		return nil, err
	}
	rows, err := c.forge.ListCommentsTyped(c.repo, number, TargetIssue)
	if err != nil {
		return nil, standaloneOperationError("list issue comments", err)
	}
	out := make([]StandaloneChangeComment, 0, len(rows))
	for _, row := range rows {
		if row.Internal {
			continue
		}
		out = append(out, StandaloneChangeComment{row.Author.ID, row.Author.Type, row.DatabaseID, row.URL, row.CreatedAt, row.UpdatedAt, row.Body})
	}
	return out, nil
}

// PublishIssueComment posts a comment on an issue. Before the write it checks, in order:
// the digest and body are well formed, the live repository visibility is inside
// MaxVisibility, the body passes the publication scans, and a fresh read shows the issue
// open, not confidential, and still at Digest. A receipt the caller holds is accepted only
// after the same checks pass.
func (c *StandaloneChanges) PublishIssueComment(in StandaloneIssuePublication) error {
	audit := StandaloneAuditRecord{Operation: AuditOpIssueComment, Number: in.Number, Digest: in.Digest}
	refuse := c.singleRefusal(audit)
	if err := c.guardIssue(in); err != nil {
		refuse(err)
		return err
	}
	if in.AlreadyPosted {
		audit.Result = AuditPresent
		c.record(audit)
		return nil
	}
	ref, err := c.forge.PostCommentTyped(c.repo, in.Number, TargetIssue, in.Body)
	if err != nil {
		err = standaloneOperationError("post issue comment", err)
	} else if ref == nil || ref.DatabaseID < 1 {
		err = errors.New("forge did not confirm the posted comment")
	}
	if err != nil {
		audit.Result, audit.Reason = AuditFailed, auditReason(err)
		c.record(audit)
		return err
	}
	audit.Result, audit.ForgeID = AuditPosted, ref.DatabaseID
	c.record(audit)
	return nil
}

func (c *StandaloneChanges) guardIssue(in StandaloneIssuePublication) error {
	if in.Number < 1 {
		return errors.New("issue number must be positive")
	}
	if !standaloneDigestPattern.MatchString(in.Digest) {
		return errors.New("the digest of the issue as read is required to publish")
	}
	if strings.TrimSpace(in.Body) == "" || len(in.Body) > OutboundBodyMaxBytes {
		return fmt.Errorf("comment body must contain between 1 and %d bytes of text", OutboundBodyMaxBytes)
	}
	configured, err := c.visibilityWithin(in.MaxVisibility)
	if err != nil {
		return err
	}
	policy := StandalonePublication{HumanLogins: in.HumanLogins, PrivateRepositories: in.PrivateRepositories,
		WithheldIdentifiers: in.WithheldIdentifiers}
	if err := c.checkComment(in.Number, in.Body, policy, configured); err != nil {
		return err
	}
	return c.issueAtDigest(in.Number, in.Digest)
}

// issueAtDigest reads the issue and refuses unless it is open, not confidential and still
// carries the title and body the caller read.
func (c *StandaloneChanges) issueAtDigest(number int, digest string) error {
	issue, err := c.Issue(number)
	if err != nil {
		return err
	}
	if issue.State != "open" {
		return errors.New("issue is no longer open")
	}
	if issue.Confidential {
		return errors.New("issue is confidential")
	}
	if issue.Digest != digest {
		return errors.New("issue title or body changed since it was read")
	}
	return nil
}
