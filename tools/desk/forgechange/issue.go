package forgechange

import (
	"github.com/medici-finance/assay/forgeread/adapters"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

type (
	// Issue is what Client.Issue reads.
	Issue = deskkit.StandaloneIssue
	// IssuePublication is the input to Client.PublishIssueComment.
	IssuePublication = deskkit.StandaloneIssuePublication

	// IssueUpdates and IssueUpdate are the result of Client.IssuesUpdatedSince.
	IssueUpdates = adapters.IssueUpdates
	IssueUpdate  = adapters.IssueUpdate
)

// IssueDigest is the digest of an issue's title and body that PublishIssueComment binds to.
func IssueDigest(title, body string) string { return deskkit.IssueDigest(title, body) }

// IssueCommentKey is the receipt key for one comment answering one issue digest.
func IssueCommentKey(number int, digest, body string) string {
	return deskkit.IssueCommentKey(number, digest, body)
}
