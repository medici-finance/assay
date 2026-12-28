package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/medici-finance/assay/deskd/internal/adapter"
)

type sampleThread struct{}

func (sampleThread) ReadDiscussion(_ context.Context, repo adapter.Repo, number int, before string) (adapter.Discussion, error) {
	var d adapter.Discussion
	if repo != testRepo || (number != 11 && number < 2462) {
		return d, fmt.Errorf("unexpected ref")
	}
	if number == 2464 {
		d.Comments = []adapter.DiscussionComment{}
		return d, nil
	}
	if number == 2466 {
		return d, fmt.Errorf("test backend unavailable")
	}
	body := `{"totalCount":3,"pageInfo":{"hasPreviousPage":true,"startCursor":"earlier"},"nodes":[
 {"url":"https://github.com/example-org/console/issues/2462#issuecomment-2","author":{"login":"morgan","__typename":"User"},"createdAt":"2026-12-14T17:20:00Z","body":"I tested this on two laptops. The first check ran twice after wake.\n\n**Can we skip the second check?**"},
 {"url":"https://github.com/example-org/console/issues/2462#issuecomment-3","author":{"login":"queue-checks","__typename":"Bot"},"createdAt":"2026-12-15T19:25:00Z","lastEditedAt":"2026-12-15T19:27:00Z","body":"The duplicate check is now covered by a regression test."}]}`
	if before == "earlier" {
		body = `{"totalCount":3,"pageInfo":{"hasPreviousPage":false},"nodes":[{"url":"https://github.com/example-org/console/issues/2462#issuecomment-1","author":null,"createdAt":"2026-12-13T17:20:00Z","body":"First comment <b>plain text</b>"}]}`
	}
	return d, json.Unmarshal([]byte(body), &d)
}

func TestThreadUsesAuthorizedIndexedIssue(t *testing.T) {
	db, id := seedOne(t)
	for _, tc := range []struct {
		viewer        ViewerSource
		method, query string
		code          int
	}{
		{fakeViewer{}, "GET", "?before=earlier&repo=ignored&number=42", 200},
		{denyRepoViewer{denyOwner: testRepo.Owner, denyName: testRepo.Name}, "GET", "", 403},
		{nil, "GET", "", 403},
		{fakeViewer{}, "POST", "", 405},
		{fakeViewer{}, "GET", "?before=" + strings.Repeat("x", 1025), 400},
	} {
		s, err := New(Deps{DB: db, Viewer: tc.viewer, Discussion: sampleThread{}})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(tc.method, "/item/"+id+"/discussion"+tc.query, nil)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Fatalf("status %d want %d", w.Code, tc.code)
		}
		if w.Code == http.StatusOK && (!strings.Contains(w.Body.String(), "First comment") || strings.Contains(w.Body.String(), "<b>") || !strings.Contains(w.Header().Get("Cache-Control"), "no-store")) {
			t.Fatal("unexpected discussion result")
		}
	}
}
