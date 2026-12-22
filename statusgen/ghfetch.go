package main

// ghfetch.go — the ONLY network code in statusgen (derived-board/03).
//
// It reads GitHub's REST API only (never the GraphQL API — Verify row 8 pins this)
// to turn a repo's pull requests and their reviews into the witness records the
// lifecycle fold consumes. It is the "fetch half" prlink.go (brief 02) named as
// belonging here.
//
// Three-state contract (docs/three-state-instrument-rule.md), enforced at every
// exit: a fetch either SUCCEEDS (lookedAt=true, records returned) or reports
// lookedAt=false WITH the HTTP status / transport error as the reason. It NEVER
// returns an empty slice that reads like "nothing found" for a call that actually
// failed — an auth failure is an `unknown`, never a clean board.
//
// Testability: all HTTP goes through the httpDoer seam, so go test injects a
// recorded-response double and never touches the network (the offline envelope).
// Read-only endpoints only: GET /pulls and GET /pulls/{n}/reviews, plus the two
// `--corroborate` ruling-link reads (decisionruling.go): GET
// /issues/comments/{id} and GET /issues/{n}.

import (
	"github.com/medici-finance/assay/statusgen/workref/trailers"

	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// httpDoer is the seam every request goes through. *http.Client satisfies it; a
// test injects a recorded-response double.
type httpDoer interface {
	Do(*http.Request) (*http.Response, error)
}

// ghClient is a minimal read-only GitHub REST client.
type ghClient struct {
	doer  httpDoer
	base  string // API base, e.g. https://api.github.com
	token string
	// gl, when set, reads a GitLab-hosted repository's merge requests, their
	// files and its open issues' labels through deskread instead (#7252).
	gl *deskreadReader
}

// githubAPIBase is the default REST base.
const githubAPIBase = "https://api.github.com"

// newGHClient builds a client with a bounded-timeout http.Client. token may be
// empty (an unauthenticated call still reaches the API; a private repo then 404s,
// which surfaces as a could-not-check, not a clean board).
//
// Inside an admitted verifyrun or an admitted Verify row, token is ignored:
// the client carries only the verifier's run-scoped read-only credential, or
// refuses every request when there is none (admittedReadCredential, #6746).
// Every REST reader is built here, so no caller can pass an inherited
// credential into an admitted context.
func newGHClient(token string) *ghClient {
	if secret, why, admitted := admittedReadCredential(); admitted {
		if why != "" {
			return &ghClient{doer: runCredentialDoer{why}, base: githubAPIBase}
		}
		token = secret
	}
	return &ghClient{
		doer:  ciForgeReadDoer(&http.Client{Timeout: 30 * time.Second}),
		base:  githubAPIBase,
		token: token,
	}
}

// resolveGitHubToken reads the API token from --token-file if given, else from
// GITHUB_TOKEN. A missing token is not an error here (the caller decides whether a
// repo needs auth); an unreadable --token-file IS an error.
func resolveGitHubToken(tokenFile string) (string, error) {
	if tokenFile != "" {
		b, err := os.ReadFile(tokenFile)
		if err != nil {
			return "", fmt.Errorf("reading --token-file %s: %w", tokenFile, err)
		}
		return strings.TrimSpace(string(b)), nil
	}
	return strings.TrimSpace(os.Getenv("GITHUB_TOKEN")), nil
}

// ghPull is the subset of a REST pull object this tool reads.
type ghPull struct {
	Number         int    `json:"number"`
	State          string `json:"state"` // "open" | "closed"
	Draft          bool   `json:"draft"`
	Body           string `json:"body"`
	MergedAt       string `json:"merged_at"`        // "" (null) when not merged
	MergeCommitSHA string `json:"merge_commit_sha"` // the merge SHA on the base branch
	Head           struct {
		SHA string `json:"sha"`
		Ref string `json:"ref"` // branch name — read ONLY by the declared reconcile --backfill fallback (reconcilebackfill.go); the normal derivation never branch-name-guesses
	} `json:"head"`
	// Base is the branch the pull targets and the repository's default branch
	// as the forge reports them. A merge counts as a delivery only when the
	// two match (defaultBranchMerge, #8886).
	Base struct {
		Ref  string `json:"ref"`
		Repo struct {
			DefaultBranch string `json:"default_branch"`
		} `json:"repo"`
	} `json:"base"`
}

// defaultBranchMerge reports whether p merged INTO the repository's default
// branch. It is the one test every reconcile reader of a pull list applies
// before it treats the pull as merged: a pull merged into any other base (a
// stacking branch) never reached the default branch through that merge, so it
// is not a delivery (#8886). Base fields left empty in a hand-built pull
// compare equal; a forge-read list never reaches a reader that way, because
// admitPulls refuses a merged pull with either field missing.
func (p ghPull) defaultBranchMerge() bool {
	return p.MergedAt != "" && p.Base.Ref == p.Base.Repo.DefaultBranch
}

// admitPulls is the one door every forge-read pull list passes before any
// reader sees it (fetchAllPulls on GitHub, gitlabAllPulls on GitLab). It drops
// each pull merged into a base other than the default branch, so no reader of
// the list, present or future, can count that merge as a delivery (#8886). A
// merged pull that does not say which branch it merged into, or what the
// default branch is, cannot be placed: the whole list is then a could-not-check
// (why is set) rather than a list with that pull's credit guessed either way.
func admitPulls(pulls []ghPull) (kept []ghPull, why string) {
	kept = make([]ghPull, 0, len(pulls))
	for _, p := range pulls {
		if p.MergedAt == "" {
			kept = append(kept, p)
			continue
		}
		if p.Base.Ref == "" || p.Base.Repo.DefaultBranch == "" {
			return nil, fmt.Sprintf("PR #%d is reported merged with no base branch (%q) or default branch (%q), so whether its merge reached the default branch is unknown",
				p.Number, p.Base.Ref, p.Base.Repo.DefaultBranch)
		}
		if p.defaultBranchMerge() {
			kept = append(kept, p)
		}
	}
	return kept, ""
}

// ghRestReview is the subset of a REST review object this tool reads. It is a
// SEPARATE type from corroborate.go's ghReview (which models the `gh pr view
// --json reviews` shape and cannot carry commit_id); this one reads the REST
// endpoint's own JSON, where commit_id IS returned.
type ghRestReview struct {
	State    string `json:"state"` // "APPROVED" | "CHANGES_REQUESTED" | "DISMISSED" | ...
	CommitID string `json:"commit_id"`
	User     struct {
		Login string `json:"login"`
	} `json:"user"`
}

// fetchAllPullsMaxPages bounds the walk so a forge that never returns a short
// page cannot spin it forever. It is a safety bound, not a size limit: at 100
// pulls a page it is 100,000 pulls, and a walk that reaches it is reported as
// a could-not-check, never as a complete list. A variable only so a test can
// reach the bound without serving 1,000 pages.
var fetchAllPullsMaxPages = 1000

// fetchAllPulls pages through EVERY open-or-closed PR for repo and returns the
// raw pulls, untouched by the trailer filter — the shared paging loop behind
// both ListPRs (trailer-only, the normal derivation) and the declared
// reconcile --backfill fallback (reconcilebackfill.go), which is the ONLY
// caller allowed to look at a pull with no trailer. Every page passes
// admitPulls, so a pull merged into a side branch never leaves this function
// (#8886). lookedAt is false with an HTTP/transport reason on any failure.
//
// The walk ends only on a short page. It used to stop after 20 full pages and
// return the 2,000 newest pulls as if they were all of them, so a repository
// past 2,000 pull requests silently lost its oldest witnesses (#1969). Reaching
// the safety bound is now a could-not-check with the count read so far.
func (c *ghClient) fetchAllPulls(repo string) (pulls []ghPull, lookedAt bool, reason string) {
	if c.gl != nil {
		return gitlabAllPulls(*c.gl, repo)
	}
	const perPage = 100
	for page := 1; page <= fetchAllPullsMaxPages; page++ {
		url := fmt.Sprintf("%s/repos/%s/pulls?state=all&per_page=%d&page=%d", c.base, repo, perPage, page)
		body, status, err := c.get(url)
		if err != nil {
			return nil, false, err.Error()
		}
		if status != http.StatusOK {
			return nil, false, httpReason(status, body)
		}
		var batch []ghPull
		if err := json.Unmarshal(body, &batch); err != nil {
			return nil, false, fmt.Sprintf("HTTP 200 but response did not parse as a pulls list: %v", err)
		}
		pulls = append(pulls, batch...)
		if len(batch) < perPage {
			kept, why := admitPulls(pulls)
			if why != "" {
				return nil, false, why
			}
			return kept, true, "" // a short page: the list is complete
		}
	}
	return nil, false, fmt.Sprintf("the pull list was still returning full pages after %d pages (%d pulls), so it is not provably complete", fetchAllPullsMaxPages, len(pulls))
}

// ListPRs fetches every open-or-closed PR for repo and returns one PRRecord per
// PR that carries EXACTLY ONE `Brief:` trailer (the only PR→brief edge for the
// normal derivation — no title or branch-name guessing). A PR merged into the
// default branch becomes prMerged; an open PR becomes prOpen; a closed-unmerged
// PR becomes prClosed. A PR merged into any other base yields no record at all
// (#8886): it is not a delivery, and it is no longer open work either. lookedAt is false with an HTTP/transport
// reason on any failure.
func (c *ghClient) ListPRs(repo string) (prs []PRRecord, lookedAt bool, reason string) {
	pulls, lookedAt, reason := c.fetchAllPulls(repo)
	if !lookedAt {
		return nil, false, reason
	}
	return prRecordsFromPulls(pulls), true, ""
}

// prRecordsFromPulls is ListPRs' trailer filter over an already-fetched pull
// list, so a caller that also needs the raw pulls (reconcile --backfill) pages
// the list once instead of twice.
func prRecordsFromPulls(pulls []ghPull) (prs []PRRecord) {
	for _, p := range pulls {
		ref, ok := singleBriefTrailer(p.Body)
		if !ok {
			continue // unlinked or multi-linked: not a derivable PR→brief edge
		}
		rec := PRRecord{
			BriefRef: ref,
			Number:   p.Number,
			HeadSHA:  p.Head.SHA,
		}
		switch {
		case p.MergedAt != "" && !p.defaultBranchMerge():
			continue // merged into a side branch: never reached the default branch (#8886)
		case p.MergedAt != "":
			rec.State = prMerged
			rec.MergeSHA = p.MergeCommitSHA
		case p.State == "open":
			rec.State = prOpen
			rec.Draft = p.Draft
		default:
			rec.State = prClosed
		}
		prs = append(prs, rec)
	}
	return prs
}

// ReviewsAtHead reports whether pr carries an APPROVED review at headSHA. It is
// NOT a gate:model `done` witness: it binds neither the reviewer identity nor the
// delivering PR, so the reconcile fold decides `done` through autoflip.go's
// decideModelFlip instead and never calls this. lookedAt is false with a reason
// on any failure.
func (c *ghClient) ReviewsAtHead(repo string, pr int, headSHA string) (approved, atHead, lookedAt bool, reason string) {
	url := fmt.Sprintf("%s/repos/%s/pulls/%d/reviews?per_page=100", c.base, repo, pr)
	body, status, err := c.get(url)
	if err != nil {
		return false, false, false, err.Error()
	}
	if status != http.StatusOK {
		return false, false, false, httpReason(status, body)
	}
	var reviews []ghRestReview
	if err := json.Unmarshal(body, &reviews); err != nil {
		return false, false, false, fmt.Sprintf("HTTP 200 but response did not parse as a reviews list: %v", err)
	}
	for _, r := range reviews {
		if r.State == "APPROVED" {
			approved = true
			if headSHA != "" && r.CommitID == headSHA {
				atHead = true
			}
		}
	}
	return approved, atHead, true, ""
}

// GetIssueComment reads ONE issue comment by id (GET
// /repos/{repo}/issues/comments/{id}) — the ruling-link resolution
// decisionruling.go performs for `--corroborate`. It returns the raw body and HTTP
// status so the caller can tell an observed 404/410 (the comment is gone) from a
// fetch that never completed (err != nil); it never interprets either itself.
func (c *ghClient) GetIssueComment(repo string, id int64) ([]byte, int, error) {
	return c.get(fmt.Sprintf("%s/repos/%s/issues/comments/%d", c.base, repo, id))
}

// GetIssue reads ONE issue (GET /repos/{repo}/issues/{n}) — the decision issue a
// ruling comment sits on, whose body carries the decision-gate marker. Same raw
// (body, status, err) contract as GetIssueComment.
func (c *ghClient) GetIssue(repo string, n int) ([]byte, int, error) {
	return c.get(fmt.Sprintf("%s/repos/%s/issues/%d", c.base, repo, n))
}

// get performs one authenticated GET, returning body + status. A transport error
// is returned as an error whose message begins with "HTTP" so the three-state
// reason is uniform (the offline arm and an auth failure read the same way to the
// caller and to the Verify assertions).
func (c *ghClient) get(url string) ([]byte, int, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("HTTP request build failed: %v", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	perfCountHTTP()
	resp, err := c.doer.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("HTTP transport error: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("HTTP %d but body read failed: %v", resp.StatusCode, err)
	}
	return body, resp.StatusCode, nil
}

// httpReason renders a non-200 status into a stable "HTTP <code>: <message>"
// reason. It lifts GitHub's JSON `message` field when present so the operator sees
// "Bad credentials" rather than a bare code.
func httpReason(status int, body []byte) string {
	msg := ""
	var e struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &e) == nil {
		msg = e.Message
	}
	if msg == "" {
		msg = http.StatusText(status)
	}
	return "HTTP " + strconv.Itoa(status) + ": " + msg
}

// singleBriefTrailer returns the brief ref of a body carrying EXACTLY ONE `Brief:`
// trailer (outside fenced code), reusing prlink.go's classifier for the count so
// the fetch half and the tree half agree on what a link is. ok is false for an
// unlinked or multi-linked body.
func singleBriefTrailer(body string) (string, bool) {
	var refs []string
	for _, t := range trailers.Scan([]byte(body)) {
		if t.Kind == trailers.TrailerBrief {
			refs = append(refs, t.Value)
		}
	}
	if len(refs) != 1 {
		return "", false
	}
	return refs[0], true
}
