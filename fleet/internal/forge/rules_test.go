package forge_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/gitx"
	"github.com/medici-finance/assay/fleet/internal/testprog"
)

// says is a forge that answers what the test tells it to, and keeps the requests.
type says struct {
	*httptest.Server
	mu     sync.Mutex
	answer func(r *http.Request) (int, string)
	asked  []string // method, path with query, body
}

func newSays(t *testing.T, answer func(r *http.Request) (int, string)) *says {
	s := &says{answer: answer}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.asked = append(s.asked, r.Method+" "+r.URL.RequestURI()+" "+string(body))
		code, text := s.answer(r)
		w.WriteHeader(code)
		_, _ = io.WriteString(w, text)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *says) forge() forge.Forge {
	return forge.OnGitHub(s.URL, s.URL, repo, forge.StaticToken(secret))
}

func keyFile(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return pemFile(t, "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key))
}

func pemFile(t *testing.T, kind string, der []byte) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "app.pem")
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// Many jobs that need the credential at the same time make one new token, not one each.
func TestTokenIsRefreshedOnce(t *testing.T) {
	var made atomic.Int32
	s := newSays(t, func(*http.Request) (int, string) {
		time.Sleep(50 * time.Millisecond)
		return 201, fmt.Sprintf(`{"token":"t%d","expires_at":%q}`, made.Add(1), time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
	})
	src, err := forge.NewAppToken(s.URL, "7", "42", keyFile(t), "o/r")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if tok, err := src.Token(t.Context()); tok != "t1" || err != nil {
				t.Error(tok, err)
			}
		})
	}
	wg.Wait()
	if n := made.Load(); n != 1 {
		t.Errorf("%d tokens were made", n)
	}
}

// A key that cannot be used is refused at the start, and so are half the settings.
func TestAppKeyIsCheckedAtTheStart(t *testing.T) {
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(ec)
	plain := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(plain, []byte("no key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for what, file := range map[string]string{"absent": plain + "y", "no PEM": plain, "not RSA": pemFile(t, "PRIVATE KEY", der), "garbage": pemFile(t, "PRIVATE KEY", []byte("x"))} {
		_, err := forge.NewAppToken("http://x", "7", "42", file, "o/r")
		if want := map[string]string{"absent": "open " + file + ": no such file or directory", "no PEM": file + ": no PEM block", "not RSA": file + ": not an RSA key", "garbage": file + ": asn1: "}[what]; err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("a key file that is %s: %v, want %s", what, err, want)
		}
	}
	names := []string{"FORGE_APP_ID", "FORGE_INSTALLATION_ID", "FORGE_APP_KEY_FILE"}
	t.Setenv("FORGE_TOKEN", "")
	for _, missing := range names {
		for _, k := range names {
			t.Setenv(k, map[string]string{"FORGE_APP_ID": "7", "FORGE_INSTALLATION_ID": "42", "FORGE_APP_KEY_FILE": keyFile(t)}[k])
		}
		t.Setenv(missing, "")
		if _, err := forge.TokenFor("", forge.Site{API: "http://x", Repo: "o/r"}); err == nil || err.Error() != "set FORGE_TOKEN, or FORGE_APP_ID, FORGE_INSTALLATION_ID and FORGE_APP_KEY_FILE" {
			t.Error("started without", missing, err)
		}
	}
}

