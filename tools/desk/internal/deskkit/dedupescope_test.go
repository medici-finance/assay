package deskkit

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// The free-text dedupe search must be able to ask for OPEN issues only, on both backends, so
// closed issues cannot fill the one result page ahead of the open ones a dedupe scores; and a
// GitHub search that answered with part of its index is unknown, never a complete answer.

// regression: #8023
func TestDedupeSearchOpenOnlyGitHub(t *testing.T) {
	for _, open := range []bool{false, true} {
		var gotQ string
		gh := newB33GitHub(t, func(w http.ResponseWriter, r *http.Request, _ string) {
			gotQ = r.URL.Query().Get("q")
			_, _ = fmt.Fprint(w, `{"total_count":0,"incomplete_results":false,"items":[]}`)
		})
		if _, err := gh.forge().SearchIssues(forgeTestRepo, SearchIssuesInput{Query: "release history", OpenOnly: open}); err != nil {
			t.Fatalf("OpenOnly=%v: %v", open, err)
		}
		want := "repo:medici-finance/assay is:issue release history"
		if open {
			want = "repo:medici-finance/assay is:issue is:open release history"
		}
		if gotQ != want {
			t.Fatalf("OpenOnly=%v: q = %q, want %q", open, gotQ, want)
		}
	}
}

// regression: #8023
func TestDedupeSearchOpenOnlyGitLab(t *testing.T) {
	var state string
	s := newB33GitHub(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		state = r.URL.Query().Get("state")
		_, _ = fmt.Fprint(w, `[]`)
	})
	f := &GitLabForge{Token: "fixture-token", BaseURL: s.srv.URL}
	if _, err := f.SearchIssues(forgeTestRepo, SearchIssuesInput{Query: "release history", OpenOnly: true}); err != nil {
		t.Fatal(err)
	}
	if state != "opened" {
		t.Fatalf("state = %q, want opened", state)
	}
}

// regression: #8023
func TestDedupeSearchIncompleteGitHub(t *testing.T) {
	gh := newB33GitHub(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		_, _ = fmt.Fprint(w, `{"total_count":3,"incomplete_results":true,"items":[{"number":1,"title":"x","state":"open"}]}`)
	})
	got, err := gh.forge().SearchIssues(forgeTestRepo, SearchIssuesInput{Query: "release history", OpenOnly: true})
	if err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("an incomplete search answered %+v, %v; want a could-not-check error", got, err)
	}
}
