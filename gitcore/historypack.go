package gitcore

import (
	"cmp"
	"fmt"
	"io"
	"sort"
	"strings"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/format/index"
	"github.com/go-git/go-git/v5/plumbing/format/packfile"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/revlist"
	"github.com/go-git/go-git/v5/plumbing/storer"
)

// HistoryRef is one ref a history pack carries besides the admitted source: a
// tag under the namespace HistoryTags listed, by full name and object id.
type HistoryRef struct {
	Name string
	Hash string
}

// historyTagPrefixProblem accepts only a tag namespace: "refs/tags/<path>/".
func historyTagPrefixProblem(prefix string) error {
	rest, ok := strings.CutPrefix(prefix, "refs/tags/")
	if !ok || rest == "" || !strings.HasSuffix(prefix, "/") ||
		plumbing.ReferenceName(strings.TrimSuffix(prefix, "/")).Validate() != nil {
		return fmt.Errorf("gitcore: history tag namespace %q is not refs/tags/<path>/", prefix)
	}
	return nil
}

// historyRefProblem accepts a ref only inside prefix, with a valid name and a
// full object id.
func historyRefProblem(prefix string, ref HistoryRef) error {
	if !strings.HasPrefix(ref.Name, prefix) || len(ref.Name) == len(prefix) ||
		plumbing.ReferenceName(ref.Name).Validate() != nil || !isFullHex(ref.Hash) {
		return fmt.Errorf("gitcore: history ref %q -> %q is not a tag under %s", ref.Name, ref.Hash, prefix)
	}
	return nil
}

// HistoryTags lists home's tags under prefix (a refs/tags/<path>/ namespace),
// sorted by name. A tag that does not peel to a commit is refused.
func HistoryTags(home, prefix string) ([]HistoryRef, error) {
	if err := historyTagPrefixProblem(prefix); err != nil {
		return nil, err
	}
	r, err := Open(home)
	if err != nil {
		return nil, err
	}
	if closer, ok := r.repo.Storer.(io.Closer); ok {
		defer func() { _ = closer.Close() }()
	}
	iter, err := r.repo.Storer.IterReferences()
	if err != nil {
		return nil, err
	}
	var refs []HistoryRef
	err = iter.ForEach(func(ref *plumbing.Reference) error {
		name := ref.Name().String()
		if !strings.HasPrefix(name, prefix) {
			return nil
		}
		if ref.Type() != plumbing.HashReference {
			return fmt.Errorf("gitcore: history tag %s is a symbolic ref", name)
		}
		h := HistoryRef{Name: name, Hash: ref.Hash().String()}
		if err := historyRefProblem(prefix, h); err != nil {
			return err
		}
		if _, err := peelToCommit(r.repo.Storer, ref.Hash()); err != nil {
			return fmt.Errorf("gitcore: history tag %s: %w", name, err)
		}
		refs = append(refs, h)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].Name < refs[j].Name })
	return refs, nil
}

// peelToCommit follows annotated tags from h to the commit they name.
func peelToCommit(s storer.EncodedObjectStorer, h plumbing.Hash) (*object.Commit, error) {
	for range 16 {
		o, err := object.GetObject(s, h)
		if err != nil {
			return nil, err
		}
		switch o := o.(type) {
		case *object.Commit:
			return o, nil
		case *object.Tag:
			h = o.Target
		default:
			return nil, fmt.Errorf("%s is a %s, not a commit or a tag of one", h, o.Type())
		}
	}
	return nil, fmt.Errorf("%s: tag chain too deep", h)
}

// WriteHistoryPack exports only objects reachable from the exact current source.
// It copies no repository config, refs, hooks, alternates or credentials and
// starts no native process. The caller owns the writer and publication policy.
func WriteHistoryPack(home, source string, out io.Writer) error {
	return WriteHistoryPackTags(home, source, "", nil, out)
}

// WriteHistoryPackTags is WriteHistoryPack plus the objects reachable from each
// of tags, which must lie under prefix (HistoryTags lists them). The pack
// carries objects only: ReadHistoryPackTags installs the refs.
func WriteHistoryPackTags(home, source, prefix string, tags []HistoryRef, out io.Writer) error {
	if !isFullHex(source) {
		return fmt.Errorf("gitcore: history export requires a full source commit")
	}
	tips, err := historyTips(source, prefix, tags)
	if err != nil {
		return err
	}
	r, err := Open(home)
	if err != nil {
		return err
	}
	if closer, ok := r.repo.Storer.(io.Closer); ok {
		defer func() { _ = closer.Close() }()
	}
	shallow, err := r.repo.Storer.Shallow()
	if err != nil || len(shallow) != 0 {
		return fmt.Errorf("gitcore: history export requires complete, non-shallow history")
	}
	head, err := r.repo.Head()
	if err != nil || head.Hash().String() != source {
		return fmt.Errorf("gitcore: history export HEAD is not the admitted source")
	}
	loads := &treeLoads{EncodedObjectStorer: r.repo.Storer}
	objects, err := revlist.Objects(loads, tips, nil)
	if err = cmp.Or(err, loads.problem()); err != nil {
		return fmt.Errorf("gitcore: incomplete source history: %w", err)
	}
	_, err = packfile.NewEncoder(out, r.repo.Storer, false).Encode(objects, 10)
	return err
}

