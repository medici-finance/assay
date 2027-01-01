package deskkit

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/medici-finance/assay/perfrec"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	ghapi "github.com/cli/go-gh/v2/pkg/api"

	"github.com/medici-finance/assay/forgeread/adapters"
	ghissues "github.com/medici-finance/assay/forgeread/adapters/github"
	"github.com/medici-finance/assay/forgeread/adapters/pager"
)

// forge_github.go — the GitHub implementation of Forge, seated on the official go-gh
// library (github.com/cli/go-gh/v2, its pkg/api REST client + pkg/auth resolution) rather
// than a hand-rolled net/http stack or a shelled `gh` binary. It is an EXTRACTION of the
// behavior the desk tools already run against GitHub, pinned by the golden corpus in
// forge_github_golden_test.go so re-seating the transport changed nothing observable at the
// wire: request method/path/query, pagination, and error mapping are captured per operation
// and stay byte-identical.
//
// Why go-gh, and what it buys:
//   - The GitHub backend now talks the forge through the same class of library-backed client
//     the GitLab backend uses, so both are API-behind-one-interface, and the `gh` CLI need no
//     longer be installed/version-matched on a runner for these operations.
//   - Auth binds to the EXPLICITLY minted desk token. The client is constructed with both a
//     Host and an AuthToken set AND an explicit Transport, which makes go-gh's
//     optionsNeedResolution false — so it never consults gh's ambient keyring/config for a
//     token or host. An empty token is REFUSED (restClient below), never silently resolved
//     to an ambient gh-CLI identity. This preserves the refuse-if-unminted posture the desk
//     tools depend on (mirrors #562/#563) at the transport floor.
//
// It is handed an already-minted token (App installation token or PAT) — minting is the
// identity layer (spec §2/§5) and deliberately not part of this seam.
//
// This resolver-built backend is the desk's native read client, and its custody contract is
// pinned by nativeread_test.go: an unminted token is refused before any request (never an
// ambient identity), and the installation a read's token is minted for is the account of the
// repo being read, never one the environment names.

// GitHubForge implements Forge against the GitHub REST/GraphQL API with a bearer token.
// Same shape as HTTPRepoInfoFetcher (repovis.go): BaseURL defaults to GitHubAPIBase, Client
// defaults to go-gh's own transport, so a test points BaseURL at an httptest server (and may
// supply a Client whose Transport reaches it).
type GitHubForge struct {
	Token    string
	BaseURL  string
	Client   *http.Client
	Observer RequestObserver

	// rc caches the go-gh REST client built from Token/BaseURL. Lazily constructed by
	// restClient so a bare struct literal (the golden test's construction shape) still works.
	rc *ghapi.RESTClient

	// onlyRepo, when non-empty, is the ONE owner/name this backend's credential was admitted
	// for (the CI workflow token is the job's own repository). The shared read adapters'
	// Access refuses any other repository before a request is built (sharedread.go).
	onlyRepo string

	// now and sleep, when non-nil, override the clock and the wait RunWorkflow's run
	// correlation reads (the pre-dispatch time floor and the bounded wait between list
	// reads). They exist ONLY so a test pins the floor and drives the retry without real
	// elapsed time; production leaves both nil (time.Now / time.Sleep).
	now   func() time.Time
	sleep func(time.Duration)

	// ignoreEnv is for a service, which has nobody to read what GH_DEBUG asks for.
	ignoreEnv bool

	// together, when set, is the command whose limit lets the independent requests of one read be
	// sent at the same time (readahead.go).
	together *ReadAhead
}

var _ Forge = (*GitHubForge)(nil)

func (g *GitHubForge) baseURL() string {
	return GitHubBaseURLOrDefault(g.BaseURL)
}

// restClient returns the go-gh REST client for this forge, building it on first use.
//
// The token is bound EXPLICITLY: an empty Token is refused here rather than allowed to fall
// through to go-gh's ambient resolution (which would read gh's keyring/config). Setting Host,
// AuthToken and Transport all non-empty makes go-gh's optionsNeedResolution false, so no
// ambient lookup ever runs. The host is derived from BaseURL so go-gh's token roundtripper —
// which attaches the Authorization header only when the request host matches Host — sends the
// token to the real API host and to a test server, but never to an unrelated host.
func (g *GitHubForge) restClient() (*ghapi.RESTClient, error) {
	if g.Token == "" {
		return nil, missingForgeToken("refusing to reach the GitHub forge without an explicitly minted token — " +
			"the go-gh backend never falls back to an ambient gh-CLI keyring/config identity")
	}
	if g.rc != nil {
		return g.rc, nil
	}
	host := "github.com"
	if u, perr := url.Parse(g.baseURL()); perr == nil && u.Hostname() != "" {
		host = u.Hostname()
	}
	// Transport must be non-nil so go-gh does not treat the options as needing ambient
	// resolution. In production that is the default transport; a test may pass a Client whose
	// Transport reaches its httptest server.
	transport := http.DefaultTransport
	if g.Client != nil && g.Client.Transport != nil {
		transport = g.Client.Transport
	}
	// Timeout bounds every request this client sends (ForgeRequestTimeout, or a shorter or
	// longer one the injected Client sets). Without it go-gh builds an http.Client with no
	// deadline, and a stalled forge holds the shared audit lock of every desk write verb that
	// reads or writes through this backend while holding it.
	rc, err := ghapi.NewRESTClient(ghapi.ClientOptions{
		Host:      host,
		AuthToken: g.Token,
		// go-gh writes every request to stderr when GH_DEBUG is set.
		LogIgnoreEnv: g.ignoreEnv,
		Transport:    capForgeBodies(sameItemTransport{observedTransport(countRoundTrips(transport), g.Observer, "provider", false)}),
		Timeout:      g.requestTimeout(),
	})
	if err != nil {
		return nil, Unverifiable("cannot build go-gh REST client", err)
	}
	g.rc = rc
	return rc, nil
}

// requestTimeout is the per-request deadline of every client this backend builds: the
// injected Client's Timeout when it sets one, else ForgeRequestTimeout. Never zero.
func (g *GitHubForge) requestTimeout() time.Duration {
	return boundedTimeout(g.Client)
}

// ForgeAPIError is a non-2xx REST/GraphQL response. A caller maps it to Unverifiable (an
// API error mid-check means the precondition could not be positively verified). A 404 is
// distinguished via IsForgeNotFound — the only status that licenses a kind re-resolution.
// Status 200 is a GraphQL answer that answers nothing; see GraphQLAnswer.
//
// Body, when non-empty, is the forge's OWN structured error message for the failure —
// GitLab renders both its response shapes (`{"message": …}` and `{"error": …}`) into one
// readable string, and preserving it here is what turns a bare "HTTP 400" into an
// actionable refusal a caller can act on rather than guess at (issue #1415). It is
// control-stripped at the point it is captured (mapErr), like every other forge-origin
// string this tree renders, and it is OPTIONAL: a backend or status that carries no body
// leaves it empty and Error() falls back to the status-only form. Being a struct field, it
// is also available to programmatic classification via errors.As — the one narrow use is
// gitlabIsTransientMissingSourceBranch, which reads it to tell GitLab's post-push
// "source branch does not exist" race apart from every other 400.
type ForgeAPIError struct {
	Status int
	Method string
	Path   string
	Body   string
	// Message is the forge's own answer text for a GitHub non-2xx, exactly as go-gh decodes it
	// (the body's `message`, then each errors[] item on its own line; the status line when the
	// body is not JSON) — the text gh prints after `HTTP <status>: `. It is carried out of band
	// and NOT rendered by Error(), so every existing diagnostic is byte-identical.
	Message string
	// RateLimited is true when GhRateLimitSignature matches `HTTP <status>: <Message>` — the
	// text gh prints on stderr for this answer, minus gh's request URL. That is the whole of
	// what plugins/assay/scripts/{inbound,pr}-monitor.sh can see when their is_ratelimit decides
	// to stop a cycle, so a stop-on-limit poller built on this flag decides every answer the way
	// the scripts do (#1640 review F1). Nothing else feeds it: not a header (Retry-After and
	// X-RateLimit-* never reach gh's stderr), not the status class on its own (a 5xx whose
	// message names the limit matches, a 403 whose message does not, does not), not the request
	// path. It does not change Error()'s text — it exists for IsForgeRateLimited, so a poller
	// that trips a limit can stop the cycle instead of compounding it with the remaining reads.
	RateLimited bool
	// DiffTooLarge is true only for GitHub's refusal to render a whole diff past its own limits:
	// a 406 whose errors[] names the code too_large. ChangeDiff sets it, and puts the forge's
	// sentence in Body, so every caller's diagnostic names the limit. See IsForgeDiffTooLarge.
	DiffTooLarge bool
}

func (e *ForgeAPIError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("forge API %s %s returned HTTP %d: %s", e.Method, e.Path, e.Status, e.Body)
	}
	return fmt.Sprintf("forge API %s %s returned HTTP %d", e.Method, e.Path, e.Status)
}

// IsForgeNotFound reports whether err is a 404 from the forge REST layer. It unwraps, so a
// ForgeAPIError nested in a DeskError is still recognised.
func IsForgeNotFound(err error) bool {
	var ae *ForgeAPIError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}

// IsForgeForbidden reports whether err is a 403 from the forge REST layer. It unwraps, so a
// ForgeAPIError nested in a DeskError is still recognised. A 403 is distinct from a 404: it
// means the token is authenticated but lacks the scope for THIS endpoint (e.g. the legacy
// branch-protection endpoint needs `administration`, which the reviewer/worker App tokens do
// not carry), which licenses an admin-free re-resolution rather than a fail-open empty.
func IsForgeForbidden(err error) bool {
	var ae *ForgeAPIError
	return errors.As(err, &ae) && ae.Status == http.StatusForbidden
}

// IsForgeDiffTooLarge reports whether err is the forge's own statement that a change is too
// large for a whole diff. Asking again gives the same answer, and the change itself is fine, so
// a caller may read the per-file patches of ListChangedFiles instead. No other failure says that.
func IsForgeDiffTooLarge(err error) bool {
	var ae *ForgeAPIError
	return errors.As(err, &ae) && ae.DiffTooLarge
}

// IsForgeRateLimited reports whether err is a forge rate-limit answer: a 429 from either
// backend, or a GitHub answer whose text carries the scripts' signature (see
// ForgeAPIError.RateLimited). It unwraps, so a ForgeAPIError nested in a DeskError is still
// recognised. A plain 403 (a missing scope) is NOT a rate limit: treating it as one would stop
// a poll cycle on a permissions fault that retrying never clears. Neither is a GitHub PRIMARY
// quota-exhausted 403 ("API rate limit exceeded for …"), nor a 403 whose only rate-limit sign
// is a Retry-After header — the oracle scripts cannot see a header and retain-and-continue on
// both, never stop the cycle (#1640 review F1).
func IsForgeRateLimited(err error) bool {
	var ae *ForgeAPIError
	return errors.As(err, &ae) && (ae.Status == http.StatusTooManyRequests || ae.RateLimited)
}

// GhRateLimitSignature is plugins/assay/scripts/{inbound,pr}-monitor.sh's is_ratelimit
// pattern, verbatim: `grep -qiE 'secondary rate limit|(http )?429|too many requests'` over gh's
// captured stderr. The optional `(http )?` group makes the second branch the bare digits 429
// anywhere in the text — kept as-is, because matching it is what parity with the scripts means.
var GhRateLimitSignature = lazyRegexp(`(?i)secondary rate limit|(http )?429|too many requests`)

// ghHTTPErrorRateLimited decides a non-2xx go-gh HTTPError the way the oracle scripts decide the
// same failure: GhRateLimitSignature over `HTTP <status>: <message>`, which is go-gh's own
// HTTPError rendering — the text gh prints on stderr — minus the request URL gh appends (gh's
// endpoint, never this request's path; see ForgeAPIError.RateLimited). The message already holds
// every errors[] item on its own line, as gh prints them. Headers are never read: a Retry-After
// the scripts cannot see must not stop a cycle they would have continued (#1640 review F1).
func ghHTTPErrorRateLimited(he *ghapi.HTTPError) bool {
	return GhRateLimitSignature.MatchString(fmt.Sprintf("HTTP %d: %s", he.StatusCode, he.Message))
}

// ErrForgeEmptyRepo is the canonical, backend-NEUTRAL signal that the forge has positively
// answered "this repository has no commits yet". It is a distinct KNOWN state (no-commits),
// NOT a read failure. Each backend translates ITS OWN empty signal into this sentinel inside
// ListRecentCommits — GitHub answers 409 Conflict ("Git Repository is empty.") on the commits
// endpoint, GitLab answers 404 on its commits list — so the shared IsForgeEmptyRepo predicate
// tests for exactly this sentinel rather than guessing from a raw HTTP status backend-blind.
// That distinction is load-bearing: a bare status is ambiguous across backends, and a GitHub
// 404 means the repo is gone/renamed or the token has lost access — a could-not-check the
// branch-health probe must SURFACE, never fold into "empty".
var ErrForgeEmptyRepo = errors.New("forge repository has no commits (empty repository)")

// IsForgeEmptyRepo reports whether err carries the canonical empty-repository sentinel
// (ErrForgeEmptyRepo), which a backend's ListRecentCommits raises only for the forge's own
// positive "no commits yet" answer. It is a distinct KNOWN state (no-commits), not a read
// failure, so a caller (deskboard's branch-health probe) tests for it explicitly rather than
// folding it into could-not-check. It unwraps, so a wrapped sentinel is still recognised.
func IsForgeEmptyRepo(err error) bool {
	return errors.Is(err, ErrForgeEmptyRepo)
}

// GitHubSaysEmpty reports whether an answer is GitHub's "this repository has no commits". It gives 409 for
// a repository that is unavailable too, so whoever frees something by it also asks isEmpty.
func GitHubSaysEmpty(status int, message string) bool {
	return status == http.StatusConflict && strings.HasPrefix(strings.TrimSpace(message), "Git Repository is empty")
}

// isEmpty is the second question: only a plain yes counts.
func (g *GitHubForge) isEmpty(repo ForgeRepo) bool {
	var got struct {
		Data   struct{ Repository struct{ IsEmpty bool } }
		Errors []json.RawMessage
	}
	err := g.doJSON(http.MethodPost, "/graphql", map[string]any{
		"query":     `query($owner:String!,$name:String!){repository(owner:$owner,name:$name){isEmpty}}`,
		"variables": map[string]any{"owner": repo.Owner, "name": repo.Name},
	}, &got)
	return err == nil && len(got.Errors) == 0 && got.Data.Repository.IsEmpty
}

// doJSON performs one REST call through the go-gh client, decoding a 2xx body into out (if
// non-nil and non-empty). A non-2xx is mapped to a *ForgeAPIError carrying the status, method
// and path — go-gh surfaces a non-2xx as its own *api.HTTPError, which is translated back to
// the forge's stable error shape so error CLASSIFICATION (401 vs 403 vs 404, and
// IsForgeNotFound) is unchanged from the pre-go-gh backend. A transport/marshal/parse failure
// is Unverifiable. The full URL is built here (baseURL()+path) and passed to go-gh's client,
// whose restURL passes an absolute URL through unchanged — so path, query and body are emitted
// exactly as constructed, which is what the golden corpus pins.
func (g *GitHubForge) doJSON(method, path string, in, out any) error {
	_, err := g.doJSONHeader(method, path, in, out)
	return err
}

// doJSONHeader is doJSON returning the response headers too, including the forge's
// own pagination signal (`Link: rel="next"`).
//
// A degraded transport never yields a SHORTER answer with a nil error (#1032): the body
// read's error is kept — a connection cut mid-transfer hands back whatever arrived, which
// can still parse (`[]`), so discarding the error turns a truncated page into a complete,
// empty one — and a ZERO-BYTE body where JSON was expected is an error, not an empty
// result: the forge answers an empty collection as `[]`, never as nothing. cmd/issueboard
// reads an issue's absence from the open-issue listing as evidence about that issue, so a
// listing this seam hands back must be the whole listing or an error.
func (g *GitHubForge) doJSONHeader(method, path string, in, out any) (http.Header, error) {
	resp, capture, err := g.requestJSON(method, path, in)
	if err != nil {
		g.dropRefused(method, path, err)
		return nil, err
	}
	defer resp.Body.Close()
	raw, readErr := ReadCappedForgeBody(resp.Body, method+" "+path)
	if capture != nil && capture.body != nil {
		attachRequestPoints(capture.body, decodeRequestPoints(raw, perfrec.UnitGitHubPoints))
	}
	if IsForgeBodyOverCap(readErr) {
		// Not a transient cut: the same request returns the same oversize body again.
		return nil, readErr
	}
	if readErr != nil {
		return nil, transientRead(Unverifiable(fmt.Sprintf("%s %s response body cut off mid-transfer (%d bytes arrived) — refusing to treat a partial answer as a complete one", method, path, len(raw)), readErr))
	}
	if out != nil {
		if len(raw) == 0 {
			return nil, transientRead(Unverifiable(fmt.Sprintf("%s %s returned HTTP %d with an empty body where a JSON answer was expected — an absent answer is not an empty one", method, path, resp.StatusCode), nil))
		}
		if uerr := json.Unmarshal(raw, out); uerr != nil {
			return nil, transientRead(Unverifiable(fmt.Sprintf("cannot parse %s %s response", method, path), uerr))
		}
		if path == "/graphql" {
			if aerr := GraphQLAnswer(raw); aerr != nil {
				return nil, aerr
			}
		}
	}
	return resp.Header, nil
}

// requestJSON owns the existing admitted request path for both ordinary JSON
// reads and streaming, fixed-shape observations. The caller closes the body.
func (g *GitHubForge) requestJSON(method, path string, in any) (*http.Response, *pointCapture, error) {
	rc, err := g.restClient()
	if err != nil {
		return nil, nil, err
	}
	var bodyReader io.Reader
	pointsSelected := false
	if path == "/graphql" && g.Observer.Sink != nil && g.baseURL() == GitHubAPIBase {
		in, pointsSelected = ghPointInput(in)
	}
	if in != nil {
		b, merr := json.Marshal(in)
		if merr != nil {
			return nil, nil, Unverifiable("cannot marshal request body", merr)
		}
		bodyReader = bytes.NewReader(b)
	}
	ctx := context.Background()
	var capture *pointCapture
	if pointsSelected {
		// go-gh sanitizes JSON through another response-body wrapper. Keep the
		// observation handle on this operation rather than asserting the body's
		// concrete type after library response processing.
		capture = &pointCapture{}
		ctx = context.WithValue(ctx, pointCaptureKey{}, capture)
	}
	resp, rerr := rc.RequestWithContext(ctx, method, g.baseURL()+path, bodyReader)
	if rerr != nil {
		var he *ghapi.HTTPError
		if errors.As(rerr, &he) {
			return nil, nil, &ForgeAPIError{Status: he.StatusCode, Method: method, Path: path,
				Message: he.Message, RateLimited: ghHTTPErrorRateLimited(he)}
		}
		return nil, nil, Unverifiable(fmt.Sprintf("%s %s failed", method, path), rerr)
	}
	return resp, capture, nil
}

// hasNextLink reports whether a REST response's `Link` header advertises another page
// (`rel="next"`) — the forge's own, authoritative more-pages signal, the twin of the GitLab
// client's NextPage.
func hasNextLink(h http.Header) bool {
	for _, v := range h.Values("Link") {
		for _, part := range strings.Split(v, ",") {
			if strings.Contains(part, `rel="next"`) || strings.Contains(part, "rel=next") {
				return true
			}
		}
	}
	return false
}

// --- REST wire shapes (only the fields consumed) ---

type ghPullWire struct {
	Number       int    `json:"number"`
	State        string `json:"state"`
	Draft        bool   `json:"draft"`
	NodeID       string `json:"node_id"`
	Title        string `json:"title"`
	Body         string `json:"body"`
	ChangedFiles int    `json:"changed_files"`
	User         struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
	} `json:"user"`
	Head struct {
		SHA  string          `json:"sha"`
		Ref  string          `json:"ref"`
		Repo *ghPullRepoWire `json:"repo"`
	} `json:"head"`
	Base struct {
		SHA  string          `json:"sha"`
		Ref  string          `json:"ref"`
		Repo *ghPullRepoWire `json:"repo"`
	} `json:"base"`
	HTMLURL   string `json:"html_url"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	MergedAt  string `json:"merged_at"`
	Merged    bool   `json:"merged"`
	// MergeCommitSHA is GitHub's `merge_commit_sha`, which on an OPEN pull names a TEST-merge
	// commit no merge produced; ghPullFromWire keeps it only when Merged is true.
	MergeCommitSHA string `json:"merge_commit_sha"`
	MergedBy       *struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
		Type  string `json:"type"`
	} `json:"merged_by"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	// Mergeable is GitHub's THREE-state answer rendered as a JSON tri-state: true, false,
	// or null while the background merge computation is still running. It is decoded as a
	// *bool precisely so null stays distinguishable from false — collapsing the two would
	// report "not yet computed" as "conflicting", which refuses flips that should proceed,
	// and the opposite collapse would report it as mergeable, which is the fail-open half.
	Mergeable *bool `json:"mergeable"`
	// MergeableState is GitHub's `mergeable_state`, the REST rendering of the GraphQL
	// mergeStateStatus enum in lower case. ghPullFromWire upper-cases it.
	MergeableState string `json:"mergeable_state"`
}

// ghPullRepoWire is the repository a pull's head or base branch lives in. GitHub sends it as
// null for the head of a pull whose fork was deleted, so it is decoded as a pointer and a null
// stays distinguishable from a real repository.
type ghPullRepoWire struct {
	FullName string `json:"full_name"`
}

// ghCrossRepo derives PullRequest.CrossRepo from the head and base repositories GitHub reports
// on the pull itself. Either side absent (null, or no full_name) is EMPTY — could-not-check —
// never "same": a deleted fork must not read as a branch in the base repository.
func ghCrossRepo(head, base *ghPullRepoWire) string {
	if head == nil || base == nil || head.FullName == "" || base.FullName == "" {
		return ""
	}
	if strings.EqualFold(head.FullName, base.FullName) {
		return CrossRepoSame
	}
	return CrossRepoFork
}

// ghMergeableState maps GitHub's tri-state `mergeable` field onto the forge-neutral
// vocabulary PullRequest.Mergeable carries.
func ghMergeableState(m *bool) string {
	switch {
	case m == nil:
		return MergeableUnknown
	case *m:
		return Mergeable
	default:
		return MergeableConflicting
	}
}

type ghIssueWire struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	State  string `json:"state"`
	Body   string `json:"body"`
	User   struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
		Type  string `json:"type"`
	} `json:"user"`
	// ClosedBy is the account GitHub reports as the last closer. It survives a reopen, so
	// GetIssue keeps it only while the issue's state is closed.
	ClosedBy *struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
		Type  string `json:"type"`
	} `json:"closed_by"`
	PullRequest *struct {
		URL string `json:"url"`
	} `json:"pull_request"`
	HTMLURL   string `json:"html_url"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	Labels    []struct {
		Name string `json:"name"`
	} `json:"labels"`
}

type ghReviewWire struct {
	HTMLURL string `json:"html_url"`
	ID      int64  `json:"id"`
	User    struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
	} `json:"user"`
	State       string `json:"state"`
	CommitID    string `json:"commit_id"`
	Body        string `json:"body"`
	SubmittedAt string `json:"submitted_at"`
}

type ghFileWire struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
	Status           string `json:"status"`
	// Patch is decoded as a pointer so an ABSENT key (binary or oversized file) stays
	// distinguishable from an empty patch.
	Patch *string `json:"patch"`
}

type ghCombinedStatusWire struct {
	State      string `json:"state"`
	TotalCount int    `json:"total_count"`
	Statuses   []struct {
		TargetURL string `json:"target_url"`
		State     string `json:"state"`
		Context   string `json:"context"`
		CreatedAt string `json:"created_at"`
	} `json:"statuses"`
}

type ghCheckRunsWire struct {
	TotalCount int `json:"total_count"`
	CheckRuns  []struct {
		HTMLURL    string `json:"html_url"`
		DetailsURL string `json:"details_url"`
		App        struct {
			Slug string `json:"slug"`
		} `json:"app"`
		ID          int64  `json:"id"`
		Name        string `json:"name"`
		Status      string `json:"status"`
		Conclusion  string `json:"conclusion"`
		StartedAt   string `json:"started_at"`
		CompletedAt string `json:"completed_at"`
	} `json:"check_runs"`
}

// ghCheckSuitesWire is one page of GET /commits/{sha}/check-suites.
type ghCheckSuitesWire struct {
	TotalCount  int `json:"total_count"`
	CheckSuites []struct {
		ID         int64  `json:"id"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		App        struct {
			Slug string `json:"slug"`
		} `json:"app"`
		LatestCheckRunsCount int    `json:"latest_check_runs_count"`
		CreatedAt            string `json:"created_at"`
	} `json:"check_suites"`
}

// ghLabelWire is one entry of the repo/issue label listings.
type ghLabelWire struct {
	Name string `json:"name"`
}

// ghRequiredStatusChecksWire is the branch-protection required-status-checks object. GitHub
// carries the required contexts in TWO shapes for compatibility: the legacy flat `contexts`
// list of names, and the newer `checks` array whose entries pair a context name with an
// optional app id. Both are decoded and unioned so a context named in only one shape is
// never missed — a required check the reader dropped would read as "nothing required", the
// fail-open direction.
type ghRequiredStatusChecksWire struct {
	Contexts []string `json:"contexts"`
	Checks   []struct {
		Context string `json:"context"`
	} `json:"checks"`
}

