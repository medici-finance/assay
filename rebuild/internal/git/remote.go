package git

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/go-git/gcfg"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	format "github.com/go-git/go-git/v5/plumbing/format/config"
)

func (r *Repo) InsideWorkTree() bool {
	_, err := r.repo.Worktree()
	return err == nil
}

// Branch is the short name of the checked-out branch, or "" on a detached HEAD.
func (r *Repo) Branch() (string, error) {
	head, err := r.repo.Head()
	if err != nil {
		return "", fmt.Errorf("gitcore: abbrev-ref HEAD: %w", err)
	}
	if head.Name() == plumbing.HEAD {
		return "", nil
	}
	return head.Name().Short(), nil
}

// HeadID is the commit HEAD names, whether or not the repository holds it.
func (r *Repo) HeadID() (string, error) {
	head, err := r.repo.Head()
	if err != nil {
		return "", err
	}
	return head.Hash().String(), nil
}

// Upstream is the remote-tracking ref that the checked-out branch follows.
func (r *Repo) Upstream() (string, error) {
	fail := func(format string, a ...any) (string, error) {
		return "", fmt.Errorf("gitcore: upstream: "+format, a...)
	}
	head, err := r.repo.Head()
	if err != nil {
		return fail("%w", err)
	}
	if !head.Name().IsBranch() {
		return fail("HEAD is detached")
	}
	name := head.Name().Short()
	cfg, err := r.repo.Config()
	if err != nil {
		return fail("%w", err)
	}
	branch := cfg.Branches[name]
	if branch == nil || branch.Remote == "" || branch.Merge == "" {
		return fail("no upstream configured for %s", name)
	}
	remote := cfg.Remotes[branch.Remote]
	if remote == nil {
		return fail("remote %s not configured", branch.Remote)
	}
	for _, spec := range remote.Fetch {
		if spec.Match(branch.Merge) {
			return spec.Dst(branch.Merge).String(), nil
		}
	}
	return fail("no fetch refspec of remote %s maps %s", branch.Remote, branch.Merge)
}

func effectiveRemotes(raw *format.Config) (*config.Config, error) {
	if raw.HasSection("url") {
		urls := raw.Section("url")
		urls.Subsections = slices.DeleteFunc(slices.Clone(urls.Subsections), func(s *format.Subsection) bool { return !s.HasOption("insteadOf") })
	}
	for _, remote := range raw.Section("remote").Subsections {
		for _, key := range []string{"url", "pushurl"} {
			values := remote.OptionAll(key)
			for i := len(values) - 1; i >= 0; i-- {
				if values[i] == "" { // an empty value resets the list
					values = values[i+1:]
					break
				}
			}
			remote.RemoveOption(key)
			if len(values) > 0 {
				remote.SetOption(key, values...)
			}
		}
	}
	var text bytes.Buffer
	if err := format.NewEncoder(&text).Encode(raw); err != nil {
		return nil, err
	}
	cfg := config.NewConfig()
	return cfg, cfg.Unmarshal(text.Bytes())
}

// remoteURLs are a remote's URLs after url.<base>.insteadOf: first those to fetch from, n of them, then those to push to.
func (r *Repo) remoteURLs(name string) (urls []string, n int, err error) {
	cfg, err := r.repo.Config()
	if err == nil {
		cfg, err = effectiveRemotes(cfg.Raw)
	}
	if err != nil {
		return nil, 0, err
	}
	remote, ok := cfg.Remotes[name]
	if !ok {
		return nil, 0, gogit.ErrRemoteNotFound
	}
	return remote.URLs, len(cfg.Raw.Section("remote").Subsection(name).OptionAll("url")), nil
}

// RemoteURLs are the fetch URLs of a remote.
func (r *Repo) RemoteURLs(name string) ([]string, error) {
	urls, n, err := r.remoteURLs(name)
	if err == nil && n == 0 {
		err = errors.New("no fetch URL configured")
	}
	if err != nil {
		return nil, fmt.Errorf("gitcore: remote-urls %s: %w", name, err)
	}
	return urls[:n], nil
}

// AnyRemoteURL is the first URL of a remote, a push URL when it has no other. To gate a fetch use RemoteURLs.
func (r *Repo) AnyRemoteURL(name string) (string, error) {
	urls, _, err := r.remoteURLs(name)
	if err == nil && len(urls) == 0 {
		err = errors.New("no URL configured")
	}
	if err != nil {
		return "", fmt.Errorf("gitcore: remote-url %s: %w", name, err)
	}
	return urls[0], nil
}

