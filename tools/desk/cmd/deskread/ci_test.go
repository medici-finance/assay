package main

// ci_test.go — the CI workflow-token transport (forge-neutral brief 34): every refusal layer
// tested with every OTHER layer satisfied, so a test goes red only if its own layer is removed.
//
// A refused run must make zero forge requests: each row points the deskkit CI test seam at its own
// httptest server and asserts the server saw nothing. The token is a placeholder, not a credential.

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/medici-finance/assay/gitquiet/goquiet"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/gitquiet"
	"github.com/medici-finance/assay/tools/desk/internal/testbin"
)

// defaultHost stands in for the real API host for this whole test binary. TestMain points both
// API-base seams at it (the custody backend's forgeAPIBase and deskkit's CI-token seam), so a
// test that forgets to point a backend at its own server reaches this stand-in instead of the
// real host, and the binary fails naming the paths it saw. It is the class guard for the
// no-default-probe convention in this package: no deskread test may address the live API host.
var defaultHost struct {
	mu    sync.Mutex
	url   string
	paths []string
}

func defaultHostHits() []string {
	defaultHost.mu.Lock()
	defer defaultHost.mu.Unlock()
	return append([]string(nil), defaultHost.paths...)
}

func TestMain(m *testing.M) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defaultHost.mu.Lock()
		defaultHost.paths = append(defaultHost.paths, r.Method+" "+r.URL.Path)
		defaultHost.mu.Unlock()
		http.Error(w, "a test reached the default API host stand-in", http.StatusTeapot)
	}))
	defaultHost.url = srv.URL
	forgeAPIBase = srv.URL
	restore := deskkit.SetCITokenAPIBaseForTest(srv.URL)
	home, err := os.MkdirTemp("", "deskread-home-") // the reads keep lists there
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("HOME", home)
	_ = os.Setenv("USERPROFILE", home)
	code := testbin.Run(func() int { return gitquiet.Run(m) })
	_ = os.RemoveAll(home)
	restore()
	srv.Close()
	if hits := defaultHostHits(); len(hits) > 0 {
		fmt.Fprintf(os.Stderr, "FAIL: %d request(s) reached the default API host stand-in — a test built a backend "+
			"without pointing it at its own server, which outside this binary is the live API host: %v\n", len(hits), hits)
		code = 1
	}
	os.Exit(code)
}

// TestDefaultHostStandInInstalled is the positive control for TestMain: at the start of a test
// both API-base seams name the stand-in, never the empty value that means the live host.
func TestDefaultHostStandInInstalled(t *testing.T) {
	if defaultHost.url == "" || forgeAPIBase != defaultHost.url {
		t.Fatalf("forgeAPIBase = %q, want the stand-in %q", forgeAPIBase, defaultHost.url)
	}
}

const (
	ciTestToken = "gh" + "s_placeholder_tok"
	ciRepo      = "example-org/alpha"
	ciOtherRepo = "example-org/beta"
	ciIssueBody = `[{"number": 11, "title": "first", "state": "open",
	  "user": {"login": "someone", "id": 42}, "labels": [{"name": "question"}],
	  "created_at": "2026-09-01T00:00:00Z",
	  "html_url": "https://example.test/example-org/alpha/issues/11"}]`
	ciTrustBody = `{"data":{"repository":{"issue":{"lastEditedAt":"2026-09-01T10:00:00Z",
	  "comments":{"pageInfo":{"hasNextPage":false},"nodes":[
	  {"createdAt":"2026-09-02T00:00:00Z","lastEditedAt":null,
	   "author":{"login":"authority","__typename":"User","databaseId":100001}}]}}}}}`
)

// seenReq is one request a test server received.
type seenReq struct{ path, auth string }

// recSrv answers the GitHub issue list for ciRepo and the GraphQL trust query, and records every
// request with its Authorization header.
type recSrv struct {
	*httptest.Server
	mu   sync.Mutex
	reqs []seenReq
}

func newRecSrv(t *testing.T) *recSrv {
	t.Helper()
	s := &recSrv{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.reqs = append(s.reqs, seenReq{r.URL.Path, r.Header.Get("Authorization")})
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/graphql":
			_, _ = io.WriteString(w, ciTrustBody)
		case r.URL.Path == "/repos/"+ciRepo+"/issues/7":
			_, _ = io.WriteString(w, `{"number":7,"state":"closed","title":"Verifier attestation","user":{"login":"verifier","id":42}}`)
		case r.URL.Path == "/repos/"+ciRepo+"/issues/7/timeline":
			_, _ = io.WriteString(w, `[{"event":"labeled","label":{"name":"dispatched-tier:strong"},"actor":{"login":"dispatcher","id":43}}]`)
		case strings.HasPrefix(r.URL.Path, "/repos/"+ciRepo+"/issues"):
			if r.URL.Query().Get("page") != "1" {
				_, _ = io.WriteString(w, `[]`)
				return
			}
			_, _ = io.WriteString(w, ciIssueBody)
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
		}
	}))
	t.Cleanup(s.Server.Close)
	return s
}

func (s *recSrv) seen() []seenReq {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]seenReq(nil), s.reqs...)
}

// custodyCalls counts the custody seams. Under the CI transport both must stay at zero.
type custodyCalls struct{ role, mint atomic.Int64 } // the reads of one run call them side by side

// ciSetup puts the process into a CI job for ciRepo with the opt-in token present, points the CI
// backend at srv, resolves ciRepo and ciOtherRepo to GitHub, and swaps the custody seams for
// counters. It returns the counters; everything is restored on cleanup.
func ciSetup(t *testing.T, srv *recSrv) *custodyCalls {
	t.Helper()
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_RUN_ID", "9001")
	t.Setenv("GITHUB_REPOSITORY", ciRepo)
	t.Setenv("GITHUB_EVENT_NAME", "push")
	t.Setenv(ciTokenEnv, ciTestToken)
	t.Setenv("GH_TOKEN", ambientTestToken)
	t.Setenv("GITHUB_TOKEN", ambientTestToken)
	t.Setenv(deskkit.EnvRepoForges, ciRepo+"=github,"+ciOtherRepo+"=github")
	deskkit.SetToolClass(deskkit.ClassCI)
	t.Cleanup(func() { deskkit.SetToolClass(deskkit.ClassWrite) })
	defer deskkit.ReloadConfig()
	t.Cleanup(deskkit.SetCITokenAPIBaseForTest(srv.URL))
	// The custody backend too: a run without the opt-in reaches custody, and its reads must land on
	// this test's server where they are observed, never on the default host.
	prevBase := forgeAPIBase
	forgeAPIBase = srv.URL
	t.Cleanup(func() { forgeAPIBase = prevBase })

	c := &custodyCalls{}
	prevRole, prevMint := sessionRoleFn, mintTokenFn
	sessionRoleFn = func(string) (string, string, error) { c.role.Add(1); return "worker-desk", "", nil }
	mintTokenFn = func(string, string) (string, string, error) { c.mint.Add(1); return testToken, "", nil }
	t.Cleanup(func() { sessionRoleFn, mintTokenFn = prevRole, prevMint })
	return c
}

