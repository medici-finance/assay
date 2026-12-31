package main

// query.go — the ONE ordering every rendering (table today; walk/html in the follow-up)
// reads from, ported from the oracle's per-label `gh issue list` fan-out + its
// `unique_by`/rank/`sort_by` jq pipeline (assay-inbox.sh:333-386).
//
// MECHANISM DIVERGES FROM THE ORACLE; THE ORDERING DOES NOT. The oracle issues one
// `gh issue list --label <L>` call per label per repo (4 calls/repo) and unions the
// results. This asks deskkit.OpenIssuesLabelled for each repo's OPEN issues and filters to the
// same four labels client-side: the same union, since an issue is included iff it carries at
// least one of LABELS. On GitHub that is one list of the issues that carry any of the labels, so
// its cost follows the queue and not the backlog; elsewhere, and where that list is not proven
// whole, it is the forge's whole open listing. The one observable difference is the truncation
// THRESHOLD: the oracle caps each label query at --limit (default 500) and warns per label; this
// refuses (could-not-check) a listing that goes on past the forge client's page guard. On GitHub
// that guard is 100 pages of 100 REST rows of the whole listing, open pull requests among them,
// and it counts only when the list by label also goes on past 100 pages of 100 issues; on GitLab
// it is 25 pages of 100 issues. testdata/spec.md records this as a deliberate, bounded divergence.

import (
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/issueflow"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// labels is the escalation-contract label set, rank-ordered most urgent first — LABELS in
// the oracle. Keep in exact sync with the escalation contract; do not add/reorder without
// re-reading it (assay-inbox.sh:49-59).
var labels = []string{"urgent", "needs-decision", "question", "help wanted"}

// item is one row of the sorted queue — the oracle's $TMP_SORTED entry.
type item struct {
	Repo      string
	Number    int
	Title     string
	URL       string
	CreatedAt string // RFC3339, as the forge reported it
	Labels    []string
	Rank      int // lower = more urgent; 99 = carries none of `labels` (never emitted here)
}

// rankOf returns the lowest index into `labels` any of names carries, or 99 when none
// match — the oracle's `$rankorder | index($n) | min // 99`.
func rankOf(names []string) int {
	return issueflow.InboxRank(names)
}

// hasEscalationLabel reports whether names carries at least one of `labels`.
func hasEscalationLabel(names []string) bool {
	return rankOf(names) != 99
}

// queryFailure is one repo's failed read, surfaced on stderr exactly as the oracle's
// "QUERY FAILED" line names the repo and the underlying error — never silently dropped
// from the count that reddens the exit code.
type queryFailure struct {
	Repo string
	Err  error
}

// fetchQueue reads every repo's open issues, filters to the escalation label set, dedupes
// by repo+number (unique_by), and sorts urgency-then-age (rank, then oldest createdAt
// first within the same rank) — the oracle's ONE ordering every renderer reads from
// (assay-inbox.sh:364-386). A repo whose read failed is counted in `failures` and excluded
// from the queue, never silently treated as empty.
func fetchQueue(repos []string, observers ...deskkit.RequestObserver) (sorted []item, failures []queryFailure) {
	return fetchQueueMatching(repos, labels, hasEscalationLabel, observers...)
}

// fetchQueueMatching is fetchQueue for the issues that carry one of names and that matches keeps.
// The repositories are read side by side; the answer does not depend on which one ends first.
func fetchQueueMatching(repos, names []string, matches func([]string) bool, observers ...deskkit.RequestObserver) (sorted []item, failures []queryFailure) {
	type listing struct {
		forge  deskkit.Forge
		repo   deskkit.ForgeRepo
		issues []deskkit.IssueSummary
		err    error
	}
	got := make([]listing, len(repos))
	// One after the other: the first to ask for a token leaves it for the rest.
	for i, repo := range repos {
		if strings.TrimSpace(repo) != "" {
			got[i].forge, got[i].repo, got[i].err = forgeFor(repo, observers...)
		}
	}
	eachAtOnce(len(repos), func(i int) {
		if l := &got[i]; l.forge != nil && l.err == nil {
			l.issues, l.err = deskkit.OpenIssuesLabelled(l.forge, l.repo, names)
		}
	})
	for i, repo := range repos {
		if got[i].err != nil {
			failures = append(failures, queryFailure{Repo: repo, Err: got[i].err})
			continue
		}
		for _, is := range got[i].issues {
			if !matches(is.Labels) {
				continue
			}
			sorted = append(sorted, item{
				Repo:      repo,
				Number:    is.Number,
				Title:     is.Title,
				URL:       is.URL,
				CreatedAt: is.CreatedAt,
				Labels:    append([]string(nil), is.Labels...),
				Rank:      rankOf(is.Labels),
			})
		}
	}

	// unique_by(.repo + "#" + .number): ListOpenIssues already reads one repo's issues
	// once, so within a repo there is nothing to dedupe — this guards a caller that passed
	// the same repo twice on the command line.
	seen := make(map[string]bool, len(sorted))
	deduped := sorted[:0]
	for _, it := range sorted {
		key := it.Repo + "#" + strconv.Itoa(it.Number)
		if seen[key] {
			continue
		}
		seen[key] = true
		deduped = append(deduped, it)
	}
	sorted = deduped

	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Rank != sorted[j].Rank {
			return sorted[i].Rank < sorted[j].Rank
		}
		return sorted[i].CreatedAt < sorted[j].CreatedAt
	})
	return sorted, failures
}

// eachAtOnce calls do for 0 to n-1, a few at a time, and returns when all are done. With the two
// shared queries that a repository may have under way, a run keeps to eight requests at once:
// GitHub allows a hundred, and all desks share them.
func eachAtOnce(n int, do func(int)) {
	const width = 4
	slots := make(chan struct{}, width)
	var wg sync.WaitGroup
	for i := range n {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			do(i)
		})
	}
	wg.Wait()
}
