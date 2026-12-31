package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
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
	// A walk stops here. For a command that follows no link that is only a second look
	// at what the command itself passes by; for one that does, the refusal stands.
	maxWalkEntries = 20000
	maxWalkTime    = 400 * time.Millisecond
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
		Walked: map[string]writepolicy.ForgeWalked{}, GitTops: map[string]string{}, Absent: map[string]bool{}, Mints: map[writepolicy.ForgeMint]bool{}, TokenFiles: map[string]bool{}, Repos: map[string]bool{}}
	for _, ps := range [][]string{need.Paths, need.Protected, need.Writes} {
		for _, p := range ps {
			if r, ok := physicalPath(p); ok {
				o.Resolved[p] = r
			}
		}
	}
	budget := walkBudget{entries: maxWalkEntries, until: time.Now().Add(maxWalkTime)}
	for _, w := range need.Walks {
		if seen, ok := o.Walked[w.Path]; !ok || w.Follows && !seen.Whole {
			o.Walked[w.Path] = budget.links(w)
		}
	}
	for _, d := range need.GitDirs {
		if top, ok := localCheckout(d); ok {
			o.GitTops[d] = top
		}
	}
	for _, d := range deskkit.CredentialPaths().Dirs {
		if r, ok := physicalPath(d); ok {
			o.TokenDirs = append(o.TokenDirs, r)
		}
	}
	for _, g := range need.Globs {
		if links, ok := globLinks(g); ok {
			o.Globs[g] = links
		}
	}
	for _, p := range need.Absent {
		o.Absent[p] = noModule(p)
	}
	for _, m := range need.Mints {
		o.Mints[m] = mintReusesFrom(need.MintDirs, m)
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

// noModule reports whether nothing is at p, nor, for p.py, a compiled module of that name.
func noModule(p string) bool {
	names := []string{p}
	if stem, py := strings.CutSuffix(p, ".py"); py {
		names = append(names, stem+".pyc", stem+".so", stem+".abi3.so")
	}
	for _, n := range names {
		if _, err := os.Lstat(n); !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

type walkBudget struct {
	entries int
	until   time.Time
}

// links finds the symlinks under w and where they lead. It enters no linked directory
// but the one w names. For a command that follows links, a link that leads nowhere or is
// written relative to its own place leaves the answer incomplete: a copy of it would lead
// somewhere else.
func (b *walkBudget) links(w writepolicy.ForgeWalk) writepolicy.ForgeWalked {
	root, ok := physicalPath(w.Path)
	if !ok {
		return writepolicy.ForgeWalked{}
	}
	out := writepolicy.ForgeWalked{Whole: true}
	stop := errors.New("budget")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if b.entries--; b.entries < 0 || b.entries%256 == 0 && time.Now().After(b.until) {
			b.entries = 0
			return stop
		}
		if err != nil {
			if !os.IsNotExist(err) {
				out.Whole = false
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), "-") || strings.ContainsAny(d.Name(), " \t\n'\"\\") {
			out.Whole = false // xargs would split the name, or a reader take it for a flag
		}
		if d.Type()&os.ModeSymlink == 0 {
			return nil
		}
		if to, err := os.Readlink(p); err != nil || !filepath.IsAbs(to) {
			out.Whole = false
		}
		if r, ok := physicalPath(p); ok {
			out.Links = append(out.Links, r)
		} else {
			out.Whole = false
		}
		return nil
	})
	if err != nil {
		out.Whole = false
	}
	return out
}

// localCheckout returns the physical top of the checkout git would use at dir, when every
// object is on disk. A partial clone fetches what is missing as it is read, and the fetch
// can ask git's credential helper for the login. Where there is no checkout git stops, and
// dir answers for itself.
func localCheckout(dir string) (string, bool) {
	at, ok := physicalPath(dir)
	if !ok {
		return "", false
	}
	for d := at; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			common, err := gitcore.CommonDir(d)
			if err != nil {
				return "", false
			}
			b, err := os.ReadFile(filepath.Join(common, "config"))
			low := strings.ToLower(string(b))
			return d, err == nil && !strings.Contains(low, "promisor") && !strings.Contains(low, "partialclone")
		} else if !os.IsNotExist(err) {
			return "", false
		}
		if _, err := os.Lstat(filepath.Join(d, "HEAD")); err == nil {
			return "", false // a repository with no working tree
		}
		if d == filepath.Dir(d) {
			return at, true
		}
	}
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
		if err != nil || strings.HasPrefix(filepath.Base(m), "-") {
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
	hosts := ""
	if d := os.Getenv("GH_CONFIG_DIR"); d != "" {
		hosts = filepath.Join(d, "hosts.yml")
	} else if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		hosts = filepath.Join(x, "gh/hosts.yml")
	} else if home, err := os.UserHomeDir(); err == nil {
		hosts = filepath.Join(home, ".config/gh/hosts.yml")
	} else {
		return false
	}
	b, err := os.ReadFile(hosts)
	if err != nil {
		return os.IsNotExist(err)
	}
	var names []string
	for l := range strings.Lines(string(b)) {
		if name, _, ok := strings.Cut(l, ":"); ok && l[0] != ' ' && l[0] != '\t' && l[0] != '#' {
			names = append(names, strings.Trim(name, `"'`))
		}
	}
	return len(names) != 1 || names[0] == "github.com"
}

var remoteURLRe = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`(?im)^\s*(?:push)?url\s*=\s*"?(\S+)`) })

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
	if strings.Contains(strings.ToLower(string(b)), "insteadof") {
		return false // the address git and gh use is not the one written here
	}
	for _, m := range remoteURLRe().FindAllStringSubmatch(string(b), -1) {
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

var mintedNameRe = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^([a-z][a-z-]*)-token-[0-9]+$`) })

// mintedTokenFile reports whether f is a token desktoken cached: a private regular
// file of its name for a known role, in its own directory, and not blank. The
// contents are looked at only to see that there are some.
func mintedTokenFile(f string) bool {
	m := mintedNameRe().FindStringSubmatch(filepath.Base(f))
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

// mintReusesFrom asks mintReuses in each directory desktoken may run in: a stop can be
// set for one worktree's run alone. The hook answers one call and exits, so it may move.
func mintReusesFrom(dirs []string, m writepolicy.ForgeMint) bool {
	back, err := os.Getwd()
	if err != nil || len(dirs) == 0 {
		return false
	}
	defer func() { _ = os.Chdir(back) }()
	for _, d := range dirs {
		if os.Chdir(d) != nil || !mintReuses(m) {
			return false
		}
	}
	return true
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
