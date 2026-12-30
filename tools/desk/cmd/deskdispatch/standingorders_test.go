package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	format "github.com/medici-finance/assay/statusgen/orders"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitlabtest"
	"github.com/medici-finance/assay/tools/desk/internal/orders"
)

// useOrders gives the tool these standing orders; stops says why they could not be read.
func useOrders(t *testing.T, stops []string, os ...format.Order) {
	t.Helper()
	list := &orders.List{Stops: stops, Roots: []deskkit.RootConfig{{Repo: allowedRepo}}}
	for _, o := range os {
		o.Name, o.Why = o.Kind, "The repair comes first."
		list.Orders = append(list.Orders, orders.Order{Order: o, Repo: "example-org/orders", Waits: "the repair"})
	}
	standingOrders = func(string) *orders.List { return list }
	t.Cleanup(func() { standingOrders = nil })
}

// An order stops a dispatch before the claim, by brief, pull request and issue, for its own desk only.
// Orders that cannot be read stop every one.
func TestOrdersStopADispatch(t *testing.T) {
	hold := func(item string, desks ...string) []format.Order {
		return []format.Order{{Kind: format.Hold, Items: format.Words{item}, For: desks}}
	}
	brief := []string{"example-stream--07", "--brief", "b.md"}
	for name, tc := range map[string]struct {
		args   []string
		orders []format.Order
		stops  []string
		code   int
	}{
		"its brief":                      {args: brief, orders: hold(allowedRepo + ":example-stream/07"), code: deskkit.ExitRefused},
		"its stream":                     {args: brief, orders: hold(allowedRepo+":example-stream/*", "worker-desk"), code: deskkit.ExitRefused},
		"its issue":                      {args: []string{"issue-12"}, orders: hold(allowedRepo + "#12"), code: deskkit.ExitRefused},
		"its pull request":               {args: []string{"pr-5", "--kit", "review", "--pr", "5", "--model", "example-model-1", "--tier", "strong"}, orders: hold(allowedRepo+"#5", "review-desk"), code: deskkit.ExitRefused},
		"unread":                         {args: brief, stops: []string{"the forge is down"}, code: deskkit.ExitUnverifiable},
		"its brief, a key with a suffix": {args: []string{"example-stream--07--rr2"}, orders: hold(allowedRepo + ":example-stream/07"), code: deskkit.ExitRefused},
		"its brief, a key with a prefix": {args: []string{"tracker--example-stream--07"}, orders: hold(allowedRepo + ":example-stream/07"), code: deskkit.ExitRefused},
		"its issue, a key with a suffix": {args: []string{"issue-12--rr2"}, orders: hold(allowedRepo + "#12"), code: deskkit.ExitRefused},
		"a key without a name":           {args: []string{"sweep"}, orders: hold(allowedRepo + "#12"), code: deskkit.ExitUnverifiable},
		"another brief":                  {args: brief, orders: hold(allowedRepo + ":example-stream/08")},
		"another desk":                   {args: brief, orders: hold(allowedRepo+":example-stream/07", "verify-desk")},
		"unread, a dry run":              {args: append([]string{"--dry-run"}, brief...), stops: []string{"the forge is down"}},
	} {
		t.Run(name, func(t *testing.T) {
			s := &stub{}
			_, root := s.install(t)
			plantScripts(t, root)
			plantBrief(t, root, "brief: example-stream/07\ngate: model\n")
			s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
			useOrders(t, tc.stops, tc.orders...)
			err := cmdDispatch(append(tc.args, "--root", root, "--repo", allowedRepo, "--prompt-file", filepath.Join(t.TempDir(), "p.md")))
			if got := deskkit.ExitCodeOf(err); got != tc.code {
				t.Fatalf("exit %d (%v), want %d", got, err, tc.code)
			}
			if claimed := strings.Contains(fmt.Sprint(s.calls), "acquire"); claimed != (tc.code == 0 && tc.stops == nil) {
				t.Errorf("claimed: %v\n%v", claimed, s.calls)
			}
			if tc.code != 0 && !strings.Contains(err.Error(), "Nothing was claimed") {
				t.Errorf("it says %v", err)
			}
		})
	}
}

