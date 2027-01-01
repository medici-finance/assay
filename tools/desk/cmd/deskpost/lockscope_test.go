package main

// lockscope_test.go — what the audit lock covers, how many requests a verb makes, and what a run
// does about everything that can change between its preparation and its write.

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// auditLockFree reports whether the desk audit lock can be taken right now.
func auditLockFree(t *testing.T) bool {
	t.Helper()
	dir, err := deskDir()
	if err != nil {
		t.Errorf("state dir: %v", err)
		return false
	}
	f, err := os.OpenFile(filepath.Join(dir, deskkit.AuditLockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return true // no state dir yet: nobody can hold it
	}
	defer func() { _ = f.Close() }()
	if deskkit.TryLockExclusive(f) != nil {
		return false
	}
	_ = deskkit.UnlockFile(f)
	return true
}

type seenRequest struct {
	what string
	free bool // the audit lock was free while the forge handled it
}

// watchLock records, for every request f serves, whether the audit lock was held.
func watchLock(t *testing.T, f *fakeGH) func() []seenRequest {
	t.Helper()
	var mu sync.Mutex
	var seen []seenRequest
	f.intercept = func(method, path string) (int, bool) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, seenRequest{method + " " + path, auditLockFree(t)})
		return 0, false
	}
	return func() []seenRequest { mu.Lock(); defer mu.Unlock(); return append([]seenRequest(nil), seen...) }
}

func underLock(seen []seenRequest) (held []string) {
	for _, s := range seen {
		if !s.free {
			held = append(held, s.what)
		}
	}
	return held
}

const pullPath = "/repos/" + exampleRepo + "/pulls/1"

// The audit lock is held for the last reads and the write only. It used to span every request,
// so twenty commands on one host ran one behind the other until the later ones gave up.
func TestAuditLockCoversOnlyTheWriteWindow(t *testing.T) {
	cases := []struct {
		name string
		args func(t *testing.T) []string
		held []string // every request allowed under the lock
	}{
		{"ready", func(*testing.T) []string { return readyArgs(exampleRepo) }, []string{
			"GET " + pullPath, "GET " + pullPath + "/reviews",
			"POST /graphql", "GET " + pullPath, // the flip, then the post-flip merge check
		}},
		{"ready --dry-run", func(*testing.T) []string { return append(readyArgs(exampleRepo), "--dry-run") }, nil},
		{"review", func(t *testing.T) []string {
			return reviewArgs(exampleRepo, "1", "approve", testHead, writeBody(t, "rev.md", okReviewBody))
		}, []string{"GET " + pullPath, "GET " + pullPath + "/reviews", "POST " + pullPath + "/reviews"}},
		{"review --dry-run", func(t *testing.T) []string {
			return append(reviewArgs(exampleRepo, "1", "approve", testHead, writeBody(t, "rev.md", okReviewBody)), "--dry-run")
		}, nil},
		{"comment", func(t *testing.T) []string {
			return []string{"comment", exampleRepo, "1", "--body-file", writeBody(t, "c.md", "a note\n")}
		}, []string{"POST /repos/" + exampleRepo + "/issues/1/comments"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, errBuf := setupFake(t)
			f.status = greenStatus()
			if strings.HasPrefix(tc.name, "ready") {
				f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
			}
			seen := watchLock(t, f)
			if code := run(tc.args(t)); code != deskkit.ExitOK {
				t.Fatalf("exit = %d: %s", code, errBuf)
			}
			left := append([]string(nil), tc.held...)
			for _, h := range underLock(seen()) {
				i := indexOf(left, h)
				if i < 0 {
					t.Errorf("%s was sent while the audit lock was held", h)
					continue
				}
				left = append(left[:i], left[i+1:]...)
			}
			if len(left) != 0 {
				t.Errorf("sent without the audit lock, want them under it: %v", left)
			}
		})
	}
}

func indexOf(list []string, want string) int {
	for i, s := range list {
		if s == want {
			return i
		}
	}
	return -1
}

// A refusal found while preparing does not take the lock to any request either.
func TestRefusalMakesNoRequestUnderTheLock(t *testing.T) {
	f, _ := setupFake(t)
	f.status = greenStatus()
	f.reviews = []reviewInfo{appReview("CHANGES_REQUESTED", testHead, "## Review\n\nVerdict: request-changes\n")}
	seen := watchLock(t, f)
	if code := run(readyArgs(exampleRepo)); code != deskkit.ExitRefused {
		t.Fatalf("exit = %d, want %d", code, deskkit.ExitRefused)
	}
	if held := underLock(seen()); len(held) != 0 {
		t.Fatalf("requests under the audit lock: %v", held)
	}
	if n := len(auditEntries(t)); n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}
}

