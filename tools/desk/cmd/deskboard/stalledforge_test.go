package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// standForge is a stand-in for GitHub that serves everything `deskboard stalled` may ask of four
// repositories, one request at a time or shared, and keeps a log by kind. bend changes a shared
// answer before it is sent.
type standForge struct {
	now time.Time
	prs map[string][]*standPR

	mu       sync.Mutex
	log      []string
	unserved []string
	bend     func(kind string, answer map[string]any) (status int)
	rest     func(kind, id string) (status int)
	// retryAfter adds that header to every answer with a limit in it.
	retryAfter bool
	refusal    string // the body of an answer that bend or rest gave another status
}

// standBy is an account as a commit, a comment or a change names it.
type standBy struct {
	login string
	app   bool
	email string
	none  bool // the forge links the address to no account
}

func (b standBy) rest() any {
	switch {
	case b.none:
		return nil
	case b.app:
		return map[string]any{"login": b.login + "[bot]", "id": 9000 + len(b.login), "type": "Bot"}
	}
	return map[string]any{"login": b.login, "id": 9000 + len(b.login), "type": "User"}
}

func (b standBy) actor() any {
	if b.none {
		return nil
	}
	kind := "User"
	if b.app {
		kind = "Bot"
	}
	return map[string]any{"login": b.login, "__typename": kind, "databaseId": 9000 + len(b.login)}
}

// typed is b in a commit of a shared answer, which names the account of a person only.
func (b standBy) typed() any {
	user := b.actor()
	if b.app {
		user = nil
	}
	return map[string]any{"email": b.email, "user": user}
}

type standComment struct {
	by standBy
	at time.Time
}

type standPR struct {
	num               int
	head, branch      string
	draft             bool
	verdict           string
	by                standBy
	author, committer standBy
	headAt            time.Time
	files             int
	comments          []standComment
	behind, ahead     int
	longReviews       bool
}

var (
	standWorker = standBy{login: "assay-worker-app", app: true, email: "11+assay-worker-app[bot]@users.noreply.example"}
	standIssues = standBy{login: "assay-issue-loop-app", app: true, email: "12+assay-issue-loop-app[bot]@users.noreply.example"}
	standPerson = standBy{login: "grace", email: "grace@example.test"}
	standNobody = standBy{email: "nobody@example.test", none: true}
)

var standForges atomic.Int64

const standMain = "example-org/main"

var standRepos = []string{standMain, "example-org/one", "example-org/two", "example-org/three"}

// newStandForge has no changes yet, and makes the board read from it with a fresh home.
func newStandForge(t *testing.T) *standForge {
	t.Helper()
	sf := &standForge{now: time.Now().Truncate(time.Second), prs: map[string][]*standPR{}}
	srv := httptest.NewServer(sf)
	t.Cleanup(srv.Close)
	newEtagForge(t, 0) // home, state and token
	var allowed, forges []string
	for _, r := range standRepos {
		allowed, forges = append(allowed, r+":ci:private"), append(forges, r+"=github")
	}
	roster := "ASSAY_BLESS_LOGIN=ada:2001\nASSAY_TRUSTED_LOGINS=ada:2001\n" +
		"ASSAY_TRUSTED_BOT_SLUGS=desk=assay-desk-app:300000001,reviewer=assay-reviewer-app:300000004\n" +
		"ASSAY_ALLOWED_REPOS=" + strings.Join(allowed, ",") + "\nASSAY_REPO_FORGES=" + strings.Join(forges, ",") + "\n"
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), ".config", "assay", "roster.env"), []byte(roster), 0o600); err != nil {
		t.Fatal(err)
	}
	deskkit.ReloadConfig()
	forgeAPIBase = srv.URL
	// deskkit remembers for a minute who has which address, by server and token, and a later
	// stand-in may get the port of an earlier one.
	token := fmt.Sprintf("test-token-%d", standForges.Add(1))
	mintTokenFn = func(string, string) (string, string, error) { return token, "", nil }
	return sf
}

