package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// seeall_test.go — a board over more open PRs than one page holds (#6041).

// openMany serves the open-PR list of repo as list(repo) and an empty one for every other repo.
func openMany(t *testing.T, lists map[string]*deskkit.OpenChanges) {
	t.Helper()
	installFakeGH(t)
	stubForgeList(t, func(repo string) (*deskkit.OpenChanges, error) {
		if oc := lists[repo]; oc != nil {
			return oc, nil
		}
		return &deskkit.OpenChanges{Cap: deskkit.OpenChangesCeiling}, nil
	})
}

func openList(truncated bool, numbers ...int) *deskkit.OpenChanges {
	oc := &deskkit.OpenChanges{Cap: deskkit.OpenChangesCeiling, TruncatedAtCap: truncated}
	for _, n := range numbers {
		oc.Changes = append(oc.Changes, deskkit.OpenChange{Number: n, Title: "t", State: "OPEN", Draft: true,
			HeadSHA: fmt.Sprintf("%040x", n), Author: deskkit.Account{Login: "shared-agent"}, MergeStateStatus: "CLEAN",
			HeadCommittedAt: fixtureHeadCommittedAt})
	}
	return oc
}

func boardSays(t *testing.T, args ...string) string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run(args, &out, &errb); code != deskkit.ExitOK {
		t.Fatalf("run(%v) = exit %d: %s", args, code, errb.String())
	}
	return out.String()
}

// regression: #6041 — through the real forge client, on both forges.
func TestBoardListsEveryOpenPR(t *testing.T) {
	const n = 217
	node := func(i int) map[string]any {
		return map[string]any{"number": i, "iid": i, "title": "t", "state": "OPEN", "isDraft": true, "author": map[string]any{"login": "shared-agent", "username": "shared-agent"},
			"headRefOid": fmt.Sprintf("%040x", i), "sha": fmt.Sprintf("%040x", i)}
	}
	page := func(size, at int) (nodes []map[string]any, end int) {
		for end = at; end < min(at+size, n); end++ {
			nodes = append(nodes, node(n-end))
		}
		return nodes, end
	}
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Variables map[string]any }
		_ = json.NewDecoder(r.Body).Decode(&req)
		after, _ := req.Variables["after"].(string)
		at, _ := strconv.Atoi(after)
		size, _ := req.Variables["first"].(float64)
		nodes, end := page(int(size), at)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequests": map[string]any{
			"nodes": nodes, "pageInfo": map[string]any{"hasNextPage": end < n, "endCursor": strconv.Itoa(end)}}}}})
	}))
	t.Cleanup(github.Close)
	gitlab := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !strings.HasSuffix(r.URL.Path, "/merge_requests") {
			_, _ = w.Write([]byte("[]"))
			return
		}
		number, _ := strconv.Atoi(r.URL.Query().Get("page"))
		nodes, end := page(100, (number-1)*100)
		if end < n {
			w.Header().Set("X-Next-Page", strconv.Itoa(number+1))
		}
		w.Header().Set("X-Total", strconv.Itoa(n))
		_ = json.NewEncoder(w).Encode(nodes)
	}))
	t.Cleanup(gitlab.Close)

	for name, f := range map[string]deskkit.Forge{
		"github": &deskkit.GitHubForge{Token: "stub", BaseURL: github.URL, Client: github.Client()},
		"gitlab": &deskkit.GitLabForge{Token: "stub", BaseURL: gitlab.URL},
	} {
		t.Run(name, func(t *testing.T) {
			prev := forgeFor
			t.Cleanup(func() { forgeFor = prev })
			forgeFor = func(string) (deskkit.Forge, deskkit.ForgeRepo, error) {
				return f, deskkit.ForgeRepo{Owner: "example-org", Name: "tracker"}, nil
			}
			prs, truncated, err := fetchOpenPRs("example-org/tracker")
			if err != nil || truncated || len(prs) != n || prs[n-1].Number != 1 {
				t.Fatalf("%d PRs, truncated=%v, %v; want all %d with the oldest", len(prs), truncated, err, n)
			}
			if head, _, err := headOfPR("example-org/tracker", 1); err != nil || head != fmt.Sprintf("%040x", 1) {
				t.Errorf("the head of the oldest PR: %q, %v", head, err)
			}
		})
	}
}

