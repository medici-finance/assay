package forgechange_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/cgi"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/medici-finance/assay/tools/desk/forgechange"
	"github.com/medici-finance/assay/tools/desk/forgechange/forgetest"
)

// This file shows how a service uses the library: serviceForge is the interface that the Kubernetes fleet service has for its
// forge, and adapter meets it on both forges. git stays the service's own business, with what differs between the forges from
// Landing.Git. It is an example with tests, not a part of the library.
type serviceForge interface {
	Ref(ctx context.Context, repo, branch string) (string, error)
	FindPR(ctx context.Context, repo, branch string) (int, error)
	OpenPR(ctx context.Context, repo, branch, title, body string) (int, error)
	ClosePR(ctx context.Context, repo string, n int) error
	IsOpen(ctx context.Context, repo string, n int) (bool, error)
	Approved(ctx context.Context, repo string, n int, sha, login string) (bool, error)
	Approve(ctx context.Context, repo string, n int, sha, body string) error
	Push(ctx context.Context, dir, repo, branch, sha string, old *string) error
	OpenPRs(ctx context.Context, repo string) ([]servicePR, error)
	Branches(ctx context.Context, repo string) ([]string, error)
	FetchRef(ctx context.Context, dir, repo, ref string) (string, error)
	SwapRef(ctx context.Context, dir, repo, ref, id, old string) error
	Fetch(ctx context.Context, dir, repo string) (string, error)
}

type servicePR struct {
	Number int    `json:"number"`
	Body   string `json:"body"`
}

var _ serviceForge = (*adapter)(nil)

type adapter struct {
	cfg forgechange.LandingConfig // all but the repository
	of  sync.Map                  // one client per repository
}

func (a *adapter) at(repo string) (*forgechange.Landing, error) {
	if c, ok := a.of.Load(repo); ok {
		return c.(*forgechange.Landing), nil
	}
	cfg := a.cfg
	cfg.Repository = repo
	c, err := forgechange.NewLanding(cfg)
	if err != nil {
		return nil, err
	}
	a.of.Store(repo, c)
	return c, nil
}

// with makes one call on the client of a repository.
func with[T any](a *adapter, repo string, call func(*forgechange.Landing) (T, error)) (T, error) {
	c, err := a.at(repo)
	if err != nil {
		var none T
		return none, err
	}
	return call(c)
}

func (a *adapter) Ref(ctx context.Context, repo, branch string) (string, error) {
	return with(a, repo, func(c *forgechange.Landing) (string, error) { return c.Ref(ctx, branch) })
}

func (a *adapter) FindPR(ctx context.Context, repo, branch string) (int, error) {
	return with(a, repo, func(c *forgechange.Landing) (int, error) { return c.FindPR(ctx, branch) })
}

func (a *adapter) OpenPR(ctx context.Context, repo, branch, title, body string) (int, error) {
	return with(a, repo, func(c *forgechange.Landing) (int, error) { return c.OpenPR(ctx, branch, title, body) })
}

func (a *adapter) ClosePR(ctx context.Context, repo string, n int) error {
	_, err := with(a, repo, func(c *forgechange.Landing) (int, error) { return 0, c.ClosePR(ctx, n) })
	return err
}

func (a *adapter) IsOpen(ctx context.Context, repo string, n int) (bool, error) {
	return with(a, repo, func(c *forgechange.Landing) (bool, error) { return c.IsOpen(ctx, n) })
}

func (a *adapter) Approved(ctx context.Context, repo string, n int, sha, login string) (bool, error) {
	return with(a, repo, func(c *forgechange.Landing) (bool, error) { return c.Approved(ctx, n, sha, login) })
}

func (a *adapter) Approve(ctx context.Context, repo string, n int, sha, body string) error {
	_, err := with(a, repo, func(c *forgechange.Landing) (int, error) { return 0, c.Approve(ctx, n, sha, body) })
	return err
}

