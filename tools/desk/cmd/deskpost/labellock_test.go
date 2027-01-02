package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

// A label lock that cannot be taken names its own reason: a folder in its place is not "another
// run", and no label is touched.
func TestLabelLockNamesItsReason(t *testing.T) {
	f, _ := setupFake(t)
	var said strings.Builder
	stderr = &said
	dir, err := deskDir()
	if err != nil {
		t.Fatal(err)
	}
	for i := range labelStripes {
		if err := os.MkdirAll(filepath.Join(dir, fmt.Sprintf("deskpost-labels-%d.lock", i)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	owner, name, _ := strings.Cut(exampleRepo, "/")
	client, err := newPostBackend(owner, name)
	if err != nil {
		t.Fatal(err)
	}
	labelVerdict(client, exampleRepo, 1, 1)
	if got := said.String(); !strings.Contains(got, "no label was changed: cannot open the lock deskpost-labels-") || strings.Contains(got, "another run") {
		t.Fatalf("the warning does not name the reason: %q", got)
	}
	if f.postedCmt != 0 {
		t.Fatalf("%d comments posted without the lock", f.postedCmt)
	}
}
