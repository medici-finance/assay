package cellscratch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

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

// GitProofLimit bounds the Git work of judging one repository.
var GitProofLimit = 2 * time.Minute

const (
	gitProofOutput = 64 << 20 // bytes read from one Git command
	gitProofRepos  = 64       // repositories judged inside one entry
	gitProofTips   = 64       // unproved tips compared one by one with a local source
	gitMetaLimit   = 16 << 20 // bytes read from one metadata file
)

// errKeep is a finding that keeps a repository; its text goes into the report.
type errKeep string

func (e errKeep) Error() string { return string(e) }

func keepf(format string, a ...any) error { return errKeep(fmt.Sprintf(format, a...)) }

// gitUse is one repository's dependence on files outside its own entry: borrowed objects
// or the repository a linked worktree belongs to.
type gitUse struct{ by, needs string }

// gitJudge judges the Git-holding entries of one task.
type gitJudge struct {
	s       *Store
	ignored map[string]int // files each entry's repositories ignore, for the report
	work    string         // absolute, links resolved: Git answers with resolved paths
	uses    []gitUse
}

// judgeGit returns why each named work entry must stay; an entry missing from the
// answer may go. entries are slash paths from the scratch root, all inside r's work or
// work itself. ignored counts, per entry, the files its repositories ignore: they go with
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
	j := &gitJudge{s: s, work: base, ignored: map[string]int{}}
	for _, e := range entries {
		if err := j.entry(r.ID+"/work", e); err != nil {
			keep[e] = proofReason(err)
		}
	}
	// A kept repository may borrow objects from, or be a worktree of, one that could go.
	for changed := true; changed; {
		changed = false
		for _, use := range j.uses {
			for _, e := range entries {
				dir := filepath.Join(base, filepath.FromSlash(strings.TrimPrefix(e, r.ID+"/work")))
				if keep[use.by] != "" && keep[e] == "" && use.by != e && inside(dir, use.needs) {
					keep[e] = "a kept repository beside it uses its Git data"
					changed = true
				}
			}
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
	var keep error
	err := deskkit.PagedWalkDir(j.s.root.FS(), name, j.s.inventoryLimit(), j.s.stopped, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := j.s.stopped(); err != nil {
			return err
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
		bare, err := j.s.gitMarker(p, d.Name())
		if err != nil {
			return err
		}
		if bare {
			keep = keepf("it holds a bare repository, which does not show what was pushed")
			return j.borrows(name, abs(path.Dir(p)))
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(trees) == 0 && keep == nil {
		return keepf("its Git data changed while it was read")
	}
	for _, tree := range trees {
		if err := j.tree(name, abs(name), abs(tree)); err != nil && keep == nil {
			keep = err
		}
	}
	return keep
}

// tree judges the repository whose working tree is top. dir is the entry it lies in.
func (j *gitJudge) tree(entry, dir, top string) error {
	parent := j.s.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, GitProofLimit)
	defer cancel()
	out, err := proofGit(ctx, top, nil, "rev-parse", "--path-format=absolute", "--show-toplevel", "--absolute-git-dir", "--git-common-dir")
	if err != nil {
		return err
	}
	paths := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(paths) != 3 || !samePath(paths[0], top) {
		return keepf("its Git layout is not one that can be judged")
	}
	gitDir, common := paths[1], paths[2]
	linked := !samePath(gitDir, common)
	if linked {
		j.uses = append(j.uses, gitUse{entry, resolved(common)})
	} else if resolved(gitDir) != filepath.Join(top, ".git") {
		return keepf("its Git directory lies outside it")
	}
	if err := j.borrows(entry, common); err != nil {
		return err
	}
	config, err := readConfig(ctx, top)
	if err != nil {
		return err
	}
	ignored, err := cleanTree(ctx, top, gitDir, common)
	if err != nil {
		return err
	}
	j.ignored[entry] += ignored
	admins, err := worktreeAdmins(common)
	if err != nil {
		return err
	}
	tips, others, err := repoTips(ctx, top, gitDir, common, admins, linked, func(tree string) error {
		if inside(dir, resolved(tree)) {
			return nil // judged as a tree of this entry
		}
		if inside(j.work, resolved(tree)) {
			return nil // judged with its own entry, which then needs this one (uses)
		}
		return keepf("a linked worktree outside this task still uses it")
	})
	if err != nil {
		return err
	}
	proofs := serverEvidence(common, admins, config)
	for _, o := range others {
		// A tag object or a ref to a file has no ancestry to be proved by.
		if !proofs[o.sha] {
			return keepf("%s is not known to have come from a server", o.ref)
		}
	}
	left, err := absent(ctx, top, tips, proofs, true)
	if err != nil || len(left) == 0 {
		return err
	}
	// A clone of a local repository proves nothing by itself. The local repository may,
	// if it still exists outside this entry, by the same evidence of its own.
	for _, source := range config.local {
		if !filepath.IsAbs(source) || inside(dir, resolved(source)) {
			continue
		}
		proofs, err := sourceEvidence(ctx, source)
		if err != nil || len(proofs) == 0 {
			continue
		}
		if rest, err := absent(ctx, source, left, proofs, false); err == nil {
			if left = rest; len(left) == 0 {
				return nil
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return keepf("commit %.12s is not known to have come from a server (%d such)", left[0], len(left))
}

// sourceEvidence is serverEvidence for another repository on this machine.
func sourceEvidence(ctx context.Context, source string) (map[string]bool, error) {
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
	return serverEvidence(common, admins, config), nil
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
// or read configuration from outside the repository; readConfig refuses the rest.
func proofGit(ctx context.Context, top string, stdin []byte, args ...string) ([]byte, error) {
	pinned := []string{"--no-pager", "--no-replace-objects"}
	for _, kv := range []string{
		"core.fsmonitor=false", "core.untrackedCache=false", "core.hooksPath=" + os.DevNull,
		"core.excludesFile=" + os.DevNull, "core.attributesFile=" + os.DevNull,
		"core.checkStat=default", "core.trustctime=true", "core.alternateRefsCommand=",
		"core.askPass=", "credential.helper=", "protocol.allow=never", "log.showSignature=false",
		"gc.auto=0", "maintenance.auto=false", "color.ui=false",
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
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("git %s: %w", args[0], ctx.Err())
		}
		first, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, first)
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
	remotes  []string // names of remotes on a server
	local    []string // paths of remotes that are local repositories
	included bool     // it includes other files, whose age says nothing about it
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
	urls := map[string][]string{}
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
		case section == "include" || strings.HasPrefix(section, "includeif."):
			c.included = true
		case strings.HasPrefix(section, "remote.") && (last == "url" || last == "pushurl"):
			name := strings.TrimPrefix(section, "remote.")
			urls[name] = append(urls[name], value)
		}
	}
	for name, all := range urls {
		server := true
		for _, u := range all {
			if !onServer(u) {
				server = false
				c.local = append(c.local, strings.TrimPrefix(u, "file://"))
			}
		}
		if server {
			c.remotes = append(c.remotes, name)
		}
	}
	return c, nil
}

var (
	serverHost = regexp.MustCompile(`^(?:[A-Za-z0-9._~-]+@)?([A-Za-z0-9][A-Za-z0-9.-]+)$`)
	loopback   = regexp.MustCompile(`^(?i:localhost(?:\..*)?|127\..*|0\.0\.0\.0|::1)$`)
)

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
			u.Hostname() != "" && !loopback.MatchString(u.Hostname())
	}
	host, _, ok := strings.Cut(address, ":")
	m := serverHost.FindStringSubmatch(host)
	return ok && m != nil && !loopback.MatchString(m[1])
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
	if _, err := os.Lstat(filepath.Join(common, "modules")); !errors.Is(err, os.ErrNotExist) {
		return 0, keepf("it has submodules")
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

// borrows notes the object stores a repository reads from besides its own.
func (j *gitJudge) borrows(entry, common string) error {
	objects := filepath.Join(common, "objects")
	b, err := readMeta(filepath.Join(objects, "info", "alternates"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(b), "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if !filepath.IsAbs(line) {
			line = filepath.Join(objects, line)
		}
		j.uses = append(j.uses, gitUse{entry, resolved(line)})
	}
	return nil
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
	} else if _, refErr = proofGit(ctx, top, nil, "show-ref", "--verify", "--quiet", strings.TrimSpace(string(ref))); refErr == nil {
		return nil, nil, err // the branch exists and cannot be read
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
			if err := worktreeTree(admin, outside); err != nil {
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
		if head := strings.TrimSpace(string(b)); !strings.HasPrefix(head, "ref: ") {
			seen[head] = true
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
			if sha, _, _ := strings.Cut(strings.TrimSpace(line), "\t"); sha != "" {
				seen[sha] = true
			}
		}
	}
	return nil
}

// worktreeTree asks outside about the tree of the linked worktree admin, if it exists
// and is that worktree's, not that of a repository this one was copied from.
func worktreeTree(admin string, outside func(string) error) error {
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
		return nil // that worktree is gone
	}
	if err != nil {
		return err
	}
	to := strings.TrimSpace(strings.TrimPrefix(string(back), "gitdir:"))
	if !filepath.IsAbs(to) {
		to = filepath.Join(filepath.Dir(file), to)
	}
	if !samePath(to, admin) {
		return nil
	}
	return outside(filepath.Dir(file))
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
		if err != nil {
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
var fetchedRow = regexp.MustCompile(`^([0-9a-f]{40,64})\t(?:not-for-merge)?\t(?:(?:(?:branch|tag|remote-tracking branch) )?'\S+' of )?(\S+)$`)

// serverEvidence is the set of objects a server is recorded to have had. Each source is a
// record made when the server took part, never a conclusion from how things look now:
//
//   - FETCH_HEAD, and deskgit's file of the same form: they hold the address used;
//   - "clone: from <address>", the first reflog row of a clone;
//   - packed-refs, while it is still the file such a clone wrote (clonedRefs): the
//     branches and tags the server had;
//   - a reflog row of a fetch or push that names a remote, not its address. It counts only if
//     the configuration has not been written since, so the address it has now is the
//     one that was used (namedRemote).
//
// What cannot be read is no evidence. An address the user's own configuration rewrote
// to a local path is recorded as written, and is not noticed here.
func serverEvidence(common string, admins []string, config repoConfig) map[string]bool {
	had := map[string]bool{}
	dirs := append([]string{common}, admins...)
	since, dated := configWritten(dirs)
	for _, dir := range dirs {
		for _, name := range []string{"FETCH_HEAD", FetchedFile} {
			b, _ := readMeta(filepath.Join(dir, name))
			for line := range strings.Lines(string(b)) {
				if m := fetchedRow.FindStringSubmatch(strings.TrimSuffix(line, "\n")); m != nil && onServer(m[2]) {
					had[m[1]] = true
				}
			}
		}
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
			for _, row := range rows {
				from, cloned := strings.CutPrefix(row.message, "clone: from ")
				if cloned && onServer(from) || dated && !config.included && row.at > since && namedRemote(filepath.ToSlash(ref), row.message, config) {
					had[row.new] = true
				}
			}
			if len(rows) == 1 && dir == common {
				clonedRefs(common, log, rows[0], had)
			}
		}
	}
	return had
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

// namedRemote reports that a reflog message is a fetch from, or push to, a remote that is
// configured with server addresses only. Of a fetch the first word that is no option must
// be that remote's name; an option with a separate value therefore proves nothing.
func namedRemote(ref, message string, config repoConfig) bool {
	if message == "update by push" {
		return slices.ContainsFunc(config.remotes, func(name string) bool {
			return strings.HasPrefix(ref, "refs/remotes/"+name+"/")
		})
	}
	m := fetchMessage.FindStringSubmatch(message)
	if m == nil {
		return false
	}
	for _, word := range strings.Fields(m[1]) {
		if !strings.HasPrefix(word, "-") {
			return slices.Contains(config.remotes, word)
		}
	}
	return len(config.remotes) > 0 && len(config.local) == 0
}

// clonedRefs adds the refs a clone from a server brought. The clone writes packed-refs
// first and then a one-row reflog, log; any later repacking of refs writes a newer file,
// which may hold refs made here and proves nothing.
func clonedRefs(common, log string, row reflogRow, had map[string]bool) {
	from, cloned := strings.CutPrefix(row.message, "clone: from ")
	if !cloned || !onServer(from) || strings.Trim(row.old, "0") != "" {
		return
	}
	packed := filepath.Join(common, "packed-refs")
	st, err := os.Lstat(packed)
	birth, birthErr := os.Lstat(log)
	if err != nil || birthErr != nil || st.ModTime().After(birth.ModTime()) {
		return
	}
	// A copied repository has the copy's times, which order nothing.
	if age := birth.ModTime().Unix() - row.at; age < 0 || age > 2 {
		return
	}
	b, err := readMeta(packed)
	if err != nil {
		return
	}
	for line := range strings.Lines(string(b)) {
		sha, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "^"), " ")
		if !strings.HasPrefix(sha, "#") {
			had[sha] = true
		}
	}
}

// absent returns the tips with a commit that none of proofs reaches. missingOK drops tips
// whose object no longer exists, as an old reflog row's may: nothing is left to lose.
// Without it every tip must be there: another repository that lacks one proves nothing.
func absent(ctx context.Context, top string, tips []string, proofs map[string]bool, missingOK bool) ([]string, error) {
	if !missingOK {
		if _, err := proofGit(ctx, top, []byte(strings.Join(tips, "\n")+"\n"), "rev-list", "--no-walk", "--stdin"); err != nil {
			return nil, err
		}
	}
	reach := func(tips []string) (bool, error) {
		if len(tips) == 0 {
			return true, nil
		}
		var in strings.Builder
		for _, t := range tips {
			in.WriteString(t + "\n")
		}
		for p := range proofs {
			in.WriteString("^" + p + "\n")
		}
		out, err := proofGit(ctx, top, []byte(in.String()), "rev-list", "--ignore-missing", "--max-count=1", "--stdin")
		return len(out) == 0, err
	}
	ok, err := reach(tips)
	if err != nil || ok {
		return nil, err
	}
	if len(tips) > gitProofTips {
		return tips, nil
	}
	var left []string
	for _, t := range tips {
		ok, err := reach([]string{t})
		if err != nil {
			return nil, err
		}
		if !ok {
			left = append(left, t)
		}
	}
	return left, nil
}
