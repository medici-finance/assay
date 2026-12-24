package forgelabels

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/forge"
)

const (
	maxResponse    = 4 << 20
	requestTimeout = 30 * time.Second
)

// ValidateAPIBase wants https, or plain http to this machine.
func ValidateAPIBase(name, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%s=%q is not an absolute URL (want e.g. https://api.github.com or https://gitlab.example.com/api/v4)", name, raw)
	}
	if u.Scheme == "https" || u.Scheme == "http" && slices.Contains([]string{"127.0.0.1", "::1", "localhost"}, u.Hostname()) {
		return nil
	}
	return fmt.Errorf("%s=%q is not https — refusing to send a credential over an unencrypted "+
		"connection (plain http is accepted only for a loopback test stub)", name, raw)
}

// ReadCredentialFile reads a credential from a regular file only its owner can read.
func ReadCredentialFile(name, path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("%s is not set (a FILE holding the credential — never a flag value or an environment variable)", name)
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("%s %s: %v", name, path, err)
	}
	fi, err := os.Lstat(target)
	if err != nil {
		return "", fmt.Errorf("%s %s: %v", name, path, err)
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%s %s is not a regular file", name, target)
	}
	if err := cred.OwnerOnly(target, fi); err != nil {
		return "", fmt.Errorf("%s: %v", name, err)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		return "", fmt.Errorf("%s %s: %v", name, target, err)
	}
	token := strings.TrimSpace(string(raw))
	if token == "" {
		return "", fmt.Errorf("%s %s is empty", name, path)
	}
	return token, nil
}

type httpTransport struct {
	base   string
	client http.Client
	header map[string]string
}

// NewHTTPTransport sends a token to one forge and follows no redirect with it.
func NewHTTPTransport(kind, base string, client *http.Client, token string) (Transport, error) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if err := ValidateAPIBase("forge API base", base); err != nil {
		return nil, err
	}
	t := &httpTransport{base: base}
	if client != nil {
		t.client = *client
	}
	if t.client.Timeout <= 0 {
		t.client.Timeout = requestTimeout
	}
	t.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	switch kind {
	case "github":
		t.header = map[string]string{"Authorization": "Bearer " + token, "Accept": "application/vnd.github+json"}
	case "gitlab":
		t.header = map[string]string{"PRIVATE-TOKEN": token}
	default:
		return nil, errors.New("forge must be github or gitlab, got " + kind)
	}
	return t, nil
}

func (t *httpTransport) Do(method, path string, body any) (Response, error) {
	fail := func(doing string, err error) (Response, error) {
		// The URL in a client error repeats the path.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return Response{}, fmt.Errorf("%s %s: %s%v", method, path, doing, err)
	}
	var send io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fail("encode request: ", err)
		}
		send = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, t.base+path, send)
	if err != nil {
		return fail("build request: ", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range t.header {
		req.Header.Set(k, v)
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return fail("", err)
	}
	defer resp.Body.Close()
	raw, err := forge.ReadUpTo(resp.Body, method+" "+path, maxResponse)
	if err != nil && !forge.OverCap(err) {
		err = fmt.Errorf("%s %s: read response: %v", method, path, err)
	}
	if err != nil {
		raw = nil
	}
	return Response{resp.StatusCode, raw}, err
}
