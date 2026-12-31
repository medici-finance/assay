package main

// harness_test.go — the recorded-forge harness the parity and property tests share.
//
// A FIXTURE is a sequence of poll cycles; each cycle records, per repo, the forge's answer to that
// cycle's read: an open set (issues or PRs), or a failure — a non-2xx (status + message, optional
// errors[] items, optional Retry-After header), a GraphQL errors[] envelope (pr only), or a
// connection that drops before any answer. One fixture is served two ways:
//
//   - to the bash ORACLE as a stub `gh` on PATH that replays what `gh issue list` / `gh pr list`
//     would print for that answer (JSON on stdout truncated to --limit exactly as gh truncates, or
//     on stderr with exit 1 the text gh prints for the failure: `HTTP <status>: <message>` plus one
//     line per errors[] item, `GraphQL: <message>, …`, or gh's "error connecting to" notice);
//   - to the VERB as an httptest server replaying the forge API JSON the resolved GitHub client
//     reads (REST /repos/{o}/{n}/issues pages for issues, the /graphql open-changes read for PRs,
//     or the status + message the forge answers a failure with).
//
// Both record which repos they were asked for, in order, so the parity test can assert the two
// read the SAME repos in the SAME order — the stop-on-limit and cursor properties are about which
// reads happen, not only about what is printed.

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

type fixtureIssue struct {
	Number    int    `json:"number"`
	UpdatedAt string `json:"updatedAt"`
	Closed    bool   `json:"closed,omitempty"` // never served to a state=open read
	Title     string `json:"title,omitempty"`  // default "fixture issue"
	Login     string `json:"login,omitempty"`  // default "someone"
}

type fixturePR struct {
	Number           int    `json:"number"`
	HeadRefOid       string `json:"headRefOid"`
	IsDraft          bool   `json:"isDraft"`
	State            string `json:"state,omitempty"` // default OPEN
	MergeStateStatus string `json:"mergeStateStatus"`
	UpdatedAt        string `json:"updatedAt,omitempty"`
	Check            string `json:"check,omitempty"` // the conclusion of its one check run, or RUNNING
}

// node is the PR as the forge's GraphQL answer gives it.
func (p fixturePR) node() map[string]any {
	state := p.State
	if state == "" {
		state = "OPEN"
	}
	commits := []any{}
	if p.Check != "" {
		run := map[string]any{"__typename": "CheckRun", "databaseId": 11, "name": "build", "status": "COMPLETED", "conclusion": p.Check}
		if p.Check == "RUNNING" {
			run["status"], run["conclusion"] = "IN_PROGRESS", ""
		}
		commits = append(commits, map[string]any{"commit": map[string]any{"oid": p.HeadRefOid,
			"statusCheckRollup": map[string]any{"contexts": map[string]any{"nodes": []any{run}}}}})
	}
	return map[string]any{
		"number": p.Number, "title": "fixture pr", "body": "", "state": state, "isDraft": p.IsDraft,
		"createdAt": "2026-01-01T00:00:00Z", "updatedAt": p.UpdatedAt, "lastEditedAt": "", "author": map[string]any{"login": "someone", "__typename": "User"},
		"mergeStateStatus": p.MergeStateStatus, "headRefOid": p.HeadRefOid, "headRefName": "feat", "baseRefName": "main",
		"labels": map[string]any{"nodes": []any{}}, "commits": map[string]any{"nodes": commits},
	}
}

// fixtureRead is one repo's answer in one cycle. With no failure field set it is a successful read
// of Issues/PRs.
type fixtureRead struct {
	Issues []fixtureIssue `json:"issues,omitempty"`
	// PRRows (inbound only) is how many open pull requests the forge's REST issue listing serves
	// AFTER the issues. That listing returns pull requests too, and the verb's forge client drops
	// them only after a page is read, so they fill its page guard; `gh issue list` never returns
	// them, so the oracle never sees them.
	PRRows  int         `json:"prRows,omitempty"`
	PRs     []fixturePR `json:"prs,omitempty"`
	Status  int         `json:"status,omitempty"`  // a non-2xx answer
	Message string      `json:"message,omitempty"` // its JSON `message`
	// Errors are the non-2xx body's errors[] strings. go-gh — gh's own error decoder — appends
	// each to the message as its own line, so both tools see them.
	Errors []string `json:"errors,omitempty"`
	// RetryAfter sets a Retry-After header on the non-2xx. A header never reaches gh's stderr, so
	// the oracle cannot see it — a fixture sets it to pin that the verb does not act on it either.
	RetryAfter bool `json:"retryAfter,omitempty"`
	// GraphQLErrors answers HTTP 200 with a GraphQL errors[] envelope carrying these messages.
	// pr only: the verb's inbound read is REST, which never answers in that shape.
	GraphQLErrors []string `json:"graphqlErrors,omitempty"`
	// Dropped closes the connection before any answer — no status, no body.
	Dropped bool `json:"dropped,omitempty"`
}

