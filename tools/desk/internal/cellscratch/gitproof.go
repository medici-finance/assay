package cellscratch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// This file judges the Git data of a desk that died. A crash is no handoff, so a work
// entry that holds a repository may be removed only when everything in it is provably
// elsewhere: nothing uncommitted, no stash, and every commit known to have come from, or
// gone to, a server.
//
// The two sides are collected without looking at each other. repoTips is everything a
// removal would drop: what any ref, reflog row, linked worktree or pseudo-ref names.
// serverEvidence is only what Git, or deskgit, wrote down at the moment a server took
// part, with that server's address. There is no third class: a ref is not excused for
// its kind, and a tracking ref is a claim like any other. So a way of making or
// importing a commit that nobody thought of keeps the repository.
//
// What was not looked at keeps the repository too, and is named. gitContents admits a file
// of a Git directory only if Git puts it there and it is judged, or known to hold no work;
// storedWork takes every commit and tag object in the store for a claim, also one nothing
// names any more; and a worktree counts as judged only if it was.

// GitProofLimit bounds the Git work of judging one repository.
var GitProofLimit = 2 * time.Minute

const (
	gitProofOutput = 64 << 20 // bytes read from one Git command
	gitProofRepos  = 64       // repositories judged inside one entry
	gitMetaLimit   = 16 << 20 // bytes read from one metadata file
)

// errKeep is a finding that keeps a repository; its text goes into the report.
type errKeep string

func (e errKeep) Error() string { return string(e) }

func keepf(format string, a ...any) error { return errKeep(fmt.Sprintf(format, a...)) }

// gitJudge judges the Git-holding entries of one task.
type gitJudge struct {
	s       *Store
	ignored map[string]int    // files each entry's repositories ignore, for the report
	work    string            // absolute, links resolved: Git answers with resolved paths
	entries map[string]string // the entries judged together, by absolute path
	// redirected: see Store.redirected. Rows that show no real address prove nothing then.
	redirected bool
}

// judgeGit returns why each named work entry must stay; an entry missing from the
// answer may go, unless a repository that stays needs it (useScan). entries are slash paths
// from the scratch root, all inside r's work or work itself. ignored counts, per entry, the files its repositories ignore: they go with
// the entry, so the report says how many.
func (s *Store) judgeGit(r Record, entries []string) (keep map[string]string, ignored map[string]int) {
	keep = map[string]string{}
	base, err := filepath.EvalSymlinks(filepath.Join(s.Path, r.ID, "work"))
	if err != nil {
		for _, e := range entries {
			keep[e] = "could-not-check: " + err.Error()
		}
		return keep, nil
	}
	ctx := s.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	j := &gitJudge{s: s, work: base, ignored: map[string]int{}, entries: map[string]string{}, redirected: s.redirected(ctx, r)}
	for _, e := range entries {
		j.entries[filepath.Join(base, filepath.FromSlash(strings.TrimPrefix(e, r.ID+"/work")))] = e
	}
	for _, e := range entries {
		if err := j.entry(r.ID+"/work", e); err != nil && !s.finishing(r.ID, e) {
			keep[e] = proofReason(err)
		}
	}
	return keep, j.ignored
}

func proofReason(err error) string {
	var known errKeep
	if errors.As(err, &known) {
		return string(known)
	}
	return "could-not-check its Git data: " + err.Error()
}

