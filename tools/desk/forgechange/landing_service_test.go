package forgechange_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/forgechange"
	"github.com/medici-finance/assay/tools/desk/forgechange/forgetest"
)

// This file shows how a service puts its own interface in front of the library: serviceAPI and serviceWho are what the Kubernetes
// fleet service asks of a forge, and adapter meets them on both. It is an example with tests, not a part of the library.
type serviceAPI interface {
	Ref(ctx context.Context, repo, branch string) (string, error)
	FindPR(ctx context.Context, repo, branch string) (int, error)
	OpenPR(ctx context.Context, repo, branch, title, body string) (int, error)
	ClosePR(ctx context.Context, repo string, n int) error
	IsOpen(ctx context.Context, repo string, n int) (bool, error)
	Approved(ctx context.Context, repo string, n int, sha, login string) (bool, error)
	Approve(ctx context.Context, repo string, n int, sha, body string) error
	OpenPRs(ctx context.Context, repo string) ([]servicePR, error)
}

type serviceWho interface {
	Who(ctx context.Context) (login string, ends time.Time, err error)
}

type servicePR struct {
	Number int    `json:"number"`
	Body   string `json:"body"`
}

var (
	_ serviceAPI = (*adapter)(nil)
	_ serviceWho = (*adapter)(nil)
)

// adapter works on the one repository of its configuration.
type adapter struct {
	repo string
	c    *forgechange.Landing
}

func newAdapter(cfg forgechange.LandingConfig) (*adapter, error) {
	c, err := forgechange.NewLanding(cfg)
	return &adapter{cfg.Repository, c}, err
}

func (a *adapter) at(repo string) error {
	if repo != a.repo {
		return errors.New("this credential is for " + a.repo + ", not for " + repo)
	}
	return nil
}

func (a *adapter) Ref(ctx context.Context, repo, branch string) (string, error) {
	if err := a.at(repo); err != nil {
		return "", err
	}
	return a.c.Ref(ctx, branch)
}

func (a *adapter) FindPR(ctx context.Context, repo, branch string) (int, error) {
	if err := a.at(repo); err != nil {
		return 0, err
	}
	return a.c.FindPR(ctx, branch)
}

func (a *adapter) OpenPR(ctx context.Context, repo, branch, title, body string) (int, error) {
	if err := a.at(repo); err != nil {
		return 0, err
	}
	return a.c.OpenPR(ctx, branch, title, body)
}

func (a *adapter) ClosePR(ctx context.Context, repo string, n int) error {
	if err := a.at(repo); err != nil {
		return err
	}
	return a.c.ClosePR(ctx, n)
}

func (a *adapter) IsOpen(ctx context.Context, repo string, n int) (bool, error) {
	if err := a.at(repo); err != nil {
		return false, err
	}
	return a.c.IsOpen(ctx, n)
}

func (a *adapter) Approved(ctx context.Context, repo string, n int, sha, login string) (bool, error) {
	if err := a.at(repo); err != nil {
		return false, err
	}
	return a.c.Approved(ctx, n, sha, login)
}

func (a *adapter) Approve(ctx context.Context, repo string, n int, sha, body string) error {
	if err := a.at(repo); err != nil {
		return err
	}
	return a.c.Approve(ctx, n, sha, body)
}

func (a *adapter) OpenPRs(ctx context.Context, repo string) (all []servicePR, err error) {
	if err := a.at(repo); err != nil {
		return nil, err
	}
	open, err := a.c.OpenPRs(ctx)
	for _, p := range open {
		all = append(all, servicePR(p))
	}
	return all, err
}

func (a *adapter) Who(ctx context.Context) (string, time.Time, error) {
	me, err := a.c.Who(ctx)
	return me.Login, me.Ends, err
}

