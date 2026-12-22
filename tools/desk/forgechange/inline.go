package forgechange

import "github.com/medici-finance/assay/tools/desk/internal/deskkit"

// InlineComment is one comment on a head-side line of a change's diff.
type InlineComment = deskkit.StandaloneInlineComment

// InlineReview is the input to Client.PublishReviewComments.
type InlineReview = deskkit.StandaloneInlineReview

// InlineOutcome is what happened to one inline comment.
type InlineOutcome = deskkit.StandaloneInlineOutcome

// AuditRecord is one record handed to Config.Audit.
type AuditRecord = deskkit.StandaloneAuditRecord

// Inline-comment and audit results.
const (
	ResultPosted      = deskkit.AuditPosted
	ResultPresent     = deskkit.AuditPresent
	ResultUnplaceable = deskkit.AuditUnplaceable
	ResultRefused     = deskkit.AuditRefused
	ResultFailed      = deskkit.AuditFailed
)

// MaxInlineComments bounds one PublishReviewComments call.
const MaxInlineComments = deskkit.StandaloneInlineMaxComments

// InlineCommentKey is the receipt key for one comment at a head.
func InlineCommentKey(head string, comment InlineComment) string {
	return deskkit.InlineCommentKey(head, comment)
}
