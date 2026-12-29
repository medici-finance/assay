package planted

// Positive control for gitlabcredsites_test.go: a second instance of the class
// credential-forwarded-on-redirect — a GitLab client built with no redirect policy and a
// hand-built request carrying PRIVATE-TOKEN through a default client. Neither is in the
// reviewed register, so the guard must report both. The handler takes the credential of the request
// that it answers and sends it on, which is a read and a send, and a request of one's own is not one
// that came in. This file is never compiled.

import (
	"net/http"

	gitlab "gitlab.com/gitlab-org/api/client-go"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit/testdata/gitlabcredclass/standin"
)

var _ = []any{standin.New, plantedHandler, plantedOwnRequest}

func plantedClient(tok string) (*gitlab.Client, error) {
	return gitlab.NewClient(tok)
}

func plantedHeader(tok string) (*http.Response, error) {
	req, _ := http.NewRequest(http.MethodGet, "https://gitlab.example/api/v4/user", nil)
	req.Header.Set("Private-Token", tok)
	return http.DefaultClient.Do(req)
}

func plantedHandler(w http.ResponseWriter, r *http.Request) {
	req, _ := http.NewRequest(http.MethodGet, "https://gitlab.example/api/v4/user", nil)
	req.Header.Set("Private-Token", r.Header.Get("Private-Token"))
	_, _ = http.DefaultClient.Do(req)
}

func plantedOwnRequest(w http.ResponseWriter, r *http.Request, req *http.Request) string {
	own := req.Clone(r.Context())
	return own.Header.Get("Private-Token")
}