// inside reports that p is dir or lies under it.
func inside(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

// entry finds and judges every repository inside one work entry. Finding them reads
// directory names through the confined root and follows no link.
func (j *gitJudge) entry(work, name string) error {
	abs := func(p string) string {
		return filepath.Join(j.work, filepath.FromSlash(strings.TrimPrefix(p, work)))
	}
	// The first finding keeps the entry; the rest is still read for what it uses.
	var trees []string
	bare := map[string]bool{}
	judged := map[string]bool{} // the same, as Git names them
	var keep error
	err := deskkit.PagedWalkDir(j.s.root.FS(), name, j.s.inventoryLimit(), j.s.stopped, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := j.s.stopped(); err != nil {
			return err
		}
		if foreignRepo(d.Name()) {
			return keepf("it holds a repository that is not Git's (%s)", d.Name())
		}
		if metadataPath(d.Name()) {
			if d.Name() != ".git" || !d.IsDir() && !d.Type().IsRegular() {
				return keepf("it holds Git metadata under an unusual name (%s)", d.Name())
			}
			if trees = append(trees, path.Dir(p)); len(trees) > gitProofRepos {
				return keepf("it holds more than %d repositories", gitProofRepos)
			}
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		marked, err := j.s.gitMarker(p, d.Name())
		if err != nil || !marked {
			return err
		}
		if trees = append(trees, path.Dir(p)); len(trees) > gitProofRepos {
			return keepf("it holds more than %d repositories", gitProofRepos)
		}
		bare[path.Dir(p)] = true
		return nil
	})
	if err != nil {
		return err
	}
	if len(trees) == 0 && keep == nil {
		return keepf("its Git data changed while it was read")
	}
	for _, tree := range trees {
		judged[resolved(abs(tree))] = true
	}
	for _, tree := range trees {
		if err := j.tree(name, abs(name), abs(tree), bare[tree], judged); err != nil && keep == nil {
			keep = err
		}
	}
	return keep
}

// tree judges the repository whose working tree is top, or that is top itself when it is
// bare. dir is the entry it lies in, and judged are the trees found in that entry.
func (j *gitJudge) tree(entry, dir, top string, bare bool, judged map[string]bool) error {
	parent := j.s.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, GitProofLimit)
	defer cancel()
	gitDir, common, err := gitPaths(ctx, top, bare)
	if err != nil {
		return err
	}
	linked := !samePath(gitDir, common)
	lenders, err := borrows(common)
	if err != nil {
		return err
	}
	config, err := readConfig(ctx, top)
	if err != nil {
		return err
	}
	if !bare {
		ignored, err := cleanTree(ctx, top, gitDir, common)
		if err != nil {
			return err
		}
		j.ignored[entry] += ignored
	}
	admins, err := worktreeAdmins(common)
	if err != nil {
		return err
	}
	within := ""
	if linked { // the rest of its Git data stays behind in its repository
		within = "worktrees/" + filepath.Base(gitDir) + "/"
	}
	hooks, err := gitContents(gitDir, within, bare)
	if err != nil {
		return err
	}
	j.ignored[entry] += hooks
	tips, others, err := repoTips(ctx, top, gitDir, common, admins, linked, func(tree string) error {
		at := resolved(tree)
		if judged[at] {
			return nil // as a tree of this entry
		}
		if other := j.entryOf(at); other != "" && other != entry {
			return nil // judged with its own entry; if that stays, so does this one (useScan)
		}
		if inside(j.work, at) {
			return keepf("one of its worktrees in this task was not judged")
		}
		return keepf("a linked worktree outside this task still uses it")
	})
	if err != nil {
		return err
	}
	left := findings{tips: tips, others: others}
	if !linked {
		if left.stored, left.storedTags, err = storedWork(ctx, top); err != nil {
			return err
		}
	}
	if err := left.prove(ctx, top, serverEvidence(common, admins, config, j.redirected), true); err != nil || left.none() {
		return err
	}
	// A clone of a local repository proves nothing by itself. The local repository may,
	// if it still exists outside this entry, by the same evidence of its own.
	for _, source := range config.local {
		if !filepath.IsAbs(source) || inside(dir, resolved(source)) {
			continue
		}
		if j.stays(resolved(source)) {
			left.keptBy(ctx, source)
		}
		proofs, err := sourceEvidence(ctx, source, j.redirected)
		if err != nil || len(proofs) == 0 {
			if left.none() {
				return nil
			}
			continue
		}
		_ = left.prove(ctx, source, proofs, false) // what it cannot answer stays unproved
		if left.none() {
			return nil
		}
	}
	for _, lender := range lenders {
		if j.stays(lender) && filepath.Base(lender) == "objects" {
			left.keptBy(ctx, filepath.Dir(lender)) // borrowed, so it stays where it is
		}
	}
	if left.none() {
		return nil
	}
	// Only a person's explicit command asks a server.
	asked := ""
	if j.s.servers != nil {
		for _, address := range config.addresses() {
			has, err := j.s.servers.has(ctx, address)
			if err != nil {
				asked = "; its server could not be asked: " + err.Error()
				continue
			}
			asked = "; its server was asked and does not show it"
			if err := left.prove(ctx, top, has, true); err != nil {
				return err
			}
			if left.none() {
				return nil
			}
		}
		if asked == "" {
			asked = "; it names no server to ask"
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return left.reason(asked)
}

// stays reports that no sweep of this scratch root takes the repository at path.
func (j *gitJudge) stays(path string) bool { return !inside(resolved(j.s.Path), path) }

// entryOf is the judged entry path lies in, "" if it lies in none.
func (j *gitJudge) entryOf(path string) string {
	for at, entry := range j.entries {
		if inside(at, path) {
			return entry
		}
	}
	return ""
}

// findings is what a removal would drop and nothing has proved to be on a server yet.
type findings struct {
	tips   []string
	others []otherRef
	// stored are the commits, and storedTags the tag objects, of the object store, named by
	// something or not.
	stored, storedTags []string
}

func (f *findings) none() bool {
	return len(f.tips) == 0 && len(f.others) == 0 && len(f.stored) == 0 && len(f.storedTags) == 0
}

// keptBy drops what nothing names here and another repository on this machine still has:
// removing this copy loses nothing. What is named needs more than a copy, for it was work.
func (f *findings) keptBy(ctx context.Context, repo string) {
	for _, list := range []*[]string{&f.stored, &f.storedTags} {
		if len(*list) == 0 {
			continue
		}
		types, err := objectTypes(ctx, repo, *list)
		if err != nil {
			return
		}
		*list = slices.DeleteFunc(*list, func(sha string) bool { return types[sha] != "" && types[sha] != "missing" })
	}
}

// prove drops what proofs cover: commits by ancestry in repository top, and an object
// without ancestry, such as an annotated tag, only by itself. That the commit under a
// tag is saved says nothing about the tag's own text.
func (f *findings) prove(ctx context.Context, top string, proofs map[string]bool, missingOK bool) error {
	f.others = slices.DeleteFunc(f.others, func(o otherRef) bool { return proofs[o.sha] })
	f.storedTags = slices.DeleteFunc(f.storedTags, func(sha string) bool { return proofs[sha] })
	for _, list := range []*[]string{&f.tips, &f.stored} {
		if len(*list) == 0 {
			continue
		}
		left, err := absent(ctx, top, *list, proofs, missingOK)
		if err != nil {
			return err
		}
		*list = left
	}
	return nil
}

func (f *findings) reason(asked string) error {
	if len(f.others) > 0 {
		return keepf("%s is not known to have come from a server (%d such)%s", f.others[0].ref, len(f.others), asked)
	}
	if len(f.tips) > 0 {
		return keepf("commit %.12s is not known to have come from a server (%d such)%s", f.tips[0], len(f.tips), asked)
	}
	loose := slices.Concat(f.stored, f.storedTags)
	return keepf("commit or tag %.12s, which nothing names any more, is not known to have come from a server (%d such)%s", loose[0], len(loose), asked)
}

// gitPaths returns the Git directory and the shared one of the repository at top, after
// checking that it is of the expected kind and that top is really its root.
func gitPaths(ctx context.Context, top string, bare bool) (gitDir, common string, err error) {
	args := []string{"rev-parse", "--path-format=absolute", "--is-bare-repository", "--absolute-git-dir", "--git-common-dir"}
	if !bare {
		args = append(args, "--show-toplevel")
	}
	out, err := proofGit(ctx, top, nil, args...)
	if err != nil {
		return "", "", err
	}
	rows := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	odd := keepf("its Git layout is not one that can be judged")
	if len(rows) != len(args)-2 || (rows[0] == "true") != bare {
		return "", "", odd
	}
	gitDir, common = rows[1], rows[2]
	switch {
	case bare:
		if !samePath(gitDir, top) || !samePath(common, top) {
			return "", "", odd
		}
	case !samePath(rows[3], top):
		return "", "", odd
	case samePath(gitDir, common) && resolved(gitDir) != filepath.Join(top, ".git"):
		return "", "", keepf("its Git directory lies outside it")
	}
	return gitDir, common, nil
}

// sourceEvidence is serverEvidence for another repository on this machine.
func sourceEvidence(ctx context.Context, source string, redirected bool) (map[string]bool, error) {
	config, err := readConfig(ctx, source)
	if err != nil {
		return nil, err
	}
	out, err := proofGit(ctx, source, nil, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	common := strings.TrimSuffix(string(out), "\n")
	admins, err := worktreeAdmins(common)
	if err != nil {
		return nil, err
	}
	return serverEvidence(common, admins, config, redirected), nil
}

func resolved(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

func samePath(a, b string) bool {
	x, errX := os.Stat(a)
	y, errY := os.Stat(b)
	return errX == nil && errY == nil && os.SameFile(x, y)
}

// proofGit runs one local Git read. Nothing in the repository or the caller's
// environment can make it start another program, reach the network, prompt, take a lock
// or read configuration from outside the repository; readConfig refuses the rest. A warning is
// an error: Git passes over a directory it cannot open or a broken ref with one, and exit 0.
func proofGit(ctx context.Context, top string, stdin []byte, args ...string) ([]byte, error) {
	pinned := []string{"--no-pager", "--no-replace-objects"}
	for _, kv := range []string{
		"core.fsmonitor=false", "core.untrackedCache=false", "core.hooksPath=" + os.DevNull,
		"core.excludesFile=" + os.DevNull, "core.attributesFile=" + os.DevNull,
		"core.checkStat=default", "core.trustctime=true", "core.alternateRefsCommand=",
		"core.askPass=", "credential.helper=", "protocol.allow=never", "log.showSignature=false",
		"gc.auto=0", "maintenance.auto=false", "color.ui=false",
		"advice.graftFileDeprecated=false", // or GIT_GRAFT_FILE below makes each read warn
	} {
		pinned = append(pinned, "-c", kv)
	}
	cmd := sourceGitCmd(ctx, top, append(pinned, args...)...)
	cmd.Env = append(cmd.Env, "GIT_CEILING_DIRECTORIES="+filepath.Dir(top), "GIT_OPTIONAL_LOCKS=0",
		"GIT_NO_LAZY_FETCH=1", "GIT_NO_REPLACE_OBJECTS=1", "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=",
		"GIT_ALLOW_PROTOCOL=", "GIT_ATTR_NOSYSTEM=1", "GIT_GRAFT_FILE="+os.DevNull, "LC_ALL=C")
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdin = bytes.NewReader(stdin)
	var stdout, stderr proofBuffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	verb := args[slices.IndexFunc(args, func(a string) bool { return !strings.HasPrefix(a, "-") })]
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("git %s: %w", verb, ctx.Err())
		}
		first, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		return nil, fmt.Errorf("git %s: %w: %s", verb, err, first)
	}
	if first, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n"); stderr.Len() > 0 {
		return nil, fmt.Errorf("git %s: a warning: %s", verb, first)
	}
	return stdout.Bytes(), nil
}

type proofBuffer struct{ bytes.Buffer }

func (b *proofBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > gitProofOutput {
		return 0, errors.New("git output is too large to judge")
	}
	return b.Buffer.Write(p)
}

// repoConfig is what the judgement needs from a repository's effective configuration.
type repoConfig struct {
	remotes  map[string]string // remotes with one address, on a server, for fetch and push
	local    []string          // paths of remotes that are local repositories
	plain    bool              // every remote is one of remotes
	included bool              // it includes other files, whose age says nothing about it
	rewrites bool              // it rewrites addresses
}

// addresses lists the servers the repository is configured to use.
func (c repoConfig) addresses() []string {
	seen := map[string]bool{}
	for _, a := range c.remotes {
		seen[a] = true
	}
	return sortedKeys(seen)
}

// readConfig reads the repository's own configuration, included files too, and keeps a
// repository whose settings would run a program during the reads below or make them
// answer for something else. `git config` itself runs nothing.
func readConfig(ctx context.Context, top string) (repoConfig, error) {
	var c repoConfig
	out, err := proofGit(ctx, top, nil, "config", "--null", "--list", "--includes")
	if err != nil {
		return c, err
	}
	urls, pushed := map[string][]string{}, map[string]bool{}
	for _, row := range strings.Split(string(out), "\x00") {
		key, value, _ := strings.Cut(row, "\n")
		section, last := key, ""
		if i := strings.LastIndexByte(key, '.'); i >= 0 {
			section, last = key[:i], key[i+1:]
		}
		switch {
		case strings.HasPrefix(section, "filter."):
			return c, keepf("its configuration names a content filter")
		case key == "core.worktree" || key == "extensions.refstorage" && value != "files":
			return c, keepf("its Git layout is not one that can be judged")
		case strings.HasPrefix(section, "url.") && !onServer(strings.TrimPrefix(section, "url.")):
			return c, keepf("its configuration rewrites remote addresses to a local path")
		case strings.HasPrefix(section, "url."), strings.HasPrefix(section, "remote.") && last == "vcs":
			c.rewrites = true
		case section == "include" || strings.HasPrefix(section, "includeif."):
			c.included = true
		case strings.HasPrefix(section, "remote.") && (last == "url" || last == "pushurl"):
			name := strings.TrimPrefix(section, "remote.")
			urls[name] = append(urls[name], value)
			pushed[name] = pushed[name] || last == "pushurl"
		}
	}
	c.remotes, c.plain = map[string]string{}, true
	for name, all := range urls {
		for _, u := range all {
			if !onServer(u) {
				c.local = append(c.local, strings.TrimPrefix(u, "file://"))
			}
		}
		if len(all) == 1 && !pushed[name] && onServer(all[0]) {
			c.remotes[name] = all[0]
		} else {
			c.plain = false
		}
	}
	slices.Sort(c.local)
	return c, nil
}

var (
	serverHost = regexp.MustCompile(`^(?:[A-Za-z0-9._~-]+@)?([A-Za-z0-9][A-Za-z0-9.-]+)$`)
	localName  = regexp.MustCompile(`^(?:(?:.*\.)?localhost|localhost[46]?(?:\..*)?|ip6-localhost|ip6-loopback)$`)
	numbers    = regexp.MustCompile(`^(?i:0x[0-9a-f]*|[0-9]+)(?:\.(?i:0x[0-9a-f]*|[0-9]+))*\.?$`)
)

// ownAddresses and ownName are what the machine itself says it is called.
var (
	ownAddresses = sync.OnceValue(func() map[netip.Addr]bool {
		own := map[netip.Addr]bool{}
		all, _ := net.InterfaceAddrs()
		for _, a := range all {
			if p, err := netip.ParsePrefix(a.String()); err == nil {
				own[p.Addr().Unmap().WithZone("")] = true
			}
		}
		return own
	})
	ownName = sync.OnceValue(func() string {
		name, _ := os.Hostname()
		return strings.ToLower(strings.TrimSuffix(name, "."))
	})
)

// thisMachine reports that host is a name or number of the machine itself. A number in an
// unusual form, which the system may read as one, counts too, and so does a name that is not
// plain ASCII. Nothing is looked up, so other names for this machine are not noticed.
func thisMachine(host string) bool {
	if at, err := netip.ParseAddr(host); err == nil {
		at = at.Unmap().WithZone("")
		return at.IsLoopback() || at.IsUnspecified() || ownAddresses()[at]
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	short, _, _ := strings.Cut(ownName(), ".")
	return localName.MatchString(host) || numbers.MatchString(host) ||
		host == ownName() || host == short || host == short+".local" ||
		strings.ContainsFunc(host, func(r rune) bool { return r > unicode.MaxASCII })
}

// onServer reports that a Git address names another machine over a protocol known to
// reach one: https, http, ssh or git, or the short host:path form. Everything else is not
// a server: a path, file://, this machine's own name for itself, and every remote
// helper (ext::, fd::), which runs whatever it is given.
func onServer(address string) bool {
	if strings.Contains(address, "::") && !strings.Contains(address, "://[") {
		return false
	}
	if scheme, _, ok := strings.Cut(address, "://"); ok {
		u, err := url.Parse(address)
		return err == nil && slices.Contains([]string{"https", "http", "ssh", "git", "git+ssh", "ssh+git"}, strings.ToLower(scheme)) &&
			u.Hostname() != "" && !thisMachine(u.Hostname())
	}
	host, _, ok := strings.Cut(address, ":")
	m := serverHost.FindStringSubmatch(host)
	return ok && m != nil && !thisMachine(m[1])
}

// cleanTree keeps a working tree with anything uncommitted or untracked, an operation in
// progress, a submodule, or index marks that hide a change from `git status`. Files the
// repository itself ignores are disposable like any other scratch file; they are counted.
func cleanTree(ctx context.Context, top, gitDir, common string) (ignored int, err error) {
	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_LOG", "rebase-merge", "rebase-apply", "sequencer"} {
		if _, err := os.Lstat(filepath.Join(gitDir, name)); err == nil {
			return 0, keepf("a Git operation is in progress (%s)", name)
		} else if !errors.Is(err, os.ErrNotExist) {
			return 0, err
		}
	}
	index, err := proofGit(ctx, top, nil, "ls-files", "-v", "--stage", "-z")
	if err != nil {
		return 0, err
	}
	for _, row := range strings.Split(string(index), "\x00") {
		if row == "" {
			continue
		}
		mark, rest, _ := strings.Cut(row, " ")
		_, name, ok := strings.Cut(rest, "\t")
		switch {
		case !ok:
			return 0, keepf("its index could not be read")
		case strings.HasPrefix(rest, "160000 "):
			return 0, keepf("it has submodules")
		case mark == "S": // left out by a sparse checkout; a file there anyway is unchecked
			if _, err := os.Lstat(filepath.Join(top, filepath.FromSlash(name))); !errors.Is(err, os.ErrNotExist) {
				return 0, keepf("its index hides changes to a file")
			}
		case mark != "H":
			return 0, keepf("it has unmerged files, or its index hides changes")
		}
	}
	status, err := proofGit(ctx, top, nil, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignored=no", "--ignore-submodules=none", "--no-renames")
	if err != nil {
		return 0, err
	}
	if len(status) > 0 {
		return 0, keepf("it has uncommitted or untracked files")
	}
	list, err := proofGit(ctx, top, nil, "ls-files", "--others", "--ignored", "--exclude-standard", "-z")
	return bytes.Count(list, []byte{0}), err
}

// borrows lists the object stores a repository reads from besides its own.
func borrows(common string) (lenders []string, err error) {
	objects := filepath.Join(common, "objects")
	b, err := readMeta(filepath.Join(objects, "info", "alternates"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if !filepath.IsAbs(line) {
			line = filepath.Join(objects, line)
		}
		lenders = append(lenders, resolved(line))
	}
	return lenders, nil
}

func readMeta(p string) ([]byte, error) {
	st, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > gitMetaLimit {
		return nil, keepf("its Git metadata is not in the usual form")
	}
	return os.ReadFile(p)
}

// worktreeAdmins lists the private directories of a repository's linked worktrees.
func worktreeAdmins(common string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(common, "worktrees"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var out []string
	for _, e := range entries {
		out = append(out, filepath.Join(common, "worktrees", e.Name()))
	}
	return out, err
}

// otherRef is a ref whose object is no commit: an annotated tag, or a file.
type otherRef struct{ sha, ref string }

// repoTips lists what a removal would drop: HEAD, every ref of every kind, both sides
// of every reflog row, and what FETCH_HEAD and ORIG_HEAD name, in the repository and in each
// of its linked worktrees. For a linked worktree the shared refs stay behind in its
// repository, so only its private part counts. outside is asked about each linked
// worktree that still exists. Objects that nothing names any more are not found.
func repoTips(ctx context.Context, top, gitDir, common string, admins []string, linked bool, outside func(string) error) (tips []string, others []otherRef, err error) {
	seen := map[string]bool{}
	head, err := proofGit(ctx, top, nil, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err == nil {
		seen[strings.TrimSpace(string(head))] = true
	} else if ref, refErr := proofGit(ctx, top, nil, "symbolic-ref", "--quiet", "HEAD"); refErr != nil {
		return nil, nil, err
	} else if _, refErr = proofGit(ctx, top, nil, "show-ref", "--verify", "--quiet", strings.TrimSpace(string(ref))); !errors.As(refErr, new(*exec.ExitError)) {
		return nil, nil, err // the branch exists and cannot be read, or that could not be told
	} // else no commit yet on this branch
	private := []string{gitDir}
	if !linked {
		private = append([]string{common}, admins...)
		if others, err = refTips(ctx, top, seen); err != nil {
			return nil, nil, err
		}
	}
	for _, dir := range private {
		if err := privateTips(dir, dir != common, seen); err != nil {
			return nil, nil, err
		}
	}
	if !linked {
		for _, admin := range admins {
			if err := worktreeTree(ctx, top, admin, outside); err != nil {
				return nil, nil, err
			}
		}
	}
	return sortedKeys(seen), others, nil
}

func refTips(ctx context.Context, top string, seen map[string]bool) (others []otherRef, err error) {
	refs, err := proofGit(ctx, top, nil, "for-each-ref", "--format=%(objectname) %(objecttype) %(refname)")
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(string(refs)) {
		f := strings.SplitN(strings.TrimSuffix(line, "\n"), " ", 3)
		switch {
		case len(f) != 3:
			return nil, keepf("its refs could not be read")
		case f[2] == "refs/stash":
			return nil, keepf("it has a stash")
		case f[1] == "commit":
			seen[f[0]] = true
		default:
			others = append(others, otherRef{f[0], f[2]})
		}
	}
	return others, nil
}

// privateTips adds what one Git directory names outside its shared refs.
func privateTips(dir string, linked bool, seen map[string]bool) error {
	if linked {
		b, err := readMeta(filepath.Join(dir, "HEAD"))
		if err != nil {
			return err
		}
		if head := strings.TrimSpace(string(b)); objectName.MatchString(head) {
			seen[head] = true
		} else if !strings.HasPrefix(head, "ref: ") {
			return keepf("the HEAD of one of its worktrees could not be read")
		}
		refs, err := filesUnder(filepath.Join(dir, "refs"))
		if err != nil {
			return err
		}
		if len(refs) > 0 {
			return keepf("one of its worktrees has refs of its own")
		}
	}
	logs, err := filesUnder(filepath.Join(dir, "logs"))
	if err != nil {
		return err
	}
	for _, log := range logs {
		rows, err := readReflog(log)
		if err != nil {
			return err
		}
		for _, row := range rows {
			for _, sha := range []string{row.old, row.new} {
				if strings.Trim(sha, "0") != "" {
					seen[sha] = true
				}
			}
		}
	}
	for _, name := range []string{"FETCH_HEAD", "ORIG_HEAD"} {
		b, err := readMeta(filepath.Join(dir, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		for line := range strings.Lines(string(b)) {
			sha, _, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
			if !objectName.MatchString(sha) {
				return keepf("its %s does not read as Git writes it", name)
			}
			seen[sha] = true
		}
	}
	return nil
}

// worktreeTree asks outside about the tree of the linked worktree admin, if it exists
// and is that worktree's, not that of a repository this one was copied from.
func worktreeTree(ctx context.Context, top, admin string, outside func(string) error) error {
	b, err := readMeta(filepath.Join(admin, "gitdir"))
	if err != nil {
		return err
	}
	file := strings.TrimSpace(string(b))
	if !filepath.IsAbs(file) {
		file = filepath.Join(admin, file)
	}
	back, err := readMeta(file)
	if errors.Is(err, os.ErrNotExist) {
		return stagedOnly(ctx, top, admin) // that worktree is gone
	}
	if err != nil {
		return err
	}
	to := strings.TrimSpace(strings.TrimPrefix(string(back), "gitdir:"))
	if !filepath.IsAbs(to) {
		to = filepath.Join(filepath.Dir(file), to)
	}
	if !samePath(to, admin) {
		return stagedOnly(ctx, top, admin)
	}
	return outside(filepath.Dir(file))
}

// stagedOnly keeps a repository when a worktree that is gone left files staged: its index is
// all that is left of them.
func stagedOnly(ctx context.Context, top, admin string) error {
	if _, err := os.Lstat(filepath.Join(admin, "index")); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	staged, err := proofGit(ctx, top, nil, "--git-dir="+admin, "diff-index", "--cached", "--name-only", "-z", "--ignore-submodules=none", "HEAD", "--")
	if err != nil {
		return err
	}
	if len(staged) > 0 {
		return keepf("a worktree that is gone left staged files in it")
	}
	return nil
}

func filesUnder(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, os.ErrNotExist) && p == dir {
			return nil
		}
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return err
	})
	return out, err
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

type reflogRow struct {
	old, new, message string
	at                int64
}

func readReflog(log string) ([]reflogRow, error) {
	b, err := readMeta(log)
	if err != nil {
		return nil, err
	}
	var rows []reflogRow
	for line := range strings.Lines(string(b)) {
		who, message, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		f := strings.Fields(who)
		if len(f) < 4 {
			return nil, keepf("its reflog could not be read")
		}
		at, err := strconv.ParseInt(f[len(f)-2], 10, 64)
		if err != nil || !objectName.MatchString(f[0]) || !objectName.MatchString(f[1]) {
			return nil, keepf("its reflog could not be read")
		}
		rows = append(rows, reflogRow{f[0], f[1], message, at})
	}
	return rows, nil
}

// FetchedFile is where deskgit records what it fetched from a server, one line a ref in
// FETCH_HEAD's form, in the repository's common Git directory. Its in-process fetch
// writes neither FETCH_HEAD nor a reflog.
const FetchedFile = "assay-fetched"

// fetchedRow is one FETCH_HEAD line: the object, an optional mark, what it was, and the
// address it really came from. Nothing in a ref name can stand for " of ": it has no spaces.
var fetchedRow = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})\t(?:not-for-merge)?\t(?:(?:(?:branch|tag|remote-tracking branch) )?'\S+' of )?(\S+)$`)

// serverEvidence is the set of objects a server is recorded to have had. Each source is a
// record made when the server took part, never a conclusion from how things look now:
//
//   - FETCH_HEAD, and deskgit's file of the same form: they hold the address used;
//   - "clone: from <address>", the first reflog row of a clone;
//   - the refs that clone wrote (clonedRefs): the branches and tags the server had;
//   - a reflog row of a fetch or push that names a remote, not its address (namedRemote),
//     when that remote's address is known to have been a server at that moment: see
//     remoteThen.
//
// What cannot be read is no evidence. redirected says that the Git configuration of the
// user or the desk may send server addresses elsewhere; then a row that shows an address as
// typed, or only a remote's name, proves nothing.
func serverEvidence(common string, admins []string, config repoConfig, redirected bool) map[string]bool {
	had, elsewhere := map[string]bool{}, map[string]bool{}
	dirs := append([]string{common}, admins...)
	for _, dir := range dirs {
		for _, name := range []string{"FETCH_HEAD", FetchedFile} {
			b, _ := readMeta(filepath.Join(dir, name))
			for line := range strings.Lines(string(b)) {
				if m := fetchedRow.FindStringSubmatch(strings.TrimSuffix(line, "\n")); m != nil && onServer(m[2]) {
					had[m[1]] = true
				} else if m != nil {
					elsewhere[m[1]] = true // fetched under a server's name, or not: from here
				}
			}
		}
	}
	if redirected {
		return had
	}
	then := remotesThen(common, dirs, config)
	for _, dir := range dirs {
		logs, err := filesUnder(filepath.Join(dir, "logs"))
		if err != nil {
			continue
		}
		for _, log := range logs {
			ref, err := filepath.Rel(filepath.Join(dir, "logs"), log)
			rows, readErr := readReflog(log)
			if err != nil || readErr != nil {
				continue
			}
			ref = filepath.ToSlash(ref)
			for _, row := range rows {
				name, named := namedRemote(ref, row.message, config)
				if onServer(clonedFrom(row)) || named && !elsewhere[row.new] && then(name, row.at) {
					had[row.new] = true
				}
			}
			if len(rows) == 1 && dir == common && onServer(clonedFrom(rows[0])) {
				clonedRefs(common, ref, rows[0], had)
			}
		}
	}
	return had
}

// clonedFrom is the address in the first reflog row of a clone, "" for any other row.
func clonedFrom(row reflogRow) string {
	from, ok := strings.CutPrefix(row.message, "clone: from ")
	if !ok || strings.Trim(row.old, "0") != "" {
		return ""
	}
	return from
}

// remotesThen answers whether a remote's present address was also its address at a
// moment in the past. It was if the configuration has not been written since. It also
// was, at any moment, if it is the remote the clone was made with, and its address the one
// Git recorded then: it had it at the beginning and has it now. That
// takes for granted that nobody pointed it elsewhere in between and back again, which
// leaves no trace. A repository cloned from anywhere else gets neither: its remote did
// once point elsewhere. Any rewriting of addresses in the repository's own
// configuration voids both, as does more than one address, or one only for pushes.
func remotesThen(common string, dirs []string, config repoConfig) func(name string, at int64) bool {
	born, first := "", ""
	cloned := false
	for name := range config.remotes {
		// The clone names its own remote in the log of that remote's HEAD.
		if rows, err := readReflog(filepath.Join(common, "logs", "refs", "remotes", filepath.FromSlash(name), "HEAD")); err == nil && len(rows) > 0 && clonedFrom(rows[0]) != "" {
			first = name
		}
	}
	if rows, err := readReflog(filepath.Join(common, "logs", "HEAD")); err == nil && len(rows) > 0 {
		cloned = strings.HasPrefix(rows[0].message, "clone: from ")
		born = clonedFrom(rows[0])
	}
	since, dated := configWritten(dirs)
	return func(name string, at int64) bool {
		address, ok := config.remotes[name]
		if !ok || config.rewrites || cloned && !onServer(born) {
			return false
		}
		return name == first && address == born || dated && !config.included && at > since
	}
}

// configWritten is when the configuration of these Git directories last changed.
func configWritten(dirs []string) (last int64, ok bool) {
	for _, dir := range dirs {
		for _, name := range []string{"config", "config.worktree"} {
			st, err := os.Lstat(filepath.Join(dir, name))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil || !st.Mode().IsRegular() {
				return 0, false
			}
			last = max(last, st.ModTime().Unix())
			ok = true
		}
	}
	return last, ok
}

var fetchMessage = regexp.MustCompile(`^(?:fetch|pull)((?: \S+)*): (?:storing head|storing ref|storing tag|fast-forward|forced-update)$`)

// namedRemote returns the remote a reflog row of ref's log says took part in a fetch or
// push. Of a fetch the first word that is no option must be a configured remote's name;
// an option with a separate value therefore proves nothing. A fetch that names none
// used the only remote there is. The log of a tracking ref must be that remote's own.
func namedRemote(ref, message string, config repoConfig) (string, bool) {
	tracks := ""
	for name := range config.remotes {
		if strings.HasPrefix(ref, "refs/remotes/"+name+"/") {
			tracks = name
		}
	}
	if message == "update by push" {
		return tracks, tracks != ""
	}
	m := fetchMessage.FindStringSubmatch(message)
	if m == nil || strings.HasPrefix(ref, "refs/remotes/") && tracks == "" {
		return "", false
	}
	for _, word := range strings.Fields(m[1]) {
		if !strings.HasPrefix(word, "-") {
			_, ok := config.remotes[word]
			return word, ok && (tracks == "" || tracks == word)
		}
	}
	return tracks, tracks != "" && config.plain && len(config.remotes) == 1
}

// clonedRefs adds the refs a clone from a server brought. The clone writes them, packed or
// one file each, then the symbolic ref <remote>/HEAD with a one-row reflog, ref. Nothing
// writes that symbolic ref again without adding to its log: not gc, pack-refs or
// reflog expire. So a ref file no newer than it is as the clone left it, and one that
// was repacked or made later, which may name objects made here, is newer.
func clonedRefs(common, ref string, row reflogRow, had map[string]bool) {
	if !strings.HasPrefix(ref, "refs/remotes/") || !strings.HasSuffix(ref, "/HEAD") {
		return
	}
	mark, err := os.Lstat(filepath.Join(common, filepath.FromSlash(ref)))
	if err != nil || !mark.Mode().IsRegular() {
		return
	}
	// A copied repository has the copy's times, which order nothing. Git reads the clock for
	// the row just after it wrote the file, so the row can be one second on.
	if age := mark.ModTime().Unix() - row.at; age < -1 || age > 2 {
		return
	}
	// Times cut to whole seconds, as an archive does, do not order what one second saw.
	whole := mark.ModTime().Nanosecond() == 0
	loose, err := filesUnder(filepath.Join(common, "refs"))
	if err != nil {
		return
	}
	for _, file := range append(loose, filepath.Join(common, "packed-refs")) {
		st, err := os.Lstat(file)
		if err != nil || st.ModTime().After(mark.ModTime()) || whole && st.ModTime().Equal(mark.ModTime()) {
			continue
		}
		b, err := readMeta(file)
		if err != nil {
			continue
		}
		for line := range strings.Lines(string(b)) {
			sha, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "^"), " ")
			if objectName.MatchString(sha) {
				had[sha] = true
			}
		}
	}
}

var objectName = regexp.MustCompile(`^[0-9a-f]{40}(?:[0-9a-f]{24})?$`)

// absent returns the tips with a commit that none of proofs reaches. missingOK drops tips
// whose object no longer exists, as an old reflog row's may: nothing is left to lose.
// Without it every tip must be there: another repository that lacks one proves nothing.
func absent(ctx context.Context, top string, tips []string, proofs map[string]bool, missingOK bool) ([]string, error) {
	for _, t := range tips {
		if !objectName.MatchString(t) {
			return nil, keepf("one of its records names something that is no object")
		}
	}
	if !missingOK {
		if _, err := proofGit(ctx, top, []byte(strings.Join(tips, "\n")+"\n"), "rev-list", "--no-walk", "--stdin"); err != nil {
			return nil, err
		}
	}
	if len(tips) == 0 {
		return nil, nil
	}
	var in strings.Builder
	for _, t := range tips {
		in.WriteString(t + "\n")
	}
	for p := range proofs {
		if objectName.MatchString(p) { // never an option, whatever a record said
			in.WriteString("^" + p + "\n")
		}
	}
	out, err := proofGit(ctx, top, []byte(in.String()), "rev-list", "--ignore-missing", "--stdin")
	if err != nil {
		return nil, err
	}
	unproved := map[string]bool{}
	for line := range strings.Lines(string(out)) {
		unproved[strings.TrimSuffix(line, "\n")] = true
	}
	return slices.DeleteFunc(slices.Clone(tips), func(t string) bool { return !unproved[t] }), nil
}
