package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// wholeHistoryForge is a fake GitHub with n merged PRs, where PR k names brief example-port/k. It
// serves the planner's two list documents, one kept and one a window, both in pages; a search is
// answered as the forge answers one too many of them.
type wholeHistoryForge struct {
	n        int
	oldOnly  bool // refuse the kept list's document, as a forge without it does
	searches int
	lists    int
	files    int
}

func (h *wholeHistoryForge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	answer := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	switch {
	case strings.HasPrefix(r.URL.Path, "/search/"):
		if h.searches++; h.searches > 5 {
			w.WriteHeader(http.StatusForbidden)
			answer(map[string]any{"message": "You have exceeded a secondary rate limit"})
			return
		}
		answer(map[string]any{"total_count": 0, "incomplete_results": false, "items": []any{}})
		return
	case strings.HasSuffix(r.URL.Path, "/files"):
		h.files++
		answer([]any{map[string]any{"filename": "tools/x.go", "status": "modified"}})
		return
	case r.URL.Path != "/graphql":
		h.files++
		n, _ := strconv.Atoi(filepath.Base(r.URL.Path))
		answer(map[string]any{"number": n, "state": "closed", "merged": true, "changed_files": 1})
		return
	}
	var in struct {
		Query     string
		Variables struct {
			First int
			After string
			By    struct{ Field, Direction string }
		}
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	h.lists++
	kept := in.Variables.By.Field != ""
	if kept && h.oldOnly {
		http.Error(w, `{"message":"no"}`, http.StatusNotFound)
		return
	}
	var order []int // PR k is created and updated at minute k
	for k := h.n; k > 0; k-- {
		order = append(order, k)
	}
	if kept && in.Variables.By.Direction == "ASC" {
		slices.Reverse(order)
	}
	from, _ := strconv.Atoi(in.Variables.After)
	to := min(from+in.Variables.First, len(order))
	nodes := []any{}
	for _, k := range order[from:to] {
		nodes = append(nodes, map[string]any{"number": k, "state": "MERGED", "body": fmt.Sprintf("Brief: example-port/%02d\n", k),
			"updatedAt": time.Date(2026, 1, 1, 0, k, 0, 0, time.UTC)})
	}
	count := func(n int) any { return map[string]any{"totalCount": n} }
	answer(map[string]any{"data": map[string]any{"repository": map[string]any{"id": "R1",
		"pullRequests": map[string]any{"pageInfo": map[string]any{"hasNextPage": to < len(order), "endCursor": strconv.Itoa(to)}, "nodes": nodes},
		"open":         count(0), "merged": count(h.n), "closed": count(0)}}})
}

// Forty queued briefs whose PRs are all older than the window. With a search for each the plan
// could check five and held the rest; now it finds every one, and sends no search.
func TestPlanFindsOldDeliveriesWithoutASearch(t *testing.T) {
	const repo = "example-org/example-repo"
	fake := &wholeHistoryForge{n: 700}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	dir := setupDeskHome(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	roster := "ASSAY_BLESS_LOGIN=ada:2001\nASSAY_TRUSTED_LOGINS=ada:2001\n" +
		"ASSAY_TRUSTED_BOT_SLUGS=worker=assay-worker-app:300000005\nASSAY_ALLOWED_REPOS=" + repo + ":ci:private\nASSAY_REPO_FORGES=" + repo + "=github\n"
	if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte(roster), 0o600); err != nil {
		t.Fatal(err)
	}
	deskkit.ReloadConfig()
	t.Cleanup(deskkit.ReloadConfig)
	deskkit.SetGitHubCustodyMinter(func(string, deskkit.ForgeRepo) (string, string, error) { return "test-token", srv.URL, nil })
	oldPRs, oldFiles, oldBatch, oldLookup := representedPRs, representedPRFiles, representedPRBatchFiles, briefChangeLookup
	representedPRs, briefChangeLookup, representedPRFiles, representedPRBatchFiles = liveRepresentedPRs, liveBriefChangeLookup, nil, nil
	t.Cleanup(func() {
		deskkit.SetGitHubCustodyMinter(nil)
		representedPRs, representedPRFiles, representedPRBatchFiles, briefChangeLookup = oldPRs, oldFiles, oldBatch, oldLookup
	})
	var rows []BoardRow
	for k := 1; k <= 40; k++ {
		rows = append(rows, briefRow("example-port", fmt.Sprintf("%02d", k), "M", "", "model", false))
	}
	plan := func() (string, int) {
		fake.searches, fake.lists = 0, 0
		return renderWindowPlan(t, planWithRows(rows)), fake.searches + fake.lists
	}

	fake.oldOnly = true
	before, spent := plan()
	if !strings.Contains(before, "COULD-NOT-CHECK: 35 row(s) NOT dispatched") || !strings.Contains(before, "=== DISPATCH example-port/01") {
		t.Fatalf("the window and its searches:\n%s", before)
	}
	fake.oldOnly = false
	first, firstSpent := plan()
	again, spentAgain := plan()
	for name, s := range map[string]string{"first": first, "again": again} {
		if strings.Contains(s, "COULD-NOT-CHECK") || strings.Contains(s, "=== DISPATCH example-port/") || strings.Count(s, "merged PR #") != 40 {
			t.Errorf("%s: not every row is found delivered:\n%s", name, s)
		}
	}
	if fake.searches != 0 || spentAgain != 1 {
		t.Errorf("a repeat sent %d searches and %d requests, want 0 and 1", fake.searches, spentAgain)
	}
	t.Logf("40 rows older than the window: %d requests and 35 rows unchecked with a search for each; %d on the first whole read, %d after it, none unchecked", spent, firstSpent, spentAgain)
}
