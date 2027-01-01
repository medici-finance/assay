package main

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// forgeAPIBase is a TEST-ONLY override of the API base deskpost's REST reads and its
// App-token mint are pointed at. It is EMPTY in production, which means "the forge module's
// own default" (deskkit.GitHubBaseURLOrDefault → deskkit.GitHubAPIBase) — so this verb binds
// no forge host literal of its own anywhere, exactly like deskflip's `forgeAPIBase`. There is
// deliberately NO env var or flag override: a production override could redirect the
// App-token mint or a review-post at an attacker. In-package tests point it at a fake
// httptest server (harness_test.go).
//
// The custody minter this file installs on deskkit.ForgeFor (init, below) returns this same
// empty override, so the resolved forge's writes (comment/label posting) share the one seam:
// the resolver applies the default the same way GitHubForge.baseURL() does.
var forgeAPIBase string

// ghAPIBase resolves the effective REST/GraphQL host for deskpost's own raw reads. It reads
// forgeAPIBase at CALL TIME (never cached at init), so a per-test override still reaches
// every request, and it resolves the empty production override through the forge module so
// the concrete host literal is never constructed in this cmd package.
func ghAPIBase() string { return deskkit.GitHubBaseURLOrDefault(forgeAPIBase) }

// reviewerBotLogin() is the reviewer App's bot identity — the unforgeable distinct actor.
// deskpost posts every review/comment/flip AS this App by minting the
// App installation token from the App private key; it NEVER falls back to the caller's
// gh token. A PR author therefore cannot forge an App approval, and only a
// holder of the App PEM can post as this login.
// The slug is adopter configuration, not a compiled-in constant:
// the `reviewer=<slug>:<id>` entry of ASSAY_TRUSTED_BOT_SLUGS binds it.
//
// isReviewerBot is a MATCHER, and that is the fix for an earlier review blocker.
// The previous shape returned the bare login and every gate compared
// `r.User.Login == reviewerBotLogin()`, on the stated premise that an unbound role
// yields "" and "" matches no author. It does match one: GitHub renders a deleted
// review author as `"user": null`, decoding to `Login: ""`. With the reviewer role
// unbound, a review with no author satisfied BOTH flip gates — the correctness lane
// returned found/APPROVED-at-head for a prose body, and the security lane returned pass
// for a body carrying the marker. Refusing on the unbound role is what closes it; the
// empty-login guard closes the actor half independently.
func isReviewerBot(login string) bool {
	want, ok := deskkit.RoleAppLogin("reviewer")
	if !ok || login == "" {
		return false
	}
	return login == want
}

// reviewerBotDisplay is for MESSAGE TEXT only — never a comparison.
func reviewerBotDisplay() string { return deskkit.RoleAppLoginOrEmpty("reviewer") }

// Token config env names follow the neutral per-role scheme (<ROLE>_*), so the tool is not coupled
// to one org. The App ID has NO source default — it must come from per-deployment config
// (the config home's apps.env exports REVIEWER_APP_ID); mint fails loudly if it is unset.
const (
	envAppID     = "REVIEWER_APP_ID"
	envInstallID = "REVIEWER_INSTALL_ID"
	envPEM       = "REVIEWER_PEM"
)

// resolveReviewerPEM finds the reviewer key on the SAME App-credential search path
// apps.env is read from (deskkit.FindConfigFile / confighome.go) rather than at a
// hardcoded ~/.config/assay — the two drifting apart is #794, and desktoken alone
// honouring the search path leaves this tool minting from the old fixed directory.
//
// It returns the path it would use plus every directory searched, so a not-found refusal
// can name all of them instead of one.
func resolveReviewerPEM() (path string, searched []string) {
	p, dirs, _ := deskkit.FindConfigFile("reviewer-app.pem")
	return p, dirs
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// home expands a leading ~/ to the user's home directory.
func home(p string) string {
	if strings.HasPrefix(p, "~/") {
		h, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(h, p[2:])
		}
	}
	return p
}

