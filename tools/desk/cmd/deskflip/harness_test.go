package main

// harness_test.go — the RECORDING HTTP TRANSPORT this package's tests drive the verb
// through, and the successor to the `gh`-argv recorder they used before the forge migration.
//
// WHY IT LOOKS LIKE THIS. deskflip used to reach the forge by launching `gh`, so its tests
// wrapped execCommand and asserted on the constructed argv ("pr ready 7", "--add-label …").
// Every forge read and write now goes through the resolved deskkit.Forge — an HTTP client
// bound to an explicitly minted App token — so the argv recorder has nothing left to record.
// The successor records the same facts one layer down: METHOD, PATH, QUERY, BODY and the
// Authorization header of every request the verb actually emits. Each retired argv assertion
// has a named successor here (see the map in deskflip_test.go's header), and the successors
// are strictly more specific: an argv assertion could only see the words a CLI was given,
// while these see the request that reached the forge.
//
// The whole verb runs against it: the resolver constructs a real GitHubForge, the custody
// hook hands it the stubbed token, and forgeAPIBase points it at this server. Nothing about
// the code path under test is stubbed out — only the far side of the wire is.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// recordedReq is one request the verb emitted, in the form the assertions read.
type recordedReq struct {
	Method string
	Path   string
	Query  string
	Body   string
	Auth   string
}

func (r recordedReq) String() string {
	if r.Query == "" {
		return r.Method + " " + r.Path
	}
	return r.Method + " " + r.Path + "?" + r.Query
}

// prFixture is the change the fake forge serves. It is the REST payload's fields, named as
// the gate names them, so a test still reads as "a PR that is open, draft, mergeable".
type prFixture struct {
	Number       int
	State        string
	IsDraft      bool
	Mergeable    string
	HeadRefOid   string
	ChangedFiles int
	Labels       []string
	NodeID       string
	Body         string // the change description, carrying the link trailer
}

