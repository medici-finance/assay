package git

import (
	"errors"
	"fmt"
	"slices"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	stop "github.com/go-git/go-git/v5/plumbing/storer"
)

// Touched is a commit and what it did to one path, against all of its parents.
type Touched struct {
	ID, Message    string
	Parents        []string
	Changed, Added bool
}

// PathHistory visits the commits reachable from rev, newest first, until visit says to stop.
func (r *Repo) PathHistory(rev, path string, visit func(Touched) bool) error {
	id, err := r.Resolve(rev)
	if err != nil {
		return err
	}
	commits, err := r.repo.Log(&gogit.LogOptions{From: plumbing.NewHash(id), Order: gogit.LogOrderCommitterTime})
	if err != nil {
		return fmt.Errorf("gitcore: path history %s: %w", rev, err)
	}
	defer commits.Close()
	seen := map[plumbing.Hash]plumbing.Hash{}
	at := func(c *object.Commit) (plumbing.Hash, error) {
		if id, ok := seen[c.TreeHash]; ok {
			return id, nil
		}
		tree, err := c.Tree()
		if err != nil {
			return plumbing.ZeroHash, err
		}
		var id plumbing.Hash
		entry, err := tree.FindEntry(path)
		if err == nil {
			id = entry.Hash
		} else if !errors.Is(err, object.ErrEntryNotFound) && !errors.Is(err, object.ErrDirectoryNotFound) {
			return id, err
		}
		seen[c.TreeHash] = id
		return id, nil
	}
	err = commits.ForEach(func(c *object.Commit) error {
		t := Touched{ID: c.Hash.String(), Message: c.Message}
		now, err := at(c)
		if err != nil {
			return err
		}
		var before []plumbing.Hash
		for _, p := range c.ParentHashes {
			t.Parents = append(t.Parents, p.String())
			parent, err := r.repo.CommitObject(p)
			if err != nil {
				return err
			}
			was, err := at(parent)
			if err != nil {
				return err
			}
			before = append(before, was)
		}
		had := slices.ContainsFunc(before, func(h plumbing.Hash) bool { return !h.IsZero() })
		t.Added = !now.IsZero() && !had
		t.Changed = !slices.Contains(before, now) && (len(before) > 0 || t.Added)
		if !visit(t) {
			return stop.ErrStop
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("gitcore: path history %s: %w", rev, err)
	}
	return nil
}
