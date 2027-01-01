package deskkit

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/medici-finance/assay/forgeread/adapters"
	glissues "github.com/medici-finance/assay/forgeread/adapters/gitlab"
)

// forge_gitlab.go — the GitLab implementation of Forge, seated on the OFFICIAL GitLab Go
// client (gitlab.com/gitlab-org/api/client-go, the successor to xanzy/go-gitlab and the
// client GitLab itself maintains and ships `glab` on top of) rather than a hand-rolled
// net/http stack or a shelled `glab` binary. The GitHub backend is seated the same way on
// go-gh (forge_github.go), so both forges are library-behind-one-interface and neither
// requires a vendor CLI on PATH.
//
// WHAT MAKES THIS FILE HARD is not the transport — it is the CONCEPT MAPPING. GitHub and
// GitLab agree on the shape of "a change with reviews and checks" and disagree on almost
// every detail underneath it. The stream spec (§6) fixes the mapping; the golden corpus in
// forge_gitlab_test.go pins it per operation so a plausible-but-wrong mapping fails a
// fixture rather than a pilot. The mappings that are NOT one-to-one, and what this backend
// does about each, are documented at their method — read those comments before changing a
// method, because several of them are fail-closed decisions, not conveniences:
//
//   - GetIssue: GitHub serves issues and PRs from ONE number sequence; GitLab keeps two.
//     A bare number is therefore AMBIGUOUS on GitLab, and this backend probes both and
//     REFUSES when both resolve (rather than silently picking one).
//   - ReviewsAtHead: a GitLab approval carries no per-approval SHA or timestamp, so
//     "at head" has to be established from other facts (approval-reset policy, diff-version
//     timestamps) and is left UNSET — never guessed — where it cannot be established.
//   - IssueReactions: the award-emoji payload carries no bot/human discriminator, and a
//     caller that admits only a human's reaction needs one. This backend resolves it from
//     the users API rather than defaulting to "User", which would silently let a bot's 👍
//     satisfy a check that on GitHub only a human can satisfy.
//   - PullRequest.ChangedFiles: GitLab reports a TRUNCATABLE count ("1000+"); a truncated
//     count is reported so the caller's reconciliation can never be satisfied.
//
// Auth: a personal/group/project access token over the `PRIVATE-TOKEN` header
// (gitlab.AccessTokenAuthSource). The token VALUE is injected — minting, rotation and file
// custody are the identity layer (spec §2/§5), deliberately outside this seam. An
// empty token is REFUSED rather than resolved from any ambient source, mirroring the GitHub
// backend's posture.

// GitLabAPIBase is the single home of the GitLab host literal this backend defaults to.
// It lives here rather than in forge.go (which holds the FROZEN interface and its shared
// types) so the interface file stays backend-agnostic; GitHubAPIBase predates that split.
//
// It is the INSTANCE root, not the API root: the client library appends `api/v4/` itself,
// and a self-managed EE instance is configured by pointing BaseURL at its own root (the
// profile's normal case — spec §1 targets self-managed EE as much as gitlab.com).
const GitLabAPIBase = "https://gitlab.com"

// GitLabForge implements Forge against GitLab REST v4. Same construction shape as
// GitHubForge: BaseURL defaults to GitLabAPIBase, Client defaults to the library's own
// transport, so a test points BaseURL at an httptest server and supplies its Client.
type GitLabForge struct {
	// Token is an already-minted access token (see the file header: this seam never mints).
	Token string
	// BaseURL is the GitLab instance root; empty means GitLabAPIBase.
	BaseURL string
	// Client, when non-nil, is the HTTP client the backend issues requests through.
	Client   *http.Client
	Observer RequestObserver

	// cl caches the client built from Token/BaseURL. Lazily constructed by client() so a
	// bare struct literal (the golden test's construction shape) still works.
	cl *gitlab.Client

	// onlyRepo, when non-empty, is the ONE owner/name this backend's credential was admitted
	// for. The shared read adapters' Access refuses any other repository (sharedread.go).
	onlyRepo string
	// emailLogin memoises GetCommit's email→username resolution (gitlabLoginForEmail) for the
	// life of this backend value, so a board sweep that reads many commits by the same few
	// authors pays the users lookup once per address. "" is cached too: an address that
	// resolved to no account stays UNKNOWN for the sweep rather than being re-asked.
	emailLogin map[string]string
	// typed keeps the same for typedAccount, which knows more kinds of address.
	typed map[string]Account
	// kinds keeps what gitlabTypeCache learned about an account id for the life of this value, so a
	// read of many items asks about each author once. Copies of this value share it.
	kinds *gitlabKinds
	// sleep, when non-nil, overrides the wait between the bounded CreateDraftChange retries
	// (issue #1415). It exists ONLY so a test can drive the retry path without real elapsed
	// time; production leaves it nil and gitlabSleep falls back to time.Sleep. It is not a
	// general retry knob — the ONE bounded retry in this backend reads it.
	sleep func(time.Duration)
}

// gitlabSleep waits d, using the injected sleep when a test set one and time.Sleep
// otherwise. See CreateDraftChange for the one caller.
func (g *GitLabForge) gitlabSleep(d time.Duration) {
	if g.sleep != nil {
		g.sleep(d)
		return
	}
	time.Sleep(d)
}

var _ Forge = (*GitLabForge)(nil)

func (g *GitLabForge) baseURL() string {
	if g.BaseURL != "" {
		return g.BaseURL
	}
	return GitLabAPIBase
}

// gitlabNoLimiter satisfies gitlab.RateLimiter without ever waiting. See client() for why
// the library's own adaptive limiter is displaced rather than left on: pacing belongs to the
// wrapper around a Forge call, not inside the implementation.
type gitlabNoLimiter struct{}

func (gitlabNoLimiter) Wait(_ context.Context) error { return nil }

// client returns the GitLab client for this forge, building it on first use.
//
// Three construction choices are load-bearing:
//
//  1. An empty Token is REFUSED here. The library would otherwise happily build a client
//     that sends an empty PRIVATE-TOKEN header and reads whatever the instance exposes
//     anonymously — a silent downgrade from "acts as the minted service account" to "acts
//     as nobody", which is exactly the unminted-identity hole the GitHub backend closes.
//  2. Retries are DISABLED (WithoutRetries). forge.go's contract puts budgets, rate
//     limiting and breakers OUTSIDE this interface — they wrap a Forge call, never live
//     inside an implementation. The library's default retryablehttp policy (5xx/429 with
//     exponential backoff) is precisely such a policy; leaving it on would put a second,
//     hidden retry budget inside the seam that the desk's own ratelimit.go cannot see or
//     account for. A transport failure is surfaced to the caller, which owns the retry.
//  3. The library's adaptive rate limiter is displaced by a no-op for the same reason: it
//     reconfigures itself from RateLimit-* response headers and then SLEEPS inside the
//     call. That is the wrapper's job.
func (g *GitLabForge) client() (*gitlab.Client, error) {
	if g.Token == "" {
		return nil, missingForgeToken("refusing to reach the GitLab forge without an explicitly minted token — " +
			"this backend never falls back to an anonymous or ambient identity")
	}
	if g.cl != nil {
		return g.cl, nil
	}
	opts := []gitlab.ClientOptionFunc{
		gitlab.WithBaseURL(g.baseURL()),
		gitlab.WithoutRetries(),
		gitlab.WithCustomLimiter(gitlabNoLimiter{}),
	}
	// The client is always constructed here (when the caller supplied none) so the counting
	// transport sees every round-trip: perf forgeCalls means the same on both backends.
	// countingClient copies, never mutates, the client it is handed; the no-redirect copy goes in
	// first so the counting copy keeps the refusal (SEC-1: a GitLab credential never follows a redirect).
	hc := countingClient(gitlabNoRedirectClient(g.Client))
	hc.Transport = observedTransport(hc.Transport, g.Observer, "provider", true)
	// Outermost: every body the client reads, error bodies included, is capped
	// (forgebodytransport.go).
	opts = append(opts, gitlab.WithHTTPClient(cappedForgeClient(hc)))
	cl, err := gitlab.NewClient(g.Token, opts...)
	if err != nil {
		return nil, Unverifiable("cannot build GitLab API client", err)
	}
	if g.kinds == nil {
		g.kinds = &gitlabKinds{}
	}
	g.cl = cl
	return cl, nil
}

// gitlabNoRedirectClient is the HTTP client every GitLab call in this backend goes through: a
// COPY of the injected client (or a fresh one when none is injected — production) that follows
// no redirect at all. The reason is the credential's shape (review finding SEC-1). GitLab
// authenticates with PRIVATE-TOKEN, a custom header, and net/http strips only Authorization and
// cookies when it follows a redirect to another host — every other header goes with it — so a
// followed redirect hands the role's token to whatever host the Location names. The trigger call
// carries its token in the request BODY, which a 307/308 re-sends. The GitLab API answers its
// own routes directly, run-log traces included, so no call here needs a redirect: a 3xx comes
// back as the response, the library reports it as an error, and mapErr makes it a could-not-check
// naming the status. The copy leaves the caller's client untouched.
// forge_redirect_test.go pins it over the wire; gitlabcredsites_test.go lists every site.
func gitlabNoRedirectClient(base *http.Client) *http.Client {
	// boundedCopy: a zero Timeout is no deadline, so every GitLab call is bounded like the GitHub
	// backend's (ForgeRequestTimeout) and a stalled forge cannot hold a desk write verb's audit lock.
	c := boundedCopy(base)
	c.Transport = gatewayTransport(c.Transport)
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}

// project renders a ForgeRepo as the URL-encoded project path GitLab addresses projects by
// ("owner/name" → "owner%2Fname"). Returned as a plain string because the library escapes
// it itself; this value is only used for diagnostics paths.
func (g *GitLabForge) projectPath(repo ForgeRepo) string {
	return url.PathEscape(repo.Slug())
}

// --- Error mapping (the three-state surface) ---

// gitlabStatusReason renders WHY a status is a could-not-check, in the three tiers the
// brief names. The distinction matters operationally: a 401 says re-mint, a 403 says the
// role or the instance TIER does not expose this endpoint (approval rules and external
// status checks are Premium/Ultimate features — spec §3), and a 404 says the token cannot
// SEE the object. None of the three is an empty result.
func gitlabStatusReason(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return "credential rejected (HTTP 401): the token is invalid, expired, or was rotated away"
	case http.StatusForbidden:
		return "permission or tier gate (HTTP 403): the token's role, or the instance's GitLab tier, " +
			"does not expose this endpoint"
	case http.StatusNotFound:
		return "not visible (HTTP 404): the object does not exist, or the token cannot see it"
	case http.StatusTooManyRequests:
		return "rate limited (HTTP 429) by the instance"
	default:
		return fmt.Sprintf("HTTP %d", status)
	}
}

// mapErr converts a library error into the forge's stable error shape.
//
// EVERY non-nil error becomes a could-not-check refusal (ExitUnverifiable) whose message
// carries the literal token `could-not-check`, wrapping a *ForgeAPIError so that status
// classification — and IsForgeNotFound, which both backends share — keeps working through
// errors.As. The rule this encodes is the brief's task 3 and clause C4: an instrument that
// could not look has not cleared anything, so a permission or tier failure must never reach
// a caller as an empty-but-nil-error result.
//
// gitlab.ErrNotFound is a SENTINEL — the library discards the response for 404s — so it is
// re-inflated to a 404 *ForgeAPIError here rather than falling into the statusless branch.
//
// GitLab's OWN error body is preserved (issue #1415). The library's CheckResponse already
// parses both response shapes GitLab uses — `{"message": …}` and `{"error": …}` — into
// ErrorResponse.Message, so a refusal that used to reach the caller as a bare "HTTP 400"
// now carries the forge's own words (a permission message, a validation message, a
// "source branch does not exist"). It is captured onto the *ForgeAPIError (so it survives
// errors.As for programmatic classification) and, through ForgeAPIError.Error(), into the
// rendered refusal string. It is control-stripped like every other forge-origin string
// this tree renders — that is sanitisation of a terminal-active channel, NOT redaction:
// this function adds and removes no redaction rule, and if a forge body could itself carry
// something the redaction layer must scrub, that remains that layer's job elsewhere. The
// 404 sentinel branch carries no body because the library discards the 404 response.
func (g *GitLabForge) mapErr(method, path string, err error) error {
	if err == nil {
		return nil
	}
	status := 0
	body := ""
	switch {
	case errors.Is(err, gitlab.ErrNotFound):
		status = http.StatusNotFound
	default:
		var er *gitlab.ErrorResponse
		if errors.As(err, &er) && er.Response != nil {
			status = er.Response.StatusCode
			body = StripControl(strings.TrimSpace(er.Message))
		}
	}
	if status == 0 {
		// No HTTP status ever came back (transport failure, marshal error, cancelled
		// context). Still a could-not-check, but with nothing to classify.
		return Unverifiable(fmt.Sprintf("could-not-check: %s %s did not complete: %v", method, path, err), err)
	}
	return Unverifiable(
		fmt.Sprintf("could-not-check: %s %s — %s", method, path, gitlabStatusReason(status)),
		&ForgeAPIError{Status: status, Method: method, Path: path, Body: body},
	)
}

// --- Value mapping helpers ---

// gitlabState normalises GitLab's lifecycle vocabulary to the interface's `open | closed`.
//
// GitLab's states are opened / closed / merged / locked. The interface carries only the two
// GitHub states, so `merged` collapses to `closed` (a merged MR is not open) and `locked`
// — a transient state during a merge — collapses to `open`. Callers that need the merged
// distinction read it from the forge-specific layer, not from this seam.
func gitlabState(s string) string {
	switch s {
	case "opened", "locked":
		return "open"
	case "closed", "merged":
		return "closed"
	default:
		return s
	}
}

// gitlabAccount maps a GitLab user to the interface's Account. Login is the USERNAME (the
// handle, GitLab's analog of a GitHub login) and ID is the permanent numeric id — both are
// required by trust.go, which pins on the id precisely so a recycled username cannot
// inherit an authority.
func gitlabAccount(id int64, username string) Account {
	return Account{Login: username, ID: id}
}

// gitlabTime renders a GitLab timestamp in the RFC3339 shape the interface's string
// timestamps carry (GitHub's submitted_at). A nil timestamp renders empty — absent, not
// epoch-zero, which would read as a real 1970 verdict.
func gitlabTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// gitlabNoteTime renders a note's timestamp as precisely as GitLab gave it. A note that was edited
// within the second it was posted in must not read as unedited, and whether it was edited is only
// told by created_at and updated_at being unequal.
func gitlabNoteTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// gitlabNoteStands: GitLab gave both times of the note, and they are the same, so it says what its
// author posted. A time that is missing is not known, never "unedited".
func gitlabNoteStands(n *gitlab.Note) bool {
	return n.CreatedAt != nil && n.UpdatedAt != nil && n.UpdatedAt.Equal(*n.CreatedAt)
}

// gitlabNote is a note with what the client library leaves out: Imported, so that its author and
// its text are the word of the import.
type gitlabNote struct {
	gitlab.Note
	Imported bool `json:"imported"`
}

// hidden: only members of the project can read it. `confidential` is the name that older instances
// give the same flag.
func (n *gitlabNote) hidden() bool {
	return n.Internal || n.Confidential //nolint:staticcheck // an older server sends only the old name
}

// gitlabNotes is one page of the notes of an issue or a merge request, in the order of their making.
func gitlabNotes(cl *gitlab.Client, repo ForgeRepo, of string, number, page int, sort string) (out []*gitlabNote, resp *gitlab.Response, err error) {
	req, err := cl.NewRequest(http.MethodGet, fmt.Sprintf("projects/%s/%s/%d/notes", gitlab.PathEscape(repo.Slug()), of, number),
		&gitlab.ListMergeRequestNotesOptions{ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)},
			OrderBy: gitlab.Ptr("created_at"), Sort: gitlab.Ptr(sort)}, nil)
	if err != nil {
		return nil, nil, err
	}
	resp, err = cl.Do(req, &out)
	return out, resp, err
}

// gitlabMergeableState maps GitLab's `detailed_merge_status` to the three-value
// PullRequest.Mergeable vocabulary.
//
// GitLab reports a DOZEN detailed statuses where GitHub reports a tri-state, and the mapping
// is deliberately narrow in both directions:
//
//   - only `mergeable` maps to MERGEABLE. Everything the forge has not positively cleared
//     stays out of that bucket.
//   - only the two statuses that describe the CHANGE ITSELF being un-mergeable —
//     `broken_status` (the source cannot be merged into the target) and `conflict` — map to
//     CONFLICTING, because CONFLICTING is what the consuming gate treats as a decided
//     refusal rather than a retry.
//   - EVERYTHING ELSE maps to UNKNOWN. That includes `checking`/`unchecked` (not computed
//     yet), the policy holds (`not_approved`, `blocked_status`, `discussions_not_resolved`,
//     `draft_status`, `ci_still_running`, …) and any status this table has never seen.
//
// The last clause is the load-bearing one. A GitLab release that adds a new detailed status
// must not fall into MERGEABLE by default, and it must not fall into CONFLICTING either — a
// policy hold is not a conflict, and reporting it as one would tell a caller the change needs
// rebasing when it needs an approval. UNKNOWN is the honest answer for a status this tree has
// not been taught, and the consuming gate reads UNKNOWN as could-not-check.
//
// `draft_status` is DELIBERATELY NOT an exception here, though an interim fix (#1099) briefly
// made it one. #1099's own commit message named exactly why that was interim: deskflip's
// `mergeable` condition, evaluated while the change is still a draft, could never pass for the
// completely ordinary starting state of every change this desk opens — and a blanket mapping
// change was the fastest way to stop that. But a blanket MERGEABLE for `draft_status` reaches
// every OTHER caller of GetPullRequest too, not only the one condition the leniency is sound
// for, and it grants that leniency unconditionally rather than only once the reviewer-approved
// condition has actually confirmed the merge-hold. The forge-gitlab merge-hold brief (tracked
// at assay#1096, which #1099's own message named as the real fix) supersedes it: the mapping
// stays exactly what it was before #1099, and the ONE condition the leniency belongs to
// (deskflip's `mergeable`) reads the raw status straight off PullRequest.GitLabMergeStatus and
// treats `draft_status` and `discussions_not_resolved` as non-blocking THERE — see that
// field's doc comment. Reverting the blanket case here is not a regression of #1099: it moves
// the fix to the one place it is sound, the same day it landed.
//
// An EMPTY detailed_merge_status (an older instance that does not send the field) is UNKNOWN
// for the same reason: absence is not a clearance.
func gitlabMergeableState(detailed string) string {
	switch strings.ToLower(strings.TrimSpace(detailed)) {
	case "mergeable":
		return Mergeable
	case "broken_status", "conflict":
		return MergeableConflicting
	default:
		return MergeableUnknown
	}
}

// gitlabChangedFileCount maps GitLab's `changes_count` to the interface's exact
// ChangedFiles int, FAILING CLOSED on truncation.
//
// GitHub reports an exact `changed_files`; GitLab reports a STRING that is either an exact
// decimal ("3") or a truncated lower bound ("1000+"). PullRequest.ChangedFiles exists so a
// caller can reconcile it against len(ListChangedFiles) and refuse to trust a short walk
// (forge.go: "the reconciliation partner for ListChangedFiles"). Reporting 1000 for "1000+"
// would let a walk that ALSO truncated at 1000 reconcile clean — a false pass on exactly
// the risk-path gate the count protects. Reporting 1001 instead makes the reconciliation
// unsatisfiable, so a truncated change set can only ever fail closed.
//
// An unparseable value yields 0 and ok=false, which the caller surfaces as could-not-check.
func gitlabChangedFileCount(changesCount string) (int, bool) {
	s := strings.TrimSpace(changesCount)
	if s == "" {
		return 0, false
	}
	if truncated := strings.HasSuffix(s, "+"); truncated {
		n, err := strconv.Atoi(strings.TrimSuffix(s, "+"))
		if err != nil {
			return 0, false
		}
		return n + 1, true
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

// gitlabDraftPrefix is the title prefix GitLab uses to mark a merge request as a draft. It
// is the ONLY draft mechanism GitLab has — there is no boolean to set — so opening a draft
// change means prefixing the title, and flipping ready means removing the prefix.
const gitlabDraftPrefix = "Draft: "

// gitlabDraftPrefixes are every prefix GitLab itself recognises as marking a draft,
// including the legacy `WIP:` spelling still honoured on older EE instances. Matching is
// case-insensitive because GitLab's own matcher is.
var gitlabDraftPrefixes = []string{"draft:", "wip:"}

// gitlabStripDraftPrefix removes a leading draft marker from an MR title, reporting whether
// one was present. Only ONE marker is stripped: a title that genuinely begins "Draft: Draft:
// …" is the author's, and silently eating both would rewrite their text.
func gitlabStripDraftPrefix(title string) (string, bool) {
	lower := strings.ToLower(title)
	for _, p := range gitlabDraftPrefixes {
		if strings.HasPrefix(lower, p) {
			return strings.TrimSpace(title[len(p):]), true
		}
	}
	return title, false
}

// --- Opaque change ids ---

// gitlabNodeIDScheme is the prefix of the opaque id this backend mints for a change.
//
// forge.go's PullRequest.NodeID is "the opaque id the flip-draft mutation needs" — opaque
// being the operative word: on GitHub it is a GraphQL global id, and on GitLab there is no
// such thing at all. MarkReadyForReview takes ONLY that id (the interface is frozen, so the
// signature cannot grow a repo argument), and clearing a `Draft:` prefix needs the project
// AND the MR iid. This backend therefore mints its own opaque id carrying both, in the
// shape `gitlab:<owner>/<name>!<iid>` — GitLab's own `!` MR-reference notation, so the id
// is legible in a log line rather than an unreadable blob.
const gitlabNodeIDScheme = "gitlab:"

func gitlabNodeID(repo ForgeRepo, iid int) string {
	return fmt.Sprintf("%s%s!%d", gitlabNodeIDScheme, repo.Slug(), iid)
}

// parseGitLabNodeID reverses gitlabNodeID. It REFUSES anything it did not mint rather than
// guessing: a GitHub node id handed to the GitLab backend is a wiring bug, and acting on a
// half-parsed id would target the wrong project.
func parseGitLabNodeID(nodeID string) (ForgeRepo, int, error) {
	fail := func() (ForgeRepo, int, error) {
		return ForgeRepo{}, 0, Refused(fmt.Sprintf(
			"not a GitLab change id: %q (expected %s<owner>/<name>!<iid>, as minted by the GitLab forge backend)",
			StripControl(nodeID), gitlabNodeIDScheme))
	}
	rest, ok := strings.CutPrefix(nodeID, gitlabNodeIDScheme)
	if !ok {
		return fail()
	}
	slug, iidStr, ok := strings.Cut(rest, "!")
	if !ok {
		return fail()
	}
	owner, name, ok := strings.Cut(slug, "/")
	if !ok || owner == "" || name == "" {
		return fail()
	}
	iid, err := strconv.Atoi(iidStr)
	if err != nil || iid <= 0 {
		return fail()
	}
	return ForgeRepo{Owner: owner, Name: name}, iid, nil
}

// --- Pagination ---

// The per-page and page-cap constants mirror the GitHub backend's (forge_github.go): GitLab
// caps per_page at 100 too, and the same walk-to-exhaustion-then-reconcile discipline
// applies. GitLab signals continuation with the `X-Next-Page` HEADER rather than Link
// relations (brief fact 4); the client library parses it into Response.NextPage, and a walk
// stops when it comes back 0 — which is authoritative, unlike inferring the end from a
// short page.
const (
	gitlabPerPage     = 100
	gitlabMaxFilePage = 40 // 4000 entries, matching forgeMaxFilePages
	gitlabMaxCIPage   = 25 // 2500 entries, matching forgeMaxCIPages
	// gitlabMaxNotePage is 25 pages of gitlabPerPage = 100, so 2500 entries: the same 25-page
	// ceiling as gitlabMaxChangesPage and gitlabMaxIssuePage below and gitlabMaxCIPage above (not
	// every GitLab walk uses 25; gitlabMaxFilePage and gitlabMaxHardeningPage differ). It is a
	// convention, not a figure derived from GitLab, which sets no limit on the
	// length of a note thread. It also bounds both GitLab IssueStateEvents reads (the issue's
	// resource_state_events and its closed_by merge requests); reaching it with a next page still
	// advertised makes that read Complete=false, never a short list presented as the whole.
	gitlabMaxNotePage = 25
	// gitlabMaxChangesPage bounds the MR pagination independently of OpenChangesCeiling, so a
	// forge that keeps returning a NextPage cannot spin the loop unbounded.
	gitlabMaxChangesPage = 25
	// gitlabMaxIssuePage bounds the bulk open-ISSUE walk (2500 issues) so a forge that keeps
	// returning a NextPage cannot spin the loop unbounded. Unlike the open-change read there is
	// no companion CAP: IssueSummary carries no truncation field and its consumer reads absence
	// as "closed", so reaching this ceiling is a REFUSAL rather than a truncated set — see
	// ListOpenIssues.
	gitlabMaxIssuePage = 25
)

// GitLabPipelineContext is the status-context name the head PIPELINE is published under, and
// the name RequiredStatusChecks returns when the project gates the merge on it.
//
// It is ONE constant on purpose. GitLab's pipeline gate
// (`only_allow_merge_if_pipeline_succeeds`) names no per-check context, so the neutral rollup
// needs a name for it; the gate's required set and the rollup entry both spell it from here,
// which is what makes a required verdict one the rollup can actually satisfy. It is GitLab's
// own noun for the object it maps — no GitHub-shaped status check is minted, and no name is
// expected that this backend does not itself serve (issue #1125).
const GitLabPipelineContext = "pipeline"

// GitLabRollupUnmapped is the Typename this backend stamps on the synthetic RollupNode it
// attaches to an open change whose head has NO pipeline to read.
//
// Where GitLab ran a pipeline for the change's head SHA, ListOpenChanges maps it for real —
// one status context named GitLabPipelineContext carrying the pipeline's state, through the
// same gitlabPipelineStatusAt mapping ChecksAtHead uses, so the board and the flip gate read
// one pipeline one way. Where it did NOT (no pipeline at that head, or the pipeline read did
// not answer), the change carries instead ONE rollup entry that decodes to NEITHER shape —
// Status and State both empty — so cmd/deskboard's ciState reducer counts it as an
// UNINTERPRETABLE entry (ciUnknown). That is deliberate and fail-closed: an absent pipeline is
// could-not-check, never a pass, and leaving the rollup EMPTY instead would read as vacuously
// green on a CI-less repo and could FLIP a draft on it. An uninterpretable rollup blocks the
// CI-green verdict, and therefore MERGE-NOW and FLIP. The Typename is descriptive so a log or
// a golden fixture names the gap.
const GitLabRollupUnmapped = "GitLabRollupUnmapped"

// gitlabTotal reads the forge's OWN asserted total for a listing.
//
// GitLab sends X-Total (parsed into Response.TotalItems) for most offset-paginated
// endpoints but OMITS it on very large or unindexed sets. When it is absent the honest
// answer is the walked length: inventing a larger number would fabricate a failure, and
// there is no third field to report "unknown" through. The walk itself is bounded by
// NextPage, which is present either way, so an omitted total does not hide a short read.
func gitlabTotal(resp *gitlab.Response, walked int) int {
	if resp != nil && resp.TotalItems > 0 {
		return int(resp.TotalItems)
	}
	return walked
}

// --- Reads ---

// GetPullRequest reads a merge request. GitLab addresses an MR within a project by its
// per-project IID (the number a human sees, `!7`), which is what every desk tool means by a
// change number — not the instance-global `id`, which is never shown and never used here.
func (g *GitLabForge) GetPullRequest(repo ForgeRepo, number int) (*PullRequest, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d", g.projectPath(repo), number)
	mr, _, err := cl.MergeRequests.GetMergeRequest(repo.Slug(), int64(number), nil)
	if err != nil {
		return nil, g.mapErr(http.MethodGet, path, err)
	}
	changed, ok := gitlabChangedFileCount(mr.ChangesCount)
	if !ok {
		// Not fatal to the whole read — but the count is the reconciliation partner for
		// ListChangedFiles, so an unreadable one must not silently become 0 (which would
		// reconcile clean against ANY walk). Refuse instead.
		return nil, Unverifiable(fmt.Sprintf(
			"could-not-check: %s %s — changes_count %q is neither an exact count nor a truncated one, "+
				"so the changed-file reconciliation cannot be performed",
			http.MethodGet, path, StripControl(mr.ChangesCount)), nil)
	}
	out := &PullRequest{
		Number:            int(mr.IID),
		State:             gitlabState(mr.State),
		Draft:             mr.Draft,
		NodeID:            gitlabNodeID(repo, int(mr.IID)),
		Title:             mr.Title,
		Body:              mr.Description,
		ChangedFiles:      changed,
		HeadSHA:           mr.SHA,
		BaseSHA:           mr.DiffRefs.BaseSha,
		Mergeable:         gitlabMergeableState(mr.DetailedMergeStatus),
		GitLabMergeStatus: mr.DetailedMergeStatus,
		Labels:            append([]string(nil), mr.Labels...),
		URL:               mr.WebURL,
		HeadRef:           mr.SourceBranch,
		BaseRef:           mr.TargetBranch,
	}
	// CrossRepo from GitLab's own source/target project ids: a fork MR's source project is not
	// its target. A zero id on either side is could-not-check (EMPTY), never "same".
	if mr.SourceProjectID != 0 && mr.TargetProjectID != 0 {
		out.CrossRepo = CrossRepoSame
		if mr.SourceProjectID != mr.TargetProjectID {
			out.CrossRepo = CrossRepoFork
		}
	}
	if mr.Author != nil {
		out.Author = newGitlabTypeCache(g, cl).resolve(gitlabAccount(mr.Author.ID, mr.Author.Username))
	}
	if mr.UpdatedAt != nil {
		out.UpdatedAt = mr.UpdatedAt.UTC().Format(time.RFC3339)
	}
	// MergedAt is set ONLY on a merged MR (GitLab reports merged_at null otherwise), so it
	// carries the merged-vs-closed distinction 1:1 with GitHub's field: a non-nil value is
	// "merged", a nil value on a State=="closed" MR is "closed-unmerged". Merged mirrors
	// GitHub's flag from GitLab's own "merged" state, so the merged read does not depend on the
	// timestamp being populated.
	out.MergedAt, out.CreatedAt = gitlabTime(mr.MergedAt), gitlabTime(mr.CreatedAt)
	out.Merged = strings.EqualFold(mr.State, "merged")
	out.MergeCommitSHA = gitlabMergeCommitSHA(mr.State, mr.MergeCommitSHA, mr.SquashCommitSHA)
	if out.Merged && mr.MergeUser != nil {
		by := gitlabAccount(mr.MergeUser.ID, mr.MergeUser.Username)
		out.MergedBy = &by
	}
	return out, nil
}

// gitlabMergeCommitSHA is PullRequest.MergeCommitSHA on GitLab (forge-neutral brief 33 Task 2.1):
// set ONLY for state == merged — merge_commit_sha, else squash_commit_sha when the merge
// request was squashed — and EMPTY otherwise (a fast-forward merge reports neither; an MR not
// yet merged has no merge commit). Empty is could-not-check.
func gitlabMergeCommitSHA(state, mergeSHA, squashSHA string) string {
	if !strings.EqualFold(state, "merged") {
		return ""
	}
	if mergeSHA != "" {
		return mergeSHA
	}
	return squashSHA
}

// GetIssue resolves what a bare number IS, and refuses when GitLab cannot say.
//
// This is the mapping with no GitHub analog. GitHub serves issues and pull requests from a
// SINGLE per-repo number sequence, so `GET /issues/{n}` always resolves and its
// `pull_request` sub-object is a reliable discriminator. GitLab keeps issues and merge
// requests in SEPARATE per-project IID sequences, so `#7` and `!7` routinely both exist and
// are different objects. A backend that probed only the issues endpoint would answer
// IsPullRequest:false for every number — quietly correct on the happy path and wrong
// exactly when a desk tool asks "is this number a change?" about a number that is both.
//
// So both are probed, and:
//   - exactly one resolves  → that is the answer;
//   - neither resolves      → the 404 is returned (IsForgeNotFound licenses the caller's
//     own re-resolution, as on GitHub);
//   - BOTH resolve          → REFUSED. There is no correct answer to give, and picking one
//     would route a comment or a verdict at the wrong object. The
//     caller must use a typed operation instead.
//
// A non-404 error from either probe (401/403) is returned as-is: a tier or credential
// failure must not be read as "this kind does not exist".
func (g *GitLabForge) GetIssue(repo ForgeRepo, number int) (*Issue, error) {
	iss, err := g.getIssue(repo, number)
	if err != nil {
		return nil, err
	}
	return g.withAccountTypes(iss)
}

func (g *GitLabForge) self() (Account, error) {
	cl, err := g.client()
	if err != nil {
		return Account{}, err
	}
	u, _, err := cl.Users.CurrentUser()
	if err != nil {
		return Account{}, g.mapErr(http.MethodGet, "/user", err)
	}
	if u == nil || u.Username == "" {
		return Account{}, Unverifiable("the forge named no account for this token", nil)
	}
	a := Account{Login: u.Username, ID: u.ID, Type: "User", Email: u.Email}
	if u.Bot {
		a.Type = "Bot"
	}
	return a, nil
}

// GitLabDeveloper is the least role in a project that may push a branch and open a merge request.
const GitLabDeveloper = int(gitlab.DeveloperPermissions)

// selfLevel is the role of this token's own account in repo, whether it has it there or through a
// group; 0 when it is no member.
func (g *GitLabForge) selfLevel(repo ForgeRepo) (int, error) {
	me, err := g.self()
	if err != nil {
		return 0, err
	}
	cl, err := g.client()
	if err != nil {
		return 0, err
	}
	m, resp, err := cl.ProjectMembers.GetInheritedProjectMember(repo.Slug(), me.ID)
	if resp != nil && resp.StatusCode == http.StatusNotFound {
		return 0, nil
	}
	if err != nil {
		return 0, g.mapErr(http.MethodGet, "the members of "+repo.Slug(), err)
	}
	return int(m.AccessLevel), nil
}

// withAccountTypes resolves the author's and the closer's Type on a GetIssue/GetIssueTyped
// result (forge-neutral brief 33 Task 2.6) from the users API, once per distinct account id. An
// account the users API cannot resolve keeps Type EMPTY — could-not-check, never "User".
func (g *GitLabForge) withAccountTypes(iss *Issue) (*Issue, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	types := newGitlabTypeCache(g, cl)
	iss.Author = types.resolve(iss.Author)
	iss.ClosedBy = types.resolve(iss.ClosedBy)
	return iss, nil
}

// getIssue is GetIssue without the account-type lookups: the kind-and-state read PostComment
// routes on, which reads no author type and so issues no users-API request.
func (g *GitLabForge) getIssue(repo ForgeRepo, number int) (*Issue, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	issuePath := fmt.Sprintf("/projects/%s/issues/%d", g.projectPath(repo), number)
	mrPath := fmt.Sprintf("/projects/%s/merge_requests/%d", g.projectPath(repo), number)

	iss, _, issErr := cl.Issues.GetIssue(repo.Slug(), int64(number))
	if issErr != nil {
		if mapped := g.mapErr(http.MethodGet, issuePath, issErr); !IsForgeNotFound(mapped) {
			return nil, mapped
		}
		iss = nil
	}
	mr, _, mrErr := cl.MergeRequests.GetMergeRequest(repo.Slug(), int64(number), nil)
	if mrErr != nil {
		if mapped := g.mapErr(http.MethodGet, mrPath, mrErr); !IsForgeNotFound(mapped) {
			return nil, mapped
		}
		mr = nil
	}

	switch {
	case iss != nil && mr != nil:
		return nil, Unverifiable(fmt.Sprintf(
			"could-not-check: %s carries BOTH issue #%d and merge request !%d — GitLab numbers issues and "+
				"merge requests in separate sequences, so a bare number cannot be resolved to one kind; "+
				"use the typed operation for the kind you mean",
			repo.Slug(), number, number), nil)
	case iss != nil:
		return gitlabIssueAsIssue(iss), nil
	case mr != nil:
		return gitlabMRAsIssue(mr), nil
	default:
		// Neither kind exists (or is visible). Surface the issue-side 404 so
		// IsForgeNotFound holds.
		return nil, g.mapErr(http.MethodGet, issuePath, issErr)
	}
}

// gitlabIssueAsIssue maps a GitLab issue onto the forge-neutral Issue (IsPullRequest false).
func gitlabIssueAsIssue(iss *gitlab.Issue) *Issue {
	out := &Issue{Number: int(iss.IID), Title: iss.Title, State: gitlabState(iss.State), IsPullRequest: false,
		URL: iss.WebURL, Body: iss.Description, Labels: append([]string(nil), iss.Labels...),
		CreatedAt: gitlabTime(iss.CreatedAt), UpdatedAt: gitlabTime(iss.UpdatedAt), Confidential: iss.Confidential}
	if iss.Author != nil {
		out.Author = gitlabAccount(iss.Author.ID, iss.Author.Username)
	}
	// closed_by survives a reopen; a closer on an issue that is not closed no longer stands
	// (forge-neutral brief 33 Task 2.7). A null closer on a closed issue stays zero — could-not-check.
	if iss.State == "closed" && iss.ClosedBy != nil {
		out.ClosedBy = gitlabAccount(iss.ClosedBy.ID, iss.ClosedBy.Username)
	}
	return out
}

// gitlabMRAsIssue maps a GitLab merge request onto the forge-neutral Issue (IsPullRequest true).
func gitlabMRAsIssue(mr *gitlab.MergeRequest) *Issue {
	out := &Issue{Number: int(mr.IID), Title: mr.Title, State: gitlabState(mr.State), IsPullRequest: true,
		URL: mr.WebURL, Body: mr.Description, Labels: append([]string(nil), mr.Labels...),
		CreatedAt: gitlabTime(mr.CreatedAt)}
	if mr.Author != nil {
		out.Author = gitlabAccount(mr.Author.ID, mr.Author.Username)
	}
	return out
}

// GetIssueTyped is the typed read GetIssue's both-kinds refusal points at. The caller has
// STATED the kind, so exactly ONE endpoint is probed — the issue for TargetIssue, the
// merge request for TargetChange — and the other kind's existence at the same number is
// irrelevant: `#4` and `!4` both existing is the ordinary GitLab case, not an ambiguity,
// once the caller has said which it means. A 404 from the one probe is returned as-is
// (IsForgeNotFound holds); any other error is returned as-is for the same reason GetIssue
// does. An unknown kind is refused rather than defaulted.
func (g *GitLabForge) GetIssueTyped(repo ForgeRepo, number int, kind TargetKind) (*Issue, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	switch kind {
	case TargetIssue:
		path := fmt.Sprintf("/projects/%s/issues/%d", g.projectPath(repo), number)
		iss, _, ierr := cl.Issues.GetIssue(repo.Slug(), int64(number))
		if ierr != nil {
			return nil, g.mapErr(http.MethodGet, path, ierr)
		}
		return g.withAccountTypes(gitlabIssueAsIssue(iss))
	case TargetChange:
		path := fmt.Sprintf("/projects/%s/merge_requests/%d", g.projectPath(repo), number)
		mr, _, merr := cl.MergeRequests.GetMergeRequest(repo.Slug(), int64(number), nil)
		if merr != nil {
			return nil, g.mapErr(http.MethodGet, path, merr)
		}
		return g.withAccountTypes(gitlabMRAsIssue(mr))
	}
	return nil, Refused(fmt.Sprintf("refused: GetIssueTyped: unknown target kind %q for %s#%d", string(kind), repo.Slug(), number))
}

// OpenChangeForBranch resolves the single OPEN merge request whose SOURCE branch is `branch`
// (`GET /projects/:id/merge_requests?source_branch=…&state=opened`). A fork's branch may have the
// same name; as on GitHub, only a branch of the project itself counts. NONE open → (nil, nil).
// MORE THAN ONE → a could-not-check REFUSAL: GitLab, like GitHub, permits more than one open MR
// on a source branch, and a silent first-match would route deskpr's follow-up at whichever the
// list returned first. The list form carries no `changes_count`, so the returned change's
// mergeable verdict is read from the same detailed_merge_status the list does surface — a caller
// needing the reconciliation count follows up with GetPullRequest.
func (g *GitLabForge) OpenChangeForBranch(repo ForgeRepo, branch string) (*PullRequest, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return nil, Unverifiable("OpenChangeForBranch needs a non-empty source branch for "+repo.Slug(), nil)
	}
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	state := "opened"
	path := fmt.Sprintf("/projects/%s/merge_requests?source_branch=%s&state=opened",
		g.projectPath(repo), url.QueryEscape(branch))
	mrs, resp, lerr := cl.MergeRequests.ListProjectMergeRequests(repo.Slug(),
		&gitlab.ListProjectMergeRequestsOptions{
			State:        &state,
			SourceBranch: gitlab.Ptr(branch),
			ListOptions:  gitlab.ListOptions{PerPage: gitlabPerPage, Page: 1},
		})
	if lerr != nil {
		return nil, g.mapErr(http.MethodGet, path, lerr)
	}
	if err := onlyPage(resp, len(mrs), gitlabPerPage); err != nil {
		return nil, err
	}
	open := make([]*gitlab.BasicMergeRequest, 0, len(mrs))
	for _, mr := range mrs {
		if mr != nil && mr.SourceProjectID == mr.TargetProjectID {
			open = append(open, mr)
		}
	}
	switch len(open) {
	case 0:
		return nil, nil
	case 1:
		mr := open[0]
		out := &PullRequest{
			Number:    int(mr.IID),
			State:     gitlabState(mr.State),
			Draft:     mr.Draft,
			NodeID:    gitlabNodeID(repo, int(mr.IID)),
			Title:     mr.Title,
			Body:      mr.Description,
			HeadSHA:   mr.SHA,
			Mergeable: gitlabMergeableState(mr.DetailedMergeStatus),
			Labels:    append([]string(nil), mr.Labels...),
			URL:       mr.WebURL,
			HeadRef:   mr.SourceBranch,
			BaseRef:   mr.TargetBranch,
		}
		if mr.Author != nil {
			out.Author = gitlabAccount(mr.Author.ID, mr.Author.Username)
		}
		return out, nil
	default:
		return nil, Unverifiable(fmt.Sprintf(
			"could-not-check: %d open merge requests share source branch %q in %s — refusing to guess which "+
				"one is meant; a single open change per source branch is the assumption this read is allowed to "+
				"make, and it does not hold here", len(open), branch, repo.Slug()), nil)
	}
}

// SearchIssues runs a repo-scoped free-text search over the project's ISSUES
// (`GET /projects/:id/issues?search=…`). GitLab keeps issues and merge requests in separate
// sequences, so a project issue search returns issues only — the "never changes" property holds
// by the endpoint's own shape, without a filter. The dedupe scores title similarity locally, so
// the search is a coarse pre-filter; the state/labels/URL are carried for the candidate report.
func (g *GitLabForge) SearchIssues(repo ForgeRepo, in SearchIssuesInput) ([]IssueSearchResult, error) {
	if in.FilingKey != "" {
		return g.searchFilingKey(repo, in)
	}
	if in.DecisionGateMarkers {
		if err := validateDecisionSearch(in); err != nil {
			return nil, err
		}
		return g.searchDecisionMarkers(repo, in)
	}
	if in.DecisionGateBrief != "" || in.DecisionGateLegacy {
		return nil, Refused("decision-marker brief or legacy key requires marker discovery mode")
	}
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/projects/%s/issues?search=%s", g.projectPath(repo), url.QueryEscape(in.Query))
	opts := &gitlab.ListProjectIssuesOptions{
		Search:      gitlab.Ptr(in.Query),
		ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage, Page: 1},
	}
	if in.OpenOnly {
		opts.State = gitlab.Ptr("opened")
		path += "&state=opened"
	}
	issues, _, serr := cl.Issues.ListProjectIssues(repo.Slug(), opts)
	if serr != nil {
		return nil, g.mapErr(http.MethodGet, path, serr)
	}
	out := make([]IssueSearchResult, 0, len(issues))
	for _, iss := range issues {
		if iss == nil {
			continue
		}
		out = append(out, IssueSearchResult{
			Number: int(iss.IID),
			Title:  iss.Title,
			State:  gitlabState(iss.State),
			Labels: append([]string(nil), iss.Labels...),
			URL:    iss.WebURL,
		})
	}
	return out, nil
}