type orderPull struct {
	deskkit.Forge
	pr *deskkit.PullRequest
}

func (f orderPull) GetPullRequest(deskkit.ForgeRepo, int) (*deskkit.PullRequest, error) {
	return f.pr, nil
}

// A dispatch on a pull request is also stopped by what its description names. A mention is only said.
func TestOrdersAreAskedForWhatAPullRequestNames(t *testing.T) {
	const item = "example-org/tracker:example-stream/07"
	old := orderForge
	t.Cleanup(func() { orderForge = old })
	for name, c := range map[string]struct {
		pr   *deskkit.PullRequest
		code int
		says string
	}{
		"its brief":     {&deskkit.PullRequest{Body: "Brief: example-stream/07"}, deskkit.ExitRefused, ""},
		"a mention":     {&deskkit.PullRequest{Title: "After example-stream/07"}, deskkit.ExitOK, "ORDERS " + allowedRepo + "#5: may be about " + item},
		"another brief": {&deskkit.PullRequest{Body: "Brief: example-stream/08"}, deskkit.ExitOK, ""},
		"unread":        {nil, deskkit.ExitUnverifiable, ""},
	} {
		useOrders(t, nil, format.Order{Kind: format.Hold, Items: format.Words{item}, For: format.Words{"review-desk"}})
		asked := ""
		orderForge = func(_ deskkit.ForgeRepo, kit string) (deskkit.Forge, error) {
			asked = kit
			return orderPull{pr: c.pr}, nil
		}
		var err error
		said := captureStderr(t, func() {
			err = orderAdmit(dispatchOpts{item: "pr-5", kit: "review", pr: 5}, dispatchPlan{repo: allowedRepo})
		})
		if deskkit.ExitCodeOf(err) != c.code || !strings.Contains(said, c.says) || (said != "") != (c.says != "") || asked != "review" {
			t.Errorf("%s: %v, asked %q\n%s", name, err, asked, said)
		}
	}
}

// GitLab names a linked issue by its page alone. A hold on it stops the dispatch before the claim.
func TestOrdersOnAnIssueThatGitLabLinks(t *testing.T) {
	for closes, held := range map[int]bool{5: true, 4: false} {
		s := &stub{}
		home, root := s.install(t)
		installGLStamp(t, home)
		plantScripts(t, root)
		gl := gitlabtest.New(t, glProject)
		gl.Tokens[glPATPlaceholder] = 1
		gl.Users = []gitlabtest.User{{ID: 1, Username: "example-worker"}}
		gl.Issues = map[int]*gitlabtest.Issue{4: {IID: 4, Author: 1, State: "opened"}, 5: {IID: 5, Author: 1, State: "opened"}}
		gl.Changes[7] = &gitlabtest.Change{Issue: gitlabtest.Issue{IID: 7, Author: 1, Title: "Mend it", State: "opened"}, Source: "work", Target: "main", Closes: []int{closes}}
		t.Setenv("GITLAB_API_BASE", gl.API())
		useOrders(t, nil, format.Order{Kind: format.Hold, Items: format.Words{glProject + "#5"}, For: format.Words{"review-desk"}})
		standingOrders("").Roots = []deskkit.RootConfig{{Repo: glProject}}
		code := 0
		said := captureStderr(t, func() { code = glStampRun(t, s, root, "--kit", "review") })
		if s.ran("acquire") == held || held != (code == deskkit.ExitRefused) || strings.Contains(said, "could not be read") {
			t.Errorf("it closes #%d: exit %d\n%s\n%v", closes, code, said, s.calls)
		}
	}
}