// stub is the fake forge instance plus every knob a case needs. A case sets only what it is
// about; everything else has the green default.
type stub struct {
	srv      *httptest.Server
	requests []recordedReq

	// mu serves one request at a time: the verb sends several together, and the knobs and
	// counters below are plain fields.
	mu sync.Mutex
	// answerAfter holds every answer back this long, so that requests sent together overlap.
	// With it set, peak is the most requests in flight at once and rounds the longest chain of
	// requests each of which was sent only after the one before it had been answered.
	answerAfter            time.Duration
	inFlight, peak, rounds int
	roundOf                []int // the round of each entry of requests

	pr     prFixture
	rollup []rollupEntry

	reviews []reviewInfo
	// reviewsAfterFirstRead, when non-nil, is what EVERY read of the reviews endpoint after
	// the first returns. It models the race the pre-mutation re-read exists to close: a
	// verdict posted at the SAME head while the checks were running, which no amount of head
	// re-reading can see because the head never moves for it.
	reviewsAfterFirstRead []reviewInfo
	reviewReads           int

	// head2 is what the SECOND read of the change reports as its head; "" means unchanged.
	head2   string
	prReads int
	// body2 is what the SECOND read of the change reports as its body; "" means unchanged. It
	// models a PR body edited between the gate's first read and the pre-mutation re-read.
	body2 string
	// deps is the status of each OTHER pull a `Hold-until:` line may name, by number;
	// depReads counts the reads of them (#8391).
	deps     map[int]string
	depReads int
	// bodyEditedAt is the PR body's last-edited time the fake forge's trust-events GraphQL read
	// serves (GitHub's lastEditedAt); "" serves null — never edited. trustErr makes that read
	// answer 500 (could-not-check).
	bodyEditedAt string
	trustErr     bool
	trustReads   int

	failPR bool
	// failPath makes every request whose method+path+query contains this fragment answer 500
	// — the successor to the old recorder's `failGH` argv fragment.
	failPath string

	// files is the COMPLETE changed-file list the fake forge will SERVE, independent of what
	// pr.ChangedFiles ASSERTS. Keeping the two independent is the point: the pair (assert
	// 163, serve 100) is a truncating forge, and the pair (assert 163, serve 163 across two
	// pages) is the case the verb has to walk. nil means "the one-file diff greenPR
	// describes"; an explicitly empty slice serves nothing.
	files []string
	// fileStatus overrides the forge-reported status of individual served files, keyed by
	// path. A file with no entry is served as "modified". An authoring-only diff needs its
	// brief file served as "added", so without this no deskflip test could show one.
	fileStatus map[string]string
	// filesPerPage is the fake forge's page size. Zero means the size the verb asks for, so a
	// 163-entry list lands as 100 + 63 without any test having to say so.
	filesPerPage int
	fileReads    int

	// labelEvents is the change's label-application timeline — the dispatcher attestation the
	// model-capability floor reads. nil serves an empty timeline, which the floor reads as
	// UNATTESTED (a NOTICE, not a refusal). Each event carries the applier login, so a
	// fixture can distinguish a dispatcher stamp from a self-applied one.
	labelEvents []deskkit.LabelEvent
	timelineErr bool

	// checkTotalOverride, when non-zero, is the total_count the check-runs rollup ASSERTS
	// regardless of how many it serves — a forge that claims more than it hands over.
	checkTotalOverride int

	// suites is the check-suite list the fake forge serves at /commits/{sha}/check-suites
	// (#6234). nil serves an empty list; suiteTotalOverride, when non-zero, is the total_count
	// it ASSERTS regardless of how many it serves.
	suites             []deskkit.CheckSuite
	suiteTotalOverride int

	// requiredChecks is the branch-protection required-status-check set the fake forge serves
	// at the required_status_checks endpoint. nil serves a 404 — GitHub's answer for a branch
	// whose classic protection requires no checks, which the backend reads as an empty CLASSIC
	// half (the ruleset half, rulesBody, is still unioned in). A non-empty slice serves those
	// contexts as required. It is only ever
	// consulted on the empty-rollup path, where deskflip has to tell "nothing is required"
	// from "the required checks have not reported".
	requiredChecks []string
	// requiredChecksErr makes the required_status_checks endpoint answer 500 — the
	// could-not-check case (a permission/transport failure), which must keep the flip refused
	// rather than assume nothing is required.
	requiredChecksErr bool
	reqCheckReads     int
	// adminFreeBranch, when non-empty, makes the legacy required_status_checks endpoint answer
	// 403 (an identity without `administration`) and serves this JSON body from the admin-free
	// branch read.
	adminFreeBranch string
	// rulesBody is the JSON the branch-rules read (`/rules/branches/{b}`, the RULESET half of
	// the required set) serves; empty serves `[]`, no rulesets. The rules read is made on every
	// required-set path, not only the 403 one. rulesErr makes it answer 500.
	rulesBody string
	rulesErr  bool
	// rulesPages, when set, serves the rules read as a paginated listing instead of rulesBody:
	// page N (the `page` query parameter; absent reads as 1) is rulesPages[N-1], and every page
	// but the last carries `Link: rel="next"`, as the forge paginates `/rules/branches/{b}`.
	rulesPages []string

	// headCommittedAt is the committer date GET /commits/{sha} serves for the head — the
	// date an APPROVED's submitted_at must not predate (#3093: GitHub re-anchors an old
	// review's commit_id to a later head). "" serves defaultHeadCommittedAt, which predates
	// every fixture review, so a case that is not about re-anchoring is unaffected by it.
	// commitErr makes that read answer 500 — the could-not-check case, which must fail
	// closed (the approval is not at head).
	headCommittedAt string
	commitErr       bool
	commitReads     int

	// mergeStates is the forge's merge verdict (REST mergeable_state) each read of the change
	// AFTER the ready mutation serves, in order; the last entry repeats. nil serves "clean".
	// Reads before the mutation serve none. It drives the post-flip backstop (#6242).
	mergeStates []string
	mergeReads  int
	// mergeDrafts is the change's draft flag on each of those same post-flip reads, the last
	// repeating. nil serves "not a draft": the flip is visible at once.
	mergeDrafts []bool
	// priorComments are the comments already on the change, served to the comment-thread read
	// (the not-reverted condition, #6253 review F2). Each is {login, body}.
	priorComments [][2]string
	commentReads  int
	commentErr    bool // the comment-thread read answers 500
	// convertFail makes the convertPullRequestToDraft mutation answer 500.
	convertFail bool
	// mergeReqJSON is the raw answer to the merge-requirement read the backstop makes on a
	// BLOCKED read (#6508); "" answers 502.
	mergeReqJSON string
	// pushJSON answers the read of the base branch's push restriction; "" answers 502.
	pushJSON string
	// comments records every comment body the verb posted on the change.
	comments []string
}

// defaultHeadCommittedAt predates every SubmittedAt the fixtures carry (they start at
// 2026-01-01), so the stale-approval filter never fires on a case that does not set
// headCommittedAt itself.
const defaultHeadCommittedAt = "2025-12-31T00:00:00Z"

const stubToken = "stub-installation-token"

