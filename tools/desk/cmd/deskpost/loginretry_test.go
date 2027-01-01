package main

// loginretry_test.go — a login that fails while a run prepares, on a run that then has to wait for
// the audit lock.

import (
	"bytes"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// loginCase is one verb on one forge, with a login the test can switch off.
type loginCase struct {
	name string
	// setup returns the command, what it printed to stderr, and how many writes the forge took.
	setup func(t *testing.T, l *flakyLogin) (args []string, errBuf *bytes.Buffer, writes func() int)
}

// flakyLogin refuses logins while down, and counts every try.
type flakyLogin struct {
	down  atomic.Bool
	tries atomic.Int32
}

func (l *flakyLogin) refuses() bool {
	l.tries.Add(1)
	return l.down.Load()
}

// gitHubLogin serves the login of the GitHub fake through l: 503 while it is down.
func gitHubLogin(t *testing.T, l *flakyLogin) (*fakeGH, *bytes.Buffer) {
	t.Helper()
	f, errBuf := setupFake(t)
	f.status = greenStatus()
	f.intercept = func(_, path string) (int, bool) {
		return http.StatusServiceUnavailable, reTokens.MatchString(path) && l.refuses()
	}
	return f, errBuf
}

// gitLabLogin makes building the typed Forge — where a GitLab login is read from custody — fail
// while l is down.
func gitLabLogin(t *testing.T, l *flakyLogin) (*glReviewFake, *bytes.Buffer) {
	t.Helper()
	f := newGLReviewFake()
	errBuf := setupGitLabReview(t, f)
	open := forgeForReviewer // setupGitLabForge puts the real one back
	forgeForReviewer = func(r deskkit.ForgeRepo) (deskkit.Forge, error) {
		if l.refuses() {
			return nil, deskkit.Unverifiable("the reviewer credential could not be read", nil)
		}
		return open(r)
	}
	return f, errBuf
}

func loginCases() []loginCase {
	return []loginCase{
		{"github comment", func(t *testing.T, l *flakyLogin) ([]string, *bytes.Buffer, func() int) {
			f, errBuf := gitHubLogin(t, l)
			return []string{"comment", exampleRepo, "1", "--body-file", writeBody(t, "c.md", "a note\n")}, errBuf,
				func() int { return f.hitCount("POST", commentsPath) }
		}},
		{"github review", func(t *testing.T, l *flakyLogin) ([]string, *bytes.Buffer, func() int) {
			f, errBuf := gitHubLogin(t, l)
			return reviewArgs(exampleRepo, "1", "approve", testHead, writeBody(t, "rev.md", okReviewBody)), errBuf,
				func() int { return f.hitCount("POST", pullPath+"/reviews") }
		}},
		{"github ready", func(t *testing.T, l *flakyLogin) ([]string, *bytes.Buffer, func() int) {
			f, errBuf := gitHubLogin(t, l)
			f.reviews = []reviewInfo{appReview("APPROVED", testHead, okReviewBody)}
			return readyArgs(exampleRepo), errBuf, func() int { return f.hitCount("POST", "/graphql") }
		}},
		{"gitlab review", func(t *testing.T, l *flakyLogin) ([]string, *bytes.Buffer, func() int) {
			f, errBuf := gitLabLogin(t, l)
			return reviewArgs(glReviewRepo, "1", "approve", testHead, writeBody(t, "rev.md", okReviewBody)), errBuf,
				func() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.postedReview) }
		}},
	}
}

// A login that fails before the wait and again after it is one refusal: exit 6 and one audit row.
// The run used to read through the client the failed login never made, and could crash without one.
func TestQueuedRunWithoutALoginRefusesOnce(t *testing.T) {
	for _, tc := range loginCases() {
		t.Run(tc.name, func(t *testing.T) {
			var l flakyLogin
			l.down.Store(true)
			args, errBuf, writes := tc.setup(t, &l)
			var before int32
			code := runQueued(t, args, func() { before = l.tries.Load() })
			if code != deskkit.ExitUnverifiable {
				t.Errorf("exit = %d, want %d: %s", code, deskkit.ExitUnverifiable, errBuf)
			}
			if rows := auditEntries(t); len(rows) != 1 {
				t.Errorf("%d audit rows, want 1: %+v", len(rows), rows)
			}
			if before == 0 || l.tries.Load() == before {
				t.Errorf("%d logins tried before the lock and %d in all, want one more under it", before, l.tries.Load())
			}
			if n := writes(); n != 0 {
				t.Errorf("%d writes without a login", n)
			}
		})
	}
}

// A login that works again by the time the run has the lock is tried again, and the write lands.
func TestQueuedRunLogsInAgainAfterAFailedLogin(t *testing.T) {
	for _, tc := range loginCases() {
		t.Run(tc.name, func(t *testing.T) {
			var l flakyLogin
			l.down.Store(true)
			args, errBuf, writes := tc.setup(t, &l)
			var before int32
			code := runQueued(t, args, func() { before = l.tries.Load(); l.down.Store(false) })
			if code != deskkit.ExitOK {
				t.Fatalf("exit = %d, want 0: %s", code, errBuf)
			}
			if before == 0 || l.tries.Load() == before {
				t.Errorf("%d logins tried before the lock and %d in all, want one more under it", before, l.tries.Load())
			}
			if n := writes(); n != 1 {
				t.Errorf("%d writes, want 1", n)
			}
			if rows := auditEntries(t); len(rows) != 1 || rows[0].Result != deskkit.ResultOK {
				t.Errorf("audit rows = %+v, want one %q", rows, deskkit.ResultOK)
			}
		})
	}
}

// Whoever opens a backend may ask whether there is one: after a failed login the answer is no, on
// either forge, and for the second handle a GitLab read opens too.
func TestFailedLoginLeavesNoBackend(t *testing.T) {
	check := func(t *testing.T, what string, b postBackend, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: no error from a failed login", what)
		}
		if b != nil {
			t.Errorf("%s: a failed login returned a backend that is not nil (%T)", what, b)
		}
	}
	t.Run("github", func(t *testing.T) {
		var l flakyLogin
		l.down.Store(true)
		gitHubLogin(t, &l)
		forgetReviewerToken()
		b, err := newPostBackend("example-org", "tracker")
		check(t, "newPostBackend", b, err)
	})
	t.Run("gitlab", func(t *testing.T) {
		var l flakyLogin
		gitLabLogin(t, &l)
		open, err := newPostBackend("gl-group", "gl-repo")
		if err != nil {
			t.Fatalf("newPostBackend: %v", err)
		}
		l.down.Store(true)
		b, err := newPostBackend("gl-group", "gl-repo")
		check(t, "newPostBackend", b, err)
		b, err = open.fork()
		check(t, "fork", b, err)
	})
}

// The same for the reviewer's claim lease: no lease, no value.
func TestFailedLeaseIsNil(t *testing.T) {
	lease, err := reviewerLease(deskkit.ForgeRepo{})
	if err == nil {
		t.Fatal("a repository without a name got a lease")
	}
	if lease != nil {
		t.Errorf("a failed lease is not nil (%T)", lease)
	}
}
