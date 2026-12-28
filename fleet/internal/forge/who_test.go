package forge_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

type who interface {
	Who(context.Context) (forge.Account, error)
}

// An App says with its own key who it is, since its tokens may not ask. A key that is not accepted is told apart from a forge that is down.
func TestWhoOnGitHub(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "app.pem")
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0o600); err != nil {
		t.Fatal(err)
	}
	const account = "/users" + "/rev[bot]" // in one piece it looks like somebody's home folder
	code, body := map[string]int{}, map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, what, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if strings.Count(what, ".") == 2 {
			what = "key"
		}
		asked := r.Method + " " + r.URL.Path + " with " + what
		answer := map[string]string{
			"GET /app with key": `{"slug":"rev"}`,
			"POST /app/installations/42/access_tokens with key": `{"token":"made","expires_at":"2099-01-01T00:00:00Z"}`,
			"GET " + account + " with made":                     `{"login":"rev[bot]","id":77}`,
			"GET /user with own":                                `{"login":"kim","id":5}`,
		}[asked]
		switch {
		case code[r.URL.Path] != 0:
			w.WriteHeader(code[r.URL.Path])
		case answer == "":
			t.Errorf("asked: %s", asked)
		}
		if other, ok := body[r.URL.Path]; ok {
			answer = other
		}
		_, _ = fmt.Fprint(w, answer)
	}))
	defer srv.Close()
	site := forge.Site{Kind: forge.GitHub, API: srv.URL, Git: srv.URL, Repo: "o/r"}
	const install = "/app/installations/42/access_tokens"
	for _, c := range []struct {
		name   string
		tokens forge.TokenSource // none is an App that has made no token yet
		path   string
		code   int
		body   string
		want   forge.Account
		dead   bool
		fails  bool
	}{
		{name: "an App", want: forge.Account{Login: "rev[bot]", Number: 77}},
		{name: "an App whose number is not told", path: account, code: 404, want: forge.Account{Login: "rev[bot]"}},
		{name: "an App whose key is dead", path: "/app", code: 401, dead: true, fails: true},
		{name: "a forge that is down", path: "/app", code: 502, fails: true},
		{name: "an App whose number cannot be asked for now", path: account, code: 502, want: forge.Account{Login: "rev[bot]"}, fails: true},
		{name: "an App that was refused, as (401) is not said", path: "/app", code: 403, body: "(no)", fails: true},
		{name: "an App without a name", path: "/app", code: 200, body: "{}", fails: true},
		{name: "an App that was taken out of the repository", path: install, code: 404, fails: true},
		{name: "an App whose key died just now", path: install, code: 401, dead: true, fails: true},
		{name: "a forge that went down just now", path: install, code: 502, fails: true},
		{name: "a user", tokens: forge.StaticToken("own"), want: forge.Account{Login: "kim", Number: 5}},
		{name: "a user whose token is dead", tokens: forge.StaticToken("own"), path: "/user", code: 401, dead: true, fails: true},
		{name: "a token without an account", tokens: forge.StaticToken("own"), path: "/user", code: 403},
	} {
		clear(code)
		clear(body)
		code[c.path] = c.code
		if c.body != "" {
			body[c.path] = c.body
		}
		if c.tokens == nil {
			if c.tokens, err = forge.NewAppToken(srv.URL, "7", "42", file, "o/r"); err != nil {
				t.Fatal(err)
			}
		}
		f, err := forge.New(site, c.tokens)
		if err != nil {
			t.Fatal(err)
		}
		got, err := f.(who).Who(t.Context())
		if err == nil && got != c.want || (err != nil) != c.fails || errors.Is(err, forge.ErrCredential) != c.dead {
			t.Errorf("%s: %+v, %v", c.name, got, err)
		}
	}
	clear(code)
	app, err := forge.NewAppToken(srv.URL, "7", "42", file, "o/r")
	if err != nil {
		t.Fatal(err)
	}
	f, err := forge.New(site, app)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, err := f.(who).Who(t.Context()); !errors.Is(err, os.ErrNotExist) {
		t.Error("without its key:", err)
	}
}

// GitLab tells every token whose it is, so a refusal is no answer.
func TestWhoOnGitLabIsNeverUnknown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(403) }))
	defer srv.Close()
	f, err := forge.New(forge.Site{Kind: forge.GitLab, API: srv.URL, Git: srv.URL, Repo: "g/r"}, forge.StaticToken("own"))
	if err != nil {
		t.Fatal(err)
	}
	if a, err := f.(who).Who(t.Context()); !errors.Is(err, forge.ErrRefused) {
		t.Error(a, err)
	}
}
