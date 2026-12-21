package credential

// github.go — the GitHub App installation-token arm: mint-or-reuse against the single
// on-disk cache, with the install-id caches in front of resolution (installid.go).
//
// The steps, and every refusal message, are the ones cmd/desktoken ran before the provider
// existed; they were moved here, not rewritten, so the CLI and the in-process caller cannot
// drift apart — there is one implementation and two thin adapters over it.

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
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// GitHubHost is the one provider host this arm mints for. A request naming any other
	// host is refused: the App JWT and the installation token it buys are github.com
	// credentials, and there is no parameter by which a caller points the exchange elsewhere.
	GitHubHost = "github.com"

	// GitHubAPIBase is the single home of the GitHub REST/GraphQL host literal — every GitHub
	// call this provider makes goes to it, and deskkit.GitHubAPIBase aliases it, so the literal
	// is constructed in exactly one place. It is a constant, not a request field: the provider
	// is not a generic URL/token-request service.
	GitHubAPIBase = "https://api.github.com"

	// ScopeInstallation is the one grant scope this arm mints: the App installation's own
	// repository set. A repository-narrowed token is a different credential with a different
	// cache key, and is refused rather than silently widened to the installation.
	ScopeInstallation = "installation"

	// ScopeReadOnly is the run-scoped READ-ONLY grant: a fresh installation token narrowed,
	// at the forge, to ReadOnlyPermissions on one named repository. It is never cached and
	// never touches the role's installation-scope cache: it is written once to a caller-named
	// path that must not exist yet, and a grant the forge returns wider than read is refused,
	// revoked, and never written. One caller: an admitted verifier run reading an acceptance
	// approval (statusgen verifyrun, through desktoken --read-only-out).
	ScopeReadOnly = "read-only"

	// ReuseWindow is the threshold for reusing a cached installation token. GitHub App
	// installation tokens live ~60 min; a cache is reused while it is younger than 50. It is
	// also the CONSERVATIVE expiry reported for a legacy cache — one written before the mint
	// recorded the forge's own expires_at — so such a cache is never credited with a lifetime
	// nobody observed. deskkit's per-process memo bound (45m) stays strictly under it.
	ReuseWindow = 50 * time.Minute

	// TokenLifetimeMinutes is the nominal lifetime of a minted installation token, used only
	// by the --ttl report.
	TokenLifetimeMinutes = 60
)

// GitHubRequest is the explicit, already-resolved snapshot a GitHub credential operation
// runs against. Nothing in it is read from the environment by the provider: the caller
// (deskkit's snapshot builder) resolved every field from configuration before the call, so
// the CLI and the in-process lookup present the same inputs and get the same answer.
type GitHubRequest struct {
	// Host is the provider host; only GitHubHost is admitted.
	Host string
	// Role is the desk role the credential is for (KnownRole).
	Role string
	// AppName is the App the role mints as (the role→App binding) and AppID its numeric id.
	AppName string
	AppID   string
	// Owner is the account whose installation the token is for. It may be empty only when
	// InstallID is given.
	Owner string
	// InstallID is an explicit installation id (<PREFIX>_INSTALL_ID); empty resolves it.
	InstallID string
	// PEMPath is the App private key; PEMErr is a DEFERRED not-found error, raised only at
	// the point the key is read so precondition order is unchanged.
	PEMPath string
	PEMErr  error
	// TokenPath overrides the cache path (<PREFIX>_TOKEN); empty uses the default
	// <write-dir>/<role>-token-<install>.
	TokenPath string
	// Paths is the App-credential search path (install-id caches, probe, default cache dir).
	Paths Paths
	// Scope is the grant scope: "", ScopeInstallation or ScopeReadOnly.
	Scope string
	// Repository is the one repository (name only, under Owner) a ScopeReadOnly credential is
	// narrowed to. Required with ScopeReadOnly, refused with any other scope.
	Repository string
	// Fresh drops the cache and its sidecars and bypasses the install-id caches.
	Fresh bool
	// PathOnly resolves the cache path and returns it without reading or minting (--ttl).
	PathOnly bool
	// MinRemaining is the least life a CACHED token must have left to be reused; with less, a
	// new one is minted over it. Zero applies only the reuse window and the recorded expiry.
	MinRemaining time.Duration
	// BeforeRename is a test seam run between the synced temp write and the publishing
	// rename of a newly minted token.
	BeforeRename func()
	// LockWait bounds how long a mint waits for a peer's mint of the same cache file; zero
	// is DefaultGitHubMintLockWait.
	LockWait time.Duration
}

