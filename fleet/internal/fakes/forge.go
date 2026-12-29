// Package fakes stands in for GitHub or GitLab and for the Anthropic API in tests. Nothing here may be used with real credentials.
package fakes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"net/http/cgi"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/fleet/internal/bodycap"
)

// Faults says how often requests go wrong. Probabilities are 0 to 1.
type Faults struct {
	Before502 float64 `json:"before_502"`      // any request: 502, nothing applied
	After502  float64 `json:"after_502"`       // writes: applied, then 502
	AfterCut  float64 `json:"after_cut"`       // writes: applied, then the connection is cut without an answer
	LatencyMS int     `json:"latency_ms"`      // any request: added delay
	Count     int     `json:"count,omitempty"` // stop after this many 502s and cuts; 0 = no end
}

type gitRef struct {
	Ref   string `json:"ref"`
	SHA   string `json:"sha"`
	Label string `json:"label,omitempty"`
	Repo  struct {
		Name string `json:"full_name"`
	} `json:"repo"`
}

// PR is a pull request, in GitHub's JSON shape.
type PR struct {
	Repo      string     `json:"repo"`
	Number    int        `json:"number"`
	State     string     `json:"state"`
	Draft     bool       `json:"draft"`
	Merged    bool       `json:"merged"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Head      gitRef     `json:"head"`
	Base      gitRef     `json:"base"`
	URL       string     `json:"html_url"`
	CreatedAt time.Time  `json:"created_at"`
	ClosedAt  *time.Time `json:"closed_at"`
	MergedAt  *time.Time `json:"merged_at"`
	Reviews   []Review   `json:"reviews,omitempty"`
	User      User       `json:"user"`
	Versions  []Version  `json:"versions,omitempty"` // only as GitLab
}

// User is an account.
type User struct {
	Login string `json:"login"`
}

type Review struct {
	ID       int       `json:"id"`
	State    string    `json:"state"`
	Body     string    `json:"body"`
	CommitID string    `json:"commit_id"`
	User     User      `json:"user"`
	At       time.Time `json:"submitted_at"`
}

type CheckRun struct {
	Repo       string          `json:"repo"`
	ID         int             `json:"id"`
	Name       string          `json:"name"`
	HeadSHA    string          `json:"head_sha"`
	Status     string          `json:"status"`
	Conclusion string          `json:"conclusion,omitempty"`
	Output     json.RawMessage `json:"output,omitempty"`
	App        int             `json:"app_id,omitempty"`
	URL        string          `json:"html_url,omitempty"`
}

// Landing is one movement of a main branch.
type Landing struct {
	Repo   string    `json:"repo"`
	At     time.Time `json:"at"`
	From   string    `json:"from"`
	To     string    `json:"to"`
	PRs    []int     `json:"prs"`              // pull requests this movement merged
	Forced bool      `json:"forced,omitempty"` // From is not an ancestor of To: history was lost
}

// Write is one applied write.
type Write struct {
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"` // push, delete, open_pr, edit_pr, review, check_run
	Repo   string    `json:"repo"`
	Target string    `json:"target"`
	From   string    `json:"from,omitempty"`
	To     string    `json:"to,omitempty"`
}

// ForgeState is what /_fake/state shows and what is kept on disk.
type ForgeState struct {
	PRs            []*PR                        `json:"prs"`
	Landings       []Landing                    `json:"landings"`
	Writes         []Write                      `json:"writes"`
	CheckRuns      []CheckRun                   `json:"check_runs"`
	Checks         map[string]Checks            `json:"checks,omitempty"` // by repository
	Refs           map[string]map[string]string `json:"refs"`             // repo -> branch -> commit, as last seen
	Requests       map[string]int               `json:"requests"`         // by kind; reads are saved with the next write
	Injected       map[string]int               `json:"injected"`
	Limited        int                          `json:"rate_limited"`
	MaxConcurrency int                          `json:"max_concurrency"`
	WriteTimes     []time.Time                  `json:"write_times"` // write requests in the last hour
	NextID         int                          `json:"next_id"`
}

