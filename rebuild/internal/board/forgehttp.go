package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"
)

// Direct reads of GitHub's REST interface, for the few modes that do not go through gh or deskread.

const (
	restBase    = "https://api.github.com"
	longestWait = 65 * time.Minute
)

type restClient struct {
	token   string
	refused error
	limit   int64             // the most an answer may hold, if set
	seen    map[string][]byte // what each path answered, if kept
}

// newRest uses the token given, except inside a Verify row, which has a credential of its own.
func newRest(token string) *restClient {
	c := &restClient{token: token}
	if runTokenOnly() {
		if c.token, c.refused = runToken(); c.refused != nil {
			c.refused = errors.New("could-not-check: " + c.refused.Error())
		}
	}
	return c
}

// quotaLeft is what a CI run may still spend waiting for its quota.
var quotaLeft = longestWait

func waitForQuota(d time.Duration) bool {
	if os.Getenv("GITHUB_ACTIONS") != "true" || d <= 0 || d > quotaLeft {
		return false
	}
	quotaLeft -= d
	fmt.Fprintf(os.Stderr, "GitHub read rate-limited; retrying the same read in %s (CI wait budget applies)\n", d.Round(time.Second))
	time.Sleep(d)
	return true
}

func (c *restClient) send(url string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("HTTP request build failed: %v", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	err = c.refused
	var resp *http.Response
	if err == nil {
		countRequest()
		resp, err = (&http.Client{Timeout: 30 * time.Second}).Do(req)
	}
	if err != nil {
		return nil, fmt.Errorf("HTTP transport error: %v", err)
	}
	return resp, nil
}

// get reads a path once, and once more after the wait a rate limit asks for when this is a CI run.
func (c *restClient) get(path string) (body []byte, status int, err error) {
	resp, err := c.send(restBase + path)
	if err != nil {
		return nil, 0, err
	}
	if waitForQuota(quotaWait(resp.StatusCode, resp.Header, time.Now())) {
		resp.Body.Close()
		if resp, err = c.send(restBase + path); err != nil {
			return nil, 0, err
		}
	}
	defer resp.Body.Close()
	if c.limit > 0 {
		resp.Body = http.MaxBytesReader(nil, resp.Body, c.limit)
	}
	if body, err = io.ReadAll(resp.Body); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("HTTP %d but body read failed: %v", resp.StatusCode, err)
	}
	if c.seen != nil && resp.StatusCode == http.StatusOK {
		c.seen[path] = body
	}
	return body, resp.StatusCode, nil
}

// quotaWait is how long a refused read asks to be left alone; zero when it does not say, or asks for too much.
func quotaWait(status int, h http.Header, now time.Time) time.Duration {
	if status != http.StatusForbidden && status != http.StatusTooManyRequests {
		return 0
	}
	var until time.Time
	if after := h.Get("Retry-After"); after != "" {
		if n, err := strconv.ParseInt(after, 10, 32); err == nil && n > 0 {
			return time.Duration(n) * time.Second
		}
		at, err := http.ParseTime(after)
		if err != nil || !at.After(now) {
			return 0
		}
		until = at
	} else {
		reset, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64)
		if h.Get("X-RateLimit-Remaining") != "0" || err != nil || reset <= 0 {
			return 0
		}
		until = time.Unix(reset, 0)
	}
	d := until.Sub(now)
	if d > longestWait-time.Second {
		return 0
	}
	return max(d, 0) + time.Second
}

func httpReason(status int, body []byte) string {
	var said struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &said) != nil || said.Message == "" {
		said.Message = http.StatusText(status)
	}
	return fmt.Sprintf("HTTP %d: %s", status, said.Message)
}

// into reads a path as JSON.
func (c *restClient) into(what, path string, value any) error {
	body, status, err := c.get(path)
	switch {
	case err != nil:
		return fmt.Errorf("%s: %v", what, err)
	case status != http.StatusOK:
		return fmt.Errorf("%s: %s", what, httpReason(status, body))
	}
	if err := json.Unmarshal(body, value); err != nil {
		return fmt.Errorf("%s: HTTP 200 but the response did not parse: %v", what, oldNames(err))
	}
	return nil
}
