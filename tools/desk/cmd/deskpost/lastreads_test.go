package main

// lastreads_test.go — what changes on the forge while a run's own reads are on their way. The reads
// go out side by side, so one that takes long leaves the others older than they would be one after
// another. Whatever the run decides on last must be asked for after all of them have answered.

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// slowRead makes the nth GET whose path ends in suffix take long and changes the forge while it is
// open, after the reads sent beside it have answered. n = 0 means the first one after arm.
type slowRead struct {
	suffix string
	n      int
	change func(f *fakeGH)
	before bool // the slow read answers from after the change

	mu    sync.Mutex
	armed bool
	seen  int
	fired bool
}

func (s *slowRead) arm() { s.mu.Lock(); s.armed = true; s.mu.Unlock() }

func (s *slowRead) isIt(r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fired || !s.armed || r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, s.suffix) {
		return false
	}
	s.seen++
	s.fired = s.seen >= s.n
	return s.fired
}

func (s *slowRead) serve(t *testing.T, f *fakeGH) {
	t.Helper()
	var mu sync.Mutex // the fake answers one request at a time; change runs under it
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slow := s.isIt(r)
		if slow {
			time.Sleep(250 * time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		if slow && s.before {
			s.change(f)
		}
		f.handler(w, r)
		if slow && !s.before {
			s.change(f)
		}
	}))
	t.Cleanup(srv.Close)
	forgeAPIBase = srv.URL
}

// runQueued runs args while another writer holds the audit lock, and calls released once the run
// has prepared, right before it gets the lock.
func runQueued(t *testing.T, args []string, released func()) int {
	t.Helper()
	release := holdAuditLock(t)
	waiting := make(chan struct{})
	lockQueued = func() { close(waiting) }
	defer func() { lockQueued = nil }()
	done := make(chan int)
	go func() { done <- run(args) }()
	select {
	case <-waiting:
	case code := <-done:
		t.Fatalf("the run ended with exit %d without waiting for the lock", code)
	case <-time.After(60 * time.Second):
		t.Fatal("the run never waited for the lock")
	}
	released()
	release()
	return <-done
}

const commentsPath = "/issues/1/comments"

// A flip is decided on what the change is once every other read has answered, whether or not the
// run had to wait for the lock.
func TestReadySeesWhatChangesDuringItsReads(t *testing.T) {
	headMoves := func(f *fakeGH) { f.pullHeads = []string{testNewHead} }
	reviewed := func(state, body string) func(f *fakeGH) {
		return func(f *fakeGH) { f.reviews = append(f.reviews, appReview(state, testHead, body)) }
	}
	cases := []struct {
		name, slow string
		// lastRead: slow is the last read of its kind, which is the 2nd, or the 3rd when queued.
		lastRead bool
		change   func(f *fakeGH)
		code     int
		says     string
	}{
		{"head moves during the CI read", "/status", false, headMoves, deskkit.ExitRefused, "head moved during checks"},
		{"head moves during the comments read", commentsPath, false, headMoves, deskkit.ExitRefused, "head moved during checks"},
		{"hold written during the CI read", "/status", false, func(f *fakeGH) {
			f.prBody = "Hold-until: #77\n"
			f.deps = map[int]string{77: "open"}
		}, deskkit.ExitUnverifiable, "hold-until"},
		{"head returned to draft during the CI read", "/status", false, func(f *fakeGH) {
			f.issueComments = []map[string]any{revertComment(900, reviewerBotDisplay(), testHead)}
		}, deskkit.ExitUnverifiable, "already returned PR #1 to draft"},
		{"changes requested during the label read", "/timeline", false,
			reviewed("CHANGES_REQUESTED", "## Review\n\nVerdict: request-changes\n"), deskkit.ExitRefused, "CHANGES_REQUESTED"},
		{"security pass withdrawn during the label read", "/timeline", false,
			reviewed("CHANGES_REQUESTED", "## Review\n\nSecurity-Review: fail\n"), deskkit.ExitRefused, "RETRACTED"},
		{"finding posted during the last read of the change", "/pulls/1", true,
			reviewed("COMMENTED", undeclaredLine), deskkit.ExitRefused, "undeclared desk decision"},
		{"change closed during the CI read", "/status", false,
			func(f *fakeGH) { f.prState = "closed" }, deskkit.ExitRefused, "not open+draft (state=closed, draft=true)"},
		{"change left draft during the CI read", "/status", false,
			func(f *fakeGH) { f.prDraft = false }, deskkit.ExitRefused, "not open+draft (state=open, draft=false)"},
		{"security pass gone during the label read", "/timeline", false,
			func(f *fakeGH) { f.reviews = f.reviews[1:] }, deskkit.ExitRefused, "no App review at head"},
	}
	for _, tc := range cases {
		for _, queued := range []bool{false, true} {
			name := tc.name
			if queued {
				name += ", after waiting for the lock"
			}
			t.Run(name, func(t *testing.T) {
				f, errBuf := setupFake(t)
				f.status = greenStatus()
				f.files = []string{"secrets/prod/token.yaml"} // risk-classed: the flip needs the security pass
				f.reviews = []reviewInfo{appReview("COMMENTED", testHead, secBody), appReview("APPROVED", testHead, okReviewBody)}
				s := &slowRead{suffix: tc.slow, change: tc.change}
				if tc.lastRead {
					s.n = 2
				}
				s.serve(t, f)
				var code int
				if queued {
					code = runQueued(t, readyArgs(exampleRepo), s.arm)
				} else {
					s.arm()
					code = run(readyArgs(exampleRepo))
				}
				if !s.fired {
					t.Fatalf("%s was never read; exit = %d: %s", tc.slow, code, errBuf)
				}
				if f.flips != 0 || code != tc.code || !strings.Contains(errBuf.String(), tc.says) {
					t.Fatalf("flips = %d, exit = %d, want none and %d with %q:\n%s", f.flips, code, tc.code, tc.says, errBuf)
				}
			})
		}
	}
}

