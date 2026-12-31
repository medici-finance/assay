package gitcore

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-git/go-git/v5/plumbing"
)

// verifiedread.go — immutable facts read from objects that were hashed again on the way in.
//
// A caller that holds a commit id the forge gave it can take what that commit says from any
// repository that has the object, whoever writes to it: the id decides the content. That is only
// true when the content is checked against the id, which go-git does not do on a read. These
// reads do, for every commit, tree and blob they use. They follow no replacement, graft or
// shallow boundary and resolve no names; a missing or altered object is an error.

// verifiedObject returns the content of the object id, of kind t.
func (r *Repo) verifiedObject(t plumbing.ObjectType, id string, limit int64) ([]byte, error) {
	if !plumbing.IsHash(id) || strings.ToLower(id) != id {
		return nil, fmt.Errorf("gitcore: %q is not a full object id", id)
	}
	hash := plumbing.NewHash(id)
	obj, err := r.repo.Storer.EncodedObject(t, hash)
	if err != nil {
		return nil, fmt.Errorf("gitcore: %s %s: %w", t, id, err)
	}
	if limit > 0 && obj.Size() > limit {
		return nil, fmt.Errorf("gitcore: %s %s has %d bytes, more than %d", t, id, obj.Size(), limit)
	}
	rd, err := obj.Reader()
	if err != nil {
		return nil, fmt.Errorf("gitcore: %s %s: %w", t, id, err)
	}
	data, err := io.ReadAll(rd)
	if err = errors.Join(err, rd.Close()); err != nil {
		return nil, fmt.Errorf("gitcore: %s %s: %w", t, id, err)
	}
	if plumbing.ComputeHash(t, data) != hash {
		return nil, fmt.Errorf("gitcore: %s %s does not have the content its id names", t, id)
	}
	return data, nil
}

// verifiedCommit returns a commit's tree and parents.
func (r *Repo) verifiedCommit(id string) (tree string, parents []string, err error) {
	raw, err := r.verifiedObject(plumbing.CommitObject, id, 0)
	if err != nil {
		return "", nil, err
	}
	for i := 0; ; i++ {
		line, rest, _ := bytes.Cut(raw, []byte("\n"))
		raw = rest
		key, value, _ := strings.Cut(string(line), " ")
		switch {
		case i == 0 && key == "tree" && plumbing.IsHash(value):
			tree = value
		case i > 0 && key == "parent" && plumbing.IsHash(value):
			parents = append(parents, value)
		case i > 0 && key == "author":
			return tree, parents, nil
		default:
			return "", nil, fmt.Errorf("gitcore: commit %s has an unreadable header", id)
		}
	}
}

type verifiedEntry struct{ mode, id string }

const (
	modeTree    = "40000"
	modeRegular = "100644"
	modeExec    = "100755"
)

// verifiedTreeCap is how many decoded trees one Repo keeps between verified reads.
const verifiedTreeCap = 4096

// verifiedTree returns a tree's entries by name; the empty id is the empty tree. The answer is
// kept and shared: callers only read it.
func (r *Repo) verifiedTree(id string) (map[string]verifiedEntry, error) {
	entries := map[string]verifiedEntry{}
	if id == "" {
		return entries, nil
	}
	r.verifiedMu.Lock()
	kept, ok := r.verifiedTrees[id]
	r.verifiedMu.Unlock()
	if ok {
		return kept, nil
	}
	raw, err := r.verifiedObject(plumbing.TreeObject, id, 0)
	if err != nil {
		return nil, err
	}
	size := len(plumbing.ZeroHash)
	for len(raw) > 0 {
		head, rest, ok := bytes.Cut(raw, []byte{0})
		mode, name, named := strings.Cut(string(head), " ")
		if !ok || !named || name == "" || len(rest) < size {
			return nil, fmt.Errorf("gitcore: tree %s has an unreadable entry", id)
		}
		var hash plumbing.Hash
		copy(hash[:], rest)
		entries[name] = verifiedEntry{mode: mode, id: hash.String()}
		raw = rest[size:]
	}
	r.verifiedMu.Lock()
	defer r.verifiedMu.Unlock()
	if r.verifiedTrees == nil || len(r.verifiedTrees) >= verifiedTreeCap {
		r.verifiedTrees = map[string]map[string]verifiedEntry{}
	}
	r.verifiedTrees[id] = entries
	return entries, nil
}

// changedPaths adds every path that differs between two trees. There is no rename detection: a
// moved file is its old path and its new one.
func (r *Repo) changedPaths(prefix, from, to string, paths map[string]bool) error {
	if from == to {
		return nil
	}
	before, err := r.verifiedTree(from)
	if err != nil {
		return err
	}
	after, err := r.verifiedTree(to)
	if err != nil {
		return err
	}
	compare := func(name string, a, b verifiedEntry) error {
		if a == b {
			return nil
		}
		sub := func(e verifiedEntry) string {
			if e.mode == modeTree {
				return e.id
			}
			return ""
		}
		if a.id != "" && a.mode != modeTree || b.id != "" && b.mode != modeTree {
			paths[prefix+name] = true
		}
		return r.changedPaths(prefix+name+"/", sub(a), sub(b), paths)
	}
	for name, a := range before {
		if err := compare(name, a, after[name]); err != nil {
			return err
		}
	}
	for name, b := range after {
		if _, both := before[name]; !both {
			if err := compare(name, verifiedEntry{}, b); err != nil {
				return err
			}
		}
	}
	return nil
}

