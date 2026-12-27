package forge

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/pgroup"
)

type github struct {
	rest
	gitURL string
	token  TokenSource
}

// NewGitHub talks to GitHub: baseURL is the REST root (https://api.github.com), gitURL the clone root (https://github.com).
func NewGitHub(baseURL, gitURL string, token TokenSource) Forge {
	return &github{rest: newREST(baseURL), gitURL: strings.TrimRight(gitURL, "/"), token: token}
}

var (
	repoName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*/[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	branchName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]*(/[A-Za-z0-9_][A-Za-z0-9_.+-]*)*$`)
	commitID   = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
)

func checkNames(repo, branch string) error {
	if !repoName.MatchString(repo) {
		return fmt.Errorf("bad repository name %q", repo)
	}
	if !branchName.MatchString(branch) || strings.Contains(branch, "..") {
		return fmt.Errorf("bad branch name %q", branch)
	}
	return nil
}

// auth gets the credential. Failing to get one says nothing about the request that needed it, so it is never ErrRefused.
func (g *github) auth(ctx context.Context) (string, error) {
	tok, err := g.token.Token(ctx)
	var limited RateLimited
	if err == nil || errors.As(err, &limited) {
		return tok, err
	}
	return "", fmt.Errorf("forge credential: %v", err)
}

func (g *github) call(ctx context.Context, method, path string, in, out any) error {
	tok, err := g.auth(ctx)
	if err != nil {
		return err
	}
	return g.do(ctx, tok, method, path, in, out)
}

func (g *github) Ref(ctx context.Context, repo, branch string) (string, error) {
	if err := checkNames(repo, branch); err != nil {
		return "", err
	}
	var got struct {
		Ref    string `json:"ref"`
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	err := g.call(ctx, http.MethodGet, "/repos/"+repo+"/git/ref/heads/"+branch, nil, &got)
	var api *apiError
	if errors.As(err, &api) && api.status == http.StatusNotFound {
		// GitHub also says 404 for a repository this credential cannot see. Only a visible one proves the branch absent.
		return "", g.call(ctx, http.MethodGet, "/repos/"+repo, nil, nil)
	}
	if err != nil {
		return "", err
	}
	if got.Ref != "refs/heads/"+branch || !commitID.MatchString(got.Object.SHA) {
		return "", fmt.Errorf("unexpected answer for ref %s: %q at %q", branch, got.Ref, got.Object.SHA)
	}
	return got.Object.SHA, nil
}

func (g *github) FindPR(ctx context.Context, repo, branch string) (int, error) {
	if err := checkNames(repo, branch); err != nil {
		return 0, err
	}
	owner, _, _ := strings.Cut(repo, "/")
	q := url.Values{"head": {owner + ":" + branch}, "state": {"all"}, "per_page": {"100"}}
	var prs []struct {
		Number int    `json:"number"`
		State  string `json:"state"`
		Head   struct {
			Ref string `json:"ref"`
		} `json:"head"`
	}
	if err := g.call(ctx, http.MethodGet, "/repos/"+repo+"/pulls?"+q.Encode(), nil, &prs); err != nil {
		return 0, err
	}
	best := 0 // the open one (there is at most one), else the newest
	for _, pr := range prs {
		if pr.Head.Ref != branch { // GitHub ignores a head filter it does not understand
			continue
		}
		if pr.State == "open" {
			return pr.Number, nil
		}
		best = max(best, pr.Number)
	}
	return best, nil
}

func (g *github) OpenPR(ctx context.Context, repo, branch, title, body string) (int, error) {
	if err := checkNames(repo, branch); err != nil {
		return 0, err
	}
	in := map[string]any{"title": title, "body": body, "head": branch, "base": "main", "draft": true}
	var got struct {
		Number int `json:"number"`
	}
	err := g.call(ctx, http.MethodPost, "/repos/"+repo+"/pulls", in, &got)
	var api *apiError
	if errors.As(err, &api) && api.status == http.StatusUnprocessableEntity && strings.Contains(api.text, "already exists") {
		if got.Number, err = g.FindPR(ctx, repo, branch); err != nil {
			return 0, fmt.Errorf("pull request for %s exists but was not found: %v", branch, err)
		}
	}
	if err != nil {
		return 0, err
	}
	if got.Number == 0 {
		return 0, fmt.Errorf("no pull request number for %s", branch)
	}
	return got.Number, nil
}

func (g *github) ClosePR(ctx context.Context, repo string, n int) error {
	if err := checkNames(repo, "main"); err != nil {
		return err
	}
	return g.call(ctx, http.MethodPatch, "/repos/"+repo+"/pulls/"+strconv.Itoa(n), map[string]string{"state": "closed"}, nil)
}

func (g *github) IsOpen(ctx context.Context, repo string, n int) (bool, error) {
	if err := checkNames(repo, "main"); err != nil {
		return false, err
	}
	var got struct {
		State string `json:"state"`
	}
	err := g.call(ctx, http.MethodGet, "/repos/"+repo+"/pulls/"+strconv.Itoa(n), nil, &got)
	return got.State == "open", err
}

func (g *github) Approved(ctx context.Context, repo string, n int, sha, login string) (bool, error) {
	if err := checkNames(repo, "main"); err != nil {
		return false, err
	}
	for page := 1; page <= 50; page++ {
		var got []struct {
			State  string `json:"state"`
			Commit string `json:"commit_id"`
			User   struct {
				Login string `json:"login"`
			} `json:"user"`
		}
		if err := g.call(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/pulls/%d/reviews?per_page=100&page=%d", repo, n, page), nil, &got); err != nil {
			return false, err
		}
		for _, r := range got {
			if r.State == "APPROVED" && r.Commit == sha && strings.EqualFold(r.User.Login, login) {
				return true, nil
			}
		}
		if len(got) < 100 {
			return false, nil
		}
	}
	return false, fmt.Errorf("pull request %d has too many reviews to read", n)
}

func (g *github) Approve(ctx context.Context, repo string, n int, sha, body string) error {
	if err := checkNames(repo, "main"); err != nil {
		return err
	}
	in := map[string]string{"event": "APPROVE", "commit_id": sha, "body": body}
	return g.call(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/pulls/%d/reviews", repo, n), in, nil)
}

// Push reports success when the branch already is at sha, whatever old says: that is what a repeat after a lost answer sees.
func (g *github) Push(ctx context.Context, dir, repo, branch, sha string, old *string) error {
	if err := checkNames(repo, branch); err != nil {
		return err
	}
	if !commitID.MatchString(sha) || old != nil && *old != "" && !commitID.MatchString(*old) {
		return errors.New("push needs full commit ids")
	}
	ref := "refs/heads/" + branch
	args := []string{"push", "--porcelain", "--no-verify"}
	spec := sha + ":" + ref
	if old == nil {
		if branch == "main" {
			return errors.New("main is only moved by compare-and-swap")
		}
		spec = "+" + spec
	} else {
		if *old != "" {
			_, stderr, err := g.git(ctx, dir, "", "merge-base", "--is-ancestor", *old, sha)
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() == 1 {
				return fmt.Errorf("%w: %s is not a fast-forward of %s", ErrRefused, sha, *old)
			}
			if err != nil {
				return fmt.Errorf("check fast-forward: %w: %s", err, tail(stderr))
			}
		}
		args = append(args, "--force-with-lease="+ref+":"+*old)
	}
	tok, err := g.auth(ctx)
	if err != nil {
		return err
	}
	stdout, stderr, err := g.git(ctx, dir, tok, append(args, g.gitURL+"/"+repo+".git", spec)...)
	if err != nil {
		return gitError("push "+branch, stdout, stderr, err)
	}
	return nil
}

func (g *github) OpenPRs(ctx context.Context, repo string) (all []PR, err error) {
	if err := checkNames(repo, "main"); err != nil {
		return nil, err
	}
	for page := 1; page <= 50; page++ {
		var prs []struct {
			PR
			Head struct {
				Repo struct {
					Name string `json:"full_name"`
				} `json:"repo"`
			} `json:"head"`
		}
		if err := g.call(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/pulls?state=open&per_page=100&page=%d", repo, page), nil, &prs); err != nil {
			return nil, err
		}
		for _, p := range prs {
			if strings.EqualFold(p.Head.Repo.Name, repo) { // a stranger's fork must not speak for a brief
				all = append(all, p.PR)
			}
		}
		if len(prs) < 100 {
			return all, nil
		}
	}
	return nil, errors.New("more than 5000 open pull requests")
}

func (g *github) Branches(ctx context.Context, repo string) ([]string, error) {
	if err := checkNames(repo, "main"); err != nil {
		return nil, err
	}
	tok, err := g.auth(ctx)
	if err != nil {
		return nil, err
	}
	stdout, stderr, err := g.git(ctx, "", tok, "ls-remote", "--heads", g.gitURL+"/"+repo+".git")
	if err != nil {
		return nil, gitError("list branches", stdout, stderr, err)
	}
	return BranchNames(stdout), nil
}

// BranchNames reads the output of git ls-remote --heads.
func BranchNames(out string) []string {
	names := []string{}
	for l := range strings.Lines(out) {
		if _, name, ok := strings.Cut(strings.TrimSpace(l), "refs/heads/"); ok {
			names = append(names, name)
		}
	}
	return names
}

func checkRef(repo, ref string) error {
	name, ok := strings.CutPrefix(ref, "refs/")
	if err := checkNames(repo, name); err != nil || !ok || strings.HasPrefix(name, "heads/") || strings.HasSuffix(name, ".lock") {
		return fmt.Errorf("%w: bad ref name %q", ErrRefused, ref)
	}
	return nil
}

func (g *github) FetchRef(ctx context.Context, dir, repo, ref string) (string, error) {
	if err := checkRef(repo, ref); err != nil {
		return "", err
	}
	tok, err := g.auth(ctx)
	if err != nil {
		return "", err
	}
	local := "refs/fleet/seen/" + strings.TrimPrefix(ref, "refs/")
	stdout, stderr, err := g.git(ctx, dir, tok, "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", g.gitURL+"/"+repo+".git", "+"+ref+":"+local)
	if err != nil {
		if strings.Contains(stderr, "couldn't find remote ref "+ref) { // said only after the forge has listed its refs
			return "", nil
		}
		return "", gitError("fetch "+ref, stdout, stderr, err)
	}
	stdout, stderr, err = g.git(ctx, dir, "", "rev-parse", "--verify", local)
	if err != nil {
		return "", fmt.Errorf("read %s: %w: %s", ref, err, tail(stderr))
	}
	return strings.TrimSpace(stdout), nil
}

func (g *github) SwapRef(ctx context.Context, dir, repo, ref, id, old string) error {
	if err := checkRef(repo, ref); err != nil {
		return err
	}
	if id != "" && !commitID.MatchString(id) || old != "" && !commitID.MatchString(old) || id == old {
		return errors.New("swap needs two different full object ids")
	}
	tok, err := g.auth(ctx)
	if err != nil {
		return err
	}
	stdout, stderr, err := g.git(ctx, dir, tok, "push", "--porcelain", "--no-verify", "--force-with-lease="+ref+":"+old, g.gitURL+"/"+repo+".git", id+":"+ref)
	if err != nil {
		return gitError("push "+ref, stdout, stderr, err)
	}
	return nil
}

func (g *github) Fetch(ctx context.Context, dir, repo string) (string, error) {
	if err := checkNames(repo, "main"); err != nil {
		return "", err
	}
	tok, err := g.auth(ctx)
	if err != nil {
		return "", err
	}
	stdout, stderr, err := g.git(ctx, dir, tok, "fetch", "--quiet", "--no-tags", g.gitURL+"/"+repo+".git", "+refs/heads/main:refs/heads/main")
	if err != nil {
		return "", gitError("fetch main", stdout, stderr, err)
	}
	stdout, stderr, err = g.git(ctx, dir, "", "rev-parse", "--verify", "refs/heads/main^{commit}")
	if err != nil {
		return "", fmt.Errorf("read main: %w: %s", err, tail(stderr))
	}
	return strings.TrimSpace(stdout), nil
}

var (
	httpStatus = regexp.MustCompile(`(?:returned error:|HTTP) (\d{3})`)
	// Policy answers. Anything else under "[remote rejected]" may be the server failing, or curl having silently resent a push
	// whose first copy was applied, so it stays unknown.
	policyText   = regexp.MustCompile(`(?i)declined|protected|prohibited|denied|refusing|not allowed|permission`)
	badKeyText   = regexp.MustCompile(`Authentication failed|could not read (Username|Password)|(returned error:|HTTP) 401`)
	noAccessText = regexp.MustCompile(`(?i)repository .*not found`)
)

func gitError(what, stdout, stderr string, err error) error {
	refused := fmt.Errorf("%w: %s: %s", ErrRefused, what, tail(stdout+stderr))
	unknown := fmt.Errorf("%s: %w: %s", what, err, tail(stdout+stderr))
	for _, line := range strings.Split(stdout, "\n") {
		if !strings.HasPrefix(line, "!") {
			continue
		}
		_, reason, _ := strings.Cut(line, "[") // skip the ref name, which could contain any of these words
		switch {
		case strings.Contains(reason, "(stale info)"): // decided from the server's ref list, before anything was sent
			return fmt.Errorf("%w: %s", ErrMoved, what)
		case strings.HasPrefix(reason, "rejected]"),
			strings.HasPrefix(reason, "remote rejected]") && policyText.MatchString(reason):
			return refused
		}
		return unknown
	}
	if badKeyText.MatchString(stderr) {
		return unknown // says nothing about this write: wait until the key is mended
	}
	if noAccessText.MatchString(stderr) {
		return refused
	}
	m := httpStatus.FindStringSubmatch(stderr)
	if m == nil {
		return unknown
	}
	switch code, _ := strconv.Atoi(m[1]); {
	case code == 429,
		// Missing rights are answered before the upload starts; a 403 to the upload itself is a limit. git shows no headers.
		code == 403 && (limitText.MatchString(stderr) || strings.Contains(stderr, "RPC failed")):
		return RateLimited{After: defaultPause}
	case code >= 300 && code < 500 && code != 408:
		return refused
	}
	return unknown
}

// git runs one command with a clean environment. The credential goes in through the environment only.
func (g *github) git(ctx context.Context, dir, token string, args ...string) (stdout, stderr string, err error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") && !strings.HasPrefix(kv, "LC_") && !strings.HasPrefix(kv, "LANG") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	config := [][2]string{
		{"credential.helper", ""}, {"core.hooksPath", "/dev/null"}, {"gc.autoDetach", "false"},
		{"http.followRedirects", "false"}, {"http.lowSpeedLimit", "1"}, {"http.lowSpeedTime", "120"},
	}
	secret := ""
	if token != "" {
		secret = base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
		config = append(config, [2]string{"http." + g.gitURL + "/.extraHeader", "Authorization: Basic " + secret})
	}
	cmd.Env = append(cmd.Env, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_COUNT="+strconv.Itoa(len(config)))
	for i, kv := range config {
		cmd.Env = append(cmd.Env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, kv[1]))
	}
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	// git does its network work in child processes, so a cancel must reach the whole group.
	cmd.SysProcAttr = pgroup.Own()
	cmd.Cancel = func() error { return pgroup.Kill(cmd.Process.Pid) }
	cmd.WaitDelay = 5 * time.Second
	err = cmd.Run()
	stdout, stderr = o.String(), e.String()
	if token != "" {
		hide := strings.NewReplacer(token, "[redacted]", secret, "[redacted]")
		stdout, stderr = hide.Replace(stdout), hide.Replace(stderr)
	}
	return stdout, stderr, err
}
