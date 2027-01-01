package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// An answer without data is no empty review queue: the pull requests seen before are not gone.
func TestActionsOnAnAnswerWithoutData(t *testing.T) {
	for _, body := range []string{`{"message":"You have exceeded a secondary rate limit."}`, `{}`, `{"data":null}`, `{"data":{"repository":null}}`} {
		t.Run(body, func(t *testing.T) {
			installFakeGH(t)
			seedPriorOpenSet(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/graphql" {
					_, _ = w.Write([]byte(`[]`))
					return
				}
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()
			prev := forgeFor
			t.Cleanup(func() { forgeFor = prev })
			forgeFor = func(repo string) (deskkit.Forge, deskkit.ForgeRepo, error) {
				owner, name, _ := strings.Cut(repo, "/")
				return &deskkit.GitHubForge{Token: "stub", BaseURL: srv.URL}, deskkit.ForgeRepo{Owner: owner, Name: name}, nil
			}
			var out, errb bytes.Buffer
			code := run([]string{"actions", "--table"}, &out, &errb)
			said := out.String() + errb.String()
			if code != deskkit.ExitUnverifiable || !strings.Contains(said, "could-not-check") || strings.Contains(said, "drop from your list") {
				t.Errorf("exit %d, want %d, could-not-check and nothing to drop:\n%s", code, deskkit.ExitUnverifiable, said)
			}
		})
	}
}