// ErrScopeUnmerged says that git itself could read another URL than this package does.
var ErrScopeUnmerged = errors.New("remote URL could be changed by config the repository-local reader does not merge")

func hasInclude(c *config.Config) bool {
	return c.Raw.HasSection("include") || c.Raw.HasSection("includeIf")
}

func hasInsteadOf(c *config.Config) bool {
	return slices.ContainsFunc(c.Raw.Section("url").Subsections, func(s *format.Subsection) bool { return s.HasOption("insteadOf") })
}

// worktreeConfig reads config.worktree when it is switched on. A non-empty why means that this reader cannot tell.
func (r *Repo) worktreeConfig(cfg *config.Config) (scoped *config.Config, data []byte, why string, err error) {
	ext := cfg.Raw.Section("extensions")
	if !ext.HasOption("worktreeconfig") {
		return nil, nil, "", nil
	}
	switch strings.ToLower(ext.Option("worktreeconfig")) {
	case "true", "yes", "on", "1":
	case "false", "no", "off", "0":
		return nil, nil, "", nil
	default:
		return nil, nil, "native worktree config activation grammar", nil
	}
	gitDir, err := gitDirOf(r.dir)
	if err == nil {
		data, err = os.ReadFile(filepath.Join(gitDir, "config.worktree"))
	}
	if os.IsNotExist(err) {
		return nil, nil, "", nil
	}
	if err != nil {
		return nil, nil, "", err
	}
	if scoped, err = config.ReadConfig(bytes.NewReader(data)); err != nil {
		return nil, nil, "worktree-scope config is in a form this reader does not parse", nil
	}
	return scoped, data, "", nil
}

const rewritesInWorktree = "worktree-scope config carries a url.<base>.insteadOf rule"

// scopeReason says why git could see another URL for the remote, if it could. overrides is set when
// the worktree's own config names a URL.
func (r *Repo) scopeReason(name string, claim bool) (why string, overrides bool, cfg, scoped *config.Config, data []byte, err error) {
	if injectedConfig() && !(claim && pairedClaimTransport()) {
		why = "command-priority config (GIT_CONFIG_COUNT, GIT_CONFIG_PARAMETERS or GIT_CONFIG) is set"
	} else if os.Getenv("GIT_DIR")+os.Getenv("GIT_COMMON_DIR")+os.Getenv("GIT_WORK_TREE") != "" {
		why = "a repository-location variable (GIT_DIR, GIT_COMMON_DIR or GIT_WORK_TREE) is set"
	}
	if why != "" {
		return why, false, nil, nil, nil, nil
	}
	if cfg, err = r.repo.Storer.(tolerantStorer).Storer.Config(); err != nil {
		return
	}
	if hasInclude(cfg) {
		return "repository config carries include or includeIf directives", false, cfg, nil, nil, nil
	}
	scoped, data, why, err = r.worktreeConfig(cfg)
	if err != nil || why != "" || scoped == nil {
		return
	}
	remotes := scoped.Raw.Section("remote")
	switch {
	case hasInclude(scoped):
		why = "worktree-scope config carries include or includeIf directives"
	case remotes.HasSubsection(name) && remotes.Subsection(name).HasOption("url"):
		why, overrides = "worktree-scope config sets remote."+name+".url", true
	case hasInsteadOf(scoped):
		why = rewritesInWorktree
	}
	return
}

func configPairs(pairs ...string) bool {
	for i, key := range []string{"COUNT", "KEY_0", "VALUE_0", "KEY_1", "VALUE_1"}[:len(pairs)] {
		if os.Getenv("GIT_CONFIG_"+key) != pairs[i] {
			return false
		}
	}
	return true
}

// injectedConfig reports settings given by environment, other than the harmless ones the desk itself gives.
func injectedConfig() bool {
	harmless := configPairs("") || configPairs("0") || configPairs("1", "core.quotePath", "false") ||
		configPairs("2", "grep.patternType", "default", "grep.extendedRegexp", "false")
	return !harmless || os.Getenv("GIT_CONFIG_PARAMETERS") != "" || os.Getenv("GIT_CONFIG") != ""
}

