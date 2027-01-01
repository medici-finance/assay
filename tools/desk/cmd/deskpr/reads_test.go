package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/overlaptest"
)

// realForge undoes the harness's forge-level fakes, so the verb reaches s through the real backend.
func realForge(t *testing.T, s *overlaptest.Server) {
	t.Helper()
	oldForge, oldGate, oldBase := forgeForFn, publicRepoGateFn, forgeAPIBase
	forgeForFn, publicRepoGateFn, forgeAPIBase = forgeFor, deskkit.PublicRepoGate, s.URL
	// Which forge serves a repository is read from the origin of the directory the tool runs in.
	work, err := getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)
	t.Cleanup(func() { forgeForFn, publicRepoGateFn, forgeAPIBase = oldForge, oldGate, oldBase })
}

// pullJSON is change 42 as GitHub serves it, in the open-change listing and on its own alike.
func pullJSON(t *testing.T, head, body string, mergeable any) string {
	t.Helper()
	repo := map[string]any{"full_name": "medici-finance/assay"}
	out, err := json.Marshal(map[string]any{
		"number": 42, "state": "open", "draft": true, "title": "a title", "body": body, "mergeable": mergeable,
		"html_url": "https://github.com/medici-finance/assay/pull/42", "user": map[string]any{"login": "worker[bot]", "id": 9},
		"head": map[string]any{"sha": head, "ref": "feature/test-branch", "repo": repo},
		"base": map[string]any{"ref": "main", "repo": repo},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// spend is overlaptest.Spend as a named case.
func spend(t *testing.T, name string, limit overlaptest.Limits, run func(*testing.T, time.Duration) *overlaptest.Server) {
	t.Run(name, func(t *testing.T) { overlaptest.Spend(t, limit, run) })
}

// TestVerbReadsTogether holds how each verb spends its requests. Before, every request was waited
// for on its own: create 4 rounds, update 4 (3 with --pr), edit 5 (4 with --pr).
func TestVerbReadsTogether(t *testing.T) {
	const (
		pulls = "/repos/medici-finance/assay/pulls"
		repo  = "GET /repos/medici-finance/assay"
	)
	always := overlaptest.Always
	private := always(`{"visibility":"private"}`)
	for _, c := range []struct {
		name             string
		args             []string
		open             bool // a change is already open on the branch
		rc               int
		requests, rounds int
	}{
		{"create", []string{"create", "--title", "add feature", "--body-min", "does the thing\nBrief: fixture/01"},
			false, deskkit.ExitOK, 4, 3},
		{"create, already open", []string{"create", "--title", "add feature", "--body-min", "does the thing\nBrief: fixture/01"},
			true, deskkit.ExitOK, 2, 1},
		{"update", []string{"update"}, true, deskkit.ExitOK, 3, 2},
		{"update --pr", []string{"update", "--pr", "42"}, true, deskkit.ExitOK, 3, 2},
		{"update, no change open", []string{"update"}, false, deskkit.ExitRefused, 2, 1},
		{"edit", []string{"edit"}, true, deskkit.ExitOK, 4, 3},
		{"edit --pr", []string{"edit", "--pr", "42"}, true, deskkit.ExitOK, 4, 3},
	} {
		spend(t, c.name, overlaptest.Limits{Requests: c.requests, Rounds: c.rounds, InFlight: 2}, func(t *testing.T, delay time.Duration) *overlaptest.Server {
			work := newMediciFixture(t)
			withEnv(t, work)
			noPollSleep(t)
			head := mustGit(t, work, "rev-parse", "HEAD~1")
			if c.name == "update --pr" {
				// The change's head has a commit of its own, which the push destination holds.
				mustGit(t, work, "push", "-q", "origin", "HEAD:refs/heads/feature/test-branch")
				head = mustGit(t, work, "rev-parse", "HEAD")
				writeFile(t, work+"/more.txt", "more\n")
				mustGit(t, work, "add", "more.txt")
				mustGit(t, work, "commit", "-q", "-m", "more")
			}
			pull := pullJSON(t, head, "what it does\nBrief: fixture/01", true)
			listing := "[]"
			if c.open {
				listing = "[" + pull + "]"
			}
			s := overlaptest.New(t, delay, map[string]overlaptest.Answer{
				repo:                     private,
				"GET " + pulls:           always(listing),
				"POST " + pulls:          always(pull),
				"GET " + pulls + "/42":   always(pull),
				"PATCH " + pulls + "/42": always(pull),
				"POST /repos/medici-finance/assay/issues/42/comments": always(`{"id":1,"node_id":"c","html_url":"https://example.invalid/c"}`),
			})
			realForge(t, s)
			args := c.args
			if args[0] == "edit" {
				args = append(args, "--body-file", writeTempFile(t, "corrected text\nBrief: fixture/01\n"))
			}
			began := time.Now()
			rc := run(args)
			t.Logf("MEASURE %s: exit %d, %d requests, %.2fs", c.name, rc, len(s.Asked()), time.Since(began).Seconds())
			if rc != c.rc {
				t.Fatalf("rc = %d, want %d; asked %v", rc, c.rc, s.Asked())
			}
			return s
		})
	}
}

// TestPushHoldsNoLock: create and update have given the host's locks on forge reads back when they
// push, which can take a while.
func TestPushHoldsNoLock(t *testing.T) {
	const pulls = "/repos/medici-finance/assay/pulls"
	always := overlaptest.Always
	for _, args := range [][]string{
		{"create", "--title", "add feature", "--body-min", "does the thing\nBrief: fixture/01"},
		{"update"},
	} {
		t.Run(args[0], func(t *testing.T) {
			work := newMediciFixture(t)
			withEnv(t, work)
			noPollSleep(t)
			pull := pullJSON(t, mustGit(t, work, "rev-parse", "HEAD~1"), "what it does\nBrief: fixture/01", true)
			listing := "[]"
			if args[0] == "update" {
				listing = "[" + pull + "]"
			}
			realForge(t, overlaptest.New(t, 0, map[string]overlaptest.Answer{
				"GET /repos/medici-finance/assay": always(`{"visibility":"private"}`),
				"GET " + pulls:                    always(listing),
				"POST " + pulls:                   always(pull),
				"GET " + pulls + "/42":            always(pull),
			}))
			held, push := -1, pushFn
			pushFn = func(s pushSpec) error {
				held = overlaptest.LocksHeld(t)
				return push(s)
			}
			t.Cleanup(func() { pushFn = push })
			if rc := run(args); rc != deskkit.ExitOK {
				t.Fatalf("rc = %d, want %d", rc, deskkit.ExitOK)
			}
			if held != 0 {
				t.Errorf("%d locks were held during the push, want 0 (-1: it never pushed)", held)
			}
		})
	}
}

// TestReadsTogetherJudgedInOrder: when both reads fail the verb names the one it always named
// first, whichever answer arrives first, and writes nothing.
func TestReadsTogetherJudgedInOrder(t *testing.T) {
	const pulls = "GET /repos/medici-finance/assay/pulls"
	always := overlaptest.Always
	for _, c := range []struct {
		name, listing, visibility, want string
		rc                              int
	}{
		{"both unread", "HTTP 500", "HTTP 500", "cannot check for an existing PR on the branch", deskkit.ExitUnverifiable},
		{"visibility unread", "[]", "HTTP 500", "public-repo gate: cannot determine repo visibility", deskkit.ExitUnverifiable},
		{"visibility unknown", "[]", `{"visibility":"secret"}`, "unrecognised visibility", deskkit.ExitUnverifiable},
	} {
		spend(t, c.name, overlaptest.Limits{Requests: 2, Rounds: 1, InFlight: 2}, func(t *testing.T, delay time.Duration) *overlaptest.Server {
			work := newMediciFixture(t)
			withEnv(t, work)
			stderr := withStderrCapture(t)
			s := overlaptest.New(t, delay, map[string]overlaptest.Answer{
				pulls: always(c.listing), "GET /repos/medici-finance/assay": always(c.visibility)})
			realForge(t, s)
			rc := run([]string{"create", "--title", "add feature", "--body-min", "does the thing\nBrief: fixture/01"})
			if rc != c.rc || !strings.Contains(stderr.String(), c.want) {
				t.Errorf("rc = %d, stderr %q; want %d and %q", rc, stderr, c.rc, c.want)
			}
			return s
		})
	}
}

// TestWholeChange: a listing row stands in for the single-change read only when it says where the
// head lives. GitLab's rows do not, so there the second read stays.
func TestWholeChange(t *testing.T) {
	f := &countedForge{}
	row := deskkit.PullRequest{Number: 42, HeadSHA: "abc", HeadRef: "b", CrossRepo: deskkit.CrossRepoSame}
	if got, err := wholeChange(f, f.repo, &row, false); err != nil || got != &row || f.reads != 0 {
		t.Errorf("a whole row was read again: %+v, %v, %d reads", got, err, f.reads)
	}
	for _, partial := range []deskkit.PullRequest{
		{Number: 42, HeadSHA: "abc", HeadRef: "b"},
		{Number: 42, HeadRef: "b", CrossRepo: deskkit.CrossRepoSame},
	} {
		f.reads = 0
		if got, err := wholeChange(f, f.repo, &partial, false); err != nil || got.Body != "read singly" || f.reads != 1 {
			t.Errorf("row %+v: got %+v, %v, %d reads", partial, got, err, f.reads)
		}
	}
	f.reads = 0
	if got, _ := wholeChange(f, f.repo, &deskkit.PullRequest{Number: 42}, true); f.reads != 0 || got.Number != 42 {
		t.Errorf("a change that was read singly was read again")
	}
}

type countedForge struct {
	deskkit.Forge
	repo  deskkit.ForgeRepo
	reads int
}

func (f *countedForge) GetPullRequest(_ deskkit.ForgeRepo, n int) (*deskkit.PullRequest, error) {
	f.reads++
	return &deskkit.PullRequest{Number: n, Body: "read singly"}, nil
}

// TestPollWaits: the first look comes early, and a slow answer is waited for as long as it was
// with five waits of 700ms.
func TestPollWaits(t *testing.T) {
	var total time.Duration
	for i := range pollAttempts - 1 {
		total += pollWait(i)
	}
	if total != 3500*time.Millisecond || pollWait(0) > 200*time.Millisecond {
		t.Errorf("the waits add up to %v, starting with %v", total, pollWait(0))
	}
}
