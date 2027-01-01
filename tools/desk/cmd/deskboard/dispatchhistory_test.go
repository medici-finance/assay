package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// `deskboard dispatch` finds the pull request of an issue among all of them, from the list kept on this
// machine: with no read of the last five hundred and no search, and with one request from the second
// run on.
func TestDispatchUsesTheKeptPullRequestList(t *testing.T) {
	const prs = 600 // all merged, number k at minute k; the oldest of them is the one for the issue
	var kept, bounded, searches int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		answer := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		switch {
		case strings.HasPrefix(r.URL.Path, "/search/"):
			searches++
			answer(map[string]any{"total_count": 0, "incomplete_results": false, "items": []any{}})
			return
		case strings.HasSuffix(r.URL.Path, "/files"):
			answer([]any{map[string]any{"filename": "app.py", "status": "modified"}})
			return
		case r.URL.Path != "/graphql":
			n, _ := strconv.Atoi(filepath.Base(r.URL.Path))
			answer(map[string]any{"number": n, "state": "closed", "merged": true, "changed_files": 1})
			return
		}
		var in struct {
			Variables struct {
				First int
				After string
				By    struct{ Direction string }
			}
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Variables.By.Direction == "" {
			bounded++
		} else {
			kept++
		}
		from, _ := strconv.Atoi(in.Variables.After)
		to := min(from+in.Variables.First, prs)
		nodes := []any{}
		for i := from; i < to; i++ {
			n, body := prs-i, "text"
			if in.Variables.By.Direction == "ASC" {
				n = i + 1
			}
			if n == 1 {
				body = "Issue: #7"
			}
			nodes = append(nodes, map[string]any{"number": n, "state": "MERGED", "body": body, "updatedAt": time.Date(2026, 1, 1, 0, n, 0, 0, time.UTC)})
		}
		count := func(n int) any { return map[string]any{"totalCount": n} }
		answer(map[string]any{"data": map[string]any{"repository": map[string]any{"id": "R1",
			"pullRequests": map[string]any{"pageInfo": map[string]any{"hasNextPage": to < prs, "endCursor": strconv.Itoa(to)}, "nodes": nodes},
			"open":         count(0), "merged": count(prs), "closed": count(0)}}})
	}))
	defer srv.Close()
	old := forgeFor
	t.Cleanup(func() { forgeFor = old })
	forgeFor = func(string) (deskkit.Forge, deskkit.ForgeRepo, error) {
		return &deskkit.GitHubForge{Token: "stub", BaseURL: srv.URL, Client: srv.Client()}, deskkit.ForgeRepo{Owner: "medici-finance", Name: "assay"}, nil
	}

	installFlowShim(t)
	root := makeRoot(t, "toolkit", true)
	t.Setenv(deskkit.RootsEnv, "medici-finance/assay="+root)
	dir := filepath.Join(root, "docs", "streams", "issue-loop")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		filepath.Join(dir, "issue-7.md"): "---\nschema: placeholder-v1\nbrief: issue-loop/issue-7\nrepo: medici-finance/assay\nissue: 7\n---\n",
		filepath.Join(root, "rows.json"): `{"rows":[{"brief":"issue-loop/issue-7","stream":"issue-loop","status":"todo"}],"claimsKnown":true}`,
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for i, most := range []int{prs/50 + 3, 1} {
		kept, bounded, searches = 0, 0, 0
		rep := dispatchOnce(t)
		if len(rep.Rows) != 0 || rep.HeldByIssuePR != 1 || len(rep.AdmissionHeld) != 1 || !strings.Contains(rep.AdmissionHeld[0].Reason, "medici-finance/assay#1") {
			t.Errorf("run %d: rows %+v, held %+v", i+1, rep.Rows, rep.AdmissionHeld)
		}
		if kept == 0 || kept > most || bounded != 0 || searches != 0 {
			t.Errorf("run %d: %d requests for the kept list, want at most %d; %d for the last five hundred and %d searches, want none", i+1, kept, most, bounded, searches)
		}
	}
}

func dispatchOnce(t *testing.T) (rep dispatchReport) {
	t.Helper()
	var out, said strings.Builder
	if code := run([]string{"dispatch"}, &out, &said); code != deskkit.ExitOK {
		t.Fatalf("exit %d: %s", code, said.String())
	}
	if err := json.Unmarshal([]byte(out.String()), &rep); err != nil {
		t.Fatal(fmt.Errorf("%w\n%s", err, out.String()))
	}
	return rep
}
