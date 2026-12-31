package main

import (
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// protectedByRuleset is what an App token sees: the legacy protection endpoint answers 403 and the
// branch read says what classic protection requires.
const protectedByRuleset = `{"protected":true,"protection":{"enabled":true,"required_status_checks":{"contexts":["test"]}}}`

// TestFlipReadsTogether holds how many requests a flip sends, how many of them it waits for one
// after another, and how many are in flight at once. Before reads were sent together, rounds
// equalled requests in every row (19, 14, 5, 2, 1 and 11).
func TestFlipReadsTogether(t *testing.T) {
	for _, c := range []struct {
		name             string
		args             []string
		set              func(*stub)
		rc               int
		requests, rounds int
	}{
		// The change; two rounds of reads; the change again; its reviews again; the mutation; the
		// merge-state read; three label writes.
		{"flip", nil, func(*stub) {}, deskkit.ExitOK, 19, 10},
		{"dry run", []string{"--dry-run"}, func(*stub) {}, deskkit.ExitOK, 14, 5},
		{"red check", nil, func(s *stub) { s.rollup[0].Conclusion = "FAILURE" }, deskkit.ExitRefused, 5, 2},
		{"no approval", nil, func(s *stub) { s.reviews = nil }, deskkit.ExitRefused, 5, 2},
		{"conflict", nil, func(s *stub) { s.pr.Mergeable = "CONFLICTING" }, deskkit.ExitRefused, 1, 1},
		{"no security pass", nil, func(s *stub) { s.pr.Labels = append(s.pr.Labels, deskkit.SurfaceCoreLabel) },
			deskkit.ExitRefused, 12, 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			var s *stub
			// A busy machine can send a request late, which can only add rounds, so a run with too
			// many is repeated with the answers held back longer.
			for attempt := range 3 {
				t.Run("run", func(t *testing.T) {
					s = newStub()
					s.reviews = approvalAtHead(t, headSHA)
					s.adminFreeBranch = protectedByRuleset
					c.set(s)
					s.answerAfter = []time.Duration{60, 300, 1500}[attempt] * time.Millisecond
					s.install(t)
					if rc := run(append([]string{"7", "--repo", privateCIRepo}, c.args...)); rc != c.rc {
						t.Errorf("rc = %d, want %d", rc, c.rc)
					}
				})
				if s.rounds <= c.rounds {
					break
				}
			}
			if n := len(s.requests); n > c.requests {
				t.Errorf("sent %d requests, want at most %d: %v", n, c.requests, s.requests)
			}
			if s.rounds > c.rounds {
				t.Errorf("waited for %d requests one after another, want at most %d: %v", s.rounds, c.rounds, s.requests)
			}
			if limit := deskkit.ForgeReadWidth(); s.peak > limit {
				t.Errorf("%d requests in flight at once, over the limit of %d", s.peak, limit)
			}
		})
	}
}

var tempPath = regexp.MustCompile(`/\S+/reviewer-token-stub`)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	f, err := os.CreateTemp(t.TempDir(), "stdout-*")
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = f
	defer func() { os.Stdout = old }()
	fn()
	b, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// flipAnswer is everything a caller of the verb can see, plus what it changed on the forge.
type flipAnswer struct {
	rc             int
	stdout, stderr string
	writes         []string
}

