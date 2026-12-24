package cred

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

func refuses(t *testing.T, name string, err error, code int, text string) {
	t.Helper()
	if err == nil || kit.ExitCodeOf(err) != code || !strings.Contains(err.Error(), text) {
		t.Errorf("%s: %v (exit %d); want exit %d and %q", name, err, kit.ExitCodeOf(err), code, text)
	}
}

func TestMissingAdapterRefuses(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var rows []string
	audit := func(verb string, err error, _ string) { rows = append(rows, fmt.Sprint(verb, " ", err != nil)) }
	const tail = " adapter is not wired — refusing rather than running the operation without that control"
	_, err := GitHub(Mint{}, http.DefaultClient, nil)
	refuses(t, "github, no audit", err, kit.ExitRefused, "the Audit"+tail)
	_, err = GitHub(Mint{}, nil, audit)
	refuses(t, "github, no client", err, kit.ExitRefused, "the HTTP"+tail)
	_, err = GitLab("worker", "https://gitlab.com/api/v4", true, http.DefaultClient, nil)
	refuses(t, "gitlab, no audit", err, kit.ExitRefused, "the Audit"+tail)
	_, err = GitLab("worker", "https://gitlab.com/api/v4", true, nil, audit)
	refuses(t, "gitlab, no client", err, kit.ExitRefused, "the HTTP"+tail)
	if len(rows) != 2 || !strings.HasSuffix(rows[0], "true") || rows[1] != "rotate true" {
		t.Errorf("audited %q; want one row for each refusal that has an audit", rows)
	}
}

func TestMintAdmission(t *testing.T) {
	good := Mint{Host: GitHubHost, Role: "worker", App: "a-worker", AppID: "7", Owner: "o"}
	narrow := good
	narrow.Scope, narrow.Repository, narrow.TokenPath = ScopeReadOnly, "r", "/x/out"
	for _, m := range []Mint{good, narrow} {
		if err := m.admit(); err != nil {
			t.Errorf("%+v: %v; want it admitted", m, err)
		}
	}
	for _, c := range []struct {
		from Mint
		edit func(*Mint)
		want string
	}{
		{good, func(m *Mint) { m.Host = "github.example" }, `host "github.example" is not github.com`},
		{good, func(m *Mint) { m.Role = "nobody" }, "nobody"},
		{good, func(m *Mint) { m.App = "../x" }, `App name "../x" for role worker is not a valid App binding`},
		{good, func(m *Mint) { m.AppID = " " }, `no App ID for App "a-worker"`},
		{good, func(m *Mint) { m.Scope = "admin" }, `scope "admin" is not admitted`},
		{good, func(m *Mint) { m.Repository = "r" }, "a repository narrowing is admitted only with the read-only scope"},
		{good, func(m *Mint) { m.InstallID = "1x" }, `installation id "1x" is not an installation id (digits only)`},
		{good, func(m *Mint) { m.Owner = " " }, "no account named for the worker App token"},
		{narrow, func(m *Mint) { m.Owner = "" }, "it needs the repository's owner"},
		{narrow, func(m *Mint) { m.Repository = "" }, `repository "" is not a repository name`},
		{narrow, func(m *Mint) { m.TokenPath = "out" }, "written only to an absolute caller-named path"},
		{narrow, func(m *Mint) { m.Fresh = true }, "never cached, so --fresh and --ttl do not apply to it"},
		{narrow, func(m *Mint) { m.PathOnly = true }, "never cached, so --fresh and --ttl do not apply to it"},
	} {
		m := c.from
		c.edit(&m)
		refuses(t, c.want, m.admit(), kit.ExitRefused, c.want)
	}
}

func TestMinterThatLeavesNoToken(t *testing.T) {
	empty := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(empty, []byte(" \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"":            "the token minter returned no path for the worker App installation token on o",
		empty:         "is empty",
		empty + "not": "cannot read the worker App installation token at",
	} {
		_, err := mintedToken("worker", "o", path)
		refuses(t, "path "+path, err, kit.ExitUnverifiable, want)
	}
}

func TestCustodyLinkSurvivesRotation(t *testing.T) {
	dir := t.TempDir()
	file, link := filepath.Join(dir, "real"), filepath.Join(dir, "link")
	if err := os.WriteFile(file, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if err := saveCustody(link, "new"); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Lstat(link)
	if got, _ := os.ReadFile(file); string(got) != "new" || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("file holds %q, link mode %v; want the new token behind the same link", got, fi.Mode())
	}
}

func TestTokenAnswerWithoutAToken(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "null") }))
	defer s.Close()
	c := &http.Client{Transport: sendTo(s.URL)}
	if tok, err := rotateToken(c, s.URL, "x"); err == nil {
		t.Errorf("a null answer gave %+v; want an error", tok)
	}
}

type sendTo string

func (s sendTo) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = "http", strings.TrimPrefix(string(s), "http://")
	return http.DefaultTransport.RoundTrip(r)
}