// The number of requests a verb makes, and of logins, has a ceiling: none may make more than it
// did when it made them one after another (18, 16, 17, 10, 5 and 3).
func TestRequestCeilings(t *testing.T) {
	cases := []struct {
		name string
		max  int
		args func(t *testing.T) []string
	}{
		{"ready", 17, func(*testing.T) []string { return readyArgs(exampleRepo) }},
		{"ready --dry-run", 15, func(*testing.T) []string { return append(readyArgs(exampleRepo), "--dry-run") }},
		{"review", 16, func(t *testing.T) []string {
			return reviewArgs(exampleRepo, "1", "approve", testHead, writeBody(t, "rev.md", okReviewBody))
		}},
		{"review --dry-run", 9, func(t *testing.T) []string {
			return append(reviewArgs(exampleRepo, "1", "approve", testHead, writeBody(t, "rev.md", okReviewBody)), "--dry-run")
		}},
		{"comment", 4, func(t *testing.T) []string {
			return []string{"comment", exampleRepo, "1", "--body-file", writeBody(t, "c.md", "a note\n")}
		}},
		{"comment --head", 5, func(t *testing.T) []string {
			return []string{"comment", exampleRepo, "1", "--body-file", writeBody(t, "c.md", "a note\n"), "--head", testHead}
		}},
		{"comment --dry-run", 3, func(t *testing.T) []string {
			return []string{"comment", exampleRepo, "1", "--body-file", writeBody(t, "c.md", "a note\n"), "--dry-run"}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, errBuf := setupFake(t)
			f.status = greenStatus()
			if strings.HasPrefix(tc.name, "ready") {
				f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
			}
			if code := run(tc.args(t)); code != deskkit.ExitOK {
				t.Fatalf("exit = %d: %s", code, errBuf)
			}
			if len(f.hits) > tc.max {
				t.Errorf("%d requests, want at most %d: %v", len(f.hits), tc.max, f.hits)
			}
			if n := f.hitCount("POST", "/access_tokens"); n != 1 {
				t.Errorf("%d logins, want 1", n)
			}
		})
	}
}

// Preparation asks for its reads together, and for no more at a time than the host has places.
func TestPreparationReadsSideBySide(t *testing.T) {
	setupFake(t)
	s := &slowForge{delay: 40 * time.Millisecond}
	forgeAPIBase = s.serve(t, readyFixture())
	if code := run(append(readyArgs(exampleRepo), "--dry-run")); code != deskkit.ExitOK {
		t.Fatalf("exit = %d", code)
	}
	if p := s.peak.Load(); p < 4 || p > int64(deskkit.ForgeReadWidth()) {
		t.Fatalf("at most %d requests were open at once, want between 4 and %d", p, deskkit.ForgeReadWidth())
	}
}

// --- what changes while a run is preparing or waiting for the lock ---

// queueRun starts a command while another writer holds the audit lock, waits until it has
// prepared and is waiting, applies change to the forge, and lets it have the lock.
func queueRun(t *testing.T, f *fakeGH, args []string, change func()) (code int, errText string) {
	t.Helper()
	s := &slowForge{}
	base := s.serve(t, f)
	release := holdAuditLock(t)
	p := startPost(t, base, args...)
	p.waitQueued(t)
	if s.requests.Load() == 0 {
		t.Fatal("the command did not prepare before it waited for the lock")
	}
	s.mu.Lock()
	change()
	s.mu.Unlock()
	release()
	r := p.wait()
	return r.code, r.err
}

