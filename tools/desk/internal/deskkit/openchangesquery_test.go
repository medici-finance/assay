package deskkit

import (
	"strings"
	"testing"
)

// TestOpenChangesQueryOmitsActionsReadFields is the regression guard the deskboard read carried
// over when fetchOpenPRs migrated onto ListOpenChanges: the bulk open-PR read must NOT request
// the `checkSuite { workflowRun … }` sub-selection gh's built-in statusCheckRollup field
// hardcodes — it is a LINK to the Actions run and requires `actions:read`, which under an App
// holding only `checks:read` 403s and, on a PR-heavy repo, sinks the whole read. Requesting the
// rollup CONTEXTS without that sub-field keeps every conclusion the board reads covered by
// `checks:read` alone.
func TestOpenChangesQueryOmitsActionsReadFields(t *testing.T) {
	for _, bad := range []string{"workflowRun", "checkSuite"} {
		if strings.Contains(ghOpenChangesQuery, bad) {
			t.Errorf("ghOpenChangesQuery requests %q — that needs actions:read, which the board is not "+
				"guaranteed; request the rollup contexts without it\nquery: %s", bad, ghOpenChangesQuery)
		}
	}
	// The enumeration must ask ONLY for OPEN changes — a states-less or merged-inclusive query
	// would feed the board closed/merged PRs it never means to classify.
	if !strings.Contains(ghOpenChangesQuery, "pullRequests(states:OPEN") {
		t.Errorf("ghOpenChangesQuery must enumerate pullRequests(states:OPEN …)\nquery: %s", ghOpenChangesQuery)
	}
}

// TestListChangesQuery_IsStatesScopedAndRollupFree pins the two properties of the changes read
// behind the phantom check: it takes the state set as a `$states` VARIABLE (never a hardcoded
// states literal — the whole point is the caller scopes it to OPEN+MERGED), and it requests NO CI
// rollup, so it carries none of the board query's actions:read/checks:read scope surface.
func TestListChangesQuery_IsStatesScopedAndRollupFree(t *testing.T) {
	if !strings.Contains(ghListChangesQuery, "pullRequests(states:$states") {
		t.Errorf("ghListChangesQuery must scope on the $states variable, not a literal\nquery: %s", ghListChangesQuery)
	}
	if !strings.Contains(ghListChangesQuery, "orderBy:{field:UPDATED_AT,direction:DESC}") {
		t.Errorf("ghListChangesQuery must order UPDATED_AT DESC so the bounded window is the most recent\nquery: %s", ghListChangesQuery)
	}
	for _, bad := range []string{"statusCheckRollup", "workflowRun", "checkSuite"} {
		if strings.Contains(ghListChangesQuery, bad) {
			t.Errorf("ghListChangesQuery requests %q — the represented-PR read needs no CI rollup\nquery: %s", bad, ghListChangesQuery)
		}
	}
}

