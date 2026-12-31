package tree

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/medici-finance/assay/statusgen/child"
)

// source is where files come from: the working tree, or one commit. Paths are slash-separated
// and relative to the repository root. A missing file is fs.ErrNotExist, nothing else is.
type source interface {
	list(dir string) ([]entry, error) // name order
	read(p string) ([]byte, error)
	fetch(paths []string) // hint: these will be read next
	exists(p string) bool
	paths() (map[string]PathKind, error)
}

type entry struct {
	name string
	dir  bool
}

// each runs f(0..n-1) on every core and waits.
func each(n int, f func(int)) {
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), n) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				f(i)
			}
		})
	}
	wg.Wait()
}

type disk struct {
	root string
	all  map[string]PathKind
}

func (d *disk) list(dir string) ([]entry, error) {
	es, err := os.ReadDir(filepath.Join(d.root, dir))
	out := make([]entry, 0, len(es))
	for _, e := range es {
		out = append(out, entry{e.Name(), e.IsDir()})
	}
	return out, err
}

func (d *disk) read(p string) ([]byte, error) { return os.ReadFile(filepath.Join(d.root, p)) }
func (d *disk) fetch([]string)                {}

// exists asks the disk only about what the listing does not have: links out of the repository,
// through a symlink, or into a nested checkout.
func (d *disk) exists(p string) bool {
	if d.all[p] != Absent {
		return true
	}
	_, err := os.Stat(filepath.Join(d.root, p))
	return err == nil
}

// paths lists the working tree, level by level. Nested checkouts are somebody else's files.
func (d *disk) paths() (map[string]PathKind, error) {
	d.all = map[string]PathKind{".": Dir}
	var first error
	var mu sync.Mutex
	for level := []string{"."}; len(level) > 0; {
		var next []string
		each(len(level), func(i int) {
			dir := level[i]
			es, err := os.ReadDir(filepath.Join(d.root, dir))
			kinds := make([]PathKind, len(es))
			for j, e := range es {
				if kinds[j] = File; e.IsDir() {
					kinds[j] = Dir
				} else if fi, ferr := e.Info(); ferr == nil && fi.Mode()&0o111 != 0 && fi.Mode().IsRegular() {
					kinds[j] = Exec
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil && first == nil {
				first = err
			}
			if dir != "." && slices.ContainsFunc(es, func(e os.DirEntry) bool { return e.Name() == ".git" }) {
				return
			}
			for j, e := range es {
				if p := path.Join(dir, e.Name()); e.Name() != ".git" {
					if d.all[p] = kinds[j]; kinds[j] == Dir {
						next = append(next, p)
					}
				}
			}
		})
		level = next
	}
	return d.all, first
}

// commit reads one revision through `git cat-file`.
type commit struct {
	rev   string
	blobs map[string]string // path → object
	kinds map[string]PathKind
	dirs  map[string][]entry
	mu    sync.Mutex
	have  map[string][]byte
	cat   *catFile
}

// openCommit lists rev. cat reads its files.
func openCommit(ctx context.Context, root, rev string, cat *catFile) (*commit, error) {
	out, err := git(ctx, root, "ls-tree", "-r", "-z", rev)
	if err != nil {
		return nil, err
	}
	n := bytes.Count(out, []byte{0})
	c := &commit{rev: rev, cat: cat, blobs: make(map[string]string, n), kinds: make(map[string]PathKind, n+n/4), dirs: map[string][]entry{}, have: map[string][]byte{}}
	c.kinds["."] = Dir
	for _, l := range bytes.Split(out, []byte{0}) {
		meta, p, ok := strings.Cut(string(l), "\t")
		if f := strings.Fields(meta); ok && len(f) == 3 {
			c.blobs[p] = f[2]
			if c.kinds[p] = File; f[0] == "100755" {
				c.kinds[p] = Exec
			}
			c.add(p, false)
		}
	}
	for _, es := range c.dirs {
		slices.SortFunc(es, func(a, b entry) int { return strings.Compare(a.name, b.name) })
	}
	return c, nil
}

func (c *commit) add(p string, dir bool) {
	d := path.Dir(p)
	_, seen := c.dirs[d]
	c.dirs[d] = append(c.dirs[d], entry{path.Base(p), dir})
	if !seen && d != "." {
		c.kinds[d] = Dir
		c.add(d, true)
	}
}

func (c *commit) list(dir string) ([]entry, error) {
	es, ok := c.dirs[path.Clean(dir)]
	if !ok {
		return nil, fmt.Errorf("%s at %s: %w", dir, c.rev, fs.ErrNotExist)
	}
	return es, nil
}

func (c *commit) exists(p string) bool                { return c.kinds[path.Clean(p)] != Absent }
func (c *commit) paths() (map[string]PathKind, error) { return c.kinds, nil }

func (c *commit) read(p string) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if b, ok := c.have[p]; ok {
		return b, nil
	}
	h, ok := c.blobs[p]
	if !ok {
		return nil, fmt.Errorf("%s at %s: %w", p, c.rev, fs.ErrNotExist)
	}
	b, err := c.cat.get([]string{h})
	if err != nil {
		return nil, err
	}
	c.have[p] = b[0].data
	return b[0].data, nil
}

func (c *commit) fetch(paths []string) {
	c.mu.Lock()
	var want, hash []string
	for _, p := range paths {
		if h, ok := c.blobs[p]; ok && c.have[p] == nil {
			want, hash = append(want, p), append(hash, h)
		}
	}
	c.mu.Unlock()
	got, err := c.cat.get(hash)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil { // else the read that follows reports it
		for i, p := range want {
			c.have[p] = got[i].data
		}
	}
}

// catFile are a few long-lived `git cat-file --batch-command`. Git finds an object on one core, so
// whoever asks while the first is busy gets another one.
type catFile struct{ *gits }

type gits struct {
	start func() (*oneGit, error)
	bare  bool         // there is no working tree, so git ends at a path that starts with ./
	free  chan *oneGit // its size is how many there may be
	mu    sync.Mutex
	all   []*oneGit
	err   error // of one that broke off; then nothing more is read
}

type oneGit struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
	end io.Closer // of out: a program that git started may hold the other end
}