// Forge behaves like GitHub, or after AsGitLab like GitLab, for the calls the fleet makes. Bare repositories live in <dir>/<owner>/<name>.git.
type Forge struct {
	dir, token, backend string

	apply sync.Mutex // one write at a time; taken before mu
	mu    sync.Mutex
	st    ForgeState
	fault Faults
	busy  int

	maxConcurrent, writesPerHour int

	gitlab bool
	behind time.Duration
}

// SetLimits sets when the secondary rate limit answers: more requests than this at once, or more writes in an hour.
func (f *Forge) SetLimits(concurrent, writesPerHour int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.maxConcurrent, f.writesPerHour = concurrent, writesPerHour
}

// NewForge opens dir, and records whatever changed in its repositories since the state was last saved.
func NewForge(dir, token string) (*Forge, error) {
	if token == "" {
		return nil, errors.New("the fake forge needs a token")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		return nil, err
	}
	f := &Forge{maxConcurrent: 16, writesPerHour: 500, dir: dir, token: token,
		backend: filepath.Join(strings.TrimSpace(string(out)), "git-http-backend")}
	data, err := os.ReadFile(f.stateFile())
	if err == nil {
		err = json.Unmarshal(data, &f.st)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read state: %w", err)
	}
	for _, m := range []*map[string]int{&f.st.Requests, &f.st.Injected} {
		if *m == nil {
			*m = map[string]int{}
		}
	}
	if f.st.Refs == nil {
		f.st.Refs = map[string]map[string]string{}
	}
	var repos []string
	for _, deep := range []string{"*/*.git", "*/*/*.git", "*/*/*/*.git"} { // GitLab has groups inside groups
		l, err := filepath.Glob(filepath.Join(dir, deep))
		if err != nil {
			return nil, err
		}
		repos = append(repos, l...)
	}
	for _, path := range repos {
		rel, _ := filepath.Rel(dir, path)
		if err := f.sync(strings.TrimSuffix(filepath.ToSlash(rel), ".git")); err != nil {
			return nil, err
		}
	}
	return f, nil
}

func (f *Forge) stateFile() string { return filepath.Join(f.dir, "state.json") }
func (f *Forge) repoDir(repo string) string {
	return filepath.Join(f.dir, filepath.FromSlash(repo)+".git")
}
func (f *Forge) hasRepo(repo string) bool     { _, err := os.Stat(f.repoDir(repo)); return err == nil }
func (f *Forge) branch(repo, b string) string { return f.st.Refs[repo][b] }

// save writes the state file; mu is held.
func (f *Forge) save() error {
	data, err := json.Marshal(&f.st)
	if err != nil {
		return err
	}
	tmp := f.stateFile() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, f.stateFile())
}

func (f *Forge) git(repo string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-c", "safe.directory=*", "--git-dir", f.repoDir(repo)}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, stderr.String())
	}
	return string(out), nil
}

