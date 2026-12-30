// Package githubtest is a stand-in for the few GitHub endpoints the controller uses. The
// statuses, headers and bodies are the ones GitHub documents and sends.
package githubtest

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Reply is an answer a test forces.
type Reply struct {
	Status  int
	Header  map[string]string
	Message string
	// Lost carries the request out and then drops the connection without an answer.
	Lost bool
}

// Token is one the server issued.
type Token struct {
	Repo        string
	Permissions map[string]string
	Expires     time.Time
	Revoked     bool
}

// Run is a stored Check Run.
type Run struct {
	ID         int64             `json:"id"`
	Name       string            `json:"name"`
	HeadSHA    string            `json:"head_sha"`
	ExternalID string            `json:"external_id"`
	Status     string            `json:"status"`
	Conclusion *string           `json:"conclusion"`
	Output     map[string]string `json:"output"`
	App        map[string]any    `json:"app"`
	Repo       string            `json:"-"`
}

// Server is the stand-in. Its fields may be changed between requests.
type Server struct {
	*httptest.Server
	Key          *rsa.PublicKey
	AppID        int64
	Installation int64
	Owner        string
	Repos        map[string][]string // repository name to its commits
	Granted      map[string]string   // what the installation may do
	Now          func() time.Time
	// Force, when set, may answer instead of the server.
	Force func(r *http.Request) *Reply
	// Widen changes what a mint answers and issues, as a misbehaving forge would.
	Widen func(answer map[string]any)

	mu     sync.Mutex
	Tokens map[string]*Token
	Runs   []*Run
	Log    []string // "METHOD path", in order
}