// A second identity uses its own key, the key is read again at each refresh, and an incomplete answer is no token.
func TestAppTokenRefresh(t *testing.T) {
	reply := `{"token":"a","expires_at":"2001-01-01T00:00:00Z"}`
	s := newSays(t, func(r *http.Request) (int, string) {
		part := strings.Split(r.Header.Get("Authorization"), ".")
		raw, _ := base64.RawURLEncoding.DecodeString(part[1])
		var claims struct{ Iat int64 }
		_ = json.Unmarshal(raw, &claims)
		if head, _ := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(part[0], "Bearer ")); string(head) != `{"alg":"RS256","typ":"JWT"}` {
			t.Errorf("signed as %s", head)
		}
		if claims.Iat > time.Now().Add(-30*time.Second).Unix() {
			t.Error("a forge whose clock is slow would refuse this")
		}
		return 201, reply
	})
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key) // the other form that a key file may have
	file := pemFile(t, "PRIVATE KEY", der)
	for k, v := range map[string]string{"FORGE_TOKEN": "landing", "X_FORGE_TOKEN": "", "X_FORGE_APP_ID": "7", "X_FORGE_INSTALLATION_ID": "42", "X_FORGE_APP_KEY_FILE": file} {
		t.Setenv(k, v)
	}
	src, err := forge.TokenFor("X_", forge.Site{API: s.URL, Repo: "o/r"})
	if err != nil {
		t.Fatal(err)
	}
	if tok, err := src.Token(t.Context()); tok != "a" || err != nil {
		t.Error(tok, err)
	}
	for _, reply = range []string{`{}`, `{"token":"a"}`, `{"expires_at":"2999-01-01T00:00:00Z"}`} {
		if tok, err := src.Token(t.Context()); err == nil {
			t.Errorf("%s gave %q", reply, tok)
		}
	}
	if err := os.WriteFile(file, []byte("taken away"), 0o600); err != nil {
		t.Fatal(err)
	}
	reply = `{"token":"b","expires_at":"2999-01-01T00:00:00Z"}`
	if tok, err := src.Token(t.Context()); err == nil {
		t.Errorf("the old key still made %q", tok)
	}
}

type noToken struct{ err error }

func (n noToken) Token(context.Context) (string, error) { return "", n.err }

// Without a credential nothing is sent. That is no answer about the write, whatever the reason, and a limit stays a limit.
func TestNoCredentialNoRequest(t *testing.T) {
	b, none := newBench(t), ""
	s := newSays(t, func(*http.Request) (int, string) { return 200, "[]" })
	for _, c := range []struct {
		src  forge.TokenSource
		want string
	}{{noToken{errors.New("x")}, "unknown"}, {forge.StaticToken(""), "unknown"}, {noToken{fmt.Errorf("key: %w", forge.ErrRefused)}, "unknown"}, {noToken{forge.RateLimited{After: time.Hour}}, "limited"}} {
		f, ctx := forge.OnGitHub(s.URL, s.URL, repo, c.src), t.Context()
		_, find := f.FindPR(ctx, repo, "a")
		_, fetch := f.Fetch(ctx, b.local, repo)
		_, ref := f.FetchRef(ctx, b.local, repo, "refs/dispatch/a")
		_, heads := f.Branches(ctx, repo)
		for what, err := range map[string]error{"find": find, "branches": heads, "fetch": fetch, "fetch a ref": ref, "push": f.Push(ctx, b.local, repo, "a", b.origin, &none),
			"swap": f.SwapRef(ctx, b.local, repo, "refs/dispatch/a", b.origin, "")} {
			want(t, what, err, c.want)
		}
	}
	if len(s.asked) != 0 {
		t.Errorf("sent without a credential: %v", s.asked)
	}
}

// The open pull request of the branch, else its newest. One of another branch is none.
func TestFindPRTakesTheRightOne(t *testing.T) {
	list := ""
	s := newSays(t, func(*http.Request) (int, string) { return 200, "[" + list + "]" })
	pr := func(n int, state, ref string) string {
		return fmt.Sprintf(`{"number":%d,"state":%q,"head":{"ref":%q,"repo":{"full_name":%q}}}`, n, state, ref, repo)
	}
	for _, c := range []struct {
		list []string
		want int
	}{
		{[]string{pr(9, "closed", "a"), pr(3, "closed", "a")}, 9},
		{[]string{pr(3, "closed", "a"), pr(9, "closed", "a")}, 9},
		{[]string{pr(9, "closed", "a"), pr(3, "open", "a")}, 3},
		{[]string{pr(9, "open", "b")}, 0},
		{[]string{strings.Replace(pr(9, "open", "a"), repo, "other/app", 1), pr(3, "closed", "a")}, 3},
	} {
		list = strings.Join(c.list, ",")
		if n, err := s.forge().FindPR(t.Context(), repo, "a"); n != c.want || err != nil {
			t.Errorf("%s: %d %v, want %d", list, n, err, c.want)
		}
	}
	if !strings.Contains(s.asked[0], "state=all") || !strings.Contains(s.asked[0], "head=acme%3Aa") {
		t.Error("asked for", s.asked[0])
	}
}

