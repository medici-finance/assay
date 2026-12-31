package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// Matcher + dedupe-search backend. The design is deliberately simple
// and PRINTS THE SCORE: the human-audit trail matters more than matcher cleverness. A
// subtle matcher error that silently refused legitimate filings OR silently admitted
// duplicates would each be bad, but duplicate-MINTING is the
// expensive error (the fail-closed direction), so the threshold errs toward refusing.
//
// Two stages:
//  1. Forge search scopes the candidate set to OPEN issues in the target repo whose text
//     matches the whole title or one of its two-token phrases (dedupeQueries; an API
//     failure fails CLOSED for `new` and `check`).
//  2. A local Jaccard score over normalised token sets decides whether any candidate is a
//     likely duplicate, with a small boost when the candidate carries the `class` label
//     (a class issue is the canonical collector for its instances — a moderate token match
//     against one should redirect the filer to attach, which is the exact motion the gate
//     exists to force).

const (
	// classLabel is the label that marks a "class issue" — an open issue that collects
	// individual instances as comments rather than each getting its own issue.
	// deskfile only READS it; it does not create the label.
	classLabel = "class"

	// matchThreshold is the score at and above which a candidate counts as a likely
	// duplicate. 0.5 (Jaccard) means half the combined token set is shared — "foo bar
	// baz" vs "foo bar baz qux" scores 0.75, "foo bar" vs "baz qux quux" scores 0.0.
	matchThreshold = 0.5

	// classLabelBoost is added to a candidate's Jaccard score when it carries the `class`
	// label. The boost alone cannot trigger a match (0.0 + 0.15 < 0.5); it lifts a
	// moderate-overlap class issue past the threshold so the gate redirects to attach —
	// the motion the gate exists to force when the target is a class issue.
	classLabelBoost = 0.15
)

// stopWords are tokens dropped before scoring. They carry little signal and would inflate
// overlap between unrelated titles that happen to share common words ("the", "a", "to").
var stopWords = map[string]bool{
	"the": true, "a": true, "an": true, "and": true, "or": true, "but": true,
	"of": true, "to": true, "in": true, "on": true, "for": true, "with": true,
	"is": true, "are": true, "be": true, "this": true, "that": true, "it": true,
	"as": true, "at": true, "by": true, "from": true, "not": true, "no": true,
	"if": true, "so": true, "do": true, "does": true,
}