// add puts a draft on the board that is blocked at its head and silent for ten days, as edit
// changes it.
func (sf *standForge) add(repo string, edit func(*standPR)) *standPR {
	n := len(sf.prs[repo]) + 1
	p := &standPR{num: n, head: fmt.Sprintf("%038x%02x", n, slices.Index(standRepos, repo)), branch: fmt.Sprintf("feat/change-%d", n), draft: true,
		verdict: "CHANGES_REQUESTED", by: standWorker, author: standWorker, committer: standWorker,
		headAt: sf.now.Add(-240 * time.Hour), files: 3, behind: 10 + n, ahead: 2}
	if edit != nil {
		edit(p)
	}
	sf.prs[repo] = append(sf.prs[repo], p)
	return p
}

// run is one `deskboard stalled`: what it printed, without the time of the run and what it says of
// its own log, and its requests.
func (sf *standForge) run(t *testing.T, args ...string) (string, map[string]int) {
	t.Helper()
	sf.mu.Lock()
	sf.log, sf.unserved = nil, nil
	sf.mu.Unlock()
	var out, errb bytes.Buffer
	if code := run(append([]string{"stalled"}, args...), &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	sf.mu.Lock()
	defer sf.mu.Unlock()
	if len(sf.unserved) > 0 {
		t.Fatalf("requests the stand-in does not serve: %v", sf.unserved)
	}
	sent := map[string]int{}
	for _, kind := range sf.log {
		sent[kind]++
	}
	return standClock.ReplaceAllString(out.String(), ""), sent
}

var standClock = regexp.MustCompile(`\s*"(asOf|auditFirstTS|auditReset)": ?("[^"]*"|true|false),?|asOf \S+|AUDIT[^\n]*`)

// alone is run with every change read by itself, as on a forge without shared reads.
func (sf *standForge) alone(t *testing.T, args ...string) (string, map[string]int) {
	t.Helper()
	shared := forgeFor
	defer func() { forgeFor = shared }()
	forgeFor = func(repo string) (deskkit.Forge, deskkit.ForgeRepo, error) {
		f, fr, err := shared(repo)
		return standOpaque{f}, fr, err
	}
	return sf.run(t, args...)
}

type standOpaque struct{ deskkit.Forge }

func standTotal(sent map[string]int) (n int) {
	for _, c := range sent {
		n += c
	}
	return n
}

func (sf *standForge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/graphql" {
		sf.query(w, r)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/") // repos owner name kind id …
	if r.Method != http.MethodGet || len(parts) < 5 {
		sf.refuse(w, r.Method+" "+r.URL.Path)
		return
	}
	repo, kind, id := parts[1]+"/"+parts[2], parts[3], parts[4]
	if len(parts) == 6 {
		kind = parts[5]
	}
	sf.mu.Lock()
	sf.log = append(sf.log, kind)
	rest := sf.rest
	sf.mu.Unlock()
	if rest != nil {
		if status := rest(kind, id); status != 0 {
			sf.refuseWith(w, status)
			return
		}
	}
	head := strings.TrimPrefix(id, "main...")
	i := slices.IndexFunc(sf.prs[repo], func(p *standPR) bool { return p.head == head || strconv.Itoa(p.num) == head })
	if i < 0 {
		sf.refuse(w, r.URL.Path)
		return
	}
	p := sf.prs[repo][i]
	page, size := standInt(r, "page", 1), standInt(r, "per_page", 30)
	switch kind {
	case "commits":
		files := []any{}
		for n := (page - 1) * size; n < min(page*size, p.files); n++ {
			files = append(files, map[string]any{"filename": fmt.Sprintf("f%d", n), "status": "modified"})
		}
		if page*size < p.files {
			w.Header().Set("Link", `<http://next>; rel="next"`)
		}
		standSend(w, map[string]any{"sha": p.head, "files": files, "parents": []any{}, "author": p.author.rest(), "committer": p.committer.rest(),
			"commit": map[string]any{"author": map[string]any{"date": standTime(p.headAt)}, "committer": map[string]any{"date": standTime(p.headAt)},
				"verification": map[string]any{"verified": false, "reason": "unsigned"}}})
	case "compare":
		standSend(w, map[string]any{"status": strings.ToLower(p.status()), "behind_by": p.behind, "ahead_by": p.ahead, "total_commits": 0, "commits": []any{}, "files": []any{}})
	case "reviews":
		standSend(w, []any{map[string]any{"id": p.num, "user": map[string]any{"login": "assay-reviewer-app[bot]", "id": 300000004}, "state": p.verdict, "commit_id": p.head, "submitted_at": standTime(p.headAt.Add(time.Hour))}})
	default:
		sf.refuse(w, r.URL.Path)
	}
}

func (sf *standForge) refuseWith(w http.ResponseWriter, status int) {
	body := sf.refusal
	if body == "" {
		body = `{"message":"not today"}`
	}
	if sf.retryAfter {
		w.Header().Set("Retry-After", "60")
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func (sf *standForge) refuse(w http.ResponseWriter, what string) {
	sf.mu.Lock()
	defer sf.mu.Unlock()
	sf.unserved = append(sf.unserved, what[:min(200, len(what))])
	http.Error(w, `{"message":"not served"}`, http.StatusNotFound)
}

func (sf *standForge) query(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		sf.refuse(w, err.Error())
		return
	}
	repo := fmt.Sprintf("%v/%v", in.Variables["owner"], in.Variables["name"])
	prs, kind := sf.prs[repo], ""
	answer := map[string]any{}
	if strings.Contains(in.Query, "{nameWithOwner ") {
		answer["nameWithOwner"] = repo
	}
	byNumber := func(n any) *standPR {
		i := slices.IndexFunc(prs, func(p *standPR) bool { return float64(p.num) == n })
		if i < 0 {
			return nil
		}
		return prs[i]
	}
	switch {
	case strings.Contains(in.Query, "pullRequests(states:OPEN"):
		kind = "queue"
		answer["visibility"] = "PRIVATE"
		answer["pullRequests"], answer["index"] = sf.page(prs, in.Variables)
	case strings.Contains(in.Query, "compare(headRef:"):
		kind = "compares"
		ref := map[string]any{}
		for i := 0; in.Variables[fmt.Sprintf("use%d", i)] == true; i++ {
			for _, p := range prs {
				if p.branch == in.Variables[fmt.Sprintf("h%d", i)] && in.Variables["base"] == "refs/heads/main" {
					ref[fmt.Sprintf("a%d", i)] = map[string]any{"status": p.status(), "aheadBy": p.ahead, "behindBy": p.behind, "headTarget": map[string]any{"oid": p.head}}
				}
			}
		}
		answer["ref"] = ref
	case in.Variables["use0"] != nil: // the shared read of today, and the one it took the place of
		kind = "activity"
		for i := 0; in.Variables[fmt.Sprintf("use%d", i)] == true; i++ {
			if p := byNumber(in.Variables[fmt.Sprintf("n%d", i)]); p != nil {
				answer[fmt.Sprintf("a%d", i)] = map[string]any{"number": p.num, "repository": map[string]any{"nameWithOwner": repo},
					"comments": p.commentPage(0),
					"head": map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": []any{map[string]any{"commit": map[string]any{
						"oid": p.head, "authoredDate": standTime(p.headAt), "committedDate": standTime(p.headAt), "signature": nil,
						"author": p.author.typed(), "committer": p.committer.typed()}}}}}
			}
		}
	case strings.Contains(in.Query, "pullRequest(number: $number)"):
		kind = "comments"
		if p := byNumber(in.Variables["number"]); p != nil {
			after, _ := in.Variables["after"].(string)
			from, _ := strconv.Atoi(after)
			answer["pullRequest"] = map[string]any{"comments": p.commentPage(from)}
		}
	default:
		sf.refuse(w, in.Query)
		return
	}
	sf.mu.Lock()
	sf.log = append(sf.log, kind)
	bend := sf.bend
	sf.mu.Unlock()
	whole := map[string]any{"data": map[string]any{"repository": answer}}
	if bend != nil {
		if status := bend(kind, whole); status != 0 {
			sf.refuseWith(w, status)
			return
		}
	}
	if whole["errors"] != nil && sf.retryAfter {
		w.Header().Set("Retry-After", "60")
	}
	standSend(w, whole)
}