func (a *adapter) OpenPRs(ctx context.Context, repo string) ([]servicePR, error) {
	open, err := with(a, repo, func(c *forgechange.Landing) ([]forgechange.OpenPR, error) { return c.OpenPRs(ctx) })
	all := []servicePR{}
	for _, p := range open {
		all = append(all, servicePR(p))
	}
	return all, err
}

// git runs one command, with the access of a repository unless repo is "". URL stands for its address.
func (a *adapter) git(ctx context.Context, what, dir, repo string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") && !strings.HasPrefix(kv, "LC_") && !strings.HasPrefix(kv, "LANG") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	config := [][2]string{{"credential.helper", ""}, {"core.hooksPath", "/dev/null"}}
	var access forgechange.GitAccess
	if repo != "" {
		var err error
		if access, err = with(a, repo, func(c *forgechange.Landing) (forgechange.GitAccess, error) { return c.Git(ctx) }); err != nil {
			return "", err
		}
		config = append(config, access.Config...)
		cmd.Args[slices.Index(cmd.Args, "URL")] = access.URL
	}
	cmd.Env = append(cmd.Env, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_COUNT="+strconv.Itoa(len(config)))
	for i, kv := range config {
		cmd.Env = append(cmd.Env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, kv[1]))
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if err != nil && repo != "" {
		err = access.Outcome(what, stdout.String(), stderr.String(), err)
	}
	return stdout.String(), err
}

func (a *adapter) Push(ctx context.Context, dir, repo, branch, sha string, old *string) error {
	ref := "refs/heads/" + branch
	if old == nil {
		if branch == "main" {
			return errors.New("main is only moved by compare-and-swap")
		}
		_, err := a.git(ctx, "push "+branch, dir, repo, "push", "--porcelain", "URL", "+"+sha+":"+ref)
		return err
	}
	if *old != "" {
		if _, err := a.git(ctx, "", dir, "", "merge-base", "--is-ancestor", *old, sha); err != nil {
			return fmt.Errorf("%w: %s is not a fast-forward of %s: %w", forgechange.ErrRefused, sha, *old, err)
		}
	}
	_, err := a.git(ctx, "push "+branch, dir, repo, "push", "--porcelain", "--force-with-lease="+ref+":"+*old, "URL", sha+":"+ref)
	return err
}

func (a *adapter) Branches(ctx context.Context, repo string) ([]string, error) {
	out, err := a.git(ctx, "list branches", ".", repo, "ls-remote", "--heads", "URL")
	names := []string{}
	for l := range strings.Lines(out) {
		if _, name, ok := strings.Cut(strings.TrimSpace(l), "refs/heads/"); ok {
			names = append(names, name)
		}
	}
	return names, err
}

func (a *adapter) FetchRef(ctx context.Context, dir, repo, ref string) (string, error) {
	local := "refs/seen/" + ref
	if _, err := a.git(ctx, "fetch "+ref, dir, repo, "fetch", "--quiet", "--no-tags", "URL", "+"+ref+":"+local); err != nil {
		if strings.Contains(err.Error(), "couldn't find remote ref "+ref) {
			return "", nil
		}
		return "", err
	}
	out, err := a.git(ctx, "", dir, "", "rev-parse", "--verify", local)
	return strings.TrimSpace(out), err
}

func (a *adapter) SwapRef(ctx context.Context, dir, repo, ref, id, old string) error {
	_, err := a.git(ctx, "push "+ref, dir, repo, "push", "--porcelain", "--force-with-lease="+ref+":"+old, "URL", id+":"+ref)
	return err
}

func (a *adapter) Fetch(ctx context.Context, dir, repo string) (string, error) {
	return a.FetchRef(ctx, dir, repo, "refs/heads/main")
}

// oneRepo turns the adapter back into what the cases ask for.
type oneRepo struct {
	serviceForge
	repo string
}

func (o oneRepo) Ref(ctx context.Context, branch string) (string, error) {
	return o.serviceForge.Ref(ctx, o.repo, branch)
}
func (o oneRepo) FindPR(ctx context.Context, branch string) (int, error) {
	return o.serviceForge.FindPR(ctx, o.repo, branch)
}
func (o oneRepo) OpenPR(ctx context.Context, branch, title, body string) (int, error) {
	return o.serviceForge.OpenPR(ctx, o.repo, branch, title, body)
}
func (o oneRepo) ClosePR(ctx context.Context, n int) error {
	return o.serviceForge.ClosePR(ctx, o.repo, n)
}
func (o oneRepo) IsOpen(ctx context.Context, n int) (bool, error) {
	return o.serviceForge.IsOpen(ctx, o.repo, n)
}
func (o oneRepo) Approved(ctx context.Context, n int, sha, login string) (bool, error) {
	return o.serviceForge.Approved(ctx, o.repo, n, sha, login)
}
func (o oneRepo) Approve(ctx context.Context, n int, sha, body string) error {
	return o.serviceForge.Approve(ctx, o.repo, n, sha, body)
}
func (o oneRepo) OpenPRs(ctx context.Context) (all []forgechange.OpenPR, err error) {
	open, err := o.serviceForge.OpenPRs(ctx, o.repo)
	for _, p := range open {
		all = append(all, forgechange.OpenPR(p))
	}
	return all, err
}

func TestServiceAdapter(t *testing.T) {
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			forgetest.Run(t, kind, func(_ *testing.T, cfg forgechange.LandingConfig) forgetest.Client {
				return oneRepo{&adapter{cfg: cfg}, cfg.Repository}
			}, forgetest.Outcomes{})
		})
	}
}

