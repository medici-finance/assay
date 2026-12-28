package forge

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// TokenSource gives the forge credential to use right now.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// StaticToken is a fixed credential.
type StaticToken string

func (t StaticToken) Token(context.Context) (string, error) {
	if t == "" {
		return "", errors.New("forge token is empty")
	}
	return string(t), nil
}

// TokenFor reads the credential of one account from the environment: <prefix>FORGE_TOKEN, or on GitHub <prefix>FORGE_APP_ID,
// FORGE_INSTALLATION_ID and FORGE_APP_KEY_FILE.
func TokenFor(prefix string, s Site) (TokenSource, error) {
	if tok := strings.TrimSpace(os.Getenv(prefix + "FORGE_TOKEN")); tok != "" {
		return StaticToken(tok), nil
	}
	if s.Kind == GitLab {
		return nil, fmt.Errorf("set %sFORGE_TOKEN to an access token of the GitLab account", prefix)
	}
	app, installation, file := os.Getenv(prefix+"FORGE_APP_ID"), os.Getenv(prefix+"FORGE_INSTALLATION_ID"), os.Getenv(prefix+"FORGE_APP_KEY_FILE")
	if app == "" || installation == "" || file == "" {
		return nil, fmt.Errorf("set %[1]sFORGE_TOKEN, or %[1]sFORGE_APP_ID, %[1]sFORGE_INSTALLATION_ID and %[1]sFORGE_APP_KEY_FILE", prefix)
	}
	return NewAppToken(s.API, app, installation, file, s.Repo)
}

type appToken struct {
	rest              rest
	app, installation string
	pemFile, repo     string
	now               func() time.Time

	mu      sync.Mutex
	token   string
	expires time.Time
}

// NewAppToken makes installation tokens for a GitHub App. They are good for repo ("owner/name") alone, also when the App is installed on more. The key file is read again at every refresh, so it can be rotated.
func NewAppToken(baseURL, appID, installationID, pemFile, repo string) (TokenSource, error) {
	owner, name, _ := strings.Cut(repo, "/")
	if owner == "" || name == "" || strings.Contains(name, "/") {
		return nil, fmt.Errorf("%q is not owner/name, so a token cannot be limited to it", repo)
	}
	if _, err := readKey(pemFile); err != nil {
		return nil, err
	}
	return &appToken{rest: newREST(baseURL), app: appID, installation: installationID, pemFile: pemFile, repo: name, now: time.Now}, nil
}

func (a *appToken) Token(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.now().Before(a.expires.Add(-5 * time.Minute)) {
		return a.token, nil
	}
	jwt, err := a.jwt()
	if err != nil {
		return "", err
	}
	var got struct {
		Token   string    `json:"token"`
		Expires time.Time `json:"expires_at"`
	}
	if err := a.rest.do(ctx, jwt, http.MethodPost, "/app/installations/"+a.installation+"/access_tokens", map[string][]string{"repositories": {a.repo}}, &got); err != nil {
		return "", err
	}
	if got.Token == "" || got.Expires.IsZero() {
		return "", errors.New("installation token reply is incomplete")
	}
	a.token, a.expires = got.Token, got.Expires
	return a.token, nil
}

// jwt is the App's own credential, for the few requests that take no other.
func (a *appToken) jwt() (string, error) {
	key, err := readKey(a.pemFile)
	if err != nil {
		return "", err
	}
	return signJWT(key, a.app, a.now())
}

// login is the account under which the App writes.
func (a *appToken) login(ctx context.Context) (string, error) {
	jwt, err := a.jwt()
	if err != nil {
		return "", err
	}
	var app struct {
		Slug string `json:"slug"`
	}
	if err := a.rest.do(ctx, jwt, http.MethodGet, "/app", nil, &app); err != nil {
		return "", err
	}
	if app.Slug == "" {
		return "", errors.New("the forge does not name the App")
	}
	return app.Slug + "[bot]", nil
}

func signJWT(key *rsa.PrivateKey, app string, now time.Time) (string, error) {
	enc := base64.RawURLEncoding.EncodeToString
	// iat is a minute back to allow for clock drift; GitHub allows at most ten minutes of life.
	claims, err := json.Marshal(map[string]any{"iat": now.Add(-time.Minute).Unix(), "exp": now.Add(9 * time.Minute).Unix(), "iss": app})
	if err != nil {
		return "", err
	}
	body := enc([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + enc(claims)
	sum := sha256.Sum256([]byte(body))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return body + "." + enc(sig), nil
}

func readKey(file string) (*rsa.PrivateKey, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("%s: no PEM block", file)
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%s: not an RSA key", file)
	}
	return key, nil
}
