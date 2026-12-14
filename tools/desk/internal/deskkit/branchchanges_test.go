package deskkit

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// branchchanges_test.go — the changes of one head branch are asked of the forge by that name,
// so their age against the repository's recent-changes window does not matter.

// regression: #8549
func TestChangesOnBranchPastWindow(t *testing.T) {
	// 640 changes, newest first: #1 on branch b1 is past the 500-change window.
	fake := &pagedOpenChanges{n: 640}
	got, err := ChangesOnBranch(pagedForge(t, fake), pagedRepo, "b1")
	if err != nil {
		t.Fatalf("ChangesOnBranch: %v", err)
	}
	if len(got) != 1 || got[0].Number != 1 {
		t.Fatalf("changes on b1 = %+v, want the one old change #1", got)
	}
	if len(fake.requests) != 1 {
		t.Errorf("requests %v, want one read scoped to the branch", fake.requests)
	}
}

// regression: #8549
func TestBranchReadHasNoItemWindow(t *testing.T) {
	// 640 changes on ONE branch name (forks share names): all are read, none is cut off.
	fake := &pagedOpenChanges{n: 640, sameHead: "patch-1"}
	cl, err := pagedForge(t, fake).ListChanges(pagedRepo, ChangeStates{Open: true, HeadRef: "patch-1"})
	if err != nil || len(cl.Changes) != 640 || cl.Incomplete {
		t.Fatalf("branch read: err=%v list=%+v", err, cl)
	}
	// Past the runaway bound the read fails; it never returns a shorter list.
	fake = &pagedOpenChanges{n: 2600, sameHead: "patch-1"}
	cl, err = pagedForge(t, fake).ListChanges(pagedRepo, ChangeStates{Open: true, HeadRef: "patch-1"})
	if ExitCodeOf(err) != ExitUnverifiable || cl != nil {
		t.Fatalf("an unfinishable branch read must be could-not-check with no list: cl=%v err=%v", cl != nil, err)
	}
}

// regression: #8549
func TestChangesOnBranchNoName(t *testing.T) {
	fake := &pagedOpenChanges{n: 3}
	if _, err := ChangesOnBranch(pagedForge(t, fake), pagedRepo, ""); err == nil || len(fake.requests) != 0 {
		t.Fatalf("an empty name must be refused unread: err=%v requests=%v", err, fake.requests)
	}
}

// regression: #8549
func TestGitLabBranchReadIsScoped(t *testing.T) {
	s := newGLServer(t)
	s.mrList = []map[string]any{glMR(map[string]any{"state": "merged"})}
	got, err := ChangesOnBranch(s.forge(), glRepo, "feat/x")
	if err != nil || len(got) != 1 || got[0].State != "MERGED" {
		t.Fatalf("ChangesOnBranch: %v %+v", err, got)
	}
	var scoped bool
	for _, r := range s.requests {
		if strings.HasSuffix(r.Path, "/merge_requests") {
			scoped = strings.Contains(r.Query, "source_branch=feat%2Fx")
		}
	}
	if !scoped {
		t.Fatalf("the merge-request list was not asked by source branch: %+v", s.requests)
	}
}

// regression: #8549
func TestGitLabBranchReadCeiling(t *testing.T) {
	// A server that always names a next page: the branch read fails, it is never cut off.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		w.Header().Set("X-Next-Page", strconv.Itoa(page+1))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
	}))
	t.Cleanup(srv.Close)
	f := &GitLabForge{Token: glTestToken, BaseURL: srv.URL, Client: srv.Client()}
	cl, err := f.ListChanges(glRepo, ChangeStates{Merged: true, HeadRef: "feat/x"})
	if ExitCodeOf(err) != ExitUnverifiable || cl != nil {
		t.Fatalf("an unfinished branch read must be could-not-check with no list: cl=%v err=%v", cl != nil, err)
	}
}