func b64url(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// installForOwner maps a repo owner to its App installation ID (an App installed on more
// than one account resolves only the repos of ITS installation). The installation ids are
// per-deployment machine identities and MUST NOT live in source (a public-repo security review), so they
// are resolved from config exactly like the App ID and PEM path: env <ROLE>_INSTALL_ID (a
// single-installation override, what REVIEWER_INSTALL_ID has always been) or the per-owner
// <ROLE>_INSTALL_ID_<OWNER> line in the config home's apps.env. It FAILS CLOSED — a token
// cannot target an installation this process cannot name.
func installForOwner(owner string) (string, error) {
	return deskkit.InstallID("reviewer", owner)
}

// mintInstallationToken performs the JWT→installation-token exchange: read the App PEM
// (PKCS1 or PKCS8 RSA), sign a
// short-lived RS256 App JWT, POST it to the installation access_tokens endpoint, return
// the installation token. The ONE intentional deviation: the token is
// returned in memory and NEVER written to a file — deskpost mints per attempt and shares the
// token only inside this process (reviewertoken.go). The token is never logged, printed, or placed in an audit record.
//
// A missing/unreadable PEM is Unverifiable (exit 6) and names the manual path.
func mintInstallationToken(owner string) (string, error) {
	// Resolve the reviewer App ID: env REVIEWER_APP_ID, else the config home's apps.env — never a
	// source default (a fresh invocation works with no shell sourcing; the ID stays out of source).
	appID, err := deskkit.AppID("reviewer")
	if err != nil {
		return "", deskkit.Unverifiable(err.Error()+
			" — the App token cannot be minted without it", nil)
	}
	installID, ierr := installForOwner(owner)
	if ierr != nil {
		return "", deskkit.Unverifiable(ierr.Error()+
			" — the App token cannot be minted without it", nil)
	}
	var searched []string
	pemPath := strings.TrimSpace(os.Getenv(envPEM))
	if pemPath == "" {
		pemPath, searched = resolveReviewerPEM()
	}
	pemPath = home(pemPath)

	keyPEM, err := os.ReadFile(pemPath)
	if err != nil {
		where := pemPath
		if len(searched) > 0 {
			where = fmt.Sprintf("%s (searched: %s)", pemPath, strings.Join(searched, ", "))
		}
		return "", deskkit.Unverifiable(fmt.Sprintf(
			"cannot read reviewer App key at %s — restore it there (see the review-desk skill), "+
				"or put the directory that has it at the head of the App-credential search path "+
				"(%s=<dir>), or name the file outright (%s=<file>); "+
				"the App token cannot be minted without it (#794)",
			where, deskkit.EnvConfigHome, envPEM), err)
	}
	block, _ := pem.Decode(keyPEM)
	if block == nil {
		return "", deskkit.Unverifiable("no PEM block in reviewer App key at "+pemPath, nil)
	}
	var key *rsa.PrivateKey
	if k, e := x509.ParsePKCS1PrivateKey(block.Bytes); e == nil {
		key = k
	} else if k8, e2 := x509.ParsePKCS8PrivateKey(block.Bytes); e2 == nil {
		rk, ok := k8.(*rsa.PrivateKey)
		if !ok {
			return "", deskkit.Unverifiable("reviewer App PKCS8 key is not RSA", nil)
		}
		key = rk
	} else {
		return "", deskkit.Unverifiable("cannot parse reviewer App RSA private key (tried PKCS1 and PKCS8)", err)
	}

	now := time.Now()
	header := b64url([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims := fmt.Sprintf(`{"iat":%d,"exp":%d,"iss":"%s"}`,
		now.Add(-60*time.Second).Unix(), now.Add(9*time.Minute).Unix(), appID)
	signingInput := header + "." + b64url([]byte(claims))
	sum := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", deskkit.Unverifiable("cannot sign reviewer App JWT", err)
	}
	jwt := signingInput + "." + b64url(sig)

	url := fmt.Sprintf("%s/app/installations/%s/access_tokens", ghAPIBase(), installID)
	req, _ := http.NewRequest(http.MethodPost, url, nil)
	req.Header.Set("Authorization", "Bearer "+jwt)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := deskkit.BoundedHTTPClient().Do(req)
	if err != nil {
		return "", deskkit.Unverifiable("POST access_tokens failed", err)
	}
	defer resp.Body.Close()
	body, rerr := deskkit.ReadForgeBody(resp, "POST access_tokens", true)
	if rerr != nil {
		return "", rerr
	}
	if resp.StatusCode != http.StatusCreated {
		return "", deskkit.Unverifiable(fmt.Sprintf("access_tokens HTTP %d", resp.StatusCode), nil)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", deskkit.Unverifiable("cannot parse access_tokens response", err)
	}
	if out.Token == "" {
		return "", deskkit.Unverifiable("empty token in access_tokens response", nil)
	}
	return out.Token, nil
}

// init installs deskpost's own, already-tested App-token mint (mintInstallationToken,
// above) as the GitHub custody minter deskkit.ForgeFor calls, instead of ForgeFor's
// default (RoleTokenForRepo, which runs the role-credential provider in process). deskpost is always
// the reviewer App regardless of which loop invoked it (isReviewerBot, above) — the role
// deskkit's hook signature carries is not consulted here — so this always mints the SAME
// identity mintInstallationToken always minted.
//
// Why a hook instead of letting ForgeFor mint through its own default path: deskpost
// already mints in-process (JWT exchange against ghAPIBase(), this file), and its test
// files fake that exact exchange via a scriptable httptest server pointed to by forgeAPIBase
// (harness_test.go). Reusing the existing, golden-pinned mint here — rather than growing a
// second implementation in deskkit — is what lets `deskpost`'s forge writes route through
// the resolver (this proof-of-reachability wiring, comment.go's runComment)
// while every existing test keeps exercising the SAME mint path it always has, unmodified.
// The base URL is read HERE, at call time (not cached at init), so a per-test override still
// reaches the Forge this produces: the hook returns the EMPTY production override, which the
// resolver resolves to the forge module's default exactly as GitHubForge.baseURL() does — so
// no forge host literal is bound in this cmd package.
//
// (See forgeresolve.go's header for the resolver contract this hook plugs into.)
func init() {
	deskkit.SetGitHubCustodyMinter(func(_ string, repo deskkit.ForgeRepo) (token, baseURL string, err error) {
		tok, merr := reviewerToken(repo.Owner)
		if merr != nil {
			return "", "", merr
		}
		return tok, forgeAPIBase, nil
	})
}

// ghClient is the App-authenticated GitHub client for one (owner, repo). The token lives
// only in memory. A single 401 mid-operation triggers exactly ONE re-mint+retry — the
// scoped exemption (a token re-mint re-verifies nothing about the world).
type ghClient struct {
	owner, repo string
	tokenMu     sync.Mutex // the reads run side by side; any of them may renew the token
	token       string
	http        *http.Client
}

func (c *ghClient) bearer() string {
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()
	return c.token
}

// renew replaces the token the forge answered 401 to.
func (c *ghClient) renew(refused string) error {
	tok, err := reviewerTokenExcept(c.owner, refused)
	if err != nil {
		return err
	}
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()
	c.token = tok
	return nil
}

// fork returns the client itself: it is safe for simultaneous use.
func (c *ghClient) fork() (postBackend, error) { return c, nil }

func newGHClient(owner, repo string) (*ghClient, error) {
	// Resolve WHICH forge serves this repo BEFORE minting a GitHub App installation token.
	// deskpost's verdict/comment/flip WRITE path is GitHub-only: every precondition it verifies
	// — the reviews, the label timeline, the CI rollups, the changed-file diff, the trust
	// GraphQL — is read through this App-authenticated ghClient, none of it a typed Forge op.
	// A GitLab adopter therefore has to fail CLOSED, but the pre-772 mint failed with the wrong
	// message: `no App ID for role "reviewer": set REVIEWER_APP_ID` (exit 6) sent the operator
	// hunting apps.env for a GitHub App credential a PAT-backed GitLab bot never uses
	// (medici-finance/assay#772). Naming the resolved forge instead is the honest could-not-check.
	if err := requireGitHubForge(owner, repo); err != nil {
		return nil, err
	}
	tok, err := reviewerToken(owner)
	if err != nil {
		return nil, err
	}
	return &ghClient{owner: owner, repo: repo, token: tok, http: deskkit.BoundedHTTPClient()}, nil
}

// requireGitHubForge refuses, BEFORE any GitHub App token is minted, when the repo's resolved
// forge is POSITIVELY not GitHub — so a GitLab adopter gets a could-not-check that names its
// forge rather than the misleading GitHub App-ID mint error (medici-finance/assay#772).
//
// It fails closed only on a DEFINITE non-GitHub resolution. A could-not-check resolution — no
// ASSAY_REPO_FORGES entry names the repo AND the origin remote maps to no known forge (e.g.
// deskpost run from a scratch dir, #415-class) — is NOT read as "it is GitLab": it falls
// through to the GitHub mint, so every repo whose forge this build cannot positively resolve
// keeps its exact pre-772 behaviour. The GitLab lane is entered only when the resolver
// AFFIRMATIVELY names GitLab (a roster `…=gitlab` binding, or a gitlab.com origin), which is
// precisely the configuration the 772 adopter runs.
func requireGitHubForge(owner, name string) error {
	res, err := deskkit.ForgeKindFor(deskkit.ForgeRepo{Owner: owner, Name: name})
	if err != nil {
		// Could-not-check WHICH forge — never assume GitLab. Proceed to the GitHub mint,
		// preserving the pre-772 path exactly on an unresolved repo.
		return nil
	}
	if res.Kind == deskkit.ForgeGitHub {
		return nil
	}
	return deskkit.Unverifiable(fmt.Sprintf(
		"could-not-check: deskpost has no %s write backend — %s resolves to the %s forge (%s), but every "+
			"precondition deskpost verifies (reviews, the label timeline, CI rollups, the changed-file diff, "+
			"the trust read) is read through a GitHub App-authenticated client, so a verdict, comment, or "+
			"ready-flip cannot be formed on %s yet. This is NOT a missing REVIEWER_APP_ID: do NOT provision a "+
			"GitHub App credential for a %s repo — the %s write path is the follow-up to medici-finance/assay#772.",
		res.Kind, res.Repo.Slug(), res.Kind, res.Source, res.Kind, res.Kind, res.Kind), nil)
}

// apiError is a non-2xx REST/GraphQL response. Callers map it to Unverifiable (exit 6):
// an API error mid-check means the precondition could not be positively verified.
//
// A 403 additionally carries the App permission that gates the endpoint (scope) and the
// installation the token was minted for (install) — see appScopeFor.
type apiError struct {
	status  int
	method  string
	path    string
	scope   string // App permission gating this path, "" when unknown (403 only)
	install string // installation the token was minted for (403 only)
}

func (e *apiError) Error() string {
	base := fmt.Sprintf("GitHub API %s %s returned HTTP %d", e.method, e.path, e.status)
	if e.status != http.StatusForbidden {
		return base
	}
	// #348 / #252: a raw "returned HTTP 403" reads exactly like a network
	// blip, so `deskpost ready` 403s get mistaken for transient failures and re-run
	// through a raw `gh pr ready` that has none of this tool's preconditions. A 403 from an App
	// installation token is an ANSWER, not a failure: the installation does not hold the
	// permission, and it will not hold it on the next attempt either.
	msg := base + " — 403 from an App installation token is a PERMISSION answer, not a" +
		" transient failure: retrying changes nothing until the grant does"
	if e.scope != "" {
		msg += fmt.Sprintf(", and this endpoint is gated by the reviewer App permission %q", e.scope)
	}
	if e.install != "" {
		msg += fmt.Sprintf(" (installation %s; the grant is per-App but the TOKEN embeds the"+
			" permission set at mint time, so a token minted before the grant still 403s)", e.install)
	}
	return msg + ". Grant it and re-mint (docs/github-apps-setup.md), or record it as deliberately" +
		" withheld — but do NOT route around this refusal with a raw `gh pr ready` / `gh pr review`," +
		" which drops every precondition this call exists to verify."
}

// appScopeFor names the GitHub App permission that gates a REST path, for the 403
// diagnosis above. It is a DIAGNOSTIC, never a gate: an unrecognised path yields "" and
// the error degrades to the generic 403 text. Deliberately keyed on the path SHAPE the
// client itself builds (github.go is the only place these paths are constructed), so a
// new call site that forgets to add an entry loses a hint, never correctness.
func appScopeFor(method, path string) string {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	switch {
	case strings.HasSuffix(path, "/status"):
		// The LEGACY combined-status endpoint. Both this and check-runs must be readable —
		// ready.go aborts on either, which is why "fall back to check-runs when status
		// 403s" could never have worked (#348).
		return "statuses: read"
	case strings.HasSuffix(path, "/check-runs"), strings.HasSuffix(path, "/check-suites"):
		return "checks: read"
	case strings.Contains(path, "/pulls/"):
		if method == http.MethodGet {
			return "pull_requests: read"
		}
		return "pull_requests: write"
	case strings.Contains(path, "/issues/"):
		if method == http.MethodGet {
			return "issues: read"
		}
		return "issues: write"
	default:
		// /graphql and /app/installations/... are not gated by a single named permission.
		return ""
	}
}

// doJSON performs a REST call, decoding a 2xx JSON body into out (if non-nil). On a 401
// it re-mints the installation token ONCE and retries. Any other non-2xx is an *apiError.
func (c *ghClient) doJSON(method, path string, in, out any) error {
	return c.doJSONRetry(method, path, in, out, true)
}

// maxListPages bounds a walk of 100 entries a page where nothing says how many there are.
const maxListPages = 100

func tooLong(pr int, list string) error {
	return deskkit.Unverifiable(fmt.Sprintf("could-not-check: the %s of PR #%d run past %d pages, so they were not read to the end", list, pr, maxListPages), nil)
}

// getPage reads one page of a list and says whether the forge names another one.
func (c *ghClient) getPage(path string, out any) (more bool, err error) {
	h, err := c.send(http.MethodGet, path, nil, out, true)
	return deskkit.HasNextPage(h), err
}

func (c *ghClient) doJSONRetry(method, path string, in, out any, allowRemint bool) error {
	_, err := c.send(method, path, in, out, allowRemint)
	return err
}

func (c *ghClient) send(method, path string, in, out any, allowRemint bool) (http.Header, error) {
	var bodyReader io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, deskkit.Unverifiable("cannot marshal request body", err)
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, ghAPIBase()+path, bodyReader)
	if err != nil {
		return nil, deskkit.Unverifiable("cannot build request", err)
	}
	token := c.bearer()
	req.Header.Set("Authorization", "token "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, deskkit.Unverifiable(fmt.Sprintf("%s %s failed", method, path), err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, rerr := deskkit.ReadForgeBody(resp, method+" "+path, out != nil)
	if rerr != nil {
		return nil, rerr
	}

	if resp.StatusCode == http.StatusUnauthorized && allowRemint {
		if merr := c.renew(token); merr != nil {
			return nil, merr
		}
		return c.send(method, path, in, out, false)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		e := &apiError{status: resp.StatusCode, method: method, path: path}
		if resp.StatusCode == http.StatusForbidden {
			e.scope = appScopeFor(method, path)
			e.install, _ = installForOwner(c.owner)
		}
		return nil, e
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return nil, deskkit.Unverifiable(fmt.Sprintf("cannot parse %s %s response", method, path), err)
		}
		if path == "/graphql" {
			if err := deskkit.GraphQLAnswer(raw); err != nil {
				return nil, err
			}
		}
	}
	return resp.Header, nil
}

// --- REST payload shapes (only the fields we consume) ---

type prInfo struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	Draft  bool   `json:"draft"`
	NodeID string `json:"node_id"`
	// Body is the PR description. It is read for its LINK TRAILER (Brief:/Issue:), which is
	// what ties a PR to the dispatch claim its stamp was applied under — the model floor's
	// age-out needs that tie, and nothing else in this client had a reason to carry the body.
	Body string `json:"body"`
	// ChangedFiles is GitHub's OWN count of the files this PR touches. It is the
	// reconciliation partner for listFiles, exactly as TotalCount is for the two CI
	// rollups: without it, a files walk that stops early believes it saw
	// everything, and a risk path hidden past the short read waives the gate.
	ChangedFiles int `json:"changed_files"`
	User         struct {
		Login string `json:"login"` // REST rendering: App authors are "<slug>[bot]"
		ID    int64  `json:"id"`    // permanent numeric id (recycled-login defense)
	} `json:"user"`
	Head struct {
		SHA string `json:"sha"`
		// Ref is the change's source branch. The authoring-stamp condition compares it with
		// the worker attestation's branch before it offers a --stamp-only line (#8380).
		Ref string `json:"ref"`
	} `json:"head"`
	// MergedAt / MergeCommitSHA are the fresh evidence the external-prerequisite reader
	// binds to when a declared prerequisite is a referenced PR: GitHub sets both once and
	// only once the PR merges (merged_at is null on an open or plain-closed PR), and
	// merge_commit_sha names the commit that landed. They are additive — every other reader
	// ignores them — so carrying them here does not change any existing gate.
	MergedAt string `json:"merged_at"`
	// Merged is the forge's merged flag, read with MergedAt by the hold-until condition (#8391).
	Merged         bool   `json:"merged"`
	MergeCommitSHA string `json:"merge_commit_sha"`
	// Labels are the label NAMES on the PR, read in the SAME payload as Body so the
	// desk-decided condition's two halves (label and block) come from one read and cannot
	// disagree by timing (#1694).
	Labels []prLabel `json:"labels"`
	// MergeableState is GitHub's merge verdict for the PR (REST `mergeable_state`, the
	// lower-case rendering of GraphQL mergeStateStatus). Only `ready`'s post-flip backstop
	// reads it (#6242): ready means mergeable per the forge.
	MergeableState string `json:"mergeable_state"`
}

// prLabel is one entry of the REST PR payload's `labels` array.
type prLabel struct {
	Name string `json:"name"`
}

// labelNames flattens the PR's labels to their names.
func (p *prInfo) labelNames() []string {
	out := make([]string, 0, len(p.Labels))
	for _, l := range p.Labels {
		out = append(out, l.Name)
	}
	return out
}

type reviewInfo struct {
	// ID is GitHub's review id — surfaced in dedup messages (#518 direction 2) so a
	// suppressed caller can tell WHICH review suppressed it without another API call.
	ID   int64 `json:"id"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
	State       string `json:"state"` // APPROVED | CHANGES_REQUESTED | COMMENTED | DISMISSED | PENDING
	CommitID    string `json:"commit_id"`
	Body        string `json:"body"`
	SubmittedAt string `json:"submitted_at"`
	// HTMLURL is the forge's own link to the review, when the listing carries one. It is
	// only ever shown (finish's result line); nothing is decided on it.
	HTMLURL string `json:"html_url,omitempty"`
}

type combinedStatus struct {
	State      string `json:"state"`
	TotalCount int    `json:"total_count"`
	Statuses   []struct {
		State   string `json:"state"` // success | pending | failure | error
		Context string `json:"context"`
	} `json:"statuses"`
}

type checkRunsResp struct {
	TotalCount int `json:"total_count"`
	CheckRuns  []struct {
		Name       string `json:"name"`
		Status     string `json:"status"`     // queued | in_progress | completed
		Conclusion string `json:"conclusion"` // success | failure | neutral | ...
	} `json:"check_runs"`
}

// prFile is ONE entry of GET /pulls/{n}/files. PreviousFilename is set only when
// Status is "renamed" — and decoding it is load-bearing, not cosmetic: without it a
// `git mv secrets/auth/token.go config/authz/token.go`
// plus arbitrary edits reports ONLY the new path, and the risk-path gate never sees
// the security path the change actually came from. One `git mv`, plausibly deniable as
// a refactor, would de-risk-class the most security-relevant edit shape there is.
// Triggers are matched against BOTH paths (see prFilePaths).
type prFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
	Status           string `json:"status"` // added | modified | removed | renamed | ...
	// Additions/Deletions are GitHub's own per-file line counts. They feed the mechanical
	// diff-SIZE label (deskkit.ChangedLineCount): additions+deletions summed over the
	// NON-generated files. They are advisory-only — a missing/zero pair mislabels a PR's
	// size class but never gates anything — so, unlike the risk-path read, a short or
	// zero-valued files walk here is not a fail-closed condition.
	Additions int `json:"additions"`
	Deletions int `json:"deletions"`
}

// prFilePaths flattens file entries to every path the change touched — the new path AND
// the pre-rename path. Blank entries are preserved as blank so the classifier's
// fail-closed check on malformed listings still sees them.
func prFilePaths(files []prFile) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Filename)
		if f.PreviousFilename != "" && f.PreviousFilename != f.Filename {
			out = append(out, f.PreviousFilename)
		}
	}
	return out
}

// issueInfo is the /issues/{n} rendering. GitHub numbers issues and pull requests from
// ONE per-repo sequence and serves BOTH from the issues endpoint, so this shape is what
// resolves a bare number to an object kind: the `pull_request` sub-object is present iff
// the number is a pull request (the documented discriminator) and absent for a plain
// issue. Only the fields the comment path consumes are decoded — the author identity the
// trust gate needs, that discriminator, and the labels the verify-gate card carve-out
// (deskkit.VerifyGateCardCommentAdmitted) is scoped by. The labels come from THIS read
// rather than a second call: they are already in the payload the kind resolution has to
// make, so the carve-out costs no extra request and cannot observe a different state
// than the author it is paired with.
type issueInfo struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	User   struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
	} `json:"user"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	PullRequest *struct {
		URL string `json:"url"`
	} `json:"pull_request"`
}

// labelNames flattens the decoded label objects to their names. Empty names are dropped:
// a label with no name is not a label, and letting "" through would make an empty
// carve-out label match an unlabelled issue.
func (i *issueInfo) labelNames() []string {
	out := make([]string, 0, len(i.Labels))
	for _, l := range i.Labels {
		if l.Name != "" {
			out = append(out, l.Name)
		}
	}
	return out
}

// slug returns the owner/name this client is bound to — the postBackend accessor the
// object-kind resolution error messages need without reaching into unexported fields.
func (c *ghClient) slug() (string, string) { return c.owner, c.repo }

// getPR fetches the pull request (head SHA, state, draft, node id).
func (c *ghClient) getPR(pr int) (*prInfo, error) {
	var p prInfo
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d", c.owner, c.repo, pr)
	if err := c.doJSON(http.MethodGet, path, nil, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// getIssue fetches the ISSUE rendering of a number. It answers both "does this number
// exist at all" and "is it an issue or a pull request" (see issueInfo.PullRequest) — the
// two questions a 404 from getPR leaves open.
func (c *ghClient) getIssue(n int) (*issueInfo, error) {
	var i issueInfo
	path := fmt.Sprintf("/repos/%s/%s/issues/%d", c.owner, c.repo, n)
	if err := c.doJSON(http.MethodGet, path, nil, &i); err != nil {
		return nil, err
	}
	return &i, nil
}

// getIssueTyped is getIssue with the caller's stated kind VALIDATED against what the
// number is — GitHub's own GitHubForge.GetIssueTyped does the identical check, but this
// binary's GitHub path runs its own hand-rolled REST client (this file), not deskkit.Forge,
// so the validation is repeated here rather than shared. GitHub numbers issues and pull
// requests in ONE sequence, so there is nothing to ROUTE on (unlike GitLab) — the one
// /issues/{n} read answers both — but a caller that said "issue" and got a pull request
// (or the reverse) would go on to act on the wrong kind of object, so a mismatch is
// reported as a could-not-check naming both, never a silent hand-back of the other kind.
func (c *ghClient) getIssueTyped(n int, kind deskkit.TargetKind) (*issueInfo, error) {
	iss, err := c.getIssue(n)
	if err != nil {
		return nil, err
	}
	isPR := iss.PullRequest != nil
	if isPR && kind == deskkit.TargetIssue {
		return nil, deskkit.Unverifiable(fmt.Sprintf(
			"could-not-check: #%d is a pull request, not an issue — state the kind you mean (--kind mr)", n), nil)
	}
	if !isPR && kind == deskkit.TargetChange {
		return nil, deskkit.Unverifiable(fmt.Sprintf(
			"could-not-check: #%d is an issue, not a pull request — state the kind you mean (--kind issue)", n), nil)
	}
	return iss, nil
}

// isNotFound reports whether err is a 404 from the REST layer. A 404 is the ONLY status
// that licenses the kind re-resolution below: every other failure (403, 5xx, transport)
// says nothing about what the number IS, and must propagate unchanged.
//
// It UNWRAPS: deskkit.DeskError implements Unwrap, so errors.As would also find an
// *apiError nested inside an Unverifiable. No path does that today — doJSONRetry returns
// *apiError bare and reserves Unverifiable for marshal/build/transport/parse failures,
// which carry no status — but anything that starts wrapping an apiError in a DeskError
// silently WIDENS what counts as "404", and with it what licenses the second lookup.
func isNotFound(err error) bool {
	var ae *apiError
	return errors.As(err, &ae) && ae.status == http.StatusNotFound
}

// commitInfo is the subset of GET /repos/{o}/{r}/commits/{sha} the non-author verdict
// assertion needs: the ACCOUNT login GitHub attributes the commit to. For an App-authored
// commit this renders as "<slug>[bot]" (the REST rendering deskkit.SameActor folds). It can
// be null/empty when GitHub cannot map the commit's author email to an account — a
// could-not-check the assertion treats as unknown, never as a cleared separation.
type commitInfo struct {
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
	// Commit.Committer.Date is the git COMMITTER date — the time the commit object was made,
	// which a review submitted earlier cannot have verified (#3093; see headCommittedAt).
	Commit struct {
		Committer struct {
			Date string `json:"date"`
		} `json:"committer"`
	} `json:"commit"`
}

// headCommitAuthor returns the account login GitHub attributes the head commit to. It is
// the SECOND-LAYER input for the non-author verdict assertion (sdlc/10): the verdict must
// not be posted by the same actor that authored the code it certifies. An empty return
// (GitHub could not map the commit to an account) is a could-not-check the caller surfaces,
// not a pass — see AssertNonAuthorVerdict.
func (c *ghClient) headCommitAuthor(sha string) (string, error) {
	var ci commitInfo
	path := fmt.Sprintf("/repos/%s/%s/commits/%s", c.owner, c.repo, sha)
	if err := c.doJSON(http.MethodGet, path, nil, &ci); err != nil {
		return "", err
	}
	return ci.Author.Login, nil
}

// headCommittedAt returns the head commit's git COMMITTER date (RFC3339; "" when GitHub
// reports none, which the caller reads as could-not-check). It is the second, independent
// signal `ready` uses against GitHub re-anchoring an older review's commit_id onto a newer
// head (#3093): a review submitted before the commit existed cannot have verified it.
func (c *ghClient) headCommittedAt(sha string) (string, error) {
	var ci commitInfo
	path := fmt.Sprintf("/repos/%s/%s/commits/%s", c.owner, c.repo, sha)
	if err := c.doJSON(http.MethodGet, path, nil, &ci); err != nil {
		return "", err
	}
	return ci.Commit.Committer.Date, nil
}

// listReviews returns all reviews on the PR (paginated).
func (c *ghClient) listReviews(pr int) ([]reviewInfo, error) {
	var all []reviewInfo
	for page := 1; page <= maxListPages; page++ {
		var chunk []reviewInfo
		path := fmt.Sprintf("/repos/%s/%s/pulls/%d/reviews?per_page=100&page=%d", c.owner, c.repo, pr, page)
		more, err := c.getPage(path, &chunk)
		if err != nil {
			return nil, err
		}
		all = append(all, chunk...)
		if !more && len(chunk) < 100 {
			return all, nil
		}
	}
	return nil, tooLong(pr, "reviews")
}

// timelineEvent is one entry of the issue/PR timeline. Only the `labeled`/`unlabeled` events
// matter to the model-capability floor, and only their label name plus the login that
// performed them: that applier is what separates a dispatcher attestation from a
// self-applied stamp, and the REMOVALS are what tell a superseded application from the
// standing one.
type timelineEvent struct {
	Event string `json:"event"`
	Label struct {
		Name string `json:"name"`
	} `json:"label"`
	Actor struct {
		Login string `json:"login"`
	} `json:"actor"`
}

// listLabelEvents returns the PR's label timeline — BOTH `labeled` and `unlabeled` events,
// each with the login that performed it — which the applier-aware stamp reader
// (AttestedModelStampOf) needs to tell a dispatcher attestation from a self-applied one, and
// a superseded application from the standing one. It walks every page, IN ORDER: the reader
// resolves "who holds this label now" by replaying the events, so a page dropped or
// reordered changes the answer.
//
// THE REMOVALS ARE NOT OPTIONAL. A GitHub timeline is append-only. Reading only `labeled`
// made a foreign stamp permanent — the dispatcher could remove the labels and re-apply them
// under its own identity and this read still reported the original foreign application, so
// the PR refused every authority-bearing write forever with no repair available.
//
// An empty result is a PR whose labels have no events; the caller pairs it with the
// authoritative label read, so a present-but-unattributable stamp reads could-not-check
// rather than UNATTESTED. A read error propagates and the caller refuses could-not-check
// rather than proceeding blind.
func (c *ghClient) listLabelEvents(pr int) ([]deskkit.LabelEvent, error) {
	var out []deskkit.LabelEvent
	for page := 1; page <= maxListPages; page++ {
		var chunk []timelineEvent
		path := fmt.Sprintf("/repos/%s/%s/issues/%d/timeline?per_page=100&page=%d", c.owner, c.repo, pr, page)
		more, err := c.getPage(path, &chunk)
		if err != nil {
			return nil, err
		}
		for _, e := range chunk {
			if e.Event != "labeled" && e.Event != "unlabeled" {
				continue
			}
			out = append(out, deskkit.LabelEvent{
				Name:      e.Label.Name,
				AppliedBy: e.Actor.Login,
				Removed:   e.Event == "unlabeled",
			})
		}
		if !more && len(chunk) < 100 {
			return out, nil
		}
	}
	return nil, tooLong(pr, "timeline")
}

// listLabels returns the label names currently on the PR (labels live on the issue view of
// the number) — the AUTHORITATIVE present set the applier-aware floor pairs with the label
// timeline, so a truncated timeline can never make a standing stamp look absent. It walks
// every page. Like every other deskpost READ this stays on the ghClient's own transport;
// only the label WRITES moved to the resolved forge's typed ApplyLabels.
func (c *ghClient) listLabels(pr int) ([]string, error) {
	var out []string
	for page := 1; page <= maxListPages; page++ {
		var chunk []struct {
			Name string `json:"name"`
		}
		path := fmt.Sprintf("/repos/%s/%s/issues/%d/labels?per_page=100&page=%d", c.owner, c.repo, pr, page)
		more, err := c.getPage(path, &chunk)
		if err != nil {
			return nil, err
		}
		for _, l := range chunk {
			out = append(out, l.Name)
		}
		if !more && len(chunk) < 100 {
			return out, nil
		}
	}
	return nil, tooLong(pr, "labels")
}

// stampTimeline pairs the PR's CURRENT labels with its label events — the whole input the
// applier-aware floor reader takes.
//
// WHY BOTH READS. Presence is authoritative from the labels API; the events only say who put
// each label there and whether that application still stands. Deriving presence from the
// events would let a truncated timeline make a standing stamp look ABSENT, and absent is the
// one state that PROCEEDS (on the NOTICE path). With both, an unattributable present stamp
// is could-not-check instead — the fail-closed direction.
func stampTimeline(c postBackend, pr int) (deskkit.StampTimeline, error) {
	events, err := c.listLabelEvents(pr)
	if err != nil {
		return deskkit.StampTimeline{}, err
	}
	present, err := c.listLabels(pr)
	if err != nil {
		return deskkit.StampTimeline{}, err
	}
	return deskkit.StampTimeline{Present: present, Events: events}, nil
}

// maxFilePages bounds the files walk (100/page). Exceeding it leaves the fetched entry
// count BELOW the PR's changed_files, which the caller reconciles and fails closed on —
// the same degrade-closed shape maxCIPages has for the CI rollups.
const maxFilePages = 40 // 4000 entries; GitHub's own /files cap is 3000

// listFiles returns the PR's changed file ENTRIES (paginated). The caller must reconcile
// len(result) against prInfo.ChangedFiles before trusting it as a complete diff — a walk
// that stops on a short page cannot tell "that was the last page" from "the API stopped
// giving me pages", and the second reading is how a risk path stays invisible.
func (c *ghClient) listFiles(pr int) ([]prFile, error) {
	var all []prFile
	for page := 1; page <= maxFilePages; page++ {
		var chunk []prFile
		path := fmt.Sprintf("/repos/%s/%s/pulls/%d/files?per_page=100&page=%d", c.owner, c.repo, pr, page)
		more, err := c.getPage(path, &chunk)
		if err != nil {
			return nil, err
		}
		all = append(all, chunk...)
		if !more && len(chunk) < 100 {
			break
		}
	}
	return all, nil
}

// CI rollup paging. GitHub's default page size is THIRTY: a request that omits
// per_page silently returns only the first 30 statuses / check runs of a longer rollup,
// with the true size in total_count. The original single-shot reads therefore judged a
// head green on a partial view — a fail-OPEN (a failing 31st check run flipped the PR).
// Both rollups are now walked to exhaustion, and evalCI cross-checks what we hold against
// the total_count GitHub reported, so a rollup we cannot read IN FULL degrades CLOSED.
const (
	ciPerPage  = 100 // GitHub's maximum
	maxCIPages = 25  // 2500 items; exceeding it leaves len < TotalCount → ciPending (closed)
)

// combinedStatusAt / checkRunsAt fetch the two CI rollups at a commit, ACROSS ALL PAGES.
// TotalCount is carried through from the first page — the count GitHub asserts exists at
// the head, which evalCI reconciles against the items actually fetched.
func (c *ghClient) combinedStatusAt(sha string) (*combinedStatus, error) {
	var agg combinedStatus
	for page := 1; page <= maxCIPages; page++ {
		var cs combinedStatus
		path := fmt.Sprintf("/repos/%s/%s/commits/%s/status?per_page=%d&page=%d",
			c.owner, c.repo, sha, ciPerPage, page)
		more, err := c.getPage(path, &cs)
		if err != nil {
			return nil, err
		}
		if page == 1 {
			agg.State = cs.State
			agg.TotalCount = cs.TotalCount
		}
		agg.Statuses = append(agg.Statuses, cs.Statuses...)
		if !more && len(cs.Statuses) < ciPerPage {
			break // short page → last page
		}
	}
	return &agg, nil
}

func (c *ghClient) checkRunsAt(sha string) (*checkRunsResp, error) {
	var agg checkRunsResp
	for page := 1; page <= maxCIPages; page++ {
		var cr checkRunsResp
		path := fmt.Sprintf("/repos/%s/%s/commits/%s/check-runs?per_page=%d&page=%d",
			c.owner, c.repo, sha, ciPerPage, page)
		more, err := c.getPage(path, &cr)
		if err != nil {
			return nil, err
		}
		if page == 1 {
			agg.TotalCount = cr.TotalCount
		}
		agg.CheckRuns = append(agg.CheckRuns, cr.CheckRuns...)
		if !more && len(cr.CheckRuns) < ciPerPage {
			break
		}
	}
	return &agg, nil
}

// checkSuitesWire is one page of GET /commits/{sha}/check-suites.
type checkSuitesWire struct {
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

// checkSuitesAt reads the check suites at a commit across all pages, under the same bound as
// the rollups. TotalCount is carried from the first page so ready can fail closed on a short
// walk (#6234).
func (c *ghClient) checkSuitesAt(sha string) (*deskkit.CheckSuitesAtHead, error) {
	out := &deskkit.CheckSuitesAtHead{}
	for page := 1; page <= maxCIPages; page++ {
		var w checkSuitesWire
		path := fmt.Sprintf("/repos/%s/%s/commits/%s/check-suites?per_page=%d&page=%d",
			c.owner, c.repo, sha, ciPerPage, page)
		more, err := c.getPage(path, &w)
		if err != nil {
			return nil, err
		}
		if page == 1 {
			out.TotalCount = w.TotalCount
		}
		for _, cs := range w.CheckSuites {
			id := ""
			if cs.ID != 0 {
				id = strconv.FormatInt(cs.ID, 10)
			}
			out.Suites = append(out.Suites, deskkit.CheckSuite{ID: id, App: cs.App.Slug, Status: cs.Status,
				Conclusion: cs.Conclusion, RunCount: cs.LatestCheckRunsCount, CreatedAt: cs.CreatedAt})
		}
		if !more && len(w.CheckSuites) < ciPerPage {
			break
		}
	}
	return out, nil
}

// postReview submits a head-pinned review AS THE APP. event is APPROVE or
// REQUEST_CHANGES; commit_id pins the verdict to the reviewed head.
//
// The body is run through the outbound-write check first: this raw client is not a Forge, so
// the checking decorator does not wrap it, and a write that skipped the check here would be
// the one seam a verb could publish through unchecked (desktools-v2/10).
func (c *ghClient) postReview(pr int, head, event, body string) (string, error) {
	if err := c.outboundCheck(deskkit.OutboundKindReview, pr, body); err != nil {
		return "", err
	}
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d/reviews", c.owner, c.repo, pr)
	in := map[string]any{"commit_id": head, "event": event, "body": body}
	return "", c.doJSON(http.MethodPost, path, in, nil)
}

// postComment posts a plain issue comment AS THE APP, after the outbound-write check (see
// postReview).
func (c *ghClient) postComment(pr int, body string) error {
	if err := c.outboundCheck(deskkit.OutboundKindComment, pr, body); err != nil {
		return err
	}
	path := fmt.Sprintf("/repos/%s/%s/issues/%d/comments", c.owner, c.repo, pr)
	in := map[string]any{"body": body}
	return c.doJSON(http.MethodPost, path, in, nil)
}

// outboundCheck runs the outbound-write check over one text write this client makes, under
// the reviewer App's custody. pr is the item it targets: the self-containment scan's
// evidence for naming a bare `#N` above it (OutboundWrite.NumberHint).
func (c *ghClient) outboundCheck(kind string, pr int, body string) error {
	return deskkit.OutboundCheck(deskkit.OutboundWrite{Role: "reviewer", Repo: c.owner + "/" + c.repo,
		Kind: kind, NumberHint: pr, Fields: []deskkit.OutboundField{{Name: "body", Text: body}}})
}

// The mechanical verdict-time labels (size + surface) are NOT written from this file. They
// go through deskkit's typed ApplyLabels operation on the resolved forge backend
// (label.go's applyVerdictLabels) — one reconciliation request, addressed by the backend
// rather than by a path this package builds. The four hand-built label helpers that used to
// live here (create / list / add / remove) are gone rather than left dormant: a reachable
// old path is not a migration.

// contentFile is the /repos/{o}/{r}/contents/{path} rendering — only the base64 body and
// its encoding are consumed.
type contentFile struct {
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

// getRepoFile fetches a repo file's raw bytes from the default branch. found is false on a
// 404 (the file does not exist) — that is the ABSENT-config signal for `.assay-surfaces`,
// distinct from a read error, and it must be reported as itself, never as an empty config.
// Any non-404 error propagates.
func (c *ghClient) getRepoFile(repoPath string) (data []byte, found bool, err error) {
	path := fmt.Sprintf("/repos/%s/%s/contents/%s", c.owner, c.repo, repoPath)
	var cf contentFile
	if e := c.doJSON(http.MethodGet, path, nil, &cf); e != nil {
		if isNotFound(e) {
			return nil, false, nil
		}
		return nil, false, e
	}
	if cf.Encoding != "base64" {
		// GitHub returns base64 for the contents API; anything else is unexpected and read
		// as could-not-read (found, but unusable) rather than silently mis-parsed.
		return nil, true, deskkit.Unverifiable(fmt.Sprintf("unexpected content encoding %q for %s", cf.Encoding, repoPath), nil)
	}
	raw, derr := base64.StdEncoding.DecodeString(strings.ReplaceAll(cf.Content, "\n", ""))
	if derr != nil {
		return nil, true, deskkit.Unverifiable(fmt.Sprintf("cannot base64-decode %s", repoPath), derr)
	}
	return raw, true, nil
}

// issueCommentBody is one entry of GET /issues/{n}/comments — only the body is consumed,
// to detect the marker of a surface-tier comment already posted (idempotent comment).
type issueCommentBody struct {
	Body string `json:"body"`
}

// listCommentBodies returns the bodies of the PR's issue comments (first page is enough for
// the marker check — the surface-tier comment is posted early, and a false negative merely
// posts a second advisory comment, never a wrong verdict).
func (c *ghClient) listCommentBodies(pr int) ([]string, error) {
	var chunk []issueCommentBody
	path := fmt.Sprintf("/repos/%s/%s/issues/%d/comments?per_page=100&page=1", c.owner, c.repo, pr)
	if err := c.doJSON(http.MethodGet, path, nil, &chunk); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(chunk))
	for _, cm := range chunk {
		out = append(out, cm.Body)
	}
	return out, nil
}

// issueCommentRow is one entry of GET /issues/{n}/comments with the fields the not-reverted
// check needs: who wrote it (the marker is honoured only from a trusted identity), the body, and
// a reference to name in the refusal.
type issueCommentRow struct {
	ID      int64  `json:"id"`
	Body    string `json:"body"`
	HTMLURL string `json:"html_url"`
	User    struct {
		Login string `json:"login"`
		ID    int64  `json:"id"`
	} `json:"user"`
}

// maxChangeCommentPages bounds listChangeComments' walk: 20 pages of 100 = 2000 comments, the
// same bound deskflip's read of the same thread stops at (deskkit's forgeMaxEventPages). On a
// public repo anyone can comment, so an unbounded walk would let a flooded thread spend the
// reviewer App's API budget without limit.
const maxChangeCommentPages = 20

// listChangeComments returns EVERY comment on the PR, walking all pages in order. It serves
// `ready`'s refuse-only not-reverted check and nothing else (medici-finance/assay#6254): the
// post-flip backstop's revert comment is posted last, so a read of the first page alone would
// miss it on a long thread and read as "not reverted". A page that cannot be read fails the whole
// read, and the caller refuses could-not-check. So does a thread whose last page under
// maxChangeCommentPages is still full: the read cannot show it saw the newest comment, and a
// truncated read is never "not reverted" (a thread of exactly 2000 comments refuses too, the
// conservative side).
func (c *ghClient) listChangeComments(pr int) ([]deskkit.Comment, error) {
	var out []deskkit.Comment
	for page := 1; page <= maxChangeCommentPages; page++ {
		var chunk []issueCommentRow
		path := fmt.Sprintf("/repos/%s/%s/issues/%d/comments?per_page=100&page=%d", c.owner, c.repo, pr, page)
		more, err := c.getPage(path, &chunk)
		if err != nil {
			return nil, err
		}
		for _, r := range chunk {
			out = append(out, deskkit.Comment{
				DatabaseID: r.ID,
				Author:     deskkit.Account{Login: r.User.Login, ID: r.User.ID},
				Body:       r.Body,
				URL:        r.HTMLURL,
			})
		}
		if !more && len(chunk) < 100 {
			return out, nil
		}
	}
	return nil, fmt.Errorf("PR #%d's comment thread runs past %d pages of 100, so it was not read to the end",
		pr, maxChangeCommentPages)
}

// fetchPRTrustPayload runs the trust-gate GraphQL QUERY (deskkit.PRTrustQuery) and
// returns the raw response body for deskkit.ParsePRTrustPayload. A read, not a
// mutation — GraphQL rides POST but changes nothing.
func (c *ghClient) fetchPRTrustPayload(pr int) ([]byte, error) {
	in := map[string]any{
		"query": deskkit.PRTrustQuery,
		"variables": map[string]any{
			"owner": c.owner, "name": c.repo, "number": pr,
		},
	}
	var raw json.RawMessage
	if err := c.doJSON(http.MethodPost, "/graphql", in, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// fetchIssueTrustPayload is the ISSUE form of the above: same GraphQL read, deskkit's
// IssueTrustQuery (issue body edit time + comment events — an issue has no reviews or
// review threads, which is the whole difference between the two queries).
func (c *ghClient) fetchIssueTrustPayload(n int) ([]byte, error) {
	in := map[string]any{
		"query": deskkit.IssueTrustQuery,
		"variables": map[string]any{
			"owner": c.owner, "name": c.repo, "number": n,
		},
	}
	var raw json.RawMessage
	if err := c.doJSON(http.MethodPost, "/graphql", in, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// prTrustPayload / issueTrustPayload are the STRUCTURED trust seam trustGate reads through,
// so the gate runs identically over a GitHub GraphQL read (fetch + parse, here) and a typed
// Forge read (forge_gitlab's PRTrustEvents, forgeBackend). deskkit.TrustPayload carries the
// same three fields the parser returns — the body-edit time, the content events, and whether
// the read was COMPLETE — so a caller reduces them with deskkit.Blessed without knowing which
// forge produced them.
func (c *ghClient) prTrustPayload(n int) (*deskkit.TrustPayload, error) {
	raw, err := c.fetchPRTrustPayload(n)
	if err != nil {
		return nil, err
	}
	be, ev, complete, perr := deskkit.ParsePRTrustPayload(raw)
	if perr != nil {
		return nil, perr
	}
	return &deskkit.TrustPayload{BodyEdited: be, Events: ev, Complete: complete}, nil
}

func (c *ghClient) issueTrustPayload(n int) (*deskkit.TrustPayload, error) {
	raw, err := c.fetchIssueTrustPayload(n)
	if err != nil {
		return nil, err
	}
	be, ev, complete, perr := deskkit.ParseIssueTrustPayload(raw)
	if perr != nil {
		return nil, perr
	}
	return &deskkit.TrustPayload{BodyEdited: be, Events: ev, Complete: complete}, nil
}

// prTrustGate enforces the desk trust gate (deskkit/trust.go) on a mutating verb's
// target PR: a PR authored outside the compiled-in trusted set (login AND numeric id
// checked — both forges carry them) with no CURRENT blessing is REFUSED (exit 5,
// audited) — deskpost must never post a verdict, comment, or ready-flip on unvetted
// third-party work. Blessing is bless-then-edit aware (deskkit.Blessed);
// an unverifiable trust read is exit 6, never a guess.
func prTrustGate(c postBackend, pr int, authorLogin string, authorID int64) error {
	return trustGate(c, kindPR, pr, authorLogin, authorID)
}

// trustGate is the ONE implementation for BOTH object kinds — `comment` can land on either
// since #296, and an issue in a PUBLIC repo is exactly the surface the gate was
// built for: arbitrary external users can open one, and the desk must not comment on unvetted
// third-party text until the blessing authority has blessed it. The two kinds differ only in which GraphQL
// query/parser pair reads the thread; keeping one body means a future tightening (say, the
// hash-pinned blessing in deskkit's TODO) cannot land on PRs and miss issues, which is
// precisely how a gate acquires a seam.
//
// The selector is the TYPED targetKind, not a string: a stringly-typed selector is itself a
// seam — a mismatched literal ("Issue" for "issue") would silently send an issue through the
// PR query. It fails closed today (the PR query returns no blessing, so the gate refuses),
// but "fails closed by luck" is not a property worth keeping when the compiler can remove
// the possibility.
func trustGate(c postBackend, k targetKind, n int, authorLogin string, authorID int64) error {
	if deskkit.TrustedAuthorID(authorLogin, authorID) {
		return nil
	}
	kind := k.String()
	get := c.prTrustPayload
	if k == kindIssue {
		get = c.issueTrustPayload
	}
	tp, err := get(n)
	if err != nil {
		return deskkit.Unverifiable(fmt.Sprintf("cannot read trust events for %s #%d (trust gate)", kind, n), err)
	}
	if !tp.Complete || !deskkit.Blessed(tp.BodyEdited, tp.Events) {
		return deskkit.Refused(fmt.Sprintf(
			"refused: %s #%d author %q is not a trusted desk identity and carries no current blessing "+
				"(trust gate) — a comment from the configured blessing authority on the %s admits it; edits after a blessing re-quarantine",
			kind, n, authorLogin, kind))
	}
	return nil
}

// markReadyForReview flips a draft PR to ready via the GraphQL mutation (the only GitHub
// API for this transition; `gh pr ready` uses the same). This is deskpost's SOLE
// mutating verb beyond review/comment — there is no merge, close, or edit, and no un-ready
// except convertToDraft below, which only the post-flip backstop calls.
func (c *ghClient) markReadyForReview(nodeID string) error {
	q := `mutation($id:ID!){markPullRequestReadyForReview(input:{pullRequestId:$id}){pullRequest{isDraft}}}`
	in := map[string]any{"query": q, "variables": map[string]any{"id": nodeID}}
	var out struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := c.doJSON(http.MethodPost, "/graphql", in, &out); err != nil {
		return err
	}
	if len(out.Errors) > 0 {
		return deskkit.Unverifiable("markPullRequestReadyForReview GraphQL error: "+out.Errors[0].Message, nil)
	}
	return nil
}

// mergeRequirements is deskkit.ReadMergeRequirements, the same GraphQL read the typed GitHub
// backend makes, so the two cannot diverge. Its one caller is `ready`'s post-flip
// backstop, on a BLOCKED read (#6508).
func (c *ghClient) mergeRequirements(pr int) (*deskkit.MergeRequirements, error) {
	return deskkit.ReadMergeRequirements(func(body, out any) error { return c.doJSON(http.MethodPost, "/graphql", body, out) },
		c.owner, c.repo, pr)
}

// convertToDraft returns a ready PR to draft via the GraphQL mutation. Its ONE caller is
// `ready`'s post-flip backstop (#6242), after the forge reports the just-flipped PR DIRTY,
// or BLOCKED with a merge requirement unmet or unreadable (#6508); it is never a verb of its
// own. Ruling:
// https://github.com/medici-finance/assay/issues/6242#issuecomment-6812384155
func (c *ghClient) convertToDraft(nodeID string) error {
	q := `mutation($id:ID!){convertPullRequestToDraft(input:{pullRequestId:$id}){pullRequest{isDraft}}}`
	in := map[string]any{"query": q, "variables": map[string]any{"id": nodeID}}
	var out struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := c.doJSON(http.MethodPost, "/graphql", in, &out); err != nil {
		return err
	}
	if len(out.Errors) > 0 {
		return deskkit.Unverifiable("convertPullRequestToDraft GraphQL error: "+out.Errors[0].Message, nil)
	}
	return nil
}

// readMergeHold / setMergeHold / openMergeHold: the ghClient path is GitHub-only (branch protection is
// GitHub's server-side twin — the forge-gitlab merge-hold brief), so both are the typed
// not-applicable, unconditionally, and issue no request.
func (c *ghClient) readMergeHold(pr int) (*deskkit.MergeHold, error) {
	return &deskkit.MergeHold{State: deskkit.MergeHoldNotApplicable}, nil
}

func (c *ghClient) setMergeHold(pr int, in deskkit.MergeHoldUpdate) error {
	return deskkit.ErrMergeHoldNotApplicable
}

func (c *ghClient) openMergeHold(pr int) error {
	return deskkit.ErrMergeHoldNotApplicable
}

// RepoVisibility implements deskkit.RepoInfoFetcher for the App-authenticated client.
func (c *ghClient) RepoVisibility(owner, repo string) (string, error) {
	path := fmt.Sprintf("/repos/%s/%s", owner, repo)
	var info struct {
		Visibility string `json:"visibility"`
	}
	if err := c.doJSON(http.MethodGet, path, nil, &info); err != nil {
		return "", err
	}
	if info.Visibility == "" {
		return "", fmt.Errorf("repo %s/%s has no .visibility field in API response", owner, repo)
	}
	return info.Visibility, nil
}

// NOTE: the public-repo write gate no longer consults a per-item reaction surface
// (deskkit.PublicRepoGate reads only live visibility and the configured :public or :internal
// tag), so
// ghClient implements just RepoVisibility from deskkit.RepoInfoFetcher — the former
// reaction-reading method is gone.
