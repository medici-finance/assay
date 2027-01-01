package tree

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
)

var (
	repoPath = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)+$`)
	// The part before the path: a plain user, host and port. Anything else in it can make two
	// readers see two hosts.
	authority = regexp.MustCompile(`^(?:[^@/?#%\[\]\s]+@)?([A-Za-z0-9.-]+)(?::([0-9]+))?$`)
)

// originAddress is the address of origin as this repository itself has it.
func originAddress(ctx context.Context, root string) (string, error) {
	raw, err := git(ctx, root, "config", "--local", "--get", "remote.origin.url")
	return string(raw), err
}

// Origin is the repository that the origin of root names, on the forge of this machine's roster.
func Origin(ctx context.Context, root string) (string, error) {
	raw, err := originAddress(ctx, root)
	if err != nil {
		return "", err
	}
	c, _ := readConfig(nil)
	repo := c.repoOf(raw)
	if repo == "" {
		return "", errors.New("the origin remote names no repository on the forge of the roster")
	}
	return repo, nil
}

// repoOf takes owner/name out of a remote address. It is "" unless the address is on the forge
// that the roster is about: the same name on another host is another repository, and the approvals
// and merges would be read from the wrong one.
func (c *Config) repoOf(raw string) string {
	scheme, rest, isURL := strings.Cut(strings.TrimSpace(raw), "://")
	at, name, _ := strings.Cut(rest, "/")
	if !isURL {
		scheme = "ssh"
		at, name, _ = strings.Cut(strings.TrimSpace(raw), ":")
	}
	m := authority.FindStringSubmatch(at)
	if m == nil {
		return ""
	}
	host, port := m[1], m[2]
	if proxied, ok := strings.CutPrefix(name, "git/"); ok && host == "127.0.0.1" { // the git proxy of this machine
		host, name = "github.com", proxied
	} else if usual := map[string]string{"https": "443", "ssh": "22"}[scheme]; usual == "" || port != "" && port != usual {
		return ""
	}
	name = strings.TrimSuffix(name, ".git")
	if !slices.Contains(c.hosts(), strings.ToLower(host)) || !repoPath.MatchString(name) || slices.Contains(strings.Split(name, "/"), "..") {
		return ""
	}
	if strings.EqualFold(host, "github.com") && strings.Count(name, "/") != 1 {
		return ""
	}
	return name
}

// hosts are where the roster's names are accounts. Without a roster nobody is anybody, and the
// address may be on either forge.
func (c *Config) hosts() (out []string) {
	if len(c.forges) == 0 || slices.Contains(c.forges, "github") {
		out = append(out, "github.com")
	}
	if len(c.forges) == 0 || slices.Contains(c.forges, "gitlab") {
		u, err := url.Parse(cmp.Or(strings.TrimSpace(os.Getenv("GITLAB_API_BASE")), "https://gitlab.com"))
		if err == nil && u.Scheme == "https" && u.Port() == "" && u.User == nil {
			out = append(out, strings.ToLower(u.Hostname()))
		}
	}
	return out
}
