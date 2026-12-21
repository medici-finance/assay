package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDiscussionPages(t *testing.T) {
	response := `{"data":{"repository":{"issue":{"comments":{"totalCount":2,"pageInfo":{"hasPreviousPage":true,"startCursor":"prev"},"nodes":[{"url":"https://github.com/org/repo/issues/42#issuecomment-55","body":"hidden text","isMinimized":true,"createdAt":"2026-10-11T01:02:03Z"}]}}}}}`
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Query string }
		if r.URL.Path != "/graphql" || json.NewDecoder(r.Body).Decode(&q) != nil || !strings.Contains(q.Query, "issue(number:42)") || !strings.Contains(q.Query, `before:"next"`) {
			t.Error("missing issue or cursor")
		}
		if _, err := fmt.Fprint(w, response); err != nil {
			t.Error(err)
		}
	}))
	defer ts.Close()
	ctx := context.Background()
	rr := NewReloadingRouter(ts.URL, EnvTokenSource{Getenv: func(string) string { return "fake" }}, []string{"org"}, nil)
	rr.RefreshCycle(ctx)
	if _, err := rr.ReadDiscussion(ctx, Repo{Owner: "other", Name: "repo"}, 42, "next"); err == nil {
		t.Fatal("unconfigured owner allowed")
	}
	read := func() (Discussion, error) {
		return rr.ReadDiscussion(ctx, Repo{Owner: "org", Name: "repo"}, 42, "next")
	}
	d, err := read()
	if err != nil || d.Total != 2 || len(d.Comments) != 1 || d.Comments[0].Body != "" || !d.Page.Earlier || d.Page.Cursor != "prev" {
		t.Fatalf("page: %+v %v", d, err)
	}
	response = `{"data":{"repository":{"issue":{"comments":{"totalCount":0,"nodes":[],"pageInfo":{"hasPreviousPage":false}}}}}}`
	if d, err := read(); err != nil || len(d.Comments) != 0 {
		t.Fatal("empty thread unavailable")
	}
	response = `{"errors":[{"message":"unavailable"}]}`
	if _, err := read(); err == nil {
		t.Fatal("backend error shown as empty")
	}
}