// TestServiceAdapterGit pushes with the real git to git's own HTTP server. Certificate and credential only come from Landing.Git.
func TestServiceAdapterGit(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	t.Setenv("no_proxy", "127.0.0.1")
	run := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=a", "-c", "user.email=a@example.com"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	server := filepath.Join(run(".", "--exec-path"), "git-http-backend")
	if _, err := os.Stat(server); err != nil {
		t.Skip("git has no HTTP server here")
	}
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			ctx := t.Context()
			f := forgetest.New(t, kind)
			cfg := f.Config("worker")
			cfg.HTTPClient, cfg.CAFile = nil, f.CAFile(t)
			repo, root, dir := cfg.Repository, t.TempDir(), t.TempDir()
			bare := filepath.Join(root, repo+".git")
			run(root, "init", "-q", "--bare", bare)
			run(bare, "config", "http.receivepack", "true")
			var user string
			f.Around(func(w http.ResponseWriter, r *http.Request, forge http.Handler) {
				if !strings.Contains(r.URL.Path, ".git/") {
					forge.ServeHTTP(w, r)
					return
				}
				name, key, _ := r.BasicAuth()
				if key != forgetest.Token("worker") {
					http.Error(w, "HTTP Basic: Access denied", http.StatusUnauthorized)
					return
				}
				user = name
				(&cgi.Handler{Path: server, Root: strings.TrimSuffix(strings.TrimPrefix(cfg.URL, "https://"+r.Host), "/"),
					Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"}}).ServeHTTP(w, r)
			})
			run(dir, "init", "-q", "-b", "main")
			commit := func(name string) string {
				run(dir, "commit", "-q", "--allow-empty", "-m", name)
				return run(dir, "rev-parse", "HEAD")
			}
			first, second := commit("first"), commit("second")
			a, none := &adapter{cfg: cfg}, ""
			check := func(err, want error) {
				t.Helper()
				if !errors.Is(err, want) {
					t.Fatalf("got %v, want %v", err, want)
				}
			}

			check(a.Push(ctx, dir, repo, "main", first, &none), nil)
			check(a.Push(ctx, dir, repo, "main", second, &none), forgechange.ErrMoved)
			check(a.Push(ctx, dir, repo, "main", second, &first), nil)
			check(a.Push(ctx, dir, repo, "main", second, &first), nil) // a repeat after a lost answer
			check(a.Push(ctx, dir, repo, "fleet/a", first, nil), nil)
			if got, err := a.Fetch(ctx, dir, repo); err != nil || got != second {
				t.Fatal(got, err)
			}
			if got, err := a.Branches(ctx, repo); err != nil || !slices.Equal(got, []string{"fleet/a", "main"}) {
				t.Fatal(got, err)
			}

			const claim = "refs/dispatch/a"
			if got, err := a.FetchRef(ctx, dir, repo, claim); err != nil || got != "" {
				t.Fatal(got, err)
			}
			check(a.SwapRef(ctx, dir, repo, claim, first, ""), nil)
			check(a.SwapRef(ctx, dir, repo, claim, second, ""), forgechange.ErrMoved)
			check(a.SwapRef(ctx, dir, repo, claim, second, first), nil)
			if got, err := a.FetchRef(ctx, dir, repo, claim); err != nil || got != second {
				t.Fatal(got, err)
			}
			check(a.SwapRef(ctx, dir, repo, claim, "", second), nil)

			hook := "#!/bin/sh\necho 'GitLab: You are not allowed to push code to protected branches on this project.'\nexit 1\n"
			if err := os.WriteFile(filepath.Join(bare, "hooks", "pre-receive"), []byte(hook), 0o700); err != nil {
				t.Fatal(err)
			}
			third := commit("third")
			check(a.Push(ctx, dir, repo, "main", third, &second), forgechange.ErrRefused)

			if want := map[string]string{"github": "x-access-token", "gitlab": "oauth2"}[kind]; user != want {
				t.Errorf("logged in as %q, want %q", user, want)
			}
			if sha, err := a.Ref(ctx, repo, "main"); err != nil || sha == "" { // the API trusts the same file
				t.Error(sha, err)
			}
			cfg.CAFile = ""
			if err := (&adapter{cfg: cfg}).Push(ctx, dir, repo, "main", third, &second); err == nil || errors.Is(err, forgechange.ErrRefused) {
				t.Errorf("an unknown authority: %v", err)
			}
			cfg.CAFile = f.CAFile(t)
			cfg.Tokens = forgechange.TokenFunc(func(context.Context) (string, error) { return "expired-7c2e90ab41", nil })
			err := (&adapter{cfg: cfg}).Push(ctx, dir, repo, "main", third, &second)
			if err == nil || errors.Is(err, forgechange.ErrRefused) || strings.Contains(err.Error(), "expired-") {
				t.Errorf("a bad credential: %v", err)
			}
		})
	}
}

