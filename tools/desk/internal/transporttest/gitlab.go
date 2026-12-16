// Package transporttest configures a TLS-only GitLab instance for serial fixtures.
package transporttest

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// GitLab sets the operator origin and trusts only this fixture's certificate
// for clients that use the default transport. The caller closes the server.
func GitLab(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	previous := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = previous })
	t.Cleanup(deskkit.SetGitLabOriginForTest(srv.URL))
	return srv
}
