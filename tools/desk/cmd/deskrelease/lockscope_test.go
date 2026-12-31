package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func openAuditLock(t *testing.T) *os.File {
	t.Helper()
	dir, err := deskDir()
	if err != nil {
		t.Fatalf("state dir: %v", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir state dir: %v", err)
	}
	f, err := os.OpenFile(filepath.Join(dir, deskkit.AuditLockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatalf("open lock: %v", err)
	}
	return f
}

// recordLockUse notes, for the login and for every request, whether the audit lock was held.
func recordLockUse(t *testing.T, h *harness) func() (free, held []string) {
	t.Helper()
	probe := openAuditLock(t)
	t.Cleanup(func() { _ = probe.Close() })
	var mu sync.Mutex
	var free, held []string
	note := func(what string) {
		mu.Lock()
		defer mu.Unlock()
		if deskkit.TryLockExclusive(probe) != nil {
			held = append(held, what)
			return
		}
		_ = deskkit.UnlockFile(probe)
		free = append(free, what)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		note(r.Method + " " + r.URL.Path)
		h.gh.handle(w, r)
	}))
	t.Cleanup(srv.Close)
	apiBaseURL = srv.URL // newFakeGH restores it
	mint := execCommand
	execCommand = func(name string, arg ...string) *exec.Cmd { note("login"); return mint(name, arg...) }
	return func() ([]string, []string) { mu.Lock(); defer mu.Unlock(); return free, held }
}

// The audit lock every desk writer on the host shares is held for the ref reads and the create,
// not for the login and the public-repo gate; a rehearsal makes no request under it at all.
func TestAuditLockCoversOnlyTheCut(t *testing.T) {
	h := newHarness(t)
	use := recordLockUse(t, h)
	if code := run([]string{"cut", goodTag}); code != deskkit.ExitOK {
		t.Fatalf("exit = %d: %s", code, h.combined())
	}
	free, held := use()
	if len(free) != 2 || free[0] != "login" || !strings.HasSuffix(free[1], "/"+testRepo) {
		t.Errorf("without the lock: %v, want the login and the visibility read", free)
	}
	if len(held) != 3 || !strings.HasPrefix(held[2], "POST ") {
		t.Errorf("under the lock: %v, want the two ref reads and then the create", held)
	}

	h = newHarness(t)
	use = recordLockUse(t, h)
	if code := run([]string{"cut", goodTag, "--dry-run"}); code != deskkit.ExitOK {
		t.Fatalf("dry run exit = %d: %s", code, h.combined())
	}
	if _, held := use(); len(held) != 0 {
		t.Errorf("a dry run sent %v under the audit lock", held)
	}
	if n := len(h.auditLines(t)); n != 1 {
		t.Errorf("a dry run wrote %d audit lines, want 1", n)
	}
}

// runQueuedCut starts a cut while another writer holds the audit lock, applies change once it has
// prepared, and lets it have the lock.
func runQueuedCut(t *testing.T, h *harness, change func()) int {
	t.Helper()
	lock := openAuditLock(t)
	if err := deskkit.TryLockExclusive(lock); err != nil {
		t.Fatalf("hold lock: %v", err)
	}
	waiting := make(chan struct{})
	lockQueued = func() { close(waiting) }
	defer func() { lockQueued = nil }()
	done := make(chan int)
	go func() { done <- run([]string{"cut", goodTag}) }()
	select {
	case <-waiting:
	case code := <-done:
		t.Fatalf("the cut ended with exit %d without waiting for the lock", code)
	case <-time.After(60 * time.Second):
		t.Fatal("the cut never waited for the lock")
	}
	if len(h.gh.calls()) == 0 {
		t.Fatal("the cut did not prepare before it waited for the lock")
	}
	h.gh.mu.Lock()
	change()
	h.gh.mu.Unlock()
	_ = deskkit.UnlockFile(lock)
	_ = lock.Close()
	return <-done
}

// A cut that waited for the lock tags the branch head as it is when it gets the lock.
func TestQueuedCutTagsTheCurrentHead(t *testing.T) {
	h := newHarness(t)
	if code := runQueuedCut(t, h, func() { h.gh.refs["heads/main"] = otherSHA }); code != deskkit.ExitOK {
		t.Fatalf("exit = %d: %s", code, h.combined())
	}
	if got := h.gh.refs["tags/"+goodTag]; got != otherSHA {
		t.Fatalf("the tag is at %s, want the head the branch had when the lock was free, %s", got, otherSHA)
	}
}

// A refusal found before the wait is decided again after it.
func TestQueuedCutRefusalIsDecidedAgain(t *testing.T) {
	h := newHarness(t)
	h.gh.visStatus = http.StatusInternalServerError
	if code := runQueuedCut(t, h, func() { h.gh.visStatus = 0 }); code != deskkit.ExitOK {
		t.Fatalf("exit = %d: %s", code, h.combined())
	}
}

// The branch head is asked for once the tag has answered: a push that lands during the tag read is
// in the release.
func TestBranchHeadIsTheLastReadBeforeTheCut(t *testing.T) {
	h := newHarness(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/tags/"+goodTag) {
			time.Sleep(150 * time.Millisecond)
			h.gh.mu.Lock()
			h.gh.refs["heads/main"] = otherSHA
			h.gh.mu.Unlock()
		}
		h.gh.handle(w, r)
	}))
	t.Cleanup(srv.Close)
	apiBaseURL = srv.URL // newFakeGH restores it
	if code := run([]string{"cut", goodTag}); code != deskkit.ExitOK {
		t.Fatalf("exit = %d: %s", code, h.combined())
	}
	if got := h.gh.refs["tags/"+goodTag]; got != otherSHA {
		t.Fatalf("the tag is at %s, want %s, the head after the tag was read", got, otherSHA)
	}
}

// A spent budget is reported before anything else, with no login and no request.
func TestSpentBudgetLogsInNowhere(t *testing.T) {
	h := newHarness(t)
	seedCutAudit(t, h, deskkit.RateLimitPerPRPerHour)
	if code := run([]string{"cut", "not-a-tag"}); code != deskkit.ExitRateLimited {
		t.Fatalf("exit = %d, want %d", code, deskkit.ExitRateLimited)
	}
	if len(h.gh.calls()) != 0 || len(h.tok.all()) != 0 {
		t.Fatalf("requests %v, logins %v, want none", h.gh.calls(), h.tok.all())
	}
}
