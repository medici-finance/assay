package credential_test

import (
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/credential"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// A caller with long work names the life it needs; a cache with less is minted over, and a
// cache with enough is still reused.
// regression: #8395
func TestReuseHonorsMinLife(t *testing.T) {
	cfg := deskEnv(t)
	writePEM(t, filepath.Join(cfg, "worker-app.pem"), 0o600)
	fake := &fakeGitHub{expiresAt: time.Now().Add(30 * time.Minute).UTC().Format(time.RFC3339)}
	ad := deskkit.CredentialAdapters((&recorder{}).audit, &http.Client{Transport: fake})
	for _, step := range []struct {
		need time.Duration
		want credential.Outcome
	}{
		{0, credential.OutcomeMinted},
		{0, credential.OutcomeReused},
		{20 * time.Minute, credential.OutcomeReused},
		{45 * time.Minute, credential.OutcomeMinted},
	} {
		req := githubReq(cfg)
		req.MinRemaining = step.need
		cred, err := credential.GitHub(req, ad)
		if err != nil || cred.Outcome != step.want {
			t.Fatalf("need %s: outcome=%v err=%v, want %v", step.need, cred.Outcome, err, step.want)
		}
	}
}
