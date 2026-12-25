package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitquiet/goquiet"
)

// asRole asks for the queue the way a desk session does, with a git that must not reach the network.
func (r repo) asRole(deskgit string, env ...string) (out string, raw bool) {
	r.Helper()
	if runtime.GOOS == "windows" {
		r.Skip("the stand-ins are shell scripts")
	}
	bin := r.TempDir()
	git, err := exec.LookPath("git")
	if err != nil {
		r.Fatal(err)
	}
	marker := filepath.Join(bin, "raw")
	for name, body := range map[string]string{
		"git":     "case \"$*\" in *ls-remote*|*fetch*) touch '" + marker + "'; exit 0;; esac\nexec '" + git + "' \"$@\"",
		"deskgit": deskgit,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
			r.Fatal(err)
		}
	}
	old := os.Getenv("PATH")
	path := bin + string(os.PathListSeparator) + old
	if err := os.Setenv("PATH", path); err != nil {
		r.Fatal(err)
	}
	defer func() {
		if err := os.Setenv("PATH", old); err != nil {
			r.Fatal(err)
		}
	}()
	var o, e bytes.Buffer
	c := &Call{Version: "v9", Ctx: context.Background(), In: strings.NewReader(""), Out: &o, Err: &e, Now: *r.now,
		Env: append([]string{"PATH=" + path, "HOME=" + os.Getenv("HOME")}, env...)}
	if code := c.Do([]string{"--next-up", "--role-claims", "--root", r.dir}); code != Yes {
		r.Fatalf("exit %d: %s", code, e.String())
	}
	_, err = os.Stat(marker)
	return o.String(), err == nil
}

// TestRoleClaims: a role that cannot read the claims does not know them. Raw git would answer, with
// whatever credential lies around, and half an answer would read as "nobody works on this".
func TestRoleClaims(t *testing.T) {
	r := newRepo(t)
	const good = `{"schema":1,"repo":"acme/app","complete":true,"heads":["refs/heads/feat/alpha-01"]}`
	if out, raw := r.asRole("echo '" + good + "'"); raw || !strings.Contains(out, `"claimsKnown":true`) || strings.Contains(out, `"alpha/01"`) {
		t.Errorf("a claimed brief is offered: raw git %v\n%s", raw, out)
	}
	for _, bad := range []string{
		"echo unreadable-role-custody >&2; exit 5",
		"echo '" + strings.Replace(good, `"complete":true`, `"complete":false`, 1) + "'",
		"echo '" + strings.Replace(good, `"complete":true,`, "", 1) + "'",
		"echo '" + strings.Replace(good, "acme/app", "acme/other", 1) + "'",
		"echo '" + strings.Replace(good, `"schema":1`, `"schema":99`, 1) + "'",
		`echo '{"schema":1,"repo":"acme/app","complete":true,"heads":null}'`,
		`echo '{"schema":1,"repo":"acme/app","complete":true,"heads":["refs/heads/x","refs/heads/x"]}'`,
		`echo '{"schema":1,"repo":"acme/app","complete":true,"heads":["refs/tags/v1"]}'`,
		"echo '{'",
	} {
		if out, raw := r.asRole(bad); raw || !strings.Contains(out, `"claimsKnown":false`) {
			t.Errorf("%s: raw git %v\n%s", bad, raw, out)
		}
	}
}

// TestClaimBridge asks the real deskgit, built from its own module, over a local repository.
func TestClaimBridge(t *testing.T) {
	r := newRepo(t)
	if runtime.GOOS == "windows" {
		t.Skip("the stand-ins are shell scripts")
	}
	helper := filepath.Join(t.TempDir(), "deskgit.test")
	build := exec.Command("go", "test", "-c", "-o", helper, "./cmd/deskgit")
	build.Dir = "../../tools/desk"
	build.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "HOME="+homeAtStart)
	if out, err := goquiet.Cmd(build).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	r.git("branch", "feat/alpha-01")
	r.git("config", "remote.origin.url", "https://github.com/example-org/tracker.git")
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, "example-org"), 0o700); err != nil {
		t.Fatal(err)
	}
	r.git("clone", "-q", "--bare", r.dir, filepath.Join(project, "example-org/tracker.git"))
	home := os.Getenv("HOME")
	token := filepath.Join(home, "role.token")
	for p, body := range map[string]string{
		token: "bridge-role-fixture",
		filepath.Join(home, ".config/assay/roster.env"): "ASSAY_REPOS=example-org/tracker\nASSAY_REPO_FORGES=example-org/tracker=github\nASSAY_TRUSTED_BOT_SLUGS=worker=github:example-worker\n",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	call := "exec '" + helper + "' -test.run '^TestHeadsBridge$' -- \"$@\""
	env := func(loop, custody string) []string {
		return []string{"DESK_LOOP=" + loop, "ASSAY_HEADS_TEST=1", "ASSAY_HEADS_ROOT=" + r.dir, "ASSAY_HEADS_PROJECT=" + project, "ASSAY_HEADS_CUSTODY=" + custody}
	}
	if out, raw := r.asRole(call, env("worker-desk", token)...); raw || !strings.Contains(out, `"claimsKnown":true`) {
		t.Errorf("raw git %v\n%s", raw, out)
	}
	for _, e := range [][]string{env("", token), env("unsupported", token), env("worker-desk", filepath.Join(home, "none"))} {
		if out, raw := r.asRole(call, e...); raw || !strings.Contains(out, `"claimsKnown":false`) {
			t.Errorf("%v: raw git %v\n%s", e[0], raw, out)
		}
	}
}

var homeAtStart = os.Getenv("HOME")
