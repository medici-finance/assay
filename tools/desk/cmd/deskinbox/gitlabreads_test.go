package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// GitLab has no shared read. Each issue is judged by its own reads, and a read that is refused for
// the rate costs the issue that it was for: the others are still read, and offered.
func TestChangesOnGitLabIsOneByOne(t *testing.T) {
	const issues = 12
	repo := "example-org/tracker"
	newFakeHub(t, repo) // for the roster
	var mu sync.Mutex
	var sent []string
	var refuse func(path string, nth int) bool
	worker := hubObj{"id": hubWorker.id, "username": hubWorker.login + "[bot]", "bot": true}
	issue := func(n int) hubObj {
		return hubObj{"id": n, "iid": n, "title": fmt.Sprint("issue ", n), "description": forkBody, "state": "opened", "labels": []string{"needs-decision"},
			"web_url": fmt.Sprint("https://example.test/issues/", n), "created_at": hubStamp, "updated_at": hubStamp, "author": worker}
	}
	numbered := regexp.MustCompile(`/issues/(\d+)(/notes)?$`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		path := r.URL.EscapedPath()
		sent = append(sent, path)
		w.Header().Set("Content-Type", "application/json")
		if refuse != nil && refuse(path, len(sent)) {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"message":"Retry later"}`))
			return
		}
		var out any
		at := numbered.FindStringSubmatch(path)
		switch {
		case at != nil && at[2] != "":
			out = []any{}
		case at != nil:
			n, _ := strconv.Atoi(at[1])
			out = issue(n)
		case strings.HasSuffix(path, "/issues"):
			all := []any{}
			for n := issues; n > 0; n-- {
				all = append(all, issue(n))
			}
			out = all
		case strings.HasSuffix(path, "/graphql"):
			none := hubObj{"pageInfo": hubObj{"hasNextPage": false, "hasPreviousPage": false}, "nodes": []any{}}
			out = hubObj{"data": hubObj{"project": hubObj{"issue": hubObj{"comments": none, "activity": none}}}}
		case strings.Contains(path, "/users/"):
			out = worker
		default:
			out = hubObj{"id": 1, "default_branch": "main"}
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()
	get := forgeFor
	t.Cleanup(func() { forgeFor = get })
	forgeFor = func(repo string, _ ...deskkit.RequestObserver) (deskkit.Forge, deskkit.ForgeRepo, error) {
		owner, name, _ := strings.Cut(repo, "/")
		return &deskkit.GitLabForge{Token: "fixture", BaseURL: srv.URL}, deskkit.ForgeRepo{Owner: owner, Name: name}, nil
	}
	poll := func(consumer string) (changeBatch, string, int, []string) {
		sent = nil
		b, diag, code := changes(t, repo, "--consumer", consumer)
		return b, diag, code, sent
	}
	for name, tc := range map[string]struct {
		refuse func(path string, nth int) bool
		lost   int
	}{
		"nothing is refused":              {},
		"the read of one issue":           {func(path string, _ int) bool { return strings.HasSuffix(path, "/issues/6") }, 1},
		"the comments of one issue":       {func(path string, _ int) bool { return strings.HasSuffix(path, "/issues/6/notes") }, 1},
		"three reads one after the other": {func(_ string, nth int) bool { return nth > 9 && nth <= 12 }, 3},
	} {
		t.Run(name, func(t *testing.T) {
			refuse = tc.refuse
			got, diag, code, reads := poll("a" + name)
			readChangeAction = readInboxAction
			defer func() { readChangeAction = nil }()
			want, wantDiag, wantCode, alone := poll("b" + name)
			sameJSON(t, "the poll", got, want)
			if diag != wantDiag || code != wantCode || !slices.Equal(reads, alone) {
				t.Errorf("exit %d, %q, sent %v\nwant %d, %q, %v", code, diag, reads, wantCode, wantDiag, alone)
			}
			if unread := len(got.CouldNotCheck); len(got.Events)+unread != issues || unread > tc.lost || tc.lost > 0 && unread == 0 {
				t.Errorf("%d events, could not check %+v", len(got.Events), got.CouldNotCheck)
			}
		})
	}
}
