// Package forgetest lets every user of forgechange.Landing run the same cases against a fake GitHub and a fake GitLab.
package forgetest

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/forgechange"
)

// Fake is one repository on a fake forge, with as much of the forge's behaviour as Landing depends on. GitLab stands under a path
// and has its project in a subgroup. Any login is an account of it. Where GitLab answers otherwise than one would think, the fake
// does what GitLab 18.7 CE was seen to do.
type Fake struct {
	Kind string // github or gitlab
	// NoApprovalTimes makes GitLab answer like one before 18.4, which doesn't say since when somebody approves.
	NoApprovalTimes bool
	// Slow makes GitLab's merge requests hear of a push only at the next Settle.
	Slow bool
	// Ends is when every credential ends.
	Ends time.Time

	server   *httptest.Server
	mu       sync.Mutex
	clock    time.Time
	refs     map[string]string
	changes  []*Change
	requests []string
	around   func(http.ResponseWriter, *http.Request, http.Handler)
}

// Change is one change as the fake keeps it.
type Change struct {
	Number                    int
	State                     string // open, closed or merged
	Title, Body, Branch, Base string
	Author                    string
	Draft, Fork               bool
	// Commands are the lines that GitLab took out of a text and ran.
	Commands []string

	versions []version // of GitLab: one for every push, the newest last
	behind   []string  // pushes that it has not worked off
	reviews  []review
	notes    []note
}

type (
	version struct {
		sha string
		at  time.Time
	}
	// review is a review on GitHub and a standing approval on GitLab, which has no commit.
	review struct {
		login, state, sha, body string
		at                      time.Time
	}
	note struct {
		login, body string
		at          time.Time
	}
)

// New starts a fake that ends with the test. It has a main branch and no changes.
func New(t *testing.T, kind string) *Fake {
	t.Helper()
	f := &Fake{Kind: kind, clock: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), refs: map[string]string{"main": SHA("main")}}
	f.server = httptest.NewTLSServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

// SHA makes up a commit id.
func SHA(name string) string {
	return (fmt.Sprintf("%x", name) + strings.Repeat("0", 40))[:40]
}

// Token is the credential that the fake takes for an account.
func Token(login string) string { return "key-of-" + login + "-4f9a07c3e1" }

// Config is a client's configuration for an account.
func (f *Fake) Config(login string) forgechange.LandingConfig {
	cfg := forgechange.LandingConfig{Forge: f.Kind, URL: f.server.URL + "/api/v3", Repository: f.repository(), HTTPClient: f.server.Client(),
		Tokens: forgechange.TokenFunc(func(context.Context) (string, error) { return Token(login), nil })}
	if f.Kind == "gitlab" {
		cfg.URL = f.server.URL + "/git"
	}
	return cfg
}

func (f *Fake) repository() string {
	if f.Kind == "gitlab" {
		return "example-org/tools/service"
	}
	return "example-org/service"
}

// Around puts a handler before the fake: to answer in its place, or to do something before or after it.
func (f *Fake) Around(h func(w http.ResponseWriter, r *http.Request, forge http.Handler)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.around = h
}

// Requests returns the method and path of every request since the last call, whoever answered it.
func (f *Fake) Requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	got := f.requests
	f.requests = nil
	return got
}

// Push moves a branch to a commit, or creates it. GitLab gives each of its open changes a new version.
func (f *Fake) Push(branch, sha string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refs[branch] = sha
	for _, c := range f.changes {
		if c.Branch == branch && c.State == "open" && !c.Fork {
			c.behind = append(c.behind, sha)
		}
	}
	if !f.Slow || f.Kind == "github" {
		f.settle()
	}
}

// Settle works off the pushes.
func (f *Fake) Settle() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.settle()
}

func (f *Fake) settle() {
	for _, c := range f.changes {
		for _, sha := range c.behind {
			c.versions = append(c.versions, version{sha, f.now()})
		}
		c.behind = nil
	}
}

// Open adds a change that somebody else opened, with its branch if need be. The number is given back.
func (f *Fake) Open(c Change) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refs[c.Branch] == "" && !c.Fork {
		f.refs[c.Branch] = SHA(c.Branch)
	}
	return f.open(c).Number
}

func (f *Fake) open(c Change) *Change {
	c.Number, c.State = len(f.changes)+1, "open"
	if c.Base == "" {
		c.Base = "main"
	}
	if sha := f.refs[c.Branch]; sha != "" || c.Fork {
		c.versions = []version{{sha, f.now()}}
	}
	f.changes = append(f.changes, &c)
	return &c
}

// End closes or merges a change.
func (f *Fake) End(n int, state string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.changes[n-1].State = state
}

// Change shows what became of a change.
func (f *Fake) Change(n int) Change {
	f.mu.Lock()
	defer f.mu.Unlock()
	return *f.changes[n-1]
}

