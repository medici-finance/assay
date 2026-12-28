package forge_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

// The life of a job as every forge must give it, whatever it calls things. It runs against whatever two accounts it is handed.
func lifeOfAJob(t *testing.T, b *bench, repo string, land, review forge.Forge, reviewer string) {
	ctx := t.Context()
	ok := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	// A forge may take a moment to notice a push; until then its answer must be "unknown", never a wrong one.
	soon := func(what string, f func() error) {
		t.Helper()
		var err error
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if err = f(); err == nil {
				return
			}
			if errors.Is(err, forge.ErrRefused) || errors.Is(err, forge.ErrMoved) {
				break
			}
		}
		t.Fatalf("%s: %v", what, err)
	}
	approved := func(n int, sha, login string) bool {
		t.Helper()
		yes, err := review.Approved(ctx, repo, n, sha, login)
		ok("approved", err)
		return yes
	}
	none := ""
	old, err := land.Fetch(ctx, b.local, repo)
	ok("fetch", err)
	one := b.commit(old, "one "+t.Name()+time.Now().String())
	two := b.commit(one, "two")
	branch := "fleet/" + one[:8]

	sha, err := land.Ref(ctx, repo, branch)
	if ok("absent", err); sha != "" {
		t.Fatal(sha)
	}
	n, err := land.FindPR(ctx, repo, branch)
	if ok("none yet", err); n != 0 {
		t.Fatal(n)
	}
	if n, err := land.OpenPR(ctx, repo, branch, "T", "B"); err == nil {
		t.Errorf("opened !%d for a branch that is not there", n)
	}
	ok("push", land.Push(ctx, b.local, repo, branch, one, &none))
	if sha, err = land.Ref(ctx, repo, branch); err != nil || sha != one {
		t.Fatal(sha, err)
	}
	n, err = land.OpenPR(ctx, repo, branch, "Title", "Brief: s/01")
	if ok("open", err); n <= 0 {
		t.Fatal(n)
	}
	if again, err := land.OpenPR(ctx, repo, branch, "Title", "Brief: s/01"); err == nil && again != n {
		t.Errorf("opened twice: %d and %d", n, again)
	}
	if got, err := land.FindPR(ctx, repo, branch); err != nil || got != n {
		t.Fatal(got, n, err)
	}
	open, err := land.IsOpen(ctx, repo, n)
	if ok("is open", err); !open {
		t.Fatal("not open")
	}
	list, err := land.OpenPRs(ctx, repo)
	ok("list", err)
	found := false
	for _, p := range list {
		found = found || p.Number == n && strings.Contains(p.Body, "Brief: s/01")
	}
	if !found {
		t.Error("not in the list", list)
	}

	if approved(n, one, reviewer) {
		t.Fatal("approved before anybody did")
	}
	// Approving a commit that is not the head may work or not, but is never an approval of the head.
	if _ = review.Approve(ctx, repo, n, old, "no"); approved(n, one, reviewer) {
		t.Fatal("an approval of another commit counts")
	}
	soon("approve", func() error { return review.Approve(ctx, repo, n, one, "It is fine.") })
	if !approved(n, one, reviewer) || approved(n, two, reviewer) || approved(n, one, "somebody-else") {
		t.Error("the approval is not of this commit by this account")
	}
	// An approval that the forge keeps after a push is of the commit before.
	ok("push again", land.Push(ctx, b.local, repo, branch, two, nil))
	for range 5 {
		if approved(n, two, reviewer) {
			t.Fatal("the old approval counts for a new commit")
		}
		time.Sleep(50 * time.Millisecond)
	}
	soon("approve again", func() error {
		if err := review.Approve(ctx, repo, n, two, "It is fine again."); err != nil {
			return err
		}
		if !approved(n, two, reviewer) {
			return errors.New("not seen yet")
		}
		return nil
	})

	ok("land", land.Push(ctx, b.local, repo, "main", two, &old))
	soon("merged by itself", func() error {
		open, err := land.IsOpen(ctx, repo, n)
		if err == nil && open {
			err = errors.New("still open")
		}
		return err
	})
	ok("close a merged one", land.ClosePR(ctx, repo, n))
	if got, err := land.FindPR(ctx, repo, branch); err != nil || got != n {
		t.Error("a merged one is not found:", got, err)
	}

	three := b.commit(two, "three")
	ok("second branch", land.Push(ctx, b.local, repo, branch+"-b", three, &none))
	m, err := land.OpenPR(ctx, repo, branch+"-b", "T", "B")
	ok("open second", err)
	ok("close", land.ClosePR(ctx, repo, m))
	ok("close twice", land.ClosePR(ctx, repo, m))
	if open, err := land.IsOpen(ctx, repo, m); err != nil || open {
		t.Error("still open", err)
	}
	if _, err := land.IsOpen(ctx, repo, 999999); err == nil {
		t.Error("one that is not there has a state")
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := land.Ref(gone, repo, "main"); err == nil || errors.Is(err, forge.ErrRefused) {
		t.Error("cancelled:", err)
	}
}

func TestLifeOfAJobOnGitHub(t *testing.T) {
	b := newBench(t)
	lifeOfAJob(t, b, repo, b.forge, forge.NewGitHub(b.url, b.url, forge.StaticToken(secret+"-rev")), "rev[bot]")
}