// Names that are not plain never reach a URL or a git command.
func TestOddNamesAreNotSent(t *testing.T) {
	s := newSays(t, func(*http.Request) (int, string) { return 200, "{}" })
	f := s.forge()
	for _, c := range [][2]string{{"acme/../x", "a"}, {"acme", "a"}, {repo, "a?b"}, {repo, "../a"}, {repo, "a..b"}, {repo, "-a"}, {repo, ""}} {
		_, ref := f.Ref(t.Context(), c[0], c[1])
		_, find := f.FindPR(t.Context(), c[0], c[1])
		_, open := f.OpenPR(t.Context(), c[0], c[1], "t", "b")
		for _, err := range []error{ref, find, open} {
			if err == nil || !strings.HasPrefix(err.Error(), fmt.Sprintf("bad branch name %q", c[1])) && err.Error() != fmt.Sprintf("bad repository name %q: this is the forge of %s", c[0], repo) {
				t.Error("accepted", c, err)
			}
		}
	}
	dir := t.TempDir()
	for _, sha := range []string{"main", "", "abc", strings.Repeat("a", 39), strings.Repeat("a", 41), strings.Repeat("a", 63), strings.Repeat("a", 65), strings.Repeat("g", 40), "+" + strings.Repeat("a", 40)} {
		if err := f.Push(t.Context(), dir, repo, "a", sha, nil); err == nil || !strings.Contains(err.Error(), "full commit ids") {
			t.Error("push of", sha, err)
		}
	}
	id := strings.Repeat("a", 40)
	if err := f.Push(t.Context(), dir, repo, "a", id, &[]string{"abc"}[0]); err == nil || !strings.Contains(err.Error(), "full commit ids") {
		t.Error("push on a short id:", err)
	}
	for _, p := range [][2]string{{id, id}, {"", ""}, {"x", ""}, {"", "x"}} {
		if err := f.SwapRef(t.Context(), dir, repo, "refs/dispatch/a", p[0], p[1]); err == nil || !strings.Contains(err.Error(), "two different") {
			t.Error("swap", p, err)
		}
	}
	if err := f.SwapRef(t.Context(), dir, repo, "refs/dispatch/a.lock", id, ""); kind(err) != "refused" || !strings.Contains(err.Error(), "bad ref name") {
		t.Error("a lock file's name:", err)
	}
	ctx, none := t.Context(), ""
	for _, name := range []string{"acme/../x", "acme", "../../app", "/app", "acme/", "acme/.x", "-a/app", "acme/app?x", "acme/app\n", "https://x/acme/app", "ac.me/app"} {
		for what, call := range map[string]func() error{
			"Ref":      func() error { _, err := f.Ref(ctx, name, "a"); return err },
			"FindPR":   func() error { _, err := f.FindPR(ctx, name, "a"); return err },
			"OpenPR":   func() error { _, err := f.OpenPR(ctx, name, "a", "t", "b"); return err },
			"ClosePR":  func() error { return f.ClosePR(ctx, name, 1) },
			"IsOpen":   func() error { _, err := f.IsOpen(ctx, name, 1); return err },
			"Approved": func() error { _, err := f.Approved(ctx, name, 1, id, "x"); return err },
			"Approve":  func() error { return f.Approve(ctx, name, 1, id, "x") },
			"OpenPRs":  func() error { _, err := f.OpenPRs(ctx, name); return err },
			"Branches": func() error { _, err := f.Branches(ctx, name); return err },
			"Push":     func() error { return f.Push(ctx, dir, name, "a", id, &none) },
			"Fetch":    func() error { _, err := f.Fetch(ctx, dir, name); return err },
			"FetchRef": func() error { _, err := f.FetchRef(ctx, dir, name, "refs/dispatch/a"); return err },
			"SwapRef":  func() error { return f.SwapRef(ctx, dir, name, "refs/dispatch/a", id, "") },
		} {
			if err := call(); err == nil || !strings.Contains(err.Error(), "bad re") {
				t.Errorf("%s with %q: %v", what, name, err)
			}
		}
	}
	if len(s.asked) != 0 {
		t.Error("sent", s.asked)
	}
}

