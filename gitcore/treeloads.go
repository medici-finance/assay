package gitcore

import (
	"cmp"
	"context"
	"fmt"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/storer"
)

// treeLoads is a store that remembers the first folder it could not load. go-git's tree walker takes such a
// folder for the end of the tree and returns io.EOF, and its diff and its object listing use that walker. So
// whoever walks trees through go-git reads them from here and asks problem when the walk is over.
type treeLoads struct {
	storer.EncodedObjectStorer
	hash plumbing.Hash
	err  error
}

func (l *treeLoads) EncodedObject(t plumbing.ObjectType, h plumbing.Hash) (plumbing.EncodedObject, error) {
	o, err := l.EncodedObjectStorer.EncodedObject(t, h)
	if t != plumbing.TreeObject || l.err != nil {
		return o, err
	}
	failed := err
	if failed == nil {
		_, failed = object.DecodeTree(l.EncodedObjectStorer, o)
	}
	if failed != nil {
		l.hash, l.err = h, failed
	}
	return o, err
}

func (l *treeLoads) problem() error {
	if l.err == nil {
		return nil
	}
	return fmt.Errorf("%w: cannot read tree object %s: %v", ErrObjectStoreIncomplete, l.hash, l.err)
}

// watched is tree, read from a store that remembers what it could not load.
func (r *Repo) watched(tree *object.Tree) (*object.Tree, *treeLoads, error) {
	l := &treeLoads{EncodedObjectStorer: r.repo.Storer}
	t, err := object.GetTree(l, tree.Hash)
	if err != nil {
		return nil, nil, cmp.Or(r.unread(l), err)
	}
	return t, l, nil
}

// unread is the problem of l, with what is known about the object store of r.
func (r *Repo) unread(l *treeLoads) error {
	if l.err == nil {
		return nil
	}
	return r.incompleteErr("tree object "+l.hash.String(), l.err)
}

// treeChanges is what differs between two trees, or an error when a folder that it has to look into cannot be
// loaded.
func (r *Repo) treeChanges(from, to *object.Tree, opts *object.DiffTreeOptions) (object.Changes, error) {
	from, lf, err := r.watched(from)
	if err != nil {
		return nil, err
	}
	to, lt, err := r.watched(to)
	if err != nil {
		return nil, err
	}
	changes, err := object.DiffTreeWithOptions(context.Background(), from, to, opts)
	if err != nil {
		return nil, err
	}
	for _, l := range []*treeLoads{lf, lt} {
		if err := r.unread(l); err != nil {
			return nil, err
		}
	}
	return changes, nil
}
