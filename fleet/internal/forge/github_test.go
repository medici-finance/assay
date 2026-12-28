package forge_test

import (
	"bytes"
	"context"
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
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/fakes"
	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/gitx"
	"github.com/medici-finance/assay/fleet/internal/testprog"
)

const (
	repo   = "acme/app"
	secret = "tok-very-secret"
)

type bench struct {
	t      *testing.T
	fake   *fakes.Forge
	url    string
	local  string // the controller's bare repository
	origin string // main at the start
	forge  forge.Forge
}

func newBench(t *testing.T) *bench {
	t.Helper()
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com"} {
		t.Setenv(k, v)
	}
	dir := t.TempDir()
	b := &bench{t: t, local: t.TempDir()}
	b.git("init", "--quiet", "--bare", "--initial-branch=main")
	b.git("update-ref", "refs/heads/main", b.commit("", "start"))
	if made, err := fakes.SeedRepo(dir, repo, b.local, "main"); err != nil || !made {
		t.Fatal(made, err)
	}
	var err error
	if b.fake, err = fakes.NewForge(dir, secret); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(b.fake)
	t.Cleanup(srv.Close)
	b.url = srv.URL
	b.forge = forge.OnGitHub(srv.URL, srv.URL, repo, forge.StaticToken(secret))
	if b.origin, err = b.forge.Fetch(t.Context(), b.local, repo); err != nil {
		t.Fatal(err)
	}
	return b
}

func (b *bench) git(args ...string) string { return b.gitIn("", args...) }

func (b *bench) gitIn(stdin string, args ...string) string {
	b.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", b.local}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		b.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit makes a commit with one file holding text.
func (b *bench) commit(parent, text string) string {
	b.t.Helper()
	blob := b.gitIn(text, "hash-object", "-w", "--stdin")
	args := []string{"commit-tree", "-m", "c", b.gitIn("100644 blob "+blob+"\tfile\n", "mktree")}
	if parent != "" {
		args = append(args, "-p", parent)
	}
	return b.git(args...)
}

func (b *bench) faults(f fakes.Faults) {
	b.t.Helper()
	data, _ := json.Marshal(f)
	resp, err := http.Post(b.url+"/_fake/faults", "application/json", bytes.NewReader(data))
	if err != nil || resp.StatusCode != 200 {
		b.t.Fatal(resp, err)
	}
	_ = resp.Body.Close()
}

func (b *bench) state() (st fakes.ForgeState) {
	b.t.Helper()
	resp, err := http.Get(b.url + "/_fake/state")
	if err != nil {
		b.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		b.t.Fatal(err)
	}
	return st
}

func (b *bench) ref(branch string) string {
	b.t.Helper()
	sha, err := b.forge.Ref(b.t.Context(), repo, branch)
	if err != nil {
		b.t.Fatal(err)
	}
	return sha
}

func kind(err error) string {
	var limited forge.RateLimited
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, forge.ErrMoved):
		return "moved"
	case errors.Is(err, forge.ErrRefused):
		return "refused"
	case errors.As(err, &limited):
		return "limited"
	}
	return "unknown"
}

func want(t *testing.T, what string, err error, k string) {
	t.Helper()
	if kind(err) != k {
		t.Errorf("%s: got %s (%v), want %s", what, kind(err), err, k)
	}
}