// sync compares a repository's branches with the last seen ones and records pushes, landings and merged pull requests.
// The repository is the truth, so a crash between a push and the save loses nothing. A new repository is only noted.
func (f *Forge) sync(repo string) error {
	out, err := f.git(repo, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads", "refs/dispatch")
	if err != nil {
		return err
	}
	now := map[string]string{}
	for line := range strings.Lines(out) {
		sha, name, _ := strings.Cut(strings.TrimSpace(line), " ")
		now[strings.TrimPrefix(name, "refs/heads/")] = sha // a claim keeps its full name
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	was, known := f.st.Refs[repo]
	f.st.Refs[repo] = now
	if !known {
		return f.save()
	}
	at := time.Now().UTC()
	names := map[string]bool{}
	for name := range was {
		names[name] = true
	}
	for name := range now {
		names[name] = true
	}
	for name := range names {
		if was[name] == now[name] {
			continue
		}
		kind := "push"
		if now[name] == "" {
			kind = "delete"
		}
		f.st.Writes = append(f.st.Writes, Write{At: at, Kind: kind, Repo: repo, Target: name, From: was[name], To: now[name]})
		for _, pr := range f.st.PRs {
			if pr.Repo != repo || pr.State != "open" || pr.Head.Ref != name {
				continue
			}
			if now[name] == "" {
				pr.State, pr.ClosedAt = "closed", &at
			} else {
				pr.Head.SHA = now[name]
				if f.gitlab {
					f.moved(pr, now[name], at)
				}
			}
		}
	}
	if from, to := was["main"], now["main"]; from != to && to != "" {
		l := Landing{Repo: repo, At: at, From: from, To: to, PRs: []int{}}
		if from != "" {
			_, err := f.git(repo, "merge-base", "--is-ancestor", from, to)
			l.Forced = err != nil
		}
		out, err := f.git(repo, "for-each-ref", "--merged=main", "--format=%(refname:lstrip=2)", "refs/heads")
		if err != nil {
			return err
		}
		merged := strings.Fields(out)
		for _, pr := range f.st.PRs {
			if pr.Repo == repo && pr.State == "open" && slices.Contains(merged, pr.Head.Ref) {
				pr.State, pr.Merged, pr.ClosedAt, pr.MergedAt = "closed", true, &at, &at
				l.PRs = append(l.PRs, pr.Number)
			}
		}
		f.st.Landings = append(f.st.Landings, l)
	}
	return f.save()
}

// notice takes in a repository that was seeded after the start.
func (f *Forge) notice(repo string) error {
	known := func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.st.Refs[repo] != nil
	}
	if known() {
		return nil
	}
	f.apply.Lock() // no push may run between reading the branches and storing them
	defer f.apply.Unlock()
	if known() {
		return nil
	}
	return f.sync(repo)
}

func (f *Forge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The admin endpoints need no token: this is a test tool.
	switch r.URL.Path {
	case "/_fake/state":
		f.mu.Lock()
		defer f.mu.Unlock()
		reply(w, 200, &f.st)
		return
	case "/_fake/checks":
		data, err := bodycap.ReadForgeBodyUpTo(r.Body, "checks", 1<<20)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		var c Checks
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&c); err != nil {
			fail(w, 400, err.Error())
			return
		}
		f.SetChecks(r.URL.Query().Get("repo"), c)
		reply(w, 200, c)
		return
	case "/_fake/faults":
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Method == http.MethodPost || r.Method == http.MethodPut {
			var next Faults
			data, err := bodycap.ReadForgeBodyUpTo(r.Body, "faults", 1<<20)
			if err != nil {
				fail(w, 400, err.Error())
				return
			}
			dec := json.NewDecoder(bytes.NewReader(data))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&next); err != nil {
				fail(w, 400, err.Error())
				return
			}
			f.fault = next
		}
		reply(w, 200, f.fault)
		return
	}

	isGit := strings.Contains(r.URL.Path, ".git/")
	if !f.authorized(r) {
		f.mu.Lock()
		f.st.Requests["unauthorized"]++
		f.mu.Unlock()
		w.Header().Set("WWW-Authenticate", `Basic realm="fake"`)
		fail(w, 401, "Bad credentials")
		return
	}
	body, err := bodycap.ReadForgeBodyUpTo(r.Body, "request", 1<<30)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	write := r.Method != http.MethodGet && r.Method != http.MethodHead
	kind := "read"
	if isGit {
		kind = "git_read"
		// Before a large push git sends an empty "0000" to test the connection. That is not a write.
		write = write && strings.HasSuffix(r.URL.Path, "/git-receive-pack") && string(body) != "0000"
	}
	if write {
		kind = strings.Replace(kind, "read", "write", 1)
	}
	faults, wait, limit := f.enter(kind, write)
	defer f.leave()
	if limit != "" {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		if f.gitlab {
			http.Error(w, "Retry later", http.StatusTooManyRequests)
			return
		}
		if isGit { // git shows a plain text answer to the user
			http.Error(w, limit, http.StatusForbidden)
			return
		}
		fail(w, 403, limit)
		return
	}
	select {
	case <-time.After(time.Duration(faults.LatencyMS) * time.Millisecond):
	case <-r.Context().Done():
		return
	}
	if f.roll("before_502", faults.Before502) {
		http.Error(w, "Bad Gateway", http.StatusBadGateway)
		return
	}
	// From here on a write goes through even when the client hangs up, as on a real server.
	r = r.WithContext(context.WithoutCancel(r.Context()))
	r.Body, r.ContentLength, r.TransferEncoding = io.NopCloser(bytes.NewReader(body)), int64(len(body)), nil
	serve, repo := f.api, ""
	if isGit {
		serve = f.smartHTTP
		repo, _, _ = strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), ".git/")
	} else if m := apiPath.FindStringSubmatch(r.URL.Path); m != nil {
		repo = m[1]
	}
	if f.gitlab && !isGit {
		serve = f.labAPI
		if repo, _ = labRepo(r); repo == "" && !write {
			switch r.URL.Path {
			case "/api/v4/user":
				reply(w, 200, labUser(f.login(r)))
				return
			case "/api/v4/personal_access_tokens/self":
				reply(w, 200, map[string]any{"id": 1, "name": "fleet", "scopes": []string{"api"}, "expires_at": time.Now().AddDate(0, 0, 90).Format(time.DateOnly)})
				return
			}
		}
	}
	if !f.gitlab && !isGit && !write && r.URL.Path == "/user" {
		reply(w, 200, map[string]any{"login": f.login(r), "id": labUser(f.login(r))["id"]})
		return
	}
	if !goodRepo.MatchString(repo) || !f.hasRepo(repo) {
		fail(w, 404, "Not Found")
		return
	}
	if err := f.notice(repo); err != nil {
		fail(w, 500, err.Error())
		return
	}
	if !write {
		serve(w, r)
		return
	}
	answer := &buffer{header: http.Header{}, code: 200}
	f.apply.Lock()
	serve(answer, r)
	f.apply.Unlock()
	if f.roll("after_502", faults.After502) {
		http.Error(w, "Bad Gateway", http.StatusBadGateway)
		return
	}
	if f.roll("after_cut", faults.AfterCut) {
		panic(http.ErrAbortHandler)
	}
	for k, v := range answer.header {
		w.Header()[k] = v
	}
	w.WriteHeader(answer.code)
	_, _ = w.Write(answer.body.Bytes())
}