// cat reads all that comes from git, as long as the tree is in use.
func (t *Tree) cat() (*catFile, error) {
	t.Share()
	c, err := t.objects()
	t.failed.note("git cat-file", err)
	t.failed.mu.Lock()
	defer t.failed.mu.Unlock()
	t.failed.cat = c
	return c, err
}

func objectsOf(root string) func() (*catFile, error) {
	return sync.OnceValues(func() (*catFile, error) { return openCat(context.Background(), root) })
}

// commits reads each commit once, with the gits of the tree.
func (t *Tree) commits(ctx context.Context) func(hash string) (*commit, error) {
	type opened struct {
		at  *commit
		err error
	}
	var known memo[string, opened]
	return func(hash string) (*commit, error) {
		got := known.get(hash, func() opened {
			cat, err := t.cat()
			if err != nil {
				return opened{nil, err}
			}
			at, err := openCommit(ctx, t.Root, hash, cat)
			return opened{at, err}
		})
		return got.at, got.err
	}
}

func openCat(ctx context.Context, root string) (*catFile, error) {
	c := &catFile{&gits{free: make(chan *oneGit, min(4, runtime.GOMAXPROCS(0))), bare: isBare(root)}}
	c.start = func() (*oneGit, error) {
		one := &oneGit{cmd: GitCmd(ctx, root, "cat-file", "--batch-command")}
		var err error
		if one.in, err = one.cmd.StdinPipe(); err != nil {
			return nil, err
		}
		p, err := one.cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		one.out, one.end = bufio.NewReaderSize(p, 1<<20), p
		return one, one.cmd.Start()
	}
	first, err := c.take()
	if err != nil {
		return nil, err
	}
	c.free <- first
	// Its trees read from it until nobody has one any more, and a program that runs for days loads many.
	runtime.AddCleanup(c, func(g *gits) { g.close() }, c.gits)
	return c, nil
}

