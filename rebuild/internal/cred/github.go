package cred

import (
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
	"path/filepath"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const (
	githubAPI   = "https://api.github.com"
	reuseWindow = 50 * time.Minute
	mintWait    = 60 * time.Second
	readOnly    = "read-only"
)

// Credential is a role's token file; Token is empty when only the path was asked for.
type Credential struct {
	Token, Path, InstallID string
	Reused                 bool
}

// Audit records one credential operation: what it was, how it failed, or what it did.
type Audit func(verb string, err error, detail string)

// Mint asks for the installation token of a role's App.
type Mint struct {
	Role, App, AppID, Owner, InstallID, TokenPath string
	PEMPath                                       string
	PEMErr                                        error
	Fresh, PathOnly                               bool
	MinRemaining                                  time.Duration
	// ReadOnlyRepo narrows the token to read access on one repository; it is
	// written once to TokenPath and never cached.
	ReadOnlyRepo string
	ReadOnly     bool
}

// RoleMint fills in a role's App, key and installation from the environment and config.
func RoleMint(role string) (Mint, error) {
	if !KnownRole(role) {
		return Mint{}, unknownRole(role)
	}
	if err := kit.CellIdentityRefusal(); err != nil {
		return Mint{}, err
	}
	app := AppBinding(role)
	prefix := appEnvPrefix(app)
	m := Mint{Role: role, App: app, InstallID: strings.TrimSpace(os.Getenv(prefix + "_INSTALL_ID"))}
	m.PEMPath, m.PEMErr = pemPath(app, prefix)
	var err error
	if m.AppID, err = appID("App", app, prefix+"_APP_ID"); err != nil {
		return Mint{}, kit.Unverifiable(err.Error(), nil)
	}
	if v := os.Getenv(prefix + "_TOKEN"); v != "" {
		m.TokenPath = expandHome(v)
	}
	return m, nil
}

// GitHub mints or reuses a token. A path-only success is not audited.
func GitHub(m Mint, c *http.Client, audit Audit) (Credential, error) {
	if err := kit.Guard(); err != nil {
		return Credential{}, err
	}
	cred, detail, err := m.run(c, time.Now)
	if err != nil {
		audit("mint", err, err.Error())
		return Credential{}, err
	}
	if !m.PathOnly {
		audit("mint", nil, detail)
	}
	return cred, nil
}

func (m Mint) admit() error {
	switch {
	case !nameOK(m.App):
		return kit.Refused(fmt.Sprintf("credential provider: App name %q for role %s is not a valid App binding", m.App, m.Role))
	case m.ReadOnly && !nameOK(m.ReadOnlyRepo):
		return kit.Refused(fmt.Sprintf("credential provider: repository %q is not a repository name — a %s credential is narrowed to exactly one",
			m.ReadOnlyRepo, readOnly))
	case m.ReadOnly && !filepath.IsAbs(m.TokenPath):
		return kit.Refused("credential provider: a read-only credential is written only to an absolute caller-named path (--read-only-out)")
	case m.InstallID != "" && !allDigits(m.InstallID):
		return kit.Refused(fmt.Sprintf("credential provider: installation id %q is not an installation id (digits only)", m.InstallID))
	case m.InstallID == "" && strings.TrimSpace(m.Owner) == "":
		return kit.Refused(fmt.Sprintf("credential provider: no account named for the %s App token — an installation "+
			"token is per account, so there is nothing to mint against", m.Role))
	}
	return nil
}

func (m Mint) run(c *http.Client, now func() time.Time) (none Credential, detail string, err error) {
	if err := m.admit(); err != nil {
		return none, "", err
	}
	id, fromCache, jwt := m.InstallID, false, ""
	if id == "" && !m.Fresh {
		if id = installIDFromTokens(now(), m.Role, m.App, m.Owner); id == "" {
			id = readInstallID(now(), m.App, m.Owner)
		}
		fromCache = id != ""
	}
	if id == "" {
		if jwt, err = m.jwt(now()); err != nil {
			return none, "", err
		}
		if id, err = resolveInstall(c, jwt, m.Owner); err != nil {
			return none, "", kit.Unverifiable("resolve installation for owner "+m.Owner, err)
		}
		writeInstallID(m.App, m.Owner, id)
	}
	if m.ReadOnly {
		return m.mintReadOnly(c, now, id, jwt)
	}
	path := m.TokenPath
	if path == "" {
		var ok bool
		if path, ok = cachePath(m.Role + "-token-" + id); !ok {
			return none, "", kit.Refused("credential provider: no App-credential directory to hold the " + m.Role + " token cache")
		}
	}
	if m.PathOnly {
		return Credential{Path: path, InstallID: id}, "", nil
	}
	if !m.Fresh {
		if cred, detail, err := m.reuse(path, id, now()); err != nil || cred.Path != "" {
			return cred, detail, err
		}
	}
	unlock, err := m.lock(path)
	if err != nil {
		return none, "", err
	}
	defer unlock()
	if m.Fresh {
		for _, f := range [][2]string{{"", "cached token"}, {".perms", "token .perms sidecar"},
			{".owner", "token .owner sidecar"}, {".expires", "token .expires sidecar"}} {
			if err := os.Remove(path + f[0]); err != nil && !os.IsNotExist(err) {
				return none, "", kit.Unverifiable("cannot remove "+f[1]+" for --fresh: "+path+f[0], err)
			}
		}
	} else if cred, detail, err := m.reuse(path, id, now()); err != nil || cred.Path != "" {
		return cred, detail, err
	}
	if jwt == "" {
		if jwt, err = m.jwt(now()); err != nil {
			return none, "", err
		}
	}
	tok, err := Exchange(c, jwt, id, nil)
	if err != nil {
		if fromCache && errors.Is(err, errInstallGone) && m.Owner != "" {
			forgetInstallID(m.App, m.Owner)
			return none, "", kit.Unverifiable(fmt.Sprintf("installation %s (cached for app=%s owner=%s) is no longer valid: %v. The cached "+
				"installation id has been removed; re-run and it will be resolved again.", id, m.App, m.Owner, err), err)
		}
		return none, "", kit.Unverifiable("exchange JWT for installation token", err)
	}
	if err := writeCache(path, tok.Token); err != nil {
		return none, "", kit.Unverifiable("write token to "+path, err)
	}
	if len(tok.Permissions) > 0 {
		_ = writeCache(path+".perms", grant(tok.Permissions))
	}
	if m.Owner != "" {
		writeOwner(path, m.App, m.Owner)
	}
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(tok.ExpiresAt)); err != nil {
		_ = os.Remove(path + ".expires")
	} else {
		_ = writeCache(path+".expires", t.UTC().Format(time.RFC3339)+"\n")
	}
	return Credential{Token: tok.Token, Path: path, InstallID: id},
		fmt.Sprintf("minted new %s token [app=%s install %s] (expires %s)", m.Role, m.App, id, tok.ExpiresAt), nil
}

