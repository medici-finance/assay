package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/deskd/internal/domain"
)

// Repo is an owner/name pair as it appears in cells.yaml.
type Repo struct {
	Owner string
	Name  string
}

// ParseRepo splits "owner/name".
func ParseRepo(slug string) (Repo, error) {
	owner, name, ok := strings.Cut(slug, "/")
	if !ok || owner == "" || name == "" {
		return Repo{}, fmt.Errorf("repo %q is not owner/name", slug)
	}
	return Repo{Owner: owner, Name: name}, nil
}

func (r Repo) String() string { return r.Owner + "/" + r.Name }

// escalationLabels is the label set that makes an issue an escalation
// (the escalation wire contract, design §1.1). `help wanted` carries a space on
// the wire and a hyphen in the domain; this is the only place that drift is
// spelled out.
var escalationLabels = []string{"needs-decision", "question", "help wanted", "ask"}

// pageBudget caps the conditional-REST walk. Its ONLY effect when exhausted
// is to mark the probe Capped, which makes every count derived from it
// refuse to publish (domain.NewCount). It never silently truncates a set:
// a repo whose walk was cut short reports could-not-check for its whole
// slice, because a partial issue list and a complete one are the same shape.
const pageBudget = 40

// perPage is the REST page size. 100 is GitHub's maximum.
const perPage = 100

// RepoHealth is the per-repo three-state (design §10: one unreachable repo
// degrades that repo's slice, not the whole inbox).
type RepoHealth struct {
	Repo       string            `json:"repo"`
	Assessment domain.Assessment `json:"assessment"`
	// NotModified records that the conditional request answered 304 — the
	// repo is healthy AND cost nothing. Distinct from "no escalations".
	NotModified bool `json:"not_modified"`
	// CheckedAt is when this verdict was formed.
	CheckedAt time.Time `json:"checked_at"`
}

// Client is a read-only GitHub reader.
//
// It has no mutating method, and — the load-bearing half — it cannot acquire
// one by accident, because its transport refuses any request that could
// write ([ReadOnlyTransport]). See that type for why the enforcement lives
// there rather than in a review checklist.
type Client struct {
	http    *http.Client
	apiBase string // e.g. https://api.github.com
	token   string

	mu sync.Mutex
	// lists holds, per repo and keyed by page URL, the pages of the list walk
	// whose issues the caller says it stored ([FetchResult.Stored]). A walk
	// that ended any other way is not kept, so its changes are read again.
	// A kept map is replaced whole, never written to.
	lists map[Repo]map[string]listPage
}

// listPage is one list page as GitHub last sent it. A 304 carries no issues, so
// the page's numbers and next link are kept beside its ETag: without them an
// unchanged page would drop out of the set.
type listPage struct {
	etag    string
	numbers []int // pull requests already removed
	next    string
	full    bool // the page held perPage items, pull requests included
}

// NewGitHub builds the ONLY client this package offers.
//
// The read-only transport is applied unconditionally — there is no option to
// pass a bare transport, and no exported field to swap one in afterwards.
// A caller that wants a write path must edit this constructor, which is a
// reviewable act.
//
// token is a READ-SCOPED credential supplied by the caller (deskd reads it
// from the environment). Nothing in this package logs it, embeds it, or
// writes it to the index.
func NewGitHub(apiBase, token string, base http.RoundTripper) *Client {
	if apiBase == "" {
		apiBase = "https://api.github.com"
	}
	return &Client{
		http:    &http.Client{Transport: NewReadOnlyTransport(base), Timeout: 30 * time.Second},
		apiBase: strings.TrimSuffix(apiBase, "/"),
		token:   token,
		lists:   map[Repo]map[string]listPage{},
	}
}

// candidateProbe declares the change-detection/candidate-set probe.
func candidateProbe(repo Repo, capped bool) domain.Probe {
	return domain.Probe{
		Source: fmt.Sprintf("GET %s/repos/%s/issues?state=open&labels=… (conditional, If-None-Match), Link rel=next followed", "{api}", repo),
		Method: domain.MethodRESTList,
		Window: "open issues carrying any of " + strings.Join(escalationLabels, ", ") + "; all ages",
		Limit:  pageBudget * perPage,
		Capped: capped,
	}
}