// Every name that the forge allows is sent as it is.
func TestOrdinaryNamesAreSent(t *testing.T) {
	const full = "0123456789abcdef0123456789abcdef01234567"
	for _, sha := range []string{full, full + full[:24]} {
		for _, name := range []string{"aZ09_.+-", "A", "Z0", "0_/_Z.+-9/9/Z-_.+0", "_x"} {
			s := newSays(t, func(r *http.Request) (int, string) {
				return 200, `{"ref":"refs/heads/` + strings.TrimPrefix(r.URL.Path, "/repos/Z9_-aB0/_Z.-9_a/git/ref/heads/") + `","object":{"sha":"` + sha + `"}}`
			})
			for _, base := range []string{s.URL, s.URL + "/"} {
				if got, err := forge.OnGitHub(base, base, "Z9_-aB0/_Z.-9_a", forge.StaticToken(secret)).Ref(t.Context(), "Z9_-aB0/_Z.-9_a", name); got != sha || err != nil {
					t.Errorf("%q: %q %v", name, got, err)
				}
			}
		}
	}
	for _, name := range []string{"0a/Z", "a/0", "Z/a"} {
		s := newSays(t, func(*http.Request) (int, string) { return 200, "[]" })
		if _, err := forge.OnGitHub(s.URL, s.URL, name, forge.StaticToken(secret)).OpenPRs(t.Context(), name); err != nil {
			t.Error(name, err)
		}
	}
}

// A branch counts as absent only if the forge says so, not if it does not let us look. The same holds for the commit that main was at.
func TestNotAllowedIsNotAbsent(t *testing.T) {
	for _, code := range []int{403, 410, 422} {
		s := newSays(t, func(r *http.Request) (int, string) {
			if strings.Contains(r.URL.Path, "/git/ref/") {
				return code, "no"
			}
			return 200, "{}"
		})
		if sha, err := s.forge().Ref(t.Context(), repo, "a"); err == nil {
			t.Errorf("%d: the branch is at %q", code, sha)
		}
	}
	s := newSays(t, func(*http.Request) (int, string) { return 500, "" })
	if ok, err := s.forge().Approved(t.Context(), repo, 1, "c", "x"); ok || err == nil {
		t.Errorf("a forge that is down says that there is no approval: %v %v", ok, err)
	}
	if got := forge.BranchNames("warning: slow\nabc\trefs/heads/fleet/a\n\n"); !slices.Equal(got, []string{"fleet/a"}) {
		t.Errorf("branches: %q", got)
	}
	b, gone := newBench(t), strings.Repeat("a", 40)
	want(t, "main was at a commit nobody has", b.forge.Push(t.Context(), b.local, repo, "main", b.commit(b.origin, "x"), &gone), "unknown")
}

