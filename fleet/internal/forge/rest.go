package forge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/bodycap"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

const defaultPause = time.Minute // what GitHub asks for when it names no time

var limitText = regexp.MustCompile(`(?i)rate limit|abuse detection`)

// apiError is a definite 4xx answer: the request was not applied.
type apiError struct {
	status int
	text   string
}

func (e *apiError) Error() string { return fmt.Sprintf("forge answered %d: %s", e.status, e.text) }
func (e *apiError) Unwrap() error { return ErrRefused }

type rest struct {
	base string
	hc   *http.Client
}

func newREST(base string) rest {
	return rest{base: strings.TrimRight(base, "/"), hc: &http.Client{
		Timeout: 30 * time.Second,
		// Following a redirect can turn a POST into a GET, or carry the credential elsewhere.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// do makes one request, never repeats it, and sorts the outcome as described in forge.go.
func (r rest) do(ctx context.Context, token, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "fleet")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := r.hc.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := bodycap.ReadForgeBodyUpTo(resp.Body, "answer", 32<<20)
	switch code := resp.StatusCode; {
	case code >= 500 || code == http.StatusRequestTimeout:
		return fmt.Errorf("%s %s: forge answered %d", method, path, code)
	case code == http.StatusTooManyRequests,
		code == http.StatusForbidden && (resp.Header.Get("Retry-After") != "" ||
			resp.Header.Get("X-Ratelimit-Remaining") == "0" || limitText.Match(data)):
		return RateLimited{After: pause(resp.Header, time.Now())}
	case code == http.StatusUnauthorized:
		// A bad key says nothing about this write. Every job waits until the key is mended.
		return fmt.Errorf("%s %s: the forge key was not accepted (401)", method, path)
	case code >= 300:
		text := string(data)
		if token != "" {
			text = strings.ReplaceAll(text, token, "[redacted]") // before tail, which could cut it in half
		}
		return &apiError{status: code, text: tail(text)}
	case err != nil:
		return fmt.Errorf("%s %s: read answer: %w", method, path, err)
	case out != nil:
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("%s %s: read answer: %w", method, path, err)
		}
	}
	return nil
}

func pause(h http.Header, now time.Time) time.Duration {
	d := defaultPause
	if v := h.Get("Retry-After"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			d = time.Duration(n) * time.Second
		} else if at, err := http.ParseTime(v); err == nil {
			d = at.Sub(now)
		}
	} else if h.Get("X-Ratelimit-Remaining") == "0" {
		if n, err := strconv.ParseInt(h.Get("X-Ratelimit-Reset"), 10, 64); err == nil {
			d = time.Unix(n, 0).Sub(now)
		}
	}
	return max(d, time.Second)
}

func tail(s string) string {
	s = strings.TrimSpace(redact.String(s))
	if len(s) > 1000 {
		s = "..." + s[len(s)-1000:]
	}
	return s
}
