package forge

import (
	"errors"
	"net/url"
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/cred"
	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// GitRemote is where and with what a role reaches a repository over git. origin helps to tell the forge.
func GitRemote(slug, role, origin string) (git.Remote, Kind, error) {
	owner, name, ok := strings.Cut(strings.TrimSpace(slug), "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return git.Remote{}, "", unknown("repo %q is not an owner/name slug — no git endpoint can be built for it", slug)
	}
	repo := Repo{Owner: owner, Name: name}
	res, err := KindForRemote(repo, origin)
	if err == nil {
		err = kit.AssertEntryForgeAgrees(role, res.Kind)
	}
	if err != nil {
		return git.Remote{}, "", err
	}
	r, host := git.Remote{User: "x-access-token"}, "github.com"
	if res.Kind == KindGitLab {
		r.User = "oauth2"
		if r.Token, _, err = cred.GitLabRoleToken(role); err == nil {
			host, err = instanceHost(repo.Slug(), os.Getenv("GITLAB_API_BASE"))
		}
	} else {
		r.Token, err = appCustody(role, repo)
	}
	if err == nil {
		err = checkGitHost(host, repo.Slug())
	}
	if err != nil {
		return git.Remote{}, "", err
	}
	r.URL = "https://" + host + "/" + owner + "/" + name + ".git"
	return r, res.Kind, nil
}

func instanceHost(slug, base string) (string, error) {
	host := strings.Trim(base, " \t\r\n")
	if strings.Contains(host, "://") {
		u, err := url.Parse(host)
		if err != nil || u.Hostname() == "" {
			return "", kit.Unverifiable("invalid custody instance host for "+slug, errors.New("cannot parse custody instance hostname"))
		}
		host = u.Hostname()
	}
	host, err := NormalizeHost(host)
	if err != nil {
		return "", kit.Unverifiable("invalid custody instance host for "+slug, err)
	}
	if host == "" {
		return "", unknown("cannot list %s: its forge resolves to GitLab but no instance host is configured "+
			"(GITLAB_API_BASE is unset) — refusing to default to gitlab.com and present the "+
			"role's PAT to a host the repo may not live on (#727). Set GITLAB_API_BASE to the "+
			"instance root.", slug)
	}
	return host, nil
}