func TestJobLifeOnTheForge(t *testing.T) {
	b, ctx := newBench(t), t.Context()
	none := ""
	if sha := b.ref("fleet/a"); sha != "" {
		t.Fatal("absent branch at", sha)
	}
	if n, err := b.forge.FindPR(ctx, repo, "fleet/a"); n != 0 || err != nil {
		t.Fatal(n, err)
	}
	head := b.commit(b.origin, "a")
	want(t, "create", b.forge.Push(ctx, b.local, repo, "fleet/a", head, &none), "ok")
	want(t, "repeat", b.forge.Push(ctx, b.local, repo, "fleet/a", head, &none), "ok")
	want(t, "create existing", b.forge.Push(ctx, b.local, repo, "fleet/a", b.commit(b.origin, "x"), &none), "moved")
	n, err := b.forge.OpenPR(ctx, repo, "fleet/a", "A", "body")
	if n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if again, err := b.forge.OpenPR(ctx, repo, "fleet/a", "A", "body"); again != n || err != nil {
		t.Fatal("duplicate:", again, err)
	}
	// A rebuild is not a fast-forward and replaces the branch; the pull request follows.
	head = b.commit(b.origin, "a2")
	want(t, "replace", b.forge.Push(ctx, b.local, repo, "fleet/a", head, nil), "ok")

	stray := b.commit("", "stray")
	want(t, "not a fast-forward", b.forge.Push(ctx, b.local, repo, "main", stray, &b.origin), "refused")
	want(t, "wrong old", b.forge.Push(ctx, b.local, repo, "main", b.commit(head, "y"), &head), "moved")
	want(t, "main without old", b.forge.Push(ctx, b.local, repo, "main", head, nil), "unknown")
	if b.ref("main") != b.origin {
		t.Fatal("main moved")
	}
	want(t, "land", b.forge.Push(ctx, b.local, repo, "main", head, &b.origin), "ok")
	b.git("update-ref", "refs/heads/main", stray) // Fetch overwrites whatever the mirror had
	if got, err := b.forge.Fetch(ctx, b.local, repo); got != head || err != nil || b.git("rev-parse", "main") != head {
		t.Fatal(got, err)
	}
	st := b.state()
	if pr := st.PRs[0]; !pr.Draft || !pr.Merged || pr.State != "closed" || pr.Head.SHA != head {
		t.Errorf("pull request %+v", pr)
	}
	if l := st.Landings; len(l) != 1 || l[0].From != b.origin || l[0].To != head || l[0].Forced || len(l[0].PRs) != 1 || l[0].PRs[0] != n {
		t.Errorf("landings %+v", l)
	}
	want(t, "close merged", b.forge.ClosePR(ctx, repo, n), "ok")
	if found, err := b.forge.FindPR(ctx, repo, "fleet/a"); found != n || err != nil {
		t.Error("closed pull request not found:", found, err)
	}
	_, err = b.forge.OpenPR(ctx, repo, "fleet/a", "A", "")
	want(t, "nothing to merge", err, "refused")
}

// The important case: the write happened, the answer never came. The caller sees "unknown", and looking tells the truth.
func TestLostAcknowledgement(t *testing.T) {
	for name, fault := range map[string]fakes.Faults{"cut": {AfterCut: 1, Count: 1}, "502": {After502: 1, Count: 1}} {
		t.Run(name, func(t *testing.T) {
			b, ctx, none := newBench(t), t.Context(), ""
			head := b.commit(b.origin, "a")

			b.faults(fault)
			want(t, "push", b.forge.Push(ctx, b.local, repo, "fleet/a", head, &none), "unknown")
			if b.ref("fleet/a") != head {
				t.Error("Ref does not show the push")
			}
			b.faults(fault)
			_, err := b.forge.OpenPR(ctx, repo, "fleet/a", "A", "")
			want(t, "open", err, "unknown")
			if n, err := b.forge.FindPR(ctx, repo, "fleet/a"); n != 1 || err != nil {
				t.Error("FindPR does not show the pull request:", n, err)
			}
			b.faults(fault)
			want(t, "land", b.forge.Push(ctx, b.local, repo, "main", head, &b.origin), "unknown")
			if b.ref("main") != head {
				t.Error("Ref does not show the landing")
			}
			want(t, "land again", b.forge.Push(ctx, b.local, repo, "main", head, &b.origin), "ok")
			b.faults(fault)
			want(t, "close", b.forge.ClosePR(ctx, repo, 1), "unknown")

			st := b.state()
			if len(st.PRs) != 1 || len(st.Landings) != 1 || len(st.Writes) != 4 {
				t.Errorf("%d pull requests, %d landings, writes %+v", len(st.PRs), len(st.Landings), st.Writes)
			}
			t.Log("requests", st.Requests)
		})
	}
}

