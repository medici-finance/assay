package adapter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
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

// deliveryQueue answers the delivery query for a repository with n open PRs, #1 the oldest. When
// down is above 0, request number down and every later one is refused.
func deliveryQueue(t *testing.T, n, down int) (*Client, *int) {
	t.Helper()
	asked := 0
	page := regexp.MustCompile(`first: ([0-9]+), after: (?:null|"([0-9]+)")`)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if down > 0 && asked >= down {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		var q struct{ Query string }
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
			return
		}
		m := page.FindStringSubmatch(q.Query)
		if m == nil {
			t.Errorf("no page asked for: %s", q.Query)
			return
		}
		size, _ := strconv.Atoi(m[1])
		start, _ := strconv.Atoi(m[2])
		end := min(start+size, n)
		nodes := []any{}
		for i := start + 1; i <= end; i++ {
			nodes = append(nodes, map[string]any{"number": i, "state": "OPEN", "baseRefName": "main"})
		}
		repo := map[string]any{"nameWithOwner": "org/repo",
			"defaultBranchRef": map[string]any{"name": "main", "target": map[string]any{"oid": strings.Repeat("a", 40)}},
			"pullRequests": map[string]any{"totalCount": n, "nodes": nodes,
				"pageInfo": map[string]any{"hasNextPage": end < n, "endCursor": strconv.Itoa(end)}}}
		if err := json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": repo}}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(ts.Close)
	return NewGitHub(ts.URL, "fixture", nil), &asked
}

func TestDeliveryReadsToTheCeiling(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		open, down           int
		pulls, asked         int
		wantPartial, wantCut bool
	}{
		{"more than 250", 301, 0, 301, 4, false, false},
		{"the ceiling itself", OpenPRCeiling, 0, OpenPRCeiling, 10, false, false},
		{"one more", OpenPRCeiling + 1, 0, OpenPRCeiling, 10, true, true},
		{"the forge stops answering on the way", 301, 3, 200, 3, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, asked := deliveryQueue(t, tc.open, tc.down)
			d, err := c.Delivery(context.Background(), Repo{Owner: "org", Name: "repo"}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(d.Pulls) != tc.pulls || d.Pulls[len(d.Pulls)-1].Number != tc.pulls || *asked != tc.asked {
				t.Errorf("%d PRs in %d requests, want %d in %d", len(d.Pulls), *asked, tc.pulls, tc.asked)
			}
			if d.Partial != tc.wantPartial || d.Cut != tc.wantCut {
				t.Errorf("partial %v, cut %v; want %v, %v", d.Partial, d.Cut, tc.wantPartial, tc.wantCut)
			}
		})
	}
	c, _ := deliveryQueue(t, 301, 1)
	if _, err := c.Delivery(context.Background(), Repo{Owner: "org", Name: "repo"}, nil); err == nil {
		t.Error("a first page that fails is an error")
	}
}

func TestOpenPRCeilingIsTheSharedOne(t *testing.T) {
	src, err := os.ReadFile("../../../tools/desk/internal/deskkit/forge.go")
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("\nconst OpenChangesCeiling = %d\n", OpenPRCeiling); !strings.Contains(string(src), want) {
		t.Errorf("the desk tools no longer say %q: set OpenPRCeiling to the same", strings.TrimSpace(want))
	}
}

// A next page that cannot be asked for ends the read as incomplete, and is not the ceiling.
func TestDeliveryStopsWhereTheListStands(t *testing.T) {
	for cursor, want := range map[string]int{"": 1, "same": 2} {
		asked := 0
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked++
			if _, err := fmt.Fprintf(w, `{"data":{"repository":{"nameWithOwner":"org/repo","defaultBranchRef":null,"pullRequests":{"totalCount":5,"nodes":[{"number":%d,"state":"OPEN"}],"pageInfo":{"hasNextPage":true,"endCursor":%q}}}}}`, asked, cursor); err != nil {
				t.Error(err)
			}
		}))
		d, err := NewGitHub(ts.URL, "fixture", nil).Delivery(context.Background(), Repo{Owner: "org", Name: "repo"}, nil)
		ts.Close()
		if err != nil || !d.Partial || d.Cut || len(d.Pulls) != want || asked != want {
			t.Errorf("cursor %q: %d PRs in %d requests, partial %v, cut %v, %v", cursor, len(d.Pulls), asked, d.Partial, d.Cut, err)
		}
	}
}