// Every answer is read with suspicion: what does not fit is an error, never "absent" or "done".
func TestStrangeAnswersAreErrors(t *testing.T) {
	code, text := 200, ""
	s := newSays(t, func(r *http.Request) (int, string) {
		if strings.Contains(r.URL.Path, "/git/ref/") && code == 404 || !strings.Contains(r.URL.Path, "/git/ref/") || code != 404 {
			if code == 422 && r.Method == "GET" {
				return 200, "[]"
			}
			return code, text
		}
		return 200, "{}"
	})
	f, id := s.forge(), strings.Repeat("a", 40)
	for _, text = range []string{`{}`, `{"ref":"refs/heads/ab","object":{"sha":"` + id + `"}}`, `{"ref":"refs/heads/a","object":{"sha":"abc"}}`, `not json`} {
		if sha, err := f.Ref(t.Context(), repo, "a"); err == nil {
			t.Errorf("%s was read as %q", text, sha)
		}
	}
	text = `[{"number":"x"}]`
	if n, err := f.FindPR(t.Context(), repo, "a"); err == nil {
		t.Error("a garbled list was read as", n)
	}
	code, text = 408, ""
	_, err := f.OpenPR(t.Context(), repo, "a", "t", "b")
	want(t, "408", err, "unknown")
	code, text = 422, `{"message":"A pull request already exists"}` // and then it is not in the list
	_, err = f.OpenPR(t.Context(), repo, "a", "t", "b")
	want(t, "exists, but was not found", err, "unknown")
	code, text = 403, strings.Repeat("long ", 1000)+secret
	err = f.ClosePR(t.Context(), repo, 1)
	if s := fmt.Sprint(err); len(s) > 1200 || strings.Contains(s, secret) {
		t.Errorf("an error of %d bytes; the credential in it: %v", len(s), strings.Contains(s, secret))
	}
}

// Lists that never end give an error, not a part that looks whole.
func TestEndlessListsAreErrors(t *testing.T) {
	one := fmt.Sprintf(`{"number":1,"state":"COMMENTED","head":{"repo":{"full_name":%q}}}`, repo)
	s := newSays(t, func(*http.Request) (int, string) { return 200, "[" + strings.Repeat(one+",", 99) + one + "]" })
	if prs, err := s.forge().OpenPRs(t.Context(), repo); err == nil {
		t.Errorf("%d pull requests", len(prs))
	}
	if ok, err := s.forge().Approved(t.Context(), repo, 1, strings.Repeat("a", 40), "b"); ok || err == nil {
		t.Error(ok, err)
	}
}

// What is asked for: a draft against main, a closed one, an approval of exactly this commit.
func TestWhatIsWritten(t *testing.T) {
	s := newSays(t, func(r *http.Request) (int, string) {
		h := r.Header
		if !strings.HasSuffix(h.Get("Authorization"), " "+secret) || !strings.HasPrefix(h.Get("Accept"), "application/vnd.github") || h.Get("User-Agent") == "" || !strings.HasPrefix(h.Get("Content-Type"), "application/json") {
			t.Errorf("sent with %v", h)
		}
		switch {
		case r.Method == "PATCH":
			return 200, `{"number":5,"state":"closed"}`
		case strings.HasSuffix(r.URL.Path, "/reviews"):
			return 200, `{"id":1,"state":"APPROVED","commit_id":"` + strings.Repeat("c", 40) + `"}`
		}
		return 200, `{"number":5,"state":"open","head":{"ref":"a","sha":"` + strings.Repeat("c", 40) + `","repo":{"full_name":"` + repo + `"}}}`
	})
	f, ctx := s.forge(), t.Context()
	if n, err := f.OpenPR(ctx, repo, "a", "title", "text"); n != 5 || err != nil {
		t.Error(n, err)
	}
	if err := errors.Join(f.ClosePR(ctx, repo, 5), f.Approve(ctx, repo, 5, strings.Repeat("c", 40), "fine")); err != nil {
		t.Error(err)
	}
	want := `POST /repos/acme/app/pulls {"base":"main","body":"text","draft":true,"head":"a","title":"title"}
PATCH /repos/acme/app/pulls/5 {"state":"closed"}
GET /repos/acme/app/pulls/5 
POST /repos/acme/app/pulls/5/reviews {"body":"fine","commit_id":"` + strings.Repeat("c", 40) + `","event":"APPROVE"}`
	if got := strings.Join(s.asked, "\n"); got != want {
		t.Errorf("sent\n%s\nwant\n%s", got, want)
	}
}

