package forge

import (
	"os"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/git"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// GitRemote is where and with what a role reaches a repository over git. origin helps to tell the forge.
func GitRemote(slug, role, origin string) (git.Remote, Kind, error) {
	return gitRemote(slug, role, func(repo Repo) (Resolution, error) { return KindForRemote(repo, origin) })
}

// GitRemoteHere is GitRemote with the origin of the current directory.
func GitRemoteHere(slug, role string) (git.Remote, Kind, error) {
	return gitRemote(slug, role, KindFor)
}

func gitRemote(slug, role string, kindFor func(Repo) (Resolution, error)) (git.Remote, Kind, error) {
	owner, name, ok := strings.Cut(strings.TrimSpace(slug), "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return git.Remote{}, "", unknown("repo %q is not an owner/name slug — no git endpoint can be built for it", slug)
	}
	repo := Repo{Owner: owner, Name: name}
	res, err := kindFor(repo)
	if err == nil {
		err = kit.AssertEntryForgeAgrees(role, res.Kind)
	}
	if err != nil {
		return git.Remote{}, "", err
	}
	r, host := git.Remote{User: "x-access-token"}, "github.com"
	if r.Token, err = custody(res.Kind, role, repo); err == nil && res.Kind == KindGitLab {
		r.User = "oauth2"
		host, err = instanceHost(repo.Slug(), os.Getenv("GITLAB_API_BASE"))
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
	host, err := custodyHost(slug, base)
	if err == nil && host == "" {
		err = unknown("cannot list %s: its forge resolves to GitLab but no instance host is configured "+
			"(GITLAB_API_BASE is unset) — refusing to default to gitlab.com and present the "+
			"role's PAT to a host the repo may not live on (#727). Set GITLAB_API_BASE to the "+
			"instance root.", slug)
	}
	return host, err
}