// A run that queued for the lock trusts nothing it read before the queue.
func TestQueuedReadyDecidesOnWhatIsThereNow(t *testing.T) {
	cases := []struct {
		name   string
		change func(f *fakeGH)
		code   int
		flips  int
		says   string
	}{
		{"nothing changed", func(*fakeGH) {}, deskkit.ExitOK, 1, ""},
		{"the head moved past the approval", func(f *fakeGH) { f.pullHeads = []string{testNewHead} },
			deskkit.ExitRefused, 0, "not the current head " + short(testNewHead)},
		{"the head moved and the new one is approved", func(f *fakeGH) {
			f.pullHeads = []string{testNewHead}
			f.reviews = append(f.reviews, appReview("APPROVED", testNewHead, okReviewBody))
		}, deskkit.ExitOK, 1, ""},
		{"the reviewer asked for changes", func(f *fakeGH) {
			f.reviews = append(f.reviews, appReview("CHANGES_REQUESTED", testHead, "## Review\n\nVerdict: request-changes\n"))
		}, deskkit.ExitRefused, 0, "CHANGES_REQUESTED"},
		{"a check failed", func(f *fakeGH) { f.status.Statuses[0].State = "failure" },
			deskkit.ExitRefused, 0, "CI is not green"},
		{"someone else made it ready", func(f *fakeGH) { f.prDraft = false },
			deskkit.ExitRefused, 0, "not open+draft"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupFake(t)
			f := readyFixture()
			code, text := queueRun(t, f, readyArgs(exampleRepo), func() { tc.change(f) })
			if code != tc.code || f.flips != tc.flips || !strings.Contains(text, tc.says) {
				t.Fatalf("exit = %d, flips = %d, want %d and %d with %q:\n%s", code, f.flips, tc.code, tc.flips, tc.says, text)
			}
			if e := auditEntries(t); len(e) != 1 {
				t.Fatalf("audit rows = %d, want 1", len(e))
			}
		})
	}
}

// A comment pinned to a head is refused when that head moved while the run waited.
func TestQueuedCommentKeepsItsHeadPin(t *testing.T) {
	setupFake(t)
	f := readyFixture()
	code, text := queueRun(t, f, []string{"comment", exampleRepo, "1", "--body-file", writeBody(t, "c.md", "a note\n"), "--head", testHead},
		func() { f.pullHeads = []string{testNewHead} })
	if code != deskkit.ExitRefused || f.postedCmt != 0 {
		t.Fatalf("exit = %d, posted = %d, want a refusal and no comment:\n%s", code, f.postedCmt, text)
	}
}

// The same pin holds when nobody was queued: the head is read again right before the post.
func TestCommentHeadPinIsReadAgainBeforeThePost(t *testing.T) {
	f, errBuf := setupFake(t)
	f.pullHeads = []string{testHead, testNewHead}
	args := []string{"comment", exampleRepo, "1", "--body-file", writeBody(t, "c.md", "a note\n"), "--head", testHead}
	if code := run(args); code != deskkit.ExitRefused || f.postedCmt != 0 {
		t.Fatalf("exit = %d, posted = %d, want a refusal and no comment", code, f.postedCmt)
	}
	if !strings.Contains(errBuf.String(), "no longer") {
		t.Fatalf("stderr = %s", errBuf)
	}
}

// A verdict that reached the change after this run's first look — posted by a run that then died
// before its audit row, or from another state directory — is found by the last read.
func TestReviewPostedDuringPreparationIsNotPostedAgain(t *testing.T) {
	f, _ := setupFake(t)
	f.reviews = []reviewInfo{}
	f.reviewsAfterFirstRead = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
	args := reviewArgs(exampleRepo, "1", "approve", testHead, writeBody(t, "rev.md", okReviewBody))
	if code := run(args); code != deskkit.ExitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if f.postedReview != 0 {
		t.Fatal("the same verdict was posted a second time")
	}
	if e := lastAudit(t); e.Result != deskkit.ResultNoop {
		t.Fatalf("audit result = %q, want %q", e.Result, deskkit.ResultNoop)
	}
}

// A head that moves between the checks and the last read, with nobody queued, is the refusal it
// always was.
func TestReadyHeadMovedDuringChecksStillRefuses(t *testing.T) {
	f, errBuf := setupFake(t)
	f.status = greenStatus()
	f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
	f.pullHeads = []string{testHead, testNewHead}
	if code := run(readyArgs(exampleRepo)); code != deskkit.ExitRefused || f.flips != 0 {
		t.Fatalf("exit = %d, flips = %d, want a refusal", code, f.flips)
	}
	if !strings.Contains(errBuf.String(), "head moved during checks") {
		t.Fatalf("stderr = %s", errBuf)
	}
}