// Under the lock the files are asked for beside the change, on the head preparation saw. When the
// change turns out to have a new head, that head's files decide whether it needs a security pass.
func TestQueuedReadyReadsTheNewHeadsFiles(t *testing.T) {
	f, errBuf := setupFake(t)
	f.status = greenStatus()
	f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody), appReview("APPROVED", testNewHead, okReviewBody)}
	s := &slowRead{suffix: "/pulls/1", before: true, change: func(f *fakeGH) {
		f.pullHeads = []string{testNewHead}
		f.files = []string{"secrets/prod/token.yaml"}
	}}
	s.serve(t, f)
	code := runQueued(t, readyArgs(exampleRepo), s.arm)
	if code != deskkit.ExitRefused || f.flips != 0 || !strings.Contains(errBuf.String(), "risk-classed") {
		t.Fatalf("exit = %d, flips = %d, want the security gate's refusal: %s", code, f.flips, errBuf)
	}
}

// A verdict that reaches the change while this run's reads are open is not posted a second time,
// and a verdict does not land on a head that moved meanwhile.
func TestReviewSeesWhatChangesDuringItsReads(t *testing.T) {
	same := func(f *fakeGH) { f.reviews = append(f.reviews, appReview("APPROVED", testHead, okReviewBody)) }
	cases := []struct {
		name, slow string
		n          int
		change     func(f *fakeGH)
		code       int
	}{
		{"same verdict during the files read", "/files", 0, same, deskkit.ExitOK},
		{"same verdict during the last read of the change", "/pulls/1", 2, same, deskkit.ExitOK},
		{"head moves during the files read", "/files", 0, func(f *fakeGH) { f.pullHeads = []string{testNewHead} }, deskkit.ExitRefused},
	}
	for _, tc := range cases {
		for _, queued := range []bool{false, true} {
			name := tc.name
			if queued {
				name += ", after waiting for the lock"
			}
			t.Run(name, func(t *testing.T) {
				f, errBuf := setupFake(t)
				s := &slowRead{suffix: tc.slow, n: tc.n, change: tc.change}
				s.serve(t, f)
				args := reviewArgs(exampleRepo, "1", "approve", testHead, writeBody(t, "rev.md", okReviewBody))
				var code int
				if queued {
					code = runQueued(t, args, s.arm)
				} else {
					s.arm()
					code = run(args)
				}
				if !s.fired || f.postedReview != 0 || code != tc.code {
					t.Fatalf("slow read made = %t, posted = %d, exit = %d, want true, none and %d:\n%s",
						s.fired, f.postedReview, code, tc.code, errBuf)
				}
			})
		}
	}
}

