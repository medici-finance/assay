package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/overlaptest"
)

// commentThread is one comment as the GraphQL comment walk serves it.
func commentThread(t *testing.T, id string, body, login string, account int64) string {
	t.Helper()
	typename := "User"
	if bare, ok := strings.CutSuffix(login, "[bot]"); ok {
		login, typename = bare, "Bot"
	}
	out, err := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{"issue": map[string]any{
		"comments": map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": []any{map[string]any{
			"id": "IC_" + id, "databaseId": json.Number(id), "body": body, "isMinimized": false,
			"createdAt": "2026-01-02T00:00:00Z", "updatedAt": "2026-01-02T00:00:00Z",
			"url":    "https://github.com/" + testRepo + "/issues/297#issuecomment-" + id,
			"author": map[string]any{"login": login, "__typename": typename, "databaseId": account}}}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// spend is overlaptest.Spend as a named case.
func spend(t *testing.T, name string, limit overlaptest.Limits, run func(*testing.T, time.Duration) *overlaptest.Server) {
	t.Run(name, func(t *testing.T) { overlaptest.Spend(t, limit, run) })
}

// TestLaneReadsTogether holds how the close lanes spend their requests. Before, each request was
// waited for on its own: confirm 12 rounds, propose 5, review-request 8.
func TestLaneReadsTogether(t *testing.T) {
	always := overlaptest.Always
	repo := "/repos/" + testRepo
	item, target := fmt.Sprintf("%s/issues/%d", repo, subjectIssue), fmt.Sprintf("%s/issues/%d", repo, mergedPRNum)
	merged := fmt.Sprintf(`{"number":%d,"state":"closed","merged":true,"base":{"ref":"main"}}`, mergedPRNum)
	open := issueJSON(subjectIssue, "open", []string{labelProposed}, "tracked by #40")

	for _, c := range []struct {
		name             string
		args             []string
		role             string
		rc               int
		requests, rounds int
	}{
		{"confirm", []string{modeSuperseded, "--by", mergedPRRef}, roleReviewer, deskkit.ExitOK, 11, 7},
		{"propose, stands already", []string{modeSuperseded, "--by", mergedPRRef}, roleWorker, deskkit.ExitOK, 5, 2},
		{"review-request", []string{modeReviewRequest}, roleReviewer, deskkit.ExitOK, 8, 5},
	} {
		spend(t, c.name, overlaptest.Limits{Requests: c.requests, Rounds: c.rounds, InFlight: 5}, func(t *testing.T, delay time.Duration) *overlaptest.Server {
			_, rulings := baseWorld(t)
			closed := false
			s := overlaptest.New(t, delay, map[string]overlaptest.Answer{
				"GET " + repo: always(`{"default_branch":"main"}`),
				"GET " + item: func(int, string) string {
					if closed {
						return issueJSON(subjectIssue, "closed", nil, "")
					}
					return open
				},
				"PATCH " + item: func(int, string) string { closed = true; return "{}" },
				"GET " + target: always(prIssueJSON(mergedPRNum, "closed")),
				fmt.Sprintf("GET %s/pulls/%d", repo, mergedPRNum): always(merged),
				"POST " + item + "/comments":                      always(`{"id":1,"html_url":"https://example.invalid/c"}`),
				"POST " + target + "/comments":                    always(`{"id":2,"html_url":"https://example.invalid/c"}`),
				"POST /graphql": func(_ int, body string) string {
					if strings.Contains(body, "297") {
						return commentThread(t, signOffCID, "accepted. lanes B and C as written.", blessLogin, blessID)
					}
					return commentThread(t, "77", proposalMarker+"\nSuperseded-By: "+mergedPRRef+"\nProposed-By: "+workerLogin+
						"\nProposed-At: 2026-08-30\n", workerLogin, workerBotID)
				},
			})
			mintedRole = c.role
			forgeForFn = func(string) (deskkit.Forge, deskkit.ForgeRepo, error) {
				owner, name, _ := strings.Cut(testRepo, "/")
				return &deskkit.GitHubForge{Token: "test-token", BaseURL: s.URL}, deskkit.ForgeRepo{Owner: owner, Name: name}, nil
			}
			args := append([]string{c.args[0], "-R", testRepo, fmt.Sprint(subjectIssue), "--rulings", rulings}, c.args[1:]...)
			began := time.Now()
			rc, out := execCLI(args...)
			t.Logf("MEASURE %s: exit %d, %d requests, %.2fs", c.name, rc, len(s.Asked()), time.Since(began).Seconds())
			if rc != c.rc {
				t.Fatalf("rc = %d, want %d\n%s\nasked %v", rc, c.rc, out, s.Asked())
			}
			return s
		})
	}
}

// TestAnswerTakenOnceAndDroppedByAWrite: a second look at an item is a new request, and what was
// asked for before a write is never used after it, so the read-back of a close is live.
func TestAnswerTakenOnceAndDroppedByAWrite(t *testing.T) {
	state := "open"
	s := overlaptest.New(t, 0, map[string]overlaptest.Answer{
		"GET /repos/" + testRepo + "/issues/55":           func(int, string) string { return issueJSON(55, state, nil, "") },
		"POST /repos/" + testRepo + "/issues/55/comments": func(int, string) string { state = "closed"; return `{"id":1}` },
	})
	baseWorld(t)
	forgeForFn = func(string) (deskkit.Forge, deskkit.ForgeRepo, error) {
		owner, name, _ := strings.Cut(testRepo, "/")
		return &deskkit.GitHubForge{Token: "test-token", BaseURL: s.URL}, deskkit.ForgeRepo{Owner: owner, Name: name}, nil
	}
	forget()
	look := func(want string) {
		t.Helper()
		if it, err := fetchItem(testRepo, 55, ""); err != nil || it.State != want {
			t.Errorf("the item reads %q, %v; want %q", it.State, err, want)
		}
	}
	ask(testRepo, askedFor{op: opItem, n: 55})
	look("open") // the one asked for
	look("open") // a new one
	ask(testRepo, askedFor{op: opItem, n: 55})
	time.Sleep(200 * time.Millisecond) // answered "open" before the write
	if err := postComment(testRepo, 55, deskkit.TargetIssue, "Closing this item."); err != nil {
		t.Fatal(err)
	}
	look("closed")
}

// TestOneShareOfReads: a command sends the reads of one repository together. Another repository's
// are made as each is needed, so one command never holds two shares of what the host may send.
func TestOneShareOfReads(t *testing.T) {
	s := overlaptest.New(t, 0, map[string]overlaptest.Answer{
		"GET /repos/" + testRepo + "/issues/55": overlaptest.Always(issueJSON(55, "open", nil, "")),
	})
	baseWorld(t)
	forgeForFn = func(repo string) (deskkit.Forge, deskkit.ForgeRepo, error) {
		owner, name, _ := strings.Cut(repo, "/")
		return &deskkit.GitHubForge{Token: "test-token", BaseURL: s.URL}, deskkit.ForgeRepo{Owner: owner, Name: name}, nil
	}
	forget()
	defer forget()
	ask(testRepo, askedFor{op: opItem, n: 55})
	ask("example-org/elsewhere", askedFor{op: opItem, n: 56})
	ahead.Wait()
	if len(asked) != 1 || len(s.Asked()) != 1 {
		t.Errorf("sent %v, want the first repository's read alone", s.Asked())
	}
}

// TestManifestWaitHoldsNoLock: a manifest that waits for its write budget holds none of the host's
// locks on forge reads meanwhile, and closes the row after the wait.
func TestManifestWaitHoldsNoLock(t *testing.T) {
	always := overlaptest.Always
	repo := "/repos/" + testRepo
	stub, rulings := baseWorld(t)
	mf := writeManifest(t, manifestURL, "", []string{"  - issue: 81\n    mode: superseded\n    target: \"#40\""})
	authorizeStub(t, stub, mf)
	m, err := parseManifest(mf)
	if err != nil {
		t.Fatal(err)
	}
	state := "open"
	target := fmt.Sprintf("%s/issues/%d", repo, mergedPRNum)
	s := overlaptest.New(t, 0, map[string]overlaptest.Answer{
		"GET " + repo:                  always(`{"default_branch":"main"}`),
		"GET " + repo + "/issues/81":   func(int, string) string { return issueJSON(81, state, nil, "") },
		"PATCH " + repo + "/issues/81": func(int, string) string { state = "closed"; return "{}" },
		"GET " + target:                always(prIssueJSON(mergedPRNum, "closed")),
		fmt.Sprintf("GET %s/pulls/%d", repo, mergedPRNum): always(
			fmt.Sprintf(`{"number":%d,"state":"closed","merged":true,"base":{"ref":"main"}}`, mergedPRNum)),
		"POST " + repo + "/issues/81/comments": always(`{"id":1,"html_url":"https://example.invalid/c"}`),
		"POST " + target + "/comments":         always(`{"id":2,"html_url":"https://example.invalid/c"}`),
		"POST /graphql": func(_ int, body string) string {
			if strings.Contains(body, "297") {
				return commentThread(t, signOffCID, "accepted. lanes B and C as written.", blessLogin, blessID)
			}
			return commentThread(t, manifestCID, manifestApprovalPhrase+" sha256:"+m.Digest(), blessLogin, blessID)
		},
	})
	forgeForFn = func(string) (deskkit.Forge, deskkit.ForgeRepo, error) {
		owner, name, _ := strings.Cut(testRepo, "/")
		return &deskkit.GitHubForge{Token: "test-token", BaseURL: s.URL}, deskkit.ForgeRepo{Owner: owner, Name: name}, nil
	}
	refused, held := false, -1
	allowWrite = func(string, int) error {
		if refused {
			return nil
		}
		refused = true
		return deskkit.RateLimitedAfter("write budget spent", time.Minute)
	}
	sleepFn = func(time.Duration) { held = overlaptest.LocksHeld(t) }

	rc, out := execCLI(modeManifest, "-R", testRepo, "--file", mf, "--rulings", rulings)
	if rc != deskkit.ExitOK || state != "closed" {
		t.Fatalf("rc = %d, the item is %s\n%s\nasked %v", rc, state, out, s.Asked())
	}
	if held != 0 {
		t.Errorf("%d locks were held during the wait, want 0 (-1: it never waited)", held)
	}
}