// ghBranchProtectedWire is the single field the admin-free fallback reads from
// `GET /repos/{o}/{r}/branches/{b}`: whether ANYTHING protects the branch. This endpoint is
// readable by a plain repo token (no `administration` scope), unlike the legacy protection
// endpoint, so it answers "is the required set necessarily empty" without admin rights.
//
// It also carries the branch's CLASSIC-protection summary (`protection`), which the same plain
// read can see: `enabled` says whether classic branch protection applies at all, and its
// `required_status_checks` names the contexts that protection requires. All three are pointers
// so an ABSENT field is told apart from an explicit one: an absent summary, or an absent
// `enabled` with no required-checks summary, means classic protection cannot be ruled out. No
// premise is taken about how a ruleset-governed branch fills this in (one observed
// ruleset-governed branch reads `enabled: true` with an empty, `enforcement_level: "off"`
// required-checks summary), so a summary that is present is read for its contexts whatever
// `enabled` says.
type ghBranchProtectedWire struct {
	Protected  bool `json:"protected"`
	Protection *struct {
		Enabled              *bool `json:"enabled"`
		RequiredStatusChecks *struct {
			Contexts []string `json:"contexts"`
			Checks   []struct {
				Context string `json:"context"`
			} `json:"checks"`
		} `json:"required_status_checks"`
	} `json:"protection"`
}

// ghBranchRuleWire is one entry of `GET /repos/{o}/{r}/rules/branches/{b}` — the EFFECTIVE
// rules applying to the branch, including those contributed by rulesets (not just classic
// branch protection). Only the `required_status_checks` rule type carries required contexts,
// under `parameters.required_status_checks[].context`; other rule types leave that slice
// empty and contribute nothing. This endpoint is readable by the same plain repo token, so it
// closes the ruleset gap the admin-only legacy endpoint leaves behind.
type ghBranchRuleWire struct {
	Type       string `json:"type"`
	Parameters struct {
		RequiredStatusChecks []struct {
			Context string `json:"context"`
		} `json:"required_status_checks"`
	} `json:"parameters"`
}

// ghTimelineWire is one entry of the issue/PR timeline. Only `labeled` events matter to the
// applier-aware label-event read, and only the label name plus the actor that applied it.
type ghTimelineWire struct {
	Event     string `json:"event"`
	CreatedAt string `json:"created_at"`
	Label     struct {
		Name string `json:"name"`
	} `json:"label"`
	Actor struct {
		Login  string `json:"login"`
		ID     int64  `json:"id"`
		NodeID string `json:"node_id"`
	} `json:"actor"`
	App json.RawMessage `json:"performed_via_github_app"` // null = no App acted; absent = not said
}

// labelVia reads whether an App did a label event under the account the event names.
func labelVia(app json.RawMessage) string {
	switch strings.TrimSpace(string(app)) {
	case "":
		return ""
	case "null":
		return LabelByHand
	}
	return LabelByApp
}

// Pagination constants — extracted from deskpost's github.go, byte-for-byte. GitHub's
// default page size is 30, so an omitted per_page silently truncates a longer rollup; every
// walk here sends per_page=100 and reconciles against the total the head asserts.
const (
	forgeReviewPerPage = 100
	forgeFilePerPage   = 100
	forgeMaxFilePages  = 40 // 4000 entries; GitHub's own /files cap is 3000
	forgeCIPerPage     = 100
	forgeMaxCIPages    = 25 // 2500 items; exceeding it leaves len < TotalCount → fail closed
)

// --- Reads ---

func (g *GitHubForge) GetPullRequest(repo ForgeRepo, number int) (*PullRequest, error) {
	var w ghPullWire
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d", repo.Owner, repo.Name, number)
	if err := g.doJSON(http.MethodGet, path, nil, &w); err != nil {
		return nil, err
	}
	if w.Number != number {
		return nil, answeredForAnother(path, w.Number)
	}
	return ghPullFromWire(w), nil
}

// ghPullFromWire maps a decoded pull object onto the interface's PullRequest. It is shared by
// the single-change read (GetPullRequest) and the branch lookup (OpenChangeForBranch) so the
// two cannot map one wire shape two ways — the list endpoint the branch lookup uses returns the
// SAME object shape, minus the fields (mergeable, changed_files) the list form omits, which
// decode to their zero values (MergeableUnknown, 0) rather than a wrong value.
func ghPullFromWire(w ghPullWire) *PullRequest {
	labels := make([]string, 0, len(w.Labels))
	for _, l := range w.Labels {
		labels = append(labels, l.Name)
	}
	var mergedBy *Account
	if w.Merged && w.MergedBy != nil {
		mergedBy = &Account{Login: w.MergedBy.Login, ID: w.MergedBy.ID, Type: w.MergedBy.Type}
	}
	return &PullRequest{
		MergedBy:     mergedBy,
		Number:       w.Number,
		State:        w.State,
		Draft:        w.Draft,
		NodeID:       w.NodeID,
		Title:        w.Title,
		Body:         w.Body,
		ChangedFiles: w.ChangedFiles,
		Author:       Account{Login: w.User.Login, ID: w.User.ID},
		HeadSHA:      w.Head.SHA,
		CreatedAt:    w.CreatedAt,
		UpdatedAt:    w.UpdatedAt,
		MergedAt:     w.MergedAt,
		Merged:       w.Merged,
		Mergeable:    ghMergeableState(w.Mergeable),
		// The forge's merge verdict, upper-cased to the GraphQL enum spelling.
		MergeStateStatus: strings.ToUpper(strings.TrimSpace(w.MergeableState)),
		Labels:           labels,
		URL:              w.HTMLURL,
		HeadRef:          w.Head.Ref,
		BaseSHA:          w.Base.SHA,
		BaseRef:          w.Base.Ref,
		CrossRepo:        ghCrossRepo(w.Head.Repo, w.Base.Repo),
		// Only a merged pull has a merge commit; an open pull's merge_commit_sha is a
		// test-merge SHA and must not leak through as one (forge-neutral brief 33 Task 2.1).
		MergeCommitSHA: ghMergeCommitSHA(w),
	}
}

// ghMergeCommitSHA is merge_commit_sha for a MERGED pull and empty for any other.
func ghMergeCommitSHA(w ghPullWire) string {
	if !w.Merged {
		return ""
	}
	return w.MergeCommitSHA
}

func (g *GitHubForge) GetIssue(repo ForgeRepo, number int) (*Issue, error) {
	var w ghIssueWire
	path := fmt.Sprintf("/repos/%s/%s/issues/%d", repo.Owner, repo.Name, number)
	if err := g.doJSON(http.MethodGet, path, nil, &w); err != nil {
		return nil, err
	}
	if w.Number != number {
		return nil, answeredForAnother(path, w.Number)
	}
	labels := make([]string, 0, len(w.Labels))
	for _, l := range w.Labels {
		labels = append(labels, l.Name)
	}
	iss := &Issue{
		Number:        w.Number,
		Title:         w.Title,
		State:         w.State,
		Author:        Account{Login: w.User.Login, ID: w.User.ID, Type: w.User.Type},
		IsPullRequest: w.PullRequest != nil,
		URL:           w.HTMLURL,
		Labels:        labels,
		Body:          w.Body,
		CreatedAt:     w.CreatedAt,
		UpdatedAt:     w.UpdatedAt,
	}
	// closed_by survives a reopen; a closer on an issue that is not closed no longer stands
	// (forge-neutral brief 33 Task 2.7). A null closer on a closed issue stays zero — could-not-check.
	if w.State == "closed" && w.ClosedBy != nil {
		iss.ClosedBy = Account{Login: w.ClosedBy.Login, ID: w.ClosedBy.ID, Type: w.ClosedBy.Type}
	}
	return iss, nil
}

// GetIssueTyped is GetIssue with the caller's stated kind VALIDATED against what the number
// is. GitHub numbers issues and pull requests in ONE sequence, so there is nothing to route
// on — the one read answers both — but a caller that said "issue" and is handed a pull
// request (or the reverse) would go on to act on the wrong kind of object under the right
// number, so the mismatch is a could-not-check error naming both, never a silent hand-back.
// A 404 is returned as-is (IsForgeNotFound holds). An unknown kind is refused.
func (g *GitHubForge) GetIssueTyped(repo ForgeRepo, number int, kind TargetKind) (*Issue, error) {
	switch kind {
	case TargetIssue, TargetChange:
	default:
		return nil, Refused(fmt.Sprintf("refused: GetIssueTyped: unknown target kind %q for %s#%d", string(kind), repo.Slug(), number))
	}
	iss, err := g.GetIssue(repo, number)
	if err != nil {
		return nil, err
	}
	if iss.IsPullRequest && kind == TargetIssue {
		return nil, Unverifiable(fmt.Sprintf(
			"could-not-check: %s#%d is a pull request, not an issue — state the kind you mean (--kind pr)",
			repo.Slug(), number), nil)
	}
	if !iss.IsPullRequest && kind == TargetChange {
		return nil, Unverifiable(fmt.Sprintf(
			"could-not-check: %s#%d is an issue, not a pull request — state the kind you mean (--kind issue)",
			repo.Slug(), number), nil)
	}
	return iss, nil
}

// OpenChangeForBranch resolves the single OPEN pull request whose HEAD branch is `branch`
// (`GET /repos/{o}/{r}/pulls?head={owner}:{branch}&state=open`). The head filter is spelled
// `owner:branch` — GitHub's own `user:ref` form — so it matches only same-repo branches, which
// is every change this desk opens. NONE open → (nil, nil). MORE THAN ONE → a could-not-check
// REFUSAL: two open PRs on one source branch has no single right answer, and a silent first-
// match would route deskpr's mergeable read or an edit at whichever GitHub listed first.
func (g *GitHubForge) OpenChangeForBranch(repo ForgeRepo, branch string) (*PullRequest, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return nil, Unverifiable("OpenChangeForBranch needs a non-empty source branch for "+repo.Slug(), nil)
	}
	head := fmt.Sprintf("%s:%s", repo.Owner, branch)
	path := fmt.Sprintf("/repos/%s/%s/pulls?head=%s&state=open&per_page=%d",
		repo.Owner, repo.Name, url.QueryEscape(head), forgeFilePerPage)
	var w []ghPullWire
	hdr, err := g.doJSONHeader(http.MethodGet, path, nil, &w)
	if err != nil {
		return nil, err
	}
	if err := cut(!hasNextLink(hdr)); err != nil {
		return nil, err
	}
	switch len(w) {
	case 0:
		return nil, nil
	case 1:
		return ghPullFromWire(w[0]), nil
	default:
		return nil, Unverifiable(fmt.Sprintf(
			"could-not-check: %d open changes share source branch %q in %s — refusing to guess which one is "+
				"meant; a single open change per source branch is the assumption this read is allowed to make, "+
				"and it does not hold here", len(w), branch, repo.Slug()), nil)
	}
}

// SearchIssues runs a repo-scoped free-text search over ISSUES only (never PRs): the query is
// prefixed with `repo:{o}/{r} is:issue`, so the caller supplies free text and the backend owns
// the scope qualifiers — the closed-surface property (no caller-supplied search syntax).
func (g *GitHubForge) SearchIssues(repo ForgeRepo, in SearchIssuesInput) ([]IssueSearchResult, error) {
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
	scope := "is:issue"
	if in.OpenOnly {
		scope += " is:open"
	}
	q := strings.TrimSpace(fmt.Sprintf("repo:%s %s %s", repo.Slug(), scope, strings.TrimSpace(in.Query)))
	path := fmt.Sprintf("/search/issues?q=%s&per_page=%d", url.QueryEscape(q), forgeSearchPerPage)
	var w ghIssueSearchWire
	if err := g.doJSON(http.MethodGet, path, nil, &w); err != nil {
		return nil, err
	}
	if w.IncompleteResults {
		// The search timed out on the forge's side and answered with part of the index. A
		// caller reads the item list as the whole candidate set, so a partial one is unknown.
		return nil, Unverifiable(fmt.Sprintf("could-not-check: the issue search in %s returned incomplete results", repo.Slug()), nil)
	}
	out := make([]IssueSearchResult, 0, len(w.Items))
	for _, it := range w.Items {
		labels := make([]string, 0, len(it.Labels))
		for _, l := range it.Labels {
			labels = append(labels, l.Name)
		}
		out = append(out, IssueSearchResult{
			Number: it.Number, Title: it.Title, State: it.State, Labels: labels, URL: it.HTMLURL,
		})
	}
	return out, nil
}

// ListLabels reads the repo's label NAMES (`GET /repos/{o}/{r}/labels`, paginated). Read-only:
// it never creates a label, which is the whole reason it is a separate op from ApplyLabels's
// ensure step (deskfile's probe files unstamped on a missing label rather than minting it).
func (g *GitHubForge) ListLabels(repo ForgeRepo) ([]string, error) {
	var all []string
	for page := 1; page <= forgeMaxFilePages; page++ {
		var chunk []ghLabelWire
		path := fmt.Sprintf("/repos/%s/%s/labels?per_page=%d&page=%d",
			repo.Owner, repo.Name, forgeFilePerPage, page)
		hdr, err := g.doJSONHeader(http.MethodGet, path, nil, &chunk)
		if err != nil {
			return nil, err
		}
		for _, l := range chunk {
			all = append(all, l.Name)
		}
		if !goesOn(hdr, len(chunk), forgeFilePerPage) {
			return all, nil
		}
	}
	return nil, cut(false)
}

// forgeIssuePerPage is the page of the bulk issue read, which paginates to exhaustion. The
// open-change read is a cursor walk to the end of the list, bounded by OpenChangesCeiling and
// reporting it (OpenChanges.Cap), so a forge holding more signals a truncated population rather
// than a confident count over an unknown remainder.
const (
	forgeIssuePerPage = 100
	// forgeOpenChangesPage / forgeOpenChangesMinPage / forgeOpenChangesRetries bound the
	// open-change walk (#3096): pages of 25 changes, halved on a transient failure to a floor
	// of 6, with at most 4 smaller retries across the whole walk. One unpaginated page of 100
	// changes with their reviews, labels and rollup contexts outran the forge's own time
	// budget (a 504, an empty 200 or a body cut off mid-JSON) while pages of 20-50 answered.
	forgeOpenChangesPage    = 25
	forgeOpenChangesMinPage = 6
	forgeOpenChangesRetries = 4
	// forgeOpenRowsPage is the page of the walk that asks for the row fields only: scalars, with
	// no list per change, which the forge answers a hundred at a time (#6041).
	forgeOpenRowsPage = 100
	// forgeMaxIssuePages bounds the open-issue walk (the GitLab arm's gitlabMaxIssuePage
	// twin): a forge still advertising more pages past it is a could-not-check, never a
	// silently truncated listing.
	forgeMaxIssuePages = 100
	// forgeListChangesWindow bounds the ListChanges read to the forgeListChangesWindow most
	// recently updated changes. Unlike the open-issue walk this does NOT refuse at the ceiling —
	// the represented-PR reconciliation would rather work off the recent window than hold every
	// dispatch on a repo whose lifetime merged-PR count exceeds it — so the ceiling is reported
	// as ChangeList.Incomplete and the consumer decides. The window (500 recent changes) covers
	// the currently-active briefs a phantom check reasons about.
	//
	// forgeListChangesPage / forgeListChangesMinPage / forgeListChangesRetries are the walk's
	// paging (#6475), the open-change walk's figures: pages of 25 changes, halved on a transient
	// failure to a floor of 6, with at most 4 smaller retries across the whole walk. Each change
	// carries its whole body (the `Brief:` trailer is read from it), and on a repo with a large
	// PR history the forge cut a page of 100 off mid-transfer (~400 KB) on every run.
	forgeListChangesWindow  = 500
	forgeListChangesPage    = 25
	forgeListChangesMinPage = 6
	forgeListChangesRetries = 4
	// forgeBranchChangesRequests is the runaway bound of a ListChanges walk scoped to one head
	// branch, which has no item window: 100 requests is at most 2500 changes on one branch name
	// at 25 a page. Retries count toward it and a halved page size stays halved, so after a
	// transient failure it covers fewer (about 600 at the floor size of 6). Reaching it fails the
	// read could-not-check; it never hands back a shorter list.
	forgeBranchChangesRequests = 100
)

// ghOpenChangesQuery is the bulk open-PR read, hand-authored so it requests EXACTLY the
// fields the board classifies on — and, deliberately, the rollup CONTEXTS without the
// `checkSuite { workflowRun … }` sub-selection gh's built-in `statusCheckRollup` field
// hardcodes. That sub-field is a LINK to the Actions run and needs `actions:read`; under an
// App holding only `checks:read` it 403s and, on a repo with many Actions suites, sinks the
// whole read to an empty non-2xx. Every conclusion the board reads (CheckRun.status/
// conclusion, StatusContext.state) is covered by `checks:read` alone, so requesting the
// contexts ourselves without checkSuite/workflowRun drops the scope dependency entirely.
// CheckRun.databaseId is the same numeric run id the REST check-runs read serves as `id`; it
// is selected so both reads render one run to the same RollupNode.ID / CheckRun.ID (via
// checkRunID), which is the CI-check history's attempt key (ci-check-v1). It is a scalar on a
// node already requested — no extra request, and no scope beyond `checks:read`. The head
// commit's oid and committedDate are scalars on that same commit node, selected for the
// stale-approval test (#3093, ReviewPredatesHead) at the same zero request/point cost.
const ghOpenChangesQuery = `query($owner:String!,$name:String!,$first:Int!,$after:String){repository(owner:$owner,name:$name){pullRequests(states:OPEN,first:$first,after:$after,orderBy:{field:CREATED_AT,direction:DESC}){pageInfo{hasNextPage endCursor} nodes{number title body state isDraft createdAt lastEditedAt updatedAt author{login __typename} mergeStateStatus mergeable headRefOid headRefName baseRefName labels(first:100){nodes{name}} commits(last:1){nodes{commit{oid committedDate statusCheckRollup{contexts(first:100){nodes{__typename ...on CheckRun{databaseId name status conclusion startedAt completedAt} ...on StatusContext{context state createdAt}}}}}}}}}}}`

// ghOpenChangeRowsQuery is the open-change row read behind StandaloneChanges.OpenChangeRows. It
// walks the SAME population as ghOpenChangesQuery — pullRequests(states:OPEN) ordered
// CREATED_AT DESC through openChangesRead, so the cap and its truncation signal are shared —
// but requests only the row fields: number, title, state, draft flag, creation and update times,
// head oid, head and base branches, and the author with its kind and numeric id. The board
// document's author carries no databaseId, and
// an automatic-review whitelist pins on the id, so the id is read through the concrete-type
// fragments (the Actor interface has no databaseId), as ghListChangesQuery does. No rollup and
// no per-change connection: one bounded read per page, no checks or actions scope.
const ghOpenChangeRowsQuery = `query($owner:String!,$name:String!,$first:Int!,$after:String){repository(owner:$owner,name:$name){pullRequests(states:OPEN,first:$first,after:$after,orderBy:{field:CREATED_AT,direction:DESC}){pageInfo{hasNextPage endCursor} nodes{number title state isDraft createdAt updatedAt author{login __typename ...on User{databaseId} ...on Bot{databaseId}} headRefOid headRefName baseRefName}}}}`

// ghListChangesQuery is the states-scoped, cursor-paginated changes read behind ListChanges.
// `$head` is sent only for a read scoped to one head branch (ChangeStates.HeadRef); unsent, the
// headRefName argument does not filter. It
// requests EXACTLY the ChangeRef fields — number, state, head oid, source branch (headRefName),
// title, body (with its link trailers), mergedAt — and no rollup, so it carries none of
// ghOpenChangesQuery's actions:read/checks:read scope surface. `$states` is a
// `[PullRequestState!]` variable (OPEN | MERGED | CLOSED) built from the ChangeStates the caller
// asked for; ordering is UPDATED_AT DESC so the bounded window is the changes most likely to
// represent a currently-queued brief; pageInfo drives the bounded cursor walk. forge-neutral brief 33
// added the base branch (baseRefName), the fork facts (isCrossRepository, headRepository) and
// the author with its kind and numeric id (the Actor interface carries no databaseId, so the id
// is read through the concrete-type fragments) — still no rollup.
const ghListChangesQuery = `query($owner:String!,$name:String!,$first:Int!,$after:String,$states:[PullRequestState!],$head:String){repository(owner:$owner,name:$name){pullRequests(states:$states,headRefName:$head,first:$first,after:$after,orderBy:{field:UPDATED_AT,direction:DESC}){pageInfo{hasNextPage endCursor} nodes{number state headRefOid headRefName baseRefName title body mergedAt mergeCommit{oid} updatedAt isCrossRepository headRepository{nameWithOwner} author{login __typename ...on User{databaseId} ...on Bot{databaseId}}}}}}`

// ghReviewQueueReviewsSel is the ONE selection ReviewQueueSnapshot adds to the open-changes
// read. It is held as its own constant so a test can prove the snapshot query is EXACTLY
// ghOpenChangesQuery plus this selection (one variable changed — the cost measurement in
// the stream's query-cost record rests on that), and it asks for exactly the Review fields
// ReviewsAtHead's REST read maps: the review's database id, its author (login + kind + database
// id — the REST `user` object), state, reviewed commit, body and submitted time. `first:100`
// is the REST page size ReviewsAtHead walks; `hasNextPage` is how a change with MORE reviews
// than that is reported incomplete instead of truncated.
const ghReviewQueueReviewsSel = `reviews(first:100){pageInfo{hasNextPage} nodes{databaseId author{login __typename ...on User{databaseId} ...on Bot{databaseId}} state commit{oid} body submittedAt}}`

// ghReviewQueueFilesSel is the change's own file list and the forge's count of it, the pair the
// REST reads GetPullRequest and ListChangedFiles gave the board one change at a time. The forge
// names no previous path here, so ghQueueFileList accepts no list with a rename or a copy in it.
const ghReviewQueueFilesSel = `changedFiles files(first:100){pageInfo{hasNextPage} nodes{path changeType}}`

// ghReviewQueueQuery is the ReviewQueueSnapshot document: ghOpenChangesQuery with
// ghReviewQueueReviewsSel and ghReviewQueueFilesSel inserted after baseRefName, plus the
// repository visibility scalar consumed by actions' policy-drift alarm
// (TestReviewQueueQueryIsOpenChangesPlusReviews pins exactly those additions). Each page
// answers its changes whole — change metadata, CI rollup contexts and every change's reviews on
// one node — so the head a change is classified at and the reviews reduced against it come from
// one consistent response. Its point cost is the open-changes read's plus two nested connections
// per change (see the stream's query-cost record).
const ghReviewQueueQuery = `query($owner:String!,$name:String!,$first:Int!,$after:String){repository(owner:$owner,name:$name){visibility pullRequests(states:OPEN,first:$first,after:$after,orderBy:{field:CREATED_AT,direction:DESC}){pageInfo{hasNextPage endCursor} nodes{number title body state isDraft createdAt lastEditedAt updatedAt author{login __typename} mergeStateStatus mergeable headRefOid headRefName baseRefName reviews(first:100){pageInfo{hasNextPage} nodes{databaseId author{login __typename ...on User{databaseId} ...on Bot{databaseId}} state commit{oid} body submittedAt}} changedFiles files(first:100){pageInfo{hasNextPage} nodes{path changeType}} labels(first:100){nodes{name}} commits(last:1){nodes{commit{oid committedDate statusCheckRollup{contexts(first:100){nodes{__typename ...on CheckRun{databaseId name status conclusion startedAt completedAt} ...on StatusContext{context state createdAt}}}}}}}}}}}`

// ghReviewQueueNodeSel is what the snapshot asks of one change, cut out of its document, so that
// ghQueuedChangesQuery asks exactly the same of the changes it is given.
var ghReviewQueueNodeSel = func() string {
	_, sel, _ := strings.Cut(ghReviewQueueQuery, " nodes{")
	return strings.TrimSuffix(sel, "}}}}")
}()

// forgeQueueReviewsCap is the per-change review bound of ghReviewQueueReviewsSel's first:.
const forgeQueueReviewsCap = 100

