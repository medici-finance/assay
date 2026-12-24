package forge_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/medici-finance/assay/rebuild/internal/forge"
)

func TestReadIdentity(t *testing.T) {
	repo := forge.Repo{Owner: "o", Name: "r"}
	for _, c := range []struct {
		f          forge.Forge
		kind, host string
		bad        bool
	}{
		{&forge.GitHub{}, "github", "github.com", false},
		{&forge.GitHub{Base: "https://api.Example.com/v3"}, "github", "example.com", false},
		{&forge.GitLab{}, "gitlab", "gitlab.com", false},
		{forge.Checked(&forge.GitLab{Base: "https://git.example.com:8443"}, "reviewer"), "gitlab", "git.example.com", false},
		{&forge.GitLab{Base: "https://"}, "gitlab", "", true},
	} {
		kind, host, err := forge.ReadIdentity(c.f, repo)
		if string(kind) != c.kind || host != c.host || (err != nil) != c.bad {
			t.Errorf("%+v: %s %s %v", c, kind, host, err)
		}
	}
}

func TestReadContextEndsRequests(t *testing.T) {
	sent := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { sent++; _, _ = w.Write([]byte(`{}`)) }))
	defer s.Close()
	ctx, stop := context.WithCancel(context.Background())
	for _, f := range []forge.Forge{&forge.GitHub{Token: "t", Base: s.URL}, forge.Checked(&forge.GitLab{Token: "t", Base: s.URL}, "desk")} {
		f = forge.WithReadContext(f, ctx)
		before := sent
		if _, _ = f.GetPullRequest(forge.Repo{Owner: "o", Name: "r"}, 1); sent == before {
			t.Error("a live context sent nothing")
		}
		defer func() {
			before := sent
			if _, err := f.GetPullRequest(forge.Repo{Owner: "o", Name: "r"}, 1); err == nil || sent != before {
				t.Error("a finished context still sent a request")
			}
		}()
	}
	stop()
}
