package main

import (
	"sync"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// glLockProbe notes whether the audit lock was held when a GitLab read or write was made.
type glLockProbe struct {
	*glReviewFake
	t    *testing.T
	seen *glLockLog
}

type glLockLog struct {
	mu         sync.Mutex
	free, held map[string]int
}

func (p glLockProbe) note(what string) {
	p.seen.mu.Lock()
	defer p.seen.mu.Unlock()
	if auditLockFree(p.t) {
		p.seen.free[what]++
	} else {
		p.seen.held[what]++
	}
}

func (p glLockProbe) GetPullRequest(r deskkit.ForgeRepo, n int) (*deskkit.PullRequest, error) {
	p.note("change")
	return p.glReviewFake.GetPullRequest(r, n)
}

func (p glLockProbe) ReviewsAtHead(r deskkit.ForgeRepo, n int) ([]deskkit.Review, error) {
	p.note("reviews")
	return p.glReviewFake.ReviewsAtHead(r, n)
}

func (p glLockProbe) ListLabelEvents(r deskkit.ForgeRepo, n int) ([]deskkit.LabelEvent, error) {
	p.note("events")
	return p.glReviewFake.ListLabelEvents(r, n)
}

func (p glLockProbe) RepoVisibility(r deskkit.ForgeRepo) (string, error) {
	p.note("visibility")
	return p.glReviewFake.RepoVisibility(r)
}

func (p glLockProbe) PostReview(r deskkit.ForgeRepo, n int, in deskkit.ReviewInput) error {
	p.note("post")
	return p.glReviewFake.PostReview(r, n, in)
}

// The same verb body serves GitLab, so its audit lock covers the same things there: the last
// reads and the post, not the checks before them.
func TestAuditLockScopeOnGitLab(t *testing.T) {
	f := &glReviewFake{head: testHead, prAuthor: deskkit.Account{Login: "shared-agent", ID: 2002}}
	seen := &glLockLog{free: map[string]int{}, held: map[string]int{}}
	errBuf := setupGitLabForge(t, glLockProbe{f, t, seen})
	if code := run(reviewArgs("gl-group/gl-repo", "1", "approve", testHead, writeBody(t, "rev.md", okReviewBody))); code != deskkit.ExitOK {
		t.Fatalf("exit = %d: %s", code, errBuf)
	}
	if len(f.postedReview) != 1 {
		t.Fatalf("posted %d reviews, want 1", len(f.postedReview))
	}
	for what, want := range map[string]int{"change": 1, "reviews": 1, "events": 0, "visibility": 0, "post": 1} {
		if seen.held[what] != want {
			t.Errorf("%s: %d under the audit lock, want %d", what, seen.held[what], want)
		}
	}
	for _, what := range []string{"change", "reviews", "events", "visibility"} {
		if seen.free[what] == 0 {
			t.Errorf("%s was not read before the lock was taken", what)
		}
	}
}