// derivationProbe declares the by-number derivation probe. Aliased lookups
// have NO paging cap, which is why the field content comes from here and not
// from the list response.
func derivationProbe(repo Repo, n int) domain.Probe {
	return domain.Probe{
		Source: fmt.Sprintf("POST {api}/graphql: repository(owner:%q,name:%q){ i0: issue(number:…) … } — %d aliased by-number lookups", repo.Owner, repo.Name, n),
		Method: domain.MethodGraphQLAliased,
		Window: fmt.Sprintf("the %d candidate issues named by this cycle's list probe", n),
		Limit:  0, // aliased lookups do not page and cannot truncate
	}
}

// RawIssue is the platform payload, still platform-shaped. It exists ONLY
// inside this package; nothing here crosses into internal/domain.
type RawIssue struct {
	Number    int
	Title     string
	Body      string
	Labels    []string
	Author    string
	AuthorBot bool
	CreatedAt time.Time
	UpdatedAt time.Time
	Closed    bool
	ClosedAt  *time.Time
	URL       string // the deep link, attached at the serving edge as links.platform
	// Comments is the tail of the issue's comment thread (the service contract
	// increment 3, task 6): the last [commentWindow] comments, oldest first,
	// as GraphQL returns them. It is what [DeriveAnswer] scans for the
	// the answer-record grammar answer-record marker ON POLL. Empty on every issue this
	// build's candidate list never names as closed (the marker is only
	// meaningful once an issue has settled), which is the common case for the
	// open-issue set.
	CommentCount int
	Comments     []RawComment
}

// RawComment is one issue comment, platform-shaped. Only the fields
// [DeriveAnswer] needs are carried — this is not a general comment reader.
type RawComment struct {
	Edited, Minimized bool
	URL               string
	Body              string
	Login             string
	AuthorBot         bool
	CreatedAt         time.Time
}

// FetchResult is one repo's slice of a poll cycle.
type FetchResult struct {
	Repo   Repo
	Health RepoHealth
	Issues []RawIssue
	// Candidates is how many issue keys the list probe named. Published as
	// a domain.Count so it can never be read as a settled total when the
	// walk was capped.
	Candidates domain.Count
	// Derived is how many of those the aliased lookup actually returned.
	// A gap between Candidates and Derived is an UNJOINABLE set and is
	// reported, not smoothed over.
	Derived domain.Count
	// Stored tells the client that Issues are now the caller's stored rows. It
	// is set only on a checked-clean result that carries a changed set. Until it
	// is called the client keeps nothing of this read, so the repo's next read
	// is in full: a caller that failed to store, or never calls it, is never
	// told "not modified" about rows it does not have.
	Stored func()
	// Forget makes the repo's next read a full one. It is set only on a "not
	// modified" result, for a caller that no longer has the rows it stored.
	Forget func()
}

