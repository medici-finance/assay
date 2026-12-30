package forge_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/forge"
)

// asked is a request as the forge sees it: all that this program decides about it.
func asked(r *http.Request) string {
	h := r.Header.Clone()
	h.Del("Accept-Encoding") // these two are of the Go library
	h.Del("Content-Length")
	body, _ := io.ReadAll(r.Body)
	lines := []string{r.Method + " " + r.URL.EscapedPath() + " " + string(body)}
	for k, v := range h {
		lines = append(lines, k+": "+strings.Join(v, ","))
	}
	slices.Sort(lines[1:])
	return strings.Join(lines, "\n")
}

// What an App asks with its key and with the token made from it, byte for byte.
func TestWhatAnAppAsks(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		part := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
		if len(part) == 3 {
			var claims struct{ Iat, Exp int64 }
			raw, _ := base64.RawURLEncoding.DecodeString(part[1])
			_ = json.Unmarshal(raw, &claims)
			if left := claims.Exp - time.Now().Unix(); left < 8*60 || left > 9*60 { // GitHub allows ten minutes, and its clock may be slow
				t.Errorf("the key's own credential is good for %d more seconds", left)
			}
			r.Header.Set("Authorization", "Bearer key")
		}
		got = append(got, asked(r))
		switch r.URL.Path {
		case "/v3/app":
			_, _ = io.WriteString(w, `{"slug":"rev"}`)
		case "/v3/app/installations/42/access_tokens":
			w.WriteHeader(201) // GitHub lists every repository and right here
			_, _ = fmt.Fprintf(w, `{"repositories":%q,"token":"made","expires_at":"2099-01-01T00:00:00Z"}`, strings.Repeat("x", 100_000))
		default:
			_, _ = io.WriteString(w, `{"id":77}`)
		}
	}))
	defer srv.Close()
	src, err := forge.NewAppToken(srv.URL+"/v3/", "7", "42", keyFile(t), "o/r")
	if err != nil {
		t.Fatal(err)
	}
	f, err := forge.New(forge.Site{Kind: forge.GitHub, API: srv.URL + "/v3", Git: srv.URL, Repo: "o/r"}, src)
	if err != nil {
		t.Fatal(err)
	}
	if a, err := f.(who).Who(t.Context()); err != nil || a != (forge.Account{Login: "rev[bot]", Number: 77}) {
		t.Fatal(a, err)
	}
	const always, version = "\nAccept: application/vnd.github+json\nAuthorization: Bearer ", "\nUser-Agent: fleet\nX-Github-Api-Version: 2022-11-28"
	want := []string{
		"GET /v3/app " + always + "key" + version,
		`POST /v3/app/installations/42/access_tokens {"repositories":["r"]}` + always + "key\nContent-Type: application/json" + version,
		"GET /v3/users" + "/rev%5Bbot%5D " + always + "made" + version,
	}
	if !slices.Equal(got, want) {
		t.Errorf("asked\n%s\nwant\n%s", strings.Join(got, "\n\n"), strings.Join(want, "\n\n"))
	}
}

