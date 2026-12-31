package cellscratch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// This file judges the Git data of a desk that died. A crash is no handoff, so a work
// entry that holds a repository may be removed only when everything in it is provably
// elsewhere: nothing uncommitted, no stash, and every commit on a remote. Anything not
// proved, unusual or unreadable keeps the entry. The rules are those deskwt reaps a dead
// session's worktree by (dirtyAnyIn, pushedState), widened from one worktree to a
// whole clone: every ref, linked worktrees, and commits only the reflog still names.

// GitProofLimit bounds the Git work of judging one repository.
var GitProofLimit = 2 * time.Minute

const (
	gitProofOutput = 64 << 20 // bytes read from one Git command
	gitProofRepos  = 64       // repositories judged inside one entry
	gitProofTips   = 64       // unproved tips compared one by one with a local source
	gitMetaLimit   = 1 << 20  // bytes read from one metadata file
	gitReflogTrust = 30 * 24 * time.Hour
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
	s    *Store
	work string // absolute, links resolved: Git answers with resolved paths
	uses []gitUse
}

// judgeGit returns why each named work entry must stay; an entry missing from the
// answer may go. entries are slash paths from the scratch root, all inside r's work or
// work itself.
func (s *Store) judgeGit(r Record, entries []string) map[string]string {
	keep := map[string]string{}
	base, err := filepath.EvalSymlinks(filepath.Join(s.Path, r.ID, "work"))
	if err != nil {
		for _, e := range entries {
			keep[e] = "could-not-check: " + err.Error()
		}
		return keep
	}
	j := &gitJudge{s: s, work: base}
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
	return keep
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
	if err := cleanTree(ctx, top, gitDir, common); err != nil {
		return err
	}
	tips, err := repoTips(ctx, top, gitDir, common, linked, config, func(tree string) error {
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
	proofs, err := pushedRefs(ctx, top, gitDir, config)
	if err != nil {
		return err
	}
	left, err := absent(ctx, top, tips, proofs)
	if err != nil || len(left) == 0 {
		return err
	}
	// A clone of a local repository tracks that repository, not a server. Its commits
	// count as pushed when the source, outside this entry, shows them on its own remote.
	for _, source := range config.local {
		if !filepath.IsAbs(source) || inside(dir, resolved(source)) {
			continue
		}
		sourceConfig, err := readConfig(ctx, source)
		if err != nil {
			continue
		}
		if proofs, err = pushedRefs(ctx, source, "", sourceConfig); err != nil || len(proofs) == 0 {
			continue
		}
		if rest, err := absent(ctx, source, left, proofs); err == nil {
			if left = rest; len(left) == 0 {
				return nil
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return keepf("commit %.12s is on no remote-tracking ref (%d such tips)", left[0], len(left))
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
	remotes []string // names of remotes on a server
	local   []string // paths of remotes that are local repositories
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

// onServer reports that a Git address names another machine: a scheme other than file,
// or the short host:path form.
func onServer(u string) bool {
	if scheme, _, ok := strings.Cut(u, "://"); ok {
		return slices.Contains([]string{"https", "http", "ssh", "git", "git+ssh", "ssh+git"}, strings.ToLower(scheme))
	}
	host, _, ok := strings.Cut(u, ":")
	return ok && len(host) > 1 && !strings.ContainsAny(host, `/\`)
}

// cleanTree keeps a working tree with anything uncommitted or untracked, an operation in
// progress, a submodule, or index marks that hide a change from `git status`. Files the
// repository itself ignores are disposable output.
func cleanTree(ctx context.Context, top, gitDir, common string) error {
	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_LOG", "rebase-merge", "rebase-apply", "sequencer"} {
		if _, err := os.Lstat(filepath.Join(gitDir, name)); err == nil {
			return keepf("a Git operation is in progress (%s)", name)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if _, err := os.Lstat(filepath.Join(common, "modules")); !errors.Is(err, os.ErrNotExist) {
		return keepf("it has submodules")
	}
	index, err := proofGit(ctx, top, nil, "ls-files", "-v", "--stage", "-z")
	if err != nil {
		return err
	}
	for _, row := range strings.Split(string(index), "\x00") {
		if row == "" {
			continue
		}
		mark, rest, _ := strings.Cut(row, " ")
		_, name, ok := strings.Cut(rest, "\t")
		switch {
		case !ok:
			return keepf("its index could not be read")
		case strings.HasPrefix(rest, "160000 "):
			return keepf("it has submodules")
		case mark == "S": // left out by a sparse checkout; a file there anyway is unchecked
			if _, err := os.Lstat(filepath.Join(top, filepath.FromSlash(name))); !errors.Is(err, os.ErrNotExist) {
				return keepf("its index hides changes to a file")
			}
		case mark != "H":
			return keepf("it has unmerged files, or its index hides changes")
		}
	}
	status, err := proofGit(ctx, top, nil, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignored=no", "--ignore-submodules=none", "--no-renames")
	if err != nil {
		return err
	}
	if len(status) > 0 {
		return keepf("it has uncommitted or untracked files")
	}
	return nil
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

// repoTips lists every commit a removal would drop: HEAD, each ref that only this
// repository holds, the HEAD of each linked worktree, and commits made here that only the
// reflog names. For a linked worktree the refs stay behind in its repository, so
// only its HEAD and its own reflog count. outside is asked about each linked worktree
// that still exists.
//
// Tags are the one exception. A clone copies every tag of its remote, on a branch or
// not, and Git does not record where a tag came from. A commit made here is in HEAD's
// reflog, so while that log is complete a tag needs no proof of its own.
func repoTips(ctx context.Context, top, gitDir, common string, linked bool, config repoConfig, outside func(string) error) ([]string, error) {
	tips := map[string]bool{}
	head, err := proofGit(ctx, top, nil, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err == nil {
		tips[strings.TrimSpace(string(head))] = true
	} else if ref, refErr := proofGit(ctx, top, nil, "symbolic-ref", "--quiet", "HEAD"); refErr != nil {
		return nil, err
	} else if _, refErr = proofGit(ctx, top, nil, "show-ref", "--verify", "--quiet", strings.TrimSpace(string(ref))); refErr == nil {
		return nil, err // the branch exists and cannot be read
	} // else no commit yet on this branch
	complete, err := reflogTips(filepath.Join(gitDir, "logs", "HEAD"), tips)
	if err != nil {
		return nil, err
	}
	if linked {
		return sortedKeys(tips), nil
	}
	refs, err := proofGit(ctx, top, nil, "for-each-ref", "--format=%(objectname) %(refname)")
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(string(refs)) {
		sha, name, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		switch {
		case name == "refs/stash":
			return nil, keepf("it has a stash")
		case strings.HasPrefix(name, "refs/remotes/"), strings.HasPrefix(name, "refs/tags/") && complete:
		default:
			tips[sha] = true
		}
	}
	admins, err := os.ReadDir(filepath.Join(common, "worktrees"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, a := range admins {
		admin := filepath.Join(common, "worktrees", a.Name())
		b, err := readMeta(filepath.Join(admin, "HEAD"))
		if err != nil {
			return nil, err
		}
		if head := strings.TrimSpace(string(b)); !strings.HasPrefix(head, "ref: ") {
			tips[head] = true
		}
		if _, err := reflogTips(filepath.Join(admin, "logs", "HEAD"), tips); err != nil {
			return nil, err
		}
		if b, err = readMeta(filepath.Join(admin, "gitdir")); err != nil {
			return nil, err
		}
		file := strings.TrimSpace(string(b))
		if !filepath.IsAbs(file) {
			file = filepath.Join(admin, file)
		}
		back, err := readMeta(file)
		if errors.Is(err, os.ErrNotExist) {
			continue // that worktree is gone
		}
		if err != nil {
			return nil, err
		}
		to := strings.TrimSpace(strings.TrimPrefix(string(back), "gitdir:"))
		if !filepath.IsAbs(to) {
			to = filepath.Join(filepath.Dir(file), to)
		}
		if !samePath(to, admin) {
			continue // a copied repository: that worktree belongs to the original
		}
		if err := outside(filepath.Dir(file)); err != nil {
			return nil, err
		}
	}
	return sortedKeys(tips), nil
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// arrivals are the reflog messages of a HEAD that moved to a commit that already
// existed. Any other message, a new kind included, is taken for a commit made here.
var arrivals = []string{"clone: ", "checkout: ", "reset: ", "branch: ", "Branch: ", "rebase (start)", "initial pull"}

// reflogTips adds the commits made here that log names, such as one left behind on a
// detached HEAD. It reports whether the log is complete: it starts at the repository's
// birth, recently enough that Git has expired nothing.
func reflogTips(log string, tips map[string]bool) (complete bool, err error) {
	b, err := readMeta(log)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	first := true
	for line := range strings.Lines(string(b)) {
		who, message, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		f := strings.Fields(who)
		if len(f) < 4 {
			return false, keepf("its reflog could not be read")
		}
		if first {
			first = false
			var sec int64
			if _, err := fmt.Sscan(f[len(f)-2], &sec); err != nil {
				return false, keepf("its reflog could not be read")
			}
			complete = strings.Trim(f[0], "0") == "" && time.Since(time.Unix(sec, 0)) < gitReflogTrust
		}
		arrived := strings.HasSuffix(message, "Fast-forward")
		for _, a := range arrivals {
			arrived = arrived || strings.HasPrefix(message, a)
		}
		if !arrived && strings.Trim(f[1], "0") != "" {
			tips[f[1]] = true
		}
	}
	return complete, nil
}

// pushedRefs lists commits a server is known to have: the remote-tracking refs of each
// remote on a server, and what the last fetch from a server brought (FETCH_HEAD), which is
// all that a review checkout of a pull request's head leaves. gitDir "" skips the latter.
func pushedRefs(ctx context.Context, top, gitDir string, config repoConfig) ([]string, error) {
	pushed := map[string]bool{}
	refs, err := proofGit(ctx, top, nil, "for-each-ref", "--format=%(objectname) %(refname)", "refs/remotes")
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(string(refs)) {
		sha, name, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		for _, remote := range config.remotes {
			if strings.HasPrefix(name, "refs/remotes/"+remote+"/") {
				pushed[sha] = true
			}
		}
	}
	if gitDir == "" {
		return sortedKeys(pushed), nil
	}
	b, err := readMeta(filepath.Join(gitDir, "FETCH_HEAD"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for line := range strings.Lines(string(b)) {
		sha, rest, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		if i := strings.LastIndex(rest, " of "); i >= 0 && onServer(rest[i+len(" of "):]) {
			pushed[sha] = true
		}
	}
	return sortedKeys(pushed), nil
}

// absent returns the tips with a commit that none of proofs reaches.
func absent(ctx context.Context, top string, tips, proofs []string) ([]string, error) {
	reach := func(tips []string) (bool, error) {
		if len(tips) == 0 {
			return true, nil
		}
		var in strings.Builder
		for _, t := range tips {
			in.WriteString(t + "\n")
		}
		for _, p := range proofs {
			in.WriteString("^" + p + "\n")
		}
		out, err := proofGit(ctx, top, []byte(in.String()), "rev-list", "--max-count=1", "--stdin")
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
