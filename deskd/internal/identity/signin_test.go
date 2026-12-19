package identity

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestInboxBrowserSignIn(t *testing.T) {
	g, _ := guardWith("", false, fakeRepos{}, fakePolicy{loginGated: true})
	h := g.Handler(Route{Pattern: "/inbox", Min: Commenter, Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("private handler ran") })})
	const dest = "/inbox?kind=needs-decision&state=waiting"
	for _, tc := range []struct{ method, path, accept, want string }{
		{"GET", dest, "text/html", "/auth/login?return_to=" + url.QueryEscape(dest)},
		{"GET", dest, "application/json", "login_at"},
		{"GET", "/v1/inbox", "text/html", "login_at"},
		{"POST", "/answer/a", "text/html", "login_at"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Accept", tc.accept)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != 401 || !strings.Contains(rr.Body.String(), tc.want) {
			t.Errorf("wrong refusal for %s %s: %d %s", tc.method, tc.path, rr.Code, rr.Body.String())
		}
	}
}

func TestInboxBrowserReturn(t *testing.T) {
	gh := fakeGitHub(t, "octocat")
	defer gh.Close()
	a := testAuth(t, gh)
	req := httptest.NewRequest("GET", "/auth/callback?code=sample&state=nonce", nil)
	req.Header.Set("Accept", "text/html")
	req.AddCookie(&http.Cookie{Name: stateCookie, Value: "nonce"})
	req.AddCookie(&http.Cookie{Name: returnCookie, Value: "/inbox?kind=needs-decision&state=waiting"})
	rr := httptest.NewRecorder()
	a.Handler().ServeHTTP(rr, req)
	body := rr.Body.String()
	if rr.Code != 200 || rr.Header().Get("Location") != "" || !strings.Contains(body, `href="/inbox?kind=needs-decision&amp;state=waiting"`) || rr.Header().Get("Referrer-Policy") != "no-referrer" || rr.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("bad landing page: %d %s", rr.Code, body)
	}
	_, tail, ok := strings.Cut(body, "<script>")
	js, _, end := strings.Cut(tail, "</script>")
	digest := sha256.Sum256([]byte(js))
	if !ok || !end || !strings.Contains(rr.Header().Get("Content-Security-Policy"), "sha256-"+base64.StdEncoding.EncodeToString(digest[:])) {
		t.Fatal("navigation script blocked")
	}
	for _, c := range rr.Result().Cookies() {
		if c.Name == SessionCookie && c.HttpOnly && c.SameSite == http.SameSiteStrictMode && c.Value != "" && !strings.Contains(body, c.Value) {
			return
		}
	}
	t.Fatal("missing strict session")
}