// When several conditions fail, the one reported is the first in the verb's order, however the
// reads that found them arrived.
func TestRefusalOrderIsTheVerbsOrder(t *testing.T) {
	broken := []struct {
		says string
		fix  func(f *fakeGH)
	}{
		{"not open+draft", func(f *fakeGH) { f.prDraft = true }},
		{"public-repo gate", func(f *fakeGH) { f.repoVisibility = "private" }},
		{"no APPROVED/CHANGES_REQUESTED", func(f *fakeGH) {
			f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
		}},
		{"CI is not green", func(f *fakeGH) { f.status = greenStatus() }},
		{"read 1 changed files", func(f *fakeGH) { f.changedFilesCount = 0 }},
		{"already reverted this head", func(f *fakeGH) {
			f.intercept = nil
		}},
	}
	f, errBuf := setupFake(t)
	f.prDraft, f.repoVisibility, f.changedFilesCount = false, "odd", 7
	f.status = greenStatus()
	f.status.Statuses[0].State = "failure"
	f.intercept = func(method, path string) (int, bool) {
		return http.StatusInternalServerError, method == http.MethodGet && strings.HasSuffix(path, "/issues/1/comments")
	}
	for _, b := range broken {
		errBuf.Reset()
		if code := run(readyArgs(exampleRepo)); code == deskkit.ExitOK {
			t.Fatalf("flipped with %q still broken", b.says)
		}
		if !strings.Contains(errBuf.String(), b.says) {
			t.Fatalf("want the refusal that says %q first, got: %s", b.says, errBuf)
		}
		b.fix(f)
		resetLedger(t)
	}
	if code := run(readyArgs(exampleRepo)); code != deskkit.ExitOK || f.flips != 1 {
		t.Fatalf("exit = %d, flips = %d after every condition was repaired: %s", code, f.flips, errBuf)
	}
}

func resetLedger(t *testing.T) {
	t.Helper()
	dir, err := deskDir()
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(dir, "audit.jsonl"))
}

// A spent budget is reported before anything else and costs the forge no request.
func TestSpentBudgetMakesNoRequest(t *testing.T) {
	f, _ := setupFake(t)
	f.prDraft = false
	pr := 1
	for range deskkit.RateLimitPerPRPerHour {
		if err := deskkit.Log(deskkit.Entry{Tool: toolName, Verb: "seed", Repo: exampleRepo, PR: &pr, Result: deskkit.ResultOK}); err != nil {
			t.Fatal(err)
		}
	}
	if code := run(readyArgs(exampleRepo)); code != deskkit.ExitRateLimited || len(f.hits) != 0 {
		t.Fatalf("exit = %d, requests = %v, want %d and none", code, f.hits, deskkit.ExitRateLimited)
	}
}

// --- logins that expire ---

// expiringLogins gives out a new token per login and answers 401 to every token but the newest
// once expire has been called.
type expiringLogins struct {
	mu     sync.Mutex
	logins int
	valid  string
	next   http.Handler
}

func (l *expiringLogins) expire() { l.mu.Lock(); l.valid = ""; l.mu.Unlock() }

func (l *expiringLogins) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	if strings.HasSuffix(r.URL.Path, "/access_tokens") {
		l.logins++
		l.valid = fmt.Sprintf("login-%d", l.logins)
		_, _ = fmt.Fprintf(rw(w, http.StatusCreated), `{"token":%q}`, l.valid)
		l.mu.Unlock()
		return
	}
	ok := l.valid != "" && strings.HasSuffix(r.Header.Get("Authorization"), " "+l.valid)
	l.mu.Unlock()
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	l.next.ServeHTTP(w, r)
}

func rw(w http.ResponseWriter, code int) http.ResponseWriter { w.WriteHeader(code); return w }

// A login that expires during preparation, or between preparation and the write, is renewed once
// and the write lands.
func TestExpiredLoginIsRenewedOnce(t *testing.T) {
	cases := []struct {
		name, expireAt string // the request whose arrival expires the login
		args           func(t *testing.T) []string
		landed         func(f *fakeGH) int
	}{
		{"ready, during preparation", "GET " + pullPath, func(*testing.T) []string { return readyArgs(exampleRepo) },
			func(f *fakeGH) int { return f.flips }},
		{"ready, after preparation", "GET /repos/" + exampleRepo + "/issues/1/comments", func(*testing.T) []string { return readyArgs(exampleRepo) },
			func(f *fakeGH) int { return f.flips }},
		{"comment, before the post", "GET /repos/" + exampleRepo, func(t *testing.T) []string {
			return []string{"comment", exampleRepo, "1", "--body-file", writeBody(t, "c.md", "a note\n")}
		}, func(f *fakeGH) int { return f.postedCmt }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, errBuf := setupFake(t)
			f.status = greenStatus()
			f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
			logins := &expiringLogins{next: http.HandlerFunc(f.handler)}
			var once sync.Once
			f.intercept = func(method, path string) (int, bool) {
				if method+" "+path == tc.expireAt {
					once.Do(logins.expire)
				}
				return 0, false
			}
			srv := httptest.NewServer(logins)
			t.Cleanup(srv.Close)
			forgeAPIBase = srv.URL
			if code := run(tc.args(t)); code != deskkit.ExitOK || tc.landed(f) != 1 {
				t.Fatalf("exit = %d, landed = %d: %s", code, tc.landed(f), errBuf)
			}
			if logins.logins != 2 {
				t.Fatalf("%d logins, want 2: the first and one renewal", logins.logins)
			}
		})
	}
}

