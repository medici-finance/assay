package main

// fakehub_test.go — a GitHub that answers what the inbox asks, over HTTP, and counts it. Every
// answer comes from one model of the issues, so a shared read and the reads of one issue can only
// differ by what the code under test makes of them.

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

type hubObj = map[string]any

type hubPerson struct {
	login, kind string // the login without [bot]
	id          int
}

var (
	hubAda     = hubPerson{"ada", "User", 2001}
	hubWorker  = hubPerson{"example-worker", "Bot", 300000006}
	hubActions = hubPerson{"github-actions", "Bot", 41898282}
	hubPasser  = hubPerson{"passer-by", "User", 77}
	hubNobody  = hubPerson{} // a deleted account
)

type hubComment struct {
	by               hubPerson
	body             string
	created, updated string
	hidden           bool
}

type hubIssue struct {
	number      int
	title, body string
	labels      []string
	by          hubPerson
	closed, pr  bool
	edited      string // when the body was edited
	comments    []hubComment
}

type hubRepo struct {
	slug   string
	issues map[int]*hubIssue
	files  map[string]string // at the default branch
	links  map[string]bool   // files that are symbolic links
	head   string
}

type fakeHub struct {
	*httptest.Server
	mu         sync.Mutex
	repos      map[string]*hubRepo
	seen       []string
	delay      time.Duration
	inflight   atomic.Int32
	most       atomic.Int32                                // requests at once
	noLabelled bool                                        // the list by label is refused
	noShared   bool                                        // the shared issue query is refused
	noFiles    bool                                        // so is the shared file query
	after      func(shared bool, repo string, data hubObj) // changes a GraphQL answer
	before     func(what string) (status int, body string) // answers instead, when status is not 0
}

const hubStamp = "2026-05-01T10:00:00Z"

func newFakeHub(t *testing.T, slugs ...string) *fakeHub {
	t.Helper()
	h := &fakeHub{repos: map[string]*hubRepo{}}
	for _, s := range slugs {
		h.repos[s] = &hubRepo{slug: s, issues: map[int]*hubIssue{}, files: map[string]string{}, links: map[string]bool{}, head: strings.Repeat("a", 40)}
	}
	h.Server = httptest.NewServer(http.HandlerFunc(h.serve))
	t.Cleanup(h.Close)

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := filepath.Join(home, ".config", "assay")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	roster := "ASSAY_BLESS_LOGIN=ada:2001\nASSAY_TRUSTED_LOGINS=ada:2001\nASSAY_TRUSTED_BOT_SLUGS=worker=example-worker:300000006\n" +
		"ASSAY_ALLOWED_REPOS=" + strings.Join(slugs, ":ci:private,") + ":ci:private\n" +
		"ASSAY_REPO_FORGES=" + strings.Join(slugs, "=github,") + "=github\n"
	if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte(roster), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ASSAY_CONFIG_HOME", dir)
	deskkit.ReloadConfig()
	mint, role, base := mintTokenFn, sessionRoleFn, forgeAPIBase
	t.Cleanup(func() {
		mintTokenFn, sessionRoleFn, forgeAPIBase = mint, role, base
		deskkit.ReloadConfig()
	})
	mintTokenFn = func(string, string) (string, string, error) { return "fixture-token", "", nil }
	sessionRoleFn = func(string) (string, string, error) { return "worker", "worker-desk", nil }
	forgeAPIBase = h.URL
	return h
}

func (h *fakeHub) add(repo string, is hubIssue) *hubIssue {
	h.repos[repo].issues[is.number] = &is
	return &is
}

// sent gives the requests since the last call.
func (h *fakeHub) sent() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := h.seen
	h.seen = nil
	return out
}