// FirstParentPaths returns every path that a commit on tip's first-parent chain changed against
// its first parent, from tip back to base, base itself left out. The chain must reach base within
// maxCommits; one that ends or goes past it first is an error, never a shorter answer. A path that
// one commit changed and a later one restored is in it.
func (r *Repo) FirstParentPaths(base, tip string, maxCommits int) (map[string]bool, error) {
	if !plumbing.IsHash(base) || !plumbing.IsHash(tip) {
		return nil, fmt.Errorf("gitcore: a first-parent interval requires full object ids")
	}
	paths := map[string]bool{}
	if base == tip {
		return paths, nil
	}
	tree, parents, err := r.verifiedCommit(tip)
	if err != nil {
		return nil, err
	}
	for n := 0; n < maxCommits; n++ {
		if len(parents) == 0 {
			return nil, fmt.Errorf("gitcore: the first-parent chain of %s ends before %s", tip, base)
		}
		parent := parents[0]
		parentTree, next, err := r.verifiedCommit(parent)
		if err != nil {
			return nil, err
		}
		if err := r.changedPaths("", parentTree, tree, paths); err != nil {
			return nil, err
		}
		if parent == base {
			return paths, nil
		}
		tree, parents = parentTree, next
	}
	return nil, fmt.Errorf("gitcore: the first-parent chain of %s does not reach %s within %d commits", tip, base, maxCommits)
}

// ErrNotRegularFile is a path that a commit does not have as a regular file: nothing there, a
// folder, a symlink or a submodule.
var ErrNotRegularFile = errors.New("gitcore: not a regular file in that commit")

// verifiedEntryAt returns what a commit has at a path; ok is false when it has nothing there. The
// path is written as Git writes it: names between single slashes.
func (r *Repo) verifiedEntryAt(commit, path string) (e verifiedEntry, ok bool, err error) {
	names := strings.Split(path, "/")
	for _, name := range names {
		if name == "" || name == "." || name == ".." {
			return e, false, fmt.Errorf("gitcore: %q is not a path inside a commit", path)
		}
	}
	tree, _, err := r.verifiedCommit(commit)
	if err != nil {
		return e, false, err
	}
	for i, name := range names {
		entries, err := r.verifiedTree(tree)
		if err != nil {
			return e, false, err
		}
		if e, ok = entries[name]; !ok || i < len(names)-1 && e.mode != modeTree {
			return verifiedEntry{}, false, nil
		}
		tree = e.id
	}
	return e, true, nil
}

// VerifiedFile returns the content of a regular file in the commit with the full id commit.
func (r *Repo) VerifiedFile(commit, path string, limit int64) ([]byte, error) {
	e, ok, err := r.verifiedEntryAt(commit, path)
	if err != nil {
		return nil, err
	}
	if !ok || e.mode != modeRegular && e.mode != modeExec {
		return nil, fmt.Errorf("%w: %s at %s", ErrNotRegularFile, path, commit)
	}
	return r.verifiedObject(plumbing.BlobObject, e.id, limit)
}

// VerifiedKind returns the object type of what a commit has at a path, as ls-tree prints it:
// "blob", "tree" or "commit", and "" for nothing.
func (r *Repo) VerifiedKind(commit, path string) (string, error) {
	e, ok, err := r.verifiedEntryAt(commit, path)
	switch {
	case err != nil || !ok:
		return "", err
	case e.mode == modeTree:
		return "tree", nil
	case e.mode == "160000":
		return "commit", nil
	}
	return "blob", nil
}

// VerifiedFiles returns every path below a folder of a commit, in Git's order: files, symlinks and
// submodules. A folder that is not there has none.
func (r *Repo) VerifiedFiles(commit, dir string) ([]string, error) {
	e, ok, err := r.verifiedEntryAt(commit, dir)
	if err != nil || !ok || e.mode != modeTree {
		return nil, err
	}
	paths := map[string]bool{}
	if err := r.changedPaths(dir+"/", "", e.id, paths); err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(paths)), nil
}

// VerifiedMessage returns a commit's message as it is stored. One that says it is not UTF-8 is an
// error.
func (r *Repo) VerifiedMessage(commit string) (string, error) {
	raw, err := r.verifiedObject(plumbing.CommitObject, commit, 0)
	if err != nil {
		return "", err
	}
	header, message, ok := bytes.Cut(raw, []byte("\n\n"))
	if !ok || !utf8.Valid(message) || bytes.Contains(header, []byte("\nencoding ")) {
		return "", fmt.Errorf("gitcore: the message of commit %s is not plain UTF-8", commit)
	}
	return string(message), nil
}
