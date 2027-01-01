package deskkit

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/medici-finance/assay/forgeread/adapters"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// forge_gitlab_test.go — the contract corpus for the GitLab Forge implementation.
//
// It is the SAME instrument brief-01 built for the GitHub backend
// (forge_github_golden_test.go): each case drives one operation against a recorded REST
// fixture set and pins the full observable footprint — every request the implementation
// emitted (method, ESCAPED path, query, and body for writes), the mapped result, and the
// error classification. Scenario names mirror the GitHub corpus's wherever the operation is
// the same, so a gap between the backends reads as a named missing row rather than as
// silence.
//
// It is the single-point-of-failure control the brief names, and it earns that title only
// because the mapping is where GitLab support can go wrong: the transport is a maintained
// library and will not silently mis-send a request, but a wrong CONCEPT MAPPING — an
// approval stamped with a head it was not given at, a `thumbsup` that never becomes a `+1`,
// a bot's award typed as a human's — compiles, passes a happy-path test, and fails on a live
// group weeks later. Each such mapping has a case here whose fixture disagrees with the
// naive implementation.
//
// Regenerate on an INTENTIONAL change with
// `go test ./tools/desk/internal/deskkit/ -run TestForgeGitlabGolden -update`; an
// unintentional change shows as a golden diff.

// glServer is the recorded GitLab instance. Every field is a canned payload for one route;
// a case sets only what it needs.
type glServer struct {
	srv      *httptest.Server
	requests []reqCapture

	project      map[string]any
	projApproval map[string]any
	mr           map[string]any
	mrList       []map[string]any
	mrMissing    bool
	issue        map[string]any
	issueMissing bool
	versions     []map[string]any
	approvals    map[string]any
	notes        []map[string]any
	// issueNotes is the ISSUE-side notes fixture. It is separate from `notes` (the
	// merge-request side) on purpose: a project carrying both an issue and a merge request
	// at one number is the case the typed reads exist for, and a shared fixture could not
	// tell an issue-thread read from a merge-request one.
	issueNotes []map[string]any
	diffs      []map[string]any
	rawDiff    string
	commit     map[string]any
	commits    []map[string]any
	// commitMRs is the merge requests a commit is associated with (ListCommitChanges).
	commitMRs []map[string]any
	statuses  []map[string]any
	jobs      []map[string]any
	// traces maps a job id (decimal string) to the plain-text trace its trace route serves;
	// an id absent from it answers 404 (forge-neutral brief 17's RunLog).
	traces map[string]string
	// retryForbid names job ids (decimal string) whose retry route answers 403 — a retry that
	// fails part-way through a pipeline's failed jobs.
	retryForbid map[string]bool
	// pipelines is the project-pipelines LIST payload, served by SHA: an entry is returned only
	// when its "sha" equals the request's ?sha=, so a fixture cannot answer for a head it does
	// not belong to. Empty/absent → the instance ran no pipeline at that head.
	pipelines []map[string]any
	awards    []map[string]any
	users     map[string]map[string]any
	// userSearch is the users LIST payload (`GET /users?search=<term>`), keyed by the search
	// term; a term with no entry answers an empty list (the instance found nobody).
	userSearch map[string][]map[string]any
	// gql is the canned `POST /api/graphql` response body (PRTrustEvents / IssueTrustEvents).
	// nil answers 404 — a case that never set one must not see a phantom empty payload.
	gql         map[string]any
	createMR    map[string]any
	createIssue map[string]any
	updateMR    map[string]any
	// createMRStatus, when non-zero, is the status the merge-request CREATE route
	// (`POST /projects/:id/merge_requests`) answers instead of 201, and createMRErrBody the
	// JSON body served with it — the shapes issue #1415 turns on: GitLab rejecting the create
	// with a structured error body the adapter must now preserve. Absent → the create
	// succeeds with createMR.
	createMRStatus  int
	createMRErrBody map[string]any
	// createMRTransientFails, when > 0, makes the CREATE route answer that many leading
	// attempts with GitLab's transient "source branch does not exist" 400 (the post-push
	// visibility race of issue #1415) before succeeding with createMR. It DECREMENTS per
	// attempt, so it drives both the retry-then-succeed path (set it below the attempt cap)
	// and the give-up path (set it at/above the cap). It names the request's own
	// source_branch in the message, so a fixture cannot fake a branch it was not asked for.
	createMRTransientFails int
	// createMRTransientKeyed switches the transient 400 above to GitLab's FIELD-KEYED
	// validation body, `{"message":{"source_branch":["does not exist"]}}` — the shape the
	// reporter of issue #6281 received, which the sentence-form classifier never matched.
	createMRTransientKeyed bool
	// mrListStatus, when non-zero, is the status the merge-request LIST route answers instead
	// of 200 (forceStatus cannot fail it alone: the CREATE route shares its path). It models
	// the duplicate-guard read failing between two create attempts (issue #6281).
	mrListStatus int
	labelEvents  []map[string]any
	// issueList is the project-issues LIST payload (SearchIssues), and projLabels the
	// project-labels LIST payload (ListLabels).
	issueList  []map[string]any
	projLabels []map[string]any
	// repoFile is the Repository-Files GET payload (ReadFile / WriteFile idempotency read),
	// keyed by the ESCAPED file path segment. Absent → 404.
	repoFile map[string]map[string]any
	// repoFileRefs, when non-nil, restricts which refs a GET file read finds the file on: the
	// file is served only when the request's `ref` query is a key here (AND repoFile carries
	// the segment); any other ref answers 404. It exists to model the case at the heart of the
	// side-branch Evidence lane (issue #1412): a file that EXISTS on the base/start branch but
	// not yet on the not-yet-created target branch. When nil, the GET is ref-agnostic — a file
	// in repoFile is served on any ref, which is what every pre-existing case relies on.
	repoFileRefs map[string]bool
	// repoTree is the Repository Tree API listing (ReadFile's tree-entry mode lookup, #6163),
	// keyed by the request's `path` query ("" for the repository root). Absent → 404. When
	// repoTreePerPage > 0 the listing is served in pages of that size with X-Next-Page.
	repoTree        map[string][]map[string]any
	repoTreePerPage int
	// updateFileStatus, when set, is the status the Commit API update-action route returns
	// instead of 201 — the failed-update case (a race that removed the path between the probe
	// and the write, or a caller bug), which must surface as could-not-check and NEVER be
	// retried as a create (issue #1412's widening guard).
	updateFileStatus int
	// createCommitResp / updateCommitResp are the single-action Commit API responses.
	createCommitResp map[string]any
	updateCommitResp map[string]any
	// branch is the Branches-API GET payload (RefExists); branchMissing → 404 (ref absent).
	branch        map[string]any
	branchMissing bool
	// discussions is the MR discussions LIST payload (ReadMergeHold's walk); nil serves an
	// empty list. createDiscussion is the create-discussion POST response (OpenMergeHold).
	// discussionResolveResp / discussionNoteResp are the PUT-resolve and POST-note
	// responses (SetMergeHold); nil defaults to a stock non-empty object so the client
	// library's decode never sees a bare `null`.
	discussions           []map[string]any
	createDiscussion      map[string]any
	discussionResolveResp map[string]any
	discussionNoteResp    map[string]any
	// labelCreateStatus, when set, is the status the project-label create route returns
	// instead of 201. GitLab answers a duplicate name with 409 (or 400 on older versions),
	// both of which mean the ensure's post-condition already holds.
	labelCreateStatus int
	// projApprovalStatus, when set, is the status the PROJECT approval-configuration route
	// (`GET /projects/:id/approvals`) returns instead of 200. It exists because forceStatus
	// keys on a path SUFFIX, and "/approvals" is a suffix of BOTH the project route and the
	// per-MR "/merge_requests/:iid/approvals" route — so forceStatus cannot fail one without
	// failing the other. GitLab CE/Free answers 404 on the project route while the MR route
	// still answers 200 (issue #697), and only a route-specific status can model that split.
	projApprovalStatus int

	// notePages, when true, serves 2 pages of notes and sets X-Next-Page on the first —
	// GitLab's continuation signal (it uses headers, not Link relations).
	notePages bool
	// issuePages drives the project-issues LIST route's pagination (ListOpenIssues): 0 serves
	// the single canned issueList, and a NEGATIVE value serves an ENDLESS list that never stops
	// advertising a next page — the runaway a page ceiling exists to bound.
	issuePages int
	// protectedBranches / protectedTags are the protected-branches and protected-tags LIST
	// payloads (op 40's two list kinds). protectedBranchPages, when N>0, serves N one-entry
	// pages chained by X-Next-Page instead of the canned list, and a NEGATIVE value serves an
	// ENDLESS chain — the runaway the hardening page ceiling exists to bound.
	protectedBranches    []map[string]any
	protectedTags        []map[string]any
	protectedBranchPages int
	// pushRule is the project push-rule payload (`GET /projects/:id/push_rule`, Premium). A
	// nil value encodes as the literal `null` GitLab answers for a Premium project with no
	// push rule configured. pushRuleStatus, when set, is the status the route answers
	// instead of 200 — Community Edition has no such route (404), and a locked-down instance
	// answers 403.
	pushRule       any
	pushRuleStatus int
	// forge-neutral brief 14's run and gate-approval fixtures: triggerPipeline is the trigger
	// endpoint's pipeline response (RunWorkflow), pipeline the single-pipeline read
	// (RunStatus), and deployments the project deployments LIST (ApproveGate's environment
	// shape). The manual-job shape reads the existing `jobs` fixture; the play and approval
	// POSTs need no fixture.
	triggerPipeline map[string]any
	pipeline        map[string]any
	deployments     []map[string]any
	// forge-neutral brief 33's fixtures. stateEvents / closedBy are an issue's
	// resource_state_events and closed_by LISTs (op 56), mrCommits a merge request's commits
	// LIST (op 57). stateEventPages / mrCommitPages, when N>0, serve N one-entry pages chained by
	// X-Next-Page instead of the canned list, and a NEGATIVE value an ENDLESS chain. issueTotal,
	// when N>0, serves N synthetic issues on the project-issues LIST route, 100 per page (op 55's
	// population read).
	stateEvents     []map[string]any
	stateEventPages int
	closedBy        []map[string]any
	mrCommits       []map[string]any
	mrCommitPages   int
	issueTotal      int
	// forceStatus maps an escaped-path suffix to the HTTP status to return instead.
	forceStatus map[string]int
}

// Routes are matched against the ESCAPED path, because the project coordinate travels as a
// single URL-encoded segment ("owner%2Fname"). Matching the decoded path would hide a
// backend that failed to escape it — which on GitLab is not cosmetic: an unescaped slash
// addresses a different endpoint entirely.
var (
	lProject      = regexp.MustCompile(`^/api/v4/projects/[^/]+$`)
	lProjApproval = regexp.MustCompile(`^/api/v4/projects/[^/]+/approvals$`)
	lMR           = regexp.MustCompile(`^/api/v4/projects/[^/]+/merge_requests/[0-9]+$`)
	lMRRoot       = regexp.MustCompile(`^/api/v4/projects/[^/]+/merge_requests$`)
	lMRVersions   = regexp.MustCompile(`/merge_requests/[0-9]+/versions$`)
	lMRApprovals  = regexp.MustCompile(`/merge_requests/[0-9]+/approvals$`)
	lMRApprove    = regexp.MustCompile(`/merge_requests/[0-9]+/approve$`)
	lMRUnapprove  = regexp.MustCompile(`/merge_requests/[0-9]+/unapprove$`)
	lMRNotes      = regexp.MustCompile(`/merge_requests/[0-9]+/notes$`)
	lMRRawDiffs   = regexp.MustCompile(`/merge_requests/[0-9]+/raw_diffs$`)
	lMRDiffs      = regexp.MustCompile(`/merge_requests/[0-9]+/diffs$`)
	lIssue        = regexp.MustCompile(`^/api/v4/projects/[^/]+/issues/[0-9]+$`)
	lIssueRoot    = regexp.MustCompile(`^/api/v4/projects/[^/]+/issues$`)
	lIssueNotes   = regexp.MustCompile(`/issues/[0-9]+/notes$`)
	lAwards       = regexp.MustCompile(`/issues/[0-9]+/award_emoji$`)
	lUser         = regexp.MustCompile(`^/api/v4/users/[0-9]+$`)
	lUserList     = regexp.MustCompile(`^/api/v4/users$`)
	lGraphQL      = regexp.MustCompile(`^/api/graphql$`)
	lCommit       = regexp.MustCompile(`/repository/commits/[^/]+$`)
	lCommitList   = regexp.MustCompile(`/repository/commits$`)
	lCommitStatus = regexp.MustCompile(`/repository/commits/[^/]+/statuses$`)
	lCommitMRs    = regexp.MustCompile(`/repository/commits/[^/]+/merge_requests$`)
	lPipelineJobs = regexp.MustCompile(`/pipelines/[0-9]+/jobs$`)
	// lPipelines is the project PIPELINES collection (ListOpenChanges' per-change head-pipeline
	// read, addressed by ?sha=). It is anchored so it cannot also match lPipelineJobs' path.
	lPipelines   = regexp.MustCompile(`^/api/v4/projects/[^/]+/pipelines$`)
	lBranch      = regexp.MustCompile(`^/api/v4/projects/[^/]+/repository/branches/[^/]+$`)
	lMRLabelEvts = regexp.MustCompile(`/(merge_requests|issues)/[0-9]+/resource_label_events$`)
	lMRNote1     = regexp.MustCompile(`/merge_requests/[0-9]+/notes/[0-9]+$`)
	lProjLabels  = regexp.MustCompile(`^/api/v4/projects/[^/]+/labels$`)
	lRepoFile    = regexp.MustCompile(`^/api/v4/projects/[^/]+/repository/files/[^/]+$`)
	lRepoTree    = regexp.MustCompile(`^/api/v4/projects/[^/]+/repository/tree$`)
	// the forge-gitlab merge-hold brief adds the merge-hold marker thread's discussion endpoints. lMRDiscNote
	// (the note sub-resource) is matched BEFORE lMRDisc1 (the discussion resource) and
	// lMRDiscussions (the list/create collection), same ordering discipline lMRNote1 already
	// keeps ahead of lMR/lMRNotes.
	lMRDiscussions = regexp.MustCompile(`^/api/v4/projects/[^/]+/merge_requests/[0-9]+/discussions$`)
	lMRDisc1       = regexp.MustCompile(`^/api/v4/projects/[^/]+/merge_requests/[0-9]+/discussions/[^/]+$`)
	lMRDiscNote    = regexp.MustCompile(`^/api/v4/projects/[^/]+/merge_requests/[0-9]+/discussions/[^/]+/notes$`)
	// op 40's GitLab kinds (the forge-gitlab GitLab-hardening-reads brief): the protected-branch
	// and protected-tag lists and the Premium push-rule document. `project` and `approvals`
	// reuse lProject / lProjApproval.
	lProtBranches = regexp.MustCompile(`^/api/v4/projects/[^/]+/protected_branches$`)
	lProtTags     = regexp.MustCompile(`^/api/v4/projects/[^/]+/protected_tags$`)
	lPushRule     = regexp.MustCompile(`^/api/v4/projects/[^/]+/push_rule$`)
	// forge-neutral brief 14's run and gate-approval routes.
	lTrigger     = regexp.MustCompile(`^/api/v4/projects/[^/]+/trigger/pipeline$`)
	lPipeline1   = regexp.MustCompile(`^/api/v4/projects/[^/]+/pipelines/[0-9]+$`)
	lJobPlay     = regexp.MustCompile(`^/api/v4/projects/[^/]+/jobs/[0-9]+/play$`)
	lJobTrace    = regexp.MustCompile(`^/api/v4/projects/[^/]+/jobs/([0-9]+)/trace$`)
	lJobRetry    = regexp.MustCompile(`^/api/v4/projects/[^/]+/jobs/[0-9]+/retry$`)
	lDeployments = regexp.MustCompile(`^/api/v4/projects/[^/]+/deployments$`)
	lDeployApprv = regexp.MustCompile(`^/api/v4/projects/[^/]+/deployments/[0-9]+/approval$`)
	// forge-neutral brief 33's routes (ops 56 and 57).
	lIssueStateEvts = regexp.MustCompile(`^/api/v4/projects/[^/]+/issues/[0-9]+/resource_state_events$`)
	lIssueClosedBy  = regexp.MustCompile(`^/api/v4/projects/[^/]+/issues/[0-9]+/closed_by$`)
	lMRCommits      = regexp.MustCompile(`^/api/v4/projects/[^/]+/merge_requests/[0-9]+/commits$`)
)

// glPagedChain serves page n of an N-page one-entry chain (N<0: endless), setting X-Next-Page
// while more remain, and returns the requested page number.
func glPagedChain(w http.ResponseWriter, page string, pages int) int {
	n := 1
	if page != "" {
		_, _ = fmt.Sscanf(page, "%d", &n)
	}
	if pages < 0 || n < pages {
		w.Header().Set("X-Next-Page", fmt.Sprintf("%d", n+1))
	}
	return n
}

// glPageAsked is the page that a request asks for, and how many entries one has: 20 where it does not say.
func glPageAsked(r *http.Request) (page, per int) {
	return max(queryInt(r.URL.Query(), "page"), 1), cmp.Or(queryInt(r.URL.Query(), "per_page"), 20)
}

