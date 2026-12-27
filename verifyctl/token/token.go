// Package token talks to GitHub as an App: it mints installation tokens for one
// repository and one purpose, and refuses any token that turns out to be wider.
package token

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// Life is the longest a GitHub installation token lives.
	Life = time.Hour
	// maxBody bounds one response; a page of 100 Check Runs is far smaller.
	maxBody = 16 << 20
)

// Permissions maps a GitHub permission to read or write.
type Permissions map[string]string

// The three things the controller does with a token. Each is asked for by itself.
var (
	ReadSource   = Permissions{"contents": "read"}
	WriteRecords = Permissions{"contents": "write"}
	WriteChecks  = Permissions{"checks": "write"}
)

// Token is a short-lived credential for one repository. It prints as nothing useful,
// so it cannot reach a log by accident.
type Token struct {
	Value   string
	Expires time.Time
}

func (Token) String() string   { return "[token]" }
func (Token) GoString() string { return "[token]" }

// Client sends requests to one GitHub API. It follows no redirect: that could hand a
// credential to another host.
type Client struct {
	base string
	http *http.Client
	now  func() time.Time
}

// NewClient checks the API address. Plain http is accepted for a loopback address only.
func NewClient(base string, now func() time.Time) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" {
		return nil, fmt.Errorf("GitHub API address %q is malformed", base)
	}
	if ip := net.ParseIP(u.Hostname()); u.Scheme != "https" && (u.Scheme != "http" || ip == nil || !ip.IsLoopback()) {
		return nil, fmt.Errorf("GitHub API address %q is not https", base)
	}
	return &Client{base: strings.TrimSuffix(base, "/"), now: now, http: &http.Client{Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// Error is a refusal from GitHub. RetryAt is set when GitHub is limiting the rate:
// nothing may be sent with the same identity before then.
type Error struct {
	Method, Path string
	Status       int
	Message      string
	RetryAt      time.Time
}

func (e *Error) Error() string {
	s := fmt.Sprintf("GitHub refused %s %s: %d %s", e.Method, e.Path, e.Status, e.Message)
	if !e.RetryAt.IsZero() {
		s += "; rate limited until " + e.RetryAt.UTC().Format(time.RFC3339)
	}
	return s
}

// Status returns the HTTP status of a refusal, or 0 when there was no answer.
func Status(err error) int {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Status
	}
	return 0
}

// Do sends one request with a bearer credential and decodes a 2xx answer into out.
func (c *Client) Do(ctx context.Context, method, path, bearer string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "verifyctl")
	req.Header.Set("Authorization", "Bearer "+bearer)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := readCapped(resp.Body, maxBody)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var msg struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &msg)
		if len(msg.Message) > 300 {
			msg.Message = msg.Message[:300]
		}
		path, _, _ := strings.Cut(path, "?")
		return &Error{method, path, resp.StatusCode, msg.Message, c.retryAt(resp, msg.Message)}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s %s: answer is not what GitHub sends: %w", method, path, err)
	}
	return nil
}

// readCapped reads a whole body, and refuses one that is over the limit instead of cutting it off.
func readCapped(r io.Reader, limit int64) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(raw)) > limit {
		err = fmt.Errorf("the answer is larger than %d bytes", limit)
	}
	return raw, err
}

// retryAt reads GitHub's three rate-limit signals: retry-after, an exhausted primary
// limit with its reset time, and a secondary limit that names no time.
func (c *Client) retryAt(resp *http.Response, message string) time.Time {
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusTooManyRequests {
		return time.Time{}
	}
	now := c.now()
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s >= 0 {
		return now.Add(time.Duration(max(s, 1)) * time.Second)
	}
	if resp.Header.Get("X-RateLimit-Remaining") == "0" {
		if s, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && time.Unix(s, 0).After(now) {
			return time.Unix(s+1, 0)
		}
		return now.Add(time.Minute)
	}
	if resp.StatusCode == http.StatusTooManyRequests || strings.Contains(strings.ToLower(message), "rate limit") {
		return now.Add(time.Minute)
	}
	return time.Time{}
}