func TestGitOutcome(t *testing.T) {
	const (
		moved, refused, paused, unknown = "moved", "refused", "paused", "unknown"
		lines                           = "To https://git.example.com/g/r.git\n"
	)
	ref := func(flag, summary string) string {
		return lines + flag + "\t1:refs/heads/main\t" + summary + "\nDone\n"
	}
	hook := ref("!", "[remote rejected] (pre-receive hook declined)")
	status := func(code int, said string) string {
		return said + fmt.Sprintf("fatal: unable to access 'https://git.example.com/g/r.git/': The requested URL returned error: %d\n", code)
	}
	for _, tc := range []struct{ name, stdout, stderr, github, gitlab string }{
		{"lease", ref("!", "[rejected] (stale info)"), "", moved, moved},
		{"not a fast-forward", ref("!", "[rejected] (non-fast-forward)"), "", refused, refused},
		{"ref name with words", lines + "!\t1:refs/heads/protected\t[remote rejected] (failed to update ref)\n", "", unknown, unknown},
		{"lock", ref("!", "[remote rejected] (cannot lock ref 'refs/heads/main': is at 1 but expected 2)"), "", unknown, unknown},
		{"protected", hook, "remote: GitLab: You are not allowed to push code to protected branches on this project.\n", refused, refused},
		{"own hook", hook, "", refused, refused},
		{"own hook names a time", hook, "remote: GL-HOOK-ERR: name the maintenance window\n", refused, refused},
		{"hidden ref", ref("!", "[remote rejected] (deny updating a hidden ref)"), "", refused, refused},
		{"rule", ref("!", "[remote rejected] (push declined due to repository rule violations)"), "", refused, refused},
		{"API down", hook, "remote: GitLab: Internal API unreachable\n", refused, unknown},
		{"API error", hook, "remote: GitLab: Internal API error (502)\n", refused, unknown},
		{"API limit", hook, "remote: GitLab: This endpoint has been requested too many times. Try again later.\n", refused, paused},
		{"API limit without text", hook, "remote: GitLab: Internal API error (429)\n", refused, paused},
		{"checks took too long", hook, "remote: GitLab: Push operation timed out\n", refused, unknown},
		{"maintenance", hook, "remote: GitLab: Git push is not allowed because this GitLab instance is currently in (read-only) maintenance mode.\n", refused, unknown},
		{"reference transaction", ref("!", "[remote rejected] (reference-transaction hook declined)"), "", refused, unknown},
		{"server", ref("!", "[remote failure] (remote failed to report status)"), "", unknown, unknown},
		{"401", "", status(401, ""), unknown, unknown},
		{"bad key", "", "remote: HTTP Basic: Access denied.\nfatal: Authentication failed for 'https://git.example.com/g/r.git/'\n", unknown, unknown},
		{"404", "", "remote: The project you were looking for could not be found or you don't have permission to view it.\nfatal: repository 'https://git.example.com/g/r.git/' not found\n", refused, refused},
		{"403 with a reason", "", status(403, "remote: You are not allowed to push code to this project.\n"), refused, refused},
		{"403 without one", "", status(403, ""), refused, unknown},
		{"403 for the moment", "", status(403, "remote: The repository is temporarily read-only. Please try again later.\n"), refused, unknown},
		{"403 for the address", "", status(403, "remote: Too many failed authentication attempts from this IP\n"), refused, paused},
		{"403 during the upload", "", "error: RPC failed; HTTP 403 curl 22 The requested URL returned error: 403\nremote: no\n", paused, refused},
		{"429", "", status(429, "remote: Retry later\n"), paused, paused},
		{"500", "", status(500, ""), unknown, unknown},
		{"503", "", status(503, "remote: The git server, Gitaly, is not available at this time.\n"), unknown, unknown},
		{"408", "", status(408, ""), unknown, unknown},
		{"redirect", "", status(302, ""), refused, refused},
		{"no network", "", "fatal: unable to access 'https://git.example.com/g/r.git/': Could not resolve host: git.example.com\n", unknown, unknown},
		{"cut", "", "error: RPC failed; curl 56 Recv failure\nfatal: the remote end hung up unexpectedly\n", unknown, unknown},
	} {
		for kind, want := range map[string]string{"github": tc.github, "gitlab": tc.gitlab} {
			cfg := forgechange.LandingConfig{Forge: kind, URL: "https://git.example.com", Repository: "g/r",
				Tokens: forgechange.TokenFunc(func(context.Context) (string, error) { return forgetest.Token("a"), nil })}
			g, err := landing(t, cfg).Git(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if all := fmt.Sprintf("%v %+v", g, &g); all != g.URL+" "+g.URL {
				t.Errorf("printed as %s", all)
			}
			_, basic, _ := strings.Cut(g.Config[0][1], "Basic ")
			cause := errors.New("exit status 1")
			err = g.Outcome("push main", tc.stdout, tc.stderr+forgetest.Token("a")+" "+basic+"\n", cause)
			got := unknown
			var l forgechange.RateLimited
			switch {
			case errors.As(err, &l):
				got = paused
			case errors.Is(err, forgechange.ErrMoved):
				got = moved
			case errors.Is(err, forgechange.ErrRefused):
				got = refused
			}
			if got != want || got != paused && !errors.Is(err, cause) {
				t.Errorf("%s on %s: %s, want %s: %v", tc.name, kind, got, want, err)
			}
			if shown := err.Error() + g.Redact(tc.stderr+basic); strings.Contains(shown, forgetest.Token("a")) || strings.Contains(shown, basic) {
				t.Errorf("%s on %s shows the credential: %v", tc.name, kind, err)
			}
		}
	}
}
