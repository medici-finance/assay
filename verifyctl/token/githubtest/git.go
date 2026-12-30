package githubtest

import (
	"encoding/pem"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// GitHTTPS serves the bare repositories below root the way a forge does: over TLS, and
// only to a request whose token the server issued for that repository. It returns the
// address and a file with the certificate to trust.
func (s *Server) GitHTTPS(root, certDir string) (web *httptest.Server, caFile string, err error) {
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		return nil, "", err
	}
	backend := &cgi.Handler{Path: filepath.Join(strings.TrimSpace(string(out)), "git-http-backend"),
		Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=app", "GIT_CONFIG_NOSYSTEM=1", "HOME=/nonexistent"}}
	web = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		repo, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), ".git/")
		user, pass, _ := r.BasicAuth()
		push := strings.Contains(r.URL.RawQuery+r.URL.Path, "git-receive-pack")
		s.mu.Lock()
		t := s.Tokens[pass]
		ok := user == "x-access-token" && t != nil && !t.Revoked && t.Repo == repo && (t.Permissions["contents"] == "write" || t.Permissions["contents"] == "read" && !push)
		s.mu.Unlock()
		if !ok {
			w.Header().Set("WWW-Authenticate", `Basic realm="GitHub"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	caFile = filepath.Join(certDir, "ca.pem")
	return web, caFile, os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: web.Certificate().Raw}), 0o600)
}