// TokenResult is the relevant fields of the access_tokens response.
type TokenResult struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
	// Permissions is what GitHub actually GRANTED this installation token — the only place
	// the grant is observable. It is recorded beside the cache (.perms) for `deskroster
	// preflight` to check against the role's duties (#571).
	Permissions map[string]string `json:"permissions"`
}

// InstallationInfo is the relevant fields of GET /app/installations.
type InstallationInfo struct {
	ID      int64 `json:"id"`
	Account struct {
		Login string `json:"login"`
	} `json:"account"`
}

// ErrInstallationGone is wrapped into a 404 from the access-tokens exchange: the
// installation id names an installation GitHub no longer has.
var ErrInstallationGone = errors.New("installation not found")

// GitHub obtains the role's GitHub App installation token: the on-disk cache when it is
// still within the reuse window, else a fresh mint that replaces it.
//
// CONTROLS, IN ORDER. Required adapters present (else refused); the live guard (DISABLED,
// STOP, heartbeat — its own row on refusal); the request's host, role, App, installation and
// scope admissible; the cache refused when it is a symlink or not exactly 0600; the private
// key refused when missing or readable by others. A mint runs under the per-cache mint lock
// (GitHubMintLockPath) and re-checks the cache once it holds it, so parallel callers adopt
// one peer's fresh token instead of racing their writes (#8792).
//
// RECORDS. A reuse writes none. A mint writes one. A refusal past the guard writes one. A
// path-only lookup writes none (its caller reports the TTL and owns that row).
// semantic: S-role-credential
func GitHub(req GitHubRequest, ad Adapters) (Credential, error) {
	const verb = "mint"
	if e := ad.check(true); e != nil {
		ad.audit(verb, e, e.Error())
		return Credential{}, e
	}
	if gerr := ad.Guard(); gerr != nil {
		return Credential{}, gerr // the guard recorded its own refusal
	}
	cred, detail, suppress, err := githubOperation(req, ad)
	if err == nil && req.PathOnly {
		return cred, nil
	}
	if ferr := ad.finish(verb, err, detail, suppress); ferr != nil {
		return Credential{}, ferr
	}
	return cred, nil
}

// admitGitHub is the lower custody boundary: every refusal here holds with the CLI bypassed.
func admitGitHub(req GitHubRequest) *Error {
	if req.Host != GitHubHost {
		return refused(fmt.Sprintf("credential provider: host %q is not %s — the GitHub App arm mints only for "+
			"%s and never sends an App JWT or installation token to another host", req.Host, GitHubHost, GitHubHost))
	}
	if !KnownRole(req.Role) {
		return refuseRole(req.Role)
	}
	if !cacheNameOK(req.AppName) {
		return refused(fmt.Sprintf("credential provider: App name %q for role %s is not a valid App binding", req.AppName, req.Role))
	}
	if strings.TrimSpace(req.AppID) == "" {
		return refused(fmt.Sprintf("credential provider: no App ID for App %q", req.AppName))
	}
	if req.Scope != "" && req.Scope != ScopeInstallation && req.Scope != ScopeReadOnly {
		return refused(fmt.Sprintf("credential provider: scope %q is not admitted — this arm mints only the App "+
			"installation's own grant (%q) or the run-scoped read-only grant (%q); any other narrowed or widened "+
			"token is a different credential", req.Scope, ScopeInstallation, ScopeReadOnly))
	}
	if req.Scope == ScopeReadOnly {
		if e := admitReadOnly(req); e != nil {
			return e
		}
	} else if req.Repository != "" {
		return refused("credential provider: a repository narrowing is admitted only with the " + ScopeReadOnly + " scope")
	}
	if req.InstallID != "" && !allDigits(req.InstallID) {
		return refused(fmt.Sprintf("credential provider: installation id %q is not an installation id (digits only)", req.InstallID))
	}
	if req.InstallID == "" && strings.TrimSpace(req.Owner) == "" {
		return refused(fmt.Sprintf("credential provider: no account named for the %s App token — an installation "+
			"token is per account, so there is nothing to mint against", req.Role))
	}
	return nil
}