// runCI runs the verb capturing stdout and stderr both, and checks every run for a token leak:
// it is the one place a test in this file calls run, so no envelope, partial reason, refusal or
// log line of any run escapes the check (TestCIRunsCheckForTokenLeak pins that).
func runCI(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errb strings.Builder
	code = run(args, &out, &errb)
	stdout, stderr = out.String(), errb.String()
	assertNoTokenLeak(t, strings.Join(args, " "), stdout+"\n"+stderr)
	return stdout, stderr, code
}

// ambientTestToken is the value ciSetup puts in GH_TOKEN and GITHUB_TOKEN; it must never be used.
const ambientTestToken = "gh" + "s_ambient_not_used_tok"

// assertNoTokenLeak fails if any token this file plants (the CI token, the minted custody token,
// the ambient decoys, or whatever the CI variable holds right now) appears in output.
func assertNoTokenLeak(t *testing.T, what, output string, extra ...string) {
	t.Helper()
	toks := append([]string{ciTestToken, testToken, ambientTestToken}, extra...)
	if v := os.Getenv(ciTokenEnv); v != "" && v != ciTestToken {
		toks = append(toks, v)
	}
	for _, tok := range toks {
		if strings.Contains(output, tok) {
			t.Errorf("%s: a token (%d bytes, prefix %q) appears in the output", what, len(tok), tok[:3])
		}
	}
}

func wantRefusal(t *testing.T, name, layer string, code int, stdout, stderr string, srv *recSrv) {
	t.Helper()
	if code != deskkit.ExitRefused {
		t.Errorf("%s: exit=%d, want %d; stderr=%s", name, code, deskkit.ExitRefused, stderr)
	}
	if !strings.Contains(stderr, "refused [ci-transport:"+layer+"]") {
		t.Errorf("%s: stderr lacks the [ci-transport:%s] tag: %s", name, layer, stderr)
	}
	if strings.TrimSpace(stdout) != "" {
		t.Errorf("%s: a refused run wrote to stdout: %s", name, stdout)
	}
	if n := len(srv.seen()); n != 0 {
		t.Errorf("%s: a refused run made %d forge requests, want 0", name, n)
	}
	if strings.Contains(stderr, ciTestToken) || strings.Contains(stdout, ciTestToken) {
		t.Errorf("%s: the token appears in the output", name)
	}
}

// The happy path: flag + CI + token reads the job's own repo with the handed token.
func TestCITransportReadsOwnRepository(t *testing.T) {
	srv := newRecSrv(t)
	c := ciSetup(t, srv)
	stdout, stderr, code := runCI(t, "issues", "--repo", ciRepo, "--ci-workflow-token")
	if code != deskkit.ExitOK {
		t.Fatalf("exit=%d; stderr=%s", code, stderr)
	}
	var env Envelope
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("envelope: %v", err)
	}
	if len(env.Repos) != 1 || env.Repos[0].Repo != ciRepo || len(env.Repos[0].Issues) != 1 {
		t.Fatalf("repos=%+v", env.Repos)
	}
	reqs := srv.seen()
	if len(reqs) == 0 {
		t.Fatal("no request reached the server: the success path proves nothing")
	}
	for _, r := range reqs {
		if r.auth != "Bearer "+ciTestToken && r.auth != "token "+ciTestToken {
			t.Errorf("request %s carried Authorization %q, want the CI token", r.path, r.auth)
		}
	}
	if c.role.Load() != 0 || c.mint.Load() != 0 {
		t.Errorf("custody seams called under the CI transport: role=%d mint=%d, want 0/0", c.role.Load(), c.mint.Load())
	}
}

// Layer: opt-in. A set token without the flag is ignored, loudly, and the custody path runs.
func TestCITransportRefusedWithoutFlag(t *testing.T) {
	srv := newRecSrv(t)
	c := ciSetup(t, srv)
	stdout, stderr, code := runCI(t, "issues", "--repo", ciRepo)
	// The custody path runs: it resolves the role and mints (stubbed), and never uses the CI token.
	if code != deskkit.ExitOK {
		t.Fatalf("the custody run without the flag: exit=%d, want %d; stderr=%s", code, deskkit.ExitOK, stderr)
	}
	if c.role.Load() == 0 || c.mint.Load() == 0 {
		t.Errorf("the custody path did not run: role=%d mint=%d (exit %d; %s)", c.role.Load(), c.mint.Load(), code, stderr)
	}
	var env Envelope
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("envelope: %v", err)
	}
	if len(env.Repos) != 1 || env.Repos[0].Repo != ciRepo || len(env.Repos[0].Issues) != 1 || len(env.Partial) != 0 {
		t.Errorf("the custody read did not answer from this test's server: repos=%+v partial=%+v", env.Repos, env.Partial)
	}
	if env.Identity == nil || env.Identity.Transport != transportCustody {
		t.Errorf("identity = %+v, want the custody transport", env.Identity)
	}
	if !strings.Contains(stderr, ciTokenEnv+" is set but ignored") {
		t.Errorf("stderr lacks the one line naming the ignored variable: %s", stderr)
	}
	if strings.Contains(stderr, ciTestToken) {
		t.Error("the ignored line carries the token value")
	}
	// The header assertion below must have requests to look at: the custody read reached this
	// test's server, carrying the minted token.
	reqs := srv.seen()
	if len(reqs) == 0 {
		t.Fatal("no request reached the test server: the header assertion below would pass over nothing")
	}
	sawMinted := false
	for _, r := range reqs {
		if strings.Contains(r.auth, testToken) {
			sawMinted = true
		}
		if strings.Contains(r.auth, ciTestToken) {
			t.Errorf("the CI token was sent without the opt-in flag (%s)", r.path)
		}
	}
	if !sawMinted {
		t.Errorf("the server never saw the minted custody token over %d requests", len(reqs))
	}
	if strings.Contains(stderr, "ci-transport") && strings.Contains(stderr, "refused") {
		t.Errorf("the CI gate refused a run that never opted in: %s", stderr)
	}
}

