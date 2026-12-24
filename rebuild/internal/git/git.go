// Package git reads repositories without running git.
package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-git/go-billy/v5/osfs"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	fdiff "github.com/go-git/go-git/v5/plumbing/format/diff"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage"
	"github.com/go-git/go-git/v5/storage/filesystem"
	"github.com/go-git/go-git/v5/storage/filesystem/dotgit"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

type Repo struct {
	repo *gogit.Repository
	dir  string
}

// Objects keeps what was read, for repositories that share one object store.
type Objects = cache.Object

// Open opens the checkout whose root is dir. It does not look in parent directories.
func Open(dir string) (*Repo, error) { return OpenSharing(dir, NewObjects()) }

func NewObjects() Objects { return cache.NewObjectLRUDefault() }

// OpenSharing is Open for one of many worktrees of a repository.
func OpenSharing(dir string, objects Objects) (*Repo, error) {
	gitDir, err := gitDirOf(dir)
	if err != nil {
		return nil, fmt.Errorf("gitcore: open %s: %w", dir, err)
	}
	r, err := gogit.Open(storer(gitDir, objects), osfs.New(dir))
	if err != nil {
		return nil, fmt.Errorf("gitcore: open %s: %w", dir, err)
	}
	return &Repo{r, dir}, nil
}

func gitDirOf(root string) (string, error) {
	path := filepath.Join(root, ".git")
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return path, err
	}
	return kit.GitdirPointer(path)
}

// commonDirOf is the directory a linked worktree shares with its repository, or "" in the repository itself.
func commonDirOf(gitDir string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(gitDir, "commondir"))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	common := strings.TrimSpace(string(raw))
	if !filepath.IsAbs(common) {
		common = filepath.Join(gitDir, common)
	}
	return filepath.Clean(common), nil
}

// Dir is the .git directory of dir's checkout: a linked worktree's own, under the shared one.
func Dir(dir string) (string, error) {
	top, err := kit.Toplevel(dir)
	if err != nil {
		return "", err
	}
	gitDir, err := gitDirOf(top)
	if err != nil {
		return "", fmt.Errorf("gitcore: git-dir %s: %w", dir, err)
	}
	return realPath(gitDir), nil
}

func realPath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return p
}

// CommonDir is the .git directory that every worktree of dir's repository shares.
func CommonDir(dir string) (string, error) {
	top, err := kit.Toplevel(dir)
	if err != nil {
		return "", err
	}
	gitDir, err := gitDirOf(top)
	common := ""
	if err == nil {
		common, err = commonDirOf(gitDir)
	}
	if err != nil {
		return "", fmt.Errorf("gitcore: common-dir %s: %w", dir, err)
	}
	if common == "" {
		common = gitDir
	}
	return realPath(common), nil
}

func storer(gitDir string, objects Objects) storage.Storer {
	fs, common := osfs.New(gitDir), gitDir
	if c, err := commonDirOf(gitDir); err == nil && c != "" && c != gitDir {
		fs, common = dotgit.NewRepositoryFilesystem(osfs.New(gitDir), osfs.New(c)), c
	}
	alt, _ := alternatesFS(filepath.Join(common, "objects"))
	st := filesystem.NewStorageWithOptions(fs, objects, filesystem.Options{AlternatesFS: alt})
	if alt == nil {
		return tolerantStorer{st}
	}
	return tolerantStorer{alternateStorer{st, &alternateReader{
		objects: &st.ObjectStorage, dir: dotgit.NewWithOptions(fs, dotgit.Options{AlternatesFS: alt}), cache: objects}}}
}

// tolerantStorer hides extensions.worktreeConfig, which go-git refuses to open a repository with.
type tolerantStorer struct{ storage.Storer }

func (s tolerantStorer) Config() (*config.Config, error) {
	cfg, err := s.Storer.Config()
	if err != nil || cfg == nil || cfg.Raw == nil || !cfg.Raw.HasSection("extensions") {
		return cfg, err
	}
	section := cfg.Raw.Section("extensions")
	kept := section.Options[:0:0]
	for _, o := range section.Options {
		if !strings.EqualFold(o.Key, "worktreeConfig") {
			kept = append(kept, o)
		}
	}
	section.Options = kept
	return cfg, nil
}

func (r *Repo) Resolve(rev string) (string, error) {
	h, err := r.repo.ResolveRevision(plumbing.Revision(rev))
	if err != nil {
		return "", fmt.Errorf("gitcore: resolve %q: %w", rev, err)
	}
	return h.String(), nil
}

