package gitcore

// committree.go: a commit built from its parent's tree and a list of changes, without an
// index or a work tree. Every field of the commit comes from the caller, so the same input
// gives the same commit id anywhere. A checker can build a change again and compare one id.

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// ErrObjects: an object that CommitTree needs could not be read or written. Every other error of it
// is about the change that was asked for.
var ErrObjects = errors.New("git's objects could not be read or written")

func objects(err error) error { return fmt.Errorf("%w: %w", ErrObjects, err) }

// TreeChange changes one path. Exactly one of Content, Object and Delete is set.
type TreeChange struct {
	Path    string
	Content []byte // a file's new content; its mode stays, and a new file is 100644
	Object  string // the id of a blob or tree already in this repository, for a NEW path; a tree is looked into
	Delete  bool
}

// TreeCommit is one commit on top of Parent.
type TreeCommit struct {
	Parent      string // full commit id
	Message     string
	Name, Email string // author and committer
	When        time.Time
	Changes     []TreeChange
}

// CommitTree writes the commit and the objects it needs, and returns its id. It moves no ref.
func (r *Repo) CommitTree(c TreeCommit) (string, error) {
	fail := func(err error) (string, error) { return "", fmt.Errorf("gitcore: commit tree: %w", err) }
	if !isFullHex(c.Parent) {
		return fail(fmt.Errorf("%q is not a full commit id", c.Parent))
	}
	if c.Name == "" || c.Email == "" || strings.ContainsAny(c.Name+c.Email, "<>\n") || c.When.IsZero() || strings.TrimSpace(c.Message) == "" {
		return fail(errors.New("author, date and message must be set"))
	}
	parent, err := r.repo.CommitObject(plumbing.NewHash(c.Parent))
	if err != nil {
		return fail(objects(err))
	}
	root := &treeEdit{}
	for _, ch := range c.Changes {
		if err := root.add(r, ch); err != nil {
			return fail(fmt.Errorf("%q: %w", ch.Path, err))
		}
	}
	tree, err := r.writeTree(parent.TreeHash, root)
	if err != nil {
		return fail(err)
	}
	if tree == parent.TreeHash {
		return fail(errors.New("nothing changes"))
	}
	who := object.Signature{Name: c.Name, Email: c.Email, When: c.When.UTC()}
	commit := &object.Commit{Author: who, Committer: who, Message: strings.TrimRight(c.Message, "\n") + "\n", TreeHash: tree, ParentHashes: []plumbing.Hash{parent.Hash}}
	h, err := r.store(commit)
	if err != nil {
		return fail(objects(err))
	}
	return h.String(), nil
}

// treeEdit is the changes below one directory: either leaf is set, or children is.
type treeEdit struct {
	leaf     *TreeChange
	children map[string]*treeEdit
}

func (e *treeEdit) add(r *Repo, ch TreeChange) error {
	if ch.Path == "" || path.Clean(ch.Path) != ch.Path || path.IsAbs(ch.Path) {
		return errors.New("not a plain relative path")
	}
	set := 0
	for _, is := range []bool{ch.Content != nil, ch.Object != "", ch.Delete} {
		if is {
			set++
		}
	}
	if set != 1 {
		return errors.New("a change is content, an object or a deletion")
	}
	for _, part := range strings.Split(ch.Path, "/") {
		if !plainName(part) {
			return errors.New("not a plain relative path")
		}
		if e.leaf != nil {
			return errors.New("lies below another change")
		}
		if e.children == nil {
			e.children = map[string]*treeEdit{}
		}
		if e.children[part] == nil {
			e.children[part] = &treeEdit{}
		}
		e = e.children[part]
	}
	if e.leaf != nil || e.children != nil {
		return errors.New("is changed twice")
	}
	e.leaf = &ch
	return nil
}

// gitsOwn matches git's folder and .gitmodules, and the short names that Windows gives them.
var gitsOwn = regexp.MustCompile(`(?i)^(\.git|git~[0-9]+|\.gitmodules|gitmod~[0-9]+|[gi7eba]{0,6}~[0-9]+)$`)