func githubOperation(req GitHubRequest, ad Adapters) (cred Credential, detail string, suppress bool, err error) {
	if e := admitGitHub(req); e != nil {
		return Credential{}, "", false, e
	}
	role, appName, owner := req.Role, req.AppName, req.Owner

	installID := req.InstallID
	// installIDFromCache records that the id came from one of the two caches. It scopes the
	// 404 invalidation route: only a CACHED id is removed when the exchange rejects it.
	var installIDFromCache bool
	var prebuiltJWT string

	if installID == "" {
		// CACHE BEFORE RESOLUTION (#1036). Both probes are local, both are positive identity
		// matches on (App, account), and both fall through to resolution on any doubt.
		// --fresh skips both: it means "the App or its permissions may have changed".
		if !req.Fresh {
			if id, ok := probeCachedInstallID(req.Paths, ad.Now(), role, appName, owner); ok {
				installID, installIDFromCache = id, true
			} else if id, ok := readInstallIDCache(req.Paths, ad.Now(), appName, owner); ok {
				installID, installIDFromCache = id, true
			}
		}
	}

	if installID == "" {
		// Must read PEM, sign JWT before we know the install ID.
		jwt, kerr := signAppJWT(req, ad.Now())
		if kerr != nil {
			return Credential{}, "", false, kerr
		}
		prebuiltJWT = jwt
		resolvedID, rerr := resolveInstallID(ad.HTTP, jwt, owner)
		if rerr != nil {
			return Credential{}, "", false, unverifiable("resolve installation for owner "+owner, rerr)
		}
		installID = resolvedID
		// Record the answer so the NEXT cold token cache costs no installations call.
		writeInstallIDCache(req.Paths, appName, owner, installID)
	}

	// The read-only arm shares only the installation resolution above (WHICH installation);
	// it never reads, reuses or writes the role cache below.
	if req.Scope == ScopeReadOnly {
		return githubReadOnly(req, ad, installID, prebuiltJWT)
	}

	// Per-install token cache path, written to the head of the App-credential search path
	// (#794: key, cache, apps.env and provisioning dir are one directory).
	tokenPath := req.TokenPath
	if tokenPath == "" {
		p, ok := req.Paths.writePath(fmt.Sprintf("%s-token-%s", role, installID))
		if !ok {
			return Credential{}, "", false, refused("credential provider: no App-credential directory to hold the " + role + " token cache")
		}
		tokenPath = p
	}

	if req.PathOnly {
		return Credential{Path: tokenPath, Outcome: OutcomePathOnly, InstallID: installID}, "", false, nil
	}

	// Reuse the cached token while it is inside the reuse window — first WITHOUT the mint lock,
	// so the common case (a fresh cache) never waits on a peer. --fresh skips reuse entirely.
	if !req.Fresh {
		if cred, detail, ok, rerr := reuseGitHubCache(ad, tokenPath, role, appName, owner, installID, req.MinRemaining); rerr != nil || ok {
			return cred, detail, ok, rerr
		}
	}

	// SERIALISE THE MINT PER CACHE FILE (#8792). Parallel callers that all find the cache stale
	// would otherwise each mint and each rename a new token over the one path; the loser's
	// post-rename identity check then sees the winner's file and refuses ("unexpected file").
	// The lock spans the re-check, the exchange and every cache and sidecar write.
	lock, lerr := acquireGitHubMintLock(ad.Lock, req.LockWait, role, tokenPath)
	if lerr != nil {
		return Credential{}, "", false, lerr
	}
	defer lock.release()

	if req.Fresh {
		// --fresh: drop the cached token and EVERY sidecar, so a mint that follows a GitHub-App
		// permission change cannot be short-circuited by the reuse window, and so .perms is
		// rewritten with the NEW grant (#571). Idempotent. Done under the lock, so a peer's
		// mint cannot interleave with the removal.
		if rmErr := os.Remove(tokenPath); rmErr != nil && !os.IsNotExist(rmErr) {
			return Credential{}, "", false, unverifiable("cannot remove cached token for --fresh: "+tokenPath, rmErr)
		}
		if rmErr := os.Remove(PermsPath(tokenPath)); rmErr != nil && !os.IsNotExist(rmErr) {
			return Credential{}, "", false, unverifiable("cannot remove token .perms sidecar for --fresh: "+PermsPath(tokenPath), rmErr)
		}
		if rmErr := os.Remove(OwnerSidecarPath(tokenPath)); rmErr != nil && !os.IsNotExist(rmErr) {
			return Credential{}, "", false, unverifiable("cannot remove token .owner sidecar for --fresh: "+OwnerSidecarPath(tokenPath), rmErr)
		}
		if rmErr := os.Remove(ExpirySidecarPath(tokenPath)); rmErr != nil && !os.IsNotExist(rmErr) {
			return Credential{}, "", false, unverifiable("cannot remove token .expires sidecar for --fresh: "+ExpirySidecarPath(tokenPath), rmErr)
		}
	} else if cred, detail, ok, rerr := reuseGitHubCache(ad, tokenPath, role, appName, owner, installID, req.MinRemaining); rerr != nil || ok {
		// RE-CHECK UNDER THE LOCK: a peer that held it may have just minted. Its token is
		// adopted only through the SAME checks as any reuse — no link, owner-only custody,
		// inside the reuse window, recorded expiry not past, non-empty.
		return cred, detail, ok, rerr
	}

	// --- Mint new token ---
	jwt := prebuiltJWT
	if jwt == "" {
		var kerr *Error
		jwt, kerr = signAppJWT(req, ad.Now())
		if kerr != nil {
			return Credential{}, "", false, kerr
		}
	}

	result, xerr := ExchangeJWT(ad.HTTP, jwt, installID)
	if xerr != nil {
		// A 404 on an id that came from a CACHE is the one failure the caches can cause. Drop
		// the entry and say so. Only a cached id is invalidated — an explicit install id is the
		// operator's own statement and is never second-guessed here.
		if installIDFromCache && errors.Is(xerr, ErrInstallationGone) && owner != "" {
			invalidateInstallIDCache(req.Paths, appName, owner)
			return Credential{}, "", false, unverifiable(fmt.Sprintf(
				"installation %s (cached for app=%s owner=%s) is no longer valid: %v. The cached "+
					"installation id has been removed; re-run and it will be resolved again.",
				installID, appName, owner, xerr), xerr)
		}
		return Credential{}, "", false, unverifiable("exchange JWT for installation token", xerr)
	}

	if err := WriteTokenCache(tokenPath, result.Token, req.BeforeRename); err != nil {
		return Credential{}, "", false, unverifiable("write token to "+tokenPath, err)
	}
	writePerms(tokenPath, result.Permissions)
	if owner != "" {
		writeOwnerSidecar(tokenPath, appName, owner)
	}
	expires := mintedExpiry(tokenPath, result.ExpiresAt, ad.Now())

	detail = fmt.Sprintf("minted new %s token [app=%s install %s] (expires %s)", role, appName, installID, result.ExpiresAt)
	return Credential{
		Secret:    Secret{v: result.Token},
		Path:      tokenPath,
		ExpiresAt: expires,
		Outcome:   OutcomeMinted,
		InstallID: installID,
	}, detail, false, nil
}