// tokenize normalises a title to its scoring tokens: lowercased, split on any non-
// [a-z0-9] run, with tokens shorter than 2 chars, stopwords and duplicates removed.
// The set-like output is a slice for deterministic iteration; dedupe is by map.
func tokenize(title string) []string {
	s := strings.ToLower(title)
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'))
	})
	out := make([]string, 0, len(fields))
	seen := make(map[string]bool, len(fields))
	for _, f := range fields {
		if len(f) < 2 || stopWords[f] || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

func tokenSet(tokens []string) map[string]bool {
	m := make(map[string]bool, len(tokens))
	for _, t := range tokens {
		m[t] = true
	}
	return m
}

// matchScore returns the duplicate-likelihood score for candidateTitle vs queryTokens,
// in [0, 1]. Jaccard similarity of the normalised token sets, plus classLabelBoost when
// candHasClassLabel (capped at 1.0). A zero-length query or candidate scores 0 — an empty
// title cannot be matched, and a candidate with no scorable tokens cannot duplicate one.
func matchScore(queryTokens []string, candidateTitle string, candHasClassLabel bool) float64 {
	qt := tokenSet(queryTokens)
	ct := tokenSet(tokenize(candidateTitle))
	if len(qt) == 0 || len(ct) == 0 {
		return 0
	}
	inter := 0
	for t := range qt {
		if ct[t] {
			inter++
		}
	}
	if inter == 0 {
		// No shared tokens: the boost alone must not mint a match out of nothing.
		return 0
	}
	union := len(qt) + len(ct) - inter
	score := float64(inter) / float64(union)
	if candHasClassLabel {
		score += classLabelBoost
		if score > 1 {
			score = 1
		}
	}
	return score
}

// candidate is one scored result of a dedupe search.
type candidate struct {
	Number        int     `json:"number"`
	Title         string  `json:"title"`
	URL           string  `json:"url"`
	Score         float64 `json:"score"`
	HasClassLabel bool    `json:"hasClassLabel"`
}

// errNoScorableTokens is returned by dedupeSearch when the query title normalises to no
// scorable tokens at all (e.g. "a to the", "?!"). tokenize keeps runs of 2+ chars, so "12"
// is NOT an example — it survives tokenization and reaches the search. Such a title can
// never score above the threshold against ANY candidate — matchScore returns 0 for an
// empty query set — so running the search would hand back a guaranteed "no duplicates"
// that proves nothing. The
// callers turn this into a refusal rather than a pass: an un-dedupable title is the one
// input for which the gate cannot do its job, and passing it through is the fail-OPEN
// direction (it is a free bypass of the whole matcher, reachable by any caller that titles
// its issue in stopwords).
var errNoScorableTokens = errors.New("title has no scorable tokens")

// Each query handed to SearchIssues is tokenize's output joined with spaces, which the backend
// runs as AND-of-terms free text scoped to the repo's OPEN issues. tokenize's output is
// [a-z0-9] runs only, so no token can be a search qualifier or a negation — the property that
// kept the raw title (which routinely contains colons, "bugs-gc: prune …") from being
// reinterpreted as a scope and returning a candidate set missing the duplicate (the fail-open
// direction, #156). The local Jaccard scorer, not forge relevance, decides what counts as a
// duplicate.

// maxDedupeQueries bounds the searches one dedupe runs: the whole-title query plus up to
// maxDedupeQueries-1 two-token phrase queries. Eight covers every token of a title of up to
// fourteen scorable tokens (see dedupeQueries) and keeps a `check` well inside the forge's
// search rate limit.
const maxDedupeQueries = 8

// dedupeQueries returns the free-text searches that build the candidate set, in the order they
// run. AND-of-terms means the whole-title query alone matches only an issue that carries EVERY
// token, so a long title found nothing even beside open issues sharing its key phrase (#8023).
// The whole-title query stays first, for the near-identical title; each further query is one
// pair of adjacent tokens — a title phrase such as "release history" — so an open issue that
// shares a phrase reaches the local scorer. Pairs that do not overlap come first, so every
// token is in some query before an overlapping pair is added.
func dedupeQueries(tokens []string) []string {
	queries := []string{strings.Join(tokens, " ")}
	if len(tokens) < 3 {
		return queries
	}
	seen := map[string]bool{queries[0]: true}
	add := func(i int) {
		q := tokens[i] + " " + tokens[i+1]
		if len(queries) < maxDedupeQueries && !seen[q] {
			seen[q] = true
			queries = append(queries, q)
		}
	}
	for i := 0; i+1 < len(tokens); i += 2 {
		add(i)
	}
	if len(tokens)%2 == 1 {
		add(len(tokens) - 2) // pairs the last token, left over by the loop above
	}
	for i := 1; i+1 < len(tokens); i += 2 {
		add(i)
	}
	return queries
}

// dedupeSearch runs the issue search over repo's OPEN issues once per dedupeQueries query and
// returns every distinct hit scored against title, sorted most-likely-first. A failure of ANY
// of the searches (an API failure, an unparseable response, or a GitHub answer flagged
// incomplete_results) or an un-dedupable title returns an error, and the caller fails CLOSED
// for `new`/`check` (exit 5/6). Each search reads the forge's FIRST result page only: hits past
// that page (GitHub's total_count above the items returned) are not read and not treated as
// an error, so the candidate set is the first page of every query, not every match. OpenOnly
// keeps closed issues from filling that page. An empty result from every search is a definite
// "no hits" (nil, nil), which the backend distinguishes from an unanswerable search (an error).
func dedupeSearch(fg deskkit.Forge, fr deskkit.ForgeRepo, title string) ([]candidate, error) {
	reads := deskkit.NewReadAhead(fg)
	defer reads.Stop()
	return startDedupe(reads, fr, title)()
}

// startDedupe asks for dedupeSearch's searches together and returns the getter of its answer. The
// answers are taken in dedupeQueries' order, so the hits, and the search whose failure is
// reported, are the same as when each search waited for the one before it.
func startDedupe(reads *deskkit.ReadAhead, fr deskkit.ForgeRepo, title string) func() ([]candidate, error) {
	qtokens := tokenize(title)
	if len(qtokens) == 0 {
		return func() ([]candidate, error) { return nil, errNoScorableTokens }
	}
	var searches []func() ([]deskkit.IssueSearchResult, error)
	for _, q := range dedupeQueries(qtokens) {
		searches = append(searches, deskkit.Ahead(reads, 1, func() ([]deskkit.IssueSearchResult, error) {
			return reads.Forge().SearchIssues(fr, deskkit.SearchIssuesInput{Query: q, OpenOnly: true})
		}))
	}
	return func() ([]candidate, error) { return scoreHits(qtokens, searches) }
}

func scoreHits(qtokens []string, searches []func() ([]deskkit.IssueSearchResult, error)) ([]candidate, error) {
	var hits []deskkit.IssueSearchResult
	seen := map[int]bool{}
	for _, search := range searches {
		got, err := search()
		if err != nil {
			return nil, err
		}
		for _, h := range got {
			if !seen[h.Number] {
				seen[h.Number] = true
				hits = append(hits, h)
			}
		}
	}
	cands := make([]candidate, 0, len(hits))
	for _, h := range hits {
		hasClass := false
		for _, l := range h.Labels {
			if l == classLabel {
				hasClass = true
				break
			}
		}
		// Sanitize at INGEST, not at each print site. Titles and URLs on the two PUBLIC
		// repos in the fixed set are authored by arbitrary external users, so every field
		// that crosses this boundary is attacker-influenced text on its way to an
		// operator's terminal and to an agent's context. Stripping here means no downstream
		// formatter can leak it by choosing %s over %q. See deskkit.StripControl.
		title := deskkit.StripControl(h.Title)
		cands = append(cands, candidate{
			Number:        h.Number,
			Title:         title,
			URL:           deskkit.StripControl(h.URL),
			Score:         matchScore(qtokens, title, hasClass),
			HasClassLabel: hasClass,
		})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].Score != cands[j].Score {
			return cands[i].Score > cands[j].Score
		}
		return cands[i].Number < cands[j].Number // stable tie-break for deterministic output
	})
	return cands, nil
}