// New starts a server for one App with one installation.
func New(key *rsa.PublicKey, now func() time.Time) *Server {
	s := &Server{Key: key, AppID: 77, Installation: 4242, Owner: "o", Repos: map[string][]string{}, Now: now,
		Granted: map[string]string{"contents": "write", "checks": "write", "metadata": "read"}, Tokens: map[string]*Token{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Count returns how many logged requests start with the prefix.
func (s *Server) Count(prefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, l := range s.Log {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Log = append(s.Log, r.Method+" "+r.URL.Path)
	if s.Force != nil {
		if f := s.Force(r); f != nil {
			if f.Lost {
				s.answer(httptest.NewRecorder(), r)
				panic(http.ErrAbortHandler)
			}
			for k, v := range f.Header {
				w.Header().Set(k, v)
			}
			refuse(w, f.Status, f.Message)
			return
		}
	}
	s.answer(w, r)
}

func refuse(w http.ResponseWriter, status int, message string) {
	send(w, status, map[string]any{"message": message, "documentation_url": "https://docs.github.com/rest", "status": strconv.Itoa(status)})
}

func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) answer(w http.ResponseWriter, r *http.Request) {
	bearer, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 4 && parts[0] == "app" && parts[1] == "installations" && parts[3] == "access_tokens" {
		s.mint(w, r, bearer, parts[2])
		return
	}
	t := s.Tokens[bearer]
	if t == nil || t.Revoked || !s.Now().Before(t.Expires) {
		refuse(w, 401, "Bad credentials")
		return
	}
	if r.Method == "DELETE" && r.URL.Path == "/installation/token" {
		t.Revoked = true
		w.WriteHeader(204)
		return
	}
	if len(parts) < 4 || parts[0] != "repos" || !strings.EqualFold(parts[1]+"/"+parts[2], t.Repo) {
		refuse(w, 404, "Not Found")
		return
	}
	repo, rest := parts[2], parts[3:]
	switch {
	case t.Permissions["checks"] == "":
		refuse(w, 403, "Resource not accessible by integration")
	case r.Method == "GET" && len(rest) == 3 && rest[0] == "commits" && rest[2] == "check-runs":
		s.list(w, r, repo, rest[1])
	case t.Permissions["checks"] != "write":
		refuse(w, 403, "Resource not accessible by integration")
	case r.Method == "POST" && len(rest) == 1 && rest[0] == "check-runs":
		s.create(w, r, repo)
	case r.Method == "PATCH" && len(rest) == 2 && rest[0] == "check-runs":
		s.update(w, r, repo, rest[1])
	default:
		refuse(w, 404, "Not Found")
	}
}

func (s *Server) mint(w http.ResponseWriter, r *http.Request, jwt, installation string) {
	p := strings.Split(jwt, ".")
	if r.Method != "POST" || len(p) != 3 {
		refuse(w, 401, "A JSON web token could not be decoded")
		return
	}
	sig, _ := base64.RawURLEncoding.DecodeString(p[2])
	sum := sha256.Sum256([]byte(p[0] + "." + p[1]))
	raw, _ := base64.RawURLEncoding.DecodeString(p[1])
	var claims struct {
		Iat, Exp int64
		Iss      string
	}
	if rsa.VerifyPKCS1v15(s.Key, crypto.SHA256, sum[:], sig) != nil || json.Unmarshal(raw, &claims) != nil {
		refuse(w, 401, "A JSON web token could not be decoded")
		return
	}
	now := s.Now().Unix()
	if claims.Exp <= now || claims.Exp > now+600 || claims.Iat > now {
		refuse(w, 401, "'Expiration time' claim ('exp') is too far in the future")
		return
	}
	if claims.Iss != strconv.FormatInt(s.AppID, 10) || installation != strconv.FormatInt(s.Installation, 10) {
		refuse(w, 404, "Not Found")
		return
	}
	var ask struct {
		Repositories []string
		Permissions  map[string]string
	}
	_ = json.NewDecoder(r.Body).Decode(&ask)
	repos := []map[string]any{}
	for _, n := range ask.Repositories {
		if _, ok := s.Repos[n]; !ok {
			refuse(w, 422, "There is at least one repository that does not exist or is not accessible to the parent installation.")
			return
		}
		repos = append(repos, map[string]any{"id": 1296269, "name": n, "full_name": s.Owner + "/" + n, "private": true})
	}
	perms := maps.Clone(s.Granted)
	if len(ask.Permissions) > 0 {
		perms = map[string]string{"metadata": "read"}
		for k, v := range ask.Permissions {
			if g := s.Granted[k]; g != v && g != "write" {
				refuse(w, 422, "The permissions requested are not granted to this installation.")
				return
			}
			perms[k] = v
		}
	}
	answer := map[string]any{"token": fmt.Sprintf("ghs_%036d", len(s.Tokens)+1), "expires_at": s.Now().Add(time.Hour).UTC().Format(time.RFC3339), "permissions": perms, "repository_selection": "selected", "repositories": repos}
	if len(repos) == 0 {
		answer["repository_selection"] = "all"
		delete(answer, "repositories")
	}
	if s.Widen != nil {
		s.Widen(answer)
	}
	t := &Token{Permissions: perms, Expires: s.Now().Add(time.Hour)}
	if len(repos) > 0 {
		t.Repo = s.Owner + "/" + ask.Repositories[0]
	}
	s.Tokens[answer["token"].(string)] = t
	send(w, 201, answer)
}

func (s *Server) list(w http.ResponseWriter, r *http.Request, repo, sha string) {
	if !slices.Contains(s.Repos[repo], sha) {
		refuse(w, 422, "No commit found for SHA: "+sha)
		return
	}
	q := r.URL.Query()
	var all []*Run
	for _, c := range slices.Backward(s.Runs) { // newest first, as GitHub does
		app := q.Get("app_id")
		if c.Repo == repo && c.HeadSHA == sha && (q.Get("check_name") == "" || c.Name == q.Get("check_name")) && (app == "" || app == fmt.Sprint(c.App["id"])) {
			all = append(all, c)
		}
	}
	if q.Get("filter") != "all" && len(all) > 1 {
		all = all[:1]
	}
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("per_page"))
	if size == 0 {
		size = 30
	}
	from := min(max(page-1, 0)*size, len(all))
	send(w, 200, map[string]any{"total_count": len(all), "check_runs": append([]*Run{}, all[from:min(from+size, len(all))]...)})
}

type body struct {
	Name       string            `json:"name"`
	HeadSHA    string            `json:"head_sha"`
	ExternalID string            `json:"external_id"`
	Status     string            `json:"status"`
	Conclusion string            `json:"conclusion"`
	Output     map[string]string `json:"output"`
}

var conclusions = []string{"action_required", "cancelled", "failure", "neutral", "success", "skipped", "timed_out"}

// invalid applies GitHub's own checks to a request body.
func (b body) invalid() bool {
	return len(b.Output["summary"]) > 65535 || b.Output["title"] == "" || b.Output["summary"] == "" ||
		b.Status == "completed" && !slices.Contains(conclusions, b.Conclusion) || b.Status != "completed" && b.Conclusion != ""
}

func (s *Server) create(w http.ResponseWriter, r *http.Request, repo string) {
	var b body
	raw, _ := io.ReadAll(r.Body)
	if json.Unmarshal(raw, &b) != nil || b.Name == "" || b.invalid() {
		refuse(w, 422, "Invalid request.")
		return
	}
	if !slices.Contains(s.Repos[repo], b.HeadSHA) {
		refuse(w, 422, "No commit found for SHA: "+b.HeadSHA)
		return
	}
	c := s.Add(repo, b.HeadSHA, b.Name, s.AppID)
	c.ExternalID = b.ExternalID
	c.set(b)
	send(w, 201, c)
}

// Add stores a Check Run directly, as another App would.
func (s *Server) Add(repo, sha, name string, app int64) *Run {
	c := &Run{ID: int64(len(s.Runs)) + 9001, Name: name, HeadSHA: sha, Status: "queued", Repo: repo, App: map[string]any{"id": app, "slug": "app"}}
	s.Runs = append(s.Runs, c)
	return c
}

func (c *Run) set(b body) {
	c.Status, c.Output, c.Conclusion = b.Status, b.Output, nil
	if b.Conclusion != "" {
		c.Conclusion = &b.Conclusion
	}
}

func (s *Server) update(w http.ResponseWriter, r *http.Request, repo, id string) {
	var b body
	raw, _ := io.ReadAll(r.Body)
	for _, c := range s.Runs {
		if c.Repo == repo && strconv.FormatInt(c.ID, 10) == id && c.App["id"] == s.AppID {
			if json.Unmarshal(raw, &b) != nil || b.invalid() {
				refuse(w, 422, "Invalid request.")
				return
			}
			c.set(b)
			send(w, 200, c)
			return
		}
	}
	refuse(w, 404, "Not Found")
}
