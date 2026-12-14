package deskkit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// WriteFileInput.StartBranch is honoured on GitHub: the branch is cut before the write, and
// only when it is absent. Without it a side-branch landing PUTs to a ref that does not exist.
// regression: #8550
func TestGitHubWriteCutsBranch(t *testing.T) {
	const base = "0123456789012345678901234567890123456789"
	for _, tc := range []struct {
		name   string
		exists bool
		cuts   int
	}{{"absent", false, 1}, {"present", true, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			var cuts []map[string]any
			var puts []string
			exists := tc.exists
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				enc := json.NewEncoder(w)
				switch {
				case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/git/ref/heads/evidence/row"):
					if !exists {
						w.WriteHeader(http.StatusNotFound)
						return
					}
					_ = enc.Encode(map[string]any{"object": map[string]any{"sha": base}})
				case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/git/ref/heads/main"):
					_ = enc.Encode(map[string]any{"object": map[string]any{"sha": base, "type": "commit"}})
				case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/refs"):
					var body map[string]any
					_ = json.NewDecoder(r.Body).Decode(&body)
					cuts, exists = append(cuts, body), true
					w.WriteHeader(http.StatusCreated)
					_ = enc.Encode(map[string]any{})
				case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/contents/"):
					w.WriteHeader(http.StatusNotFound)
				case r.Method == http.MethodPut && exists:
					puts = append(puts, r.URL.Path)
					_ = enc.Encode(map[string]any{"content": map[string]any{"sha": "b"}, "commit": map[string]any{"sha": base}})
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()
			g := &GitHubForge{Token: "test-token", BaseURL: srv.URL, Client: srv.Client()}
			_, err := g.WriteFile(forgeTestRepo, WriteFileInput{File: "E.md", Branch: "evidence/row",
				StartBranch: "main", Content: []byte("row\n"), Message: "m"})
			if err != nil {
				t.Fatal(err)
			}
			if len(cuts) != tc.cuts || len(puts) != 1 {
				t.Fatalf("cuts=%v puts=%v, want %d cut and one write", cuts, puts, tc.cuts)
			}
			if tc.cuts == 1 && (cuts[0]["ref"] != "refs/heads/evidence/row" || cuts[0]["sha"] != base) {
				t.Fatalf("branch cut = %v", cuts[0])
			}
		})
	}
}
