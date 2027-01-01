package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A flip, or a read, that GitHub answers with HTTP 200 and no data did not happen.
func TestGraphQLAnswerWithoutData(t *testing.T) {
	for _, body := range []string{`{"message":"You have exceeded a secondary rate limit."}`, `{}`, `{"data":null}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
		was := forgeAPIBase
		forgeAPIBase = srv.URL
		c := &ghClient{owner: "example-org", repo: "tracker", token: "stub", http: srv.Client()}
		_, trust := c.prTrustPayload(7)
		_, needs := c.mergeRequirements(7)
		for name, err := range map[string]error{"ready": c.markReadyForReview("PR"), "draft": c.convertToDraft("PR"), "trust": trust, "requirements": needs} {
			if err == nil || deskkit.ExitCodeOf(err) != deskkit.ExitUnverifiable || deskkit.IsForgeRateLimited(err) != (len(body) > 20) {
				t.Errorf("%s, %s: %v", name, body, err)
			}
		}
		forgeAPIBase = was
		srv.Close()
	}
}
