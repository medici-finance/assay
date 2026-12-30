package token_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/verifyctl/token"
	"github.com/medici-finance/assay/verifyctl/token/githubtest"
)

var (
	ctx = context.Background()
	key = func() *rsa.PrivateKey { k, _ := rsa.GenerateKey(rand.Reader, 2048); return k }()
	now = time.Unix(1_800_000_000, 0)
)

func newApp(t *testing.T) (*token.App, *githubtest.Server) {
	t.Helper()
	clock := func() time.Time { return now }
	s := githubtest.New(&key.PublicKey, clock)
	t.Cleanup(s.Close)
	s.Repos["r"], s.Repos["other"] = nil, nil
	c, err := token.NewClient(s.URL, clock)
	if err != nil {
		t.Fatal(err)
	}
	return &token.App{Client: c, ID: s.AppID, Installation: s.Installation, Key: key}, s
}

func TestMintIsForOneRepositoryAndOnePurpose(t *testing.T) {
	a, s := newApp(t)
	got, err := a.Mint(ctx, "o/r", token.ReadSource)
	if err != nil {
		t.Fatal(err)
	}
	issued := s.Tokens[got.Value]
	if issued == nil || issued.Repo != "o/r" || fmt.Sprint(issued.Permissions) != "map[contents:read metadata:read]" {
		t.Errorf("issued %+v", issued)
	}
	if left := got.Expires.Sub(now); left != time.Hour {
		t.Errorf("lives %s", left)
	}
	if text := fmt.Sprintf("%v %+v %#v %s", got, got, got, got); strings.Contains(text, got.Value) {
		t.Errorf("the token prints itself: %s", text)
	}
	if err := a.Revoke(ctx, got); err != nil || !issued.Revoked {
		t.Errorf("not revoked: %v", err)
	}
	if err := a.Revoke(ctx, got); err != nil {
		t.Errorf("revoking a dead token: %v", err)
	}
	s.Force = func(*http.Request) *githubtest.Reply { return &githubtest.Reply{Status: 502, Message: "Server Error"} }
	if err := a.Revoke(ctx, got); err == nil {
		t.Error("a failed revocation is not reported")
	}
}

func TestMintRefusesAnythingElse(t *testing.T) {
	for name, widen := range map[string]func(map[string]any){
		"every repository": func(m map[string]any) { m["repository_selection"] = "all" },
		"no repository":    func(m map[string]any) { delete(m, "repositories") },
		"second repository": func(m map[string]any) {
			m["repositories"] = []map[string]any{{"full_name": "o/r"}, {"full_name": "o/x"}}
		},
		"wrong repository":  func(m map[string]any) { m["repositories"] = []map[string]any{{"full_name": "x/r"}} },
		"write":             func(m map[string]any) { m["permissions"] = map[string]string{"contents": "write"} },
		"more permissions":  func(m map[string]any) { m["permissions"] = map[string]string{"contents": "read", "issues": "read"} },
		"fewer permissions": func(m map[string]any) { m["permissions"] = map[string]string{"metadata": "read"} },
		"long life":         func(m map[string]any) { m["expires_at"] = now.Add(8 * time.Hour).UTC().Format(time.RFC3339) },
		"expired":           func(m map[string]any) { m["expires_at"] = now.Add(-time.Second).UTC().Format(time.RFC3339) },
	} {
		t.Run(name, func(t *testing.T) {
			a, s := newApp(t)
			s.Widen = widen
			if got, err := a.Mint(ctx, "o/r", token.ReadSource); err == nil || got.Value != "" {
				t.Errorf("accepted: %v", err)
			}
			for _, issued := range s.Tokens {
				if !issued.Revoked {
					t.Error("the refused token still works")
				}
			}
		})
	}
	a, s := newApp(t)
	for _, repo := range []string{"", "r", "o/", "o/r/x"} {
		if _, err := a.Mint(ctx, repo, token.ReadSource); err == nil {
			t.Errorf("minted for %q", repo)
		}
	}
	if _, err := a.Mint(ctx, "o/r", nil); err == nil {
		t.Error("minted with every permission the App has")
	}
	if len(s.Log) != 0 {
		t.Errorf("asked GitHub anyway: %v", s.Log)
	}
	if _, err := a.Mint(ctx, "o/gone", token.ReadSource); token.Status(err) != 422 || !strings.Contains(err.Error(), "o/gone") {
		t.Errorf("unknown repository: %v", err)
	}
	a.Key, _ = rsa.GenerateKey(rand.Reader, 2048)
	if _, err := a.Mint(ctx, "o/r", token.ReadSource); token.Status(err) != 401 {
		t.Errorf("wrong key: %v", err)
	}
}

func TestRateLimitSignals(t *testing.T) {
	a, s := newApp(t)
	reset := now.Add(17 * time.Minute)
	for name, c := range map[string]struct {
		reply githubtest.Reply
		wait  time.Duration
	}{
		"primary":           {githubtest.Reply{Status: 403, Message: "API rate limit exceeded for installation ID 4242.", Header: map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": fmt.Sprint(reset.Unix())}}, 17*time.Minute + time.Second},
		"secondary":         {githubtest.Reply{Status: 403, Message: "You have exceeded a secondary rate limit.", Header: map[string]string{"Retry-After": "90", "X-RateLimit-Remaining": "4000"}}, 90 * time.Second},
		"secondary, silent": {githubtest.Reply{Status: 403, Message: "You have exceeded a secondary rate limit.", Header: map[string]string{"X-RateLimit-Remaining": "4000"}}, time.Minute},
		"429":               {githubtest.Reply{Status: 429, Message: "Too many requests"}, time.Minute},
		"no permission":     {githubtest.Reply{Status: 403, Message: "Resource not accessible by integration", Header: map[string]string{"X-RateLimit-Remaining": "4000"}}, 0},
		"server error":      {githubtest.Reply{Status: 502, Message: "Server Error", Header: map[string]string{"Retry-After": "5"}}, 0},
	} {
		s.Force = func(*http.Request) *githubtest.Reply { return &c.reply }
		err := a.Do(ctx, "GET", "/x", "t", nil, nil)
		e, ok := err.(*token.Error)
		if !ok || e.Status != c.reply.Status {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if want := now.Add(c.wait); c.wait == 0 && !e.RetryAt.IsZero() || c.wait != 0 && !e.RetryAt.Equal(want) {
			t.Errorf("%s: retry at %s, want +%s", name, e.RetryAt, c.wait)
		}
	}
}

func TestClientKeepsCredentialsOnItsOwnHost(t *testing.T) {
	leaked := false
	evil := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { leaked = true }))
	defer evil.Close()
	s := httptest.NewServer(http.RedirectHandler(evil.URL, http.StatusTemporaryRedirect))
	defer s.Close()
	c, err := token.NewClient(s.URL, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Do(ctx, "GET", "/x", "t", nil, nil); err == nil || leaked {
		t.Errorf("followed a redirect: %v", err)
	}
	for _, bad := range []string{"", "api.test", "http://api.test", "ftp://api.test", "https://u:p@api.test", "https://api.test?x"} {
		if _, err := token.NewClient(bad, time.Now); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