func (h *fakeHub) serve(w http.ResponseWriter, r *http.Request) {
	now := h.inflight.Add(1)
	defer h.inflight.Add(-1)
	for most := h.most.Load(); now > most && !h.most.CompareAndSwap(most, now); most = h.most.Load() {
	}
	time.Sleep(h.delay)
	h.mu.Lock()
	defer h.mu.Unlock()
	answer := func(status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	refused := func(what string) bool {
		h.seen = append(h.seen, what)
		if h.before != nil {
			if status, body := h.before(what); status != 0 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(body))
				return true
			}
		}
		return false
	}
	if r.URL.Path == "/graphql" {
		h.graph(r, answer, refused)
		return
	}
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/repos/"), "/", 3)
	repo := h.repos[parts[0]+"/"+parts[1]]
	rest := ""
	if len(parts) == 3 {
		rest = parts[2]
	}
	kind, arg, _ := strings.Cut(rest, "/")
	q := r.URL.Query()
	if kind == "issues" && arg == "" {
		if refused("list " + repo.slug + " " + q.Get("page")) {
			return
		}
		rows := []*hubIssue{}
		for _, is := range repo.issues {
			if !is.closed {
				rows = append(rows, is)
			}
		}
		slices.SortFunc(rows, func(x, y *hubIssue) int { return y.number - x.number })
		page, _ := strconv.Atoi(q.Get("page"))
		size, _ := strconv.Atoi(q.Get("per_page"))
		from, to := min((page-1)*size, len(rows)), min(page*size, len(rows))
		if to < len(rows) {
			w.Header().Set("Link", `<https://example.test/next>; rel="next"`)
		}
		out := []any{}
		for _, is := range rows[from:to] {
			out = append(out, repo.rest(is))
		}
		answer(200, out)
		return
	}
	if refused(strings.TrimSpace(kind + " " + repo.slug + " " + arg)) {
		return
	}
	switch kind {
	case "":
		answer(200, hubObj{"default_branch": "main"})
	case "commits":
		answer(200, []any{hubObj{"sha": repo.head, "commit": hubObj{"message": "m", "committer": hubObj{"date": hubStamp}}}})
	case "contents":
		text, ok := repo.files[arg]
		if !ok {
			answer(404, hubObj{"message": "Not Found"})
			return
		}
		answer(200, hubObj{"type": "file", "encoding": "base64", "path": arg, "sha": hubBlob(text), "content": base64.StdEncoding.EncodeToString([]byte(text))})
	case "issues":
		num, sub, _ := strings.Cut(arg, "/")
		n, _ := strconv.Atoi(num)
		is := repo.issues[n]
		if is == nil {
			answer(404, hubObj{"message": "Not Found"})
			return
		}
		if sub == "" {
			answer(200, repo.rest(is))
			return
		}
		page, _ := strconv.Atoi(q.Get("page"))
		out := []any{}
		for _, c := range is.comments[min((page-1)*100, len(is.comments)):min(page*100, len(is.comments))] {
			by := c.by.rest()
			if by == nil {
				by = hubObj{"login": "ghost", "id": 10137, "type": "User"}
			}
			out = append(out, hubObj{"user": by, "body": c.body})
		}
		answer(200, out)
	default:
		answer(404, hubObj{"message": "no route " + r.URL.Path})
	}
}

func hubBlob(text string) string {
	sum := sha1.Sum([]byte(fmt.Sprintf("blob %d\x00%s", len(text), text)))
	return hex.EncodeToString(sum[:])
}

func (p hubPerson) rest() any {
	if p.login == "" {
		return nil
	}
	login := p.login
	if p.kind == "Bot" {
		login += "[bot]"
	}
	return hubObj{"login": login, "id": p.id, "type": p.kind}
}

func (p hubPerson) graph() any {
	if p.login == "" {
		return nil
	}
	return hubObj{"login": p.login, "databaseId": p.id, "__typename": p.kind}
}

// created makes a later number a younger issue.
func (is *hubIssue) created() string {
	return time.Date(2026, 1, 1, 0, is.number, 0, 0, time.UTC).Format(time.RFC3339)
}

func (r *hubRepo) url(is *hubIssue) string {
	return fmt.Sprintf("https://github.com/%s/issues/%d", r.slug, is.number)
}