// failed reports whether the read is recorded as a failure of any kind.
func (r fixtureRead) failed() bool {
	return r.Status != 0 || len(r.GraphQLErrors) > 0 || r.Dropped
}

type fixtureCycle struct {
	Note  string                 `json:"note"`
	Reads map[string]fixtureRead `json:"reads"`
}

type fixture struct {
	Description string            `json:"description"`
	Kind        string            `json:"kind"` // inbound | pr
	Env         map[string]string `json:"env"`
	Repos       []string          `json:"repos"`
	Cycles      []fixtureCycle    `json:"cycles"`
}

func loadFixtures(t *testing.T, kind string) map[string]fixture {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("testdata", "parity", kind+"-*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no %s parity fixtures under testdata/parity (%v) — a parity test over nothing proves nothing", kind, err)
	}
	out := map[string]fixture{}
	for _, p := range paths {
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			t.Fatal(rerr)
		}
		var f fixture
		dec := json.NewDecoder(strings.NewReader(string(b)))
		dec.DisallowUnknownFields()
		if derr := dec.Decode(&f); derr != nil {
			t.Fatalf("%s: %v", p, derr)
		}
		if f.Kind != kind {
			t.Fatalf("%s: kind %q, want %q", p, f.Kind, kind)
		}
		for _, c := range f.Cycles {
			for repo, rd := range c.Reads {
				if len(rd.GraphQLErrors) > 0 && kind != "pr" {
					t.Fatalf("%s: %s: a GraphQL errors envelope is a pr-read answer only", p, repo)
				}
				if rd.PRRows > 0 && kind != "inbound" {
					t.Fatalf("%s: %s: prRows are rows of the REST issue listing, an inbound-read answer only", p, repo)
				}
			}
		}
		out[strings.TrimSuffix(filepath.Base(p), ".json")] = f
	}
	return out
}

// forgeFake is the verb-side replay: an httptest server answering the current cycle's reads.
type forgeFake struct {
	srv   *httptest.Server
	mu    sync.Mutex
	cycle fixtureCycle
	reads []string // repo per read, in order (pagination collapsed)
	asked []string // per GraphQL request: "queue", "rows" or the numbers of the chosen changes
	// fault, when set, may answer a GraphQL request of the given kind with a status instead; 200 is
	// GitHub's secondary rate limit as GraphQL gives it, an answer that holds the error.
	fault func(asked string) int
	// In a chosen-change read only: broken PRs come with an error of their own, moved ones at
	// another head than the list gave.
	broken, moved map[int]bool
	auths         []string // every Authorization header seen
	lastAuth      string   // the newest of them, kept when auths is taken
	validators    int      // requests that carried If-None-Match or If-Modified-Since
	// moveList, when set, runs before each page of the live copy's issue list and may change it.
	moveList func(*fixtureRead)
	// header, when set, edits the headers of every answer.
	header func(http.Header)
}

func newForgeFake(t *testing.T) *forgeFake {
	t.Helper()
	f := &forgeFake{}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	old := forgeAPIBase
	forgeAPIBase = f.srv.URL
	t.Cleanup(func() { forgeAPIBase = old })
	return f
}

func (f *forgeFake) setCycle(c fixtureCycle) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cycle = c
}

func (f *forgeFake) takeReads() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.reads
	f.reads = nil
	return r
}

// takeCalls returns how many requests of any kind reached the fake since the last call.
func (f *forgeFake) takeCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := len(f.auths)
	f.auths = nil
	return n
}

func (f *forgeFake) note(repo string) {
	if n := len(f.reads); n == 0 || f.reads[n-1] != repo {
		f.reads = append(f.reads, repo)
	}
}