// ListLabels reads the project's label NAMES (`GET /projects/:id/labels`, paginated). Read-only,
// never a create — the deliberate opposite of ApplyLabels's ensure step (see the interface doc).
func (g *GitLabForge) ListLabels(repo ForgeRepo) ([]string, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/projects/%s/labels", g.projectPath(repo))
	var all []string
	var read listRead
	for page := 1; page <= gitlabMaxFilePage; page++ {
		chunk, resp, lerr := cl.Labels.ListLabels(repo.Slug(), &gitlab.ListLabelsOptions{
			ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)},
		})
		if lerr != nil {
			return nil, g.mapErr(http.MethodGet, path, lerr)
		}
		for _, l := range chunk {
			if l != nil {
				all = append(all, l.Name)
			}
		}
		if last, err := read.ends(resp, len(chunk), gitlabPerPage); err != nil {
			return nil, err
		} else if last {
			break
		}
	}
	if err := cut(read.whole); err != nil {
		return nil, err
	}
	return all, nil
}

// ListOpenChanges reads a GitLab project's OPEN merge requests as board changes in a
// DEGRADED shape. Every field the board's review-dispatch trigger classifies on is served
// for real — number, title (draft prefix stripped), body, draft, author, labels, head/base
// refs and creation time — so the board's NEEDS-REVIEW / RE-REVIEW signal, which reads review
// state and head SHA (not CI or merge state), works on a GitLab adopter. The two fields
// GitLab's model does not map 1:1 to GitHub's are marked could-not-check PER CHANGE rather
// than guessed:
//
//   - MergeStateStatus is left EMPTY. GitHub's mergeStateStatus is a single enum (CLEAN,
//     BEHIND, BLOCKED, DIRTY, UNKNOWN, …) the board reads MERGE-NOW off; GitLab's
//     detailed_merge_status is a different, dozen-value vocabulary with no 1:1 mapping onto
//     that enum. An empty value is the board's OWN could-not-check (mergeVerdictUnknown), so
//     it withholds MERGE-NOW rather than acting on a guessed merge state.
//   - The CI rollup is the change's HEAD PIPELINE, read by SHA and mapped through the same
//     gitlabPipelineStatusAt the per-change ChecksAtHead uses — one pipeline, one mapping, so
//     the board and deskflip's checks-green gate cannot read one MR's CI two ways (#1125).
//     Where no pipeline ran at that head, or the pipeline read did not answer, the change
//     carries a single could-not-check entry instead (GitLabRollupUnmapped, see its doc): the
//     board reads it as an uninterpretable rollup (ciUnknown), which blocks CI-green and
//     therefore MERGE-NOW and FLIP. The mapping costs ONE bounded extra read per open change;
//     the alternative measured in the field was a permanently CI-UNKNOWN row on every GitLab
//     MR, green pipeline or not.
//
// This restores the review loop on GitLab while keeping the no-approximation rule the earlier
// refusal protected: nothing is guessed, the two unmappable fields are named unreadable, and
// the FULL rollup+mergeStateStatus mapping remains deferred to the forge-gitlab board-read
// brief. LastEditedAt is left EMPTY for the same reason — GitLab exposes no title/body-edit
// timestamp (updated_at moves on comments, labels and CI too, so approximating with it would
// fire the board's non-commit re-review on every unrelated bump); the board reads an empty
// value as "never edited", the fail-closed direction.
func (g *GitLabForge) ListOpenChanges(repo ForgeRepo) (*OpenChanges, error) {
	rows, capped, err := g.listOpenMergeRequests(repo)
	if err != nil {
		return nil, err
	}
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	changes := make([]OpenChange, 0, len(rows))
	for _, mr := range rows {
		changes = append(changes, gitlabOpenChange(mr, g.headPipelineAt(cl, repo, mr.SHA)))
	}
	return &OpenChanges{
		Changes: changes, Cap: OpenChangesCeiling, TruncatedAtCap: capped,
	}, nil
}

// openChangeNumbers lists the same population without querying CI status for each head.
func (g *GitLabForge) openChangeNumbers(repo ForgeRepo) ([]int, bool, error) {
	rows, capped, err := g.listOpenMergeRequests(repo)
	if err != nil {
		return nil, false, err
	}
	numbers := make([]int, 0, len(rows))
	for _, mr := range rows {
		numbers = append(numbers, int(mr.IID))
	}
	return numbers, capped, nil
}

// openChangeRows maps the same population through gitlabOpenChange with no head pipeline, so
// it issues no CI read per change; each row's Rollup is the could-not-check entry.
func (g *GitLabForge) openChangeRows(repo ForgeRepo) (*OpenChanges, error) {
	rows, capped, err := g.listOpenMergeRequests(repo)
	if err != nil {
		return nil, err
	}
	changes := make([]OpenChange, 0, len(rows))
	for _, mr := range rows {
		changes = append(changes, gitlabOpenChange(mr, nil))
	}
	return &OpenChanges{Changes: changes, Cap: OpenChangesCeiling, TruncatedAtCap: capped}, nil
}

// errListMoved is the answer of a page-numbered walk whose list grew shorter while it was read:
// what followed moved up by one, and an entry that slipped onto a page already read was not seen.
var errListMoved = errors.New("the list grew shorter while its pages were read")

// listOpenMergeRequests walks the open merge requests, newest first, to the end of the list or to
// OpenChangesCeiling. GitLab numbers its pages, so a merge request that closes during the walk
// moves the rest up and one of them past the walk: a missing row would then read as closed. Such a
// walk is made once more, and a second one is could-not-check.
func (g *GitLabForge) listOpenMergeRequests(repo ForgeRepo) ([]*gitlab.BasicMergeRequest, bool, error) {
	rows, capped, err := g.walkOpenMergeRequests(repo)
	if errors.Is(err, errListMoved) {
		rows, capped, err = g.walkOpenMergeRequests(repo)
	}
	if errors.Is(err, errListMoved) {
		return nil, false, Unverifiable("could-not-check: the open merge requests of "+repo.Slug()+" kept changing while they were read", err)
	}
	return rows, capped, err
}

func (g *GitLabForge) walkOpenMergeRequests(repo ForgeRepo) ([]*gitlab.BasicMergeRequest, bool, error) {
	cl, err := g.client()
	if err != nil {
		return nil, false, err
	}
	listPath := fmt.Sprintf("/projects/%s/merge_requests", g.projectPath(repo))
	state := "opened"
	var rows []*gitlab.BasicMergeRequest
	seen := map[int64]bool{} // one that opens during the walk moves the rest down, onto two pages
	var read listRead
	var total int64 // of the page before
	for page := 1; page <= gitlabMaxChangesPage; page++ {
		chunk, resp, lerr := cl.MergeRequests.ListProjectMergeRequests(repo.Slug(),
			&gitlab.ListProjectMergeRequestsOptions{
				State:       &state,
				ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)},
			})
		if lerr != nil {
			return nil, false, g.mapErr(http.MethodGet, listPath, lerr)
		}
		last, err := read.ends(resp, len(chunk), gitlabPerPage)
		if err != nil {
			return nil, false, err
		}
		if resp.TotalItems < total {
			return nil, false, errListMoved
		}
		total = resp.TotalItems
		for _, mr := range chunk {
			if mr == nil || seen[int64(mr.IID)] {
				continue
			}
			if len(rows) == OpenChangesCeiling {
				return rows, true, nil
			}
			seen[int64(mr.IID)] = true
			rows = append(rows, mr)
		}
		if last {
			return rows, false, nil
		}
	}
	return rows, true, nil
}

// ReviewQueueSnapshot on GitLab is DEGRADED, and says so per change: it returns exactly
// ListOpenChanges' population with every change ReviewsComplete=false and no reviews, so a
// consumer reads each MR's verdicts with ReviewsAtHead — the read it made before this op
// existed, output unchanged.
//
// It is not a one-document read because GitLab's head-pinned review answer is not one
// document: ReviewsAtHead reconciles the project's reset-approvals-on-push setting, the
// diff-version arrival times, the approval system notes and the verdict notes (see its doc),
// and folding that into a single GraphQL query is a new approximation surface that must be
// proven against a live instance before it can replace a golden-pinned read. Reporting the
// snapshot incomplete is the fail-closed direction: a caller can never mistake a missing
// review set for an empty one.
func (g *GitLabForge) ReviewQueueSnapshot(repo ForgeRepo) (*ReviewQueue, error) {
	oc, err := g.ListOpenChanges(repo)
	if err != nil {
		return nil, err
	}
	changes := make([]QueuedChange, 0, len(oc.Changes))
	for _, c := range oc.Changes {
		changes = append(changes, gitlabQueuedChange(c))
	}
	return &ReviewQueue{Changes: changes, TruncatedAtCap: oc.TruncatedAtCap, Cap: oc.Cap}, nil
}

func gitlabQueuedChange(c OpenChange) QueuedChange {
	change := QueuedChange{OpenChange: c, ReviewsComplete: false}
	change.MonitorChecksComplete = len(c.Rollup) == 1 && c.Rollup[0].Typename == "StatusContext"
	return change
}

// gitlabChangeRepos derives ChangeRef.CrossRepo and ChangeRef.HeadRepo from ONE signal, the
// source/target project-id comparison (forge-neutral brief 33 Task 2.4): equal → CrossRepoSame with
// HeadRepo the target path; different → CrossRepoFork with HeadRepo EMPTY (the source project's
// path is not read, and is never filled with the target's); either id missing → both EMPTY.
func gitlabChangeRepos(repo ForgeRepo, source, target int64) (crossRepo, headRepo string) {
	if source == 0 || target == 0 {
		return "", ""
	}
	if source != target {
		return CrossRepoFork, ""
	}
	return CrossRepoSame, repo.Slug()
}

// gitlabChangeState maps a GitLab MR state word to the seam's uppercased lifecycle state,
// keeping MERGED DISTINCT from CLOSED — the split ListChanges promises and gitlabState (used by
// the board's OpenChange) deliberately collapses. `locked` is a transient of an open MR, so it
// maps to OPEN.
func gitlabChangeState(s string) string {
	switch s {
	case "opened", "locked":
		return "OPEN"
	case "merged":
		return "MERGED"
	case "closed":
		return "CLOSED"
	default:
		return strings.ToUpper(s)
	}
}

func (g *GitLabForge) ListChanges(repo ForgeRepo, states ChangeStates) (*ChangeList, error) {
	if !states.Any() {
		return nil, Unverifiable("ListChanges was asked for no states — the state set must be stated "+
			"(open/merged/closed), never defaulted to a whole-repo scan", nil)
	}
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	listPath := fmt.Sprintf("/projects/%s/merge_requests", g.projectPath(repo))
	// GitLab's list takes a SINGLE state per query, so the read over-requests `all` (ordered
	// newest-updated first) and narrows client-side to exactly the states asked for — the same
	// over-request-and-filter shape SearchIssues uses where a forge query cannot express the
	// exact predicate. Requesting `all` never widens the RESULT: a state the caller did not ask
	// for is dropped by states.Want below.
	stateAll := "all"
	orderBy, sort := "updated_at", "desc"
	out := &ChangeList{PageCap: gitlabMaxChangesPage}
	types := newGitlabTypeCache(g, cl)
	var sourceBranch *string // nil: every branch
	if states.HeadRef != "" {
		sourceBranch = gitlab.Ptr(states.HeadRef)
	}
	var read listRead
	seen, moved := map[int64]bool{}, false
	for page := 1; page <= gitlabMaxChangesPage; page++ {
		chunk, resp, lerr := cl.MergeRequests.ListProjectMergeRequests(repo.Slug(),
			&gitlab.ListProjectMergeRequestsOptions{
				State:        &stateAll,
				SourceBranch: sourceBranch,
				OrderBy:      &orderBy,
				Sort:         &sort,
				ListOptions:  gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)},
			})
		if lerr != nil {
			return nil, g.mapErr(http.MethodGet, listPath, lerr)
		}
		for _, mr := range chunk {
			if mr == nil {
				continue
			}
			// The newest update comes first, so a change that is updated during the read jumps to a page
			// that was already read and is missed. It pushes the others down: one of them comes twice.
			if seen[mr.IID] {
				moved = true
				continue
			}
			seen[mr.IID] = true
			st := gitlabChangeState(mr.State)
			if !states.Want(st) {
				continue
			}
			title, _ := gitlabStripDraftPrefix(mr.Title)
			ref := ChangeRef{
				Number:   int(mr.IID),
				State:    st,
				HeadSHA:  mr.SHA,
				HeadRef:  mr.SourceBranch,
				Title:    title,
				Body:     mr.Description,
				MergedAt: gitlabTime(mr.MergedAt),
				BaseRef:  mr.TargetBranch,
			}
			ref.MergeCommitSHA = gitlabMergeCommitSHA(mr.State, mr.MergeCommitSHA, mr.SquashCommitSHA)
			ref.UpdatedAt = gitlabTime(mr.UpdatedAt)
			if mr.Author != nil {
				ref.Author = types.resolve(gitlabAccount(mr.Author.ID, mr.Author.Username))
			}
			ref.CrossRepo, ref.HeadRepo = gitlabChangeRepos(repo, mr.SourceProjectID, mr.TargetProjectID)
			out.Changes = append(out.Changes, ref)
		}
		last, err := read.ends(resp, len(chunk), gitlabPerPage)
		if last && moved {
			last, err = false, Unverifiable("could-not-check: a merge request changed while the list was read; read it again", nil)
		}
		if last {
			return out, nil
		}
		if err != nil || page == gitlabMaxChangesPage {
			if states.HeadRef != "" && err != nil {
				return nil, err
			} else if states.HeadRef != "" {
				// A branch-scoped read is whole or it failed; it is never a shorter list.
				return nil, Unverifiable(fmt.Sprintf("list-changes read of one branch could not be completed: "+
					"more than %d pages of merge requests", gitlabMaxChangesPage), nil)
			}
			out.Incomplete = true
			return out, nil
		}
	}
	return out, nil
}

// headPipelineAt returns the pipeline GitLab ran for EXACTLY sha, or nil when there is none to
// read. It is the one extra read the board sweep buys per open change, and it is addressed BY
// SHA (`GET /projects/:id/pipelines?sha=…`, newest first, one entry) rather than by branch, so
// a pipeline from an older head can never be mapped onto this one.
//
// A failed read answers nil, not an error, and the caller renders that change's CI as
// could-not-check (GitLabRollupUnmapped) while every OTHER change on the board stays readable.
// Failing the whole sweep on one change's pipeline read would cost the board rows the read had
// nothing to say about; a per-change could-not-check states exactly what was not established.
// Nothing here can turn an unread pipeline into a pass.
func (g *GitLabForge) headPipelineAt(cl *gitlab.Client, repo ForgeRepo, sha string) *gitlab.PipelineInfo {
	if strings.TrimSpace(sha) == "" {
		return nil
	}
	list, _, err := cl.Pipelines.ListProjectPipelines(repo.Slug(), &gitlab.ListProjectPipelinesOptions{
		SHA:         gitlab.Ptr(sha),
		ListOptions: gitlab.ListOptions{PerPage: 1},
	})
	if err != nil || len(list) == 0 {
		return nil
	}
	return list[0]
}

// gitlabOpenChange maps one BasicMergeRequest to the board's OpenChange: real metadata,
// MergeStateStatus and LastEditedAt left could-not-check (empty), and the head pipeline mapped
// into the CI rollup when one ran at the change's head SHA.
//
// The pipeline is passed in rather than read here so this mapper stays pure. When it is nil —
// no pipeline at that head, or a pipeline read that did not answer — the change carries the
// single could-not-check rollup entry instead (GitLabRollupUnmapped), which the board reads as
// CI-not-established rather than as green.
func gitlabOpenChange(mr *gitlab.BasicMergeRequest, headPipeline *gitlab.PipelineInfo) OpenChange {
	// GitLab marks a draft by a title prefix; strip it so Title matches GitHub's (whose
	// isDraft is a separate flag and whose title carries no prefix), and OR the strip result
	// into Draft as a belt-and-braces backstop for mr.Draft.
	title, stripped := gitlabStripDraftPrefix(mr.Title)
	oc := OpenChange{
		Number:  int(mr.IID),
		Title:   title,
		Body:    mr.Description,
		State:   gitlabState(mr.State),
		Draft:   mr.Draft || stripped,
		HeadSHA: mr.SHA,
		HeadRef: mr.SourceBranch,
		BaseRef: mr.TargetBranch,
		Labels:  append([]string(nil), mr.Labels...),
		// MergeStateStatus and LastEditedAt: left could-not-check (empty) — see ListOpenChanges.
		// Rollup: the head pipeline when one ran at this head, else one could-not-check entry
		// the board reads as ciUnknown — see GitLabRollupUnmapped.
		Rollup: gitlabRollupFor(headPipeline, mr.SHA),
	}
	oc.CreatedAt = gitlabTime(mr.CreatedAt)
	if mr.Author != nil {
		oc.Author = gitlabAccount(mr.Author.ID, mr.Author.Username)
	}
	return oc
}

// gitlabRollupFor renders the board rollup for one change: the head pipeline as a StatusContext
// node when gitlabPipelineStatusAt mapped one at this head, and otherwise the single
// could-not-check entry. It reuses the SAME mapping ChecksAtHead publishes the pipeline
// through, which is what keeps the board's CI verdict and the flip gate's reading of one
// pipeline from diverging (issue #1125).
func gitlabRollupFor(headPipeline *gitlab.PipelineInfo, sha string) []RollupNode {
	sc, ok := gitlabPipelineStatusAt(headPipeline, sha)
	if !ok {
		return []RollupNode{{Typename: GitLabRollupUnmapped}}
	}
	return []RollupNode{{
		Typename:  "StatusContext",
		Context:   sc.Context,
		State:     sc.State,
		CreatedAt: sc.CreatedAt,
	}}
}

// ListOpenIssues reads a GitLab project's OPEN issues as the issue lane's classification
// summaries (`GET /projects/:id/issues?state=opened`, paginated). It is a REAL read, not a
// degraded one: every IssueSummary field is served for real, so issueboard's trust gate and
// escalation clock run on a GitLab adopter exactly as they do on GitHub.
//
// It was previously a blanket could-not-check REFUSAL, on the ground that the summary is
// consumed only PAIRED with IssueTrustEvents and that gate was itself unserved on GitLab.
// That premise no longer holds — IssueTrustEvents (below) is a real bounded GraphQL read
// since the GitLab trust-events brief — so the pairing the refusal was protecting is exactly
// what is now available, and withholding the list is what leaves the lane blind.
//
// The three shape facts that make this a 1:1 read rather than an approximation:
//
//   - ISSUES ONLY holds by the endpoint's own shape. GitLab numbers issues and merge requests
//     in SEPARATE sequences served by separate endpoints, so a project-issue list can never
//     contain a change — the same property SearchIssues already relies on. GitHub's REST
//     /issues serves PRs from one shared sequence and must filter them out; there is nothing
//     here to filter, so no filter is invented.
//   - The AUTHOR is the identity the trust gate pins on: the numeric user id a recycled
//     username cannot fake, plus the login. The login stays the BARE username — GitHub's
//     `<slug>[bot]` decoration is a GitHub-only rendering and a GitLab service account is
//     recognised by its bare username (see gitlabActorTypeBot), which is the SAME rendering
//     this backend's trust-events reader produces. Decorating it here would make the summary
//     and its paired trust payload disagree about who authored the issue.
//   - No issue TYPE is dropped. GitLab's work-item types (issue / incident / test_case / task)
//     are all open issues of the project and all classify on labels and title; filtering any
//     of them out would hide real inbound from the lane.
//
// Pagination REFUSES rather than truncates. IssueSummary carries no truncation field (unlike
// OpenChanges.TruncatedAtCap), and the consumer reads ABSENCE from this list as "closed":
// issueboard cross-references the open set against local placeholders and emits a RETIRE row
// for every placeholder whose issue it did not see. A silently short page would therefore not
// merely under-report — it would drive the lane to retire placeholders for issues that are
// still open. So the walk runs to exhaustion on the authoritative X-Next-Page signal, and a
// project that is still paginating at the page ceiling is a could-not-check naming the
// ceiling, never a partial set handed over as if it were complete.
func (g *GitLabForge) ListOpenIssues(repo ForgeRepo) ([]IssueSummary, error) {
	// The walk, its ceiling and the reduction live in the shared adapter (forgeread/adapters/gitlab);
	// this backend supplies the already-admitted, scope-checked Access.
	issues, err := glissues.New(g.sharedAccess(), sharedIssueSkip).OpenIssues(context.Background(), repo.Slug())
	return sharedIssuesToSummaries(issues, err)
}

