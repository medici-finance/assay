package deskkit

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Only a 406 that carries the code too_large says that the change is too large for one diff.
// regression: #10393
func TestDiffTooLargeRefusal(t *testing.T) {
	const large = `{"message":"Sorry, the diff exceeded the maximum number of files (300).","errors":[{"resource":"PullRequest","field":"diff","code":"too_large"}]}`
	for _, tc := range []struct {
		name   string
		status int
		kind   string
		body   string
		want   bool
	}{
		{"too large", 406, "application/json; charset=utf-8", large, true},
		{"another 406", 406, "application/json", `{"message":"Unsupported media type"}`, false},
		{"406 with another code", 406, "application/json", strings.Replace(large, "too_large", "invalid", 1), false},
		{"406 that is not JSON", 406, "text/html", large, false},
		{"forbidden", 403, "application/json", large, false},
		{"server error", 502, "application/json", large, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.kind)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)
			g := &GitHubForge{BaseURL: srv.URL, Token: "test-token"}
			diff, err := g.ChangeDiff(ForgeRepo{Owner: "example-org", Name: "tracker"}, 7)
			if err == nil || diff != "" {
				t.Fatalf("got %q, %v; want no text and an error", diff, err)
			}
			if IsForgeDiffTooLarge(err) != tc.want || strings.Contains(err.Error(), "files (300)") != tc.want {
				t.Fatalf("want too large = %t, got %v", tc.want, err)
			}
		})
	}
}
