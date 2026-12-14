package deskkit

import (
	"time"
)

// StandaloneAuditRecord is the audit line a standalone publication write leaves through
// the caller's audit sink: one record per PublishComment, PublishIssueComment,
// AddReaction, AddCommentReaction, ReplyToThread or ResolveThread call, and one per comment for
// PublishReviewComments. The library keeps no audit file of its own; the caller stores
// the records it is handed.
type StandaloneAuditRecord struct {
	Time       string `json:"ts"` // RFC 3339, UTC
	Operation  string `json:"operation"`
	Repository string `json:"repository"`
	Number     int    `json:"number"`
	Head       string `json:"head"`
	// Digest is the issue digest an issue comment was bound to; empty for change writes.
	Digest string `json:"digest,omitempty"`
	// Result is one of the Audit* values below.
	Result string `json:"result"`
	// Path, Line and Key identify an inline comment, and Key a thread reply; they are
	// empty for other writes.
	Path string `json:"path,omitempty"`
	Line int    `json:"line,omitempty"`
	Key  string `json:"key,omitempty"`
	// Thread is the review thread a thread reply or resolve acted on; empty for other writes.
	Thread string `json:"thread,omitempty"`
	// CommentID is the comment a comment reaction was given on; zero for other writes.
	CommentID int64 `json:"commentId,omitempty"`
	// ForgeID is the forge's id for what was written (a comment, review, reaction or
	// discussion note), or for the comment found already present. On a failed record it
	// is set only when the forge answered a write the library could not confirm, so the
	// record names what may have landed. Zero when unknown.
	ForgeID int64 `json:"forgeId,omitempty"`
	// Reason is the library's own refusal or failure text. It never quotes a body.
	Reason string `json:"reason,omitempty"`
}

// Audit results.
const (
	AuditPosted      = "posted"
	AuditPresent     = "already-present"
	AuditUnplaceable = "unplaceable"
	AuditRefused     = "refused"
	AuditFailed      = "failed"
)

// Audited operation names.
const (
	AuditOpComment         = "comment"
	AuditOpReaction        = "reaction"
	AuditOpCommentReaction = "comment-reaction"
	AuditOpInlineComment   = "inline-comment"
	AuditOpIssueComment    = "issue-comment"
	AuditOpThreadReply     = "thread-reply"
	AuditOpThreadResolve   = "thread-resolve"
)

// record hands one audit record to the caller's sink. A client built without a sink
// records nothing; PublishReviewComments refuses to run without one.
func (c *StandaloneChanges) record(rec StandaloneAuditRecord) {
	if c.audit == nil {
		return
	}
	rec.Time = time.Now().UTC().Format(time.RFC3339)
	rec.Repository = c.repo.Slug()
	c.audit(rec)
}

func auditReason(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
