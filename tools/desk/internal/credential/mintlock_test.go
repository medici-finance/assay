package credential_test

// mintlock_test.go — #8792: parallel GitHub mints for one role and installation share one
// cache file. They must be serialised per cache file, and a caller that waited on a peer must
// adopt the peer's fresh cache (through the same custody checks as any reuse) rather than
// mint again and race its rename against the peer's.

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/credential"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// mintCount is the number of access_tokens exchanges the fake forge answered.
func mintCount(f *fakeGitHub) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.minted
}

// seedExpiredCache writes a 0600 cache whose recorded expiry is already past, the state every
// parallel caller finds once the hour is up.
func seedExpiredCache(t *testing.T, cache string) {
	t.Helper()
	if err := os.WriteFile(cache, []byte("expired-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339) + "\n"
	if err := os.WriteFile(credential.ExpirySidecarPath(cache), []byte(past), 0o600); err != nil {
		t.Fatal(err)
	}
}

// regression: #8792
func TestParallelMintsOneCache(t *testing.T) {
	cfg := deskEnv(t)
	writePEM(t, filepath.Join(cfg, "worker-app.pem"), 0o600)
	fake := &fakeGitHub{expiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}
	ad := deskkit.CredentialAdapters((&recorder{}).audit, &http.Client{Transport: fake})
	cache := filepath.Join(cfg, "worker-token-4242")
	seedExpiredCache(t, cache)

	const n = 8
	// Hold every writer that reaches the publishing rename until all n have arrived (or a
	// short bound passes), so unserialised writers rename over each other deterministically.
	var arrived atomic.Int32
	release := make(chan struct{})
	var once sync.Once
	barrier := func() {
		if arrived.Add(1) == n {
			once.Do(func() { close(release) })
		}
		select {
		case <-release:
		case <-time.After(500 * time.Millisecond):
		}
	}

	type result struct {
		cred credential.Credential
		err  error
	}
	results := make([]result, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req := githubReq(cfg)
			req.InstallID = "4242"
			req.BeforeRename = barrier
			cred, err := credential.GitHub(req, ad)
			results[i] = result{cred, err}
		}(i)
	}
	wg.Wait()

	var values []string
	for i, r := range results {
		if r.err != nil {
			t.Fatalf("parallel mint %d refused: %v", i, r.err)
		}
		values = append(values, r.cred.Secret.Reveal())
	}
	if got := mintCount(fake); got != 1 {
		t.Fatalf("%d parallel callers made %d exchanges, want exactly 1 (the rest adopt it)", n, got)
	}
	for i, v := range values {
		if v != "fixture-token-1" {
			t.Fatalf("caller %d got %q, want the one minted value", i, v)
		}
	}
	if readFile(t, cache) != "fixture-token-1" {
		t.Fatal("the cache does not hold the minted value")
	}
	if fi, err := os.Lstat(cache); err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o600 {
		t.Fatalf("cache is not one 0600 regular file: %v %v", fi, err)
	}
}

// busySignal wraps the real lock adapter and closes busy the first time the lock is
// contended, so a test knows the caller is waiting on the lock rather than on the fast path.
func busySignal(ad credential.Adapters, busy chan struct{}) credential.Adapters {
	var once sync.Once
	real := ad.Lock.TryLock
	ad.Lock.TryLock = func(f *os.File) error {
		err := real(f)
		if err != nil && ad.Lock.IsBusy(err) {
			once.Do(func() { close(busy) })
		}
		return err
	}
	return ad
}

// holdMintLock takes the cache's mint lock the way a peer process would.
func holdMintLock(t *testing.T, cache string) *os.File {
	t.Helper()
	f, err := os.OpenFile(credential.GitHubMintLockPath(cache), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := deskkit.TryLockExclusive(f); err != nil {
		t.Fatal(err)
	}
	return f
}

// regression: #8792
func TestMintAdoptsPeerCache(t *testing.T) {
	cfg := deskEnv(t)
	writePEM(t, filepath.Join(cfg, "worker-app.pem"), 0o600)
	fake := &fakeGitHub{expiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}
	busy := make(chan struct{})
	ad := busySignal(deskkit.CredentialAdapters((&recorder{}).audit, &http.Client{Transport: fake}), busy)
	cache := filepath.Join(cfg, "worker-token-4242")
	seedExpiredCache(t, cache)

	peer := holdMintLock(t, cache)
	done := make(chan error, 1)
	var got credential.Credential
	go func() {
		req := githubReq(cfg)
		req.InstallID = "4242"
		c, err := credential.GitHub(req, ad)
		got = c
		done <- err
	}()
	select {
	case <-busy:
	case <-time.After(10 * time.Second):
		t.Fatal("the caller never waited on the mint lock")
	}

	// The peer publishes a fresh, valid cache, then releases.
	if err := credential.WriteTokenCache(cache, "peer-value", nil); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(55*time.Minute).UTC().Format(time.RFC3339) + "\n"
	if err := credential.WriteTokenCache(credential.ExpirySidecarPath(cache), future, nil); err != nil {
		t.Fatal(err)
	}
	_ = deskkit.UnlockFile(peer)
	_ = peer.Close()

	if err := <-done; err != nil {
		t.Fatalf("caller refused after the peer published a valid cache: %v", err)
	}
	if got.Outcome != credential.OutcomeReused || got.Secret.Reveal() != "peer-value" {
		t.Fatalf("caller = %s %q, want the peer's cache adopted", got.Outcome, got.Secret.Reveal())
	}
	if n := mintCount(fake); n != 0 {
		t.Fatalf("caller made %d exchanges after a peer minted, want 0", n)
	}
}

// regression: #8792 — adopting a peer's cache keeps every custody check: a cache the peer
// left group-readable is refused, never handed out.
func TestMintAdoptKeepsCustody(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("owner-only custody is an access list on Windows, not a mode; a mode-based plant does not exercise it")
	}
	cfg := deskEnv(t)
	writePEM(t, filepath.Join(cfg, "worker-app.pem"), 0o600)
	fake := &fakeGitHub{expiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}
	busy := make(chan struct{})
	ad := busySignal(deskkit.CredentialAdapters((&recorder{}).audit, &http.Client{Transport: fake}), busy)
	cache := filepath.Join(cfg, "worker-token-4242")
	// Nothing cached: the fast path finds no file and goes to the lock.
	peer := holdMintLock(t, cache)
	done := make(chan error, 1)
	go func() {
		req := githubReq(cfg)
		req.InstallID = "4242"
		_, err := credential.GitHub(req, ad)
		done <- err
	}()
	select {
	case <-busy:
	case <-time.After(10 * time.Second):
		t.Fatal("the caller never waited on the mint lock")
	}
	if err := os.WriteFile(cache, []byte("peer-value"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cache, 0o640); err != nil {
		t.Fatal(err)
	}
	_ = deskkit.UnlockFile(peer)
	_ = peer.Close()

	err := <-done
	if err == nil || classOf(err) != credential.ClassUnverifiable {
		t.Fatalf("a group-readable peer cache was adopted: %v", err)
	}
	if n := mintCount(fake); n != 0 {
		t.Fatalf("the refusal minted anyway: %d exchanges", n)
	}
}

// regression: #8792 — a lock that stays held past the bound is a refusal, never an
// unserialised mint.
func TestMintLockBusyRefuses(t *testing.T) {
	cfg := deskEnv(t)
	writePEM(t, filepath.Join(cfg, "worker-app.pem"), 0o600)
	fake := &fakeGitHub{expiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}
	ad := deskkit.CredentialAdapters((&recorder{}).audit, &http.Client{Transport: fake})
	cache := filepath.Join(cfg, "worker-token-4242")
	seedExpiredCache(t, cache)
	peer := holdMintLock(t, cache)
	defer func() { _ = peer.Close() }()

	req := githubReq(cfg)
	req.InstallID = "4242"
	req.LockWait = 150 * time.Millisecond
	_, err := credential.GitHub(req, ad)
	if err == nil || classOf(err) != credential.ClassUnverifiable || !strings.Contains(err.Error(), "mint lock") {
		t.Fatalf("a held mint lock did not refuse: %v", err)
	}
	if n := mintCount(fake); n != 0 {
		t.Fatalf("minted %d times without the lock", n)
	}
}

// regression: #8792 — the GitHub arm refuses when no lock adapter is wired.
func TestGitHubNeedsLockAdapter(t *testing.T) {
	cfg := deskEnv(t)
	ad := deskkit.CredentialAdapters((&recorder{}).audit, &http.Client{Transport: &fakeGitHub{}})
	ad.Lock = credential.Locker{}
	_, err := credential.GitHub(githubReq(cfg), ad)
	if err == nil || classOf(err) != credential.ClassRefused || !strings.Contains(err.Error(), "Lock adapter") {
		t.Fatalf("GitHub ran without a lock adapter: %v", err)
	}
}