func (r *hubRepo) rest(is *hubIssue) hubObj {
	labels := []any{}
	for _, l := range is.labels {
		labels = append(labels, hubObj{"name": l})
	}
	by := is.by.rest()
	if by == nil {
		by = hubObj{"login": "ghost", "id": 10137, "type": "User"}
	}
	out := hubObj{"number": is.number, "title": is.title, "body": is.body, "state": map[bool]string{true: "closed", false: "open"}[is.closed], "labels": labels, "user": by,
		"created_at": is.created(), "updated_at": hubStamp, "html_url": r.url(is)}
	if is.pr {
		out["pull_request"] = hubObj{}
	}
	return out
}

// entry is a file in the tree. A link holds the name of another file, whose text is served for it.
func (r *hubRepo) entry(name string) any {
	text, ok := r.files[name]
	mode := 0o100644
	if !ok {
		return nil
	}
	if r.links[name] {
		text, mode = "../elsewhere/"+filepath.Base(name), 0o120000
	}
	return hubObj{"mode": mode, "oid": hubBlob(text), "object": hubObj{"__typename": "Blob", "isBinary": false, "isTruncated": false, "text": text}}
}

func hubList(nodes []any, more bool, cursor string) hubObj {
	return hubObj{"pageInfo": hubObj{"hasNextPage": more, "endCursor": cursor}, "nodes": nodes}
}

func (r *hubRepo) graph(is *hubIssue, after string) hubObj {
	labels, comments := []any{}, []any{}
	for _, l := range is.labels {
		labels = append(labels, hubObj{"name": l})
	}
	from, _ := strconv.Atoi(after)
	to := min(from+100, len(is.comments))
	for i, c := range is.comments[from:to] {
		created, updated := c.created, c.updated
		if created == "" {
			created = hubStamp
		}
		if updated == "" {
			updated = created
		}
		comments = append(comments, hubObj{"id": fmt.Sprint("node", from+i), "databaseId": from + i, "body": c.body, "isMinimized": c.hidden, "createdAt": created, "updatedAt": updated,
			"lastEditedAt": nil, "url": fmt.Sprintf("%s#issuecomment-%d", r.url(is), from+i), "author": c.by.graph()})
	}
	var edited any
	if is.edited != "" {
		edited = is.edited
	}
	closes := []any{}
	if is.closed {
		closes = append(closes, hubObj{"actor": hubAda.graph()})
	}
	return hubObj{"number": is.number, "repository": hubObj{"nameWithOwner": r.slug}, "title": is.title, "state": map[bool]string{true: "CLOSED", false: "OPEN"}[is.closed],
		"body": is.body, "url": r.url(is), "createdAt": is.created(), "updatedAt": hubStamp, "author": is.by.graph(), "labels": hubList(labels, false, ""),
		"closes": hubList(closes, false, ""), "comments": hubList(comments, to < len(is.comments), strconv.Itoa(to)), "lastEditedAt": edited,
		"timelineItems": hubList([]any{}, false, ""), "closedByPullRequestsReferences": hubList([]any{}, false, ""), "marks": hubList([]any{}, false, "")}
}