// Layer: outside-ci. Each environment weakness refuses on its own, the others satisfied.
func TestCITransportRefusedOutsideCI(t *testing.T) {
	cases := []struct {
		name, key, val string
		layer          string
	}{
		{"actions unset", "GITHUB_ACTIONS", "", layerOutsideCI},
		{"actions false", "GITHUB_ACTIONS", "false", layerOutsideCI},
		{"run id empty", "GITHUB_RUN_ID", "", layerOutsideCI},
		{"run id not numeric", "GITHUB_RUN_ID", "abc", layerOutsideCI},
		{"repository empty", "GITHUB_REPOSITORY", "", layerOutsideCI},
		{"repository malformed", "GITHUB_REPOSITORY", "noslash", layerOutsideCI},
		{"repository bad charset", "GITHUB_REPOSITORY", "example-org/a?x", layerOutsideCI},
		{"repository dot-segment", "GITHUB_REPOSITORY", "example-org/..", layerOutsideCI},
		{"fork-triggered event", "GITHUB_EVENT_NAME", "pull_request_target", layerEvent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newRecSrv(t)
			c := ciSetup(t, srv)
			t.Setenv(tc.key, tc.val)
			stdout, stderr, code := runCI(t, "issues", "--repo", ciRepo, "--ci-workflow-token")
			wantRefusal(t, tc.name, tc.layer, code, stdout, stderr, srv)
			if c.role.Load() != 0 || c.mint.Load() != 0 {
				t.Errorf("custody seams called on a refused CI run: %+v", c)
			}
		})
	}
}

// ciAddress is a full, well-formed command line for a kind on repo, so that the layer under test is
// the only one that can refuse it.
func ciAddress(kind, repo string) []string {
	switch {
	case kind == "issue-list":
		return []string{kind, "--repo", repo, "--state", "all", "--label", "verify-gate"}
	case kind == "changes":
		return []string{kind, "--repo", repo, "--state", "merged"}
	case kind == "commit-changes", kind == "commit":
		return []string{kind, "--repo", repo, "--sha", strings.Repeat("a", 40)}
	case repoKinds[kind]:
		return []string{kind, "--repo", repo}
	case changeKinds[kind] && !issueKinds[kind]:
		return []string{kind, "--change", repo + "#7"}
	}
	return []string{kind, "--issue", repo + "#7"}
}

// Layer: kind. Every kind absent from ciTransportKinds is refused even though readKinds serves it.
func TestCITransportRefusesUnlistedKind(t *testing.T) {
	// A kind added to readKinds but not to ciTransportKinds is refused (the closed-set property).
	readKinds["zz-test-only"] = "test-only kind absent from ciTransportKinds"
	defer delete(readKinds, "zz-test-only")
	srv := newRecSrv(t)
	ciSetup(t, srv)
	refused := 0
	for _, k := range sortedKinds() {
		if ciTransportKinds[k] {
			continue
		}
		refused++
		args := ciAddress(k, ciRepo)
		if k == "zz-test-only" {
			args = []string{k, "--repo", ciRepo}
		}
		stdout, stderr, code := runCI(t, append(args, "--ci-workflow-token")...)
		wantRefusal(t, k, layerKind, code, stdout, stderr, srv)
	}
	if refused < 2 {
		t.Fatalf("only %d kinds were tried", refused)
	}
}

// Every ciTransportKinds entry is a real read kind, and the set is explicitly pinned.
// Adding a kind requires a reviewed change to this test as well.
func TestCITransportKindsAreReads(t *testing.T) {
	const want = "change,change-commits,change-record,change-trust,changes,comments,commit,issue,issue-list,issue-record,issue-states,issues,label-events,reviews,trust"
	if got := strings.Join(sortedCIKinds(), ","); got != want || len(ciTransportKinds) != 15 {
		t.Errorf("ciTransportKinds = %v, want exactly %s", ciTransportKinds, want)
	}
	for k := range ciTransportKinds {
		if _, ok := readKinds[k]; !ok {
			t.Errorf("ciTransportKinds names %q, which is not a readKinds kind", k)
		}
	}
}

// wireReq is one request as the forge saw it: enough to tell a read of one repository from
// anything else.
type wireReq struct{ method, path, auth, query, owner, name string }

