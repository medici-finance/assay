//go:build unix

package serve_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/forgeread/mirror"
	"github.com/medici-finance/assay/forgeread/refresh"
	"github.com/medici-finance/assay/forgeread/service"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/auth"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/serve"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/server"
	"github.com/medici-finance/assay/tools/desk/internal/forgeservice/servetest"
)

const (
	repo   = "example-org/tracker"
	canary = "private canary title"
)

func roster(t *testing.T, forge string) {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "assay")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	text := "ASSAY_BLESS_LOGIN=ada:2001\nASSAY_TRUSTED_LOGINS=ada:2001\nASSAY_ALLOWED_REPOS=" + repo + ":ci:private\n" +
		"ASSAY_REPO_FORGES=" + repo + "=" + forge + "\n"
	if err := os.WriteFile(filepath.Join(dir, "roster.env"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	deskkit.ReloadConfig()
	t.Cleanup(deskkit.ReloadConfig)
}

func start(t *testing.T) (*servetest.Stack, *atomic.Int64) {
	t.Helper()
	roster(t, "github")
	calls := &atomic.Int64{}
	forge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{"repository":{"nameWithOwner":"`+repo+`","newest":{"nodes":[{"updatedAt":"2026-09-01T00:00:00Z"}]},"issues":{"totalCount":1,`+
			`"pageInfo":{"hasNextPage":false,"endCursor":"end"},"nodes":[{"number":1,"title":"`+canary+`","state":"OPEN","createdAt":"2026-01-01T00:00:00Z",`+
			`"updatedAt":"2026-09-01T00:00:00Z","author":{"login":"someone","databaseId":7,"__typename":"User"}}]}}}}`)
	}))
	t.Cleanup(forge.Close)
	return servetest.Start(t, servetest.Options{Repository: repo, ForgeAddr: strings.TrimPrefix(forge.URL, "http://"), MaxAge: time.Hour}), calls
}

// post sends one raw page request, bypassing the reader's own checks.
func post(t *testing.T, s *servetest.Stack, path string, grant auth.SignedGrant, change func(*service.Request)) (int, []byte, service.MirrorPageRequest) {
	t.Helper()
	p := s.Policy
	q := service.MirrorPageRequest{Schema: service.MirrorPageSchema, Limit: 10, Query: service.Request{
		Schema: service.Schema, ID: "raw", Repository: p.Scope.Repository, Operation: service.MirrorQuery,
		Scope: service.Scope{Repositories: []mirror.RepositoryID{p.Scope.Repository}, AdmissionID: p.Scope.AdmissionID,
			AccessEpoch: p.Caller.AccessEpoch, CallerID: p.Caller.ID, RepresentedActor: p.Actor},
		Mirror: &service.MirrorRequest{Kind: p.Scope.Kind, MaxAgeMS: time.Hour.Milliseconds()},
	}}
	if change != nil {
		change(&q.Query)
	}
	body, err := service.EncodeMirrorPageRequest(q)
	if err != nil {
		t.Fatal(err)
	}
	r, err := http.NewRequest(http.MethodPost, "http://127.0.0.1"+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	if len(grant.Payload) != 0 {
		header, err := auth.EncodeGrantHeader(grant)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set(auth.GrantHeader, header)
	}
	c := &http.Client{Timeout: time.Minute, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", s.ServerConfig.Socket)
	}}}
	resp, err := c.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, data, q
}

// refused checks a permission answer that says nothing about what is stored: no row, no count, no
// coverage, no version and no retry time.
func refused(t *testing.T, name string, status int, data []byte, q service.MirrorPageRequest) {
	t.Helper()
	if bytes.Contains(data, []byte(canary)) {
		t.Fatalf("%s: a refusal carried a stored row", name)
	}
	if status != http.StatusOK {
		if len(data) != 0 {
			t.Fatalf("%s: HTTP %d carried a body: %s", name, status, data)
		}
		return
	}
	got, err := service.DecodeMirrorPageResponse(data, q)
	m := got.Metadata
	if err != nil || m.State != service.Permission || got.Page != nil || got.Restart || m.Cached != nil || m.Source != nil || m.RetryAt != nil || m.Complete != nil && *m.Complete {
		t.Fatalf("%s: %v, not a bare permission refusal: %s", name, err, data)
	}
}

// TestServedAccess — a warm copy answers its own caller; every other request, and that caller after
// either kind of withdrawal, gets a refusal that reveals nothing and costs the forge nothing.
func TestServedAccess(t *testing.T) {
	s, calls := start(t)
	grant := s.Grant(t)
	served := func(name string) {
		t.Helper()
		status, data, q := post(t, s, server.MirrorPageRoute, grant, nil)
		got, err := service.DecodeMirrorPageResponse(data, q)
		if status != http.StatusOK || err != nil || got.Page == nil || len(got.Page.Snapshot.Records) != 1 || !bytes.Contains(data, []byte(canary)) {
			t.Fatalf("%s: HTTP %d, %v: %s", name, status, err, data)
		}
	}
	served("warm")
	if calls.Load() != 1 {
		t.Fatalf("%d forge requests", calls.Load())
	}
	forged := auth.SignedGrant{Payload: grant.Payload, Signature: make([]byte, len(grant.Signature))}
	other := mirror.RepositoryID{Provider: mirror.GitHub, Host: "github.com", Path: "example-org/other"}
	for _, c := range []struct {
		name   string
		path   string
		grant  auth.SignedGrant
		change func(*service.Request)
	}{
		{"no grant", server.MirrorPageRoute, auth.SignedGrant{}, nil},
		{"forged grant", server.MirrorPageRoute, forged, nil},
		{"another caller", server.MirrorPageRoute, grant, func(q *service.Request) { q.Scope.CallerID = "someone-else" }},
		{"another epoch", server.MirrorPageRoute, grant, func(q *service.Request) { q.Scope.AccessEpoch = "access-0" }},
		{"another repository", server.MirrorPageRoute, grant, func(q *service.Request) {
			q.Repository, q.Scope.Repositories = other, []mirror.RepositoryID{other}
		}},
		{"another kind", server.MirrorPageRoute, grant, func(q *service.Request) { q.Mirror.Kind = mirror.Changes }},
		{"another route", "/", grant, nil},
	} {
		status, data, q := post(t, s, c.path, c.grant, c.change)
		refused(t, c.name, status, data, q)
	}

	token := s.ServerConfig.TokenFile
	if err := os.Rename(token, token+".held"); err != nil {
		t.Fatal(err)
	}
	status, data, q := post(t, s, server.MirrorPageRoute, grant, nil)
	refused(t, "token file withdrawn", status, data, q)
	if err := os.Rename(token+".held", token); err != nil {
		t.Fatal(err)
	}
	served("token file restored")

	s.Revoke(t)
	status, data, q = post(t, s, server.MirrorPageRoute, grant, nil) // the caller kept a copy of its grant
	refused(t, "grant revoked", status, data, q)
	if calls.Load() != 1 {
		t.Fatalf("refusals reached the forge: %d requests", calls.Load())
	}
}

// TestRunRefusesBeforeItListens — a wrong input ends the start with an error and no socket.
func TestRunRefusesBeforeItListens(t *testing.T) {
	s, calls := start(t)
	s.StopServer(t)
	base := s.ServerConfig
	public := filepath.Join(t.TempDir(), "public")
	if err := os.WriteFile(public, []byte("value\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*serve.Config){
		"no authority":             func(c *serve.Config) { c.Authority.BootstrapDir = "/nonexistent" },
		"unknown launch":           func(c *serve.Config) { c.Authority.LaunchID = "other" },
		"token readable by others": func(c *serve.Config) { c.TokenFile = public },
		"repository not admitted":  func(c *serve.Config) { c.Repository = "example-org/other" },
		"wrong runtime password":   func(c *serve.Config) { c.Database.PasswordFile = c.TokenFile },
		"no database":              func(c *serve.Config) { c.Database.Port = 1 },
		"provenance":               func(c *serve.Config) { c.Provenance = "other" },
		"no limit":                 func(c *serve.Config) { c.Limits.MaxRecords = 0 },
	} {
		c := base
		change(&c)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err := serve.Run(ctx, c, io.Discard, serve.Fixture{})
		cancel()
		if err == nil || errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s: started, or did not refuse: %v", name, err)
		}
		if _, serr := os.Lstat(base.Socket); !os.IsNotExist(serr) {
			t.Fatalf("%s: left a socket: %v", name, serr)
		}
	}
	roster(t, "gitlab")
	if err := serve.Run(context.Background(), base, io.Discard, serve.Fixture{}); deskkit.ExitCodeOf(err) != deskkit.ExitRefused {
		t.Errorf("a GitLab repository was not refused: %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("a refused start made %d forge requests", calls.Load())
	}
}

// TestRunRefusesRareFullWalks — how long a deleted issue can stay listed is a stated bound, so a
// policy that would stretch it does not serve.
func TestRunRefusesRareFullWalks(t *testing.T) {
	roster(t, "github")
	s := servetest.Start(t, servetest.Options{Repository: repo, ForgeAddr: "127.0.0.1:1", MaxAge: time.Hour, Stopped: true,
		Limits: func(l *refresh.Limits) { l.Refresh.FullInventoryInterval = serve.MaxInventoryInterval + time.Second }})
	err := serve.Run(context.Background(), s.ServerConfig, io.Discard, serve.Fixture{})
	if !errors.Is(err, serve.ErrConfig) || !strings.Contains(err.Error(), "between full walks") {
		t.Fatalf("not refused: %v", err)
	}
}

func TestLoadConfigIsClosed(t *testing.T) {
	good := serve.Config{Schema: serve.ConfigSchema, Repository: repo, Socket: "/x/s", TokenFile: "/x/t", Provenance: deskkit.MirrorOpenIssuesProvenance,
		Authority: serve.AuthorityConfig{BootstrapDir: "/x/b", CurrentSocket: "/x/c", LaunchID: "launch", IOTimeoutMS: 1},
		Database:  serve.DatabaseConfig{Host: "127.0.0.1", Port: 1, Name: "d", RuntimeRole: "r", OperatorRole: "o", PasswordFile: "/x/p", CAFile: "/x/ca", TimeoutMS: 1},
		Limits:    serve.LimitsConfig{CallerPerWindow: 1, AdmissionPerWindow: 1, SourcePerWindow: 1, PerFill: 1, Concurrent: 1, Reservations: 1, PollIntervalMS: 1, MaxRecords: 1, MaxBytes: 1}}
	raw, err := json.Marshal(good)
	if err != nil {
		t.Fatal(err)
	}
	load := func(body string) error {
		p := filepath.Join(t.TempDir(), "c.json")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := serve.LoadConfig(p)
		return err
	}
	if err := load(string(raw)); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"empty":         "",
		"trailing":      string(raw) + "{}",
		"unknown field": strings.Replace(string(raw), `{"schema"`, `{"fallback":true,"schema"`, 1),
		"relative path": strings.Replace(string(raw), `"/x/s"`, `"s"`, 1),
		"other schema":  strings.Replace(string(raw), serve.ConfigSchema, "v0", 1),
		"zero limit":    strings.Replace(string(raw), `"reservations":1`, `"reservations":0`, 1),
	} {
		if err := load(body); !errors.Is(err, serve.ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := serve.LoadConfig("relative.json"); !errors.Is(err, serve.ErrConfig) {
		t.Error("a relative path was accepted")
	}
}