// FetchEscalations runs one repo's poll cycle.
//
// The two-probe shape is deliberate:
//
//  1. A CONDITIONAL REST list names the candidate keys. It is the cheap
//     change detector — a 304 costs no rate limit at all, which is what
//     makes a 60s interval comfortable (design §5.1: ~5 calls × 10 repos ×
//     60 cycles ≈ 3,000 req/hr against a 5,000/hr floor, and 304s are free).
//  2. An ALIASED GraphQL document derives the content by number. Aliased
//     lookups have no paging cap, so nothing published from step 2 can be a
//     truncated list silently reported as a total.
//
// Every failure path in here ends at could-not-check with a reason. NONE of
// them ends at an empty slice with a clean verdict — an empty result from an
// unreachable source is BLIND, not idle, and the shared-token secondary rate
// limit (a 403 under concurrency) produces exactly that empty-looking shape.
func (c *Client) FetchEscalations(ctx context.Context, repo Repo) FetchResult {
	now := time.Now().UTC()
	res := FetchResult{Repo: repo}

	c.mu.Lock()
	known := c.lists[repo]
	c.mu.Unlock()

	numbers, notModified, capped, pages, err := c.listCandidates(ctx, repo, known)
	if err != nil {
		p := candidateProbe(repo, capped)
		reason := "list probe did not complete: " + err.Error() +
			" — this repo's slice is UNKNOWN, not empty (an empty result from an unreachable source is blind, not idle)"
		res.Health = RepoHealth{Repo: repo.String(), CheckedAt: now, Assessment: domain.Unchecked(p, reason)}
		res.Candidates = domain.NoCount(p, reason)
		res.Derived = domain.NoCount(p, reason)
		return res
	}

	if notModified {
		p := candidateProbe(repo, false)
		res.Health = RepoHealth{Repo: repo.String(), CheckedAt: now, NotModified: true, Assessment: domain.Clean(p)}
		res.Candidates = domain.NewCount(len(numbers), p)
		res.Derived = domain.NewCount(0, derivationProbe(repo, 0))
		res.Forget = func() { c.keep(repo, nil) }
		return res
	}

	candProbe := candidateProbe(repo, capped)
	res.Candidates = domain.NewCount(len(numbers), candProbe)

	if capped {
		reason := fmt.Sprintf("the conditional list walk hit its %d-page budget without reaching the last page; "+
			"the candidate set is a PREFIX of the real one, so this repo's slice is could-not-check rather than partial",
			pageBudget)
		res.Health = RepoHealth{Repo: repo.String(), CheckedAt: now, Assessment: domain.Unchecked(candProbe, reason)}
		res.Derived = domain.NoCount(candProbe, reason)
		return res
	}

	issues, err := c.deriveByNumber(ctx, repo, numbers)
	derProbe := derivationProbe(repo, len(numbers))
	if err != nil {
		reason := "aliased by-number derivation failed: " + err.Error()
		res.Health = RepoHealth{Repo: repo.String(), CheckedAt: now, Assessment: domain.Unchecked(derProbe, reason)}
		res.Derived = domain.NoCount(derProbe, reason)
		return res
	}

	res.Issues = issues
	res.Derived = domain.NewCount(len(issues), derProbe)

	if len(issues) != len(numbers) {
		// The list named keys the derivation did not return. This is the
		// unjoinable case at the fetch layer, and it degrades the REPO's
		// verdict — the rows that did come back are still served, because
		// dropping the whole slice over a partial join would hide more than
		// it protects.
		reason := fmt.Sprintf("the list probe named %d issues but the by-number derivation returned %d; "+
			"%d key(s) are UNRESOLVED — served rows are honest, the repo total is not",
			len(numbers), len(issues), len(numbers)-len(issues))
		res.Health = RepoHealth{Repo: repo.String(), CheckedAt: now, Assessment: domain.Unchecked(derProbe, reason)}
		return res
	}

	// Every listed issue is in the result. What was kept no longer describes
	// the caller's rows for certain, and pages will only once they are stored.
	c.keep(repo, nil)
	res.Stored = func() { c.keep(repo, pages) }

	res.Health = RepoHealth{Repo: repo.String(), CheckedAt: now, Assessment: domain.Clean(derProbe)}
	return res
}

// keep replaces what is remembered of a repo's list; nil forgets it.
func (c *Client) keep(repo Repo, pages map[string]listPage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if pages == nil {
		delete(c.lists, repo)
		return
	}
	c.lists[repo] = pages
}

// FetchOne re-derives ONE issue by number, bypassing the conditional list
// probe entirely (the service contract increment 3, task 2: the refresh nudge,
// POST /v1/escalations/{id}/refresh). It is the same aliased-by-number
// derivation [FetchEscalations] uses for its second probe — no paging cap,
// one document — so a refresh costs exactly one GraphQL call and reuses the
// identical decode path (comments included), never a parallel one-off shape
// that could drift from the regular poll's derivation.
//
// ok=false with a nil error means GitHub returned no such issue (deleted,
// transferred, or the number never existed) — a 404 at the caller, not a
// could-not-check: the aliased lookup has no paging cap to fall short of.
//
// The caller writes the answer over the row the poll stored, so the stored rows
// are no longer exactly the last list walk: the repo's next poll is in full.
func (c *Client) FetchOne(ctx context.Context, repo Repo, number int) (RawIssue, bool, error) {
	defer c.keep(repo, nil)
	issues, err := c.deriveByNumber(ctx, repo, []int{number})
	if err != nil {
		return RawIssue{}, false, err
	}
	if len(issues) == 0 {
		return RawIssue{}, false, nil
	}
	return issues[0], true, nil
}

