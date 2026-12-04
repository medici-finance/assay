package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// The gitlab arm's fetch transport answers git's HTTPS auth with the deskd read credential. That
// answer must go to the cell's own GitLab host and nowhere else: not to a host a redirect from
// that host names, not to an origin pointed at another host, and not to a host a url.*.insteadOf
// rewrite (written directly or pulled in by an include) sends the request to. Each test below
// stands up two loopback TLS servers — the configured GitLab host and a foreign one — and reads
// what the foreign one was sent. Nothing leaves the machine.

const credFixtureToken = "fixture-gitlab-read-token"

// credRecorder is a fixture forge: it answers every request with a Basic challenge and records
// each request, and each Authorization header it is sent.
type credRecorder struct {
	mu       sync.Mutex
	requests int
	auths    []string
}

func (r *credRecorder) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	r.requests++
	if a := req.Header.Get("Authorization"); a != "" {
		r.auths = append(r.auths, a)
	}
	r.mu.Unlock()
	w.Header().Set("WWW-Authenticate", `Basic realm="fixture"`)
	w.WriteHeader(http.StatusUnauthorized)
}

func (r *credRecorder) seen() (int, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.requests, append([]string(nil), r.auths...)
}

// carriesFixtureToken reports whether any recorded header is the deskd credential.
func carriesFixtureToken(auths []string) bool {
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("oauth2:"+credFixtureToken))
	for _, a := range auths {
		if a == want {
			return true
		}
	}
	return false
}

// credFixture is a gitlab cell whose CELL_REPO is a fresh repository and whose GitLab host is
// gitlabURL. The process environment is cut off from the operator's git config, proxies and
// keychain helpers so only the cell's own flags decide what git sends.
func credFixture(t *testing.T, gitlabURL, originURL string) *Cell {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("could-not-check: git not on PATH")
	}
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	repo := filepath.Join(dir, "repo")
	tok := filepath.Join(dir, "gitlab-deskd.token")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tok, []byte(credFixtureToken), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_SSL_NO_VERIFY", "1") // the fixture servers' certificates are self-signed
	for _, k := range []string{"http_proxy", "https_proxy", "HTTP_PROXY", "HTTPS_PROXY", "all_proxy", "ALL_PROXY"} {
		t.Setenv(k, "")
	}
	t.Setenv("NO_PROXY", "*")
	t.Setenv("no_proxy", "*")
	for _, args := range [][]string{{"init", "-q", repo}, {"-C", repo, "remote", "add", "origin", originURL}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	e := &Env{vals: map[string]string{}, set: map[string]bool{}, src: map[string]string{}}
	e.Put("DESKD_GITLAB_TOKEN_FILE", tok)
	return &Cell{Env: e, Forge: "gitlab", ForgeAPIBase: gitlabURL + "/api/v4", Repo: repo}
}

func gitConfig(t *testing.T, repo string, kv ...string) {
	t.Helper()
	args := append([]string{"-C", repo, "config"}, kv...)
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// regression: F-gitlab-helper-scope
func TestGitLabCredReachesOwnHost(t *testing.T) {
	own := &credRecorder{}
	srv := httptest.NewTLSServer(own)
	defer srv.Close()
	c := credFixture(t, srv.URL, srv.URL+"/group/project.git")
	c.gitlabFetchReachable()
	if _, auths := own.seen(); !carriesFixtureToken(auths) {
		t.Fatalf("the configured GitLab host was never answered with the deskd credential (headers seen: %d) — the helper must still serve its own host", len(auths))
	}
}

// regression: F-gitlab-helper-scope
func TestGitLabCredNotOnRedirect(t *testing.T) {
	foreign := &credRecorder{}
	fsrv := httptest.NewTLSServer(foreign)
	defer fsrv.Close()
	own := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, fsrv.URL+r.URL.RequestURI(), http.StatusFound)
	}))
	defer own.Close()
	c := credFixture(t, own.URL, own.URL+"/group/project.git")
	c.gitlabFetchReachable()
	n, auths := foreign.seen()
	if carriesFixtureToken(auths) {
		t.Fatal("a redirect from the GitLab host carried the deskd credential to another host")
	}
	if n != 0 {
		t.Fatalf("a redirect from the GitLab host was followed (%d request(s) reached the redirect target)", n)
	}
}