func (s *glServer) handler(w http.ResponseWriter, r *http.Request) {
	body, _ := readAllCompact(r)
	path := r.URL.EscapedPath()
	s.requests = append(s.requests, reqCapture{
		Method: r.Method, Path: path, Query: r.URL.RawQuery, Body: body,
	})

	for suffix, code := range s.forceStatus {
		if strings.HasSuffix(path, suffix) {
			w.WriteHeader(code)
			return
		}
	}

	enc := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	page := r.URL.Query().Get("page")

	switch {
	case r.Method == http.MethodGet && lIssueStateEvts.MatchString(path):
		if s.stateEventPages != 0 {
			n := glPagedChain(w, page, s.stateEventPages)
			enc([]map[string]any{{"id": n, "state": "closed", "created_at": "2026-09-01T10:00:00Z",
				"user": map[string]any{"id": 5, "username": "someone"}}})
			return
		}
		enc(nonNilList(s.stateEvents))
	case r.Method == http.MethodGet && lIssueClosedBy.MatchString(path):
		enc(nonNilList(s.closedBy))
	case r.Method == http.MethodGet && lMRCommits.MatchString(path):
		if s.mrCommitPages != 0 {
			n := glPagedChain(w, page, s.mrCommitPages)
			enc([]map[string]any{{"id": fmt.Sprintf("%040d", n)}})
			return
		}
		enc(nonNilList(s.mrCommits))
	case r.Method == http.MethodGet && lIssueRoot.MatchString(path) && s.issueTotal > 0:
		n, per := glPageAsked(r)
		var out []map[string]any
		for i := (n-1)*per + 1; i <= n*per && i <= s.issueTotal; i++ {
			out = append(out, glIssue(map[string]any{"id": 5000 + i, "iid": i,
				"title": fmt.Sprintf("issue %d", i), "state": "opened",
				"created_at": "2026-09-01T09:00:00Z", "labels": []string{"area:x"}}))
		}
		w.Header().Set("X-Next-Page", "") // as GitLab says it on the last page
		if n*per < s.issueTotal {
			w.Header().Set("X-Next-Page", fmt.Sprintf("%d", n+1))
		}
		enc(nonNilList(out))
	case r.Method == http.MethodGet && lRepoTree.MatchString(path):
		entries, ok := s.repoTree[r.URL.Query().Get("path")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			enc(map[string]any{"message": "404 Tree Not Found"})
			return
		}
		if s.repoTreePerPage > 0 {
			n := 1
			if page != "" {
				_, _ = fmt.Sscanf(page, "%d", &n)
			}
			lo, hi := (n-1)*s.repoTreePerPage, n*s.repoTreePerPage
			if hi < len(entries) {
				w.Header().Set("X-Next-Page", fmt.Sprintf("%d", n+1))
			} else {
				hi = len(entries)
			}
			if lo > hi {
				lo = hi
			}
			entries = entries[lo:hi]
		}
		enc(nonNilList(entries))
	case lRepoFile.MatchString(path):
		// Repository Files API: GET reads, POST creates, PUT updates. The file path is the
		// last segment, which the client library escapes fully (a "." becomes %2E), so it is
		// unescaped before the fixture lookup.
		seg, _ := url.PathUnescape(path[strings.LastIndex(path, "/")+1:])
		switch r.Method {
		case http.MethodGet:
			f, ok := s.repoFile[seg]
			// repoFileRefs, when set, gates the read on the requested ref — the file exists only
			// on the refs it names (the base/start branch), not on a not-yet-created target.
			if ok && s.repoFileRefs != nil && !s.repoFileRefs[r.URL.Query().Get("ref")] {
				ok = false
			}
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				enc(map[string]any{"message": "404 File Not Found"})
				return
			}
			enc(f)

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	case r.Method == http.MethodPost && lMRDiscNote.MatchString(path):
		// the forge-gitlab merge-hold brief's SetMergeHold reply note (released/re-armed).
		w.WriteHeader(http.StatusCreated)
		if s.discussionNoteResp != nil {
			enc(s.discussionNoteResp)
			return
		}
		enc(map[string]any{"id": 950, "body": string(body)})
	case r.Method == http.MethodPut && lMRDisc1.MatchString(path):
		// the forge-gitlab merge-hold brief's SetMergeHold resolve/unresolve toggle.
		if s.discussionResolveResp != nil {
			enc(s.discussionResolveResp)
			return
		}
		enc(map[string]any{"id": "disc-1", "notes": []map[string]any{{"id": 900, "resolvable": true}}})
	case r.Method == http.MethodGet && lMRDiscussions.MatchString(path):
		// the forge-gitlab merge-hold brief's ReadMergeHold walk.
		if s.discussions == nil {
			enc([]map[string]any{})
			return
		}
		enc(s.discussions)
	case r.Method == http.MethodPost && lMRDiscussions.MatchString(path):
		// the forge-gitlab merge-hold brief's OpenMergeHold.
		w.WriteHeader(http.StatusCreated)
		enc(s.createDiscussion)
	case r.Method == http.MethodGet && lMRLabelEvts.MatchString(path):
		enc(s.labelEvents)
	case r.Method == http.MethodPut && lMRNote1.MatchString(path):
		enc(map[string]any{"id": 900, "body": "updated"})
	case r.Method == http.MethodGet && lProjLabels.MatchString(path):
		enc(s.projLabels)
	case r.Method == http.MethodPost && lProjLabels.MatchString(path):
		if s.labelCreateStatus != 0 {
			w.WriteHeader(s.labelCreateStatus)
			_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]any{
				"title": []string{"has already been taken"}}})
			return
		}
		w.WriteHeader(http.StatusCreated)
		enc(map[string]any{"id": 5, "name": "size:s", "color": "#c5def5"})
	case r.Method == http.MethodGet && lMRVersions.MatchString(path):
		enc(s.versions)
	case r.Method == http.MethodGet && lMRApprovals.MatchString(path):
		enc(s.approvals)
	case r.Method == http.MethodPost && lMRApprove.MatchString(path):
		w.WriteHeader(http.StatusCreated)
		enc(s.approvals)
	case r.Method == http.MethodPost && lMRUnapprove.MatchString(path):
		w.WriteHeader(http.StatusCreated)
	case r.Method == http.MethodGet && lMRNotes.MatchString(path):
		if s.notePages {
			if page == "" || page == "1" {
				w.Header().Set("X-Next-Page", "2")
				enc(glNotes(1, 2))
				return
			}
			enc(glNotes(3, 1))
			return
		}
		enc(s.notes)
	case r.Method == http.MethodPost && lMRNotes.MatchString(path):
		w.WriteHeader(http.StatusCreated)
		enc(map[string]any{"id": 900})
	case lMRRawDiffs.MatchString(path):
		w.Header().Set("Content-Type", "text/plain")
		_, _ = fmt.Fprint(w, s.rawDiff)
	case r.Method == http.MethodGet && lMRDiffs.MatchString(path):
		enc(s.diffs)
	case r.Method == http.MethodGet && lMR.MatchString(path):
		if s.mrMissing {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		enc(s.mr)
	case r.Method == http.MethodPut && lMR.MatchString(path):
		enc(s.updateMR)
	case r.Method == http.MethodGet && lMRRoot.MatchString(path):
		if s.mrListStatus != 0 {
			w.WriteHeader(s.mrListStatus)
			return
		}
		enc(s.mrList)
	case r.Method == http.MethodPost && lMRRoot.MatchString(path):
		if s.createMRTransientFails > 0 {
			s.createMRTransientFails--
			// GitLab's own transient post-push shape: a 400 whose message names the source
			// branch as absent. The branch is read back off the request body so the fixture
			// answers about the branch it was actually asked to open (a "/"-containing name
			// travels here as an ordinary JSON string field, not a URL segment).
			var reqBody struct {
				SourceBranch string `json:"source_branch"`
			}
			_ = json.Unmarshal(body, &reqBody)
			w.WriteHeader(http.StatusBadRequest)
			if s.createMRTransientKeyed {
				enc(map[string]any{"message": map[string]any{"source_branch": []string{"does not exist"}}})
				return
			}
			enc(map[string]any{"message": []string{
				fmt.Sprintf("Source branch %q does not exist", reqBody.SourceBranch)}})
			return
		}
		if s.createMRStatus != 0 {
			w.WriteHeader(s.createMRStatus)
			if s.createMRErrBody != nil {
				enc(s.createMRErrBody)
			}
			return
		}
		w.WriteHeader(http.StatusCreated)
		enc(s.createMR)
	case r.Method == http.MethodGet && lAwards.MatchString(path):
		enc(s.awards)
	case r.Method == http.MethodPost && lGraphQL.MatchString(path):
		if s.gql == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		enc(s.gql)
	case r.Method == http.MethodGet && lUserList.MatchString(path):
		hits := s.userSearch[r.URL.Query().Get("search")]
		if hits == nil {
			hits = []map[string]any{}
		}
		enc(hits)
	case r.Method == http.MethodGet && lUser.MatchString(path):
		id := path[strings.LastIndex(path, "/")+1:]
		u, ok := s.users[id]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		enc(u)
	case r.Method == http.MethodGet && lIssueNotes.MatchString(path):
		enc(s.issueNotes)
	case r.Method == http.MethodPost && lIssueNotes.MatchString(path):
		w.WriteHeader(http.StatusCreated)
		enc(map[string]any{"id": 901})
	case (r.Method == http.MethodGet || r.Method == http.MethodPut) && lIssue.MatchString(path):
		if s.issueMissing {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		enc(s.issue)
	case r.Method == http.MethodGet && lIssueRoot.MatchString(path):
		if s.issuePages < 0 {
			n, per := glPageAsked(r)
			w.Header().Set("X-Next-Page", fmt.Sprintf("%d", n+1))
			var out []map[string]any
			for i := (n-1)*per + 1; i <= n*per; i++ {
				out = append(out, glIssue(map[string]any{"id": 1000 + i, "iid": 100 + i, "created_at": "2026-09-01T09:00:00Z"}))
			}
			enc(out)
			return
		}
		enc(s.issueList)
	case r.Method == http.MethodPost && lIssueRoot.MatchString(path):
		w.WriteHeader(http.StatusCreated)
		enc(s.createIssue)
	case r.Method == http.MethodGet && lCommitStatus.MatchString(path):
		enc(s.statuses)
	case r.Method == http.MethodGet && lCommitMRs.MatchString(path):
		enc(s.commitMRs)
	case r.Method == http.MethodPost && lCommitList.MatchString(path):
		// Explicit tags pin the API shape independently of the production SDK structs.
		var in struct {
			Actions []struct {
				Action       string `json:"action"`
				FilePath     string `json:"file_path"`
				LastCommitID string `json:"last_commit_id"`
			} `json:"actions"`
		}
		_ = json.Unmarshal(body, &in)
		if len(in.Actions) != 1 {
			w.WriteHeader(400)
			return
		}
		entry := in.Actions[0]
		prior, exists := s.repoFile[entry.FilePath]
		if (entry.Action == "create" && exists) || (entry.Action == "update" && (!exists || entry.LastCommitID != prior["last_commit_id"])) {
			w.WriteHeader(http.StatusBadRequest)
			enc(map[string]any{"message": "file changed"})
			return
		}
		if entry.Action == "update" && s.updateFileStatus != 0 {
			w.WriteHeader(s.updateFileStatus)
			enc(map[string]any{"message": "file changed"})
			return
		}
		w.WriteHeader(http.StatusCreated)
		resp := s.createCommitResp
		if entry.Action == "update" {
			resp = s.updateCommitResp
		}
		if resp == nil {
			resp = map[string]any{"id": "landed-commit"}
		}
		enc(resp)
	case r.Method == http.MethodGet && lCommitList.MatchString(path):
		enc(s.commits)
	case r.Method == http.MethodGet && lCommit.MatchString(path):
		enc(s.commit)
	case r.Method == http.MethodGet && lPipelineJobs.MatchString(path):
		enc(s.jobs)
	case r.Method == http.MethodPost && lTrigger.MatchString(path):
		w.WriteHeader(http.StatusCreated)
		enc(s.triggerPipeline)
	case r.Method == http.MethodGet && lPipeline1.MatchString(path):
		enc(s.pipeline)
	case r.Method == http.MethodGet && lJobTrace.MatchString(path):
		tr, ok := s.traces[lJobTrace.FindStringSubmatch(path)[1]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(tr))
	case r.Method == http.MethodPost && lJobRetry.MatchString(path):
		if s.retryForbid[strings.TrimSuffix(path[strings.LastIndex(path, "/jobs/")+len("/jobs/"):], "/retry")] {
			w.WriteHeader(http.StatusForbidden)
			enc(map[string]any{"message": "403 Forbidden"})
			return
		}
		w.WriteHeader(http.StatusCreated)
		enc(map[string]any{"id": 99, "status": "pending"})
	case r.Method == http.MethodPost && lJobPlay.MatchString(path):
		enc(map[string]any{"id": 71, "name": "deploy-production", "status": "pending"})
	case r.Method == http.MethodGet && lDeployments.MatchString(path):
		enc(s.deployments)
	case r.Method == http.MethodPost && lDeployApprv.MatchString(path):
		w.WriteHeader(http.StatusCreated)
		enc(map[string]any{"status": "approved"})
	case r.Method == http.MethodGet && lPipelines.MatchString(path):
		// Served BY SHA, as the real endpoint is: only a pipeline stamped with the requested
		// sha comes back, so a fixture can never answer for a head it does not belong to.
		want := r.URL.Query().Get("sha")
		hits := []map[string]any{}
		for _, p := range s.pipelines {
			if sha, _ := p["sha"].(string); sha == want {
				hits = append(hits, p)
			}
		}
		enc(hits)
	case r.Method == http.MethodGet && lProtBranches.MatchString(path):
		if s.protectedBranchPages != 0 {
			n := 1
			if page != "" {
				_, _ = fmt.Sscanf(page, "%d", &n)
			}
			if s.protectedBranchPages < 0 || n < s.protectedBranchPages {
				w.Header().Set("X-Next-Page", fmt.Sprintf("%d", n+1))
			}
			enc([]map[string]any{{
				"id": n, "name": fmt.Sprintf("release/%d", n), "allow_force_push": false,
				"push_access_levels": []map[string]any{{"access_level": 0, "access_level_description": "No one"}},
			}})
			return
		}
		enc(s.protectedBranches)
	case r.Method == http.MethodGet && lProtTags.MatchString(path):
		enc(s.protectedTags)
	case r.Method == http.MethodGet && lPushRule.MatchString(path):
		if s.pushRuleStatus != 0 {
			w.WriteHeader(s.pushRuleStatus)
			enc(map[string]any{"message": "404 Not Found"})
			return
		}
		enc(s.pushRule)
	case r.Method == http.MethodGet && lProjApproval.MatchString(path):
		if s.projApprovalStatus != 0 {
			w.WriteHeader(s.projApprovalStatus)
			// CE/Free returns a 404 body on the missing EE surface; the client discards it.
			enc(map[string]any{"error": "404 Not Found"})
			return
		}
		enc(s.projApproval)
	case r.Method == http.MethodDelete && lBranch.MatchString(path):
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && lBranch.MatchString(path):
		// Branches API GET (RefExists). Absent → 404, the ANSWER "the ref is gone", which the
		// backend maps to (false, nil); present → the branch payload → (true, nil).
		if s.branchMissing {
			w.WriteHeader(http.StatusNotFound)
			enc(map[string]any{"message": "404 Branch Not Found"})
			return
		}
		enc(s.branch)
	case r.Method == http.MethodGet && lProject.MatchString(path):
		enc(s.project)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// glB64 renders s as the base64 the Repository Files API returns for file content.
// nonNilList renders a nil fixture list as `[]`, never `null`.
func nonNilList(l []map[string]any) []map[string]any {
	if l == nil {
		return []map[string]any{}
	}
	return l
}

func glB64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// glNotes builds n synthetic non-system notes starting at the given id.
func glNotes(startID, n int) []map[string]any {
	out := make([]map[string]any, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, map[string]any{
			"id":         startID + i,
			"body":       fmt.Sprintf("note %d", startID+i),
			"system":     false,
			"created_at": "2026-08-30T12:00:00Z",
			"author":     map[string]any{"id": 42, "username": "reviewer-bot"},
		})
	}
	return out
}

// glGQLTrust builds the `POST /api/graphql` response body gitlabTrustQuery expects for one
// noteable ("mergeRequest" | "issue"): the comments connection (non-system notes) and the
// activity connection (system notes), each with its completeness flag. An `updatedAt` is
// planted on the noteable so a backend that read it would show up in the golden.
func glGQLTrust(noteable string, comments, activity []map[string]any, moreComments, moreActivity bool) map[string]any {
	return map[string]any{"data": map[string]any{"project": map[string]any{
		noteable: map[string]any{
			"updatedAt": "2026-09-09T09:00:00Z",
			"comments":  map[string]any{"pageInfo": map[string]any{"hasNextPage": moreComments}, "nodes": comments},
			"activity":  map[string]any{"pageInfo": map[string]any{"hasPreviousPage": moreActivity}, "nodes": activity},
		},
	}}}
}

// glGQLNoteNode is one non-system note node: the author's GraphQL global id, username and bot
// flag, plus creation and content-edit times ("" = never edited, rendered null).
func glGQLNoteNode(username string, id int64, bot bool, created, edited string) map[string]any {
	var e any
	if edited != "" {
		e = edited
	}
	return map[string]any{
		"createdAt": created, "lastEditedAt": e,
		"author": map[string]any{"id": fmt.Sprintf("gid://gitlab/User/%d", id), "username": username, "bot": bot},
	}
}

// glGQLActivityNode is one system-note node (the activity connection reads body + createdAt only).
func glGQLActivityNode(body, created string) map[string]any {
	return map[string]any{"body": body, "createdAt": created}
}

func newGLServer(t *testing.T) *glServer {
	t.Helper()
	s := &glServer{forceStatus: map[string]int{}, users: map[string]map[string]any{},
		userSearch: map[string][]map[string]any{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.handler))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *glServer) forge() *GitLabForge {
	return &GitLabForge{Token: glTestToken, BaseURL: s.srv.URL, Client: s.srv.Client()}
}

// glTestToken is a low-entropy placeholder — NOT a real credential.
const glTestToken = "test-injected-token-0000"

// glRepo is the project coordinate every case addresses. It contains a slash once rendered,
// which is the whole point: it must reach the wire URL-encoded.
var glRepo = ForgeRepo{Owner: "medici-finance", Name: "assay"}

// glMR is a stock open draft merge request payload.
func glMR(overrides map[string]any) map[string]any {
	base := map[string]any{
		"iid": 7, "state": "opened", "draft": true, "title": "Draft: add the thing",
		"sha": "abc123", "changes_count": "3",
		"source_branch":         "feat/x",
		"target_branch":         "main",
		"detailed_merge_status": "mergeable",
		"labels":                []string{"authorization-needed"},
		"author":                map[string]any{"id": 99, "username": "worker-bot"},
		"web_url":               "https://gitlab.example/medici-finance/assay/-/merge_requests/7",
		"updated_at":            "2026-09-01T12:00:00Z",
	}
	for k, v := range overrides {
		base[k] = v
	}
	return base
}

// glIssue is a stock issue payload.
//
// The instance-global `id` is present on every fixture on purpose. GitLab always sends it,
// and the client library's Issue.UnmarshalJSON reflects on `raw["id"]` unconditionally — it
// PANICS on a payload without one. A fixture that omitted it would be testing a response
// shape the real API never produces, and would crash rather than fail.
func glIssue(overrides map[string]any) map[string]any {
	base := map[string]any{
		"id": 1000, "iid": 12, "state": "opened",
		"author":  map[string]any{"id": 5, "username": "someone"},
		"web_url": "https://gitlab.example/medici-finance/assay/-/issues/12",
	}
	for k, v := range overrides {
		base[k] = v
	}
	return base
}

// glMergeHoldMarkerNote is the marker discussion's own first note — glMergeHoldMarker's
// resolved/resolvedBy state, exactly the shape ReadMergeHold parses.
func glMergeHoldMarkerNote(resolved bool, resolvedByUsername string) map[string]any {
	n := map[string]any{
		"id": 800, "body": mergeHoldMarkerBody, "resolvable": true, "resolved": resolved,
		"author": map[string]any{"id": 42, "username": "worker-bot"},
	}
	if resolved && resolvedByUsername != "" {
		n["resolved_by"] = map[string]any{"id": 42, "username": resolvedByUsername}
	}
	return n
}

// glMergeHoldReleasedReply is the reply note SetMergeHold posts on a release, authored by
// author — real released replies are always authored by whoever actually resolved the
// discussion (SetMergeHold posts the reply as the same caller that then resolves it), so
// every non-attack call site names that same actor.
func glMergeHoldReleasedReply(id int, head string, author string) map[string]any {
	return map[string]any{
		"id":     id,
		"body":   mergeHoldReleasedMarker + "\n" + mergeHoldHeadPrefix + head,
		"author": map[string]any{"id": 42, "username": author},
	}
}

// glDiscussion wraps notes into one discussion object, the shape ReadMergeHold walks.
func glDiscussion(id string, notes ...map[string]any) map[string]any {
	return map[string]any{"id": id, "individual_note": false, "notes": notes}
}

// glCase is one golden-pinned operation. `method` names the Forge method it exercises and is
// what TestForgeGitlabCoverage reconciles against the committed inventory.
type glCase struct {
	name   string
	method string
	setup  func(s *glServer)
	run    func(f *GitLabForge) (any, error)
}

func glCases() []glCase {
	return []glCase{
		{name: "incremental_changes", method: "ChangesUpdatedSince", setup: func(s *glServer) {
			s.mrList = []map[string]any{glMR(map[string]any{"state": "merged", "merged_at": "2026-10-01T12:00:00Z"})}
		}, run: func(f *GitLabForge) (any, error) {
			return f.ChangesUpdatedSince(context.Background(), glRepo, adapters.UpdateQuery{})
		}},
		{name: "incremental_issues", method: "IssuesUpdatedSince", setup: func(s *glServer) {
			s.issueList = []map[string]any{glIssue(map[string]any{"state": "closed", "title": "issue", "description": "body", "updated_at": "2026-10-01T12:00:00Z"})}
		}, run: func(f *GitLabForge) (any, error) {
			return f.IssuesUpdatedSince(context.Background(), glRepo, adapters.UpdateQuery{})
		}},
		{
			name: "get_pull_request", method: "GetPullRequest",
			setup: func(s *glServer) { s.mr = glMR(nil) },
			run:   func(f *GitLabForge) (any, error) { return f.GetPullRequest(glRepo, 7) },
		},
		{
			// GitLab reports a TRUNCATABLE changed-file count. "1000+" must not come back as
			// 1000: a walk that also truncated at 1000 would then reconcile clean against a
			// change set that is larger than either number.
			name: "get_pull_request_truncated_changes_count", method: "GetPullRequest",
			setup: func(s *glServer) { s.mr = glMR(map[string]any{"changes_count": "1000+"}) },
			run:   func(f *GitLabForge) (any, error) { return f.GetPullRequest(glRepo, 7) },
		},
		{
			// #1091 / the forge-gitlab merge-hold brief (assay#1096). `draft_status` maps to
			// UNKNOWN here, same as every other named policy hold — gitlabMergeableState's own
			// doc comment explains why an interim mapping change (#1099) was reverted rather
			// than kept: the leniency the universal draft starting state needs belongs to
			// deskflip's `mergeable` condition alone, reading the RAW status this case carries
			// forward on GitLabMergeStatus, never the shared three-value mapping every other
			// PullRequest reader consumes.
			name: "get_pull_request_draft_status_reads_unknown_but_carries_raw_status", method: "GetPullRequest",
			setup: func(s *glServer) { s.mr = glMR(map[string]any{"detailed_merge_status": "draft_status"}) },
			run:   func(f *GitLabForge) (any, error) { return f.GetPullRequest(glRepo, 7) },
		},
		{
			name: "get_issue_plain", method: "GetIssue",
			setup: func(s *glServer) {
				s.issue = glIssue(nil)
				s.mrMissing = true
			},
			run: func(f *GitLabForge) (any, error) { return f.GetIssue(glRepo, 12) },
		},
		{
			name: "get_issue_is_merge_request", method: "GetIssue",
			setup: func(s *glServer) {
				s.issueMissing = true
				s.mr = glMR(map[string]any{"iid": 8})
			},
			run: func(f *GitLabForge) (any, error) { return f.GetIssue(glRepo, 8) },
		},
		{
			// The mapping with no GitHub analog: GitLab numbers issues and MRs separately, so
			// #9 and !9 can both exist. There is no correct single answer, so the backend
			// refuses instead of picking.
			name: "get_issue_ambiguous_both_kinds", method: "GetIssue",
			setup: func(s *glServer) {
				s.issue = glIssue(map[string]any{"iid": 9})
				s.mr = glMR(map[string]any{"iid": 9})
			},
			run: func(f *GitLabForge) (any, error) { return f.GetIssue(glRepo, 9) },
		},
		{
			// The typed read the both-kinds refusal points at: #9 and !9 both exist, the caller
			// has STATED the kind, so exactly ONE endpoint is probed and the other kind's
			// presence is irrelevant.
			name: "get_issue_typed_issue_both_kinds", method: "GetIssueTyped",
			setup: func(s *glServer) {
				s.issue = glIssue(map[string]any{"iid": 9})
				s.mr = glMR(map[string]any{"iid": 9})
			},
			run: func(f *GitLabForge) (any, error) { return f.GetIssueTyped(glRepo, 9, TargetIssue) },
		},
		{
			name: "get_issue_typed_change_both_kinds", method: "GetIssueTyped",
			setup: func(s *glServer) {
				s.issue = glIssue(map[string]any{"iid": 9})
				s.mr = glMR(map[string]any{"iid": 9})
			},
			run: func(f *GitLabForge) (any, error) { return f.GetIssueTyped(glRepo, 9, TargetChange) },
		},
		{
			// The stated kind is absent: a 404 for THAT kind (IsForgeNotFound), never the other
			// kind handed back under the wrong name.
			name: "get_issue_typed_issue_missing", method: "GetIssueTyped",
			setup: func(s *glServer) {
				s.issueMissing = true
				s.mr = glMR(map[string]any{"iid": 9})
			},
			run: func(f *GitLabForge) (any, error) { return f.GetIssueTyped(glRepo, 9, TargetIssue) },
		},
		{
			name: "get_issue_neither_kind", method: "GetIssue",
			setup: func(s *glServer) {
				s.issueMissing = true
				s.mrMissing = true
			},
			run: func(f *GitLabForge) (any, error) { return f.GetIssue(glRepo, 404) },
		},
		{
			// reset_approvals_on_push ON: "an approval exists" and "it was given at this
			// head" are the same statement, so the approval carries the head sha.
			name: "reviews_at_head_approvals_pinned", method: "ReviewsAtHead",
			setup: func(s *glServer) {
				s.mr = glMR(nil)
				s.versions = []map[string]any{
					{"id": 3, "head_commit_sha": "abc123", "created_at": "2026-08-30T10:00:00Z"},
				}
				s.projApproval = map[string]any{"reset_approvals_on_push": true}
				s.approvals = map[string]any{"approved_by": []map[string]any{
					{"user": map[string]any{"id": 42, "username": "reviewer-bot"}},
				}}
				s.notes = []map[string]any{
					{"id": 1, "body": "approved this merge request", "system": true,
						"created_at": "2026-08-30T11:00:00Z", "updated_at": "2026-08-30T11:00:00Z",
						"author": map[string]any{"id": 42, "username": "reviewer-bot"}},
					{"id": 2, "body": "Verdict: APPROVE", "system": false,
						"created_at": "2026-08-30T11:00:01Z", "updated_at": "2026-08-30T11:00:01Z",
						"author": map[string]any{"id": 42, "username": "reviewer-bot"}},
					{"id": 3, "body": "stale comment from before this head", "system": false,
						"created_at": "2026-08-30T09:00:00Z", "updated_at": "2026-08-30T09:00:00Z",
						"author": map[string]any{"id": 7, "username": "human"}},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ReviewsAtHead(glRepo, 7) },
		},
		{
			// reset_approvals_on_push OFF: the approval may predate the current head, so it
			// is reported WITHOUT a CommitID rather than stamped with one it cannot claim.
			name: "reviews_at_head_approvals_not_pinned", method: "ReviewsAtHead",
			setup: func(s *glServer) {
				s.mr = glMR(nil)
				s.versions = []map[string]any{
					{"id": 3, "head_commit_sha": "abc123", "created_at": "2026-08-30T10:00:00Z"},
				}
				s.projApproval = map[string]any{"reset_approvals_on_push": false}
				s.approvals = map[string]any{"approved_by": []map[string]any{
					{"user": map[string]any{"id": 42, "username": "reviewer-bot"}},
				}}
				s.notes = []map[string]any{}
			},
			run: func(f *GitLabForge) (any, error) { return f.ReviewsAtHead(glRepo, 7) },
		},
		{
			// issue #697. GitLab CE/Free does not expose the PROJECT approval-configuration
			// route (`reset_approvals_on_push` is Premium+), so it answers 404 there — while
			// the per-MR approvals route still answers 200. A 404 on the project route must
			// DEGRADE head-pinning only (approvals reported WITHOUT a CommitID, exactly as the
			// unpinned case above), NOT fail the whole review read closed. The golden proves
			// two things at once: the request footprint still reaches the MR approvals AND the
			// notes route after the 404 (so the board can classify CE queues), and the mapped
			// result carries the approval with an empty CommitID and no error. Contrast
			// reviews_at_head_gitlab_free_403_degrades and error_forbidden_approval_config_tier
			// below: a 403 (not 404) on this same route degrades exactly like this case
			// PROVIDED the per-MR approvals read also succeeds, but is a whole-read
			// could-not-check when that second read also 403s (the credential-rejection shape).
			name: "reviews_at_head_ce_404_degrades", method: "ReviewsAtHead",
			setup: func(s *glServer) {
				s.mr = glMR(nil)
				s.versions = []map[string]any{
					{"id": 3, "head_commit_sha": "abc123", "created_at": "2026-08-30T10:00:00Z"},
				}
				s.projApprovalStatus = http.StatusNotFound
				s.approvals = map[string]any{"approved_by": []map[string]any{
					{"user": map[string]any{"id": 42, "username": "reviewer-bot"}},
				}}
				s.notes = []map[string]any{
					{"id": 2, "body": "Verdict: APPROVE", "system": false,
						"created_at": "2026-08-30T11:00:01Z", "updated_at": "2026-08-30T11:00:01Z",
						"author": map[string]any{"id": 42, "username": "reviewer-bot"}},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ReviewsAtHead(glRepo, 7) },
		},
		{
			// gitlab.com Free tier answers the SAME Premium-gated project route with 403,
			// not 404 (measured directly against the live API). This is not a tier gate to
			// fail closed on by itself: it degrades exactly like the CE 404 case above, but
			// ONLY because the per-MR approvals read immediately below — the route a bad
			// credential would ALSO 403 — comes back 200 here. Contrast the direct
			// could-not-check assertions in TestForgeGitlabReviewsAtHead, where the SAME
			// project-route 403 is paired with a per-MR 403 and the whole read stays
			// could-not-check: the degrade is conditioned on the per-MR read succeeding,
			// never on the project route's status alone.
			name: "reviews_at_head_gitlab_free_403_degrades", method: "ReviewsAtHead",
			setup: func(s *glServer) {
				s.mr = glMR(nil)
				s.versions = []map[string]any{
					{"id": 3, "head_commit_sha": "abc123", "created_at": "2026-08-30T10:00:00Z"},
				}
				s.projApprovalStatus = http.StatusForbidden
				s.approvals = map[string]any{"approved_by": []map[string]any{
					{"user": map[string]any{"id": 42, "username": "reviewer-bot"}},
				}}
				s.notes = []map[string]any{
					{"id": 2, "body": "Verdict: APPROVE", "system": false,
						"created_at": "2026-08-30T11:00:01Z", "updated_at": "2026-08-30T11:00:01Z",
						"author": map[string]any{"id": 42, "username": "reviewer-bot"}},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ReviewsAtHead(glRepo, 7) },
		},
		{
			// Pagination is signalled by the X-Next-Page HEADER on GitLab, not by Link
			// relations and not by a short page. This case serves a FULL-looking first page
			// with the header set and a second page without it: a walk that stopped on a
			// short page would read only two of the three notes.
			name: "reviews_walk_two_note_pages", method: "ReviewsAtHead",
			setup: func(s *glServer) {
				s.mr = glMR(nil)
				s.versions = []map[string]any{
					{"id": 3, "head_commit_sha": "abc123", "created_at": "2026-08-30T10:00:00Z"},
				}
				s.projApproval = map[string]any{"reset_approvals_on_push": true}
				s.approvals = map[string]any{"approved_by": []map[string]any{}}
				s.notePages = true
			},
			run: func(f *GitLabForge) (any, error) {
				rs, err := f.ReviewsAtHead(glRepo, 7)
				return len(rs), err
			},
		},
		{
			name: "list_changed_files", method: "ListChangedFiles",
			setup: func(s *glServer) {
				s.diffs = []map[string]any{
					{"old_path": "secrets/auth/token.go", "new_path": "config/authz/token.go", "renamed_file": true},
					{"old_path": "docs/desk-tools.md", "new_path": "docs/desk-tools.md"},
					{"old_path": "cmd/new.go", "new_path": "cmd/new.go", "new_file": true},
					{"old_path": "cmd/gone.go", "new_path": "cmd/gone.go", "deleted_file": true},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListChangedFiles(glRepo, 7) },
		},
		{
			name: "checks_at_head", method: "ChecksAtHead",
			setup: func(s *glServer) {
				s.commit = map[string]any{"id": "abc123", "status": "failed",
					"last_pipeline": map[string]any{"id": 55, "status": "failed"}}
				s.statuses = []map[string]any{
					{"name": "leak-sweep", "status": "success"},
					{"name": "external/policy", "status": "canceled"},
				}
				// The JOB id is GitLab's per-execution identifier and maps to the same
				// interface ID GitHub's check-run id does; `deploy` carries none, pinning
				// that an absent id maps to "" rather than "0".
				s.jobs = []map[string]any{
					{"id": 9001, "name": "go-test", "status": "success"},
					{"id": 9002, "name": "lint", "status": "failed"},
					{"name": "deploy", "status": "manual"},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ChecksAtHead(glRepo, "abc123") },
		},
		{
			// issue #1125 — the shape a GitLab adopter actually runs: ONE `merge_request_event`
			// pipeline at the head, one job, everything green. The golden pins the two facts the
			// flip gate depends on: the head PIPELINE arrives as a status context named
			// `pipeline` — the very context RequiredStatusChecks names on a pipeline-gated
			// project, so the required verdict is one the rollup carries — and the job arrives
			// alongside it as a green check run. Before the fix nothing in this rollup was ever
			// named `pipeline`, so the gate read a green MR as "a required check that did not
			// report on this head at all" and refused every flip.
			name: "checks_at_head_green_mr_pipeline", method: "ChecksAtHead",
			setup: func(s *glServer) {
				s.commit = map[string]any{"id": "abc123", "status": "success",
					"last_pipeline": map[string]any{"id": 77, "sha": "abc123", "status": "success",
						"source": "merge_request_event", "created_at": "2026-09-15T10:00:00Z"}}
				s.statuses = []map[string]any{}
				s.jobs = []map[string]any{
					{"id": 9101, "name": "statusgen-lint", "status": "success",
						"finished_at": "2026-09-15T10:04:00Z"},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ChecksAtHead(glRepo, "abc123") },
		},
		{
			// A job declared `allow_failure: true` that FAILED does not block the merge — the
			// pipeline it belongs to still reports success — so it maps to the neutral
			// conclusion rather than a failure. Mapping it `failure` would make the job entry
			// contradict the pipeline entry inside ONE rollup, which is the same
			// two-readings-of-one-fact defect #1125 is about.
			name: "checks_at_head_allowed_failure_job", method: "ChecksAtHead",
			setup: func(s *glServer) {
				s.commit = map[string]any{"id": "abc123", "status": "success",
					"last_pipeline": map[string]any{"id": 78, "sha": "abc123", "status": "success",
						"created_at": "2026-09-15T10:00:00Z"}}
				s.jobs = []map[string]any{
					{"id": 9201, "name": "statusgen-lint", "status": "success"},
					{"id": 9202, "name": "flaky-probe", "status": "failed", "allow_failure": true},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ChecksAtHead(glRepo, "abc123") },
		},
		{
			// A pipeline stamped with a DIFFERENT sha is not a verdict on this head: it is not
			// mapped, so the rollup carries no `pipeline` context and a pipeline-gated project
			// reads the head as could-not-check rather than borrowing an older head's green.
			name: "checks_at_head_pipeline_off_head", method: "ChecksAtHead",
			setup: func(s *glServer) {
				s.commit = map[string]any{"id": "abc123", "status": "success",
					"last_pipeline": map[string]any{"id": 79, "sha": "deadbee", "status": "success"}}
				s.jobs = []map[string]any{}
			},
			run: func(f *GitLabForge) (any, error) { return f.ChecksAtHead(glRepo, "abc123") },
		},
		{
			// No pipeline at the head: empty check-runs and a zero count is a truthful "no
			// jobs", which the caller must be able to tell apart from a could-not-check. The
			// request trace pins the #1411 fallback: with commit.last_pipeline absent the
			// backend STILL issues the by-SHA read (`pipelines?sha=`) before concluding there is
			// no pipeline — it does not assume absence from the commit document alone.
			name: "checks_at_head_no_pipeline", method: "ChecksAtHead",
			setup: func(s *glServer) {
				s.commit = map[string]any{"id": "abc123", "status": "success"}
				s.statuses = []map[string]any{{"name": "leak-sweep", "status": "success"}}
			},
			run: func(f *GitLabForge) (any, error) { return f.ChecksAtHead(glRepo, "abc123") },
		},
		{
			// #6234: GitLab has no check-suite container, so the read answers the EMPTY set and
			// issues no request — the golden's empty request trace pins that.
			name: "check_suites_at_head_none", method: "CheckSuitesAtHead",
			setup: func(s *glServer) {},
			run:   func(f *GitLabForge) (any, error) { return f.CheckSuitesAtHead(glRepo, "abc123") },
		},
		{
			// #6508: GitLab serves no viewer-relative BLOCKED, so the requirement read is an
			// Unverifiable error and issues no request — the empty request trace pins that.
			name: "merge_requirements_unverifiable", method: "MergeRequirements",
			setup: func(s *glServer) {},
			run:   func(f *GitLabForge) (any, error) { return f.MergeRequirements(glRepo, 7) },
		},
		{
			// issue #1411 — the merge_request_event shape #1125 / PR #1134 missed: the commit
			// document carries NO `last_pipeline`, yet a GREEN pipeline exists at the head SHA
			// and is reachable through the SAME by-SHA read ListOpenChanges already uses
			// (`pipelines?sha=`). The golden pins that ChecksAtHead falls back to that read and
			// publishes the head pipeline as the `pipeline` status context — the very name a
			// pipeline-gated project REQUIRES — so `deskflip` checks-green matches instead of
			// refusing a real success. The job of that fallback pipeline arrives alongside it.
			name: "checks_at_head_mr_pipeline_via_shalist", method: "ChecksAtHead",
			setup: func(s *glServer) {
				s.commit = map[string]any{"id": "abc123", "status": "success"}
				s.statuses = []map[string]any{}
				s.pipelines = []map[string]any{
					{"id": 77, "sha": "abc123", "status": "success", "source": "merge_request_event",
						"created_at": "2026-09-15T10:00:00Z"},
				}
				s.jobs = []map[string]any{
					{"id": 9101, "name": "statusgen-lint", "status": "success",
						"finished_at": "2026-09-15T10:04:00Z"},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ChecksAtHead(glRepo, "abc123") },
		},
		{
			// The fail-closed twin of the case above: commit.last_pipeline absent AND no pipeline
			// at the head SHA via the by-SHA read either. The fallback read is issued (the trace
			// shows the `pipelines?sha=` GET) and comes back empty, so NO `pipeline` context is
			// published — a pipeline-gated head with no verdict stays could-not-check, never a
			// pass. This proves the #1411 fallback does not paper over a genuinely missing check.
			name: "checks_at_head_mr_pipeline_absent_via_shalist", method: "ChecksAtHead",
			setup: func(s *glServer) {
				s.commit = map[string]any{"id": "abc123", "status": "success"}
				s.statuses = []map[string]any{}
				// No s.pipelines fixture: the by-SHA read answers empty for this head.
			},
			run: func(f *GitLabForge) (any, error) { return f.ChecksAtHead(glRepo, "abc123") },
		},
		{
			// Both halves of the reaction mapping at once: GitLab's `thumbsup` must arrive as
			// the `+1` a caller matches on, and the BOT's award must NOT be typed "User" —
			// a human-only caller would admit it, and GitLab's award payload carries no bot
			// flag of its own.
			name: "issue_reactions_human_and_bot", method: "IssueReactions",
			setup: func(s *glServer) {
				s.awards = []map[string]any{
					{"name": "thumbsup", "user": map[string]any{"id": 1, "username": "ian"}},
					{"name": "thumbsup", "user": map[string]any{"id": 2, "username": "desk-bot"}},
					{"name": "tada", "user": map[string]any{"id": 1, "username": "ian"}},
				}
				s.users["1"] = map[string]any{"id": 1, "username": "ian", "bot": false}
				s.users["2"] = map[string]any{"id": 2, "username": "desk-bot", "bot": true}
			},
			run: func(f *GitLabForge) (any, error) { return f.IssueReactions(glRepo, 7) },
		},
		{
			// An unresolvable actor is typed EMPTY, never "User": a caller that requires a
			// human must refuse rather than admit an actor whose kind is unknown.
			name: "issue_reactions_unresolvable_actor", method: "IssueReactions",
			setup: func(s *glServer) {
				s.awards = []map[string]any{
					{"name": "thumbsup", "user": map[string]any{"id": 3, "username": "ghost"}},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.IssueReactions(glRepo, 7) },
		},
		{
			name: "repo_visibility", method: "RepoVisibility",
			setup: func(s *glServer) { s.project = map[string]any{"visibility": "public"} },
			run:   func(f *GitLabForge) (any, error) { return f.RepoVisibility(glRepo) },
		},
		{
			// only_allow_merge_if_pipeline_succeeds ON → the merge is gated on the pipeline, so
			// the required set is non-empty (a synthetic "pipeline" context). This is what makes
			// an absent rollup could-not-verify rather than green at the deskflip gate.
			name: "required_status_checks_pipeline_gated", method: "RequiredStatusChecks",
			setup: func(s *glServer) {
				s.project = map[string]any{"only_allow_merge_if_pipeline_succeeds": true}
			},
			run: func(f *GitLabForge) (any, error) { return f.RequiredStatusChecks(glRepo, "main") },
		},
		{
			// Setting OFF → nothing forces a check, so the required set is empty and an absent
			// rollup is green.
			name: "required_status_checks_none", method: "RequiredStatusChecks",
			setup: func(s *glServer) {
				s.project = map[string]any{"only_allow_merge_if_pipeline_succeeds": false}
			},
			run: func(f *GitLabForge) (any, error) { return f.RequiredStatusChecks(glRepo, "main") },
		},
		{
			name: "create_draft_change", method: "CreateDraftChange",
			setup: func(s *glServer) {
				s.createMR = glMR(map[string]any{"iid": 21, "title": "Draft: t"})
			},
			run: func(f *GitLabForge) (any, error) {
				return f.CreateDraftChange(glRepo, DraftChangeInput{Title: "t", Body: "b", Head: "feat/x", Base: "main"})
			},
		},
		{
			// A caller that spelled the prefix itself must not end up with it twice.
			name: "create_draft_change_title_already_prefixed", method: "CreateDraftChange",
			setup: func(s *glServer) {
				s.createMR = glMR(map[string]any{"iid": 22, "title": "Draft: t"})
			},
			run: func(f *GitLabForge) (any, error) {
				return f.CreateDraftChange(glRepo, DraftChangeInput{Title: "Draft: t", Body: "b", Head: "feat/x", Base: "main"})
			},
		},
		{
			// The prefix is the ONLY draft mechanism GitLab has, so if the created MR does
			// not come back marked draft the change is open for review when it was meant to
			// be a draft. Handing back a PullRef would misrepresent it.
			name: "create_draft_change_not_marked_draft", method: "CreateDraftChange",
			setup: func(s *glServer) {
				s.createMR = glMR(map[string]any{"iid": 23, "title": "t", "draft": false})
			},
			run: func(f *GitLabForge) (any, error) {
				return f.CreateDraftChange(glRepo, DraftChangeInput{Title: "t", Body: "b", Head: "feat/x", Base: "main"})
			},
		},
		{
			// issue #1415, Part 1 — DIAGNOSTICS. A 400 carrying a GitLab `{"message": …}`
			// body must reach the caller with that message preserved, not as a bare "HTTP
			// 400". The chosen body is a GENUINE validation refusal (a duplicate MR already
			// open on this source branch) — it names "source branch" but NOT "does not
			// exist", so it is NEVER matched by the transient-retry guard: the golden's single
			// captured request proves it was surfaced on the first response, not retried.
			name: "create_draft_change_400_preserves_message", method: "CreateDraftChange",
			setup: func(s *glServer) {
				s.createMRStatus = http.StatusBadRequest
				s.createMRErrBody = map[string]any{"message": []string{
					"Another open merge request already exists for this source branch: !5"}}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.CreateDraftChange(glRepo, DraftChangeInput{Title: "t", Body: "b", Head: "feat/x", Base: "main"})
			},
		},
		{
			// The branch→change lookup: source_branch + state=opened, single match. A fork's branch of
			// the same name is another branch.
			name: "open_change_for_branch", method: "OpenChangeForBranch",
			setup: func(s *glServer) {
				s.mrList = []map[string]any{glMR(map[string]any{"iid": 8, "source_project_id": 2, "target_project_id": 1}), glMR(map[string]any{"iid": 7})}
			},
			run: func(f *GitLabForge) (any, error) { return f.OpenChangeForBranch(glRepo, "feat/x") },
		},
		{
			// No open MR on the branch → (nil, nil): empty result, no error.
			name: "open_change_for_branch_none", method: "OpenChangeForBranch",
			setup: func(s *glServer) { s.mrList = []map[string]any{} },
			run:   func(f *GitLabForge) (any, error) { return f.OpenChangeForBranch(glRepo, "feat/gone") },
		},
		{
			// TWO open MRs on one source branch → a could-not-check REFUSAL, never a first-match.
			name: "open_change_for_branch_ambiguous_refuses", method: "OpenChangeForBranch",
			setup: func(s *glServer) {
				s.mrList = []map[string]any{
					glMR(map[string]any{"iid": 7}), glMR(map[string]any{"iid": 8}),
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.OpenChangeForBranch(glRepo, "feat/x") },
		},
		{
			// deskpr edit's body replace: PUT /merge_requests/:iid with description only.
			name: "edit_change", method: "EditChange",
			setup: func(s *glServer) { s.updateMR = glMR(nil) },
			run: func(f *GitLabForge) (any, error) {
				return nil, f.EditChange(glRepo, 7, EditChangeInput{Body: "new description"})
			},
		},
		{
			// deskfile's dedupe search over the project's issues.
			name: "search_issues", method: "SearchIssues",
			setup: func(s *glServer) {
				s.issueList = []map[string]any{glIssue(map[string]any{
					"iid": 12, "title": "flip races on relabel", "state": "opened",
					"labels": []string{"bug"},
				})}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.SearchIssues(glRepo, SearchIssuesInput{Query: "flip race relabel"})
			},
		},
		{
			// deskfile's label-existence probe: the project's label names, read-only.
			name: "list_labels", method: "ListLabels",
			setup: func(s *glServer) {
				s.projLabels = []map[string]any{
					{"id": 1, "name": "bug"}, {"id": 2, "name": "raised-by:worker"},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListLabels(glRepo) },
		},
		{
			name: "post_comment_on_issue", method: "PostComment",
			setup: func(s *glServer) {
				s.issue = glIssue(nil)
				s.mrMissing = true
			},
			run: func(f *GitLabForge) (any, error) { return f.PostComment(glRepo, 12, "hello") },
		},
		{
			name: "post_comment_on_merge_request", method: "PostComment",
			setup: func(s *glServer) {
				s.issueMissing = true
				s.mr = glMR(nil)
			},
			run: func(f *GitLabForge) (any, error) { return f.PostComment(glRepo, 7, "hello") },
		},
		{
			// The typed write: #9 and !9 both exist, and the note lands on the STATED kind's
			// endpoint with NO resolving read — the golden's single request is the assertion.
			name: "post_comment_typed_issue_both_kinds", method: "PostCommentTyped",
			setup: func(s *glServer) {
				s.issue = glIssue(map[string]any{"iid": 9})
				s.mr = glMR(map[string]any{"iid": 9})
			},
			run: func(f *GitLabForge) (any, error) { return f.PostCommentTyped(glRepo, 9, TargetIssue, "hello") },
		},
		{
			name: "post_comment_typed_change_both_kinds", method: "PostCommentTyped",
			setup: func(s *glServer) {
				s.issue = glIssue(map[string]any{"iid": 9})
				s.mr = glMR(map[string]any{"iid": 9})
			},
			run: func(f *GitLabForge) (any, error) { return f.PostCommentTyped(glRepo, 9, TargetChange, "hello") },
		},
		{
			// The note is posted BEFORE the approval. The request sequence in the golden is
			// the assertion: a failure between the two must leave reasoning-without-a-grant,
			// never a grant-without-reasoning.
			name: "post_review_approve", method: "PostReview",
			setup: func(s *glServer) { s.approvals = map[string]any{"approved": true} },
			run: func(f *GitLabForge) (any, error) {
				return nil, f.PostReview(glRepo, 7, ReviewInput{HeadSHA: "abc123", Event: "APPROVE", Body: "ok"})
			},
		},
		{
			name: "post_review_request_changes", method: "PostReview",
			setup: func(s *glServer) {},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.PostReview(glRepo, 7, ReviewInput{HeadSHA: "abc123", Event: "REQUEST_CHANGES", Body: "no"})
			},
		},
		{
			name: "post_review_comment", method: "PostReview",
			setup: func(s *glServer) {},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.PostReview(glRepo, 7, ReviewInput{HeadSHA: "abc123", Event: "COMMENT", Body: "fyi"})
			},
		},
		{
			// An unknown verb must be refused, not degraded to a comment: a failed approval
			// that returns nil is indistinguishable from a granted one.
			name: "post_review_unknown_event", method: "PostReview",
			setup: func(s *glServer) {},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.PostReview(glRepo, 7, ReviewInput{HeadSHA: "abc123", Event: "DISMISS", Body: "x"})
			},
		},
		{
			name: "mark_ready_for_review", method: "MarkReadyForReview",
			setup: func(s *glServer) {
				s.mr = glMR(nil)
				s.updateMR = glMR(map[string]any{"draft": false, "title": "add the thing"})
			},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.MarkReadyForReview(gitlabNodeID(glRepo, 7))
			},
		},
		{
			// Already ready: no write is emitted at all. The empty request tail after the
			// read is the assertion.
			name: "mark_ready_for_review_already_ready", method: "MarkReadyForReview",
			setup: func(s *glServer) {
				s.mr = glMR(map[string]any{"draft": false, "title": "add the thing"})
			},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.MarkReadyForReview(gitlabNodeID(glRepo, 7))
			},
		},
		{
			// A GitHub node id handed to the GitLab backend is a wiring bug; it must not be
			// half-parsed into a request at some other project.
			name: "mark_ready_for_review_foreign_id", method: "MarkReadyForReview",
			setup: func(s *glServer) {},
			run:   func(f *GitLabForge) (any, error) { return nil, f.MarkReadyForReview("PR_kwDOabc123") },
		},
		{
			// The post-flip backstop's revert (#6242): the draft marker goes back on the title.
			name: "convert_to_draft", method: "ConvertToDraft",
			setup: func(s *glServer) {
				s.mr = glMR(map[string]any{"draft": false, "title": "add the thing"})
				s.updateMR = glMR(map[string]any{"draft": true, "title": "Draft: add the thing"})
			},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.ConvertToDraft(gitlabNodeID(glRepo, 7))
			},
		},
		{
			// Already a draft: no write is emitted. The empty request tail after the read is
			// the assertion.
			name: "convert_to_draft_already_draft", method: "ConvertToDraft",
			setup: func(s *glServer) { s.mr = glMR(nil) },
			run: func(f *GitLabForge) (any, error) {
				return nil, f.ConvertToDraft(gitlabNodeID(glRepo, 7))
			},
		},
		{
			name: "file_issue", method: "FileIssue",
			setup: func(s *glServer) {
				s.createIssue = glIssue(map[string]any{"iid": 33,
					"web_url": "https://gitlab.example/medici-finance/assay/-/issues/33"})
			},
			run: func(f *GitLabForge) (any, error) {
				return f.FileIssue(glRepo, IssueInput{Title: "bug", Body: "detail"})
			},
		},
		{
			// GitLab has no state_reason. The reason is recorded as a note before the close
			// so it survives, rather than being dropped where nobody can see it went missing.
			name: "close_issue", method: "CloseIssue",
			setup: func(s *glServer) { s.issue = glIssue(map[string]any{"iid": 33, "state": "closed"}) },
			run:   func(f *GitLabForge) (any, error) { return nil, f.CloseIssue(glRepo, 33, "not_planned") },
		},
		{
			// CloseIssue's inverse: ONE request, `state_event=reopen` on the ISSUE endpoint, and no
			// note — there is no reason to record on a reopen. Pinned so the op can never grow a
			// second request or drift onto the merge-request sequence.
			name: "reopen_issue", method: "ReopenIssue",
			setup: func(s *glServer) { s.issue = glIssue(map[string]any{"iid": 33, "state": "opened"}) },
			run:   func(f *GitLabForge) (any, error) { return nil, f.ReopenIssue(glRepo, 33) },
		},
		{
			name: "close_issue_no_reason", method: "CloseIssue",
			setup: func(s *glServer) { s.issue = glIssue(map[string]any{"iid": 33, "state": "closed"}) },
			run:   func(f *GitLabForge) (any, error) { return nil, f.CloseIssue(glRepo, 33, "") },
		},
		{
			// The half GitLab CE CAN serve: a ref in refs/heads is a branch, and the Branches
			// API deletes branches at Free tier. The golden pins that the project coordinate
			// travels URL-encoded and the branch name occupies its own segment.
			name: "delete_ref_branch", method: "DeleteRef",
			setup: func(s *glServer) {},
			run:   func(f *GitLabForge) (any, error) { return nil, f.DeleteRef(glRepo, "heads/feat/x") },
		},
		{
			// The half it cannot: GitLab CE exposes no general ref-delete endpoint, so a claim
			// ref outside refs/heads is a could-not-check REFUSAL with zero requests emitted —
			// not a silent success, and not a guessed endpoint. A backend that reported this as
			// released would tell the dispatcher a held claim is free.
			name: "delete_ref_non_branch_namespace_refused", method: "DeleteRef",
			setup: func(s *glServer) {},
			run:   func(f *GitLabForge) (any, error) { return nil, f.DeleteRef(glRepo, "dispatch/item--01") },
		},
		{
			// RefExists is DeleteRef's read twin, and reaches exactly as far: the Branches API is
			// GitLab CE's only ref-existence read. A present branch (the dispatch claim ref lives
			// INSIDE refs/heads, so it round-trips here) reads as (true, nil). The golden pins the
			// project coordinate travels URL-encoded and the branch occupies its own segment.
			name: "ref_exists_present", method: "RefExists",
			setup: func(s *glServer) {
				s.branch = map[string]any{"name": "dispatch/item--01", "commit": map[string]any{"id": "abc123"}}
			},
			run: func(f *GitLabForge) (any, error) { return f.RefExists(glRepo, "heads/dispatch/item--01") },
		},
		{
			// A 404 from the Branches API is the ANSWER "the ref is absent" — (false, nil), never
			// a read failure. Only this positive-absent ages a dispatch stamp out.
			name: "ref_exists_absent", method: "RefExists",
			setup: func(s *glServer) { s.branchMissing = true },
			run:   func(f *GitLabForge) (any, error) { return f.RefExists(glRepo, "heads/dispatch/item--01") },
		},
		{
			// The half GitLab CE cannot serve: a ref OUTSIDE refs/heads has no ref-existence
			// endpoint, so it is a could-not-check REFUSAL with zero requests emitted — never a
			// guessed "absent" that would tell the floor a held claim was released.
			name: "ref_exists_non_branch_namespace_refused", method: "RefExists",
			setup: func(s *glServer) {},
			run:   func(f *GitLabForge) (any, error) { return f.RefExists(glRepo, "tags/v1.2.3") },
		},
		{
			// MatchingRefs is the review-claim-FAMILY read twin, and GitLab CE cannot serve it at
			// all: there is no endpoint that prefix-lists arbitrary custom refs (only branches and
			// tags list), so it is a could-not-check REFUSAL with zero requests emitted — never a
			// guessed empty family that would tell the floor a held review cycle was released.
			name: "matching_refs_non_listable_refused", method: "MatchingRefs",
			setup: func(s *glServer) {},
			run:   func(f *GitLabForge) (any, error) { return f.MatchingRefs(glRepo, "refs/dispatch/tracker--pr-547") },
		},
		{
			// The resource-label-events endpoint is GitLab's exact analog of the GitHub
			// timeline read: add/remove per label WITH the acting user. `remove` events are
			// retained to resolve standing provenance; an event whose label GitLab has
			// since deleted comes back unnamed and is dropped too — a stamp nobody can name
			// attests to nothing.
			name: "list_label_events", method: "ListLabelEvents",
			setup: func(s *glServer) {
				s.labelEvents = []map[string]any{
					{"id": 1, "action": "add", "user": map[string]any{"id": 42, "username": "desk-bot"},
						"label": map[string]any{"id": 9, "name": "dispatched-tier:strong"}},
					{"id": 2, "action": "remove", "user": map[string]any{"id": 42, "username": "desk-bot"},
						"label": map[string]any{"id": 9, "name": "dispatched-tier:strong"}},
					{"id": 3, "action": "add", "user": map[string]any{"id": 42, "username": "desk-bot"},
						"label": map[string]any{"id": 0, "name": ""}},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListLabelEvents(glRepo, 7) },
		},
		{
			name: "list_issue_label_events", method: "ListIssueLabelEvents",
			setup: func(s *glServer) {
				s.labelEvents = []map[string]any{{"id": 1, "action": "add", "user": map[string]any{"id": 42, "username": "desk-bot"}, "label": map[string]any{"name": "dispatched-model:gpt-6.1-sol"}}, {"id": 2, "action": "remove", "user": map[string]any{"id": 42, "username": "desk-bot"}, "label": map[string]any{"name": "dispatched-model:gpt-6.1-sol"}}}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListIssueLabelEvents(glRepo, 7) },
		},
		{
			// Op 64: the issue's whole label history with each user's id, the event of a DELETED
			// label kept with an empty name (ListIssueLabelEvents drops it over the same payload).
			name: "issue_label_history", method: "IssueLabelHistory",
			setup: func(s *glServer) {
				s.labelEvents = []map[string]any{
					{"id": 1, "action": "add", "created_at": "2026-10-01T10:00:00Z", "user": map[string]any{"id": 42, "username": "desk-bot"}, "label": map[string]any{"id": 9, "name": "needs-decision"}},
					{"id": 2, "action": "remove", "created_at": "2026-10-02T10:00:00Z", "user": map[string]any{"id": 42, "username": "desk-bot"}, "label": map[string]any{"id": 9, "name": "needs-decision"}},
					{"id": 3, "action": "remove", "created_at": "2026-10-03T10:00:00Z", "user": map[string]any{"id": 43, "username": "someone"}, "label": map[string]any{"id": 0, "name": ""}},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.IssueLabelHistory(glRepo, 7) },
		},
		{
			// SYSTEM notes are dropped: GitLab records its own activity in the same list as
			// human comments, and a caller filtering on authorship would otherwise treat a
			// system note (which carries the acting user as its author) as somebody's comment.
			// Minimized is false for every GitLab note — exact, not defaulted: GitLab has no
			// minimise feature, so nothing is hidden.
			name: "list_comments", method: "ListComments",
			setup: func(s *glServer) {
				s.notes = []map[string]any{
					{"id": 900, "body": "worker note", "system": false, "created_at": "2026-08-30T12:00:00Z",
						"author": map[string]any{"id": 42, "username": "worker-bot"}},
					{"id": 901, "body": "changed the description", "system": true,
						"created_at": "2026-08-30T12:01:00Z",
						"author":     map[string]any{"id": 42, "username": "worker-bot"}},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListComments(glRepo, 7) },
		},
		{
			// The typed read of an ISSUE thread. The endpoint is the whole point: GitLab keeps
			// issue notes and merge-request notes under separate sequences, so the untyped
			// ListComments — which walks /merge_requests/:iid/notes — reads another object's
			// thread at the same number. The golden pins that this one touches /issues/:iid/notes
			// and nothing else. An issue note carries NO opaque id (the opaque id addresses
			// merge-request notes, so handing one back would route a later edit at the wrong
			// endpoint); its numeric id is still reported.
			name: "list_comments_typed_issue", method: "ListCommentsTyped",
			setup: func(s *glServer) {
				s.issueNotes = []map[string]any{
					{"id": 950, "body": "note on the issue", "system": false,
						"created_at": "2026-08-30T12:00:00Z",
						"author":     map[string]any{"id": 42, "username": "worker-bot"}},
					{"id": 951, "body": "changed the description", "system": true,
						"created_at": "2026-08-30T12:01:00Z",
						"author":     map[string]any{"id": 42, "username": "worker-bot"}},
				}
				s.notes = []map[string]any{
					{"id": 900, "body": "note on the MERGE REQUEST sharing the number", "system": false,
						"created_at": "2026-08-30T12:00:00Z",
						"author":     map[string]any{"id": 42, "username": "worker-bot"}},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListCommentsTyped(glRepo, 7, TargetIssue) },
		},
		{
			// The typed read of a CHANGE thread is the same walk ListComments makes — the same
			// endpoint, the same system-note drop, the same opaque id — so a caller that states
			// the kind loses nothing by stating it.
			name: "list_comments_typed_change", method: "ListCommentsTyped",
			setup: func(s *glServer) {
				s.notes = []map[string]any{
					{"id": 900, "body": "note on the merge request", "system": false,
						"created_at": "2026-08-30T12:00:00Z",
						"author":     map[string]any{"id": 42, "username": "worker-bot"}},
				}
				s.issueNotes = []map[string]any{
					{"id": 950, "body": "note on the ISSUE sharing the number", "system": false,
						"created_at": "2026-08-30T12:00:00Z",
						"author":     map[string]any{"id": 42, "username": "worker-bot"}},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListCommentsTyped(glRepo, 7, TargetChange) },
		},
		{
			// The typed close of a CHANGE. CloseIssue reaches only /issues/:iid, so on a project
			// carrying both kinds at one number it closes the OTHER object; the golden pins that
			// this one issues exactly one PUT, to /merge_requests/:iid, and writes no note.
			name: "close_issue_typed_change", method: "CloseIssueTyped",
			setup: func(s *glServer) { s.updateMR = glMR(map[string]any{"iid": 33, "state": "closed"}) },
			run:   func(f *GitLabForge) (any, error) { return nil, f.CloseIssueTyped(glRepo, 33, TargetChange, "") },
		},
		{
			// The typed close of an ISSUE is CloseIssue's behaviour unchanged, state-reason note
			// included — stating the kind narrows what is reachable, it does not alter what the
			// reachable half does.
			name: "close_issue_typed_issue", method: "CloseIssueTyped",
			setup: func(s *glServer) { s.issue = glIssue(map[string]any{"iid": 33, "state": "closed"}) },
			run: func(f *GitLabForge) (any, error) {
				return nil, f.CloseIssueTyped(glRepo, 33, TargetIssue, "not_planned")
			},
		},
		{
			// A state reason on a CHANGE is REFUSED, not dropped: no forge records one on a
			// change, and a silent drop would tell the caller a distinction it asked for had
			// been recorded. Zero requests are emitted.
			name: "close_issue_typed_change_with_reason_refused", method: "CloseIssueTyped",
			setup: func(s *glServer) {},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.CloseIssueTyped(glRepo, 33, TargetChange, "not_planned")
			},
		},
		{
			name: "edit_comment", method: "EditComment",
			setup: func(s *glServer) {},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.EditComment(glRepo, "gitlab:medici-finance/assay!7#note900", "new body")
			},
		},
		{
			// A GitHub GraphQL node id handed to this backend is a wiring bug, refused before
			// a request exists — the golden's empty request list is that assertion.
			name: "edit_comment_refuses_a_foreign_id", method: "EditComment",
			setup: func(s *glServer) {},
			run:   func(f *GitLabForge) (any, error) { return nil, f.EditComment(glRepo, "IC_kwDOabc", "new body") },
		},
		{
			// An id naming a DIFFERENT project than the call is refused rather than resolved
			// in favour of either half: silently trusting one would edit a note in the wrong
			// project.
			name: "edit_comment_refuses_a_project_swap", method: "EditComment",
			setup: func(s *glServer) {},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.EditComment(glRepo, "gitlab:someone-else/thing!7#note900", "new body")
			},
		},
		{
			// The whole reconciliation lands in ONE PUT carrying add_labels and remove_labels
			// together — GitLab has no per-label MR endpoint, which here is an advantage: the
			// change is atomic where the GitHub backend issues one request per removal.
			name: "apply_labels", method: "ApplyLabels",
			setup: func(s *glServer) {
				s.mr = glMR(map[string]any{"labels": []string{"size:xl", "keep-me"}})
				s.updateMR = glMR(map[string]any{"labels": []string{"size:s", "keep-me"}})
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ApplyLabels(glRepo, 7, LabelChange{
					Target:         TargetChange,
					Add:            []LabelSpec{{Name: "size:s", Color: "c5def5", Description: "size"}},
					RemoveFamilies: []string{"size:"},
				})
			},
		},
		{
			// A duplicate label name is the ensure's post-condition already holding, not a
			// failure — the golden shows the PUT still being issued after it.
			name: "apply_labels_existing_label_ok", method: "ApplyLabels",
			setup: func(s *glServer) {
				s.labelCreateStatus = http.StatusConflict
				s.updateMR = glMR(nil)
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ApplyLabels(glRepo, 7, LabelChange{
					Target: TargetChange,
					Add:    []LabelSpec{{Name: "approval-needed", Color: "0e8a16"}},
				})
			},
		},
		{
			// #795 §4 — the review-lane ENTRY queue label. deskdispatch applies
			// `authorization-needed` when a reviewer is dispatched onto an MR; on GitLab that
			// goes through this same idempotent ensure+apply, creating the label first when the
			// project does not carry it (default 201) and then reconciling it onto the MR in the
			// one atomic PUT. Paired with apply_labels_existing_label_ok (the already-exists
			// half), this locks both queue labels to the forge-neutral label path.
			name: "apply_labels_authorization_needed", method: "ApplyLabels",
			setup: func(s *glServer) {
				s.updateMR = glMR(map[string]any{"labels": []string{"authorization-needed"}})
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ApplyLabels(glRepo, 7, LabelChange{
					Target: TargetChange,
					Add:    []LabelSpec{{Name: "authorization-needed", Color: "0e8a16"}},
				})
			},
		},
		{
			// #1154 — the model stamp's RE-STAMP removal. deskdispatch takes a foreign or stale
			// dispatched-* label OFF the MR as its own write, ahead of re-applying the intended
			// pair, so the forge records two events and the standing applier changes. A
			// remove-only change issues NO ensure (nothing is created) and NO object read (no
			// family is named): one PUT carrying only remove_labels.
			name: "apply_labels_stamp_remove_only", method: "ApplyLabels",
			setup: func(s *glServer) {
				s.updateMR = glMR(map[string]any{"labels": []string{"keep-me"}})
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ApplyLabels(glRepo, 7, LabelChange{
					Target: TargetChange,
					Remove: []string{"dispatched-model:example-model-2", "dispatched-tier:strong"},
				})
			},
		},
		{
			// An ISSUE target: the same ensure step, then the reconciliation lands on
			// `PUT /issues/:iid` — never on the merge request that shares the number. This is
			// the `deskfile new` write (stamp + to:<role> on a freshly filed issue); before the
			// target existed it went to the MR route and left the issue unlabelled.
			name: "apply_labels_issue", method: "ApplyLabels",
			setup: func(s *glServer) {
				s.issue = glIssue(map[string]any{"iid": 7, "labels": []string{"to:desk", "keep-me"}})
				s.mr = glMR(map[string]any{"labels": []string{"unrelated"}})
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ApplyLabels(glRepo, 7, LabelChange{
					Target:         TargetIssue,
					Add:            []LabelSpec{{Name: "to:reviewer", Color: "0e8a16"}, {Name: "raised-by:desk"}},
					RemoveFamilies: []string{"to:"},
				})
			},
		},
		{
			// No target, no request: the golden's empty request list is the assertion that an
			// unset target is refused rather than defaulted to either route.
			name: "apply_labels_refuses_unset_target", method: "ApplyLabels",
			setup: func(s *glServer) {},
			run: func(f *GitLabForge) (any, error) {
				return f.ApplyLabels(glRepo, 7, LabelChange{
					Add: []LabelSpec{{Name: "to:reviewer"}},
				})
			},
		},
		{
			// #6163: the Files API names no type; a read whose content hashes to blob_id and
			// whose tree entry is that blob with a regular mode is a plain file.
			name: "read_file", method: "ReadFile",
			setup: func(s *glServer) {
				s.repoFile = map[string]map[string]any{"EVIDENCE.md": glFile("EVIDENCE.md", "row one\n", glBlobRowOne, false)}
				s.repoTree = map[string][]map[string]any{"": {
					glTreeNode("docs", "tree", "040000", "tree-1"),
					glTreeNode("EVIDENCE.md", "blob", "100644", glBlobRowOne),
				}}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ReadFile(glRepo, ReadFileInput{File: "EVIDENCE.md", Ref: "feat/x"})
			},
		},
		{
			// An executable blob (mode 100755, execute_filemode true) is a plain file: the
			// neutral type has no separate executable slot.
			name: "read_file_executable", method: "ReadFile",
			setup: func(s *glServer) {
				s.repoFile = map[string]map[string]any{"tools/run.sh": glFile("tools/run.sh", "#!/bin/sh\necho hi\n", glBlobScript, true)}
				s.repoTree = map[string][]map[string]any{"tools": {glTreeNode("tools/run.sh", "blob", "100755", glBlobScript)}}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ReadFile(glRepo, ReadFileInput{File: "tools/run.sh", Ref: "feat/x"})
			},
		},
		{
			// execute_filemode disagrees with the tree mode: the two reads did not see one
			// entry, so the read is unproven.
			name: "read_file_exec_mode_mismatch", method: "ReadFile",
			setup: func(s *glServer) {
				s.repoFile = map[string]map[string]any{"tools/run.sh": glFile("tools/run.sh", "#!/bin/sh\necho hi\n", glBlobScript, false)}
				s.repoTree = map[string][]map[string]any{"tools": {glTreeNode("tools/run.sh", "blob", "100755", glBlobScript)}}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ReadFile(glRepo, ReadFileInput{File: "tools/run.sh", Ref: "feat/x"})
			},
		},
		{
			// A symbolic link is served as its own blob (the target text), which passes the
			// blob proof; only the tree mode 120000 tells it apart.
			name: "read_file_symlink", method: "ReadFile",
			setup: func(s *glServer) {
				s.repoFile = map[string]map[string]any{"docs/EVIDENCE.md": glFile("docs/EVIDENCE.md", "../shared/EVIDENCE.md", glBlobLink, false)}
				s.repoTree = map[string][]map[string]any{"docs": {glTreeNode("docs/EVIDENCE.md", "blob", "120000", glBlobLink)}}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ReadFile(glRepo, ReadFileInput{File: "docs/EVIDENCE.md", Ref: "feat/x"})
			},
		},
		{
			// A submodule is served with empty content under its commit id, which the empty
			// blob does not hash to: unproven, with no tree lookup.
			name: "read_file_submodule", method: "ReadFile",
			setup: func(s *glServer) {
				s.repoFile = map[string]map[string]any{"vendor/lib": glFile("vendor/lib", "", "0123456789abcdef0123456789abcdef01234567", false)}
				s.repoTree = map[string][]map[string]any{"vendor": {glTreeNode("vendor/lib", "commit", "160000", "0123456789abcdef0123456789abcdef01234567")}}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ReadFile(glRepo, ReadFileInput{File: "vendor/lib", Ref: "feat/x"})
			},
		},
		{
			// A blob id the content does not hash to fails the proof: unproven, no tree lookup.
			name: "read_file_blob_mismatch", method: "ReadFile",
			setup: func(s *glServer) {
				s.repoFile = map[string]map[string]any{"EVIDENCE.md": glFile("EVIDENCE.md", "row one\n", glBlobScript, false)}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ReadFile(glRepo, ReadFileInput{File: "EVIDENCE.md", Ref: "feat/x"})
			},
		},
		{
			// The tree lookup fails: the read is still served, as unproven.
			name: "read_file_tree_lookup_fails", method: "ReadFile",
			setup: func(s *glServer) {
				s.repoFile = map[string]map[string]any{"EVIDENCE.md": glFile("EVIDENCE.md", "row one\n", glBlobRowOne, false)}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ReadFile(glRepo, ReadFileInput{File: "EVIDENCE.md", Ref: "feat/x"})
			},
		},
		{
			// The tree entry names a different blob (the ref moved between reads): unproven.
			name: "read_file_tree_other_blob", method: "ReadFile",
			setup: func(s *glServer) {
				s.repoFile = map[string]map[string]any{"EVIDENCE.md": glFile("EVIDENCE.md", "row one\n", glBlobRowOne, false)}
				s.repoTree = map[string][]map[string]any{"": {glTreeNode("EVIDENCE.md", "blob", "100644", glBlobScript)}}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ReadFile(glRepo, ReadFileInput{File: "EVIDENCE.md", Ref: "feat/x"})
			},
		},
		{
			// The entry sits past the first tree page: the walk follows X-Next-Page.
			name: "read_file_tree_paged", method: "ReadFile",
			setup: func(s *glServer) {
				s.repoFile = map[string]map[string]any{"EVIDENCE.md": glFile("EVIDENCE.md", "row one\n", glBlobRowOne, false)}
				s.repoTree = map[string][]map[string]any{"": {
					glTreeNode("AGENTS.md", "blob", "100644", glBlobScript),
					glTreeNode("EVIDENCE.md", "blob", "100644", glBlobRowOne),
				}}
				s.repoTreePerPage = 1
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ReadFile(glRepo, ReadFileInput{File: "EVIDENCE.md", Ref: "feat/x"})
			},
		},
		{
			// A response that names no blob id does not identify an entry: it stays untyped
			// (Kind ""), which every caller needing a plain record refuses.
			name: "read_file_untyped", method: "ReadFile",
			setup: func(s *glServer) {
				f := glFile("EVIDENCE.md", "row one\n", "", false)
				delete(f, "blob_id")
				s.repoFile = map[string]map[string]any{"EVIDENCE.md": f}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ReadFile(glRepo, ReadFileInput{File: "EVIDENCE.md", Ref: "feat/x"})
			},
		},
		{
			// Update path: the default branch is NOT the target, the file exists, so the
			// idempotency read finds it and the commit carries an update action. The response
			// returns its exact commit id; the display author is not an account login.
			name: "write_file_updates_existing", method: "WriteFile",
			setup: func(s *glServer) {
				s.project = map[string]any{"visibility": "private", "default_branch": "main"}
				s.repoFile = map[string]map[string]any{
					"EVIDENCE.md": {
						"file_name": "EVIDENCE.md", "file_path": "EVIDENCE.md",
						"content": glB64("row one\n"), "encoding": "base64",
						"ref": "feat/x", "blob_id": "blob-1", "last_commit_id": "commit-1",
					},
				}
				s.updateCommitResp = map[string]any{"id": "landed-commit"}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.WriteFile(glRepo, WriteFileInput{
					File: "EVIDENCE.md", Branch: "feat/x", Content: []byte("row one\nrow two\n"),
					Message: "Evidence: verification row",
				})
			},
		},
		{
			// Create path: the file is genuinely new — absent on the START branch (`main`) the
			// side branch is cut from — so the existence probe reads `ref=main`, 404s, and the
			// commit has a create action, with StartBranch naming the base for the inline
			// branch-creation (no separate CreateRef op needed). This is the create-action
			// path on the side-branch lane: a genuinely new sidecar file.
			name: "write_file_creates_with_start_branch", method: "WriteFile",
			setup: func(s *glServer) {
				s.project = map[string]any{"visibility": "private", "default_branch": "main"}
				s.repoFile = map[string]map[string]any{} // absent everywhere → 404 → create
				s.createCommitResp = map[string]any{"id": "landed-commit"}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.WriteFile(glRepo, WriteFileInput{
					File: "EVIDENCE.md", Branch: "evidence/row", Content: []byte("row one\n"),
					Message: "Evidence: verification row", StartBranch: "main",
				})
			},
		},
		{
			// issue #1412: landing Evidence into an EXISTING brief via the side-branch lane. The
			// target branch (`evidence/row`) does not yet exist — StartBranch cuts it inline from
			// the base — and the file ALREADY exists on that base (`main`). The existence probe
			// therefore reads the START branch, finds the file, and the commit has an update action that carries
			// start_branch to create the side branch inline (and last_commit_id from the base as
			// the optimistic lock). Before the fix the probe read the not-yet-created target branch,
			// 404'd, and issued a create (POST) that GitLab rejects HTTP 400 because the path exists
			// on the base — the exact defect this case pins.
			name: "write_file_updates_existing_via_start_branch", method: "WriteFile",
			setup: func(s *glServer) {
				s.project = map[string]any{"visibility": "private", "default_branch": "main"}
				s.repoFile = map[string]map[string]any{
					"EVIDENCE.md": {
						"file_name": "EVIDENCE.md", "file_path": "EVIDENCE.md",
						"content": glB64("row one\n"), "encoding": "base64",
						"ref": "main", "blob_id": "blob-1", "last_commit_id": "commit-1",
					},
				}
				s.repoFileRefs = map[string]bool{"main": true} // on the base, NOT on the side branch
				s.updateCommitResp = map[string]any{"id": "landed-commit"}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.WriteFile(glRepo, WriteFileInput{
					File: "EVIDENCE.md", Branch: "evidence/row", Content: []byte("row one\nrow two\n"),
					Message: "Evidence: verification row", StartBranch: "main",
				})
			},
		},
		{
			// issue #1412's widening guard: the probe reports the file present (so the commit carries an
			// update action), but the commit itself fails — a race that removed the path between probe and write,
			// or a caller bug. The failure surfaces as could-not-check; it is NEVER retried as a
			// create. The request list ends at the failed commit with no retry behind it, which is what
			// proves the fix did not widen into "always succeed".
			name: "write_file_update_race_is_could_not_check", method: "WriteFile",
			setup: func(s *glServer) {
				s.project = map[string]any{"visibility": "private", "default_branch": "main"}
				s.repoFile = map[string]map[string]any{
					"EVIDENCE.md": {
						"file_name": "EVIDENCE.md", "file_path": "EVIDENCE.md",
						"content": glB64("row one\n"), "encoding": "base64",
						"ref": "main", "blob_id": "blob-1", "last_commit_id": "commit-1",
					},
				}
				s.repoFileRefs = map[string]bool{"main": true}
				s.updateFileStatus = http.StatusBadRequest // the commit fails
			},
			run: func(f *GitLabForge) (any, error) {
				return f.WriteFile(glRepo, WriteFileInput{
					File: "EVIDENCE.md", Branch: "evidence/row", Content: []byte("row one\nrow two\n"),
					Message: "Evidence: verification row", StartBranch: "main",
				})
			},
		},
		{
			// The writability probe: the target IS the default branch, which GitLab protects
			// (pilot D-8), so the backend returns the DefaultBranchNotWritable sentinel and makes
			// NO write call — the golden's request list shows only the project read.
			name: "write_file_default_branch_closed", method: "WriteFile",
			setup: func(s *glServer) {
				s.project = map[string]any{"visibility": "private", "default_branch": "main"}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.WriteFile(glRepo, WriteFileInput{
					File: "EVIDENCE.md", Branch: "main", Content: []byte("row one\n"),
					Message: "Evidence: verification row",
				})
			},
		},
		{
			name: "push_transport_hint", method: "PushTransportHint",
			setup: func(s *glServer) {},
			run:   func(f *GitLabForge) (any, error) { return f.PushTransportHint(glRepo), nil },
		},
		{
			name: "error_not_found", method: "GetPullRequest",
			setup: func(s *glServer) { s.forceStatus["/merge_requests/7"] = http.StatusNotFound },
			run:   func(f *GitLabForge) (any, error) { return f.GetPullRequest(glRepo, 7) },
		},
		{
			name: "error_forbidden_tier", method: "GetPullRequest",
			setup: func(s *glServer) { s.forceStatus["/merge_requests/7"] = http.StatusForbidden },
			run:   func(f *GitLabForge) (any, error) { return f.GetPullRequest(glRepo, 7) },
		},
		{
			// forceStatus keys on a path SUFFIX, and "/approvals" is a suffix of BOTH the
			// project approval-configuration route AND the per-MR
			// "/merge_requests/:iid/approvals" route (see glServer.projApprovalStatus's doc
			// comment) — so this case forces 403 on BOTH at once. That is deliberately the
			// credential-rejection shape, not the gitlab.com-Free-tier shape: a 403 on the
			// config route alone now degrades (reviews_at_head_gitlab_free_403_degrades
			// above), but ONLY when the per-MR read that follows succeeds. Here it does not —
			// the per-MR route 403s too — so the whole read still ends could-not-check,
			// proving the degrade is conditioned on that second read rather than unconditional.
			name: "error_forbidden_approval_config_tier", method: "ReviewsAtHead",
			setup: func(s *glServer) {
				s.mr = glMR(nil)
				s.versions = []map[string]any{
					{"id": 3, "head_commit_sha": "abc123", "created_at": "2026-08-30T10:00:00Z"},
				}
				s.forceStatus["/approvals"] = http.StatusForbidden
			},
			run: func(f *GitLabForge) (any, error) { return f.ReviewsAtHead(glRepo, 7) },
		},
		{
			// issue #686. The bulk open-change read is served in a DEGRADED shape: real change
			// metadata (so the board's NEEDS-REVIEW/RE-REVIEW trigger works), with the two
			// fields GitLab does not map 1:1 marked could-not-check PER CHANGE — MergeStateStatus
			// left EMPTY (mergeVerdictUnknown → MERGE-NOW withheld) and, with NO pipeline at this
			// head, the CI rollup a single GitLabRollupUnmapped entry (ciUnknown → CI-green, and
			// thus MERGE-NOW/FLIP, withheld). The head-with-a-pipeline case is the next golden.
			// LastEditedAt is likewise empty (GitLab exposes no title/body-edit timestamp).
			name: "list_open_changes", method: "ListOpenChanges",
			setup: func(s *glServer) {
				s.mrList = []map[string]any{glMR(map[string]any{
					"iid": 7, "created_at": "2026-09-01T09:00:00Z",
				})}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListOpenChanges(glRepo) },
		},
		{
			// desktools-v2 brief 09 — the review-queue snapshot is DEGRADED on GitLab: the same
			// reads as ListOpenChanges (the golden pins that no review read is made here), and
			// every change reported ReviewsComplete=false with no reviews, so the consumer reads
			// each MR's verdicts with ReviewsAtHead exactly as before.
			name: "review_queue_snapshot_degraded", method: "ReviewQueueSnapshot",
			setup: func(s *glServer) {
				s.mrList = []map[string]any{glMR(map[string]any{
					"iid": 7, "created_at": "2026-09-01T09:00:00Z",
				})}
			},
			run: func(f *GitLabForge) (any, error) { return f.ReviewQueueSnapshot(glRepo) },
		},
		{
			// issue #1125 — the board half. A head with a green pipeline is mapped for real:
			// the change carries one StatusContext rollup node named `pipeline`, from the same
			// mapping ChecksAtHead publishes, so the board reads CI green instead of the
			// permanent CI-UNKNOWN the unconditional could-not-check sentinel produced. The
			// golden also pins the per-change pipeline read (?sha=), addressed by head SHA.
			name: "list_open_changes_head_pipeline_mapped", method: "ListOpenChanges",
			setup: func(s *glServer) {
				s.mrList = []map[string]any{glMR(map[string]any{
					"iid": 7, "created_at": "2026-09-01T09:00:00Z",
				})}
				s.pipelines = []map[string]any{
					{"id": 77, "sha": "abc123", "status": "success", "source": "merge_request_event",
						"created_at": "2026-09-15T10:00:00Z"},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListOpenChanges(glRepo) },
		},
		{
			// #1339 — the states-scoped changes read behind the phantom / already-represented
			// check. It over-requests `state=all` (ordered updated_at desc) and narrows
			// client-side to exactly the OPEN+MERGED set: the golden pins that a MERGED MR
			// survives as MERGED (distinct from CLOSED, which the board's ListOpenChanges
			// collapses) with its merged_at, that a CLOSED-unmerged MR is dropped (it represents
			// no brief), and that each ChangeRef carries the source branch, head sha and body —
			// the body being where BriefRepresentedPR reads the `Brief:` trailer.
			name: "list_changes", method: "ListChanges",
			setup: func(s *glServer) {
				s.mrList = []map[string]any{
					glMR(map[string]any{"iid": 7, "state": "opened",
						"title": "Draft: open work", "description": "Brief: example-a/00",
						"sha": "aaa111", "source_branch": "feat/a"}),
					glMR(map[string]any{"iid": 8, "state": "merged",
						"title": "landed work", "description": "Brief: example-b/01",
						"sha": "bbb222", "source_branch": "feat/b",
						"merged_at": "2026-09-10T12:00:00Z"}),
					glMR(map[string]any{"iid": 9, "state": "closed",
						"title": "abandoned", "description": "Brief: example-c/02",
						"sha": "ccc333", "source_branch": "feat/c"}),
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListChanges(glRepo, OpenAndMerged()) },
		},
		{
			// issue #1033. The issue-lane summary is now a REAL read: the gate it is consumed
			// paired with (IssueTrustEvents) is served on GitLab, so deferring the list left the
			// lane enumerable-by-nobody rather than protecting anything. The golden pins the
			// request (state=opened, per_page=100) and the mapped summary — IID as the number,
			// the numeric author id the trust gate pins on, the author login left BARE (no
			// GitHub `[bot]` decoration, matching what this backend's trust reader produces),
			// labels, created-at and the web URL. No PR filter appears because GitLab cannot
			// serve a merge request from the issues endpoint at all.
			name: "list_open_issues", method: "ListOpenIssues",
			setup: func(s *glServer) {
				s.issueList = []map[string]any{
					glIssue(map[string]any{
						"id": 1000, "iid": 12, "title": "a question about the board",
						"labels": []string{"question"}, "created_at": "2026-09-01T09:00:00Z",
					}),
					glIssue(map[string]any{
						"id": 1001, "iid": 13, "title": "filed by a service account",
						"labels": []string{}, "created_at": "2026-09-02T09:00:00Z",
						"author":  map[string]any{"id": 41987965, "username": "assay-reviewer-bot"},
						"web_url": "https://gitlab.example/medici-finance/assay/-/issues/13",
					}),
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListOpenIssues(glRepo) },
		},
		{
			// GitLab trust-events brief. PRTrustEvents is a REAL read: one bounded GraphQL query over the
			// MR's notes — non-system notes become content events (username, numeric id parsed
			// from the global id, created/edited times), the LATEST `changed the description`
			// system note is the body-edit time, and the label system note is NOT (it would be
			// the spurious re-quarantine `updatedAt` gives). The bot flag is read, and the bot's
			// login stays the BARE username (no GitHub `[bot]` decoration on GitLab).
			name: "pr_trust_events", method: "PRTrustEvents",
			setup: func(s *glServer) {
				s.gql = glGQLTrust("mergeRequest",
					[]map[string]any{
						glGQLNoteNode("external-user", 501, false, "2026-09-01T10:00:00Z", ""),
						glGQLNoteNode("ada", 2001, false, "2026-09-02T10:00:00Z", ""),
						glGQLNoteNode("assay-reviewer-bot", 41987965, true, "2026-09-03T10:00:00Z", "2026-09-03T11:00:00Z"),
					},
					[]map[string]any{
						glGQLActivityNode("changed the description", "2026-08-31T09:00:00Z"),
						glGQLActivityNode("added ~bug label", "2026-09-04T09:00:00Z"),
						glGQLActivityNode("changed the description", "2026-09-01T09:00:00Z"),
					}, false, false)
			},
			run: func(f *GitLabForge) (any, error) { return f.PRTrustEvents(glRepo, 7) },
		},
		{
			// GitLab trust-events brief. The issue twin — same query over the issue noteable. A deleted
			// author (null) is carried as an EMPTY login (untrusted, the GitHub ghost handling).
			name: "issue_trust_events", method: "IssueTrustEvents",
			setup: func(s *glServer) {
				s.gql = glGQLTrust("issue",
					[]map[string]any{
						glGQLNoteNode("ada", 2001, false, "2026-09-02T10:00:00Z", ""),
						{"createdAt": "2026-09-02T12:00:00Z", "lastEditedAt": nil, "author": nil},
					},
					[]map[string]any{}, false, false)
			},
			run: func(f *GitLabForge) (any, error) { return f.IssueTrustEvents(glRepo, 12) },
		},
		{
			// The escalation-clock read (issue #2844). It reuses listNotes — the REST
			// /issues/:iid/notes walk, oldest-first, system notes dropped — rather than the
			// single-page trust GraphQL query, because the escalation clock needs the WHOLE
			// thread to find the last human response (an overflowed thread must not fail the
			// whole board). The golden pins that it touches /issues/:iid/notes, drops the system
			// note, and maps each remaining note to a content event (bare username as the login,
			// numeric id, created-at). Complete is reported true — the standard bounded notes
			// reader every GitLab note consumer shares.
			name: "issue_content_events", method: "IssueContentEvents",
			setup: func(s *glServer) {
				s.issueNotes = []map[string]any{
					{"id": 950, "body": "a human reply on the decision", "system": false,
						"created_at": "2026-09-02T10:00:00Z",
						"author":     map[string]any{"id": 2001, "username": "ada"}},
					{"id": 951, "body": "changed the description", "system": true,
						"created_at": "2026-09-02T11:00:00Z",
						"author":     map[string]any{"id": 2001, "username": "ada"}},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.IssueContentEvents(glRepo, 12) },
		},
		{
			// GitLab trust-events brief. A change with NO notes at all is a REAL, EMPTY payload — zero
			// events, no body edit, Complete — distinct from a read that failed.
			name: "pr_trust_events_empty", method: "PRTrustEvents",
			setup: func(s *glServer) {
				s.gql = glGQLTrust("mergeRequest", []map[string]any{}, []map[string]any{}, false, false)
			},
			run: func(f *GitLabForge) (any, error) { return f.PRTrustEvents(glRepo, 7) },
		},
		{
			// GitLab trust-events brief. An overflowed comment page is INCOMPLETE (Complete=false, the
			// caller quarantines); so is an overflowed activity page when no description-change
			// note was in the newest 100 — the latest edit might be older than the page.
			name: "pr_trust_events_overflow", method: "PRTrustEvents",
			setup: func(s *glServer) {
				s.gql = glGQLTrust("mergeRequest",
					[]map[string]any{glGQLNoteNode("ada", 2001, false, "2026-09-02T10:00:00Z", "")},
					[]map[string]any{glGQLActivityNode("added ~bug label", "2026-09-04T09:00:00Z")}, false, true)
			},
			run: func(f *GitLabForge) (any, error) { return f.PRTrustEvents(glRepo, 7) },
		},
		{
			// GitLab trust-events brief. A GraphQL-level error (a 200 with `errors`) is could-not-check,
			// never an empty trust set.
			name: "pr_trust_events_graphql_errors", method: "PRTrustEvents",
			setup: func(s *glServer) {
				s.gql = map[string]any{"errors": []map[string]any{{"message": "Field 'notes' doesn't accept argument 'filter'"}}}
			},
			run: func(f *GitLabForge) (any, error) { return f.PRTrustEvents(glRepo, 7) },
		},
		{
			// GitLab trust-events brief. A project the token cannot see answers a null project: could-not-
			// check classified as NOT VISIBLE, never a blank payload.
			name: "pr_trust_events_not_visible", method: "PRTrustEvents",
			setup: func(s *glServer) { s.gql = map[string]any{"data": map[string]any{"project": nil}} },
			run:   func(f *GitLabForge) (any, error) { return f.PRTrustEvents(glRepo, 7) },
		},
		{
			// GitLab trust-events brief. A permission/tier failure on the GraphQL route is could-not-check
			// with the status classified (403 → tier/permission), like every REST read.
			name: "pr_trust_events_forbidden", method: "PRTrustEvents",
			setup: func(s *glServer) { s.forceStatus["/api/graphql"] = http.StatusForbidden },
			run:   func(f *GitLabForge) (any, error) { return f.PRTrustEvents(glRepo, 7) },
		},
		{
			// forge-neutral/12. Commit-history listing maps 1:1: GitLab's ListCommits returns
			// each commit's id + committed_date, the two fields the branch-health probe reads.
			name: "list_recent_commits", method: "ListRecentCommits",
			setup: func(s *glServer) {
				s.commits = []map[string]any{
					{"id": "aaa111", "committed_date": "2026-09-01T10:00:00Z"},
					{"id": "bbb222", "committed_date": "2026-08-31T09:00:00Z"},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListRecentCommits(glRepo, 5) },
		},
		{
			// The auto-approve lane's register history: ONE page, filtered by ref_name and path.
			name: "list_file_commits", method: "ListFileCommits",
			setup: func(s *glServer) {
				s.commits = []map[string]any{
					{"id": "ccc333", "committed_date": "2026-09-02T10:00:00Z"},
					{"id": "bbb222", "committed_date": "2026-09-01T10:00:00Z"},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListFileCommits(glRepo, "main", "docs/rulings.md", 50) },
		},
		{
			// The merge requests behind one commit, as IIDs (never the instance-wide id).
			name: "list_commit_changes", method: "ListCommitChanges",
			setup: func(s *glServer) {
				s.commitMRs = []map[string]any{
					{"id": 9021, "iid": 21, "state": "merged", "merged_at": "2026-09-01T11:00:00Z"},
					{"id": 9034, "iid": 34, "state": "opened"},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListCommitChanges(glRepo, "bbb222") },
		},
		{
			// GitLab trust-events brief. GetCommit resolves the author/committer login from the commit's
			// git address: the users search yields CANDIDATES, and only an EXACT public/primary
			// email match attributes. The author resolves off the list shape (public_email
			// present); the committer's list entry carries no email (the non-admin rendering),
			// so the detail read supplies it. A fuzzy name hit on the same search never counts.
			name: "get_commit", method: "GetCommit",
			setup: func(s *glServer) {
				s.commit = map[string]any{
					"id": "abc123", "committed_date": "2026-09-01T10:00:00Z",
					"author_name": "A Dev", "author_email": "a@example.com",
					"committer_name": "C Dev", "committer_email": "c@example.com",
				}
				s.userSearch["a@example.com"] = []map[string]any{
					{"id": 11, "username": "a-dev", "name": "A Dev", "public_email": "a@example.com"},
					{"id": 12, "username": "a-dev-fan", "name": "a@example.com fan", "public_email": "fan@example.com"},
				}
				s.userSearch["c@example.com"] = []map[string]any{{"id": 13, "username": "c-dev", "name": "C Dev"}}
				s.users["13"] = map[string]any{"id": 13, "username": "c-dev", "public_email": "c@example.com", "bot": false}
			},
			run: func(f *GitLabForge) (any, error) { return f.GetCommit(glRepo, "abc123") },
		},
		{
			// GitLab trust-events brief. An address that resolves to no account — the instance found
			// nobody for the author, and the committer's only candidate is a fuzzy hit whose
			// email differs — leaves the field EMPTY: per-field could-not-check, never a login
			// built from the address.
			name: "get_commit_unresolved_email", method: "GetCommit",
			setup: func(s *glServer) {
				s.commit = map[string]any{
					"id": "abc123", "committed_date": "2026-09-01T10:00:00Z",
					"author_email":    "service_account_group_9619193_abc@noreply.gitlab.example",
					"committer_email": "c@example.com",
				}
				s.userSearch["c@example.com"] = []map[string]any{{"id": 13, "username": "c-dev", "public_email": "other@example.com"}}
			},
			run: func(f *GitLabForge) (any, error) { return f.GetCommit(glRepo, "abc123") },
		},
		{
			// GitLab trust-events brief. A users-route failure (403) leaves the logins EMPTY — UNKNOWN
			// attribution — but does NOT fail the commit read: the committed date the stall
			// clock needs is still served (the gitlabActorType posture).
			name: "get_commit_user_lookup_forbidden", method: "GetCommit",
			setup: func(s *glServer) {
				s.commit = map[string]any{
					"id": "abc123", "committed_date": "2026-09-01T10:00:00Z",
					"author_email": "a@example.com", "committer_email": "a@example.com",
				}
				s.forceStatus["/users"] = http.StatusForbidden
			},
			run: func(f *GitLabForge) (any, error) { return f.GetCommit(glRepo, "abc123") },
		},
		{
			// forge-neutral/12. Ref comparison is could-not-check on GitLab: the compare endpoint
			// reports neither the divergence status word nor a behind_by count — a refusal with
			// zero requests, never a half-mapped benign-merge verdict.
			name: "compare_refs_gap", method: "CompareRefs",
			setup: func(s *glServer) {},
			run:   func(f *GitLabForge) (any, error) { return f.CompareRefs(glRepo, "main", "abc123") },
		},
		{
			// forge-neutral/12. Owner-wide open-change search is could-not-check on GitLab: no
			// 1:1 owner-wide analog (search is group/project-scoped).
			name: "search_open_changes_gap", method: "SearchOpenChanges",
			setup: func(s *glServer) {},
			run:   func(f *GitLabForge) (any, error) { return f.SearchOpenChanges("medici-finance") },
		},
		{
			// forge-neutral/12. Workflow-directory listing is could-not-check on GitLab:
			// GitHub-Actions-specific; GitLab CI config is a single .gitlab-ci.yml.
			name: "list_workflow_files_gap", method: "ListWorkflowFiles",
			setup: func(s *glServer) {},
			run:   func(f *GitLabForge) (any, error) { return f.ListWorkflowFiles(glRepo, "abc123") },
		},
		{
			name: "change_diff", method: "ChangeDiff",
			setup: func(s *glServer) {
				s.rawDiff = "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n-a\n+b\n"
				s.mr = glMR(map[string]any{"changes_count": "1"})
				s.diffs = []map[string]any{{"old_path": "a.go", "new_path": "a.go", "diff": "@@ -1 +1 @@\n-a\n+b\n"}}
			},
			run: func(f *GitLabForge) (any, error) { return f.ChangeDiff(glRepo, 7) },
		},
		{
			// The forge-gitlab guard-read-custody brief's op 40: every hardening-read kind is a NAMED could-not-check
			// refusal on GitLab — the GitLab-hardening-reads brief serves the GitLab half of the
			// vocabulary below and leaves the GITHUB half exactly this: refused BY NAME with ZERO
			// requests, never an empty document and never GitLab's nearest document.
			name: "hardening_read_github_kind_refused", method: "RepoHardeningRead",
			setup: func(s *glServer) {},
			run:   func(f *GitLabForge) (any, error) { return f.RepoHardeningRead(glRepo, HardeningReadRepo) },
		},
		{
			// The kind validator refuses BEFORE any request exists (and before the per-forge
			// partition check): the empty `requests` array is the assertion.
			name: "hardening_read_unknown_kind", method: "RepoHardeningRead",
			setup: func(s *glServer) {},
			run: func(f *GitLabForge) (any, error) {
				return f.RepoHardeningRead(glRepo, HardeningReadKind("not-a-real-kind"))
			},
		},
		// --- op 40 GitLab kinds (the forge-gitlab GitLab-hardening-reads brief) ---
		{
			// `project`: the project document as GitLab renders it, unparsed — the Free-tier
			// merge-gate and CI-isolation settings (B5/B6/C6) and the preflight document.
			name: "hardening_read_project", method: "RepoHardeningRead",
			setup: func(s *glServer) {
				s.project = map[string]any{
					"id": 12, "visibility": "private",
					"only_allow_merge_if_pipeline_succeeds":            true,
					"only_allow_merge_if_all_discussions_are_resolved": true,
					"ci_config_path": ".gitlab-ci.yml@example-group/ci-config",
					"ci_allow_fork_pipelines_to_run_in_parent_project": false,
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.RepoHardeningRead(glRepo, HardeningReadProject) },
		},
		{
			// `protected-branches`: the list as rendered, with the CE role-level entries
			// (`access_level: 0` = No one) — no user_id/group_id, which are Premium.
			name: "hardening_read_protected_branches", method: "RepoHardeningRead",
			setup: func(s *glServer) {
				s.protectedBranches = []map[string]any{{
					"id": 1, "name": "main", "allow_force_push": false, "code_owner_approval_required": false,
					"push_access_levels":  []map[string]any{{"access_level": 0, "access_level_description": "No one"}},
					"merge_access_levels": []map[string]any{{"access_level": 40, "access_level_description": "Maintainers"}},
				}}
			},
			run: func(f *GitLabForge) (any, error) { return f.RepoHardeningRead(glRepo, HardeningReadProtectedBranches) },
		},
		{
			// The list is WALKED: two X-Next-Page-chained pages come back as ONE array, so a rule
			// on the second page is judged like one on the first. The golden pins per_page=100 and
			// the page=2 request.
			name: "hardening_read_protected_branches_two_pages", method: "RepoHardeningRead",
			setup: func(s *glServer) { s.protectedBranchPages = 2 },
			run:   func(f *GitLabForge) (any, error) { return f.RepoHardeningRead(glRepo, HardeningReadProtectedBranches) },
		},
		{
			// An endless chain hits the page ceiling and REFUSES — never a partial array a row
			// would read a named entry's absence from.
			name: "hardening_read_protected_branches_ceiling_refuses", method: "RepoHardeningRead",
			setup: func(s *glServer) { s.protectedBranchPages = -1 },
			run:   func(f *GitLabForge) (any, error) { return f.RepoHardeningRead(glRepo, HardeningReadProtectedBranches) },
		},
		{
			name: "hardening_read_protected_tags", method: "RepoHardeningRead",
			setup: func(s *glServer) {
				s.protectedTags = []map[string]any{{
					"name": "v*", "create_access_levels": []map[string]any{{"access_level": 40, "access_level_description": "Maintainers"}},
				}}
			},
			run: func(f *GitLabForge) (any, error) { return f.RepoHardeningRead(glRepo, HardeningReadProtectedTags) },
		},
		{
			// `push-rules` on a Premium project WITH a rule: the document as rendered.
			name: "hardening_read_push_rules_premium", method: "RepoHardeningRead",
			setup: func(s *glServer) {
				s.pushRule = map[string]any{"id": 3, "project_id": 12, "reject_unsigned_commits": true,
					"prevent_secrets": true, "commit_committer_check": true}
			},
			run: func(f *GitLabForge) (any, error) { return f.RepoHardeningRead(glRepo, HardeningReadPushRules) },
		},
		{
			// A Premium project with NO push rule answers the literal `null` — handed back as
			// the document it is (an absence the guard's Gated cell classifies), not as an error
			// and not as `{}`.
			name: "hardening_read_push_rules_unconfigured_null", method: "RepoHardeningRead",
			setup: func(s *glServer) { s.pushRule = nil },
			run:   func(f *GitLabForge) (any, error) { return f.RepoHardeningRead(glRepo, HardeningReadPushRules) },
		},
		{
			// THE tier-gate golden the brief names: a 403 on the Premium push-rule route is a
			// could-not-check carrying a *ForgeAPIError (status 403, not_found=false) and naming
			// the tier — never an empty document that a checklist row could read as a value.
			name: "push_rules_premium_gated", method: "RepoHardeningRead",
			setup: func(s *glServer) { s.pushRuleStatus = http.StatusForbidden },
			run:   func(f *GitLabForge) (any, error) { return f.RepoHardeningRead(glRepo, HardeningReadPushRules) },
		},
		{
			// Community Edition has no push-rule route at all: 404 → could-not-check with
			// not_found=true (the guard's Gated cell decides whether that means "absent").
			name: "push_rules_ce_not_found", method: "RepoHardeningRead",
			setup: func(s *glServer) { s.pushRuleStatus = http.StatusNotFound },
			run:   func(f *GitLabForge) (any, error) { return f.RepoHardeningRead(glRepo, HardeningReadPushRules) },
		},
		{
			// `approvals`: the project approval configuration as rendered (200 on gitlab.com
			// Free, where the settings are advisory).
			name: "hardening_read_approvals", method: "RepoHardeningRead",
			setup: func(s *glServer) {
				s.projApproval = map[string]any{"approvals_before_merge": 0, "reset_approvals_on_push": true,
					"merge_requests_author_approval": false, "merge_requests_disable_committers_approval": true}
			},
			run: func(f *GitLabForge) (any, error) { return f.RepoHardeningRead(glRepo, HardeningReadApprovals) },
		},
		{
			// Some self-managed CE instances answer 404 on the approval-configuration route:
			// could-not-check naming the tier, never an empty configuration.
			name: "hardening_read_approvals_ce_404", method: "RepoHardeningRead",
			setup: func(s *glServer) { s.projApprovalStatus = http.StatusNotFound },
			run:   func(f *GitLabForge) (any, error) { return f.RepoHardeningRead(glRepo, HardeningReadApprovals) },
		},
		// --- the forge-gitlab merge-hold brief: the merge-hold marker thread ---
		{
			// A freshly opened marker thread comes back RESOLVABLE — the property that lets the
			// server actually block the merge button on it.
			name: "open_merge_hold", method: "OpenMergeHold",
			setup: func(s *glServer) {
				s.createDiscussion = glDiscussion("disc-1", glMergeHoldMarkerNote(false, ""))
			},
			run: func(f *GitLabForge) (any, error) { return f.OpenMergeHold(glRepo, 7) },
		},
		{
			// A thread that comes back NOT resolvable can never block the merge button — the
			// whole point of this op — so this is a could-not-check refusal, never a silent id.
			name: "open_merge_hold_not_resolvable_refused", method: "OpenMergeHold",
			setup: func(s *glServer) {
				s.createDiscussion = glDiscussion("disc-2", map[string]any{
					"id": 801, "body": mergeHoldMarkerBody, "resolvable": false, "resolved": false,
				})
			},
			run: func(f *GitLabForge) (any, error) { return f.OpenMergeHold(glRepo, 7) },
		},
		{
			// No discussion at all carries the marker's fixed first line — a real answer, never
			// an error.
			name: "read_merge_hold_absent", method: "ReadMergeHold",
			setup: func(s *glServer) {
				s.discussions = []map[string]any{glDiscussion("disc-human", map[string]any{
					"id": 700, "body": "looks good to me", "resolvable": false, "resolved": false,
				})}
			},
			run: func(f *GitLabForge) (any, error) { return f.ReadMergeHold(glRepo, 7) },
		},
		{
			name: "read_merge_hold_unresolved", method: "ReadMergeHold",
			setup: func(s *glServer) {
				s.discussions = []map[string]any{glDiscussion("disc-1", glMergeHoldMarkerNote(false, ""))}
			},
			run: func(f *GitLabForge) (any, error) { return f.ReadMergeHold(glRepo, 7) },
		},
		{
			// Resolved BY the reviewer, with a released reply naming the head — the shape
			// deskflip's reviewer-approved condition accepts.
			name: "read_merge_hold_resolved_at_head", method: "ReadMergeHold",
			setup: func(s *glServer) {
				s.discussions = []map[string]any{glDiscussion("disc-1",
					glMergeHoldMarkerNote(true, "reviewer-bot"),
					glMergeHoldReleasedReply(950, "abc123", "reviewer-bot"),
				)}
			},
			run: func(f *GitLabForge) (any, error) { return f.ReadMergeHold(glRepo, 7) },
		},
		{
			// A reply that is NOT the released marker must never be misread as one just because
			// its second line happens to start with `Head: ` — only a reply whose FIRST line is
			// the exact released marker names a head at all.
			name: "read_merge_hold_ignores_non_released_reply_head_line", method: "ReadMergeHold",
			setup: func(s *glServer) {
				s.discussions = []map[string]any{glDiscussion("disc-1",
					glMergeHoldMarkerNote(true, "reviewer-bot"),
					// Authored by the resolver itself: the guard this case pins is the
					// FIRST-LINE marker-shape check in mergeHoldReleasedHead, independent of
					// the author-identity check (read_merge_hold_ignores_released_reply_from_
					// wrong_author pins that one) — the reply here would pass the author
					// check, so an author-mismatch could never mask a marker-shape regression.
					map[string]any{"id": 951, "body": "unrelated comment\nHead: spoofed-sha",
						"author": map[string]any{"id": 42, "username": "reviewer-bot"}},
				)}
			},
			run: func(f *GitLabForge) (any, error) { return f.ReadMergeHold(glRepo, 7) },
		},
		{
			// THE ATTACK: GitLab does not lock a resolved discussion against further replies,
			// so a non-reviewer with ordinary comment rights (e.g. the change's own author, on
			// a project where the `Draft:` prefix is just a title string) can push an
			// unreviewed head B and then post a CORRECTLY-SHAPED released reply into the
			// still-resolved thread claiming `Head: B`. The marker's own resolved_by is still
			// the real reviewer, but the released-shaped reply that supplies the head is
			// authored by someone else entirely — that reply must be ignored and the hold must
			// report NO head (checkMergeHoldApproved already treats "" as a mismatch requiring
			// re-arm/refusal), never the forged one. The previous suite covered "ignores a
			// reply whose first line isn't the marker" and "resolved by hand" (via ResolvedBy
			// alone) but had no case for a correctly-shaped released reply from the WRONG
			// author.
			name: "read_merge_hold_ignores_released_reply_from_wrong_author", method: "ReadMergeHold",
			setup: func(s *glServer) {
				s.discussions = []map[string]any{glDiscussion("disc-1",
					glMergeHoldMarkerNote(true, "reviewer-bot"),
					glMergeHoldReleasedReply(951, "forged-unreviewed-sha", "attacker-dev"),
				)}
			},
			run: func(f *GitLabForge) (any, error) { return f.ReadMergeHold(glRepo, 7) },
		},
		{
			// Resolved BY HAND — a Developer can resolve any thread on GitLab, so the forge's
			// OWN resolved_by is the signal that lets a caller tell this apart from a reviewer's
			// verdict, independent of whatever reply (if any) accompanies it.
			name: "read_merge_hold_resolved_by_non_reviewer", method: "ReadMergeHold",
			setup: func(s *glServer) {
				s.discussions = []map[string]any{glDiscussion("disc-1",
					glMergeHoldMarkerNote(true, "some-developer"),
				)}
			},
			run: func(f *GitLabForge) (any, error) { return f.ReadMergeHold(glRepo, 7) },
		},
		{
			// Releasing an unresolved hold: the reply posts FIRST (the reasoning is recorded
			// before the gate is weakened), then the resolve toggle.
			name: "set_merge_hold_release", method: "SetMergeHold",
			setup: func(s *glServer) {
				s.discussions = []map[string]any{glDiscussion("disc-1", glMergeHoldMarkerNote(false, ""))}
			},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.SetMergeHold(glRepo, 7, MergeHoldUpdate{Resolved: true, Head: "abc123"})
			},
		},
		{
			// Re-arming a resolved hold: the resolve toggle goes FIRST (the gate is back up
			// immediately), then the explanatory reply.
			name: "set_merge_hold_rearm", method: "SetMergeHold",
			setup: func(s *glServer) {
				s.discussions = []map[string]any{glDiscussion("disc-1",
					glMergeHoldMarkerNote(true, "reviewer-bot"),
					glMergeHoldReleasedReply(950, "abc123", "reviewer-bot"),
				)}
			},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.SetMergeHold(glRepo, 7, MergeHoldUpdate{Resolved: false, Reason: "request-changes"})
			},
		},
		{
			// A change with no marker thread cannot be released or re-armed — a could-not-check
			// refusal naming the change, never a silent no-op.
			name: "set_merge_hold_absent_refused", method: "SetMergeHold",
			setup: func(s *glServer) { s.discussions = []map[string]any{} },
			run: func(f *GitLabForge) (any, error) {
				return nil, f.SetMergeHold(glRepo, 7, MergeHoldUpdate{Resolved: true, Head: "abc123"})
			},
		},

		// ---- forge-gitlab review-tick conformance walk: the OFFLINE half ----
		//
		// The review tick's seven verbs (board read, review dispatch, verdict, escalation
		// filing, workpad edit, Evidence landing, ready-flip) each call a handful of the
		// operations above. The success path of every one of them is already pinned; the
		// cases below pin, per verb, at least one REFUSAL the verb is built on — the negative
		// row the finish line demands offline, so that a table of successes cannot be read
		// as proof of the boundary. Each names the verb row it serves.
		{
			// deskboard actions — the sweep's first read. A forbidden project must surface
			// as a classified read failure (exit 6 with a repo-named diagnosis), NEVER as an
			// empty queue: an empty list is indistinguishable from an idle repo.
			name: "list_open_changes_forbidden", method: "ListOpenChanges",
			setup: func(s *glServer) { s.forceStatus = map[string]int{"/merge_requests": http.StatusForbidden} },
			run:   func(f *GitLabForge) (any, error) { return f.ListOpenChanges(glRepo) },
		},
		{
			// deskpost review / deskreply --workpad / deskevidence — the public-repo gate's
			// visibility read. A project payload with no visibility field is could-not-check,
			// never "private": the gate fails closed on the missing field rather than letting
			// a write through on an inference.
			name: "repo_visibility_missing_field_refuses", method: "RepoVisibility",
			setup: func(s *glServer) { s.project = map[string]any{"default_branch": "main"} },
			run:   func(f *GitLabForge) (any, error) { return f.RepoVisibility(glRepo) },
		},
		{
			// deskdispatch --kit review --pr / deskfile new — the label write. A label with no
			// name is refused before any request exists; the empty request list is the
			// assertion (the ensure step would otherwise create a nameless project label).
			name: "apply_labels_refuses_unnamed_label", method: "ApplyLabels",
			setup: func(s *glServer) {},
			run: func(f *GitLabForge) (any, error) {
				return f.ApplyLabels(glRepo, 7, LabelChange{
					Target: TargetChange,
					Add:    []LabelSpec{{Name: "   "}},
				})
			},
		},
		{
			// deskfile new — the dedupe search that runs before the issue is filed. A
			// forbidden search is a classified failure the verb refuses on ("refuse rather
			// than mint a possible duplicate"); it must not read as "no match found".
			name: "search_issues_forbidden", method: "SearchIssues",
			setup: func(s *glServer) { s.forceStatus = map[string]int{"/issues": http.StatusForbidden} },
			run: func(f *GitLabForge) (any, error) {
				return f.SearchIssues(glRepo, SearchIssuesInput{Query: "flip race relabel"})
			},
		},
		{
			// deskfile new — the write itself, under a role that cannot create issues on the
			// project. The refusal carries the route and status so the operator can tell a
			// permission gap from a missing project; no phantom issue number comes back.
			name: "file_issue_forbidden", method: "FileIssue",
			setup: func(s *glServer) { s.forceStatus = map[string]int{"/issues": http.StatusForbidden} },
			run: func(f *GitLabForge) (any, error) {
				return f.FileIssue(glRepo, IssueInput{Title: "bug", Body: "detail"})
			},
		},
		{
			// deskreply --workpad — the candidate listing that finds the comment to edit. A
			// forbidden thread read is could-not-check; the verb refuses rather than treating
			// "no candidate" as licence to create a duplicate workpad.
			name: "list_comments_forbidden", method: "ListComments",
			setup: func(s *glServer) { s.forceStatus = map[string]int{"/notes": http.StatusForbidden} },
			run:   func(f *GitLabForge) (any, error) { return f.ListComments(glRepo, 7) },
		},
		{
			// deskevidence — the up-front read of the Evidence target on the branch. An absent
			// file is a classified NOT-FOUND (IsForgeNotFound true), which is what routes the
			// verb to its create path; any other failure must not be mistaken for it.
			name: "read_file_absent_not_found", method: "ReadFile",
			setup: func(s *glServer) { s.repoFile = map[string]map[string]any{} },
			run: func(f *GitLabForge) (any, error) {
				return f.ReadFile(glRepo, ReadFileInput{File: "EVIDENCE.md", Ref: "feat/x"})
			},
		},
		{
			// deskevidence — the append-only shrink guard on the backend, the independent
			// second layer behind the verb's own row-count check. A write that would reduce an
			// append-only file's row count is refused after the idempotency read and before
			// any write call: the request list ends at the read.
			name: "write_file_shrink_refused", method: "WriteFile",
			setup: func(s *glServer) {
				s.project = map[string]any{"visibility": "private", "default_branch": "main"}
				s.repoFile = map[string]map[string]any{
					"verify-outcomes.jsonl": {
						"file_name": "verify-outcomes.jsonl", "file_path": "verify-outcomes.jsonl",
						"content": glB64("{\"row\":1}\n{\"row\":2}\n{\"row\":3}\n"), "encoding": "base64",
						"ref": "feat/x", "blob_id": "blob-1", "last_commit_id": "commit-1",
					},
				}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.WriteFile(glRepo, WriteFileInput{
					File: "verify-outcomes.jsonl", Branch: "feat/x", Content: []byte("{\"row\":1}\n"),
					Message: "Evidence: verification row", AppendOnly: true,
				})
			},
		},
		{
			// deskflip — the mutation, on a merge request whose title is nothing but the draft
			// marker. Clearing it would leave the change untitled, so the flip is refused with
			// no PUT: the request list carries only the read.
			name: "mark_ready_for_review_refuses_marker_only_title", method: "MarkReadyForReview",
			setup: func(s *glServer) { s.mr = glMR(map[string]any{"title": "Draft:"}) },
			run: func(f *GitLabForge) (any, error) {
				return nil, f.MarkReadyForReview(gitlabNodeID(glRepo, 7))
			},
		},
		{
			// deskflip — the post-write check. A merge request that still reports draft after
			// its marker was cleared is could-not-check, never a completed flip: the caller
			// must not report the change ready on the strength of the PUT alone.
			name: "mark_ready_for_review_still_draft_after_strip", method: "MarkReadyForReview",
			setup: func(s *glServer) {
				s.mr = glMR(nil)
				s.updateMR = glMR(map[string]any{"draft": true, "title": "add the thing"})
			},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.MarkReadyForReview(gitlabNodeID(glRepo, 7))
			},
		},
		{
			// deskflip — the required-checks read behind the empty-rollup branch. An empty
			// branch name would address the project's default settings for no branch at all;
			// it is refused before a request exists.
			name: "required_status_checks_refuses_empty_branch", method: "RequiredStatusChecks",
			setup: func(s *glServer) {},
			run:   func(f *GitLabForge) (any, error) { return f.RequiredStatusChecks(glRepo, "") },
		},
		{
			// forge-neutral brief 14 RunWorkflow: ONE trigger POST, the trigger token travelling in the
			// request's own `token` field and every input as a pipeline variable. The pipeline
			// comes back in the response, so there is no correlation read.
			name: "run_workflow", method: "RunWorkflow",
			setup: func(s *glServer) {
				s.triggerPipeline = map[string]any{"id": 9001, "status": "created",
					"web_url": "https://gitlab.example/medici-finance/assay/-/pipelines/9001"}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.RunWorkflow(glRepo, RunWorkflowInput{Ref: "main",
					Inputs: map[string]string{"VERSION": "v1.2.3", "DRY_RUN": "true"}})
			},
		},
		{
			// A GitHub-shaped workflow file name is refused by name with ZERO requests — never a
			// silent GitHub-shaped default on a GitLab project.
			name: "run_workflow_refuses_github_workflow", method: "RunWorkflow",
			setup: func(s *glServer) {},
			run: func(f *GitLabForge) (any, error) {
				return f.RunWorkflow(glRepo, RunWorkflowInput{Workflow: "release.yml", Ref: "main"})
			},
		},
		{
			// Manual-job shape: the pipeline's manual jobs are read and the ONE named job played.
			name: "approve_gate_manual_job", method: "ApproveGate",
			setup: func(s *glServer) {
				s.jobs = []map[string]any{
					{"id": 70, "name": "deploy-staging", "status": "manual"},
					{"id": 71, "name": "deploy-production", "status": "manual"},
				}
			},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.ApproveGate(glRepo, RunRef{ID: "9001"},
					ApproveGateInput{Gate: "deploy-production", Shape: GateShapeManualJob})
			},
		},
		{
			// Environment shape: the blocked deployments to the named environment are read, the
			// one on THIS pipeline is approved; a blocked deployment from another pipeline is not.
			name: "approve_gate_environment", method: "ApproveGate",
			setup: func(s *glServer) {
				s.deployments = []map[string]any{
					{"id": 300, "status": "blocked", "environment": map[string]any{"name": "production"},
						"deployable": map[string]any{"pipeline": map[string]any{"id": 8000}}},
					{"id": 301, "status": "blocked", "environment": map[string]any{"name": "production"},
						"deployable": map[string]any{"pipeline": map[string]any{"id": 9001}}},
				}
			},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.ApproveGate(glRepo, RunRef{ID: "9001"},
					ApproveGateInput{Gate: "production", Shape: GateShapeEnvironment})
			},
		},
		{
			// No declared shape: refused with ZERO requests rather than guessing one.
			name: "approve_gate_refuses_undeclared_shape", method: "ApproveGate",
			setup: func(s *glServer) {},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.ApproveGate(glRepo, RunRef{ID: "9001"}, ApproveGateInput{Gate: "production"})
			},
		},
		{
			// The declared manual-job shape finds no manual job of that name: refused after the
			// read, and the other shape is NOT tried (no deployments read, no play).
			name: "approve_gate_manual_job_unmatched", method: "ApproveGate",
			setup: func(s *glServer) {
				s.jobs = []map[string]any{{"id": 70, "name": "deploy-staging", "status": "manual"}}
			},
			run: func(f *GitLabForge) (any, error) {
				return nil, f.ApproveGate(glRepo, RunRef{ID: "9001"},
					ApproveGateInput{Gate: "deploy-production", Shape: GateShapeManualJob})
			},
		},
		{
			name: "run_status", method: "RunStatus",
			setup: func(s *glServer) {
				s.pipeline = map[string]any{"id": 9001, "status": "manual",
					"web_url": "https://gitlab.example/medici-finance/assay/-/pipelines/9001"}
			},
			run: func(f *GitLabForge) (any, error) { return f.RunStatus(glRepo, RunRef{ID: "9001"}) },
		},
		{
			name: "run_status_failed", method: "RunStatus",
			setup: func(s *glServer) {
				s.pipeline = map[string]any{"id": 9001, "status": "failed",
					"web_url": "https://gitlab.example/medici-finance/assay/-/pipelines/9001"}
			},
			run: func(f *GitLabForge) (any, error) { return f.RunStatus(glRepo, RunRef{ID: "9001"}) },
		},
		// --- forge-neutral brief 17: RunLog and RetryRun ---
		{
			// A MULTI-JOB pipeline: every job's trace is read, one part per job in listing order.
			// Reading only the first job's trace would pass a single-job fixture and fail this.
			name: "run_log", method: "RunLog",
			setup: func(s *glServer) {
				s.jobs = []map[string]any{
					{"id": 70, "name": "build", "status": "success"},
					{"id": 71, "name": "test", "status": "failed"},
				}
				s.traces = map[string]string{"70": "compiled\n", "71": "FAIL: TestThing\n"}
			},
			run: func(f *GitLabForge) (any, error) { return f.RunLog(glRepo, RunRef{ID: "9001"}) },
		},
		{
			// A pipeline with no jobs has no log: could-not-check, never an empty success.
			name: "run_log_no_jobs", method: "RunLog",
			setup: func(s *glServer) { s.jobs = []map[string]any{} },
			run:   func(f *GitLabForge) (any, error) { return f.RunLog(glRepo, RunRef{ID: "9001"}) },
		},
		{
			name: "run_log_trace_not_found", method: "RunLog",
			setup: func(s *glServer) {
				s.jobs = []map[string]any{{"id": 70, "name": "build", "status": "success"}}
			},
			run: func(f *GitLabForge) (any, error) { return f.RunLog(glRepo, RunRef{ID: "9001"}) },
		},
		{
			// RetryRun retries ONLY the failed jobs; the passed and manual ones are not touched.
			name: "retry_run", method: "RetryRun",
			setup: func(s *glServer) {
				s.jobs = []map[string]any{
					{"id": 70, "name": "build", "status": "success"},
					{"id": 71, "name": "test", "status": "failed"},
					{"id": 72, "name": "lint", "status": "failed"},
					{"id": 73, "name": "deploy", "status": "manual"},
				}
			},
			run: func(f *GitLabForge) (any, error) { return nil, f.RetryRun(glRepo, RunRef{ID: "9001"}) },
		},
		{
			// A retry that fails part-way names the job it failed at AND the jobs it had already
			// retried (live on the forge), and keeps the failure's class; no later job is tried.
			name: "retry_run_partial", method: "RetryRun",
			setup: func(s *glServer) {
				s.jobs = []map[string]any{
					{"id": 71, "name": "test", "status": "failed"},
					{"id": 72, "name": "lint", "status": "failed"},
					{"id": 74, "name": "e2e", "status": "failed"},
				}
				s.retryForbid = map[string]bool{"72": true}
			},
			run: func(f *GitLabForge) (any, error) { return nil, f.RetryRun(glRepo, RunRef{ID: "9001"}) },
		},
		{
			// No failed job: could-not-check naming it, and NO retry is written.
			name: "retry_run_no_failed_job", method: "RetryRun",
			setup: func(s *glServer) {
				s.jobs = []map[string]any{{"id": 70, "name": "build", "status": "success"}}
			},
			run: func(f *GitLabForge) (any, error) { return nil, f.RetryRun(glRepo, RunRef{ID: "9001"}) },
		},
		{
			// The backend layer's own refusal: no minted token, zero requests.
			name: "retry_run_refuses_unminted_token", method: "RetryRun",
			setup: func(s *glServer) {},
			run: func(f *GitLabForge) (any, error) {
				f.Token = ""
				return nil, f.RetryRun(glRepo, RunRef{ID: "9001"})
			},
		},
		// --- forge-neutral brief 33: ops 55-58 and the widened fields ---
		{
			// Op 55. The issues-only endpoint with state=all and newest-first ordering; GitLab's
			// `opened` normalises to `open`, and a closed issue carries its closed_at. Author Type is
			// not resolved by this read, so it stays EMPTY (could-not-check), never "User".
			name: "list_issues", method: "ListIssues",
			setup: func(s *glServer) {
				s.issueList = []map[string]any{
					glIssue(map[string]any{"id": 1001, "iid": 13, "title": "still open",
						"labels": []string{"area:x"}, "created_at": "2026-09-02T09:00:00Z"}),
					glIssue(map[string]any{"id": 1000, "iid": 12, "title": "done", "state": "closed",
						"labels": []string{}, "created_at": "2026-09-01T09:00:00Z",
						"closed_at": "2026-09-03T09:00:00Z"}),
				}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ListIssues(glRepo, IssueListQuery{State: IssueStateAll})
			},
		},
		{
			// Op 55 with the one label: sent as the `labels` parameter, URL-encoded.
			name: "list_issues_label", method: "ListIssues",
			setup: func(s *glServer) {
				s.issueList = []map[string]any{glIssue(map[string]any{"title": "labelled",
					"labels": []string{"gate: human"}, "created_at": "2026-09-01T09:00:00Z"})}
			},
			run: func(f *GitLabForge) (any, error) {
				return f.ListIssues(glRepo, IssueListQuery{State: IssueStateOpen, Label: "gate: human"})
			},
		},
		{
			// Op 55 refuses a label carrying a comma with ZERO requests: the provider would read it
			// as two labels, a different question.
			name: "list_issues_refuses_comma_label", method: "ListIssues",
			setup: func(s *glServer) {},
			run: func(f *GitLabForge) (any, error) {
				return f.ListIssues(glRepo, IssueListQuery{State: IssueStateOpen, Label: "a,b"})
			},
		},
		{
			// Op 56. The close and reopen transitions with their actors (Type resolved through the
			// users API, once per account) and the closing merge requests — a merged one in this
			// project and an unmerged one in another project, whose path is resolved by id.
			name: "issue_state_events", method: "IssueStateEvents",
			setup: func(s *glServer) {
				s.project = map[string]any{"id": 77, "path_with_namespace": "medici-finance/other"}
				s.users["5"] = map[string]any{"id": 5, "username": "someone", "bot": false}
				s.users["99"] = map[string]any{"id": 99, "username": "worker-bot", "bot": true}
				s.stateEvents = []map[string]any{
					{"id": 1, "state": "closed", "created_at": "2026-09-01T10:00:00Z",
						"user": map[string]any{"id": 99, "username": "worker-bot"}},
					{"id": 2, "state": "reopened", "created_at": "2026-09-02T10:00:00Z",
						"user": map[string]any{"id": 5, "username": "someone"}},
					{"id": 3, "state": "closed", "created_at": "2026-09-03T10:00:00Z",
						"user": map[string]any{"id": 99, "username": "worker-bot"}},
				}
				s.closedBy = []map[string]any{
					glMR(map[string]any{"iid": 7, "state": "merged", "project_id": 77}),
					glMR(map[string]any{"iid": 8, "state": "opened", "project_id": 77}),
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.IssueStateEvents(glRepo, 12) },
		},
		{
			// Op 56 with a closing merge request whose state is unreadable: its Merged cannot be
			// read, so the whole history is NOT Complete — never "unmerged".
			name: "issue_state_events_merged_unreadable", method: "IssueStateEvents",
			setup: func(s *glServer) {
				s.closedBy = []map[string]any{glMR(map[string]any{"iid": 7, "state": "", "project_id": 0})}
			},
			run: func(f *GitLabForge) (any, error) { return f.IssueStateEvents(glRepo, 12) },
		},
		{
			// Op 57. The merge request's commits, oldest first as the provider lists them.
			name: "list_change_commits", method: "ListChangeCommits",
			setup: func(s *glServer) {
				s.mrCommits = []map[string]any{{"id": strings.Repeat("a", 40)}, {"id": strings.Repeat("b", 40)}}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListChangeCommits(glRepo, 7) },
		},
		{
			// Op 58. The project's default branch, read off GET /projects/:id.
			name: "repo_default_branch", method: "RepoDefaultBranch",
			setup: func(s *glServer) {
				s.project = map[string]any{"id": 1, "path_with_namespace": "medici-finance/assay",
					"default_branch": "trunk"}
			},
			run: func(f *GitLabForge) (any, error) { return f.RepoDefaultBranch(glRepo) },
		},
		{
			// Op 58 with no default branch reported: could-not-check, never "main".
			name: "repo_default_branch_empty_refuses", method: "RepoDefaultBranch",
			setup: func(s *glServer) {
				s.project = map[string]any{"id": 1, "path_with_namespace": "medici-finance/assay"}
			},
			run: func(f *GitLabForge) (any, error) { return f.RepoDefaultBranch(glRepo) },
		},
		{
			// MergeCommitSHA is filled only for a MERGED merge request.
			name: "get_pull_request_merged_commit_sha", method: "GetPullRequest",
			setup: func(s *glServer) {
				s.mr = glMR(map[string]any{"state": "merged", "draft": false,
					"merge_commit_sha": "fff999", "merged_at": "2026-09-10T12:00:00Z"})
			},
			run: func(f *GitLabForge) (any, error) { return f.GetPullRequest(glRepo, 7) },
		},
		{
			// ClosedBy is filled only for a CLOSED issue, with its Type resolved.
			name: "get_issue_closed_by", method: "GetIssue",
			setup: func(s *glServer) {
				s.issue = glIssue(map[string]any{"state": "closed",
					"closed_by": map[string]any{"id": 99, "username": "worker-bot"}})
				s.mrMissing = true
				s.users["5"] = map[string]any{"id": 5, "username": "someone", "bot": false}
				s.users["99"] = map[string]any{"id": 99, "username": "worker-bot", "bot": true}
			},
			run: func(f *GitLabForge) (any, error) { return f.GetIssue(glRepo, 12) },
		},
		{
			// ChangeRef's new fields: the author (Type resolved), the base ref, and the
			// cross-repository reading — a fork (project ids differ) carries no head repo; the same
			// project carries its own slug. A merged one names its merge commit, else its squash commit.
			name: "list_changes_cross_repo", method: "ListChanges",
			setup: func(s *glServer) {
				s.users["99"] = map[string]any{"id": 99, "username": "worker-bot", "bot": true}
				s.mrList = []map[string]any{
					glMR(map[string]any{"iid": 7, "source_project_id": 1, "target_project_id": 1}),
					glMR(map[string]any{"iid": 8, "source_project_id": 2, "target_project_id": 1,
						"source_branch": "feat/fork"}),
					glMR(map[string]any{"iid": 9, "source_project_id": 1, "target_project_id": 1,
						"state": "merged", "squash_commit_sha": "squash9", "merge_commit_sha": "merge9"}),
					glMR(map[string]any{"iid": 10, "source_project_id": 1, "target_project_id": 1,
						"state": "merged", "squash_commit_sha": "squash10"}),
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListChanges(glRepo, OpenAndMerged()) },
		},
		{
			// A diff GitLab did not render (too large, or collapsed) states PatchAbsent rather than
			// reading as an empty patch.
			name: "list_changed_files_patch_absent", method: "ListChangedFiles",
			setup: func(s *glServer) {
				s.diffs = []map[string]any{
					{"old_path": "a.go", "new_path": "a.go", "diff": "@@ -1 +1 @@\n-a\n+b\n"},
					{"old_path": "big.bin", "new_path": "big.bin", "too_large": true, "diff": ""},
					{"old_path": "gen.go", "new_path": "gen.go", "collapsed": true, "diff": ""},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListChangedFiles(glRepo, 7) },
		},
		{
			// A note's updated_at is carried as Comment.UpdatedAt.
			name: "list_comments_typed_issue_updated_at", method: "ListCommentsTyped",
			setup: func(s *glServer) {
				s.issueNotes = []map[string]any{
					{"id": 950, "body": "edited note", "system": false,
						"created_at": "2026-08-30T12:00:00Z", "updated_at": "2026-08-31T12:00:00Z",
						"author": map[string]any{"id": 42, "username": "worker-bot"}},
				}
			},
			run: func(f *GitLabForge) (any, error) { return f.ListCommentsTyped(glRepo, 12, TargetIssue) },
		},
	}
}

// The read_file* cases are the #6163 fail-first cases (GitLab file reads typed by the adapter).
// regression: #6163
func TestForgeGitlabGolden(t *testing.T) {
	for _, tc := range glCases() {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			s := newGLServer(t)
			tc.setup(s)
			res, err := tc.run(s.forge())

			c := capture{Requests: normalizeRequests(s.requests)}
			if err != nil {
				c.Err = err.Error()
				nf := IsForgeNotFound(err)
				c.NotFound = &nf
			}
			if res != nil {
				b, mErr := json.MarshalIndent(res, "", "  ")
				if mErr != nil {
					t.Fatalf("marshal result: %v", mErr)
				}
				c.Result = json.RawMessage(b)
			}

			got, mErr := json.MarshalIndent(c, "", "  ")
			if mErr != nil {
				t.Fatalf("marshal capture: %v", mErr)
			}
			got = append(got, '\n')

			goldenPath := filepath.Join("testdata", "forge_gitlab_golden", tc.name+".golden.json")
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

// inventoryMethodRow matches a method row of a stream inventory's frozen method-set table:
// "| 7 | `RepoVisibility(repo)` | … |". The method NAME is the identifier before the paren.
var inventoryMethodRow = regexp.MustCompile("^\\|\\s*[0-9]+\\s*\\|\\s*`([A-Za-z]+)\\(")

// forgeInterfaceMethods returns the method set of the frozen Forge interface, sorted. This
// is the PRIMARY coverage oracle: it is derived from the seam itself, so it cannot drift
// from what a backend must implement, and it is available in every checkout.
func forgeInterfaceMethods() []string {
	rt := reflect.TypeOf((*Forge)(nil)).Elem()
	out := make([]string, 0, rt.NumMethod())
	for i := 0; i < rt.NumMethod(); i++ {
		out = append(out, rt.Method(i).Name)
	}
	sort.Strings(out)
	return out
}

// committedInventoryMethods reads the stream inventories COMMITTED to this repository and
// returns the union of the forge operations their method-set tables name, plus the files
// they were read from.
//
// It DISCOVERS the inventory by walking the stream registers for `inventory.md` files whose
// table names real Forge methods, rather than by carrying a stream path of its own. That is
// not indirection for its own sake: a shipping file under tools/desk may not name a
// `docs/streams/<stream>` path (TestCorpusHasNoWithheldStreamPaths — the whole register tree
// is do-not-copy, so a baked-in path publishes a map to withheld material), and the register
// tree is absent entirely from a published adopter checkout. Discovery satisfies both
// without exempting this file from that guard or widening its allowlist.
//
// Rows that do not name a real Forge method are ignored, so an unrelated stream that happens
// to keep a similarly-shaped table cannot inject a phantom operation.
func committedInventoryMethods(root string) (methods map[string]bool, sources []string, err error) {
	real := map[string]bool{}
	for _, m := range forgeInterfaceMethods() {
		real[m] = true
	}
	methods = map[string]bool{}
	base := filepath.Join(root, "docs", "streams")
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(base, e.Name(), "inventory.md")
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			continue
		}
		found := false
		for _, line := range strings.Split(string(raw), "\n") {
			m := inventoryMethodRow.FindStringSubmatch(line)
			if m == nil || !real[m[1]] {
				continue
			}
			methods[m[1]] = true
			found = true
		}
		if found {
			sources = append(sources, p)
		}
	}
	sort.Strings(sources)
	return methods, sources, nil
}

// TestForgeGitlabCoverage fails naming any inventoried forge operation that has no gitlab
// contract test.
//
// Coverage is DEREFERENCED, never asserted. A list of operations restated inside this test
// would report full coverage of whatever it happened to list — and would keep reporting it
// after the seam grew a method, which is a check that answers the wrong question in green.
// So the set comes from two independent places, and both must be satisfied:
//
//  1. the frozen Forge interface itself, read by reflection — always present, and the
//     definition of what a backend must implement; and
//  2. the COMMITTED stream inventory, when this checkout carries the stream registers —
//     the table the stream publishes, which is what the brief's Verify row dereferences.
//
// The second is skipped, loudly, in a checkout that does not carry the registers (a
// published adopter subset). It is a supplement, not the floor: dropping it cannot make the
// check pass on an uncovered operation, because the interface oracle still runs.
func TestForgeGitlabCoverage(t *testing.T) {
	const repoRoot = "../../../.."

	covered := map[string][]string{}
	for _, c := range glCases() {
		if c.method == "" {
			t.Fatalf("golden case %q declares no Forge method, so it cannot count towards coverage", c.name)
		}
		covered[c.method] = append(covered[c.method], c.name)
	}

	iface := forgeInterfaceMethods()
	if len(iface) == 0 {
		t.Fatal("reflected 0 methods off the Forge interface — the oracle is broken, which is " +
			"could-not-check, not full coverage")
	}
	real := map[string]bool{}
	for _, m := range iface {
		real[m] = true
	}

	var missing []string
	for _, m := range iface {
		if len(covered[m]) == 0 {
			missing = append(missing, m)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf("%d forge operation(s) have no gitlab contract test: %s\n"+
			"(every method of the frozen Forge interface needs at least one case in glCases())",
			len(missing), strings.Join(missing, ", "))
	}

	// A case naming a method the interface does not carry is a typo — which means the method
	// it MEANT to cover is silently uncovered.
	var stray []string
	for m := range covered {
		if !real[m] {
			stray = append(stray, m)
		}
	}
	if len(stray) > 0 {
		sort.Strings(stray)
		t.Fatalf("gitlab contract case(s) name method(s) that are not on the Forge interface: %s",
			strings.Join(stray, ", "))
	}
	t.Logf("gitlab contract corpus covers all %d operations of the frozen Forge interface: %s",
		len(iface), strings.Join(iface, ", "))

	// Layer 2 — the committed inventory, when this checkout has the stream registers.
	inv, sources, err := committedInventoryMethods(repoRoot)
	if err != nil {
		if os.IsNotExist(err) {
			t.Logf("could-not-check (supplementary layer only): this checkout carries no stream " +
				"registers, so the committed inventory could not be reconciled; the interface oracle above " +
				"still measured full coverage")
			return
		}
		t.Fatalf("the stream registers are present but unreadable: %v — that is could-not-check, not a pass", err)
	}
	if len(inv) == 0 {
		t.Logf("could-not-check (supplementary layer only): no committed inventory table naming Forge " +
			"operations was found in the stream registers")
		return
	}
	var invMissing []string
	for m := range inv {
		if len(covered[m]) == 0 {
			invMissing = append(invMissing, m)
		}
	}
	if len(invMissing) > 0 {
		sort.Strings(invMissing)
		t.Fatalf("%d operation(s) named by the committed inventory (%s) have no gitlab contract test: %s",
			len(invMissing), strings.Join(sources, ", "), strings.Join(invMissing, ", "))
	}
	// The inventory must also be COMPLETE: an interface method it never tabulates is a stale
	// inventory, and a stale inventory is exactly what makes a dereference meaningless.
	var untabulated []string
	for _, m := range iface {
		if !inv[m] {
			untabulated = append(untabulated, m)
		}
	}
	if len(untabulated) > 0 {
		sort.Strings(untabulated)
		t.Fatalf("the committed inventory (%s) tabulates no row for %d Forge operation(s): %s — "+
			"a coverage dereference against an inventory that is missing rows measures nothing",
			strings.Join(sources, ", "), len(untabulated), strings.Join(untabulated, ", "))
	}
	t.Logf("committed inventory (%s) reconciles: %d operations, all covered",
		strings.Join(sources, ", "), len(inv))
}

// TestForgeGitlabTierErrors proves the three error tiers the brief names come back as
// could-not-check — a non-nil error carrying the literal token, a nil result, and exit code
// 6 — never as a clean empty result.
//
// The tier that motivates the test is 403: approval rules and external status checks are
// Premium/Ultimate features (spec §3), so a Free/Premium instance answers 403 for surfaces a
// desk tool expects to exist. A backend that mapped that to "no approvals" would report an
// unapproved MR as read-and-clean, and a flip gate reading it would refuse for the wrong
// reason today and pass for the wrong reason after any change to how it counts approvals.
func TestForgeGitlabTierErrors(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		wantNotFnd bool
	}{
		{"forbidden_403_permission_or_tier", http.StatusForbidden, false},
		{"unauthorized_401_credential", http.StatusUnauthorized, false},
		{"not_found_404_visibility", http.StatusNotFound, true},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			s := newGLServer(t)
			s.forceStatus["/merge_requests/7"] = tc.status
			f := s.forge()

			pr, err := f.GetPullRequest(glRepo, 7)
			if err == nil {
				t.Fatalf("HTTP %d must surface an error (could-not-check), not a clean result", tc.status)
			}
			if pr != nil {
				t.Fatalf("HTTP %d must yield a nil result distinct from an empty PullRequest, got %+v", tc.status, pr)
			}
			if !strings.Contains(err.Error(), "could-not-check") {
				t.Fatalf("HTTP %d refusal must say could-not-check, got %q", tc.status, err.Error())
			}
			var fae *ForgeAPIError
			if !errors.As(err, &fae) {
				t.Fatalf("HTTP %d should carry a *ForgeAPIError, got %T (%v)", tc.status, err, err)
			}
			if fae.Status != tc.status {
				t.Fatalf("ForgeAPIError.Status = %d, want %d", fae.Status, tc.status)
			}
			if code := ExitCodeOf(err); code != ExitUnverifiable {
				t.Fatalf("HTTP %d should map to ExitUnverifiable (%d), got %d", tc.status, ExitUnverifiable, code)
			}
			if got := IsForgeNotFound(err); got != tc.wantNotFnd {
				t.Fatalf("IsForgeNotFound = %v, want %v (only 404 licenses a not-found re-resolution)", got, tc.wantNotFnd)
			}
			t.Logf("HTTP %d → could-not-check: %v", tc.status, err)
		})
	}

	// A tier failure on a LIST operation is the one most easily mistaken for an empty
	// result, because the happy-path shape of "no approvals yet" is also empty.
	//
	// forceStatus keys on a path SUFFIX and "/approvals" is a suffix of BOTH the project
	// approval-configuration route and the per-MR route, so this incidentally forces 403 on
	// BOTH — the credential-rejection shape (gitlab_com_403_plus_bad_credential_still_refuses
	// below exercises the same shape with the two routes targeted explicitly and separately).
	t.Run("tier_failure_is_not_an_empty_list", func(t *testing.T) {
		s := newGLServer(t)
		s.mr = glMR(nil)
		s.versions = []map[string]any{{"id": 3, "head_commit_sha": "abc123", "created_at": "2026-08-30T10:00:00Z"}}
		s.forceStatus["/approvals"] = http.StatusForbidden

		rs, err := s.forge().ReviewsAtHead(glRepo, 7)
		if err == nil {
			t.Fatalf("a 403 on the Premium-gated approval surface must be could-not-check, not %d reviews", len(rs))
		}
		if rs != nil {
			t.Fatalf("a could-not-check must yield a nil list, got %d entries", len(rs))
		}
		if !strings.Contains(err.Error(), "could-not-check") {
			t.Fatalf("tier refusal must say could-not-check, got %q", err.Error())
		}
		t.Logf("Premium-gated approval read 403 → could-not-check: %v", err)
	})

	// gitlab.com Free tier answers the SAME Premium-gated project-approvals route with 403,
	// not 404 (measured directly against the live API — issue: gitlab-approvals-403). A 403
	// there must degrade exactly like the CE 404 case below, PROVIDED the per-MR approvals
	// read that follows still succeeds — never fail the whole review read closed the way an
	// unqualified 403 does. Distinguishing "403 + per-MR 200" (real Free-tier gap) from
	// "403 + per-MR 403" (bad credential, tested below) is the whole fix.
	t.Run("gitlab_com_403_on_project_approvals_degrades_not_refuses", func(t *testing.T) {
		s := newGLServer(t)
		s.mr = glMR(nil)
		s.versions = []map[string]any{{"id": 3, "head_commit_sha": "abc123", "created_at": "2026-08-30T10:00:00Z"}}
		s.projApprovalStatus = http.StatusForbidden // gitlab.com Free: same Premium gate, 403 not 404
		s.approvals = map[string]any{"approved_by": []map[string]any{
			{"user": map[string]any{"id": 42, "username": "reviewer-bot"}},
		}}
		s.notes = []map[string]any{}

		rs, err := s.forge().ReviewsAtHead(glRepo, 7)
		if err != nil {
			t.Fatalf("a 403 on the gitlab.com-Free project approval route must degrade when the per-MR read succeeds, not refuse: %v", err)
		}
		if len(rs) != 1 {
			t.Fatalf("the MR approval must still be read and reported after the project-route 403, got %d reviews", len(rs))
		}
		if rs[0].State != "APPROVED" || rs[0].Author.ID != 42 {
			t.Fatalf("expected the reviewer-bot approval, got %+v", rs[0])
		}
		if rs[0].CommitID != "" {
			t.Fatalf("a degraded (unpinned) approval must not be stamped with a head it cannot claim, got CommitID %q", rs[0].CommitID)
		}
		t.Logf("gitlab.com project-approval 403 (per-MR read OK) → degraded: 1 unpinned review")
	})

	// The inverse of the case above: the SAME project-route 403 this time paired with a 403
	// on the per-MR approvals route too — the shape a genuinely bad credential produces. This
	// must NOT silently land on the degraded-but-continuing path; the whole read stays
	// could-not-check. The two routes are targeted separately (rather than relying on
	// forceStatus's "/approvals" suffix collision, as tier_failure_is_not_an_empty_list does)
	// so the intent — both routes independently denied — is unambiguous.
	t.Run("gitlab_com_403_plus_bad_credential_still_refuses", func(t *testing.T) {
		s := newGLServer(t)
		s.mr = glMR(nil)
		s.versions = []map[string]any{{"id": 3, "head_commit_sha": "abc123", "created_at": "2026-08-30T10:00:00Z"}}
		s.projApprovalStatus = http.StatusForbidden
		s.forceStatus["/merge_requests/7/approvals"] = http.StatusForbidden

		rs, err := s.forge().ReviewsAtHead(glRepo, 7)
		if err == nil {
			t.Fatalf("a 403 on BOTH the project AND per-MR approval routes must be could-not-check, not %d reviews", len(rs))
		}
		if rs != nil {
			t.Fatalf("a could-not-check must yield a nil list, got %d entries", len(rs))
		}
		if !strings.Contains(err.Error(), "could-not-check") {
			t.Fatalf("credential-rejection refusal must say could-not-check, got %q", err.Error())
		}
		t.Logf("project 403 + per-MR 403 (bad credential) → could-not-check: %v", err)
	})

	// issue #697. The 404 on the PROJECT approval-configuration route is NOT a tier gate: it
	// is the documented CE/Free gap (the EE surface is absent). It must DEGRADE — the review
	// read continues, the MR approvals + notes are still returned, and the approval is
	// reported WITHOUT a head pin (empty CommitID) — never fail the whole read closed the way
	// a 403 does. Distinguishing 404 from 403 here is the whole fix: a CE review desk that
	// fail-closes on this 404 stays blind and never dispatches (deskboard actions exit 6).
	t.Run("ce_404_on_project_approvals_degrades_not_refuses", func(t *testing.T) {
		s := newGLServer(t)
		s.mr = glMR(nil)
		s.versions = []map[string]any{{"id": 3, "head_commit_sha": "abc123", "created_at": "2026-08-30T10:00:00Z"}}
		s.projApprovalStatus = http.StatusNotFound // CE/Free: project approval config absent
		s.approvals = map[string]any{"approved_by": []map[string]any{
			{"user": map[string]any{"id": 42, "username": "reviewer-bot"}},
		}}
		s.notes = []map[string]any{}

		rs, err := s.forge().ReviewsAtHead(glRepo, 7)
		if err != nil {
			t.Fatalf("a 404 on the CE-absent project approval route must degrade, not refuse: %v", err)
		}
		if len(rs) != 1 {
			t.Fatalf("the MR approval must still be read and reported after the project-route 404, got %d reviews", len(rs))
		}
		if rs[0].State != "APPROVED" || rs[0].Author.ID != 42 {
			t.Fatalf("expected the reviewer-bot approval, got %+v", rs[0])
		}
		// The head is NOT pinned from the approval flag on CE — that pin comes from the note
		// SHA (brief-02). An empty CommitID is exactly the "unpinned/advisory" degradation.
		if rs[0].CommitID != "" {
			t.Fatalf("a CE approval must not be stamped with a head it cannot claim, got CommitID %q", rs[0].CommitID)
		}
		// The MR approvals route was actually reached — the whole point of not aborting.
		var reachedMRApprovals bool
		for _, req := range s.requests {
			if strings.HasSuffix(req.Path, "/merge_requests/7/approvals") {
				reachedMRApprovals = true
			}
		}
		if !reachedMRApprovals {
			t.Fatal("the MR approvals read must run after the project-route 404 — it was never reached")
		}
		t.Logf("CE project-approval 404 → degraded: 1 unpinned review, MR approvals + notes still read")
	})
}

// TestGitlabListRecentCommits_EmptyRepoTranslation proves the GitLab backend translates its own
// empty signal — a 404 on the commits list of an empty project — into the backend-neutral
// ErrForgeEmptyRepo sentinel, the same KNOWN no-commits state the GitHub backend produces from
// its 409. The translation lives in each backend so the shared IsForgeEmptyRepo predicate tests
// one sentinel rather than a raw status that means different things on each forge.
func TestGitlabListRecentCommits_EmptyRepoTranslation(t *testing.T) {
	s := newGLServer(t)
	s.forceStatus["/repository/commits"] = http.StatusNotFound
	_, err := s.forge().ListRecentCommits(glRepo, 5)
	if !IsForgeEmptyRepo(err) {
		t.Fatalf("GitLab 404 on the commits list must translate to the empty-repo sentinel; got %v", err)
	}
}

// TestForgeGitlabAuth proves the injected token is the authenticating identity — over
// GitLab's PRIVATE-TOKEN header, not a bearer — and that an unset token is REFUSED rather
// than sent as an empty header, which would silently downgrade the caller to whatever the
// instance exposes anonymously.
func TestForgeGitlabAuth(t *testing.T) {
	t.Run("authenticates_from_injected_token", func(t *testing.T) {
		var gotPrivate, gotAuthz string
		hits := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits++
			gotPrivate = r.Header.Get("PRIVATE-TOKEN")
			gotAuthz = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"visibility":"public"}`))
		}))
		t.Cleanup(srv.Close)

		f := &GitLabForge{Token: glTestToken, BaseURL: srv.URL, Client: srv.Client()}
		if _, err := f.RepoVisibility(glRepo); err != nil {
			t.Fatalf("RepoVisibility with a valid token: unexpected error %v", err)
		}
		if hits != 1 {
			t.Fatalf("expected exactly one request, got %d", hits)
		}
		if gotPrivate != glTestToken {
			t.Fatalf("backend did not authenticate from the injected token\n got PRIVATE-TOKEN: %q\nwant: %q",
				gotPrivate, glTestToken)
		}
		if gotAuthz != "" {
			t.Fatalf("a PAT must travel in PRIVATE-TOKEN, not Authorization; got Authorization: %q", gotAuthz)
		}
	})

	t.Run("refuses_unset_token_no_anonymous_fallback", func(t *testing.T) {
		hits := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			hits++
			_, _ = w.Write([]byte(`{"visibility":"public"}`))
		}))
		t.Cleanup(srv.Close)

		f := &GitLabForge{Token: "", BaseURL: srv.URL, Client: srv.Client()}
		_, err := f.RepoVisibility(glRepo)
		if err == nil {
			t.Fatalf("an unset token must refuse, not fall back to an anonymous identity")
		}
		if code := ExitCodeOf(err); code != ExitUnverifiable {
			t.Fatalf("unset-token refusal should be ExitUnverifiable (%d), got %d (%v)", ExitUnverifiable, code, err)
		}
		if hits != 0 {
			t.Fatalf("an unset token must never reach the network, but the server saw %d request(s)", hits)
		}
	})
}

// TestGitlabMergeableStateDraftStatus pins that `draft_status` stays in the UNKNOWN bucket
// with every other named policy hold (#1091 / the forge-gitlab merge-hold brief, assay#1096;
// Verify row 7). An interim fix (#1099) briefly carved it out to MERGEABLE here; this test
// pins the REVERT — see gitlabMergeableState's doc comment for why the leniency moved to
// deskflip's `mergeable` condition instead, which reads PullRequest.GitLabMergeStatus rather
// than this shared mapping. A mutation that reopened the carve-out reddens this test.
func TestGitlabMergeableStateDraftStatus(t *testing.T) {
	cases := map[string]string{
		"mergeable":                Mergeable,
		"draft_status":             MergeableUnknown, // NOT a carve-out — see above
		"DRAFT_STATUS":             MergeableUnknown, // case-insensitive, like every other status
		"broken_status":            MergeableConflicting,
		"conflict":                 MergeableConflicting,
		"checking":                 MergeableUnknown,
		"unchecked":                MergeableUnknown,
		"not_approved":             MergeableUnknown,
		"blocked_status":           MergeableUnknown,
		"discussions_not_resolved": MergeableUnknown,
		"ci_still_running":         MergeableUnknown,
		"ci_must_pass":             MergeableUnknown,
		"":                         MergeableUnknown,
		"some_future_status_this_tree_has_never_seen": MergeableUnknown,
	}
	for detailed, want := range cases {
		if got := gitlabMergeableState(detailed); got != want {
			t.Errorf("gitlabMergeableState(%q) = %q, want %q", detailed, got, want)
		}
	}
}

// TestForgeGitlabPushTransportHint pins the two properties of the transport hint that are
// security-relevant rather than cosmetic: it names the instance's OWN host (a self-managed EE
// deployment does not push to gitlab.com), and it never suggests a token-in-URL.
func TestForgeGitlabPushTransportHint(t *testing.T) {
	f := &GitLabForge{Token: glTestToken, BaseURL: "https://gitlab.internal.example"}
	h := f.PushTransportHint(glRepo)
	if h.RemoteHost != "gitlab.internal.example" {
		t.Fatalf("RemoteHost = %q, want the configured instance host", h.RemoteHost)
	}
	if h.TokenUsername != "oauth2" {
		t.Fatalf("TokenUsername = %q, want oauth2 (GitLab's token-over-https username)", h.TokenUsername)
	}
	if !strings.Contains(h.CredentialHelperHint, "credential.helper") ||
		!strings.Contains(h.CredentialHelperHint, "never embed it in the remote URL") {
		t.Fatalf("the hint must direct callers to a credential.helper and away from a token-in-URL, got %q",
			h.CredentialHelperHint)
	}

	def := (&GitLabForge{Token: glTestToken}).PushTransportHint(glRepo)
	if def.RemoteHost != "gitlab.com" {
		t.Fatalf("default RemoteHost = %q, want gitlab.com", def.RemoteHost)
	}
}

// TestForgeGitlabChangedFileCount pins the truncation rule directly, because the golden that
// exercises it can only show the mapped OUTPUT: this states the property.
//
// GitLab's changes_count is a string that may be a truncated lower bound. The count exists so
// a caller can reconcile it against the file walk and refuse a short read; a truncated count
// reported as-is would let a walk that truncated at the same number reconcile clean.
func TestForgeGitlabChangedFileCount(t *testing.T) {
	cases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"3", 3, true},
		{"0", 0, true},
		{"1000+", 1001, true},
		{" 42 ", 42, true},
		{"", 0, false},
		{"many", 0, false},
		{"+", 0, false},
	}
	for _, tc := range cases {
		got, ok := gitlabChangedFileCount(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("gitlabChangedFileCount(%q) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
	// The property, stated: a truncated count can never be satisfied by a walk that stopped
	// at the same truncation point.
	n, _ := gitlabChangedFileCount("1000+")
	if n <= 1000 {
		t.Fatalf("a truncated changes_count of %q reported as %d would let a 1000-entry walk reconcile clean",
			"1000+", n)
	}
}

// TestForgeGitlabListOpenIssuesPaginates pins that the open-issue walk follows GitLab's
// X-Next-Page continuation to EXHAUSTION rather than returning the first page.
//
// This is the property the issue lane's correctness rests on, and the golden cannot show it:
// the golden serves one page, so a backend that read only page 1 would pin an identical
// golden. issueboard reads an open issue's ABSENCE from this list as "closed" and emits a
// RETIRE row for its placeholder, so a first-page-only read would not merely under-report —
// it would retire placeholders for issues that are still open.
func TestForgeGitlabListOpenIssuesPaginates(t *testing.T) {
	s := newGLServer(t)
	s.issueTotal = 250 // three pages, chained by X-Next-Page

	got, err := s.forge().ListOpenIssues(glRepo)
	if err != nil {
		t.Fatalf("ListOpenIssues: %v", err)
	}
	if len(got) != 250 {
		t.Fatalf("ListOpenIssues walked %d issues, want 250 — the walk must follow X-Next-Page to "+
			"exhaustion, not stop at the first page", len(got))
	}
	for i := range got {
		if got[i].Number != i+1 {
			t.Errorf("issue[%d].Number = %d, want %d (IID, in page order)", i, got[i].Number, i+1)
		}
	}
	// The state filter is what makes this an OPEN-issue read; without it GitLab serves closed
	// issues too and every closed issue would read as open.
	var sawOpened bool
	for _, rq := range s.requests {
		if strings.Contains(rq.Query, "state=opened") {
			sawOpened = true
		}
	}
	if !sawOpened {
		t.Errorf("no request carried state=opened; the read would admit closed issues: %+v", s.requests)
	}
}

// TestForgeGitlabListOpenIssuesCeilingRefuses pins that reaching the page ceiling is a
// could-not-check REFUSAL, never a truncated set handed back as if complete.
//
// IssueSummary carries no truncation field (unlike OpenChanges.TruncatedAtCap), so a partial
// return is indistinguishable from a complete one at the call site — and its consumer reads
// absence as "closed". Returning what was walked so far is therefore the fail-OPEN this
// refusal exists to prevent.
func TestForgeGitlabListOpenIssuesCeilingRefuses(t *testing.T) {
	s := newGLServer(t)
	s.issuePages = -1 // never stops advertising a next page

	got, err := s.forge().ListOpenIssues(glRepo)
	if err == nil {
		t.Fatalf("a never-ending pagination returned %d issues and no error — a partial open-issue "+
			"set read as complete makes the issue lane retire still-open issues", len(got))
	}
	if got != nil {
		t.Errorf("a refusal must carry NO rows, got %d", len(got))
	}
	if !IsUnverifiable(err) {
		t.Errorf("ceiling overflow must be could-not-check (Unverifiable), got %T: %v", err, err)
	}
	if !strings.Contains(err.Error(), "could-not-check") {
		t.Errorf("refusal text must name itself could-not-check, got %q", err.Error())
	}
	// The walk is BOUNDED: it stops at the ceiling instead of spinning forever. Its pages overlap, so
	// they are a few more than the ceiling.
	if n := len(s.requests); n < gitlabMaxIssuePage || n > gitlabMaxIssuePage*5/4 {
		t.Errorf("walk issued %d requests, want about the %d-page ceiling", n, gitlabMaxIssuePage)
	}
}

// TestForgeGitlabNodeID pins the opaque-id round trip and, more importantly, the refusal:
// MarkReadyForReview receives only this id, so an id from another forge must stop the
// operation rather than be half-parsed into a request at some other project.
func TestForgeGitlabNodeID(t *testing.T) {
	id := gitlabNodeID(glRepo, 7)
	repo, iid, err := parseGitLabNodeID(id)
	if err != nil {
		t.Fatalf("round trip of %q failed: %v", id, err)
	}
	if repo != glRepo || iid != 7 {
		t.Fatalf("round trip gave %+v !%d, want %+v !7", repo, iid, glRepo)
	}
	// The unprefixed form is the one that matters most: it is otherwise well-shaped, so only
	// the scheme check stands between it and a request issued at a project this backend was
	// never told to act on.
	for _, bad := range []string{"", "PR_kwDOabc", "medici-finance/assay!7",
		"gitlab:medici-finance/assay", "gitlab:assay!7",
		"gitlab:medici-finance/assay!0", "gitlab:medici-finance/assay!x", "gitlab:/assay!7"} {
		if _, _, err := parseGitLabNodeID(bad); err == nil {
			t.Errorf("parseGitLabNodeID(%q) accepted an id it did not mint", bad)
		}
	}
}

// TestAutoLaneSignOffThread_GitLabTypedNotesCapIsCouldNotCheck — a typed notes read
// (ListCommentsTyped, either kind) on a thread that still advertises a next page at
// gitlabMaxNotePage is could-not-check, never the first 2500 notes handed back as the whole
// thread: the notes are oldest-first, so the unread ones are the NEWEST, and a consumer that
// needs the newest end (deskautolane's supersede step) would fail open on a truncated list.
// A thread that ends within the cap is still read whole. Fail-first: at 2178d6b the capped
// read returned 25 notes and no error.
func TestAutoLaneSignOffThread_GitLabTypedNotesCapIsCouldNotCheck(t *testing.T) {
	serve := func(pages int) (*GitLabForge, *int) {
		hits := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits++
			page := 1
			if p := r.URL.Query().Get("page"); p != "" {
				_, _ = fmt.Sscanf(p, "%d", &page)
			}
			if pages < 0 || page < pages {
				w.Header().Set("X-Next-Page", fmt.Sprintf("%d", page+1))
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(glNotes(page, 1))
		}))
		t.Cleanup(srv.Close)
		return &GitLabForge{Token: glTestToken, BaseURL: srv.URL, Client: srv.Client()}, &hits
	}
	for _, kind := range []TargetKind{TargetIssue, TargetChange} {
		f, hits := serve(-1)
		cs, err := f.ListCommentsTyped(glRepo, 7, kind)
		if err == nil || ExitCodeOf(err) != ExitUnverifiable {
			t.Fatalf("%s: an endless notes chain read %d notes, err %v — want could-not-check at the cap", kind, len(cs), err)
		}
		if *hits != gitlabMaxNotePage {
			t.Fatalf("%s: %d requests, want the cap of %d", kind, *hits, gitlabMaxNotePage)
		}
	}
	f, _ := serve(-1)
	if cs, err := f.ListComments(glRepo, 7); err == nil || ExitCodeOf(err) != ExitUnverifiable {
		t.Fatalf("ListComments: an endless notes chain read %d notes, err %v — want could-not-check at the cap", len(cs), err)
	}
	f, _ = serve(3)
	cs, err := f.ListCommentsTyped(glRepo, 7, TargetIssue)
	if err != nil || len(cs) != 3 {
		t.Fatalf("a 3-page thread read %d notes, err %v — want all 3", len(cs), err)
	}
}

// Real git blob ids (git hash-object) of the ReadFile fixtures' contents (#6163).
const (
	glBlobRowOne = "04e65df65794ea688c6af5eed3abb4fe7fb72dde" // "row one\n"
	glBlobScript = "4163036efa65bd4a469e752267498f01ea36a55c" // "#!/bin/sh\necho hi\n"
	glBlobLink   = "54e64a655ef34865f65a57262c5f20802c8832b8" // "../shared/EVIDENCE.md"
)

// glFile is a Repository Files API GET payload as GitLab serves it: no type, no mode.
func glFile(path, content, blobID string, executable bool) map[string]any {
	return map[string]any{
		"file_name": path[strings.LastIndex(path, "/")+1:], "file_path": path,
		"size": len(content), "encoding": "base64", "content": glB64(content),
		"ref": "feat/x", "blob_id": blobID, "commit_id": "commit-0",
		"last_commit_id": "commit-1", "execute_filemode": executable,
	}
}

// glTreeNode is one Repository Tree API entry.
func glTreeNode(path, typ, mode, id string) map[string]any {
	return map[string]any{"id": id, "name": path[strings.LastIndex(path, "/")+1:], "type": typ, "path": path, "mode": mode}
}