// sharedAccess is this backend's Access for the shared read adapters: one GET beneath the
// project's own route, through the client that already carries the resolved credential. NextPage
// (the X-Next-Page header) is GitLab's authoritative end-of-walk signal.
func (g *GitLabForge) sharedAccess() adapters.Access {
	return scopedAccess{only: g.onlyRepo, next: func(_ context.Context, repo ForgeRepo, rel string, q url.Values) (adapters.Page, error) {
		cl, err := g.client()
		if err != nil {
			return adapters.Page{}, err
		}
		path := fmt.Sprintf("projects/%s/%s", g.projectPath(repo), rel)
		req, rerr := cl.NewRequest(http.MethodGet, path, nil, nil)
		if rerr != nil {
			return adapters.Page{}, Unverifiable(fmt.Sprintf("could-not-check: GET %s could not be built", path), rerr)
		}
		req.URL.RawQuery = q.Encode()
		var raw json.RawMessage
		resp, derr := cl.Do(req, &raw)
		if derr != nil {
			return adapters.Page{}, g.mapErr(http.MethodGet, "/"+path, derr)
		}
		if len(raw) == 0 {
			return adapters.Page{}, Unverifiable(fmt.Sprintf("could-not-check: GET /%s answered with an empty body", path), nil)
		}
		page, per := queryInt(q, "page"), queryInt(q, "per_page")
		read := listRead{got: int64(max(page-1, 0) * per)}
		last, lerr := read.ends(resp, entries(raw), cmp.Or(per, math.MaxInt))
		return adapters.Page{Body: raw, More: !last}, lerr
	}}
}

// --- Trust events (the GitLab trust-events brief) ---

// gitlabTrustQuery is the ONE bounded GraphQL read behind PRTrustEvents / IssueTrustEvents —
// the GitLab twin of PRTrustQuery / IssueTrustQuery (trustfetch.go). The `%s` is the noteable
// field (`mergeRequest` | `issue`); everything else is identical for the two, because GitLab
// has ONE content surface (notes) where GitHub has three (comments, reviews, review comments).
// It reproduces the three facts deskkit.Blessed reduces, to GitHub parity:
//
//   - CONTENT EVENTS — every non-system note (`filter: ONLY_COMMENTS`) with its author's
//     global id (`gid://gitlab/User/<n>`, parsed to the numeric <n> a recycled username
//     cannot fake), username, bot flag, creation time and CONTENT-edit time. GitLab's Note
//     type carries `lastEditedAt` exactly as GitHub's comment types do — it moves on a body
//     edit and on nothing else — so the per-event edit signal maps 1:1.
//   - THE ITEM BODY's content-edit time. Neither MergeRequest nor Issue carries a
//     `lastEditedAt` in GitLab's schema, and their `updatedAt` moves on labels, assignees
//     and every other unrelated event — the spurious-re-quarantine hole deskkit.Blessed's
//     note names — so `updatedAt` is NEVER read. GitLab records every description edit as
//     a SYSTEM note whose body is exactly `changed the description`
//     (SystemNotes::IssuablesService#change_description; Free tier, both noteables), so the
//     body-edit time is the creation time of the LATEST such note among the activity notes
//     (`filter: ONLY_ACTIVITY`, newest 100). A label, assignee or approval event is a
//     different system note and does not move it — the behaviour lastEditedAt gives.
//   - COMPLETENESS — first:100 on the comments, last:100 on the activity, and NO cursor
//     walking (the GitHub read's own bound). An overflowed comment page is incomplete. An
//     overflowed activity page is incomplete ONLY when no description-change note was seen
//     in the newest 100: when one was, the LATEST edit is in hand by construction (an older
//     edit cannot be the latest), and only the latest edit is what the gate compares.
//     Incomplete → the caller quarantines (fail closed), never admits.
const gitlabTrustQuery = `query($path:ID!,$iid:String!){project(fullPath:$path){%s(iid:$iid){comments:notes(filter:ONLY_COMMENTS,first:100){pageInfo{hasNextPage} nodes{createdAt lastEditedAt author{id username bot}}} activity:notes(filter:ONLY_ACTIVITY,last:100){pageInfo{hasPreviousPage} nodes{body createdAt}}}}}`

// gitlabDescriptionChangeNoteBody is the system-note body GitLab writes on a description
// edit. Matched exactly (trimmed, case-folded) like gitlabIsApprovalSystemNote: a comment
// that merely quotes the phrase is a non-system note and never reaches this check, and a
// system note with any other body (a label, a title change, an approval) is not an edit.
const gitlabDescriptionChangeNoteBody = "changed the description"

func gitlabIsDescriptionChangeNote(body string) bool {
	return strings.TrimSpace(strings.ToLower(body)) == gitlabDescriptionChangeNoteBody
}

// gitlabActorTypeUser / gitlabActorTypeBot are the Typename values a GitLab actor carries
// into the shared reader. They are deliberately NOT GitHub's "Bot": renderedLogin decorates
// a "Bot" actor as `<login>[bot]`, which is the GitHub-only rendering — a GitLab service
// account is recognised by its BARE username (BotIdentity.AcceptedLogins: "a GitLab username
// dressed in GitHub bot clothing is not accepted"). The bot flag is still read from the
// same query (never defaulted) and carried here so the discrimination is in the payload; it
// does not change the rendering, because on GitLab there is only one.
const (
	gitlabActorTypeUser = "GitLabUser"
	gitlabActorTypeBot  = "GitLabBot"
)

// glGQL* are the wire shapes of gitlabTrustQuery's response (only what the gate consumes).
type glGQLPageInfo struct {
	HasNextPage     bool `json:"hasNextPage"`
	HasPreviousPage bool `json:"hasPreviousPage"`
}

type glGQLActor struct {
	ID       string `json:"id"` // global id: gid://gitlab/User/<n>
	Username string `json:"username"`
	Bot      bool   `json:"bot"`
}

type glGQLNote struct {
	Body         string      `json:"body"`
	CreatedAt    string      `json:"createdAt"`
	LastEditedAt string      `json:"lastEditedAt"`
	Author       *glGQLActor `json:"author"`
}

type glGQLNoteConn struct {
	PageInfo glGQLPageInfo `json:"pageInfo"`
	Nodes    []glGQLNote   `json:"nodes"`
}

type glGQLNoteable struct {
	bodyHistoryKnown bool
	Comments         glGQLNoteConn `json:"comments"`
	Activity         glGQLNoteConn `json:"activity"`
}

type glGQLTrustEnvelope struct {
	Message string // in place of the rest, for some refusals
	Data    *struct {
		Project *struct {
			MergeRequest *glGQLNoteable `json:"mergeRequest"`
			Issue        *glGQLNoteable `json:"issue"`
		} `json:"project"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// gitlabGlobalIDRe matches GitLab's GraphQL global id for a user. A bare number is accepted
// too (some fixtures and older schemas render the numeric id directly); anything else is an
// error, never a defaulted 0 — an id-less human event fails closed in trustedContentAuthor,
// but silently manufacturing that state from a schema surprise would hide the surprise.
var gitlabGlobalIDRe = lazyRegexp(`^gid://gitlab/[A-Za-z]+/([0-9]+)$`)

func gitlabGlobalUserID(gid string) (int64, error) {
	gid = strings.TrimSpace(gid)
	if m := gitlabGlobalIDRe.FindStringSubmatch(gid); m != nil {
		gid = m[1]
	}
	id, err := strconv.ParseInt(gid, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("GitLab actor id %q is not a global user id", gid)
	}
	return id, nil
}

// PRTrustEvents reads a merge request's trust-gate content events (see gitlabTrustQuery).
func (g *GitLabForge) PRTrustEvents(repo ForgeRepo, number int) (*TrustPayload, error) {
	return g.trustEvents(repo, number, "mergeRequest", "PRTrustEvents")
}

// IssueTrustEvents is PRTrustEvents' issue twin: the same query over the issue noteable.
func (g *GitLabForge) IssueTrustEvents(repo ForgeRepo, number int) (*TrustPayload, error) {
	return g.trustEvents(repo, number, "issue", "IssueTrustEvents")
}

// IssueContentEvents reads an issue's comment content events for the escalation clock (see
// the interface doc). It reuses listNotes — the SAME already-paginated, system-note-dropping,
// oldest-first (sort=asc) notes reader every other GitLab note consumer uses (bounded by
// gitlabMaxNotePage = 25 pages of gitlabPerPage = 100 notes = 2500 notes) — and maps each note
// to a ContentEvent. Complete is reported true: the read walks the standard bounded reader to
// its end. Where that reader's own cap truncates a pathological thread, the walk is oldest-first
// so the omitted notes are the NEWEST — the clock therefore MISSES the most recent notes and the
// last-human-response it derives can only move EARLIER (toward escalate), never later — the
// conservative direction the escalation contract requires, never "no escalation owed".
func (g *GitLabForge) IssueContentEvents(repo ForgeRepo, number int) (*TrustPayload, error) {
	notes, err := g.listNotes(repo, number, TargetIssue, false)
	if err != nil {
		return nil, err
	}
	events := make([]ContentEvent, 0, len(notes))
	for _, n := range notes {
		ct, perr := parseTrustTime(n.CreatedAt)
		if perr != nil {
			return nil, Unverifiable(fmt.Sprintf("cannot read issue-event createdAt for %s#%d", repo.Slug(), number), perr)
		}
		events = append(events, ContentEvent{Author: n.Author.Login, AuthorID: n.Author.ID, CreatedAt: ct})
	}
	return &TrustPayload{Events: events, Complete: true}, nil
}

// trustEvents runs gitlabTrustQuery through the library's GraphQL transport (the fixed
// `/api/graphql` endpoint — no `glab` shell, no caller-supplied endpoint; the GitHub backend
// posts to its `/graphql` the same way) and reduces the response through the SAME reader
// (collectEvents) the GitHub backend and the CLI surfaces use, so no two consumers can draw
// different blessings from equivalent content.
//
// Three-state: a transport / permission / tier failure, a GraphQL-level error, and a
// missing noteable (wrong number, or a project the token cannot see) are each could-not-check
// naming what failed; a change with no notes is a REAL, EMPTY payload (zero events,
// Complete=true, nil error); a read that overflowed a page is a real payload with
// Complete=false, which the caller quarantines.
func (g *GitLabForge) trustEvents(repo ForgeRepo, number int, noteable, op string) (*TrustPayload, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	var env glGQLTrustEnvelope
	query := fmt.Sprintf(gitlabTrustQuery, noteable)
	var target any = &env
	var options []gitlab.RequestOptionFunc
	if g.Observer.Sink != nil && g.baseURL() == GitLabAPIBase {
		end := strings.LastIndex(query, "}")
		query = query[:end] + ` _assayPerf:queryComplexity{score}` + query[end:]
		capture := &pointCapture{}
		target = &pointDecoder{target: &env, capture: capture}
		options = append(options, gitlab.WithContext(context.WithValue(context.Background(), pointCaptureKey{}, capture)))
	}
	_, qerr := cl.GraphQL.Do(gitlab.GraphQLQuery{
		Query:     query,
		Variables: map[string]any{"path": repo.Slug(), "iid": strconv.Itoa(number)},
	}, target, options...)
	if qerr != nil {
		return nil, g.mapErr(http.MethodPost, gitlab.GraphQLAPIEndpoint, gitlabUnwrapGraphQLErr(qerr))
	}
	if len(env.Errors) > 0 {
		msgs := make([]string, 0, len(env.Errors))
		for _, e := range env.Errors {
			msgs = append(msgs, e.Message)
		}
		return nil, Unverifiable(fmt.Sprintf("could-not-check: %s for %s#%d — the GitLab GraphQL trust query returned errors: %s",
			op, repo.Slug(), number, strings.Join(msgs, "; ")), nil)
	}
	if env.Data == nil {
		return nil, noGraphQLData(gitlab.GraphQLAPIEndpoint, "data", env.Message)
	}
	var item *glGQLNoteable
	if env.Data.Project != nil {
		if noteable == "issue" {
			item = env.Data.Project.Issue
		} else {
			item = env.Data.Project.MergeRequest
		}
	}
	if item == nil {
		return nil, Unverifiable(
			fmt.Sprintf("could-not-check: %s for %s#%d — the GitLab GraphQL trust query returned no %s (wrong number, or the token cannot see the project)",
				op, repo.Slug(), number, noteable),
			&ForgeAPIError{Status: http.StatusNotFound, Method: http.MethodPost, Path: gitlab.GraphQLAPIEndpoint})
	}
	gi, activityComplete, cerr := gitlabTrustItem(item)
	if cerr != nil {
		return nil, Unverifiable(fmt.Sprintf("cannot read trust events for %s#%d", repo.Slug(), number), cerr)
	}
	// pr=false: GitLab's one notes surface is the `comments` connection; there are no review
	// or review-thread connections to fold in (a GitLab approval carries no content, and a
	// review body IS a note, already in the comments).
	bodyEdited, events, complete, rerr := collectEvents(gi, false)
	if rerr != nil {
		return nil, Unverifiable(fmt.Sprintf("cannot read trust events for %s#%d", repo.Slug(), number), rerr)
	}
	return &TrustPayload{BodyEdited: bodyEdited, Events: events, Complete: complete && activityComplete, BodyHistoryKnown: item.bodyHistoryKnown}, nil
}

// gitlabTrustItem translates the GitLab wire shape into the reader's item shape and derives
// the body-edit time from the activity notes (see gitlabTrustQuery). activityComplete is
// false only when the activity page overflowed AND no description-change note was seen.
func gitlabTrustItem(item *glGQLNoteable) (gi *gqlItem, activityComplete bool, err error) {
	gi = &gqlItem{}
	gi.Comments.PageInfo.HasNextPage = item.Comments.PageInfo.HasNextPage
	for i := range item.Comments.Nodes {
		n := &item.Comments.Nodes[i]
		c := gqlComment{CreatedAt: n.CreatedAt, LastEditedAt: n.LastEditedAt}
		if n.Author != nil {
			id, perr := gitlabGlobalUserID(n.Author.ID)
			if perr != nil {
				return nil, false, perr
			}
			typename := gitlabActorTypeUser
			if n.Author.Bot {
				typename = gitlabActorTypeBot
			}
			c.Author = &gqlActor{Login: n.Author.Username, Typename: typename, DatabaseID: id}
		}
		// A nil author (a deleted account) stays nil: renderedLogin renders it "", untrusted —
		// the same ghost handling as GitHub.
		gi.Comments.Nodes = append(gi.Comments.Nodes, c)
	}
	var latest time.Time
	latestRaw := ""
	for i := range item.Activity.Nodes {
		n := &item.Activity.Nodes[i]
		if !gitlabIsDescriptionChangeNote(n.Body) {
			continue
		}
		t, perr := parseTrustTime(n.CreatedAt)
		if perr != nil {
			return nil, false, fmt.Errorf("bad description-change createdAt: %w", perr)
		}
		if t.After(latest) {
			latest, latestRaw = t, n.CreatedAt
		}
	}
	gi.LastEditedAt = latestRaw
	return gi, latestRaw != "" || !item.Activity.PageInfo.HasPreviousPage, nil
}

// gitlabUnwrapGraphQLErr surfaces the HTTP-level *gitlab.ErrorResponse a GraphQL transport
// failure carries: the library wraps it in a GraphQLResponseError whose Err field does not
// unwrap, so mapErr's status classification (401 re-mint / 403 tier / 404 visibility) would
// otherwise read every GraphQL failure as statusless.
func gitlabUnwrapGraphQLErr(err error) error {
	var gre *gitlab.GraphQLResponseError
	if errors.As(err, &gre) && gre.Err != nil {
		return gre.Err
	}
	return err
}

// ReviewsAtHead returns the verdicts on a merge request, WITH the head each is provably
// pinned to — and with an EMPTY CommitID wherever GitLab cannot establish one.
//
// This is the mapping the stream spec calls "review-at-head ↔ approvals + notes filtered by
// head SHA", and it is the one that most rewards being got right, because the naive version
// is convincing: GitLab's approvals endpoint returns `approved_by`, the MR carries `sha`, so
// stamping every approval with the MR's current head "obviously" works. It does not. A
// GitLab approval carries NO sha, and whether it survives a push is a
// PROJECT SETTING (`reset_approvals_on_push`). With that setting off, an approval read today
// may have been given against a head three pushes ago — and stamping it with the current
// head manufactures exactly the at-head evidence the desk's flip gate exists to require.
//
// So the head is established from facts, never assumed:
//
//   - APPROVALS are stamped with the MR's head sha when the project actually resets
//     approvals on push, which makes "this approval exists" and "it was given at this head"
//     the same statement, or when GitLab itself says (approved_at) that a bot account gave it
//     at or after the current diff VERSION arrived. The Community Edition has no such setting,
//     and an older server sends no approved_at. Otherwise CommitID is left EMPTY — the approval
//     is real and is reported, but it is not claimed to be at head, and an at-head filter drops it.
//     Fail-closed: an unpinned approval never counts as an at-head approval.
//   - NOTES (the verdict bodies; GitLab approvals carry no body) are stamped with the head
//     sha when they were created at or after the current diff VERSION arrived — the
//     versions endpoint records exactly when each head landed, so this is a comparison of
//     recorded timestamps, not an inference. Older notes are reported with an empty
//     CommitID. A note's STATE is its correctness verdict when its body carries one
//     (`Verdict: approve|request-changes` → APPROVED / CHANGES_REQUESTED, via
//     CorrectnessNoteState), else COMMENTED. This is the load-bearing half of the #798 fix:
//     `deskpost review` writes a correctness verdict ONLY as this note (approve also POSTs
//     an approval; request-changes has no native GitLab object at all), so unless the read
//     reduces the note to a State the reviewer-approved gate can see, the write and the read
//     disagree on the object and a real verdict is invisible.
//     A note that approves does so only as it was posted: once edited, it is COMMENTED. So is
//     an internal one, and one that was imported.
//
// System notes are excluded from the returned verdicts (they are GitLab's own timeline
// entries, not a reviewer's) but ARE read: the "approved this merge request" system note is
// the only place where a server without approved_at records WHEN an approval was given, so it
// supplies SubmittedAt for the matching approver. It never pins one to a head.
//
// Cost: this is four reads plus the note pages. Each is golden-pinned, and the alternative
// is a cheaper answer that is sometimes false.
func (g *GitLabForge) ReviewsAtHead(repo ForgeRepo, number int) ([]Review, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	proj := g.projectPath(repo)

	mrPath := fmt.Sprintf("/projects/%s/merge_requests/%d", proj, number)
	mr, _, err := cl.MergeRequests.GetMergeRequest(repo.Slug(), int64(number), nil)
	if err != nil {
		return nil, g.mapErr(http.MethodGet, mrPath, err)
	}
	headSHA := mr.SHA

	// When the current head landed. versions[0] is the newest (GitLab returns them id-desc).
	versionsPath := fmt.Sprintf("/projects/%s/merge_requests/%d/versions", proj, number)
	versions, _, err := cl.MergeRequests.GetMergeRequestDiffVersions(repo.Slug(), int64(number),
		&gitlab.GetMergeRequestDiffVersionsOptions{ListOptions: gitlab.ListOptions{PerPage: 1}})
	if err != nil {
		return nil, g.mapErr(http.MethodGet, versionsPath, err)
	}
	var headArrivedAt *time.Time
	if len(versions) > 0 && versions[0].HeadCommitSHA == headSHA {
		headArrivedAt = versions[0].CreatedAt
	}

	// Does an approval survive a push on this project? Only if it does can an approval be
	// attributed to the current head.
	//
	// The project approval-configuration route (`reset_approvals_on_push`) is a Premium+
	// surface (spec §3; brief-02 §"CE degradation"). Three failure shapes are NOT the same:
	//
	//   - On GitLab CE/Free the route is ABSENT and answers 404. That is not a
	//     could-not-check for the whole review read — it is the documented CE gap the brief
	//     says to degrade HEAD-PINNING for: treat the flag as unpinned/advisory
	//     (approvalsArePinned stays false, so an approval is still reported but carries no
	//     CommitID, and the head is pinned from the verdict NOTE body's SHA instead), and
	//     CONTINUE reading the MR approvals and notes below. Failing the whole read closed
	//     here is what left CE review desks blind (issue #697).
	//   - On gitlab.com Free tier the SAME Premium-gated config is instead answered 403, not
	//     404 — measured directly against the live API. A 403 here is ambiguous on its own:
	//     it is what a genuinely bad credential also produces, and a bad credential must NOT
	//     silently read as "approvals unpinned, continue" — that would be exactly the
	//     fail-open this function's doc comment warns against. So a 403 on the CONFIG route
	//     alone is not enough to degrade; it only degrades when the per-MR approvals read
	//     immediately below — the one place a credential problem would ALSO surface — comes
	//     back clean. Concretely: don't fail closed HERE on a 403; let approvalsArePinned
	//     stay false (the same degrade a 404 gets) and fall through to the per-MR read, whose
	//     own mapErr call still fails the WHOLE read closed if that credential is in fact bad
	//     (issue: gitlab-approvals-403).
	//   - A 401 credential rejection, or any other failure, IS could-not-check for the WHOLE
	//     read — never a licence to fall back to "assume approvals are head-pinned" or to
	//     report no reviews.
	approvalCfgPath := fmt.Sprintf("/projects/%s/approvals", proj)
	approvalsArePinned := false
	cfg, _, err := cl.Projects.GetApprovalConfiguration(repo.Slug())
	if err != nil {
		mapped := g.mapErr(http.MethodGet, approvalCfgPath, err)
		if !IsForgeNotFound(mapped) && !IsForgeForbidden(mapped) {
			return nil, mapped
		}
		// 404 (route absent / CE) or 403 (Premium gate on gitlab.com Free): degrade
		// head-pinning only, approvalsArePinned stays false. The 403 case is provisional —
		// it is only actually safe once the per-MR approvals read below also succeeds; see
		// the comment block above.
	} else {
		approvalsArePinned = cfg.ResetApprovalsOnPush
	}

	approvalsPath := fmt.Sprintf("/projects/%s/merge_requests/%d/approvals", proj, number)
	// Read by hand: the client library has no field for approved_at.
	var approvals struct {
		ApprovedBy []struct {
			User       *gitlab.BasicUser `json:"user"`
			ApprovedAt *time.Time        `json:"approved_at"`
		} `json:"approved_by"`
	}
	req, err := cl.NewRequest(http.MethodGet, fmt.Sprintf("projects/%s/merge_requests/%d/approvals", gitlab.PathEscape(repo.Slug()), number), nil, nil)
	if err == nil {
		_, err = cl.Do(req, &approvals)
	}
	if err != nil {
		// Fails the WHOLE read closed, same as any other approvals-read error — including
		// the case where the config route above also 403'd: if the credential is genuinely
		// bad, it 403s here too, and this branch is what keeps that could-not-check instead
		// of silently landing on the degraded-but-continuing path above.
		return nil, g.mapErr(http.MethodGet, approvalsPath, err)
	}

	// The notes walk is pinned NEWEST-FIRST, and the result is re-ordered to ascending
	// below. Both halves are deliberate, and they answer two different questions:
	//
	//   - `order_by=created_at&sort=desc` is spelled out rather than left to the endpoint's
	//     default (which is this, today). The page walk is CAPPED at gitlabMaxNotePage, so
	//     the wire order decides WHICH notes a long thread loses: newest-first drops the
	//     OLDEST, and every reduction over this read is "the last verdict governs", so the
	//     governing verdict is the one that must survive truncation. A default that changed
	//     under us would silently invert that.
	//   - the ASCENDING return order is the interface's contract (see Forge.ReviewsAtHead).
	//     GitHub's reviews endpoint is chronological; GitLab's notes endpoint is not, and
	//     every consumer — deskboard's reduceReviews, deskpost's latestAppVerdict,
	//     deskflip — reduces by walking the slice and letting the last decisive entry win.
	//     Handed the reversed stream they let the OLDEST verdict govern: an approval at a
	//     newer head never cleared an older request-changes, and an ordinary
	//     approve-then-reject at one head read as the #37 forged no-op approval (#1124).
	notesPath := fmt.Sprintf("/projects/%s/merge_requests/%d/notes", proj, number)
	var notes []*gitlabNote
	var read listRead
	for page := 1; page <= gitlabMaxNotePage; page++ {
		chunk, resp, nerr := gitlabNotes(cl, repo, "merge_requests", number, page, "desc")
		if nerr != nil {
			return nil, g.mapErr(http.MethodGet, notesPath, nerr)
		}
		notes = append(notes, chunk...)
		if last, err := read.ends(resp, len(chunk), gitlabPerPage); err != nil {
			return nil, err
		} else if last {
			break
		}
	}
	if err := cut(read.whole); err != nil {
		return nil, err
	}

	// A server without approved_at records the moment of an approval only in its system-note
	// timeline. Collect the LATEST such note per approver so an approval can carry a real SubmittedAt.
	approvedAt := map[int64]*time.Time{}
	for _, n := range notes {
		if n == nil || !n.System || !gitlabIsApprovalSystemNote(n.Body) {
			continue
		}
		if prev, ok := approvedAt[n.Author.ID]; !ok || gitlabAfter(n.CreatedAt, prev) {
			approvedAt[n.Author.ID] = n.CreatedAt
		}
	}

	// The button on the page sends no commit with an approval, so the time alone does not say which
	// version a person had read. A role approves through PostReview, which names the commit.
	// By its time an approval counts for a role's account only; a person approves with a comment.
	types := newGitlabTypeCache(g, cl)
	var out []Review
	for _, a := range approvals.ApprovedBy {
		if a.User == nil {
			continue
		}
		at := a.ApprovedAt
		if at == nil {
			at = approvedAt[a.User.ID]
		}
		r := Review{
			// GitLab mints no per-approval id; the approver's user id is the only stable
			// identifier the approvals payload carries.
			ID:            a.User.ID,
			accountIDOnly: true,
			Author:        gitlabAccount(a.User.ID, a.User.Username),
			State:         "APPROVED",
			SubmittedAt:   gitlabTime(at),
		}
		if approvalsArePinned || headArrivedAt != nil && a.ApprovedAt != nil && !a.ApprovedAt.Before(*headArrivedAt) &&
			types.resolve(r.Author).Type == "Bot" {
			r.CommitID = headSHA
		}
		out = append(out, r)
	}
	for _, n := range notes {
		if n == nil || n.System {
			continue
		}
		// A reviewer verdict has no native GitLab review object — PostReview writes it as
		// this note's body (a `Verdict:` or `Security-Review:` line). Reduce that line to
		// the review STATE a GitHub review of the same verdict reports, so the note is the
		// ONE object both the write and the read agree on (#798). A note that carries no
		// verdict line at all stays COMMENTED.
		//
		// The reduction is VerdictNoteState, not CorrectnessNoteState, because BOTH deskpost
		// verdict verbs can submit REQUEST_CHANGES and only one of them writes a correctness
		// line: `security-review --verdict fail` may carry ONLY `Security-Review: fail` (the
		// verb refuses a correctness line in that lane). Read as COMMENTED, that rejection
		// was invisible to the board, which reported NEEDS-REVIEW over a standing block and
		// re-dispatched a reviewer onto an already-rejected change (#1124). The note's LANE
		// is still read from its body markers by the consumers that need it, so a security
		// verdict reported with this State does not speak in the correctness lane.
		//
		// On GitLab the text IS the approval, and more accounts than its author can change a
		// text. An approval counts only as it was posted; after an edit, or when GitLab does
		// not say whether there was one, the note is a comment. So is one that only members of the
		// project can read, and one that came with an import. A rejection counts either way.
		state := "COMMENTED"
		if s := VerdictNoteState(n.Body); s != "" && (s != "APPROVED" || gitlabNoteStands(&n.Note) && !n.hidden() && !n.Imported) {
			state = s
		}
		r := Review{
			ID:          n.ID,
			Author:      gitlabAccount(n.Author.ID, n.Author.Username),
			State:       state,
			Body:        n.Body,
			SubmittedAt: gitlabTime(n.CreatedAt),
		}
		if mr.WebURL != "" && n.ID > 0 {
			r.URL = fmt.Sprintf("%s#note_%d", mr.WebURL, n.ID)
		}
		if headArrivedAt != nil && n.CreatedAt != nil && !n.CreatedAt.Before(*headArrivedAt) {
			r.CommitID = headSHA
		}
		out = append(out, r)
	}
	sortReviewsAscending(out)
	return out, nil
}

// sortReviewsAscending puts a review slice into the ascending-submitted order
// Forge.ReviewsAtHead promises, in place and STABLY.
//
// It sorts the WHOLE slice, approvals included, rather than merely un-reversing the notes:
// the two kinds are collected from two endpoints and interleave in time, and the reduction
// downstream is order-sensitive across both. An approval read today may be OLDER than a
// later rejection note (its timestamp comes from GitLab's approval system note), and
// emitting approvals first regardless would let a stale grant out-rank the rejection that
// superseded it.
//
// An EMPTY SubmittedAt sorts FIRST — oldest. That is the fail-closed placement and not an
// arbitrary tie-break: an unknown timestamp is a could-not-check, and treating it as oldest
// means it can be superseded by any verdict that DOES carry one, but can never supersede
// one. Sorting it last would let a review nobody could date silently govern.
//
// The sort is STABLE so entries sharing a timestamp keep the order they were collected in,
// which is the wire's own id order — the only further ordering evidence available.
//
// Comparing the timestamps as STRINGS is sound here, and only because of how they are
// produced: every SubmittedAt in this slice comes from gitlabTime, which renders UTC
// RFC3339 — one zone, one fixed width — so byte order IS chronological order. A value
// arriving from anywhere else (a local offset, a differing precision) would not have that
// property, which is why this helper is scoped to this backend's own output rather than
// offered as a general comparator.
func sortReviewsAscending(rs []Review) {
	sort.SliceStable(rs, func(i, j int) bool {
		a, b := rs[i].SubmittedAt, rs[j].SubmittedAt
		if (a == "") != (b == "") {
			return a == ""
		}
		return a < b
	})
}

// gitlabApprovalSystemNoteBodies are the system-note bodies GitLab writes when an approval
// is recorded. Matched exactly (after trimming) rather than by substring: a REVIEWER's note
// that merely quotes the phrase must not be mistaken for the timeline entry.
var gitlabApprovalSystemNoteBodies = map[string]bool{
	"approved this merge request": true,
}

func gitlabIsApprovalSystemNote(body string) bool {
	return gitlabApprovalSystemNoteBodies[strings.TrimSpace(strings.ToLower(body))]
}

// gitlabAfter reports whether a is strictly later than b, treating a nil b as "earlier than
// anything" and a nil a as "not later".
func gitlabAfter(a, b *time.Time) bool {
	if a == nil {
		return false
	}
	if b == nil {
		return true
	}
	return a.After(*b)
}

// ListChangedFiles returns the MR's file entries, rename-aware.
//
// GitLab's diffs endpoint reports old_path and new_path on every entry plus explicit
// new_file / renamed_file / deleted_file flags, so both halves of a rename survive — which
// is what the risk-path gate needs (forge.go: "a `git mv` of a security path plus edits
// must still surface the pre-rename path"). PreviousFilename is set ONLY on a rename, as on
// GitHub, so a caller cannot mistake an unchanged path for a rename source.
func (g *GitLabForge) ListChangedFiles(repo ForgeRepo, number int) ([]ChangedFile, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d/diffs", g.projectPath(repo), number)
	var all []ChangedFile
	var read listRead
	for page := 1; page <= gitlabMaxFilePage; page++ {
		chunk, resp, derr := cl.MergeRequests.ListMergeRequestDiffs(repo.Slug(), int64(number),
			&gitlab.ListMergeRequestDiffsOptions{
				ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)},
			})
		if derr != nil {
			return nil, g.mapErr(http.MethodGet, path, derr)
		}
		for _, d := range chunk {
			if d == nil {
				continue
			}
			cf := ChangedFile{Filename: d.NewPath, Status: gitlabDiffStatus(d)}
			if d.RenamedFile {
				cf.PreviousFilename = d.OldPath
			}
			if d.DeletedFile {
				// A deleted entry's new_path echoes the old path; keep the path that was
				// removed so a risk-path gate still sees it.
				cf.Filename = d.OldPath
			}
			// A too_large or collapsed diff carries no usable patch: STATED, never an empty
			// change (forge-neutral brief 33 Task 2.5).
			if d.TooLarge || d.Collapsed {
				cf.PatchAbsent = true
			} else {
				cf.Patch = d.Diff
			}
			all = append(all, cf)
		}
		if last, err := read.ends(resp, len(chunk), gitlabPerPage); err != nil {
			return nil, err
		} else if last {
			break
		}
	}
	if err := cut(read.whole); err != nil {
		return nil, err
	}
	return all, nil
}

// gitlabDiffStatus maps GitLab's three booleans to GitHub's status vocabulary. The order is
// load-bearing: GitLab sets renamed_file together with new_file/deleted_file in some
// rename-with-edit cases, and `renamed` is the status that carries the extra path a risk
// gate must see, so it wins.
func gitlabDiffStatus(d *gitlab.MergeRequestDiff) string {
	switch {
	case d.RenamedFile:
		return "renamed"
	case d.NewFile:
		return "added"
	case d.DeletedFile:
		return "removed"
	default:
		return "modified"
	}
}

