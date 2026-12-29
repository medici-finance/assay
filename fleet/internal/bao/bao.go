// Package bao is the handful of OpenBao calls that the pool of Codex logins needs: log in with the pod's own service account, read, write
// by compare-and-swap, list and delete in a KV version 2 store, and give the token back.
package bao

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/bodycap"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

// Config says where the store is and who asks. All of it is an owner's choice; nothing has a default that belongs to somebody's cluster.
type Config struct {
	Addr      string // https://host:port
	CAFile    string // the only certificates that are trusted; "" is the system's own
	Auth      string // where the Kubernetes login is mounted
	Role      string
	Mount     string // of the KV version 2 store
	Path      string // under it; each login is one secret there
	TokenFile string // the service account's token, read anew each time
	Timeout   time.Duration
}

var (
	// ErrMoved: somebody else wrote in between. Nothing was written.
	ErrMoved = errors.New("the secret was changed by somebody else")
	// ErrNone: there is no such secret.
	ErrNone = errors.New("no such secret")
	// ErrShape: the secret does not have the fields that a login has. That is the trouble of this one secret.
	ErrShape = errors.New("the secret does not hold what it should: auth.json and reserved_by, both as text, and nothing else")
)

// answerError is a definite refusal: what was asked for has not happened.
type answerError struct {
	code int
	text string
	bare bool // it gave no reason: with 404, there is nothing there
}

func (e *answerError) Error() string { return e.text }

// Entry is one secret.
type Entry struct {
	Auth     string `json:"auth.json"`
	Reserved string `json:"reserved_by"`
	Version  int    `json:"-"`
}

// Client talks to one store.
type Client struct {
	Warn func(msg string, err error) // hears of what is no failure of the call; nil: nobody does

	cfg  Config
	http *http.Client
}