// TestSameAnswerTogetherOrInTurn runs each case with its reads sent together and with them sent one
// at a time (a trip point of 2 leaves room for one request). The answer must be the same, in
// particular when several conditions fail at once and only the first may be named.
func TestSameAnswerTogetherOrInTurn(t *testing.T) {
	fail := func(path string) func(*stub) { return func(s *stub) { s.failPath = path } }
	all := func(sets ...func(*stub)) func(*stub) {
		return func(s *stub) {
			for _, set := range sets {
				set(s)
			}
		}
	}
	red := func(s *stub) { s.rollup[0].Conclusion = "FAILURE" }
	pending := func(s *stub) { s.rollup[0].Status, s.rollup[0].Conclusion = "IN_PROGRESS", "" }
	unapproved := func(s *stub) { s.reviews = nil }
	noRollup := func(s *stub) { s.rollup = nil }
	missing := func(s *stub) { s.requiredChecks, s.adminFreeBranch = []string{"test", "leak-sweep"}, "" }
	heldSuite := func(s *stub) { s.suites = []deskkit.CheckSuite{{ID: "9", App: "ci", Status: "queued"}} }
	core := func(s *stub) { s.pr.Labels = append(s.pr.Labels, deskkit.SurfaceCoreLabel) }
	ready := func(s *stub) { s.pr.IsDraft = false }
	undated := func(s *stub) { s.commitErr = true }

	cases := map[string]func(*stub){
		"flips":                            func(*stub) {},
		"already ready":                    ready,
		"no rollup, checks required":       noRollup,
		"rollup unread":                    fail("/check-runs"),
		"statuses unread":                  fail("/status"),
		"reviews unread":                   fail("/reviews"),
		"reviews and rollup unread":        all(fail("/7/reviews"), undated),
		"head date unread":                 undated,
		"head date unread, no approval":    all(undated, unapproved),
		"no approval, red":                 all(unapproved, red),
		"red, legacy endpoint unread":      all(red, fail("/required_status_checks")),
		"pending, suite held":              all(pending, heldSuite),
		"legacy endpoint unread":           fail("/required_status_checks"),
		"rulesets unread":                  fail("/rules/branches/"),
		"required check missing":           all(missing, heldSuite, core),
		"suite held, timeline unread":      all(heldSuite, func(s *stub) { s.timelineErr = true }),
		"timeline unread, files unread":    all(fail("/files"), func(s *stub) { s.timelineErr = true }),
		"files unread, comments unread":    all(fail("/files"), func(s *stub) { s.commentErr = true }),
		"comments unread":                  func(s *stub) { s.commentErr = true },
		"no security pass":                 all(core, func(s *stub) { s.commentErr = true }),
		"head moves":                       func(s *stub) { s.head2 = "ffffffff" },
		"approval withdrawn":               func(s *stub) { s.reviewsAfterFirstRead = []reviewInfo{} },
		"head moves, approval withdrawn":   func(s *stub) { s.head2, s.reviewsAfterFirstRead = "ffffffff", []reviewInfo{} },
		"branch not protected":             func(s *stub) { s.adminFreeBranch = `{"protected":false}` },
		"legacy endpoint says none needed": func(s *stub) { s.adminFreeBranch = "" },
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			answer := func(trip string) (a flipAnswer) {
				t.Run("trip="+trip, func(t *testing.T) {
					t.Setenv(deskkit.EnvTokenConcurrencyTrip, trip)
					s := newStub()
					s.reviews = approvalAtHead(t, headSHA)
					s.adminFreeBranch = protectedByRuleset
					set(s)
					s.install(t)
					a.stderr = captureStderr(t, func() {
						a.stdout = captureStdout(t, func() { a.rc = run([]string{"7", "--repo", privateCIRepo}) })
					})
					a.stderr = tempPath.ReplaceAllString(a.stderr, "TMP")
					a.writes = s.mutated()
				})
				return a
			}
			together, inTurn := answer("16"), answer("2")
			if together.rc != inTurn.rc || together.stdout != inTurn.stdout || together.stderr != inTurn.stderr ||
				!slices.Equal(together.writes, inTurn.writes) {
				t.Errorf("the answers differ\ntogether: %+v\nin turn:  %+v", together, inTurn)
			}
		})
	}
}

