package forge

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/fleet/internal/pgroup"
)

// gitSide is what the controller asks a forge by way of git. The forges differ in it only by address, by the user name beside the token
// and by the names that a repository may have.
type gitSide struct {
	site  Site
	user  string // beside the token
	token TokenSource
}

var (
	branchName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]*(/[A-Za-z0-9_][A-Za-z0-9_.+-]*)*$`)
	commitID   = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
)

// gitUser is what each forge wants to see as the user name beside a token.
var gitUser = map[string]string{GitHub: "x-access-token", GitLab: "oauth2"}

func newGit(s Site, token TokenSource) gitSide {
	return gitSide{site: s, user: gitUser[s.Kind], token: token}
}

func (g *gitSide) checkNames(repo, branch string) error {
	if !g.site.repos().MatchString(repo) {
		return fmt.Errorf("bad repository name %q", repo)
	}
	if !branchName.MatchString(branch) || strings.Contains(branch, "..") {
		return fmt.Errorf("bad branch name %q", branch)
	}
	return nil
}

func (g *gitSide) origin(repo string) string { return g.site.Git + "/" + repo + ".git" }

// auth gets the credential. Failing to get one says nothing about the request that needed it, so it is never ErrRefused.
func (g *gitSide) auth(ctx context.Context) (string, error) {
	tok, err := g.token.Token(ctx)
	var limited RateLimited
	if err == nil || errors.As(err, &limited) {
		return tok, err
	}
	return "", fmt.Errorf("forge credential: %v", err)
}

// Push reports success when the branch already is at sha, whatever old says: that is what a repeat after a lost answer sees.
func (g *gitSide) Push(ctx context.Context, dir, repo, branch, sha string, old *string) error {
	if err := g.checkNames(repo, branch); err != nil {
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
	stdout, stderr, err := g.git(ctx, dir, tok, append(args, g.origin(repo), spec)...)
	if err != nil {
		return gitError("push "+branch, stdout, stderr, err)
	}
	return nil
}

func (g *gitSide) Branches(ctx context.Context, repo string) ([]string, error) {
	if err := g.checkNames(repo, "main"); err != nil {
		return nil, err
	}
	tok, err := g.auth(ctx)
	if err != nil {
		return nil, err
	}
	stdout, stderr, err := g.git(ctx, "", tok, "ls-remote", "--heads", g.origin(repo))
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

func (g *gitSide) checkRef(repo, ref string) error {
	name, ok := strings.CutPrefix(ref, "refs/")
	if err := g.checkNames(repo, name); err != nil || !ok || strings.HasPrefix(name, "heads/") || strings.HasSuffix(name, ".lock") {
		return fmt.Errorf("%w: bad ref name %q", ErrRefused, ref)
	}
	return nil
}

func (g *gitSide) FetchRef(ctx context.Context, dir, repo, ref string) (string, error) {
	if err := g.checkRef(repo, ref); err != nil {
		return "", err
	}
	tok, err := g.auth(ctx)
	if err != nil {
		return "", err
	}
	local := "refs/fleet/seen/" + strings.TrimPrefix(ref, "refs/")
	stdout, stderr, err := g.git(ctx, dir, tok, "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", g.origin(repo), "+"+ref+":"+local)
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

func (g *gitSide) SwapRef(ctx context.Context, dir, repo, ref, id, old string) error {
	if err := g.checkRef(repo, ref); err != nil {
		return err
	}
	if id != "" && !commitID.MatchString(id) || old != "" && !commitID.MatchString(old) || id == old {
		return errors.New("swap needs two different full object ids")
	}
	tok, err := g.auth(ctx)
	if err != nil {
		return err
	}
	stdout, stderr, err := g.git(ctx, dir, tok, "push", "--porcelain", "--no-verify", "--force-with-lease="+ref+":"+old, g.origin(repo), id+":"+ref)
	if err != nil {
		return gitError("push "+ref, stdout, stderr, err)
	}
	return nil
}

func (g *gitSide) Fetch(ctx context.Context, dir, repo string) (string, error) {
	if err := g.checkNames(repo, "main"); err != nil {
		return "", err
	}
	tok, err := g.auth(ctx)
	if err != nil {
		return "", err
	}
	stdout, stderr, err := g.git(ctx, dir, tok, "fetch", "--quiet", "--no-tags", g.origin(repo), "+refs/heads/main:refs/heads/main")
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
	policyText = regexp.MustCompile(`(?i)declined|protected|prohibited|denied|refusing|not allowed|permission`)
	badKeyText = regexp.MustCompile(`Authentication failed|could not read (Username|Password)|(returned error:|HTTP) 401`)
	// GitLab's hook asks GitLab whether a push is allowed, and declines it too when it got no answer.
	brokenText   = regexp.MustCompile(`(?i)internal api (unreachable|error)|gitlab: .*(internal server error|failed to (connect|authorize)|timed? ?out|unavailable)`)
	noAccessText = regexp.MustCompile(`(?i)repository .*not found`)
)

func gitError(what, stdout, stderr string, err error) error {
	if brokenText.MatchString(stderr) {
		return fmt.Errorf("%s: %w: %s", what, err, tail(stdout+stderr))
	}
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
func (g *gitSide) git(ctx context.Context, dir, token string, args ...string) (stdout, stderr string, err error) {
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
	if g.site.CA != "" {
		config = append(config, [2]string{"http.sslCAInfo", g.site.CA})
	}
	secret := ""
	if token != "" {
		secret = base64.StdEncoding.EncodeToString([]byte(g.user + ":" + token))
		config = append(config, [2]string{"http." + g.site.Git + "/.extraHeader", "Authorization: Basic " + secret})
	}
	cmd.Env = append(cmd.Env, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_COUNT="+strconv.Itoa(len(config)))
	for i, kv := range config {
		cmd.Env = append(cmd.Env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, kv[1]))
	}
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err = pgroup.Run(ctx, cmd) // git does its network work in child processes, so a cancel must reach the whole group
	stdout, stderr = o.String(), e.String()
	if token != "" {
		hide := strings.NewReplacer(token, "[redacted]", secret, "[redacted]")
		stdout, stderr = hide.Replace(stdout), hide.Replace(stderr)
	}
	return stdout, stderr, err
}