// App mints installation tokens. It is the only holder of the App key.
type App struct {
	*Client
	ID           int64
	Installation int64
	Key          *rsa.PrivateKey
}

// jwt proves to GitHub that we hold the App key. It is backdated for clock drift and
// stays under GitHub's ten-minute limit.
func (a *App) jwt() (string, error) {
	enc := base64.RawURLEncoding.EncodeToString
	now := a.now().Unix()
	msg := enc([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." +
		enc(fmt.Appendf(nil, `{"iat":%d,"exp":%d,"iss":"%d"}`, now-60, now+480, a.ID))
	sum := sha256.Sum256([]byte(msg))
	sig, err := rsa.SignPKCS1v15(rand.Reader, a.Key, crypto.SHA256, sum[:])
	return msg + "." + enc(sig), err
}

// Mint returns a token for exactly one repository with exactly these permissions.
// GitHub says what it granted; anything wider is revoked and refused.
func (a *App) Mint(ctx context.Context, repo string, want Permissions) (Token, error) {
	_, name, ok := strings.Cut(repo, "/")
	if !ok || name == "" || strings.Contains(name, "/") || len(want) == 0 {
		return Token{}, fmt.Errorf("cannot mint a token for repository %q with permissions %v", repo, want)
	}
	jwt, err := a.jwt()
	if err != nil {
		return Token{}, err
	}
	var got struct {
		Token        string      `json:"token"`
		ExpiresAt    time.Time   `json:"expires_at"`
		Permissions  Permissions `json:"permissions"`
		Selection    string      `json:"repository_selection"`
		Repositories []struct {
			FullName string `json:"full_name"`
		} `json:"repositories"`
	}
	path := fmt.Sprintf("/app/installations/%d/access_tokens", a.Installation)
	if err := a.Do(ctx, http.MethodPost, path, jwt, map[string]any{"repositories": []string{name}, "permissions": want}, &got); err != nil {
		return Token{}, fmt.Errorf("mint a token for %s: %w", repo, err)
	}
	if got.Token == "" {
		return Token{}, fmt.Errorf("mint a token for %s: GitHub sent none", repo)
	}
	t := Token{got.Token, got.ExpiresAt}
	refuse := func(format string, args ...any) (Token, error) {
		err := fmt.Errorf("the token minted for %s %s", repo, fmt.Sprintf(format, args...))
		return Token{}, errors.Join(err, a.Revoke(ctx, t))
	}
	if got.Selection != "selected" || len(got.Repositories) != 1 || !strings.EqualFold(got.Repositories[0].FullName, repo) {
		return refuse("covers other repositories (%s, %d listed)", got.Selection, len(got.Repositories))
	}
	for k, v := range got.Permissions {
		// GitHub adds metadata: read to every token.
		if want[k] != v && (k != "metadata" || v != "read") {
			return refuse("also allows %s: %s", k, v)
		}
	}
	for k, v := range want {
		if got.Permissions[k] != v {
			return refuse("does not allow %s: %s", k, v)
		}
	}
	if left := t.Expires.Sub(a.now()); left <= 0 || left > Life+5*time.Minute {
		return refuse("expires at %s", t.Expires.UTC().Format(time.RFC3339))
	}
	return t, nil
}

// Granted asks what the installation may do. It mints nothing.
func (a *App) Granted(ctx context.Context) (Permissions, error) {
	jwt, err := a.jwt()
	if err != nil {
		return nil, err
	}
	var got struct {
		Permissions Permissions `json:"permissions"`
	}
	err = a.Do(ctx, http.MethodGet, fmt.Sprintf("/app/installations/%d", a.Installation), jwt, nil, &got)
	return got.Permissions, err
}

// Revoke ends a token now. One that GitHub no longer accepts is already ended.
func (c *Client) Revoke(ctx context.Context, t Token) error {
	err := c.Do(ctx, http.MethodDelete, "/installation/token", t.Value, nil, nil)
	if Status(err) == http.StatusUnauthorized {
		return nil
	}
	if err != nil {
		return fmt.Errorf("revoke a token: %w", err)
	}
	return nil
}
