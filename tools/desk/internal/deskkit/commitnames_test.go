package deskkit

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// commitHub serves single commits. wait, when set, runs before each answer.
func commitHub(t *testing.T, wait func(sha string)) (*httptest.Server, *atomic.Int64) {
	var sent atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent.Add(1)
		sha := r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:]
		if wait != nil {
			wait(sha)
		}
		by := map[string]any{"login": "assay-worker-app[bot]", "id": 9, "type": "Bot"}
		_ = json.NewEncoder(w).Encode(map[string]any{"sha": sha, "author": by, "committer": by,
			"commit": map[string]any{"author": map[string]any{"date": "2026-09-01T00:00:00Z"}, "verification": map[string]any{"verified": false, "reason": "unsigned"}}})
	}))
	t.Cleanup(srv.Close)
	return srv, &sent
}

// nameless is a commit whose accounts the shared query does not name.
func nameless(n int, email string) gqlCommit {
	by := &gqlCommitBy{Email: email, User: json.RawMessage("null")}
	return gqlCommit{Oid: fmt.Sprintf("%040x", n), AuthoredDate: "2026-09-01T00:00:00Z", Signature: json.RawMessage("null"), Author: by, Committer: by}
}

// All commits of the same two addresses take one read, however many groups of a run ask, for a minute
// and for one token and repository.
func TestTheAccountsOfTwoAddressesAreReadOnce(t *testing.T) {
	srv, sent := commitHub(t, nil)
	repo := ForgeRepo{Owner: "o", Name: strings.ToLower(t.Name())}
	ask := func(token string, repo ForgeRepo, email string, n int, want int64) {
		t.Helper()
		sent.Store(0)
		c := nameless(n, email)
		got, err := (&GitHubForge{Token: token, BaseURL: srv.URL}).commitAccounts(repo, []gqlCommit{c, nameless(n+1, email)}, nil)
		if err != nil || len(got) != 2 || got[c.Oid].Author.ID != 9 {
			t.Fatalf("%v, %v", got, err)
		}
		if sent.Load() != want {
			t.Errorf("#%d of %s by %s: %d requests, want %d", n, repo.Slug(), token, sent.Load(), want)
		}
	}
	ask("one", repo, "a@example.test", 1, 1)
	ask("one", repo, "a@example.test", 3, 0)
	ask("one", repo, "b@example.test", 5, 1)
	ask("two", repo, "a@example.test", 7, 1)
	ask("one", ForgeRepo{Owner: "o", Name: repo.Name + "-2"}, "a@example.test", 9, 1)
	commitNames.Lock()
	for _, n := range commitNames.of {
		n.at = n.at.Add(-time.Minute) // no longer than that, whatever commitNamesFor says
	}
	commitNames.Unlock()
	ask("one", repo, "a@example.test", 11, 1)
	commitNames.Lock()
	defer commitNames.Unlock()
	if len(commitNames.of) != 1 {
		t.Errorf("%d are held, and all but one are over a minute old", len(commitNames.of))
	}
}

// Groups that need the same answer wait for one read of it, and nobody waits for another answer.
func TestTheReadOfOneCommitHoldsUpNoOther(t *testing.T) {
	var both sync.WaitGroup
	both.Add(2)
	srv, sent := commitHub(t, func(string) { // each answers when both were asked
		both.Done()
		done := make(chan bool)
		go func() { both.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Error("the second read waits for the first")
		}
	})
	var all sync.WaitGroup
	for i := range 8 {
		all.Add(1)
		go func() {
			defer all.Done()
			g := &GitHubForge{Token: t.Name(), BaseURL: srv.URL} // each group of a run has its own
			if _, err := g.commitAccounts(ForgeRepo{Owner: "o", Name: "r"}, []gqlCommit{nameless(i, fmt.Sprintf("%d@example.test", i%2))}, nil); err != nil {
				t.Error(err)
			}
		}()
	}
	all.Wait()
	if sent.Load() != 2 {
		t.Errorf("%d requests, want 2", sent.Load())
	}
}
