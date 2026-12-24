package forge

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

const appHost = "github.com"

var (
	knownHosts = map[string]Kind{appHost: KindGitHub, "gitlab.com": KindGitLab}

	bareHost     = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	scpAuthority = regexp.MustCompile(`^(?:[A-Za-z0-9._-]+@)?([A-Za-z0-9._-]+)$`)
	urlPort      = regexp.MustCompile(`:[0-9]*$`)
)

const knownHostList = "github.com, gitlab.com"

func BareHost(host string) bool { return bareHost.MatchString(host) }

func NormalizeHost(host string) (string, error) {
	if strings.IndexFunc(host, func(r rune) bool { return r >= 0x80 }) >= 0 {
		return "", errors.New("forge hostname must use ASCII")
	}
	return strings.ToLower(host), nil
}

// KnownHost reports whether a host's forge is known without configuration.
func KnownHost(host string) bool {
	h, err := NormalizeHost(host)
	return err == nil && knownHosts[strings.TrimSpace(h)] != ""
}

func plainSSHPath(path string) bool { return !strings.ContainsAny(path, `?#%@[]\`) }

// HostOfRemote reads the host of a remote URL or of git's user@host:path form.
func HostOfRemote(raw string) (string, error) {
	raw = strings.Trim(raw, " \t\r\n")
	if raw == "" {
		return "", errors.New("empty remote URL")
	}
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" {
			return "", errors.New("cannot parse remote URL host")
		}
		if !plainRemote(raw) {
			return "", errors.New("remote URL has an unsupported character")
		}
		return NormalizeHost(u.Hostname())
	}
	authority, path, scp := strings.Cut(raw, ":")
	if m := scpAuthority.FindStringSubmatch(authority); m != nil && scp && strings.Contains(authority, "@") && plainSSHPath(path) {
		return NormalizeHost(m[1])
	}
	return "", errors.New("cannot determine a host from remote URL")
}

func plainRemote(raw string) bool {
	scheme, rest, _ := strings.Cut(raw, "://")
	authority, path, _ := strings.Cut(rest, "/")
	if s := strings.ToLower(scheme); s == "https" || s == "http" || authority == "" {
		return true
	}
	return scpAuthority.MatchString(urlPort.ReplaceAllString(authority, "")) && plainSSHPath(path)
}

// Resolution says which forge serves a repository, and how that is known.
type Resolution struct {
	Repo   Repo
	Kind   Kind
	Source string
}

func configured(slug string) (Kind, bool) {
	k, ok := kit.EffectiveConfig().RepoForges[strings.ToLower(strings.TrimSpace(slug))]
	return Kind(k), ok
}

// KindFor resolves a repository from the roster, else from this checkout's origin.
func KindFor(repo Repo) (Resolution, error) {
	origin := ""
	if _, ok := configured(repo.Slug()); !ok {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		out, _ := exec.CommandContext(ctx, "git", "-C", ".", "remote", "get-url", "origin").Output()
		origin = string(out)
	}
	return KindForRemote(repo, origin)
}

// KindForRemote resolves a repository from the roster, else from the given remote.
func KindForRemote(repo Repo, origin string) (Resolution, error) {
	if kind, ok := configured(repo.Slug()); ok {
		return Resolution{repo, kind, "repo-config:" + kit.EnvRepoForges}, nil
	}
	if h, err := HostOfRemote(origin); err == nil && knownHosts[h] != "" {
		return Resolution{repo, knownHosts[h], "remote-host:" + h}, nil
	}
	return Resolution{}, unknown("cannot resolve which forge serves %s: no %s entry names it, and the origin remote's host is "+
		"absent, unreadable, or does not map unambiguously to a known forge (%s). Configure "+
		"%s=%s=github (or =gitlab) in the roster — never a flag or environment variable, which this "+
		"resolver deliberately does not read.", repo.Slug(), kit.EnvRepoForges, knownHostList, kit.EnvRepoForges, repo.Slug())
}

func checkGitHost(host, slug string) error {
	if strings.TrimSpace(host) == "" {
		return unknown("no git host resolved for %s", slug)
	}
	if !BareHost(host) {
		return unknown("refusing to dial the git host for %s: it must be a bare hostname", slug)
	}
	return nil
}

// KindFromHost resolves a repository whose instance host is needed as well.
func KindFromHost(slug, host string) (Kind, string, error) {
	h, err := NormalizeHost(host)
	if err != nil {
		return "", "", kit.Unverifiable("invalid forge host for "+slug, err)
	}
	if h = strings.TrimSpace(h); h != "" {
		if err := checkGitHost(h, slug); err != nil {
			return "", "", err
		}
	}
	kind, ok := configured(slug)
	if !ok {
		kind, ok = knownHosts[h]
	}
	switch {
	case !ok:
		return "", "", unknown("cannot resolve which forge serves %s: no %s entry names it, and the origin host %q does not map "+
			"unambiguously to a known forge (%s). Configure %s=%s=github (or =gitlab) in the roster.",
			slug, kit.EnvRepoForges, host, knownHostList, kit.EnvRepoForges, slug)
	case h == "":
		return "", "", unknown("resolved forge %q for %s, but no instance host is known: the origin remote was unreadable "+
			"(e.g. go-git cannot read a worktreeConfig checkout) and %s names the forge software, not "+
			"the instance. Make the origin remote readable, or supply the host — never a SaaS default.",
			kind, slug, kit.EnvRepoForges)
	}
	return kind, h, nil
}

// appOrigin refuses a remote the GitHub App token does not authenticate to.
func appOrigin(res Resolution, remote string) error {
	if strings.Trim(remote, " \t\r\n") == "" {
		return nil
	}
	host, err := HostOfRemote(remote)
	if err == nil && host == appHost {
		return nil
	}
	origin := "an origin remote that does not parse to a host"
	if err == nil {
		origin = fmt.Sprintf("origin host %q", host)
	}
	slug := res.Repo.Slug()
	return kit.Refusedf("refused: the GitHub App installation token for %s authenticates only to %s, but the target "+
		"checkout has %s (forge %s, %s) — no token is minted or read, and none is offered to that "+
		"host. A GitLab-served repo is mapped in the roster (%s=%s=gitlab); a GitHub-served repo "+
		"needs an origin on %s.", slug, appHost, origin, res.Kind, res.Source, kit.EnvRepoForges, slug, appHost)
}

// credentialForge names the forge whose role credential a checkout needs; an unknown one is taken for GitHub.
func credentialForge(repo Repo, remote string) (Resolution, error) {
	res, err := KindForRemote(repo, remote)
	if err != nil {
		res = Resolution{repo, KindGitHub, "unresolved: no " + kit.EnvRepoForges + " entry or known origin host; the GitHub App path"}
	}
	if res.Kind != KindGitHub {
		return res, nil
	}
	return res, appOrigin(res, remote)
}

func requireAppRemote(slug, remote string) error {
	res, err := credentialForge(RepoOf(slug), remote)
	if err == nil && res.Kind != KindGitHub {
		err = kit.Refusedf("refused: %s is served by %s (%s), not GitHub — no GitHub App token is minted for it, and this "+
			"caller's transport speaks only GitHub. Resolve the credential with the forge-aware resolver "+
			"(deskkit.ResolveRoleCredential) instead.", slug, res.Kind, res.Source)
	}
	return err
}
