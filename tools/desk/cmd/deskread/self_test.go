package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

func TestSelf(t *testing.T) {
	for name, c := range map[string]struct {
		gitlab bool
		answer string
		want   string // "" when nothing can be said
	}{
		"an app":                 {answer: `{"data":{"viewer":{"login":"some-app[bot]","databaseId":9}}}`, want: `{"login":"some-app[bot]","id":9,"type":"Bot"}`},
		"a person":               {answer: `{"data":{"viewer":{"login":"ada","databaseId":3}}}`, want: `{"login":"ada","id":3,"type":"User"}`},
		"no name":                {answer: `{"data":{"viewer":{"login":"","databaseId":3}}}`},
		"an error beside a name": {answer: `{"data":{"viewer":{"login":"ada","databaseId":3}},"errors":[{"message":"no"}]}`},
		"gitlab, a service":      {gitlab: true, answer: `{"id":7,"username":"some-service","bot":true}`, want: `{"login":"some-service","id":7,"type":"Bot"}`},
		"gitlab, a person":       {gitlab: true, answer: `{"id":7,"username":"ada"}`, want: `{"login":"ada","id":7,"type":"User"}`},
		"gitlab, no name":        {gitlab: true, answer: `{}`},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if (r.URL.Path == "/graphql") == c.gitlab || c.gitlab && !strings.HasSuffix(r.URL.Path, "/user") {
					http.Error(w, `{}`, http.StatusNotFound)
					return
				}
				_, _ = io.WriteString(w, c.answer)
			}))
			defer srv.Close()
			var f deskkit.Forge = &deskkit.GitHubForge{Token: "t", BaseURL: srv.URL}
			if c.gitlab {
				f = &deskkit.GitLabForge{Token: "t", BaseURL: srv.URL}
			}
			defer stubForges(t, map[string]deskkit.Forge{ciRepo: f}, nil)()
			var out, errs bytes.Buffer
			code := run([]string{"self", "--repo", ciRepo}, &out, &errs)
			var env struct {
				Repos []struct{ Self json.RawMessage }
			}
			if err := json.Unmarshal(out.Bytes(), &env); err != nil {
				t.Fatal(err, errs.String())
			}
			if c.want == "" {
				if code != deskkit.ExitUnverifiable || len(env.Repos) != 0 {
					t.Errorf("exit %d: %s", code, &out)
				}
				return
			}
			if code != deskkit.ExitOK || len(env.Repos) != 1 || string(compact(t, env.Repos[0].Self)) != string(compact(t, []byte(c.want))) {
				t.Errorf("exit %d: %s", code, &out)
			}
		})
	}
}
