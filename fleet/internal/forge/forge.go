// Package forge is the small part of a code host the controller needs.
package forge

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrMoved: the ref was not at the expected commit, nothing was written.
	ErrMoved = errors.New("ref moved")
	// ErrRefused: the forge definitely rejected the write (4xx other than rate limits).
	ErrRefused = errors.New("refused by forge")
)

// RateLimited asks for a pause before any further write.
type RateLimited struct{ After time.Duration }

func (e RateLimited) Error() string { return "rate limited for " + e.After.String() }

// PR is an open pull request.
type PR struct {
	Number int    `json:"number"`
	Body   string `json:"body"`
}

// API is the part that each forge has calls of its own for. Any other error than those above means the outcome is unknown: look before
// trying again.
type API interface {
	// Ref returns the commit of refs/heads/<branch>, "" when absent.
	Ref(ctx context.Context, repo, branch string) (string, error)
	// FindPR returns the number of the pull request for a head branch in any state, 0 when none.
	FindPR(ctx context.Context, repo, branch string) (int, error)
	// OpenPR opens a draft pull request against main.
	OpenPR(ctx context.Context, repo, branch, title, body string) (int, error)
	// ClosePR closes without merging; closing a closed one succeeds.
	ClosePR(ctx context.Context, repo string, n int) error
	// IsOpen reports whether a pull request is still open.
	IsOpen(ctx context.Context, repo string, n int) (bool, error)
	// Approved reports whether login has an approving review of exactly this commit.
	Approved(ctx context.Context, repo string, n int, sha, login string) (bool, error)
	// Approve posts an approving review of exactly this commit.
	Approve(ctx context.Context, repo string, n int, sha, body string) error
	// OpenPRs lists the open pull requests.
	OpenPRs(ctx context.Context, repo string) ([]PR, error)
	// Required says how the checks stand that the forge itself demands before anything is merged into a branch, for the commit at the head
	// of pull request n. After any error nothing is known, which is never as good as passed.
	Required(ctx context.Context, repo, branch, sha string, n int) (Checks, error)
}

// Checks are the forge's required checks that have not passed, in words for the owner. Without any the commit may land.
type Checks struct {
	By     string   // whose checks they are: GitHub or GitLab
	Waits  []string // no result yet, or none that says something about the work
	Failed []string // with the word of the forge and a link
}

// Forge is all that the controller needs. A pull request is called a merge request on GitLab.
type Forge interface {
	API
	Git
}

// Git is the part that goes by way of git, the same on every forge.
type Git interface {
	// Push sets refs/heads/<branch> to sha from the local repository dir. When old is not nil the push is a
	// compare-and-swap: *old must be the current commit ("" = must not exist), and the update must be a fast-forward.
	Push(ctx context.Context, dir, repo, branch, sha string, old *string) error
	// Branches lists the names under refs/heads. The old tools read a branch named after a brief as somebody's claim on it.
	Branches(ctx context.Context, repo string) ([]string, error)
	// FetchRef brings the object at a ref outside refs/heads into dir and returns its id, "" when the ref is absent.
	FetchRef(ctx context.Context, dir, repo, ref string) (string, error)
	// SwapRef moves a ref outside refs/heads from the object old to the object id, by compare-and-swap. "" means absent.
	SwapRef(ctx context.Context, dir, repo, ref, id, old string) error
	// Fetch updates the local bare repository dir with main and returns its commit.
	Fetch(ctx context.Context, dir, repo string) (string, error)
}