// PinnedRemoteURLs reads the repository's URLs for a remote and the one URL a worktree may put in their place.
// claim also admits the config that a claim's own credential setup injects.
func (r *Repo) PinnedRemoteURLs(name string, claim bool) (local []string, pinned string, err error) {
	unreadable := func(err error) ([]string, string, error) {
		return nil, "", fmt.Errorf("gitcore: remote-urls %s: config scope unreadable: %w", name, err)
	}
	refuse := func(why string) ([]string, string, error) {
		return nil, "", fmt.Errorf("gitcore: remote-urls %s: %w: %s", name, ErrScopeUnmerged, why)
	}
	why, overrides, cfg, scoped, data, err := r.scopeReason(name, claim)
	switch {
	case err != nil:
		return unreadable(err)
	case why == "":
		local, err = r.RemoteURLs(name)
		return local, "", err
	case !overrides:
		return refuse(why)
	case hasInsteadOf(scoped):
		return refuse(rewritesInWorktree)
	}
	values := scoped.Raw.Section("remote").Subsection(name).OptionAll("url")
	if len(values) != 2 || values[0] != "" || values[1] == "" {
		return refuse(why + " in a shape other than one reset and one URL")
	}
	var bare []bool
	err = gcfg.ReadWithCallback(bytes.NewReader(data), func(section, sub, key, _ string, blank bool) error {
		if key != "" && strings.EqualFold(section, "remote") && sub == name && strings.EqualFold(key, "url") {
			bare = append(bare, blank)
		}
		return nil
	})
	if err != nil || len(bare) != len(values) {
		return refuse(why + " in a form whose url entries could not be read back")
	}
	if slices.Contains(bare, true) {
		return refuse(why + " with a url key that has no value (a bare key, not the explicit `url =` reset)")
	}
	if local, err = r.RemoteURLs(name); err != nil {
		return nil, "", err
	}
	cfg.Raw.Section("remote").Subsection(name).AddOption("url", "").AddOption("url", values[1])
	merged, err := effectiveRemotes(cfg.Raw)
	if err != nil {
		return unreadable(err)
	}
	remote, ok := merged.Remotes[name]
	if !ok || len(merged.Raw.Section("remote").Subsection(name).OptionAll("url")) != 1 || len(remote.URLs) == 0 {
		return refuse(why + " that does not resolve to one URL")
	}
	return local, remote.URLs[0], nil
}

// ScopedRemoteURLs refuses wherever PinnedRemoteURLs would have to look at a worktree's own URL.
func (r *Repo) ScopedRemoteURLs(name string) ([]string, error) {
	why, _, _, _, _, err := r.scopeReason(name, false)
	if err != nil {
		return nil, fmt.Errorf("gitcore: remote-urls %s: config scope unreadable: %w", name, err)
	}
	if why != "" {
		return nil, fmt.Errorf("gitcore: remote-urls %s: %w: %s", name, ErrScopeUnmerged, why)
	}
	return r.RemoteURLs(name)
}

var claimScope = regexp.MustCompile(`^credential\.https://([a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)*)/([a-zA-Z0-9._/-]+)\.helper$`)

// pairedClaimTransport recognises exactly the two groups of five settings that a claim push injects.
func pairedClaimTransport() bool {
	_, whole := os.LookupEnv("GIT_CONFIG")
	_, params := os.LookupEnv("GIT_CONFIG_PARAMETERS")
	if whole || params || os.Getenv("GIT_CONFIG_COUNT") != "10" {
		return false
	}
	key := func(i int) string { return os.Getenv("GIT_CONFIG_KEY_" + strconv.Itoa(i)) }
	a, b := claimScope.FindStringSubmatch(key(0)), claimScope.FindStringSubmatch(key(5))
	if a == nil || b == nil || strings.EqualFold(a[1], b[1]) || a[2] != b[2] {
		return false
	}
	group := func(start int, scope string) bool {
		cred, http := "credential.https://"+scope+".", "http.https://"+scope+"."
		for i, want := range [][2]string{{cred + "helper", ""}, {cred + "helper", "*"}, {cred + "useHttpPath", "true"},
			{http + "proactiveAuth", "auto"}, {http + "followRedirects", "false"}} {
			value, set := os.LookupEnv("GIT_CONFIG_VALUE_" + strconv.Itoa(start+i))
			if key(start+i) != want[0] || !set || want[1] == "*" && value == "" || want[1] != "*" && value != want[1] {
				return false
			}
		}
		return true
	}
	return group(0, a[1]+"/"+a[2]) && group(5, b[1]+"/"+b[2])
}
