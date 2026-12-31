package gitcore

import (
	"cmp"
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-git/go-git/v5/plumbing/filemode"
	fdiff "github.com/go-git/go-git/v5/plumbing/format/diff"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// ChangedFile is one path that differs between two trees, and what changed in its text. The path is the one in
// git's data and may hold any byte but NUL; show it with ShownPath.
type ChangedFile struct {
	ChangeStatus
	ModeChanged bool   // also when a link or a submodule became a file
	Hunks       string // the hunks of its diff without a header; empty when no text changed or the file is binary now
}

// ChangedFiles returns every path that differs between from and to, renames detected as in DiffNameStatus. It is
// for a check of names and text: unlike Diff, it reads a file whatever its name is, and no name has to be read back
// from the text of a diff. For an error see PartRead: a file whose text could not be read is in the part too, without hunks. A folder that is the same on both
// sides is not looked into, so it is no error when that one cannot be loaded. An empty from is the empty tree, which a
// root commit is compared with.
func (r *Repo) ChangedFiles(from, to string, contextLines int) ([]ChangedFile, error) {
	fromTree := &object.Tree{}
	if from != "" {
		var err error
		if fromTree, err = r.treeAt(from); err != nil {
			return nil, err
		}
	}
	toTree, err := r.treeAt(to)
	if err != nil {
		return nil, err
	}
	loads := &treeLoads{EncodedObjectStorer: r.repo.Storer}
	changes := changedEntries(loads, "", fromTree, toTree)
	sort.SliceStable(changes, func(i, j int) bool { return statusOf(changes[i]).Path < statusOf(changes[j]).Path })
	changes, err = withRenames(changes)
	err = cmp.Or(r.unread(loads), err)
	var out []ChangedFile
	for _, c := range changes {
		f := ChangedFile{ChangeStatus: statusOf(c)}
		f.ModeChanged = c.From.Name != "" && c.To.Name != "" && c.From.TreeEntry.Mode != c.To.TreeEntry.Mode
		var herr error
		if f.Hunks, herr = hunks(c, contextLines); herr != nil {
			err = cmp.Or(err, fmt.Errorf("text of %s: %w", ShownPath(f.Path), herr))
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	if err != nil {
		return nil, &partialError[[]ChangedFile]{fmt.Errorf("gitcore: changed files %s..%s: %w", from, to, err), out}
	}
	return out, nil
}

// changedEntries compares two folders. Names are not checked here: the changes carry the whole path, and "-" as the
// name of their entry.
func changedEntries(loads *treeLoads, folder string, from, to *object.Tree) (out object.Changes) {
	same, old := map[object.TreeEntry]bool{}, map[string]object.TreeEntry{}
	for _, e := range from.Entries {
		same[e] = true
		old[e.Name] = e
	}
	add := func(was, is object.TreeEntry) {
		folders := [2]*object.Tree{{}, {}}
		c := &object.Change{}
		for i, side := range []struct {
			entry object.TreeEntry
			tree  *object.Tree
			to    *object.ChangeEntry
		}{{was, from, &c.From}, {is, to, &c.To}} {
			switch {
			case side.entry.Name == "":
			case side.entry.Mode == filemode.Dir:
				if t, err := object.GetTree(loads, side.entry.Hash); err == nil { // loads remembers what is not there
					folders[i] = t
				}
			default:
				*side.to = object.ChangeEntry{Name: folder + side.entry.Name, Tree: side.tree,
					TreeEntry: object.TreeEntry{Name: "-", Mode: side.entry.Mode, Hash: side.entry.Hash}}
			}
		}
		if c.From.Name != "" || c.To.Name != "" {
			out = append(out, c)
		}
		out = append(out, changedEntries(loads, folder+cmp.Or(is.Name, was.Name)+"/", folders[0], folders[1])...)
	}
	for _, e := range to.Entries {
		was := old[e.Name]
		delete(old, e.Name)
		if !same[e] {
			add(was, e)
		}
	}
	for _, e := range from.Entries {
		if old[e.Name] == e {
			add(e, object.TreeEntry{})
		}
	}
	return out
}

func hunks(c *object.Change, contextLines int) (string, error) {
	text := *c
	if text.To.Name != "" && !text.From.TreeEntry.Mode.IsFile() {
		text.From = object.ChangeEntry{} // it was a submodule, which has no text, so all of the file is new
	}
	was, is, err := text.Files()
	if err != nil {
		return "", err
	}
	if was != nil && is != nil { // the same for a binary file
		binary, err := was.IsBinary()
		if err != nil {
			return "", err
		}
		if binary {
			text.From = object.ChangeEntry{}
		}
	}
	patch, err := text.PatchContext(context.Background())
	if err != nil {
		return "", err
	}
	var buf strings.Builder
	err = fdiff.NewUnifiedEncoder(&buf, contextLines).Encode(headless{patch})
	return buf.String(), err
}

// headless is a patch whose files have no names, so that it is written without headers.
type headless struct{ fdiff.Patch }

func (p headless) FilePatches() (out []fdiff.FilePatch) {
	for _, f := range p.Patch.FilePatches() {
		out = append(out, nameless{f})
	}
	return out
}

type nameless struct{ fdiff.FilePatch }

func (nameless) Files() (from, to fdiff.File) { return nil, nil }

// ShownPath is path for a message: as it is when every character of it can be printed, else quoted and escaped.
func ShownPath(path string) string {
	if utf8.ValidString(path) && !strings.ContainsFunc(path, func(r rune) bool { return !strconv.IsPrint(r) }) {
		return path
	}
	return strconv.QuoteToASCII(path)
}