// ChecksAtHead returns the CI rollups at a commit.
//
// The spec's mapping is "required check ↔ pipeline status (+ external status check at
// Ultimate)". GitLab has no single combined-status document, so the two GitHub rollups are
// filled from the two GitLab surfaces that actually correspond:
//
//   - Statuses  ← the commit-statuses endpoint (`/statuses`), GitLab's own direct analog of
//     GitHub's legacy commit statuses: externally-posted, named, per-commit.
//   - CheckRuns ← the JOBS of the commit's last pipeline. A GitHub required check is a named
//     check-run; a GitLab required check is a named pipeline job. Enumerating
//     jobs is what makes "is check X green at this head" answerable at all —
//     the pipeline's own status is a single rollup with no names in it.
//   - Statuses  ← ALSO the head PIPELINE itself, as one status context named
//     GitLabPipelineContext. This is the entry RequiredStatusChecks names when the
//     project gates the merge on the pipeline: the gate and the rollup read the
//     SAME pipeline through the same mapping, so a required verdict that the gate
//     demands is a verdict the rollup actually carries. Without it the required
//     context could never match any entry and every green MR pipeline read as a
//     required check that "did not report on this head at all" (issue #1125).
//   - CombinedState ← the commit's build status, which IS GitLab's rollup over both.
//
// External status checks (Ultimate) are deliberately NOT read here: that endpoint is
// MR-scoped (`/merge_requests/:iid/status_checks`) and this operation is addressed by SHA
// alone, so there is no MR to ask about. Wiring them belongs to the stream's Ultimate-tier
// lane, which adds the consuming tool alongside — the interface's freeze rule.
//
// A commit with no pipeline yields empty CheckRuns and a zero count, which is a truthful
// "no jobs", distinct from the could-not-check an error produces.
func (g *GitLabForge) ChecksAtHead(repo ForgeRepo, sha string) (*ChecksAtHead, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	proj := g.projectPath(repo)
	out := &ChecksAtHead{}

	commitPath := fmt.Sprintf("/projects/%s/repository/commits/%s", proj, sha)
	commit, _, err := cl.Commits.GetCommit(repo.Slug(), sha, nil)
	if err != nil {
		return nil, g.mapErr(http.MethodGet, commitPath, err)
	}
	if commit.Status != nil {
		out.CombinedState = gitlabBuildState(string(*commit.Status))
	}

	statusPath := fmt.Sprintf("/projects/%s/repository/commits/%s/statuses", proj, sha)
	var lastResp *gitlab.Response
	var read listRead
	for page := 1; page <= gitlabMaxCIPage; page++ {
		chunk, resp, serr := cl.Commits.GetCommitStatuses(repo.Slug(), sha,
			&gitlab.GetCommitStatusesOptions{
				ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)},
			})
		if serr != nil {
			return nil, g.mapErr(http.MethodGet, statusPath, serr)
		}
		lastResp = resp
		for _, s := range chunk {
			if s == nil {
				continue
			}
			out.Statuses = append(out.Statuses, StatusContext{
				State:     gitlabBuildState(s.Status),
				Context:   s.Name,
				CreatedAt: gitlabTime(s.CreatedAt), URL: s.TargetURL, RunID: checkRunID(s.PipelineID),
			})
		}
		if last, err := read.ends(resp, len(chunk), gitlabPerPage); err != nil {
			return nil, err
		} else if last {
			break
		}
	}
	if err := cut(read.whole); err != nil {
		return nil, err
	}
	out.StatusTotalCount = gitlabTotal(lastResp, len(out.Statuses))

	// Resolve the pipeline whose verdict stands for THIS head. GitLab's own
	// `commit.last_pipeline` is the first source, but for a `merge_request_event` head it is
	// routinely empty or stamped with a SHA that is not this head — the exact hole #1411
	// reports, one step past #1125 / PR #1134, which published the pipeline only from
	// `commit.last_pipeline`. When that field does not reconcile to this head, fall back to the
	// SAME by-SHA read ListOpenChanges already uses (headPipelineAt, `pipelines?sha=`) and
	// reconcile THAT one too. gitlabPipelineStatusAt fails closed on SHA in both cases, so a
	// pipeline that is not a verdict on this head is never mapped, and a head with no pipeline
	// from either source stays could-not-check — never a pass.
	pipe := commit.LastPipeline
	sc, ok := gitlabPipelineStatusAt(pipe, sha)
	if !ok {
		if hp := g.headPipelineAt(cl, repo, sha); hp != nil {
			if hpSC, hpOK := gitlabPipelineStatusAt(hp, sha); hpOK {
				pipe, sc, ok = hp, hpSC, true
			}
		}
	}
	if !ok {
		// No pipeline reconciles to this head from either source. Nothing is appended and
		// nothing is invented: the caller sees a rollup with no GitLabPipelineContext entry,
		// which against a pipeline-gated project is could-not-check — never a pass.
		return out, nil
	}
	sc.URL, sc.RunID = pipe.WebURL, checkRunID(pipe.ID)
	out.Statuses = append(out.Statuses, sc)
	// The forge's own asserted total is raised by the one entry mapped from the pipeline,
	// so the caller's short-read reconcile (asserted total vs. entries served) stays exact
	// rather than reading the appended entry as an over-serve.
	out.StatusTotalCount++
	// Enumerate the JOBS of the pipeline resolved above — `commit.last_pipeline` when it
	// reconciled, else the by-SHA head pipeline — so the named-job rollup belongs to the same
	// pipeline whose verdict was just published, never a pipeline stamped with a different SHA.
	jobsPath := fmt.Sprintf("/projects/%s/pipelines/%d/jobs", proj, pipe.ID)
	lastResp = nil
	read = listRead{}
	for page := 1; page <= gitlabMaxCIPage; page++ {
		chunk, resp, jerr := cl.Jobs.ListPipelineJobs(repo.Slug(), pipe.ID,
			&gitlab.ListJobsOptions{
				ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)},
			})
		if jerr != nil {
			return nil, g.mapErr(http.MethodGet, jobsPath, jerr)
		}
		lastResp = resp
		for _, j := range chunk {
			if j == nil {
				continue
			}
			status, conclusion := gitlabJobStatus(j.Status)
			conclusion = gitlabAllowedFailure(conclusion, j.AllowFailure)
			out.CheckRuns = append(out.CheckRuns, CheckRun{
				// The JOB id is GitLab's per-execution identifier, the same kind of fact
				// GitHub's check-run id carries: a retried job gets a new one, so a
				// citation of "the run that turned green" cannot be satisfied by an
				// earlier execution of the same job name.
				ID: checkRunID(j.ID), JobID: checkRunID(j.ID), RunID: checkRunID(pipe.ID), URL: j.WebURL,
				Name: j.Name, Status: status, Conclusion: conclusion,
				// GitLab's finished_at is the job's true end — the same fact GitHub's
				// completed_at carries — so the latest-run-per-name reduction orders both
				// forges' rollups by the same kind of stamp rather than by list position.
				StartedAt:   gitlabTime(j.StartedAt),
				CompletedAt: gitlabTime(j.FinishedAt),
			})
		}
		if last, err := read.ends(resp, len(chunk), gitlabPerPage); err != nil {
			return nil, err
		} else if last {
			break
		}
	}
	if err := cut(read.whole); err != nil {
		return nil, err
	}
	out.CheckRunsTotalCount = gitlabTotal(lastResp, len(out.CheckRuns))
	return out, nil
}

// gitlabPipelineStatusAt maps a head PIPELINE into the neutral rollup's status-context shape —
// the ONE mapping every instrument reads GitLab CI through.
//
// It is the single place the pipeline becomes a rollup entry, and both consumers go through
// it: ChecksAtHead (deskflip's checks-green gate and its reviewer-approved exemption) and
// ListOpenChanges (deskboard's board read, and therefore reviewloop's FLIP-VERB). Two callers,
// one mapping, so the two instruments cannot classify one pipeline differently — the exact
// divergence issue #1125 reported, where the flip gate and the board read the same successful
// MR pipeline as "required check absent" and "CI-UNKNOWN" respectively.
//
// The name is GitLabPipelineContext because GitLab publishes no per-context name for the
// pipeline gate: `only_allow_merge_if_pipeline_succeeds` gates on THE PIPELINE, so the
// required set and the rollup entry are spelled from the same constant and cannot drift apart.
//
// SHA RECONCILE, and why it fails closed. GitLab's `last_pipeline` is the last pipeline
// ATTACHED to the commit; a pipeline stamped with a different SHA is not a verdict on this
// head, so it is NOT mapped and the caller sees the entry as absent — could-not-check, never a
// pass. A pipeline the forge served with no SHA at all is mapped (there is nothing to
// contradict), since the read was addressed by this SHA in the first place.
func gitlabPipelineStatusAt(p *gitlab.PipelineInfo, sha string) (StatusContext, bool) {
	if p == nil {
		return StatusContext{}, false
	}
	if p.SHA != "" && sha != "" && !strings.EqualFold(strings.TrimSpace(p.SHA), strings.TrimSpace(sha)) {
		return StatusContext{}, false
	}
	return StatusContext{
		State:     gitlabBuildState(p.Status),
		Context:   GitLabPipelineContext,
		CreatedAt: gitlabTime(p.CreatedAt),
	}, true
}

// gitlabAllowedFailure folds a job's `allow_failure: true` into its conclusion.
//
// A GitLab job declared `allow_failure: true` does not block the merge: the PIPELINE it
// belongs to still reports `success` when such a job fails. A reader that kept the job's raw
// `failure` would therefore redden a head whose pipeline — the thing the project actually
// gates on — is green, and the two entries mapped from ONE pipeline would contradict each
// other inside a single rollup.
//
// NEUTRAL is the honest neutral-vocabulary answer rather than a green one: GitHub uses it for
// a check that reported and does not block, which is exactly what an allowed failure is. Every
// reducer in this tree already treats NEUTRAL as non-blocking-and-not-a-pass, so the fold needs
// no per-consumer cooperation — the property that keeps the instruments in agreement.
//
// A job whose conclusion is not a failure is returned untouched: `allow_failure` says what a
// failure MEANS, never that a pending job has finished or a green one did not run.
func gitlabAllowedFailure(conclusion string, allowFailure bool) string {
	if !allowFailure {
		return conclusion
	}
	switch strings.ToLower(strings.TrimSpace(conclusion)) {
	case "failure", "cancelled", "canceled":
		return "neutral"
	default:
		return conclusion
	}
}

// MergeRequirements is could-not-check on GitLab: the post-flip backstop reads it only after a
// BLOCKED merge state, which GitLab never serves (PullRequest.MergeStateStatus stays empty), so
// no consumer reaches it. An error, never a guess, keeps that true if one ever does. No request
// is issued.
func (g *GitLabForge) MergeRequirements(repo ForgeRepo, number int) (*MergeRequirements, error) {
	return nil, Unverifiable("the GitLab backend serves no viewer-independent merge-requirement read", nil)
}

// RequiredStatusChecks answers, for GitLab, whether a merge on the branch is gated on a
// status check — the forge-neutral question deskflip's checks-green condition asks.
//
// The all-tier analog of GitHub's required status checks is the project setting
// `only_allow_merge_if_pipeline_succeeds`: when it is on, GitLab gates the merge on the
// pipeline, so an absent pipeline is NOT "nothing required" and the required set is
// non-empty. When it is off, nothing forces a check and the set is empty. The setting is
// read from `GET /projects/:id`, which is available at every tier — so this answer does not
// depend on the Ultimate-only external-status-check surface (those checks are MR-scoped and
// already surface through ChecksAtHead's statuses; see the forge-gitlab inventory, op 5).
//
// A project read that FAILS is could-not-check and is returned as the mapped error, so the
// caller fails closed rather than assuming nothing is required.
//
// The branch argument is accepted for seam parity with GitHub; GitLab's pipeline-gating
// setting is project-scoped, so the same answer holds for every branch of the project. An
// empty branch is still refused, matching the GitHub backend's could-not-check.
func (g *GitLabForge) RequiredStatusChecks(repo ForgeRepo, branch string) ([]string, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(branch) == "" {
		return nil, Unverifiable("cannot read the required status checks without a branch name — "+
			"undetermined is could-not-check", nil)
	}
	path := fmt.Sprintf("/projects/%s", g.projectPath(repo))
	p, _, perr := cl.Projects.GetProject(repo.Slug(), nil)
	if perr != nil {
		return nil, g.mapErr(http.MethodGet, path, perr)
	}
	if p.OnlyAllowMergeIfPipelineSucceeds {
		// GitLab names no individual context here — the gate is "the pipeline must succeed" —
		// so ONE context stands for it, spelled from the same GitLabPipelineContext constant
		// that ChecksAtHead publishes the head pipeline under. Requiring a name this backend
		// also SERVES is what makes the gate answerable: before #1125 the required name was
		// never mapped into any rollup, so a green MR pipeline read as a required check that
		// never reported, and every flip on a GitLab MR refused could-not-check.
		return []string{GitLabPipelineContext}, nil
	}
	return nil, nil
}

// gitlabStatusCheckPassed / gitlabStatusCheckFailed are the two `status` values GitLab's
// status-check-response endpoint accepts for an external status check.
const (
	gitlabStatusCheckPassed = "passed"
	gitlabStatusCheckFailed = "failed"
)

// postExternalStatusCheckVerdict posts the desk's verdict-lane result to a GitLab MR as an
// EXTERNAL STATUS CHECK response against the MR's head SHA — the Ultimate-tier verdict-lane
// surface (spec §6; the forge-gitlab ultimate-refinements brief). It is the write half of the mapping ChecksAtHead's
// header documents as deliberately deferred: a lane verdict becomes a required MR check with
// ZERO repo write access, which is structurally stronger than a reviewer that can also push.
//
// TIER DETECTION IS THE SINGLE POINT OF FAILURE, by design (the brief's SPOF note). The
// external-status-checks endpoints are Ultimate-only, so the resolve step (LIST) is what
// distinguishes tiers: on Premium or Free the instance answers 403 there, and mapErr turns
// that into a could-not-check refusal — NEVER a silent downgrade to a note, and never a clean
// return that would mark a merge gate satisfied on a tier that has no such gate. This is the
// three-state fallback: checked-clean (Ultimate posts), checked-failed (a real failing
// verdict), could-not-check (the 403, or a check the project has not registered).
//
// It is UNEXPORTED on purpose. The exported Forge surface is frozen and enforced equal across
// both backends (forge_surface_test.go, the forge-gitlab surface-freeze brief); an external status check is a GitLab
// concept with no GitHub twin on that interface, so exporting a GitLab-only verdict method
// would re-open the surface the freeze closes. The Ultimate lane consumes it from inside
// deskkit; a cross-forge verdict surface, if one is ever wanted, is an interface change with a
// GitHub implementation alongside — not this method exported.
func (g *GitLabForge) postExternalStatusCheckVerdict(repo ForgeRepo, number int, checkName, headSHA string, passed bool) error {
	cl, err := g.client()
	if err != nil {
		return err
	}
	if strings.TrimSpace(checkName) == "" {
		return Refused("cannot post an external-status-check verdict without the name of the check to respond to")
	}
	if strings.TrimSpace(headSHA) == "" {
		return Refused("cannot post an external-status-check verdict without the MR head SHA it pins to")
	}
	proj := g.projectPath(repo)

	// 1. Resolve the registered check id by name. This LIST is the Ultimate-only endpoint that
	//    the tier gate trips on: a Premium/Free instance returns 403 here, which mapErr surfaces
	//    as could-not-check.
	listPath := fmt.Sprintf("/projects/%s/external_status_checks", proj)
	checks, _, lerr := cl.ExternalStatusChecks.ListProjectStatusChecks(repo.Slug(),
		&gitlab.ListOptions{PerPage: gitlabPerPage})
	if lerr != nil {
		return g.mapErr(http.MethodGet, listPath, lerr)
	}
	var id int64
	for _, c := range checks {
		if c != nil && c.Name == checkName {
			id = c.ID
			break
		}
	}
	if id == 0 {
		// The named check is not registered on this project. That is could-not-check, not a
		// pass: the lane has no surface to post to, and returning success would report a merge
		// gate satisfied that does not exist. Register it first (create-fleet-gitlab.sh
		// --tier ultimate).
		return Unverifiable(fmt.Sprintf(
			"could-not-check: no external status check named %q is registered on %s — register it "+
				"(create-fleet-gitlab.sh --tier ultimate) before the verdict lane can post to it",
			StripControl(checkName), repo.Slug()), nil)
	}

	status := gitlabStatusCheckFailed
	if passed {
		status = gitlabStatusCheckPassed
	}
	respPath := fmt.Sprintf("/projects/%s/merge_requests/%d/status_check_responses", proj, number)
	_, perr := cl.ExternalStatusChecks.SetProjectMergeRequestExternalStatusCheckStatus(
		repo.Slug(), int64(number),
		&gitlab.SetProjectMergeRequestExternalStatusCheckStatusOptions{
			SHA:                   gitlab.Ptr(headSHA),
			ExternalStatusCheckID: gitlab.Ptr(id),
			Status:                gitlab.Ptr(status),
		})
	return g.mapErr(http.MethodPost, respPath, perr)
}

// gitlabBuildState maps a GitLab build state to GitHub's combined-status vocabulary
// (success | pending | failure | error).
//
// The two that are NOT obvious, and are deliberate:
//
//   - `canceled` → failure. A cancelled required check did not pass, and the desk's flip
//     gate must treat "not green" as not-green. Calling it pending would leave a PR
//     forever "still running"; calling it success would flip on a check that never ran.
//   - `manual` → pending. A manual job is awaiting an action that may still come, which is
//     the same state a queued job is in from the gate's point of view.
//
// `skipped` maps to success, matching GitHub, where a skipped check does not block.
// An unrecognised state maps to `error` — fail-closed, never silently to success.
func gitlabBuildState(s string) string {
	switch s {
	case "success":
		return "success"
	case "skipped":
		return "success"
	case "failed":
		return "failure"
	case "canceled", "canceling":
		return "failure"
	case "created", "waiting_for_resource", "preparing", "pending", "running", "scheduled", "manual":
		return "pending"
	case "":
		return ""
	default:
		return "error"
	}
}

// gitlabJobStatus splits a GitLab job state into GitHub's two check-run fields: a lifecycle
// `status` (queued | in_progress | completed) and, once completed, a `conclusion`. A job
// that has not finished has NO conclusion — the empty string, not a guessed one.
func gitlabJobStatus(s string) (status, conclusion string) {
	switch s {
	case "created", "pending", "waiting_for_resource", "preparing", "scheduled", "manual":
		return "queued", ""
	case "running":
		return "in_progress", ""
	case "success":
		return "completed", "success"
	case "failed":
		return "completed", "failure"
	case "canceled", "canceling":
		return "completed", "cancelled"
	case "skipped":
		return "completed", "skipped"
	default:
		// Unknown lifecycle: report it as completed with no successful conclusion so a
		// caller that requires `success` refuses rather than waits forever.
		return "completed", "neutral"
	}
}

// IssueReactions returns the award emoji on an issue, mapped onto the GitHub reaction
// vocabulary — INCLUDING the human/bot discriminator a caller that admits only a human's
// reaction needs. The public-repo write gate (repovis.go) is repository-scoped and does not
// read reactions; this is the Forge interface's own read.
//
// Two mappings here are security-relevant, and both exist because the naive version silently
// WEAKENS a check that GitHub enforces:
//
//  1. NAMES. A caller matching on `Content == "+1"` sees GitHub's name. GitLab names the same
//     emoji `thumbsup`. Left unmapped, no GitLab 👍 would ever match; mapped wrongly, the
//     wrong emoji would. gitlabAwardToReaction is the exact correspondence for the eight
//     reactions GitHub supports; any other award passes through under its own name, so it is
//     visible but matches nothing.
//  2. HUMAN vs BOT. A caller that requires `User.Type == "User"` must not admit a bot's 👍.
//     GitLab's award payload carries only a BasicUser, which has NO bot flag, so defaulting
//     Type to "User" would let a service account's award pass a check that on GitHub only a
//     human can. Instead each DISTINCT awarding user is resolved once through the users API,
//     whose `bot` field is the real discriminator. If that lookup fails, Type is left EMPTY
//     — which a human-only caller reads as not-a-human and refuses. Never defaulted to
//     "User".
//
// Like the GitHub backend this walks a SINGLE page: past 100 awards on one issue it reports
// what it read, and a caller that requires a POSITIVE match cannot be opened by an unread
// award, only closed.
func (g *GitLabForge) IssueReactions(repo ForgeRepo, number int) ([]Reaction, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/projects/%s/issues/%d/award_emoji", g.projectPath(repo), number)
	awards, _, err := cl.AwardEmoji.ListIssueAwardEmoji(repo.Slug(), int64(number),
		&gitlab.ListAwardEmojiOptions{ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage}})
	if err != nil {
		return nil, g.mapErr(http.MethodGet, path, err)
	}
	kind := map[int64]string{}
	out := make([]Reaction, 0, len(awards))
	for _, a := range awards {
		if a == nil {
			continue
		}
		t, seen := kind[a.User.ID]
		if !seen {
			t = g.gitlabActorType(cl, a.User.ID)
			kind[a.User.ID] = t
		}
		out = append(out, Reaction{
			Content: gitlabReactionContent(a.Name),
			User:    ReactionUser{Login: a.User.Username, ID: a.User.ID, Type: t},
		})
	}
	return out, nil
}

// gitlabActorType resolves whether a user id is a human or a bot, returning "User", "Bot",
// or "" when it could not be established. The empty answer is the fail-closed one: a
// caller that requires the literal "User" refuses it, so an unresolved actor authorizes
// nothing. A lookup failure is deliberately NOT propagated as an error — one unreadable
// actor must not blank the whole reaction list, which would hide the awards that DID
// resolve.
//
// It decodes the answer itself, because in the library's type an answer WITHOUT the bot flag
// reads as `false`: an instance that leaves the flag out has not said that this is a person.
// The account that GitLab gives the work of deleted ones to is nobody in particular.
func (g *GitLabForge) gitlabActorType(cl *gitlab.Client, id int64) string {
	req, err := cl.NewRequest(http.MethodGet, fmt.Sprintf("users/%d", id), nil, nil)
	if err != nil {
		return ""
	}
	var u struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
		Bot      *bool  `json:"bot"`
	}
	if _, err := cl.Do(req, &u); err != nil || u.ID != id || u.Bot == nil || u.Username == "" || u.Username == gitlabDeletedAccount {
		return ""
	}
	if *u.Bot {
		return "Bot"
	}
	return "User"
}

// gitlabAwardToReaction maps GitLab award-emoji names to GitHub reaction content values.
// GitHub supports exactly these eight; the pairs are by emoji, not by name similarity
// (GitLab's `tada` is GitHub's `hooray`, and GitLab's `laughing` is GitHub's `laugh`).
var gitlabAwardToReaction = map[string]string{
	"thumbsup":   "+1",
	"thumbsdown": "-1",
	"laughing":   "laugh",
	"confused":   "confused",
	"heart":      "heart",
	"tada":       "hooray",
	"rocket":     "rocket",
	"eyes":       "eyes",
}

// gitlabReactionContent maps one award name, passing an unmapped name through unchanged so
// it stays visible to a human reading the list while matching no gate.
func gitlabReactionContent(name string) string {
	if c, ok := gitlabAwardToReaction[name]; ok {
		return c
	}
	return name
}

// RepoVisibility returns the project's visibility. GitLab's three values are
// private | internal | public — `internal` (visible to any signed-in instance user) has no
// GitHub analog and is passed through unchanged rather than folded into either neighbour:
// the public-repo gate must decide about it explicitly, not inherit a guess made here.
func (g *GitLabForge) RepoVisibility(repo ForgeRepo) (string, error) {
	cl, err := g.client()
	if err != nil {
		return "", err
	}
	path := fmt.Sprintf("/projects/%s", g.projectPath(repo))
	p, _, err := cl.Projects.GetProject(repo.Slug(), nil)
	if err != nil {
		return "", g.mapErr(http.MethodGet, path, err)
	}
	if p.Visibility == "" {
		return "", Unverifiable(fmt.Sprintf("project %s has no .visibility field in the API response", repo.Slug()), nil)
	}
	return string(p.Visibility), nil
}

// ListRecentCommits reads up to limit commits from the head of the default branch (GitLab
// `GET /projects/:id/repository/commits`, newest first). This maps 1:1: GitLab returns each
// commit's id and committed_date, the two fields the branch-health probe consumes (it reads
// only the sha). An EMPTY project answers 404 on the commits list, translated HERE into the
// backend-neutral ErrForgeEmptyRepo sentinel the caller tests with IsForgeEmptyRepo (the GitHub
// backend does the same for its own 409 empty signal). Any other status stays a read failure
// the caller surfaces as could-not-check.
func (g *GitLabForge) ListRecentCommits(repo ForgeRepo, limit int) ([]RepoCommit, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		return nil, Unverifiable("ListRecentCommits needs a positive limit", nil)
	}
	path := fmt.Sprintf("/projects/%s/repository/commits", g.projectPath(repo))
	commits, _, cerr := cl.Commits.ListCommits(repo.Slug(), &gitlab.ListCommitsOptions{
		ListOptions: gitlab.ListOptions{PerPage: int64(limit), Page: 1},
	})
	if cerr != nil {
		mapped := g.mapErr(http.MethodGet, path, cerr)
		if IsForgeNotFound(mapped) {
			return nil, fmt.Errorf("GitLab project %s has no commits (empty repository, HTTP 404): %w",
				repo.Slug(), ErrForgeEmptyRepo)
		}
		return nil, mapped
	}
	out := make([]RepoCommit, 0, len(commits))
	for _, c := range commits {
		if c == nil {
			continue
		}
		out = append(out, RepoCommit{SHA: c.ID, CommittedDate: gitlabTime(c.CommittedDate)})
	}
	return out, nil
}

// GetCommit reads one commit's committed date (GitLab `GET /projects/:id/repository/commits/
// :sha`) and resolves its attributed accounts. CommittedDate maps 1:1. A GitLab commit
// payload carries the raw git author/committer name+email and does NOT resolve them to an
// instance account, so the logins are resolved HERE (the GitLab trust-events brief) by looking each address
// up to the account whose email is exactly that address (gitlabLoginForEmail — Free-tier
// users read). A field is filled only when an account resolves and left EMPTY otherwise —
// per-field could-not-check, which a caller reads as UNKNOWN attribution, never as "not the
// author". A commit-read failure is could-not-check for the whole read.
func (g *GitLabForge) GetCommit(repo ForgeRepo, sha string) (*RepoCommit, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(sha) == "" {
		return nil, Unverifiable("GetCommit needs a non-empty sha for "+repo.Slug(), nil)
	}
	path := fmt.Sprintf("/projects/%s/repository/commits/%s", g.projectPath(repo), sha)
	c, _, cerr := cl.Commits.GetCommit(repo.Slug(), sha, nil)
	if cerr != nil {
		return nil, g.mapErr(http.MethodGet, path, cerr)
	}
	return &RepoCommit{
		SHA:            c.ID,
		Message:        c.Message,
		CommittedDate:  gitlabTime(c.CommittedDate),
		AuthorLogin:    g.gitlabLoginForEmail(cl, c.AuthorEmail),
		CommitterLogin: g.gitlabLoginForEmail(cl, c.CommitterEmail),
	}, nil
}

// ListFileCommits reads ONE page of the commits reachable from ref that touched file, newest
// first (`GET /projects/:id/repository/commits?ref_name=<ref>&path=<file>`). SHA and
// committed_date map 1:1; no account is resolved (the consumer reads only the SHA). GitLab gives
// the same empty list for a file that was never there, a ref that is not there, and a project
// without any commit, so only a project without a branch gives ErrForgeEmptyRepo.
func (g *GitLabForge) ListFileCommits(repo ForgeRepo, ref, file string, limit int) ([]RepoCommit, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > forgeFileCommitsMax {
		return nil, Unverifiable(fmt.Sprintf("ListFileCommits needs a limit in [1, %d]", forgeFileCommitsMax), nil)
	}
	if strings.TrimSpace(ref) == "" || strings.TrimSpace(file) == "" {
		return nil, Unverifiable("ListFileCommits needs a ref and a file for "+repo.Slug(), nil)
	}
	path := fmt.Sprintf("/projects/%s/repository/commits", g.projectPath(repo))
	commits, _, cerr := cl.Commits.ListCommits(repo.Slug(), &gitlab.ListCommitsOptions{
		ListOptions: gitlab.ListOptions{PerPage: int64(limit), Page: 1},
		RefName:     gitlab.Ptr(ref),
		Path:        gitlab.Ptr(file),
	})
	err = g.mapErr(http.MethodGet, path, cerr)
	if (err == nil && len(commits) == 0 || IsForgeNotFound(err)) && noBranch(cl, repo) {
		return nil, fmt.Errorf("%s: %w", repo.Slug(), ErrForgeEmptyRepo)
	}
	if err != nil {
		return nil, err
	}
	out := make([]RepoCommit, 0, len(commits))
	for _, c := range commits {
		if c == nil {
			continue
		}
		out = append(out, RepoCommit{SHA: c.ID, CommittedDate: gitlabTime(c.CommittedDate)})
	}
	return out, nil
}

// noBranch reports whether GitLab says that the project has no branch. No answer, or half of one, is a no.
func noBranch(cl *gitlab.Client, repo ForgeRepo) bool {
	branches, _, err := cl.Branches.ListBranches(repo.Slug(), &gitlab.ListBranchesOptions{ListOptions: gitlab.ListOptions{PerPage: 1}})
	return err == nil && branches != nil && len(branches) == 0
}

// ListCommitChanges reads the merge requests GitLab associates with one commit
// (`GET /projects/:id/repository/commits/:sha/merge_requests`), in any state, as their IIDs.
func (g *GitLabForge) ListCommitChanges(repo ForgeRepo, sha string) ([]int, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(sha) == "" {
		return nil, Unverifiable("ListCommitChanges needs a non-empty sha for "+repo.Slug(), nil)
	}
	mrs, err := g.commitMergeRequests(cl, repo, sha)
	if err != nil {
		return nil, err
	}
	out := make([]int, 0, len(mrs))
	for _, mr := range mrs {
		if mr == nil || mr.IID <= 0 {
			return nil, Unverifiable("could-not-check: a change behind commit "+sha+" of "+repo.Slug()+" came without its number", nil)
		}
		out = append(out, int(mr.IID))
	}
	return out, nil
}

// gitlabEmailCandidates bounds the users search behind gitlabLoginForEmail to one page. The
// search is the instance's own fuzzy name/username/public-email match; the exact-address
// check below is what turns a candidate into an attribution, so a page is plenty.
const gitlabEmailCandidates = 20

// gitlabLoginForEmail resolves a commit's git author/committer address to the USERNAME of the
// instance account whose email is EXACTLY that address, memoised per backend value.
//
// The rules are fail-closed in every direction, because the login is the identity the stall
// clock and the trust path read and a wrong resolution mis-attributes a commit:
//
//   - the users search (`GET /users?search=<addr>`, Free tier; for a non-admin token it
//     matches PUBLIC email, name and username) yields CANDIDATES only. A candidate counts
//     when its public or primary email equals the address case-insensitively — never on a
//     fuzzy name/username hit. When the list shape carries no email field (the non-admin
//     rendering) the detail read (`GET /users/:id`) supplies it.
//   - no exact match, an address that resolves to no account (a service account's noreply
//     address is not a public email), a lookup or detail-read failure, or MORE THAN ONE
//     exact match all yield "" — UNKNOWN attribution. A failure is deliberately NOT
//     propagated as an error: one unreadable users route must not blank the committed date
//     the stall clock needs (the gitlabActorType posture), and "" already means
//     could-not-check on this field by RepoCommit's contract.
//   - a login is never constructed from the address (no local-part, no roster-derived
//     shape — forgeidentity.go: the GitLab commit address is validated, never built).
func (g *GitLabForge) gitlabLoginForEmail(cl *gitlab.Client, email string) string {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return ""
	}
	if login, seen := g.emailLogin[email]; seen {
		return login
	}
	login := g.lookupAccountForEmail(cl, email).Login
	if g.emailLogin == nil {
		g.emailLogin = map[string]string{}
	}
	g.emailLogin[email] = login
	return login
}

func (g *GitLabForge) lookupAccountForEmail(cl *gitlab.Client, email string) Account {
	users, _, err := cl.Users.ListUsers(&gitlab.ListUsersOptions{
		ListOptions: gitlab.ListOptions{PerPage: gitlabEmailCandidates, Page: 1},
		Search:      gitlab.Ptr(email),
	})
	if err != nil {
		return Account{}
	}
	var match Account
	for _, u := range users {
		if u == nil {
			continue
		}
		pub, prim := u.PublicEmail, u.Email
		if pub == "" && prim == "" {
			d, _, derr := cl.Users.GetUser(u.ID, gitlab.GetUsersOptions{})
			if derr != nil || d == nil {
				return Account{} // a candidate this read could not qualify leaves the whole answer UNKNOWN
			}
			pub, prim = d.PublicEmail, d.Email
		}
		if !strings.EqualFold(pub, email) && !strings.EqualFold(prim, email) {
			continue
		}
		if match.Login != "" && !strings.EqualFold(match.Login, u.Username) {
			return Account{} // two accounts claim one address: ambiguous, never a coin flip
		}
		match = gitlabAccount(u.ID, u.Username)
	}
	return match
}