// TestServiceLifeOfAJob takes a job through both forges in the order of the service's own test, with two accounts.
func TestServiceLifeOfAJob(t *testing.T) {
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			ctx := t.Context()
			f := forgetest.New(t, kind)
			repo := f.Config("worker").Repository
			land, err := newAdapter(f.Config("worker"))
			ok := func(what string, err error) {
				t.Helper()
				if err != nil {
					t.Fatalf("%s: %v", what, err)
				}
			}
			ok("land", err)
			review, err := newAdapter(f.Config(reviewer))
			ok("review", err)
			var mu sync.Mutex
			since := 0
			f.Slow = true
			f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) { // a push is noticed seven requests later
				mu.Lock()
				if since++; since%7 == 0 {
					f.Settle()
				}
				mu.Unlock()
				forge.ServeHTTP(w, r)
			})
			soon := func(what string, call func() error) {
				t.Helper()
				var err error
				for range 20 {
					if err = call(); err == nil || errors.Is(err, forgechange.ErrRefused) || errors.Is(err, forgechange.ErrMoved) {
						break
					}
				}
				ok(what, err)
			}
			approved := func(n int, sha, login string) bool {
				t.Helper()
				yes, err := review.Approved(ctx, repo, n, sha, login)
				ok("approved", err)
				return yes
			}
			const branch = "fleet/1"

			sha, err := land.Ref(ctx, repo, branch)
			if ok("absent", err); sha != "" {
				t.Fatal(sha)
			}
			n, err := land.FindPR(ctx, repo, branch)
			if ok("none yet", err); n != 0 {
				t.Fatal(n)
			}
			if n, err := land.OpenPR(ctx, repo, branch, "T", "B"); err == nil {
				t.Errorf("opened %d for a branch that is not there", n)
			}
			f.Push(branch, one)
			if sha, err = land.Ref(ctx, repo, branch); err != nil || sha != one {
				t.Fatal(sha, err)
			}
			n, err = land.OpenPR(ctx, repo, branch, "Title", "Brief: s/01")
			if ok("open", err); n <= 0 {
				t.Fatal(n)
			}
			if again, err := land.OpenPR(ctx, repo, branch, "Title", "Brief: s/01"); err != nil || again != n {
				t.Error("opened twice:", n, again, err)
			}
			if got, err := land.FindPR(ctx, repo, branch); err != nil || got != n {
				t.Fatal(got, n, err)
			}
			if open, err := land.IsOpen(ctx, repo, n); err != nil || !open {
				t.Fatal(open, err)
			}
			if list, err := land.OpenPRs(ctx, repo); err != nil || len(list) != 1 || list[0].Number != n || !strings.Contains(list[0].Body, "Brief: s/01") {
				t.Error(list, err)
			}

			if approved(n, one, reviewer) {
				t.Fatal("approved before anybody did")
			}
			if _ = review.Approve(ctx, repo, n, forgetest.SHA("main"), "no"); approved(n, one, reviewer) {
				t.Fatal("an approval of another commit counts")
			}
			soon("approve", func() error { return review.Approve(ctx, repo, n, one, "It is fine.") })
			if !approved(n, one, reviewer) || approved(n, two, reviewer) || approved(n, one, "somebody-else") {
				t.Error("the approval is not of this commit by this account")
			}
			f.Push(branch, two)
			for range 5 {
				if approved(n, two, reviewer) {
					t.Fatal("the old approval counts for a new commit")
				}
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

			f.End(n, "merged") // GitLab does so by itself when main has the commit
			if open, err := land.IsOpen(ctx, repo, n); err != nil || open {
				t.Fatal(open, err)
			}
			ok("close a merged one", land.ClosePR(ctx, repo, n))
			if got, err := land.FindPR(ctx, repo, branch); err != nil || got != n {
				t.Error("a merged one is not found:", got, err)
			}
			if _, err := land.IsOpen(ctx, repo, 999999); err == nil {
				t.Error("one that is not there has a state")
			}
			for a, want := range map[*adapter]string{land: "worker", review: reviewer} {
				if login, _, err := a.Who(ctx); err != nil || login != want {
					t.Error(login, want, err)
				}
			}
			gone, cancel := context.WithCancel(ctx)
			cancel()
			if _, err := land.Ref(gone, repo, "main"); err == nil || errors.Is(err, forgechange.ErrRefused) {
				t.Error("cancelled:", err)
			}
		})
	}
}