// reuseGitHubCache returns the cached token when it may be handed out: ok=true with the
// reused credential, ok=false (no error) when the caller must mint, or a refusal. Lstat, not
// Stat: the cache is this provider's own regular file, so a symlink here is refused — never
// handed out as the role's token, and never written through by the mint. The file must be
// owner-only, inside the reuse window, before any recorded expiry, non-empty, and (when
// minRemaining is set) left with at least that much life.
func reuseGitHubCache(ad Adapters, tokenPath, role, appName, owner, installID string, minRemaining time.Duration) (Credential, string, bool, error) {
	_, fi, serr := ad.Custody.Lstat(tokenPath, false)
	if serr != nil {
		if ad.Custody.IsLinkRefusal(serr) {
			return Credential{}, "", false, unverifiable(serr.Error(), nil)
		}
		if !os.IsNotExist(serr) {
			return Credential{}, "", false, unverifiable("cannot stat token cache: "+tokenPath, serr)
		}
		return Credential{}, "", false, nil
	}
	if err := ad.Custody.OwnerOnly(tokenPath, fi); err != nil {
		return Credential{}, "", false, unverifiable("token cache at "+tokenPath, err)
	}
	now := ad.Now()
	age := now.Sub(fi.ModTime())
	expires, recorded := cachedExpiry(tokenPath, fi.ModTime())
	// A caller with long work ahead passes over a cache with less life left than it asked for.
	if minRemaining > 0 && expires.Sub(now) < minRemaining {
		age = ReuseWindow // treated as past the window: mint over it
	}
	if age >= ReuseWindow || (recorded && !now.Before(expires)) {
		return Credential{}, "", false, nil
	}
	raw, rerr := os.ReadFile(tokenPath)
	if rerr != nil {
		return Credential{}, "", false, unverifiable("cannot read token cache: "+tokenPath, rerr)
	}
	tok := strings.TrimSpace(string(raw))
	if tok == "" {
		// An EMPTY cache is not a credential: the caller mints and replaces it.
		return Credential{}, "", false, nil
	}
	// ADOPT this cache file for the probe if it is not adopted already. Writing a separate
	// file does not touch the token's mtime, so adopting never extends its life — it only
	// lets the NEXT call recognise it without resolving.
	if owner != "" && !SidecarMatches(tokenPath, appName, owner) {
		writeOwnerSidecar(tokenPath, appName, owner)
	}
	detail := fmt.Sprintf("reused cached %s token [app=%s install %s] (%dm old)", role, appName, installID, int(age.Minutes()))
	return Credential{
		Secret:    Secret{v: tok},
		Path:      tokenPath,
		ExpiresAt: expires,
		Outcome:   OutcomeReused,
		InstallID: installID,
	}, detail, true, nil // no network call, no mint, nothing changed — no record
}