// CompareRefs is a could-not-check REFUSAL on GitLab, naming the gap. GitLab's compare
// endpoint (`GET /projects/:id/repository/compare`) returns the commits and diffs one ref has
// beyond another, but it reports NO divergence STATUS word (GitHub's identical/ahead/behind/
// diverged) and NO behind_by count — the two facts the consumers actually key on
// (changedFilesBetween reads the file set for the MERGE-CURR benign-merge verdict, which the
// board must not approximate, and fetchBehindMain refuses on an empty status rather than
// fabricate a "0 commits behind" close-candidate). behind_by would require a SEPARATE inverted
// compare and the status vocabulary has no GitLab analog at all, so this is a genuine non-1:1
// deferred to the forge-gitlab compare brief rather than a half-mapped verdict.
func (g *GitLabForge) CompareRefs(repo ForgeRepo, base, head string) (*RefComparison, error) {
	return nil, Unverifiable(fmt.Sprintf(
		"could-not-check: the GitLab backend does not serve CompareRefs for %s (%s...%s) — GitLab's compare "+
			"endpoint reports neither the divergence STATUS word (GitHub's identical/ahead/behind/diverged) nor a "+
			"behind_by count, the two facts the benign-merge and close-candidate consumers key on; behind_by needs "+
			"a separate inverted compare and the status vocabulary has no GitLab analog. It is deferred to the "+
			"forge-gitlab compare brief, never approximated.",
		repo.Slug(), base, head), nil)
}

// DescendantDiffServed reports whether f's backend answers ReadDescendantDiff. Only the GitLab
// backend does: it is the backend whose CompareRefs is a declared gap, and the one question
// below is the part of a compare that GitLab can answer exactly. A caller uses it to tell "this
// backend has a narrower exact read" from "the compare failed", so a GitHub compare error is
// never re-routed to a weaker read.
func DescendantDiffServed(f Forge) bool {
	_, ok := backendOf(f).(*GitLabForge)
	return ok
}

// ReadDescendantDiff answers ONE narrow question exactly, never a divergence verdict: when
// ancestor is an ancestor of descendant (both full commit ids), which files differ between
// the two trees. Every other shape is could-not-check:
//
//   - either id not a full lowercase object id (an abbreviation or branch name could move);
//   - the forge's merge base of the two is not ancestor itself (unrelated or diverged
//     history, or a branch behind the ancestor): git's merge base of A and B is A exactly
//     when A is an ancestor of B, so this is an ancestry fact, not a count;
//   - the compare reports compare_timeout (GitLab documents that its diffs list may then be
//     incomplete), or serves an entry with no path.
//
// It reports no ahead/behind counts and no status word, so it cannot stand in for CompareRefs.
// Consumer: cmd/deskevidence's decision-gate board read on the GitLab branch lane (#6610).
func ReadDescendantDiff(f Forge, repo ForgeRepo, ancestor, descendant string) ([]ChangedFile, error) {
	g, ok := backendOf(f).(*GitLabForge)
	if !ok {
		return nil, Unverifiable("could-not-check: ReadDescendantDiff is served only by the GitLab backend for "+repo.Slug(), nil)
	}
	return g.descendantDiff(repo, ancestor, descendant)
}

func (g *GitLabForge) descendantDiff(repo ForgeRepo, ancestor, descendant string) ([]ChangedFile, error) {
	if !IsFullSHA(ancestor) || !IsFullSHA(descendant) {
		return nil, Unverifiable(fmt.Sprintf("could-not-check: the descendant read on %s needs two full commit ids (%q, %q)", repo.Slug(), ancestor, descendant), nil)
	}
	if ancestor == descendant {
		return nil, nil
	}
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	mbPath := fmt.Sprintf("/projects/%s/repository/merge_base", g.projectPath(repo))
	mb, _, merr := cl.Repositories.MergeBase(repo.Slug(), &gitlab.MergeBaseOptions{Ref: &[]string{ancestor, descendant}})
	if merr != nil {
		return nil, g.mapErr(http.MethodGet, mbPath, merr)
	}
	if mb == nil || strings.ToLower(strings.TrimSpace(mb.ID)) != ancestor {
		got := ""
		if mb != nil {
			got = mb.ID
		}
		return nil, Unverifiable(fmt.Sprintf("could-not-check: %s is not an ancestor of %s on %s (merge base %q)", ancestor, descendant, repo.Slug(), got), nil)
	}
	cmpPath := fmt.Sprintf("/projects/%s/repository/compare", g.projectPath(repo))
	cmp, _, cerr := cl.Repositories.Compare(repo.Slug(), &gitlab.CompareOptions{
		From: gitlab.Ptr(ancestor), To: gitlab.Ptr(descendant), Straight: gitlab.Ptr(true),
	})
	if cerr != nil {
		return nil, g.mapErr(http.MethodGet, cmpPath, cerr)
	}
	if cmp == nil || cmp.CompareTimeout {
		return nil, Unverifiable(fmt.Sprintf("could-not-check: GitLab's compare of %s...%s on %s exceeded its limits (compare_timeout), so its file list may be incomplete", ancestor, descendant, repo.Slug()), nil)
	}
	out := make([]ChangedFile, 0, len(cmp.Diffs))
	for _, d := range cmp.Diffs {
		if d == nil || strings.TrimSpace(d.NewPath) == "" || strings.TrimSpace(d.OldPath) == "" {
			return nil, Unverifiable(fmt.Sprintf("could-not-check: GitLab's compare of %s...%s on %s served a file entry with no path", ancestor, descendant, repo.Slug()), nil)
		}
		cf := ChangedFile{Filename: d.NewPath, Status: "modified"}
		switch {
		case d.DeletedFile:
			cf.Status = "removed"
		case d.RenamedFile:
			cf.Status, cf.PreviousFilename = "renamed", d.OldPath
		case d.NewFile:
			cf.Status = "added"
		case d.OldPath != d.NewPath:
			cf.Status, cf.PreviousFilename = "renamed", d.OldPath
		}
		out = append(out, cf)
	}
	return out, nil
}

// SearchOpenChanges is a could-not-check REFUSAL on GitLab, naming the gap. This is the ONE
// owner-wide read on the seam: GitHub's `search prs --owner` asks a single account-scoped
// question and returns changes across every repo under it. GitLab's search is scoped per group
// or per project and paginated differently, with no owner-wide "all my open MRs across every
// project" analog that maps 1:1 — an approximation would silently under- or over-report the
// scope-reconciliation gap the consuming verb exists to surface, so it is deferred to the
// forge-gitlab search brief rather than half-mapped here.
func (g *GitLabForge) SearchOpenChanges(owner string) (*ChangeSearchResults, error) {
	return nil, Unverifiable(fmt.Sprintf(
		"could-not-check: the GitLab backend does not serve SearchOpenChanges for owner %q — GitHub's "+
			"owner-wide PR search has no 1:1 GitLab analog (GitLab search is group/project-scoped and paginated "+
			"differently). It is deferred to the forge-gitlab search brief, never approximated (an under- or "+
			"over-reported scope reconciliation is worse than a stated could-not-check).",
		owner), nil)
}

// ListWorkflowFiles is a could-not-check REFUSAL on GitLab, naming the gap. It is
// GitHub-Actions-specific: it enumerates the per-workflow files under `.github/workflows`,
// which the zero-CI probe reads to decide whether a workflow WOULD fire on a diff. GitLab CI
// configuration is a SINGLE `.gitlab-ci.yml` (plus includes), not a directory of workflow
// files, so there is no 1:1 listing to return — the whole zero-CI trigger model is
// GitHub-Actions-shaped and is deferred to the forge-gitlab CI brief rather than mapped onto a
// different configuration shape here.
func (g *GitLabForge) ListWorkflowFiles(repo ForgeRepo, ref string) ([]string, error) {
	return nil, Unverifiable(fmt.Sprintf(
		"could-not-check: the GitLab backend does not serve ListWorkflowFiles for %s@%s — the workflow-directory "+
			"listing is GitHub-Actions-specific (`.github/workflows/*.yml`); GitLab CI config is a single "+
			"`.gitlab-ci.yml`, not a per-workflow-file directory, so there is no 1:1 listing. It is deferred to "+
			"the forge-gitlab CI brief, never approximated.",
		repo.Slug(), ref), nil)
}

// --- Repo-hardening reads (op 40, the forge-gitlab GitLab-hardening-reads brief) ---

// hardeningGitlabObjectPaths maps each single-DOCUMENT GitLab kind to its ONE fixed endpoint
// literal (the `%s` is the URL-escaped project path, never a caller-supplied segment).
// hardeningGitlabListPaths is the same for the two LIST kinds, which are walked page by page
// (gitlabPerPage per page, gitlabMaxHardeningPage pages) and returned as one array. There is
// exactly one literal per kind — the two maps together are the proof this is not a
// passthrough in a different shape.
var hardeningGitlabObjectPaths = map[HardeningReadKind]string{
	HardeningReadProject:   "projects/%s",
	HardeningReadPushRules: "projects/%s/push_rule",
	HardeningReadApprovals: "projects/%s/approvals",
}

var hardeningGitlabListPaths = map[HardeningReadKind]string{
	HardeningReadProtectedBranches: "projects/%s/protected_branches",
	HardeningReadProtectedTags:     "projects/%s/protected_tags",
}

// gitlabMaxHardeningPage bounds the protected-branches / protected-tags walk (1000 entries).
// Reaching it is a REFUSAL, never a truncated array: a checklist row selects an entry by
// name and reads its absence from the array as "unprotected", so a partial array would turn
// a rule on page 11 into a checked-wrong the project does not deserve.
const gitlabMaxHardeningPage = 10

// gitlabTierGatedHardeningKinds are the kinds whose endpoint EXISTS only on a paid tier.
// A 403/404 on one of these is still a *ForgeAPIError could-not-check (the guard's Gated
// cell classifies it), but its message additionally names the tier so an operator reading
// the verdict sees "Community Edition has no push rules" rather than a bare status.
var gitlabTierGatedHardeningKinds = map[HardeningReadKind]string{
	HardeningReadPushRules: "push rules are a Premium feature — on Community Edition the route " +
		"does not exist; record the row as `not available — Premium`",
	HardeningReadApprovals: "the approval-configuration route answers 404 on some self-managed " +
		"Community Edition instances (enforcement of these settings is Premium)",
}

// RepoHardeningRead implements op 40 on GitLab. kind is validated against the closed
// vocabulary before any request exists (an unknown kind emits ZERO requests), then a GitHub
// kind (`repo`, `rulesets`, …) is refused BY NAME with zero requests — the symmetric twin of
// the GitHub backend's refusal of the GitLab kinds. Each GitLab kind is one fixed endpoint
// literal returning GitLab's OWN document unparsed, so the CALLER'S field selector
// (repohardenguard's checklist, never this package) decides what inside it matters. A
// tier-gated route on an edition without it arrives as a could-not-check carrying the
// *ForgeAPIError (mapErr) — never an empty document standing in for "not available".
func (g *GitLabForge) RepoHardeningRead(repo ForgeRepo, kind HardeningReadKind) (json.RawMessage, error) {
	if _, err := ValidateHardeningReadKind(string(kind)); err != nil {
		return nil, err
	}
	if err := refuseHardeningKindForForge(ForgeGitLab, kind); err != nil {
		return nil, err
	}
	if tmpl, ok := hardeningGitlabListPaths[kind]; ok {
		return g.hardeningWalk(repo, kind, fmt.Sprintf(tmpl, g.projectPath(repo)))
	}
	tmpl, ok := hardeningGitlabObjectPaths[kind]
	if !ok {
		// Unreachable: the partition check above admitted only a GitLab kind, and every GitLab
		// kind is in one of the two maps. Kept as could-not-check, never a panic.
		return nil, Unverifiable(fmt.Sprintf(
			"RepoHardeningRead: kind %q passed validation but has no GitLab path mapping", kind), nil)
	}
	path := fmt.Sprintf(tmpl, g.projectPath(repo))
	raw, _, err := g.hardeningGetRaw(kind, path, nil)
	if err != nil {
		return nil, err
	}
	return raw, nil
}

// hardeningGetRaw performs ONE GET of a fixed hardening path and returns the body unparsed.
// opt, when non-nil, is the page selector for a list walk. The error is mapErr's
// three-state shape, with the tier note appended for a tier-gated kind that answered
// 403/404 — the *ForgeAPIError stays reachable through errors.As either way, which is what
// the guard's status classification reads.
func (g *GitLabForge) hardeningGetRaw(kind HardeningReadKind, path string, opt any) (json.RawMessage, *gitlab.Response, error) {
	cl, err := g.client()
	if err != nil {
		return nil, nil, err
	}
	req, rerr := cl.NewRequest(http.MethodGet, path, opt, nil)
	if rerr != nil {
		return nil, nil, Unverifiable(fmt.Sprintf("could-not-check: GET %s could not be built", path), rerr)
	}
	var raw json.RawMessage
	resp, derr := cl.Do(req, &raw)
	if derr != nil {
		mapped := g.mapErr(http.MethodGet, "/"+path, derr)
		var fae *ForgeAPIError
		if note, gated := gitlabTierGatedHardeningKinds[kind]; gated && errors.As(mapped, &fae) &&
			(fae.Status == http.StatusForbidden || fae.Status == http.StatusNotFound) {
			return nil, nil, Unverifiable(fmt.Sprintf("could-not-check: GET /%s — %s — %s",
				path, gitlabStatusReason(fae.Status), note), fae)
		}
		return nil, nil, mapped
	}
	if len(raw) == 0 {
		// A 2xx with no body is not a document. Refuse rather than hand back nothing a
		// caller could mistake for "empty settings".
		return nil, nil, Unverifiable(fmt.Sprintf("could-not-check: GET /%s answered with an empty body", path), nil)
	}
	return raw, resp, nil
}

// hardeningWalk reads a LIST kind page by page and returns ONE array of the entries as the
// forge rendered them. NextPage == 0 is GitLab's authoritative end-of-walk signal; a walk
// that still has pages after gitlabMaxHardeningPage refuses (see the constant).
func (g *GitLabForge) hardeningWalk(repo ForgeRepo, kind HardeningReadKind, path string) (json.RawMessage, error) {
	all := make([]json.RawMessage, 0, gitlabPerPage)
	var read listRead
	for page := 1; page <= gitlabMaxHardeningPage; page++ {
		raw, resp, err := g.hardeningGetRaw(kind, path, &gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)})
		if err != nil {
			return nil, err
		}
		var chunk []json.RawMessage
		if uerr := json.Unmarshal(raw, &chunk); uerr != nil {
			return nil, Unverifiable(fmt.Sprintf(
				"could-not-check: GET /%s answered with a document that is not a list", path), uerr)
		}
		all = append(all, chunk...)
		if last, err := read.ends(resp, len(chunk), gitlabPerPage); err != nil {
			return nil, err
		} else if last {
			return json.Marshal(all)
		}
	}
	return nil, Unverifiable(fmt.Sprintf(
		"could-not-check: %s still reports more %s entries after %d pages of %d — refusing to hand back a "+
			"PARTIAL list, because a checklist row reads a named entry's absence from it as unprotected",
		repo.Slug(), kind, gitlabMaxHardeningPage, gitlabPerPage), nil)
}