func (f *Forge) authorized(r *http.Request) bool { return f.login(r) != "" }

// login says who asks: the token itself is one account, "<token>-<app>" is the App of that name.
func (f *Forge) login(r *http.Request) string {
	kind, tok, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if own := r.Header.Get("PRIVATE-TOKEN"); f.gitlab && own != "" {
		tok = own
	} else if _, pass, ok := r.BasicAuth(); ok {
		tok = pass
	} else if !strings.EqualFold(kind, "bearer") && !strings.EqualFold(kind, "token") {
		return ""
	}
	bot := "[bot]"
	if f.gitlab {
		bot = ""
	}
	if tok == f.token {
		return "fleet" + bot
	}
	if app, ok := strings.CutPrefix(tok, f.token+"-"); ok && app != "" {
		return app + bot
	}
	return ""
}

// enter counts a request and says whether a rate limit stops it.
func (f *Forge) enter(kind string, write bool) (faults Faults, wait time.Duration, limit string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.busy++
	f.st.MaxConcurrency = max(f.st.MaxConcurrency, f.busy)
	f.st.Requests[kind]++
	if f.busy > f.maxConcurrent {
		f.st.Limited++
		return faults, 0, "You have exceeded a secondary rate limit. Please wait before you try again."
	}
	if write {
		now := time.Now()
		f.st.WriteTimes = slices.DeleteFunc(f.st.WriteTimes, func(t time.Time) bool { return now.Sub(t) >= time.Hour })
		if len(f.st.WriteTimes) >= f.writesPerHour {
			f.st.Limited++
			if len(f.st.WriteTimes) > 0 {
				wait = time.Hour - now.Sub(f.st.WriteTimes[0])
			}
			return faults, wait, "You have exceeded a secondary rate limit for content creation. Please wait before you try again."
		}
		f.st.WriteTimes = append(f.st.WriteTimes, now)
	}
	return f.fault, 0, ""
}