// ghOpenChangeNode is one pullRequests node of the open-changes read — shared by
// ListOpenChanges and ReviewQueueSnapshot so the two map a change through ONE code path and
// cannot disagree about any field. Reviews is present only in the snapshot's response; a nil
// Reviews (not requested, or absent from the response) is never read as "no reviews".
type ghOpenChangeNode struct {
	Number       int    `json:"number"`
	Title        string `json:"title"`
	Body         string `json:"body"`
	State        string `json:"state"`
	IsDraft      bool   `json:"isDraft"`
	CreatedAt    string `json:"createdAt"`
	LastEditedAt string `json:"lastEditedAt"`
	UpdatedAt    string `json:"updatedAt"`
	Author       *struct {
		Login    string `json:"login"`
		Typename string `json:"__typename"`
		// DatabaseID is selected only by ghOpenChangeRowsQuery; the board documents do not
		// request it, so their changes keep Account.ID 0 exactly as before.
		DatabaseID int64 `json:"databaseId"`
	} `json:"author"`
	MergeStateStatus string          `json:"mergeStateStatus"`
	Mergeable        string          `json:"mergeable"`
	HeadRefOid       string          `json:"headRefOid"`
	HeadRefName      string          `json:"headRefName"`
	BaseRefName      string          `json:"baseRefName"`
	Reviews          *ghQueueReviews `json:"reviews"`
	ChangedFiles     *int            `json:"changedFiles"`
	Files            *ghQueueFiles   `json:"files"`
	Labels           struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	} `json:"labels"`
	Commits struct {
		Nodes []struct {
			Commit struct {
				Oid               string `json:"oid"`
				CommittedDate     string `json:"committedDate"`
				StatusCheckRollup *struct {
					Contexts struct {
						Nodes []struct {
							Typename    string `json:"__typename"`
							DatabaseID  int64  `json:"databaseId"`
							Name        string `json:"name"`
							Status      string `json:"status"`
							Conclusion  string `json:"conclusion"`
							StartedAt   string `json:"startedAt"`
							CompletedAt string `json:"completedAt"`
							Context     string `json:"context"`
							State       string `json:"state"`
							CreatedAt   string `json:"createdAt"`
						} `json:"nodes"`
					} `json:"contexts"`
				} `json:"statusCheckRollup"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
}

// ghQueueReviews is the reviews connection of one snapshot node.
type ghQueueReviews struct {
	PageInfo gqlPageInfo `json:"pageInfo"`
	Nodes    []struct {
		DatabaseID int64     `json:"databaseId"`
		Author     *gqlActor `json:"author"`
		State      string    `json:"state"`
		Commit     *struct {
			Oid string `json:"oid"`
		} `json:"commit"`
		Body        string `json:"body"`
		SubmittedAt string `json:"submittedAt"`
	} `json:"nodes"`
}

// ghQueueFiles is the files connection of one snapshot node.
type ghQueueFiles struct {
	PageInfo gqlPageInfo `json:"pageInfo"`
	Nodes    []*struct {
		Path       string `json:"path"`
		ChangeType string `json:"changeType"`
	} `json:"nodes"`
}

// ghOpenChangesEnvelope is the response of the open-change documents.
type ghOpenChangesEnvelope struct {
	Data struct {
		Repository struct {
			Visibility   string `json:"visibility"`
			PullRequests struct {
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
				Nodes []ghOpenChangeNode `json:"nodes"`
			} `json:"pullRequests"`
			Index  *ghOpenIndex   `json:"index"`
			Branch *ghQueueBranch `json:"branch"`
		} `json:"repository"`
	} `json:"data"`
	Errors []ghOpenChangesError `json:"errors"`
}

type ghOpenChangesError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Path    []any  `json:"path"`
}

// about reports an error that only cost the answer one of these parts, each of which a reader can
// ask for by itself. The part is then absent, and the rest of the answer stands.
func (e ghOpenChangesError) about(parts ...string) bool {
	if rateLimitText.MatchString(e.Type) || rateLimitText.MatchString(e.Message) {
		return false
	}
	for _, p := range e.Path {
		if name, ok := p.(string); ok && slices.Contains(parts, name) {
			return true
		}
	}
	return false
}

// openChangesRead walks one open-change document (ghOpenChangesQuery or ghReviewQueueQuery)
// page by page through the shared pager (forgeread/adapters/pager), the pages after the first
// asked for together (openchangesplan.go), and returns its nodes, the walk with what the first
// page said of the repository, and whether the forge holds more open changes than OpenChangesCeiling.
//
// Each page is ONE POST; a change's head and its reviews still come from one node of one
// response, so no change can straddle a push. The population is the union of the pages, newest
// first, de-duplicated by number (a change opened during the walk can shift one change across
// a page boundary; one opened after the first page is read next cycle).
//
// A transient page failure — a 5xx, an HTTP 200 with an empty body, a body cut off mid-transfer
// or one that does not parse (ghReadClass) — is retried for the SAME cursor at half the page
// size, down to forgeOpenChangesMinPage and within forgeOpenChangesRetries for the whole walk.
// Authentication, permission, not-found and rate-limit answers and GraphQL-level errors are
// never retried. Any failure fails the whole read could-not-check, exactly as the single-page
// read always has: a partial page set is never mapped.
func (g *GitHubForge) openChangesRead(repo ForgeRepo, doc openChangeDoc) (*openWalk, []ghOpenChangeNode, bool, error) {
	w := g.newOpenWalk(repo, doc)
	res, err := pager.Walk(context.Background(), pager.Policy{
		PageSize: doc.size, MinPageSize: forgeOpenChangesMinPage,
		MaxItems: OpenChangesCeiling, MaxRetries: forgeOpenChangesRetries,
		Classify: ghReadClass,
	}, func(n ghOpenChangeNode) string { return strconv.Itoa(n.Number) }, w.fetch)
	if err != nil {
		w.stop(err)
	}
	w.inFlight.Wait()
	if err != nil {
		return nil, nil, false, ghPagedReadErr(doc.what, err)
	}
	items, truncated, err := w.complete(res.Items, res.Truncated)
	if err != nil {
		return nil, nil, false, err
	}
	switch w.visibility {
	case "public", "private", "internal":
	default:
		w.visibility = "" // missing or future enum: never manufacture a policy observation
	}
	return w, items, truncated, nil
}

// ghPagedReadErr renders a failed pager walk of a GraphQL read: an exhausted backoff, a stalled
// cursor or a spent request budget is could-not-check naming the walk; any other failure (a Stop
// the classifier passed through unchanged) is returned as-is.
func ghPagedReadErr(what string, err error) error {
	var ex *pager.ExhaustedError
	var st *pager.StalledError
	var bud *pager.BudgetError
	switch {
	case errors.As(err, &ex):
		return Unverifiable(fmt.Sprintf("%s read could not be completed: %d request(s), %d retried at a smaller page, last page size %d (%s)",
			what, ex.Stats.Requests, ex.Stats.Retries, ex.Size, ex.Reason), ex.Cause)
	case errors.As(err, &st), errors.As(err, &bud):
		return Unverifiable(what+" read could not be completed", err)
	}
	return err
}

// ghReadClass classifies a failed page of a paged GraphQL read (the open-change documents and
// ListChanges) for the pager. TRANSIENT is only what a
// smaller page of the same read can cure: a 500/502/503/504 that is not a rate-limit answer, and
// the doJSON refusals transientRead marks (an empty body, a body cut off mid-transfer, a body
// that does not parse). Everything else — 401/403/404, a rate limit, a GraphQL error, a transport
// failure — is a STOP: a retry would not clear it, and a rate limit must not be compounded.
func ghReadClass(err error) pager.Class {
	if IsForgeRateLimited(err) {
		return pager.Stop
	}
	var de *DeskError
	if errors.As(err, &de) && de.transientRead {
		return pager.Transient
	}
	var ae *ForgeAPIError
	if errors.As(err, &ae) {
		switch ae.Status {
		case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return pager.Transient
		}
	}
	return pager.Stop
}

// transientRead marks a doJSON refusal as a degraded ANSWER (empty, cut off, unparseable) rather
// than a refusal by the forge. The mark is out of band: Error() and the exit code are unchanged,
// and only a paged read's classifier (ghReadClass) reads it.
func transientRead(e *DeskError) *DeskError {
	e.transientRead = true
	return e
}

// ghOpenChange maps one open-change node to the seam's OpenChange.
func ghOpenChange(n ghOpenChangeNode) OpenChange {
	oc := OpenChange{
		Number: n.Number, Title: n.Title, Body: n.Body, State: n.State, Draft: n.IsDraft,
		CreatedAt: n.CreatedAt, LastEditedAt: n.LastEditedAt, UpdatedAt: n.UpdatedAt,
		MergeStateStatus: n.MergeStateStatus,
		Mergeable:        n.Mergeable,
		HeadSHA:          n.HeadRefOid, HeadRef: n.HeadRefName, BaseRef: n.BaseRefName,
	}
	if n.Author != nil {
		// A GraphQL Bot actor carries the BARE slug as login; re-suffix it to
		// "<slug>[bot]" so the trust set sees the same REST rendering it does elsewhere.
		// A null author (deleted account) stays "" — untrusted, fail closed.
		login := n.Author.Login
		if n.Author.Typename == "Bot" {
			login += "[bot]"
		}
		oc.Author = Account{Login: login, ID: n.Author.DatabaseID}
	}
	for _, l := range n.Labels.Nodes {
		oc.Labels = append(oc.Labels, l.Name)
	}
	if len(n.Commits.Nodes) > 0 {
		// The head commit's committer date (#3093), bound to the head by oid: commits(last:1)
		// is the head in every case GitHub serves, but a date that cannot be tied to
		// headRefOid is left empty — the consumer then reads it per change or fails closed.
		if c := n.Commits.Nodes[0].Commit; c.Oid != "" && c.Oid == n.HeadRefOid {
			oc.HeadCommittedAt = c.CommittedDate
		}
		if r := n.Commits.Nodes[0].Commit.StatusCheckRollup; r != nil {
			for _, c := range r.Contexts.Nodes {
				oc.Rollup = append(oc.Rollup, RollupNode{
					Typename: c.Typename, ID: checkRunID(c.DatabaseID),
					Name: c.Name, Status: c.Status, Conclusion: c.Conclusion,
					StartedAt: c.StartedAt, CompletedAt: c.CompletedAt,
					Context: c.Context, State: c.State, CreatedAt: c.CreatedAt,
				})
			}
		}
	}
	return oc
}

func (g *GitHubForge) ListOpenChanges(repo ForgeRepo) (*OpenChanges, error) {
	_, nodes, truncated, err := g.openChangesRead(repo, openChangesDoc)
	if err != nil {
		return nil, err
	}
	changes := make([]OpenChange, 0, len(nodes))
	for _, n := range nodes {
		changes = append(changes, ghOpenChange(n))
	}
	return &OpenChanges{
		Changes:        changes,
		Cap:            OpenChangesCeiling,
		TruncatedAtCap: truncated,
	}, nil
}

// openChangeRows reads ListOpenChanges' population through ghOpenChangeRowsQuery and maps each
// node through the same ghOpenChange. Author.ID is the GraphQL databaseId (REST `user.id`) and
// Author.Type is the actor's __typename (REST `user.type`: User, Bot, …), empty when the
// author is null. Labels, rollup and edit times are not requested and stay empty.
func (g *GitHubForge) openChangeRows(repo ForgeRepo) (*OpenChanges, error) {
	_, nodes, truncated, err := g.openChangesRead(repo, openRowsDoc)
	if err != nil {
		return nil, err
	}
	changes := make([]OpenChange, 0, len(nodes))
	for _, n := range nodes {
		oc := ghOpenChange(n)
		if n.Author != nil {
			oc.Author.Type = n.Author.Typename
		}
		changes = append(changes, oc)
	}
	return &OpenChanges{Changes: changes, Cap: OpenChangesCeiling, TruncatedAtCap: truncated}, nil
}

// ReviewQueueSnapshot is ListOpenChanges and every change's ReviewsAtHead in the same paged
// GraphQL read (ghReviewQueueQuery, one POST per page; see openChangesRead). Each change is
// mapped through the same ghOpenChange the list
// read uses; each review carries exactly what ReviewsAtHead's REST read reports, rendered
// the same way:
//
//   - ID / Author.ID are the GraphQL databaseId — the numeric id REST reports as `id` /
//     `user.id`. Author.Login re-suffixes a Bot to "<slug>[bot]", the REST `user.login`
//     rendering (a null author — a deleted account — stays "", as REST's null user does).
//   - CommitID is `commit.oid` (REST `commit_id`); a review whose commit the forge no longer
//     resolves reads "" on both.
//   - The connection is chronological, the order REST's reviews endpoint returns and the
//     ascending order ReviewsAtHead promises.
//
// Incompleteness is REPORTED, never truncated into a verdict: a change whose reviews
// overflow the first:100 bound (hasNextPage) — or whose response carries no reviews
// connection at all — comes back with ReviewsComplete=false and no reviews, and the caller
// reads that one change with ReviewsAtHead.
func (g *GitHubForge) ReviewQueueSnapshot(repo ForgeRepo) (*ReviewQueue, error) {
	w, nodes, truncated, err := g.openChangesRead(repo, reviewQueueDoc)
	if err != nil {
		return nil, err
	}
	changes := make([]QueuedChange, 0, len(nodes))
	for _, n := range nodes {
		changes = append(changes, ghQueuedChange(n))
	}
	return &ReviewQueue{
		Visibility:     w.visibility,
		Branch:         w.branch.commits(),
		Changes:        changes,
		Cap:            OpenChangesCeiling,
		TruncatedAtCap: truncated,
	}, nil
}

// ghQueuedChange maps one node of ghReviewQueueNodeSel to the seam's QueuedChange.
func ghQueuedChange(n ghOpenChangeNode) QueuedChange {
	qc := QueuedChange{OpenChange: ghOpenChange(n)}
	// A full contexts page could be truncated. Retain the prior wake baseline
	// rather than paying for per-PR pagination or treating a prefix as complete.
	if len(n.Commits.Nodes) == 1 {
		c := n.Commits.Nodes[0].Commit
		if c.Oid != "" && c.Oid == n.HeadRefOid {
			qc.MonitorChecksComplete = c.StatusCheckRollup != nil && c.StatusCheckRollup.Contexts.Nodes != nil && len(c.StatusCheckRollup.Contexts.Nodes) < 100
		}
	}
	if rv := n.Reviews; rv != nil && !rv.PageInfo.HasNextPage && len(rv.Nodes) <= forgeQueueReviewsCap {
		qc.ReviewsComplete = true
		for _, r := range rv.Nodes {
			review := Review{
				ID:          r.DatabaseID,
				State:       r.State,
				Body:        r.Body,
				SubmittedAt: r.SubmittedAt,
			}
			if r.Author != nil {
				review.Author = Account{Login: r.Author.renderedLogin(), ID: r.Author.DatabaseID}
			}
			if r.Commit != nil {
				review.CommitID = r.Commit.Oid
			}
			qc.Reviews = append(qc.Reviews, review)
		}
	}
	qc.Files, qc.FilesComplete = ghQueueFileList(n)
	return qc
}

// ghQueueFileList is the node's changed files, when the node proves that it carries all of them
// and ListChangedFiles would say no more about them than it does: at least one, as many as the
// forge counts, each once, and none renamed or copied. Anything else is not complete.
func ghQueueFileList(n ghOpenChangeNode) ([]ChangedFile, bool) {
	if n.HeadRefOid == "" || n.ChangedFiles == nil || *n.ChangedFiles < 1 || n.Files == nil ||
		n.Files.PageInfo.HasNextPage || len(n.Files.Nodes) != *n.ChangedFiles {
		return nil, false
	}
	seen := make(map[string]bool, len(n.Files.Nodes))
	files := make([]ChangedFile, 0, len(n.Files.Nodes))
	for _, f := range n.Files.Nodes {
		if f == nil || f.Path == "" || seen[f.Path] {
			return nil, false
		}
		seen[f.Path] = true
		status := ""
		switch f.ChangeType {
		case "ADDED":
			status = "added"
		case "MODIFIED":
			status = "modified"
		case "CHANGED":
			status = "changed"
		case "DELETED":
			status = "removed"
		default: // RENAMED and COPIED have a previous path that is not here
			return nil, false
		}
		files = append(files, ChangedFile{Filename: f.Path, Status: status, PatchAbsent: true})
	}
	return files, true
}

// ghChangeStates maps a ChangeStates to the GraphQL PullRequestState enum values, in a stable
// order so the query variable (and the golden corpus) is deterministic.
func ghChangeStates(states ChangeStates) []string {
	var out []string
	if states.Open {
		out = append(out, "OPEN")
	}
	if states.Merged {
		out = append(out, "MERGED")
	}
	if states.Closed {
		out = append(out, "CLOSED")
	}
	return out
}

// ghListChangeNode is one node of ghListChangesQuery's pullRequests connection.
type ghListChangeNode struct {
	Number      int    `json:"number"`
	State       string `json:"state"`
	HeadRefOid  string `json:"headRefOid"`
	HeadRefName string `json:"headRefName"`
	BaseRefName string `json:"baseRefName"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	MergedAt    string `json:"mergedAt"`
	UpdatedAt   string `json:"updatedAt"`
	MergeCommit *struct {
		Oid string `json:"oid"`
	} `json:"mergeCommit"`
	// Pointers so a null stays distinguishable from false / absent.
	IsCrossRepository *bool `json:"isCrossRepository"`
	HeadRepository    *struct {
		NameWithOwner string `json:"nameWithOwner"`
	} `json:"headRepository"`
	Author *gqlActor `json:"author"`
}

// ListChanges walks ghListChangesQuery through the shared pager, as openChangesRead walks the
// open-change documents: pages of forgeListChangesPage, a transient page failure (ghReadClass —
// a 5xx, an empty body, a body cut off mid-transfer, one that does not parse) retried for the
// SAME cursor at half the size, and every other failure final. Any failure fails the whole read
// could-not-check with NO changes: a partial page set is never handed back as a shorter list,
// which the represented-PR reconciliation would read as "no PR exists" (#6475).
func (g *GitHubForge) ListChanges(repo ForgeRepo, states ChangeStates) (*ChangeList, error) {
	return g.listChanges(repo, states, 0)
}

// listChanges is ListChanges with pages that are halved so often already, because the forge did not
// finish as many wider ones a moment ago.
func (g *GitHubForge) listChanges(repo ForgeRepo, states ChangeStates, halved int) (*ChangeList, error) {
	if !states.Any() {
		return nil, Unverifiable("ListChanges was asked for no states — the state set must be stated "+
			"(open/merged/closed), never defaulted to a whole-repo scan", nil)
	}
	wantStates := ghChangeStates(states)
	fetch := func(_ context.Context, req pager.Request) (pager.Page[ghListChangeNode], error) {
		vars := map[string]any{
			"owner": repo.Owner, "name": repo.Name,
			"first": req.Size, "states": wantStates, "after": nil, // nil: GraphQL null, the start
		}
		if req.Cursor != "" {
			vars["after"] = req.Cursor
		}
		if states.HeadRef != "" {
			vars["head"] = states.HeadRef
		}
		var resp struct {
			Data struct {
				Repository struct {
					PullRequests struct {
						PageInfo struct {
							HasNextPage bool   `json:"hasNextPage"`
							EndCursor   string `json:"endCursor"`
						} `json:"pageInfo"`
						Nodes []ghListChangeNode `json:"nodes"`
					} `json:"pullRequests"`
				} `json:"repository"`
			} `json:"data"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		in := map[string]any{"query": ghListChangesQuery, "variables": vars}
		if err := g.doJSON(http.MethodPost, "/graphql", in, &resp); err != nil {
			return pager.Page[ghListChangeNode]{}, err
		}
		if len(resp.Errors) > 0 {
			msgs := make([]string, 0, len(resp.Errors))
			for _, e := range resp.Errors {
				msgs = append(msgs, e.Message)
			}
			return pager.Page[ghListChangeNode]{}, Unverifiable("list-changes GraphQL error: "+strings.Join(msgs, "; "), nil)
		}
		conn := resp.Data.Repository.PullRequests
		return pager.Page[ghListChangeNode]{Items: conn.Nodes, More: conn.PageInfo.HasNextPage, Next: conn.PageInfo.EndCursor}, nil
	}
	policy := pager.Policy{
		PageSize: forgeListChangesPage, MinPageSize: forgeListChangesMinPage,
		MaxItems: forgeListChangesWindow, MaxRetries: forgeListChangesRetries,
		Classify: ghReadClass,
	}
	if states.LargePages && states.HeadRef == "" {
		policy.PageSize *= 2
	}
	pageCap := forgeListChangesWindow / policy.PageSize
	if states.HeadRef != "" {
		// One branch's changes are read whole: no item window, only the runaway bound.
		policy.MaxItems, policy.MaxRequests = 0, forgeBranchChangesRequests
		pageCap = forgeBranchChangesRequests
	}
	policy.PageSize = max(policy.PageSize>>halved, policy.MinPageSize)
	res, err := pager.Walk(context.Background(), policy,
		func(n ghListChangeNode) string { return strconv.Itoa(n.Number) }, fetch)
	if err != nil {
		var stalled *pager.ExhaustedError
		if errors.As(err, &stalled) { // the wider pages count too
			stalled.Stats.Requests, stalled.Stats.Retries = stalled.Stats.Requests+halved, stalled.Stats.Retries+halved
		}
		return nil, ghPagedReadErr("list-changes", err)
	}
	out := &ChangeList{PageCap: pageCap, Incomplete: res.Truncated}
	for _, n := range res.Items {
		out.Changes = append(out.Changes, ghChangeRef(n))
	}
	return out, nil
}

// ghChangeRef maps one node of a change list to the seam's ChangeRef.
func ghChangeRef(n ghListChangeNode) ChangeRef {
	ref := ChangeRef{
		Number: n.Number, State: strings.ToUpper(n.State), HeadSHA: n.HeadRefOid,
		HeadRef: n.HeadRefName, Title: n.Title, Body: n.Body, MergedAt: n.MergedAt,
		UpdatedAt: n.UpdatedAt, Author: gqlActorAccount(n.Author), BaseRef: n.BaseRefName,
	}
	// A null isCrossRepository leaves CrossRepo EMPTY (could-not-check), never
	// CrossRepoSame; a null headRepository (a deleted fork) leaves HeadRepo EMPTY,
	// never the base repository (forge-neutral brief 33 Task 2.4).
	if n.IsCrossRepository != nil {
		if *n.IsCrossRepository {
			ref.CrossRepo = CrossRepoFork
		} else {
			ref.CrossRepo = CrossRepoSame
		}
	}
	if n.HeadRepository != nil {
		ref.HeadRepo = n.HeadRepository.NameWithOwner
	}
	if n.MergeCommit != nil && ref.State == "MERGED" {
		ref.MergeCommitSHA = n.MergeCommit.Oid
	}
	return ref
}

// ListOpenIssues walks a repo's OPEN issues to exhaustion (per_page=100), PRs dropped.
//
// End-of-walk (#1032): the walk continues while EITHER the page came back full OR the
// forge's own `Link: rel="next"` says there is more, and stops only when both say there is
// not. Inferring the end from a short page alone let a page that came back short under
// load (a slow, rate-limited or hiccuping upstream) end the walk early with a nil error —
// and cmd/issueboard reads an issue's absence from this listing as evidence about it.
func (g *GitHubForge) ListOpenIssues(repo ForgeRepo) ([]IssueSummary, error) {
	// The walk, its ceiling, the PR filter and the reduction live in the shared adapter
	// (forgeread/adapters/github); this backend supplies the already-admitted, scope-checked Access.
	issues, err := ghissues.New(g.sharedAccess(), sharedIssueSkip).OpenIssues(context.Background(), repo.Slug())
	return sharedIssuesToSummaries(issues, err)
}

// sharedAccess is this backend's Access for the shared read adapters: one GET beneath the
// repository's own route, through the REST client that already carries the resolved credential.
func (g *GitHubForge) sharedAccess() adapters.Access {
	return scopedAccess{only: g.onlyRepo, next: func(_ context.Context, repo ForgeRepo, rel string, q url.Values) (adapters.Page, error) {
		var raw json.RawMessage
		path := fmt.Sprintf("/repos/%s/%s/%s?%s", repo.Owner, repo.Name, rel, q.Encode())
		hdr, err := g.doJSONHeader(http.MethodGet, path, nil, &raw)
		if err != nil {
			return adapters.Page{}, err
		}
		return adapters.Page{Body: raw, More: goesOn(hdr, entries(raw), cmp.Or(queryInt(q, "per_page"), math.MaxInt))}, nil
	}}
}

func (g *GitHubForge) PRTrustEvents(repo ForgeRepo, number int) (*TrustPayload, error) {
	return g.trustEvents(repo, number, PRTrustQuery, true)
}

func (g *GitHubForge) IssueTrustEvents(repo ForgeRepo, number int) (*TrustPayload, error) {
	return g.trustEvents(repo, number, IssueTrustQuery, false)
}

const (
	// forgeMaxEventPages bounds the escalation-clock comment walk: 20 pages of first:100 =
	// 2000 comments. A thread still advertising a next page past it is reported INCOMPLETE
	// (TrustPayload.Complete=false), which the caller treats as one issue's conservative
	// could-not-check (escalate) — never as a whole-board failure and never as "no escalation
	// owed". The bound keeps the read finite regardless of thread length.
	forgeMaxEventPages = 20
)

// ghIssueEventsRespWire decodes ONE page of IssueEventsQuery. A null `issue` (wrong number,
// or no access) is distinguished from an issue with no comments — the pointer is nil in the
// first case, which the caller maps to could-not-check rather than "no events".
type ghIssueCommentNode struct {
	CreatedAt string    `json:"createdAt"`
	Author    *gqlActor `json:"author"`
}

type ghIssueEventsRespWire struct {
	Data struct {
		Repository struct {
			Issue *struct {
				Comments struct {
					PageInfo struct {
						HasNextPage bool   `json:"hasNextPage"`
						EndCursor   string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes []ghIssueCommentNode `json:"nodes"`
				} `json:"comments"`
			} `json:"issue"`
		} `json:"repository"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// IssueContentEvents walks an issue's comment thread to exhaustion under forgeMaxEventPages,
// mapping each comment to a ContentEvent (author rendered as the trust set expects — a Bot
// re-suffixed "<slug>[bot]" — plus its creation time) for the escalation clock. It is the
// paginated counterpart of the single-page trustEvents read: see the interface doc on
// IssueContentEvents for why the escalation clock must not share the trust gate's fail-closed
// single-page bound. Complete=false means the hard cap was hit (or the forge advertised a next
// page with no cursor); the caller then treats that issue conservatively without failing the
// board.
func (g *GitHubForge) IssueContentEvents(repo ForgeRepo, number int) (*TrustPayload, error) {
	var events []ContentEvent
	after := ""
	for page := 1; page <= forgeMaxEventPages; page++ {
		vars := map[string]any{"owner": repo.Owner, "name": repo.Name, "number": number}
		if after != "" {
			vars["after"] = after
		}
		in := map[string]any{"query": IssueEventsQuery, "variables": vars}
		var out ghIssueEventsRespWire
		if err := g.doJSON(http.MethodPost, "/graphql", in, &out); err != nil {
			return nil, err
		}
		if len(out.Errors) > 0 {
			msgs := make([]string, 0, len(out.Errors))
			for _, e := range out.Errors {
				msgs = append(msgs, e.Message)
			}
			return nil, Unverifiable("issue-events GraphQL error: "+strings.Join(msgs, "; "), nil)
		}
		iss := out.Data.Repository.Issue
		if iss == nil {
			return nil, Unverifiable(fmt.Sprintf(
				"could-not-check: %s carries no issue at number %d, so its comment thread could not be read",
				repo.Slug(), number), nil)
		}
		var err error
		events, err = appendIssueEvents(events, iss.Comments.Nodes, repo, number)
		if err != nil {
			return nil, err
		}
		if !iss.Comments.PageInfo.HasNextPage {
			return &TrustPayload{Events: events, Complete: true}, nil
		}
		after = iss.Comments.PageInfo.EndCursor
		if after == "" {
			// A next page is advertised but no cursor was returned: the walk cannot advance,
			// so report INCOMPLETE rather than loop the same page. The caller degrades that
			// one issue conservatively.
			break
		}
	}
	return &TrustPayload{Events: events, Complete: false}, nil
}

func appendIssueEvents(events []ContentEvent, nodes []ghIssueCommentNode, repo ForgeRepo, number int) ([]ContentEvent, error) {
	for _, n := range nodes {
		if n.CreatedAt == "" {
			continue
		}
		ct, err := parseTrustTime(n.CreatedAt)
		if err != nil {
			return nil, Unverifiable(fmt.Sprintf("cannot read issue-event createdAt for %s#%d", repo.Slug(), number), err)
		}
		var id int64
		if n.Author != nil {
			id = n.Author.DatabaseID
		}
		events = append(events, ContentEvent{Author: n.Author.renderedLogin(), AuthorID: id, CreatedAt: ct})
	}
	return events, nil
}

// trustEvents runs one trust-gate GraphQL query through the backend's own authenticated
// transport and parses the response through the SAME reader (trustFromEnvelope) the CLI
// surfaces use, so the seam and the CLI cannot draw different blessings from one payload.
func (g *GitHubForge) trustEvents(repo ForgeRepo, number int, gql string, pr bool) (*TrustPayload, error) {
	in := map[string]any{
		"query": gql,
		"variables": map[string]any{
			"owner": repo.Owner, "name": repo.Name, "number": number,
		},
	}
	var env gqlEnvelope
	if err := g.doJSON(http.MethodPost, "/graphql", in, &env); err != nil {
		return nil, err
	}
	tp, err := trustFromEnvelope(env, pr)
	if err != nil {
		return nil, Unverifiable(fmt.Sprintf("cannot read trust events for %s#%d", repo.Slug(), number), err)
	}
	return &tp, nil
}

func (g *GitHubForge) reviewPage(repo ForgeRepo, number, page int) ([]Review, http.Header, error) {
	var chunk []ghReviewWire
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d/reviews?per_page=%d&page=%d", repo.Owner, repo.Name, number, forgeReviewPerPage, page)
	h, err := g.doJSONHeader(http.MethodGet, path, nil, &chunk)
	if err != nil {
		return nil, nil, err
	}
	rows := make([]Review, 0, len(chunk))
	for _, r := range chunk {
		rows = append(rows, Review{URL: r.HTMLURL, ID: r.ID, Author: Account{Login: r.User.Login, ID: r.User.ID},
			State: r.State, CommitID: r.CommitID, Body: r.Body, SubmittedAt: r.SubmittedAt})
	}
	return rows, h, nil
}

func (g *GitHubForge) ReviewsAtHead(repo ForgeRepo, number int) ([]Review, error) {
	var all []Review
	for page := 1; ; page++ {
		rows, hdr, err := g.reviewPage(repo, number, page)
		if err != nil {
			return nil, err
		}
		all = append(all, rows...)
		if !goesOn(hdr, len(rows), forgeReviewPerPage) {
			return all, nil
		}
	}
}

// inspectionReviewWindow uses the first page to locate GitHub's newest page. It
// never follows a URL from a header: only its page number enters the original route.
func (g *GitHubForge) inspectionReviewWindow(repo ForgeRepo, number int) ([]Review, string, error) {
	first, h, err := g.reviewPage(repo, number, 1)
	if err != nil {
		return nil, "", err
	}
	if !goesOn(h, len(first), forgeReviewPerPage) {
		return first, "", nil
	}
	last := lastReviewPage(h)
	if last < 2 {
		return first, "oldest review page retained; newest coverage cannot be established from pagination", nil
	}
	rows, lastHeader, err := g.reviewPage(repo, number, last)
	if err != nil {
		return first, "oldest review page retained; newest page unavailable: " + err.Error(), nil
	}
	if len(rows) == 0 || hasNextLink(lastHeader) {
		return rows, "requested last review page; history changed during collection and newest coverage is unknown", nil
	}
	if last == 2 {
		return append(first, rows...), "", nil
	}
	return rows, "newest review page retained; earlier submissions omitted", nil
}

func lastReviewPage(h http.Header) int {
	for _, value := range h.Values("Link") {
		for _, link := range strings.Split(value, ",") {
			target, rel, ok := strings.Cut(strings.TrimSpace(link), ";")
			if !ok || strings.TrimSpace(rel) != `rel="last"` || !strings.HasPrefix(target, "<") || !strings.HasSuffix(target, ">") {
				continue
			}
			u, err := url.Parse(target[1 : len(target)-1])
			if err == nil {
				if page, err := strconv.Atoi(u.Query().Get("page")); err == nil && page >= 2 {
					return page
				}
			}
		}
	}
	return 0
}

func (g *GitHubForge) ListChangedFiles(repo ForgeRepo, number int) ([]ChangedFile, error) {
	var all []ChangedFile
	for page := 1; page <= forgeMaxFilePages; page++ {
		var chunk []ghFileWire
		path := fmt.Sprintf("/repos/%s/%s/pulls/%d/files?per_page=%d&page=%d",
			repo.Owner, repo.Name, number, forgeFilePerPage, page)
		hdr, err := g.doJSONHeader(http.MethodGet, path, nil, &chunk)
		if err != nil {
			return nil, err
		}
		for _, f := range chunk {
			cf := ChangedFile{
				Filename:         f.Filename,
				PreviousFilename: f.PreviousFilename,
				Status:           f.Status,
			}
			// No `patch` key (binary or oversized) is STATED, never an empty change.
			if f.Patch == nil {
				cf.PatchAbsent = true
			} else {
				cf.Patch = *f.Patch
			}
			all = append(all, cf)
		}
		if !goesOn(hdr, len(chunk), forgeFilePerPage) {
			return all, nil
		}
	}
	return nil, cut(false)
}

func (g *GitHubForge) ChecksAtHead(repo ForgeRepo, sha string) (*ChecksAtHead, error) {
	out := &ChecksAtHead{}
	// The two rollups fill different fields of out, so they can be read together.
	statuses := sync.OnceValue(func() error { return g.statusRollup(repo, sha, out) })
	runs := sync.OnceValue(func() error { return g.checkRunRollup(repo, sha, out) })
	g.startTogether(func() { _ = statuses() }, func() { _ = runs() })
	if err := statuses(); err != nil {
		return nil, err
	}
	if err := runs(); err != nil {
		return nil, err
	}
	return out, nil
}

// statusRollup reads the legacy combined-status rollup into out.
func (g *GitHubForge) statusRollup(repo ForgeRepo, sha string, out *ChecksAtHead) error {
	for page := 1; page <= forgeMaxCIPages; page++ {
		var cs ghCombinedStatusWire
		path := fmt.Sprintf("/repos/%s/%s/commits/%s/status?per_page=%d&page=%d",
			repo.Owner, repo.Name, sha, forgeCIPerPage, page)
		hdr, err := g.doJSONHeader(http.MethodGet, path, nil, &cs)
		if err != nil {
			return err
		}
		if page == 1 {
			out.CombinedState = cs.State
			out.StatusTotalCount = cs.TotalCount
		}
		for _, s := range cs.Statuses {
			out.Statuses = append(out.Statuses, StatusContext{
				State: s.State, Context: s.Context, CreatedAt: s.CreatedAt, URL: s.TargetURL,
			})
		}
		if !goesOn(hdr, len(cs.Statuses), forgeCIPerPage) {
			break
		}
	}
	return nil
}

// checkRunRollup reads the check-runs rollup into out.
func (g *GitHubForge) checkRunRollup(repo ForgeRepo, sha string, out *ChecksAtHead) error {
	for page := 1; page <= forgeMaxCIPages; page++ {
		var cr ghCheckRunsWire
		path := fmt.Sprintf("/repos/%s/%s/commits/%s/check-runs?per_page=%d&page=%d",
			repo.Owner, repo.Name, sha, forgeCIPerPage, page)
		hdr, err := g.doJSONHeader(http.MethodGet, path, nil, &cr)
		if err != nil {
			return err
		}
		if page == 1 {
			out.CheckRunsTotalCount = cr.TotalCount
		}
		for _, c := range cr.CheckRuns {
			details := c.DetailsURL
			if details == "" {
				details = c.HTMLURL
			}
			var runID, jobID string
			if c.App.Slug == "github-actions" {
				runID, jobID = g.actionsJobIDs(repo, details)
				if jobID == "" {
					alternateRun, alternateJob := g.actionsJobIDs(repo, c.HTMLURL)
					if runID == "" || runID == alternateRun && alternateJob != "" {
						runID, jobID = alternateRun, alternateJob
					}
				}
			}
			out.CheckRuns = append(out.CheckRuns, CheckRun{
				ID: checkRunID(c.ID), URL: details, RunID: runID, JobID: jobID,
				Name: c.Name, Status: c.Status, Conclusion: c.Conclusion,
				StartedAt: c.StartedAt, CompletedAt: c.CompletedAt,
				AppSlug: c.App.Slug,
			})
		}
		if !goesOn(hdr, len(cr.CheckRuns), forgeCIPerPage) {
			break
		}
	}
	return nil
}

// Only an Actions-owned check and its repository-qualified job path identify the
// parent workflow run. A third-party check-run ID is never a workflow run ID.
func (g *GitHubForge) actionsJobIDs(repo ForgeRepo, raw string) (run, job string) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawPath != "" {
		return "", ""
	}
	api, err := url.Parse(g.baseURL())
	if err != nil {
		return "", ""
	}
	webHost := api.Host
	if strings.EqualFold(webHost, "api.github.com") {
		webHost = "github.com"
	}
	if !strings.EqualFold(u.Host, webHost) {
		return "", ""
	}
	path, ok := strings.CutPrefix(strings.ToLower(u.Path), "/"+strings.ToLower(repo.Slug())+"/actions/runs/")
	if !ok {
		return "", ""
	}
	run, job, hasJob := strings.Cut(path, "/job/")
	ids := []string{run}
	if hasJob {
		ids = append(ids, job)
	}
	for _, id := range ids {
		n, err := strconv.ParseUint(id, 10, 63)
		if err != nil || n == 0 || strconv.FormatUint(n, 10) != id {
			return "", ""
		}
	}
	return run, job
}

// CheckSuitesAtHead reads GET /repos/{o}/{r}/commits/{sha}/check-suites, paginated under the
// same bound as the rollups. A walk that stops short of the asserted total is returned as-is
// (len < TotalCount) so the caller fails closed, exactly as ChecksAtHead does. The read is
// under `checks: read`.
func (g *GitHubForge) CheckSuitesAtHead(repo ForgeRepo, sha string) (*CheckSuitesAtHead, error) {
	out := &CheckSuitesAtHead{}
	for page := 1; page <= forgeMaxCIPages; page++ {
		var w ghCheckSuitesWire
		path := fmt.Sprintf("/repos/%s/%s/commits/%s/check-suites?per_page=%d&page=%d",
			repo.Owner, repo.Name, sha, forgeCIPerPage, page)
		hdr, err := g.doJSONHeader(http.MethodGet, path, nil, &w)
		if err != nil {
			return nil, err
		}
		if page == 1 {
			out.TotalCount = w.TotalCount
		}
		for _, cs := range w.CheckSuites {
			out.Suites = append(out.Suites, CheckSuite{
				ID: checkRunID(cs.ID), App: cs.App.Slug, Status: cs.Status, Conclusion: cs.Conclusion,
				RunCount: cs.LatestCheckRunsCount, CreatedAt: cs.CreatedAt,
			})
		}
		if !goesOn(hdr, len(w.CheckSuites), forgeCIPerPage) {
			break
		}
	}
	return out, nil
}

// MergeRequirements is ReadMergeRequirements over this backend (#6508). Every requirement it
// reads (mergeable, reviewDecision, the rollup with isRequired, and the base branch's
// protection and rules) says the same thing to every reader, unlike mergeStateStatus.
func (g *GitHubForge) MergeRequirements(repo ForgeRepo, number int) (*MergeRequirements, error) {
	return ReadMergeRequirements(func(body, out any) error { return g.doJSON(http.MethodPost, "/graphql", body, out) },
		repo.Owner, repo.Name, number)
}

// RequiredStatusChecks reads the branch's required status-check contexts. GitHub can require a
// check from TWO places, and no single endpoint shows both:
//
//   - CLASSIC branch protection, read here from the legacy
//     `GET /repos/{o}/{r}/branches/{branch}/protection/required_status_checks` endpoint, which
//     does not show rulesets; and
//   - RULESETS, read from `GET /repos/{o}/{r}/rules/branches/{branch}` (rulesetRequiredContexts),
//     which does not show classic protection.
//
// The required set is therefore always the UNION of the two halves, and a half that could not be
// read makes the whole set could-not-check, never a partial set that looks complete (#6198: the
// legacy endpoint answered 404 on a branch whose rulesets required `leak-sweep`, `build-test` and
// `changelog`, the 404 was read as "nothing required", and checks-green passed a head carrying
// only the leak-sweep status).
//
// A legacy 404 is the CLASSIC half's answer, not an error. GitHub returns 404 both for a branch
// with no classic protection AND for a classically protected branch that requires no status
// checks; either way classic protection adds nothing. It is not the whole answer: the rulesets
// are still read, and they are the required set.
//
// A 403 is NOT the answer, but it is not a dead end either. The legacy protection endpoint
// needs the `administration` scope, which the reviewer/worker App tokens do not carry, so it
// answers 403 on every repo for those identities. Reading a 403 as "nothing required" would
// be fail-open; returning it as-is would leave the flip permanently could-not-check on every
// App token. Instead the read re-resolves through admin-free endpoints (see
// requiredChecksAdminFree), which — being a flip gate — still fail CLOSED: only a positively
// unprotected branch yields empty/green; a protected branch whose required set cannot be
// determined admin-free stays could-not-check.
//
// Every OTHER non-2xx (401, 5xx, a parse failure) is could-not-check and is returned as-is, so
// the caller fails closed — an absent rollup is never read as green off a required-set the
// tool could not actually read.
func (g *GitHubForge) RequiredStatusChecks(repo ForgeRepo, branch string) ([]string, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return nil, Unverifiable("cannot read the required status checks without a branch name — "+
			"which branch's protection applies is undetermined, and undetermined is could-not-check", nil)
	}
	reads := g.requiredReads(repo, branch)
	w, err := reads.classic()
	if err != nil {
		if IsForgeNotFound(err) {
			// Classic protection requires no status checks (or there is none). That settles
			// the classic half only; the rulesets are the required set.
			return withRulesetContexts(repo, branch, reads, nil,
				"classic branch protection requires no status checks (the legacy endpoint answered 404)")
		}
		if IsForgeForbidden(err) {
			// The token lacks `administration` for the legacy endpoint. Re-resolve the same
			// required set through the admin-free endpoints rather than fail the whole flip.
			return requiredChecksAdminFree(repo, branch, reads, err)
		}
		return nil, err
	}
	classic := dedupContexts(w.Contexts, contextsOf(w.Checks))
	return withRulesetContexts(repo, branch, reads, classic,
		fmt.Sprintf("classic branch protection requires %d context(s)", len(classic)))
}

// requiredReads is the reads a branch's required set is worked out from, each made at most once.
type requiredReads struct {
	classic  func() (ghRequiredStatusChecksWire, error)
	branch   func() (ghBranchProtectedWire, error)
	rulesets func() ([]string, error)
}

// requiredReads returns the reads for one branch. In turn, the branch read is made only after the
// legacy endpoint answers 403. Together, it is made with the other two: an App token always gets
// that 403, so waiting for it would only add a round trip. Its answer is still used only then.
func (g *GitHubForge) requiredReads(repo ForgeRepo, branch string) requiredReads {
	at := fmt.Sprintf("/repos/%s/%s/branches/%s", repo.Owner, repo.Name, url.PathEscape(branch))
	r := requiredReads{
		classic: sync.OnceValues(func() (w ghRequiredStatusChecksWire, err error) {
			err = g.doJSON(http.MethodGet, at+"/protection/required_status_checks", nil, &w)
			return w, err
		}),
		branch: sync.OnceValues(func() (bp ghBranchProtectedWire, err error) {
			err = g.doJSON(http.MethodGet, at, nil, &bp)
			return bp, err
		}),
		rulesets: sync.OnceValues(func() ([]string, error) { return g.rulesetRequiredContexts(repo, branch) }),
	}
	g.startTogether(func() { _, _ = r.classic() }, func() { _, _ = r.branch() }, func() { _, _ = r.rulesets() })
	return r
}

// withRulesetContexts completes a required set whose CLASSIC half is already known (classic,
// described by classicDesc for the refusal) with the RULESET half. A failed rules read is
// could-not-check: the classic half alone is a lower bound, and a check a ruleset requires
// would pass unseen.
func withRulesetContexts(repo ForgeRepo, branch string, reads requiredReads, classic []string, classicDesc string) ([]string, error) {
	rulesets, err := reads.rulesets()
	if err != nil {
		return nil, Unverifiable(fmt.Sprintf(
			"cannot establish the complete required status-check set for %s@%s: %s, but the rulesets "+
				"that may require more could not be read (%v). The classic half alone is could-not-check, "+
				"never complete: a check a ruleset requires that never reported would pass unseen.",
			repo.Slug(), branch, classicDesc, err), nil)
	}
	return dedupContexts(classic, rulesets), nil
}

// rulesetRequiredContexts reads `GET /repos/{o}/{r}/rules/branches/{b}`, the rules every active
// ruleset applies to the branch (readable without `administration`), and returns the union of
// every `required_status_checks` rule's contexts. It cannot see classic branch protection. An
// error is returned as-is for the caller to fail closed on.
//
// The listing is paginated (30 rules per page by default), so the read walks it to exhaustion
// at per_page=100. The walk goes on while EITHER the page came back full OR the forge's
// `Link: rel="next"` advertises more, as ListOpenIssues does (#1032). A required_status_checks
// rule can sit on any page, and a first page alone is a partial set that looks complete, so a
// failed page read, or a listing that outruns forgeMaxRulePages, is an error, never the
// contexts gathered so far.
func (g *GitHubForge) rulesetRequiredContexts(repo ForgeRepo, branch string) ([]string, error) {
	var ctxs []string
	for page := 1; ; page++ {
		if page > forgeMaxRulePages {
			return nil, Unverifiable(fmt.Sprintf(
				"the branch rules for %s@%s still advertise a next page after %d pages of %d; the rules "+
					"read so far are a partial list, not the whole one", repo.Slug(), branch,
				forgeMaxRulePages, forgeCIPerPage), nil)
		}
		var rules []ghBranchRuleWire
		rpath := fmt.Sprintf("/repos/%s/%s/rules/branches/%s?per_page=%d&page=%d",
			repo.Owner, repo.Name, url.PathEscape(branch), forgeCIPerPage, page)
		hdr, err := g.doJSONHeader(http.MethodGet, rpath, nil, &rules)
		if err != nil {
			return nil, err
		}
		for _, rule := range rules {
			for _, c := range rule.Parameters.RequiredStatusChecks {
				ctxs = append(ctxs, c.Context)
			}
		}
		if !goesOn(hdr, len(rules), forgeCIPerPage) {
			break
		}
	}
	return dedupContexts(ctxs), nil
}

// forgeMaxRulePages bounds the branch-rules walk: 25 pages of 100 rules. A listing still
// advertising a next page past it is could-not-check, never the rules read so far.
const forgeMaxRulePages = 25

// requiredChecksAdminFree re-resolves the branch's required status-check contexts WITHOUT the
// `administration` scope the legacy protection endpoint demands, for tokens that get a 403
// there (every reviewer/worker App). It uses two endpoints a plain repo token can read:
//
//  1. GET /repos/{o}/{r}/branches/{b} → `.protected`. If the branch is NOT protected,
//     classic protection requires nothing, and the required set is the rulesets' alone (step 2
//     still runs): empty (⇒ green) only when no ruleset requires a check either. This is the
//     ONLY admin-free path to an empty/green answer.
//  2. GET /repos/{o}/{r}/rules/branches/{b} → the branch's RULESET rules (NOT classic branch
//     protection — the rules API surfaces rulesets only). The union of every
//     `required_status_checks` rule's contexts is the required set from rulesets.
//
// This is a flip GATE, so it fails CLOSED: the only outputs are an empty set (positively
// unprotected, and no ruleset requires a check), a NON-empty set (the union of the halves the
// reads could see), or could-not-check. In
// particular a branch that is `protected: true` but whose rules endpoint returns NO
// required_status_checks contexts is could-not-check, NOT empty: the tell of CLASSIC branch
// protection, which protects the branch (and may require checks) but is invisible to the
// rules API — reading it as empty would let deskflip flip an un-green PR off an absent rollup
// (the pre-fix behaviour failed closed here, and this must too). Every unreadable-or-unknown
// path returns Unverifiable; legacyErr is threaded into the both-failed refusal for context.
func requiredChecksAdminFree(repo ForgeRepo, branch string, reads requiredReads, legacyErr error) ([]string, error) {
	bp, brErr := reads.branch()
	if brErr == nil && !bp.Protected {
		// The branch is not protected: classic protection requires nothing. That settles the
		// classic half only, as a legacy 404 does; the rulesets are still read and are the
		// required set (empty when none applies). A failed rules read is could-not-check.
		return withRulesetContexts(repo, branch, reads, nil,
			"the branch read says the branch is not protected (classic protection requires nothing)")
	}
	// The branch is protected, or its protection flag could not be read. Read the ruleset rules
	// for any required contexts they name.
	ctxs, rErr := reads.rulesets()
	if rErr != nil {
		if brErr != nil {
			// BOTH admin-free fallbacks failed: the required set could not be read at all.
			// Fail closed — an absent rollup must never be read as green off a set this tool
			// could not determine.
			return nil, Unverifiable(fmt.Sprintf(
				"cannot read the required status checks for %s@%s: the legacy protection endpoint is "+
					"forbidden (%v) and both admin-free fallbacks failed (branch read: %v; rules read: %v)",
				repo.Slug(), branch, legacyErr, brErr, rErr), nil)
		}
		// The branch IS protected (step 1 succeeded) but its rules could not be read, so the
		// required set is unknown. Fail closed rather than assume none required.
		return nil, Unverifiable(fmt.Sprintf(
			"cannot read the required status checks for %s@%s: %s is protected but its effective rules "+
				"could not be read (%v)", repo.Slug(), branch, branch, rErr), nil)
	}
	// The rules API shows RULESETS only. Classic branch protection can require further
	// contexts that no ruleset names, so a ruleset-derived set is only a LOWER bound unless the
	// branch read positively shows the classic half: its required-checks summary, or protection
	// explicitly off. This is the same union RequiredStatusChecks takes on the legacy 404 and
	// 200 paths, with the classic half taken from the branch read instead.
	classic, classicSeen := classicRequiredContexts(bp, brErr)
	if set := dedupContexts(ctxs, classic); len(set) > 0 {
		if !classicSeen {
			return nil, Unverifiable(fmt.Sprintf(
				"cannot establish the complete required status-check set for %s@%s: the rulesets name %d "+
					"required context(s) (%s), but whether classic branch protection requires more could not "+
					"be read — the branch read carried no classic-protection summary, and the legacy "+
					"endpoint that would show it is forbidden to this identity (needs the `administration: "+
					"read` repository permission). A partial set is could-not-check, never complete: a required "+
					"check that never reported would pass unseen.",
				repo.Slug(), branch, len(ctxs), strings.Join(ctxs, ", ")), nil)
		}
		return set, nil
	}
	// Protected (or protection-flag unreadable) AND the rules API named no required contexts.
	// This does NOT prove nothing is required: the rules API shows only rulesets, so a branch
	// under CLASSIC protection reads exactly this way while still gating the merge. Fail closed
	// — could-not-check, never an empty/green set off an admin-free read that cannot see
	// classic protection.
	//
	// The message names the exact permission gap rather than leaving it generic. Every read
	// that lands here does so because the legacy endpoint 403'd (no other path reaches this
	// return), which for a GitHub App token means exactly one thing: the token lacks the
	// `administration` repository permission (read is sufficient) the legacy endpoint requires.
	// That is a ONE-TIME permission decision, not a per-PR judgment call — a caller that reads
	// this as an ordinary could-not-check and re-asks a human on every flip attempt is treating
	// a fixed fact as if it might resolve itself. Naming the permission here is what lets an
	// operator or desk recognise "grant this once" instead of "decide this again."
	//
	// When the branch read DID show the classic half (a present, empty required-checks summary,
	// or protection explicitly off), invisible classic protection is not the cause, and the
	// refusal says what was seen instead. It still fails closed: a protected branch with no
	// requirement this identity can see is not proven to require nothing, and the legacy
	// endpoint (the same permission) is what would answer for classic protection directly.
	if _, seen := classicRequiredContexts(bp, brErr); seen {
		return nil, Unverifiable(fmt.Sprintf(
			"cannot read the required status checks for %s@%s: %s is protected, its classic-protection "+
				"summary names no required status checks, and the rulesets name none, so nothing this "+
				"identity can read names a requirement. A protected branch with no visible requirement is "+
				"not proven to require nothing (could-not-check, never read as green). The legacy "+
				"branch-protection endpoint (GET /repos/{owner}/{repo}/branches/{branch}/protection/"+
				"required_status_checks) answers for classic protection directly; it needs the "+
				"`administration: read` repository permission, which the calling App lacks.",
			repo.Slug(), branch, branch), nil)
	}
	return nil, Unverifiable(fmt.Sprintf(
		"cannot read the required status checks for %s@%s: %s is protected but the rules API named no "+
			"required status checks — the tell of CLASSIC branch protection, which the rules API cannot "+
			"see, so the required set is undetermined (could-not-check, never read as green). This is a "+
			"PERMISSION gap, not a per-PR judgment call: the calling App token lacks the `administration: "+
			"read` repository permission the legacy branch-protection endpoint (GET "+
			"/repos/{owner}/{repo}/branches/{branch}/protection/required_status_checks) requires to see "+
			"classic protection's required-checks list. Every flip on this branch will stay could-not-check "+
			"until that permission is granted ONCE — escalate it as a permission grant, not as a recurring "+
			"human decision.",
		repo.Slug(), branch, branch), nil)
}

// classicRequiredContexts reads the classic-branch-protection required contexts off the
// admin-free branch read. seen is true only when that read POSITIVELY showed the classic
// answer: a required-checks summary (its contexts are taken whatever `enabled` says, so a
// summary is never discarded on the strength of one flag), or no summary with protection
// EXPLICITLY off. An unreadable branch, an absent protection summary, or no required-checks
// summary with `enabled` true or absent is NOT seen: classic protection may require contexts
// this read cannot show, and the caller must treat the rules-derived set as incomplete.
func classicRequiredContexts(bp ghBranchProtectedWire, brErr error) (contexts []string, seen bool) {
	if brErr != nil || bp.Protection == nil {
		return nil, false
	}
	if rsc := bp.Protection.RequiredStatusChecks; rsc != nil {
		return dedupContexts(rsc.Contexts, contextsOf(rsc.Checks)), true
	}
	if en := bp.Protection.Enabled; en != nil && !*en {
		return nil, true
	}
	return nil, false
}

// contextsOf flattens the `checks` shape (context + optional app id) to its context names.
func contextsOf(checks []struct {
	Context string `json:"context"`
}) []string {
	out := make([]string, 0, len(checks))
	for _, c := range checks {
		out = append(out, c.Context)
	}
	return out
}

// dedupContexts unions any number of context-name lists into a single de-duplicated,
// whitespace-trimmed, order-preserving slice (empty entries dropped).
func dedupContexts(lists ...[]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, list := range lists {
		for _, c := range list {
			c = strings.TrimSpace(c)
			if c == "" || seen[c] {
				continue
			}
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// IssueReactions is SINGLE PAGE by decision: it reads at most 100 reactions on one issue
// and reports what it read, so a caller that needs a POSITIVE match is never opened by an
// unread reaction. Routed through the go-gh client like every other read; the
// squirrel-girl preview accept header the pre-go-gh raw request set is no longer required
// (the reactions API has been GA for years and returns awards under the default accept).
func (g *GitHubForge) IssueReactions(repo ForgeRepo, number int) ([]Reaction, error) {
	var reactions []Reaction
	path := fmt.Sprintf("/repos/%s/%s/issues/%d/reactions?per_page=100", repo.Owner, repo.Name, number)
	if err := g.doJSON(http.MethodGet, path, nil, &reactions); err != nil {
		return nil, err
	}
	return reactions, nil
}

// ListLabelEvents walks the issue/PR TIMELINE and returns its `labeled`/`unlabeled` events with the
// login that applied each one.
//
// It reads the timeline rather than the current label set on purpose: the current set says
// only WHAT labels are on the change, and the model-capability floor's whole question is WHO
// applied the tier stamp. A dispatcher's attestation and a stamp the PR author applied to
// itself are indistinguishable in the label list and distinguishable only here.
//
// An EMPTY result is a change with no label applications, which the floor reads as
// UNATTESTED. A read FAILURE propagates — the caller refuses could-not-check rather than
// treating an unreadable timeline as an empty one.
func (g *GitHubForge) ListLabelEvents(repo ForgeRepo, number int) ([]LabelEvent, error) {
	out, complete, err := g.labelTimeline(repo, number)
	if err != nil {
		return nil, err
	}
	if !complete {
		return nil, fmt.Errorf("label timeline exceeded page bound")
	}
	return out, nil
}

func (g *GitHubForge) ListIssueLabelEvents(repo ForgeRepo, number int) ([]LabelEvent, error) {
	return g.ListLabelEvents(repo, number)
}

// IssueLabelHistory (op 64) is the issue's whole label history with the page bound REPORTED
// rather than returned as an error: Complete=false when the walk spent every page and the forge
// was still paginating. Every labeled/unlabeled event is kept, named or not.
func (g *GitHubForge) IssueLabelHistory(repo ForgeRepo, number int) (*LabelHistory, error) {
	out, complete, err := g.labelTimeline(repo, number)
	if err != nil {
		return nil, err
	}
	return &LabelHistory{Events: out, Complete: complete}, nil
}

// labelTimeline walks the timeline and returns its labeled/unlabeled events, and whether the
// walk reached the end (a short page) before the page bound.
func (g *GitHubForge) labelTimeline(repo ForgeRepo, number int) ([]LabelEvent, bool, error) {
	var out []LabelEvent
	for page := 1; page <= forgeMaxFilePages; page++ {
		var chunk []ghTimelineWire
		path := fmt.Sprintf("/repos/%s/%s/issues/%d/timeline?per_page=%d&page=%d",
			repo.Owner, repo.Name, number, forgeFilePerPage, page)
		hdr, err := g.doJSONHeader(http.MethodGet, path, nil, &chunk)
		if err != nil {
			return nil, false, err
		}
		for _, e := range chunk {
			if e.Event != "labeled" && e.Event != "unlabeled" {
				continue
			}
			out = append(out, LabelEvent{Name: e.Label.Name, AppliedBy: e.Actor.Login, AppliedByID: e.Actor.ID, AppliedByNode: e.Actor.NodeID, CreatedAt: e.CreatedAt, Removed: e.Event == "unlabeled", Via: labelVia(e.App)})
		}
		if !goesOn(hdr, len(chunk), forgeFilePerPage) {
			return out, true, nil
		}
	}
	return out, false, nil
}

// ghChangeCommentsWalkQuery reads a change's comments with the two properties REST does not carry: the
// GraphQL node id an edit targets, and `isMinimized`. A minimised (hidden/collapsed) comment
// must never be picked up and edited — it was hidden deliberately — and REST's issue-comments
// listing has no field for that state at all, so this read is GraphQL by necessity rather
// than by preference.
//
// The author selection carries `__typename` alongside `login` because a GraphQL Bot actor
// reports the BARE slug as its login (`assay-worker-app`), NOT the `<slug>[bot]` REST
// rendering every identity comparison in this house expects — `RoleAppLogin` returns
// `<slug>[bot]`, and `SameActor` folds the two renderings ONLY when both carry the App
// affix. Without the re-suffix below, a worker's own workpad comment never matched its own
// identity, so `deskreply --workpad` never found a candidate and appended a second comment
// every call (#747). This is the same fold `ghOpenChangesQuery`
// already applies to a PR/review author.
//
// It is walked, for ListComments and for ListCommentsTyped(…, TargetChange) alike: an authorization
// lookup matches a comment by id on the thread the permalink names (cmd/deskmerge's R-5 and
// cmd/deskclose's R-1), a workpad or a claim is found by its marker, and the newest comments are
// the ones a first page drops. The node selection carries `updatedAt` (forge-neutral brief 33
// Task 2.8).
const ghChangeCommentsWalkQuery = `query($owner:String!, $name:String!, $number:Int!, $after:String) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      comments(first: 100, after: $after) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id
          databaseId
          body
          isMinimized
          createdAt
          updatedAt
          url
          author { login __typename ... on User { databaseId } ... on Bot { databaseId } ... on Organization { databaseId } ... on Mannequin { databaseId } }
        }
      }
    }
  }
}`

// ghIssueCommentsQuery is ghChangeCommentsWalkQuery's ISSUE half. GitHub's GraphQL schema keeps
// `issue` and `pullRequest` as separate selections on a repository, so one query cannot
// serve both; the node selection below is byte-identical to ghChangeCommentsWalkQuery's (both
// carry `updatedAt`, forge-neutral brief 33), so the two reads produce the same Comment shape and
// nothing downstream has to know which ran.
//
// Both are WALKED: each carries a `pageInfo` and an `$after` cursor, and listCommentsGQL follows
// it to the end of the thread under forgeMaxEventPages.
// An issue thread is read for its NEWEST answer (statusgen's un-block lane keys on the newest
// blessing-authority comment, and GitLab's listNotes already walks every page), and the
// newest comments are exactly the ones a first-100 read drops on a long thread — the defect
// the `gh api --paginate` read this replaces was fixed for. A thread still advertising a next
// page at the cap is could-not-check, never a silently truncated thread.
const ghIssueCommentsQuery = `query($owner:String!, $name:String!, $number:Int!, $after:String) {
  repository(owner: $owner, name: $name) {
    issue(number: $number) {
      comments(first: 100, after: $after) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id
          databaseId
          body
          isMinimized
          createdAt
          updatedAt
          url
          author { login __typename ... on User { databaseId } ... on Bot { databaseId } ... on Organization { databaseId } ... on Mannequin { databaseId } }
        }
      }
    }
  }
}`

// ghCommentNodeWire is one comment node of either query's `comments` connection.
type ghCommentNodeWire struct {
	ID          string `json:"id"`
	DatabaseID  int64  `json:"databaseId"`
	Body        string `json:"body"`
	IsMinimized bool   `json:"isMinimized"`
	CreatedAt   string `json:"createdAt"`
	// UpdatedAt is "" when the query did not select it or the forge reported none; it is
	// never filled from CreatedAt.
	UpdatedAt string `json:"updatedAt"`
	URL       string `json:"url"`
	Author    struct {
		Login      string `json:"login"`
		Typename   string `json:"__typename"`
		DatabaseID int64  `json:"databaseId"`
	} `json:"author"`
}

// ghCommentsConnWire is the `comments` connection hanging off one noteable.
type ghCommentsConnWire struct {
	Comments struct {
		PageInfo struct {
			HasNextPage bool   `json:"hasNextPage"`
			EndCursor   string `json:"endCursor"`
		} `json:"pageInfo"`
		Nodes []ghCommentNodeWire `json:"nodes"`
	} `json:"comments"`
}

// ghCommentsRespWire decodes either comments query. Exactly one of the two noteables is
// selected by the query that ran, and a noteable that does not exist at the number comes
// back NULL — which is why both are pointers: a nil here is "the forge resolved no object
// of that kind", not "an object with no comments", and the two must not be conflated.
type ghCommentsRespWire struct {
	Data struct {
		Repository struct {
			PullRequest *ghCommentsConnWire `json:"pullRequest"`
			Issue       *ghCommentsConnWire `json:"issue"`
		} `json:"repository"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// listCommentsGQL walks the comments query for ONE kind to the end of the thread and maps its
// nodes. It is the body of ListComments and ListCommentsTyped: an ISSUE thread with
// ghIssueCommentsQuery, a CHANGE thread with ghChangeCommentsWalkQuery.
//
// A thread still advertising a next page at forgeMaxEventPages, or advertising one with no
// cursor, is could-not-check: a caller trusts this read to be the WHOLE thread (an
// authorization lookup above all), so it never hands back the head of one as if it were all of it.
func (g *GitHubForge) listCommentsGQL(repo ForgeRepo, number int, kind TargetKind) ([]Comment, error) {
	var res []Comment
	after := ""
	for page := 1; page <= forgeMaxEventPages; page++ {
		var next pageCursor
		chunk, err := g.listCommentsPage(repo, number, kind, after, &next)
		if err != nil {
			return nil, err
		}
		res = append(res, chunk...)
		if !next.hasNext {
			if res == nil {
				res = []Comment{}
			}
			return res, nil
		}
		if next.cursor == "" {
			// A next page is advertised with no cursor to advance on: the walk cannot move,
			// so the thread's tail is unread. Refuse rather than loop the same page or hand
			// back the head of the thread as if it were all of it.
			return nil, Unverifiable(fmt.Sprintf(
				"could-not-check: %s#%d advertises more comments but no cursor to read them with — "+
					"refusing to report a partial %s thread as the whole thread", repo.Slug(), number, kindNoun(kind)), nil)
		}
		after = next.cursor
	}
	return nil, Unverifiable(fmt.Sprintf(
		"could-not-check: %s#%d still reports more comments after %d pages of 100 — refusing to report a "+
			"partial %s thread as the whole thread (its newest comments are the unread ones)",
		repo.Slug(), number, forgeMaxEventPages, kindNoun(kind)), nil)
}

// pageCursor is one comments page's continuation: whether the forge advertised a further page
// and the cursor to request it with.
type pageCursor struct {
	hasNext bool
	cursor  string
}

// listCommentsPage runs ONE request of the comments query for one kind and maps its nodes.
// after is the page cursor ("" for the first page, which is then sent with no `after`
// variable at all, so the first request of an issue walk carries only the three coordinates);
// next receives the page's continuation.
func (g *GitHubForge) listCommentsPage(repo ForgeRepo, number int, kind TargetKind, after string, next *pageCursor) ([]Comment, error) {
	query := ghChangeCommentsWalkQuery
	if kind == TargetIssue {
		query = ghIssueCommentsQuery
	}
	vars := map[string]any{
		"owner": repo.Owner, "name": repo.Name, "number": number,
	}
	if after != "" {
		vars["after"] = after
	}
	in := map[string]any{
		"query":     query,
		"variables": vars,
	}
	var out ghCommentsRespWire
	if err := g.doJSON(http.MethodPost, "/graphql", in, &out); err != nil {
		return nil, err
	}
	// A non-empty top-level `errors` is reported even when `data` came back partly
	// populated — GraphQL's own partial-failure convention. A partial comment list read as
	// a complete one is how a "no existing comment" conclusion gets drawn from a failed read.
	if len(out.Errors) > 0 {
		msgs := make([]string, 0, len(out.Errors))
		for _, e := range out.Errors {
			msgs = append(msgs, e.Message)
		}
		return nil, Unverifiable("comments GraphQL error: "+strings.Join(msgs, "; "), nil)
	}
	conn := out.Data.Repository.PullRequest
	if kind == TargetIssue {
		conn = out.Data.Repository.Issue
	}
	if conn == nil {
		// The noteable resolved to null: there is no object of the stated kind at this
		// number. Reporting that as an empty comment list is the unread-precondition
		// failure — a caller asking "does a proposal stand?" would read it as "no".
		return nil, Unverifiable(fmt.Sprintf(
			"could-not-check: %s carries no %s at number %d, so its comment thread could not be read",
			repo.Slug(), kindNoun(kind), number), nil)
	}
	next.hasNext = conn.Comments.PageInfo.HasNextPage
	next.cursor = conn.Comments.PageInfo.EndCursor
	return ghCommentsFromNodes(conn.Comments.Nodes), nil
}

func ghCommentsFromNodes(nodes []ghCommentNodeWire) []Comment {
	res := make([]Comment, 0, len(nodes))
	for _, n := range nodes {
		// A GraphQL Bot actor carries the BARE slug as login; re-suffix it to "<slug>[bot]"
		// so an identity comparison (SameActor against RoleAppLogin's "<slug>[bot]") sees the
		// same REST rendering it does elsewhere — without this the worker's own workpad comment
		// never matches its own identity (#747). A null author (deleted
		// account) stays "" — untrusted, fail closed. Same fold ghOpenChangesQuery applies.
		login := n.Author.Login
		if n.Author.Typename == "Bot" && login != "" {
			login += "[bot]"
		}
		res = append(res, Comment{
			ID:         n.ID,
			DatabaseID: n.DatabaseID,
			Author:     Account{Login: login, ID: n.Author.DatabaseID, Type: n.Author.Typename},
			Body:       n.Body,
			Minimized:  n.IsMinimized,
			CreatedAt:  n.CreatedAt,
			URL:        n.URL,
			UpdatedAt:  n.UpdatedAt,
		})
	}
	return res
}

func (g *GitHubForge) ListComments(repo ForgeRepo, number int) ([]Comment, error) {
	return g.listCommentsGQL(repo, number, TargetChange)
}

// ListCommentsTyped reads the thread of the object of the STATED kind. On GitHub the two
// kinds share a number sequence but NOT a GraphQL selection, so the kind picks the query —
// `issue(number:)` or `pullRequest(number:)` — and a number that names the other kind comes
// back as a null noteable, which is reported as could-not-check rather than as an empty
// thread. An unknown kind is refused rather than defaulted. Both kinds are WALKED to the end
// of the thread (listCommentsGQL): a caller that looks a comment up by id on the result —
// an authorization read — must be able to read "not there" as absence, which a first page
// cannot support.
func (g *GitHubForge) ListCommentsTyped(repo ForgeRepo, number int, kind TargetKind) ([]Comment, error) {
	switch kind {
	case TargetIssue, TargetChange:
	default:
		return nil, Refused(fmt.Sprintf("refused: ListCommentsTyped: unknown target kind %q for %s#%d",
			string(kind), repo.Slug(), number))
	}
	return g.listCommentsGQL(repo, number, kind)
}

// ghEditCommentMutation replaces an issue comment's body. The target is the comment's
// GraphQL node id, which is why Comment.ID is opaque: a REST numeric id will not address
// this mutation, and composing one locally is not possible.
const ghEditCommentMutation = `mutation($id: ID!, $body: String!) {
  updateIssueComment(input: {id: $id, body: $body}) {
    issueComment { databaseId }
  }
}`

func (g *GitHubForge) EditComment(repo ForgeRepo, commentID, body string) error {
	if strings.TrimSpace(commentID) == "" {
		return Refused("refusing to edit a comment with no id — the id comes from ListComments, " +
			"never from a locally composed value")
	}
	in := map[string]any{
		"query":     ghEditCommentMutation,
		"variables": map[string]any{"id": commentID, "body": body},
	}
	var out struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := g.doJSON(http.MethodPost, "/graphql", in, &out); err != nil {
		return err
	}
	if len(out.Errors) > 0 {
		return Unverifiable("updateIssueComment GraphQL error: "+out.Errors[0].Message, nil)
	}
	return nil
}

// sortedKeys renders a set's members in a deterministic order. Label removals are issued one
// request at a time, so an unordered map walk would make the REQUEST SEQUENCE — which the
// golden corpus pins — differ run to run for the same input.
func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ApplyLabels reconciles a change's labels: it ensures every Add label exists on the repo,
// removes the named and stale-family labels, then applies the Add set.
//
// ORDER IS LOAD-BEARING. Creation comes first because applying a label the repo does not
// carry is not idempotent on GitHub; removal comes before application so a re-run of a
// family REPLACES rather than momentarily stacks. The label list is read ONCE, before any
// write, and the removals are computed from it — so a caller never has to make a listing call
// of its own (which is what would have put a second label operation on the frozen interface).
//
// Every step degrades in the direction the operation is idempotent in: a create that comes
// back 422 (already exists) is the SUCCESS case for an ensure, and a removal that comes back
// 404 (already absent) is the success case for a removal. Anything else propagates.
//
// change.Target is required but does not change the requests here: GitHub numbers issues and
// pull requests in ONE sequence and labels both through `/issues/{n}/labels`, so an issue and
// a change map to the same calls. The unset refusal still stands on this backend so a caller
// that forgot the target is caught by the forge most contributors run, not only on GitLab
// where the two kinds are separate sequences.
func (g *GitHubForge) ApplyLabels(repo ForgeRepo, number int, change LabelChange) (*LabelOutcome, error) {
	if err := change.requireTarget(); err != nil {
		return nil, err
	}
	out := &LabelOutcome{}
	adding := map[string]bool{}
	for _, l := range change.Add {
		if strings.TrimSpace(l.Name) == "" {
			return nil, Refused("refusing to apply an unnamed label — the label NAME is the load-bearing part")
		}
		adding[l.Name] = true
	}

	// 1. Ensure each label exists on the repo (422 = already present = success).
	for _, l := range change.Add {
		body := map[string]any{"name": l.Name, "color": l.Color, "description": l.Description}
		err := g.doJSON(http.MethodPost, fmt.Sprintf("/repos/%s/%s/labels", repo.Owner, repo.Name), body, nil)
		if err != nil {
			var ae *ForgeAPIError
			if errors.As(err, &ae) && ae.Status == http.StatusUnprocessableEntity {
				continue
			}
			return nil, err
		}
	}

	// 2. Work out what to take off: the explicit Remove names, plus every current label in a
	//    named family that is not being re-applied.
	remove := map[string]bool{}
	for _, n := range change.Remove {
		remove[n] = true
	}
	if len(change.RemoveFamilies) > 0 {
		current, err := g.ghChangeLabels(repo, number)
		if err != nil {
			return nil, err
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
	for _, name := range sortedKeys(remove) {
		if adding[name] {
			// Naming a label in both halves is a caller bug, not an instruction to churn it.
			continue
		}
		path := fmt.Sprintf("/repos/%s/%s/issues/%d/labels/%s",
			repo.Owner, repo.Name, number, url.PathEscape(name))
		if err := g.doJSON(http.MethodDelete, path, nil, nil); err != nil {
			if IsForgeNotFound(err) {
				continue // already absent — the success case for an idempotent removal
			}
			return nil, err
		}
		out.Removed = append(out.Removed, name)
	}

	// 3. Apply. GitHub's POST /issues/{n}/labels is additive over a SET, so re-applying a
	//    present label never duplicates it.
	if len(change.Add) > 0 {
		names := make([]string, 0, len(change.Add))
		for _, l := range change.Add {
			names = append(names, l.Name)
		}
		path := fmt.Sprintf("/repos/%s/%s/issues/%d/labels", repo.Owner, repo.Name, number)
		if err := g.doJSON(http.MethodPost, path, map[string]any{"labels": names}, nil); err != nil {
			return nil, err
		}
		out.Added = names
	}
	return out, nil
}

// ghChangeLabels lists the label names currently on a change (labels live on the ISSUE view
// of the number on GitHub, for both issues and pull requests).
func (g *GitHubForge) ghChangeLabels(repo ForgeRepo, number int) ([]string, error) {
	var all []string
	for page := 1; page <= forgeMaxFilePages; page++ {
		var chunk []ghLabelWire
		path := fmt.Sprintf("/repos/%s/%s/issues/%d/labels?per_page=%d&page=%d",
			repo.Owner, repo.Name, number, forgeFilePerPage, page)
		hdr, err := g.doJSONHeader(http.MethodGet, path, nil, &chunk)
		if err != nil {
			return nil, err
		}
		for _, l := range chunk {
			all = append(all, l.Name)
		}
		if !goesOn(hdr, len(chunk), forgeFilePerPage) {
			return all, nil
		}
	}
	return nil, cut(false)
}

func (g *GitHubForge) RepoVisibility(repo ForgeRepo) (string, error) {
	var info struct {
		Visibility string `json:"visibility"`
	}
	path := fmt.Sprintf("/repos/%s/%s", repo.Owner, repo.Name)
	if err := g.doJSON(http.MethodGet, path, nil, &info); err != nil {
		return "", err
	}
	if info.Visibility == "" {
		return "", Unverifiable(fmt.Sprintf("repo %s has no .visibility field in API response", repo.Slug()), nil)
	}
	return info.Visibility, nil
}

// forgeSearchPerPage is the most a search gives in one page; more hits than that are reported
// (ChangeSearchResults.TruncatedAtCap).
const forgeSearchPerPage = 100

// ghCommitWire is the /commits and /commits/{sha} read shape (only the fields consumed). The
// top-level author/committer are the GitHub ACCOUNTS GitHub resolved the commit to (an identity
// comparable to a change author's login); commit.committer.date is the committed date.
type ghCommitWire struct {
	Parents []struct {
		SHA string `json:"sha"`
	} `json:"parents"`
	Files  []ghFileWire `json:"files"`
	SHA    string       `json:"sha"`
	Author *struct {
		Login string `json:"login"`
	} `json:"author"`
	Committer *struct {
		Login string `json:"login"`
	} `json:"committer"`
	Commit struct {
		Message   string `json:"message"`
		Committer struct {
			Date string `json:"date"`
		} `json:"committer"`
	} `json:"commit"`
}

func (w ghCommitWire) toRepoCommit() RepoCommit {
	rc := RepoCommit{SHA: w.SHA, Message: w.Commit.Message, CommittedDate: w.Commit.Committer.Date}
	if w.Parents != nil {
		rc.Parents = []string{}
		for _, p := range w.Parents {
			rc.Parents = append(rc.Parents, p.SHA)
		}
	}
	for _, f := range w.Files {
		rc.Files = append(rc.Files, ChangedFile{Filename: f.Filename, PreviousFilename: f.PreviousFilename, Status: f.Status})
	}
	// GitHub returns at most 300 files on the unpaginated commit read. A full
	// window cannot prove completeness; consumers must degrade rather than guess.
	rc.FilesComplete = w.Files != nil && len(w.Files) < 300
	if w.Author != nil {
		rc.AuthorLogin = w.Author.Login
	}
	if w.Committer != nil {
		rc.CommitterLogin = w.Committer.Login
	}
	return rc
}

// ListRecentCommits reads up to limit commits from the head of the default branch. Omitting
// ?sha= makes GitHub use the default branch, so this needs no separate default-branch read. An
// empty repository answers 409 Conflict ("Git Repository is empty."), which is translated HERE
// into the backend-neutral ErrForgeEmptyRepo sentinel the caller tests with IsForgeEmptyRepo.
// EVERY other status stays a read failure the caller surfaces as could-not-check — a GitHub 404
// (repo gone/renamed, or token access lost) is NOT empty and must never be folded into it.
func (g *GitHubForge) ListRecentCommits(repo ForgeRepo, limit int) ([]RepoCommit, error) {
	if limit <= 0 {
		return nil, Unverifiable("ListRecentCommits needs a positive limit", nil)
	}
	var chunk []ghCommitWire
	path := fmt.Sprintf("/repos/%s/%s/commits?per_page=%d", repo.Owner, repo.Name, limit)
	if err := g.doJSON(http.MethodGet, path, nil, &chunk); err != nil {
		var ae *ForgeAPIError
		if errors.As(err, &ae) && ae.Status == http.StatusConflict {
			return nil, fmt.Errorf("%s: %w", ae.Error(), ErrForgeEmptyRepo)
		}
		return nil, err
	}
	out := make([]RepoCommit, 0, len(chunk))
	for _, c := range chunk {
		out = append(out, c.toRepoCommit())
	}
	return out, nil
}

// GetCommit reads one commit's committed date and attributed author/committer accounts.
func (g *GitHubForge) GetCommit(repo ForgeRepo, sha string) (*RepoCommit, error) {
	if strings.TrimSpace(sha) == "" {
		return nil, Unverifiable("GetCommit needs a non-empty sha for "+repo.Slug(), nil)
	}
	return g.commitWithFiles(repo, sha)
}

// ListFileCommits reads ONE page of the commits reachable from ref that touched file, newest
// first (`GET /repos/{o}/{r}/commits?sha=<ref>&path=<file>&per_page=<limit>`). A repository
// without any commit gives ErrForgeEmptyRepo, if GitHub says so twice.
func (g *GitHubForge) ListFileCommits(repo ForgeRepo, ref, file string, limit int) ([]RepoCommit, error) {
	if limit <= 0 || limit > forgeFileCommitsMax {
		return nil, Unverifiable(fmt.Sprintf("ListFileCommits needs a limit in [1, %d]", forgeFileCommitsMax), nil)
	}
	if strings.TrimSpace(ref) == "" || strings.TrimSpace(file) == "" {
		return nil, Unverifiable("ListFileCommits needs a ref and a file for "+repo.Slug(), nil)
	}
	var chunk []ghCommitWire
	path := fmt.Sprintf("/repos/%s/%s/commits?sha=%s&path=%s&per_page=%d", repo.Owner, repo.Name,
		url.QueryEscape(ref), url.QueryEscape(file), limit)
	if err := g.doJSON(http.MethodGet, path, nil, &chunk); err != nil {
		var ae *ForgeAPIError
		if errors.As(err, &ae) && GitHubSaysEmpty(ae.Status, ae.Message) && g.isEmpty(repo) {
			return nil, fmt.Errorf("%s: %w", repo.Slug(), ErrForgeEmptyRepo)
		}
		return nil, err
	}
	out := make([]RepoCommit, 0, len(chunk))
	for _, c := range chunk {
		out = append(out, c.toRepoCommit())
	}
	return out, nil
}

// ListCommitChanges reads the PRs GitHub associates with one commit
// (`GET /repos/{o}/{r}/commits/{sha}/pulls?per_page=100`), in any state, as their numbers.
func (g *GitHubForge) ListCommitChanges(repo ForgeRepo, sha string) ([]int, error) {
	if strings.TrimSpace(sha) == "" {
		return nil, Unverifiable("ListCommitChanges needs a non-empty sha for "+repo.Slug(), nil)
	}
	var chunk []struct {
		Number int `json:"number"`
	}
	path := fmt.Sprintf("/repos/%s/%s/commits/%s/pulls?per_page=%d", repo.Owner, repo.Name,
		url.PathEscape(sha), forgeFileCommitsMax)
	hdr, err := g.doJSONHeader(http.MethodGet, path, nil, &chunk)
	if err != nil {
		return nil, err
	}
	if err := cut(!goesOn(hdr, len(chunk), forgeFileCommitsMax)); err != nil {
		return nil, err
	}
	out := make([]int, 0, len(chunk))
	for _, c := range chunk {
		if c.Number <= 0 {
			return nil, Unverifiable("could-not-check: a change behind commit "+sha+" of "+repo.Slug()+" came without its number", nil)
		}
		out = append(out, c.Number)
	}
	return out, nil
}

// ghCompareWire is the compare-API read shape (only the fields consumed).
type ghCompareWire struct {
	TotalCommits *int           `json:"total_commits"`
	Commits      []ghCommitWire `json:"commits"`
	Status       string         `json:"status"` // identical | ahead | behind | diverged
	AheadBy      int            `json:"ahead_by"`
	BehindBy     int            `json:"behind_by"`
	Files        []ghFileWire   `json:"files"`
}

// CompareRefs compares base...head via the compare API, returning the differing files plus the
// divergence counts and GitHub's own status word.
func (g *GitHubForge) CompareRefs(repo ForgeRepo, base, head string) (*RefComparison, error) {
	if strings.TrimSpace(base) == "" || strings.TrimSpace(head) == "" {
		return nil, Unverifiable("CompareRefs needs both base and head for "+repo.Slug(), nil)
	}
	return g.compareWithHistory(repo, base, head)
}

// ghSearchWire is the /search/issues read shape (only the fields consumed). The search API
// serves issues and PRs from one endpoint; a `is:pr is:open` query returns only changes.
type ghSearchWire struct {
	TotalCount        int  `json:"total_count"`
	IncompleteResults bool `json:"incomplete_results"`
	Items             []struct {
		Number        int    `json:"number"`
		Title         string `json:"title"`
		CreatedAt     string `json:"created_at"`
		RepositoryURL string `json:"repository_url"` // .../repos/{owner}/{name}
	} `json:"items"`
}

// ghIssueSearchWire is the issue-dedupe search shape (SearchIssues): the /search/issues items
// carrying the state, labels and html_url the dedupe scores and reports — the fields the
// owner-wide change search (ghSearchWire) does not read.
type ghIssueSearchWire struct {
	IncompleteResults bool `json:"incomplete_results"`
	Items             []struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		State  string `json:"state"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
		HTMLURL string `json:"html_url"`
	} `json:"items"`
}

// SearchOpenChanges finds every open change under one owner via the search API
// (`is:pr is:open user:<owner>`), the typed form of `gh search prs --owner`. The repo each row
// belongs to is recovered from repository_url's trailing owner/name.
func (g *GitHubForge) SearchOpenChanges(owner string) (*ChangeSearchResults, error) {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return nil, Unverifiable("SearchOpenChanges needs a non-empty owner", nil)
	}
	q := fmt.Sprintf("is:pr is:open user:%s", owner)
	var w ghSearchWire
	path := fmt.Sprintf("/search/issues?q=%s&per_page=%d", url.QueryEscape(q), forgeSearchPerPage)
	if err := g.doJSON(http.MethodGet, path, nil, &w); err != nil {
		return nil, err
	}
	out := &ChangeSearchResults{Cap: forgeSearchPerPage, TruncatedAtCap: w.IncompleteResults || w.TotalCount > len(w.Items)}
	for _, it := range w.Items {
		slug := ""
		if i := strings.Index(it.RepositoryURL, "/repos/"); i >= 0 {
			slug = it.RepositoryURL[i+len("/repos/"):]
		}
		out.Results = append(out.Results, ChangeSearchResult{
			Repo: slug, Number: it.Number, Title: it.Title, CreatedAt: it.CreatedAt,
		})
	}
	return out, nil
}

// ListWorkflowFiles lists the .yml/.yaml workflow file names under .github/workflows at ref
// (GET-only contents API). A repo with no such directory answers 404, surfaced as a
// *ForgeAPIError the caller tests with IsForgeNotFound.
func (g *GitHubForge) ListWorkflowFiles(repo ForgeRepo, ref string) ([]string, error) {
	if strings.TrimSpace(ref) == "" {
		return nil, Unverifiable("ListWorkflowFiles needs a ref for "+repo.Slug(), nil)
	}
	var entries []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	path := fmt.Sprintf("/repos/%s/%s/contents/.github/workflows?ref=%s",
		repo.Owner, repo.Name, url.QueryEscape(ref))
	if err := g.doJSON(http.MethodGet, path, nil, &entries); err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.Type != "file" {
			continue
		}
		if strings.HasSuffix(e.Name, ".yml") || strings.HasSuffix(e.Name, ".yaml") {
			names = append(names, e.Name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// ChangeDiff returns a change's raw unified diff text via the pulls endpoint with the diff
// media type (the REST equivalent of `gh pr diff`). go-gh's RESTClient hardcodes a JSON Accept
// header and exposes no hook to change it, so the diff media type is requested on a request
// this backend builds itself — still inside the forge implementation (the "no API construction
// outside the backend" contract), on the SAME transport and token restClient uses, so no
// second auth path or ambient-identity fallback is introduced.
func (g *GitHubForge) ChangeDiff(repo ForgeRepo, number int) (string, error) {
	if g.Token == "" {
		return "", missingForgeToken("refusing to reach the GitHub forge without an explicitly minted token — " +
			"the go-gh backend never falls back to an ambient gh-CLI keyring/config identity")
	}
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d", repo.Owner, repo.Name, number)
	req, rerr := http.NewRequest(http.MethodGet, g.baseURL()+path, nil)
	if rerr != nil {
		return "", Unverifiable("cannot build diff request for "+repo.Slug(), rerr)
	}
	req.Header.Set("Authorization", "token "+g.Token)
	req.Header.Set("Accept", "application/vnd.github.v3.diff")
	transport := http.DefaultTransport
	if g.Client != nil && g.Client.Transport != nil {
		transport = g.Client.Transport
	}
	resp, derr := (&http.Client{Transport: countRoundTrips(transport), Timeout: g.requestTimeout()}).Do(req)
	if derr != nil {
		return "", Unverifiable(fmt.Sprintf("GET %s (diff) failed", path), derr)
	}
	defer resp.Body.Close()
	raw, berr := ReadCappedForgeBody(resp.Body, "GET "+path+" (diff)")
	if IsForgeBodyOverCap(berr) {
		return "", berr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		ae := &ForgeAPIError{Status: resp.StatusCode, Method: http.MethodGet, Path: path}
		resp.Body = io.NopCloser(bytes.NewReader(raw))
		var he *ghapi.HTTPError
		if resp.StatusCode == http.StatusNotAcceptable && errors.As(ghapi.HandleHTTPError(resp), &he) &&
			slices.ContainsFunc(he.Errors, func(e ghapi.HTTPErrorItem) bool { return e.Code == "too_large" }) {
			said, _, _ := strings.Cut(he.Message, "\n")
			ae.DiffTooLarge, ae.Body = true, StripControl(said)
		}
		return "", ae
	}
	// A body that ended early is not the change's diff: return the failure, never the part
	// that arrived, which a caller would show as the whole diff.
	if berr != nil {
		return "", Unverifiable(fmt.Sprintf("GET %s (diff): the response body was not read whole", path), berr)
	}
	return string(raw), nil
}

// --- Writes ---

// CreateDraftChange opens a draft pull request (the REST equivalent of `gh pr create
// --draft`, which deskpr runs today — see the inventory delta). draft:true is the frozen
// property: this seam opens changes as drafts, never ready.
func (g *GitHubForge) CreateDraftChange(repo ForgeRepo, in DraftChangeInput) (*PullRef, error) {
	path := fmt.Sprintf("/repos/%s/%s/pulls", repo.Owner, repo.Name)
	body := map[string]any{
		"title": in.Title,
		"body":  in.Body,
		"head":  in.Head,
		"base":  in.Base,
		"draft": true,
	}
	var w ghPullWire
	if err := g.doJSON(http.MethodPost, path, body, &w); err != nil {
		return nil, err
	}
	return &PullRef{Number: w.Number, NodeID: w.NodeID, URL: w.HTMLURL}, nil
}

// ghCommentWire is the issue-comment rendering. `node_id` is REST's spelling of the same
// GraphQL global id ListComments reports and EditComment takes, so a comment posted here can
// be edited later without a second read.
type ghCommentWire struct {
	ID      int64  `json:"id"`
	NodeID  string `json:"node_id"`
	HTMLURL string `json:"html_url"`
}

func (g *GitHubForge) PostComment(repo ForgeRepo, number int, body string) (*CommentRef, error) {
	path := fmt.Sprintf("/repos/%s/%s/issues/%d/comments", repo.Owner, repo.Name, number)
	var w ghCommentWire
	if err := g.doJSON(http.MethodPost, path, map[string]any{"body": body}, &w); err != nil {
		return nil, err
	}
	return &CommentRef{ID: w.NodeID, DatabaseID: w.ID, URL: w.HTMLURL}, nil
}

// PostCommentTyped is PostComment on GitHub: issues and pull requests share ONE comments
// endpoint (`/issues/{n}/comments` serves both), so the stated kind selects nothing here.
// It is not re-validated against the object either — the caller's preceding GetIssueTyped
// is where a kind mismatch is caught, and a second read per comment would double the
// footprint of every attach for no new information. An unknown kind is still refused.
func (g *GitHubForge) PostCommentTyped(repo ForgeRepo, number int, kind TargetKind, body string) (*CommentRef, error) {
	switch kind {
	case TargetIssue, TargetChange:
	default:
		return nil, Refused(fmt.Sprintf("refused: PostCommentTyped: unknown target kind %q for %s#%d", string(kind), repo.Slug(), number))
	}
	return g.PostComment(repo, number, body)
}

func (g *GitHubForge) PostReview(repo ForgeRepo, number int, in ReviewInput) error {
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d/reviews", repo.Owner, repo.Name, number)
	body := map[string]any{"commit_id": in.HeadSHA, "event": in.Event, "body": in.Body}
	return g.doJSON(http.MethodPost, path, body, nil)
}

// MarkReadyForReview flips a draft change to ready via the GraphQL mutation (the only
// GitHub API for the transition; `gh pr ready` uses the same). It is issued over the SAME
// authenticated go-gh client as the REST operations, POSTing the mutation to an absolute
// /graphql URL. go-gh's dedicated GraphQLClient targets a host-derived https endpoint it
// gives no absolute-URL override for, so it cannot be pointed at the golden corpus's httptest
// server without changing the observed request; routing the one mutation through the REST
// client keeps the wire byte-identical to what the corpus pins while still binding auth to
// the minted token.
func (g *GitHubForge) MarkReadyForReview(nodeID string) error {
	q := `mutation($id:ID!){markPullRequestReadyForReview(input:{pullRequestId:$id}){pullRequest{isDraft}}}`
	in := map[string]any{"query": q, "variables": map[string]any{"id": nodeID}}
	var out struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := g.doJSON(http.MethodPost, "/graphql", in, &out); err != nil {
		return err
	}
	if len(out.Errors) > 0 {
		return Unverifiable("markPullRequestReadyForReview GraphQL error: "+out.Errors[0].Message, nil)
	}
	return nil
}

// ConvertToDraft returns a ready pull request to draft via the GraphQL
// convertPullRequestToDraft mutation, over the same client and /graphql route as
// MarkReadyForReview. Its one caller is the post-flip backstop (ReadyBackstop); see the
// interface doc for the ruling that admits it.
func (g *GitHubForge) ConvertToDraft(nodeID string) error {
	q := `mutation($id:ID!){convertPullRequestToDraft(input:{pullRequestId:$id}){pullRequest{isDraft}}}`
	in := map[string]any{"query": q, "variables": map[string]any{"id": nodeID}}
	var out struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := g.doJSON(http.MethodPost, "/graphql", in, &out); err != nil {
		return err
	}
	if len(out.Errors) > 0 {
		return Unverifiable("convertPullRequestToDraft GraphQL error: "+out.Errors[0].Message, nil)
	}
	return nil
}

// FileIssue files a new issue (the REST equivalent of `gh issue create`, which deskfile
// runs today — see the inventory delta).
func (g *GitHubForge) FileIssue(repo ForgeRepo, in IssueInput) (*IssueRef, error) {
	path := fmt.Sprintf("/repos/%s/%s/issues", repo.Owner, repo.Name)
	var w ghIssueWire
	if err := g.doJSON(http.MethodPost, path, map[string]any{"title": in.Title, "body": in.Body}, &w); err != nil {
		return nil, err
	}
	return &IssueRef{Number: w.Number, URL: w.HTMLURL}, nil
}

// CloseIssue closes an issue (the REST equivalent of `gh issue close`, which deskclose/
// deskfile run today — see the inventory delta). A stateReason of "" omits the field.
func (g *GitHubForge) CloseIssue(repo ForgeRepo, number int, stateReason string) error {
	path := fmt.Sprintf("/repos/%s/%s/issues/%d", repo.Owner, repo.Name, number)
	body := map[string]any{"state": "closed"}
	if stateReason != "" {
		body["state_reason"] = stateReason
	}
	return g.doJSON(http.MethodPatch, path, body, nil)
}

// CloseIssueTyped closes the object of the STATED kind. On GitHub issues and pull requests
// share ONE number sequence and one state endpoint (`PATCH /issues/{n}` closes either), so
// the kind selects no different request here — what it does is make the caller's intent
// explicit at the seam, so the same call site works unchanged on a forge where the two kinds
// are separate sequences. A state reason on a CHANGE is refused: GitHub records `state_reason`
// on issues only, and accepting one on a pull request would drop it silently.
func (g *GitHubForge) CloseIssueTyped(repo ForgeRepo, number int, kind TargetKind, stateReason string) error {
	if err := requireNoReasonOnChange(repo, number, kind, stateReason); err != nil {
		return err
	}
	return g.CloseIssue(repo, number, stateReason)
}

// ReopenIssue reopens an issue (`PATCH /repos/{o}/{r}/issues/{n}` with `state: open`). No
// state reason travels: GitHub records one at close time only, and reopening clears it.
func (g *GitHubForge) ReopenIssue(repo ForgeRepo, number int) error {
	path := fmt.Sprintf("/repos/%s/%s/issues/%d", repo.Owner, repo.Name, number)
	return g.doJSON(http.MethodPatch, path, map[string]any{"state": "open"}, nil)
}

// EditChange replaces a change's OWN title/body (`PATCH /repos/{o}/{r}/pulls/{n}`) — the change
// description, not a comment. An empty field is not sent, so a body-only edit does not blank the
// title (deskpr edit's case) and vice versa; asking to change NEITHER is a could-not-check
// refusal rather than an empty PATCH.
func (g *GitHubForge) EditChange(repo ForgeRepo, number int, in EditChangeInput) error {
	body := map[string]any{}
	if in.Title != "" {
		body["title"] = in.Title
	}
	if in.Body != "" {
		body["body"] = in.Body
	}
	if len(body) == 0 {
		return Unverifiable(fmt.Sprintf(
			"could-not-check: EditChange was asked to change neither the title nor the body of %s#%d — "+
				"nothing to write", repo.Slug(), number), nil)
	}
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d", repo.Owner, repo.Name, number)
	return g.doJSON(http.MethodPatch, path, body, nil)
}

// DeleteRef deletes one git ref (the typed replacement for the `gh api -X DELETE
// repos/<o>/<r>/git/refs/<ref>` passthrough fanoutloop used to release a dispatch claim).
// The ref is validated by ValidateRefPath first, so the only thing this op can address is a
// ref inside the named repo — the arbitrary-endpoint reach of the call it replaces is gone,
// not renamed.
//
// A missing ref surfaces as a *ForgeAPIError the caller can test with IsForgeNotFound; the
// seam does not decide that "already gone" is success, because for a claim release it is and
// for a tag retraction it is not.
func (g *GitHubForge) DeleteRef(repo ForgeRepo, ref string) error {
	clean, err := ValidateRefPath(ref)
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/repos/%s/%s/git/refs/%s", repo.Owner, repo.Name, clean)
	return g.doJSON(http.MethodDelete, path, nil, nil)
}

// RefExists reports whether one git ref is present, via the single-reference read
// (`GET /repos/{o}/{r}/git/ref/{ref}` — SINGULAR `ref`, the exact endpoint that returns one
// reference, distinct from the plural `git/refs/` DeleteRef targets). This is the logic that
// was cmd/deskpost's hand-rolled `refExists`, moved onto the seam so a second forge implements
// the ref-existence read rather than a second tool forking its own.
//
// The ref is validated by ValidateRefPath first, so the one path-shaped argument can only
// address a ref inside the named repo — the arbitrary-endpoint bound DeleteRef carries. A 404
// is the ANSWER "absent" (false, nil), not a failure — that is the whole point of the read;
// every other non-2xx stays an error so a 403 from a token that cannot see refs can never be
// mistaken for "the ref is gone".
func (g *GitHubForge) RefExists(repo ForgeRepo, ref string) (bool, error) {
	clean, err := ValidateRefPath(ref)
	if err != nil {
		return false, err
	}
	path := fmt.Sprintf("/repos/%s/%s/git/ref/%s", repo.Owner, repo.Name, clean)
	if err := g.doJSON(http.MethodGet, path, nil, nil); err != nil {
		if IsForgeNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// MatchingRefs lists the refs whose path starts with refPrefix, via the matching-refs read
// (`GET /repos/{o}/{r}/git/matching-refs/{ref}` — the endpoint that returns EVERY reference
// beginning with the given path, distinct from the singular `git/ref/` RefExists targets).
//
// refPrefix is validated by ValidateRefPath first, so the one path-shaped argument can only
// address refs inside the named repo. An empty match is the endpoint's own 200 `[]` (returned
// as (nil, nil), the ANSWER "no such refs"); a 404 is likewise no-match, not a failure. Every
// other non-2xx stays an error, so a 403 from a token that cannot see refs is never mistaken
// for "no refs". The returned slice carries each match's FULLY-QUALIFIED ref (e.g.
// "refs/dispatch/<key>"), verbatim from the `ref` field.
func (g *GitHubForge) MatchingRefs(repo ForgeRepo, refPrefix string) ([]string, error) {
	clean, err := ValidateRefPath(refPrefix)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/repos/%s/%s/git/matching-refs/%s", repo.Owner, repo.Name, clean)
	var refs []struct {
		Ref string `json:"ref"`
	}
	if err := g.doJSON(http.MethodGet, path, nil, &refs); err != nil {
		if IsForgeNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		if r.Ref != "" {
			out = append(out, r.Ref)
		}
	}
	return out, nil
}

// --- Repo-hardening reads (op 40) ---

// hardeningGithubPaths maps every kind but `rulesets` (a two-hop, handled separately) to its
// ONE fixed endpoint literal. There is exactly one literal per kind — no caller-supplied
// segment — so the map itself is the proof this is not a passthrough in a different shape.
var hardeningGithubPaths = map[HardeningReadKind]string{
	HardeningReadRepo:                       "/repos/%s/%s",
	HardeningReadActionsWorkflowPermissions: "/repos/%s/%s/actions/permissions/workflow",
	HardeningReadActionsForkPRApproval:      "/repos/%s/%s/actions/permissions/fork-pr-contributor-approval",
	HardeningReadActionsPrivateForkPR:       "/repos/%s/%s/actions/permissions/fork-pr-workflows-private-repos",
	HardeningReadVulnerabilityReporting:     "/repos/%s/%s/private-vulnerability-reporting",
}

// RepoHardeningRead implements op 40 on GitHub: kind is validated against the closed
// vocabulary before any request exists, so an unknown kind emits ZERO requests, and a
// GitLab kind (`project`, `protected-branches`, …) is refused BY NAME with zero requests —
// the symmetric twin of the GitLab backend's refusal of the GitHub kinds. Every kind
// but `rulesets` is one fixed GET; `rulesets` performs the list→detail walk and returns the
// ARRAY of detail documents (hardeningRulesets).
func (g *GitHubForge) RepoHardeningRead(repo ForgeRepo, kind HardeningReadKind) (json.RawMessage, error) {
	if _, err := ValidateHardeningReadKind(string(kind)); err != nil {
		return nil, err
	}
	if err := refuseHardeningKindForForge(ForgeGitHub, kind); err != nil {
		return nil, err
	}
	if kind == HardeningReadRulesets {
		return g.hardeningRulesets(repo)
	}
	tmpl, ok := hardeningGithubPaths[kind]
	if !ok {
		// Unreachable: ValidateHardeningReadKind above already refused anything not in
		// hardeningReadKinds, and every entry of that slice is handled here or above. Kept as
		// could-not-check, never a panic — a resolver that cannot name a mapping fails closed.
		return nil, Unverifiable(fmt.Sprintf(
			"RepoHardeningRead: kind %q passed validation but has no GitHub path mapping", kind), nil)
	}
	return g.hardeningGET(fmt.Sprintf(tmpl, repo.Owner, repo.Name))
}

// hardeningGET performs one GET and returns the raw response body unparsed — op 40 hands the
// document back as-is so the CALLER'S OWN field selector (repohardenguard's checklist, never
// this package) decides what inside it matters.
func (g *GitHubForge) hardeningGET(path string) (json.RawMessage, error) {
	var raw json.RawMessage
	if err := g.doJSON(http.MethodGet, path, nil, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// hardeningRulesets performs the ONE two-hop kind: GET the ruleset list (which deliberately
// omits `rules`/`bypass_actors`), then GET each entry's own detail by id, and returns the
// ARRAY of detail documents. The hop lives here, once, rather than being repeated by every
// caller that wants a named ruleset's field — repohardenguard's `[name=X].field` selector
// resolves inside the returned array.
func (g *GitHubForge) hardeningRulesets(repo ForgeRepo) (json.RawMessage, error) {
	listPath := fmt.Sprintf("/repos/%s/%s/rulesets", repo.Owner, repo.Name)
	var list []struct {
		ID int64 `json:"id"`
	}
	if err := g.doJSON(http.MethodGet, listPath, nil, &list); err != nil {
		return nil, err
	}
	details := make([]json.RawMessage, 0, len(list))
	for _, rs := range list {
		detailPath := fmt.Sprintf("/repos/%s/%s/rulesets/%d", repo.Owner, repo.Name, rs.ID)
		var d json.RawMessage
		if err := g.doJSON(http.MethodGet, detailPath, nil, &d); err != nil {
			return nil, err
		}
		details = append(details, d)
	}
	return json.Marshal(details)
}

// --- Merge-hold marker thread (the forge-gitlab merge-hold brief) ---
//
// GitHub's server-side twin of this control is branch protection's required reviewer-App
// review, already stronger than a discussion-thread hold — so every op here is a typed
// not-applicable, and none issues a request.

// ReadMergeHold returns MergeHoldNotApplicable — GitHub's gate is branch protection, not a
// discussion thread.
func (g *GitHubForge) ReadMergeHold(repo ForgeRepo, number int) (*MergeHold, error) {
	return &MergeHold{State: MergeHoldNotApplicable}, nil
}

// OpenMergeHold returns ErrMergeHoldNotApplicable — there is no hold to open on GitHub.
func (g *GitHubForge) OpenMergeHold(repo ForgeRepo, number int) (string, error) {
	return "", ErrMergeHoldNotApplicable
}

// SetMergeHold returns ErrMergeHoldNotApplicable — there is no hold to release or re-arm on
// GitHub.
func (g *GitHubForge) SetMergeHold(repo ForgeRepo, number int, in MergeHoldUpdate) error {
	return ErrMergeHoldNotApplicable
}

// --- File content (read / write on a branch) ---

// ghContentsWire is the Contents-API read shape (only the fields consumed). `content` is
// base64 with the API's own 60-column line wrapping, stripped before decoding.
type ghContentsWire struct {
	SHA      string `json:"sha"`
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
	// Type and Path say what the response describes. A symbolic link whose target is a
	// file in the repository is served as that target (type "file", the target's path);
	// any other link is served as itself (type "symlink", no content), a submodule as
	// type "submodule". Read by ghContentsKind.
	Type string `json:"type"`
	Path string `json:"path"`
}

// ghKindBlobProven is ghContentsKind's answer for a response whose served bytes are shown
// to be the served blob. It is NOT a FileContent.Kind and never leaves ReadFile: the blob
// proof cannot tell a regular file from a symbolic link whose target holds exactly the
// link's own text, so ReadFile settles it from the tree entry's mode (ghTreeEntryKind).
const ghKindBlobProven = "blob-proven"

// ghContentsKind maps one Contents-API read of file onto FileContent.Kind, except that it
// never answers FileKindRegular: only the tree entry's mode proves that. content is the
// decoded body the caller will hand on.
//
// The endpoint is not a record of the entry's own bytes, so a candidate regular file is
// reported (ghKindBlobProven) only when the response PROVES the bytes are the entry's blob:
// type "file", base64-encoded, and the git blob hash of the decoded content equal to the
// served `sha`. Two real responses fail that proof and are FileKindUnproven: a symbolic link
// to a file (served as the target's bytes under the requested path, with the link's own
// blob sha) and a file the endpoint serves without its content (a large file arrives with
// encoding "none" and an empty body, which would read as an empty regular file). A link
// served under a different path than the one requested is still FileKindSymlink. "" when
// the response names no type.
func ghContentsKind(w ghContentsWire, file string, content []byte) string {
	switch w.Type {
	case "":
		return ""
	case "file":
		if w.Path == "" {
			return ""
		}
		if strings.Trim(w.Path, "/") != strings.Trim(file, "/") {
			return FileKindSymlink
		}
		if w.Encoding != "base64" || !gitBlobMatches(w.SHA, content) {
			return FileKindUnproven
		}
		return ghKindBlobProven
	case "symlink":
		return FileKindSymlink
	case "submodule":
		return FileKindSubmodule
	default:
		return w.Type
	}
}

// ghFileEntryQuery reads one path's tree entry (mode and object id) at a revision. Commit.file
// is the same entry lookup the evidence-landing snapshot uses; a tag name resolves to a tag
// object first, so the tag's own commit is read through it. Any other object is no entry.
const ghFileEntryQuery = `query FileEntryMode($owner:String!,$name:String!,$rev:String!,$file:String!){
 repository(owner:$owner,name:$name){
  object(expression:$rev){__typename
   ... on Commit{file(path:$file){mode oid}}
   ... on Tag{target{__typename ... on Commit{file(path:$file){mode oid}}}}
  }
 }
}`

// The git tree-entry modes, as GitHub's TreeEntry.mode serves them (the octal value as an
// integer).
const (
	gitModeRegular    = 0o100644
	gitModeExecutable = 0o100755
	gitModeSymlink    = 0o120000
	gitModeGitlink    = 0o160000
)

// ghTreeEntryKind settles a blob-proven Contents-API read from the tree entry at the same ref
// (#3149). The Contents API cannot tell a regular file from a symbolic link whose target holds
// exactly the link's own text: both serve bytes that hash to the served sha. The entry's mode
// can. The entry must also be the blob the Contents API served (oid == sha), so a ref that
// moved between the two reads describes one entry, never two.
//
// FileKindRegular only for a regular or executable file mode on that blob; FileKindSymlink /
// FileKindSubmodule for those modes. Anything else is FileKindUnproven, and so is a lookup
// that fails or answers incompletely: the content stays readable to a caller that does not
// need the kind, while one that needs a plain record treats the read as could-not-check, as
// it does any unproven read. It never fails the ReadFile.
func (g *GitHubForge) ghTreeEntryKind(repo ForgeRepo, ref, file, sha string) string {
	rev := ref
	if rev == "" {
		// The Contents API reads the default branch when no ref is given; HEAD is the same
		// branch to the GraphQL revision parser.
		rev = "HEAD"
	}
	type entry struct {
		Mode *int
		OID  string
	}
	var env struct {
		Data struct {
			Repository *struct {
				Object *struct {
					Typename string `json:"__typename"`
					File     *entry
					Target   *struct {
						Typename string `json:"__typename"`
						File     *entry
					}
				}
			}
		}
		Errors []json.RawMessage
	}
	in := map[string]any{"query": ghFileEntryQuery, "variables": map[string]any{
		"owner": repo.Owner, "name": repo.Name, "rev": rev, "file": strings.Trim(file, "/"),
	}}
	if err := g.doJSON(http.MethodPost, "/graphql", in, &env); err != nil || len(env.Errors) > 0 {
		return FileKindUnproven
	}
	r := env.Data.Repository
	if r == nil || r.Object == nil {
		return FileKindUnproven
	}
	var e *entry
	switch {
	case r.Object.Typename == "Commit":
		e = r.Object.File
	case r.Object.Typename == "Tag" && r.Object.Target != nil && r.Object.Target.Typename == "Commit":
		e = r.Object.Target.File
	}
	if e == nil || e.Mode == nil || e.OID == "" || !strings.EqualFold(e.OID, sha) {
		return FileKindUnproven
	}
	switch *e.Mode {
	case gitModeRegular, gitModeExecutable:
		return FileKindRegular
	case gitModeSymlink:
		return FileKindSymlink
	case gitModeGitlink:
		return FileKindSubmodule
	default:
		return FileKindUnproven
	}
}

// gitBlobMatches reports whether content hashes, as a git blob, to the object id sha: the
// object id of a blob is the hash of "blob <len>\x00" followed by its bytes (SHA-1, or
// SHA-256 in a repository of that object format, told apart by the id's length).
func gitBlobMatches(sha string, content []byte) bool {
	var sum []byte
	hdr := fmt.Sprintf("blob %d\x00", len(content))
	switch len(sha) {
	case 40:
		h := sha1.New()
		h.Write([]byte(hdr))
		h.Write(content)
		sum = h.Sum(nil)
	case 64:
		h := sha256.New()
		h.Write([]byte(hdr))
		h.Write(content)
		sum = h.Sum(nil)
	default:
		return false
	}
	return strings.EqualFold(hex.EncodeToString(sum), sha)
}

// ghContentsCommitWire is the Contents-API write response: the new blob sha under `content`
// and the git author the created commit carries under `commit.author` (for an App-token write,
// the App's bot — the identity an Evidence commit is supposed to have).
type ghContentsCommitWire struct {
	Content struct {
		SHA string `json:"sha"`
	} `json:"content"`
	Commit struct {
		SHA    string `json:"sha"`
		Author struct {
			Name  string `json:"name"`
			Email string `json:"email"`
		} `json:"author"`
	} `json:"commit"`
}

// stripBase64Whitespace removes the newlines GitHub wraps base64 content at (every 60 cols),
// which StdEncoding.DecodeString does not tolerate.
func stripBase64Whitespace(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', ' ', '\t':
			return -1
		}
		return r
	}, s)
}

// ghBlobBytes reads the blob with object id oid through the git blobs API, which serves
// blobs the Contents API leaves out for size. ok is true only when the answer names oid, is
// base64-served and its decoded bytes hash to oid as a git blob; any failed or unproven read
// is ok false, so the caller's read stays unproven and never becomes an empty file.
func (g *GitHubForge) ghBlobBytes(repo ForgeRepo, oid string) ([]byte, bool) {
	if len(oid) != 40 && len(oid) != 64 {
		return nil, false
	}
	if _, err := hex.DecodeString(oid); err != nil {
		return nil, false
	}
	var w struct {
		SHA      string `json:"sha"`
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := g.doJSON(http.MethodGet, fmt.Sprintf("/repos/%s/%s/git/blobs/%s", repo.Owner, repo.Name, oid), nil, &w); err != nil {
		return nil, false
	}
	if w.Encoding != "base64" || !strings.EqualFold(w.SHA, oid) {
		return nil, false
	}
	b, err := base64.StdEncoding.DecodeString(stripBase64Whitespace(w.Content))
	if err != nil || !gitBlobMatches(oid, b) {
		return nil, false
	}
	return b, true
}

// ReadFile reads a file's content at a ref via the Contents API. A 404 propagates as a
// *ForgeAPIError (IsForgeNotFound true) so a caller can distinguish "absent" from "unreadable".
// A read whose bytes are shown to be the served blob costs one more request, the tree-entry
// lookup that decides whether it is a regular file (ghTreeEntryKind); a file served with its
// content left out for size costs one more again, the blob read (ghBlobBytes).
func (g *GitHubForge) ReadFile(repo ForgeRepo, in ReadFileInput) (*FileContent, error) {
	path := fmt.Sprintf("/repos/%s/%s/contents/%s?ref=%s",
		repo.Owner, repo.Name, in.File, url.QueryEscape(in.Ref))
	var w ghContentsWire
	if err := g.doJSON(http.MethodGet, path, nil, &w); err != nil {
		return nil, err
	}
	if w.SHA == "" {
		return nil, Unverifiable(fmt.Sprintf("empty sha in contents response for %s@%s", in.File, in.Ref), nil)
	}
	decoded, derr := base64.StdEncoding.DecodeString(stripBase64Whitespace(w.Content))
	if derr != nil {
		return nil, Unverifiable("cannot decode base64 content for "+in.File, derr)
	}
	if w.Type == "file" && w.Encoding == "none" && w.Content == "" && strings.Trim(w.Path, "/") == strings.Trim(in.File, "/") {
		// The Contents API leaves out the content of a file over its size limit (#7933).
		// Read the served blob itself; its bytes stand in only when proven to be that blob.
		if b, ok := g.ghBlobBytes(repo, w.SHA); ok {
			decoded, w.Encoding = b, "base64"
		}
	}
	kind := ghContentsKind(w, in.File, decoded)
	if kind == ghKindBlobProven {
		kind = g.ghTreeEntryKind(repo, in.Ref, in.File, w.SHA)
	}
	return &FileContent{Content: decoded, SHA: w.SHA, Exists: true, Kind: kind}, nil
}

// cutStartBranch honours WriteFileInput.StartBranch: when branch does not exist it is created
// at start's head. The Contents API has no inline form, so this is a ref create ahead of the
// write; a write refused afterwards leaves a branch with no commit of its own, which the next
// attempt reuses. An existing branch is left exactly where it is.
func (g *GitHubForge) cutStartBranch(repo ForgeRepo, branch, start string) error {
	name := strings.TrimPrefix(branch, "refs/heads/")
	exists, err := g.RefExists(repo, "heads/"+name)
	if err != nil || exists {
		return err
	}
	head, err := g.branchHead(repo, start)
	if err != nil {
		return err
	}
	return g.doJSON(http.MethodPost, fmt.Sprintf("/repos/%s/%s/git/refs", repo.Owner, repo.Name),
		map[string]string{"ref": "refs/heads/" + name, "sha": head}, nil)
}

// WriteFile writes a file's whole content on a branch via the Contents API, as the minted
// (App) identity. GitHub's default branch is directly writable by the verifier App — the
// direct-main carve-out — so this backend never returns the DefaultBranchNotWritable sentinel:
// a caller that must keep a write off the default branch names another Branch itself, with
// StartBranch, which is cut first (cutStartBranch). The idempotency read and the append-only
// shrink guard are folded in per WriteFileInput.
func (g *GitHubForge) WriteFile(repo ForgeRepo, in WriteFileInput) (*WriteFileResult, error) {
	if in.StartBranch != "" {
		if err := g.cutStartBranch(repo, in.Branch, in.StartBranch); err != nil {
			return nil, err
		}
		// Branch exists now; the paired and pinned writes below refuse a StartBranch.
		in.StartBranch = ""
	}
	cur, rerr := g.ReadFile(repo, ReadFileInput{File: in.File, Ref: in.Branch})
	if rerr != nil {
		if !IsForgeNotFound(rerr) {
			return nil, rerr
		}
		// Absent on the branch → this is a create.
	} else if cur == nil || !cur.Exists {
		cur = nil
	} else {
		// The idempotency and shrink checks below compare against this read, so it must be
		// the entry's own bytes: a file served with its content left out (over the Contents
		// API's size limit) reads as empty, and a link as its target's bytes or as nothing.
		// Writing over such an entry is could-not-check, never a write judged against an
		// empty or foreign base (S-2266-8).
		if cur.Kind != FileKindRegular {
			held := cur.Kind
			if held == "" {
				held = "an entry the read did not type"
			}
			return nil, Unverifiable(fmt.Sprintf(
				"refusing to write %s on %s: the branch holds it as %s, not a plain file whose served bytes are shown to be its own blob, so the write cannot be checked against it",
				in.File, in.Branch, held), nil)
		}
	}
	return g.writeEvidenceFileFromSnapshot(repo, in, cur)
}

// writeEvidenceFileFromSnapshot shares all native write checks and the Contents
// request with a publication snapshot. The server compares the supplied blob SHA;
// a create omits SHA, which GitHub refuses if the path has appeared meanwhile.
func (g *GitHubForge) writeEvidenceFileFromSnapshot(repo ForgeRepo, in WriteFileInput, prior *FileContent) (*WriteFileResult, error) {
	res := &WriteFileResult{}
	var priorSHA string
	var priorContent []byte
	exists := prior != nil && prior.Exists
	if exists {
		priorSHA, priorContent = prior.SHA, prior.Content
	}

	// Conditional write (see WriteFileInput.ExpectedSHA): refuse when the file is no longer the
	// blob the caller judged against. The PUT below then cites priorSHA — equal to ExpectedSHA
	// here — so a change landing after this fetch is a 409 from the Contents API, not an
	// overwrite.
	if err := expectedSHAPrecondition(in, exists, priorSHA); err != nil {
		return nil, err
	}
	if in.Delete {
		// A removal is only ever the pinned, conditional commit: the file must be the exact
		// blob the caller judged (ExpectedSHA) on the exact tree it judged (ExpectedHead).
		if !exists || in.ExpectedSHA == "" || in.ExpectedHead == "" || len(in.Content) != 0 || len(in.Companions) != 0 || in.AppendOnly || in.ExpectAbsent {
			return nil, Refused(fmt.Sprintf(
				"refusing to remove %s on %s: a removal must name an existing file, its content id and the branch head it was judged on, and carry no content or companions",
				in.File, in.Branch))
		}
		return g.writePinnedEvidence(repo, in, in.ExpectedHead, nil, res)
	}

	if in.AppendOnly {
		res.PriorRows = forgeRowCount(priorContent)
		res.Rows = forgeRowCount(in.Content)
	}

	// Idempotency: byte-identical content already on the branch is a noop, no write.
	if exists && bytes.Equal(priorContent, in.Content) {
		res.ContentID = ContentID(priorSHA)
		return res, nil
	}

	// Append-only shrink guard, refused post-fetch (see WriteFileInput.AppendOnly).
	if in.AppendOnly && !in.AllowShrink && exists && res.Rows < res.PriorRows {
		return nil, Refused(fmt.Sprintf(
			"refusing an append-only write to %s on %s that would SHRINK it from %d to %d row(s) — "+
				"almost always a stale-base or wrong-file write; pass AllowShrink when the reduction is intended",
			in.File, in.Branch, res.PriorRows, res.Rows))
	}

	if len(in.Companions) > 0 {
		return g.writePairedEvidence(repo, in, exists, priorSHA, res)
	}
	if in.ExpectedHead != "" {
		return g.writePinnedEvidence(repo, in, in.ExpectedHead, nil, res)
	}
	body := map[string]any{
		"message": in.Message,
		"content": base64.StdEncoding.EncodeToString(in.Content),
		"branch":  in.Branch,
	}
	if priorSHA != "" {
		body["sha"] = priorSHA
	}
	var w ghContentsCommitWire
	path := fmt.Sprintf("/repos/%s/%s/contents/%s", repo.Owner, repo.Name, in.File)
	if err := g.doJSON(http.MethodPut, path, body, &w); err != nil {
		return nil, err
	}
	res.Changed = true
	res.ContentID = ContentID(w.Content.SHA)
	res.CommitSHA = CommitSHA(w.Commit.SHA)
	res.Author = w.Commit.Author.Name
	return res, nil
}

// --- Identity / transport ---

// PushTransportHint returns GitHub's push-transport shape: an App installation token
// authenticates an https push as the username "x-access-token", supplied via an inline
// credential.helper reading the token file — never a token-in-URL (classifier-blocked, and
// it leaks the secret into argv/reflog). Pure function, no network call.
func (g *GitHubForge) PushTransportHint(repo ForgeRepo) PushTransport {
	return PushTransport{
		RemoteHost:    "github.com",
		TokenUsername: "x-access-token",
		CredentialHelperHint: "supply the token via an inline credential.helper that reads the 0600 token " +
			"file; never embed it in the remote URL",
	}
}

// --- Run and gate-approval (forge-neutral brief 14) ---

// ghRunCorrelationAttempts / ghRunCorrelationWait bound RunWorkflow's created-run lookup. The
// dispatch endpoint answers before the run is listed, so the first list read can legitimately
// come back empty; a small, fixed number of reads spaced a few seconds apart covers that lag
// without becoming a poll loop. Exhausting them is a could-not-check naming the dispatch that
// WAS accepted — never a guessed run.
const (
	ghRunCorrelationAttempts = 5
	ghRunCorrelationWait     = 3 * time.Second
)

// ghRunApprovalComment is the fixed review comment GitHub's pending_deployments approval
// requires. It is not caller-supplied, so the approval carries no free text a caller controls.
const ghRunApprovalComment = "Approved by deskrun under the roster-bound run credential."

// ghWorkflowFileRe is the shape of a workflow FILE name: one path segment ending .yml/.yaml.
var ghWorkflowFileRe = lazyRegexp(`^[A-Za-z0-9][A-Za-z0-9._-]*\.ya?ml$`)

// validateGitHubWorkflow accepts a workflow file name ("release.yml") or a numeric workflow
// id, and refuses anything else BEFORE a request exists — the workflow is interpolated into a
// path, so a separator or traversal would address a different endpoint.
func validateGitHubWorkflow(w string) (string, error) {
	w = strings.TrimSpace(w)
	if ghWorkflowFileRe.MatchString(w) && !strings.Contains(w, "..") {
		return w, nil
	}
	if n, err := strconv.ParseInt(w, 10, 64); err == nil && n > 0 && strconv.FormatInt(n, 10) == w {
		return w, nil
	}
	return "", Unverifiable(fmt.Sprintf("could-not-check: workflow %q is neither a workflow file name "+
		"(one segment ending .yml/.yaml) nor a numeric workflow id — refusing before any request", StripControl(w)), nil)
}

func (g *GitHubForge) clock() time.Time {
	if g.now != nil {
		return g.now()
	}
	return time.Now()
}

func (g *GitHubForge) wait(d time.Duration) {
	if g.sleep != nil {
		g.sleep(d)
		return
	}
	time.Sleep(d)
}

// ghRunWire is the subset of a workflow run the correlation and status reads consume.
type ghRunWire struct {
	ID         int64     `json:"id"`
	HTMLURL    string    `json:"html_url"`
	Event      string    `json:"event"`
	HeadBranch string    `json:"head_branch"`
	Status     string    `json:"status"`
	Conclusion *string   `json:"conclusion"`
	CreatedAt  time.Time `json:"created_at"`
	Actor      struct {
		Login string `json:"login"`
	} `json:"actor"`
}

// RunWorkflow dispatches a workflow (`POST /repos/{o}/{r}/actions/workflows/{wf}/dispatches`)
// and resolves the run it created. The dispatch answers 204 with no body, so the run is found
// by listing the workflow's runs (`GET …/actions/workflows/{wf}/runs`) narrowed to
// event=workflow_dispatch, the ref, the actor (when the caller named one) and created-at at or
// after a floor taken BEFORE the dispatch — never after, so a slow list read cannot miss the
// very run it just created. Exactly one match is the answer; two or more is a could-not-check
// REFUSAL naming them (two dispatches raced inside the window, and picking the newest would
// hand the caller a run it may not have started).
func (g *GitHubForge) RunWorkflow(repo ForgeRepo, in RunWorkflowInput) (RunRef, error) {
	wf, err := validateGitHubWorkflow(in.Workflow)
	if err != nil {
		return RunRef{}, err
	}
	ref, err := validateRunRef(in.Ref)
	if err != nil {
		return RunRef{}, err
	}
	if err := validateRunInputs(in.Inputs); err != nil {
		return RunRef{}, err
	}
	// Refuse an unminted token before the floor is even taken: nothing below may run without
	// the explicitly minted credential (restClient's refusal, the backend layer).
	if _, err := g.restClient(); err != nil {
		return RunRef{}, err
	}
	floor := g.clock().UTC().Truncate(time.Second)
	body := map[string]any{"ref": ref}
	if len(in.Inputs) > 0 {
		body["inputs"] = in.Inputs
	}
	dispatchPath := fmt.Sprintf("/repos/%s/%s/actions/workflows/%s/dispatches", repo.Owner, repo.Name, url.PathEscape(wf))
	if err := g.doJSON(http.MethodPost, dispatchPath, body, nil); err != nil {
		return RunRef{}, err
	}

	q := url.Values{}
	q.Set("event", "workflow_dispatch")
	q.Set("branch", ref)
	q.Set("created", ">="+floor.Format(time.RFC3339))
	q.Set("per_page", "100")
	actor := strings.TrimSpace(in.Actor)
	if actor != "" {
		q.Set("actor", actor)
	}
	listPath := fmt.Sprintf("/repos/%s/%s/actions/workflows/%s/runs?%s", repo.Owner, repo.Name, url.PathEscape(wf), q.Encode())
	for attempt := 0; attempt < ghRunCorrelationAttempts; attempt++ {
		if attempt > 0 {
			g.wait(ghRunCorrelationWait)
		}
		var page struct {
			TotalCount   int         `json:"total_count"`
			WorkflowRuns []ghRunWire `json:"workflow_runs"`
		}
		if lerr := g.doJSON(http.MethodGet, listPath, nil, &page); lerr != nil {
			return RunRef{}, Unverifiable(fmt.Sprintf(
				"could-not-check: the dispatch of %s on %s WAS accepted, but the follow-up read that resolves "+
					"the created run failed — do not re-dispatch blindly; find the run in the repo's Actions tab",
				wf, repo.Slug()), lerr)
		}
		var hits []ghRunWire
		for _, r := range page.WorkflowRuns {
			if r.Event != "workflow_dispatch" || r.HeadBranch != ref || r.CreatedAt.Before(floor) {
				continue
			}
			if actor != "" && !strings.EqualFold(r.Actor.Login, actor) {
				continue
			}
			hits = append(hits, r)
		}
		if len(hits) > 1 || page.TotalCount > len(page.WorkflowRuns) && len(hits) > 0 {
			ids := make([]string, 0, len(hits))
			for _, h := range hits {
				ids = append(ids, strconv.FormatInt(h.ID, 10))
			}
			return RunRef{}, Unverifiable(fmt.Sprintf(
				"could-not-check: ambiguous run correlation — the dispatch of %s on %s@%s WAS accepted, but %d runs "+
					"(ids %s; the forge reports %d in the window) match the correlation key (workflow, "+
					"event=workflow_dispatch, ref, actor %q, created at or after %s). Refusing to guess which one this "+
					"dispatch created — a newest-first pick could hand back a run another caller started",
				wf, repo.Slug(), ref, len(hits), strings.Join(ids, ", "), page.TotalCount, actor, floor.Format(time.RFC3339)), nil)
		}
		if len(hits) == 1 {
			return RunRef{ID: strconv.FormatInt(hits[0].ID, 10), URL: hits[0].HTMLURL}, nil
		}
	}
	return RunRef{}, Unverifiable(fmt.Sprintf(
		"could-not-check: the dispatch of %s on %s@%s WAS accepted, but no run matching the correlation key "+
			"(event=workflow_dispatch, ref, actor %q, created at or after %s) appeared after %d reads — do not "+
			"re-dispatch blindly; find the run in the repo's Actions tab",
		wf, repo.Slug(), ref, actor, floor.Format(time.RFC3339), ghRunCorrelationAttempts), nil)
}

// ghPendingDeploymentWire is one entry of a run's pending_deployments read.
type ghPendingDeploymentWire struct {
	Environment struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"environment"`
	CurrentUserCanApprove bool `json:"current_user_can_approve"`
}

// ApproveGate approves ONE pending deployment environment on a workflow run. GitHub's
// approval takes environment IDS, not a name, so the run's pending deployments are read first
// (`GET …/actions/runs/{id}/pending_deployments`) and the named gate is resolved against
// them. A name matching none is a could-not-check REFUSAL naming the run and the gate — never
// an approval of whichever environment happened to be pending — and a matched environment the
// credential may not approve is refused before the write rather than left to fail at it.
// Only then is `POST …/pending_deployments` sent, with that one id and state "approved".
// GitHub has one gate shape; a GitLab-only shape is refused by name with zero requests.
//
// WHAT THIS MEANS UNDER AN APP CREDENTIAL. The approval endpoint needs the "Deployments: write"
// permission (not "Actions: write", which covers the dispatch), and GitHub lets only an
// environment's REQUIRED REVIEWERS approve — which are users or teams, never an App. So under
// the release-runner App the forge answers current_user_can_approve=false for a
// required-reviewer gate, and this op takes the could-not-check arm: `deskrun approve` on
// GitHub is a documented could-not-check under the App credential (pinned by the
// approve_gate_credential_cannot_approve golden). Whether that arm ships is the ratifying
// human's decision on the brief's decision issue, not this code's.
func (g *GitHubForge) ApproveGate(repo ForgeRepo, run RunRef, in ApproveGateInput) error {
	id, err := ValidateRunID(run)
	if err != nil {
		return err
	}
	gate, err := validateGateName(in.Gate)
	if err != nil {
		return err
	}
	if in.Shape != "" && in.Shape != GateShapeEnvironment {
		return Unverifiable(fmt.Sprintf("could-not-check: GitHub has no %q gate shape — a GitHub deployment gate is "+
			"a %q (pending deployment) approval; refusing rather than approving something else", in.Shape, GateShapeEnvironment), nil)
	}
	path := fmt.Sprintf("/repos/%s/%s/actions/runs/%d/pending_deployments", repo.Owner, repo.Name, id)
	var pending []ghPendingDeploymentWire
	if err := g.doJSON(http.MethodGet, path, nil, &pending); err != nil {
		return err
	}
	var match []ghPendingDeploymentWire
	names := make([]string, 0, len(pending))
	for _, p := range pending {
		names = append(names, p.Environment.Name)
		if p.Environment.Name == gate {
			match = append(match, p)
		}
	}
	if len(match) != 1 {
		return Unverifiable(fmt.Sprintf(
			"could-not-check: run %d on %s is not waiting on a gate named %q (it is waiting on: %s) — "+
				"refusing to approve a different pending environment", id, repo.Slug(), gate, quotedList(names)), nil)
	}
	if !match[0].CurrentUserCanApprove {
		return Unverifiable(fmt.Sprintf(
			"could-not-check: run %d on %s is waiting on %q, but the forge reports this credential may not approve it — "+
				"nothing was written. GitHub lets only an environment's required reviewers approve, and required reviewers "+
				"are users or teams, so an App credential cannot pass this gate", id, repo.Slug(), gate), nil)
	}
	return g.doJSON(http.MethodPost, path, map[string]any{
		"environment_ids": []int64{match[0].Environment.ID},
		"state":           "approved",
		"comment":         ghRunApprovalComment,
	}, nil)
}

// RunStatus reads one workflow run (`GET /repos/{o}/{r}/actions/runs/{id}`) and maps its
// status into the forge-neutral vocabulary. GitHub's queued/requested/pending all read as
// queued; waiting (a deployment gate) stays waiting. A status the mapping does not know is
// could-not-check rather than rounded to a known one.
func (g *GitHubForge) RunStatus(repo ForgeRepo, run RunRef) (*RunState, error) {
	id, err := ValidateRunID(run)
	if err != nil {
		return nil, err
	}
	var w ghRunWire
	path := fmt.Sprintf("/repos/%s/%s/actions/runs/%d", repo.Owner, repo.Name, id)
	if err := g.doJSON(http.MethodGet, path, nil, &w); err != nil {
		return nil, err
	}
	st := &RunState{URL: w.HTMLURL}
	switch w.Status {
	case "queued", "requested", "pending":
		st.Status = RunStatusQueued
	case "in_progress":
		st.Status = RunStatusInProgress
	case "waiting", "action_required":
		st.Status = RunStatusWaiting
	case "completed":
		st.Status = RunStatusCompleted
		if w.Conclusion != nil {
			st.Conclusion = *w.Conclusion
		}
	default:
		return nil, Unverifiable(fmt.Sprintf("could-not-check: run %d on %s reports status %q, which this mapping "+
			"does not know — not rounded to a known state", id, repo.Slug(), StripControl(w.Status)), nil)
	}
	return st, nil
}

// RunLog reads one run's log (`GET /repos/{o}/{r}/actions/runs/{id}/logs`). GitHub answers a
// redirect to a zip archive; the redirect is followed by the HTTP client, and go-gh's transport
// attaches the bearer token only when the target is the API host or a subdomain of it (GitHub
// serves the archive from a separate storage host). The archive is read under a byte cap. Its
// real layout is a top-level whole-job file per job (`0_build.txt`) PLUS a directory per job of
// per-step files (`build/1_Set up job.txt`, the same text split), so ONE RunLogPart is built per
// job: from the whole-job files when the archive has them, else by joining each job directory's
// step files in archive order — never a part per zip entry, which would print every job twice.
// An archive with no log file is a could-not-check, not an empty success. An expired or deleted
// log answers 404 (IsForgeNotFound). Needs only `actions: read`.
func (g *GitHubForge) RunLog(repo ForgeRepo, run RunRef) ([]RunLogPart, error) {
	return g.runLog(repo, run, defaultRunLogBounds)
}

// runLog is RunLog under explicit bounds (production: defaultRunLogBounds).
func (g *GitHubForge) runLog(repo ForgeRepo, run RunRef, lim runLogBounds) ([]RunLogPart, error) {
	id, err := ValidateRunID(run)
	if err != nil {
		return nil, err
	}
	rc, err := g.restClient()
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/repos/%s/%s/actions/runs/%d/logs", repo.Owner, repo.Name, id)
	// The archive keeps its own, larger bound (runLogSink); the transport cap is raised to one
	// byte past it for this request so the sink's own refusal is the one that fires.
	resp, rerr := rc.RequestWithContext(withForgeBodyLimit(context.Background(), lim.archiveCap+1), http.MethodGet, g.baseURL()+path, nil)
	if rerr != nil {
		var he *ghapi.HTTPError
		if errors.As(rerr, &he) {
			return nil, &ForgeAPIError{Status: he.StatusCode, Method: http.MethodGet, Path: path,
				Message: he.Message, RateLimited: ghHTTPErrorRateLimited(he)}
		}
		return nil, Unverifiable(fmt.Sprintf("GET %s failed", path), redactURLQuery(rerr))
	}
	defer resp.Body.Close()
	arc := &runLogSink{limit: lim.archiveCap}
	if _, cerr := io.Copy(arc, resp.Body); cerr != nil {
		if errors.Is(cerr, errRunLogOverRead) {
			return nil, Unverifiable(fmt.Sprintf("could-not-check: the log archive for run %d on %s exceeds %d bytes — "+
				"refusing to read it whole", id, repo.Slug(), lim.archiveCap), nil)
		}
		return nil, Unverifiable(fmt.Sprintf("GET %s response body cut off mid-transfer (%d bytes arrived) — "+
			"refusing to treat a partial log as a complete one", path, arc.n), cerr)
	}
	zr, zerr := zip.NewReader(bytes.NewReader(arc.buf), int64(len(arc.buf)))
	if zerr != nil {
		return nil, Unverifiable(fmt.Sprintf("could-not-check: the log for run %d on %s is not a readable archive", id, repo.Slug()), zerr)
	}
	jobs := githubLogJobs(zr.File)
	if len(jobs) == 0 {
		return nil, Unverifiable(fmt.Sprintf("could-not-check: the log archive for run %d on %s holds no log file, "+
			"so there is no log to read", id, repo.Slug()), nil)
	}
	if len(jobs) > lim.maxParts {
		return nil, Unverifiable(fmt.Sprintf("could-not-check: run %d on %s has more than %d jobs — "+
			"refusing to return a silently shortened log", id, repo.Slug(), lim.maxParts), nil)
	}
	parts := make([]RunLogPart, 0, len(jobs))
	kept := 0
	for _, j := range jobs {
		sink := &runLogSink{limit: lim.readCap, keep: lim.partCap}
		for _, f := range j.files {
			rd, oerr := f.Open()
			if oerr != nil {
				return nil, Unverifiable(fmt.Sprintf("could-not-check: cannot open log file %q of run %d", StripControl(f.Name), id), oerr)
			}
			_, cerr := io.Copy(sink, rd)
			rd.Close()
			if errors.Is(cerr, errRunLogOverRead) {
				return nil, Unverifiable(fmt.Sprintf("could-not-check: the log of job %q in run %d on %s exceeds %d bytes — "+
					"refusing to present a slice of it as its tail", StripControl(j.name), id, repo.Slug(), lim.readCap), nil)
			}
			if cerr != nil {
				return nil, Unverifiable(fmt.Sprintf("could-not-check: cannot read log file %q of run %d", StripControl(f.Name), id), cerr)
			}
		}
		text, trunc := sink.tail()
		if kept += len(text); kept > lim.runCap {
			return nil, Unverifiable(fmt.Sprintf("could-not-check: run %d on %s keeps more than %d bytes of log across its jobs — "+
				"refusing to return a silently shortened run", id, repo.Slug(), lim.runCap), nil)
		}
		parts = append(parts, RunLogPart{Name: j.name, Text: text, Truncated: trunc})
	}
	return parts, nil
}

// redactURLQuery drops the query, fragment and userinfo from a transport error's URL. The log
// download is redirected to a signed archive URL whose query is a short-lived credential, and
// this error text reaches stderr and the audit ledger; the scheme, host and path still name
// where the read failed.
func redactURLQuery(err error) error {
	var ue *url.Error
	if !errors.As(err, &ue) {
		return err
	}
	u, perr := url.Parse(ue.URL)
	if perr != nil {
		return &url.Error{Op: ue.Op, URL: "(an unparseable URL, withheld)", Err: ue.Err}
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = nil, "", false, "", ""
	return &url.Error{Op: ue.Op, URL: u.String(), Err: ue.Err}
}

// githubLogJob is one job of a run-log archive and the entries its text is read from.
type githubLogJob struct {
	name  string
	files []*zip.File
}

// githubLogJobs groups a run-log archive's entries into jobs: each top-level file
// (`<n>_<job>.txt`) is one job's whole log, and each top-level directory is one job whose step
// files are joined. A directory is dropped only when a whole file names the SAME job, so a job
// the archive carries only as steps is still a part when other jobs have whole files. Whole-file
// jobs come first, in archive order, then the step-only jobs, in archive order. Directory entries
// carry no text and are skipped.
func githubLogJobs(files []*zip.File) []*githubLogJob {
	var whole, steps []*githubLogJob
	byDir := map[string]*githubLogJob{}
	for _, f := range files {
		if f.FileInfo().IsDir() {
			continue
		}
		dir, _, nested := strings.Cut(f.Name, "/")
		if !nested {
			whole = append(whole, &githubLogJob{name: f.Name, files: []*zip.File{f}})
			continue
		}
		j := byDir[dir]
		if j == nil {
			j = &githubLogJob{name: dir}
			byDir[dir] = j
			steps = append(steps, j)
		}
		j.files = append(j.files, f)
	}
	covered := map[string]bool{}
	for _, w := range whole {
		covered[githubWholeLogJob(w.name)] = true
	}
	out := whole
	for _, j := range steps {
		if !covered[j.name] {
			out = append(out, j)
		}
	}
	return out
}

// githubWholeLogJob is the job a whole-log file names: `3_build.txt` and `build.txt` both name
// `build`. A name without the `.txt` suffix names itself, so it covers no step directory.
func githubWholeLogJob(file string) string {
	job, ok := strings.CutSuffix(file, ".txt")
	if !ok {
		return file
	}
	if n, rest, cut := strings.Cut(job, "_"); cut && n != "" && rest != "" && strings.Trim(n, "0123456789") == "" {
		return rest
	}
	return job
}

// RetryRun re-runs the failed jobs of one run (`POST …/actions/runs/{id}/rerun-failed-jobs`).
// This is the narrower of GitHub's two rerun endpoints (`…/rerun` re-runs every job, including
// ones that passed), chosen because a retry's purpose is to recover the failed work. Needs
// `actions: write`, so the caller holds the roster-bound run credential.
func (g *GitHubForge) RetryRun(repo ForgeRepo, run RunRef) error {
	id, err := ValidateRunID(run)
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/repos/%s/%s/actions/runs/%d/rerun-failed-jobs", repo.Owner, repo.Name, id)
	return g.doJSON(http.MethodPost, path, nil, nil)
}

// quotedList renders names for a refusal message; an empty list reads "nothing".
func quotedList(names []string) string {
	if len(names) == 0 {
		return "nothing"
	}
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = strconv.Quote(StripControl(n))
	}
	return strings.Join(q, ", ")
}

// --- forge-neutral brief 33: ops 55–58 (statusgen's remaining reads) ---

// ghGQLErrorText joins a GraphQL response's top-level error messages.
func ghGQLErrorText(errs []struct {
	Message string `json:"message"`
}) string {
	msgs := make([]string, 0, len(errs))
	for _, e := range errs {
		msgs = append(msgs, e.Message)
	}
	return strings.Join(msgs, "; ")
}

// ghListIssuesQuery is op 55's read: GraphQL's `repository.issues` connection, which lists
// ISSUES and never pull requests, so the page ceiling is spent on issues only (the REST
// /issues endpoint returns changes too and would spend the ceiling on entries the read then
// drops). `$states` and `$labels` are typed variables — the label is never spliced into the
// query text — and a null `$labels` is no label filter.
const ghListIssuesQuery = `query($owner:String!,$name:String!,$first:Int!,$after:String,$states:[IssueState!],$labels:[String!]){repository(owner:$owner,name:$name){issues(states:$states,labels:$labels,first:$first,after:$after,orderBy:{field:CREATED_AT,direction:DESC}){pageInfo{hasNextPage endCursor} nodes{number title state createdAt closedAt url labels(first:100){nodes{name} pageInfo{hasNextPage}} author{login __typename ...on User{databaseId} ...on Bot{databaseId}}}}}}`

// ghIssueStates maps a validated IssueListQuery.State onto GraphQL's IssueState list.
func ghIssueStates(state string) []string {
	switch state {
	case IssueStateOpen:
		return []string{"OPEN"}
	case IssueStateClosed:
		return []string{"CLOSED"}
	default:
		return []string{"OPEN", "CLOSED"}
	}
}

// ListIssues is op 55 (forge-neutral brief 33) on GitHub: the issues-only GraphQL connection walked
// under forgeMaxIssuePages pages of forgeIssuePerPage. The ceiling reached with the forge still
// paginating, or an issue whose label connection still paginates, is Incomplete — never a short
// list presented as the whole. Unlike ListOpenIssues it drops nothing: statusgen's issue
// metrics count every issue the forge lists.
func (g *GitHubForge) ListIssues(repo ForgeRepo, in IssueListQuery) (*IssueList, error) {
	if err := in.Validate(); err != nil {
		return nil, err
	}
	var labels any // GraphQL null: no label filter
	if in.Label != "" {
		labels = []string{in.Label}
	}
	out := &IssueList{Issues: []IssueSummary{}, PageCap: forgeMaxIssuePages}
	var after *string
	for page := 1; page <= forgeMaxIssuePages; page++ {
		vars := map[string]any{
			"owner": repo.Owner, "name": repo.Name, "first": forgeIssuePerPage,
			"after": after, "states": ghIssueStates(in.State), "labels": labels,
		}
		var resp struct {
			Data struct {
				Repository *struct {
					Issues struct {
						PageInfo struct {
							HasNextPage bool   `json:"hasNextPage"`
							EndCursor   string `json:"endCursor"`
						} `json:"pageInfo"`
						Nodes []struct {
							Number    int    `json:"number"`
							Title     string `json:"title"`
							State     string `json:"state"`
							CreatedAt string `json:"createdAt"`
							ClosedAt  string `json:"closedAt"`
							URL       string `json:"url"`
							Labels    struct {
								Nodes []struct {
									Name string `json:"name"`
								} `json:"nodes"`
								PageInfo gqlPageInfo `json:"pageInfo"`
							} `json:"labels"`
							Author *gqlActor `json:"author"`
						} `json:"nodes"`
					} `json:"issues"`
				} `json:"repository"`
			} `json:"data"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		body := map[string]any{"query": ghListIssuesQuery, "variables": vars}
		if err := g.doJSON(http.MethodPost, "/graphql", body, &resp); err != nil {
			return nil, err
		}
		if len(resp.Errors) > 0 {
			return nil, Unverifiable("list-issues GraphQL error: "+ghGQLErrorText(resp.Errors), nil)
		}
		if resp.Data.Repository == nil {
			return nil, Unverifiable(fmt.Sprintf("could-not-check: %s resolved no repository for the issue list", repo.Slug()), nil)
		}
		conn := resp.Data.Repository.Issues
		for _, n := range conn.Nodes {
			names := make([]string, 0, len(n.Labels.Nodes))
			for _, l := range n.Labels.Nodes {
				names = append(names, l.Name)
			}
			if n.Labels.PageInfo.HasNextPage {
				// An issue's label set is only partly read: a label filter downstream could
				// miss it, so the list is stated as incomplete.
				out.Incomplete = true
			}
			out.Issues = append(out.Issues, IssueSummary{
				Number: n.Number, Title: n.Title, Author: gqlActorAccount(n.Author),
				Labels: names, CreatedAt: n.CreatedAt, URL: n.URL,
				State: strings.ToLower(n.State), ClosedAt: n.ClosedAt,
			})
		}
		if !conn.PageInfo.HasNextPage {
			return out, nil
		}
		if page == forgeMaxIssuePages || conn.PageInfo.EndCursor == "" {
			// The ceiling (or a next page with no cursor to reach it) with the forge still
			// paginating: the population is larger than what Issues holds.
			out.Incomplete = true
			return out, nil
		}
		cursor := conn.PageInfo.EndCursor
		after = &cursor
	}
	return out, nil
}

// ghIssueStateEventsQuery is op 56's ONE read of an issue: its close/reopen timeline and the
// changes that close it, each connection sized with pageInfo. The Actor interface carries no
// databaseId, so the id is read through the concrete-type fragments.
const issueStatesSelection = `timelineItems(first:100,itemTypes:[CLOSED_EVENT,REOPENED_EVENT]){pageInfo{hasNextPage} nodes{__typename ...on ClosedEvent{createdAt stateReason closer{__typename} actor{login __typename ...on User{databaseId} ...on Bot{databaseId}}} ...on ReopenedEvent{createdAt actor{login __typename ...on User{databaseId} ...on Bot{databaseId}}}}} closedByPullRequestsReferences(first:100,includeClosedPrs:true){pageInfo{hasNextPage} nodes{number state merged repository{nameWithOwner} author{login __typename ...on User{databaseId} ...on Bot{databaseId}}}}`

const ghIssueStateEventsQuery = `query($owner:String!,$name:String!,$number:Int!){repository(owner:$owner,name:$name){issue(number:$number){` + issueStatesSelection + `}}}`

// ghClosedVia reads a close event's closer: null is a close by hand, and a read without the
// field says nothing.
func ghClosedVia(closer json.RawMessage) string {
	if len(closer) == 0 {
		return ""
	}
	var c *struct {
		Typename string `json:"__typename"`
	}
	if json.Unmarshal(closer, &c) != nil {
		return ""
	}
	switch {
	case c == nil:
		return ClosedByHand
	case c.Typename == "Commit":
		return ClosedByCommit
	case c.Typename == "PullRequest":
		return ClosedByChange
	}
	return ClosedByOther
}

// ghClosingMerged reads a closing change's merged state and FAILS CLOSED: true only for
// merged==true with state MERGED, false only for merged==false with state OPEN or CLOSED. A
// null merged, a missing state, or a merged flag that disagrees with the state is unreadable
// (ok=false), which clears the whole result's Complete — never "unmerged".
func ghClosingMerged(merged *bool, state string) (value, ok bool) {
	if merged == nil {
		return false, false
	}
	switch {
	case *merged && state == "MERGED":
		return true, true
	case !*merged && (state == "OPEN" || state == "CLOSED"):
		return false, true
	}
	return false, false
}

type ghIssueStatesWire struct {
	TimelineItems struct {
		PageInfo gqlPageInfo `json:"pageInfo"`
		Nodes    []struct {
			Typename  string          `json:"__typename"`
			CreatedAt string          `json:"createdAt"`
			Actor     *gqlActor       `json:"actor"`
			Reason    string          `json:"stateReason"`
			Closer    json.RawMessage `json:"closer"`
		} `json:"nodes"`
	} `json:"timelineItems"`
	ClosedBy struct {
		PageInfo gqlPageInfo `json:"pageInfo"`
		Nodes    []struct {
			Number     int     `json:"number"`
			State      *string `json:"state"`
			Merged     *bool   `json:"merged"`
			Repository *struct {
				NameWithOwner string `json:"nameWithOwner"`
			} `json:"repository"`
			Author *gqlActor `json:"author"`
		} `json:"nodes"`
	} `json:"closedByPullRequestsReferences"`
}

// IssueStateEvents is op 56 (forge-neutral brief 33) on GitHub.
func (g *GitHubForge) IssueStateEvents(repo ForgeRepo, number int) (*IssueStateHistory, error) {
	var resp struct {
		Data struct {
			Repository *struct {
				Issue *ghIssueStatesWire `json:"issue"`
			} `json:"repository"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	body := map[string]any{"query": ghIssueStateEventsQuery, "variables": map[string]any{
		"owner": repo.Owner, "name": repo.Name, "number": number,
	}}
	if err := g.doJSON(http.MethodPost, "/graphql", body, &resp); err != nil {
		return nil, err
	}
	if len(resp.Errors) > 0 {
		return nil, Unverifiable("issue-state-events GraphQL error: "+ghGQLErrorText(resp.Errors), nil)
	}
	if resp.Data.Repository == nil || resp.Data.Repository.Issue == nil {
		return nil, Unverifiable(fmt.Sprintf(
			"could-not-check: %s carries no issue at number %d, so its state history could not be read",
			repo.Slug(), number), nil)
	}
	return resp.Data.Repository.Issue.history(), nil
}

func (iss *ghIssueStatesWire) history() *IssueStateHistory {
	out := &IssueStateHistory{
		Events:         []IssueStateEvent{},
		ClosingChanges: []ClosingChange{},
		Complete:       !iss.TimelineItems.PageInfo.HasNextPage && !iss.ClosedBy.PageInfo.HasNextPage,
	}
	for _, n := range iss.TimelineItems.Nodes {
		var kind string
		switch n.Typename {
		case "ClosedEvent":
			kind = IssueEventClosed
		case "ReopenedEvent":
			kind = IssueEventReopened
		default:
			// The read asked for these two event types only; anything else is a timeline
			// this mapping cannot vouch for.
			out.Complete = false
			continue
		}
		out.Events = append(out.Events, IssueStateEvent{Kind: kind, Actor: gqlActorAccount(n.Actor), CreatedAt: n.CreatedAt,
			Reason: strings.ToLower(n.Reason), Via: ghClosedVia(n.Closer)})
	}
	for _, n := range iss.ClosedBy.Nodes {
		state := ""
		if n.State != nil {
			state = *n.State
		}
		merged, ok := ghClosingMerged(n.Merged, state)
		if !ok {
			out.Complete = false
		}
		cc := ClosingChange{Number: n.Number, Merged: merged, Author: gqlActorAccount(n.Author)}
		if n.Repository != nil {
			cc.Repo = n.Repository.NameWithOwner
		}
		if cc.Repo == "" {
			// A closer the read cannot place: (Repo, Number) is its identity, so the history is
			// could-not-check rather than a clean answer missing one merged change.
			out.Complete = false
		}
		out.ClosingChanges = append(out.ClosingChanges, cc)
	}
	return out
}

// forgeChangeCommitsMaxPages bounds op 57's walk. GitHub's pull-commits list stops at 250
// commits (three pages of 100), so a fourth page never exists; the bound only keeps a
// misbehaving upstream from walking forever, and Complete is decided by the count check.
const forgeChangeCommitsMaxPages = 3

// ListChangeCommits is op 57 (forge-neutral brief 33) on GitHub: the change's own `commits` count
// from GET /pulls/{n}, then GET /pulls/{n}/commits paginated. The list endpoint stops at 250
// commits, so Complete is true ONLY when the listed count equals the change's own count — a
// 250-commit page is never read as the whole branch.
func (g *GitHubForge) ListChangeCommits(repo ForgeRepo, number int) (*ChangeCommits, error) {
	var pr struct {
		Number  int  `json:"number"`
		Commits *int `json:"commits"`
	}
	if err := g.doJSON(http.MethodGet, fmt.Sprintf("/repos/%s/%s/pulls/%d", repo.Owner, repo.Name, number), nil, &pr); err != nil {
		return nil, err
	}
	if pr.Number != number {
		return nil, Unverifiable(fmt.Sprintf("could-not-check: asked for change %d of %s, and the forge answered for %d", number, repo.Slug(), pr.Number), nil)
	}
	out := &ChangeCommits{SHAs: []string{}, Commits: []CommitAccounts{}}
	more := false
	for page := 1; page <= forgeChangeCommitsMaxPages; page++ {
		var chunk []ghCommitAccountsWire
		path := fmt.Sprintf("/repos/%s/%s/pulls/%d/commits?per_page=%d&page=%d",
			repo.Owner, repo.Name, number, forgeFilePerPage, page)
		hdr, err := g.doJSONHeader(http.MethodGet, path, nil, &chunk)
		if err != nil {
			return nil, err
		}
		for _, c := range chunk {
			if !fullSHARe.MatchString(c.SHA) {
				return nil, badChangeCommit(repo, number)
			}
			out.SHAs, out.Commits = append(out.SHAs, c.SHA), append(out.Commits, c.accounts())
		}
		more = goesOn(hdr, len(chunk), forgeFilePerPage)
		if !more {
			break
		}
	}
	once := slices.Compact(slices.Sorted(slices.Values(out.SHAs)))
	out.Complete = !more && pr.Commits != nil && *pr.Commits == len(out.SHAs) && len(once) == len(out.SHAs)
	return out, nil
}

func badChangeCommit(repo ForgeRepo, number int) error {
	return Unverifiable(fmt.Sprintf("could-not-check: a commit of change %d of %s came without its full SHA", number, repo.Slug()), nil)
}

// RepoDefaultBranch is op 58 (forge-neutral brief 33) on GitHub: GET /repos/{o}/{r}
// `.default_branch`. An empty value is could-not-check, never "main".
func (g *GitHubForge) RepoDefaultBranch(repo ForgeRepo) (string, error) {
	var info struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := g.doJSON(http.MethodGet, fmt.Sprintf("/repos/%s/%s", repo.Owner, repo.Name), nil, &info); err != nil {
		return "", err
	}
	if info.DefaultBranch == "" {
		return "", Unverifiable(fmt.Sprintf(
			"could-not-check: %s reported no default branch — refusing to assume one", repo.Slug()), nil)
	}
	return info.DefaultBranch, nil
}