// ChangeDiff returns the merge request's raw unified diff from GitLab's raw_diffs endpoint, which
// GitLab 17.9 and later serve. It has the text of files that ListChangedFiles gives without one. An
// older GitLab answers 404, which is returned as that error.
//
// GitLab streams the text, and when that fails it has said 200 already: the answer is then empty or
// stops early, with nothing that says so. So the text is held against the list of changed files and
// against the ids of the contents that it names, see missingFromDiff. One that is not whole is
// could-not-check. So is one with a file name that is not UTF-8, which never matches the list. The list is held
// against GitLab's own count of the changed files, which costs one request.
//
// Each edited file that the list gives without its text costs one more request, for its old content. They
// go one after the other and are not repeated: one that fails, or a rate limit, refuses the whole diff.
// A moved file at the end that the list gives without its text costs two: its folder before and after, and one
// more for each further 100 entries there.
func (g *GitLabForge) ChangeDiff(repo ForgeRepo, number int) (string, error) {
	cl, err := g.client()
	if err != nil {
		return "", err
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d/raw_diffs", g.projectPath(repo), number)
	raw, _, err := cl.MergeRequests.ShowMergeRequestRawDiffs(repo.Slug(), int64(number), nil)
	if err != nil {
		return "", g.mapErr(http.MethodGet, path, err)
	}
	// Plain text is not checked by any decoder, so a page from a proxy would pass for a diff.
	if len(raw) > 0 && !bytes.HasPrefix(raw, []byte("diff --git ")) {
		return "", Unverifiable(fmt.Sprintf("could-not-check: GET %s answered with something other than a diff", path), nil)
	}
	files, err := g.ListChangedFiles(repo, number)
	if err != nil {
		return "", err
	}
	// On a very large change GitLab cuts the list too, so it is held against GitLab's own count.
	change := fmt.Sprintf("/projects/%s/merge_requests/%d", g.projectPath(repo), number)
	mr, _, err := cl.MergeRequests.GetMergeRequest(repo.Slug(), int64(number), nil)
	if err != nil {
		return "", g.mapErr(http.MethodGet, change, err)
	}
	if mr == nil || mr.IID != int64(number) {
		return "", Unverifiable(fmt.Sprintf("could-not-check: GET %s answered with another change", change), nil)
	}
	if count, ok := gitlabChangedFileCount(mr.ChangesCount); !ok || len(files) != count {
		return "", Unverifiable(fmt.Sprintf("could-not-check: GET %s/diffs lists %d changed files and the count is %q, so nobody can tell whether the diff is whole",
			change, len(files), StripControl(mr.ChangesCount)), nil)
	}
	lacks, err := missingFromDiff(string(raw), files, func(id string) ([]byte, error) {
		old, _, err := cl.Repositories.RawBlobContent(repo.Slug(), id)
		if err != nil {
			return nil, g.mapErr(http.MethodGet, fmt.Sprintf("/projects/%s/repository/blobs/%s/raw", g.projectPath(repo), id), err)
		}
		return old, nil
	}, func(from, to string) (bool, error) {
		refs := mr.DiffRefs
		if refs.BaseSha == "" || refs.HeadSha == "" { // an empty name is the default branch
			return false, Unverifiable("could-not-check: GitLab does not say between which commits the change is", nil)
		}
		before, err := g.glTreeEntry(cl, repo, refs.BaseSha, from)
		if err != nil {
			return false, err
		}
		after, err := g.glTreeEntry(cl, repo, refs.HeadSha, to)
		if err != nil {
			return false, err
		}
		return before.ID == after.ID, nil
	})
	if err != nil {
		return "", err
	}
	if lacks != "" {
		return "", Unverifiable(fmt.Sprintf("could-not-check: GET %s gave only a part of the diff: %s", path, lacks), nil)
	}
	return string(raw), nil
}

// --- Writes ---

// gitlabCreateMRAttempts / gitlabCreateMRRetryDelay bound the same-identity retry
// CreateDraftChange applies to ONE specifically identified transient condition — GitLab
// answering "source branch does not exist" on the create-MR call immediately after a
// successful push (issue #1415). GitLab's post-push branch visibility is not always
// instantaneous on self-managed/CE setups: the ref is written and readable through Git and
// the branches API, yet the merge-request create can briefly still not see it and reject
// with a 400. The retry backs off exponentially from gitlabCreateMRRetryDelay (2s, 4s, 8s,
// 16s), so the whole window is gitlabCreateMRMaxWait — 30s, tens of seconds, well under a
// scan pass — and never an unbounded loop. Issue #6281 widened the window from 4s: a
// reporter's create still saw the branch absent after the push yet succeeded about a minute
// later. These bound ONLY that condition; see the guard in the loop below — no other 400 is
// ever retried.
const (
	gitlabCreateMRAttempts   = 5
	gitlabCreateMRRetryDelay = 2 * time.Second
	gitlabCreateMRMaxWait    = 30 * time.Second
)

// gitlabCreateMRBackoff is the wait before create attempt `attempt`+1, after `attempt`
// attempts have failed with the transient condition: gitlabCreateMRRetryDelay doubled per
// failed attempt. Summed over attempts 1..gitlabCreateMRAttempts-1 it is
// gitlabCreateMRMaxWait (TestGLCreateMRKeyedGivesUp pins both).
func gitlabCreateMRBackoff(attempt int) time.Duration {
	return gitlabCreateMRRetryDelay << (attempt - 1)
}

// reGitLabKeyedMissingSource matches the client library's rendering of GitLab's
// FIELD-KEYED validation body for this condition, `{"message":{"source_branch":["does not
// exist"]}}`, which renders as `{message: {source_branch: [does not exist]}}` (issue #6281).
// The `[^\]]*` keeps the match inside the source_branch key's own message list, so a
// "does not exist" that belongs to another key (target_branch) never satisfies it.
var reGitLabKeyedMissingSource = lazyRegexp(`\{source_branch: \[[^\]]*does not exist`)

// gitlabIsTransientMissingSourceBranch reports whether err is GitLab's transient
// "source branch does not exist" refusal on the create-MR endpoint immediately after a
// push (issue #1415) — the ONE 400 CreateDraftChange retries.
//
// It is deliberately NARROW. It matches only a 400 (never a 401/403/404/409/5xx) whose
// preserved forge body (ForgeAPIError.Body, populated by mapErr since #1415) says the SOURCE
// branch does not exist, in either of GitLab's two spellings:
//   - the sentence form `{"message":["Source branch \"<name>\" does not exist"]}` — the body
//     names BOTH "source branch" and "does not exist";
//   - the field-keyed validation form `{"message":{"source_branch":["does not exist"]}}`
//     (issue #6281) — "does not exist" inside the source_branch key's own list. Matching only
//     the sentence form left the retry dead for this shape, the one a reporter's GitLab sent.
//
// A genuine validation 400 (a duplicate MR, a missing TARGET branch, a malformed field)
// carries a DIFFERENT message and is therefore never matched — so this can never widen into
// a retry-on-any-400, which would mask exactly the diagnostic the #1415 body-preservation
// fix exists to surface. The body is required: a 400 that carried no body (empty
// ForgeAPIError.Body) is not this condition and is not retried.
func gitlabIsTransientMissingSourceBranch(err error) bool {
	var ae *ForgeAPIError
	if !errors.As(err, &ae) || ae.Status != http.StatusBadRequest || ae.Body == "" {
		return false
	}
	b := strings.ToLower(ae.Body)
	if strings.Contains(b, "source branch") && strings.Contains(b, "does not exist") {
		return true
	}
	return reGitLabKeyedMissingSource.MatchString(b)
}

// CreateDraftChange opens a merge request as a DRAFT.
//
// GitLab has no draft boolean: draft-ness IS the `Draft:` title prefix, which GitLab parses
// back out into the `draft` field it returns. The prefix is applied only when the caller's
// title does not already carry one, so a caller that spelled it itself does not end up with
// "Draft: Draft: …". Opening as a draft is the frozen property of this seam — it opens
// changes as drafts, never ready.
//
// The create call is retried — bounded, same identity, same request — for the ONE
// specifically identified transient condition of issue #1415: GitLab rejecting the create
// with "source branch does not exist" right after this desk's own successful push, its
// post-push branch visibility not yet converged. Every OTHER error, including every other
// 400, is surfaced on the first response with GitLab's own body preserved (#1415) — never
// retried. Exhausting the bounded attempts on the transient condition is itself a
// could-not-check (clause C4), reported as one; it is never rounded up to a pass.
//
// Every caller reaches this through CreateHeldDraftChange right after creating the source
// branch itself (deskpr's push, deskevidence's side-branch WriteFile), so "just pushed"
// holds for each one. Before every retry the backend reads the open merge requests on the
// source branch (a read, never a write): if one is open, or the read fails, it does NOT
// retry, so a second create can never open a duplicate merge request (issue #6281).
func (g *GitLabForge) CreateDraftChange(repo ForgeRepo, in DraftChangeInput) (*PullRef, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	title := in.Title
	if _, already := gitlabStripDraftPrefix(title); !already {
		title = gitlabDraftPrefix + title
	}
	path := fmt.Sprintf("/projects/%s/merge_requests", g.projectPath(repo))
	opts := &gitlab.CreateMergeRequestOptions{
		Title:        gitlab.Ptr(title),
		Description:  gitlab.Ptr(GitLabText(in.Body)),
		SourceBranch: gitlab.Ptr(in.Head),
		TargetBranch: gitlab.Ptr(in.Base),
	}
	var mr *gitlab.MergeRequest
	for attempt := 1; ; attempt++ {
		var cerr error
		mr, _, cerr = cl.MergeRequests.CreateMergeRequest(repo.Slug(), opts)
		if cerr == nil {
			break
		}
		mapped := g.mapErr(http.MethodPost, path, cerr)
		if gitlabIsTransientMissingSourceBranch(mapped) && attempt < gitlabCreateMRAttempts {
			g.gitlabSleep(gitlabCreateMRBackoff(attempt))
			// Duplicate guard: a create retried while a merge request is already open on
			// this source branch could open a second one. Read first; retry only on a clean
			// "none open". A failed read is not a clean "none" — stop, never retry blind.
			existing, lerr := g.OpenChangeForBranch(repo, in.Head)
			if lerr != nil {
				return nil, Unverifiable(fmt.Sprintf(
					"could-not-check: POST %s — not retried: could not confirm that no merge request is open on "+
						"source branch %q (%v)", path, StripControl(in.Head), lerr), mapped)
			}
			if existing != nil {
				return nil, Unverifiable(fmt.Sprintf(
					"could-not-check: POST %s — not retried: merge request !%d is already open on source branch %q; this call did not open it and holds no merge-hold on it",
					path, existing.Number, StripControl(in.Head)), mapped)
			}
			continue
		}
		if gitlabIsTransientMissingSourceBranch(mapped) {
			// The bounded retry gave up: GitLab still could not see the branch this desk
			// pushed. That is could-not-check (the push landed, the create could not be
			// confirmed), never a pass — surfaced as one, naming the exhausted window.
			return nil, Unverifiable(fmt.Sprintf(
				"could-not-check: POST %s — GitLab still reported source branch %q absent after %d attempts over %s "+
					"following a successful push (post-push branch visibility did not converge)",
				path, StripControl(in.Head), gitlabCreateMRAttempts, gitlabCreateMRMaxWait), mapped)
		}
		return nil, mapped
	}
	if !mr.Draft {
		// The prefix is the only draft mechanism; if GitLab did not read it back as a
		// draft, the change is OPEN FOR REVIEW when it was meant to be a draft. Refuse
		// rather than hand back a ref that misrepresents the change's state.
		return nil, Unverifiable(fmt.Sprintf(
			"could-not-check: created merge request !%d in %s did not come back marked draft (title %q) — "+
				"the Draft: prefix is GitLab's only draft mechanism and it did not take",
			mr.IID, repo.Slug(), StripControl(mr.Title)), nil)
	}
	return &PullRef{
		Number: int(mr.IID),
		NodeID: gitlabNodeID(repo, int(mr.IID)),
		URL:    mr.WebURL,
	}, nil
}

// PostComment posts a note on an issue or merge request.
//
// GitLab has no shared comments endpoint: notes live under `/issues/:iid/notes` or
// `/merge_requests/:iid/notes`, so the kind must be resolved before the write. It is
// resolved by GetIssue, which carries the both-kinds-exist refusal — deliberately, because
// posting a comment at the wrong object is exactly the failure that ambiguity produces.
// The reference it returns carries the note's numeric id and the opaque id EditComment
// takes. It carries NO url: GitLab's notes API publishes no per-note location, and composing
// one would be this tree inventing an address the forge never asserted (see Comment.URL).
func (g *GitLabForge) PostComment(repo ForgeRepo, number int, body string) (*CommentRef, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	kind, err := g.getIssue(repo, number)
	if err != nil {
		return nil, err
	}
	if kind.IsPullRequest {
		path := fmt.Sprintf("/projects/%s/merge_requests/%d/notes", g.projectPath(repo), number)
		note, _, perr := cl.Notes.CreateMergeRequestNote(repo.Slug(), int64(number),
			&gitlab.CreateMergeRequestNoteOptions{Body: gitlab.Ptr(GitLabText(body))})
		if perr != nil {
			return nil, g.mapErr(http.MethodPost, path, perr)
		}
		return &CommentRef{ID: gitlabNoteID(repo, number, note.ID), DatabaseID: note.ID}, nil
	}
	path := fmt.Sprintf("/projects/%s/issues/%d/notes", g.projectPath(repo), number)
	note, _, perr := cl.Notes.CreateIssueNote(repo.Slug(), int64(number),
		&gitlab.CreateIssueNoteOptions{Body: gitlab.Ptr(GitLabText(body))})
	if perr != nil {
		return nil, g.mapErr(http.MethodPost, path, perr)
	}
	// An ISSUE note's id is deliberately NOT wrapped in a merge-request-shaped opaque id:
	// EditComment addresses merge-request notes, and handing back an id that would route an
	// edit at the wrong endpoint is worse than handing back none. The numeric id is reported
	// so the write is still answerable.
	return &CommentRef{DatabaseID: note.ID}, nil
}

// PostCommentTyped posts a note on the object of the STATED kind — issue notes for
// TargetIssue, merge-request notes for TargetChange — with no resolving read. It is the
// write half of GetIssueTyped: PostComment resolves the kind through GetIssue and so
// cannot post at a number that carries both an issue and a merge request; this one takes
// the kind from the caller and routes on it alone. The returned reference follows
// PostComment's rule per kind (a merge-request note carries the opaque editable id, an
// issue note only its numeric id). An unknown kind is refused rather than defaulted.
func (g *GitLabForge) PostCommentTyped(repo ForgeRepo, number int, kind TargetKind, body string) (*CommentRef, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	switch kind {
	case TargetIssue:
		path := fmt.Sprintf("/projects/%s/issues/%d/notes", g.projectPath(repo), number)
		note, _, perr := cl.Notes.CreateIssueNote(repo.Slug(), int64(number),
			&gitlab.CreateIssueNoteOptions{Body: gitlab.Ptr(GitLabText(body))})
		if perr != nil {
			return nil, g.mapErr(http.MethodPost, path, perr)
		}
		return &CommentRef{DatabaseID: note.ID}, nil
	case TargetChange:
		path := fmt.Sprintf("/projects/%s/merge_requests/%d/notes", g.projectPath(repo), number)
		note, _, perr := cl.Notes.CreateMergeRequestNote(repo.Slug(), int64(number),
			&gitlab.CreateMergeRequestNoteOptions{Body: gitlab.Ptr(GitLabText(body))})
		if perr != nil {
			return nil, g.mapErr(http.MethodPost, path, perr)
		}
		return &CommentRef{ID: gitlabNoteID(repo, number, note.ID), DatabaseID: note.ID}, nil
	}
	return nil, Refused(fmt.Sprintf("refused: PostCommentTyped: unknown target kind %q for %s#%d", string(kind), repo.Slug(), number))
}

// PostReview submits a head-pinned verdict on a merge request.
//
// GitHub's review is ONE atomic call carrying a body, a verdict and the reviewed commit.
// GitLab splits all three apart: an approval is a separate endpoint, it carries no body, and
// there is no "request changes" verdict at all. This backend therefore composes the verdict,
// and the ORDER is the safety property:
//
//	the note (the reasoning) is posted FIRST, the approval second.
//
// Either half can fail. Note-then-approve fails to "a verdict comment with no approval",
// which grants nothing and is visible to a human. Approve-then-note would fail to "an
// approval with no stated reasoning" — a merge-enabling grant with its justification
// missing. Only one of those two is safe to fail into.
//
// The verbs map as:
//
//   - APPROVE         → note (when a body is given) + POST /approve, pinned with `sha`.
//     GitLab VALIDATES that sha against the MR head server-side and
//     rejects a mismatch, so the head-pin is enforced by the forge, not
//     merely asserted by us — strictly stronger than GitHub's commit_id,
//     which is recorded rather than checked.
//   - REQUEST_CHANGES → note + revoke this actor's own approval. GitLab has no
//     changes-requested verdict; the closest true statement is "this
//     reviewer's approval does not stand at this head", which is what
//     unapprove records. A 404 from unapprove means there was no approval
//     to revoke — already the desired state, so it is not an error.
//   - COMMENT         → note only.
//
// An unrecognised event is REFUSED. Silently degrading an unknown verb to a comment would
// turn a failed approval into a successful-looking no-op.
func (g *GitLabForge) PostReview(repo ForgeRepo, number int, in ReviewInput) error {
	cl, err := g.client()
	if err != nil {
		return err
	}
	event := strings.ToUpper(strings.TrimSpace(in.Event))
	switch event {
	case "APPROVE", "REQUEST_CHANGES", "COMMENT":
	default:
		return Refused(fmt.Sprintf("unsupported review event %q — expected APPROVE, REQUEST_CHANGES or COMMENT",
			StripControl(in.Event)))
	}
	proj := g.projectPath(repo)

	if in.Body != "" {
		notePath := fmt.Sprintf("/projects/%s/merge_requests/%d/notes", proj, number)
		_, _, nerr := cl.Notes.CreateMergeRequestNote(repo.Slug(), int64(number),
			&gitlab.CreateMergeRequestNoteOptions{Body: gitlab.Ptr(GitLabText(in.Body))})
		if nerr != nil {
			return g.mapErr(http.MethodPost, notePath, nerr)
		}
	}

	switch event {
	case "APPROVE":
		path := fmt.Sprintf("/projects/%s/merge_requests/%d/approve", proj, number)
		var opt *gitlab.ApproveMergeRequestOptions
		if in.HeadSHA != "" {
			opt = &gitlab.ApproveMergeRequestOptions{SHA: gitlab.Ptr(in.HeadSHA)}
		}
		_, _, aerr := cl.MergeRequestApprovals.ApproveMergeRequest(repo.Slug(), int64(number), opt)
		mapped := g.mapErr(http.MethodPost, path, aerr)
		if mapped == nil || !isForgeUnauthorized(mapped) {
			return mapped
		}
		return g.classifyApprove401(cl, repo, number, path, mapped, in.Report)
	case "REQUEST_CHANGES":
		path := fmt.Sprintf("/projects/%s/merge_requests/%d/unapprove", proj, number)
		_, uerr := cl.MergeRequestApprovals.UnapproveMergeRequest(repo.Slug(), int64(number))
		if uerr != nil {
			mapped := g.mapErr(http.MethodPost, path, uerr)
			if IsForgeNotFound(mapped) {
				// Nothing to revoke — the post-condition ("this reviewer does not approve
				// at this head") already holds.
				return nil
			}
			return mapped
		}
		return nil
	default: // COMMENT
		if in.Body == "" {
			return Refused("a COMMENT review with an empty body would post nothing")
		}
		return nil
	}
}

// isForgeUnauthorized reports whether err is a 401 from the forge REST layer. It unwraps,
// so a ForgeAPIError nested in a DeskError is still recognised.
func isForgeUnauthorized(err error) bool {
	var ae *ForgeAPIError
	return errors.As(err, &ae) && ae.Status == http.StatusUnauthorized
}

// classifyApprove401 decides what a 401 from POST /merge_requests/:iid/approve MEANS,
// because on that one route GitLab overloads the status (#1106).
//
// The approve endpoint answers `unauthorized!` — HTTP 401 with an EMPTY body — whenever the
// acting user "cannot approve" the merge request, and that predicate is true for a user who
// has ALREADY approved it, not only for a rejected credential. Measured on a live instance:
// the same token answered 200 on `GET /user`, `GET /personal_access_tokens/self` (active,
// unrevoked, scope `api`) and `GET /merge_requests/:iid/approvals` (`approved_by` naming the
// acting user) within seconds of the approve route's bodyless 401. There is no `message`
// field to read, so the generic 401 handler owned the case by default and sent an operator
// off to rotate a healthy token while the verdict it wanted was already in force.
//
// The credential story is disprovable with reads this backend can make, so it is disproved
// rather than assumed. In order:
//
//  1. `GET /user` — who is the token? A 401 HERE confirms the credential really is rejected:
//     the original refusal stands, with the confirming endpoint named. Any other failure is
//     could-not-check for the classification, and the approve 401 stays a refusal — an
//     instrument that could not look has not cleared anything (clause C4).
//  2. `GET /merge_requests/:iid/approvals` — who has approved? A 401 here is the credential
//     again; any other failure is could-not-check, as above.
//  3. Acting user present in `approved_by` → the approval already stands. That is the
//     post-condition an APPROVE asks for, so the write is a SUCCESS: nil is returned and the
//     note goes to in.Report, naming the endpoint that answered 401 and the one that proved
//     the approval. The verdict NOTE (the reasoning) was posted above regardless, so the
//     body-bearing half of the verdict took its ordinary path.
//  4. Acting user absent → the credential is valid but the user is not an eligible approver
//     on this merge request (an author or committer where self-approval is disabled, a role
//     below Developer, or an approver set that excludes it). Still fail-closed — the verdict
//     did NOT land — but the refusal names the eligibility gate and the acting identity, not
//     the credential, so nobody rotates a healthy token.
//
// Whether an approval that stands is "at this head" is the read path's question
// (ReviewsAtHead pins it via the project's reset-on-push policy), not this one's; the caller
// has already asserted the reviewed head is the merge request's current head before posting.
func (g *GitLabForge) classifyApprove401(cl *gitlab.Client, repo ForgeRepo, number int,
	approvePath string, approveErr error, report func(string)) error {
	proj := g.projectPath(repo)
	const userPath = "/user"
	// The cause every refusal below wraps is the approve route's bare *ForgeAPIError — so
	// IsForge*/errors.As classification still sees "POST …/approve → 401" — and NOT the
	// mapped DeskError, whose rendered chain would re-attach the "credential rejected"
	// diagnosis this function exists to disprove.
	var cause error = approveErr
	var fae *ForgeAPIError
	if errors.As(approveErr, &fae) {
		cause = fae
	}
	me, _, uerr := cl.Users.CurrentUser()
	if uerr != nil {
		umapped := g.mapErr(http.MethodGet, userPath, uerr)
		if isForgeUnauthorized(umapped) {
			return Unverifiable(fmt.Sprintf("could-not-check: POST %s — %s (confirmed: GET %s also returned HTTP 401)",
				approvePath, gitlabStatusReason(http.StatusUnauthorized), userPath), cause)
		}
		return Unverifiable(fmt.Sprintf("could-not-check: POST %s returned HTTP 401, and whether that is a rejected "+
			"credential or an approval that already stands could not be classified: %s", approvePath, umapped.Error()),
			cause)
	}
	if me == nil {
		return Unverifiable(fmt.Sprintf("could-not-check: POST %s returned HTTP 401, and whether that is a rejected "+
			"credential or an approval that already stands could not be classified: GET %s returned no user",
			approvePath, userPath), cause)
	}

	approvalsPath := fmt.Sprintf("/projects/%s/merge_requests/%d/approvals", proj, number)
	approvals, _, aerr := cl.MergeRequests.GetMergeRequestApprovals(repo.Slug(), int64(number))
	if aerr != nil {
		amapped := g.mapErr(http.MethodGet, approvalsPath, aerr)
		if isForgeUnauthorized(amapped) {
			return Unverifiable(fmt.Sprintf("could-not-check: POST %s — %s (confirmed: GET %s also returned HTTP 401)",
				approvePath, gitlabStatusReason(http.StatusUnauthorized), approvalsPath), cause)
		}
		return Unverifiable(fmt.Sprintf("could-not-check: POST %s returned HTTP 401, and whether that is a rejected "+
			"credential or an approval that already stands could not be classified: %s", approvePath, amapped.Error()),
			cause)
	}
	who := fmt.Sprintf("%s (id %d)", StripControl(me.Username), me.ID)
	if approvals != nil {
		for _, a := range approvals.ApprovedBy {
			if a == nil || a.User == nil {
				continue
			}
			if a.User.ID == me.ID {
				if report != nil {
					report(fmt.Sprintf("already approved by %s — POST %s answered HTTP 401 because this identity's "+
						"approval already stands (GET %s lists it in approved_by); the credential is valid and "+
						"nothing was re-posted", who, approvePath, approvalsPath))
				}
				return nil
			}
		}
	}
	return Unverifiable(fmt.Sprintf("could-not-check: POST %s — not an eligible approver (HTTP 401): the credential "+
		"is valid (GET %s answered 200 as %s) and GET %s does not list that user in approved_by, so the instance "+
		"refuses this user's approval on this merge request (self-approval by an author or committer, a role below "+
		"Developer, or an approver set that excludes it) — rotating the token will not change this",
		approvePath, userPath, who, approvalsPath), cause)
}

// --- Merge-hold marker thread (the forge-gitlab merge-hold brief) ---
//
// GitLab enforces, on every tier, that a merge request carrying an unresolved discussion
// thread cannot be merged (`only_allow_merge_if_all_discussions_are_resolved`). This backend
// makes a resolvable discussion thread the desk's own merge hold, over the Discussions API:
// one thread per change, found again by the FIXED first line of its marker note rather than
// by a locally-kept id, so a read never has to trust a caller's memory of which discussion is
// the desk's own.

// mergeHoldMarkerBody is the marker note's body, VERBATIM — the first line every read matches
// on to find the desk's own thread among any human ones the change may also carry.
const mergeHoldMarkerBody = "assay-merge-hold: review pending — released by the reviewer's approve verdict at the current head"

// mergeHoldReleasedMarker and mergeHoldRearmedMarker are the first lines of the two reply
// shapes SetMergeHold posts. ReadMergeHold matches on these exactly, so the wire text here and
// the text SetMergeHold renders below must never drift apart.
const (
	mergeHoldReleasedMarker = "assay-merge-hold: released"
	mergeHoldRearmedMarker  = "assay-merge-hold: re-armed"
	mergeHoldHeadPrefix     = "Head: "
)

// mergeHoldReleasedHead extracts the full sha off a RELEASED reply's second line, the shape
// SetMergeHold renders (see below). ok is false for anything else — a reply that is not a
// released marker, or one whose second line does not carry the `Head: ` prefix, which a
// caller reads as "this resolved thread names no head" rather than guessing one.
func mergeHoldReleasedHead(body string) (string, bool) {
	lines := strings.SplitN(body, "\n", 3)
	if len(lines) < 2 || strings.TrimSpace(lines[0]) != mergeHoldReleasedMarker {
		return "", false
	}
	line := strings.TrimSpace(lines[1])
	if !strings.HasPrefix(line, mergeHoldHeadPrefix) {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(line, mergeHoldHeadPrefix)), true
}

// OpenMergeHold opens the marker discussion on a newly created change. The thread must come
// back RESOLVABLE (`notes[0].resolvable: true`) — a plain note would never block the merge
// button, which is the whole point of this op — so a discussion that comes back otherwise is
// a could-not-check refusal naming the change, not a silent success.
func (g *GitLabForge) OpenMergeHold(repo ForgeRepo, number int) (string, error) {
	cl, err := g.client()
	if err != nil {
		return "", err
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d/discussions", g.projectPath(repo), number)
	disc, _, derr := cl.Discussions.CreateMergeRequestDiscussion(repo.Slug(), int64(number),
		&gitlab.CreateMergeRequestDiscussionOptions{Body: gitlab.Ptr(GitLabText(mergeHoldMarkerBody))})
	if derr != nil {
		return "", g.mapErr(http.MethodPost, path, derr)
	}
	if len(disc.Notes) == 0 || !disc.Notes[0].Resolvable {
		return "", Unverifiable(fmt.Sprintf(
			"could-not-check: the merge-hold marker thread opened on !%d in %s came back NOT resolvable — "+
				"the server cannot block the merge on it, so the gate this op exists to provide is not armed",
			number, repo.Slug()), nil)
	}
	return disc.ID, nil
}

// ReadMergeHold walks the change's discussions to find the desk's own marker thread (by its
// FIXED first line) and reports its state. Absent entirely is a real answer (MergeHoldAbsent),
// not an error — the same three-state discipline every other read on this seam holds to.
func (g *GitLabForge) ReadMergeHold(repo ForgeRepo, number int) (*MergeHold, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d/discussions", g.projectPath(repo), number)
	opt := &gitlab.ListMergeRequestDiscussionsOptions{ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage, Page: 1}}
	var read listRead
	for page := 1; page <= gitlabMaxNotePage; page++ {
		opt.Page = int64(page)
		discs, resp, derr := cl.Discussions.ListMergeRequestDiscussions(repo.Slug(), int64(number), opt)
		if derr != nil {
			return nil, g.mapErr(http.MethodGet, path, derr)
		}
		for _, d := range discs {
			if d == nil || len(d.Notes) == 0 || d.Notes[0] == nil {
				continue
			}
			marker := d.Notes[0]
			if strings.TrimSpace(marker.Body) != mergeHoldMarkerBody {
				continue
			}
			if !marker.Resolved {
				return &MergeHold{State: MergeHoldUnresolved, ID: d.ID}, nil
			}
			// The LATEST released reply wins — a thread can be released, re-armed, and
			// released again across its life, and only the most recent release describes
			// the CURRENT state.
			//
			// GitLab does NOT lock a resolved discussion against further replies: any
			// project member with ordinary comment rights (which, on a project where the
			// `Draft:` prefix is just a title string, includes the change's own author) can
			// post a note into an already-resolved thread at any time. So a released-shaped
			// reply's TEXT is never trusted on its own — only a reply AUTHORED BY the actor
			// who actually resolved the discussion (marker.ResolvedBy, the one field GitLab
			// itself sets and only the resolve API can touch) can name the head the hold was
			// released at. This is the same identity check checkMergeHoldApproved already
			// applies to ResolvedBy, extended to the reply the head comes from — otherwise
			// anyone with comment rights forges "approved at current head" by replying
			// `assay-merge-hold: released\nHead: <their-own-unreviewed-sha>` into a thread a
			// real reviewer resolved earlier. A reply from anyone else is treated exactly
			// like a reply that isn't released-shaped at all: it does not move head.
			head := ""
			for _, n := range d.Notes[1:] {
				if n == nil {
					continue
				}
				h, ok := mergeHoldReleasedHead(n.Body)
				if !ok {
					continue
				}
				if !SameActor(n.Author.Username, marker.ResolvedBy.Username) {
					continue
				}
				head = h
			}
			return &MergeHold{
				State:      MergeHoldResolved,
				ID:         d.ID,
				ResolvedBy: marker.ResolvedBy.Username,
				Head:       head,
			}, nil
		}
		if last, err := read.ends(resp, len(discs), gitlabPerPage); err != nil {
			return nil, err
		} else if last {
			break
		}
	}
	if err := cut(read.whole); err != nil {
		return nil, err
	}
	return &MergeHold{State: MergeHoldAbsent}, nil
}

// SetMergeHold releases or re-arms the change's marker thread, finding it the same way
// ReadMergeHold does (never by a caller-supplied id, so a stale local id can never address the
// wrong thread). A change with no marker thread at all cannot be released or re-armed — a
// could-not-check refusal naming the change, never a silent no-op.
//
// THE WRITE ORDER IS THE SAFETY PROPERTY, mirroring PostReview's own note-then-approve
// reasoning (see its doc comment) but in the direction each half's failure should fail safe:
//
//   - RELEASE (Resolved:true) posts the reply FIRST, then resolves the discussion. Releasing
//     is the direction that WEAKENS the server-side gate, so if only the reply lands, the
//     gate stays UP (thread still unresolved) — a visible half-success, never a merge hold
//     silently lifted with no recorded head.
//   - RE-ARM (Resolved:false) un-resolves the discussion FIRST, then posts the reply. Re-arming
//     is the direction that TIGHTENS the gate, so if only the un-resolve lands, the gate is
//     already back up — the missing reply is a cosmetic loss, never a safety one.
func (g *GitLabForge) SetMergeHold(repo ForgeRepo, number int, in MergeHoldUpdate) error {
	cl, err := g.client()
	if err != nil {
		return err
	}
	proj := g.projectPath(repo)
	hold, herr := g.ReadMergeHold(repo, number)
	if herr != nil {
		return herr
	}
	switch hold.State {
	case MergeHoldAbsent:
		return Refused(fmt.Sprintf(
			"!%d in %s carries no merge-hold marker thread to release or re-arm — OpenMergeHold never ran, "+
				"or the change predates this control", number, repo.Slug()))
	case MergeHoldNotApplicable:
		return ErrMergeHoldNotApplicable
	}
	notePath := fmt.Sprintf("/projects/%s/merge_requests/%d/discussions/%s/notes", proj, number, hold.ID)
	resolvePath := fmt.Sprintf("/projects/%s/merge_requests/%d/discussions/%s", proj, number, hold.ID)
	if in.Resolved {
		head := strings.TrimSpace(in.Head)
		if head == "" {
			return Refused("SetMergeHold: releasing a merge-hold requires a non-empty Head")
		}
		body := mergeHoldReleasedMarker + "\n" + mergeHoldHeadPrefix + head
		if _, _, nerr := cl.Discussions.AddMergeRequestDiscussionNote(repo.Slug(), int64(number), hold.ID,
			&gitlab.AddMergeRequestDiscussionNoteOptions{Body: gitlab.Ptr(GitLabText(body))}); nerr != nil {
			return g.mapErr(http.MethodPost, notePath, nerr)
		}
		if _, _, rerr := cl.Discussions.ResolveMergeRequestDiscussion(repo.Slug(), int64(number), hold.ID,
			&gitlab.ResolveMergeRequestDiscussionOptions{Resolved: gitlab.Ptr(true)}); rerr != nil {
			return Unverifiable(fmt.Sprintf(
				"could-not-check: the released reply posted on !%d in %s's merge-hold thread, but resolving "+
					"the thread failed — the server-side gate is still UP with a reply recorded that claims "+
					"otherwise: %v", number, repo.Slug(), g.mapErr(http.MethodPut, resolvePath, rerr)), rerr)
		}
		return nil
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return Refused("SetMergeHold: re-arming a merge-hold requires a non-empty Reason")
	}
	if _, _, rerr := cl.Discussions.ResolveMergeRequestDiscussion(repo.Slug(), int64(number), hold.ID,
		&gitlab.ResolveMergeRequestDiscussionOptions{Resolved: gitlab.Ptr(false)}); rerr != nil {
		return g.mapErr(http.MethodPut, resolvePath, rerr)
	}
	body := mergeHoldRearmedMarker + "\n" + reason
	if _, _, nerr := cl.Discussions.AddMergeRequestDiscussionNote(repo.Slug(), int64(number), hold.ID,
		&gitlab.AddMergeRequestDiscussionNoteOptions{Body: gitlab.Ptr(GitLabText(body))}); nerr != nil {
		return Unverifiable(fmt.Sprintf(
			"could-not-check: !%d in %s's merge-hold thread was re-armed (the server-side gate is back up), "+
				"but posting the re-arm reply failed — the state is correct, its record is not: %v",
			number, repo.Slug(), g.mapErr(http.MethodPost, notePath, nerr)), nerr)
	}
	return nil
}

// CheckSuitesAtHead answers the EMPTY set: GitLab has no check-suite container. A pipeline's
// queued or running jobs are already jobs in ChecksAtHead's rollup, and a pipeline at the head
// is published there as the `pipeline` status, so nothing the merge gate waits on hides
// behind a run-less container the way a GitHub suite can. No request is issued.
func (g *GitLabForge) CheckSuitesAtHead(repo ForgeRepo, sha string) (*CheckSuitesAtHead, error) {
	return &CheckSuitesAtHead{}, nil
}

// MarkReadyForReview clears the `Draft:` prefix — GitLab's only ready transition.
//
// The nodeID is the opaque id this backend minted (see gitlabNodeIDScheme); anything else is
// refused rather than guessed at. Clearing the prefix needs the CURRENT title, so the MR is
// read first: rewriting the title from a stale copy would silently revert an edit made in
// between.
//
// It is IDEMPOTENT — an MR that is already not a draft returns success without a write.
// GitHub's mutation errors in that case, and the divergence is deliberate: the desk's ready
// verb is a verify-then-retry loop, and turning "already in the desired state" into a
// failure makes a successful flip look like a failed one on the retry. The post-condition
// this operation promises is "the change is not a draft", and that post-condition holds.
func (g *GitLabForge) MarkReadyForReview(nodeID string) error {
	repo, iid, err := parseGitLabNodeID(nodeID)
	if err != nil {
		return err
	}
	cl, cerr := g.client()
	if cerr != nil {
		return cerr
	}
	proj := g.projectPath(repo)
	getPath := fmt.Sprintf("/projects/%s/merge_requests/%d", proj, iid)
	mr, _, gerr := cl.MergeRequests.GetMergeRequest(repo.Slug(), int64(iid), nil)
	if gerr != nil {
		return g.mapErr(http.MethodGet, getPath, gerr)
	}
	stripped, had := gitlabStripDraftPrefix(mr.Title)
	if !had {
		return nil
	}
	if stripped == "" {
		// The title was nothing but the marker. Removing it would leave an MR with an empty
		// title, which GitLab rejects — and inventing one would put words in the author's
		// mouth.
		return Refused(fmt.Sprintf(
			"merge request !%d in %s has no title beyond its draft marker, so clearing the marker would "+
				"leave it untitled — retitle it before flipping it ready", iid, repo.Slug()))
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d", proj, iid)
	updated, _, uerr := cl.MergeRequests.UpdateMergeRequest(repo.Slug(), int64(iid),
		&gitlab.UpdateMergeRequestOptions{Title: gitlab.Ptr(stripped)})
	if uerr != nil {
		return g.mapErr(http.MethodPut, path, uerr)
	}
	if updated.Draft {
		return Unverifiable(fmt.Sprintf(
			"could-not-check: merge request !%d in %s is still marked draft after clearing its title marker",
			iid, repo.Slug()), nil)
	}
	return nil
}

// ConvertToDraft puts the `Draft:` prefix back on a merge request's title, GitLab's only
// draft transition and the inverse of MarkReadyForReview. Its one caller is the post-flip
// backstop (ReadyBackstop); see the interface doc for the ruling that admits it.
//
// Like MarkReadyForReview it reads the CURRENT title first, so a stale copy never reverts an
// edit made in between, and it is idempotent: an MR that is already a draft returns success
// without a write.
func (g *GitLabForge) ConvertToDraft(nodeID string) error {
	repo, iid, err := parseGitLabNodeID(nodeID)
	if err != nil {
		return err
	}
	cl, cerr := g.client()
	if cerr != nil {
		return cerr
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d", g.projectPath(repo), iid)
	mr, _, gerr := cl.MergeRequests.GetMergeRequest(repo.Slug(), int64(iid), nil)
	if gerr != nil {
		return g.mapErr(http.MethodGet, path, gerr)
	}
	if mr.Draft {
		return nil
	}
	updated, _, uerr := cl.MergeRequests.UpdateMergeRequest(repo.Slug(), int64(iid),
		&gitlab.UpdateMergeRequestOptions{Title: gitlab.Ptr("Draft: " + mr.Title)})
	if uerr != nil {
		return g.mapErr(http.MethodPut, path, uerr)
	}
	if !updated.Draft {
		return Unverifiable(fmt.Sprintf(
			"could-not-check: merge request !%d in %s is still not a draft after adding its title marker",
			iid, repo.Slug()), nil)
	}
	return nil
}

// FileIssue files a new issue.
func (g *GitLabForge) FileIssue(repo ForgeRepo, in IssueInput) (*IssueRef, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/projects/%s/issues", g.projectPath(repo))
	iss, _, err := cl.Issues.CreateIssue(repo.Slug(), &gitlab.CreateIssueOptions{
		Title:       gitlab.Ptr(in.Title),
		Description: gitlab.Ptr(GitLabText(in.Body)),
	})
	if err != nil {
		return nil, g.mapErr(http.MethodPost, path, err)
	}
	return &IssueRef{Number: int(iss.IID), URL: iss.WebURL}, nil
}

// CloseIssue closes an issue via `state_event=close`.
//
// GitHub's stateReason (completed / not_planned) has NO GitLab equivalent: GitLab records
// only that an issue is closed. Rather than drop the distinction silently — a caller that
// asked for "not planned" would get a close indistinguishable from "completed" and never
// know — the reason is recorded as a note before the close, so the information survives
// where a human and the API can both still read it. An empty reason writes no note.
func (g *GitLabForge) CloseIssue(repo ForgeRepo, number int, stateReason string) error {
	cl, err := g.client()
	if err != nil {
		return err
	}
	proj := g.projectPath(repo)
	if stateReason != "" {
		notePath := fmt.Sprintf("/projects/%s/issues/%d/notes", proj, number)
		_, _, nerr := cl.Notes.CreateIssueNote(repo.Slug(), int64(number),
			&gitlab.CreateIssueNoteOptions{
				Body: gitlab.Ptr(GitLabText(fmt.Sprintf("closed as: %s", stateReason))),
			})
		if nerr != nil {
			return g.mapErr(http.MethodPost, notePath, nerr)
		}
	}
	path := fmt.Sprintf("/projects/%s/issues/%d", proj, number)
	_, _, uerr := cl.Issues.UpdateIssue(repo.Slug(), int64(number),
		&gitlab.UpdateIssueOptions{StateEvent: gitlab.Ptr("close")})
	return g.mapErr(http.MethodPut, path, uerr)
}

// CloseIssueTyped closes the object of the STATED kind.
//
// This is the mapping CloseIssue cannot make. GitLab numbers issues and merge requests in
// separate sequences and closes them through different endpoints, so CloseIssue — which
// addresses `/issues/:iid` — reaches only one of the two kinds. On a project that carries
// both an issue and a merge request at one number, a caller meaning the merge request would
// have closed the ISSUE: a wrong write, not a failed one. With the kind stated, the close
// goes to that kind's endpoint and nothing else.
//
// The state reason keeps CloseIssue's treatment for an issue (recorded as a note, because
// GitLab has no state-reason field) and is REFUSED for a change rather than dropped.
func (g *GitLabForge) CloseIssueTyped(repo ForgeRepo, number int, kind TargetKind, stateReason string) error {
	if err := requireNoReasonOnChange(repo, number, kind, stateReason); err != nil {
		return err
	}
	if kind == TargetIssue {
		return g.CloseIssue(repo, number, stateReason)
	}
	cl, err := g.client()
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d", g.projectPath(repo), number)
	_, _, uerr := cl.MergeRequests.UpdateMergeRequest(repo.Slug(), int64(number),
		&gitlab.UpdateMergeRequestOptions{StateEvent: gitlab.Ptr("close")})
	return g.mapErr(http.MethodPut, path, uerr)
}

// ReopenIssue reopens an issue via `state_event=reopen` (`PUT /projects/:id/issues/:iid`).
// CloseIssue's inverse, minus the reason note: there is no reason to record on a reopen, and
// GitLab keeps no state-reason field to clear.
func (g *GitLabForge) ReopenIssue(repo ForgeRepo, number int) error {
	cl, err := g.client()
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/projects/%s/issues/%d", g.projectPath(repo), number)
	_, _, uerr := cl.Issues.UpdateIssue(repo.Slug(), int64(number),
		&gitlab.UpdateIssueOptions{StateEvent: gitlab.Ptr("reopen")})
	return g.mapErr(http.MethodPut, path, uerr)
}

// EditChange replaces a merge request's OWN title/description
// (`PUT /projects/:id/merge_requests/:iid`). An empty field is not sent, so a body-only edit
// (deskpr edit's case) leaves the title — and therefore the `Draft:` prefix that IS GitLab's
// draft marker — untouched; a title-only edit leaves the description. Asking to change NEITHER
// is a could-not-check refusal rather than an empty PUT. A caller that DID pass a title passes
// it verbatim (GitLab, not this backend, owns whether that title still reads as a draft).
func (g *GitLabForge) EditChange(repo ForgeRepo, number int, in EditChangeInput) error {
	if in.Title == "" && in.Body == "" {
		return Unverifiable(fmt.Sprintf(
			"could-not-check: EditChange was asked to change neither the title nor the description of %s!%d — "+
				"nothing to write", repo.Slug(), number), nil)
	}
	cl, err := g.client()
	if err != nil {
		return err
	}
	opts := &gitlab.UpdateMergeRequestOptions{}
	if in.Title != "" {
		opts.Title = gitlab.Ptr(in.Title)
	}
	if in.Body != "" {
		opts.Description = gitlab.Ptr(GitLabText(in.Body))
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d", g.projectPath(repo), number)
	_, _, uerr := cl.MergeRequests.UpdateMergeRequest(repo.Slug(), int64(number), opts)
	return g.mapErr(http.MethodPut, path, uerr)
}

// DeleteRef deletes one git ref. This is the mapping that does NOT reach across cleanly, and
// the refusal below is the honest half of it.
//
// GitHub exposes a general git-data ref API (`DELETE /git/refs/<anything>`), so it can delete
// a ref in any namespace. GitLab Community Edition exposes no general ref-delete endpoint at all: the
// Branches API (`DELETE /projects/:id/repository/branches/:branch`, Tier: Free/Premium/
// Ultimate — https://docs.gitlab.com/api/branches/) deletes a BRANCH, and tags have their own
// endpoint. There is no CE endpoint, at any tier, for a ref outside those namespaces.
//
// So this backend serves "heads/<branch>" from the Branches API and REFUSES every other
// namespace as could-not-check, naming the gap. It does not silently succeed, and it does not
// invent a ref-shaped call the instance would answer with an HTML 404 — either would report a
// claim as released when it is still held.
//
// The dispatch claim is the one caller this limit actually bound, and the answer was to move
// the claim rather than to widen the backend: a claim now lives at deskkit.ClaimRefsPrefix,
// INSIDE the branch namespace, so the release round-trips here on the same Free-tier endpoint
// GitHub's git-data delete maps to (the claim-shape decision record of the stream that made it
// carries the decision, the live reads it turns on, and the costs it accepts). The refusal below therefore
// stands unweakened — it is what a caller reaching for a namespace GitLab cannot serve still
// gets — and it now names the claim namespace, because "outside refs/heads" is precisely the
// mistake a caller carrying a pre-move claim ref is making.
func (g *GitLabForge) DeleteRef(repo ForgeRepo, ref string) error {
	clean, err := ValidateRefPath(ref)
	if err != nil {
		return err
	}
	branch, ok := strings.CutPrefix(clean, "heads/")
	if !ok {
		return Unverifiable(fmt.Sprintf(
			"could-not-check: GitLab exposes no general ref-delete endpoint, so DeleteRef cannot serve %q — "+
				"only the \"heads/<branch>\" namespace maps (the Branches API); a ref held outside refs/heads "+
				"has no CE equivalent and is NOT reported released. A dispatch claim belongs at %s<key> "+
				"(deskkit.ClaimRefPath), which IS inside that namespace", ref, ClaimRefsPrefix), nil)
	}
	cl, cerr := g.client()
	if cerr != nil {
		return cerr
	}
	path := fmt.Sprintf("/projects/%s/repository/branches/%s", g.projectPath(repo), url.PathEscape(branch))
	_, derr := cl.Branches.DeleteBranch(repo.Slug(), branch)
	return g.mapErr(http.MethodDelete, path, derr)
}

// RefExists reports whether one git ref is present. It is DeleteRef's read twin, and it reaches
// exactly as far: GitLab CE exposes no general ref API, so the Branches API
// (`GET /projects/:id/repository/branches/:branch`, Tier: Free/Premium/Ultimate) is the only
// ref-existence read there is, and it answers only for the `heads/<branch>` namespace. A ref
// OUTSIDE refs/heads is a could-not-check REFUSAL naming the gap — never a guessed "absent",
// because a backend that reported an unreadable namespace as absent would tell the
// model-capability floor a HELD dispatch claim was released and age its stamp out on no
// evidence. The dispatch claim the one caller reads lives at ClaimRefsPrefix
// ("refs/heads/dispatch/<key>"), INSIDE that namespace, so the live read round-trips here on
// the same Free-tier endpoint GitHub's single-reference read maps to.
//
// A 404 from the Branches API is the ANSWER "the branch/ref is absent" (false, nil) — that is
// the read's whole point; every other non-2xx stays a could-not-check error, so a 403 from a
// token that cannot see branches is never mistaken for a release.
func (g *GitLabForge) RefExists(repo ForgeRepo, ref string) (bool, error) {
	clean, err := ValidateRefPath(ref)
	if err != nil {
		return false, err
	}
	branch, ok := strings.CutPrefix(clean, "heads/")
	if !ok {
		return false, Unverifiable(fmt.Sprintf(
			"could-not-check: GitLab exposes no general ref-existence endpoint, so RefExists cannot serve %q — "+
				"only the \"heads/<branch>\" namespace maps (the Branches API); a ref held outside refs/heads "+
				"has no CE equivalent and is NOT reported absent. A dispatch claim belongs at %s<key> "+
				"(deskkit.ClaimRefPath), which IS inside that namespace", ref, ClaimRefsPrefix), nil)
	}
	cl, cerr := g.client()
	if cerr != nil {
		return false, cerr
	}
	path := fmt.Sprintf("/projects/%s/repository/branches/%s", g.projectPath(repo), url.PathEscape(branch))
	_, _, gerr := cl.Branches.GetBranch(repo.Slug(), branch)
	if gerr != nil {
		mapped := g.mapErr(http.MethodGet, path, gerr)
		if IsForgeNotFound(mapped) {
			return false, nil
		}
		return false, mapped
	}
	return true, nil
}

// MatchingRefs is a could-not-check on GitLab: CE exposes no general ref-LISTING endpoint that
// enumerates arbitrary refs by prefix (the Branches and Tags APIs list only branches and tags,
// not the `refs/dispatch/*` custom namespace a dispatch claim family occupies), so it cannot be
// answered here and is NEVER a guessed empty list — an empty result would age a HELD review-claim
// family out on no evidence. Its one consumer (cmd/deskpost's review-lane claimLiveness) resolves
// this to ClaimLivenessUnknown, which leaves the stamp standing; and deskpost refuses a
// GitLab-resolved repo before that path in any case, so this branch is the fail-safe backstop, not
// a live path. The symmetric twin of RefExists's GitLab limit above.
func (g *GitLabForge) MatchingRefs(repo ForgeRepo, refPrefix string) ([]string, error) {
	return nil, Unverifiable(fmt.Sprintf(
		"could-not-check: GitLab exposes no general ref-listing endpoint, so MatchingRefs cannot enumerate refs "+
			"under %q — only branches and tags list (the Branches/Tags APIs), not the %s* claim namespace; a "+
			"prefix listing there has no CE equivalent and is NOT reported empty", refPrefix, DispatchClaimActiveRefsPrefix), nil)
}

// The single-forge public-repo-gate adapter that used to live here (adapting *GitLabForge
// alone to the public-repo gate's RepoInfoFetcher signature) is retired (assay#1066): it is
// superseded by the generic ForgeRepoInfoFetcher (repovis.go), which wraps WHICHEVER backend
// the caller already resolved — GitHubForge, GitLabForge, or a test fake — instead of a
// second, forge-specific type each command site would have to know to pick. No production
// caller constructs a single-forge fetcher any more; see deskpr, deskreply and deskevidence,
// which all route the gate's visibility read through the backend already resolved beside it.

// ListLabelEvents returns the merge request's label-application events with the user that
// applied each one.
//
// GitLab's RESOURCE LABEL EVENTS endpoint is the exact analog of the GitHub timeline read
// this replaces: it records add/remove per label with the acting user, which is the one fact
// the model-capability floor needs and the label LIST cannot give. Both add and remove
// events are retained so a removed application cannot remain standing provenance.
//
// An event whose label GitLab has since DELETED comes back with an empty label name (the
// documented shape: the event survives, the label record does not). It is dropped rather than
// emitted as an unnamed attestation, because a stamp nobody can name attests to nothing.
func (g *GitLabForge) ListLabelEvents(repo ForgeRepo, number int) ([]LabelEvent, error) {
	out, complete, err := g.labelEventsWalk(repo, number, false, false)
	if err != nil {
		return nil, err
	}
	if !complete {
		return nil, fmt.Errorf("label timeline exceeded page bound")
	}
	return out, nil
}

func (g *GitLabForge) ListIssueLabelEvents(repo ForgeRepo, number int) ([]LabelEvent, error) {
	out, complete, err := g.labelEventsWalk(repo, number, true, false)
	if err != nil {
		return nil, err
	}
	if !complete {
		return nil, fmt.Errorf("label timeline exceeded page bound")
	}
	return out, nil
}

// IssueLabelHistory (op 64) is the issue's whole label history with the page bound REPORTED
// (Complete=false) and the events of a DELETED label KEPT: GitLab keeps such an event and stops
// naming the label, and ListIssueLabelEvents drops it. The unnamed event is returned with an
// empty Name so a consumer can tell "an event the forge no longer names" from "no event".
func (g *GitLabForge) IssueLabelHistory(repo ForgeRepo, number int) (*LabelHistory, error) {
	out, complete, err := g.labelEventsWalk(repo, number, true, true)
	if err != nil {
		return nil, err
	}
	return &LabelHistory{Events: out, Complete: complete}, nil
}

// labelEventsWalk reads a merge request's (issue=false) or an issue's (issue=true) resource
// label events, add and remove only. keepUnnamed keeps an event whose label has been deleted
// (empty name); the existing reads pass false. The bool is false when the page bound was hit
// with the forge still advertising a next page.
func (g *GitLabForge) labelEventsWalk(repo ForgeRepo, number int, issue, keepUnnamed bool) ([]LabelEvent, bool, error) {
	cl, err := g.client()
	if err != nil {
		return nil, false, err
	}
	kind := "merge_requests"
	if issue {
		kind = "issues"
	}
	path := fmt.Sprintf("/projects/%s/%s/%d/resource_label_events", g.projectPath(repo), kind, number)
	var out []LabelEvent
	var read listRead
	for page := 1; page <= gitlabMaxNotePage; page++ {
		opt := &gitlab.ListLabelEventsOptions{
			ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)},
		}
		var (
			chunk []*gitlab.LabelEvent
			resp  *gitlab.Response
			lerr  error
		)
		if issue {
			chunk, resp, lerr = cl.ResourceLabelEvents.ListIssueLabelEvents(repo.Slug(), int64(number), opt)
		} else {
			chunk, resp, lerr = cl.ResourceLabelEvents.ListMergeRequestsLabelEvents(repo.Slug(), int64(number), opt)
		}
		if lerr != nil {
			return nil, false, g.mapErr(http.MethodGet, path, lerr)
		}
		for _, e := range chunk {
			if e == nil || (e.Action != "add" && e.Action != "remove") {
				continue
			}
			if !keepUnnamed && strings.TrimSpace(e.Label.Name) == "" {
				continue
			}
			out = append(out, LabelEvent{Name: e.Label.Name, AppliedBy: e.User.Username, AppliedByID: e.User.ID, CreatedAt: gitlabTime(e.CreatedAt), Removed: e.Action == "remove"})
		}
		if last, err := read.ends(resp, len(chunk), gitlabPerPage); err != nil {
			return out, false, nil
		} else if last {
			return out, true, nil
		}
	}
	return out, false, nil
}

// gitlabNoteIDScheme prefixes the opaque comment id this backend mints. Like
// gitlabNodeIDScheme it carries the coordinates the update endpoint needs — project, MR iid
// and note id — because GitLab's note update is addressed by all three while the interface's
// EditComment takes only an opaque id. The shape is legible on purpose:
// `gitlab:<owner>/<name>!<iid>#note<id>`.
const gitlabNoteIDScheme = "gitlab:"

func gitlabNoteID(repo ForgeRepo, iid int, noteID int64) string {
	return fmt.Sprintf("%s%s!%d#note%d", gitlabNoteIDScheme, repo.Slug(), iid, noteID)
}

// parseGitLabNoteID reverses gitlabNoteID, REFUSING anything it did not mint. A GitHub
// GraphQL node id handed to this backend is a wiring bug; half-parsing it would edit a note
// in the wrong project.
func parseGitLabNoteID(id string) (ForgeRepo, int, int64, error) {
	fail := func() (ForgeRepo, int, int64, error) {
		return ForgeRepo{}, 0, 0, Refused(fmt.Sprintf(
			"not a GitLab comment id: %q (expected %s<owner>/<name>!<iid>#note<id>, as minted by the "+
				"GitLab forge backend's ListComments)", StripControl(id), gitlabNoteIDScheme))
	}
	rest, ok := strings.CutPrefix(id, gitlabNoteIDScheme)
	if !ok {
		return fail()
	}
	changeRef, noteRef, ok := strings.Cut(rest, "#note")
	if !ok {
		return fail()
	}
	slug, iidStr, ok := strings.Cut(changeRef, "!")
	if !ok {
		return fail()
	}
	owner, name, ok := strings.Cut(slug, "/")
	if !ok || owner == "" || name == "" {
		return fail()
	}
	iid, ierr := strconv.Atoi(iidStr)
	if ierr != nil || iid <= 0 {
		return fail()
	}
	noteID, nerr := strconv.ParseInt(noteRef, 10, 64)
	if nerr != nil || noteID <= 0 {
		return fail()
	}
	return ForgeRepo{Owner: owner, Name: name}, iid, noteID, nil
}

// ListComments returns a merge request's notes, oldest first.
//
// SYSTEM NOTES ARE DROPPED. GitLab records its own activity ("changed the description",
// "added label X") as notes with `system: true` in the SAME list as human comments. GitHub
// keeps those in a separate timeline, so a backend that passed them through would hand a
// caller a comment list containing entries no account ever wrote — and the consuming
// upsert filters on authorship, which a system note technically satisfies (it carries the
// acting user as its author).
//
// Comment.Minimized is false for every GitLab note, and that is EXACT rather than a default:
// GitLab has no minimise/hide-comment feature, so on a GitLab instance no comment is hidden.
//
// A thread that goes on past gitlabMaxNotePage is could-not-check, as in ListCommentsTyped.
func (g *GitLabForge) ListComments(repo ForgeRepo, number int) ([]Comment, error) {
	return g.withAuthorTypes(g.listNotes(repo, number, TargetChange, true))
}

// ListCommentsTyped reads the notes of the object of the STATED kind. GitLab keeps issue
// notes and merge-request notes on DIFFERENT endpoints under different number sequences, so
// the kind is what selects the endpoint: without it an issue's thread is read as the notes
// of whichever merge request happens to share its number. An unknown kind is refused rather
// than defaulted.
//
// The typed read is COMPLETE or could-not-check: a thread still advertising a next page at
// gitlabMaxNotePage is refused rather than handed back as its oldest 2500 notes, the same
// rule GitHub's typed issue read applies at its own cap. Its consumers key on the NEWEST
// comments (deskautolane's supersede step, deskclose's authority reads), which are exactly
// the ones a capped oldest-first walk drops.
func (g *GitLabForge) ListCommentsTyped(repo ForgeRepo, number int, kind TargetKind) ([]Comment, error) {
	switch kind {
	case TargetIssue, TargetChange:
	default:
		return nil, Refused(fmt.Sprintf("refused: ListCommentsTyped: unknown target kind %q for %s#%d",
			string(kind), repo.Slug(), number))
	}
	return g.withAuthorTypes(g.listNotes(repo, number, kind, true))
}

// withAuthorTypes says of each author whether that is a person or a bot, asked once per author. A
// note names its author and does not say it, and who may decide by a comment depends on it. Where the
// users API does not answer, Type stays EMPTY, which every consumer reads as could-not-check.
func (g *GitLabForge) withAuthorTypes(notes []Comment, err error) ([]Comment, error) {
	if err != nil {
		return nil, err
	}
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	types := newGitlabTypeCache(g, cl)
	for i := range notes {
		if !notes[i].Imported { // who wrote one that was imported is the word of the import: not known
			notes[i].Author = types.resolve(notes[i].Author)
		}
	}
	return notes, nil
}

// listNotes is the shared paginating body. The only thing the kind changes is WHICH notes
// endpoint is walked; the system-note drop, the requested ordering, the page bound and the
// mapping are one implementation for both kinds, so the two cannot drift.
//
// An ISSUE note's opaque id is deliberately left EMPTY, the same rule PostComment applies on
// the write side: the opaque id addresses merge-request notes (EditComment parses it back
// into an MR coordinate), so handing one back for an issue note would route a later edit at
// the wrong endpoint. The numeric DatabaseID is still reported, so the note is identifiable.
//
// complete selects what the page cap means. true (ListComments and the typed read): a thread
// still advertising a next page at the cap is could-not-check. false (IssueContentEvents): the
// walk stops at the cap and returns what it read, as that caller documents.
func (g *GitLabForge) listNotes(repo ForgeRepo, number int, kind TargetKind, complete bool) ([]Comment, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	noteable := "merge_requests"
	if kind == TargetIssue {
		noteable = "issues"
	}
	path := fmt.Sprintf("/projects/%s/%s/%d/notes", g.projectPath(repo), noteable, number)
	var out []Comment
	var read listRead
	for page := 1; page <= gitlabMaxNotePage; page++ {
		// GitLab's default note order is newest-first; the interface promises oldest-first
		// (GitHub's order), and the consuming newest-wins rule depends on it, so the order is
		// REQUESTED rather than reversed after the fact — a local reversal would only reorder
		// the page that was fetched.
		chunk, resp, nerr := gitlabNotes(cl, repo, noteable, number, page, "asc")
		if nerr != nil {
			return nil, g.mapErr(http.MethodGet, path, nerr)
		}
		for _, n := range chunk {
			if n == nil || n.System {
				continue
			}
			c := Comment{
				DatabaseID: n.ID,
				Author:     gitlabAccount(n.Author.ID, n.Author.Username), // withAuthorTypes adds the Type
				Body:       n.Body,
				Minimized:  false,
				CreatedAt:  gitlabNoteTime(n.CreatedAt),
				// The note's own updated_at; a note reporting none stays EMPTY
				// (could-not-check), never CreatedAt (forge-neutral brief 33 Task 2.8).
				UpdatedAt: gitlabNoteTime(n.UpdatedAt),
				// An internal note is readable only by project members of Reporter rank and up.
				Internal: n.hidden(),
				Imported: n.Imported,
			}
			if kind == TargetChange {
				c.ID = gitlabNoteID(repo, number, n.ID)
			}
			out = append(out, c)
		}
		if last, err := read.ends(resp, len(chunk), gitlabPerPage); err != nil {
			return nil, err
		} else if last {
			return out, nil
		}
	}
	if complete {
		return nil, Unverifiable(fmt.Sprintf(
			"could-not-check: %s %s %d still reports more notes after %d pages of %d — refusing to report a "+
				"partial thread as the whole thread (its newest notes are the unread ones)",
			repo.Slug(), noteable, number, gitlabMaxNotePage, gitlabPerPage), nil)
	}
	return out, nil
}

// EditComment replaces a note's body. The repo argument is carried for the error message
// only: the note's coordinates travel inside the opaque id (see gitlabNoteID), and a
// MISMATCH between the two is refused rather than resolved in favour of either — a caller
// that passes one project's id with another project's coordinate has a wiring bug, and
// silently trusting one half would write to whichever the backend happened to prefer.
func (g *GitLabForge) EditComment(repo ForgeRepo, commentID, body string) error {
	idRepo, iid, noteID, err := parseGitLabNoteID(commentID)
	if err != nil {
		return err
	}
	if !strings.EqualFold(idRepo.Slug(), repo.Slug()) {
		return Refused(fmt.Sprintf(
			"comment id %q names project %s but the call names %s — refusing to guess which is meant",
			StripControl(commentID), idRepo.Slug(), repo.Slug()))
	}
	cl, cerr := g.client()
	if cerr != nil {
		return cerr
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d/notes/%d", g.projectPath(repo), iid, noteID)
	_, _, uerr := cl.Notes.UpdateMergeRequestNote(repo.Slug(), int64(iid), noteID,
		&gitlab.UpdateMergeRequestNoteOptions{Body: gitlab.Ptr(GitLabText(body))})
	return g.mapErr(http.MethodPut, path, uerr)
}

// ApplyLabels reconciles an issue's or a merge request's labels, per change.Target.
//
// The TARGET is load-bearing on this forge in a way it is not on GitHub. GitLab numbers
// issues and merge requests in two SEPARATE per-project sequences and labels them through two
// separate endpoints — `PUT /projects/:id/issues/:iid` and `PUT
// /projects/:id/merge_requests/:iid` — so the same number names two unrelated objects. A
// write that assumed "merge request" for an issue number landed its labels on whichever MR
// shared the iid and left the issue untouched; that is why an unset target is refused rather
// than defaulted (LabelChange.Target).
//
// Otherwise the GitLab mapping is 1:1 with GitHub's in effect but not in shape, and the
// difference is where the care goes:
//
//   - Labels are PROJECT-scoped on both forges, and both require a label to exist before it
//     can be applied — so the ensure step is `POST /projects/:id/labels`, with an
//     already-exists response treated as the success case for an ensure exactly as GitHub's
//     422 is. The ensure step is the same for both targets.
//   - GitLab has NO per-label add/remove endpoints on an issue or an MR. Instead ONE PUT on
//     the object carries `add_labels` and `remove_labels` together, which is strictly better
//     for this operation: the whole reconciliation lands atomically, where the GitHub backend
//     has to issue one request per removal.
//   - GitLab colors REQUIRE a leading `#`; GitHub forbids one. LabelSpec carries the bare
//     hex digits and each backend renders its own form, so a caller never has to know which
//     forge it is talking to.
//
// The current label set comes from the object read the family reconciliation needs anyway,
// so a change with no RemoveFamilies issues no extra read.
func (g *GitLabForge) ApplyLabels(repo ForgeRepo, number int, change LabelChange) (*LabelOutcome, error) {
	if err := change.requireTarget(); err != nil {
		return nil, err
	}
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	proj := g.projectPath(repo)
	out := &LabelOutcome{}
	adding := map[string]bool{}
	for _, l := range change.Add {
		if strings.TrimSpace(l.Name) == "" {
			return nil, Refused("refusing to apply an unnamed label — the label NAME is the load-bearing part")
		}
		adding[l.Name] = true
	}

	labelPath := fmt.Sprintf("/projects/%s/labels", proj)
	for _, l := range change.Add {
		opts := &gitlab.CreateLabelOptions{Name: gitlab.Ptr(l.Name)}
		if l.Color != "" {
			opts.Color = gitlab.Ptr(gitlabLabelColor(l.Color))
		}
		if l.Description != "" {
			opts.Description = gitlab.Ptr(l.Description)
		}
		_, _, cerr := cl.Labels.CreateLabel(repo.Slug(), opts)
		if cerr == nil {
			continue
		}
		var er *gitlab.ErrorResponse
		if errors.As(cerr, &er) && er.Response != nil && er.Response.StatusCode == http.StatusConflict {
			continue // already exists — the success case for an ensure
		}
		if errors.As(cerr, &er) && er.Response != nil && er.Response.StatusCode == http.StatusBadRequest {
			// GitLab answers a duplicate label name with 400 + "already exists" on some
			// versions and 409 on others. Both mean the post-condition already holds.
			continue
		}
		return nil, g.mapErr(http.MethodPost, labelPath, cerr)
	}

	remove := map[string]bool{}
	for _, n := range change.Remove {
		remove[n] = true
	}
	// objPath is the one route the target resolves to — the read (when a family is named)
	// and the write both go there, so the two can never address different kinds.
	var objPath string
	switch change.Target {
	case TargetIssue:
		objPath = fmt.Sprintf("/projects/%s/issues/%d", proj, number)
	default:
		objPath = fmt.Sprintf("/projects/%s/merge_requests/%d", proj, number)
	}
	if len(change.RemoveFamilies) > 0 {
		var current []string
		switch change.Target {
		case TargetIssue:
			iss, _, gerr := cl.Issues.GetIssue(repo.Slug(), int64(number), nil)
			if gerr != nil {
				return nil, g.mapErr(http.MethodGet, objPath, gerr)
			}
			current = iss.Labels
		default:
			mr, _, gerr := cl.MergeRequests.GetMergeRequest(repo.Slug(), int64(number), nil)
			if gerr != nil {
				return nil, g.mapErr(http.MethodGet, objPath, gerr)
			}
			current = mr.Labels
		}
		for _, cur := range current {
			if adding[cur] {
				continue
			}
			for _, fam := range change.RemoveFamilies {
				if fam != "" && strings.HasPrefix(cur, fam) {
					remove[cur] = true
					break
				}
			}
		}
	}
	removeList := make([]string, 0, len(remove))
	for _, name := range sortedKeys(remove) {
		if adding[name] {
			continue
		}
		removeList = append(removeList, name)
	}

	addList := make([]string, 0, len(change.Add))
	for _, l := range change.Add {
		addList = append(addList, l.Name)
	}
	if len(addList) == 0 && len(removeList) == 0 {
		return out, nil
	}
	var addOpt, removeOpt *gitlab.LabelOptions
	if len(addList) > 0 {
		addOpt = (*gitlab.LabelOptions)(&addList)
	}
	if len(removeList) > 0 {
		removeOpt = (*gitlab.LabelOptions)(&removeList)
	}
	switch change.Target {
	case TargetIssue:
		opts := &gitlab.UpdateIssueOptions{AddLabels: addOpt, RemoveLabels: removeOpt}
		if _, _, uerr := cl.Issues.UpdateIssue(repo.Slug(), int64(number), opts); uerr != nil {
			return nil, g.mapErr(http.MethodPut, objPath, uerr)
		}
	default:
		opts := &gitlab.UpdateMergeRequestOptions{AddLabels: addOpt, RemoveLabels: removeOpt}
		if _, _, uerr := cl.MergeRequests.UpdateMergeRequest(repo.Slug(), int64(number), opts); uerr != nil {
			return nil, g.mapErr(http.MethodPut, objPath, uerr)
		}
	}
	out.Added = addList
	out.Removed = removeList
	return out, nil
}

// gitlabLabelColor renders a bare 6-hex-digit LabelSpec color in the form GitLab requires
// (a leading `#`). A value that already carries one is passed through, and a value that is
// not hex at all is passed through unchanged so GitLab's own validation — not a silent local
// rewrite — is what rejects it.
func gitlabLabelColor(color string) string {
	c := strings.TrimSpace(color)
	if c == "" || strings.HasPrefix(c, "#") {
		return c
	}
	return "#" + c
}

// --- File content (read / write on a branch) ---

// ReadFile reads a file's content at a ref via the Repository Files API. GitLab returns the
// content base64-encoded; the optimistic-lock id an update must cite is `last_commit_id`, which
// this maps onto FileContent.SHA (the same opaque-id contract the GitHub blob sha carries). A
// 404 propagates as a *ForgeAPIError (IsForgeNotFound true) via mapErr.
//
// The Files API response names no entry type (#6163), so the adapter types the read itself
// (glFileKind, then glTreeEntryKind) and FileContent.Kind carries the same values the GitHub
// backend serves.
func (g *GitLabForge) ReadFile(repo ForgeRepo, in ReadFileInput) (*FileContent, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/projects/%s/repository/files/%s", g.projectPath(repo), url.PathEscape(in.File))
	f, _, ferr := cl.RepositoryFiles.GetFile(repo.Slug(), in.File, &gitlab.GetFileOptions{Ref: gitlab.Ptr(in.Ref)})
	if ferr != nil {
		return nil, g.mapErr(http.MethodGet, path, ferr)
	}
	decoded, derr := base64.StdEncoding.DecodeString(f.Content)
	if derr != nil {
		return nil, Unverifiable("cannot decode base64 content for "+in.File, derr)
	}
	sha := f.LastCommitID
	if sha == "" {
		sha = f.BlobID
	}
	kind := glFileKind(f, in.File, decoded)
	if kind == glKindBlobProven {
		kind = g.glTreeEntryKind(cl, repo, in.Ref, in.File, f.BlobID, f.ExecuteFilemode)
	}
	return &FileContent{Content: decoded, SHA: sha, Exists: true, Kind: kind}, nil
}

// glKindBlobProven is glFileKind's answer for a Files-API read whose served bytes are shown to
// be the served blob. Like ghKindBlobProven it never leaves ReadFile: the blob proof cannot
// tell a regular file from a symbolic link, so glTreeEntryKind settles it from the entry mode.
const glKindBlobProven = "blob-proven"

// glFileKind maps one Repository Files API read of file onto FileContent.Kind, except that it
// never answers FileKindRegular: only the tree entry's mode proves that.
//
// The response carries no type and no mode. The endpoint serves the tree entry at the path
// without following links, and its response shape differs per entry:
//   - a regular or executable file serves its blob: content hashes to blob_id;
//   - a symbolic link serves its own blob, the link's target text, so it also hashes to
//     blob_id and execute_filemode is false; the response alone cannot tell it from a file;
//   - a submodule serves empty content under blob_id = the submodule's commit id, which the
//     empty blob does not hash to;
//   - a file whose bytes are not valid UTF-8 text may be re-encoded before base64, so its
//     content no longer hashes to blob_id.
//
// So the proof is: the response names the requested path, base64 encoding, and content that
// hashes to blob_id. A response that names no path or no blob id does not identify an entry
// and stays untyped (""), which every caller needing a plain record refuses. A failed proof is
// FileKindUnproven. content is the decoded body the caller will hand on.
func glFileKind(f *gitlab.File, file string, content []byte) string {
	if f.FilePath == "" || f.BlobID == "" {
		return ""
	}
	if strings.Trim(f.FilePath, "/") != strings.Trim(file, "/") ||
		f.Encoding != "base64" || !gitBlobMatches(f.BlobID, content) {
		return FileKindUnproven
	}
	return glKindBlobProven
}

// The tree-entry modes as GitLab's Repository Tree API serves them (the octal mode as a
// string).
const (
	glModeRegular    = "100644"
	glModeExecutable = "100755"
	glModeSymlink    = "120000"
	glModeGitlink    = "160000"
)

// glTreeEntryKind settles a blob-proven Files-API read from the tree entry at the same ref,
// read through the Repository Tree API listing of the file's parent directory (the GitLab
// half of #3149). The entry must be the blob the Files API served (id == blobID), so a ref
// that moved between the two reads describes one entry, never two.
//
// FileKindRegular only for a regular or executable file mode on that blob, and only when the
// Files API's execute_filemode agrees with the mode (GitLab derives it from the same mode, so
// a disagreement means the two reads did not see one entry). The neutral type has no separate
// executable slot: an executable file is a plain file. FileKindSymlink / FileKindSubmodule for
// those modes. Anything else is FileKindUnproven, and so is a lookup that fails, cannot find
// the entry, or reaches the page ceiling: the content stays readable to a caller that does not
// need the kind, while one that needs a plain record treats the read as could-not-check. It
// never fails the ReadFile.
func (g *GitLabForge) glTreeEntryKind(cl *gitlab.Client, repo ForgeRepo, ref, file, blobID string, executable bool) string {
	n, err := g.glTreeEntry(cl, repo, ref, file)
	if err != nil || !strings.EqualFold(n.ID, blobID) {
		return FileKindUnproven
	}
	switch n.Mode {
	case glModeRegular:
		if executable {
			return FileKindUnproven
		}
		return FileKindRegular
	case glModeExecutable:
		if !executable {
			return FileKindUnproven
		}
		return FileKindRegular
	case glModeSymlink:
		return FileKindSymlink
	case glModeGitlink:
		return FileKindSubmodule
	default:
		return FileKindUnproven
	}
}

// glTreeEntry reads the tree entry of a file, link or submodule from the listing of its folder. An entry
// that is not there, or has no id, is an error.
func (g *GitLabForge) glTreeEntry(cl *gitlab.Client, repo ForgeRepo, ref, file string) (*gitlab.TreeNode, error) {
	file = strings.Trim(file, "/")
	opt := &gitlab.ListTreeOptions{}
	if i := strings.LastIndex(file, "/"); i >= 0 {
		opt.Path = gitlab.Ptr(file[:i])
	}
	if ref != "" {
		opt.Ref = gitlab.Ptr(ref)
	}
	var read listRead
	for page := 1; page <= gitlabMaxFilePage; page++ {
		opt.ListOptions = gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)}
		nodes, resp, err := cl.Repositories.ListTree(repo.Slug(), opt)
		if err != nil {
			return nil, g.mapErr(http.MethodGet, fmt.Sprintf("/projects/%s/repository/tree", g.projectPath(repo)), err)
		}
		for _, n := range nodes {
			if n != nil && n.ID != "" && strings.Trim(n.Path, "/") == file {
				return n, nil
			}
		}
		if last, err := read.ends(resp, len(nodes), gitlabPerPage); err != nil {
			return nil, err
		} else if last {
			break
		}
	}
	return nil, Unverifiable(fmt.Sprintf("could-not-check: GitLab lists no %q at %q", file, ref), nil)
}

// WriteFile writes a file's whole content with one conditional Commit API action.
//
// The DEFAULT-BRANCH WRITABILITY PROBE is the GitLab half of the Evidence-lane design. The
// GitLab pilot found the default branch takes no direct write for any identity, the owner
// included, so a direct write to it is refused with the DefaultBranchNotWritable sentinel:
// nothing is written and no write call is made (the caller lands the change on a side branch
// instead). The default branch is read from the project rather than guessed.
//
// StartBranch is GitLab's inline branch-creation: a commit to a branch that does not yet exist,
// with StartBranch naming the base, creates the branch AS PART of the write — which is why the
// Evidence-lane fallback needs no separate CreateRef op. The idempotency read and append-only
// shrink guard are folded in exactly as the GitHub backend's, so the two behave the same.
func (g *GitLabForge) WriteFile(repo ForgeRepo, in WriteFileInput) (*WriteFileResult, error) {
	return g.writeEvidenceFile(repo, in, nil, nil, false)
}

// gitlabWriteProbeRef is the ref a GitLab write's content is based on: the
// start branch of an inline branch-creation, otherwise the target branch.
func gitlabWriteProbeRef(in WriteFileInput) string {
	if in.StartBranch != "" {
		return in.StartBranch
	}
	return in.Branch
}

// writeEvidenceFile shares the native write implementation with a scoped landing.
// known binds prior to the validator snapshot; LastCommitID remains enforced by GitLab.
func (g *GitLabForge) writeEvidenceFile(repo ForgeRepo, in WriteFileInput, project *gitlab.Project, prior *FileContent, known bool) (*WriteFileResult, error) {
	if in.Delete {
		return nil, Unverifiable("a pinned removal requires an atomic branch-head write precondition; this GitLab writer supports only file revisions", nil)
	}
	if in.ExpectedHead != "" {
		return nil, Unverifiable("verified outcome requires an atomic branch-head write precondition; this GitLab writer supports only file revisions", nil)
	}
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	proj := g.projectPath(repo)
	res := &WriteFileResult{}

	projPath := fmt.Sprintf("/projects/%s", proj)
	p := project
	if p == nil {
		var perr error
		p, _, perr = cl.Projects.GetProject(repo.Slug(), nil)
		if perr != nil {
			return nil, g.mapErr(http.MethodGet, projPath, perr)
		}
	}
	if p.DefaultBranch != "" && in.Branch == p.DefaultBranch {
		res.DefaultBranchNotWritable = true
		return res, nil
	}

	var priorSHA string
	var priorContent []byte
	exists := false
	// The existence probe reads the ref the write's CONTENT is based on. For a direct write
	// that is the target branch itself; for an inline branch-creation (StartBranch set, Branch
	// not yet on the forge) it is the START branch — the ref the new branch is cut from and the
	// only ref the file can already exist on. Probing the not-yet-created target branch 404s for
	// every file and forces a create action; on GitLab a create of a path that already exists on
	// the start branch is rejected HTTP 400 (issue #1412), so that write must be an update action
	// with StartBranch carried through to create the side branch inline. The GitHub Contents-API
	// path is unaffected: it has one create-or-update verb and no create-vs-update split to miss.
	// A scoped landing supplies prior only when it was read at this same ref
	// (gitlabWriteProbeRef is shared with evidenceLandingForge.WriteFile).
	cur := prior
	var rerr error
	if !known {
		cur, rerr = g.ReadFile(repo, ReadFileInput{File: in.File, Ref: gitlabWriteProbeRef(in)})
	}
	if rerr != nil {
		if !IsForgeNotFound(rerr) {
			return nil, rerr
		}
	} else if cur != nil && cur.Exists {
		priorSHA, priorContent, exists = cur.SHA, cur.Content, true
	}
	// Conditional write (see WriteFileInput.ExpectedSHA): the update below cites priorSHA as
	// `last_commit_id`, so once it equals ExpectedSHA a later change is GitLab's own refusal.
	if err := expectedSHAPrecondition(in, exists, priorSHA); err != nil {
		return nil, err
	}

	if in.AppendOnly {
		res.PriorRows = forgeRowCount(priorContent)
		res.Rows = forgeRowCount(in.Content)
	}
	if exists && bytes.Equal(priorContent, in.Content) {
		res.ContentID = ContentID(priorSHA)
		return res, nil
	}
	if in.AppendOnly && !in.AllowShrink && exists && res.Rows < res.PriorRows {
		return nil, Refused(fmt.Sprintf(
			"refusing an append-only write to %s on %s that would SHRINK it from %d to %d row(s) — "+
				"almost always a stale-base or wrong-file write; pass AllowShrink when the reduction is intended",
			in.File, in.Branch, res.PriorRows, res.Rows))
	}

	// A single commit action preserves the file-scoped optimistic lock while returning
	// the exact created commit. Repository-Files writes return only path/branch; a later
	// head or file read cannot safely identify our write in the presence of another writer.
	action := gitlab.FileCreate
	if exists {
		action = gitlab.FileUpdate
	}
	entry := &gitlab.CommitActionOptions{
		Action: gitlab.Ptr(action), FilePath: gitlab.Ptr(in.File),
		Content: gitlab.Ptr(base64.StdEncoding.EncodeToString(in.Content)), Encoding: gitlab.Ptr("base64"),
	}
	if exists && priorSHA != "" {
		entry.LastCommitID = gitlab.Ptr(priorSHA)
	}
	actions := []*gitlab.CommitActionOptions{entry}
	// Companions ride the same commit as create actions: GitLab applies a
	// commit's actions together or not at all, and refuses a create whose
	// path appeared after the probe below.
	if len(in.Companions) > 0 {
		if err := companionPlan(in); err != nil {
			return nil, err
		}
		read := func(r ReadFileInput) (*FileContent, error) { return g.ReadFile(repo, r) }
		for _, c := range in.Companions {
			want, err := companionWanted(read, c, in.Branch, gitlabWriteProbeRef(in))
			if err != nil {
				return nil, err
			}
			if want {
				actions = append(actions, &gitlab.CommitActionOptions{
					Action: gitlab.Ptr(gitlab.FileCreate), FilePath: gitlab.Ptr(c.File),
					Content: gitlab.Ptr(base64.StdEncoding.EncodeToString(c.Content)), Encoding: gitlab.Ptr("base64"),
				})
			}
		}
	}
	opt := &gitlab.CreateCommitOptions{
		Branch: gitlab.Ptr(in.Branch), CommitMessage: gitlab.Ptr(in.Message),
		Actions: actions,
	}
	if in.StartBranch != "" {
		opt.StartBranch = gitlab.Ptr(in.StartBranch)
	}
	// Leave author and committer overrides unset: the minted role remains the actor.
	commit, _, cerr := cl.Commits.CreateCommit(repo.Slug(), opt)
	if cerr != nil {
		return nil, g.mapErr(http.MethodPost, fmt.Sprintf("/projects/%s/repository/commits", proj), cerr)
	}
	res.Changed = true
	if commit != nil {
		res.CommitSHA = CommitSHA(commit.ID)
		// GitLab's file precondition is its last commit, unlike GitHub's blob id.
		res.ContentID = ContentID(commit.ID)
	}
	// Author stays empty: GitLab author_name is a display name, not an account login.
	return res, nil
}

// --- Identity / transport ---

// PushTransportHint returns GitLab's push-transport shape: a personal/group/project access
// token authenticates an https push as the username "oauth2" (GitLab's documented username
// for token-authenticated git over https, the analog of GitHub's "x-access-token"), supplied
// through an inline credential.helper that reads the 0600 token file — never a token-in-URL,
// which leaks the secret into argv and the reflog and is classifier-blocked besides.
//
// The host is derived from the configured instance root, because a self-managed EE
// deployment (the profile's normal case) does not push to gitlab.com. Pure function, no
// network call, and it carries NO secret — only the shape.
func (g *GitLabForge) PushTransportHint(repo ForgeRepo) PushTransport {
	host := "gitlab.com"
	if u, err := url.Parse(g.baseURL()); err == nil && u.Hostname() != "" {
		host = u.Hostname()
	}
	return PushTransport{
		RemoteHost:    host,
		TokenUsername: "oauth2",
		CredentialHelperHint: "supply the token via an inline credential.helper that reads the 0600 token " +
			"file; never embed it in the remote URL",
	}
}

// --- Run and gate-approval (forge-neutral brief 14) ---

// gitlabPipelineDefinition is the one pipeline definition a GitLab project has. RunWorkflow
// accepts it (or nothing) as the workflow name; a GitHub-shaped workflow file name is refused
// by name rather than silently ignored — a caller that named "release.yml" believes it chose a
// workflow, and a GitLab project has no such choice to honour.
const gitlabPipelineDefinition = ".gitlab-ci.yml"

// triggerClient is the client RunWorkflow's trigger call goes through. It carries NO
// PRIVATE-TOKEN header: the pipeline trigger token authenticates as a `token` field of the
// request itself, and presenting it as an access token too would both misuse it and have the
// instance reject the call as an invalid access token. The same three construction choices
// client() makes (no retries, no internal limiter, the injected HTTP client with redirects
// refused — gitlabNoRedirectClient) apply, and an
// empty token is refused here too — the trigger call never goes out anonymous.
func (g *GitLabForge) triggerClient() (*gitlab.Client, error) {
	if g.Token == "" {
		return nil, missingForgeToken("refusing to reach the GitLab forge without an explicitly minted token — " +
			"this backend never falls back to an anonymous or ambient identity")
	}
	opts := []gitlab.ClientOptionFunc{
		gitlab.WithBaseURL(g.baseURL()),
		gitlab.WithoutRetries(),
		gitlab.WithCustomLimiter(gitlabNoLimiter{}),
	}
	// The client is always constructed here (when the caller supplied none) so the counting
	// transport sees every round-trip: perf forgeCalls means the same on both backends.
	// countingClient copies, never mutates, the client it is handed; the no-redirect copy goes in
	// first so the counting copy keeps the refusal (SEC-1: a GitLab credential never follows a redirect).
	opts = append(opts, gitlab.WithHTTPClient(cappedForgeClient(countingClient(gitlabNoRedirectClient(g.Client)))))
	cl, err := gitlab.NewAuthSourceClient(gitlab.Unauthenticated{}, opts...)
	if err != nil {
		return nil, Unverifiable("cannot build GitLab trigger client", err)
	}
	return cl, nil
}

// RunWorkflow starts a pipeline through the PIPELINE TRIGGER endpoint
// (`POST /projects/:id/trigger/pipeline`), authenticated by the trigger token this backend
// holds — a credential that can start pipelines and nothing else. That is the narrow default
// the run-credential binding exists for. The broader `POST /projects/:id/pipeline` (a project
// or user token that can also read and write issues, merge requests and repository content)
// is the documented alternative for a deployment that needs project-scoped attribution; it is
// NOT used here. Each input travels as a pipeline variable. The pipeline comes back in the
// response, so no correlation read is needed.
func (g *GitLabForge) RunWorkflow(repo ForgeRepo, in RunWorkflowInput) (RunRef, error) {
	if wf := strings.TrimSpace(in.Workflow); wf != "" && wf != gitlabPipelineDefinition {
		return RunRef{}, Unverifiable(fmt.Sprintf(
			"could-not-check: GitLab has one pipeline definition per project (%s), so workflow %q cannot be "+
				"selected — refusing rather than ignoring it; pass %q or nothing", gitlabPipelineDefinition,
			StripControl(wf), gitlabPipelineDefinition), nil)
	}
	ref, err := validateRunRef(in.Ref)
	if err != nil {
		return RunRef{}, err
	}
	if err := validateRunInputs(in.Inputs); err != nil {
		return RunRef{}, err
	}
	cl, err := g.triggerClient()
	if err != nil {
		return RunRef{}, err
	}
	opts := &gitlab.RunPipelineTriggerOptions{Ref: gitlab.Ptr(ref), Token: gitlab.Ptr(g.Token)}
	if len(in.Inputs) > 0 {
		opts.Variables = in.Inputs
	}
	path := fmt.Sprintf("/projects/%s/trigger/pipeline", g.projectPath(repo))
	p, _, terr := cl.PipelineTriggers.RunPipelineTrigger(repo.Slug(), opts)
	if terr != nil {
		return RunRef{}, g.mapErr(http.MethodPost, path, terr)
	}
	if p == nil || p.ID <= 0 {
		return RunRef{}, Unverifiable(fmt.Sprintf(
			"could-not-check: the trigger on %s answered without a pipeline id — the pipeline it started (if any) "+
				"cannot be named", repo.Slug()), nil)
	}
	return RunRef{ID: strconv.FormatInt(p.ID, 10), URL: p.WebURL}, nil
}

// ApproveGate clears one gate on a pipeline, dispatching on the STATED shape. GitLab has two
// gating shapes and no endpoint that unifies them, and which one a project uses is a property
// of its CI configuration — so an unstated shape is refused, and a stated shape whose read
// finds nothing is refused too, never retried as the other shape.
//
//   - GateShapeManualJob: the pipeline's MANUAL jobs are read
//     (`GET /projects/:id/pipelines/:id/jobs?scope[]=manual`) and the one named Gate is played
//     (`POST /projects/:id/jobs/:job_id/play`).
//   - GateShapeEnvironment: the project's BLOCKED deployments to the named environment are read
//     (`GET /projects/:id/deployments?environment=…&status=blocked`), narrowed to this pipeline,
//     and that one deployment is approved
//     (`POST /projects/:id/deployments/:deployment_id/approval`, status approved). Deployment
//     approvals are a Premium+ feature; a lower tier answers 403/404, which surfaces as the
//     usual could-not-check.
func (g *GitLabForge) ApproveGate(repo ForgeRepo, run RunRef, in ApproveGateInput) error {
	pid, err := ValidateRunID(run)
	if err != nil {
		return err
	}
	gate, err := validateGateName(in.Gate)
	if err != nil {
		return err
	}
	switch in.Shape {
	case GateShapeManualJob, GateShapeEnvironment:
	case "":
		return Unverifiable(fmt.Sprintf(
			"could-not-check: GitLab has two gate shapes (%q, %q) and no endpoint that unifies them, and no shape "+
				"was stated for %s — declare it in the run-credential binding; refusing to guess", GateShapeManualJob,
			GateShapeEnvironment, repo.Slug()), nil)
	default:
		return Unverifiable(fmt.Sprintf("could-not-check: %q is not a GitLab gate shape", in.Shape), nil)
	}
	cl, err := g.client()
	if err != nil {
		return err
	}
	if in.Shape == GateShapeManualJob {
		path := fmt.Sprintf("/projects/%s/pipelines/%d/jobs", g.projectPath(repo), pid)
		jobs, resp, lerr := cl.Jobs.ListPipelineJobs(repo.Slug(), pid, &gitlab.ListJobsOptions{
			ListOptions: gitlab.ListOptions{PerPage: 100},
			Scope:       &[]gitlab.BuildStateValue{gitlab.Manual},
		})
		if lerr != nil {
			return g.mapErr(http.MethodGet, path, lerr)
		}
		if err := onlyPage(resp, len(jobs), 100); err != nil { // a second job of this name may follow
			return err
		}
		var match []*gitlab.Job
		names := make([]string, 0, len(jobs))
		for _, j := range jobs {
			if j == nil || j.Status != string(gitlab.Manual) {
				continue
			}
			names = append(names, j.Name)
			if j.Name == gate {
				match = append(match, j)
			}
		}
		if len(match) != 1 {
			return Unverifiable(fmt.Sprintf(
				"could-not-check: pipeline %d on %s has %d manual jobs named %q (its manual jobs: %s) — the declared "+
					"%q shape does not match what the read finds; refusing, and not trying the other shape",
				pid, repo.Slug(), len(match), gate, quotedList(names), GateShapeManualJob), nil)
		}
		playPath := fmt.Sprintf("/projects/%s/jobs/%d/play", g.projectPath(repo), match[0].ID)
		_, _, perr := cl.Jobs.PlayJob(repo.Slug(), match[0].ID, nil)
		return g.mapErr(http.MethodPost, playPath, perr)
	}

	path := fmt.Sprintf("/projects/%s/deployments", g.projectPath(repo))
	deps, resp, lerr := cl.Deployments.ListProjectDeployments(repo.Slug(), &gitlab.ListProjectDeploymentsOptions{
		ListOptions: gitlab.ListOptions{PerPage: 100},
		Environment: gitlab.Ptr(gate),
		Status:      gitlab.Ptr("blocked"),
	})
	if lerr != nil {
		return g.mapErr(http.MethodGet, path, lerr)
	}
	if err := onlyPage(resp, len(deps), 100); err != nil {
		return err
	}
	var match []*gitlab.Deployment
	for _, d := range deps {
		if d == nil || d.Deployable.Pipeline.ID != pid {
			continue
		}
		if d.Environment != nil && d.Environment.Name != gate {
			continue
		}
		match = append(match, d)
	}
	if len(match) != 1 {
		return Unverifiable(fmt.Sprintf(
			"could-not-check: pipeline %d on %s has %d blocked deployments to environment %q — the declared %q "+
				"shape does not match what the read finds; refusing, and not trying the other shape",
			pid, repo.Slug(), len(match), gate, GateShapeEnvironment), nil)
	}
	approvePath := fmt.Sprintf("/projects/%s/deployments/%d/approval", g.projectPath(repo), match[0].ID)
	_, aerr := cl.Deployments.ApproveOrRejectProjectDeployment(repo.Slug(), match[0].ID,
		&gitlab.ApproveOrRejectProjectDeploymentOptions{Status: gitlab.Ptr(gitlab.DeploymentApprovalStatusApproved)})
	return g.mapErr(http.MethodPost, approvePath, aerr)
}

// RunStatus reads one pipeline (`GET /projects/:id/pipelines/:id`) and maps its status into
// the forge-neutral vocabulary: the not-yet-started states read as queued, running as
// in_progress, manual (a pipeline blocked on a manual job or an approval) as waiting, and the
// terminal states as completed with a conclusion. A status the mapping does not know is
// could-not-check.
func (g *GitLabForge) RunStatus(repo ForgeRepo, run RunRef) (*RunState, error) {
	pid, err := ValidateRunID(run)
	if err != nil {
		return nil, err
	}
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/projects/%s/pipelines/%d", g.projectPath(repo), pid)
	p, _, gerr := cl.Pipelines.GetPipeline(repo.Slug(), pid)
	if gerr != nil {
		return nil, g.mapErr(http.MethodGet, path, gerr)
	}
	st := &RunState{URL: p.WebURL}
	switch p.Status {
	case "created", "waiting_for_resource", "preparing", "pending", "scheduled":
		st.Status = RunStatusQueued
	case "running", "canceling":
		st.Status = RunStatusInProgress
	case "manual":
		st.Status = RunStatusWaiting
	case "success":
		st.Status, st.Conclusion = RunStatusCompleted, "success"
	case "failed":
		st.Status, st.Conclusion = RunStatusCompleted, "failure"
	case "canceled":
		st.Status, st.Conclusion = RunStatusCompleted, "cancelled"
	case "skipped":
		st.Status, st.Conclusion = RunStatusCompleted, "skipped"
	default:
		return nil, Unverifiable(fmt.Sprintf("could-not-check: pipeline %d on %s reports status %q, which this "+
			"mapping does not know — not rounded to a known state", pid, repo.Slug(), StripControl(p.Status)), nil)
	}
	return st, nil
}

// gitlabPipelineJobs lists every job of a pipeline (`GET /projects/:id/pipelines/:id/jobs`),
// page by page under lim (production: defaultRunLogBounds). It is the shared first hop of RunLog
// and RetryRun: GitLab's trace and retry are per JOB, so a pipeline-level verb resolves its jobs
// first. More than lim.maxParts jobs, or more pages than lim.maxPages, is a could-not-check — a
// silently shortened list would read as the whole pipeline.
func (g *GitLabForge) gitlabPipelineJobs(cl *gitlab.Client, repo ForgeRepo, pid int64, lim runLogBounds) ([]*gitlab.Job, error) {
	path := fmt.Sprintf("/projects/%s/pipelines/%d/jobs", g.projectPath(repo), pid)
	var all []*gitlab.Job
	var read listRead
	for page := 1; page <= lim.maxPages; page++ {
		chunk, resp, lerr := cl.Jobs.ListPipelineJobs(repo.Slug(), pid, &gitlab.ListJobsOptions{
			ListOptions: gitlab.ListOptions{PerPage: lim.perPage, Page: int64(page)},
		})
		if lerr != nil {
			return nil, g.mapErr(http.MethodGet, path, lerr)
		}
		for _, j := range chunk {
			if j != nil {
				all = append(all, j)
			}
		}
		if len(all) > lim.maxParts {
			return nil, Unverifiable(fmt.Sprintf("could-not-check: pipeline %d on %s has more than %d jobs — "+
				"refusing to act on a silently shortened job list", pid, repo.Slug(), lim.maxParts), nil)
		}
		if last, err := read.ends(resp, len(chunk), int(lim.perPage)); err != nil {
			return nil, err
		} else if last {
			return all, nil
		}
	}
	return nil, Unverifiable(fmt.Sprintf("could-not-check: pipeline %d on %s has more job pages than this read "+
		"will walk — refusing a silently shortened job list", pid, repo.Slug()), nil)
}

// RunLog reads the log of a pipeline: its jobs are listed, then EVERY job's trace is read
// (`GET /projects/:id/jobs/:job_id/trace`, `read_api`), one RunLogPart per job. A pipeline
// with several jobs is never reduced to the first job's trace; a pipeline with no jobs is a
// could-not-check (404 semantics), not an empty success. Each trace is STREAMED through the
// bounded sink, so the download itself is bounded and the trace's true tail is what is kept.
func (g *GitLabForge) RunLog(repo ForgeRepo, run RunRef) ([]RunLogPart, error) {
	return g.runLog(repo, run, defaultRunLogBounds)
}

// runLog is RunLog under explicit bounds (production: defaultRunLogBounds).
func (g *GitLabForge) runLog(repo ForgeRepo, run RunRef, lim runLogBounds) ([]RunLogPart, error) {
	pid, err := ValidateRunID(run)
	if err != nil {
		return nil, err
	}
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	jobs, err := g.gitlabPipelineJobs(cl, repo, pid, lim)
	if err != nil {
		return nil, err
	}
	if len(jobs) == 0 {
		return nil, Unverifiable(fmt.Sprintf("could-not-check: pipeline %d on %s has no jobs, so there is no log to read",
			pid, repo.Slug()), nil)
	}
	parts := make([]RunLogPart, 0, len(jobs))
	kept := 0
	for _, j := range jobs {
		rel := fmt.Sprintf("projects/%s/jobs/%d/trace", g.projectPath(repo), j.ID)
		// The trace keeps its own bound (runLogSink); the transport cap is raised to one byte
		// past it so the sink's refusal is the one that fires.
		req, rerr := cl.NewRequest(http.MethodGet, rel, nil,
			[]gitlab.RequestOptionFunc{gitlab.WithContext(withForgeBodyLimit(context.Background(), lim.readCap+1))})
		if rerr != nil {
			return nil, Unverifiable(fmt.Sprintf("could-not-check: GET /%s could not be built", rel), rerr)
		}
		sink := &runLogSink{limit: lim.readCap, keep: lim.partCap}
		_, derr := cl.Do(req, sink)
		if errors.Is(derr, errRunLogOverRead) {
			return nil, Unverifiable(fmt.Sprintf("could-not-check: the trace of job %q (%d) in pipeline %d on %s exceeds %d bytes — "+
				"refusing to present a slice of it as its tail", StripControl(j.Name), j.ID, pid, repo.Slug(), lim.readCap), nil)
		}
		if derr != nil {
			return nil, g.mapErr(http.MethodGet, "/"+rel, derr)
		}
		text, trunc := sink.tail()
		if kept += len(text); kept > lim.runCap {
			return nil, Unverifiable(fmt.Sprintf("could-not-check: pipeline %d on %s keeps more than %d bytes of log across its jobs — "+
				"refusing to return a silently shortened run", pid, repo.Slug(), lim.runCap), nil)
		}
		parts = append(parts, RunLogPart{Name: j.Name, Text: text, Truncated: trunc})
	}
	return parts, nil
}

// RetryRun retries the FAILED jobs of a pipeline: the jobs are listed and each job whose
// status is failed is retried (`POST /projects/:id/jobs/:job_id/retry`, `api`). Passed, running
// and manual jobs are left alone — the same narrowness as GitHub's rerun-failed-jobs. A
// pipeline with no failed job is a could-not-check naming it; nothing is written.
func (g *GitLabForge) RetryRun(repo ForgeRepo, run RunRef) error {
	pid, err := ValidateRunID(run)
	if err != nil {
		return err
	}
	cl, err := g.client()
	if err != nil {
		return err
	}
	jobs, err := g.gitlabPipelineJobs(cl, repo, pid, defaultRunLogBounds)
	if err != nil {
		return err
	}
	var failed []*gitlab.Job
	for _, j := range jobs {
		if j.Status == string(gitlab.Failed) {
			failed = append(failed, j)
		}
	}
	if len(failed) == 0 {
		return Unverifiable(fmt.Sprintf("could-not-check: pipeline %d on %s has no failed job to retry — "+
			"nothing was written", pid, repo.Slug()), nil)
	}
	var retried []string
	for _, j := range failed {
		path := fmt.Sprintf("/projects/%s/jobs/%d/retry", g.projectPath(repo), j.ID)
		if _, _, rerr := cl.Jobs.RetryJob(repo.Slug(), j.ID); rerr != nil {
			return partialRetryErr(g.mapErr(http.MethodPost, path, rerr), j.Name, retried)
		}
		retried = append(retried, j.Name)
	}
	return nil
}

// partialRetryErr names, on a retry that failed part-way, the job it failed at and the jobs it
// had ALREADY retried — those retries are live on the forge, and a caller told only "retry
// failed" would retry them a second time. The error keeps its class (refused or
// could-not-check) and its cause.
func partialRetryErr(err error, at string, retried []string) error {
	prefix := fmt.Sprintf("retrying job %s failed after retrying %d job(s) (%s): ",
		strconv.Quote(StripControl(at)), len(retried), quotedList(retried))
	var de *DeskError
	if errors.As(err, &de) {
		cp := *de
		cp.Msg = prefix + de.Msg
		return &cp
	}
	return Unverifiable(prefix+"could-not-check", err)
}

// GitLab issues do not expose lastEditedAt. The existing activity-note query is
// the provider contract: missing nodes/pageInfo is unknown, not an empty history.
func (g *glGQLNoteable) UnmarshalJSON(raw []byte) error {
	type plain glGQLNoteable
	var decoded plain
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	var activity struct {
		Nodes    json.RawMessage
		PageInfo map[string]json.RawMessage
	}
	if err := json.Unmarshal(fields["activity"], &activity); err == nil && len(activity.Nodes) > 0 && string(activity.Nodes) != "null" {
		field, ok := activity.PageInfo["hasPreviousPage"]
		decoded.bodyHistoryKnown = ok && (string(field) == "true" || string(field) == "false")
		for _, note := range decoded.Activity.Nodes {
			if note.Body == "" || note.CreatedAt == "" {
				decoded.bodyHistoryKnown = false
			}
		}
	}
	*g = glGQLNoteable(decoded)
	return nil
}

// --- forge-neutral brief 33: ops 55–58 (statusgen's remaining reads) ---

// gitlabTypeCache resolves Account.Type from the users API once per distinct account id within
// ONE call (forge-neutral brief 33 Task 2.6), the way IssueReactions does. An account with no id is
// not looked up; an id the users API cannot resolve keeps Type EMPTY — could-not-check, never
// "User". What did resolve is kept for later calls too; what did not is asked again by the next.
type gitlabTypeCache struct {
	g  *GitLabForge
	cl *gitlab.Client
	m  map[int64]string
}

func newGitlabTypeCache(g *GitLabForge, cl *gitlab.Client) *gitlabTypeCache {
	return &gitlabTypeCache{g: g, cl: cl, m: map[int64]string{}}
}

// gitlabKinds is the answers of one instance, shared by the calls on one backend value.
type gitlabKinds struct{ m sync.Map }

// resolve returns a with its Type filled where the users API answered.
func (c *gitlabTypeCache) resolve(a Account) Account {
	if a.ID == 0 {
		return a
	}
	t, seen := c.m[a.ID]
	if !seen {
		if known, ok := c.kept().Load(a.ID); ok {
			t = known.(string)
		} else if t = c.g.gitlabActorType(c.cl, a.ID); t != "" {
			c.kept().Store(a.ID, t)
		}
		c.m[a.ID] = t
	}
	a.Type = t
	return a
}

func (c *gitlabTypeCache) kept() *sync.Map { return &c.g.kinds.m }

// ListIssues is op 55 (forge-neutral brief 33) on GitLab: GET /projects/:id/issues — an issues-only
// endpoint (merge requests have their own), so the ceiling is spent on issues — with
// state=opened|closed|all and the one label as the URL-encoded `labels` parameter, newest
// first, under gitlabMaxIssuePage pages of gitlabPerPage. GitLab's `opened` is normalised to
// `open`. The ceiling reached with a next page still advertised is Incomplete. Author Type is
// resolved per distinct author, EMPTY where the users API does not answer — could-not-check.
func (g *GitLabForge) ListIssues(repo ForgeRepo, in IssueListQuery) (*IssueList, error) {
	if err := in.Validate(); err != nil {
		return nil, err
	}
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	listPath := fmt.Sprintf("/projects/%s/issues", g.projectPath(repo))
	state := map[string]string{IssueStateOpen: "opened", IssueStateClosed: "closed", IssueStateAll: "all"}[in.State]
	orderBy, sort := "created_at", "desc"
	opt := &gitlab.ListProjectIssuesOptions{State: &state, OrderBy: &orderBy, Sort: &sort}
	if in.Label != "" {
		opt.Labels = &gitlab.LabelOptions{in.Label}
	}
	out := &IssueList{Issues: []IssueSummary{}, PageCap: gitlabMaxIssuePage}
	types := newGitlabTypeCache(g, cl)
	var read listRead
	for page := 1; page <= gitlabMaxIssuePage; page++ {
		opt.ListOptions = gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)}
		chunk, resp, lerr := cl.Issues.ListProjectIssues(repo.Slug(), opt)
		if lerr != nil {
			return nil, g.mapErr(http.MethodGet, listPath, lerr)
		}
		for _, iss := range chunk {
			if iss == nil {
				continue
			}
			s := IssueSummary{
				Number:    int(iss.IID),
				Title:     iss.Title,
				Labels:    append([]string{}, iss.Labels...),
				CreatedAt: gitlabTime(iss.CreatedAt),
				URL:       iss.WebURL,
				State:     gitlabState(iss.State),
				ClosedAt:  gitlabTime(iss.ClosedAt),
			}
			if iss.Author != nil {
				s.Author = types.resolve(gitlabAccount(iss.Author.ID, iss.Author.Username))
			}
			out.Issues = append(out.Issues, s)
		}
		if last, err := read.ends(resp, len(chunk), gitlabPerPage); last {
			return out, nil
		} else if err != nil {
			break
		}
	}
	out.Incomplete = true
	return out, nil
}

