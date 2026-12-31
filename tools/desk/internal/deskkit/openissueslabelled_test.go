package deskkit

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type labelledRow struct {
	Number      int                 `json:"number"`
	CreatedAt   string              `json:"created_at"`
	Labels      []map[string]string `json:"labels"`
	PullRequest *struct{}           `json:"pull_request,omitempty"`
}

// listingForge serves total open rows, newest first. Every seventh carries "Wanted", every
// eleventh "other"; every tenth is a change.
func listingForge(t *testing.T, total int, answer func(q map[string]string) (int, bool)) (*GitHubForge, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := map[string]string{"label": r.URL.Query().Get("labels"), "page": r.URL.Query().Get("page")}
		mu.Lock()
		seen = append(seen, q["label"]+"/"+q["page"])
		mu.Unlock()
		filter := true
		if answer != nil {
			status, on := answer(q)
			if status != 0 {
				w.WriteHeader(status)
				return
			}
			filter = on
		}
		rows := []labelledRow{}
		for n := total; n > 0; n-- {
			row := labelledRow{Number: n, CreatedAt: fmt.Sprintf("2026-01-01T%02d:%02d:00Z", n/60, n%60), Labels: []map[string]string{{"name": "bug"}}}
			if n%7 == 0 {
				row.Labels = append(row.Labels, map[string]string{"name": "Wanted"})
			}
			if n%11 == 0 {
				row.Labels = append(row.Labels, map[string]string{"name": "other"})
			}
			if n%10 == 0 {
				row.PullRequest = &struct{}{}
			}
			if !filter || q["label"] == "" || slices.ContainsFunc(row.Labels, func(l map[string]string) bool { return strings.EqualFold(l["name"], q["label"]) }) {
				rows = append(rows, row)
			}
		}
		page, _ := strconv.Atoi(q["page"])
		from, to := min(100*(page-1), len(rows)), min(100*page, len(rows))
		if to < len(rows) {
			w.Header().Set("Link", `<https://example.test/next>; rel="next"`)
		}
		_ = json.NewEncoder(w).Encode(rows[from:to])
	}))
	t.Cleanup(srv.Close)
	return &GitHubForge{Token: "fixture", BaseURL: srv.URL}, func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := seen
		seen = nil
		return out
	}
}

// OpenIssuesLabelled gives the part of ListOpenIssues that carries a label, in the same order.
func TestOpenIssuesLabelledIsAPartOfTheListing(t *testing.T) {
	repo := ForgeRepo{Owner: "example-org", Name: "tracker"}
	labels := []string{"wanted", "other"}
	unfiltered := func(map[string]string) (int, bool) { return 0, false }
	for name, tc := range map[string]struct {
		total, most int
		answer      func(map[string]string) (int, bool)
		wrap        func(Forge) Forge
	}{
		"empty":                {total: 0, most: 1},
		"short":                {total: 80, most: 1},
		"a full page":          {total: 100, most: 2},
		"at the bound":         {total: 299, most: 3},
		"long":                 {total: 1430, most: 3 + 3 + 2},
		"no filter":            {total: 640, most: 7 + 2, answer: unfiltered},
		"checked for outbound": {total: 1430, most: 8, wrap: func(f Forge) Forge { return OutboundChecked(f, "worker") }},
		"another wrapper":      {total: 1430, most: 15, wrap: func(f Forge) Forge { return struct{ Forge }{f} }},
	} {
		t.Run(name, func(t *testing.T) {
			g, sent := listingForge(t, tc.total, tc.answer)
			all, err := g.ListOpenIssues(repo)
			if err != nil {
				t.Fatal(err)
			}
			sent()
			var f Forge = g
			if tc.wrap != nil {
				f = tc.wrap(g)
			}
			got, err := OpenIssuesLabelled(f, repo, labels)
			if err != nil {
				t.Fatal(err)
			}
			want := issuesLabelled(all, labels)
			a, _ := json.Marshal(got)
			b, _ := json.Marshal(want)
			if string(a) != string(b) {
				t.Errorf("%d issues, want %d\n%.300s\n%.300s", len(got), len(want), a, b)
			}
			if reqs := sent(); len(reqs) > tc.most {
				t.Errorf("%d requests: %v", len(reqs), reqs)
			}
		})
	}
}

// A page that is not read makes the whole listing unread: it is never a shorter list.
func TestOpenIssuesLabelledFailsWhole(t *testing.T) {
	repo := ForgeRepo{Owner: "example-org", Name: "tracker"}
	for _, at := range []string{"/1", "/3", "wanted/1", "wanted/2", "other/1"} {
		g, _ := listingForge(t, 1430, func(q map[string]string) (int, bool) {
			if q["label"]+"/"+q["page"] == at {
				return 502, true
			}
			return 0, true
		})
		if got, err := OpenIssuesLabelled(g, repo, []string{"wanted", "other"}); err == nil || got != nil {
			t.Errorf("%s: %d issues, %v", at, len(got), err)
		}
	}
	g, _ := listingForge(t, 1430, nil)
	g.onlyRepo = "example-org/another"
	if _, err := OpenIssuesLabelled(g, repo, []string{"wanted"}); err == nil {
		t.Error("read a repository outside the scope of the credential")
	}
}
