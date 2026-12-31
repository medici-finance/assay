package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Two verdicts on one change that are labelled at the same moment, outside the audit lock, post
// the surface comment once: the second one looks for it only when the first is done.
func TestVerdictsLabelledAtOnceCommentOnce(t *testing.T) {
	f, _ := setupFake(t)
	stderr = io.Discard // both runs write to it
	f.surfaceConfig = strptr(surfaceGlobsFixture())
	f.fileEntries = []prFile{{Filename: ".github/workflows/ci.yml", Additions: 1}}
	var one, mu sync.Mutex
	looks, both := 0, make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, commentsPath) {
			// The first look for the comment stays open until a second one arrives beside it, or
			// for long enough to say that none does.
			mu.Lock()
			looks++
			if looks == 2 {
				close(both)
			}
			mu.Unlock()
			select {
			case <-both:
			case <-time.After(500 * time.Millisecond):
			}
		}
		one.Lock()
		defer one.Unlock()
		f.handler(w, r)
	}))
	t.Cleanup(srv.Close)
	forgeAPIBase = srv.URL
	owner, name, _ := strings.Cut(exampleRepo, "/")
	client, err := newPostBackend(owner, name)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { labelVerdict(client, exampleRepo, 1, 1) })
	}
	wg.Wait()
	if looks != 2 || f.postedCmt != 1 {
		t.Fatalf("%d runs looked for the comment and %d posted it, want 2 and 1", looks, f.postedCmt)
	}
}