// gitlabClosingMerged reads a closing merge request's merged state and FAILS CLOSED: true only
// for `merged`, false only for `opened`, `closed` or `locked`. A missing or unknown state is
// unreadable (ok=false), which clears the whole result's Complete — never "unmerged".
func gitlabClosingMerged(state string) (value, ok bool) {
	switch state {
	case "merged":
		return true, true
	case "opened", "closed", "locked":
		return false, true
	}
	return false, false
}

// IssueStateEvents is op 56 (forge-neutral brief 33) on GitLab: GET
// /projects/:id/issues/:iid/resource_state_events (the `closed` and `reopened` events, with
// their user and time) and GET /projects/:id/issues/:iid/closed_by (the merge requests that
// close it). Each closing MR's project_id is resolved to its path for Repo, once per distinct
// project; an unresolvable project leaves Repo EMPTY and clears Complete. Either walk reaching
// gitlabMaxNotePage with a next page still advertised clears Complete.
func (g *GitLabForge) IssueStateEvents(repo ForgeRepo, number int) (*IssueStateHistory, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	types := newGitlabTypeCache(g, cl)
	out := &IssueStateHistory{Events: []IssueStateEvent{}, ClosingChanges: []ClosingChange{}, Complete: true}

	evPath := fmt.Sprintf("/projects/%s/issues/%d/resource_state_events", g.projectPath(repo), number)
	more := false
	var read listRead
	for page := 1; page <= gitlabMaxNotePage; page++ {
		chunk, resp, eerr := cl.ResourceStateEvents.ListIssueStateEvents(repo.Slug(), int64(number),
			&gitlab.ListStateEventsOptions{ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)}})
		if eerr != nil {
			return nil, g.mapErr(http.MethodGet, evPath, eerr)
		}
		for _, e := range chunk {
			if e == nil {
				continue
			}
			var kind string
			switch string(e.State) {
			case "closed":
				kind = IssueEventClosed
			case "reopened":
				kind = IssueEventReopened
			default:
				continue // not a close/reopen transition
			}
			ev := IssueStateEvent{Kind: kind, CreatedAt: gitlabTime(e.CreatedAt)}
			if e.User != nil {
				ev.Actor = types.resolve(gitlabAccount(e.User.ID, e.User.Username))
			}
			out.Events = append(out.Events, ev)
		}
		last, err := read.ends(resp, len(chunk), gitlabPerPage)
		if more = !last; last || err != nil {
			break
		}
	}
	if more {
		out.Complete = false
	}

	cbPath := fmt.Sprintf("/projects/%s/issues/%d/closed_by", g.projectPath(repo), number)
	projects := map[int64]string{}
	more = false
	read = listRead{}
	for page := 1; page <= gitlabMaxNotePage; page++ {
		chunk, resp, cerr := cl.Issues.ListMergeRequestsClosingIssue(repo.Slug(), int64(number),
			&gitlab.ListMergeRequestsClosingIssueOptions{ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)}})
		if cerr != nil {
			return nil, g.mapErr(http.MethodGet, cbPath, cerr)
		}
		for _, mr := range chunk {
			if mr == nil {
				continue
			}
			merged, ok := gitlabClosingMerged(mr.State)
			if !ok {
				out.Complete = false
			}
			cc := ClosingChange{Number: int(mr.IID), Merged: merged}
			if mr.ProjectID != 0 {
				p, seen := projects[mr.ProjectID]
				if !seen {
					if proj, _, perr := cl.Projects.GetProject(mr.ProjectID, nil); perr == nil && proj != nil {
						p = proj.PathWithNamespace
					}
					projects[mr.ProjectID] = p
				}
				cc.Repo = p
			}
			if cc.Repo == "" {
				// No project id, or one the projects API could not resolve: the closer cannot be
				// placed, so the history is could-not-check (ClosingChange.Repo's contract).
				out.Complete = false
			}
			if mr.Author != nil {
				cc.Author = types.resolve(gitlabAccount(mr.Author.ID, mr.Author.Username))
			}
			out.ClosingChanges = append(out.ClosingChanges, cc)
		}
		last, err := read.ends(resp, len(chunk), gitlabPerPage)
		if more = !last; last || err != nil {
			break
		}
	}
	if more {
		out.Complete = false
	}
	return out, nil
}