func TestNothingAppliedBefore502(t *testing.T) {
	b, ctx, none := newBench(t), t.Context(), ""
	head := b.commit(b.origin, "a")
	b.faults(fakes.Faults{Before502: 1})
	want(t, "push", b.forge.Push(ctx, b.local, repo, "fleet/a", head, &none), "unknown")
	_, err := b.forge.OpenPR(ctx, repo, "fleet/a", "A", "")
	want(t, "open", err, "unknown")
	_, err = b.forge.Ref(ctx, repo, "main")
	want(t, "ref", err, "unknown")
	_, err = b.forge.FindPR(ctx, repo, "main")
	want(t, "find", err, "unknown")
	_, err = b.forge.Fetch(ctx, b.local, repo)
	want(t, "fetch", err, "unknown")
	b.faults(fakes.Faults{})
	if st := b.state(); len(st.Writes) != 0 || b.ref("fleet/a") != "" {
		t.Errorf("something was applied: %+v", st.Writes)
	}
}

func TestConcurrentCompareAndSwap(t *testing.T) {
	b, ctx := newBench(t), t.Context()
	main := b.origin
	for round := range 3 {
		var heads []string
		for i := range 6 {
			heads = append(heads, b.commit(main, fmt.Sprint(round, i)))
		}
		errs := make([]error, len(heads))
		var wg sync.WaitGroup
		for i, head := range heads {
			wg.Go(func() { errs[i] = b.forge.Push(ctx, b.local, repo, "main", head, &main) })
		}
		wg.Wait()
		winner := ""
		for i, err := range errs {
			switch kind(err) {
			case "ok":
				if winner != "" {
					t.Fatal("two winners")
				}
				winner = heads[i]
			case "moved":
			case "unknown": // lost at the server, after sending: a second push settles it
				want(t, "second push", b.forge.Push(ctx, b.local, repo, "main", heads[i], &main), "moved")
			default:
				t.Errorf("loser got %v", err)
			}
		}
		if winner == "" || b.ref("main") != winner {
			t.Fatalf("winner %q, main %s", winner, b.ref("main"))
		}
		main = winner
	}
	if st := b.state(); len(st.Landings) != 3 || len(st.Writes) != 3 {
		t.Errorf("landings %+v", st.Landings)
	}
}

func TestLimitsAndRefusalsFromTheFake(t *testing.T) {
	b, ctx, none := newBench(t), t.Context(), ""
	head := b.commit(b.origin, "a")

	bad := forge.OnGitHub(b.url, b.url, repo, forge.StaticToken("wrong"))
	_, err := bad.Ref(ctx, repo, "main")
	want(t, "ref with bad token", err, "unknown")
	want(t, "push with bad token", bad.Push(ctx, b.local, repo, "fleet/a", head, &none), "unknown")
	_, err = forge.OnGitHub(b.url, b.url, "acme/other", forge.StaticToken(secret)).Ref(ctx, "acme/other", "main")
	want(t, "ref in missing repo", err, "refused") // not "", which would mean the branch is absent
	want(t, "push to missing repo", b.forge.Push(ctx, b.local, "acme/other", "fleet/a", head, &none), "refused")
	_, err = b.forge.OpenPR(ctx, repo, "absent", "A", "")
	want(t, "open without branch", err, "refused")

	b.fake.SetLimits(16, 0)
	want(t, "push over the hourly cap", b.forge.Push(ctx, b.local, repo, "fleet/a", head, &none), "limited")
	_, err = b.forge.OpenPR(ctx, repo, "fleet/a", "A", "")
	want(t, "open over the hourly cap", err, "limited")
	b.fake.SetLimits(0, 500)
	want(t, "push over concurrency", b.forge.Push(ctx, b.local, repo, "fleet/a", head, &none), "limited")
	_, err = b.forge.Ref(ctx, repo, "main")
	want(t, "ref over concurrency", err, "limited")
}