// isBare: root is a repository itself, by the files that git goes by, and has none in it.
func isBare(root string) bool {
	there := func(p string) bool { _, err := os.Stat(filepath.Join(root, p)); return err == nil }
	return !there(".git") && there("HEAD") && there("objects") && there("refs")
}

// take waits for one that is free, unless there may be one more.
func (g *gits) take() (*oneGit, error) {
	select {
	case one := <-g.free:
		return one, nil
	default:
	}
	g.mu.Lock()
	if len(g.all) < cap(g.free) {
		one, err := g.start()
		if err == nil {
			g.all = append(g.all, one)
		}
		if err == nil || len(g.all) == 0 {
			g.mu.Unlock()
			return one, err
		}
	}
	g.mu.Unlock()
	return <-g.free, nil
}

// broken keeps the first error.
func (g *gits) broken(err error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.err = cmp.Or(g.err, err)
	return g.err
}

var errNoObject = errors.New("no such object")

type object struct {
	hash string
	kind string // blob, tree or commit
	data []byte
}

// get returns the objects in order. Anything but a full answer is an error for all of them.
func (c *catFile) get(names []string) ([]object, error) { return c.ask("contents", names) }

// info is get without the texts, of which git may have to send the same one many times.
func (c *catFile) info(names []string) ([]object, error) { return c.ask("info", names) }

// catPart is how many objects are worth another git.
const catPart = 256

func (c *catFile) ask(what string, names []string) ([]object, error) {
	if len(names) == 0 {
		return nil, nil
	}
	if slices.ContainsFunc(names, func(n string) bool { return strings.Contains(n, ":./") }) && c.bare {
		names = slices.Clone(names) // its root is the top of the repository, so the path is the same without
		for i, n := range names {
			names[i] = strings.Replace(n, ":./", ":", 1)
		}
	}
	if slices.ContainsFunc(names, func(n string) bool { return strings.ContainsFunc(n, unicode.IsControl) }) {
		return nil, errors.New("git cat-file: a name with a control character cannot be asked for") // after a line break it answers twice
	}
	out := make([]object, len(names))
	parts := slices.Collect(slices.Chunk(names, catPart))
	each(len(parts), func(i int) {
		one, err := c.take()
		if err != nil {
			_ = c.broken(err)
			return
		}
		defer func() { c.free <- one }()
		if err := c.broken(nil); err != nil {
			return
		}
		if err := one.ask(what, parts[i], out[i*catPart:]); err != nil {
			_ = c.broken(err)
		}
	})
	if err := c.broken(nil); err != nil {
		return nil, err
	}
	for i, o := range out {
		if o.hash == "" {
			return out, fmt.Errorf("%s: %w", names[i], errNoObject)
		}
	}
	return out, nil
}

// ask fills out with the objects; one that does not exist stays empty.
func (g *oneGit) ask(what string, names []string, out []object) error {
	late := time.AfterFunc(gitLimit, func() { _, _ = g.cmd.Process.Kill(), g.end.Close() })
	defer late.Stop()
	go func() { _, _ = io.WriteString(g.in, what+" "+strings.Join(names, "\n"+what+" ")+"\n") }()
	for i, n := range names {
		h, err := g.out.ReadString('\n')
		if err != nil {
			return fmt.Errorf("git cat-file: %w", err)
		}
		f := strings.Fields(h)
		size, err := strconv.Atoi(f[len(f)-1])
		if err != nil {
			continue // "<name> missing"
		}
		if what == "info" {
			out[i] = object{hash: f[0], kind: f[1]}
			continue
		}
		data := make([]byte, size+1)
		if _, err = io.ReadFull(g.out, data); err != nil {
			return fmt.Errorf("git cat-file %s: %w", n, err)
		}
		out[i] = object{f[0], f[1], data[:size:size]}
	}
	return nil
}