func (f *Forge) leave() {
	f.mu.Lock()
	f.busy--
	f.mu.Unlock()
}

func (f *Forge) roll(name string, p float64) bool {
	if rand.Float64() >= p {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fault == (Faults{}) { // switched off meanwhile, or Count used up
		return false
	}
	if f.fault.Count == 1 {
		f.fault = Faults{}
	} else if f.fault.Count > 1 {
		f.fault.Count--
	}
	f.st.Injected[name]++
	return true
}

func (f *Forge) smartHTTP(w http.ResponseWriter, r *http.Request) {
	name, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), ".git/")
	config := []string{"safe.directory", "*", "receive.autogc", "false", "uploadpack.allowReachableSHA1InWant", "true"}
	if f.gitlab {
		config = append(config, "core.hooksPath", filepath.Join(f.dir, "hooks"))
	}
	env := []string{"GIT_PROJECT_ROOT=" + f.dir, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=fake", "FAKE_LOGIN=" + f.login(r), "GIT_CONFIG_NOSYSTEM=1",
		"GIT_PROTOCOL=" + r.Header.Get("Git-Protocol"), "GIT_CONFIG_COUNT=" + strconv.Itoa(len(config)/2)}
	for i := 0; i < len(config); i += 2 {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i/2, config[i]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i/2, config[i+1]))
	}
	(&cgi.Handler{Path: f.backend, Root: "/", Dir: f.dir, Env: env, Stderr: io.Discard}).ServeHTTP(w, r)
	if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git-receive-pack") {
		if err := f.sync(name); err != nil {
			log.Printf("fake forge: record push to %s: %v", name, err)
		}
	}
}