// reuse returns an empty credential when the cached token cannot serve.
func (m Mint) reuse(path, id string, now time.Time) (none Credential, detail string, err error) {
	_, fi, err := Lstat(path, false)
	var link *LinkError
	switch {
	case errors.As(err, &link):
		return none, "", kit.Unverifiable(err.Error(), nil)
	case os.IsNotExist(err):
		return none, "", nil
	case err != nil:
		return none, "", kit.Unverifiable("cannot stat token cache: "+path, err)
	}
	if err := ownerOnly(path, fi); err != nil {
		return none, "", kit.Unverifiable("token cache at "+path, err)
	}
	age := now.Sub(fi.ModTime())
	expires, recorded := cachedExpiry(path, fi.ModTime())
	if age >= reuseWindow || recorded && !now.Before(expires) || m.MinRemaining > 0 && expires.Sub(now) < m.MinRemaining {
		return none, "", nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return none, "", kit.Unverifiable("cannot read token cache: "+path, err)
	}
	tok := strings.TrimSpace(string(raw))
	if tok == "" {
		return none, "", nil
	}
	if m.Owner != "" && !ownerMatches(path, m.App, m.Owner) {
		writeOwner(path, m.App, m.Owner)
	}
	return Credential{Token: tok, Path: path, InstallID: id, Reused: true},
		fmt.Sprintf("reused cached %s token [app=%s install %s] (%dm old)", m.Role, m.App, id, int(age.Minutes())), nil
}

func (m Mint) lock(tokenPath string) (func(), error) {
	path := tokenPath + ".lock"
	if err := ensureCacheDir(filepath.Dir(tokenPath)); err != nil {
		return nil, kit.Unverifiable("prepare token directory for the mint lock at "+path, err)
	}
	fail := func(verb string) func(error) error {
		return func(err error) error {
			return kit.Unverifiable(fmt.Sprintf("cannot %s the %s mint lock at %s — refusing to mint unserialised", verb, m.Role, path), err)
		}
	}
	return lockFile(path, mintWait, 25*time.Millisecond, fail("open"), fail("acquire"), func() error {
		return kit.Unverifiable(fmt.Sprintf("another %s mint has held the mint lock at %s for >%s — refusing to start a second, overlapping mint of %s. "+
			"Re-run once the other mint finishes. (The lock is released by the OS when its holder exits, "+
			"so a leftover lock file is never itself the cause — do not delete it.)", m.Role, path, mintWait, tokenPath), nil)
	})
}