// listCandidates walks the conditional REST list once PER LABEL and unions
// the results.
//
// One request per label, not one request naming them all, because the REST
// `labels=` parameter is a CONJUNCTION: `labels=needs-decision,question`
// selects issues carrying BOTH, not either. That distinction cost a full
// live cycle during this brief's build — every repo came back checked-clean
// with zero rows, which is precisely the confident-empty answer this index
// exists to make impossible. The clean verdict was honest about the
// transport and wrong about the question, so the fix is in the query, and
// this comment is the tripwire against re-collapsing the calls.
//
// known is the pages of the last walk that the caller stored; pages is
// what this walk saw, for the caller to keep on the same terms. notModified is
// reported only when EVERY page of EVERY label answered 304. Either way numbers
// is the WHOLE set, unchanged pages included: the caller replaces what it
// stored with it.
func (c *Client) listCandidates(ctx context.Context, repo Repo, known map[string]listPage) (numbers []int, notModified, capped bool, pages map[string]listPage, err error) {
	pages = map[string]listPage{}
	seen := map[int]bool{}
	allNotModified := true

	for _, label := range escalationLabels {
		nums, nm, cap, err := c.listByLabel(ctx, repo, label, known, pages)
		if err != nil {
			return nil, false, cap, nil, fmt.Errorf("label %q: %w", label, err)
		}
		if !nm {
			allNotModified = false
		}
		capped = capped || cap
		for _, n := range nums {
			seen[n] = true
		}
	}
	for n := range seen {
		numbers = append(numbers, n)
	}
	sort.Ints(numbers)
	return numbers, allNotModified, capped, pages, nil
}

// listByLabel walks one label's conditional list, following Link rel="next"
// to exhaustion or to the page budget. A page that answers 304 contributes what
// known holds for it, next link included. Every page walked is added to pages.
func (c *Client) listByLabel(ctx context.Context, repo Repo, label string, known, pages map[string]listPage) (numbers []int, notModified bool, capped bool, err error) {
	q := url.Values{}
	q.Set("state", "open")
	q.Set("labels", label)
	q.Set("per_page", fmt.Sprint(perPage))
	next := fmt.Sprintf("%s/repos/%s/%s/issues?%s", c.apiBase, repo.Owner, repo.Name, q.Encode())

	notModified = true
	for page := 0; next != ""; page++ {
		if page >= pageBudget {
			return numbers, false, true, nil
		}
		last := known[next]
		// A full last page can gain a successor while its own body stays the
		// same, and its ETag may not show that. It is never asked conditionally.
		if last.full && last.next == "" {
			last = listPage{}
		}
		body, status, link, etag, err := c.conditionalGet(ctx, next, last.etag)
		if err != nil {
			return nil, false, false, err
		}
		got := last
		if status == http.StatusNotModified {
			if last.etag == "" {
				return nil, false, false, fmt.Errorf("list page %d answered HTTP 304 to a request with no If-None-Match", page)
			}
		} else {
			var payload []struct {
				Number int `json:"number"`
				// A pull request also appears on the issues endpoint; the
				// presence of this key is how they are told apart.
				PullRequest *struct{} `json:"pull_request"`
			}
			if err := json.Unmarshal(body, &payload); err != nil {
				return nil, false, false, fmt.Errorf("list page %d is not the expected JSON: %w", page, err)
			}
			after, err := nextPage(c.apiBase, repo, next, nextLink(link))
			if err != nil {
				return nil, false, false, fmt.Errorf("list page %d: %w", page, err)
			}
			got = listPage{etag: etag, next: after, full: len(payload) >= perPage}
			for _, it := range payload {
				if it.PullRequest == nil {
					got.numbers = append(got.numbers, it.Number)
				}
			}
			notModified = false
		}
		pages[next] = got
		numbers = append(numbers, got.numbers...)
		next = got.next
	}
	return numbers, notModified, false, nil
}

// conditionalGet issues a GET, with If-None-Match when ifNoneMatch is set, and
// returns the response's ETag. It remembers nothing: see [Client.lists].
func (c *Client) conditionalGet(ctx context.Context, rawURL, ifNoneMatch string) (body []byte, status int, link, etag string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return nil, resp.StatusCode, "", "", nil
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, "", "", err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, "", "", classifyHTTPError(resp.StatusCode, resp.Header, raw)
	}
	return raw, resp.StatusCode, resp.Header.Get("Link"), resp.Header.Get("ETag"), nil
}

