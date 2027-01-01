package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

// serveKeptIssues answers the document of the kept open-issue list from the cycle's issues. One that
// an earlier cycle had and this one does not is simply not there: the count tells.
func (f *forgeFake) serveKeptIssues(w http.ResponseWriter, rd fixtureRead, repo string, vars map[string]any) {
	f.asked = append(f.asked, "kept")
	list := slices.Clone(rd.Issues)
	slices.SortStableFunc(list, func(a, b fixtureIssue) int { return a.Number - b.Number })
	newest := []any{}
	latest := ""
	for _, is := range list {
		latest = max(latest, is.UpdatedAt)
	}
	if latest != "" {
		newest = append(newest, map[string]any{"updatedAt": latest})
	}
	if by, _ := vars["by"].(map[string]any); by["field"] == "UPDATED_AT" {
		slices.SortStableFunc(list, func(a, b fixtureIssue) int { return -1 * cmpText(a.UpdatedAt, b.UpdatedAt) })
	}
	if since, ok := vars["since"].(string); ok {
		list = slices.DeleteFunc(list, func(is fixtureIssue) bool { return is.UpdatedAt < since })
	}
	first, _ := vars["first"].(float64)
	after, _ := vars["after"].(string)
	lo, _ := strconv.Atoi(after)
	hi := min(lo+int(first), len(list))
	nodes := []any{}
	for _, is := range list[lo:hi] {
		nodes = append(nodes, map[string]any{"number": is.Number, "title": "fixture issue", "state": "OPEN", "createdAt": "2026-01-01T00:00:00Z", "updatedAt": is.UpdatedAt,
			"url": fmt.Sprintf("https://github.com/%s/issues/%d", repo, is.Number), "labels": map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": []any{}},
			"author": map[string]any{"__typename": "User", "login": "someone", "id": "U7", "databaseId": 7}})
	}
	names := []any{}
	ids, _ := vars["ids0"].([]any)
	for _, id := range ids {
		names = append(names, map[string]any{"__typename": "User", "id": id, "login": "someone"})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"names0": names, "repository": map[string]any{"id": "R1", "nameWithOwner": repo,
		"items":  map[string]any{"pageInfo": map[string]any{"hasNextPage": hi < len(list), "endCursor": strconv.Itoa(hi)}, "nodes": nodes},
		"newest": map[string]any{"nodes": newest}, "kept": map[string]any{"totalCount": len(rd.Issues)}}}})
}

func cmpText(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// sent is how many requests the fake has answered since the last call.
func (f *forgeFake) sent() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := len(f.auths)
	f.auths = nil
	return n
}

// A cycle over a long list costs one request once the list is kept, whatever is new in it, and every
// monitor of the machine shares that list.
func TestInboundRequestCeiling(t *testing.T) {
	stateDir := filepath.Join(t.TempDir(), "state")
	t.Setenv("INBOUND_MONITOR_STATE_DIR", stateDir)
	t.Setenv("ASSAY_MONITOR_PACE_SECONDS", "0")
	plantRoster(t, []string{repoT})
	stubSessionIdentity(t, "worker", "x-minted-token", nil)
	fake := newForgeFake(t)
	cycle := func(list []fixtureIssue, want string, most int) {
		t.Helper()
		out, code := pollInbound(t, fake, fixtureCycle{Reads: map[string]fixtureRead{repoT: {Issues: list}}}, repoT)
		if n := fake.sent(); code != 0 || out != want || n > most {
			t.Fatalf("exit %d, %d requests (at most %d):\n%s", code, n, most, out)
		}
	}
	at := func(minute int) string {
		return time.Date(2026, 9, 1, 0, minute, 0, 0, time.UTC).Format(time.RFC3339)
	}
	list := seq(1, 1650)
	for i := range list {
		list[i].UpdatedAt = at(i)
	}
	cycle(list, "MONITOR-ARMED: 1650\n", 18)
	cycle(list, "", 1)
	list = append(slices.Clone(list), fixtureIssue{Number: 1651, UpdatedAt: at(2001)}, fixtureIssue{Number: 1652, UpdatedAt: at(2002)})
	list[4].UpdatedAt = at(2003)
	cycle(list, fmt.Sprintf("INBOUND: %[1]s#1651 %[2]s\nINBOUND: %[1]s#1652 %[3]s\nINBOUND: %[1]s#5 %[4]s\n", repoT, at(2001), at(2002), at(2003)), 1)
	t.Setenv("INBOUND_MONITOR_STATE_DIR", filepath.Join(t.TempDir(), "another"))
	cycle(list, "MONITOR-ARMED: 1652\n", 1)
	// One closed, which only the count tells here: the list is walked again.
	cycle(list[1:], "", 19)
	cycle(list[1:], "", 1)
}