// ApproveByHand approves the way the web page does it.
func (f *Fake) ApproveByHand(n int, login string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.changes[n-1]
	c.reviews = append(c.reviews, review{login, "APPROVED", c.head(), "", f.now()})
}

// Withdraw takes the approvals of an account back, as the web page can.
func (f *Fake) Withdraw(n int, login string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.changes[n-1]
	c.reviews = slices.DeleteFunc(c.reviews, func(r review) bool { return r.login == login })
}

// Comment adds a comment on a change.
func (f *Fake) Comment(n int, login, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.changes[n-1]
	c.notes = append(c.notes, note{login, body, f.now()})
}

// Texts are those of the reviews and comments.
func (c Change) Texts() []string {
	var all []string
	for _, r := range c.reviews {
		if r.body != "" {
			all = append(all, r.body)
		}
	}
	for _, n := range c.notes {
		all = append(all, n.body)
	}
	return all
}

func (c *Change) head() string {
	if len(c.versions) == 0 {
		return ""
	}
	return c.versions[len(c.versions)-1].sha
}

func number(login string) int { return 100 + len(login) }

func (f *Fake) now() time.Time {
	f.clock = f.clock.Add(time.Second)
	return f.clock
}

func (f *Fake) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, r.Method+" "+r.URL.EscapedPath())
	around := f.around
	f.mu.Unlock()
	if around == nil {
		f.forge(w, r)
		return
	}
	around(w, r, http.HandlerFunc(f.forge))
}

var keyPattern = regexp.MustCompile(`key-of-([a-z-]+)-4f9a07c3e1$`)

// login finds the account of the credential in whichever header it came.
func login(r *http.Request) string {
	for _, vs := range r.Header {
		if m := keyPattern.FindStringSubmatch(vs[0]); m != nil {
			return m[1]
		}
	}
	return ""
}

// answer is a status with a JSON body.
type answer struct {
	status int
	body   any
	header http.Header
}

func says(status int, text string) answer {
	return answer{status: status, body: map[string]string{"message": text}}
}

