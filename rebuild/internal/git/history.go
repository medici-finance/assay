package git

import (
	"context"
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

// Commit is the full id of the commit a revision names.
func (r *Repo) Commit(rev string) (string, error) {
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

// Changes maps each path that differs to git's letter for it. A renamed file stands under its new name.
func (r *Repo) Changes(from, to string) (map[string]string, error) {
	changes, err := r.changes(from, to)
	letters := map[string]string{}
	for _, c := range changes {
		switch was, now := c.From.Name, c.To.Name; {
		case was == "":
			letters[now] = "A"
		case now == "":
			letters[was] = "D"
		case was != now:
			letters[now] = "R"
		default:
			letters[now] = "M"
		}
	}
	return letters, err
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
