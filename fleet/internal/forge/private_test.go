package forge_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

// Only a forge that says so makes a repository private. An answer that says nothing, or none, is an error and never a yes.
func TestIsTheRepositoryPrivate(t *testing.T) {
	var code int
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := map[string]string{"/repos/o/r": "Bearer own", "/api/v4/projects/g%2Fsub%2Fr": "own"}[r.URL.EscapedPath()]
		if got := r.Header.Get("Authorization"); r.Method != "GET" || want == "" || got != want && got != "Bearer own" && r.Header.Get("Private-Token") != want {
			t.Errorf("%s %s as %q", r.Method, r.URL.EscapedPath(), got)
		}
		w.WriteHeader(code)
		_, _ = fmt.Fprint(w, body)
	}))
	defer srv.Close()
	for _, c := range []struct {
		kind      string
		code      int
		body      string
		yes, sure bool
	}{
		{forge.GitHub, 200, `{"private":true,"visibility":"private"}`, true, true}, {forge.GitHub, 200, `{"private":false,"visibility":"public"}`, false, true}, {forge.GitHub, 200, `{}`, false, false},
		{forge.GitHub, 200, `{"private":true,"visibility":"internal"}`, false, true}, {forge.GitHub, 200, `{"private":true,"visibility":"shared"}`, false, true},
		{forge.GitHub, 200, `{"private":false,"visibility":"private"}`, false, true}, {forge.GitHub, 200, `{"private":true}`, false, false}, {forge.GitHub, 200, `{"private":false}`, false, true},
		{forge.GitLab, 200, `{"visibility":"shared"}`, false, true},
		{forge.GitHub, 404, `{}`, false, false}, {forge.GitHub, 502, ``, false, false}, {forge.GitHub, 200, `<html>`, false, false},
		{forge.GitLab, 200, `{"visibility":"private"}`, true, true}, {forge.GitLab, 200, `{"visibility":"internal"}`, false, true},
		{forge.GitLab, 200, `{"visibility":"public"}`, false, true}, {forge.GitLab, 200, `{}`, false, false}, {forge.GitLab, 401, `{}`, false, false},
	} {
		code, body = c.code, c.body
		repo := "o/r"
		if c.kind == forge.GitLab {
			repo = "g/sub/r"
		}
		f, err := forge.New(forge.Site{Kind: c.kind, API: srv.URL, Git: srv.URL, Repo: repo}, forge.StaticToken("own"))
		if err != nil {
			t.Fatal(err)
		}
		yes, err := f.(interface {
			Private(context.Context) (bool, error)
		}).Private(t.Context())
		if yes != c.yes || (err == nil) != c.sure {
			t.Errorf("%s %d %s: %v, %v", c.kind, c.code, c.body, yes, err)
		}
	}
}
