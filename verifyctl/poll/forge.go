package poll

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/credit"
)

const (
	mainRef    = "refs/verify/main"
	gitTimeout = 10 * time.Minute
	maxPacks   = 200 // every fetch adds one; a new mirror has one
	// MirrorLimit is what all mirrors together may take on disk unless a site says otherwise.
	MirrorLimit = 1 << 30
)

// Tests lower these.
var (
	maxOutput = 32 << 20 // bytes one git command may print; they are held in memory
	gitAlloc  = "256m"   // the largest piece of memory git may ask for at once
)

var (
	repoRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
	commitRE = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// errLook marks work that was found but whose inputs could not be determined.
var errLook = errors.New("could not look")

// errInput marks an input that was looked for and does not exist. No run can be made
// without it, and to credit it is the same as a run that ended INPUT.
var errInput = errors.New("INPUT")

var errTooBig = errors.New("the repository does not fit")

// tooBigFor is how long a repository that did not fit is left alone. Without it every poll
// would download it again up to the limit.
const tooBigFor = time.Hour

// Forge reads repositories through bare mirrors in Dir, one per repository. The mirrors
// are a cache: losing one costs one fetch. Nothing from a repository is ever run.
//
// Git runs beside the controller's keys, as the same user. The bounds and the clean
// environment keep a repository from filling the disk or the memory and from choosing what
// git does. They would not contain a flaw in git itself.
type Forge struct {
	Dir     string
	BaseURL string
	// Token gives a read-only credential for one repository. Nil means none is needed.
	Token func(ctx context.Context, repo string) (string, error)
	// Limit is the bytes that all mirrors together may take; 0 means MirrorLimit.
	Limit int64

	snaps  map[string]*snapshot
	tooBig map[string]time.Time // repository: when to try it again
}

// snapshot is one repository as it was at one commit of main. What it holds never
// changes, so it is kept until main moves.
type snapshot struct {
	forge   *Forge
	repo    string
	dir     string
	tip     string
	commits []string
	history *credit.History
	files   map[string]string   // path of every brief with checks, and of what is beside them: its content
	changed map[string][]string // "from..to": paths
	places  map[string]place
}

// place says where a commit that is not on main stands.
type place int

const (
	unknown place = iota // the commit cannot be had
	dropped              // it was on main, and main was rewritten without it
	ahead                // it comes after the main we were shown
)

// git runs with no system, global or inherited configuration.
func (f *Forge) git(ctx context.Context, repo, dir string, stdin io.Reader, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	config := [][2]string{{"core.hooksPath", "/dev/null"}, {"gc.auto", "0"}, {"maintenance.auto", "false"}, {"credential.helper", ""},
		{"http.followRedirects", "false"}, {"http.lowSpeedLimit", "1000"}, {"http.lowSpeedTime", "60"},
		// Objects are checked as they arrive. This also keeps them packed: unpacked, a few of
		// them could fill the disk.
		{"fetch.fsckObjects", "true"},
		{"pack.threads", "1"}, {"core.bigFileThreshold", "32m"}, {"core.deltaBaseCacheLimit", "32m"}}
	if (args[0] == "fetch" || args[0] == "ls-remote") && f.Token != nil {
		token, err := f.Token(ctx, repo)
		if err != nil {
			return nil, fmt.Errorf("%s: no credential: %w", repo, err)
		}
		// In the environment, so that it is never in a process's argument list.
		config = append(config, [2]string{"http." + f.remote(repo) + ".extraHeader",
			"Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+token))})
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir, cmd.Stdin, cmd.WaitDelay = dir, stdin, 5*time.Second
	// Git fetches through children of its own, which would go on without it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=" + f.protocol(), "GIT_ALLOC_LIMIT=" + gitAlloc, "GIT_CONFIG_COUNT=" + strconv.Itoa(len(config))}
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy", "SSL_CERT_FILE"} {
		if v := os.Getenv(k); v != "" {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	for i, kv := range config {
		cmd.Env = append(cmd.Env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, kv[1]))
	}
	out, stderr := &capped{max: maxOutput}, &capped{max: 8 << 10, drop: true}
	cmd.Stdout, cmd.Stderr = out, stderr
	err := cmd.Run()
	if out.over {
		return nil, fmt.Errorf("%s: git %s printed more than %d bytes", repo, args[0], maxOutput)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: git %s: %w: %s", repo, args[0], err, strings.TrimSpace(stderr.buf.String()))
	}
	return out.buf.Bytes(), nil
}

// capped keeps at most max bytes. More than that ends the command, or is dropped.
type capped struct {
	buf        bytes.Buffer // not embedded: its ReadFrom would go around Write
	max        int
	drop, over bool
}

func (c *capped) Write(p []byte) (int, error) {
	if c.buf.Len()+len(p) <= c.max {
		return c.buf.Write(p)
	}
	c.over = true
	if c.drop {
		return len(p), nil
	}
	return 0, io.ErrShortWrite
}

// protocol is the only one git may use: the one the site's forge is reached by.
func (f *Forge) protocol() string {
	if scheme, _, ok := strings.Cut(f.BaseURL, "://"); ok {
		return scheme
	}
	return "file"
}

// fetch brings refs or commits into a mirror. Git has no limit of its own on what it
// downloads, so the size of the mirrors is watched while it runs.
func (f *Forge) fetch(ctx context.Context, repo, dir string, refs ...string) error {
	limit := f.Limit
	if limit == 0 {
		limit = MirrorLimit
	}
	refuse := func() error {
		return fmt.Errorf("%s: %w: with it the mirrors would take more than %d bytes; it is tried again at %s",
			repo, errTooBig, limit, f.tooBig[repo].UTC().Format(time.RFC3339))
	}
	if time.Now().Before(f.tooBig[repo]) {
		return refuse()
	}
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	go func() {
		for size(f.Dir) <= limit {
			select {
			case <-ctx.Done():
				return
			case <-time.After(200 * time.Millisecond):
			}
		}
		stop(errTooBig)
	}()
	args := append([]string{"fetch", "-q", "--no-tags", "--no-recurse-submodules", f.remote(repo)}, refs...)
	_, err := f.git(ctx, repo, dir, nil, args...)
	if size(f.Dir) <= limit && !errors.Is(context.Cause(ctx), errTooBig) {
		return err
	}
	if f.tooBig == nil {
		f.tooBig = map[string]time.Time{}
	}
	f.tooBig[repo] = time.Now().Add(tooBigFor)
	delete(f.snaps, repo)
	return errors.Join(refuse(), os.RemoveAll(dir))
}

// size adds up the files below dir. Files come and go while git runs.
func size(dir string) (n int64) {
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

func (f *Forge) remote(repo string) string {
	return strings.TrimSuffix(f.BaseURL, "/") + "/" + repo + ".git"
}

// look asks the forge for main as it is now. Any failure is an error: an old mirror is
// never passed off as today's main.
func (f *Forge) look(ctx context.Context, repo string) (*snapshot, error) {
	if !repoRE.MatchString(repo) {
		return nil, fmt.Errorf("%q is not owner/name", repo)
	}
	dir := filepath.Join(f.Dir, repo+".git")
	if packs, _ := filepath.Glob(filepath.Join(dir, "objects/pack/*.pack")); len(packs) > maxPacks {
		if err := os.RemoveAll(dir); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if err := unlock(dir); err != nil {
		return nil, err
	}
	if _, err := f.git(ctx, repo, dir, nil, "init", "-q", "--bare"); err != nil {
		return nil, err
	}
	if err := f.fetch(ctx, repo, dir, "+refs/heads/main:"+mainRef); err != nil {
		return nil, err
	}
	out, err := f.git(ctx, repo, dir, nil, "rev-parse", "--verify", mainRef+"^{commit}")
	if err != nil {
		return nil, err
	}
	tip := strings.TrimSpace(string(out))
	if s := f.snaps[repo]; s != nil && s.tip == tip {
		return s, nil
	}
	s := &snapshot{forge: f, repo: repo, dir: dir, tip: tip, changed: map[string][]string{}, places: map[string]place{}}
	if out, err = s.git(ctx, nil, "rev-list", "--topo-order", "--reverse", tip); err != nil {
		return nil, err
	}
	s.commits = strings.Fields(string(out))
	s.history = credit.NewHistory(s.commits, nil)
	if s.files, err = s.checkFiles(ctx); err != nil {
		return nil, err
	}
	if f.snaps == nil {
		f.snaps = map[string]*snapshot{}
	}
	f.snaps[repo] = s
	return s, nil
}

// tags lists the commits that a repository's tags name, without fetching any.
func (f *Forge) tags(ctx context.Context, repo string) (map[string]string, error) {
	if !repoRE.MatchString(repo) {
		return nil, fmt.Errorf("%q is not owner/name", repo)
	}
	if err := os.MkdirAll(f.Dir, 0o755); err != nil {
		return nil, err
	}
	out, err := f.git(ctx, repo, f.Dir, nil, "ls-remote", "-q", "--tags", f.remote(repo))
	if err != nil {
		return nil, err
	}
	tags := map[string]string{}
	for line := range strings.Lines(string(out)) {
		if commit, ref, ok := strings.Cut(strings.TrimSpace(line), "\t"); ok {
			// An annotated tag comes twice; the second line, with ^{}, names its commit.
			tags[strings.TrimSuffix(strings.TrimPrefix(ref, "refs/tags/"), "^{}")] = commit
		}
	}
	return tags, nil
}

// unlock removes lock files and unfinished packs that a killed git left behind. Only the
// poller uses the mirrors, and it runs one git at a time.
func unlock(dir string) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && filepath.Dir(p) == filepath.Join(dir, "objects") && d.Name() != "pack" {
			return fs.SkipDir
		}
		if !d.IsDir() && (strings.HasSuffix(p, ".lock") || strings.HasPrefix(d.Name(), "tmp_")) {
			return os.Remove(p)
		}
		return nil
	})
}

func (s *snapshot) git(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	return s.forge.git(ctx, s.repo, s.dir, stdin, args...)
}

// checkFiles reads every checks directory on main, and its brief, in two git calls.
func (s *snapshot) checkFiles(ctx context.Context) (map[string]string, error) {
	out, err := s.git(ctx, nil, "ls-tree", "-r", "-z", s.tip, "--", streams)
	if err != nil {
		return nil, err
	}
	blobs, has := map[string]string{}, map[string]bool{}
	for _, line := range strings.Split(string(out), "\x00") {
		meta, p, _ := strings.Cut(line, "\t")
		f := strings.Fields(meta)
		if id, isBrief, ok := briefOf(p); ok && len(f) == 3 && strings.HasPrefix(f[0], "100") {
			blobs[p] = f[2]
			has[id] = has[id] || !isBrief
		}
	}
	var paths []string
	var ask bytes.Buffer
	for _, p := range slices.Sorted(maps.Keys(blobs)) {
		if id, _, _ := briefOf(p); has[id] {
			paths = append(paths, p)
			fmt.Fprintln(&ask, blobs[p])
		}
	}
	files := map[string]string{}
	if len(paths) == 0 {
		return files, nil
	}
	if out, err = s.git(ctx, &ask, "cat-file", "--batch"); err != nil {
		return nil, err
	}
	r := bufio.NewReader(bytes.NewReader(out))
	for _, p := range paths {
		head, err := r.ReadString('\n')
		f := strings.Fields(head)
		if err != nil || len(f) != 3 || f[1] != "blob" {
			return nil, fmt.Errorf("%s: %s cannot be read: %q", s.repo, p, head)
		}
		size, err := strconv.Atoi(f[2])
		if err != nil {
			return nil, err
		}
		body := make([]byte, size+1)
		if _, err := io.ReadFull(r, body); err != nil {
			return nil, fmt.Errorf("%s: %s is cut off: %w", s.repo, p, err)
		}
		files[p] = string(body[:size])
	}
	return files, nil
}

// where places a commit that is not on main.
func (s *snapshot) where(ctx context.Context, commit string) place {
	if p, ok := s.places[commit]; ok {
		return p
	}
	if !commitRE.MatchString(commit) || s.have(ctx, commit) != nil {
		return unknown // not remembered: it may be there next time
	}
	p := dropped
	if _, err := s.git(ctx, nil, "merge-base", "--is-ancestor", s.tip, commit); err == nil {
		p = ahead
	}
	s.places[commit] = p
	return p
}

// have makes sure a commit is in the mirror. A forge usually still serves a commit that
// no branch holds, and also one that only a fork has: having it does not make it the
// repository's own.
func (s *snapshot) have(ctx context.Context, commit string) error {
	if _, err := s.git(ctx, nil, "cat-file", "-e", commit+"^{commit}"); err == nil {
		return nil
	}
	return s.forge.fetch(ctx, s.repo, s.dir, commit)
}

// paths lists the files that differ between two commits.
func (s *snapshot) paths(ctx context.Context, from, to string) ([]string, error) {
	key := from + ".." + to
	if p, ok := s.changed[key]; ok || from == to {
		return p, nil
	}
	out, err := s.git(ctx, nil, "diff", "--name-only", "-z", "--no-renames", "--no-ext-diff", from, to, "--")
	if err != nil {
		return nil, err
	}
	p := strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
	s.changed[key] = p
	return p, nil
}

// resolver turns a check's declared sources into commits, before the run is made. It
// looks at each other repository at most once per poll, and only when a check that is
// about to run reads it, so one that is down stops nothing else.
type resolver struct {
	forge  *Forge
	others map[string]*snapshot
	tags   map[string]map[string]string // of each repository that a pin names: tag to commit
	errs   map[string]error
	found  map[string]string // subject repository, commit and source: its commit
	failed map[string]error
}

func newResolver(f *Forge) *resolver {
	return &resolver{f, map[string]*snapshot{}, map[string]map[string]string{}, map[string]error{}, map[string]string{}, map[string]error{}}
}

func (r *resolver) other(ctx context.Context, repo string) (*snapshot, error) {
	if r.others[repo] == nil && r.errs[repo] == nil {
		r.others[repo], r.errs[repo] = r.forge.look(ctx, repo)
	}
	return r.others[repo], r.errs[repo]
}

func (r *resolver) sources(ctx context.Context, s *snapshot, c v1alpha1.Check, subject string) ([]v1alpha1.ResolvedSource, error) {
	if _, ok := s.history.Position(subject); !ok {
		return nil, fmt.Errorf("%w: the subject commit %s is not in the history of %s's main", errInput, subject, s.repo)
	}
	out := []v1alpha1.ResolvedSource{{Repo: s.repo, Commit: subject}}
	for _, src := range c.Sources[1:] {
		key := s.repo + " " + subject + " " + src.Repo + " " + src.At
		if r.found[key] == "" && r.failed[key] == nil {
			r.found[key], r.failed[key] = r.source(ctx, s, src, subject)
		}
		if err := r.failed[key]; err != nil {
			kind := errLook
			if errors.Is(err, errInput) {
				kind = errInput
			}
			return nil, fmt.Errorf("%w: source %s at %s for %s: %s", kind, src.Repo, src.At, subject, strings.TrimPrefix(err.Error(), "INPUT: "))
		}
		out = append(out, v1alpha1.ResolvedSource{Repo: src.Repo, Commit: r.found[key]})
	}
	return out, nil
}

func (r *resolver) source(ctx context.Context, s *snapshot, src v1alpha1.CheckSource, subject string) (string, error) {
	file, isPin := strings.CutPrefix(src.At, "pin:")
	if !isPin && src.At != "main" {
		return "", errors.New("only main and pin:<file> can be resolved")
	}
	if isPin {
		return r.pin(ctx, s, src.Repo, file, subject)
	}
	// That repository's main as it was when the subject was committed. First parents
	// only: a side branch may hold an older date and yet have been merged later.
	when, err := s.git(ctx, nil, "show", "-s", "--format=%ct", subject)
	if err != nil {
		return "", err
	}
	o, err := r.other(ctx, src.Repo)
	if err != nil {
		return "", err
	}
	// --min-age keeps a commit with the same date.
	out, err := o.git(ctx, nil, "rev-list", "--max-count=1", "--first-parent", "--min-age="+strings.TrimSpace(string(when)), o.tip)
	if commit := strings.TrimSpace(string(out)); err != nil || commit != "" {
		return commit, err
	}
	return "", fmt.Errorf("%w: its main has no commit as old as the subject", errInput)
}

// pin reads the version a pin file gives another repository. The forge serves the commits
// of forks too, so a commit counts only when that repository's main or one of its tags has it.
func (r *resolver) pin(ctx context.Context, s *snapshot, repo, file, subject string) (string, error) {
	entry, err := s.git(ctx, nil, "ls-tree", "-z", subject, "--", file)
	if err != nil {
		return "", err
	}
	if len(entry) == 0 {
		return "", fmt.Errorf("%w: the subject has no %s", errInput, file)
	}
	text, err := s.git(ctx, nil, "cat-file", "blob", subject+":"+file)
	if err != nil {
		return "", err
	}
	ref, err := pinned(string(text), repo)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errInput, err)
	}
	if r.tags[repo] == nil {
		if r.tags[repo], err = r.forge.tags(ctx, repo); err != nil {
			return "", err
		}
	}
	if !commitRE.MatchString(ref) {
		if commit := r.tags[repo][ref]; commit != "" {
			return commit, nil
		}
		return "", fmt.Errorf("%w: there is no tag %s", errInput, ref)
	}
	for _, commit := range r.tags[repo] {
		if commit == ref {
			return ref, nil
		}
	}
	o, err := r.other(ctx, repo)
	if err != nil {
		return "", err
	}
	if _, ok := o.history.Position(ref); !ok {
		return "", fmt.Errorf("%w: %s is neither on its main nor the commit of a tag", errInput, ref)
	}
	return ref, nil
}

// pinned finds the line of a pin file that names a repository, by its full or its short
// name, and returns the tag or commit beside it.
func pinned(text, repo string) (string, error) {
	_, short, _ := strings.Cut(repo, "/")
	ref := ""
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != repo && f[0] != short {
			continue
		}
		if ref != "" && ref != f[1] {
			return "", fmt.Errorf("the pin file gives %s two versions", repo)
		}
		ref = f[1]
	}
	if ref == "" {
		return "", fmt.Errorf("the pin file has no line for %s", repo)
	}
	return ref, nil
}