// The flips of twenty desks on one host share one App token, so together they may send little more
// than one request each (deskkit/hostreads.go). Each flip here is its own process, as it is in use.
// Without a shared limit this test sees about 140 requests in flight.
func TestTwentyFlipsAtOnce(t *testing.T) {
	const flips = 20
	s := newStub()
	s.reviews = approvalAtHead(t, headSHA)
	s.adminFreeBranch = protectedByRuleset
	s.answerAfter = 150 * time.Millisecond
	s.install(t)
	var running sync.WaitGroup
	for range flips {
		running.Go(func() {
			cmd := exec.Command(os.Args[0], "-test.run=^TestFlipOfOneDesk$", "-test.count=1")
			cmd.Env = append(os.Environ(), oneDeskForge+"="+s.srv.URL, oneDeskHome+"="+os.Getenv("HOME"))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("a flip failed: %v\n%s", err, out)
			}
		})
	}
	running.Wait()
	t.Logf("%d flips had at most %d requests in flight", flips, s.peak)
	// A flip that started alone may still be finishing the seven it sent beside its first.
	if limit := flips + deskkit.ForgeReadWidth() - 1; s.peak > limit {
		t.Errorf("%d requests in flight at once, want at most %d", s.peak, limit)
	}
}

const oneDeskForge, oneDeskHome = "DESKFLIP_TEST_FORGE", "DESKFLIP_TEST_HOME"

// TestFlipOfOneDesk is one process of TestTwentyFlipsAtOnce.
func TestFlipOfOneDesk(t *testing.T) {
	forge := os.Getenv(oneDeskForge)
	if forge == "" {
		t.Skip("run by TestTwentyFlipsAtOnce")
	}
	t.Setenv("HOME", os.Getenv(oneDeskHome))
	forgeAPIBase = forge
	mintTokenFn = func(string, string) (string, string, error) { return stubToken, "reviewer-token-stub", nil }
	if rc := run([]string{"7", "--repo", privateCIRepo, "--dry-run"}); rc != deskkit.ExitOK {
		t.Fatalf("rc = %d", rc)
	}
}

// TestLastReadWaits: the last look at the change starts only when every read asked for before it has
// been answered, even one that no condition came to use.
func TestLastReadWaits(t *testing.T) {
	s := newStub()
	s.install(t)
	fr := deskkit.ForgeRepo{Owner: "example-org", Name: "private"}
	ahead := newReads(&deskkit.GitHubForge{Token: stubToken, BaseURL: s.srv.URL})
	defer ahead.stop()
	var answered atomic.Bool
	deskkit.Ahead(ahead.ReadAhead, func() (int, error) {
		time.Sleep(200 * time.Millisecond)
		answered.Store(true)
		return 0, nil
	})
	if _, _, _, err := readLast(ahead, flipOpts{pr: 7}, ahead.Forge(), fr); err != nil {
		t.Fatal(err)
	}
	if !answered.Load() {
		t.Error("the last read of the change was made while an earlier read was still in flight")
	}
}

// TestFinalReadsAreLast: the change and then its reviews are read again, one after the other, only
// after every other read has been answered, and nothing but the mutation follows them.
func TestFinalReadsAreLast(t *testing.T) {
	s := newStub()
	s.reviews = approvalAtHead(t, headSHA)
	s.answerAfter = 100 * time.Millisecond
	s.install(t)
	if rc := run([]string{"7", "--repo", privateCIRepo}); rc != deskkit.ExitOK {
		t.Fatalf("rc = %d", rc)
	}
	flipAt := slices.IndexFunc(s.requests, func(r recordedReq) bool { return strings.Contains(r.Body, "markPullRequestReadyForReview") })
	if flipAt < 2 {
		t.Fatalf("no ready mutation in %v", s.requests)
	}
	for i, want := range []string{"/pulls/7", "/pulls/7/reviews"} {
		if r := s.requests[flipAt-2+i]; r.Method != http.MethodGet || !strings.HasSuffix(r.Path, want) {
			t.Errorf("%s was answered where the final read of %s belongs", r, want)
		}
	}
	if s.count(http.MethodGet, "/pulls/7/reviews") != 2 {
		t.Errorf("the reviews were not read again: %v", s.requests)
	}
	// Each was sent only after every read before it had been answered.
	for i := flipAt - 2; i < flipAt; i++ {
		if s.roundOf[i] <= slices.Max(s.roundOf[:i]) {
			t.Errorf("a final read overlapped an earlier read: rounds %v", s.roundOf[:flipAt])
		}
	}
}