// ciWire maps every served kind to the forge's answer and to the proof that the answer arrived.
// A kind that is added to ciTransportKinds without a row here fails the test below.
var ciWire = map[string]struct{ path, body, want string }{
	"change-commits": {"/repos/" + ciRepo + "/pulls/7/commits", `[{"sha":"0123456789abcdef0123456789abcdef01234567","author":` + someApp + `,"committer":` + webFlow + `,` + signed + `}]`, `"web-flow"`},
	"issues":         {"/repos/" + ciRepo + "/issues", ciIssueBody, `"number": 11`},
	"issue":          {"/repos/" + ciRepo + "/issues/7", `{"number":7,"state":"closed","title":"a card","user":{"login":"verifier","id":42}}`, `"a card"`},
	"label-events":   {"/repos/" + ciRepo + "/issues/7/timeline", `[{"event":"labeled","label":{"name":"some-label"},"actor":{"login":"dispatcher","id":43}}]`, `"some-label"`},
	"trust":          {"/graphql", ciTrustBody, `"bodyEditedAt": "2026-09-01T10:00:00Z"`},
	"comments": {"/graphql", `{"data":{"repository":{"issue":{"comments":{"pageInfo":{"hasNextPage":false},"nodes":[
	  {"databaseId":5,"body":"a remark","createdAt":"2026-09-02T00:00:00Z","updatedAt":"2026-09-02T00:00:00Z",
	   "author":{"login":"authority","__typename":"User","databaseId":100001}}]}}}}}`, `"a remark"`},
	"issue-list": {"/graphql", `{"data":{"repository":{"issues":{"pageInfo":{"hasNextPage":false},"nodes":[
	  {"number":8,"title":"a sign-off card","state":"CLOSED","createdAt":"2026-09-01T00:00:00Z","closedAt":"2026-09-02T00:00:00Z",
	   "labels":{"pageInfo":{"hasNextPage":false},"nodes":[{"name":"verify-gate"}]}}]}}}}`, `"a sign-off card"`},
	"issue-states": {"/graphql", `{"data":{"repository":{"issue":{"timelineItems":{"pageInfo":{"hasNextPage":false},"nodes":[
	  {"__typename":"ClosedEvent","createdAt":"2026-09-02T00:00:00Z","stateReason":"COMPLETED","closer":null,
	   "actor":{"login":"authority","__typename":"User","databaseId":100001}}]},
	  "closedByPullRequestsReferences":{"pageInfo":{"hasNextPage":false},"nodes":[]}}}}}`, `"kind": "closed"`},
	"changes": {"/graphql", `{"data":{"repository":{"pullRequests":{"pageInfo":{"hasNextPage":false},"nodes":[
	  {"number":9,"state":"MERGED","title":"a merged change","mergedAt":"2026-09-02T00:00:00Z","isCrossRepository":false}]}}}}`, `"a merged change"`},
	"change":  {"/repos/" + ciRepo + "/pulls/7", `{"number":7,"state":"closed","title":"one change","merged":true,"merge_commit_sha":"abc","head":{"sha":"def"},"user":{"login":"worker","id":44}}`, `"mergeCommitSha": "abc"`},
	"commit":  {"/repos/" + ciRepo + "/commits/" + strings.Repeat("a", 40), `{"sha":"` + strings.Repeat("a", 40) + `",` + `"author":` + someApp + `,"committer":` + webFlow + `,` + signed + `}`, `"web-flow"`},
	"reviews": {"/repos/" + ciRepo + "/pulls/7/reviews", `[{"id":1,"state":"APPROVED","commit_id":"def","submitted_at":"2026-09-02T00:00:00Z","user":{"login":"reviewer","id":45}}]`, `"APPROVED"`},
	"change-trust": {"/graphql", `{"data":{"repository":{"pullRequest":{"lastEditedAt":"2026-09-03T00:00:00Z",
	  "comments":{"pageInfo":{"hasNextPage":false},"nodes":[]},"reviews":{"pageInfo":{"hasNextPage":false},"nodes":[]},
	  "reviewThreads":{"pageInfo":{"hasNextPage":false},"nodes":[]}}}}}`, `"bodyEditedAt": "2026-09-03T00:00:00Z"`},
	"issue-record": {"/graphql", `{"data":{"repository":{"nameWithOwner":"` + ciRepo + `","a0":{"number":7,"repository":{"nameWithOwner":"` + ciRepo + `"},"state":"OPEN","title":"one issue","lastEditedAt":null,
	  "author":{"login":"authority","__typename":"User","databaseId":100001},"labels":{"pageInfo":{"hasNextPage":false},"nodes":[]},"closes":{"pageInfo":{"hasNextPage":false},"nodes":[]},
	  "comments":{"pageInfo":{"hasNextPage":false},"nodes":[]},"timelineItems":{"pageInfo":{"hasNextPage":false},"nodes":[]},"marks":{"pageInfo":{"hasNextPage":false},"nodes":[]},
	  "closedByPullRequestsReferences":{"pageInfo":{"hasNextPage":false},"nodes":[]}}}}}`, `"one issue"`},
	"change-record": {"/graphql", `{"data":{"repository":{"nameWithOwner":"` + ciRepo + `","a0":{"number":7,"repository":{"nameWithOwner":"` + ciRepo + `"},"state":"OPEN","isDraft":false,"merged":false,"changedFiles":1,
	  "headRefOid":"def","title":"one change","lastEditedAt":null,"author":{"login":"authority","__typename":"User","databaseId":100001},
	  "comments":{"pageInfo":{"hasNextPage":false},"nodes":[]},"reviews":{"pageInfo":{"hasNextPage":false},"nodes":[]}}}}}`, `"one change"`},
}

func newWireSrv(t *testing.T, kind string) (*recSrv, func() []wireReq) {
	t.Helper()
	var mu sync.Mutex
	var got []wireReq
	s := &recSrv{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &in)
		q := wireReq{method: r.Method, path: r.URL.Path, auth: r.Header.Get("Authorization"), query: in.Query}
		q.owner, _ = in.Variables["owner"].(string)
		q.name, _ = in.Variables["name"].(string)
		mu.Lock()
		got = append(got, q)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		// The second request of a kind that makes two.
		if second := map[string]string{"commit /pulls": `[]`, "change-commits ": `{"number":7,"commits":1}`}[kind+" "+strings.TrimPrefix(r.URL.Path, strings.TrimSuffix(ciWire[kind].path, "/commits"))]; second != "" {
			_, _ = io.WriteString(w, second)
			return
		}
		if r.URL.Path != ciWire[kind].path {
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, ciWire[kind].body)
	}))
	t.Cleanup(s.Close)
	return s, func() []wireReq { mu.Lock(); defer mu.Unlock(); return append([]wireReq(nil), got...) }
}

