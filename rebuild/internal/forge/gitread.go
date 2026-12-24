package forge

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// CheckoutRemote is a checkout's origin with the credential of this session's role, for the git protocol.
// want, when not empty, is the repository it must be.
func CheckoutRemote(dir, want, role string) (none git.Remote, err error) {
	bound, _, err := cred.SessionRole("git read")
	if err != nil {
		return none, err
	}
	if role != bound {
		return none, kit.Refused("git read role differs from the session's bound token role")
	}
	r, err := git.Open(dir)
	if err != nil {
		return none, kit.Unverifiable("cannot open git read checkout", err)
	}
	urls, err := r.RemoteURLs("origin")
	if err != nil {
		return none, kit.Unverifiable("cannot read git origin", err)
	}
	if len(urls) != 1 {
		return none, kit.Refused("git read requires exactly one origin fetch URL")
	}
	u, err := url.Parse(urls[0])
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" {
		return none, kit.Refused("git read requires a plain HTTPS origin, without userinfo, query or fragment")
	}
	slug := strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), ".git")
	if !kit.ValidRepoSlug(slug) || want != "" && slug != want || !kit.IsAllowedRepo(slug) {
		return none, kit.Refused("git origin does not name the expected configured repository")
	}
	res, err := KindForRemote(RepoOf(slug), urls[0])
	if err != nil {
		return none, err
	}
	if err := kit.AssertEntryForgeAgrees(role, res.Kind); err != nil {
		return none, err
	}
	host, port, user := appHost, "443", ""
	if res.Kind == KindGitLab {
		user = "oauth2"
		if host, port, err = gitLabInstance(slug); err != nil {
			return none, err
		}
	}
	if p := u.Port(); p != port && !(p == "" && port == "443") {
		return none, kit.Refused("git read origin port differs from the credential's forge port")
	}
	if h, err := NormalizeHost(u.Hostname()); err != nil || h != host {
		return none, kit.Refusedf("git read origin host differs from the credential's forge host for %s", slug)
	}
	c, err := ResolveRoleCredential(role, res.Repo, urls[0])
	if err != nil {
		return none, err
	}
	return git.Remote{URL: urls[0], User: user, Token: c.Token}, nil
}

func gitLabInstance(slug string) (host, port string, err error) {
	base := strings.Trim(os.Getenv("GITLAB_API_BASE"), " \t\r\n")
	if base == "" {
		return "", "", unknown("cannot list %s: its forge resolves to GitLab but no instance host is configured "+
			"(GITLAB_API_BASE is unset) — refusing to default to gitlab.com and present the "+
			"role's PAT to a host the repo may not live on (#727). Set GITLAB_API_BASE to the "+
			"instance root.", slug)
	}
	if host, err = custodyHost(slug, base); err != nil {
		return "", "", err
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return "", "", kit.Refused("GitLab git read requires an HTTPS custody instance")
	}
	if port = u.Port(); port == "" {
		port = "443"
	}
	return host, port, nil
}

func custodyHost(slug, base string) (host string, err error) {
	host = base
	if strings.Contains(base, "://") {
		u, err := url.Parse(base)
		if err != nil || u.Hostname() == "" {
			return "", kit.Unverifiable("invalid custody instance host for "+slug, errNoCustodyHost)
		}
		host = u.Hostname()
	}
	if host, err = NormalizeHost(host); err != nil {
		return "", kit.Unverifiable("invalid custody instance host for "+slug, err)
	}
	return host, nil
}

// ReadIdentity names the forge and git host a reader's answers come from.
func ReadIdentity(f Forge, repo Repo) (Kind, string, error) {
	switch g := backendOf(f).(type) {
	case *GitHub:
		host, err := custodyHost(repo.Slug(), g.base())
		if host = strings.TrimPrefix(host, "api."); err == nil && host == "" {
			host = "github.com"
		}
		return KindGitHub, host, err
	case *GitLab:
		host, err := custodyHost(repo.Slug(), cmp.Or(g.Base, GitLabAPI))
		return KindGitLab, host, err
	}
	return "", "", fmt.Errorf("read backend has no qualified identity")
}

// WithReadContext gives the same forge, whose requests also end when ctx does.
func WithReadContext(f Forge, ctx context.Context) Forge {
	switch g := f.(type) {
	case *checked:
		return &checked{Forge: WithReadContext(g.Forge, ctx), role: g.role}
	case *GitHub:
		return g.withContext(ctx)
	case *GitLab:
		return &GitLab{Token: g.Token, Base: g.Base, Only: g.Only, Observer: g.Observer, ctx: ctx, logins: g.logins}
	}
	return f
}