var place = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*(/[A-Za-z0-9_-][A-Za-z0-9._-]*)*$`)

// New checks the settings and makes no request.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(cfg.Addr)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "" && u.Path != "/" || u.RawQuery != "" {
		return nil, errors.New("CODEX_POOL_ADDR must be the address of OpenBao, as https://host:port")
	}
	// Logins go over this connection. Without TLS only within the machine, as in a test.
	if h := u.Hostname(); u.Scheme != "https" && (u.Scheme != "http" || h != "127.0.0.1" && h != "localhost") {
		return nil, errors.New("CODEX_POOL_ADDR must begin with https://")
	}
	for _, v := range []struct{ name, value string }{{"CODEX_POOL_ROLE", cfg.Role}, {"CODEX_POOL_AUTH", cfg.Auth}, {"CODEX_POOL_MOUNT", cfg.Mount}, {"CODEX_POOL_PATH", cfg.Path}} {
		if !place.MatchString(v.value) {
			return nil, fmt.Errorf("%s must be set: letters, digits and ._- in parts divided by /", v.name)
		}
	}
	if cfg.TokenFile == "" {
		return nil, errors.New("CODEX_POOL_TOKEN_FILE is not set")
	}
	t := &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.CAFile != "" {
		pem, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("CODEX_POOL_CA_FILE: %w", err)
		}
		t.RootCAs = x509.NewCertPool() // and no other
		if !t.RootCAs.AppendCertsFromPEM(pem) {
			return nil, errors.New("CODEX_POOL_CA_FILE holds no certificate")
		}
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 8 * time.Second
	}
	cfg.Addr = strings.TrimRight(cfg.Addr, "/")
	return &Client{cfg: cfg, http: &http.Client{
		Transport:     &http.Transport{TLSClientConfig: t, MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second}, // no proxy from the environment
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },                  // it would carry the token along
	}}, nil
}

// Session is one login at OpenBao, for a few calls.
type Session struct {
	c     *Client
	token string
}

// With logs in, runs f, and gives the token back. The token is kept nowhere else.
func (c *Client) With(ctx context.Context, f func(Session) error) error {
	jwt, err := os.ReadFile(c.cfg.TokenFile)
	if err != nil {
		return fmt.Errorf("the service account's token for OpenBao: %w", err)
	}
	var in struct {
		Auth struct {
			Token string `json:"client_token"`
		} `json:"auth"`
	}
	if _, err := c.do(ctx, "", http.MethodPost, "auth/"+c.cfg.Auth+"/login", map[string]string{"role": c.cfg.Role, "jwt": strings.TrimSpace(string(jwt))}, &in); err != nil {
		return fmt.Errorf("logging in to OpenBao: %w", err)
	}
	if in.Auth.Token == "" {
		return errors.New("logging in to OpenBao: it gave no token")
	}
	s := Session{c, in.Auth.Token}
	defer func() {
		end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if _, err := c.do(end, s.token, http.MethodPost, "auth/token/revoke-self", nil, nil); err != nil && c.Warn != nil {
			c.Warn("the token for OpenBao could not be given back; it ends by itself", err)
		}
	}()
	return f(s)
}

// List names the secrets.
func (s Session) List(ctx context.Context) ([]string, error) {
	var out struct {
		Data struct {
			Keys []string `json:"keys"`
		} `json:"data"`
	}
	_, err := s.c.do(ctx, s.token, http.MethodGet, s.c.cfg.Mount+"/metadata/"+s.c.cfg.Path+"/?list=true", nil, &out)
	if none(err) {
		return nil, nil // nothing was ever written there
	}
	return slices.DeleteFunc(out.Data.Keys, func(k string) bool { return strings.HasSuffix(k, "/") }), err
}

// Read returns the newest version, with ErrNone if there is none and ErrShape if it is no login. Even then the entry says which version a
// write has to name, and who has reserved it, if that can be read.
func (s Session) Read(ctx context.Context, name string) (Entry, error) {
	var out struct {
		Data struct {
			Data     map[string]any `json:"data"`
			Metadata struct {
				Version int `json:"version"`
			} `json:"metadata"`
		} `json:"data"`
	}
	b, err := s.c.do(ctx, s.token, http.MethodGet, s.data(name), nil, &out)
	if none(err) {
		_ = json.Unmarshal(b, &out) // a deleted version is told in full
		return Entry{Version: out.Data.Metadata.Version}, ErrNone
	}
	if err != nil {
		return Entry{}, err
	}
	if out.Data.Data == nil || out.Data.Metadata.Version == 0 {
		return Entry{}, errors.New("OpenBao gave no version: is the store KV version 2?")
	}
	e := Entry{Version: out.Data.Metadata.Version}
	auth, isText := out.Data.Data["auth.json"].(string)
	by, isName := out.Data.Data["reserved_by"].(string)
	if e.Reserved = by; !isText || !isName || len(out.Data.Data) != 2 {
		return e, ErrShape
	}
	e.Auth = auth
	return e, nil
}

// Write puts e in place of version e.Version (0: there is none yet) and returns the new version. After any error but ErrMoved and a refusal the
// caller does not know whether it was written, and has to read.
func (s Session) Write(ctx context.Context, name string, e Entry) (int, error) {
	var out struct {
		Data struct {
			Version int `json:"version"`
		} `json:"data"`
	}
	_, err := s.c.do(ctx, s.token, http.MethodPost, s.data(name), map[string]any{"options": map[string]int{"cas": e.Version}, "data": e}, &out)
	if is(err, http.StatusBadRequest) && strings.Contains(err.Error(), "check-and-set parameter did not match") {
		return 0, ErrMoved
	}
	return out.Data.Version, err
}

// Remove deletes a secret with all its versions.
func (s Session) Remove(ctx context.Context, name string) error {
	_, err := s.c.do(ctx, s.token, http.MethodDelete, s.c.cfg.Mount+"/metadata/"+s.c.cfg.Path+"/"+url.PathEscape(name), nil, nil)
	return err
}

func (s Session) data(name string) string {
	return s.c.cfg.Mount + "/data/" + s.c.cfg.Path + "/" + url.PathEscape(name)
}

func is(err error, code int) bool {
	var a *answerError
	return errors.As(err, &a) && a.code == code
}

// none tells an empty place from one that does not exist, as when the mount is wrong.
func none(err error) bool {
	var a *answerError
	return errors.As(err, &a) && a.code == http.StatusNotFound && a.bare
}

// do makes one request. What a refusal says is passed on without the path of a login or a token in it; the body of an answer never is.
func (c *Client) do(ctx context.Context, token, method, path string, in, out any) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.Addr+"/v1/"+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Vault-Request", "true")
	if token != "" {
		req.Header.Set("X-Vault-Token", token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return nil, fmt.Errorf("OpenBao cannot be reached: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := bodycap.ReadForgeBodyUpTo(resp.Body, "answer of OpenBao", 4<<20)
	if err != nil {
		return nil, fmt.Errorf("OpenBao's answer broke off: %w", err)
	}
	if resp.StatusCode >= 300 {
		var why struct {
			Errors []string `json:"errors"`
		}
		_ = json.Unmarshal(b, &why)
		text := fmt.Sprintf("OpenBao answered %d", resp.StatusCode)
		switch s := strings.TrimSpace(strings.Join(why.Errors, "; ")); {
		case resp.StatusCode == http.StatusServiceUnavailable:
			text = "OpenBao is sealed or not ready"
		case s != "":
			text += ": " + redact.String(s)
		}
		if len(text) > 300 {
			text = text[:300]
		}
		if resp.StatusCode >= 500 {
			return b, errors.New(text) // it may have been written all the same
		}
		return b, &answerError{resp.StatusCode, text, len(why.Errors) == 0}
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			return b, errors.New("OpenBao's answer cannot be read")
		}
	}
	return b, nil
}
