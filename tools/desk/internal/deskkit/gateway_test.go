package deskkit

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/credential"
)

// TestGatewayHeaderReachesEveryClient runs this binary again as a desk tool would start, with
// the header in the user's Git configuration, and checks the REST and the Git requests it sends.
func TestGatewayHeaderReachesEveryClient(t *testing.T) {
	if url := os.Getenv("GATEWAY_TEST_URL"); url != "" {
		t.Setenv("HOME", os.Getenv("GATEWAY_TEST_HOME")) // TestMain gave the tests another
		g := &GitLabForge{Token: "placeholder", BaseURL: url}
		cl, err := g.client()
		if err != nil {
			t.Fatal(err)
		}
		_, _, _ = cl.Users.CurrentUser()
		_, _ = gitcore.List(gitcore.ListOpts{URL: url + "/o/n.git"})
		_, _ = credential.GitLabSelfCheck(nil, url+"/custody", "placeholder")
		_, _ = (&HTTPGitLabAccountFetcher{BaseURL: url + "/account"}).GetAccount("someone")
		_, _ = gitcore.PushRefUpdate(context.Background(), gitcore.RefUpdate{URL: url + "/claim.git", Ref: "refs/x", New: plumbing.NewHash(strings.Repeat("1", 40))})
		return
	}
	if runtime.GOOS != "linux" {
		t.Skip("SSL_CERT_FILE is how the second process trusts the test server, on Linux only")
	}
	var mu sync.Mutex
	seen := map[string]string{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		seen[r.URL.Path] = r.Header.Get("X-Key")
		http.NotFound(w, r)
	}))
	defer srv.Close()
	home := t.TempDir()
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	for name, text := range map[string]string{
		"ca.pem": string(cert), ".gitconfig": "[http \"" + srv.URL + "/\"]\n\textraHeader = X-Key: k\n",
	} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestGatewayHeaderReachesEveryClient$")
	cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "NO_PROXY=127.0.0.1",
		"SSL_CERT_FILE=" + filepath.Join(home, "ca.pem"), "GATEWAY_TEST_URL=" + srv.URL,
		"GATEWAY_TEST_HOME=" + home}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, path := range []string{"/api/v4/user", "/o/n.git/info/refs", "/custody/user", "/account/api/v4/users", "/claim.git/info/refs"} {
		if v, asked := seen[path]; v != "k" {
			t.Errorf("%s: asked=%v, header %q", path, asked, v)
		}
	}
}
