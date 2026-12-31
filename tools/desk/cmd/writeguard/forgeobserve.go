package main

import (
	"bytes"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/medici-finance/assay/deskcore/writepolicy"
	"github.com/medici-finance/assay/gitcore"
	"github.com/medici-finance/assay/tools/desk/internal/credential"
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// This file answers what the core cannot know when it clears a credential refusal
// (writepolicy.ForgeClearing): where the files a call opens really are, whether
// desktoken has a usable token on disk, and whether a named token file is one of
// its own. It decides nothing, and it runs only for a call that would otherwise be
// refused, so an ordinary call pays nothing for it. Every answer is positive: what
// cannot be read is left out, and the refusal stands.

const (
	maxGlobMatches = 512
	// mintMargin keeps a token that is about to be renewed from counting: the mint
	// that renews it can fail.
	mintMargin = 5 * time.Minute
)

// forgeCleared reports whether a call the credential rule refuses is one of the
// core's cleared shapes, with every need of that shape observed here.
func forgeCleared(call *classifiedCall) bool {
	need, ok := call.cl.ForgeClearing()
	if !ok {
		return false
	}
	return call.cl.ForgeCleared(observeForge(need))
}

func observeForge(need writepolicy.ForgeNeeds) writepolicy.ForgeObservation {
	o := writepolicy.ForgeObservation{Resolved: map[string]string{}, Globs: map[string][]string{},
		Absent: map[string]bool{}, Mints: map[writepolicy.ForgeMint]bool{}, TokenFiles: map[string]bool{}, Repos: map[string]bool{}}
	for _, p := range append(append([]string(nil), need.Paths...), need.Protected...) {
		if r, ok := physicalPath(p); ok {
			o.Resolved[p] = r
		}
	}
	for _, g := range need.Globs {
		if links, ok := globLinks(g); ok {
			o.Globs[g] = links
		}
	}
	for _, p := range need.Absent {
		if _, err := os.Lstat(p); os.IsNotExist(err) {
			o.Absent[p] = true
		}
	}
	for _, m := range need.Mints {
		o.Mints[m] = mintReuses(m)
	}
	o.GhHost = need.Gh && ghDefaultsToGitHub()
	for _, d := range need.Repos {
		o.Repos[d] = githubRemotes(d)
	}
	for _, f := range need.TokenFiles {
		o.TokenFiles[f] = mintedTokenFile(f)
	}
	// The account's own home, when HOME has been pointed at a cell's.
	if u, err := user.Current(); err == nil && filepath.IsAbs(u.HomeDir) {
		for _, s := range []string{".config/gh", ".netrc", ".git-credentials", ".config/git/credentials", "Library/Keychains", ".local/share/keyrings"} {
			o.Protected = append(o.Protected, filepath.Join(u.HomeDir, s))
		}
	}
	return o
}

// physicalPath follows p from the root one component at a time, as the kernel does:
// `..` leaves the directory a symlink led to, not the one that held the symlink. A
// part that does not exist stays as written.
func physicalPath(p string) (string, bool) {
	if !filepath.IsAbs(p) {
		return "", false
	}
	cur := string(filepath.Separator)
	for _, part := range strings.Split(p, string(filepath.Separator)) {
		switch part {
		case "", ".":
			continue
		case "..":
			cur = filepath.Dir(cur)
			continue
		}
		next := filepath.Join(cur, part)
		r, err := filepath.EvalSymlinks(next)
		if err == nil {
			cur = r
			continue
		}
		if fi, lerr := os.Lstat(next); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			return "", false // a link that leads nowhere, or in a circle
		}
		cur = next
	}
	return cur, true
}

// globLinks returns where the symlinks among a pattern's matches lead.
func globLinks(pattern string) ([]string, bool) {
	matches, err := filepath.Glob(pattern)
	if err != nil || len(matches) > maxGlobMatches {
		return nil, false
	}
	links := []string{}
	for _, m := range matches {
		fi, err := os.Lstat(m)
		if err != nil {
			return nil, false
		}
		if fi.Mode()&os.ModeSymlink == 0 {
			continue
		}
		r, ok := physicalPath(m)
		if !ok {
			return nil, false
		}
		links = append(links, r)
	}
	return links, true
}