// The reservation of the worker desk is kept out of the lanes that a limit leaves.
func TestReservationFollowsALimit(t *testing.T) {
	(&stub{}).install(t)
	lanes := func() int {
		n, _, err := (&claimToolAdmissionBackend{}).reservation()
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := lanes()
	useOrders(t, nil, format.Order{Kind: format.Limit, AtOnce: 1, For: format.Words{admissionLoop}})
	if n := lanes(); n != 1 || before < 2 {
		t.Errorf("%d lanes, before %d", n, before)
	}
}

// Work of a repository that is no configured root could be held there.
func TestDispatchForARepositoryThatIsNotRead(t *testing.T) {
	for _, key := range []string{"example-stream--07", "sweep"} { // the second has no name that an order could use
		for name, list := range map[string]*orders.List{
			"":                   {Roots: []deskkit.RootConfig{{Repo: allowedRepo}}},
			"no configured root": {Roots: []deskkit.RootConfig{{Repo: "example-org/elsewhere"}}},
			"absent":             {Roots: []deskkit.RootConfig{{Repo: allowedRepo}}, Absent: []string{allowedRepo}},
		} {
			t.Run(key+" "+name, func(t *testing.T) {
				s := &stub{}
				_, root := s.install(t)
				plantScripts(t, root)
				plantBrief(t, root, "brief: example-stream/07\ngate: model\n")
				s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
				standingOrders = func(string) *orders.List { return list }
				t.Cleanup(func() { standingOrders = nil })
				err := cmdDispatch([]string{key, "--brief", "b.md", "--root", root, "--repo", allowedRepo, "--prompt-file", filepath.Join(t.TempDir(), "p.md")})
				if claimed := strings.Contains(fmt.Sprint(s.calls), "acquire"); claimed != (name == "") || (deskkit.ExitCodeOf(err) == deskkit.ExitUnverifiable) != (name != "") {
					t.Errorf("%v\n%v", err, s.calls)
				}
			})
		}
	}
}

// A dispatch asks about the repository that tracks the work and about the one that it lands in.
func TestDispatchAsksAboutBothRepositories(t *testing.T) {
	const tracker, landing = "example-org/tracker", "example-org/landing"
	for _, roots := range [][]string{{tracker, landing}, {tracker}, {landing}} {
		list := &orders.List{}
		for _, r := range roots {
			list.Roots = append(list.Roots, deskkit.RootConfig{Repo: r})
		}
		standingOrders = func(string) *orders.List { return list }
		t.Cleanup(func() { standingOrders = nil })
		err := orderAdmit(dispatchOpts{item: "sweep"}, dispatchPlan{repo: landing, dl: deliverable{trackingRepo: tracker}})
		if (err == nil) != (len(roots) == 2) {
			t.Errorf("%v: %v", roots, err)
		}
	}
}

// A dispatch says which repositories' orders are not on this machine, and starts nothing of them.
func TestDispatchNamesAnAbsentRepository(t *testing.T) {
	for repo, code := range map[string]int{"example-org/elsewhere": deskkit.ExitOK, allowedRepo: deskkit.ExitUnverifiable} {
		s := &stub{}
		_, root := s.install(t)
		plantScripts(t, root)
		plantBrief(t, root, "brief: example-stream/07\ngate: model\n")
		s.replies = happyReplies(filepath.Join(t.TempDir(), "worker-home"))
		standingOrders = func(string) *orders.List {
			return &orders.List{Roots: []deskkit.RootConfig{{Repo: allowedRepo}}, Absent: []string{repo}}
		}
		t.Cleanup(func() { standingOrders = nil })
		var err error
		said := captureStderr(t, func() {
			err = cmdDispatch([]string{"example-stream--07", "--brief", "b.md", "--root", root, "--repo", allowedRepo, "--prompt-file", filepath.Join(t.TempDir(), "p.md")})
		})
		if deskkit.ExitCodeOf(err) != code || !strings.Contains(said, "ORDERS NOT READ "+repo) {
			t.Errorf("%s: %v\n%s", repo, err, said)
		}
	}
}
