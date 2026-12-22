package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// This file is the one reader of an `origin` address for a caller that compares it with a
// repository name: originPathOn, its owner/name form originRepoOn, and forgeOriginRepo for the
// host the roster names. The whole address is read (scheme, host, port, path), so a caller
// names the host it expects and gets the repository, or "". shownOrigin is the one form an
// address may be printed in.

// originPathRe is a repository path: two or more plain segments (a GitLab project can sit
// below nested groups).
var originPathRe = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)+$`)

// originPathOn returns the repository path raw names on host, without a `.git` suffix. It
// reads `https://` and `ssh://` addresses on the scheme's default port (written out or not)
// and the scp-style `[user@]host:path` form. Any other host (an SSH host alias included),
// port, scheme or form returns "".
func originPathOn(raw, host string) string {
	raw = strings.TrimSpace(raw)
	if host == "" {
		return ""
	}
	var authority, path, got string
	if scheme, rest, isURL := strings.Cut(raw, "://"); isURL {
		port := map[string]string{"https": "443", "ssh": "22"}[scheme]
		authority, path, _ = strings.Cut(rest, "/")
		// The part before the path is a plain user, host and port, or the address is not read.
		if port == "" || strings.ContainsAny(authority, "?#") ||
			scheme == "ssh" && (strings.Contains(authority, "%") || strings.Count(authority, "@") > 1) {
			return ""
		}
		u, err := url.Parse(raw)
		if err != nil || u.Port() != "" && u.Port() != port {
			return ""
		}
		got = u.Hostname()
	} else {
		authority, path, _ = strings.Cut(raw, ":")
		// A slash before the first colon is a local path to git.
		if strings.ContainsAny(authority, `/\`) || strings.Count(authority, "@") > 1 {
			return ""
		}
		got = authority[strings.Index(authority, "@")+1:]
	}
	path = strings.TrimSuffix(path, ".git")
	if !strings.EqualFold(got, host) || !originPathRe.MatchString(path) {
		return ""
	}
	for _, seg := range strings.Split(path, "/") {
		if seg == "." || seg == ".." {
			return ""
		}
	}
	return path
}

// originRepoOn is originPathOn for a caller that needs exactly owner/name.
func originRepoOn(raw, host string) string {
	repo := originPathOn(raw, host)
	if !repoFrontmatterRe.MatchString(repo) {
		return ""
	}
	return repo
}

// forgeOriginRepo is originRepoOn the configured forge's own host (rosterForgeHost), for a
// caller that matches the remote against a roster entry.
func forgeOriginRepo(raw string) string {
	return originRepoOn(raw, rosterForgeHost())
}

// rosterForgeHost is the one host the roster's owner/name entries are read on: the
// configured GitLab host when the roster binds the review identity to GitLab, else
// github.com. "" when the roster names a forge this build does not know, or the GitLab
// host cannot be read.
func rosterForgeHost() string {
	id := modelReviewer()
	switch {
	case id.Unresolved != "":
		return ""
	case id.Forge == forgeGitLab:
		return gitlabRulingHost()
	}
	return "github.com"
}

// originPushDests returns every address `git push origin` in root would send to.
func originPushDests(root string) ([]string, error) {
	out, err := gitRemoteOriginURLs(root, "--push", "--all")
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(out)), nil
}

// shownOrigin renders an origin address for a message: scheme, host, port and path only. An
// address those parts cannot be told apart in is described, never quoted.
func shownOrigin(raw string) string {
	const unread = "an address in a form this check does not read"
	raw = strings.TrimSpace(raw)
	var shown string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return unread
		}
		shown = u.Scheme + "://" + u.Host + u.EscapedPath()
	} else {
		authority, path, ok := strings.Cut(raw, ":")
		if !ok || strings.ContainsAny(authority, `/\`) {
			return "a local path"
		}
		shown = authority[strings.LastIndex(authority, "@")+1:] + ":" + path
	}
	if strings.ContainsAny(shown, "@?#%") {
		return unread
	}
	return strconv.Quote(shown)
}

// plainOriginHint says which origin addresses a refused reader accepts on host.
func plainOriginHint(host string) string {
	if host == "" {
		return "the roster's forge host could not be read"
	}
	return fmt.Sprintf("origin must be the repository's plain https or ssh address on %s", host)
}