// GitHubMintLockPath is the per-cache serialisation file beside the token cache. It is a
// separate file because the cache is replaced by rename, which would orphan a lock held on
// the cache inode. Its name never matches the probe's <role>-token-<digits> shape.
func GitHubMintLockPath(tokenPath string) string { return tokenPath + ".lock" }

// DefaultGitHubMintLockWait bounds how long a mint waits for a peer's mint of the same cache
// when the request names no wait: one exchange plus the cache writes, with margin.
const DefaultGitHubMintLockWait = 60 * time.Second

type githubMintLock struct {
	f  *os.File
	lk Locker
}

func (l *githubMintLock) release() {
	if l == nil || l.f == nil {
		return
	}
	_ = l.lk.Unlock(l.f)
	_ = l.f.Close()
}

// acquireGitHubMintLock takes the per-cache mint lock, waiting up to wait for a peer to finish.
// It FAILS CLOSED: a lock it cannot take is a refusal, never an unserialised mint.
func acquireGitHubMintLock(lk Locker, wait time.Duration, role, tokenPath string) (*githubMintLock, *Error) {
	if wait <= 0 {
		wait = DefaultGitHubMintLockWait
	}
	lockPath := GitHubMintLockPath(tokenPath)
	if err := ensureCacheDirectory(filepath.Dir(tokenPath)); err != nil {
		return nil, unverifiable("prepare token directory for the mint lock at "+lockPath, err)
	}
	f, oerr := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if oerr != nil {
		return nil, unverifiable(fmt.Sprintf("cannot open the %s mint lock at %s — refusing to mint unserialised",
			role, lockPath), oerr)
	}
	deadline := time.Now().Add(wait)
	for {
		lerr := lk.TryLock(f)
		if lerr == nil {
			return &githubMintLock{f: f, lk: lk}, nil
		}
		if !lk.IsBusy(lerr) {
			_ = f.Close()
			return nil, unverifiable(fmt.Sprintf("cannot acquire the %s mint lock at %s — refusing to mint unserialised",
				role, lockPath), lerr)
		}
		if time.Now().After(deadline) {
			_ = f.Close()
			return nil, unverifiable(fmt.Sprintf(
				"another %s mint has held the mint lock at %s for >%s — refusing to start a second, overlapping mint of %s. "+
					"Re-run once the other mint finishes. (The lock is released by the OS when its holder exits, "+
					"so a leftover lock file is never itself the cause — do not delete it.)",
				role, lockPath, wait, tokenPath), nil)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// signAppJWT reads and checks the App private key and signs the App JWT. The key is READ
// here, so a deferred not-found from the snapshot is raised here (#794).
func signAppJWT(req GitHubRequest, now time.Time) (string, *Error) {
	if req.PEMErr != nil {
		var pe *Error
		if errors.As(req.PEMErr, &pe) {
			return "", pe
		}
		return "", unverifiable(req.PEMErr.Error(), nil)
	}
	pemPath := req.PEMPath
	fi, perr := os.Stat(pemPath)
	if perr != nil {
		if os.IsNotExist(perr) {
			return "", unverifiable("private key not found at "+pemPath, perr)
		}
		return "", unverifiable("cannot stat private key at "+pemPath, perr)
	}
	if merr := CheckPrivateKeyMode(pemPath, fi.Mode()); merr != nil {
		return "", merr
	}
	keyPEM, rerr := os.ReadFile(pemPath)
	if rerr != nil {
		return "", unverifiable("cannot read private key at "+pemPath, rerr)
	}
	key, kerr := ParsePrivateKey(keyPEM)
	if kerr != nil {
		return "", unverifiable("parse private key from "+pemPath, kerr)
	}
	jwt, jerr := BuildJWT(req.AppID, now, key)
	if jerr != nil {
		return "", unverifiable("sign JWT", jerr)
	}
	return jwt, nil
}

// --- key parsing / JWT -------------------------------------------------------------------

// ParsePrivateKey tries PKCS1 then PKCS8 decoding of a PEM-encoded RSA key.
func ParsePrivateKey(pemData []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemData)
	if block == nil {
		return nil, fmt.Errorf("no PEM block found")
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	if k8, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		key, ok := k8.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("PKCS8 key is not RSA")
		}
		return key, nil
	}
	return nil, fmt.Errorf("parse RSA private key (tried PKCS1 and PKCS8)")
}

func b64url(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// BuildJWT constructs an RS256-signed App JWT valid for 9 minutes, with iat skewed 60 s into
// the past for clock drift.
func BuildJWT(appID string, now time.Time, key *rsa.PrivateKey) (string, error) {
	header := b64url([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims := fmt.Sprintf(`{"iat":%d,"exp":%d,"iss":"%s"}`,
		now.Add(-60*time.Second).Unix(),
		now.Add(9*time.Minute).Unix(),
		appID,
	)
	payload := b64url([]byte(claims))
	signingInput := header + "." + payload
	sum := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", fmt.Errorf("sign JWT: %w", err)
	}
	return signingInput + "." + b64url(sig), nil
}

// PrivateKeyModeOK reports whether a private-key file's mode keeps the key away from OTHER
// principals: reject if readable by others (0o004) or writable by group or others (0o022).
// Group-read is admitted deliberately — a Kubernetes Secret volume read through fsGroup is
// necessarily 0440 — while other-read and any group/other write are refused. This is for the
// App PRIVATE KEY only; the token cache and GitLab custody keep their exact-mode checks.
func PrivateKeyModeOK(mode os.FileMode) bool {
	perm := mode.Perm()
	return perm&0o004 == 0 && perm&0o022 == 0
}

// CheckPrivateKeyMode is the fail-closed wrapper over PrivateKeyModeOK.
func CheckPrivateKeyMode(pemPath string, mode os.FileMode) *Error {
	if PrivateKeyModeOK(mode) {
		return nil
	}
	return unverifiable(
		fmt.Sprintf("private key at %s has permissions %04o; must not be readable by others or writable by group/others "+
			"(0600, 0400, 0440 and 0640 are accepted) — run: chmod 600 %s", pemPath, mode.Perm(), pemPath), nil)
}

// --- GitHub API ---------------------------------------------------------------------------

func githubGET(c *http.Client, method, url, jwt string) (int, []byte, error) {
	return githubDo(c, method, url, jwt, nil)
}

// githubDo is githubGET with an optional JSON request body.
func githubDo(c *http.Client, method, url, jwt string, payload []byte) (int, []byte, error) {
	var reqBody io.Reader
	if payload != nil {
		reqBody = strings.NewReader(string(payload))
	}
	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		return 0, nil, fmt.Errorf("create request: %w", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+jwt)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := c.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := readCappedResponse(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, body, nil
}

// resolveInstallID returns the installation id whose account.login matches owner, failing
// closed on no match.
func resolveInstallID(c *http.Client, jwt, owner string) (string, error) {
	status, body, err := githubGET(c, "GET", GitHubAPIBase+"/app/installations", jwt)
	if err != nil {
		if status == 0 {
			return "", fmt.Errorf("GET installations: %w", err)
		}
		return "", fmt.Errorf("read installations response: %w", err)
	}
	if status != 200 {
		return "", fmt.Errorf("installations HTTP %d: %s", status, string(body))
	}
	var installs []InstallationInfo
	if err := json.Unmarshal(body, &installs); err != nil {
		return "", fmt.Errorf("parse installations response: %w", err)
	}
	for _, inst := range installs {
		if strings.EqualFold(inst.Account.Login, owner) {
			return fmt.Sprintf("%d", inst.ID), nil
		}
	}
	return "", fmt.Errorf("no installation found for owner %q", owner)
}

// ExchangeJWT POSTs the signed JWT to the installation access_tokens endpoint. The token
// value is the response's `token` field; it is cached and never printed.
func ExchangeJWT(c *http.Client, jwt, installID string) (*TokenResult, error) {
	return exchangeJWTBody(c, jwt, installID, nil)
}

// MintStandaloneGitHub uses an explicit App identity for one repository. This
// operation has no desk role, audit log, or credential cache.
func MintStandaloneGitHub(c *http.Client, appID, installID, repository string, pem []byte, now time.Time) (*TokenResult, error) {
	key, err := ParsePrivateKey(pem)
	if err != nil {
		return nil, err
	}
	jwt, err := BuildJWT(appID, now, key)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(struct {
		Repositories []string `json:"repositories"`
	}{[]string{repository}})
	if err != nil {
		return nil, err
	}
	return exchangeJWTBody(c, jwt, installID, payload)
}

// exchangeJWTBody is ExchangeJWT with an access_tokens request body: the forge-side narrowing
// (repositories, permissions) a ScopeReadOnly mint asks for.
func exchangeJWTBody(c *http.Client, jwt, installID string, payload []byte) (*TokenResult, error) {
	if c == nil {
		return nil, errors.New("no HTTP transport wired")
	}
	url := fmt.Sprintf("%s/app/installations/%s/access_tokens", GitHubAPIBase, installID)
	status, body, err := githubDo(c, "POST", url, jwt, payload)
	if err != nil {
		if status == 0 {
			return nil, fmt.Errorf("POST access_tokens: %w", err)
		}
		return nil, fmt.Errorf("read response: %w", err)
	}
	if status == 404 {
		return nil, fmt.Errorf("%w: access_tokens HTTP %d: %s", ErrInstallationGone, status, string(body))
	}
	if status != 201 {
		return nil, fmt.Errorf("access_tokens HTTP %d: %s", status, string(body))
	}
	var result TokenResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parse token response: %w", err)
	}
	if result.Token == "" {
		return nil, fmt.Errorf("empty token in response")
	}
	return &result, nil
}

// --- the cache and its sidecars ------------------------------------------------------------

// PermsPath is the sidecar recording what GitHub GRANTED the installation the token was
// minted for (#571).
func PermsPath(tokenPath string) string { return tokenPath + ".perms" }

// ExpirySidecarPath records the forge's own expires_at for the cached token, so a reuse
// returns the ACTUAL expiry rather than an assumed one. A cache without it (a legacy cache,
// or a mint whose response carried no parseable expiry) is reported at the conservative
// reuse bound, mtime + ReuseWindow.
func ExpirySidecarPath(tokenPath string) string { return tokenPath + ".expires" }

// cachedExpiry returns the cache's expiry and whether it was RECORDED (true) or is the
// conservative legacy bound (false). A recorded expiry that is already past forces a mint.
func cachedExpiry(tokenPath string, mtime time.Time) (time.Time, bool) {
	b, err := os.ReadFile(ExpirySidecarPath(tokenPath))
	if err == nil {
		if t, perr := time.Parse(time.RFC3339, strings.TrimSpace(string(b))); perr == nil {
			return t, true
		}
	}
	return mtime.Add(ReuseWindow), false
}

// CacheExpiry reports the expiry of the token cache at tokenPath: the recorded mint expiry
// when the `.expires` sidecar holds one, else the conservative legacy bound mtime +
// ReuseWindow. recorded says which. An unreadable cache is an error, never a guessed expiry.
func CacheExpiry(tokenPath string) (expires time.Time, recorded bool, err error) {
	fi, err := os.Lstat(tokenPath)
	if err != nil {
		return time.Time{}, false, err
	}
	expires, recorded = cachedExpiry(tokenPath, fi.ModTime())
	return expires, recorded, nil
}

// mintedExpiry records and returns the minted token's expiry. An unparseable or missing
// expires_at is never replaced by an invented lifetime: no sidecar is written and the
// conservative bound from now is returned, exactly what a later reuse of this cache reports.
func mintedExpiry(tokenPath, expiresAt string, now time.Time) time.Time {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(expiresAt))
	if err != nil {
		_ = os.Remove(ExpirySidecarPath(tokenPath))
		return now.Add(ReuseWindow)
	}
	// Atomic like the token itself: a racing reader sees the old sidecar or the new one, never a partial.
	_ = WriteTokenCache(ExpirySidecarPath(tokenPath), t.UTC().Format(time.RFC3339)+"\n", nil)
	return t
}

// WriteTokenCache publishes token at path (0600) so a concurrent reader sees either the
// previous contents or the new token, never an empty or partial file: temp file in the SAME
// directory, synced, renamed over the path. A symlink at path is replaced, not written
// through. beforeRename, when non-nil, runs between the synced temp write and the rename.
func WriteTokenCache(path, token string, beforeRename func()) error {
	if err := ensureCacheDirectory(filepath.Dir(path)); err != nil {
		return fmt.Errorf("prepare token directory: %w", err)
	}
	return writeCredential(path, token, beforeRename)
}

func writeCredential(path, token string, beforeRename func()) (err error) {
	dir := filepath.Dir(path)
	tmpName := filepath.Join(dir, "."+filepath.Base(path)+"."+rand.Text()+".tmp")
	st, err := writeNewPrivate(tmpName, token)
	if err != nil {
		return fmt.Errorf("prepare temporary file: %w", err)
	}
	defer func() {
		if tmpName != "" {
			err = errors.Join(err, os.Remove(tmpName))
		}
	}()
	if beforeRename != nil {
		beforeRename()
	}
	if err := verifyPrivatePath(tmpName, false, st); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename temp over %s: %w", path, err)
	}
	tmpName = "" // The rename consumed the temporary name.
	SyncDir(dir)
	return verifyPrivatePath(path, false, st)
}

// Verify the new handle before writing the first byte, then retain its
// identity for both the pre-publication and final path checks.
func writeNewPrivate(path, content string) (os.FileInfo, error) {
	f, err := createPrivate(path)
	if err != nil {
		return nil, err
	}
	err = verifyPrivateHandle(f, false)
	if err == nil {
		_, err = f.WriteString(content)
	}
	if err == nil {
		err = f.Sync()
	}
	st, statErr := f.Stat()
	if err == nil {
		err = statErr
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, errors.Join(err, os.Remove(path))
	}
	return st, nil
}

func verifyPrivatePath(path string, directory bool, want os.FileInfo) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if directory && !st.IsDir() || !directory && !st.Mode().IsRegular() || want != nil && !os.SameFile(st, want) {
		return fmt.Errorf("unexpected file at %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	if opened, err := f.Stat(); err != nil || !os.SameFile(st, opened) {
		return errors.Join(fmt.Errorf("%s changed while opening", path), err, f.Close())
	}
	return errors.Join(verifyPrivateHandle(f, directory), f.Close())
}

// writePerms records the granted permission map next to the token cache, 0600, through the
// same atomic writer as the token (no torn read, no write through a link). Not fatal:
// preflight reads a missing sidecar as could-not-check rather than as a pass.
func writePerms(tokenPath string, perms map[string]string) {
	if len(perms) == 0 {
		return
	}
	keys := make([]string, 0, len(perms))
	for k := range perms {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("{")
	for i, k := range keys {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, "%q:%q", k, perms[k])
	}
	b.WriteString("}")
	_ = WriteTokenCache(PermsPath(tokenPath), b.String(), nil)
}

// SyncDir best-effort fsyncs a directory so a rename into it is durable.
func SyncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}