// matchesAbove returns the candidates scoring at or above matchThreshold, preserving the
// most-likely-first order from dedupeSearch. Empty when no duplicate is likely.
func matchesAbove(cands []candidate) []candidate {
	out := make([]candidate, 0)
	for _, c := range cands {
		if c.Score >= matchThreshold {
			out = append(out, c)
		}
	}
	return out
}

func topScore(cands []candidate) float64 {
	max := 0.0
	for _, c := range cands {
		if c.Score > max {
			max = c.Score
		}
	}
	return max
}

// formatCandidates renders the above-threshold candidate list for the refusal message.
// Each line shows number, score and title so the human-audit trail is self-explanatory.
//
// The title is printed with %q, matching the two sibling print sites in deskfile.go
// (the top-candidate refusal lines). StripControl deliberately KEEPS tab and newline —
// deskboard and issueboard need them for layout — but this renderer is the one place a
// title is folded into a multi-row LIST: a `\n` in a StripControl'd title would still let
// a crafted remote title fabricate an extra candidate row (bogus number, score and
// "class issue" marker) that never came from the search. %q escapes both, so no title can
// span more than the one line it was assigned. TestNoRawControlBytesInAnyOutput's
// assertNoTerminalActiveBytes deliberately skips \n and \t (they are legitimate elsewhere),
// so it does not see this path — the row-shaped output here is what makes it load-bearing.
func formatCandidates(cands []candidate) string {
	var b strings.Builder
	for _, c := range cands {
		fmt.Fprintf(&b, "  - #%d (score %.2f%s): %q\n", c.Number, c.Score,
			classMarker(c.HasClassLabel), c.Title)
	}
	return b.String()
}

func classMarker(hasClass bool) string {
	if hasClass {
		return ", class issue"
	}
	return ""
}

// Exact filing identity (example-stream/49). A structured filing (--filing-brief / --filing-case with
// --raised-by) carries a canonical key; the lookup runs BEFORE the fuzzy title matcher above and
// is the only thing that can suppress a filing on identity. It is scoped to the actual -R
// repository and the raising role, matches only OPEN issues whose body carries the exact key
// marker, and treats a failed, truncated or malformed read as unknown. A filing without a key
// never reaches it, and the title matcher is unchanged.