func TestAnswersToErrors(t *testing.T) {
	var mu sync.Mutex
	var code int
	var header http.Header
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		for k, v := range header {
			w.Header()[k] = v
		}
		w.WriteHeader(code)
		_, _ = fmt.Fprint(w, body)
	}))
	defer srv.Close()
	f := forge.OnGitHub(srv.URL, srv.URL, repo, forge.StaticToken(secret))
	h := func(kv ...string) http.Header {
		out := http.Header{}
		for i := 0; i < len(kv); i += 2 {
			out.Set(kv[i], kv[i+1])
		}
		return out
	}
	reset := fmt.Sprint(time.Now().Add(10 * time.Minute).Unix())
	for _, c := range []struct {
		name     string
		code     int
		header   http.Header
		body     string
		want     string
		min, max time.Duration
	}{
		{"retry-after", 403, h("Retry-After", "7"), "", "limited", 7 * time.Second, 7 * time.Second},
		{"primary", 403, h("X-RateLimit-Remaining", "0", "X-RateLimit-Reset", reset), "", "limited", 9 * time.Minute, 10 * time.Minute},
		{"secondary text", 403, nil, `{"message":"You have exceeded a secondary rate limit"}`, "limited", time.Minute, time.Minute},
		{"429", 429, nil, "", "limited", time.Minute, time.Minute},
		{"forbidden", 403, h("X-RateLimit-Remaining", "4000"), `{"message":"Resource not accessible by integration"}`, "refused", 0, 0},
		{"validation", 422, nil, `{"message":"Validation Failed"}`, "refused", 0, 0},
		{"many choices", 300, nil, `{"number":5}`, "unknown", 0, 0},
		{"no such repo, with the word", 404, h("Retry-After", "7"), "rate limit", "refused", 0, 0},
		{"abuse", 403, nil, "ABUSE detection", "limited", time.Minute, time.Minute},
		{"renamed repo", 301, h("Location", "/elsewhere"), "", "unknown", 0, 0},
		{"server error", 500, nil, "", "unknown", 0, 0},
		{"unavailable", 503, h("Retry-After", "5"), "", "unknown", 0, 0},
		{"broken success", 201, nil, `{"numb`, "unknown", 0, 0},
		{"empty success", 201, nil, `{}`, "unknown", 0, 0},
	} {
		mu.Lock()
		code, header, body = c.code, c.header, c.body
		mu.Unlock()
		_, err := f.OpenPR(t.Context(), repo, "b", "t", "")
		want(t, c.name, err, c.want)
		var limited forge.RateLimited
		if errors.As(err, &limited) && (limited.After < c.min || limited.After > c.max) {
			t.Errorf("%s: pause %s", c.name, limited.After)
		}
	}
	local := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", "--bare", local).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	for c, k := range map[int]string{301: "refused", 401: "unknown", 403: "refused", 404: "refused", 429: "limited", 500: "unknown", 503: "unknown"} {
		mu.Lock()
		code, header, body = c, nil, ""
		mu.Unlock()
		_, err := f.Fetch(t.Context(), local, repo)
		want(t, fmt.Sprint("fetch ", c), err, k)
	}
}

func TestTimeoutIsUnknown(t *testing.T) {
	b, none := newBench(t), ""
	b.faults(fakes.Faults{LatencyMS: 120000})
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	begin := time.Now()
	want(t, "push", b.forge.Push(ctx, b.local, repo, "fleet/a", b.commit(b.origin, "a"), &none), "unknown")
	_, err := b.forge.OpenPR(ctx, repo, "fleet/a", "A", "")
	want(t, "open", err, "unknown")
	if d := time.Since(begin); d > time.Minute {
		t.Error("cancel took", d)
	}
}