// plainName is false for a name that Windows or macOS reads as `.`, `..`, git's folder or .gitmodules,
// which no caller writes. Windows ignores spaces and dots at the end and reads what follows a colon as a
// stream of the file, macOS ignores characters without a width, and git ends a name at U+FFFE and U+FFFF.
// Those characters, backslashes, control characters and bytes that are no UTF-8 are refused in every name.
func plainName(part string) bool {
	if !utf8.ValidString(part) || strings.ContainsAny(part, `/\`) {
		return false
	}
	if strings.ContainsFunc(part, func(c rune) bool { return unicode.In(c, unicode.Cc, unicode.Cf, unicode.Noncharacter_Code_Point) }) {
		return false
	}
	name, _, _ := strings.Cut(part, ":")
	name = strings.TrimRight(name, " .")
	return name != "" && !gitsOwn.MatchString(name)
}

// plainTree refuses a tree that a change copies when plainName is false for a name in it, or when it holds
// more than folders and regular files.
func (r *Repo) plainTree(h plumbing.Hash) error {
	t, err := r.repo.TreeObject(h)
	if err != nil {
		return objects(err)
	}
	for _, e := range t.Entries {
		if !plainName(e.Name) {
			return fmt.Errorf("the copied folder has the name %q in it", e.Name)
		}
		switch e.Mode {
		case filemode.Regular, filemode.Executable:
		case filemode.Dir:
			if err := r.plainTree(e.Hash); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%q in the copied folder is no regular file", e.Name)
		}
	}
	return nil
}

// writeTree returns the id of the tree at base (zero: an empty one) with the edits applied.
func (r *Repo) writeTree(base plumbing.Hash, edit *treeEdit) (plumbing.Hash, error) {
	entries := map[string]object.TreeEntry{}
	if !base.IsZero() {
		t, err := r.repo.TreeObject(base)
		if err != nil {
			return plumbing.ZeroHash, objects(err)
		}
		for _, e := range t.Entries {
			entries[e.Name] = e
		}
	}
	names := make([]string, 0, len(edit.children))
	for name := range edit.children {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		child, old := edit.children[name], entries[name]
		if child.leaf == nil {
			if old.Name != "" && old.Mode != filemode.Dir {
				return plumbing.ZeroHash, fmt.Errorf("%s is not a directory", name)
			}
			h, err := r.writeTree(old.Hash, child)
			if err != nil {
				return plumbing.ZeroHash, fmt.Errorf("%s: %w", name, err)
			}
			if h.IsZero() {
				delete(entries, name)
			} else {
				entries[name] = object.TreeEntry{Name: name, Mode: filemode.Dir, Hash: h}
			}
			continue
		}
		switch ch := child.leaf; {
		case ch.Delete:
			if old.Name == "" {
				return plumbing.ZeroHash, fmt.Errorf("%s is not there to delete", name)
			}
			delete(entries, name)
		case ch.Object != "":
			if old.Name != "" {
				return plumbing.ZeroHash, fmt.Errorf("%s is there already", name)
			}
			h := plumbing.NewHash(ch.Object)
			o, err := r.repo.Storer.EncodedObject(plumbing.AnyObject, h)
			if err != nil {
				return plumbing.ZeroHash, fmt.Errorf("%s: %w", name, objects(err))
			}
			mode := filemode.Regular
			if o.Type() == plumbing.TreeObject {
				mode = filemode.Dir
				if err := r.plainTree(h); err != nil {
					return plumbing.ZeroHash, fmt.Errorf("%s: %w", name, err)
				}
			} else if o.Type() != plumbing.BlobObject {
				return plumbing.ZeroHash, fmt.Errorf("%s: %s is a %s", name, ch.Object, o.Type())
			}
			entries[name] = object.TreeEntry{Name: name, Mode: mode, Hash: h}
		default:
			mode := filemode.Regular
			if old.Name != "" {
				if old.Mode != filemode.Regular && old.Mode != filemode.Executable {
					return plumbing.ZeroHash, fmt.Errorf("%s is not a regular file", name)
				}
				mode = old.Mode
			}
			h, err := r.storeBlob(ch.Content)
			if err != nil {
				return plumbing.ZeroHash, objects(err)
			}
			entries[name] = object.TreeEntry{Name: name, Mode: mode, Hash: h}
		}
	}
	if len(entries) == 0 {
		return plumbing.ZeroHash, nil
	}
	t := &object.Tree{}
	for _, e := range entries {
		t.Entries = append(t.Entries, e)
	}
	sort.Sort(object.TreeEntrySorter(t.Entries))
	h, err := r.store(t)
	if err != nil {
		return h, objects(err)
	}
	return h, nil
}

func (r *Repo) storeBlob(b []byte) (h plumbing.Hash, err error) {
	o := r.repo.Storer.NewEncodedObject()
	o.SetType(plumbing.BlobObject)
	w, err := o.Writer()
	if err != nil {
		return h, err
	}
	if _, err = w.Write(b); err == nil {
		err = w.Close()
	} else {
		_ = w.Close()
	}
	if err != nil {
		return h, err
	}
	return r.repo.Storer.SetEncodedObject(o)
}

func (r *Repo) store(v interface {
	Encode(plumbing.EncodedObject) error
}) (plumbing.Hash, error) {
	o := r.repo.Storer.NewEncodedObject()
	if err := v.Encode(o); err != nil {
		return plumbing.ZeroHash, err
	}
	return r.repo.Storer.SetEncodedObject(o)
}

// EntryID returns "<mode> <object id>" of what lies at path in rev's tree, or "" when nothing
// does. A tree on the way that cannot be read is an error, never an absence.
func (r *Repo) EntryID(rev, path string) (string, error) {
	tree, err := r.treeAt(rev)
	if err != nil {
		return "", err
	}
	parts := strings.Split(path, "/")
	for i, part := range parts {
		var hit *object.TreeEntry
		for j := range tree.Entries {
			if tree.Entries[j].Name == part {
				hit = &tree.Entries[j]
			}
		}
		if hit == nil || i < len(parts)-1 && hit.Mode != filemode.Dir {
			return "", nil
		}
		if i == len(parts)-1 {
			return fmt.Sprintf("%06o %s", uint32(hit.Mode), hit.Hash), nil
		}
		if tree, err = r.repo.TreeObject(hit.Hash); err != nil {
			return "", fmt.Errorf("gitcore: entry %s at %s: %w", path, rev, err)
		}
	}
	return "", nil
}
