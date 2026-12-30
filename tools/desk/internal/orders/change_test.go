package orders

import (
	"errors"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/orders"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitlabtest"
)

type onePull struct {
	deskkit.Forge
	pr  *deskkit.PullRequest
	err error
}

func (f onePull) GetPullRequest(deskkit.ForgeRepo, int) (*deskkit.PullRequest, error) {
	return f.pr, f.err
}

// HoldPull reads the pull request only while an order holds work, and an unread one is not free. The
// spellings have their tests in cmd/deskinbox, TestMergeFollowsStandingOrders.
func TestHoldPull(t *testing.T) {
	repo := deskkit.ForgeRepo{Owner: "example-org", Name: "app"}
	brief := &deskkit.PullRequest{Body: "Brief: alpha/04", HeadRef: "work"}
	for name, c := range map[string]struct {
		item  string
		ended bool
		desk  string
		forge onePull
		asked bool
		code  int
		says  string
	}{
		"a release":               {item: "example-org/app:release"},
		"an order that has ended": {item: "example-org/app:alpha/04", ended: true},
		"an order for another":    {item: "example-org/app:alpha/04", desk: "review-desk"},
		"its number":              {item: "example-org/app#6", forge: onePull{pr: brief}, asked: true, code: deskkit.ExitRefused, says: "held"},
		"its brief":               {item: "example-org/app:alpha/04", forge: onePull{pr: brief}, asked: true, code: deskkit.ExitRefused, says: "held"},
		"its brief, for its desk": {item: "example-org/app:alpha/04", desk: "worker-desk", forge: onePull{pr: brief}, asked: true, code: deskkit.ExitRefused, says: "held"},
		"its title":               {item: "example-org/app:alpha/04", forge: onePull{pr: &deskkit.PullRequest{Title: "alpha 4"}}, asked: true, says: "may be about example-org/app:alpha/04"},
		"its branch":              {item: "example-org/app:alpha/*", forge: onePull{pr: &deskkit.PullRequest{HeadRef: "alpha"}}, asked: true, says: "may be about example-org/app:alpha/*"},
		"linked issues, unread":   {item: "example-org/app#5", forge: onePull{pr: brief}, asked: true, says: "linked issues that could not be read"},
		"another brief":           {item: "example-org/app:beta/04", forge: onePull{pr: brief}, asked: true},
		"unread":                  {item: "example-org/app:alpha/04", forge: onePull{err: errors.New("down")}, asked: true, code: deskkit.ExitUnverifiable, says: "could not be read"},
		"no answer":               {item: "example-org/app:alpha/04", asked: true, code: deskkit.ExitUnverifiable, says: "could not be read"},
	} {
		t.Run(name, func(t *testing.T) {
			l := &List{Roots: []deskkit.RootConfig{{Repo: repo.Slug()}}, Orders: []Order{{Ended: c.ended,
				Order: orders.Order{Name: "wait", Kind: orders.Hold, Items: orders.Words{c.item}, For: orders.Words{"worker-desk"}, Why: "Not yet."}}}}
			asked := false
			why, err := l.HoldPull(c.desk, repo, 6, func() (deskkit.Forge, error) { asked = true; return c.forge, nil })
			said := strings.Join(why, "; ")
			if err != nil {
				said += err.Error()
			}
			if asked != c.asked || deskkit.ExitCodeOf(err) != c.code || !strings.Contains(said, c.says) || (c.says == "") != (said == "") {
				t.Errorf("asked %v, exit %d: %s", asked, deskkit.ExitCodeOf(err), said)
			}
		})
	}
	l := &List{Roots: []deskkit.RootConfig{{Repo: repo.Slug()}}, Orders: []Order{{Order: orders.Order{Kind: orders.Hold, Items: orders.Words{"example-org/app:alpha/04"}}}}}
	if _, err := l.HoldPull("", repo, 6, func() (deskkit.Forge, error) { return nil, errors.New("no token") }); deskkit.ExitCodeOf(err) != deskkit.ExitUnverifiable {
		t.Errorf("without a forge: %v", err)
	}
	if _, err := (&List{Stops: []string{"unread"}}).HoldPull("", repo, 6, nil); err == nil {
		t.Error("orders that are not read hold nothing")
	}
}

// An issue that GitLab links is held as well. One that this account may not see is left out without a word.
func TestHoldPullOnGitLab(t *testing.T) {
	gl := gitlabtest.New(t, "example-org/app")
	gl.Tokens["fixture"] = 1
	gl.Users = []gitlabtest.User{{ID: 1, Username: "ada"}}
	gl.Issues[5] = &gitlabtest.Issue{IID: 5, Author: 1, State: "opened"}
	gl.Changes[6] = &gitlabtest.Change{Issue: gitlabtest.Issue{IID: 6, Author: 1, Title: "Mend it", State: "opened"}, Source: "work", Target: "main", Closes: []int{5, 9}}
	for item, code := range map[string]int{"example-org/app#5": deskkit.ExitRefused, "example-org/app#9": deskkit.ExitOK, "example-org/other#5": deskkit.ExitOK} {
		l := &List{Orders: []Order{{Order: orders.Order{Name: "wait", Kind: orders.Hold, Items: orders.Words{item}, Why: "Not yet."}}}}
		for _, r := range []string{"example-org/app", "example-org/other"} {
			l.Roots = append(l.Roots, deskkit.RootConfig{Repo: r})
		}
		why, err := l.HoldPull("", deskkit.ForgeRepo{Owner: "example-org", Name: "app"}, 6, func() (deskkit.Forge, error) {
			return &deskkit.GitLabForge{Token: "fixture", BaseURL: gl.API()}, nil
		})
		if deskkit.ExitCodeOf(err) != code || len(why) > 0 {
			t.Errorf("%s: %v, %v", item, why, err)
		}
	}
}