// The last two reads of a flip are sent when every other read has answered.
func TestLastReadsStartAfterEveryOtherRead(t *testing.T) {
	for _, queued := range []bool{false, true} {
		f, errBuf := setupFake(t)
		f.status = greenStatus()
		f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
		type span struct {
			path       string
			begin, end time.Time
		}
		var mu, one sync.Mutex
		var spans []*span
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			s := &span{path: r.Method + " " + r.URL.Path, begin: time.Now()}
			mu.Lock()
			spans = append(spans, s)
			mu.Unlock()
			time.Sleep(20 * time.Millisecond)
			one.Lock()
			f.handler(w, r)
			one.Unlock()
			mu.Lock()
			s.end = time.Now()
			mu.Unlock()
		}))
		t.Cleanup(srv.Close)
		forgeAPIBase = srv.URL
		var code int
		if queued {
			code = runQueued(t, readyArgs(exampleRepo), func() {})
		} else {
			code = run(readyArgs(exampleRepo))
		}
		if code != deskkit.ExitOK {
			t.Fatalf("exit = %d: %s", code, errBuf)
		}
		flip := 0
		for i, s := range spans {
			if s.path == "POST /graphql" {
				flip = i
				break
			}
		}
		if flip < 3 {
			t.Fatalf("no flip after its reads: %d requests", len(spans))
		}
		last := spans[flip-2 : flip]
		for _, l := range last {
			if l.path != "GET "+pullPath && l.path != "GET "+pullPath+"/reviews" {
				t.Errorf("queued=%t: %s is among the last two reads", queued, l.path)
			}
			for _, s := range spans[:flip-2] {
				if s.end.After(l.begin) {
					t.Errorf("queued=%t: %s was still open when the last %s was sent", queued, s.path, l.path)
				}
			}
		}
	}
}

// A read whose answer the verb turns out not to need is waited for all the same: the last reads
// start after it. A stamped verdict does not look at the files it asked for early.
func TestLastReadsWaitForAnUnusedRead(t *testing.T) {
	f, errBuf := setupFake(t)
	f.stamp(strongStampBy(deskDispatcherLogin(t))...)
	s := &slowRead{suffix: "/files", change: func(f *fakeGH) { f.pullHeads = []string{testNewHead} }}
	s.serve(t, f)
	s.arm()
	args := reviewArgs(exampleRepo, "1", "approve", testHead, writeBody(t, "rev.md", okReviewBody))
	if code := run(args); !s.fired || code != deskkit.ExitRefused || f.postedReview != 0 {
		t.Fatalf("slow read made = %t, exit = %d, posted = %d, want true, %d and none:\n%s",
			s.fired, code, f.postedReview, deskkit.ExitRefused, errBuf)
	}
}

// --- a refusal found before the lock ---

// logApproval is the ledger row the run that posted the approval leaves.
func logApproval(t *testing.T) {
	t.Helper()
	pr := 1
	if err := deskkit.Log(deskkit.Entry{Tool: toolName, Verb: "review:approve", Repo: exampleRepo, PR: &pr, Result: deskkit.ResultOK}); err != nil {
		t.Error(err)
	}
}

// A run that found the approval missing and then waited behind the run that posted it flips.
func TestQueuedRefusalIsDecidedAgain(t *testing.T) {
	for _, dry := range []bool{false, true} {
		f, errBuf := setupFake(t)
		f.status = greenStatus()
		f.reviews = []reviewInfo{}
		args, flips := readyArgs(exampleRepo), 1
		if dry {
			args, flips = append(args, "--dry-run"), 0
		}
		code := runQueued(t, args, func() {
			f.mu.Lock()
			f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
			f.mu.Unlock()
			logApproval(t)
		})
		if code != deskkit.ExitOK || f.flips != flips {
			t.Fatalf("dry=%t: exit = %d, flips = %d, want 0 and %d: %s", dry, code, f.flips, flips, errBuf)
		}
	}
}

// The same when the lock was free again by the time this run came to it: the ledger's new row for
// the change says that something happened to it.
func TestRefusalIsDecidedAgainOnANewLedgerRow(t *testing.T) {
	f, errBuf := setupFake(t)
	f.status = greenStatus()
	f.reviews = []reviewInfo{}
	var once sync.Once
	s := &slowRead{suffix: "/timeline", change: func(f *fakeGH) {
		once.Do(func() {
			f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
			logApproval(t)
		})
	}}
	s.serve(t, f)
	s.arm()
	if code := run(readyArgs(exampleRepo)); code != deskkit.ExitOK || f.flips != 1 {
		t.Fatalf("exit = %d, flips = %d, want the flip: %s", code, f.flips, errBuf)
	}
}

// A rehearsal that waited long for the lock answers for the change as it is now.
func TestOldRehearsalIsMadeAgain(t *testing.T) {
	saved := rehearsalAge
	rehearsalAge = 0
	t.Cleanup(func() { rehearsalAge = saved })
	f, errBuf := setupFake(t)
	f.status = greenStatus()
	f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
	code := runQueued(t, append(readyArgs(exampleRepo), "--dry-run"), func() {
		f.mu.Lock()
		f.pullHeads = []string{testNewHead}
		f.mu.Unlock()
	})
	if code != deskkit.ExitRefused {
		t.Fatalf("exit = %d, want a refusal: %s", code, errBuf)
	}
}