// balancedDelimiters reports the first delimiter-balance fault in s, if any. A GraphQL query
// held as a never-executed Go string is one brace typo away from a query the server rejects at
// runtime with nothing catching it in review; this guards the hand-authored read constants
// this backend ships.
func balancedDelimiters(s string) (string, bool) {
	pairs := map[rune]rune{')': '(', '}': '{', ']': '['}
	var stack []rune
	for _, r := range s {
		switch r {
		case '(', '{', '[':
			stack = append(stack, r)
		case ')', '}', ']':
			if len(stack) == 0 {
				return "unexpected closing '" + string(r) + "' with no opener", false
			}
			if stack[len(stack)-1] != pairs[r] {
				return "closing '" + string(r) + "' does not match opener '" + string(stack[len(stack)-1]) + "'", false
			}
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) != 0 {
		return "unclosed opener '" + string(stack[len(stack)-1]) + "'", false
	}
	return "", true
}

// TestForgeGraphQLQueriesBalanced guards the backend's hand-authored GraphQL read constants
// against the brace-typo class — the board's bulk open-PR read (ghOpenChangesQuery, which
// carried this guard over from cmd/deskboard when fetchOpenPRs migrated onto ListOpenChanges)
// and the two trust-gate queries the typed trust ops run.
func TestForgeGraphQLQueriesBalanced(t *testing.T) {
	for name, q := range map[string]string{
		"ghOpenChangesQuery":        ghOpenChangesQuery,
		"ghReviewQueueQuery":        ghReviewQueueQuery,
		"ghReviewQueueLightQuery":   ghReviewQueueLightQuery,
		"ghReviewQueueFirstQuery":   ghReviewQueueFirstQuery,
		"ghOpenChangesFirstQuery":   ghOpenChangesFirstQuery,
		"ghOpenIndexQuery":          ghOpenIndexQuery,
		"ghChangeHistoryQuery":      ghChangeHistoryQuery,
		"ghListChangesQuery":        ghListChangesQuery,
		"PRTrustQuery":              PRTrustQuery,
		"IssueTrustQuery":           IssueTrustQuery,
		"ghChangeCommentsWalkQuery": ghChangeCommentsWalkQuery,
		"ItemChangeActivity":        itemBatchQuery(ItemChangeActivity),
		"compareHeadsQuery":         compareHeadsQuery,
	} {
		if msg, ok := balancedDelimiters(q); !ok {
			t.Errorf("%s has unbalanced delimiters: %s\nquery: %s", name, msg, q)
		}
	}
}

// TestReviewQueueQueryIsOpenChangesPlusReviews pins the one-variable claim the stream's
// historical query-cost record rests on, with the repository visibility scalar now
// added for actions' policy-drift observation. Apart from that scalar the snapshot
// is EXACTLY the open-changes read plus reviews and the change's file list, inserted once after baseRefName.
// Nothing else may drift —
// not the OPEN scoping, not the rollup contexts (and so not the actions:read-free shape), not
// the page bounds. The only additional connections are reviews and files; the new
// scalar is pinned separately. The original cost record remains historical,
// rather than a fresh measurement of this extended document.
func TestReviewQueueQueryIsOpenChangesPlusReviews(t *testing.T) {
	if n := strings.Count(ghReviewQueueQuery, ghReviewQueueReviewsSel); n != 1 {
		t.Fatalf("ghReviewQueueQuery carries the reviews selection %d times, want exactly 1\nquery: %s", n, ghReviewQueueQuery)
	}
	stripped := strings.Replace(ghReviewQueueQuery, ghReviewQueueReviewsSel+" ", "", 1)
	if n := strings.Count(stripped, ghReviewQueueFilesSel+" "); n != 1 {
		t.Fatalf("ghReviewQueueQuery carries the files selection %d times, want exactly 1\nquery: %s", n, ghReviewQueueQuery)
	}
	if want := strings.Replace(ghReviewQueueQuery, ghReviewQueueFilesSel+" ", "", 1); ghReviewQueueLightQuery != want {
		t.Errorf("the light snapshot must differ in the file lists alone\n got: %s\nwant: %s", ghReviewQueueLightQuery, want)
	}
	stripped = strings.Replace(stripped, ghReviewQueueFilesSel+" ", "", 1)
	const repositoryVisibility = `repository(owner:$owner,name:$name){visibility pullRequests(`
	if strings.Count(ghReviewQueueQuery, "visibility") != 1 || !strings.Contains(ghReviewQueueQuery, repositoryVisibility) {
		t.Fatalf("snapshot visibility must be one repository scalar, not a new connection or scope: %s", ghReviewQueueQuery)
	}
	stripped = strings.Replace(stripped, repositoryVisibility, `repository(owner:$owner,name:$name){pullRequests(`, 1)
	if stripped != ghOpenChangesQuery {
		t.Errorf("ghReviewQueueQuery minus reviews and repository visibility != ghOpenChangesQuery\n got: %s\nwant: %s", stripped, ghOpenChangesQuery)
	}
	if !strings.Contains(ghReviewQueueQuery, "baseRefName "+ghReviewQueueReviewsSel+" "+ghReviewQueueFilesSel+" labels(") {
		t.Errorf("reviews and files selections must sit between baseRefName and labels\nquery: %s", ghReviewQueueQuery)
	}
	for _, bad := range []string{"workflowRun", "checkSuite"} {
		if strings.Contains(ghReviewQueueQuery, bad) {
			t.Errorf("ghReviewQueueQuery requests %q — that needs actions:read\nquery: %s", bad, ghReviewQueueQuery)
		}
	}
}