// When no token is made, what follows depends on the reason: a limit is waited for, a dead key is the owner's to mend, a refusal is final, and
// anything else may work the next time. The token that is about to end is not used instead.
func TestWhyAnAppGetsNoToken(t *testing.T) {
	const (
		limited = "limited"
		refused = "refused"
		dead    = "dead"
		unknown = "unknown"
	)
	path := "POST /app/installations/42/access_tokens"
	long := strings.Repeat("a", 3) + strings.Repeat("b", 1000)
	for name, c := range map[string]struct {
		code     int
		head     map[string]string
		body     string
		kind     string
		min, max time.Duration
		text     string
	}{
		"too many":                 {429, nil, "", limited, time.Minute, time.Minute, ""},
		"a time to wait":           {403, map[string]string{"Retry-After": "90"}, "", limited, 90 * time.Second, 90 * time.Second, ""},
		"a date to wait for":       {403, map[string]string{"Retry-After": time.Now().Add(10 * time.Minute).UTC().Format(http.TimeFormat)}, "", limited, 8 * time.Minute, 10 * time.Minute, ""},
		"no time that is one":      {429, map[string]string{"Retry-After": "soon"}, "", limited, time.Minute, time.Minute, ""},
		"no time at all":           {429, map[string]string{"Retry-After": "0"}, "", limited, time.Second, time.Second, ""},
		"none left":                {403, map[string]string{"X-Ratelimit-Remaining": "0", "X-Ratelimit-Reset": fmt.Sprint(time.Now().Add(20 * time.Minute).Unix())}, "", limited, 18 * time.Minute, 20 * time.Minute, ""},
		"none left until long ago": {403, map[string]string{"X-Ratelimit-Remaining": "0", "X-Ratelimit-Reset": "1"}, "", limited, time.Second, time.Second, ""},
		"some left":                {429, map[string]string{"X-Ratelimit-Remaining": "5", "X-Ratelimit-Reset": fmt.Sprint(time.Now().Add(time.Hour).Unix())}, "", limited, time.Minute, time.Minute, ""},
		"said in words":            {403, nil, "You have exceeded a secondary rate limit", limited, time.Minute, time.Minute, ""},
		"not allowed":              {403, map[string]string{"X-Ratelimit-Remaining": "7"}, "no", refused, 0, 0, "forge answered 403: no"},
		"suspended":                {404, nil, "gone", refused, 0, 0, "forge answered 404: gone"},
		"the last one":             {404, map[string]string{"X-Ratelimit-Remaining": "0"}, "gone", refused, 0, 0, "forge answered 404: gone"},
		"another place":            {302, map[string]string{"Location": "/elsewhere"}, "", refused, 0, 0, "forge answered 302: "},
		"a long answer":            {422, nil, long, refused, 0, 0, "forge answered 422: ..." + long[3:]},
		"the key is dead":          {401, nil, "", dead, 0, 0, path + ": the forge key was not accepted (401)"},
		"broken":                   {500, nil, "", unknown, 0, 0, path + ": forge answered 500"},
		"too slow":                 {408, nil, "", unknown, 0, 0, path + ": forge answered 408"},
		"no JSON":                  {201, nil, "<html>", unknown, 0, 0, path + ": read answer: invalid character"},
		"no end":                   {201, nil, `{"token":"new","expires_at":"2099-01-01T00:00:00Z"}` + strings.Repeat(" ", 33<<20), unknown, 0, 0, path + ": read answer: "},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if calls == 1 {
					_, _ = fmt.Fprintf(w, `{"token":"old","expires_at":%q}`, time.Now().Add(4*time.Minute).UTC().Format(time.RFC3339))
					return
				}
				if r.URL.Path == "/elsewhere" {
					_, _ = io.WriteString(w, `{"token":"theirs","expires_at":"2099-01-01T00:00:00Z"}`)
					return
				}
				for k, v := range c.head {
					w.Header().Set(k, v)
				}
				w.WriteHeader(c.code)
				_, _ = io.WriteString(w, c.body)
			}))
			defer srv.Close()
			src, err := forge.NewAppToken(srv.URL, "7", "42", keyFile(t), "o/r")
			if err != nil {
				t.Fatal(err)
			}
			if tok, err := src.Token(t.Context()); tok != "old" || err != nil {
				t.Fatal(tok, err)
			}
			tok, err := src.Token(t.Context())
			if err == nil || tok != "" {
				t.Fatalf("%q, %v", tok, err)
			}
			got := unknown
			var l forge.RateLimited
			switch {
			case errors.As(err, &l):
				got = limited
				if l.After < c.min || l.After > c.max {
					t.Errorf("waits %s", l.After)
				}
			case errors.Is(err, forge.ErrRefused):
				got = refused
			}
			if c.kind == dead { // told by whoever asks for the account
				f, _ := forge.New(forge.Site{Kind: forge.GitHub, API: srv.URL, Git: srv.URL, Repo: "o/r"}, src)
				if _, err := f.(who).Who(t.Context()); errors.Is(err, forge.ErrCredential) && got == unknown {
					got = dead
				}
			}
			if got != c.kind || c.text != "" && !strings.HasPrefix(err.Error(), c.text) {
				t.Errorf("%s: %.200v, want %s: %.200s", got, err, c.kind, c.text)
			}
			if c.kind == refused && err.Error() != c.text {
				t.Errorf("says %.80q", err)
			}
		})
	}
}

// The answer may repeat what was sent, and the caller may have no more time.
func TestAnAppKeepsItsKeyAndItsCallersTime(t *testing.T) {
	hang := make(chan struct{})
	quiet := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if quiet {
			<-hang
		}
		w.WriteHeader(404)
		_, _ = io.WriteString(w, "you sent <"+strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")+">")
	}))
	defer srv.Close()
	defer close(hang)
	src, err := forge.NewAppToken(srv.URL, "7", "42", keyFile(t), "o/r")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.Token(t.Context()); err == nil || !strings.HasPrefix(err.Error(), "forge answered 404: you sent <[redacted") || strings.Contains(err.Error(), ".") {
		t.Error(err)
	}
	quiet = true
	ctx, end := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer end()
	begin := time.Now()
	if _, err := src.Token(ctx); !errors.Is(err, context.DeadlineExceeded) || time.Since(begin) > 20*time.Second {
		t.Errorf("after %s: %v", time.Since(begin), err)
	}
}
