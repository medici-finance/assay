package deskkit

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/medici-finance/assay/forgeread/adapters"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

// forge_github_golden_test.go — TestForgeGithubGolden pins the GitHub Forge implementation's
// observable behavior per operation: the request(s) it emits (method, path, query, and body
// for writes), the mapped result, and the error classification. This IS the single-point-of-
// failure control the brief names — the corpus proving the extraction changed nothing at the
// wire. Regenerate with `go test ./tools/desk/internal/deskkit/ -run TestForgeGithubGolden
// -update` after an INTENTIONAL behavior change; an unintentional one shows as a diff.

var updateGolden = flag.Bool("update", false, "regenerate the forge golden corpus")

// reqCapture is one HTTP request the implementation emitted, in a wire-stable form.
type reqCapture struct {
	Method string          `json:"method"`
	Path   string          `json:"path"`
	Query  string          `json:"query,omitempty"`
	Body   json.RawMessage `json:"body,omitempty"`
}

// capture is the full observable footprint of one operation.
type capture struct {
	Requests []reqCapture    `json:"requests"`
	Result   json.RawMessage `json:"result,omitempty"`
	Err      string          `json:"err,omitempty"`
	NotFound *bool           `json:"not_found,omitempty"`
}

// goldenServer records every request and serves canned JSON keyed by a small router. The
// per-page datasets are deliberately under 100 entries so a single page is fetched — which
// pins that the client sends per_page=100 (not GitHub's truncating default of 30) and stops
// on the short page. The dedicated "walk_two_pages" case proves the multi-page continuation.
type goldenServer struct {
	srv      *httptest.Server
	requests []reqCapture

	reviews    []map[string]any
	files      []map[string]any
	status     map[string]any
	checks     map[string]any
	suites     map[string]any
	reqChecks  map[string]any
	brRules    []map[string]any // branch-rules read (the RULESET half of the required set); nil serves `[]`
	reactions  []map[string]any
	pull       map[string]any
	issue      map[string]any
	repo       map[string]any
	createResp map[string]any
	graphql    map[string]any
	timeline   []map[string]any
	prLabels   []map[string]any
	// labelCreateStatus, when set, is the status the label-create route returns instead of
	// 201 — 422 is GitHub's "already exists", the SUCCESS case for an idempotent ensure.
	labelCreateStatus int
	// labelDeleteStatus likewise: 404 is "already absent", the success case for a removal.
	labelDeleteStatus int
	// contentsGet is the Contents-API read response (ReadFile / WriteFile idempotency read).
	// When contentsGetStatus is set (e.g. 404), the GET returns that status instead — the
	// "file absent → create" path.
	contentsGet       map[string]any
	contentsGetStatus int
	// contentsPut is the Contents-API write response (WriteFile). Served with 201.
	contentsPut map[string]any
	// fileEntry is the GraphQL answer to ReadFile's tree-entry lookup (the FileEntryMode
	// query). When nil, the entry served is a regular file (mode 100644) holding the blob
	// contentsGet names, so a case that serves a plain file needs no second fixture.
	fileEntry map[string]any
	// pullsList is the GET /pulls list response (OpenChangeForBranch's head-filtered read).
	pullsList         []map[string]any
	incrementalIssues []map[string]any
	// searchIssues is the GET /search/issues response (SearchIssues).
	searchIssues map[string]any
	// repoLabels is the GET /repos/{o}/{r}/labels response (ListLabels).
	repoLabels []map[string]any
	// forceStatus, when set for a path suffix, returns that HTTP status (error-mapping cases).
	forceStatus map[string]int
	// bigReviewPages: when true, /reviews returns 100 entries on page 1, 1 on page 2.
	bigReviewPages bool
	// rulesetsList / rulesetDetails are op 40's `rulesets` kind two-hop fixtures: the LIST
	// response (id + name only, no rules/bypass_actors) and, keyed by id as a string, each
	// entry's DETAIL response.
	rulesetsList   []map[string]any
	rulesetDetails map[string]map[string]any
	// actionsWorkflowPerm / actionsForkPRApproval / actionsPrivateForkPR / vulnReporting are
	// op 40's four remaining fixed-endpoint kinds.
	actionsWorkflowPerm   map[string]any
	actionsForkPRApproval map[string]any
	actionsPrivateForkPR  map[string]any
	vulnReporting         map[string]any
	// forge-neutral brief 14's run and gate-approval routes: workflowRuns is the per-workflow runs
	// LIST response (RunWorkflow's correlation read), pendingDeployments a run's pending
	// deployments (ApproveGate's resolve read), and run the single-run read (RunStatus). The
	// dispatch and approval POSTs answer 204 / 200 with no fixture.
	workflowRuns       map[string]any
	pendingDeployments []map[string]any
	run                map[string]any
	// runLogZip is the archive the run-log route redirects to (forge-neutral brief 17's RunLog).
	runLogZip []byte
	// fileCommits is the path-filtered commits LIST (ListFileCommits) and commitPulls the
	// commit's associated-PRs LIST (ListCommitChanges).
	fileCommits []map[string]any
	commitPulls []map[string]any
	// pullCommits is a pull request's commits LIST (op 57, forge-neutral brief 33), served on page 1.
	pullCommits []map[string]any
	// gitBlobs is the git blobs API, keyed by object id: ReadFile's second read of a file the
	// Contents API served with its content left out (#7933). An id with no entry is a 404.
	gitBlobs map[string]map[string]any
}

var (
	gPull      = regexp.MustCompile(`^/repos/[^/]+/[^/]+/pulls/[0-9]+$`)
	gPullsRoot = regexp.MustCompile(`^/repos/[^/]+/[^/]+/pulls$`)
	gReviews   = regexp.MustCompile(`/pulls/[0-9]+/reviews$`)
	gFiles     = regexp.MustCompile(`/pulls/[0-9]+/files$`)
	gComments  = regexp.MustCompile(`/issues/[0-9]+/comments$`)
	gIssueNum  = regexp.MustCompile(`^/repos/[^/]+/[^/]+/issues/[0-9]+$`)
	gIssueRoot = regexp.MustCompile(`^/repos/[^/]+/[^/]+/issues$`)
	gStatus    = regexp.MustCompile(`/commits/[^/]+/status$`)
	gChecks    = regexp.MustCompile(`/commits/[^/]+/check-runs$`)
	gSuites    = regexp.MustCompile(`/commits/[^/]+/check-suites$`)
	gCommits   = regexp.MustCompile(`^/repos/[^/]+/[^/]+/commits$`)
	gCommitPRs = regexp.MustCompile(`^/repos/[^/]+/[^/]+/commits/[^/]+/pulls$`)
	gReqChecks = regexp.MustCompile(`/branches/[^/]+/protection/required_status_checks$`)
	gBrRules   = regexp.MustCompile(`^/repos/[^/]+/[^/]+/rules/branches/[^/]+$`)
	gRepo      = regexp.MustCompile(`^/repos/[^/]+/[^/]+$`)
	gReactions = regexp.MustCompile(`/issues/[0-9]+/reactions$`)
	gGitRef    = regexp.MustCompile(`^/repos/[^/]+/[^/]+/git/refs/.+$`)
	gGitRef1   = regexp.MustCompile(`^/repos/[^/]+/[^/]+/git/ref/.+$`)
	gTimeline  = regexp.MustCompile(`/issues/[0-9]+/timeline$`)
	gPRLabels  = regexp.MustCompile(`/issues/[0-9]+/labels$`)
	gPRLabel1  = regexp.MustCompile(`/issues/[0-9]+/labels/[^/]+$`)
	gRepoLabel = regexp.MustCompile(`^/repos/[^/]+/[^/]+/labels$`)
	gContents  = regexp.MustCompile(`^/repos/[^/]+/[^/]+/contents/`)
	gGitBlob   = regexp.MustCompile(`^/repos/[^/]+/[^/]+/git/blobs/([^/]+)$`)
	gSearchIss = regexp.MustCompile(`^/search/issues$`)

	// op 40's routes: the ruleset two-hop plus the four fixed-endpoint hardening kinds.
	gRulesetDetail        = regexp.MustCompile(`^/repos/[^/]+/[^/]+/rulesets/[0-9]+$`)
	gRulesets             = regexp.MustCompile(`^/repos/[^/]+/[^/]+/rulesets$`)
	gActionsWorkflowPerm  = regexp.MustCompile(`/actions/permissions/workflow$`)
	gActionsForkPRApprove = regexp.MustCompile(`/actions/permissions/fork-pr-contributor-approval$`)
	gActionsPrivateForkPR = regexp.MustCompile(`/actions/permissions/fork-pr-workflows-private-repos$`)
	gVulnReporting        = regexp.MustCompile(`/private-vulnerability-reporting$`)

	// forge-neutral brief 14's run and gate-approval routes.
	gWorkflowDispatch = regexp.MustCompile(`^/repos/[^/]+/[^/]+/actions/workflows/[^/]+/dispatches$`)
	gWorkflowRuns     = regexp.MustCompile(`^/repos/[^/]+/[^/]+/actions/workflows/[^/]+/runs$`)
	gRunPending       = regexp.MustCompile(`^/repos/[^/]+/[^/]+/actions/runs/[0-9]+/pending_deployments$`)
	gRun1             = regexp.MustCompile(`^/repos/[^/]+/[^/]+/actions/runs/[0-9]+$`)
	// forge-neutral brief 17's run-log and retry routes: the logs route answers a redirect to an
	// archive path (as GitHub redirects to a signed blob URL), which this server then serves.
	gRunLogs    = regexp.MustCompile(`^/repos/[^/]+/[^/]+/actions/runs/[0-9]+/logs$`)
	gRunArchive = regexp.MustCompile(`^/_run_archive/[0-9]+\.zip$`)
	gRunRerun   = regexp.MustCompile(`^/repos/[^/]+/[^/]+/actions/runs/[0-9]+/rerun-failed-jobs$`)

	// forge-neutral brief 33's pull-commits route (op 57).
	gPullCommits = regexp.MustCompile(`^/repos/[^/]+/[^/]+/pulls/[0-9]+/commits$`)
)

