package main

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// reviewertoken.go — one login per attempt. deskpost's own reads (ghClient) and the typed Forge
// it resolves for the claim read, the comment write and the labels (deskkit.ForgeFor) act under
// the same installation with the same permissions, so they share one minted token instead of
// minting one each. The token stays in this process's memory: it is never written to a file,
// logged or printed.

// reviewerTokenLife is how long a minted token is handed out. The forge issues it for an hour.
const reviewerTokenLife = 50 * time.Minute

var reviewerLogin struct {
	mu      sync.Mutex
	key     string
	token   string
	expires time.Time
}

// reviewerLoginKey names what a token was minted for, so a token never answers for another
// owner, host or credential.
func reviewerLoginKey(owner string) string {
	return strings.Join([]string{forgeAPIBase, owner, os.Getenv("HOME"), os.Getenv(deskkit.EnvConfigHome),
		os.Getenv(envAppID), os.Getenv(envInstallID), os.Getenv(envPEM)}, "\x00")
}

// reviewerToken returns this attempt's installation token for owner, minting it on first use.
func reviewerToken(owner string) (string, error) { return reviewerTokenExcept(owner, "") }

// reviewerTokenExcept is reviewerToken for a caller whose token the forge just answered 401 to:
// it mints a new one, unless another request already replaced the refused one. Minting under the
// lock means requests refused together renew the login once, not once each.
func reviewerTokenExcept(owner, refused string) (string, error) {
	l := &reviewerLogin
	l.mu.Lock()
	defer l.mu.Unlock()
	key := reviewerLoginKey(owner)
	if l.key == key && l.token != "" && l.token != refused && time.Now().Before(l.expires) {
		return l.token, nil
	}
	l.key, l.token = "", ""
	began := time.Now()
	tok, err := mintInstallationToken(owner)
	if err != nil {
		return "", err
	}
	l.key, l.token, l.expires = key, tok, began.Add(reviewerTokenLife)
	return tok, nil
}

// forgetReviewerToken makes the next request mint. Each attempt starts with it: a --wait sleep
// can outlast a token.
func forgetReviewerToken() {
	reviewerLogin.mu.Lock()
	defer reviewerLogin.mu.Unlock()
	reviewerLogin.key, reviewerLogin.token = "", ""
}

// withReviewerForge runs one operation on the typed Forge for repo. That backend does not renew
// a login itself, so a 401 — which the forge answers without doing anything — is retried once on
// a new token, the rule ghClient follows. Any other error is returned as it is.
func withReviewerForge(repo deskkit.ForgeRepo, op func(deskkit.Forge) error) error {
	fg, err := deskkit.ForgeFor(repo, "reviewer")
	if err != nil {
		return err
	}
	used := heldReviewerToken()
	err = op(fg)
	if used == "" || !forgeSaid401(err) {
		return err
	}
	if _, rerr := reviewerTokenExcept(repo.Owner, used); rerr != nil {
		return rerr
	}
	if fg, err = deskkit.ForgeFor(repo, "reviewer"); err != nil {
		return err
	}
	return op(fg)
}

// heldReviewerToken is the token in hand, "" when this process minted none (a GitLab repo).
func heldReviewerToken() string {
	reviewerLogin.mu.Lock()
	defer reviewerLogin.mu.Unlock()
	return reviewerLogin.token
}

// forgeSaid401 reports whether the typed Forge's answer was 401.
func forgeSaid401(err error) bool {
	var api *deskkit.ForgeAPIError
	return errors.As(err, &api) && api.Status == http.StatusUnauthorized
}