// LocalRef is the object a ref names by itself: a symbolic or missing one is an error.
func (r *Repo) LocalRef(name string) (string, error) {
	ref, err := r.repo.Reference(plumbing.ReferenceName(name), false)
	if err != nil {
		return "", err
	}
	if ref.Type() != plumbing.HashReference {
		return "", fmt.Errorf("local ref %s is symbolic", name)
	}
	return ref.Hash().String(), nil
}

func (r *Repo) Head() (string, error) {
	ref, err := r.repo.Head()
	if err != nil {
		return "", err
	}
	return ref.Hash().String(), nil
}

// Has is whether a revision has a file or directory at path.
func (r *Repo) Has(rev, path string) bool {
	t, err := r.tree(rev)
	if err == nil {
		_, err = t.FindEntry(path)
	}
	return err == nil
}

func (r *Repo) commit(rev string) (*object.Commit, error) {
	id, err := r.Resolve(rev)
	if err != nil {
		return nil, err
	}
	c, err := r.repo.CommitObject(plumbing.NewHash(id))
	if err != nil {
		return nil, fmt.Errorf("gitcore: commit %s: %w", id, err)
	}
	return c, nil
}

func (r *Repo) tree(rev string) (*object.Tree, error) {
	c, err := r.commit(rev)
	if err != nil {
		return nil, err
	}
	t, err := c.Tree()
	if err != nil {
		return nil, fmt.Errorf("gitcore: tree at %s: %w", c.Hash, err)
	}
	return t, nil
}

func (r *Repo) CommitMessage(rev string) (string, error) {
	c, err := r.commit(rev)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(c.Message, "\r\n", "\n"), nil
}

// FileAt is the content of path in a revision.
func (r *Repo) FileAt(rev, path string) (string, error) {
	t, err := r.tree(rev)
	if err != nil {
		return "", err
	}
	f, err := t.File(path)
	if err != nil {
		return "", fmt.Errorf("gitcore: file %s at %s: %w", path, rev, err)
	}
	text, err := f.Contents()
	if err != nil {
		return "", fmt.Errorf("gitcore: read %s at %s: %w", path, rev, err)
	}
	return text, nil
}

// RegularFileAt is FileAt for a plain file of at most limit bytes; a link or a larger file is an error.
func (r *Repo) RegularFileAt(rev, path string, limit int64) (string, error) {
	t, err := r.tree(rev)
	if err != nil {
		return "", err
	}
	f, err := t.File(path)
	if err != nil {
		return "", err
	}
	if f.Mode != filemode.Regular && f.Mode != filemode.Executable || f.Size > limit {
		return "", fmt.Errorf("gitcore: file %s at %s is not a regular file of at most %d bytes", path, rev, limit)
	}
	return f.Contents()
}

// walk visits every commit reachable from an id, in the order git log would, until fn returns an error.
func (r *Repo) walk(id string, fn func(c *object.Commit) error) error {
	commits, err := r.repo.Log(&gogit.LogOptions{From: plumbing.NewHash(id)})
	if err != nil {
		return err
	}
	defer commits.Close()
	return commits.ForEach(fn)
}

// Log is every commit reachable from rev, in the order git log would walk them.
func (r *Repo) Log(rev string) (ids []string, err error) {
	id, err := r.Resolve(rev)
	if err != nil {
		return nil, err
	}
	if err := r.walk(id, func(c *object.Commit) error { ids = append(ids, c.Hash.String()); return nil }); err != nil {
		return nil, fmt.Errorf("gitcore: log %s: %w", rev, err)
	}
	return ids, nil
}

func (r *Repo) MergeBase(a, b string) (string, error) {
	// Both names are resolved before either commit is read: the first unknown name is the one reported.
	ids := [2]string{a, b}
	for i, rev := range ids {
		id, err := r.Resolve(rev)
		if err != nil {
			return "", err
		}
		ids[i] = id
	}
	ca, err := r.commit(ids[0])
	if err != nil {
		return "", err
	}
	cb, err := r.commit(ids[1])
	if err != nil {
		return "", err
	}
	bases, err := ca.MergeBase(cb)
	if err != nil {
		return "", fmt.Errorf("gitcore: merge-base %s %s: %w", a, b, err)
	}
	if len(bases) == 0 {
		return "", fmt.Errorf("gitcore: merge-base %s %s: no common ancestor", a, b)
	}
	return bases[0].Hash.String(), nil
}