func (f *forgeFake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastAuth = r.Header.Get("Authorization")
	f.auths = append(f.auths, f.lastAuth)
	if r.Header.Get("If-None-Match") != "" || r.Header.Get("If-Modified-Since") != "" {
		f.validators++
	}
	w.Header().Set("Content-Type", "application/json")
	if f.header != nil {
		f.header(w.Header())
	}

	var repo string
	isIssues := false
	var body struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/repos/") && strings.HasSuffix(r.URL.Path, "/issues"):
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		repo = parts[1] + "/" + parts[2]
		isIssues = true
	case r.Method == http.MethodPost && r.URL.Path == "/graphql":
		_ = json.NewDecoder(r.Body).Decode(&body)
		repo = fmt.Sprint(body.Variables["owner"]) + "/" + fmt.Sprint(body.Variables["name"])
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"message":"no such fake route"}`)
		return
	}
	f.note(repo)
	rd, ok := f.cycle.Reads[repo]
	if !ok {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"message":"the fixture recorded no answer for `+repo+` this cycle"}`)
		return
	}
	if rd.Dropped {
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				_ = conn.Close()
				return
			}
		}
		panic("forgeFake: cannot drop the connection")
	}
	if rd.Status != 0 {
		if rd.RetryAfter {
			w.Header().Set("Retry-After", "60")
		}
		w.WriteHeader(rd.Status)
		body := map[string]any{"message": rd.Message}
		if len(rd.Errors) > 0 {
			body["errors"] = rd.Errors
		}
		b, _ := json.Marshal(body)
		_, _ = w.Write(b)
		return
	}
	if len(rd.GraphQLErrors) > 0 {
		errs := make([]map[string]any, 0, len(rd.GraphQLErrors))
		for _, m := range rd.GraphQLErrors {
			errs = append(errs, map[string]any{"message": m})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": nil, "errors": errs})
		return
	}
	if isIssues {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 {
			page = 1
		}
		per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
		if per < 1 {
			per = 30
		}
		// The REST listing's rows: the issues, then PRRows open pull requests (pull_request set).
		if r.URL.Query().Get("state") != "all" {
			rd.Issues = slices.DeleteFunc(slices.Clone(rd.Issues), func(is fixtureIssue) bool { return is.Closed })
		}
		total := len(rd.Issues) + rd.PRRows
		lo, hi := (page-1)*per, page*per
		if lo > total {
			lo = total
		}
		if hi > total {
			hi = total
		}
		if hi < total {
			w.Header().Set("Link", fmt.Sprintf(`<%s%s?page=%d>; rel="next"`, f.srv.URL, r.URL.Path, page+1))
		}
		items := make([]map[string]any, 0, hi-lo)
		for i := lo; i < hi; i++ {
			if i >= len(rd.Issues) {
				n := 1000000 + i
				items = append(items, map[string]any{
					"number": n, "state": "open", "title": "fixture pr", "user": map[string]any{"login": "someone", "id": 7},
					"labels": []any{}, "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-09-01T00:00:00Z",
					"html_url":     "https://github.com/" + repo + "/pull/" + strconv.Itoa(n),
					"pull_request": map[string]any{"url": "https://api.github.com/repos/" + repo + "/pulls/" + strconv.Itoa(n)},
				})
				continue
			}
			is := rd.Issues[i]
			state := "open"
			if is.Closed {
				state = "closed"
			}
			items = append(items, map[string]any{
				"number": is.Number, "state": state, "title": cmp.Or(is.Title, "fixture issue"),
				"user":   map[string]any{"login": cmp.Or(is.Login, "someone"), "id": 7},
				"labels": []any{}, "created_at": "2026-01-01T00:00:00Z", "updated_at": is.UpdatedAt,
				"html_url": "https://github.com/" + repo + "/issues/" + strconv.Itoa(is.Number),
			})
		}
		_ = json.NewEncoder(w).Encode(items)
		return
	}
	if strings.Contains(body.Query, "query MirrorOpenIssues(") {
		f.serveIssueList(w, repo, rd, body.Variables)
		return
	}
	// The chosen-change read: a slot per number, null where no such PR is recorded.
	if strings.Contains(body.Query, "a0:pullRequest(") {
		slots, asked, errs := map[string]any{}, []string{}, []any{}
		for i := 0; ; i++ {
			use, sent := body.Variables[fmt.Sprintf("use%d", i)].(bool)
			if !sent {
				break
			}
			if !use {
				continue
			}
			n := int(body.Variables[fmt.Sprintf("n%d", i)].(float64))
			asked = append(asked, strconv.Itoa(n))
			slots[fmt.Sprintf("a%d", i)] = nil
			for _, p := range rd.PRs {
				if p.Number != n {
					continue
				}
				if f.moved[n] {
					p.HeadRefOid = strings.Repeat("e", 40)
				}
				slots[fmt.Sprintf("a%d", i)] = p.node()
				if f.broken[n] {
					errs = append(errs, map[string]any{"message": "timed out", "path": []any{"repository", fmt.Sprintf("a%d", i), "commits"}})
				}
			}
		}
		if f.answered(w, strings.Join(asked, " ")) {
			return
		}
		out := map[string]any{"data": map[string]any{"repository": slots}}
		if len(errs) > 0 {
			out["errors"] = errs
		}
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	// The two lists of open changes, newest first (number descending stands in for createdAt), a
	// page at a time.
	kind := "rows"
	if strings.Contains(body.Query, "statusCheckRollup") {
		kind = "queue"
	}
	if f.answered(w, kind) {
		return
	}
	prs := append([]fixturePR(nil), rd.PRs...)
	sort.Slice(prs, func(i, j int) bool { return prs[i].Number > prs[j].Number })
	first, _ := body.Variables["first"].(float64)
	after, _ := body.Variables["after"].(string)
	lo, _ := strconv.Atoi(after)
	hi := min(lo+int(first), len(prs))
	nodes := []map[string]any{}
	for _, p := range prs[lo:hi] {
		nodes = append(nodes, p.node())
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": map[string]any{
		"pullRequests": map[string]any{"nodes": nodes,
			"pageInfo": map[string]any{"hasNextPage": hi < len(prs), "endCursor": strconv.Itoa(hi)}}}}})
}

