package forge_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/fleet/internal/forge"
	"github.com/medici-finance/assay/fleet/internal/testprog"
)

const (
	commitA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	commitB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// Every git command that talks to the forge as a whole: its arguments, all that git is told through the environment, and what is made of
// its answer. The credential is in the environment alone, and for the commands that need it.
func TestEveryGitCommand(t *testing.T) {
	bin := t.TempDir()
	saw := filepath.Join(bin, "saw")
	// Each command takes the next answer: its exit code, what it prints, and what it says.
	script := `#!/bin/sh
{ printf '%s|' "$@"; echo; env | grep -E '^(GIT_|LC_|LANG)' | LC_ALL=C sort; echo; } >> ` + saw + `
n=$(ls ` + bin + ` | grep -c '^done'); : > ` + bin + `/done$n
eval "code=\$CODE_$n"; eval "printf '%s\n' \"\$OUT_$n\""; eval "printf '%s\n' \"\$ERR_$n\"" >&2
exit ${code:-99}
`
	if err := testprog.Write(filepath.Join(bin, "git"), []byte(script)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for k, v := range map[string]string{"GIT_DIR": "/elsewhere", "LC_ALL": "de_DE.UTF-8", "LANG": "de_DE.UTF-8", "LANGUAGE": "de"} {
		t.Setenv(k, v)
	}
	settings := func(token bool) string {
		all := []string{"credential.helper", "", "core.hooksPath", "/dev/null", "gc.autoDetach", "false", "http.followRedirects", "false", "http.lowSpeedLimit", "1", "http.lowSpeedTime", "120"}
		if token {
			all = append(all, "http.https://git.example/g/.extraHeader", "Authorization: Basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+secret)))
		}
		out := []string{fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(all)/2), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C"}
		for i := 0; i < len(all); i += 2 {
			out = append(out, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i/2, all[i]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i/2, all[i+1]))
		}
		slices.Sort(out)
		return strings.Join(out, "\n")
	}
	const from = "https://git.example/g/acme/app.git"
	f := forge.OnGitHub("http://api.invalid", "https://git.example/g/", repo, forge.StaticToken(secret))
	old, none := commitB, ""
	push := func(branch string, old *string) func(context.Context) (any, error) {
		return func(ctx context.Context) (any, error) { return nil, f.Push(ctx, "/d", repo, branch, commitA, old) }
	}
	swap := func(id, old string) func(context.Context) (any, error) {
		return func(ctx context.Context) (any, error) {
			return nil, f.SwapRef(ctx, "/d", repo, "refs/dispatch/a", id, old)
		}
	}
	branches := func(ctx context.Context) (any, error) { return f.Branches(ctx, repo) }
	fetch := func(ctx context.Context) (any, error) { return f.Fetch(ctx, "/d", repo) }
	fetchRef := func(ctx context.Context) (any, error) { return f.FetchRef(ctx, "/d", repo, "refs/dispatch/a") }
	const (
		runBranches = "-C||ls-remote|--heads|" + from + "|"
		runFetch    = "-C|/d|fetch|--quiet|--no-tags|" + from + "|+refs/heads/main:refs/heads/main|"
		runRead     = "-C|/d|rev-parse|--verify|refs/heads/main^{commit}|"
		runRef      = "-C|/d|fetch|--quiet|--no-tags|--no-write-fetch-head|" + from + "|+refs/dispatch/a:refs/fleet/seen/dispatch/a|"
		runReadRef  = "-C|/d|rev-parse|--verify|refs/fleet/seen/dispatch/a|"
		runAncestor = "-C|/d|merge-base|--is-ancestor|" + commitB + "|" + commitA + "|"
		pushMain    = "-C|/d|push|--porcelain|--no-verify|--force-with-lease=refs/heads/main:" + commitB + "|" + from + "|" + commitA + ":refs/heads/main|"
		no          = "!\t" + commitA + ":refs/heads/a\t[remote rejected] (protected branch)"
	)
	encoded := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + secret))
	for _, c := range []struct {
		call    func(context.Context) (any, error)
		answers []string // code|stdout|stderr
		runs    []string
		gives   string
		fails   string
		kind    string
	}{
		{call: branches, answers: []string{"0|" + commitA + "\trefs/heads/x/a\n" + commitB + "\trefs/heads/main|"}, runs: []string{runBranches}, gives: "[]string{\"x/a\", \"main\"}"},
		{call: branches, answers: []string{"0||"}, runs: []string{runBranches}, gives: "[]string{}"},
		{call: branches, answers: []string{"128|o|remote: Repository not found."}, runs: []string{runBranches}, gives: "[]string(nil)", fails: "refused by forge: list branches: o\nremote: Repository not found.", kind: "refused"},
		{call: fetch, answers: []string{"0||", "0|" + commitA + "|"}, runs: []string{runFetch, runRead}, gives: `"` + commitA + `"`},
		{call: fetch, answers: []string{"128|o|fatal: " + secret + " and " + encoded}, runs: []string{runFetch}, gives: `""`, fails: "fetch main: exit status 128: o\nfatal: [redacted] and [redacted]", kind: "unknown"},
		{call: fetch, answers: []string{"0||", "128|" + commitA + "|fatal: Needed a single revision"}, runs: []string{runFetch, runRead}, gives: `""`, fails: "read main: exit status 128: fatal: Needed a single revision", kind: "unknown"},
		{call: fetchRef, answers: []string{"0||", "0|" + commitA + "|"}, runs: []string{runRef, runReadRef}, gives: `"` + commitA + `"`},
		{call: fetchRef, answers: []string{"128||fatal: couldn't find remote ref refs/dispatch/a"}, runs: []string{runRef}, gives: `""`},
		{call: fetchRef, answers: []string{"128||fatal: couldn't find remote ref refs/heads/x"}, runs: []string{runRef}, gives: `""`, fails: "fetch refs/dispatch/a: exit status 128: fatal: couldn't find remote ref refs/heads/x", kind: "unknown"},
		{call: fetchRef, answers: []string{"0||", "128||fatal: Needed a single revision"}, runs: []string{runRef, runReadRef}, gives: `""`, fails: "read refs/dispatch/a: exit status 128: fatal: Needed a single revision", kind: "unknown"},
		{call: push("x/a", nil), answers: []string{"0||"}, runs: []string{"-C|/d|push|--porcelain|--no-verify|" + from + "|+" + commitA + ":refs/heads/x/a|"}, gives: "<nil>"},
		{call: push("x/a", &none), answers: []string{"0||"}, runs: []string{"-C|/d|push|--porcelain|--no-verify|--force-with-lease=refs/heads/x/a:|" + from + "|" + commitA + ":refs/heads/x/a|"}, gives: "<nil>"},
		{call: push("main", &old), answers: []string{"0||", "0||"}, runs: []string{runAncestor, pushMain}, gives: "<nil>"},
		{call: push("main", &old), answers: []string{"0||", "1|" + no + "|error: failed to push"}, runs: []string{runAncestor, pushMain}, gives: "<nil>", fails: "refused by forge: push main: " + no + "\nerror: failed to push", kind: "refused"},
		{call: push("main", &old), answers: []string{"0||", "1|!\t" + commitA + ":refs/heads/main\t[rejected] (stale info)|"}, runs: []string{runAncestor, pushMain}, gives: "<nil>", fails: "ref moved: push main", kind: "moved"},
		{call: push("main", &old), answers: []string{"1||"}, runs: []string{runAncestor}, gives: "<nil>", fails: "refused by forge: " + commitA + " is not a fast-forward of " + commitB, kind: "refused"},
		{call: push("main", &old), answers: []string{"128||fatal: bad object"}, runs: []string{runAncestor}, gives: "<nil>", fails: "check fast-forward: exit status 128: fatal: bad object", kind: "unknown"},
		{call: push("main", nil), gives: "<nil>", fails: "main is only moved by compare-and-swap", kind: "unknown"},
		{call: swap(commitA, commitB), answers: []string{"0||"}, runs: []string{"-C|/d|push|--porcelain|--no-verify|--force-with-lease=refs/dispatch/a:" + commitB + "|" + from + "|" + commitA + ":refs/dispatch/a|"}, gives: "<nil>"},
		{call: swap("", commitB), answers: []string{"0||"}, runs: []string{"-C|/d|push|--porcelain|--no-verify|--force-with-lease=refs/dispatch/a:" + commitB + "|" + from + "|:refs/dispatch/a|"}, gives: "<nil>"},
		{call: swap(commitA, ""), answers: []string{"128||error: RPC failed; HTTP 403"}, runs: []string{"-C|/d|push|--porcelain|--no-verify|--force-with-lease=refs/dispatch/a:|" + from + "|" + commitA + ":refs/dispatch/a|"}, gives: "<nil>", fails: "rate limited for 1m0s", kind: "limited"},
		{call: swap(commitA, ""), answers: []string{"1|o|fatal: the remote end hung up"}, runs: []string{"-C|/d|push|--porcelain|--no-verify|--force-with-lease=refs/dispatch/a:|" + from + "|" + commitA + ":refs/dispatch/a|"}, gives: "<nil>", fails: "push refs/dispatch/a: exit status 1: o\nfatal: the remote end hung up", kind: "unknown"},
	} {
		_ = os.Remove(saw)
		for i := range 2 {
			_ = os.Remove(fmt.Sprintf("%s/done%d", bin, i))
			a := []string{"99", "", ""}
			if i < len(c.answers) {
				a = strings.SplitN(c.answers[i], "|", 3)
			}
			for j, k := range []string{"CODE", "OUT", "ERR"} {
				t.Setenv(fmt.Sprintf("%s_%d", k, i), a[j])
			}
		}
		got, err := c.call(t.Context())
		want := ""
		for _, r := range c.runs {
			want += r + "\n" + settings(strings.Contains(r, from)) + "\n\n"
		}
		if ran, _ := os.ReadFile(saw); string(ran) != want {
			t.Errorf("ran\n%s\nwant\n%s", ran, want)
		}
		if c.kind == "" {
			c.kind = "ok"
		}
		if fmt.Sprintf("%#v", got) != c.gives || err == nil != (c.fails == "") || err != nil && err.Error() != c.fails || kind(err) != c.kind {
			t.Errorf("%q: %#v, %v (%s), want %s, %s (%s)", c.runs, got, err, kind(err), c.gives, c.fails, c.kind)
		}
	}
}

// tokenOf is a source that shows what it was asked with.
type tokenOf func(context.Context) (string, error)

func (f tokenOf) Token(ctx context.Context) (string, error) { return f(ctx) }

// A call that nobody waits for any more, as all are when a stop comes, is given up: while the forge is asked, and while the credential is.
func TestCallsEndWithTheirCaller(t *testing.T) {
	hang := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-hang }))
	defer srv.Close()
	defer close(hang)
	for what, src := range map[string]forge.TokenSource{"the forge": forge.StaticToken(secret), "the credential": tokenOf(func(ctx context.Context) (string, error) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(20 * time.Second):
			return "", errors.New("asked on")
		}
	})} {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		at := time.Now()
		if err := forge.OnGitHub(srv.URL, srv.URL, repo, src).ClosePR(ctx, repo, 1); err == nil || !strings.Contains(err.Error(), "deadline") || time.Since(at) > 10*time.Second {
			t.Errorf("%s: %v after %s", what, err, time.Since(at))
		}
		cancel()
	}
}