// madeAt is the time that a commit gives for itself.
func (c *catFile) madeAt(commit string) (at time.Time, err error) {
	got, err := c.get([]string{commit})
	if err != nil {
		return at, err
	}
	head, _, _ := strings.Cut(string(got[0].data), "\n\n")
	for line := range strings.SplitSeq(head, "\n") {
		if f := strings.Fields(line); got[0].kind == "commit" && len(f) > 3 && f[0] == "committer" {
			if sec, err := strconv.ParseInt(f[len(f)-2], 10, 64); err == nil {
				return time.Unix(sec, 0).UTC(), nil
			}
		}
	}
	return at, fmt.Errorf("%s is no commit", commit)
}

func (g *gits) close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, one := range g.all {
		_ = one.in.Close()
		_ = one.cmd.Wait()
	}
}

// GitCmd is git at root; starting it here and nowhere else keeps its settings the same for all.
func GitCmd(ctx context.Context, root string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, "git", append([]string{"-C", root, "-c", "core.quotePath=false", "-c", "diff.algorithm=myers", "-c", "log.showRoot=true"}, args...)...)
	c.Env = GitEnv(os.Environ())
	return c
}

// gitKeeps are the settings of git that a caller may bring along: who commits, how to reach the
// forge, and which configuration files count.
var gitKeeps = strings.Fields("GIT_AUTHOR_ GIT_COMMITTER_ GIT_SSH GIT_SSL_ GIT_ASKPASS GIT_HTTP_ GIT_PROXY_ GIT_CONFIG_ GIT_EXEC_PATH GIT_TERMINAL_PROMPT GIT_TRACE GIT_CURL_")

// GitEnv is env for a git that reads the repository it is pointed at and history as it was
// committed. Any other GIT_ variable, a replace ref or a graft could show it something else.
func GitEnv(env []string) []string {
	out := slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		return strings.HasPrefix(kv, "GIT_") && !slices.ContainsFunc(gitKeeps, func(p string) bool { return strings.HasPrefix(kv, p) })
	})
	return append(out, "GIT_NO_REPLACE_OBJECTS=1", "GIT_GRAFT_FILE="+filepath.Join(os.DevNull, "none"), "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
}

// NoRepo reports that root is in no repository, from what git said when it failed there: then there is
// nothing to ask it. Git says the same of a broken one, but then a .git stands in root or above it.
func NoRepo(root, said string) bool {
	if !strings.Contains(said, "not a git repository") {
		return false
	}
	at, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	for ; ; at = filepath.Dir(at) {
		if _, err := os.Lstat(filepath.Join(at, ".git")); !errors.Is(err, fs.ErrNotExist) {
			return false
		}
		if filepath.Dir(at) == at {
			return true
		}
	}
}

// absent reports that git looked for one thing and it is not there. Any other failure says nothing.
func absent(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 1
}

// gitLimit is how long one read may take. On a busy machine git needs minutes for a long history.
var gitLimit = 5 * time.Minute

func git(ctx context.Context, root string, args ...string) (out []byte, err error) {
	err = gitRead(ctx, root, nil, func(p io.Reader) (err error) {
		out, err = io.ReadAll(p)
		return err
	}, args...)
	return out, err
}

// gitRead lets read take what git says while it says it, and asks it about what is in from.
func gitRead(ctx context.Context, root string, from io.Reader, read func(io.Reader) error, args ...string) error {
	return child.Within(ctx, gitLimit, "git "+args[0], func(ctx context.Context) error {
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		c := GitCmd(ctx, root, args...)
		var e bytes.Buffer
		c.Stdin, c.Stderr, c.WaitDelay = from, &e, time.Second
		p, err := c.StdoutPipe()
		if err != nil {
			return err
		}
		if err := c.Start(); err != nil {
			return fmt.Errorf("git %s: %w", args[0], err)
		}
		err = read(p)
		if err != nil {
			stop() // nobody takes the rest
		}
		if ended := c.Wait(); ended != nil && err == nil {
			first, _, _ := strings.Cut(strings.TrimSpace(e.String()), "\n")
			return fmt.Errorf("git %s: %s (%w)", args[0], first, ended)
		}
		return err
	})
}