// serveIssueList answers the live copy's issue list as GitHub's GraphQL does: creation order (the
// issue number stands in for it), the asked states, updates at or after since, a page of 100 and
// the total of what matches. Pull requests are never in it.
func (f *forgeFake) serveIssueList(w http.ResponseWriter, repo string, rd fixtureRead, v map[string]any) {
	if f.moveList != nil {
		f.moveList(&rd)
		f.cycle.Reads[repo] = rd
	}
	since, _ := v["since"].(string)
	after, _ := v["after"].(string)
	from, _ := strconv.Atoi(after)
	states := fmt.Sprint(v["states"])
	newest, all, rest := "", 0, []fixtureIssue{}
	for _, is := range rd.Issues {
		newest = max(newest, is.UpdatedAt)
		if is.UpdatedAt < since || !strings.Contains(states, map[bool]string{false: "OPEN", true: "CLOSED"}[is.Closed]) {
			continue
		}
		all++
		if is.Number > from {
			rest = append(rest, is)
		}
	}
	slices.SortFunc(rest, func(a, b fixtureIssue) int { return a.Number - b.Number })
	page, nodes := rest[:min(100, len(rest))], []any{}
	for _, is := range page {
		login, bot := strings.CutSuffix(cmp.Or(is.Login, "someone"), "[bot]")
		nodes = append(nodes, map[string]any{"number": is.Number, "title": cmp.Or(is.Title, "fixture issue"),
			"state":     map[bool]string{false: "OPEN", true: "CLOSED"}[is.Closed],
			"createdAt": time.Date(2026, 1, 1, 0, 0, is.Number, 0, time.UTC).Format(time.RFC3339), "updatedAt": is.UpdatedAt,
			"author": map[string]any{"login": login, "databaseId": 7, "__typename": map[bool]string{false: "User", true: "Bot"}[bot]}})
		after = strconv.Itoa(is.Number)
	}
	last := []any{}
	if newest != "" {
		last = append(last, map[string]any{"updatedAt": newest})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": map[string]any{"nameWithOwner": repo,
		"newest": map[string]any{"nodes": last},
		"issues": map[string]any{"totalCount": all, "nodes": nodes, "pageInfo": map[string]any{"hasNextPage": len(rest) > len(page), "endCursor": after}}}}})
}