func TestCredentialStaysOutOfArgvConfigAndErrors(t *testing.T) {
	b, none := newBench(t), ""
	head := b.commit(b.origin, "a")
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin, logFile := t.TempDir(), filepath.Join(t.TempDir(), "argv")
	script := fmt.Sprintf("#!/bin/sh\necho \"$@\" >> '%s'\nexec '%s' \"$@\"\n", logFile, real)
	if err := testprog.Write(filepath.Join(bin, "git"), []byte(script)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	want(t, "push", b.forge.Push(t.Context(), b.local, repo, "fleet/a", head, &none), "ok")
	_, err = b.forge.Fetch(t.Context(), b.local, repo)
	want(t, "fetch", err, "ok")
	pushErr := b.forge.Push(t.Context(), b.local, "acme/none", "fleet/a", b.origin, &none)
	argv, _ := os.ReadFile(logFile)
	config, _ := os.ReadFile(filepath.Join(b.local, "config"))
	if !strings.Contains(string(argv), "push --porcelain") || len(config) == 0 {
		t.Fatalf("nothing to look at: %q %q", argv, config)
	}
	encoded := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + secret))
	for _, s := range []string{string(argv), string(config), fmt.Sprint(pushErr)} {
		if strings.Contains(s, secret) || strings.Contains(s, encoded) {
			t.Errorf("credential leaked: %s", s)
		}
	}
}

func TestLargePush(t *testing.T) { // above http.postBuffer git sends the pack chunked, after a probe
	b, none := newBench(t), ""
	noise := make([]byte, 3<<20)
	rand.Read(noise)
	head := b.commit(b.origin, string(noise))
	want(t, "push", b.forge.Push(t.Context(), b.local, repo, "big", head, &none), "ok")
	if st := b.state(); b.ref("big") != head || st.Requests["git_write"] != 1 {
		t.Errorf("requests %v", st.Requests)
	}
}

