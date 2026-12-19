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

func TestDeliveryPagesAndCommit(t *testing.T) {
	sha := strings.Repeat("a", 40)
	repo := Repo{Owner: "org", Name: "repo"}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Query string }
		if json.NewDecoder(r.Body).Decode(&q) != nil || r.Method != "POST" || r.URL.Path != "/graphql" {
			t.Error("read query expected")
			return
		}
		var response string
		switch {
		case strings.Contains(q.Query, "i7:issue(number:7)"):
			response = fmt.Sprintf(`"i7":{"state":"OPEN","updatedAt":"2026-11-01T00:00:00Z"},"defaultBranchRef":{"name":"main","target":{"oid":"%s"}},"pullRequests":{"totalCount":2,"nodes":[{"number":5,"title":"Title","state":"OPEN","baseRefName":"main","body":"Brief: demo/01"}],"pageInfo":{"hasNextPage":true,"endCursor":"next"}}`, sha)
		case strings.Contains(q.Query, `after: "next"`):
			response = `"pullRequests":{"totalCount":2,"nodes":[{"number":8,"state":"OPEN"}],"pageInfo":{"hasNextPage":false}}`
		case strings.Contains(q.Query, sha+":docs/streams/demo/README.md"):
			response = `"b0":{"text":"board","byteSize":5}`
		default:
			t.Error("unexpected query")
			return
		}
		if _, err := fmt.Fprintf(w, `{"data":{"repository":{"nameWithOwner":"org/repo",%s}}}`, response); err != nil {
			t.Error(err)
		}
	}))
	defer ts.Close()
	ctx := context.Background()
	c := NewGitHub(ts.URL, "fixture", nil)
	d, err := c.Delivery(ctx, repo, []int{7})
	if err != nil || d.Head != sha || d.Decisions[7].State != "OPEN" || len(d.Pulls) != 2 || d.Partial {
		t.Fatal("incorrect snapshot", d, err)
	}
	path := "docs/streams/demo/README.md"
	m, err := c.BoardFiles(ctx, repo, sha, []string{path})
	if err != nil || m[path] != "board" {
		t.Fatal("board not pinned")
	}
	for _, bad := range []string{"docs/streams/../README.md", "other.md"} {
		if _, err := c.BoardFiles(ctx, repo, sha, []string{bad}); err == nil {
			t.Fatal("unexpected file admitted")
		}
	}
}

func TestPRWithoutDefaultBranch(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := fmt.Fprint(w, `{"data":{"repository":{"nameWithOwner":"org/repo","defaultBranchRef":null,"pullRequests":{"totalCount":1,"nodes":[{"number":12,"state":"OPEN","body":"Blocked by org/home#42"}],"pageInfo":{"hasNextPage":false}}}}}`); err != nil {
			t.Error(err)
		}
	}))
	defer ts.Close()
	c := NewGitHub(ts.URL, "fixture", nil)
	d, err := c.Delivery(context.Background(), Repo{Owner: "org", Name: "repo"}, nil)
	if err != nil || !d.NoBranch || d.Partial || len(d.Pulls) != 1 {
		t.Fatal(d, err)
	}
}