// gitlabMaxChangeCommitPage bounds op 57's walk (2500 commits): 25 pages of gitlabPerPage = 100,
// the same 25-page ceiling as gitlabMaxNotePage, gitlabMaxChangesPage, gitlabMaxIssuePage and
// gitlabMaxCIPage, not a figure derived from GitLab. Not every GitLab walk uses 25: the labels and
// diff walks use gitlabMaxFilePage (40) and the protected-refs walk gitlabMaxHardeningPage (10).
// Reaching it with a next page advertised makes the read Complete=false.
const gitlabMaxChangeCommitPage = 25

// ListChangeCommits is op 57 (forge-neutral brief 33) on GitLab: GET
// /projects/:id/merge_requests/:iid/commits, paginated. Complete=false when the page ceiling is
// reached with a next page still advertised.
func (g *GitLabForge) ListChangeCommits(repo ForgeRepo, number int) (*ChangeCommits, error) {
	cl, err := g.client()
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/projects/%s/merge_requests/%d/commits", g.projectPath(repo), number)
	out := &ChangeCommits{SHAs: []string{}}
	var read listRead
	for page := 1; page <= gitlabMaxChangeCommitPage; page++ {
		chunk, resp, cerr := cl.MergeRequests.GetMergeRequestCommits(repo.Slug(), int64(number),
			&gitlab.GetMergeRequestCommitsOptions{ListOptions: gitlab.ListOptions{PerPage: gitlabPerPage, Page: int64(page)}})
		if cerr != nil {
			return nil, g.mapErr(http.MethodGet, path, cerr)
		}
		for _, c := range chunk {
			if c == nil || !fullSHARe.MatchString(c.ID) {
				return nil, badChangeCommit(repo, number)
			}
			out.SHAs, out.Commits = append(out.SHAs, c.ID), append(out.Commits, g.commitAccounts(cl, c))
		}
		if last, err := read.ends(resp, len(chunk), gitlabPerPage); last || err != nil {
			out.Complete = last
			return out, nil
		}
	}
	return out, nil
}

// RepoDefaultBranch is op 58 (forge-neutral brief 33) on GitLab: GET /projects/:id
// `.default_branch`. An empty value is could-not-check, never "main".
func (g *GitLabForge) RepoDefaultBranch(repo ForgeRepo) (string, error) {
	cl, err := g.client()
	if err != nil {
		return "", err
	}
	path := fmt.Sprintf("/projects/%s", g.projectPath(repo))
	p, _, err := cl.Projects.GetProject(repo.Slug(), nil)
	if err != nil {
		return "", g.mapErr(http.MethodGet, path, err)
	}
	if p.DefaultBranch == "" {
		return "", Unverifiable(fmt.Sprintf(
			"could-not-check: project %s reported no default branch — refusing to assume one", repo.Slug()), nil)
	}
	return p.DefaultBranch, nil
}