func (s *goldenServer) handler(w http.ResponseWriter, r *http.Request) {
	body, _ := readAllCompact(r)
	s.requests = append(s.requests, reqCapture{
		Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Body: body,
	})
	path := r.URL.Path

	for suffix, code := range s.forceStatus {
		if strings.HasSuffix(path, suffix) {
			w.WriteHeader(code)
			return
		}
	}

	enc := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	page := r.URL.Query().Get("page")

	switch {
	case r.Method == http.MethodGet && gContents.MatchString(path):
		if s.contentsGetStatus != 0 {
			w.WriteHeader(s.contentsGetStatus)
			return
		}
		enc(s.contentsGet)
	case r.Method == http.MethodGet && gGitBlob.MatchString(path) && s.gitBlobs[gGitBlob.FindStringSubmatch(path)[1]] != nil:
		enc(s.gitBlobs[gGitBlob.FindStringSubmatch(path)[1]])
	case r.Method == http.MethodPut && gContents.MatchString(path):
		w.WriteHeader(http.StatusCreated)
		enc(s.contentsPut)
	case r.Method == http.MethodPost && path == "/graphql" && bytes.Contains(body, []byte("query FileEntryMode(")):
		if s.fileEntry != nil {
			enc(s.fileEntry)
			return
		}
		sha, _ := s.contentsGet["sha"].(string)
		enc(map[string]any{"data": map[string]any{"repository": map[string]any{"object": map[string]any{
			"__typename": "Commit", "file": map[string]any{"mode": 0o100644, "oid": sha}}}}})
	case r.Method == http.MethodPost && path == "/graphql":
		enc(s.graphql)
	case r.Method == http.MethodGet && gTimeline.MatchString(path):
		if page != "" && page != "1" {
			enc([]map[string]any{})
			return
		}
		enc(s.timeline)
	case r.Method == http.MethodGet && gRepoLabel.MatchString(path):
		// The repo-wide label listing (ListLabels), distinct from the change's labels (gPRLabels).
		if page != "" && page != "1" {
			enc([]map[string]any{})
			return
		}
		enc(s.repoLabels)
	case r.Method == http.MethodPost && gRepoLabel.MatchString(path):
		if s.labelCreateStatus != 0 {
			w.WriteHeader(s.labelCreateStatus)
			return
		}
		w.WriteHeader(http.StatusCreated)
		enc(map[string]any{"name": "x"})
	case r.Method == http.MethodGet && gSearchIss.MatchString(path):
		enc(s.searchIssues)
	case r.Method == http.MethodDelete && gPRLabel1.MatchString(path):
		if s.labelDeleteStatus != 0 {
			w.WriteHeader(s.labelDeleteStatus)
			return
		}
		w.WriteHeader(http.StatusOK)
		enc([]map[string]any{})
	case r.Method == http.MethodGet && gPRLabels.MatchString(path):
		if page != "" && page != "1" {
			enc([]map[string]any{})
			return
		}
		enc(s.prLabels)
	case r.Method == http.MethodPost && gPRLabels.MatchString(path):
		w.WriteHeader(http.StatusOK)
		enc(s.prLabels)
	case r.Method == http.MethodGet && gReactions.MatchString(path):
		enc(s.reactions)
	case r.Method == http.MethodGet && gReviews.MatchString(path):
		if s.bigReviewPages {
			if page == "" || page == "1" {
				enc(makeReviews(100))
			} else if page == "2" {
				enc(makeReviews(1))
			} else {
				enc([]map[string]any{})
			}
			return
		}
		if page != "" && page != "1" {
			enc([]map[string]any{})
			return
		}
		enc(s.reviews)
	case r.Method == http.MethodPost && gReviews.MatchString(path):
		w.WriteHeader(http.StatusOK)
		enc(map[string]any{"id": 1})
	case r.Method == http.MethodGet && gFiles.MatchString(path):
		if page != "" && page != "1" {
			enc([]map[string]any{})
			return
		}
		enc(s.files)
	case r.Method == http.MethodGet && gStatus.MatchString(path):
		enc(s.status)
	case r.Method == http.MethodGet && gChecks.MatchString(path):
		enc(s.checks)
	case r.Method == http.MethodGet && gSuites.MatchString(path):
		enc(s.suites)
	case r.Method == http.MethodGet && gCommits.MatchString(path):
		enc(s.fileCommits)
	case r.Method == http.MethodGet && gCommitPRs.MatchString(path):
		enc(s.commitPulls)
	case r.Method == http.MethodGet && gBrRules.MatchString(path):
		if s.brRules == nil {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		enc(s.brRules)
	case r.Method == http.MethodGet && gReqChecks.MatchString(path):
		// A branch with no protection (or no required checks) answers 404 — the "nothing
		// required" case, distinct from a served object. A case that wants the 404 sets it via
		// forceStatus; a nil reqChecks here also 404s, matching an unprotected branch.
		if s.reqChecks == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		enc(s.reqChecks)
	case r.Method == http.MethodGet && gPullCommits.MatchString(path):
		if page != "" && page != "1" {
			enc([]map[string]any{})
			return
		}
		enc(s.pullCommits)
	case r.Method == http.MethodGet && gPull.MatchString(path):
		enc(s.pull)
	case r.Method == http.MethodPatch && gPull.MatchString(path):
		// EditChange (PATCH /pulls/{n}) — the response body is unread; 200 with the pull object.
		enc(s.pull)
	case r.Method == http.MethodGet && gPullsRoot.MatchString(path):
		// OpenChangeForBranch: GET /pulls?head=…&state=open returns a LIST.
		enc(s.pullsList)
	case r.Method == http.MethodPost && gPullsRoot.MatchString(path):
		w.WriteHeader(http.StatusCreated)
		enc(s.createResp)
	case r.Method == http.MethodPost && gComments.MatchString(path):
		w.WriteHeader(http.StatusCreated)
		enc(map[string]any{
			"id": 1, "node_id": "IC_node1",
			"html_url": "https://example/pull/7#issuecomment-1",
		})
	case r.Method == http.MethodGet && gIssueRoot.MatchString(path):
		enc(s.incrementalIssues)
	case r.Method == http.MethodPost && gIssueRoot.MatchString(path):
		w.WriteHeader(http.StatusCreated)
		enc(s.createResp)
	case (r.Method == http.MethodGet || r.Method == http.MethodPatch) && gIssueNum.MatchString(path):
		enc(s.issue)
	case r.Method == http.MethodDelete && gGitRef.MatchString(path):
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && gGitRef1.MatchString(path):
		// Single-reference read (RefExists). Present → 200 with the ref object; an absent ref is
		// driven via forceStatus (404), handled at the top of this handler.
		enc(map[string]any{"ref": "refs/heads/dispatch/item--01", "object": map[string]any{"sha": "abc123"}})
	case r.Method == http.MethodGet && gRulesetDetail.MatchString(path):
		id := path[strings.LastIndex(path, "/")+1:]
		d, ok := s.rulesetDetails[id]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		enc(d)
	case r.Method == http.MethodGet && gRulesets.MatchString(path):
		enc(s.rulesetsList)
	case r.Method == http.MethodGet && gActionsWorkflowPerm.MatchString(path):
		enc(s.actionsWorkflowPerm)
	case r.Method == http.MethodGet && gActionsForkPRApprove.MatchString(path):
		enc(s.actionsForkPRApproval)
	case r.Method == http.MethodGet && gActionsPrivateForkPR.MatchString(path):
		enc(s.actionsPrivateForkPR)
	case r.Method == http.MethodGet && gVulnReporting.MatchString(path):
		enc(s.vulnReporting)
	case r.Method == http.MethodPost && gWorkflowDispatch.MatchString(path):
		// The workflow-dispatch endpoint answers 204 with NO body — it does not hand back the
		// run it created, which is why RunWorkflow must correlate.
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && gWorkflowRuns.MatchString(path):
		enc(s.workflowRuns)
	case r.Method == http.MethodGet && gRunPending.MatchString(path):
		enc(s.pendingDeployments)
	case r.Method == http.MethodPost && gRunPending.MatchString(path):
		enc([]map[string]any{{"id": 1}})
	case r.Method == http.MethodGet && gRun1.MatchString(path):
		enc(s.run)
	case r.Method == http.MethodGet && gRunLogs.MatchString(path):
		id := strings.TrimSuffix(strings.TrimPrefix(path[strings.Index(path, "/runs/")+len("/runs/"):], ""), "/logs")
		http.Redirect(w, r, "/_run_archive/"+id+".zip", http.StatusFound)
	case r.Method == http.MethodGet && gRunArchive.MatchString(path):
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(s.runLogZip)
	case r.Method == http.MethodPost && gRunRerun.MatchString(path):
		w.WriteHeader(http.StatusCreated)
	case r.Method == http.MethodGet && gRepo.MatchString(path):
		enc(s.repo)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func readAllCompact(r *http.Request) (json.RawMessage, error) {
	if r.Body == nil {
		return nil, nil
	}
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r.Body)
	if buf.Len() == 0 {
		return nil, nil
	}
	var out bytes.Buffer
	if err := json.Compact(&out, buf.Bytes()); err != nil {
		return json.RawMessage(buf.Bytes()), nil
	}
	return json.RawMessage(out.Bytes()), nil
}

// ghB64 renders s as the base64 the Contents API returns for file content.
func ghB64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func makeReviews(n int) []map[string]any {
	out := make([]map[string]any, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, map[string]any{
			"id":           i + 1,
			"state":        "APPROVED",
			"commit_id":    "deadbeef",
			"user":         map[string]any{"login": "reviewer[bot]", "id": 42},
			"submitted_at": "2026-08-24T00:00:00Z",
		})
	}
	return out
}

func newGoldenServer(t *testing.T) *goldenServer {
	t.Helper()
	s := &goldenServer{forceStatus: map[string]int{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.handler))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *goldenServer) forge() *GitHubForge {
	return &GitHubForge{Token: "test-token", BaseURL: s.srv.URL, Client: s.srv.Client()}
}

var forgeTestRepo = ForgeRepo{Owner: "medici-finance", Name: "assay"}

func TestForgeGithubGolden(t *testing.T) {
	cases := []struct {
		name  string
		setup func(s *goldenServer)
		run   func(f *GitHubForge) (any, error)
	}{
		{
			name: "incremental_changes",
			setup: func(s *goldenServer) {
				s.pullsList = []map[string]any{{"number": 7, "state": "closed", "updated_at": "2026-10-01T12:00:00Z", "merged_at": "2026-10-01T12:00:00Z", "head": map[string]any{"sha": "head", "ref": "topic"}, "base": map[string]any{"sha": "base", "ref": "main", "repo": map[string]any{"full_name": forgeTestRepo.Slug()}}}}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.ChangesUpdatedSince(context.Background(), forgeTestRepo, adapters.UpdateQuery{})
			},
		},
		{
			name: "incremental_issues",
			setup: func(s *goldenServer) {
				s.incrementalIssues = []map[string]any{{"number": 8, "state": "closed", "state_reason": "not_planned", "updated_at": "2026-10-01T12:00:00Z", "title": "issue", "body": "body", "user": map[string]any{"id": 7, "login": "author", "type": "User"}}}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.IssuesUpdatedSince(context.Background(), forgeTestRepo, adapters.UpdateQuery{})
			},
		},
		{
			name: "get_pull_request",
			setup: func(s *goldenServer) {
				s.pull = map[string]any{
					"number": 7, "state": "open", "draft": true, "node_id": "PR_node",
					"changed_files": 3,
					"user":          map[string]any{"login": "worker[bot]", "id": 99},
					"head":          map[string]any{"sha": "abc123", "ref": "feat/x"},
					"base":          map[string]any{"ref": "main"},
					"html_url":      "https://example/pull/7",
					"labels":        []map[string]any{{"name": "authorization-needed"}},
					"mergeable":     true,
					"updated_at":    "2026-09-01T12:00:00Z",
				}
			},
			run: func(f *GitHubForge) (any, error) { return f.GetPullRequest(forgeTestRepo, 7) },
		},
		{
			// GitHub's `mergeable` is a JSON TRI-STATE, and null means "not computed yet".
			// It must not collapse to CONFLICTING (which would refuse a flip that should
			// proceed) nor to MERGEABLE (the fail-open half) — UNKNOWN is the only honest
			// mapping, and it is what the consuming gate reads as could-not-check.
			name: "get_pull_request_mergeable_unknown",
			setup: func(s *goldenServer) {
				s.pull = map[string]any{
					"number": 7, "state": "open", "draft": true, "node_id": "PR_node",
					"changed_files": 3,
					"user":          map[string]any{"login": "worker[bot]", "id": 99},
					"head":          map[string]any{"sha": "abc123", "ref": "feat/x"},
					"mergeable":     nil,
				}
			},
			run: func(f *GitHubForge) (any, error) { return f.GetPullRequest(forgeTestRepo, 7) },
		},
		{
			name: "get_pull_request_conflicting",
			setup: func(s *goldenServer) {
				s.pull = map[string]any{
					"number": 7, "state": "open", "draft": true, "node_id": "PR_node",
					"changed_files": 3,
					"user":          map[string]any{"login": "worker[bot]", "id": 99},
					"head":          map[string]any{"sha": "abc123", "ref": "feat/x"},
					"mergeable":     false,
				}
			},
			run: func(f *GitHubForge) (any, error) { return f.GetPullRequest(forgeTestRepo, 7) },
		},
		{
			name: "get_issue_plain",
			setup: func(s *goldenServer) {
				s.issue = map[string]any{"number": 12, "state": "open",
					"user": map[string]any{"login": "someone", "id": 5}}
			},
			run: func(f *GitHubForge) (any, error) { return f.GetIssue(forgeTestRepo, 12) },
		},
		{
			name: "get_issue_is_pull_request",
			setup: func(s *goldenServer) {
				s.issue = map[string]any{"number": 8, "state": "open",
					"user":         map[string]any{"login": "worker[bot]", "id": 99},
					"pull_request": map[string]any{"url": "https://example/pulls/8"}}
			},
			run: func(f *GitHubForge) (any, error) { return f.GetIssue(forgeTestRepo, 8) },
		},
		{
			name: "reviews_at_head",
			setup: func(s *goldenServer) {
				s.reviews = []map[string]any{
					{"id": 1, "state": "APPROVED", "commit_id": "abc123",
						"user": map[string]any{"login": "reviewer[bot]", "id": 42}, "body": "lgtm", "submitted_at": "2026-08-24T00:00:00Z"},
				}
			},
			run: func(f *GitHubForge) (any, error) { return f.ReviewsAtHead(forgeTestRepo, 7) },
		},
		{
			name:  "reviews_walk_two_pages",
			setup: func(s *goldenServer) { s.bigReviewPages = true },
			run: func(f *GitHubForge) (any, error) {
				rs, err := f.ReviewsAtHead(forgeTestRepo, 7)
				// Result omitted from the golden (101 synthetic entries); the point of this
				// case is the request SEQUENCE — page=1 (full) then page=2 (short, stop).
				return len(rs), err
			},
		},
		{
			name: "list_changed_files",
			setup: func(s *goldenServer) {
				s.files = []map[string]any{
					{"filename": "config/authz/token.go", "previous_filename": "secrets/auth/token.go", "status": "renamed"},
					{"filename": "docs/desk-tools.md", "status": "modified"},
				}
			},
			run: func(f *GitHubForge) (any, error) { return f.ListChangedFiles(forgeTestRepo, 7) },
		},
		{
			name: "checks_at_head",
			setup: func(s *goldenServer) {
				s.status = map[string]any{"state": "success", "total_count": 1,
					"statuses": []map[string]any{{"state": "success", "context": "ci/legacy", "created_at": "2026-08-24T00:00:00Z"}}}
				// Two runs, and the second carries NO id. The mapping of the forge's numeric
				// check-run id to the interface's string ID is what deskflip's check-only-CR
				// exemption matches a reviewer's citation against, and the id-less run pins
				// the fail-closed half: an absent id maps to "", never to "0", so a body
				// citing `0` can never match a run the forge never identified.
				s.checks = map[string]any{"total_count": 2,
					"check_runs": []map[string]any{
						{"id": 41234567890, "name": "go-test", "status": "completed", "conclusion": "success",
							"started_at": "2026-08-24T00:00:00Z", "completed_at": "2026-08-24T00:05:00Z",
							"app": map[string]any{"slug": "github-actions"}},
						{"name": "lint", "status": "completed", "conclusion": "success",
							"started_at": "2026-08-24T00:00:00Z", "completed_at": "2026-08-24T00:04:00Z"},
					}}
			},
			run: func(f *GitHubForge) (any, error) { return f.ChecksAtHead(forgeTestRepo, "abc123") },
		},
		{
			// #6234: the check suites at a head, including the shape the rollup cannot see — a
			// suite with no conclusion and ZERO runs. A null conclusion maps to "", and the run
			// count is the suite's latest_check_runs_count. One request: the suite list alone.
			name: "check_suites_at_head",
			setup: func(s *goldenServer) {
				s.suites = map[string]any{"total_count": 2,
					"check_suites": []map[string]any{
						{"id": 116700446469, "status": "completed", "conclusion": "success",
							"app": map[string]any{"slug": "github-actions"}, "latest_check_runs_count": 1,
							"created_at": "2026-11-11T20:09:57Z"},
						{"id": 116705687855, "status": "queued", "conclusion": nil,
							"app": map[string]any{"slug": "github-actions"}, "latest_check_runs_count": 0,
							"created_at": "2026-11-11T20:23:15Z"},
					}}
			},
			run: func(f *GitHubForge) (any, error) { return f.CheckSuitesAtHead(forgeTestRepo, "abc123") },
		},
		{
			// #6508: the merge-requirement read is ONE POST /graphql. A ruleset requires
			// build-test (absent from the rollup) and changelog (latest run SUCCESS after a
			// CANCELLED one); leak-sweep is required through the rollup's isRequired flag.
			name: "merge_requirements",
			setup: func(s *goldenServer) {
				s.graphql = map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": map[string]any{
					"mergeable": "MERGEABLE", "reviewDecision": "REVIEW_REQUIRED", "headRefOid": "abc123",
					"baseRef": map[string]any{"branchProtectionRule": nil, "rules": map[string]any{"totalCount": 1,
						"nodes": []any{map[string]any{"type": "REQUIRED_STATUS_CHECKS", "parameters": map[string]any{
							"requiredStatusChecks": []any{map[string]any{"context": "build-test"}, map[string]any{"context": "changelog"}}}}}}},
					"commits": map[string]any{"nodes": []any{map[string]any{"commit": map[string]any{"oid": "abc123",
						"statusCheckRollup": map[string]any{"contexts": map[string]any{"totalCount": 3, "nodes": []any{
							map[string]any{"__typename": "CheckRun", "name": "changelog", "status": "COMPLETED", "conclusion": "CANCELLED", "startedAt": "2026-11-11T20:00:00Z", "isRequired": true},
							map[string]any{"__typename": "CheckRun", "name": "changelog", "status": "COMPLETED", "conclusion": "SUCCESS", "startedAt": "2026-11-11T20:05:00Z", "isRequired": true},
							map[string]any{"__typename": "CheckRun", "name": "leak-sweep", "status": "IN_PROGRESS", "conclusion": nil, "startedAt": "2026-11-11T20:01:00Z", "isRequired": true},
						}}}}}}},
				}}}}
			},
			run: func(f *GitHubForge) (any, error) { return f.MergeRequirements(forgeTestRepo, 7) },
		},
		{
			// With every requirement met a second POST /graphql reads the base branch's push
			// restriction; the one answer here serves both. The list does not name the reader.
			name: "merge_requirements_push_restriction",
			setup: func(s *goldenServer) {
				s.graphql = map[string]any{"data": map[string]any{"viewer": map[string]any{"login": "assay-reviewer-app[bot]"},
					"repository": map[string]any{"pullRequest": map[string]any{
						"mergeable": "MERGEABLE", "reviewDecision": "APPROVED", "headRefOid": "abc123",
						"baseRef": map[string]any{
							"branchProtectionRule": map[string]any{"restrictsPushes": true, "pushAllowances": map[string]any{
								"totalCount": 1, "nodes": []any{map[string]any{"actor": map[string]any{"__typename": "User"}}}}},
							"rules": map[string]any{"totalCount": 0, "nodes": []any{}}},
						"commits": map[string]any{"nodes": []any{map[string]any{"commit": map[string]any{"oid": "abc123", "statusCheckRollup": nil}}}},
					}}}}
			},
			run: func(f *GitHubForge) (any, error) { return f.MergeRequirements(forgeTestRepo, 7) },
		},
		{
			// Branch protection with required checks in BOTH shapes GitHub serves: the legacy
			// flat `contexts` list and the newer `checks` array. The two are unioned, and a
			// context named in both (go-test) appears once. The legacy endpoint does not show
			// rulesets, so the branch-rules read follows and its contexts are unioned in
			// (changelog here; leak-sweep is named by both and appears once).
			name: "required_status_checks",
			setup: func(s *goldenServer) {
				s.reqChecks = map[string]any{
					"contexts": []string{"lint", "go-test"},
					"checks": []map[string]any{
						{"context": "go-test"}, {"context": "leak-sweep"},
					},
				}
				s.brRules = []map[string]any{{"type": "required_status_checks", "parameters": map[string]any{
					"required_status_checks": []map[string]any{{"context": "leak-sweep"}, {"context": "changelog"}}}}}
			},
			run: func(f *GitHubForge) (any, error) { return f.RequiredStatusChecks(forgeTestRepo, "main") },
		},
		{
			// An unprotected branch (or one whose classic protection requires no checks) answers
			// 404: the classic half is empty. With no rulesets either, the required set is
			// EMPTY — nothing required, no error.
			name: "required_status_checks_unprotected_branch",
			setup: func(s *goldenServer) {
				s.forceStatus["/required_status_checks"] = http.StatusNotFound
			},
			run: func(f *GitHubForge) (any, error) { return f.RequiredStatusChecks(forgeTestRepo, "main") },
		},
		{
			// #6198: the legacy endpoint 404s (classic protection requires nothing) while a
			// ruleset requires three contexts. The required set is the ruleset contexts.
			name: "required_status_checks_legacy_404_rulesets",
			setup: func(s *goldenServer) {
				s.forceStatus["/required_status_checks"] = http.StatusNotFound
				s.brRules = []map[string]any{{"type": "required_status_checks", "parameters": map[string]any{
					"required_status_checks": []map[string]any{
						{"context": "leak-sweep"}, {"context": "build-test"}, {"context": "changelog"}}}}}
			},
			run: func(f *GitHubForge) (any, error) { return f.RequiredStatusChecks(forgeTestRepo, "main") },
		},
		{
			name: "issue_reactions",
			setup: func(s *goldenServer) {
				s.reactions = []map[string]any{{"content": "+1", "user": map[string]any{"login": "ian", "type": "User", "id": 1}}}
			},
			run: func(f *GitHubForge) (any, error) { return f.IssueReactions(forgeTestRepo, 7) },
		},
		{
			name:  "repo_visibility",
			setup: func(s *goldenServer) { s.repo = map[string]any{"visibility": "public"} },
			run:   func(f *GitHubForge) (any, error) { return f.RepoVisibility(forgeTestRepo) },
		},
		{
			name: "create_draft_change",
			setup: func(s *goldenServer) {
				s.createResp = map[string]any{"number": 21, "node_id": "PR_new", "html_url": "https://example/pull/21"}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.CreateDraftChange(forgeTestRepo, DraftChangeInput{Title: "t", Body: "b", Head: "feat/x", Base: "main"})
			},
		},
		{
			name:  "post_comment",
			setup: func(s *goldenServer) {},
			run:   func(f *GitHubForge) (any, error) { return f.PostComment(forgeTestRepo, 7, "hello") },
		},
		{
			name:  "post_review",
			setup: func(s *goldenServer) {},
			run: func(f *GitHubForge) (any, error) {
				return nil, f.PostReview(forgeTestRepo, 7, ReviewInput{HeadSHA: "abc123", Event: "APPROVE", Body: "ok"})
			},
		},
		{
			name: "mark_ready_for_review",
			setup: func(s *goldenServer) {
				s.graphql = map[string]any{"data": map[string]any{"markPullRequestReadyForReview": map[string]any{"pullRequest": map[string]any{"isDraft": false}}}}
			},
			run: func(f *GitHubForge) (any, error) { return nil, f.MarkReadyForReview("PR_node") },
		},
		{
			// The post-flip backstop's revert (#6242) — the inverse mutation, same transport.
			name: "convert_to_draft",
			setup: func(s *goldenServer) {
				s.graphql = map[string]any{"data": map[string]any{"convertPullRequestToDraft": map[string]any{"pullRequest": map[string]any{"isDraft": true}}}}
			},
			run: func(f *GitHubForge) (any, error) { return nil, f.ConvertToDraft("PR_node") },
		},
		{
			// The applier-aware label-event read: `labeled` events survive with the actor
			// that applied them; every other timeline event is dropped, because only an
			// APPLICATION is an attestation.
			name: "list_label_events",
			setup: func(s *goldenServer) {
				s.timeline = []map[string]any{
					{"event": "labeled", "label": map[string]any{"name": "dispatched-tier:strong"},
						"actor": map[string]any{"login": "desk[bot]"}},
					{"event": "commented", "actor": map[string]any{"login": "someone"}},
					{"event": "unlabeled", "label": map[string]any{"name": "stale"},
						"actor": map[string]any{"login": "desk[bot]"}},
				}
			},
			run: func(f *GitHubForge) (any, error) { return f.ListLabelEvents(forgeTestRepo, 7) },
		},
		{
			// Op 64: the issue's whole label history, every labeled/unlabeled event with the actor's
			// login AND numeric id, an event whose label is unnamed kept (empty name), an actor-less
			// event carried with id 0; and whether an App acted under the actor's account.
			name: "issue_label_history",
			setup: func(s *goldenServer) {
				s.timeline = []map[string]any{
					{"event": "labeled", "created_at": "2026-10-01T10:00:00Z", "label": map[string]any{"name": "needs-decision"},
						"actor": map[string]any{"login": "desk[bot]", "id": 4242}},
					{"event": "commented", "actor": map[string]any{"login": "someone", "id": 7}},
					{"event": "unlabeled", "created_at": "2026-10-02T10:00:00Z", "label": map[string]any{"name": "needs-decision"},
						"actor": map[string]any{"login": "desk[bot]", "id": 4242}},
					{"event": "unlabeled", "created_at": "2026-10-03T10:00:00Z"},
					{"event": "unlabeled", "created_at": "2026-10-04T10:00:00Z", "label": map[string]any{"name": "risk:high"},
						"actor": map[string]any{"login": "owner", "id": 7}, "performed_via_github_app": nil},
					{"event": "unlabeled", "created_at": "2026-10-05T10:00:00Z", "label": map[string]any{"name": "risk:high"},
						"actor": map[string]any{"login": "owner", "id": 7}, "performed_via_github_app": map[string]any{"id": 9, "slug": "desk"}},
				}
			},
			run: func(f *GitHubForge) (any, error) { return f.IssueLabelHistory(forgeTestRepo, 7) },
		},
		{
			// The comment read is GraphQL because REST carries no `isMinimized`, and a
			// minimised comment must never be picked up for an edit. The author nodes are
			// shaped as GitHub's GraphQL API really renders them: a Bot actor's `login` is the
			// BARE slug (`worker`) with a `__typename` of "Bot", NOT the "<slug>[bot]" REST
			// rendering — ListComments must re-suffix it, or a worker never matches its own
			// workpad comment (#747). The golden result carries the
			// re-suffixed "worker[bot]".
			name: "list_comments",
			setup: func(s *goldenServer) {
				s.graphql = map[string]any{"data": map[string]any{"repository": map[string]any{
					"pullRequest": map[string]any{"comments": map[string]any{"nodes": []map[string]any{
						{"id": "IC_1", "databaseId": 11, "body": "first", "isMinimized": false,
							"createdAt": "2026-08-24T00:00:00Z", "url": "https://example/pull/7#issuecomment-11",
							"author": map[string]any{"login": "worker", "__typename": "Bot"}},
						{"id": "IC_2", "databaseId": 12, "body": "hidden", "isMinimized": true,
							"createdAt": "2026-08-24T00:01:00Z", "url": "https://example/pull/7#issuecomment-12",
							"author": map[string]any{"login": "worker", "__typename": "Bot"}},
					}}},
				}}}
			},
			run: func(f *GitHubForge) (any, error) { return f.ListComments(forgeTestRepo, 7) },
		},
		{
			// desktools-v2 brief 09 — the review-queue snapshot is ONE POST /graphql carrying
			// every open change with its reviews. The golden pins the document sent (the request
			// body), the REST rendering of each review (a Bot author re-suffixed to "<slug>[bot]",
			// databaseId as ID / Author.ID, commit.oid as CommitID, a null commit as ""), and the
			// fail-closed incompleteness: #8's reviews overflow the page (hasNextPage) and #9's
			// response carries no reviews connection at all — both come back
			// ReviewsComplete=false with NO reviews, never an empty-but-complete set.
			name: "review_queue_snapshot",
			setup: func(s *goldenServer) {
				pr := func(n int, head string, reviews any) map[string]any {
					m := map[string]any{
						"number": n, "title": "change", "body": "", "state": "OPEN", "isDraft": true,
						"createdAt": "2026-09-01T00:00:00Z", "lastEditedAt": nil,
						"author":           map[string]any{"login": "worker", "__typename": "Bot"},
						"mergeStateStatus": "CLEAN", "headRefOid": head, "headRefName": "feat/x", "baseRefName": "main",
						"labels":  map[string]any{"nodes": []map[string]any{{"name": "example-label"}}},
						"commits": map[string]any{"nodes": []map[string]any{}},
					}
					if reviews != nil {
						m["reviews"] = reviews
					}
					return m
				}
				complete := map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": []map[string]any{
					{"databaseId": 501, "author": map[string]any{"login": "reviewer", "__typename": "Bot", "databaseId": 42},
						"state": "CHANGES_REQUESTED", "commit": map[string]any{"oid": "old1"}, "body": "Verdict: request-changes",
						"submittedAt": "2026-09-01T01:00:00Z"},
					{"databaseId": 502, "author": map[string]any{"login": "example-human", "__typename": "User", "databaseId": 7},
						"state": "COMMENTED", "commit": nil, "body": "note", "submittedAt": "2026-09-01T02:00:00Z"},
					{"databaseId": 503, "author": map[string]any{"login": "reviewer", "__typename": "Bot", "databaseId": 42},
						"state": "APPROVED", "commit": map[string]any{"oid": "head7"}, "body": "Verdict: approve",
						"submittedAt": "2026-09-01T03:00:00Z"},
				}}
				overflow := map[string]any{"pageInfo": map[string]any{"hasNextPage": true}, "nodes": []map[string]any{
					{"databaseId": 601, "author": map[string]any{"login": "reviewer", "__typename": "Bot", "databaseId": 42},
						"state": "APPROVED", "commit": map[string]any{"oid": "head8"}, "body": "", "submittedAt": "2026-09-01T04:00:00Z"},
				}}
				s.graphql = map[string]any{"data": map[string]any{"repository": map[string]any{
					"pullRequests": map[string]any{"nodes": []map[string]any{
						pr(7, "head7", complete), pr(8, "head8", overflow), pr(9, "head9", nil),
					}},
				}}}
			},
			run: func(f *GitHubForge) (any, error) { return f.ReviewQueueSnapshot(forgeTestRepo) },
		},
		{
			name: "edit_comment",
			setup: func(s *goldenServer) {
				s.graphql = map[string]any{"data": map[string]any{"updateIssueComment": map[string]any{
					"issueComment": map[string]any{"databaseId": 11}}}}
			},
			run: func(f *GitHubForge) (any, error) { return nil, f.EditComment(forgeTestRepo, "IC_1", "new body") },
		},
		{
			// A locally composed id is not a thing this operation accepts: an EMPTY id is
			// refused before a request exists, and the golden's empty request list is the
			// assertion that nothing was written.
			name:  "edit_comment_refuses_an_empty_id",
			setup: func(s *goldenServer) {},
			run:   func(f *GitHubForge) (any, error) { return nil, f.EditComment(forgeTestRepo, "", "new body") },
		},
		{
			// The label reconciliation: ensure, then drop the stale same-family member, then
			// apply. The REQUEST SEQUENCE is the assertion — creating after applying, or
			// removing after applying, would leave the change momentarily wrong.
			name: "apply_labels",
			setup: func(s *goldenServer) {
				s.prLabels = []map[string]any{{"name": "size:xl"}, {"name": "keep-me"}}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.ApplyLabels(forgeTestRepo, 7, LabelChange{
					Target:         TargetChange,
					Add:            []LabelSpec{{Name: "size:s", Color: "c5def5", Description: "size"}},
					RemoveFamilies: []string{"size:"},
				})
			},
		},
		{
			// 422 on create is "already exists", which for an ENSURE is success — the golden
			// shows the reconciliation continuing past it rather than aborting.
			name: "apply_labels_existing_label_ok",
			setup: func(s *goldenServer) {
				s.labelCreateStatus = http.StatusUnprocessableEntity
				s.prLabels = []map[string]any{}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.ApplyLabels(forgeTestRepo, 7, LabelChange{
					Target: TargetChange,
					Add:    []LabelSpec{{Name: "approval-needed", Color: "0e8a16"}},
				})
			},
		},
		{
			// 404 on removal is "already absent", the success case for an idempotent removal
			// — and the label is NOT reported as removed, because it was not.
			name: "apply_labels_absent_removal_ok",
			setup: func(s *goldenServer) {
				s.labelDeleteStatus = http.StatusNotFound
			},
			run: func(f *GitHubForge) (any, error) {
				return f.ApplyLabels(forgeTestRepo, 7, LabelChange{
					Target: TargetChange,
					Add:    []LabelSpec{{Name: "approval-needed", Color: "0e8a16"}},
					Remove: []string{"authorization-needed"},
				})
			},
		},
		{
			// An ISSUE target on GitHub issues the SAME requests as a change: one number space,
			// one labels endpoint. The golden pins that the target changes nothing here — it is
			// GitLab where the two kinds are separate routes.
			name: "apply_labels_issue",
			setup: func(s *goldenServer) {
				s.prLabels = []map[string]any{{"name": "to:desk"}, {"name": "keep-me"}}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.ApplyLabels(forgeTestRepo, 7, LabelChange{
					Target:         TargetIssue,
					Add:            []LabelSpec{{Name: "to:reviewer", Color: "0e8a16"}, {Name: "raised-by:desk"}},
					RemoveFamilies: []string{"to:"},
				})
			},
		},
		{
			name: "file_issue",
			setup: func(s *goldenServer) {
				s.createResp = map[string]any{"number": 33, "html_url": "https://example/issues/33"}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.FileIssue(forgeTestRepo, IssueInput{Title: "bug", Body: "detail"})
			},
		},
		{
			name:  "close_issue",
			setup: func(s *goldenServer) { s.issue = map[string]any{"number": 33, "state": "closed"} },
			run:   func(f *GitHubForge) (any, error) { return nil, f.CloseIssue(forgeTestRepo, 33, "completed") },
		},
		{
			// CloseIssue's inverse (forge-neutral brief 16, consumed by deskclose's
			// verify-gate-refire lane). The golden pins ONE request, `state: open` and NO
			// state_reason — a reason is a close-time field, and sending one on a reopen would be
			// a claim the forge silently drops.
			name:  "reopen_issue",
			setup: func(s *goldenServer) { s.issue = map[string]any{"number": 33, "state": "open"} },
			run:   func(f *GitHubForge) (any, error) { return nil, f.ReopenIssue(forgeTestRepo, 33) },
		},
		{
			// The typed replacement for fanoutloop's `gh api -X DELETE repos/…/git/refs/…`
			// passthrough (the closed-forge-surface brief). The golden pins that the caller supplies a REF,
			// and that the backend — not the caller — builds the one path it may address.
			name:  "delete_ref",
			setup: func(s *goldenServer) {},
			run:   func(f *GitHubForge) (any, error) { return nil, f.DeleteRef(forgeTestRepo, "dispatch/item--01") },
		},
		{
			// The half that makes DeleteRef a typed op rather than a passthrough with a nicer
			// signature: a ref that would traverse out of the repo's ref namespace and land on
			// the branch-protection endpoint is refused BEFORE a request exists. The golden's
			// value is the empty request list — zero requests emitted, not a request that 404s.
			name:  "delete_ref_refuses_namespace_escape",
			setup: func(s *goldenServer) {},
			run: func(f *GitHubForge) (any, error) {
				return nil, f.DeleteRef(forgeTestRepo, "heads/../../branches/main/protection")
			},
		},
		{
			// RefExists is the single-reference read (SINGULAR git/ref, distinct from the plural
			// git/refs DeleteRef targets). This is the logic that was deskpost's hand-rolled
			// refExists, moved onto the seam. A present ref reads (true, nil); the golden pins the
			// backend builds the one path from the caller's REF.
			name:  "ref_exists_present",
			setup: func(s *goldenServer) {},
			run:   func(f *GitHubForge) (any, error) { return f.RefExists(forgeTestRepo, "heads/dispatch/item--01") },
		},
		{
			// A 404 is the ANSWER "absent" — (false, nil), not a read failure. Only this positive
			// absent ages a dispatch stamp out; every other non-2xx stays could-not-check.
			name:  "ref_exists_absent",
			setup: func(s *goldenServer) { s.forceStatus["/git/ref/heads/dispatch/item--01"] = http.StatusNotFound },
			run:   func(f *GitHubForge) (any, error) { return f.RefExists(forgeTestRepo, "heads/dispatch/item--01") },
		},
		{
			// The same namespace-escape refusal DeleteRef carries: a traversing ref is refused
			// BEFORE a request exists. The golden's value is the empty request list.
			name:  "ref_exists_refuses_namespace_escape",
			setup: func(s *goldenServer) {},
			run: func(f *GitHubForge) (any, error) {
				return f.RefExists(forgeTestRepo, "heads/../../branches/main/protection")
			},
		},
		{
			// The branch→change lookup (deskpr's existing-PR check). The head filter is
			// owner:branch and the state is open; the single-match maps to a PullRequest.
			name: "open_change_for_branch",
			setup: func(s *goldenServer) {
				s.pullsList = []map[string]any{
					{"number": 21, "state": "open", "draft": true, "node_id": "PR_21",
						"html_url": "https://example/pull/21",
						"head":     map[string]any{"sha": "abc123", "ref": "feat/x"},
						"base":     map[string]any{"ref": "main"}},
				}
			},
			run: func(f *GitHubForge) (any, error) { return f.OpenChangeForBranch(forgeTestRepo, "feat/x") },
		},
		{
			// No open change on the branch: (nil, nil) — the result is empty, no error.
			name:  "open_change_for_branch_none",
			setup: func(s *goldenServer) { s.pullsList = []map[string]any{} },
			run:   func(f *GitHubForge) (any, error) { return f.OpenChangeForBranch(forgeTestRepo, "feat/gone") },
		},
		{
			// TWO open changes on one source branch → a could-not-check REFUSAL naming the
			// ambiguity, never a silent first-match. The golden pins the refusal + the read.
			name: "open_change_for_branch_ambiguous_refuses",
			setup: func(s *goldenServer) {
				s.pullsList = []map[string]any{
					{"number": 21, "state": "open", "head": map[string]any{"ref": "feat/x"}},
					{"number": 22, "state": "open", "head": map[string]any{"ref": "feat/x"}},
				}
			},
			run: func(f *GitHubForge) (any, error) { return f.OpenChangeForBranch(forgeTestRepo, "feat/x") },
		},
		{
			// deskpr edit's body replace: PATCH /pulls/{n} with title+body.
			name:  "edit_change",
			setup: func(s *goldenServer) { s.pull = map[string]any{"number": 7} },
			run: func(f *GitHubForge) (any, error) {
				return nil, f.EditChange(forgeTestRepo, 7, EditChangeInput{Body: "new body"})
			},
		},
		{
			// deskfile's dedupe search: repo-scoped, issues-only, carrying state/labels/url.
			name: "search_issues",
			setup: func(s *goldenServer) {
				s.searchIssues = map[string]any{"items": []map[string]any{
					{"number": 5, "title": "flip races on relabel", "state": "open",
						"html_url": "https://example/issues/5",
						"labels":   []map[string]any{{"name": "bug"}}},
				}}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.SearchIssues(forgeTestRepo, SearchIssuesInput{Query: "flip race relabel"})
			},
		},
		{
			// deskfile's label-existence probe: the repo's label names, read-only.
			name: "list_labels",
			setup: func(s *goldenServer) {
				s.repoLabels = []map[string]any{{"name": "bug"}, {"name": "raised-by:worker"}}
			},
			run: func(f *GitHubForge) (any, error) { return f.ListLabels(forgeTestRepo) },
		},
		{
			// The auto-approve lane's register history: ONE path-filtered page at the named ref.
			name: "list_file_commits",
			setup: func(s *goldenServer) {
				s.fileCommits = []map[string]any{
					{"sha": "ccc333", "commit": map[string]any{"committer": map[string]any{"date": "2026-09-02T10:00:00Z"}}},
					{"sha": "bbb222", "commit": map[string]any{"committer": map[string]any{"date": "2026-09-01T10:00:00Z"}}},
				}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.ListFileCommits(forgeTestRepo, "main", "docs/rulings.md", 50)
			},
		},
		{
			// The PRs behind one commit, as numbers; the caller reads each for its merge time.
			name: "list_commit_changes",
			setup: func(s *goldenServer) {
				s.commitPulls = []map[string]any{
					{"number": 21, "state": "closed", "merged_at": "2026-09-01T11:00:00Z"},
					{"number": 34, "state": "open", "merged_at": nil},
				}
			},
			run: func(f *GitHubForge) (any, error) { return f.ListCommitChanges(forgeTestRepo, "bbb222") },
		},
		{
			name: "read_file",
			setup: func(s *goldenServer) {
				s.contentsGet = map[string]any{"sha": "blob-1", "content": ghB64("row one\n")}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.ReadFile(forgeTestRepo, ReadFileInput{File: "EVIDENCE.md", Ref: "feat/x"})
			},
		},
		{
			// Update path: the idempotency read finds a DIFFERENT content, so the PUT carries the
			// prior blob sha. GitHub's default branch is directly writable by the App (carve-out),
			// so no sentinel — the write lands on the branch directly. The read is served in the
			// live shape (typed, base64, the blob's own id), since the write refuses a prior entry
			// it cannot show to be a plain file (S-2266-8).
			name: "write_file_updates_existing",
			setup: func(s *goldenServer) {
				s.contentsGet = map[string]any{"type": "file", "path": "EVIDENCE.md", "encoding": "base64",
					"sha": blobID("row one\n", false), "content": ghB64("row one\n")}
				s.contentsPut = map[string]any{
					"content": map[string]any{"sha": "blob-2"},
					"commit": map[string]any{"sha": "c0ffee", "author": map[string]any{
						"name": "assay-verifier-app[bot]", "email": "1+assay-verifier-app[bot]@users.noreply.github.com"}},
				}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.WriteFile(forgeTestRepo, WriteFileInput{
					File: "EVIDENCE.md", Branch: "feat/x", Content: []byte("row one\nrow two\n"),
					Message: "Evidence: verification row",
				})
			},
		},
		{
			// Create path: the read 404s (file absent), so the PUT carries no prior sha.
			name: "write_file_creates_when_absent",
			setup: func(s *goldenServer) {
				s.contentsGetStatus = http.StatusNotFound
				s.contentsPut = map[string]any{
					"content": map[string]any{"sha": "blob-new"},
					"commit": map[string]any{"sha": "c0ffee", "author": map[string]any{
						"name": "assay-verifier-app[bot]", "email": "1+assay-verifier-app[bot]@users.noreply.github.com"}},
				}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.WriteFile(forgeTestRepo, WriteFileInput{
					File: "EVIDENCE.md", Branch: "feat/x", Content: []byte("row one\n"),
					Message: "Evidence: verification row",
				})
			},
		},
		{
			name: "hardening_read_repo",
			setup: func(s *goldenServer) {
				s.repo = map[string]any{"visibility": "public",
					"security_and_analysis": map[string]any{"secret_scanning": map[string]any{"status": "enabled"}}}
			},
			run: func(f *GitHubForge) (any, error) { return f.RepoHardeningRead(forgeTestRepo, HardeningReadRepo) },
		},
		{
			// The two-hop kind: the list carries no rules/bypass_actors, so the golden proves
			// the backend fetched EACH entry's own detail and returned the array of details,
			// not the list.
			name: "hardening_read_rulesets",
			setup: func(s *goldenServer) {
				s.rulesetsList = []map[string]any{
					{"id": 1, "name": "protect-main"},
					{"id": 2, "name": "protect-release-tags"},
				}
				s.rulesetDetails = map[string]map[string]any{
					"1": {"id": 1, "name": "protect-main", "bypass_actors": []any{},
						"rules": []any{map[string]any{"type": "pull_request"}}},
					"2": {"id": 2, "name": "protect-release-tags", "bypass_actors": []any{},
						"rules": []any{map[string]any{"type": "update"}, map[string]any{"type": "deletion"}}},
				}
			},
			run: func(f *GitHubForge) (any, error) { return f.RepoHardeningRead(forgeTestRepo, HardeningReadRulesets) },
		},
		{
			name: "hardening_read_actions_workflow_permissions",
			setup: func(s *goldenServer) {
				s.actionsWorkflowPerm = map[string]any{"default_workflow_permissions": "read", "can_approve_pull_request_reviews": false}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.RepoHardeningRead(forgeTestRepo, HardeningReadActionsWorkflowPermissions)
			},
		},
		{
			name: "hardening_read_actions_fork_pr_approval",
			setup: func(s *goldenServer) {
				s.actionsForkPRApproval = map[string]any{"approval_policy": "first_time_contributors"}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.RepoHardeningRead(forgeTestRepo, HardeningReadActionsForkPRApproval)
			},
		},
		{
			name: "hardening_read_actions_private_fork_pr",
			setup: func(s *goldenServer) {
				s.actionsPrivateForkPR = map[string]any{"run_workflows_from_fork_pull_requests": false}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.RepoHardeningRead(forgeTestRepo, HardeningReadActionsPrivateForkPR)
			},
		},
		{
			name:  "hardening_read_vulnerability_reporting",
			setup: func(s *goldenServer) { s.vulnReporting = map[string]any{"enabled": true} },
			run: func(f *GitHubForge) (any, error) {
				return f.RepoHardeningRead(forgeTestRepo, HardeningReadVulnerabilityReporting)
			},
		},
		{
			// The kind validator refuses BEFORE any request exists. The fixture sets nothing a
			// route could serve, so a captured request here would itself prove the validator ran
			// too late — the golden's empty `requests` array is the assertion (Verify row 5).
			name:  "hardening_read_unknown_kind",
			setup: func(s *goldenServer) {},
			run: func(f *GitHubForge) (any, error) {
				return f.RepoHardeningRead(forgeTestRepo, HardeningReadKind("not-a-real-kind"))
			},
		},
		{
			// A GITLAB kind is refused BY NAME on GitHub with ZERO requests — the symmetric twin
			// of the GitLab backend's `hardening_read_github_kind_refused`. The vocabulary is one
			// closed set partitioned per forge; the GitHub backend never answers `project` with
			// its own repo document.
			name:  "hardening_read_gitlab_kind_refused",
			setup: func(s *goldenServer) {},
			run: func(f *GitHubForge) (any, error) {
				return f.RepoHardeningRead(forgeTestRepo, HardeningReadProject)
			},
		},
		{
			// forge-neutral brief 14 RunWorkflow: ONE dispatch POST (ref + inputs), then ONE list read
			// narrowed by event, ref, actor and a created-at floor taken BEFORE the dispatch. The
			// fixture carries one matching run plus a run from BEFORE the floor and a run on
			// another ref, so the golden pins that the client-side filter drops both.
			name: "run_workflow",
			setup: func(s *goldenServer) {
				s.workflowRuns = map[string]any{"total_count": 3, "workflow_runs": []map[string]any{
					ghRunFixture(501, "2026-09-23T12:00:05Z", "main", "release-runner-app[bot]"),
					ghRunFixture(499, "2026-09-23T11:59:00Z", "main", "release-runner-app[bot]"),
					ghRunFixture(502, "2026-09-23T12:00:07Z", "other", "release-runner-app[bot]"),
				}}
			},
			run: func(f *GitHubForge) (any, error) {
				f.now = fixedRunClock
				return f.RunWorkflow(forgeTestRepo, RunWorkflowInput{
					Workflow: "release.yml", Ref: "main",
					Inputs: map[string]string{"version": "v1.2.3", "dry_run": "true"},
					Actor:  "release-runner-app[bot]",
				})
			},
		},
		{
			// A path-shaped workflow is refused BEFORE any request: the golden's value is the empty
			// request list.
			name:  "run_workflow_refuses_path_workflow",
			setup: func(s *goldenServer) {},
			run: func(f *GitHubForge) (any, error) {
				return f.RunWorkflow(forgeTestRepo, RunWorkflowInput{Workflow: "../dispatches", Ref: "main"})
			},
		},
		{
			// The backend layer's own refusal: a forge holding NO minted token emits zero requests
			// for RunWorkflow — the second, independent layer behind deskrun's binding check.
			name:  "run_workflow_refuses_unminted_token",
			setup: func(s *goldenServer) {},
			run: func(f *GitHubForge) (any, error) {
				f.Token = ""
				return f.RunWorkflow(forgeTestRepo, RunWorkflowInput{Workflow: "release.yml", Ref: "main"})
			},
		},
		{
			// ApproveGate: the pending-deployments READ, the name resolved to an environment ID, then
			// ONE approval POST carrying only that id — never the other pending environment.
			name: "approve_gate",
			setup: func(s *goldenServer) {
				s.pendingDeployments = []map[string]any{
					{"environment": map[string]any{"id": 11, "name": "staging"}, "current_user_can_approve": true},
					{"environment": map[string]any{"id": 12, "name": "production"}, "current_user_can_approve": true},
				}
			},
			run: func(f *GitHubForge) (any, error) {
				return nil, f.ApproveGate(forgeTestRepo, RunRef{ID: "501"}, ApproveGateInput{Gate: "production"})
			},
		},
		{
			// The arm GitHub actually takes under an App credential: the gate is pending, but the
			// forge says this credential may not approve it (required reviewers are users or teams).
			// ONE read, NO approval POST, a could-not-check naming the run and the gate.
			name: "approve_gate_credential_cannot_approve",
			setup: func(s *goldenServer) {
				s.pendingDeployments = []map[string]any{
					{"environment": map[string]any{"id": 12, "name": "production"}, "current_user_can_approve": false},
				}
			},
			run: func(f *GitHubForge) (any, error) {
				return nil, f.ApproveGate(forgeTestRepo, RunRef{ID: "501"}, ApproveGateInput{Gate: "production"})
			},
		},
		{
			// A GitLab-only gate shape is refused by name on GitHub with ZERO requests.
			name:  "approve_gate_refuses_manual_job_shape",
			setup: func(s *goldenServer) {},
			run: func(f *GitHubForge) (any, error) {
				return nil, f.ApproveGate(forgeTestRepo, RunRef{ID: "501"},
					ApproveGateInput{Gate: "deploy", Shape: GateShapeManualJob})
			},
		},
		{
			// RunStatus: one run read, mapped into the forge-neutral vocabulary.
			name: "run_status",
			setup: func(s *goldenServer) {
				s.run = map[string]any{"id": 501, "status": "completed", "conclusion": "success",
					"html_url": "https://example/actions/runs/501"}
			},
			run: func(f *GitHubForge) (any, error) { return f.RunStatus(forgeTestRepo, RunRef{ID: "501"}) },
		},
		{
			name: "run_status_waiting",
			setup: func(s *goldenServer) {
				s.run = map[string]any{"id": 501, "status": "waiting", "conclusion": nil,
					"html_url": "https://example/actions/runs/501"}
			},
			run: func(f *GitHubForge) (any, error) { return f.RunStatus(forgeTestRepo, RunRef{ID: "501"}) },
		},
		// --- forge-neutral brief 17: RunLog and RetryRun ---
		{
			// RunLog: the logs route redirects to an archive in GitHub's REAL layout — a top-level
			// whole-job file per job plus a directory of per-step files per job. One part per JOB
			// comes back (the whole-job files, in archive order); the step files are not parts.
			name: "run_log",
			setup: func(s *goldenServer) {
				s.runLogZip = zipOf(t, [][2]string{
					{"0_build.txt", "ready\ncompiled\n"},
					{"1_test.txt", "ready\nFAIL: TestThing\n"},
					{"build/1_Set up job.txt", "ready\n"},
					{"build/2_Compile.txt", "compiled\n"},
					{"test/1_Set up job.txt", "ready\n"},
					{"test/2_Run tests.txt", "FAIL: TestThing\n"},
				})
			},
			run: func(f *GitHubForge) (any, error) { return f.RunLog(forgeTestRepo, RunRef{ID: "501"}) },
		},
		{
			// A MIXED archive: build and test have whole-job files, lint only its step directory.
			// lint is still a part (after the whole-file jobs); build's and test's step files are not.
			name: "run_log_mixed_whole_and_steps",
			setup: func(s *goldenServer) {
				s.runLogZip = zipOf(t, [][2]string{
					{"0_build.txt", "ready\ncompiled\n"},
					{"build/1_Set up job.txt", "ready\n"},
					{"lint/1_Set up job.txt", "ready\n"},
					{"lint/2_Lint.txt", "lint: 3 findings\n"},
					{"2_test.txt", "ready\nFAIL: TestThing\n"},
					{"test/1_Set up job.txt", "ready\n"},
				})
			},
			run: func(f *GitHubForge) (any, error) { return f.RunLog(forgeTestRepo, RunRef{ID: "501"}) },
		},
		{
			// An archive carrying only per-step files: each job directory is one part, its steps
			// joined in archive order.
			name: "run_log_steps_only",
			setup: func(s *goldenServer) {
				s.runLogZip = zipOf(t, [][2]string{{"build/1_Set up job.txt", "ready\n"}, {"build/2_Run tests.txt", "FAIL: TestThing\n"}})
			},
			run: func(f *GitHubForge) (any, error) { return f.RunLog(forgeTestRepo, RunRef{ID: "501"}) },
		},
		{
			// An archive with no log file is a could-not-check, never an empty success.
			name:  "run_log_empty_archive",
			setup: func(s *goldenServer) { s.runLogZip = zipOf(t, nil) },
			run:   func(f *GitHubForge) (any, error) { return f.RunLog(forgeTestRepo, RunRef{ID: "501"}) },
		},
		{
			// A log that expired or was deleted answers 404: surfaced as not-found, never as an
			// empty success.
			name:  "run_log_expired",
			setup: func(s *goldenServer) { s.forceStatus["/runs/501/logs"] = http.StatusNotFound },
			run:   func(f *GitHubForge) (any, error) { return f.RunLog(forgeTestRepo, RunRef{ID: "501"}) },
		},
		{
			// A path-shaped run id is refused with ZERO requests.
			name:  "run_log_refuses_path_shaped_id",
			setup: func(s *goldenServer) {},
			run:   func(f *GitHubForge) (any, error) { return f.RunLog(forgeTestRepo, RunRef{ID: "501/logs"}) },
		},
		{
			// RetryRun: ONE POST to the failed-jobs route (never the whole-run `rerun`), no body.
			name:  "retry_run",
			setup: func(s *goldenServer) {},
			run:   func(f *GitHubForge) (any, error) { return nil, f.RetryRun(forgeTestRepo, RunRef{ID: "501"}) },
		},
		{
			// The credential lacks actions: write: the forge's 403 surfaces, nothing else is tried.
			name:  "retry_run_forbidden",
			setup: func(s *goldenServer) { s.forceStatus["/rerun-failed-jobs"] = http.StatusForbidden },
			run:   func(f *GitHubForge) (any, error) { return nil, f.RetryRun(forgeTestRepo, RunRef{ID: "501"}) },
		},
		{
			// The backend layer's own refusal: no minted token, zero requests.
			name:  "retry_run_refuses_unminted_token",
			setup: func(s *goldenServer) {},
			run: func(f *GitHubForge) (any, error) {
				f.Token = ""
				return nil, f.RetryRun(forgeTestRepo, RunRef{ID: "501"})
			},
		},
		// --- forge-neutral brief 33: ops 55-58 and the widened fields ---
		{
			// Op 55: the issues-only GraphQL connection (never REST /issues), state and label as
			// typed variables, a Bot author re-suffixed with its kind and id, closedAt carried.
			name: "list_issues",
			setup: func(s *goldenServer) {
				s.graphql = map[string]any{"data": map[string]any{"repository": map[string]any{
					"issues": map[string]any{
						"pageInfo": map[string]any{"hasNextPage": false, "endCursor": "c1"},
						"nodes": []map[string]any{
							{"number": 13, "title": "still open", "state": "OPEN",
								"createdAt": "2026-09-02T09:00:00Z", "closedAt": nil,
								"url":    "https://example/issues/13",
								"labels": map[string]any{"nodes": []map[string]any{{"name": "gate: human"}}, "pageInfo": map[string]any{"hasNextPage": false}},
								"author": map[string]any{"login": "worker", "__typename": "Bot", "databaseId": 99}},
							{"number": 12, "title": "done", "state": "CLOSED",
								"createdAt": "2026-09-01T09:00:00Z", "closedAt": "2026-09-03T09:00:00Z",
								"url":    "https://example/issues/12",
								"labels": map[string]any{"nodes": []map[string]any{}, "pageInfo": map[string]any{"hasNextPage": false}},
								"author": map[string]any{"login": "someone", "__typename": "User", "databaseId": 5}},
						},
					}}}}
			},
			run: func(f *GitHubForge) (any, error) {
				return f.ListIssues(forgeTestRepo, IssueListQuery{State: IssueStateAll, Label: "gate: human"})
			},
		},
		{
			// Op 56: the close/reopen timeline and the closing changes in ONE query.
			name: "issue_state_events",
			setup: func(s *goldenServer) {
				s.graphql = map[string]any{"data": map[string]any{"repository": map[string]any{
					"issue": map[string]any{
						"timelineItems": map[string]any{
							"pageInfo": map[string]any{"hasNextPage": false},
							"nodes": []map[string]any{
								{"__typename": "ClosedEvent", "createdAt": "2026-09-01T10:00:00Z",
									"actor": map[string]any{"login": "worker", "__typename": "Bot", "databaseId": 99}},
								{"__typename": "ReopenedEvent", "createdAt": "2026-09-02T10:00:00Z",
									"actor": map[string]any{"login": "someone", "__typename": "User", "databaseId": 5}},
							},
						},
						"closedByPullRequestsReferences": map[string]any{
							"pageInfo": map[string]any{"hasNextPage": false},
							"nodes": []map[string]any{
								{"number": 7, "state": "MERGED", "merged": true,
									"repository": map[string]any{"nameWithOwner": "medici-finance/assay"},
									"author":     map[string]any{"login": "worker", "__typename": "Bot", "databaseId": 99}},
							},
						},
					}}}}
			},
			run: func(f *GitHubForge) (any, error) { return f.IssueStateEvents(forgeTestRepo, 12) },
		},
		{
			// Op 57: the change's own commit count, then its commits list; the count reconciles.
			name: "list_change_commits",
			setup: func(s *goldenServer) {
				s.pull = map[string]any{"number": 7, "commits": 2}
				s.pullCommits = []map[string]any{{"sha": strings.Repeat("a", 40)}, {"sha": strings.Repeat("b", 40)}}
			},
			run: func(f *GitHubForge) (any, error) { return f.ListChangeCommits(forgeTestRepo, 7) },
		},
		{
			name:  "repo_default_branch",
			setup: func(s *goldenServer) { s.repo = map[string]any{"default_branch": "trunk"} },
			run:   func(f *GitHubForge) (any, error) { return f.RepoDefaultBranch(forgeTestRepo) },
		},
		{
			// Op 58 with no default branch reported: could-not-check, never "main".
			name:  "repo_default_branch_empty_refuses",
			setup: func(s *goldenServer) { s.repo = map[string]any{"visibility": "public"} },
			run:   func(f *GitHubForge) (any, error) { return f.RepoDefaultBranch(forgeTestRepo) },
		},
		{
			// MergeCommitSHA is carried for a MERGED change.
			name: "get_pull_request_merged_commit_sha",
			setup: func(s *goldenServer) {
				s.pull = map[string]any{
					"number": 7, "state": "closed", "merged": true, "node_id": "PR_node",
					"merged_at":        "2026-09-10T12:00:00Z",
					"merge_commit_sha": "fff999",
					"user":             map[string]any{"login": "worker[bot]", "id": 99},
					"head":             map[string]any{"sha": "abc123", "ref": "feat/x"},
					"base":             map[string]any{"ref": "main"},
				}
			},
			run: func(f *GitHubForge) (any, error) { return f.GetPullRequest(forgeTestRepo, 7) },
		},
		{
			// An OPEN change's merge_commit_sha is GitHub's test-merge commit, never a landed
			// one: MergeCommitSHA stays empty.
			name: "get_pull_request_open_test_merge_sha_dropped",
			setup: func(s *goldenServer) {
				s.pull = map[string]any{
					"number": 7, "state": "open", "merged": false, "node_id": "PR_node",
					"merge_commit_sha": "eee888",
					"user":             map[string]any{"login": "worker[bot]", "id": 99},
					"head":             map[string]any{"sha": "abc123", "ref": "feat/x"},
				}
			},
			run: func(f *GitHubForge) (any, error) { return f.GetPullRequest(forgeTestRepo, 7) },
		},
		{
			// A CLOSED issue carries its closer, with the account kind.
			name: "get_issue_closed_by",
			setup: func(s *goldenServer) {
				s.issue = map[string]any{"number": 12, "state": "closed",
					"user":      map[string]any{"login": "someone", "id": 5, "type": "User"},
					"closed_by": map[string]any{"login": "worker[bot]", "id": 99, "type": "Bot"}}
			},
			run: func(f *GitHubForge) (any, error) { return f.GetIssue(forgeTestRepo, 12) },
		},
		{
			// ChangeRef's new fields: author, base ref and the cross-repository reading — the same
			// repository, a live fork, and a deleted fork (headRepository null). The merged one names its merge commit.
			name: "list_changes_new_fields",
			setup: func(s *goldenServer) {
				author := map[string]any{"login": "worker", "__typename": "Bot", "databaseId": 99}
				s.graphql = map[string]any{"data": map[string]any{"repository": map[string]any{
					"pullRequests": map[string]any{
						"pageInfo": map[string]any{"hasNextPage": false},
						"nodes": []map[string]any{
							{"number": 7, "state": "OPEN", "headRefOid": "aaa111", "headRefName": "feat/a",
								"baseRefName": "main", "title": "same repo", "body": "",
								"isCrossRepository": false,
								"headRepository":    map[string]any{"nameWithOwner": "medici-finance/assay"},
								"author":            author},
							{"number": 8, "state": "OPEN", "headRefOid": "bbb222", "headRefName": "feat/b",
								"baseRefName": "main", "title": "from a fork", "body": "",
								"isCrossRepository": true,
								"headRepository":    map[string]any{"nameWithOwner": "someone/assay"},
								"author":            author},
							{"number": 9, "state": "MERGED", "headRefOid": "ccc333", "headRefName": "feat/c",
								"baseRefName": "main", "title": "deleted fork", "body": "",
								"mergedAt": "2026-09-10T12:00:00Z", "mergeCommit": map[string]any{"oid": "ddd444"},
								"isCrossRepository": true, "headRepository": nil,
								"author": author},
						},
					}}}}
			},
			run: func(f *GitHubForge) (any, error) { return f.ListChanges(forgeTestRepo, OpenAndMerged()) },
		},
		{
			// The typed change-thread read carries databaseId, url, updatedAt and the author kind.
			name: "list_comments_typed_change_fields",
			setup: func(s *goldenServer) {
				s.graphql = map[string]any{"data": map[string]any{"repository": map[string]any{
					"pullRequest": map[string]any{"comments": map[string]any{
						"pageInfo": map[string]any{"hasNextPage": false},
						"nodes": []map[string]any{
							{"id": "IC_a", "databaseId": 501, "body": "edited", "isMinimized": false,
								"createdAt": "2026-09-01T10:00:00Z", "updatedAt": "2026-09-02T10:00:00Z",
								"url":    "https://example/pull/7#issuecomment-501",
								"author": map[string]any{"login": "worker", "__typename": "Bot", "databaseId": 99}},
						},
					}}}}}
			},
			run: func(f *GitHubForge) (any, error) { return f.ListCommentsTyped(forgeTestRepo, 7, TargetChange) },
		},
		{
			name:  "error_not_found",
			setup: func(s *goldenServer) { s.forceStatus["/issues/404"] = http.StatusNotFound },
			run:   func(f *GitHubForge) (any, error) { return f.GetIssue(forgeTestRepo, 404) },
		},
		{
			name:  "error_forbidden",
			setup: func(s *goldenServer) { s.forceStatus["/pulls/7"] = http.StatusForbidden },
			run:   func(f *GitHubForge) (any, error) { return f.GetPullRequest(forgeTestRepo, 7) },
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			s := newGoldenServer(t)
			tc.setup(s)
			res, err := tc.run(s.forge())

			cap := capture{Requests: normalizeRequests(s.requests)}
			if err != nil {
				cap.Err = err.Error()
				nf := IsForgeNotFound(err)
				cap.NotFound = &nf
			}
			if res != nil {
				b, mErr := json.MarshalIndent(res, "", "  ")
				if mErr != nil {
					t.Fatalf("marshal result: %v", mErr)
				}
				cap.Result = json.RawMessage(b)
			}

			got, mErr := json.MarshalIndent(cap, "", "  ")
			if mErr != nil {
				t.Fatalf("marshal capture: %v", mErr)
			}
			got = append(got, '\n')

			goldenPath := filepath.Join("testdata", "forge_golden", tc.name+".golden.json")
			if *updateGolden {
				if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
					t.Fatalf("mkdir: %v", err)
				}
				if err := os.WriteFile(goldenPath, got, 0o644); err != nil {
					t.Fatalf("write golden: %v", err)
				}
				t.Logf("golden-pinned operation %q updated", tc.name)
				return
			}
			want, rErr := os.ReadFile(goldenPath)
			if rErr != nil {
				t.Fatalf("read golden %s: %v (run with -update to create)", goldenPath, rErr)
			}
			if !bytes.Equal(bytes.TrimRight(got, "\n"), bytes.TrimRight(want, "\n")) {
				t.Errorf("golden mismatch for %q\n--- got ---\n%s\n--- want ---\n%s", tc.name, got, want)
			} else {
				t.Logf("golden-pinned operation %q OK", tc.name)
			}
		})
	}
}