// regression: F-gitlab-helper-scope
func TestGitLabCredNotOnForeignOrigin(t *testing.T) {
	own := &credRecorder{}
	osrv := httptest.NewTLSServer(own)
	defer osrv.Close()
	foreign := &credRecorder{}
	fsrv := httptest.NewTLSServer(foreign)
	defer fsrv.Close()
	c := credFixture(t, osrv.URL, fsrv.URL+"/group/project.git")
	c.gitlabFetchReachable()
	if n, auths := foreign.seen(); n == 0 {
		t.Fatal("could-not-check: the foreign origin was never contacted")
	} else if carriesFixtureToken(auths) {
		t.Fatal("an origin on another host was answered with the deskd credential")
	}
}

// regression: F-gitlab-helper-scope
func TestGitLabCredNotOnRewrite(t *testing.T) {
	for _, viaInclude := range []bool{false, true} {
		name := "insteadOf"
		if viaInclude {
			name = "includeIf"
		}
		t.Run(name, func(t *testing.T) {
			own := &credRecorder{}
			osrv := httptest.NewTLSServer(own)
			defer osrv.Close()
			foreign := &credRecorder{}
			fsrv := httptest.NewTLSServer(foreign)
			defer fsrv.Close()
			c := credFixture(t, osrv.URL, osrv.URL+"/group/project.git")
			key := "url." + fsrv.URL + "/.insteadOf"
			if viaInclude {
				inc := filepath.Join(filepath.Dir(c.Repo), "rewrite.gitconfig")
				gitConfig(t, c.Repo, "--file", inc, key, osrv.URL+"/")
				gitConfig(t, c.Repo, "includeIf.gitdir:/.path", inc)
			} else {
				gitConfig(t, c.Repo, key, osrv.URL+"/")
			}
			c.gitlabFetchReachable()
			if n, auths := foreign.seen(); n == 0 {
				t.Fatal("could-not-check: the rewrite never sent the request to the foreign host")
			} else if carriesFixtureToken(auths) {
				t.Fatal("a url rewrite carried the deskd credential to another host")
			}
		})
	}
}

// unscopedHelperRE matches a credential helper given a value on the UNSCOPED key, the shape that
// answers for any host git contacts. The bare clearing form (`credential.helper=` closed by its
// quote) does not match.
var unscopedHelperRE = regexp.MustCompile("credential\\.helper=[^\"`\\s]")

// unscopedHelperSites names every non-test Go source in dir that installs a helper on the
// unscoped key.
func unscopedHelperSites(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("could-not-check: no Go sources under %s (%v)", dir, err)
	}
	var hits []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("could-not-check: %v", err)
		}
		if unscopedHelperRE.Match(b) {
			hits = append(hits, filepath.Base(f))
		}
	}
	return hits
}

// The class, not just the one site: no cellctl source installs a helper on the unscoped key. The
// planted fixture is the positive control — a matcher that stopped matching would fail here
// rather than report a clean tree.
//
// regression: F-gitlab-helper-scope
func TestNoUnscopedHelperInCellctl(t *testing.T) {
	if got := unscopedHelperSites(t, filepath.Join("testdata", "credscope")); len(got) != 1 || got[0] != "planted.go" {
		t.Fatalf("positive control: the planted unscoped helper was not flagged (got %v)", got)
	}
	if got := unscopedHelperSites(t, "."); len(got) != 0 {
		t.Fatalf("a credential helper is installed on the unscoped key in %v — scope it as credential.https://<host>.helper", got)
	}
}

// regression: F-gitlab-helper-scope
func TestGitLabCredArgsUnscopedHost(t *testing.T) {
	for _, base := range []string{"", "http://gitlab.example/api/v4", "not a url", "https:///api/v4"} {
		c := &Cell{ForgeAPIBase: base}
		for _, a := range c.gitlabCredArgs() {
			if strings.Contains(a, "DESKD_GITLAB_TOKEN_FILE") {
				t.Fatalf("API base %q: a helper serving the deskd credential was installed with no https host to scope it to: %q", base, a)
			}
		}
	}
}
