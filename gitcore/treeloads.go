package gitcore

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/storer"
)

// treeLoads is a store that remembers the first folder it could not load, and gives an empty one in its place.
// go-git's tree walker takes a folder that does not load for the end of the tree and returns io.EOF, and its
// diff and its object listing use that walker. So whoever walks trees through go-git reads them from here, gets
// all the rest, and asks problem when the walk is over.
type treeLoads struct {
	storer.EncodedObjectStorer
	hash plumbing.Hash
	err  error
}

func (l *treeLoads) EncodedObject(t plumbing.ObjectType, h plumbing.Hash) (plumbing.EncodedObject, error) {
	o, err := l.EncodedObjectStorer.EncodedObject(t, h)
	if t != plumbing.TreeObject {
		return o, err
	}
	if err == nil {
		_, err = object.DecodeTree(l.EncodedObjectStorer, o)
	}
	if err == nil {
		return o, nil
	}
	if l.err == nil {
		l.hash, l.err = h, err
	}
	empty := &plumbing.MemoryObject{}
	empty.SetType(plumbing.TreeObject)
	return empty, nil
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
	if err = cmp.Or(r.unread(l), err); err != nil {
		return nil, nil, err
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

// treeChanges is what differs between two trees. With an error it is what could be compared: the files of a
// folder that only one side could load then look added or deleted, and renames may look like both.
func (r *Repo) treeChanges(from, to *object.Tree, opts *object.DiffTreeOptions) (object.Changes, error) {
	from, lf, err := r.watched(from)
	if err != nil {
		return nil, err
	}
	to, lt, err := r.watched(to)
	if err != nil {
		return nil, err
	}
	changes, err := object.DiffTreeWithOptions(context.Background(), from, to, nil)
	if err == nil && opts.DetectRenames {
		changes, err = withRenames(changes)
	}
	return changes, cmp.Or(r.unread(lf), r.unread(lt), err)
}

// withRenames pairs what was removed with what was added. Every added file of changes is in the result. With an
// error the changes are as they were.
func withRenames(changes object.Changes) (object.Changes, error) {
	renamed, err := object.DetectRenames(changes, renameDetectOptions)
	if err != nil {
		return changes, err
	}
	left := map[object.ChangeEntry]int{}
	for _, c := range renamed {
		left[c.To]++
	}
	for _, c := range changes {
		if left[c.To]--; c.To.Name != "" && left[c.To] < 0 {
			renamed = append(renamed, c)
		}
	}
	return renamed, nil
}

// partialError is the error of a walk that could not read everything, with what it did read.
type partialError[T any] struct {
	error
	read T
}

func (e *partialError[T]) Unwrap() error { return e.error }

// PartRead is for a check that refuses on what it finds, and so has to look at the part that could be read before
// it says that it could not check the rest. Give it the result and the error of Files, DiffNames, DiffNameStatus,
// Diff, DiffSymmetric or ChangedFiles. These never return a part as their result: with an error the result is empty, so nobody
// takes a part for the whole by accident. A part is no answer to "is there none of it".
func PartRead[T any](got T, err error) T {
	var p *partialError[T]
	if errors.As(err, &p) {
		return p.read
	}
	return got
}