// normalizeRequests sorts nothing (order is meaningful) but strips volatile fields — there
// are none here, so it returns the sequence as recorded. Kept as a seam so a future volatile
// header/field has one place to be scrubbed.
func normalizeRequests(in []reqCapture) []reqCapture {
	if in == nil {
		return []reqCapture{}
	}
	return in
}

// TestForgeGithubGoldenCount is a guard: the golden-pinned operation count must stay at or
// above the brief's floor (Verify item 3: "lists ≥ 10 golden-pinned operations"). A future
// edit that trims the corpus below the floor fails here with a clear message rather than
// silently weakening the single-point-of-failure control.
func TestForgeGithubGoldenCount(t *testing.T) {
	dir := filepath.Join("testdata", "forge_golden")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read golden dir %s: %v (run TestForgeGithubGolden -update first)", dir, err)
	}
	var ops []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".golden.json") {
			ops = append(ops, strings.TrimSuffix(e.Name(), ".golden.json"))
		}
	}
	sort.Strings(ops)
	if len(ops) < 10 {
		t.Fatalf("golden corpus pins %d operations, below the floor of 10: %v", len(ops), ops)
	}
	t.Logf("golden corpus pins %d operations: %s", len(ops), strings.Join(ops, ", "))
}

// fixedRunClock is RunWorkflow's pinned "now" in the golden corpus: the correlation floor is
// taken from it BEFORE the dispatch, so the list read's created>= filter is byte-stable.
func fixedRunClock() time.Time { return time.Date(2026, 9, 23, 12, 0, 0, 0, time.UTC) }

// ghRunFixture is one workflow_dispatch run as the runs LIST returns it.
func ghRunFixture(id int, created, branch, actor string) map[string]any {
	return map[string]any{
		"id": id, "event": "workflow_dispatch", "head_branch": branch, "status": "queued",
		"created_at": created, "html_url": fmt.Sprintf("https://example/actions/runs/%d", id),
		"actor": map[string]any{"login": actor},
	}
}

// zipOf builds an archive of (name, content) entries in the given order, the shape GitHub's
// run-log download returns.
func zipOf(t *testing.T, files [][2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := zw.Create(f[0])
		if err != nil {
			t.Fatalf("zip entry %q: %v", f[0], err)
		}
		_, _ = w.Write([]byte(f[1]))
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}