// Only an approval counts as one: not a comment, nor a change request, by the same account on the same commit.
func TestOnlyAnApprovalApproves(t *testing.T) {
	state := ""
	s := newSays(t, func(*http.Request) (int, string) {
		return 200, `[{"state":"` + state + `","commit_id":"` + strings.Repeat("c", 40) + `","user":{"login":"Rev[bot]"}}]`
	})
	for st, want := range map[string]bool{"APPROVED": true, "COMMENTED": false, "CHANGES_REQUESTED": false, "DISMISSED": false} {
		state = st
		if ok, err := s.forge().Approved(t.Context(), repo, 1, strings.Repeat("c", 40), "rev[bot]"); ok != want || err != nil {
			t.Error(st, ok, err)
		}
	}
}

// How long a limit lasts.
func TestLengthOfAPause(t *testing.T) {
	var head map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range head {
			w.Header().Set(k, v)
		}
		w.WriteHeader(429)
	}))
	defer srv.Close()
	f := forge.OnGitHub(srv.URL, srv.URL, repo, forge.StaticToken(secret))
	for _, c := range []struct {
		head     map[string]string
		min, max time.Duration
	}{
		{map[string]string{"Retry-After": time.Now().Add(10 * time.Minute).UTC().Format(http.TimeFormat)}, 9 * time.Minute, 10 * time.Minute},
		{map[string]string{"Retry-After": "0"}, time.Second, time.Second},
		{map[string]string{"X-Ratelimit-Remaining": "0", "X-Ratelimit-Reset": "1"}, time.Second, time.Second},
		{map[string]string{"Retry-After": "soon"}, time.Minute, time.Minute},
	} {
		head = c.head
		var limited forge.RateLimited
		if err := f.ClosePR(t.Context(), repo, 1); !errors.As(err, &limited) || limited.After < c.min || limited.After > c.max {
			t.Errorf("%v: %v", head, err)
		}
	}
}

// What git prints is sorted into moved, refused, limited and unknown, from the reason alone and not from the branch's name.
func TestWhatGitSaysAboutAPush(t *testing.T) {
	bin := t.TempDir()
	saw := filepath.Join(bin, "env")
	script := "#!/bin/sh\nenv > " + saw + "\necho \"$@\" >> " + saw + "\nprintf '%s\\n' \"$SAY_OUT\"\nprintf '%s\\n' \"$SAY_ERR\" >&2\nexit 1\n"
	if err := testprog.Write(filepath.Join(bin, "git"), []byte(script)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("GIT_DIR", "/elsewhere")
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		t.Setenv(k, "de_DE.UTF-8")
	}
	f, dir, id := forge.OnGitHub("http://x", "http://x", repo, forge.StaticToken(secret)), t.TempDir(), strings.Repeat("a", 40)
	type said struct{ out, err, want string }
	var more []said
	for _, no := range []string{"Declined", "protected", "prohibited", "Denied", "refusing", "not allowed", "permission"} {
		more = append(more, said{"!\ta:refs/heads/a\t[remote rejected] (" + no + ")", "", "refused"}, said{"!\ta:refs/heads/a\t[remote failure] (" + no + ")", "", "unknown"})
	}
	for _, key := range []string{"Authentication failed", "could not read Username", "could not read Password"} { // whatever else is said
		more = append(more, said{"", "fatal: " + key + "\nremote: Repository not found.", "unknown"})
	}
	for _, c := range append(more, []said{
		{"", "error: RPC failed; HTTP 401", "unknown"},
		{"", "The requested URL returned error: 300", "refused"},
		{"!\ta:refs/heads/a\t[rejected] (stale info)", "", "moved"},
		{"!\ta:refs/heads/a\t[rejected] (non-fast-forward)", "", "refused"},
		{"!\ta:refs/heads/a\t[remote rejected] (protected branch hook declined)", "", "refused"},
		{"!\ta:refs/heads/a\t[remote rejected] (cannot lock ref)", "", "unknown"},
		{"!\ta:refs/heads/a\t[remote rejected] (cannot lock ref)", "The requested URL returned error: 403", "unknown"},
		{"!\ta:refs/heads/protected(stale info)\t[remote failure]", "", "unknown"},
		{"", "fatal: Authentication failed for 'http://x'", "unknown"},
		{"", "fatal: The requested URL returned error: 401", "unknown"},
		{"", "remote: Repository not found.", "refused"},
		{"", "fatal: unable to access: The requested URL returned error: 403", "refused"},
		{"", "error: RPC failed; HTTP 403", "limited"},
		{"", "remote: secondary rate limit\nThe requested URL returned error: 403", "limited"},
		{"", "error: RPC failed; HTTP 429", "limited"},
		{"", "The requested URL returned error: 408", "unknown"},
		{"", "The requested URL returned error: 500", "unknown"},
		{"", "fatal: the remote end hung up unexpectedly", "unknown"},
	}...) {
		t.Setenv("SAY_OUT", c.out)
		t.Setenv("SAY_ERR", c.err)
		want(t, c.out+c.err, f.Push(t.Context(), dir, repo, "a", id, nil), c.want)
	}
	env, _ := os.ReadFile(saw)
	for _, w := range []string{"LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "credential.helper", "core.hooksPath", "/dev/null", "http.followRedirects", "http.lowSpeedLimit", "http.lowSpeedTime"} {
		if !strings.Contains(string(env), w) {
			t.Errorf("git ran without %s", w)
		}
	}
	if strings.Contains(string(env), "/elsewhere") || strings.Contains(string(env), "de_DE") {
		t.Error("git ran with the settings of the caller")
	}
	t.Setenv("SAY_ERR", "fatal: unable to access")
	if id, err := f.FetchRef(t.Context(), dir, repo, "refs/dispatch/a"); err == nil {
		t.Errorf("a failed fetch says that the ref is %q", id)
	}
}