// classifyHTTPError turns a non-200 into a reason a human can act on. The
// 403-with-no-remaining and 403-secondary cases are called out by name,
// because both look like "no data" to a caller that only checks len().
func classifyHTTPError(status int, h http.Header, body []byte) error {
	snippet := strings.TrimSpace(string(body))
	if len(snippet) > 200 {
		snippet = snippet[:200] + "…"
	}
	switch status {
	case http.StatusForbidden, http.StatusTooManyRequests:
		if h.Get("X-RateLimit-Remaining") == "0" {
			return fmt.Errorf("HTTP %d: PRIMARY rate limit exhausted (resets %s)", status, h.Get("X-RateLimit-Reset"))
		}
		return fmt.Errorf("HTTP %d: SECONDARY rate limit or abuse detection — concurrent readers on one token trip this; "+
			"the correct reading is BLIND, never idle: %s", status, snippet)
	case http.StatusUnauthorized:
		return fmt.Errorf("HTTP 401: the read token was rejected (expired or wrong installation)")
	case http.StatusNotFound:
		return fmt.Errorf("HTTP 404: repo not visible to this token — indistinguishable from 'does not exist', so it is could-not-check, not empty")
	default:
		return fmt.Errorf("HTTP %d: %s", status, snippet)
	}
}

// nextLink extracts rel="next" from a Link header.
func nextLink(header string) string {
	for _, part := range strings.Split(header, ",") {
		seg := strings.Split(strings.TrimSpace(part), ";")
		if len(seg) < 2 {
			continue
		}
		for _, attr := range seg[1:] {
			if strings.Contains(strings.ReplaceAll(attr, " ", ""), `rel="next"`) {
				return strings.Trim(strings.TrimSpace(seg[0]), "<>")
			}
		}
	}
	return ""
}

// repoIDPath is the by-id form in which GitHub itself writes a repo's next links.
var repoIDPath = regexp.MustCompile(`^/repositories/[0-9]+/issues$`)

// errNextPage does not repeat the address: it is the server's text.
var errNextPage = errors.New("the next-page address is not a further page of this repo's issue list on the configured API")

// nextPage returns link, the rel="next" address sent with page current, if it
// is a further page of repo's issue list under apiBase: same scheme and host,
// and either the path of current or, from the by-name path, GitHub's by-id
// form. A walk that has moved to one id stays on it. Any other address is an
// error, so the repo reads could-not-check rather than as the pages read so far.
// An empty link is the last page.
func nextPage(apiBase string, repo Repo, current, link string) (string, error) {
	if link == "" {
		return "", nil
	}
	base, errBase := url.Parse(apiBase)
	cur, errCur := url.Parse(current)
	u, errLink := url.Parse(link)
	if errBase != nil || errCur != nil || errLink != nil {
		return "", errNextPage
	}
	if u.Scheme != base.Scheme || !strings.EqualFold(u.Host, base.Host) || u.User != nil {
		return "", errNextPage
	}
	path, from := u.EscapedPath(), cur.EscapedPath()
	id, underBase := strings.CutPrefix(path, base.EscapedPath())
	byName := base.Path + "/repos/" + repo.String() + "/issues"
	if path == from || (cur.Path == byName && underBase && repoIDPath.MatchString(id)) {
		return link, nil
	}
	return "", errNextPage
}

// aliasChunk is how many by-number lookups ride in one GraphQL document.
// GitHub costs a document by the objects it names, so this trades request
// count against document size; 50 keeps both comfortable.
const aliasChunk = 50

// commentWindow bounds the comment tail fetched per issue (the service contract
// increment 3, task 6). The answer-record marker is written by the LAST
// commit of the answer (the answer flow's decisionBody, or a future re-home of it),
// so a small, fixed tail is enough to find it without an unbounded per-issue
// page walk — the same "bounded, not exhaustive" shape the label list already
// uses (pageBudget).
const commentWindow = 20

// deriveByNumber fetches issue content with ALIASED by-number lookups.
//
// This is the shape that has no paging cap: each issue is named explicitly,
// so there is no `first:` to truncate and no cursor to abandon. A count from
// here is a count. A count from a list call is a list call's limit.
func (c *Client) deriveByNumber(ctx context.Context, repo Repo, numbers []int) ([]RawIssue, error) {
	var out []RawIssue
	for start := 0; start < len(numbers); start += aliasChunk {
		end := min(start+aliasChunk, len(numbers))
		chunk := numbers[start:end]

		var b strings.Builder
		fmt.Fprintf(&b, "query { repository(owner: %q, name: %q) {\n", repo.Owner, repo.Name)
		for i, n := range chunk {
			fmt.Fprintf(&b, "  a%d: issue(number: %d) { number title body createdAt updatedAt closedAt state url "+
				"author { login __typename } labels(first: 50) { nodes { name } } "+
				"comments(last: %d) { totalCount nodes { url lastEditedAt isMinimized body createdAt author { login __typename } } } }\n", i, n, commentWindow)
		}
		b.WriteString("} }")

		raw, err := c.graphQL(ctx, b.String())
		if err != nil {
			return nil, err
		}
		issues, err := decodeAliasedIssues(raw, len(chunk))
		if err != nil {
			return nil, err
		}
		out = append(out, issues...)
	}
	return out, nil
}