func cachedExpiry(path string, mtime time.Time) (expires time.Time, recorded bool) {
	if b, err := os.ReadFile(path + ".expires"); err == nil {
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(b))); err == nil {
			return t, true
		}
	}
	return mtime.Add(reuseWindow), false
}

// CacheExpiry says when a cached token runs out, and whether the forge said so.
func CacheExpiry(path string) (expires time.Time, recorded bool, err error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return time.Time{}, false, err
	}
	expires, recorded = cachedExpiry(path, fi.ModTime())
	return expires, recorded, nil
}

func (m Mint) mintReadOnly(c *http.Client, now func() time.Time, id, jwt string) (none Credential, detail string, err error) {
	out, perms := m.TokenPath, m.TokenPath+".perms"
	dir := filepath.Dir(out)
	fi, err := os.Lstat(dir)
	if err != nil {
		return none, "", kit.Unverifiable("read-only credential directory: "+dir, err)
	}
	if err := checkPrivatePath(dir, true, fi); err != nil {
		return none, "", kit.Unverifiable(fmt.Sprintf("read-only credential directory %s must be a private (0700) directory, has %v", dir, fi.Mode()), err)
	}
	for _, p := range []string{out, perms} {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			return none, "", kit.Refused("credential provider: " + p +
				" already exists — a read-only credential is written once to a fresh path and never over another file")
		}
	}
	if jwt == "" {
		if jwt, err = m.jwt(now()); err != nil {
			return none, "", err
		}
	}
	ask := struct {
		Repositories []string          `json:"repositories"`
		Permissions  map[string]string `json:"permissions"`
	}{[]string{m.ReadOnlyRepo}, map[string]string{"issues": "read", "metadata": "read", "pull_requests": "read"}}
	body, _ := json.Marshal(ask)
	tok, err := Exchange(c, jwt, id, body)
	if err != nil {
		return none, "", kit.Unverifiable("exchange JWT for a read-only installation token", err)
	}
	readable := len(tok.Permissions) > 0
	for _, v := range tok.Permissions {
		readable = readable && v == "read"
	}
	given := grant(tok.Permissions)
	if !readable {
		msg := fmt.Sprintf("the forge granted %s, not read-only — refused and not written", given)
		if err := revoke(c, tok.Token); err != nil {
			msg += "; revoking it failed (" + err.Error() + "), it expires on its own at " + tok.ExpiresAt
		}
		return none, "", kit.Unverifiable(msg, nil)
	}
	for _, f := range [][3]string{{out, tok.Token, "write read-only credential to "}, {perms, given, "write read-only credential grant to "}} {
		st, err := writeNewPrivate(f[0], f[1])
		if err == nil {
			err = checkPrivatePath(f[0], false, st)
		}
		if err != nil {
			if f[0] == perms {
				_ = os.Remove(out)
			}
			_ = revoke(c, tok.Token)
			return none, "", kit.Unverifiable(f[2]+f[0], err)
		}
	}
	return Credential{Token: tok.Token, Path: out, InstallID: id},
		fmt.Sprintf("minted run-scoped read-only %s credential [app=%s install %s repo %s/%s grant %s] (expires %s)",
			m.Role, m.App, id, m.Owner, m.ReadOnlyRepo, given, tok.ExpiresAt), nil
}

// grant renders a permission map with sorted keys; json.Marshal sorts them, but
// would write null for none and escape HTML.
func grant(perms map[string]string) string {
	if len(perms) == 0 {
		return "{}"
	}
	b, _ := json.Marshal(perms)
	return string(b)
}

func (m Mint) jwt(now time.Time) (string, error) {
	if m.PEMErr != nil {
		return "", kit.Unverifiable(m.PEMErr.Error(), nil)
	}
	return signJWT(m.PEMPath, m.AppID, now)
}

// RoleJWT signs an App JWT for a role without minting a token.
func RoleJWT(role string) (string, error) {
	prefix := envName(role)
	path, pemErr := pemPath(role+"-app", prefix)
	if err := kit.CellIdentityRefusal(); err != nil {
		return "", kit.Unverifiable(err.Error(), nil)
	}
	id, err := appID("role", role, prefix+"_APP_ID")
	if err != nil {
		return "", kit.Unverifiable(err.Error(), nil)
	}
	if pemErr != nil {
		return "", pemErr
	}
	return signJWT(path, id, time.Now())
}

