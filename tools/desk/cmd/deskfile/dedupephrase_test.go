package main

import (
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// andForge models the forge's free-text issue search as it really behaves: AND-of-terms (an
// issue matches only when its title carries every query token) over the repo's issues, scoped
// to open ones when the input asks. The shared dfForge answers every query with the same fixed
// hits, so it cannot show which issues a query shape reaches; this fake can.
type andForge struct {
	deskkit.Forge
	issues []deskkit.IssueSearchResult
	failAt int // 1-based SearchIssues call that fails; 0 = never
	calls  int
}

func (f *andForge) SearchIssues(_ deskkit.ForgeRepo, in deskkit.SearchIssuesInput) ([]deskkit.IssueSearchResult, error) {
	f.calls++
	if f.calls == f.failAt {
		return nil, deskkit.Unverifiable("could-not-check: the issue search did not complete", nil)
	}
	var out []deskkit.IssueSearchResult
	for _, is := range f.issues {
		if in.OpenOnly && is.State != "open" {
			continue
		}
		have := tokenSet(tokenize(is.Title))
		all := true
		for _, q := range strings.Fields(in.Query) {
			all = all && have[q]
		}
		if all {
			out = append(out, is)
		}
	}
	return out, nil
}

func installAndForge(t *testing.T, f *andForge) {
	t.Helper()
	old := forgeForFn
	forgeForFn = func(repo string) (deskkit.Forge, deskkit.ForgeRepo, deskkit.ForgeKind, error) {
		owner, name, _ := cutSlug(repo)
		return deskkit.OutboundChecked(f, "worker"), deskkit.ForgeRepo{Owner: owner, Name: name}, deskkit.ForgeGitHub, nil
	}
	t.Cleanup(func() { forgeForFn = old })
}

// regression: #8023
func TestDedupePhraseOverlapReachesScoring(t *testing.T) {
	cases := []struct {
		name, title string
		open        deskkit.IssueSearchResult
	}{
		{
			name:  "long title, shared tool name and phrase",
			title: "deskpushguard: REST fallback when the GraphQL PR lookup fails, and a distinct lookup-failed state",
			open:  deskkit.IssueSearchResult{Number: 31, State: "open", Title: "deskpushguard: GraphQL lookup fails on a large repo"},
		},
		{
			name:  "shared phrase on a needs-decision issue",
			title: "Add a release history page to the docs site",
			open: deskkit.IssueSearchResult{Number: 41, State: "open", Title: "release history page renders blank",
				Labels: []string{"needs-decision"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withEnv(t)
			closed := deskkit.IssueSearchResult{Number: 9, State: "closed", Title: tc.open.Title}
			installAndForge(t, &andForge{issues: []deskkit.IssueSearchResult{closed, tc.open}})
			fg, fr, _, _ := forgeForFn(allowedRepo)
			cands, err := dedupeSearch(fg, fr, tc.title)
			if err != nil {
				t.Fatal(err)
			}
			if len(cands) != 1 || cands[0].Number != tc.open.Number || cands[0].Score <= 0 {
				t.Fatalf("candidates = %+v; want only the open phrase-sharing issue #%d, scored", cands, tc.open.Number)
			}
			rc, out := runCapture([]string{"check", "-R", allowedRepo, "--title", tc.title})
			if rc != deskkit.ExitOK || !strings.Contains(out, "scored 1 candidate(s)") {
				t.Fatalf("check rc=%d, want 0 with the open issue scored:\n%s", rc, out)
			}
		})
	}
}

// regression: #8023
func TestDedupeFailedSearchNotNoDuplicates(t *testing.T) {
	title := "Add a release history page to the docs site"
	for _, failAt := range []int{1, 2, len(dedupeQueries(tokenize(title)))} {
		withEnv(t)
		installAndForge(t, &andForge{failAt: failAt})
		rc, out := runCapture([]string{"check", "-R", allowedRepo, "--title", title})
		if rc != deskkit.ExitUnverifiable || strings.Contains(out, "no duplicates") {
			t.Fatalf("search %d failed: check rc=%d, want 6 and no \"no duplicates\" line:\n%s", failAt, rc, out)
		}
	}
}

// regression: #8023
func TestDedupeQueriesCoverEveryToken(t *testing.T) {
	words := strings.Fields("alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima mike november")
	for n := 1; n <= len(words); n++ {
		toks := words[:n]
		qs := dedupeQueries(toks)
		if qs[0] != strings.Join(toks, " ") {
			t.Fatalf("n=%d: first query %q, want the whole title", n, qs[0])
		}
		if len(qs) > maxDedupeQueries {
			t.Fatalf("n=%d: %d queries, cap %d", n, len(qs), maxDedupeQueries)
		}
		for _, tok := range toks {
			covered := false
			for _, q := range qs[min(1, len(qs)-1):] {
				covered = covered || strings.Contains(" "+q+" ", " "+tok+" ")
			}
			if !covered {
				t.Fatalf("n=%d: token %q is in no phrase query: %q", n, tok, qs)
			}
		}
	}
}
