package forgechange

import "github.com/medici-finance/assay/tools/desk/internal/deskkit"

type (
	// ReviewThreads is what Client.ReviewThreads lists.
	ReviewThreads = deskkit.StandaloneReviewThreads
	// ReviewThread is one review thread on a change's diff.
	ReviewThread = deskkit.StandaloneReviewThread
	// ThreadNote is one visible comment in a review thread.
	ThreadNote = deskkit.StandaloneThreadNote
	// ThreadReply is the input to Client.ReplyToThread.
	ThreadReply = deskkit.StandaloneThreadReply
	// ThreadResolve is the input to Client.ResolveThread.
	ThreadResolve = deskkit.StandaloneThreadResolve
)

// Client.ResolveThread outcomes.
const (
	ResolveDone      = deskkit.ResolveDone
	ResolveAlready   = deskkit.ResolveAlready
	ResolveRefused   = deskkit.ResolveRefused
	ResolveNotSent   = deskkit.ResolveNotSent
	ResolveAmbiguous = deskkit.ResolveAmbiguous
)

// ThreadReplyKey is the receipt key for one reply in one thread at a head.
func ThreadReplyKey(number int, threadID, head, body string) string {
	return deskkit.ThreadReplyKey(number, threadID, head, body)
}