// A swap with a wrong idea of what is there changes nothing, whichever way it is wrong.
func TestSwapNeedsWhatIsThere(t *testing.T) {
	b, ctx := newBench(t), t.Context()
	const ref = "refs/dispatch/a"
	tag := func(text string) string {
		id, err := gitx.Repo(b.local).MakeTag(ctx, "dispatch/a", "a <a@example.com>", text, time.Unix(1700000000, 0))
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	one, two := tag("one"), tag("two")
	want(t, "claim", b.forge.SwapRef(ctx, b.local, repo, ref, one, ""), "ok")
	want(t, "delete another", b.forge.SwapRef(ctx, b.local, repo, ref, "", two), "moved")
	want(t, "renew another", b.forge.SwapRef(ctx, b.local, repo, ref, two, b.origin), "moved")
	if got, err := b.forge.FetchRef(ctx, b.local, repo, ref); got != one || err != nil {
		t.Error(got, err)
	}
}

// A cancel also ends what git has started: the helper that talks to the forge.
func TestCancelReachesTheHelpersOfGit(t *testing.T) {
	bin := t.TempDir()
	pid := filepath.Join(bin, "pid")
	if err := testprog.Write(filepath.Join(bin, "git"), []byte("#!/bin/sh\nsleep 300 &\necho $! > "+pid+".new; mv "+pid+".new "+pid+"\nwait\n")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		_, err := forge.OnGitHub("http://x", "http://x", repo, forge.StaticToken(secret)).Fetch(ctx, t.TempDir(), repo)
		ended <- err
	}()
	var child string
	for end := time.Now().Add(time.Minute); child == ""; time.Sleep(10 * time.Millisecond) {
		data, _ := os.ReadFile(pid)
		if child = strings.TrimSpace(string(data)); child == "" && time.Now().After(end) {
			t.Fatal("git never started its helper")
		}
	}
	cancel()
	select {
	case err := <-ended:
		want(t, "a cancelled fetch", err, "unknown")
	case <-time.After(2 * time.Minute):
		t.Fatal("the fetch goes on")
	}
	for end := time.Now().Add(time.Minute); ; time.Sleep(10 * time.Millisecond) {
		stat, err := os.ReadFile("/proc/" + child + "/stat")
		if err != nil || strings.Contains(string(stat), ") Z ") {
			return
		}
		if time.Now().After(end) {
			t.Fatal("the helper still runs")
		}
	}
}