func (p *standPR) status() string {
	switch {
	case p.ahead > 0 && p.behind > 0:
		return "DIVERGED"
	case p.ahead > 0:
		return "AHEAD"
	case p.behind > 0:
		return "BEHIND"
	}
	return "IDENTICAL"
}

func (p *standPR) commentPage(from int) map[string]any {
	to := min(from+100, len(p.comments))
	nodes := []any{}
	for i, c := range p.comments[from:to] {
		nodes = append(nodes, map[string]any{"id": fmt.Sprint(from + i), "databaseId": from + i + 1, "body": "text", "createdAt": standTime(c.at), "author": c.by.actor()})
	}
	return map[string]any{"nodes": nodes, "pageInfo": map[string]any{"hasNextPage": to < len(p.comments), "endCursor": strconv.Itoa(to)}}
}

// page is one page of the queue, newest first, and the index of its first hundred.
func (sf *standForge) page(prs []*standPR, vars map[string]any) (page, index map[string]any) {
	prs = slices.Clone(prs)
	slices.Reverse(prs)
	after, _ := vars["after"].(string)
	from, _ := strconv.Atoi(after)
	first, _ := vars["first"].(float64)
	to := min(from+int(first), len(prs))
	nodes, edges := []any{}, []any{}
	for _, p := range prs[from:to] {
		nodes = append(nodes, map[string]any{"number": p.num, "title": fmt.Sprintf("change %d", p.num), "state": "OPEN", "isDraft": p.draft,
			"createdAt": "2026-10-01T00:00:00Z", "updatedAt": "2026-10-02T00:00:00Z", "author": p.by.actor(), "mergeStateStatus": "BLOCKED",
			"headRefOid": p.head, "headRefName": p.branch, "baseRefName": "main", "labels": map[string]any{"nodes": []any{}},
			"reviews": map[string]any{"pageInfo": map[string]any{"hasNextPage": p.longReviews}, "nodes": []any{map[string]any{"databaseId": p.num,
				"author": map[string]any{"login": "assay-reviewer-app", "__typename": "Bot", "databaseId": 300000004}, "state": p.verdict,
				"commit": map[string]any{"oid": p.head}, "submittedAt": standTime(p.headAt.Add(time.Hour))}}},
			"commits": map[string]any{"nodes": []any{map[string]any{"commit": map[string]any{"oid": p.head, "committedDate": standTime(p.headAt)}}}}})
	}
	for i, p := range prs[:min(100, len(prs))] {
		edges = append(edges, map[string]any{"cursor": strconv.Itoa(i + 1), "node": map[string]any{"number": p.num}})
	}
	return map[string]any{"nodes": nodes, "pageInfo": map[string]any{"hasNextPage": to < len(prs), "endCursor": strconv.Itoa(to)}},
		map[string]any{"totalCount": len(prs), "edges": edges, "pageInfo": map[string]any{"hasNextPage": len(prs) > 100}}
}

func standTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func standSend(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }

func standInt(r *http.Request, key string, without int) int {
	if n, err := strconv.Atoi(r.URL.Query().Get(key)); err == nil {
		return n
	}
	return without
}

// standKinds renders a request count by kind, for a failure message.
func standKinds(sent map[string]int) string {
	var b strings.Builder
	for _, kind := range slices.Sorted(maps.Keys(sent)) {
		fmt.Fprintf(&b, " %s=%d", kind, sent[kind])
	}
	return fmt.Sprintf("%d:%s", standTotal(sent), b.String())
}

// standDiff is the first lines that differ.
func standDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range min(len(g), len(w)) {
		if g[i] != w[i] {
			return fmt.Sprintf("line %d\n got %s\nwant %s", i, strings.Join(g[i:min(i+4, len(g))], "\n"), strings.Join(w[i:min(i+4, len(w))], "\n"))
		}
	}
	return fmt.Sprintf("%d lines, want %d", len(g), len(w))
}
