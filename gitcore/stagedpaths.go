package gitcore

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/storer"
)

// StagedPaths lists each path whose entry in the index is not what HEAD has, in order: what is
// staged, a path that is only to be added, and each side of a conflict once. It compares the entries
// themselves, so it also sees what git status does not: git believes the tree ids that the index
// notes of its folders, and GitPython leaves the old ones there when it stages a file.
//
// Some indexes are in a form that is not read here, such as a split one. For those list is asked. It is
// to return what `git ls-files --stage -z` prints in the checkout: git gives the entries as they are,
// whatever the index notes of them. An index that is damaged or not there is an error, and so is a part
// of HEAD that is needed and cannot be read. Ask this before deleting a checkout on git's word.
func (r *Repo) StagedPaths(list func() (string, error)) ([]string, error) {
	if r.gitDir == "" {
		return nil, errors.New("gitcore: staged paths: not opened from a checkout")
	}
	var entries []indexEntry
	idx, err := readIndexFile(filepath.Join(r.gitDir, "index"))
	if err == nil {
		entries = idx.entries
	} else if errors.Is(err, errIndexUnknown) {
		var out string
		if out, err = list(); err == nil {
			entries, err = listedEntries(out)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("gitcore: staged paths: cannot read the index: %w", err)
	}
	store, _, done := r.heldReads()
	defer done()
	head, err := r.headCommit(store)
	if err != nil {
		return nil, fmt.Errorf("gitcore: staged paths: %w", err)
	}
	found, err := stagedEntries(entries, store, head.TreeHash)
	if err != nil {
		return nil, fmt.Errorf("gitcore: staged paths: %w", r.incompleteErr("a folder of HEAD", err))
	}
	paths := make([]string, 0, len(found))
	for p := range found {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths, nil
}

// listedEntries reads what git ls-files --stage -z prints: mode, id, stage, a tab and the name.
func listedEntries(out string) ([]indexEntry, error) {
	unread := errors.New("git ls-files printed a list that is cut short or has another form")
	if out != "" && !strings.HasSuffix(out, "\x00") {
		return nil, unread
	}
	var entries []indexEntry
	before := indexEntry{}
	for line := range strings.SplitSeq(strings.TrimSuffix(out, "\x00"), "\x00") {
		if out == "" {
			break
		}
		meta, name, ok := strings.Cut(line, "\t")
		f := strings.Fields(meta)
		if !ok || name == "" || len(f) != 3 || !plumbing.IsHash(f[1]) || len(f[2]) != 1 || f[2] < "0" || f[2] > "3" {
			return nil, unread
		}
		mode, err := filemode.New(f[0])
		e := indexEntry{name: name, mode: mode, hash: plumbing.NewHash(f[1]), stage: f[2][0] - '0'}
		if err != nil || !e.after(&before) {
			return nil, unread
		}
		entries, before = append(entries, e), e
	}
	return entries, nil
}

// stagedEntries is what differs between the entries of an index and the tree with the id head. An
// entry that no commit would take as it is counts as modified. Only folders that differ are read.
func stagedEntries(entries []indexEntry, store storer.EncodedObjectStorer, head plumbing.Hash) (map[string]git.StatusCode, error) {
	d := stagedDiff{entries: entries, trees: indexTrees(entries), store: store, found: map[string]git.StatusCode{}}
	if d.trees[""] == head {
		return d.found, nil
	}
	d.inHead = make([]bool, len(entries))
	if err := d.folder("", head); err != nil {
		return nil, err
	}
	for i, seen := range d.inHead {
		if e := &entries[i]; !e.settled() {
			d.found[e.name] = git.Modified
		} else if !seen {
			d.found[e.name] = git.Added
		}
	}
	return d.found, nil
}

// indexTrees is the id of the tree that a commit would make of each folder, worked out from the
// entries alone. A folder with an entry that no commit would take has none.
//
// The entries are in the order of a tree's own lines: git sorts a folder there as if its name ended
// in a slash, and in the index a slash does follow it.
func indexTrees(entries []indexEntry) map[string]plumbing.Hash {
	trees := map[string]plumbing.Hash{}
	var line []byte
	var tree func(folder string, from int) (to int, ok bool)
	tree = func(folder string, from int) (at int, ok bool) {
		prefix := folder
		if folder != "" {
			prefix += "/"
		}
		var body []byte
		ok = true
		for at = from; at < len(entries) && strings.HasPrefix(entries[at].name, prefix); {
			e := &entries[at]
			name, _, below := strings.Cut(e.name[len(prefix):], "/")
			mode, id := e.mode, e.hash
			if below {
				to, whole := tree(prefix+name, at)
				mode, id, at, ok = filemode.Dir, trees[prefix+name], to, ok && whole
			} else {
				ok = ok && e.settled()
				at++
			}
			line = fmt.Appendf(line[:0], "%o %s\x00", uint32(mode), name)
			body = append(append(body, line...), id[:]...)
		}
		if ok {
			trees[folder] = plumbing.ComputeHash(plumbing.TreeObject, body)
		}
		return at, ok
	}
	tree("", 0)
	return trees
}

// stagedDiff compares the folders of HEAD with the index.
type stagedDiff struct {
	entries []indexEntry
	trees   map[string]plumbing.Hash
	store   storer.EncodedObjectStorer
	found   map[string]git.StatusCode
	inHead  []bool // for each entry
}

// at is the place of the first entry that is not before name.
func (d *stagedDiff) at(name string) int {
	i, _ := slices.BinarySearchFunc(d.entries, name, func(e indexEntry, s string) int { return strings.Compare(e.name, s) })
	return i
}

func (d *stagedDiff) folder(folder string, id plumbing.Hash) error {
	if own, ok := d.trees[folder]; ok && own == id {
		for i := d.at(folder + "/"); i < len(d.entries) && strings.HasPrefix(d.entries[i].name, folder+"/"); i++ {
			d.inHead[i] = true
		}
		return nil
	}
	tree, err := object.GetTree(d.store, id)
	if err != nil {
		return err
	}
	for _, e := range tree.Entries {
		name := strings.TrimPrefix(folder+"/"+e.Name, "/")
		if e.Mode == filemode.Dir {
			if err := d.folder(name, e.Hash); err != nil {
				return err
			}
			continue
		}
		i := d.at(name)
		if i == len(d.entries) || d.entries[i].name != name {
			d.found[name] = git.Deleted
			continue
		}
		mode := e.Mode
		if mode == filemode.Deprecated {
			mode = filemode.Regular
		}
		d.inHead[i] = true
		if in := &d.entries[i]; in.hash != e.Hash || in.mode != mode {
			d.found[name] = git.Modified
		}
	}
	return nil
}