// answered notes a GraphQL request and says whether the fault took its place.
func (f *forgeFake) answered(w http.ResponseWriter, asked string) bool {
	f.asked = append(f.asked, asked)
	if f.fault != nil {
		if code := f.fault(asked); code != 0 {
			w.WriteHeader(code)
			if code == http.StatusOK {
				_, _ = fmt.Fprint(w, `{"errors":[{"type":"RATE_LIMITED","message":"You have exceeded a secondary rate limit"}]}`)
			}
			return true
		}
	}
	return false
}

// ghStub is the oracle-side replay: a stub `gh` on PATH reading the current cycle's rendered
// answers from a directory the test rewrites before each cycle.
type ghStub struct {
	binDir   string
	cycleDir string
	logPath  string
}

const ghStubScript = `#!/bin/sh
# parity stub gh — replays the recorded answer for --repo from $PARITY_CYCLE_DIR.
# It honours the --limit the poller actually passed, exactly as gh does: at most that many rows.
repo=""
limit=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --repo) repo="$2"; shift 2 ;;
    --limit) limit="$2"; shift 2 ;;
    *) shift ;;
  esac
done
printf '%s\n' "$repo" >> "$PARITY_READ_LOG"
key=$(printf '%s' "$repo" | sed 's#/#__#g')
d="$PARITY_CYCLE_DIR"
if [ ! -f "$d/$key.rc" ]; then
  echo "HTTP 500: the fixture recorded no answer for $repo this cycle" >&2
  exit 1
fi
if [ -f "$d/$key.out" ]; then
  if [ -n "$limit" ]; then jq -c ".[:$limit]" "$d/$key.out"; else cat "$d/$key.out"; fi
fi
[ -f "$d/$key.err" ] && cat "$d/$key.err" >&2
exit "$(cat "$d/$key.rc")"
`

// desktokenStubScript is the oracle-side minter: the bash oracles read each repo as a token minted
// with `desktoken <role> --repo <slug>`, so a stub on PATH prints the path of a placeholder token
// file (the verb's own mint is stubbed separately, by stubSessionIdentity).
const desktokenStubScript = `#!/bin/sh
d=$(dirname "$0")
printf 'x-parity-minted-token\n' > "$d/oracle-token"
chmod 600 "$d/oracle-token"
printf '%s\n' "$d/oracle-token"
`

// oraclePATH is the PATH a bash oracle runs under: the stub dir first, then the inherited PATH
// minus every entry holding an executable `deskmonitor`. With one installed, pr-monitor.sh hands a
// legacy cycle to `deskmonitor pr` — the verb under test would then be compared with itself (and
// an installed release, not this tree), so the oracle must never see it.
func oraclePATH(binDir string) string {
	keep := []string{binDir}
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if p == "" {
			continue
		}
		if fi, err := os.Stat(filepath.Join(p, "deskmonitor")); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			continue
		}
		keep = append(keep, p)
	}
	return strings.Join(keep, string(os.PathListSeparator))
}