func TestApprovalIsForOneCommitAndOneAccount(t *testing.T) {
	b := newBench(t)
	ctx := t.Context()
	head, next := b.commit(b.origin, "one"), b.commit(b.origin, "two")
	if err := b.forge.Push(ctx, b.local, repo, "topic", head, nil); err != nil {
		t.Fatal(err)
	}
	n, err := b.forge.OpenPR(ctx, repo, "topic", "t", "b")
	if err != nil {
		t.Fatal(err)
	}
	reviewer := forge.OnGitHub(b.url, b.url, repo, forge.StaticToken(secret+"-reviewer"))
	approved := func(sha, login string) bool {
		t.Helper()
		ok, err := reviewer.Approved(ctx, repo, n, sha, login)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if approved(head, "reviewer[bot]") {
		t.Error("approved before anyone did")
	}
	if err := b.forge.Approve(ctx, repo, n, head, "b"); kind(err) != "refused" {
		t.Errorf("the author approved its own pull request: %v", err)
	}
	if err := reviewer.Approve(ctx, repo, n, head, "b"); err != nil {
		t.Fatal(err)
	}
	if !approved(head, "reviewer[bot]") || approved(next, "reviewer[bot]") || approved(head, "other[bot]") {
		t.Error("an approval must count for its commit and account, and for nothing else")
	}
	if open, err := b.forge.IsOpen(ctx, repo, n); !open || err != nil {
		t.Error(open, err)
	}
	if err := b.forge.ClosePR(ctx, repo, n); err != nil {
		t.Fatal(err)
	}
	if open, err := b.forge.IsOpen(ctx, repo, n); open || err != nil {
		t.Error(open, err)
	}
}

func TestTokenFor(t *testing.T) {
	for _, k := range []string{"FORGE_TOKEN", "FORGE_APP_ID", "FORGE_INSTALLATION_ID", "FORGE_APP_KEY_FILE"} {
		t.Setenv(k, "")
	}
	for _, kind := range []string{forge.GitHub, forge.GitLab} {
		s := forge.Site{Kind: kind, API: "http://x", Repo: "o/r"}
		if _, err := forge.TokenFor("", s); err == nil {
			t.Errorf("%s: no credential was accepted", kind)
		}
		t.Setenv("FORGE_TOKEN", "abc\n")
		src, err := forge.TokenFor("", s)
		if err != nil {
			t.Fatal(err)
		}
		if tok, err := src.Token(t.Context()); tok != "abc" || err != nil {
			t.Error(kind, tok, err)
		}
		t.Setenv("FORGE_TOKEN", "")
	}
	// An App is something that only GitHub has.
	t.Setenv("FORGE_APP_ID", "1")
	t.Setenv("FORGE_INSTALLATION_ID", "2")
	t.Setenv("FORGE_APP_KEY_FILE", "/nowhere")
	if _, err := forge.TokenFor("", forge.Site{Kind: forge.GitLab, Repo: "o/r"}); err == nil || !strings.Contains(err.Error(), "FORGE_TOKEN") {
		t.Error(err)
	}
}

func TestAppToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "app.pem")
	data := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	calls, life := 0, time.Hour
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		part := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
		if r.Method != "POST" || r.URL.Path != "/app/installations/42/access_tokens" || len(part) != 3 {
			t.Errorf("request %s %s", r.Method, r.URL)
			return
		}
		if body, _ := io.ReadAll(r.Body); string(body) != `{"repositories":["r"]}` {
			t.Errorf("the token is asked for %s, not for the one repository", body)
		}
		sig, _ := base64.RawURLEncoding.DecodeString(part[2])
		sum := sha256.Sum256([]byte(part[0] + "." + part[1]))
		if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig); err != nil {
			t.Error(err)
		}
		var claims struct {
			Iat, Exp int64
			Iss      string
		}
		raw, _ := base64.RawURLEncoding.DecodeString(part[1])
		_ = json.Unmarshal(raw, &claims)
		if now := time.Now().Unix(); claims.Iss != "7" || claims.Iat > now || claims.Exp <= now || claims.Exp-claims.Iat > 600 {
			t.Errorf("claims %+v", claims)
		}
		w.WriteHeader(201)
		_, _ = fmt.Fprintf(w, `{"token":"t%d","expires_at":%q}`, calls, time.Now().Add(life).UTC().Format(time.RFC3339))
	}))
	defer srv.Close()
	t.Setenv("FORGE_TOKEN", "")
	t.Setenv("FORGE_APP_ID", "7")
	t.Setenv("FORGE_INSTALLATION_ID", "42")
	t.Setenv("FORGE_APP_KEY_FILE", file)
	get := func(src forge.TokenSource) string {
		tok, err := src.Token(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	src, err := forge.TokenFor("", forge.Site{API: srv.URL, Repo: "o/r"})
	if err != nil {
		t.Fatal(err)
	}
	if first, again := get(src), get(src); first != "t1" || again != "t1" {
		t.Error("token was not cached")
	}
	for _, repo := range []string{"", "r", "o/", "/r", "o/r/x"} {
		if _, err := forge.TokenFor("", forge.Site{API: srv.URL, Repo: repo}); err == nil {
			t.Errorf("a token for %q was accepted; it would reach every repository of the App", repo)
		}
	}
	life = 4 * time.Minute // inside the five minutes: never good for a second use
	src, _ = forge.TokenFor("", forge.Site{API: srv.URL, Repo: "o/r"})
	if get(src) != "t2" || get(src) != "t3" {
		t.Error("expiring token was reused")
	}
}

func TestClaimRefs(t *testing.T) {
	b, ctx := newBench(t), t.Context()
	const ref = "refs/dispatch/app--s--01"
	get := func(want string) {
		t.Helper()
		if got, err := b.forge.FetchRef(ctx, b.local, repo, ref); got != want || err != nil {
			t.Fatalf("%q %v, want %q", got, err, want)
		}
	}
	tag := func(text string) string {
		id, err := gitx.Repo(b.local).MakeTag(ctx, "dispatch/app--s--01", "assay dispatch-claim <dispatch-claim@assay.invalid>", text, time.Unix(1700000000, 0))
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	get("")
	one, two := tag("one"), tag("two")
	b.faults(fakes.Faults{AfterCut: 1, Count: 1})
	want(t, "claim, answer lost", b.forge.SwapRef(ctx, b.local, repo, ref, one, ""), "unknown")
	get(one)
	want(t, "claim a held one", b.forge.SwapRef(ctx, b.local, repo, ref, two, ""), "moved")
	want(t, "renew from the wrong one", b.forge.SwapRef(ctx, b.local, repo, ref, two, b.origin), "moved")
	want(t, "renew", b.forge.SwapRef(ctx, b.local, repo, ref, two, one), "ok")
	want(t, "release from the wrong one", b.forge.SwapRef(ctx, b.local, repo, ref, "", one), "moved")
	// Someone else's claim, whose object this repository has never seen.
	b.git("update-ref", "-d", "refs/fleet/seen/dispatch/app--s--01")
	b.git("prune", "--expire=now")
	get(two)
	if text, at, err := gitx.Repo(b.local).Tag(ctx, two); text != "two" || at != 1700000000 || err != nil {
		t.Error(text, at, err)
	}
	want(t, "release", b.forge.SwapRef(ctx, b.local, repo, ref, "", two), "ok")
	get("")
	for _, bad := range []string{"refs/heads/main", "refs/dispatch/a b", "refs/dispatch/../x", "main", "refs/dispatch/-x"} {
		want(t, bad, b.forge.SwapRef(ctx, b.local, repo, bad, two, ""), "refused")
	}
	var kinds []string
	for _, w := range b.state().Writes {
		kinds = append(kinds, w.Kind+" "+w.Target)
	}
	if got := strings.Join(kinds, ","); got != "push "+ref+",push "+ref+",delete "+ref {
		t.Error("the fake recorded:", got)
	}
	b.faults(fakes.Faults{Before502: 1, Count: 1})
	_, err := b.forge.FetchRef(ctx, b.local, repo, ref)
	want(t, "an absent ref while the forge is down", err, "unknown")
}

// The names of all branches, without tags and claims. While the forge is down there is an error, never an empty list.
func TestBranches(t *testing.T) {
	b, ctx, none := newBench(t), t.Context(), ""
	for _, name := range []string{"feat/alpha-01-x", "docs/y"} {
		if err := b.forge.Push(ctx, b.local, repo, name, b.commit(b.origin, name), &none); err != nil {
			t.Fatal(err)
		}
	}
	tag, err := gitx.Repo(b.local).MakeTag(ctx, "dispatch/a", "a <a@a.invalid>", "x", time.Unix(1700000000, 0))
	if err != nil {
		t.Fatal(err)
	}
	want(t, "claim", b.forge.SwapRef(ctx, b.local, repo, "refs/dispatch/a", tag, ""), "ok")
	if got, err := b.forge.Branches(ctx, repo); err != nil || strings.Join(got, " ") != "docs/y feat/alpha-01-x main" {
		t.Errorf("%q %v", got, err)
	}
	b.faults(fakes.Faults{Before502: 1, Count: 1})
	got, err := b.forge.Branches(ctx, repo)
	want(t, "while the forge is down", err, "unknown")
	if got != nil {
		t.Errorf("a list without an answer: %q", got)
	}
}

func TestOpenPRs(t *testing.T) {
	b, ctx, none := newBench(t), t.Context(), ""
	const n = 101 // more than a page
	for i := range n {
		name := fmt.Sprintf("old/%d", i)
		if err := b.forge.Push(ctx, b.local, repo, name, b.commit(b.origin, name), &none); err != nil {
			t.Fatal(err)
		}
		if _, err := b.forge.OpenPR(ctx, repo, name, name, fmt.Sprintf("Brief: s/%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.forge.ClosePR(ctx, repo, 1); err != nil {
		t.Fatal(err)
	}
	prs, err := b.forge.OpenPRs(ctx, repo)
	if len(prs) != n-1 || err != nil || prs[0].Body != "Brief: s/100" {
		t.Error(len(prs), err)
	}
}

// Anyone can open a pull request from a fork and name a brief in it. It must not hold that brief back.
func TestOpenPRsLeavesForksOut(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `[{"number":1,"body":"Brief: s/1","head":{"repo":{"full_name":"stranger/r"}}},
			{"number":2,"body":"Brief: s/2","head":{"repo":{"full_name":%q}}},{"number":3,"body":"Brief: s/3","head":{"repo":null}}]`, repo)
	}))
	defer srv.Close()
	prs, err := forge.OnGitHub(srv.URL, srv.URL, repo, forge.StaticToken(secret)).OpenPRs(t.Context(), repo)
	if err != nil || len(prs) != 1 || prs[0].Number != 2 {
		t.Error(prs, err)
	}
}