// labelled answers the list of the open issues that carry any of the labels asked for. A cursor is
// the number of the issue that the page before ended with.
func (r *hubRepo) labelled(vars map[string]any) hubObj {
	with := func(names ...any) (rows []*hubIssue) {
		for _, is := range r.issues {
			if !is.closed && !is.pr && slices.ContainsFunc(is.labels, func(l string) bool {
				return slices.ContainsFunc(names, func(n any) bool { return strings.EqualFold(l, n.(string)) })
			}) {
				rows = append(rows, is)
			}
		}
		slices.SortFunc(rows, func(x, y *hubIssue) int { return y.number - x.number })
		return rows
	}
	rows := with(vars["labels"].([]any)...)
	total, from := len(rows), 0
	if after, ok := vars["after"].(string); ok {
		at, _ := strconv.Atoi(after)
		for from < total && rows[from].number >= at {
			from++
		}
	}
	page := rows[from:min(from+100, total)]
	nodes, end := []any{}, ""
	for _, is := range page {
		one := r.graph(is, "")
		nodes = append(nodes, hubObj{"number": is.number, "title": is.title, "url": one["url"], "createdAt": one["createdAt"], "updatedAt": hubStamp, "labels": one["labels"], "author": one["author"]})
		end = strconv.Itoa(is.number)
	}
	issues := hubList(nodes, from+len(page) < total, end)
	issues["totalCount"] = total
	out := hubObj{"issues": issues}
	if vars["opening"] == true {
		seen, names := map[string]bool{}, []any{}
		for _, is := range r.issues {
			for _, l := range is.labels {
				if !seen[l] {
					seen[l] = true
					names = append(names, hubObj{"name": l})
				}
			}
		}
		out["names"] = hubList(names, false, "")
		for i := 0; vars[fmt.Sprint("use", i)] == true; i++ {
			out[fmt.Sprint("c", i)] = hubObj{"totalCount": len(with(vars[fmt.Sprint("l", i)]))}
		}
	}
	return out
}

func (h *fakeHub) graph(r *http.Request, answer func(int, any), refused func(string) bool) {
	var in struct {
		Query     string
		Variables map[string]any
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	repo := h.repos[fmt.Sprint(in.Variables["owner"], "/", in.Variables["name"])]
	data := hubObj{}
	issues, files := strings.Contains(in.Query, "fragment item on Issue"), strings.Contains(in.Query, "isTruncated")
	labelled := strings.Contains(in.Query, "names:labels")
	number := func(key string) int { n, _ := in.Variables[key].(float64); return int(n) }
	issue := func(n int, after string) any {
		if is := repo.issues[n]; is != nil && !is.pr {
			return repo.graph(is, after)
		}
		return nil
	}
	var what string
	switch {
	case labelled:
		what = "list " + repo.slug + " by label"
		if in.Variables["after"] != nil {
			what = fmt.Sprint(what, " after ", in.Variables["after"])
		}
	case issues:
		what = "shared issues " + repo.slug
		data["nameWithOwner"] = repo.slug
		for i := 0; in.Variables[fmt.Sprint("use", i)] == true; i++ {
			data[fmt.Sprint("a", i)] = issue(number(fmt.Sprint("n", i)), "")
		}
	case files:
		what = "shared files " + repo.slug
		commit := hubObj{"__typename": "Commit"}
		for i := 0; in.Variables[fmt.Sprint("use", i)] == true; i++ {
			commit[fmt.Sprint("a", i)] = repo.entry(in.Variables[fmt.Sprint("p", i)].(string))
		}
		data["object"] = commit
	case strings.Contains(in.Query, "FileEntryMode"):
		file := in.Variables["file"].(string)
		what = "file mode " + repo.slug + " " + file
		data["object"] = hubObj{"__typename": "Commit", "file": repo.entry(file)}
	default:
		after, _ := in.Variables["after"].(string)
		what = fmt.Sprintf("trust %s %d", repo.slug, number("number"))
		if strings.Contains(in.Query, "isMinimized") {
			what = fmt.Sprintf("comments %s %d", repo.slug, number("number"))
		}
		data["issue"] = issue(number("number"), after)
	}
	if refused(what) {
		return
	}
	if labelled {
		data = repo.labelled(in.Variables)
	}
	if issues && h.noShared || files && h.noFiles || labelled && h.noLabelled {
		answer(200, hubObj{"errors": []any{hubObj{"message": "no such query"}}})
		return
	}
	env := hubObj{"data": hubObj{"repository": data}}
	if h.after != nil {
		// Through JSON, so that a change to the answer is none to the model.
		var b bytes.Buffer
		_ = json.NewEncoder(&b).Encode(env)
		env = hubObj{}
		_ = json.Unmarshal(b.Bytes(), &env)
		h.after(issues, repo.slug, env)
	}
	answer(200, env)
}