// graphQL POSTs a read document. The transport independently verifies it is
// a read — this function could not send a mutation even if it tried.
func (c *Client) graphQL(ctx context.Context, query string) ([]byte, error) {
	payload, err := json.Marshal(map[string]string{"query": query})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiBase+"/graphql", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, classifyHTTPError(resp.StatusCode, resp.Header, raw)
	}
	return raw, nil
}

type gqlIssue struct {
	Number    int        `json:"number"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
	ClosedAt  *time.Time `json:"closedAt"`
	State     string     `json:"state"`
	URL       string     `json:"url"`
	Author    *struct {
		Login    string `json:"login"`
		TypeName string `json:"__typename"`
	} `json:"author"`
	Labels struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	} `json:"labels"`
	Comments struct {
		Total int `json:"totalCount"`
		Nodes []struct {
			URL       string     `json:"url"`
			Edited    *time.Time `json:"lastEditedAt"`
			Minimized bool       `json:"isMinimized"`
			Body      string     `json:"body"`
			CreatedAt time.Time  `json:"createdAt"`
			Author    *struct {
				Login    string `json:"login"`
				TypeName string `json:"__typename"`
			} `json:"author"`
		} `json:"nodes"`
	} `json:"comments"`
}

// decodeAliasedIssues reads the aliased response.
//
// A null alias — GitHub returning `"a3": null` for an issue that was deleted
// or transferred between the two probes — is SKIPPED here and shows up as a
// Candidates/Derived gap in [FetchResult], which degrades the repo verdict.
// It is not silently backfilled and not counted as present.
func decodeAliasedIssues(raw []byte, n int) ([]RawIssue, error) {
	var env struct {
		Data struct {
			Repository map[string]json.RawMessage `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
			Type    string `json:"type"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("GraphQL response is not the expected JSON: %w", err)
	}
	if len(env.Errors) > 0 {
		// Partial GraphQL responses are the classic silent-truncation
		// shape: data alongside errors. Refuse the whole chunk.
		var msgs []string
		for _, e := range env.Errors {
			msgs = append(msgs, e.Type+": "+e.Message)
		}
		return nil, fmt.Errorf("GraphQL returned %d error(s), so the chunk is not trustworthy: %s",
			len(env.Errors), strings.Join(msgs, "; "))
	}
	if env.Data.Repository == nil {
		return nil, fmt.Errorf("GraphQL returned no repository object")
	}

	var out []RawIssue
	for i := range n {
		msg, ok := env.Data.Repository[fmt.Sprintf("a%d", i)]
		if !ok || string(msg) == "null" {
			continue
		}
		var gi gqlIssue
		if err := json.Unmarshal(msg, &gi); err != nil {
			return nil, fmt.Errorf("alias a%d did not decode: %w", i, err)
		}
		ri := RawIssue{
			Number:    gi.Number,
			Title:     gi.Title,
			Body:      gi.Body,
			CreatedAt: gi.CreatedAt,
			UpdatedAt: gi.UpdatedAt,
			ClosedAt:  gi.ClosedAt,
			Closed:    strings.EqualFold(gi.State, "CLOSED"),
			URL:       gi.URL,
		}
		if gi.Author != nil {
			ri.Author = gi.Author.Login
			ri.AuthorBot = gi.Author.TypeName == "Bot"
		}
		for _, l := range gi.Labels.Nodes {
			ri.Labels = append(ri.Labels, l.Name)
		}
		ri.CommentCount = gi.Comments.Total
		for _, c := range gi.Comments.Nodes {
			rc := RawComment{Body: c.Body, CreatedAt: c.CreatedAt, Edited: c.Edited != nil, Minimized: c.Minimized, URL: c.URL}
			if c.Author != nil {
				rc.Login = c.Author.Login
				rc.AuthorBot = c.Author.TypeName == "Bot"
			}
			ri.Comments = append(ri.Comments, rc)
		}
		out = append(out, ri)
	}
	return out, nil
}