// --- many processes on one host ---

func countResults(entries []deskkit.Entry) map[string]int {
	n := map[string]int{}
	for _, e := range entries {
		n[e.Result]++
	}
	return n
}

// Twenty ready flips started together on twenty changes all land, each with one audit row, and
// together they have little more than one request each open: the places of the host are shared, and
// only the one that holds the audit lock reads without one.
func TestTwentyReadyAtOnceAllLand(t *testing.T) {
	setupFake(t)
	const n = 20
	s := &slowForge{delay: 20 * time.Millisecond}
	fakes, bases, argv := make([]*fakeGH, n), make([]string, n), make([][]string, n)
	for i := range n {
		fakes[i] = readyFixture()
		bases[i] = s.serve(t, fakes[i])
		argv[i] = []string{"ready", exampleRepo, fmt.Sprint(i + 1)}
	}
	for i, r := range postAtOnce(t, bases, argv) {
		if r.code != deskkit.ExitOK || fakes[i].flips != 1 {
			t.Errorf("change %d: exit = %d, flips = %d: %s", i+1, r.code, fakes[i].flips, r.err)
		}
	}
	if got := countResults(auditEntries(t)); got[deskkit.ResultOK] != n || len(got) != 1 {
		t.Errorf("audit rows = %v, want %d ok", got, n)
	}
	if limit := int64(n + deskkit.ForgeReadWidth() - 1 + landingReads - 1); s.peak.Load() > limit {
		t.Errorf("%d requests were open at once, want at most %d", s.peak.Load(), limit)
	}
}

// takeAllReadPlaces takes every place the host has for forge requests, as other desk commands
// reading at the same time do.
func takeAllReadPlaces(t *testing.T) {
	t.Helper()
	dir, err := deskDir()
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(dir, "forge-reads")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := range deskkit.ForgeReadWidth() {
		f, err := os.OpenFile(filepath.Join(dir, fmt.Sprintf("slot-%02d", i)), os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if err := deskkit.TryLockExclusive(f); err != nil {
			t.Fatalf("place %d is not free: %v", i, err)
		}
		t.Cleanup(func() { _ = f.Close() })
	}
}

// With every place taken by other commands, a run prepares one request at a time and is not
// refused. Under the audit lock it asks for no place: every other writer on the host waits for it.
func TestReadsWithoutAFreePlace(t *testing.T) {
	for _, verb := range []string{"ready", "ready --dry-run", "review"} {
		t.Run(verb, func(t *testing.T) {
			f, errBuf := setupFake(t)
			f.status = greenStatus()
			args := reviewArgs(exampleRepo, "1", "approve", testHead, writeBody(t, "rev.md", okReviewBody))
			if verb != "review" {
				f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
				args = append(readyArgs(exampleRepo), strings.Fields(verb)[1:]...)
			}
			s := &slowForge{delay: 40 * time.Millisecond}
			forgeAPIBase = s.serve(t, f)
			takeAllReadPlaces(t)
			var before int64
			code := runQueued(t, args, func() { before = s.peak.Load(); s.peak.Store(0) })
			if code != deskkit.ExitOK {
				t.Fatalf("exit = %d: %s", code, errBuf)
			}
			if before != 1 {
				t.Errorf("%d requests were open at once before the lock, want 1", before)
			}
			if after := s.peak.Load(); !strings.HasSuffix(verb, "--dry-run") && after < 3 {
				t.Errorf("%d requests were open at once under the lock, want its reads side by side", after)
			}
			if n := len(auditEntries(t)); n != 1 {
				t.Errorf("audit rows = %d, want 1", n)
			}
		})
	}
}

// Several sessions doing the same thing to one change at the same moment do it once.
func TestSameWriteAtOnceLandsOnce(t *testing.T) {
	const n = 5
	cases := []struct {
		name   string
		args   func(t *testing.T) []string
		landed func(f *fakeGH) int
	}{
		{"ready", func(*testing.T) []string { return readyArgs(exampleRepo) }, func(f *fakeGH) int { return f.flips }},
		{"review", func(t *testing.T) []string {
			return reviewArgs(exampleRepo, "1", "approve", testHead, writeBody(t, "rev.md", okReviewBody))
		}, func(f *fakeGH) int { return f.postedReview }},
		{"comment", func(t *testing.T) []string {
			return []string{"comment", exampleRepo, "1", "--body-file", writeBody(t, "c.md", "a note\n")}
		}, func(f *fakeGH) int { return f.postedCmt }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupFake(t)
			f := readyFixture()
			if tc.name == "review" {
				f.reviews = nil
			}
			s := &slowForge{delay: 20 * time.Millisecond}
			base := s.serve(t, f)
			bases, argv := make([]string, n), make([][]string, n)
			for i := range n {
				bases[i], argv[i] = base, tc.args(t)
			}
			for i, r := range postAtOnce(t, bases, argv) {
				if r.code != deskkit.ExitOK {
					t.Errorf("run %d: exit = %d: %s", i, r.code, r.err)
				}
			}
			if tc.landed(f) != 1 {
				t.Errorf("landed %d times, want once", tc.landed(f))
			}
			if got := countResults(auditEntries(t)); got[deskkit.ResultOK] != 1 || got[deskkit.ResultNoop] != n-1 {
				t.Errorf("audit rows = %v, want 1 ok and %d noop", got, n-1)
			}
		})
	}
}