// Every served kind answers with the CI token alone, asks the forge for nothing but reads of the
// job's own repository, sends nothing for another repository, and stays on the custody path
// without the flag.
func TestCITransportServesEachKindAsARead(t *testing.T) {
	for _, kind := range sortedCIKinds() {
		t.Run(kind, func(t *testing.T) {
			if ciWire[kind].path == "" {
				t.Fatal("this kind is served and has no row in ciWire")
			}
			srv, seen := newWireSrv(t, kind)
			custody := ciSetup(t, srv)
			stdout, stderr, code := runCI(t, append(ciAddress(kind, ciRepo), "--ci-workflow-token")...)
			if code != deskkit.ExitOK || !strings.Contains(stdout, ciWire[kind].want) || !strings.Contains(stdout, `"partial": []`) {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
			}
			reqs := seen()
			if len(reqs) == 0 {
				t.Fatal("no request reached the forge")
			}
			for _, r := range reqs {
				graph := r.path == "/graphql" && r.method == http.MethodPost && regexp.MustCompile(`^(fragment item on \w+\{[^$]*\} )?query\(`).MatchString(strings.TrimSpace(r.query)) &&
					!strings.Contains(r.query, "mutation") && r.owner+"/"+r.name == ciRepo
				if !graph && (r.method != http.MethodGet || !strings.HasPrefix(r.path, "/repos/"+ciRepo+"/")) {
					t.Errorf("not a read of the job's repository: %+v", r)
				}
				if !strings.HasSuffix(r.auth, " "+ciTestToken) {
					t.Errorf("%s was not asked with the job's token", r.path)
				}
			}
			if custody.role.Load() != 0 || custody.mint.Load() != 0 {
				t.Errorf("the CI read used custody: %+v", custody)
			}

			before := len(reqs)
			stdout, stderr, code = runCI(t, append(ciAddress(kind, ciOtherRepo), "--ci-workflow-token")...)
			if repoKinds[kind] {
				if code != deskkit.ExitUnverifiable || !strings.Contains(stdout, "only the job's own repository") {
					t.Errorf("another repository: exit=%d stdout=%s", code, stdout)
				}
			} else if code != deskkit.ExitRefused || !strings.Contains(stderr, "[ci-transport:"+layerRepository+"]") {
				t.Errorf("another repository: exit=%d stderr=%s", code, stderr)
			}
			if n := len(seen()); n != before {
				t.Errorf("another repository was asked for: %+v", seen()[before:])
			}

			sessionRoleFn = func(string) (string, string, error) {
				return "", "", deskkit.Refused("no role in this session")
			}
			stdout, _, code = runCI(t, ciAddress(kind, ciRepo)...)
			if code == deskkit.ExitOK || strings.Contains(stdout, ciWire[kind].want) || len(seen()) != before {
				t.Errorf("without the flag: exit=%d stdout=%s, %d more requests", code, stdout, len(seen())-before)
			}
		})
	}
}

// Layer: token-shape, at the verb and at the constructor.
func TestCITransportRefusesNonInstallationToken(t *testing.T) {
	for _, tok := range []string{"gh" + "p_personalaccesstoken0000", "gi" + "thub_pat_fine0000", "gh" + "o_oauth0000", "ghu_usertouser0000", "unprefixed0000"} {
		srv := newRecSrv(t)
		ciSetup(t, srv)
		t.Setenv(ciTokenEnv, tok)
		stdout, stderr, code := runCI(t, "issues", "--repo", ciRepo, "--ci-workflow-token")
		wantRefusal(t, tok[:4], layerTokenShape, code, stdout, stderr, srv)
		if strings.Contains(stderr, tok) {
			t.Errorf("%s: the refusal carries the token", tok[:4])
		}
	}
	// With the verb bypassed: the constructor re-checks.
	srv := newRecSrv(t)
	ciSetup(t, srv)
	fr := deskkit.ForgeRepo{Owner: "example-org", Name: "alpha"}
	if _, _, err := deskkit.ReadOnlyForgeForCIToken(fr, ciRepo, "gh"+"p_personalaccesstoken0000"); err == nil || !deskkit.IsRefused(err) {
		t.Errorf("constructor accepted a personal token: %v", err)
	}
	if n := len(srv.seen()); n != 0 {
		t.Errorf("constructor refusal made %d requests", n)
	}
}

// Layer: repository. Other repos never get the token; per-item kinds refuse outright.
func TestCITransportBindsJobRepository(t *testing.T) {
	srv := newRecSrv(t)
	ciSetup(t, srv)
	stdout, stderr, code := runCI(t, "issues", "--repo", ciRepo, "--repo", ciOtherRepo, "--ci-workflow-token")
	if code != deskkit.ExitOK {
		t.Fatalf("exit=%d; stderr=%s", code, stderr)
	}
	var env Envelope
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatal(err)
	}
	if len(env.Repos) != 1 || env.Repos[0].Repo != ciRepo {
		t.Errorf("repos=%+v, want only %s", env.Repos, ciRepo)
	}
	if len(env.Partial) != 1 || env.Partial[0].Repo != ciOtherRepo || !strings.Contains(env.Partial[0].Reason, "only the job's own repository") {
		t.Errorf("partial=%+v, want %s with the binding reason", env.Partial, ciOtherRepo)
	}
	for _, r := range srv.seen() {
		if strings.Contains(r.path, "beta") {
			t.Errorf("the server saw a request for the other repository: %s", r.path)
		}
	}
	// This run's envelope carries a partial entry: its reason, like every other byte of stdout and
	// stderr, must not carry the token (runCI checks too; this run is the one with a partial).
	if strings.Contains(stdout, ciTestToken) || strings.Contains(stderr, ciTestToken) {
		t.Errorf("the token appears in the output of the run with a partial entry")
	}

	srv2 := newRecSrv(t)
	ciSetup(t, srv2)
	stdout, stderr, code = runCI(t, "trust", "--issue", ciOtherRepo+"#7", "--ci-workflow-token")
	wantRefusal(t, "trust other repo", layerRepository, code, stdout, stderr, srv2)

	// With the verb bypassed: the constructor re-checks the binding.
	fr := deskkit.ForgeRepo{Owner: "example-org", Name: "beta"}
	if _, _, err := deskkit.ReadOnlyForgeForCIToken(fr, ciRepo, ciTestToken); err == nil || !deskkit.IsRefused(err) {
		t.Errorf("constructor built a backend for another repository: %v", err)
	}
}

// Each check of the repository refuses alone: here the ones behind it cannot be what refuses.
func TestEachRepositoryCheckStandsAlone(t *testing.T) {
	srv := newRecSrv(t)
	ciSetup(t, srv)
	// The constructor would refuse this token first, and as a refusal.
	f, _, err := ciForgeFor(ciOtherRepo, &ciTransport{token: "no installation token", repository: ciRepo})
	if f != nil || deskkit.ExitCodeOf(err) != deskkit.ExitUnverifiable || !strings.Contains(err.Error(), "only the job's own repository") {
		t.Errorf("deskread's own check: %v", err)
	}
	fr := deskkit.ForgeRepo{Owner: "example-org", Name: "beta"}
	if f, _, err := deskkit.ReadOnlyForgeForCIToken(fr, ciRepo, ciTestToken); f != nil || !deskkit.IsRefused(err) {
		t.Errorf("the constructor's check: %v", err)
	}
	o := readOpts{ciT: &ciTransport{repository: ciRepo}, items: []issueTarget{{Repo: ciRepo, Number: 1}, {Repo: ciOtherRepo, Number: 2}}}
	if layer, _ := ciGateTargets("issue", o); layer != layerRepository {
		t.Errorf("the check of the items: %q", layer)
	}
	own, _, err := ciForgeFor(ciRepo, &ciTransport{token: ciTestToken, repository: ciRepo})
	if err != nil {
		t.Fatal(err)
	}
	for n, read := range deskkit.ReadItems(own, fr, deskkit.ItemIssue, []int{1, 2}) {
		if !deskkit.IsRefused(read.Err) {
			t.Errorf("the batch's check: #%d: %v", n, read.Err)
		}
	}
	if n := len(srv.seen()); n != 0 {
		t.Errorf("%d requests were sent for another repository", n)
	}
}