var (
	goodRepo = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*(/[A-Za-z0-9_][A-Za-z0-9_.-]*){1,3}$`)
	apiPath  = regexp.MustCompile(`^/repos/([^/]+/[^/]+)(/.*)?$`)
	refPath  = regexp.MustCompile(`^/git/ref/heads/(.+)$`)
	prPath   = regexp.MustCompile(`^/pulls/(\d+)(/reviews)?$`)
	runsPath = regexp.MustCompile(`^/commits/([^/]+)/check-runs$`)
)

func (f *Forge) api(w http.ResponseWriter, r *http.Request) {
	m := apiPath.FindStringSubmatch(r.URL.Path)
	repo, rest := m[1], m[2]
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.denied(repo, r.URL.Path) {
		fail(w, 403, "Resource not accessible by integration")
		return
	}
	if f.checksAPI(w, r, repo, rest) {
		return
	}
	get, post := r.Method == http.MethodGet, r.Method == http.MethodPost
	switch {
	case get && rest == "":
		reply(w, 200, map[string]any{"full_name": repo, "default_branch": "main"})
	case get && refPath.MatchString(rest):
		name := refPath.FindStringSubmatch(rest)[1]
		sha := f.branch(repo, name)
		if sha == "" {
			fail(w, 404, "Not Found")
			return
		}
		reply(w, 200, map[string]any{"ref": "refs/heads/" + name, "object": map[string]string{"type": "commit", "sha": sha}})
	case get && rest == "/pulls":
		f.listPRs(w, r, repo)
	case post && rest == "/pulls":
		f.openPR(w, r, repo)
	case prPath.MatchString(rest):
		m := prPath.FindStringSubmatch(rest)
		n, _ := strconv.Atoi(m[1])
		i := slices.IndexFunc(f.st.PRs, func(p *PR) bool { return p.Repo == repo && p.Number == n })
		if i < 0 {
			fail(w, 404, "Not Found")
			return
		}
		pr := f.st.PRs[i]
		switch {
		case get && m[2] == "":
			own := *pr // the real one names the repository of the branch, by which a fork is told apart
			own.Head.Repo.Name = repo
			reply(w, 200, own)
		case get:
			reply(w, 200, append([]Review{}, pr.Reviews...))
		case post && m[2] != "":
			f.review(w, r, pr)
		case r.Method == http.MethodPatch && m[2] == "":
			f.editPR(w, r, pr)
		default:
			fail(w, 404, "Not Found")
		}
	case post && rest == "/check-runs":
		run := CheckRun{Status: "queued"}
		if !read(w, r, &run) {
			return
		}
		if run.Name == "" || run.HeadSHA == "" {
			fail(w, 422, "Validation Failed", "name and head_sha are required")
			return
		}
		f.st.NextID++
		run.Repo, run.ID = repo, f.st.NextID
		f.st.CheckRuns = append(f.st.CheckRuns, run)
		f.applied(w, 201, run, "check_run", repo, run.Name, run.HeadSHA)
	default:
		fail(w, 404, "Not Found")
	}
}

// applied logs a write, saves it, and only then answers.
func (f *Forge) applied(w http.ResponseWriter, code int, answer any, kind, repo, target, to string) {
	f.st.Writes = append(f.st.Writes, Write{At: time.Now().UTC(), Kind: kind, Repo: repo, Target: target, To: to})
	if err := f.save(); err != nil {
		log.Printf("fake forge: save: %v", err)
	}
	reply(w, code, answer)
}

func (f *Forge) listPRs(w http.ResponseWriter, r *http.Request, repo string) {
	q := r.URL.Query()
	state := q.Get("state")
	if state == "" {
		state = "open"
	}
	size, page := 30, 1
	if n, err := strconv.Atoi(q.Get("per_page")); err == nil && n > 0 {
		size = min(n, 100)
	}
	if n, err := strconv.Atoi(q.Get("page")); err == nil && n > 0 {
		page = n
	}
	list := []PR{}
	for _, pr := range slices.Backward(f.st.PRs) { // newest first
		if pr.Repo != repo || state != "all" && pr.State != state || q.Get("base") != "" && pr.Base.Ref != q.Get("base") {
			continue
		}
		// Like GitHub, ignore a head filter that is not "owner:branch".
		if head := q.Get("head"); strings.Contains(head, ":") && pr.Head.Label != head {
			continue
		}
		one := *pr
		if one.Head.Repo.Name == "" { // a test may name a fork
			one.Head.Repo.Name = repo
		}
		list = append(list, one)
	}
	from := min((page-1)*size, len(list))
	reply(w, 200, list[from:min(from+size, len(list))])
}

func (f *Forge) openPR(w http.ResponseWriter, r *http.Request, repo string) {
	var in struct {
		Title, Body, Head, Base string
		Draft                   bool
	}
	if !read(w, r, &in) {
		return
	}
	owner, _, _ := strings.Cut(repo, "/")
	head := strings.TrimPrefix(in.Head, owner+":")
	headSHA, baseSHA := f.branch(repo, head), f.branch(repo, in.Base)
	last := 0
	for _, pr := range f.st.PRs {
		if pr.Repo != repo {
			continue
		}
		last = max(last, pr.Number)
		if pr.State == "open" && pr.Head.Ref == head && pr.Base.Ref == in.Base {
			fail(w, 422, "Validation Failed", "A pull request already exists for "+owner+":"+head+".")
			return
		}
	}
	switch {
	case in.Title == "":
		fail(w, 422, "Validation Failed", "title is missing")
		return
	case headSHA == "" || baseSHA == "":
		fail(w, 422, "Validation Failed", "head or base is invalid")
		return
	}
	if _, err := f.git(repo, "merge-base", "--is-ancestor", headSHA, baseSHA); err == nil {
		fail(w, 422, "Validation Failed", "No commits between "+in.Base+" and "+head)
		return
	}
	pr := &PR{Repo: repo, Number: last + 1, State: "open", Draft: in.Draft, Title: in.Title, Body: in.Body,
		Head: gitRef{Ref: head, SHA: headSHA, Label: owner + ":" + head}, Base: gitRef{Ref: in.Base, SHA: baseSHA},
		URL: fmt.Sprintf("https://fake.invalid/%s/pull/%d", repo, last+1), CreatedAt: time.Now().UTC(), User: User{f.login(r)}}
	f.st.PRs = append(f.st.PRs, pr)
	f.applied(w, 201, pr, "open_pr", repo, head, strconv.Itoa(pr.Number))
}

func (f *Forge) editPR(w http.ResponseWriter, r *http.Request, pr *PR) {
	var in struct{ Title, Body, State *string }
	if !read(w, r, &in) {
		return
	}
	if in.State != nil && *in.State != pr.State {
		switch {
		case *in.State == "closed":
			now := time.Now().UTC()
			pr.State, pr.ClosedAt = "closed", &now
		case *in.State == "open" && !pr.Merged && f.branch(pr.Repo, pr.Head.Ref) != "":
			pr.State, pr.ClosedAt = "open", nil
		default:
			fail(w, 422, "Validation Failed", "state cannot be changed")
			return
		}
	}
	if in.Title != nil {
		pr.Title = *in.Title
	}
	if in.Body != nil {
		pr.Body = *in.Body
	}
	f.applied(w, 200, pr, "edit_pr", pr.Repo, strconv.Itoa(pr.Number), pr.State)
}

func (f *Forge) review(w http.ResponseWriter, r *http.Request, pr *PR) {
	var in struct {
		Body, Event string
		CommitID    string `json:"commit_id"`
	}
	if !read(w, r, &in) {
		return
	}
	state, ok := map[string]string{"APPROVE": "APPROVED", "REQUEST_CHANGES": "CHANGES_REQUESTED", "COMMENT": "COMMENTED", "": "PENDING"}[in.Event]
	if !ok {
		fail(w, 422, "Validation Failed", "unknown event")
		return
	}
	if in.CommitID == "" {
		in.CommitID = pr.Head.SHA
	}
	who := User{f.login(r)}
	if state == "APPROVED" && who == pr.User {
		fail(w, 422, "Unprocessable Entity", "Can not approve your own pull request")
		return
	}
	f.st.NextID++
	rev := Review{ID: f.st.NextID, State: state, Body: in.Body, CommitID: in.CommitID, User: who, At: time.Now().UTC()}
	pr.Reviews = append(pr.Reviews, rev)
	f.applied(w, 200, rev, "review", pr.Repo, strconv.Itoa(pr.Number), state)
}

// buffer holds an answer until it is decided whether the client gets it.
type buffer struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func (b *buffer) Header() http.Header         { return b.header }
func (b *buffer) WriteHeader(code int)        { b.code = code }
func (b *buffer) Write(p []byte) (int, error) { return b.body.Write(p) }

func read(w http.ResponseWriter, r *http.Request, into any) bool {
	data, err := bodycap.ReadForgeBodyUpTo(r.Body, "request", 32<<20)
	if err == nil {
		err = json.Unmarshal(data, into)
	}
	if err != nil {
		fail(w, 400, "Problems parsing JSON")
		return false
	}
	return true
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, message string, details ...string) {
	out := map[string]any{"message": message}
	if len(details) > 0 {
		list := []map[string]string{}
		for _, d := range details {
			list = append(list, map[string]string{"code": "custom", "message": d})
		}
		out["errors"] = list
	}
	reply(w, code, out)
}

// SeedRepo creates <dir>/<repo>.git with main at ref, taken from a local repository or a bundle. It leaves an existing main alone
// and reports false.
func SeedRepo(dir, repo, from, ref string) (bool, error) {
	if !goodRepo.MatchString(repo) {
		return false, fmt.Errorf("bad repository name %q", repo)
	}
	from, err := filepath.Abs(from)
	if err != nil {
		return false, err
	}
	dst := filepath.Join(dir, filepath.FromSlash(repo)+".git")
	run := func(args ...string) error {
		out, err := exec.Command("git", append([]string{"-c", "safe.directory=*"}, args...)...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, out)
		}
		return nil
	}
	if run("--git-dir", dst, "rev-parse", "--verify", "--quiet", "refs/heads/main") == nil {
		return false, nil
	}
	if err := run("init", "--quiet", "--bare", "--initial-branch=main", dst); err != nil {
		return false, err
	}
	return true, run("--git-dir", dst, "fetch", "--quiet", "--no-tags", from, "+"+ref+":refs/heads/main")
}