// regression: #6041 — a repo that is cut keeps its rows and says so; the other repo still reports
// what is new and what is gone.
func TestDeltaOfATruncatedRepo(t *testing.T) {
	const cut, other = "example-org/tracker", "example-org/console"
	for _, verb := range []string{"prs", "actions"} {
		t.Run(verb, func(t *testing.T) {
			lists := map[string]*deskkit.OpenChanges{cut: openList(false, 3, 2, 1), other: openList(false, 8, 7)}
			openMany(t, lists)
			boardSays(t, verb, "--delta")

			lists[cut], lists[other] = openList(true, 4, 3), openList(false, 9, 8)
			got := boardSays(t, verb, "--delta", "--quiet")
			for _, want := range []string{
				verb + ": could-not-check " + cut + " — not all of its open PRs were read; 2 earlier row(s) not seen now are kept",
				"| could-not-check " + cut + "\n", "+ added (2)", "- removed (1):\n  - " + other + "#7\n", "#9 ",
			} {
				if !strings.Contains(got, want) {
					t.Errorf("no %q in\n%s", want, got)
				}
			}
			if strings.Contains(got, "  - "+cut) {
				t.Errorf("a PR past the cut was called removed:\n%s", got)
			}

			if got = boardSays(t, verb, "--delta"); !strings.Contains(got, "no change") || !strings.Contains(got, "could-not-check "+cut) {
				t.Errorf("an unchanged board over a cut repo must say what it could not check:\n%s", got)
			}

			// Read whole again: #2 is still there and is not new, #1 is gone.
			lists[cut] = openList(false, 4, 3, 2)
			got = boardSays(t, verb, "--delta")
			if !strings.Contains(got, "- removed (1):\n  - "+cut+"#1\n") || strings.Contains(got, "added") || strings.Contains(got, "could-not-check") {
				t.Errorf("the rows of the cut repo were not kept:\n%s", got)
			}
		})
	}
}

// A repo that could not be read at all is no different: its rows are not gone.
func TestDeltaKeepsAnUnreadableRepo(t *testing.T) {
	rep := prsReport{Header: Header{RepoCoverage: &repoCoverage{Unreadable: []unreadableRepo{{Repo: "o/a"}}}}}
	ds, ok := prsDeltaSet(rep)
	if !ok {
		t.Fatal("no delta set")
	}
	dr := diffSets(ds, snapshot{Items: map[string]string{"o/a#1": "x", "o/b#1": "y"}}, snapOK)
	if len(dr.removed) != 1 || dr.removed[0].ID != "o/b#1" || dr.kept["o/a#1"] != "x" {
		t.Errorf("removed %v, kept %v", dr.removed, dr.kept)
	}
}

// regression: #6041 — an earlier run's PR that is past the cut now has not merged.
func TestNoTombstoneForATruncatedRepo(t *testing.T) {
	const cut, other = "example-org/tracker", "example-org/console"
	lists := map[string]*deskkit.OpenChanges{cut: openList(false, 2, 1), other: openList(false, 7)}
	openMany(t, lists)
	boardSays(t, "actions")
	lists[cut], lists[other] = openList(true, 2), openList(false)
	var rep actionsReport
	if err := json.Unmarshal([]byte(boardSays(t, "actions")), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Tombstones) != 1 || rep.Tombstones[0].Repo != other {
		t.Errorf("tombstones %+v, want the one of %s", rep.Tombstones, other)
	}
}

// No text about the ceiling sends the reader to a setting that does not exist.
func TestTruncationTextsPointToTheIssue(t *testing.T) {
	const cut = "example-org/tracker"
	openMany(t, map[string]*deskkit.OpenChanges{cut: openList(true, 2)})
	table := boardSays(t, "prs", "--table")
	_, _, err := headOfPR(cut, 1)
	if err == nil {
		t.Fatal("a PR past the cut resolved")
	}
	for _, text := range []string{table, err.Error()} {
		if !strings.Contains(text, "TRUNCATED") || !strings.Contains(text, "#6041") || strings.Contains(text, "widen") {
			t.Errorf("text on a cut list: %s", text)
		}
	}
}