// What this tool holds in a CI job cannot write, whatever a later line of it calls.
func TestCITransportCannotWrite(t *testing.T) {
	srv := newRecSrv(t)
	ciSetup(t, srv)
	f, fr, err := forgeForRun(ciRepo, readOpts{ciT: &ciTransport{token: ciTestToken, repository: ciRepo}})
	if err != nil {
		t.Fatal(err)
	}
	_, labels := f.ApplyLabels(fr, 7, deskkit.LabelChange{Remove: []string{"question"}})
	for what, err := range map[string]error{"labels": labels, "edit": f.EditComment(fr, "node", "text")} {
		if !deskkit.IsRefused(err) || !strings.Contains(err.Error(), "read-only") {
			t.Errorf("%s: %v", what, err)
		}
	}
	if n := len(srv.seen()); n != 0 {
		t.Errorf("%d requests were sent", n)
	}
}

func TestCITransportReadsAttestationHistory(t *testing.T) {
	for _, kind := range []string{"issue", "label-events"} {
		t.Run(kind, func(t *testing.T) {
			srv := newRecSrv(t)
			custody := ciSetup(t, srv)
			stdout, stderr, code := runCI(t, kind, "--issue", ciRepo+"#7", "--ci-workflow-token")
			if code != deskkit.ExitOK {
				t.Fatalf("exit=%d; stderr=%s", code, stderr)
			}
			var env ItemEnvelope
			if err := json.Unmarshal([]byte(stdout), &env); err != nil {
				t.Fatal(err)
			}
			if len(env.Partial) != 0 || len(env.Items) != 1 {
				t.Fatalf("items=%+v partial=%+v", env.Items, env.Partial)
			}
			item := env.Items[0]
			path := "/repos/" + ciRepo + "/issues/7"
			if kind == "issue" {
				if item.Issue == nil || item.Issue.State != "closed" || item.Issue.Author == nil || item.Issue.Author.ID != 42 {
					t.Fatalf("missing closed issue with author: %+v", item.Issue)
				}
			} else {
				path += "/timeline"
				if item.LabelEvents == nil || !item.LabelEvents.Complete || len(item.LabelEvents.Events) != 1 || item.LabelEvents.Events[0].ActorID != 43 {
					t.Fatalf("missing complete label history with actor: %+v", item.LabelEvents)
				}
			}
			reqs := srv.seen()
			if len(reqs) != 1 || reqs[0].path != path || reqs[0].auth != "token "+ciTestToken {
				t.Fatal("expected one request to the attestation endpoint using the CI token")
			}
			if custody.role.Load() != 0 || custody.mint.Load() != 0 {
				t.Fatalf("CI read used custody: %+v", custody)
			}
		})
		t.Run(kind+" foreign repository", func(t *testing.T) {
			srv := newRecSrv(t)
			ciSetup(t, srv)
			stdout, stderr, code := runCI(t, kind, "--issue", ciOtherRepo+"#7", "--ci-workflow-token")
			wantRefusal(t, kind, layerRepository, code, stdout, stderr, srv)
		})
	}
}

// The comments kind over the CI transport reads the thread on the target the address flag names:
// the decorator hands the target kind through, so the item is read rather than landing in partial.
func TestCITransportServesComments(t *testing.T) {
	srv := newRecSrv(t)
	ciSetup(t, srv)
	stdout, stderr, code := runCI(t, "comments", "--issue", ciRepo+"#7", "--ci-workflow-token")
	if code != deskkit.ExitOK {
		t.Fatalf("exit=%d; stderr=%s", code, stderr)
	}
	var ie ItemEnvelope
	if err := json.Unmarshal([]byte(stdout), &ie); err != nil {
		t.Fatalf("envelope: %v", err)
	}
	if len(ie.Partial) != 0 || len(ie.Items) != 1 || ie.Items[0].Comments == nil || len(*ie.Items[0].Comments) != 1 ||
		(*ie.Items[0].Comments)[0].AuthorLogin != "authority" {
		t.Fatalf("comments over the CI transport: items=%+v partial=%+v", ie.Items, ie.Partial)
	}
	reqs := srv.seen()
	if len(reqs) == 0 {
		t.Fatal("no request reached the server")
	}
	for _, r := range reqs {
		if r.auth != "Bearer "+ciTestToken && r.auth != "token "+ciTestToken {
			t.Errorf("request %s did not carry the CI token", r.path)
		}
	}
}

// The per-item repository binding compares owner/name case-insensitively, as GitHub does: the
// job's own repository spelled in another case is not refused as "another repository".
func TestCIPerItemRepoCaseFold(t *testing.T) {
	srv := newRecSrv(t)
	ciSetup(t, srv)
	_, stderr, code := runCI(t, "trust", "--issue", strings.ToUpper(ciRepo)+"#7", "--ci-workflow-token")
	if code == deskkit.ExitRefused || strings.Contains(stderr, "[ci-transport:"+layerRepository+"]") {
		t.Errorf("the job's own repository in upper case was refused as another repository: exit=%d %s", code, stderr)
	}
}

// Layer: no-token. The flag alone is not enough; ambient tokens never substitute.
func TestCITransportFlagWithoutTokenRefused(t *testing.T) {
	srv := newRecSrv(t)
	c := ciSetup(t, srv)
	t.Setenv(ciTokenEnv, "")
	stdout, stderr, code := runCI(t, "issues", "--repo", ciRepo, "--ci-workflow-token")
	wantRefusal(t, "no token", layerNoToken, code, stdout, stderr, srv)
	if c.role.Load() != 0 || c.mint.Load() != 0 {
		t.Errorf("flag without token fell back to custody: %+v", c)
	}
}