func newGHStub(t *testing.T) *ghStub {
	t.Helper()
	g := &ghStub{binDir: t.TempDir(), cycleDir: t.TempDir()}
	g.logPath = filepath.Join(t.TempDir(), "reads.log")
	if err := os.WriteFile(filepath.Join(g.binDir, "gh"), []byte(ghStubScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(g.binDir, "desktoken"), []byte(desktokenStubScript), 0o755); err != nil {
		t.Fatal(err)
	}
	return g
}

// render writes one cycle's answers as gh would print them for a poller asking with limit.
func (g *ghStub) render(t *testing.T, kind string, c fixtureCycle, limit int) {
	t.Helper()
	entries, _ := os.ReadDir(g.cycleDir)
	for _, e := range entries {
		_ = os.Remove(filepath.Join(g.cycleDir, e.Name()))
	}
	for repo, rd := range c.Reads {
		key := strings.ReplaceAll(repo, "/", "__")
		write := func(ext, body string) {
			if err := os.WriteFile(filepath.Join(g.cycleDir, key+ext), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if rd.failed() {
			write(".err", ghFailureText(rd))
			write(".rc", "1")
			continue
		}
		var payload []byte
		if kind == "inbound" {
			// The whole recorded set: the stub cuts it to the --limit the poller actually passed
			// (gh issue list keeps the newest `--limit`; the fixture lists newest first) — only the
			// COUNT matters to the poller once a read is past its ceiling.
			iss := rd.Issues
			if iss == nil {
				iss = []fixtureIssue{}
			}
			payload, _ = json.Marshal(iss)
		} else {
			prs := append([]fixturePR(nil), rd.PRs...)
			sort.Slice(prs, func(i, j int) bool { return prs[i].Number > prs[j].Number })
			if len(prs) > limit {
				prs = prs[:limit]
			}
			rows := make([]map[string]any, 0, len(prs))
			for _, p := range prs {
				state := p.State
				if state == "" {
					state = "OPEN"
				}
				rows = append(rows, map[string]any{"number": p.Number, "headRefOid": p.HeadRefOid,
					"isDraft": p.IsDraft, "state": state, "mergeStateStatus": p.MergeStateStatus})
			}
			payload, _ = json.Marshal(rows)
		}
		write(".out", string(payload)+"\n")
		write(".rc", "0")
	}
}

// ghFailureText is what gh prints on stderr for a failed read, as its error types render it: a
// non-2xx is go-gh's HTTPError (`HTTP <status>: <message>`, each errors[] item on its own line —
// the request URL gh appends is gh's fixed GraphQL endpoint, never the repo, and is left out); a
// GraphQL errors[] envelope is `GraphQL: <m1>, <m2>`; a dropped connection is gh's connect notice.
func ghFailureText(rd fixtureRead) string {
	switch {
	case rd.Dropped:
		return "error connecting to api.github.com\ncheck your internet connection or https://githubstatus.com\n"
	case len(rd.GraphQLErrors) > 0:
		return "GraphQL: " + strings.Join(rd.GraphQLErrors, ", ") + "\n"
	}
	return fmt.Sprintf("HTTP %d: %s\n", rd.Status, strings.Join(append([]string{rd.Message}, rd.Errors...), "\n"))
}

func (g *ghStub) takeReads(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(g.logPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(g.logPath)
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// plantRoster installs a roster under a private HOME that binds every fixture repo to GitHub, so
// deskkit.ForgeFor resolves the forge from configuration — never from whatever checkout the test
// happens to run in.
func plantRoster(t *testing.T, repos []string) {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "assay")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	roster := "ASSAY_BLESS_LOGIN=ada:2001\n" +
		"ASSAY_TRUSTED_LOGINS=ada:2001\n" +
		"ASSAY_ALLOWED_REPOS=" + strings.Join(repos, ":ci:private,") + ":ci:private\n" +
		"ASSAY_REPO_FORGES=" + strings.Join(repos, "=github,") + "=github\n"
	if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte(roster), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	deskkit.ReloadConfig()
	t.Cleanup(deskkit.ReloadConfig)
}

// stubSessionIdentity replaces the session-role and mint seams so no test ever reaches the real
// token minter: the session acts as role, and every mint answers token.
func stubSessionIdentity(t *testing.T, role, token string, roleErr error) {
	t.Helper()
	oldRole, oldMint := sessionRoleFn, mintTokenFn
	sessionRoleFn = func(string) (string, string, error) {
		if roleErr != nil {
			return "", "", roleErr
		}
		return role, "worker-desk", nil
	}
	mintTokenFn = func(string, string) (string, string, error) { return token, "", nil }
	t.Cleanup(func() { sessionRoleFn, mintTokenFn = oldRole, oldMint })
}

// ownerTokenFile writes an owner-only token file and returns its path.
func ownerTokenFile(t *testing.T, value string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "installation-token")
	if err := os.WriteFile(p, []byte(value+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// owners returns the distinct owners of repos, sorted.
func owners(repos []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range repos {
		o, _, _ := strings.Cut(r, "/")
		if !seen[o] {
			seen[o] = true
			out = append(out, o)
		}
	}
	sort.Strings(out)
	return out
}

// snapshotState reads every file in a state dir, keyed by name.
func snapshotState(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return out
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, rerr := os.ReadFile(filepath.Join(dir, e.Name()))
		if rerr != nil {
			t.Fatal(rerr)
		}
		out[e.Name()] = string(b)
	}
	return out
}