// Sessions that together ask for more writes than the budget holds get exactly the budget.
func TestWritesAtOnceKeepTheBudget(t *testing.T) {
	setupFake(t)
	pr := 1
	const room, n = 3, 8
	for range deskkit.RateLimitPerPRPerHour - room {
		if err := deskkit.Log(deskkit.Entry{Tool: toolName, Verb: "seed", Repo: exampleRepo, PR: &pr, Result: deskkit.ResultOK}); err != nil {
			t.Fatal(err)
		}
	}
	f := readyFixture()
	s := &slowForge{delay: 20 * time.Millisecond}
	base := s.serve(t, f)
	bases, argv := make([]string, n), make([][]string, n)
	for i := range n {
		body := writeBody(t, fmt.Sprintf("c%d.md", i), fmt.Sprintf("note %d\n", i))
		bases[i], argv[i] = base, []string{"comment", exampleRepo, "1", "--body-file", body}
	}
	codes := map[int]int{}
	for _, r := range postAtOnce(t, bases, argv) {
		codes[r.code]++
	}
	if f.postedCmt != room || codes[deskkit.ExitOK] != room || codes[deskkit.ExitRateLimited] != n-room {
		t.Fatalf("posted %d, exits %v, want %d posted and %d refused", f.postedCmt, codes, room, n-room)
	}
}

// A process killed while it holds the lock leaves the next one free to go on, and what it had
// posted is not posted again.
func TestKilledHolderDoesNotBlockOrDuplicate(t *testing.T) {
	setupFake(t)
	f := readyFixture()
	f.reviews = nil
	var stop sync.Once
	posted, killed := make(chan struct{}), make(chan struct{})
	args := reviewArgs(exampleRepo, "1", "approve", testHead, writeBody(t, "rev.md", okReviewBody))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/reviews") {
			f.handler(httptest.NewRecorder(), r) // the forge took it; the answer never arrives
			stop.Do(func() { close(posted) })
			<-killed
			return
		}
		f.handler(w, r)
	}))
	t.Cleanup(srv.Close)
	first := startPost(t, srv.URL, args...)
	select {
	case <-posted:
	case <-time.After(30 * time.Second):
		close(killed)
		t.Fatal("the first run never posted")
	}
	second := startPost(t, srv.URL, args...)
	_ = first.cmd.Process.Kill()
	_ = first.wait()
	close(killed)
	if r := second.wait(); r.code != deskkit.ExitOK || f.postedReview != 1 {
		t.Fatalf("exit = %d, posted = %d, want the second run to find the first one's verdict: %s", r.code, f.postedReview, r.err)
	}
}