// The custody path is unchanged: same seams called once, same bytes minus the additive identity.
func TestCustodyPathUnchangedByCITransport(t *testing.T) {
	srv := newRecSrv(t)
	c := ciSetup(t, srv)
	t.Setenv(ciTokenEnv, "")

	stdout, stderr, code := runCI(t, "issues", "--repo", ciRepo)
	if code != deskkit.ExitOK {
		t.Fatalf("exit=%d; stderr=%s", code, stderr)
	}
	if c.role.Load() != 1 || c.mint.Load() != 1 {
		t.Errorf("custody seams called role=%d mint=%d, want exactly 1/1", c.role.Load(), c.mint.Load())
	}
	saw := false
	for _, r := range srv.seen() {
		if strings.Contains(r.auth, testToken) {
			saw = true
		}
	}
	if !saw {
		t.Errorf("the server did not see the minted token: %+v", srv.seen())
	}
	if strings.Contains(stdout, testToken) || strings.Contains(stderr, testToken) {
		t.Error("the minted custody token appears in the output")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &m); err != nil {
		t.Fatal(err)
	}
	id, ok := m["identity"]
	if !ok {
		t.Fatal("custody envelope lacks the identity record")
	}
	if string(compact(t, id)) != `{"role":"worker-desk","transport":"app-custody"}` {
		t.Errorf("custody identity = %s", id)
	}
	delete(m, "identity")
	delete(m, "usage")
	got, _ := json.Marshal(m)
	const golden = `{"kind":"issues","partial":[],"repos":[{"issues":[{"authorId":42,"authorLogin":"someone","createdAt":"2026-09-01T00:00:00Z","labels":["question"],"number":11,"state":"open","title":"first","url":"https://example.test/example-org/alpha/issues/11"}],"repo":"example-org/alpha"}],"schema":1}`
	var gm, wm any
	_ = json.Unmarshal(got, &gm)
	_ = json.Unmarshal([]byte(golden), &wm)
	g, _ := json.Marshal(gm)
	w, _ := json.Marshal(wm)
	if string(g) != string(w) {
		t.Errorf("the custody envelope minus identity moved:\n got %s\nwant %s", g, w)
	}
}

func compact(t *testing.T, raw json.RawMessage) []byte {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	return b
}

// The envelope and stderr name the transport and never carry the token.
func TestCITransportRecordsIdentityNotToken(t *testing.T) {
	srv := newRecSrv(t)
	ciSetup(t, srv)
	stdout, stderr, code := runCI(t, "issues", "--repo", ciRepo, "--ci-workflow-token")
	if code != deskkit.ExitOK {
		t.Fatalf("exit=%d; %s", code, stderr)
	}
	var env Envelope
	_ = json.Unmarshal([]byte(stdout), &env)
	if env.Identity == nil || env.Identity.Transport != "ci-workflow-token" || env.Identity.Repository != ciRepo || env.Identity.RunID != "9001" || env.Identity.Role != "" {
		t.Errorf("CI identity = %+v", env.Identity)
	}
	if !strings.Contains(stderr, "transport=ci-workflow-token") {
		t.Errorf("stderr does not name the transport: %s", stderr)
	}
	for _, tok := range []string{ciTestToken, ambientTestToken} {
		if strings.Contains(stdout, tok) || strings.Contains(stderr, tok) {
			t.Errorf("a token appears in the output")
		}
	}
	// Per-item kind too.
	stdout, stderr, code = runCI(t, "trust", "--issue", ciRepo+"#7", "--ci-workflow-token")
	if code != deskkit.ExitOK {
		t.Fatalf("trust exit=%d; %s", code, stderr)
	}
	var ie ItemEnvelope
	_ = json.Unmarshal([]byte(stdout), &ie)
	if ie.Identity == nil || ie.Identity.Transport != "ci-workflow-token" || ie.Identity.RunID != "9001" {
		t.Errorf("CI per-item identity = %+v", ie.Identity)
	}
	if strings.Contains(stdout, ciTestToken) || strings.Contains(stderr, ciTestToken) {
		t.Error("the token appears in the per-item output")
	}
}

// toolClassFor: ClassCI only with the flag as a real flag, in CI. The class is what the process
// startup sets, from the value the command tree parsed; a line the tree refuses never reaches the
// startup at all, so it never picks a class (desktools-v2/45 moved this from a second argv scan).
func TestCITransportToolClass(t *testing.T) {
	cases := []struct {
		name    string
		ci      bool
		args    []string
		want    deskkit.ToolClass
		started bool
	}{
		{"flag in CI", true, []string{"issues", "--repo", ciRepo, "--ci-workflow-token"}, deskkit.ClassCI, true},
		{"flag outside CI", false, []string{"issues", "--repo", ciRepo, "--ci-workflow-token"}, deskkit.ClassWrite, true},
		{"CI without flag", true, []string{"issues", "--repo", ciRepo}, deskkit.ClassWrite, true},
		{"neither", false, []string{"issues", "--repo", ciRepo}, deskkit.ClassWrite, true},
		{"flag as a flag value", true, []string{"issues", "--repo", "--ci-workflow-token"}, deskkit.ClassWrite, false},
		{"malformed line", true, []string{"issues", "--ci-workflow-token", "--bogus"}, deskkit.ClassWrite, false},
		{"kind only", true, []string{"issues"}, deskkit.ClassWrite, true},
	}
	prev := readFn
	readFn = func(string, readOpts, io.Writer, io.Writer) int { return deskkit.ExitOK }
	t.Cleanup(func() { readFn = prev })
	for _, tc := range cases {
		if tc.ci {
			t.Setenv("GITHUB_ACTIONS", "true")
		} else {
			t.Setenv("GITHUB_ACTIONS", "")
		}
		got, started := deskkit.ClassWrite, false
		var out, errb strings.Builder
		execute(tc.args, &out, &errb, func(_ io.Writer, ci bool) int {
			got, started = toolClassFor(ci), true
			return deskkit.ExitOK
		})
		assertNoTokenLeak(t, tc.name, out.String()+errb.String())
		if started != tc.started || got != tc.want {
			t.Errorf("%s: startup ran=%v class=%v, want ran=%v class=%v", tc.name, started, got, tc.started, tc.want)
		}
	}
}