func (s *stub) install(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	root := t.TempDir()
	t.Setenv("HOME", home)
	plantFixtureRoster(t, home)
	t.Setenv("DESK_TOOLS_DISABLED", "")
	t.Setenv("DESK_SESSION", "deskflip-test")
	t.Setenv("CLAUDE_SESSION_ID", "deskflip-test")
	t.Setenv("DESK_LOOP", flipRole)

	// The App-token condition is exercised past its refusal here: every case below is about a
	// LATER condition, and a verb that could not authenticate would never reach one. The
	// refusal itself has its own tests (identity_test.go), which is what keeps this stub from
	// making the condition vacuous.
	oldMint := mintTokenFn
	mintTokenFn = func(role, repo string) (string, string, error) {
		return stubToken, filepath.Join(home, ".config", "assay", role+"-token-stub"), nil
	}
	t.Cleanup(func() { mintTokenFn = oldMint })

	if s.files == nil {
		s.files = greenFiles()
	}
	if s.pr.NodeID == "" {
		s.pr.NodeID = "PR_stub_node_id"
	}

	s.srv = httptest.NewServer(s.counted(s.handle(t)))
	t.Cleanup(s.srv.Close)

	oldWait := waitForUnusedReads
	waitForUnusedReads = true
	t.Cleanup(func() { waitForUnusedReads = oldWait })

	oldBase := forgeAPIBase
	forgeAPIBase = s.srv.URL
	t.Cleanup(func() { forgeAPIBase = oldBase })

	// git is the only child process left, and no case here needs one: --repo is always given,
	// so resolveRepo never shells out. The seam is still pinned to a recorder so a
	// reintroduced subprocess would be visible rather than silently launched.
	oldExec := execCommand
	execCommand = func(name string, args ...string) *exec.Cmd {
		t.Errorf("the verb launched a subprocess (%s %s) — every forge call goes through the "+
			"resolved backend now", name, strings.Join(args, " "))
		// A name no PATH resolves: the call fails without a shell, and the t.Errorf above is
		// what actually reports the regression.
		return exec.Command("deskflip-must-not-launch-subprocesses")
	}
	t.Cleanup(func() { execCommand = oldExec })

	return root
}

// counted keeps the overlap counters around the handler and runs it one request at a time.
func (s *stub) counted(next http.Handler) http.Handler {
	answered := 0 // the longest chain that has been answered so far
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		round := answered + 1
		s.rounds = max(s.rounds, round)
		s.inFlight++
		s.peak = max(s.peak, s.inFlight)
		s.mu.Unlock()
		time.Sleep(s.answerAfter)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.roundOf = append(s.roundOf, round)
		next.ServeHTTP(w, r)
		s.inFlight--
		answered = max(answered, round)
	})
}