// historyTips is the source followed by each tag's object, every tag checked
// against prefix.
func historyTips(source, prefix string, tags []HistoryRef) ([]plumbing.Hash, error) {
	tips := []plumbing.Hash{plumbing.NewHash(source)}
	if len(tags) == 0 {
		return tips, nil
	}
	if err := historyTagPrefixProblem(prefix); err != nil {
		return nil, err
	}
	for _, tag := range tags {
		if err := historyRefProblem(prefix, tag); err != nil {
			return nil, err
		}
		tips = append(tips, plumbing.NewHash(tag.Hash))
	}
	return tips, nil
}

// ReadHistoryPack imports object data into a new disposable repository. Its tip
// is supplied only by the already admitted source, never a ref in the pack.
// A full reachability walk must succeed before HEAD or the baseline anchor is
// installed. Native Git, network, config and credential resolution are unused.
func ReadHistoryPack(dest, source string, in io.Reader) error {
	return ReadHistoryPackTags(dest, source, "", nil, in)
}

// ReadHistoryPackTags is ReadHistoryPack plus the tags WriteHistoryPackTags
// packed: each must lie under prefix and peel to a commit, and everything it
// reaches must be in the pack, before any ref is installed.
func ReadHistoryPackTags(dest, source, prefix string, tags []HistoryRef, in io.Reader) error {
	if !isFullHex(source) {
		return fmt.Errorf("gitcore: history import requires a full source commit")
	}
	tips, err := historyTips(source, prefix, tags)
	if err != nil {
		return err
	}
	r, err := git.PlainInit(dest, false)
	if err != nil {
		return err
	}
	if closer, ok := r.Storer.(io.Closer); ok {
		defer func() { _ = closer.Close() }()
	}
	if err := packfile.UpdateObjectStorage(r.Storer, in); err != nil {
		return fmt.Errorf("gitcore: invalid history pack: %w", err)
	}
	hash := plumbing.NewHash(source)
	if _, err := r.CommitObject(hash); err != nil {
		return fmt.Errorf("gitcore: history pack does not contain the admitted source: %w", err)
	}
	for _, tag := range tags {
		if _, err := peelToCommit(r.Storer, plumbing.NewHash(tag.Hash)); err != nil {
			return fmt.Errorf("gitcore: history pack tag %s: %w", tag.Name, err)
		}
	}
	loads := &treeLoads{EncodedObjectStorer: r.Storer}
	objects, err := revlist.Objects(loads, tips, nil)
	if err = cmp.Or(err, loads.problem()); err != nil {
		return fmt.Errorf("gitcore: incomplete source history pack: %w", err)
	}
	// revlist reads commits and trees, but only enumerates blob hashes. Require
	// every enumerated object, including blobs, before installing any source ref.
	for _, object := range objects {
		if err := r.Storer.HasEncodedObject(object); err != nil {
			return fmt.Errorf("gitcore: incomplete source history pack: missing reachable object %s: %w", object, err)
		}
	}
	refs := []*plumbing.Reference{
		plumbing.NewHashReference("refs/heads/verification-source", hash),
		plumbing.NewHashReference("refs/remotes/origin/main", hash),
		plumbing.NewSymbolicReference(plumbing.HEAD, "refs/heads/verification-source"),
	}
	for _, tag := range tags {
		refs = append(refs, plumbing.NewHashReference(plumbing.ReferenceName(tag.Name), plumbing.NewHash(tag.Hash)))
	}
	for _, ref := range refs {
		if err := r.Storer.SetReference(ref); err != nil {
			return err
		}
	}
	return nil
}

// WriteHistoryIndex gives a repository ReadHistoryPack imported an index that
// lists exactly the admitted source's tree, so native Git reading it through a
// linked worktree's .git file sees that tree as the staged state (#6998). The
// entries carry no stat data: Git re-reads each file's content before it calls
// one modified, as it does after read-tree, so a work tree at the source reads
// clean and any other reads as changed. It touches no work tree and starts no
// native process.
func WriteHistoryIndex(dest, source string) error {
	if !isFullHex(source) {
		return fmt.Errorf("gitcore: history index requires a full source commit")
	}
	r, err := git.PlainOpen(dest)
	if err != nil {
		return err
	}
	if closer, ok := r.Storer.(io.Closer); ok {
		defer func() { _ = closer.Close() }()
	}
	head, err := r.Head()
	if err != nil || head.Hash().String() != source {
		return fmt.Errorf("gitcore: history index HEAD is not the admitted source")
	}
	commit, err := r.CommitObject(head.Hash())
	if err != nil {
		return err
	}
	loads := &treeLoads{EncodedObjectStorer: r.Storer}
	tree, err := object.GetTree(loads, commit.TreeHash)
	if err != nil {
		return err
	}
	idx := &index.Index{Version: 2}
	walker := object.NewTreeWalker(tree, true, nil)
	defer walker.Close()
	for {
		name, entry, err := walker.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("gitcore: history index: %w", err)
		}
		if entry.Mode == filemode.Dir {
			continue
		}
		idx.Entries = append(idx.Entries, &index.Entry{Name: name, Hash: entry.Hash, Mode: entry.Mode})
	}
	if err := loads.problem(); err != nil {
		return fmt.Errorf("gitcore: history index: %w", err)
	}
	sort.Slice(idx.Entries, func(i, j int) bool { return idx.Entries[i].Name < idx.Entries[j].Name })
	return r.Storer.SetIndex(idx)
}