// The real binary: with an empty config home, the flag activates the CI roster class (env), and the
// refusal is the transport's own; without the flag the same environment stays inactive.
func TestCITransportActivatesWithEnvRoster(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	binToken := "gh" + "p_not_an_install_tok"
	bin := filepath.Join(t.TempDir(), "deskread")
	if out, err := goquiet.Cmd(exec.Command("go", "build", "-o", bin, ".")).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	home := t.TempDir()
	env := []string{
		"HOME=" + home, "USERPROFILE=" + home, "XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"PATH=" + os.Getenv("PATH"), "KUBECONFIG=/dev/null",
		"GITHUB_ACTIONS=true", "GITHUB_RUN_ID=9001", "GITHUB_REPOSITORY=" + ciRepo, "GITHUB_EVENT_NAME=push",
		ciTokenEnv + "=" + binToken,
		deskkit.EnvRepoForges + "=" + ciRepo + "=github",
		deskkit.EnvTrustedBotSlugs + "=worker=assay-worker-app:300000006",
		deskkit.EnvAllowedRepos + "=" + ciRepo + ":ci:private",
		deskkit.EnvTrustedLogins + "=ada:2001",
		deskkit.EnvBlessLogin + "=ada:2001",
	}
	run1 := func(args ...string) (string, int) {
		cmd := exec.Command(bin, args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatalf("run: %v", err)
		}
		assertNoTokenLeak(t, strings.Join(args, " "), string(out), binToken)
		return string(out), code
	}
	out, code := run1("issues", "--repo", ciRepo, "--ci-workflow-token")
	if code != deskkit.ExitRefused || !strings.Contains(out, "[ci-transport:token-shape]") || strings.Contains(out, "inactive") {
		t.Errorf("with the flag: exit=%d out=%s, want exit 5 with the token-shape tag and no inactive line", code, out)
	}
	out, code = run1("issues", "--repo", ciRepo)
	if code != deskkit.ExitUnverifiable || !strings.Contains(out, "inactive") {
		t.Errorf("without the flag: exit=%d out=%s, want exit 6 with the inactive line", code, out)
	}
}

// tokenLeakUnchecked is the class guard for "a token reaches output undetected": it returns
// "<file>:<line> <func>" for every call to run, or to an exec command's CombinedOutput/Output, whose
// innermost enclosing function does not also call assertNoTokenLeak. A test that drives the verb
// any other way than through a checked helper is a run whose envelope, partial reasons and log
// lines no token check reads.
func tokenLeakUnchecked(fset *token.FileSet, f *ast.File) []string {
	var out []string
	check := func(fn ast.Node, name string, body *ast.BlockStmt) {
		if body == nil {
			return
		}
		var hazards []token.Pos
		checked := false
		ast.Inspect(body, func(n ast.Node) bool {
			if lit, ok := n.(*ast.FuncLit); ok && lit != fn {
				return false // its own function; checked on its own
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch fun := call.Fun.(type) {
			case *ast.Ident:
				if fun.Name == "run" {
					hazards = append(hazards, call.Pos())
				}
				if fun.Name == "assertNoTokenLeak" {
					checked = true
				}
			case *ast.SelectorExpr:
				if (fun.Sel.Name == "CombinedOutput" || fun.Sel.Name == "Output") && !isGoToolchainCall(fun.X) {
					hazards = append(hazards, call.Pos())
				}
			}
			return true
		})
		if checked {
			return
		}
		for _, p := range hazards {
			pos := fset.Position(p)
			out = append(out, fmt.Sprintf("%s:%d %s", filepath.Base(pos.Filename), pos.Line, name))
		}
	}
	var outer string
	ast.Inspect(f, func(n ast.Node) bool {
		switch fn := n.(type) {
		case *ast.FuncDecl:
			outer = fn.Name.Name
			check(fn, fn.Name.Name, fn.Body)
		case *ast.FuncLit:
			check(fn, outer+".func", fn.Body)
		}
		return true
	})
	sort.Strings(out)
	return out
}

// isGoToolchainCall reports whether x is exec.Command("go", ...), bare or wrapped in
// goquiet.Cmd (which only turns go telemetry off first): building the binary under test runs the
// toolchain, not the verb, and is the one exec call the guard does not count.
func isGoToolchainCall(x ast.Expr) bool {
	call, ok := x.(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if ok && sel.Sel.Name == "Cmd" && len(call.Args) == 1 {
		if pkg, isID := sel.X.(*ast.Ident); isID && pkg.Name == "goquiet" {
			return isGoToolchainCall(call.Args[0])
		}
	}
	if !ok || sel.Sel.Name != "Command" {
		return false
	}
	if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "exec" {
		return false
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	return ok && lit.Value == `"go"`
}

// TestCIRunsCheckForTokenLeak applies tokenLeakUnchecked to every test file in this package that
// handles the CI token, and to a planted fixture it must flag (the positive control: a matcher that
// stopped matching would otherwise report clean).
func TestCIRunsCheckForTokenLeak(t *testing.T) {
	files, err := filepath.Glob("*_test.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("could-not-check: no test files found (%v)", err)
	}
	scanned := 0
	for _, name := range files {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("could-not-check: %v", err)
		}
		if !strings.Contains(string(src), "ciTokenEnv") && !strings.Contains(string(src), "DESKREAD_CI_WORKFLOW_TOKEN") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatalf("could-not-check: parse %s: %v", name, err)
		}
		scanned++
		for _, off := range tokenLeakUnchecked(fset, f) {
			t.Errorf("%s drives the verb without a token-leak check; route it through runCI or call assertNoTokenLeak on its output", off)
		}
	}
	if scanned == 0 {
		t.Fatal("could-not-check: no test file handles the CI token, so the guard scanned nothing")
	}

	const planted = `package main
func TestPlanted(t *testing.T) { var a, b strings.Builder; _ = run([]string{"issues"}, &a, &b) }
func TestPlantedBin(t *testing.T) { f := func() { _, _ = exec.Command("x").CombinedOutput() }; f() }
func runChecked(t *testing.T) { var a, b strings.Builder; _ = run(nil, &a, &b); assertNoTokenLeak(t, "", "") }
func TestBuildOnly(t *testing.T) { _, _ = exec.Command("go", "build").CombinedOutput() }
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "planted_test.go", planted, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := tokenLeakUnchecked(fset, f)
	want := []string{"planted_test.go:2 TestPlanted", "planted_test.go:3 TestPlantedBin.func"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("the guard over the planted fixture reported %v, want %v", got, want)
	}
}