func (s *stub) handle(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body bytes.Buffer
		if r.Body != nil {
			_, _ = body.ReadFrom(r.Body)
		}
		rec := recordedReq{
			Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery,
			Body: body.String(), Auth: r.Header.Get("Authorization"),
		}
		s.requests = append(s.requests, rec)
		path := r.URL.Path
		enc := func(v any) { _ = json.NewEncoder(w).Encode(v) }

		if s.failPath != "" && strings.Contains(rec.String(), s.failPath) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		switch {
		case r.Method == http.MethodPost && path == "/graphql" && isTrustRead(rec.Body):
			s.trustReads++
			if s.trustErr {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			var edited any // JSON null: the forge reports no edit
			if s.bodyEditedAt != "" {
				edited = s.bodyEditedAt
			}
			empty := map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": []any{}}
			enc(map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": map[string]any{
				"lastEditedAt": edited, "comments": empty, "reviews": empty, "reviewThreads": empty}}}})

		case r.Method == http.MethodPost && path == "/graphql" && isCommentWalk(rec.Body):
			s.commentReads++
			if s.commentErr {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			nodes := make([]any, 0, len(s.priorComments))
			for i, c := range s.priorComments {
				login, typ := c[0], "User"
				if b, ok := strings.CutSuffix(login, "[bot]"); ok {
					login, typ = b, "Bot" // GraphQL reports an App by its bare slug
				}
				nodes = append(nodes, map[string]any{
					"id": fmt.Sprintf("IC_%d", i+1), "databaseId": 900 + i, "body": c[1], "isMinimized": false,
					"createdAt": "2026-01-02T00:00:00Z", "updatedAt": "2026-01-02T00:00:00Z",
					"url":    fmt.Sprintf("https://example.invalid/pull/7#issuecomment-%d", 900+i),
					"author": map[string]any{"login": login, "__typename": typ, "databaseId": 50 + i},
				})
			}
			enc(map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": map[string]any{
				"comments": map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": nodes}}}}})

		case r.Method == http.MethodPost && path == "/graphql" && strings.Contains(rec.Body, "restrictsPushes"):
			if s.pushJSON == "" {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(s.pushJSON))

		case r.Method == http.MethodPost && path == "/graphql" &&
			strings.Contains(rec.Body, "requiredStatusCheckContexts"):
			if s.mergeReqJSON == "" {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(s.mergeReqJSON))

		case r.Method == http.MethodPost && path == "/graphql" &&
			strings.Contains(rec.Body, "convertPullRequestToDraft"):
			if s.convertFail {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			enc(map[string]any{"data": map[string]any{
				"convertPullRequestToDraft": map[string]any{
					"pullRequest": map[string]any{"isDraft": true}}}})

		case r.Method == http.MethodPost && strings.HasSuffix(path, "/issues/7/comments"):
			var c struct {
				Body string `json:"body"`
			}
			_ = json.Unmarshal([]byte(rec.Body), &c)
			s.comments = append(s.comments, c.Body)
			enc(map[string]any{"id": len(s.comments), "node_id": "IC_1", "html_url": "https://example.invalid/c"})

		case r.Method == http.MethodPost && path == "/graphql":
			enc(map[string]any{"data": map[string]any{
				"markPullRequestReadyForReview": map[string]any{
					"pullRequest": map[string]any{"isDraft": false}}}})

		case strings.HasSuffix(path, "/timeline"):
			if s.timelineErr {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			enc(s.servedTimelinePage(r.URL.Query().Get("page")))

		case strings.HasSuffix(path, "/reviews"):
			if r.URL.Query().Get("page") != "1" {
				enc([]map[string]any{})
				return
			}
			s.reviewReads++
			src := s.reviews
			if s.reviewReads > 1 && s.reviewsAfterFirstRead != nil {
				src = s.reviewsAfterFirstRead
			}
			enc(servedReviews(src))

		case strings.HasSuffix(path, "/files"):
			s.fileReads++
			enc(s.servedFilePage(r.URL.Query().Get("page")))

		case strings.HasSuffix(path, "/required_status_checks"):
			s.reqCheckReads++
			if s.requiredChecksErr {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			if s.adminFreeBranch != "" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if s.requiredChecks == nil {
				w.WriteHeader(http.StatusNotFound) // no protection / none required
				return
			}
			enc(map[string]any{"contexts": s.requiredChecks})

		case strings.Contains(path, "/rules/branches/"):
			if s.rulesErr {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			body := s.rulesBody
			if s.rulesPages != nil {
				n := 1
				if p := r.URL.Query().Get("page"); p != "" {
					n, _ = strconv.Atoi(p)
				}
				body = ""
				if n >= 1 && n <= len(s.rulesPages) {
					body = s.rulesPages[n-1]
				}
				if n < len(s.rulesPages) {
					w.Header().Set("Link", `<http://`+r.Host+path+`?per_page=100&page=`+strconv.Itoa(n+1)+`>; rel="next"`)
				}
			}
			if body == "" {
				body = `[]`
			}
			_, _ = w.Write([]byte(body))

		case s.adminFreeBranch != "" && strings.Contains(path, "/branches/"):
			_, _ = w.Write([]byte(s.adminFreeBranch))

		case strings.Contains(path, "/branches/"):
			// The verb asks for the branch beside the legacy endpoint and uses the answer only
			// on that endpoint's 403, which adminFreeBranch serves.
			enc(map[string]any{"protected": true})

		case strings.HasSuffix(path, "/status"):
			enc(s.servedStatuses())

		case strings.HasSuffix(path, "/check-runs"):
			enc(s.servedCheckRuns())

		case strings.HasSuffix(path, "/check-suites"):
			enc(s.servedSuites())

		case r.Method == http.MethodGet && strings.Contains(path, "/commits/"):
			// GET /commits/{sha} — the head commit's committer date (#3093). Ordered after
			// the /status, /check-runs and /check-suites suffix cases, which also live under /commits/.
			s.commitReads++
			if s.commitErr {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			date := s.headCommittedAt
			if date == "" {
				date = defaultHeadCommittedAt
			}
			sha := path[strings.LastIndex(path, "/")+1:]
			enc(map[string]any{"sha": sha, "commit": map[string]any{
				"committer": map[string]any{"date": date}}})

		case r.Method == http.MethodGet && s.depStatus(path) != "":
			// A pull a `Hold-until:` line names (#8391). Served apart from the change
			// under test, so it never counts as one of that change's own reads.
			s.depReads++
			switch st := s.depStatus(path); st {
			case "error":
				w.WriteHeader(http.StatusInternalServerError)
			case "missing":
				w.WriteHeader(http.StatusNotFound)
			default:
				n, _ := strconv.Atoi(path[strings.LastIndex(path, "/")+1:])
				out := map[string]any{"number": n, "state": st, "merged": false}
				if st == "merged" {
					out = map[string]any{"number": n, "state": "closed", "merged": true, "merged_at": "2026-01-03T00:00:00Z"}
				}
				enc(out)
			}

		case r.Method == http.MethodGet && strings.Contains(path, "/pulls/"):
			if s.failPR {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			s.prReads++
			enc(s.servedPR())

		case strings.HasSuffix(path, "/labels") || strings.Contains(path, "/labels/"):
			// Label create / list / add / remove all live under this shape. The list read is
			// the only one that needs a payload; the writes answer 200 with an empty set.
			if r.Method == http.MethodGet {
				if r.URL.Query().Get("page") != "1" {
					enc([]map[string]any{})
					return
				}
				out := make([]map[string]any, 0, len(s.pr.Labels))
				for _, l := range s.pr.Labels {
					out = append(out, map[string]any{"name": l})
				}
				enc(out)
				return
			}
			enc([]map[string]any{})

		default:
			t.Errorf("the verb reached an endpoint the fake forge does not serve: %s", rec)
			w.WriteHeader(http.StatusNotFound)
		}
	}
}

// depStatus is the fixture status of a pull OTHER than the change under test ("open",
// "closed", "merged", "error", "missing"), or "" when the path does not name one.
func (s *stub) depStatus(path string) string {
	i := strings.LastIndex(path, "/pulls/")
	if i < 0 {
		return ""
	}
	n, err := strconv.Atoi(path[i+len("/pulls/"):])
	if err != nil {
		return ""
	}
	return s.deps[n]
}

// servedPR renders the change. The SECOND read reports head2 when a case set one — the
// TOCTOU race, which on the forge seam is a second GetPullRequest rather than a second CLI
// invocation.
func (s *stub) servedPR() map[string]any {
	head := s.pr.HeadRefOid
	if s.prReads > 1 && s.head2 != "" {
		head = s.head2
	}
	body := s.pr.Body
	if s.prReads > 1 && s.body2 != "" {
		body = s.body2
	}
	present := s.presentLabels()
	labels := make([]map[string]any, 0, len(present))
	for _, l := range present {
		labels = append(labels, map[string]any{"name": l})
	}
	out := map[string]any{
		"number": s.pr.Number, "state": strings.ToLower(s.pr.State), "draft": s.pr.IsDraft,
		"node_id": s.pr.NodeID, "changed_files": s.pr.ChangedFiles, "body": body,
		"user":   map[string]any{"login": "worker[bot]", "id": 99},
		"head":   map[string]any{"sha": head, "ref": "feat/x"},
		"base":   map[string]any{"ref": "main"},
		"labels": labels,
	}
	if s.flipped() {
		st := "clean"
		if len(s.mergeStates) > 0 {
			st = s.mergeStates[min(s.mergeReads, len(s.mergeStates)-1)]
		}
		draft := false
		if len(s.mergeDrafts) > 0 {
			draft = s.mergeDrafts[min(s.mergeReads, len(s.mergeDrafts)-1)]
		}
		s.mergeReads++
		out["mergeable_state"] = st
		out["draft"] = draft
	}
	switch s.pr.Mergeable {
	case deskkit.Mergeable:
		out["mergeable"] = true
	case deskkit.MergeableConflicting:
		out["mergeable"] = false
	default:
		out["mergeable"] = nil // GitHub's "not computed yet"
	}
	return out
}

func servedReviews(in []reviewInfo) []map[string]any {
	out := make([]map[string]any, 0, len(in))
	for i, r := range in {
		out = append(out, map[string]any{
			"id": i + 1, "state": r.State, "commit_id": r.CommitID, "body": r.Body,
			"submitted_at": r.SubmittedAt,
			"user":         map[string]any{"login": r.User.Login, "id": int64(i + 1)},
		})
	}
	return out
}

// servedFilePage renders ONE page of s.files the way the forge paginates the changed-files
// endpoint. Reproducing the paging rather than one flat array is deliberate: a fake that
// returned everything on page one would let a reader that never walks pass, which is the very
// defect these tests exist to pin.
func (s *stub) servedFilePage(pageStr string) []map[string]any {
	size := s.filesPerPage
	if size == 0 {
		size = 100
	}
	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		page = 1
	}
	start := (page - 1) * size
	if start >= len(s.files) {
		return []map[string]any{}
	}
	end := start + size
	if end > len(s.files) {
		end = len(s.files)
	}
	out := make([]map[string]any, 0, end-start)
	for _, f := range s.files[start:end] {
		status := "modified"
		if st, ok := s.fileStatus[f]; ok {
			status = st
		}
		out = append(out, map[string]any{"filename": f, "status": status})
	}
	return out
}

// standingLabels replays s.labelEvents and returns the label names STILL standing — each name
// whose last event is a `labeled`, in first-appearance order. It mirrors the real forge, where
// a standing `labeled` event means the label IS on the PR, and the deskkit floor test's own
// convenience (a label is present when its last event is a `labeled`).
func (s *stub) standingLabels() []string {
	standing := map[string]bool{}
	for _, e := range s.labelEvents {
		if e.Removed {
			delete(standing, e.Name)
			continue
		}
		standing[e.Name] = true
	}
	out := []string{}
	seen := map[string]bool{}
	for _, e := range s.labelEvents {
		if standing[e.Name] && !seen[e.Name] {
			seen[e.Name] = true
			out = append(out, e.Name)
		}
	}
	return out
}

// presentLabels is the authoritative PRESENT set the applier-aware floor reads: the labels
// the fixture PR explicitly carries UNION the labels the timeline shows still standing. The
// floor keys presence off this set (a dispatched-* label absent here reads as UNATTESTED), so
// a fixture that set only the timeline events would otherwise flip a below-tier stamp.
func (s *stub) presentLabels() []string {
	out := make([]string, 0, len(s.pr.Labels))
	seen := map[string]bool{}
	for _, l := range s.pr.Labels {
		if !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	for _, l := range s.standingLabels() {
		if !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	return out
}

// servedTimeline renders s.labelEvents as the timeline shape the floor's applier-aware reader
// takes: an APPLICATION is `labeled`, a Removed event is `unlabeled` — the same distinction
// the real forge draws and the resolver filters on (only an application is an attestation). A
// nil slice serves an empty array — a change with no labels, which the floor reads as
// UNATTESTED.
func (s *stub) servedTimeline() []map[string]any {
	out := make([]map[string]any, 0, len(s.labelEvents))
	for _, e := range s.labelEvents {
		event := "labeled"
		if e.Removed {
			event = "unlabeled"
		}
		out = append(out, map[string]any{
			"event": event,
			"label": map[string]any{"name": e.Name},
			"actor": map[string]any{"login": e.AppliedBy},
		})
	}
	return out
}

// timelinePageSize mirrors deskkit's forge per-page (per_page=100) for the timeline read. The
// resolver walks pages until one comes back SHORT, so a fake that serves fewer than a full
// page signals "last page" — which is exactly how a timeline that fits on one page returns
// page 1 and nothing after, and a longer one forces the walk the repair-past-page-one case
// pins. Kept in step with forge_github.go's forgeFilePerPage (unexported, so not referenced).
const timelinePageSize = 100

// servedTimelinePage renders ONE page of the label timeline, chunked the way the forge
// paginates it. Reproducing the paging rather than one flat array is deliberate: a fake that
// returned everything on page one would let a reader that never walks pass, the very defect
// the beyond-first-page case exists to pin.
func (s *stub) servedTimelinePage(pageStr string) []map[string]any {
	all := s.servedTimeline()
	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		page = 1
	}
	start := (page - 1) * timelinePageSize
	if start >= len(all) {
		return []map[string]any{}
	}
	end := start + timelinePageSize
	if end > len(all) {
		end = len(all)
	}
	return all[start:end]
}

// servedStatuses / servedCheckRuns split s.rollup by SHAPE: an entry with a Context is a
// legacy status context, an entry with a Name is a check run. Both shapes must be served
// because a reader that understands only one silently sees an empty rollup for the other,
// which on a CI-less policy reads as green.
func (s *stub) servedStatuses() map[string]any {
	items := []map[string]any{}
	for _, e := range s.rollup {
		if e.Context == "" {
			continue
		}
		items = append(items, map[string]any{
			"context": e.Context, "state": e.State, "created_at": e.CreatedAt,
		})
	}
	return map[string]any{"state": "success", "total_count": len(items), "statuses": items}
}

func (s *stub) servedCheckRuns() map[string]any {
	items := []map[string]any{}
	for _, e := range s.rollup {
		if e.Name == "" {
			continue
		}
		item := map[string]any{
			"name": e.Name, "status": e.Status, "conclusion": e.Conclusion,
			"started_at": e.StartedAt, "completed_at": e.CompletedAt,
		}
		// An entry with no ID is served WITHOUT an id key at all, not with id 0 — a forge
		// that reports no identifier is a real case, and the check-only-CR exemption's
		// fail-closed handling of it ("" is unmatchable) is only exercised if the stub can
		// reproduce it.
		if e.ID != "" {
			id, err := strconv.ParseInt(e.ID, 10, 64)
			if err != nil {
				panic("rollupEntry.ID must be numeric for the GitHub stub: " + e.ID)
			}
			item["id"] = id
		}
		items = append(items, item)
	}
	total := len(items)
	if s.checkTotalOverride != 0 {
		total = s.checkTotalOverride
	}
	return map[string]any{"total_count": total, "check_runs": items}
}

// servedSuites renders the stub's check suites in GitHub's check-suites shape. A suite with
// no conclusion is served as JSON null, as GitHub serves it.
func (s *stub) servedSuites() map[string]any {
	items := []map[string]any{}
	for _, c := range s.suites {
		id, err := strconv.ParseInt(c.ID, 10, 64)
		if err != nil {
			panic("CheckSuite.ID must be numeric for the GitHub stub: " + c.ID)
		}
		var conclusion any
		if c.Conclusion != "" {
			conclusion = c.Conclusion
		}
		items = append(items, map[string]any{
			"id": id, "status": c.Status, "conclusion": conclusion,
			"app": map[string]any{"slug": c.App}, "latest_check_runs_count": c.RunCount,
			"created_at": c.CreatedAt,
		})
	}
	total := len(items)
	if s.suiteTotalOverride != 0 {
		total = s.suiteTotalOverride
	}
	return map[string]any{"total_count": total, "check_suites": items}
}

// --- assertions over the recording -------------------------------------------------

// saw reports whether ANY request matches method and a path fragment.
func (s *stub) saw(method, fragment string) bool {
	for _, r := range s.requests {
		if r.Method == method && strings.Contains(r.Path, fragment) {
			return true
		}
	}
	return false
}

// sawBody reports whether any request of that method+path fragment carried a body fragment.
func (s *stub) sawBody(method, pathFragment, bodyFragment string) bool {
	for _, r := range s.requests {
		if r.Method == method && strings.Contains(r.Path, pathFragment) &&
			strings.Contains(r.Body, bodyFragment) {
			return true
		}
	}
	return false
}

// count returns how many requests match method + path fragment.
func (s *stub) count(method, fragment string) int {
	n := 0
	for _, r := range s.requests {
		if r.Method == method && strings.Contains(r.Path, fragment) {
			n++
		}
	}
	return n
}

// indexOf returns the position of the FIRST matching request, or -1. Ordering assertions
// (the head re-read must be the last thing before the mutation) read this.
func (s *stub) indexOf(method, fragment string) int {
	for i, r := range s.requests {
		if r.Method == method && strings.Contains(r.Path, fragment) {
			return i
		}
	}
	return -1
}

// lastIndexOf returns the position of the LAST matching request, or -1.
func (s *stub) lastIndexOf(method, fragment string) int {
	out := -1
	for i, r := range s.requests {
		if r.Method == method && strings.Contains(r.Path, fragment) {
			out = i
		}
	}
	return out
}

// flipped reports whether the ready mutation was issued — the successor to the old
// `ran("pr ready 7")` argv assertion, and stricter: it checks the request BODY carries the
// mutation, not merely that something was POSTed to /graphql.
func (s *stub) flipped() bool {
	return s.sawBody(http.MethodPost, "/graphql", "markPullRequestReadyForReview")
}

// mutated reports every state-changing request the verb made. Every refusal test asserts on
// this: a gate that refuses AFTER mutating has not gated anything. It is the successor to the
// argv recorder's verb list (`pr ready`, `pr edit`, `pr merge`, `pr close`, `pr review`) and
// is BROADER than its predecessor — it catches any non-GET request at all, including ones no
// argv fragment was ever written for.
func (s *stub) mutated() []string {
	var out []string
	for _, r := range s.requests {
		if r.Method == http.MethodGet {
			continue
		}
		if r.Method == http.MethodPost && r.Path == "/graphql" &&
			(isTrustRead(r.Body) || isCommentWalk(r.Body) || isMergeReqRead(r.Body)) {
			continue // a GraphQL READ (the PR body's edit time, the comment thread, the merge requirements), not a mutation
		}
		out = append(out, r.String())
	}
	return out
}

// --- fixtures ----------------------------------------------------------------------

const headSHA = "aaaaaaaabbbbbbbbccccccccdddddddd11111111"

// greenPR is a change that satisfies every condition: open, draft, mergeable, and carrying
// the pre-flip queue label. Its ChangedFiles pairs with greenFiles — the envelope's asserted
// total and the list the forge serves are set in two places because the verb reads them from
// two endpoints, and their agreement is what a green run depends on.
func greenPR() prFixture {
	return prFixture{
		Number: 7, State: "OPEN", IsDraft: true, Mergeable: deskkit.Mergeable,
		HeadRefOid: headSHA, ChangedFiles: 1,
		Labels: []string{labelBeforeFlip},
	}
}

// greenRollup is the one successful check greenPR's head carries.
func greenRollup() []rollupEntry {
	return []rollupEntry{{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"}}
}

// greenFiles is the changed-file list greenPR's ChangedFiles asserts.
func greenFiles() []string { return []string{"README.md"} }

// newStub builds the fully-green stub every case starts from.
func newStub() *stub {
	return &stub{pr: greenPR(), rollup: greenRollup()}
}

// paddingFiles builds n quiet paths — the docs-only bulk that a register PR is made of, and
// the reason such a PR crosses a page boundary at all.
func paddingFiles(n int) []string {
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, "docs/streams/example/"+strconv.Itoa(i)+".md")
	}
	return out
}

func approvalAtHead(t *testing.T, head string) []reviewInfo {
	t.Helper()
	r := reviewInfo{State: "APPROVED", CommitID: head, Body: "looks correct", SubmittedAt: "2026-01-01T00:00:00Z"}
	r.User.Login = reviewerBot(t)
	return []reviewInfo{r}
}

// The reviewer App identity is READ FROM THE FIXTURE ROSTER, never spelled as a literal here:
// the verb reads it from the roster too, so a test carrying its own copy would keep passing
// after the binding changed.
func reviewerBot(t *testing.T) string {
	t.Helper()
	login, ok := deskkit.RoleAppLogin(reviewerRole)
	if !ok {
		t.Fatal("the fixture roster does not bind the reviewer role")
	}
	return login
}

// dispatcherLogin is the roster's desk-App login — the ONLY applier whose dispatched-* stamp
// the floor trusts. Read from the fixture roster, never a literal, so a fixture stamp is
// applied by the same identity the verb vouches for.
func dispatcherLogin(t *testing.T) string {
	t.Helper()
	login, ok := deskkit.RoleAppLogin("desk")
	if !ok {
		t.Fatal("the fixture roster does not bind the desk (dispatcher) role")
	}
	return login
}

// strongStamp / noClaimStamp build a complete dispatcher-applied tier attestation for a
// fixture change. The applier is the roster dispatcher, so AttestedModelStampOf trusts it.
// noClaimStamp's tier is `any` — a readable stamp that asserts NO strength, which is the
// floor's NOTICE path rather than its refusal path.
func strongStamp(t *testing.T) []deskkit.LabelEvent {
	d := dispatcherLogin(t)
	return []deskkit.LabelEvent{
		{Name: deskkit.DispatchedModelPrefix + "opus-4.8", AppliedBy: d},
		{Name: deskkit.DispatchedTierPrefix + "strong", AppliedBy: d},
	}
}

func noClaimStamp(t *testing.T) []deskkit.LabelEvent {
	d := dispatcherLogin(t)
	return []deskkit.LabelEvent{
		{Name: deskkit.DispatchedModelPrefix + "haiku-3", AppliedBy: d},
		{Name: deskkit.DispatchedTierPrefix + "any", AppliedBy: d},
	}
}

// privateCIRepo and publicRepo are read from the roster so the tests exercise the same policy
// the verb reads, rather than an assumption about it.
const (
	privateCIRepo = "medici-finance/assay"
	publicRepo    = "example-org/example-k8s"
)

// riskyPath is a path in the compiled BASE trigger set, so it risk-classes a PR in any repo.
// It is read through the shared classifier in the tests below rather than asserted as a
// literal fact about the trigger list.
const riskyPath = ".github/workflows/ci.yml"

// isTrustRead reports whether a POST /graphql body is the trust-events READ (a query for the
// PR's lastEditedAt) rather than a mutation. Anything carrying a mutation is never a read.
// isCommentWalk reports whether a GraphQL body is the change comment-thread read (and not the
// trust read, which also selects comments).
func isCommentWalk(body string) bool {
	return strings.Contains(body, "isMinimized") && !strings.Contains(body, "lastEditedAt") &&
		!strings.Contains(body, "mutation")
}

// isMergeReqRead reports whether a GraphQL body is the merge-requirement READ the not-reverted
// condition re-judges a recorded revert with (#7096).
func isMergeReqRead(body string) bool {
	return strings.Contains(body, "requiredStatusCheckContexts") && !strings.Contains(body, "mutation")
}

func isTrustRead(body string) bool {
	return strings.Contains(body, "lastEditedAt") && !strings.Contains(body, "mutation")
}