func (f *Fake) forge(w http.ResponseWriter, r *http.Request) {
	in := map[string]any{}
	if raw, err := io.ReadAll(r.Body); err != nil || len(raw) > 0 && json.Unmarshal(raw, &in) != nil {
		in = nil
	}
	text := func(key string) string { s, _ := in[key].(string); return s }
	f.mu.Lock()
	var a answer
	who := login(r)
	path := r.URL.EscapedPath()
	switch {
	case in == nil:
		a = says(400, "bad JSON")
	case who == "":
		a = says(401, "401 Unauthorized")
	case path == "/api/v3/user" && f.Kind == "github":
		a = answer{status: 200, body: map[string]any{"login": who, "id": number(who)}}
		if !f.Ends.IsZero() {
			a.header = http.Header{"Github-Authentication-Token-Expiration": {f.Ends.Format("2006-01-02 15:04:05 MST")}}
		}
	case f.Kind == "github":
		rest, ok := strings.CutPrefix(path, "/api/v3/repos/"+f.repository())
		if a = says(404, "Not Found"); ok {
			a = f.github(r, rest, who, text, in["draft"] == true)
		}
	case path == "/git/api/v4/user":
		a = answer{status: 200, body: map[string]any{"username": who, "id": number(who)}}
	case path == "/git/api/v4/personal_access_tokens/self":
		self := map[string]any{"id": 1, "expires_at": nil}
		if !f.Ends.IsZero() {
			self["expires_at"] = f.Ends.Format(time.DateOnly)
		}
		a = answer{status: 200, body: self}
	default:
		rest, ok := strings.CutPrefix(path, "/git/api/v4/projects/"+url.PathEscape(f.repository()))
		if a = says(404, "404 Project Not Found"); ok {
			a = f.gitlab(r, rest, who, text)
		}
	}
	var out bytes.Buffer
	_ = json.NewEncoder(&out).Encode(a.body)
	f.mu.Unlock()
	for k, v := range a.header {
		w.Header()[k] = v
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(a.status)
	_, _ = w.Write(out.Bytes())
}

// page cuts a list as both forges do, and names the next page as each does.
func page[T any](r *http.Request, rows []T, show func(T) any) answer {
	size, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	n, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if size < 1 || size > 100 {
		size = 20
	}
	n = max(n, 1)
	from, to := min((n-1)*size, len(rows)), min(n*size, len(rows))
	h := http.Header{}
	if to < len(rows) {
		q := r.URL.Query()
		q.Set("page", strconv.Itoa(n+1))
		h.Set("Link", fmt.Sprintf(`<https://%s%s?%s>; rel="next"`, r.Host, r.URL.EscapedPath(), q.Encode()))
		h.Set("X-Next-Page", strconv.Itoa(n+1))
	}
	shown := []any{}
	for _, row := range rows[from:to] {
		shown = append(shown, show(row))
	}
	return answer{200, shown, h}
}

// list returns the changes in the order asked for, newest first by default.
func (f *Fake) list(r *http.Request, oldestFirst bool, want func(*Change) bool) answer {
	rows := slices.DeleteFunc(slices.Clone(f.changes), func(c *Change) bool { return !want(c) })
	if !oldestFirst {
		slices.Reverse(rows)
	}
	return page(r, rows, func(c *Change) any { return f.show(c) })
}

func (f *Fake) show(c *Change) map[string]any {
	if f.Kind == "github" {
		state, from := c.State, f.repository()
		if state == "merged" {
			state = "closed"
		}
		if c.Fork {
			from = "stranger/service"
		}
		return map[string]any{"number": c.Number, "state": state, "title": c.Title, "body": c.Body, "draft": c.Draft,
			"head": map[string]any{"ref": c.Branch, "sha": c.head(), "repo": map[string]any{"full_name": from}}, "base": map[string]any{"ref": c.Base}}
	}
	state, from := c.State, 7
	if state == "open" {
		state = "opened"
	}
	if c.Fork {
		from = 8
	}
	var sha any
	if h := c.head(); h != "" {
		sha = h
	}
	return map[string]any{"iid": c.Number, "state": state, "title": c.Title, "description": c.Body, "draft": strings.HasPrefix(c.Title, "Draft:"),
		"sha": sha, "source_branch": c.Branch, "target_branch": c.Base, "source_project_id": from, "target_project_id": 7}
}

func (f *Fake) already(branch, base string) bool {
	return slices.ContainsFunc(f.changes, func(c *Change) bool {
		return !c.Fork && c.State == "open" && c.Branch == branch && c.Base == base
	})
}

// at reads "/<list>/<number><rest>".
func (f *Fake) at(rest, list string) (*Change, string) {
	rest, ok := strings.CutPrefix(rest, list+"/")
	number, rest, _ := strings.Cut(rest, "/")
	n, err := strconv.Atoi(number)
	if !ok || err != nil || n < 1 || n > len(f.changes) {
		return nil, ""
	}
	return f.changes[n-1], rest
}

func (f *Fake) github(r *http.Request, rest, who string, text func(string) string, draft bool) answer {
	q := r.URL.Query()
	if branch, ok := strings.CutPrefix(rest, "/git/ref/heads/"); ok && r.Method == "GET" {
		branch, _ = url.PathUnescape(branch)
		if f.refs[branch] == "" {
			return says(404, "Not Found")
		}
		return answer{status: 200, body: map[string]any{"ref": "refs/heads/" + branch, "object": map[string]string{"sha": f.refs[branch]}}}
	}
	c, what := f.at(rest, "/pulls")
	switch op := r.Method + " " + what; {
	case r.Method+rest == "GET":
		return answer{status: 200, body: map[string]string{"full_name": f.repository()}}
	case r.Method+rest == "GET/pulls":
		return f.list(r, q.Get("direction") == "asc", func(c *Change) bool {
			head := "example-org:" + c.Branch
			if c.Fork {
				head = "stranger:" + c.Branch
			}
			return (q.Get("state") == "all" || c.State == "open") && (q.Get("head") == "" || q.Get("head") == head)
		})
	case r.Method+rest == "POST/pulls":
		if f.refs[text("head")] == "" {
			return says(422, "Validation Failed: head invalid")
		}
		if f.already(text("head"), text("base")) {
			return says(422, "Validation Failed: A pull request already exists for example-org:"+text("head"))
		}
		return answer{status: 201, body: f.show(f.open(Change{Title: text("title"), Body: text("body"), Branch: text("head"), Base: text("base"), Draft: draft, Author: who}))}
	case c == nil:
	case op == "GET ":
		return answer{status: 200, body: f.show(c)}
	case op == "PATCH ":
		if c.State == "open" && text("state") == "closed" {
			c.State = "closed"
		}
		return answer{status: 200, body: f.show(c)}
	case op == "GET reviews":
		return page(r, c.reviews, func(v review) any {
			return map[string]any{"state": v.state, "commit_id": v.sha, "user": map[string]string{"login": v.login}}
		})
	case op == "POST reviews":
		sha := text("commit_id")
		if !slices.ContainsFunc(c.versions, func(v version) bool { return v.sha == sha }) || text("event") != "APPROVE" {
			return says(422, "Unprocessable Entity")
		}
		if who == c.Author {
			return says(422, "Can not approve your own pull request")
		}
		c.reviews = append(c.reviews, review{who, "APPROVED", sha, text("body"), f.now()})
		return answer{status: 200, body: map[string]any{"state": "APPROVED", "commit_id": sha}}
	}
	return says(404, "Not Found")
}

// quickAction is stricter than GitLab, which only takes a slash in the first column: here nothing that can't be seen hides a command, as
// somebody may take it away before GitLab looks.
var quickAction = regexp.MustCompile(`(?im)^[\p{C}\p{Z}\x{34f}\x{115f}\x{3164}\x{fe0f}]*/[a-z_]+.*\n?`)

// commands does with a text what GitLab does: it takes out the lines that are commands, and runs them.
func (c *Change) commands(s string) string {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
	c.Commands = append(c.Commands, quickAction.FindAllString(s, -1)...)
	return quickAction.ReplaceAllString(s, "")
}

func (f *Fake) gitlab(r *http.Request, rest, who string, text func(string) string) answer {
	q := r.URL.Query()
	oldestFirst := q.Get("sort") == "asc"
	if name, ok := strings.CutPrefix(rest, "/repository/branches/"); ok && r.Method == "GET" {
		branch, _ := url.PathUnescape(name)
		if f.refs[branch] == "" || strings.Contains(name, "/") {
			return says(404, "404 Branch Not Found")
		}
		return answer{status: 200, body: map[string]any{"name": branch, "commit": map[string]string{"id": f.refs[branch]}}}
	}
	c, what := f.at(rest, "/merge_requests")
	approval := -1
	if c != nil {
		approval = slices.IndexFunc(c.reviews, func(v review) bool { return v.login == who })
	}
	switch op := r.Method + " " + what; {
	case r.Method+rest == "GET":
		return answer{status: 200, body: map[string]string{"path_with_namespace": f.repository()}}
	case r.Method+rest == "GET/merge_requests":
		return f.list(r, oldestFirst, func(c *Change) bool {
			return (q.Get("state") == "all" || c.State == "open") && (q.Get("source_branch") == "" || q.Get("source_branch") == c.Branch)
		})
	case r.Method+rest == "POST/merge_requests":
		branch := text("source_branch")
		if len([]rune(text("title"))) > 255 {
			return says(400, "title is too long (maximum is 255 characters)")
		}
		if f.already(branch, text("target_branch")) {
			return says(409, "Another open merge request already exists for this source branch")
		}
		c := f.open(Change{Title: text("title"), Branch: branch, Base: text("target_branch"), Author: who})
		c.Draft, c.Body = strings.HasPrefix(c.Title, "Draft:"), c.commands(text("description"))
		return answer{status: 201, body: f.show(c)}
	case c == nil:
	case op == "GET ":
		return answer{status: 200, body: f.show(c)}
	case op == "PUT ":
		if c.State == "open" && text("state_event") == "close" {
			c.State = "closed"
		}
		return answer{status: 200, body: f.show(c)}
	case op == "GET versions":
		rows := slices.Clone(c.versions)
		slices.Reverse(rows)
		return page(r, rows, func(v version) any { return map[string]any{"head_commit_sha": v.sha, "created_at": v.at} })
	case op == "GET approvals":
		return f.approvals(c, 200)
	case op == "POST approve":
		if sha := text("sha"); sha != "" && sha != c.head() {
			return says(409, "SHA does not match HEAD of source branch: "+c.head())
		}
		if approval >= 0 || c.State == "merged" {
			return says(401, "401 Unauthorized")
		}
		c.reviews = append(c.reviews, review{who, "APPROVED", "", "", f.now()})
		return f.approvals(c, 201)
	case op == "POST unapprove":
		if approval < 0 || c.State == "merged" {
			return says(404, "404 Not Found")
		}
		c.reviews = slices.Delete(c.reviews, approval, approval+1)
		return f.approvals(c, 201)
	case op == "GET notes":
		rows := slices.Clone(c.notes)
		if !oldestFirst {
			slices.Reverse(rows)
		}
		return page(r, rows, func(n note) any {
			return map[string]any{"body": n.body, "system": false, "author": map[string]string{"username": n.login}, "created_at": n.at}
		})
	case op == "POST notes":
		c.notes = append(c.notes, note{who, c.commands(text("body")), f.now()})
		return answer{status: 201, body: map[string]any{"id": len(c.notes)}}
	}
	return says(404, "404 Not found")
}

func (f *Fake) approvals(c *Change, status int) answer {
	by := []any{}
	for _, v := range c.reviews {
		a := map[string]any{"user": map[string]string{"username": v.login}}
		if !f.NoApprovalTimes {
			a["approved_at"] = v.at
		}
		by = append(by, a)
	}
	return answer{status: status, body: map[string]any{"approved": len(by) > 0, "approved_by": by}}
}

// basic is the form in which git sends a credential.
func basic(user, token string) string {
	return base64.StdEncoding.EncodeToString([]byte(user + ":" + token))
}

var errNoCredential = errors.New("the credential service is down")
