package runner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// source is one commit of the repository under test, resolved to what it contains.
type source struct {
	repo    string
	commit  string
	tree    string
	main    string // the default branch, as the check is to find it under origin/, and its name
	branch  string
	objects []string // every object directory the commit can be read from
	shallow []byte
}

var fullSHARe = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// git runs with no configuration but the repository's own and no hooks.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := gitBytes(ctx, dir, args...)
	return strings.TrimSpace(string(out)), err
}

func gitBytes(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.hooksPath=/dev/null", "-C", dir}, args...)...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_NO_REPLACE_OBJECTS=1", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0"}
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		err = &gitError{"git " + args[0] + ": " + lastLine(exit.Stderr), exit}
	}
	return out, err
}

// gitError is what git said when it failed, and how it ended.
type gitError struct {
	said string
	exit *exec.ExitError
}

func (e *gitError) Error() string { return e.said }
func (e *gitError) Unwrap() error { return e.exit }

// absent reports that git looked for one thing and it is not there. Any other failure says nothing.
func absent(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 1
}

func openSource(ctx context.Context, repo, rev string) (source, error) {
	s := source{repo: repo}
	if !fullSHARe.MatchString(rev) {
		return s, fmt.Errorf("commit %q is not a full commit id", rev)
	}
	var err error
	if s.commit, err = git(ctx, repo, "rev-parse", "--verify", "--end-of-options", rev+"^{commit}"); err != nil {
		return s, err
	}
	if s.tree, err = git(ctx, repo, "rev-parse", "--verify", "--end-of-options", rev+"^{tree}"); err != nil {
		return s, err
	}
	at, err := git(ctx, repo, "rev-parse", "--path-format=absolute", "--git-path", "objects", "--git-path", "shallow")
	if err != nil {
		return s, err
	}
	objects, shallow, _ := strings.Cut(at, "\n")
	if s.shallow, err = os.ReadFile(shallow); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return s, err
	}
	s.objects, err = objectDirs(objects, 0)
	return s, err
}

