package git

import (
	"fmt"
	"strings"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	fdiff "github.com/go-git/go-git/v5/plumbing/format/diff"
	"github.com/go-git/go-git/v5/plumbing/object"
)

type Commit struct {
	ID, Message string
	Parents     []string
}

// CommitID is the full id of the commit a revision names.
func (r *Repo) CommitID(rev string) (string, error) {
	c, err := r.commit(rev)
	if err != nil {
		return "", err
	}
	return c.Hash.String(), nil
}

// History is every commit reachable from tip by id. A parent that cannot be read is an error.
func (r *Repo) History(tip string) (map[string]Commit, error) {
	all, open := map[string]Commit{}, []string{tip}
	for len(open) > 0 {
		id := open[len(open)-1]
		open = open[:len(open)-1]
		if _, seen := all[id]; seen {
			continue
		}
		c, err := r.repo.CommitObject(plumbing.NewHash(id))
		if err != nil {
			return nil, fmt.Errorf("gitcore: commit %s: %w", id, err)
		}
		node := Commit{ID: id, Message: c.Message}
		for _, p := range c.ParentHashes {
			node.Parents = append(node.Parents, p.String())
		}
		all[id], open = node, append(open, node.Parents...)
	}
	return all, nil
}

func (r *Repo) entry(rev, path string) (*object.Tree, *object.TreeEntry, error) {
	t, err := r.tree(rev)
	if err != nil {
		return nil, nil, err
	}
	e, err := t.FindEntry(path)
	return t, e, err
}

// ObjectAt is the id of the file or directory at path in a revision.
func (r *Repo) ObjectAt(rev, path string) (string, error) {
	t, e, err := r.entry(rev, path)
	if t != nil && err != nil {
		return "", fmt.Errorf("gitcore: treeish %s:%s: %w", rev, path, err)
	} else if err != nil {
		return "", err
	}
	return e.Hash.String(), nil
}

// FileDiff is the unified diff of one regular file whose mode did not change.
func (r *Repo) FileDiff(from, to, path string) (string, error) {
	a, was, err := r.entry(from, path)
	if err != nil {
		return "", err
	}
	b, now, err := r.entry(to, path)
	if err != nil {
		return "", err
	}
	if was.Mode != now.Mode || was.Mode != filemode.Regular && was.Mode != filemode.Executable {
		return "", fmt.Errorf("gitcore: content patch requires an unchanged regular-file mode for %s", path)
	}
	change := object.Change{From: object.ChangeEntry{Name: path, Tree: a, TreeEntry: *was}, To: object.ChangeEntry{Name: path, Tree: b, TreeEntry: *now}}
	patch, err := change.Patch()
	if err != nil {
		return "", err
	}
	var out strings.Builder
	err = fdiff.NewUnifiedEncoder(&out, 3).Encode(patch)
	return out.String(), err
}