// ghDefaultsToGitHub reports whether gh, told no host, goes to github.com. With one
// login stored it goes to that login's host instead. Only the host names of gh's login
// file are looked at: the lines that start at the margin.
func ghDefaultsToGitHub() bool {
	dir := os.Getenv("GH_CONFIG_DIR")
	if dir == "" {
		if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
			dir = filepath.Join(x, "gh")
		} else if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, ".config", "gh")
		} else {
			return false
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, "hosts.yml"))
	if err != nil {
		return os.IsNotExist(err)
	}
	var hosts []string
	for l := range strings.Lines(string(b)) {
		if name, _, ok := strings.Cut(l, ":"); ok && l[0] != ' ' && l[0] != '\t' && l[0] != '#' {
			hosts = append(hosts, strings.Trim(name, `"'`))
		}
	}
	return len(hosts) != 1 || hosts[0] == "github.com"
}

var remoteURLRe = regexp.MustCompile(`(?im)^\s*(?:push)?url\s*=\s*"?(\S+)`)

// githubRemotes reports whether every remote of the checkout at dir is on github.com or
// is a local path. gh takes its host from them when no repository is named.
func githubRemotes(dir string) bool {
	common, err := gitcore.CommonDir(dir)
	if err != nil {
		return false // gh would stop here too, with no remote to go by
	}
	b, err := os.ReadFile(filepath.Join(common, "config"))
	if err != nil {
		return false
	}
	for _, m := range remoteURLRe.FindAllStringSubmatch(string(b), -1) {
		u := strings.ToLower(m[1])
		if i := strings.Index(u, "://"); i >= 0 {
			u = u[i+3:]
		} else if !strings.Contains(strings.SplitN(u, "/", 2)[0], ":") {
			continue
		}
		u = u[strings.LastIndexByte(strings.SplitN(u, "/", 2)[0], '@')+1:]
		if !strings.HasPrefix(u, "github.com/") && !strings.HasPrefix(u, "github.com:") {
			return false
		}
	}
	return true
}

var mintedNameRe = regexp.MustCompile(`^([a-z][a-z-]*)-token-[0-9]+$`)

// mintedTokenFile reports whether f is a token desktoken cached: a private regular
// file of its name for a known role, in its own directory, and not blank. The
// contents are looked at only to see that there are some.
func mintedTokenFile(f string) bool {
	m := mintedNameRe.FindStringSubmatch(filepath.Base(f))
	if m == nil || !credential.KnownRole(m[1]) {
		return false
	}
	ours := false
	for _, d := range deskkit.CredentialPaths().Dirs {
		ours = ours || filepath.Clean(d) == filepath.Dir(filepath.Clean(f))
	}
	fi, err := os.Lstat(f)
	if !ours || err != nil || !fi.Mode().IsRegular() || fi.Size() > 1<<14 {
		return false
	}
	b, err := os.ReadFile(f)
	return err == nil && len(bytes.TrimSpace(b)) > 0
}

// mintReuses reports whether `desktoken <role> [--repo o/n]` would hand back a token
// already on disk: no network, no key, nothing left to fail. It asks the provider's
// own question (credential.ProbeCachedInstallID) and refuses when the run would take
// any other way.
func mintReuses(m writepolicy.ForgeMint) bool {
	if deskkit.WouldStop() {
		return false // desktoken refuses while the kill switch is on
	}
	if _, _, err := deskkit.RequireLoopRole("desktoken "+m.Role, m.Role); err != nil {
		return false
	}
	req, err := deskkit.GitHubCredentialRequest(m.Role)
	if err != nil || req.InstallID != "" || req.TokenPath != "" {
		return false
	}
	owner, _, _ := strings.Cut(m.Repo, "/")
	if m.Repo == "" {
		for _, r := range deskkit.AllowedRepos() {
			o, _, _ := strings.Cut(r, "/")
			if owner != "" && o != owner {
				return false
			}
			owner = o
		}
	}
	if owner == "" {
		return false
	}
	id, ok := credential.ProbeCachedInstallID(req.Paths, time.Now().Add(mintMargin), m.Role, req.AppName, owner)
	if !ok {
		return false
	}
	for _, d := range req.Paths.Dirs {
		if mintedTokenFile(filepath.Join(d, m.Role+"-token-"+id)) {
			return true
		}
	}
	return false
}