// objectDirs follows alternates, since a sandbox must be shown every directory git reads.
func objectDirs(dir string, depth int) ([]string, error) {
	if depth > 5 {
		return nil, errors.New("object directories refer to each other too deeply")
	}
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	out := []string{dir}
	b, err := os.ReadFile(filepath.Join(dir, "info", "alternates"))
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, l := range strings.Fields(string(b)) {
		if !filepath.IsAbs(l) {
			l = filepath.Join(dir, l)
		}
		more, err := objectDirs(l, depth+1)
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	return out, nil
}

// export writes the commit's files to dir as a repository of its own: HEAD is the commit,
// history is readable through the source's objects, the default branch stands where s says, the tags
// are those of its history, and there is no remote, other branch, hook or setting from the source.
func (s source) export(ctx context.Context, dir string) error {
	if _, err := git(ctx, filepath.Dir(dir), "init", "--quiet", "--template=", "--initial-branch=check", dir); err != nil {
		return err
	}
	gd := filepath.Join(dir, ".git")
	if err := os.MkdirAll(filepath.Join(gd, "objects", "info"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(gd, "objects", "info", "alternates"), []byte(strings.Join(s.objects, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	if len(s.shallow) > 0 {
		if err := os.WriteFile(filepath.Join(gd, "shallow"), s.shallow, 0o644); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(gd, "HEAD"), []byte(s.commit+"\n"), 0o644); err != nil {
		return err
	}
	if _, err := git(ctx, dir, "read-tree", "--reset", "-u", "HEAD"); err != nil {
		return err
	}
	if got, err := git(ctx, dir, "write-tree"); err != nil || got != s.tree {
		return fmt.Errorf("the exported files are not tree %s (%s, %v)", s.tree, got, err)
	}
	tags, err := s.tags(ctx)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(gd, "packed-refs"), tags, 0o644); err != nil {
		return err
	}
	if s.main == "" {
		return nil
	}
	for _, ref := range []string{"refs/heads/" + s.branch, "refs/remotes/origin/" + s.branch} {
		if _, err := git(ctx, dir, "update-ref", ref, s.main); err != nil {
			return err
		}
	}
	_, err = git(ctx, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+s.branch)
	return err
}

// tags are the ones on commits of s's history, as packed-refs has them. A later one is not of this
// world: before the delivery it would show work that is not there. Git reads a tag before a branch
// and a short commit id, so one that is called like these would answer in their place.
func (s source) tags(ctx context.Context) ([]byte, error) {
	all, err := git(ctx, s.repo, "for-each-ref", "--merged="+s.commit, "--format=%(objectname) %(refname)", "refs/tags/")
	if err != nil {
		return nil, err
	}
	taken := []string{"HEAD", s.branch, "origin", "origin/HEAD", "origin/" + s.branch}
	var out []byte
	for _, l := range strings.Split(all, "\n") {
		_, name, ok := strings.Cut(l, " refs/tags/")
		if !ok || slices.Contains(taken, name) || strings.Trim(name, "0123456789abcdefABCDEF") == "" {
			continue
		}
		out = append(append(out, l...), '\n')
	}
	return out, nil
}

// defaultBranch is where the clone at dir last saw its default branch. Nothing is fetched.
func defaultBranch(ctx context.Context, dir string) (commit, name string, err error) {
	origin, err := git(ctx, dir, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD")
	if err != nil && !absent(err) {
		return "", "", fmt.Errorf("the default branch could not be read: %w", err)
	}
	for _, ref := range []string{origin, "refs/remotes/origin/main", "refs/remotes/origin/master", "refs/heads/main", "refs/heads/master"} {
		if ref == "" {
			continue
		}
		at, err := git(ctx, dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
		if err == nil {
			return at, strings.TrimPrefix(strings.TrimPrefix(ref, "refs/remotes/origin/"), "refs/heads/"), nil
		} else if !absent(err) {
			return "", "", fmt.Errorf("the default branch could not be read: %w", err) // the next one may be another branch than the default one
		}
	}
	return "", "", nil
}

// openBeside reads a neighbouring repository from the operator's clone, at want or at its default
// branch. Its main branch is that commit: it is all of the neighbour that the check is to know.
func openBeside(ctx context.Context, dir, want string) (source, error) {
	// git would otherwise search upwards and answer for a repository around dir.
	if prefix, err := git(ctx, dir, "rev-parse", "--show-prefix"); err != nil || prefix != "" {
		return source{}, errors.New("there is no clone of it")
	}
	at, branch, err := defaultBranch(ctx, dir)
	if err != nil {
		return source{}, err
	}
	if want == "" {
		want = at
	}
	s, err := openSource(ctx, dir, want)
	if branch != "" {
		s.main, s.branch = s.commit, branch
	}
	return s, err
}

// Files lists what a neighbouring repository holds at its default branch, and that commit.
func Files(ctx context.Context, dir string) (commit string, paths []string, err error) {
	s, err := openBeside(ctx, dir, "")
	if err != nil {
		return "", nil, err
	}
	out, err := git(ctx, dir, "ls-tree", "-r", "-z", "--full-tree", "--name-only", s.commit)
	return s.commit, strings.Split(strings.TrimSuffix(out, "\x00"), "\x00"), err
}

// has reports whether the commit holds any of paths.
func (s source) has(ctx context.Context, paths []string) (bool, error) {
	out, err := git(ctx, s.repo, append([]string{"ls-tree", "--full-tree", "--name-only", s.commit, "--"}, paths...)...)
	return out != "", err
}

// firstParent is the state just before delivery, which must be part of s's history.
func (s source) firstParent(ctx context.Context, delivery string) (source, error) {
	if delivery == "" {
		return source{}, errors.New("nothing names the delivery")
	}
	d, err := openSource(ctx, s.repo, delivery)
	if err != nil {
		return d, err
	}
	if _, err := git(ctx, s.repo, "merge-base", "--is-ancestor", d.commit, s.commit); err != nil {
		return d, fmt.Errorf("delivery %s is not in the history of %s", d.commit, s.commit)
	}
	parent, err := git(ctx, s.repo, "rev-parse", "--verify", "--end-of-options", d.commit+"^1")
	if err != nil {
		return d, fmt.Errorf("delivery %s has no parent to compare with", d.commit)
	}
	// The world as it was then: a main that holds the delivery would let the check pass.
	d, err = openSource(ctx, s.repo, parent)
	if s.branch != "" {
		d.main, d.branch = d.commit, s.branch
	}
	return d, err
}

// received makes dir a repository with the commits and everything they lead to, taken from repo as if
// it came over a network: every object is named anew by its content, so one that says something
// else than its name does not arrive, and then the whole does not. Nothing is read from repo after.
func received(ctx context.Context, repo, dir string, commits ...string) error {
	repo, err := filepath.Abs(repo)
	if err != nil {
		return err
	}
	if _, err := git(ctx, dir, "init", "--quiet", "--bare", "--template="); err != nil {
		return err
	}
	args := []string{"-c", "protocol.version=2", "-c", "gc.auto=0", "-c", "maintenance.auto=false", "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--update-shallow", "--", repo}
	for i, c := range commits {
		if c == "" {
			continue
		}
		if !fullSHARe.MatchString(c) {
			return fmt.Errorf("%q is not a full commit id", c)
		}
		args = append(args, fmt.Sprintf("%s:refs/ordered/%d", c, i))
	}
	_, err = git(ctx, dir, args...)
	return err
}
