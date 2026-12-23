package main

import (
	"fmt"
	"net/url"
	"os/exec"
	"regexp"
	"strings"

	"github.com/medici-finance/assay/gitcore"
)

// forgeKind classifies the hosting forge behind a tracking root's `origin`
// remote. statusgen's data model is forge-agnostic, but two surfaces are not:
// the CI half `init` scaffolds, and the dead-claim decay pass, whose change-state
// read is a GraphQL query over the branches on GitHub and the REST v4 merge-request listing on GitLab.
// Both must know which forge they are on so they can scaffold the matching CI
// file and route the read to the client that forge actually answers (#349, #1111).
type forgeKind int

const (
	// forgeUnknown is the honest default when the remote cannot be read or its
	// host matches neither known forge (a self-hosted host that names neither
	// "github" nor "gitlab", or no remote at all). It is NOT rounded to GitHub:
	// callers keep their pre-forge behaviour on unknown (init scaffolds the
	// historical GitHub half; decay still attempts `gh` and degrades loudly),
	// because "could not tell" is not "confirmed not GitHub".
	forgeUnknown forgeKind = iota
	forgeGitHub
	forgeGitLab
)

func (f forgeKind) String() string {
	switch f {
	case forgeGitHub:
		return "github"
	case forgeGitLab:
		return "gitlab"
	default:
		return "unknown"
	}
}

// parseForgeFlag maps a `--forge` flag value to a forgeKind, rejecting anything
// but the two forges statusgen can scaffold. An empty string means "not given"
// and resolves to forgeUnknown so detection takes over.
func parseForgeFlag(s string) (forgeKind, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return forgeUnknown, nil
	case "github":
		return forgeGitHub, nil
	case "gitlab":
		return forgeGitLab, nil
	default:
		return forgeUnknown, fmt.Errorf("unknown --forge %q: expected github or gitlab", s)
	}
}

// urlPort is the optional port that ends the authority of a `scheme://` address.
var urlPort = regexp.MustCompile(`:[0-9]*$`)

// readRemote splits a git remote address, in the scp-like SSH form
// (`git@host:owner/repo.git`) or a URL form (`https://host/…`, `ssh://git@host/…`), into its
// lowercased host and its path. ok is false for a local path and for an address whose user,
// host and path are not plain by gitcore's rules (SCPHost, PlainSSHPath, PlainURLAuthority);
// the caller must then name neither a host nor a repository.
func readRemote(raw string) (host, path string, ok bool) {
	s := strings.TrimSpace(raw)
	scheme, rest, isURL := strings.Cut(s, "://")
	if !isURL {
		authority, path, colon := strings.Cut(s, ":")
		host, ok = gitcore.SCPHost(authority)
		if !ok || !colon || !gitcore.PlainSSHPath(path) {
			return "", "", false
		}
		return strings.ToLower(host), path, true
	}
	u, err := url.Parse(s)
	authority, tail, _ := strings.Cut(rest, "/")
	if err != nil || u.Hostname() == "" || !gitcore.PlainURLAuthority(scheme, authority) {
		return "", "", false
	}
	// An http(s) user part may hold an encoded credential; any other scheme gets the scp rule.
	if u.Scheme != "https" && u.Scheme != "http" {
		if _, ok := gitcore.SCPHost(urlPort.ReplaceAllString(authority, "")); !ok || !gitcore.PlainSSHPath(tail) {
			return "", "", false
		}
	}
	return strings.ToLower(u.Hostname()), u.Path, true
}

// remoteHost is the host readRemote finds in a git remote address, or "".
func remoteHost(raw string) string {
	host, _, _ := readRemote(raw)
	return host
}

// classifyForgeHost maps a remote HOST to a forgeKind. It matches on the host's
// dotted labels, never a substring of the whole URL — so a GitHub repo literally
// named "gitlab-migration" is not misread as GitLab. A host whose labels include
// "github" (github.com, github.example.com, a GHE host that carries the word) is
// GitHub; likewise "gitlab"; anything else is unknown.
func classifyForgeHost(host string) forgeKind {
	if host == "" {
		return forgeUnknown
	}
	for _, label := range strings.Split(host, ".") {
		switch label {
		case "github":
			return forgeGitHub
		case "gitlab":
			return forgeGitLab
		}
	}
	return forgeUnknown
}

// classifyForgeURL is the pure URL→forge classifier, split out so it can be
// tested without a git checkout.
func classifyForgeURL(raw string) forgeKind {
	return classifyForgeHost(remoteHost(raw))
}

// remoteOriginURL returns the `origin` remote URL for the repo rooted at root.
// A package-level var so tests substitute a fake without a git checkout, matching
// the listRemoteBranches / listMergedClosedBranches injection pattern.
var remoteOriginURL = func(root string) (string, error) {
	out, err := gitRemoteOriginURLs(root)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// gitRemoteOriginURLs is the one native `git remote get-url` launch for the `origin` remote. flags
// are the get-url options (none: the fetch URL; "--push", "--all": every push destination), so a
// second reader of the same remote shares this launch and adds no Git spawn site of its own.
func gitRemoteOriginURLs(root string, flags ...string) ([]byte, error) {
	args := append([]string{"-C", root, "remote", "get-url"}, flags...)
	return exec.Command("git", append(args, "origin")...).Output()
}

// detectForge classifies the forge behind root's `origin` remote. It returns
// forgeUnknown (never an error) when the remote cannot be read — a tracking root
// with no origin, a non-git directory, or git absent — so callers get a
// three-state answer (github / gitlab / unknown) and never a hard failure over a
// missing remote.
func detectForge(root string) forgeKind {
	raw, err := remoteOriginURL(root)
	if err != nil {
		return forgeUnknown
	}
	return classifyForgeURL(raw)
}

// detectForgeForScaffold is detectForge with the extra fact `init` needs to split
// the two forgeUnknown cases apart: whether an origin remote was READABLE at all,
// plus the raw host (for the message that says why).
//
// The split matters because forge-neutral/01's resolution contract makes refusal —
// not a GitHub default — the only fallback for an unresolvable forge (its Verify
// row 5: a repo whose remote names neither forge yields Unverifiable, never a
// GitHub backend). So a remote whose host names NEITHER forge (remotePresent true)
// is that unresolved case, and `init` writes NO CI half rather than guessing GitHub
// (#349). A tree with no origin remote at all / an unreadable one (remotePresent
// false) is the pre-origin bootstrap case, where the historical GitHub fallback is
// kept so a freshly `git init`'d tree still scaffolds a runnable half.
func detectForgeForScaffold(root string) (forge forgeKind, remotePresent bool, host string) {
	raw, err := remoteOriginURL(root)
	if err != nil {
		return forgeUnknown, false, ""
	}
	return classifyForgeURL(raw), true, remoteHost(raw)
}
