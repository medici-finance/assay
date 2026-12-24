package git

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// Reads of exact commits that stop at a size. They tell a thing too large from one that could not be read.

func (r *Repo) exactCommit(id string) (*object.Commit, error) {
	if len(id) != 40 || strings.ToLower(id) != id || plumbing.NewHash(id).String() != id {
		return nil, errors.New("a canonical full object id is required")
	}
	return r.repo.CommitObject(plumbing.NewHash(id))
}

func plain(m filemode.FileMode) bool { return m == filemode.Regular || m == filemode.Executable }

// BoundedFileAt is the content of a plain file in a commit, or large if it is over the limit.
func (r *Repo) BoundedFileAt(commit, path string, limit int64) (text string, large bool, err error) {
	c, err := r.exactCommit(commit)
	if err != nil {
		return "", false, err
	}
	t, err := c.Tree()
	if err != nil {
		return "", false, err
	}
	entry, err := t.FindEntry(path)
	if err != nil {
		return "", false, err
	}
	if !plain(entry.Mode) {
		return "", false, errors.New("not a regular blob")
	}
	if size, err := t.Size(path); err != nil {
		return "", false, err
	} else if limit < 0 || size > limit {
		return "", true, nil
	}
	f, err := t.File(path)
	if err != nil {
		return "", false, err
	}
	in, err := f.Reader()
	if err != nil {
		return "", false, err
	}
	b, err := io.ReadAll(io.LimitReader(in, limit+1))
	closed := in.Close()
	if int64(len(b)) > limit {
		return "", true, nil
	}
	return string(b), false, errors.Join(err, closed)
}

// BoundedDiff is the diff of head against where it left base. It is large if the files to compare are, together, over the
// limit, or if one of them is not a plain file.
func (r *Repo) BoundedDiff(base, head string, contextLines int, limit int64) (text string, large bool, err error) {
	b, err := r.exactCommit(base)
	if err != nil {
		return "", false, err
	}
	h, err := r.exactCommit(head)
	if err != nil {
		return "", false, err
	}
	from, err := b.MergeBase(h)
	if err != nil {
		return "", false, err
	}
	if len(from) == 0 {
		return "", false, errors.New("no common ancestor")
	}
	old, err := from[0].Tree()
	if err != nil {
		return "", false, err
	}
	now, err := h.Tree()
	if err != nil {
		return "", false, err
	}
	changes, err := object.DiffTreeWithOptions(context.Background(), old, now, &object.DiffTreeOptions{})
	if err != nil {
		return "", false, err
	}
	seen := map[plumbing.Hash]bool{plumbing.ZeroHash: true}
	for _, c := range changes {
		for _, side := range []object.ChangeEntry{c.From, c.To} {
			id := side.TreeEntry.Hash
			if side.Tree == nil || seen[id] {
				continue
			}
			if !plain(side.TreeEntry.Mode) {
				return "", true, nil
			}
			seen[id] = true
			size, err := r.repo.Storer.EncodedObjectSize(id)
			if err != nil {
				return "", false, err
			}
			if limit -= size; size < 0 || limit < 0 {
				return "", true, nil
			}
		}
	}
	text, err = r.Diff(from[0].Hash.String(), head, contextLines)
	return text, false, err
}