// changes finds renames at half similarity, as git does.
func (r *Repo) changes(from, to string) (object.Changes, error) {
	a, err := r.tree(from)
	if err != nil {
		return nil, err
	}
	b, err := r.tree(to)
	if err != nil {
		return nil, err
	}
	changes, err := object.DiffTreeWithOptions(context.Background(), a, b, &object.DiffTreeOptions{DetectRenames: true, RenameScore: 50})
	if err != nil {
		return nil, fmt.Errorf("gitcore: diff %s..%s: %w", from, to, err)
	}
	return changes, nil
}

// Diff is the unified diff between two revisions.
func (r *Repo) Diff(from, to string, contextLines int) (string, error) {
	changes, err := r.changes(from, to)
	if err != nil {
		return "", err
	}
	fail := func(what string, err error) (string, error) {
		return "", fmt.Errorf("gitcore: diff %s..%s: %s%w", from, to, what, err)
	}
	patch, err := changes.PatchContext(context.Background())
	if err != nil {
		return fail("patch: ", err)
	}
	var out strings.Builder
	if err := fdiff.NewUnifiedEncoder(&out, contextLines).Encode(patch); err != nil {
		return fail("encode: ", err)
	}
	return out.String(), nil
}

// alternateStorer also finds objects in the stores that objects/info/alternates names, at any depth.
type alternateStorer struct {
	storage.Storer
	reader *alternateReader
}

func (s alternateStorer) EncodedObject(t plumbing.ObjectType, h plumbing.Hash) (plumbing.EncodedObject, error) {
	obj, err := s.reader.lookup(h, map[string]bool{})
	if err == nil && t != plumbing.AnyObject && obj.Type() != t {
		return nil, plumbing.ErrObjectNotFound
	}
	return obj, err
}

type alternateReader struct {
	objects  *filesystem.ObjectStorage
	dir      *dotgit.DotGit
	cache    cache.Object
	loaded   bool
	children []*alternateReader
}

func (r *alternateReader) lookup(h plumbing.Hash, seen map[string]bool) (plumbing.EncodedObject, error) {
	root := r.dir.Fs().Root()
	if seen[root] {
		return nil, plumbing.ErrObjectNotFound
	}
	seen[root] = true
	if err := r.objects.HasEncodedObject(h); err == nil {
		return r.objects.EncodedObject(plumbing.AnyObject, h)
	} else if !errors.Is(err, plumbing.ErrObjectNotFound) {
		return nil, err
	}
	if !r.loaded {
		r.loaded = true
		dirs, _ := r.dir.Alternates()
		for _, dir := range dirs {
			r.children = append(r.children, &alternateReader{objects: filesystem.NewObjectStorage(dir, r.cache), dir: dir, cache: r.cache})
		}
	}
	for _, child := range r.children {
		if obj, err := child.lookup(h, seen); !errors.Is(err, plumbing.ErrObjectNotFound) {
			return obj, err
		}
	}
	return nil, plumbing.ErrObjectNotFound
}

// DirectRef reads a reference that names an object itself. A symbolic one is an error. A damaged loose file may read as
// absent or as a zero id, so a caller that deletes on this answer must check for both.
func (r *Repo) DirectRef(name string) (id string, exists bool, err error) {
	ref, err := r.repo.Reference(plumbing.ReferenceName(name), false)
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if ref.Type() != plumbing.HashReference {
		return "", true, fmt.Errorf("local ref %s is symbolic", name)
	}
	return ref.Hash().String(), true, nil
}

func ValidRefName(name string) error { return plumbing.ReferenceName(name).Validate() }

// ValidID reports a full object id that is not all zeros.
func ValidID(id string) bool {
	h := plumbing.NewHash(id)
	return !h.IsZero() && h.String() == id
}

// Commit writes what is staged as a commit on HEAD with exactly these parents, by the configured author.
func (r *Repo) Commit(message string, parents ...string) (string, error) {
	fail := func(err error) (string, error) { return "", fmt.Errorf("gitcore: commit: %w", err) }
	wt, err := r.repo.Worktree()
	if err != nil {
		return fail(err)
	}
	var ids []plumbing.Hash
	for _, p := range parents {
		id, err := r.Resolve(p)
		if err != nil {
			return fail(fmt.Errorf("parent %q: %w", p, err))
		}
		ids = append(ids, plumbing.NewHash(id))
	}
	id, err := wt.Commit(message, &gogit.CommitOptions{Parents: ids})
	if err != nil {
		return fail(err)
	}
	return id.String(), nil
}