// filedCases returns the open issues already tracking the case named by key, lowest number
// first. A backend error (including a truncated or incomplete walk) is returned, never read as
// "no issues": the caller files nothing on it. A hit whose author the trust gate does not admit
// is NOT the case's filing: it comes back in untrusted, reported by the caller and never obeyed.
func filedCases(fg deskkit.Forge, fr deskkit.ForgeRepo, key, role string) (found, untrusted []deskkit.IssueSearchResult, err error) {
	return matchFiled(func() ([]deskkit.IssueSearchResult, error) {
		return fg.SearchIssues(fr, deskkit.SearchIssuesInput{FilingKey: key})
	}, key, role)
}

// matchFiled is filedCases over a search that may already have been asked for.
func matchFiled(search func() ([]deskkit.IssueSearchResult, error), key, role string) (found, untrusted []deskkit.IssueSearchResult, err error) {
	hits, err := search()
	if err != nil {
		return nil, nil, err
	}
	found, untrusted = deskkit.MatchFiledIssues(hits, key, role)
	return found, untrusted, nil
}

// noteUntrustedHits tells the operator which issues carry the case's marker but were written by
// an author the trust gate does not admit. They are quoted by number only (never their text) and
// are ignored: the filing proceeds as if they were absent.
func noteUntrustedHits(w io.Writer, repo string, untrusted []deskkit.IssueSearchResult) {
	for _, u := range untrusted {
		fmt.Fprintf(w, "NOTICE: %s#%d carries this case's filing-key marker but its author is not trusted — ignored, not treated as the case's filing\n", repo, u.Number)
	}
}

// filedCaseRefusal is the exit-5 text for an exact hit: the existing issue's number first, then
// the one motion that is allowed (attach, because the existing obligation covers this case).
func filedCaseRefusal(repo string, key string, found []deskkit.IssueSearchResult) error {
	top := found[0]
	extra := ""
	if len(found) > 1 {
		nums := make([]string, 0, len(found)-1)
		for _, f := range found[1:] {
			nums = append(nums, fmt.Sprintf("#%d", f.Number))
		}
		extra = " (the same case is also filed as " + strings.Join(nums, ", ") + " — reconcile those by hand)"
	}
	return deskkit.Refused(fmt.Sprintf(
		"refused: this case is already filed as #%d in %s (exact filing identity %s) — nothing was filed%s.\n"+
			"  url: %s\n"+
			"Reconciled to the existing issue: attach new evidence there only if it adds to it:\n"+
			"  deskfile attach -R %s --to %d --body-file <f>\n"+
			"Override with --force-new --reason only if you can justify why this is a separate filing.",
		top.Number, repo, key, extra, deskkit.StripControl(top.URL), repo, top.Number))
}

// ambiguousCreate turns a create that did not confirm into a reconciled answer. A create whose
// response was lost may have landed, so a structured filing asks the exact lookup before anything
// could be created again: found means the issue exists (never re-file), unreadable means the
// state is unknown, and none means nothing carries the identity yet. It never creates anything.
func ambiguousCreate(fg deskkit.Forge, fr deskkit.ForgeRepo, repo, key, role string, cerr error) error {
	if key == "" {
		return deskkit.Unverifiable("file issue failed", cerr)
	}
	found, untrusted, ferr := filedCases(fg, fr, key, role)
	noteUntrustedHits(os.Stderr, repo, untrusted)
	switch {
	case ferr != nil:
		return deskkit.Unverifiable("file issue failed and whether the create landed could not be read — do not re-file by hand; "+
			"re-run the same `deskfile new` (it reconciles by exact identity before it creates)", cerr)
	case len(found) > 0:
		return deskkit.Unverifiable(fmt.Sprintf("file issue reported a failure, but #%d in %s already carries this case's filing "+
			"identity (%s) — the create landed; do not re-file (its labels were not applied)", found[0].Number, repo, key), cerr)
	default:
		return deskkit.Unverifiable("file issue failed; no open issue carries this case's filing identity yet (search indexing can lag) — "+
			"re-run the same `deskfile new`, which reconciles by exact identity before it creates", cerr)
	}
}