func signJWT(path, appID string, now time.Time) (string, error) {
	fi, err := os.Stat(path)
	if os.IsNotExist(err) {
		return "", kit.Unverifiable("private key not found at "+path, err)
	} else if err != nil {
		return "", kit.Unverifiable("cannot stat private key at "+path, err)
	}
	if perm := fi.Mode().Perm(); perm&0o026 != 0 {
		return "", kit.Unverifiable(fmt.Sprintf("private key at %s has permissions %04o; must not be readable by others or writable by group/others "+
			"(0600, 0400, 0440 and 0640 are accepted) — run: chmod 600 %s", path, perm, path), nil)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", kit.Unverifiable("cannot read private key at "+path, err)
	}
	key, err := parseKey(raw)
	if err != nil {
		return "", kit.Unverifiable("parse private key from "+path, err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	signed := b64([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." +
		b64(fmt.Appendf(nil, `{"iat":%d,"exp":%d,"iss":"%s"}`, now.Add(-time.Minute).Unix(), now.Add(9*time.Minute).Unix(), appID))
	sum := sha256.Sum256([]byte(signed))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", kit.Unverifiable("sign JWT", fmt.Errorf("sign JWT: %w", err))
	}
	return signed + "." + b64(sig), nil
}

func parseKey(raw []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("no PEM block found")
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if key, ok := k.(*rsa.PrivateKey); ok {
			return key, nil
		}
		return nil, errors.New("PKCS8 key is not RSA")
	}
	return nil, errors.New("parse RSA private key (tried PKCS1 and PKCS8)")
}

// Send makes one authenticated REST call. status is 0 when no answer came.
func Send(c *http.Client, method, url string, header map[string]string, body []byte) (status int, raw []byte, err error) {
	req, err := http.NewRequest(method, url, strings.NewReader(string(body)))
	if err != nil {
		return 0, nil, fmt.Errorf("create request: %w", err)
	}
	if body == nil {
		req.Body, req.ContentLength = nil, 0
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err = readCapped(resp.Body)
	return resp.StatusCode, raw, err
}

func githubSend(c *http.Client, method, path, auth string, body []byte) (int, []byte, error) {
	h := map[string]string{"Authorization": auth, "Accept": "application/vnd.github+json", "X-GitHub-Api-Version": "2022-11-28"}
	if body != nil {
		h["Content-Type"] = "application/json"
	}
	return Send(c, method, githubAPI+path, h, body)
}

// GitHubGet decodes one read made with an App JWT or an installation token.
// what names it in the errors: "installations", "repositories page 2".
func GitHubGet(c *http.Client, path, auth, what string, out any) error {
	status, body, err := githubSend(c, "GET", path, auth, nil)
	answer := what
	if !strings.Contains(what, " page ") {
		answer += " response"
	}
	switch {
	case err != nil && status == 0:
		return fmt.Errorf("GET %s: %w", what, err)
	case err != nil:
		return fmt.Errorf("read %s: %w", answer, err)
	case status != 200:
		return fmt.Errorf("%s HTTP %d: %s", what, status, body)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("parse %s: %w", answer, err)
	}
	return nil
}

func resolveInstall(c *http.Client, jwt, owner string) (string, error) {
	var installs []struct {
		ID      int64
		Account struct{ Login string }
	}
	if err := GitHubGet(c, "/app/installations", "Bearer "+jwt, "installations", &installs); err != nil {
		return "", err
	}
	for _, in := range installs {
		if strings.EqualFold(in.Account.Login, owner) {
			return fmt.Sprint(in.ID), nil
		}
	}
	return "", fmt.Errorf("no installation found for owner %q", owner)
}

var errInstallGone = errors.New("installation not found")

// Token is what the forge answers a mint with.
type Token struct {
	Token       string            `json:"token"`
	ExpiresAt   string            `json:"expires_at"`
	Permissions map[string]string `json:"permissions"`
}

// Exchange trades an App JWT for a token on one installation.
func Exchange(c *http.Client, jwt, installID string, body []byte) (*Token, error) {
	status, raw, err := githubSend(c, "POST", "/app/installations/"+installID+"/access_tokens", "Bearer "+jwt, body)
	switch {
	case err != nil && status == 0:
		return nil, fmt.Errorf("POST access_tokens: %w", err)
	case err != nil:
		return nil, fmt.Errorf("read response: %w", err)
	case status == 404:
		return nil, fmt.Errorf("%w: access_tokens HTTP %d: %s", errInstallGone, status, raw)
	case status != 201:
		return nil, fmt.Errorf("access_tokens HTTP %d: %s", status, raw)
	}
	var tok Token
	if err := json.Unmarshal(raw, &tok); err != nil {
		return nil, fmt.Errorf("parse token response: %w", err)
	}
	if tok.Token == "" {
		return nil, errors.New("empty token in response")
	}
	return &tok, nil
}

func revoke(c *http.Client, token string) error {
	status, _, err := githubSend(c, "DELETE", "/installation/token", "Bearer "+token, nil)
	if err == nil && status != http.StatusNoContent {
		err = fmt.Errorf("revoke HTTP %d", status)
	}
	return err
}
