package gitcore

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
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
	if limit > 0 { // from the object's header: what is too large is not unpacked
		size, err := r.repo.Storer.EncodedObjectSize(hash)
		if err != nil {
			return nil, fmt.Errorf("gitcore: %s %s: %w", t, id, err)
		}
		if size > limit {
			return nil, fmt.Errorf("gitcore: %s %s has %d bytes, more than %d", t, id, size, limit)
		}
	}
	obj, err := r.repo.Storer.EncodedObject(t, hash)
	if err != nil {
		return nil, fmt.Errorf("gitcore: %s %s: %w", t, id, err)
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

// verifiedReads is what one answer may still read of commits and trees. Their number alone says
// little: a name, a header or a message can have any length.
type verifiedReads struct {
	repo *Repo
	left int64 // bytes
}

// verifiedReadsMax is for all commits and trees of one answer together, each one counted as often
// as it is used. An interval of 30 merges in a repository of 11,000 files reads 3 MB.
const verifiedReadsMax = 32 << 20

func (r *Repo) verifiedReads() *verifiedReads {
	return &verifiedReads{repo: r, left: verifiedReadsMax}
}

// take counts an object of size bytes.
func (v *verifiedReads) take(size int64) error {
	if size > v.left {
		return fmt.Errorf("gitcore: the commits and trees of one answer have more than %d bytes", verifiedReadsMax)
	}
	v.left -= size
	return nil
}

// object returns the content of a commit or a tree, and refuses it by its size before it is read.
func (v *verifiedReads) object(t plumbing.ObjectType, id string) ([]byte, error) {
	if !plumbing.IsHash(id) {
		return nil, fmt.Errorf("gitcore: %q is not a full object id", id)
	}
	size, err := v.repo.repo.Storer.EncodedObjectSize(plumbing.NewHash(id))
	if err != nil {
		return nil, fmt.Errorf("gitcore: %s %s: %w", t, id, err)
	}
	if err := v.take(size); err != nil {
		return nil, err
	}
	return v.repo.verifiedObject(t, id, 0)
}

type verifiedCommit struct {
	tree    string
	parents []string
	when    int64 // the committer's time; 0 when it does not read
}

func (v *verifiedReads) commit(id string) (c verifiedCommit, err error) {
	raw, err := v.object(plumbing.CommitObject, id)
	if err != nil {
		return c, err
	}
	for i := 0; ; i++ {
		line, rest, _ := bytes.Cut(raw, []byte("\n"))
		raw = rest
		key, value, _ := strings.Cut(string(line), " ")
		switch {
		case i == 0 && key == "tree" && plumbing.IsHash(value):
			c.tree = value
		case i > 0 && key == "parent" && plumbing.IsHash(value):
			c.parents = append(c.parents, value)
		case i > 0 && key == "author":
			line, _, _ := bytes.Cut(raw, []byte("\n"))
			if f := strings.Fields(string(line)); len(f) > 2 && f[0] == "committer" {
				c.when, _ = strconv.ParseInt(f[len(f)-2], 10, 64)
			}
			return c, nil
		default:
			return verifiedCommit{}, fmt.Errorf("gitcore: commit %s has an unreadable header", id)
		}
	}
}

type verifiedEntry struct{ mode, id string }

const (
	modeTree    = "40000"
	modeRegular = "100644"
	modeExec    = "100755"
	modeLink    = "120000"
	modeCommit  = "160000"
)

// verifiedTree is a tree as it is kept between reads.
type verifiedTree struct {
	entries map[string]verifiedEntry
	size    int64 // of the object
}

// One Repo keeps decoded trees between verified reads as long as they take less than
// verifiedTreesMax. verifiedEntryCost is about what an entry takes beside its name.
const (
	verifiedTreesMax  = 64 << 20
	verifiedEntryCost = 200
)

// tree returns a tree's entries by name; the empty id is the empty tree. The answer is
// kept and shared: callers only read it. A tree that Git would not write itself is an error, not
// a guess at how Git reads it: a mode in another spelling, a name twice, or a name with a slash.
func (v *verifiedReads) tree(id string) (map[string]verifiedEntry, error) {
	r := v.repo
	entries := map[string]verifiedEntry{}
	if id == "" {
		return entries, nil
	}
	r.verifiedMu.Lock()
	kept, ok := r.verifiedTrees[id]
	r.verifiedMu.Unlock()
	if ok {
		return kept.entries, v.take(kept.size)
	}
	raw, err := v.object(plumbing.TreeObject, id)
	if err != nil {
		return nil, err
	}
	whole := int64(len(raw))
	size := len(plumbing.ZeroHash)
	for len(raw) > 0 {
		head, rest, ok := bytes.Cut(raw, []byte{0})
		mode, name, named := strings.Cut(string(head), " ")
		if !ok || !named || name == "" || strings.Contains(name, "/") || len(rest) < size {
			return nil, fmt.Errorf("gitcore: tree %s has an unreadable entry", id)
		}
		switch mode {
		case modeTree, modeRegular, modeExec, modeLink, modeCommit:
		default:
			return nil, fmt.Errorf("gitcore: tree %s has %q with the mode %q", id, name, mode)
		}
		if _, twice := entries[name]; twice {
			return nil, fmt.Errorf("gitcore: tree %s has %q twice", id, name)
		}
		var hash plumbing.Hash
		copy(hash[:], rest)
		entries[name] = verifiedEntry{mode: mode, id: hash.String()}
		raw = rest[size:]
	}
	r.verifiedMu.Lock()
	defer r.verifiedMu.Unlock()
	cost := whole + int64(len(entries)+1)*verifiedEntryCost
	if cost > verifiedTreesMax {
		return entries, nil
	}
	if r.verifiedTrees == nil || r.verifiedCost+cost > verifiedTreesMax {
		r.verifiedTrees, r.verifiedCost = map[string]verifiedTree{}, 0
	}
	if _, ok := r.verifiedTrees[id]; !ok {
		r.verifiedTrees[id] = verifiedTree{entries, whole}
		r.verifiedCost += cost
	}
	return entries, nil
}

// Bounds of one comparison of trees beside its limit of paths. A few stored trees can name any
// number of paths, or none at any depth, and one folder's long name stands in every path below it,
// so the work and the memory have limits of their own, for all commits of an interval together.
// Past one of them there is no answer.
const (
	treeWalkDepth   = 512       // folders in one another
	treeWalkEntries = 4_000_000 // entries looked at in one interval, a tree counted each time
	treeWalkText    = 64 << 20  // bytes of the paths built in one interval, files and folders
)

// treeWalk collects the paths that differ between trees, and stops as soon as a limit is passed.
type treeWalk struct {
	reads   *verifiedReads
	paths   map[string]bool
	limit   int // of paths
	entries int // that may still be looked at
	text    int // bytes of paths that may still be built
}

// changed adds every path that differs between two trees. There is no rename detection: a moved
// file is its old path and its new one.
func (w *treeWalk) changed(prefix string, depth int, from, to string) error {
	if from == to {
		return nil
	}
	if depth > treeWalkDepth {
		return fmt.Errorf("gitcore: tree %s is more than %d folders deep", to, treeWalkDepth)
	}
	before, err := w.reads.tree(from)
	if err != nil {
		return err
	}
	after, err := w.reads.tree(to)
	if err != nil {
		return err
	}
	if w.entries -= 1 + len(before) + len(after); w.entries < 0 {
		return fmt.Errorf("gitcore: the trees to compare have more than %d entries", treeWalkEntries)
	}
	compare := func(name string, a, b verifiedEntry) error {
		if a == b {
			return nil
		}
		if w.text -= len(prefix) + len(name) + 1; w.text < 0 {
			return fmt.Errorf("gitcore: the paths to compare have more than %d bytes", treeWalkText)
		}
		sub := func(e verifiedEntry) string {
			if e.mode == modeTree {
				return e.id
			}
			return ""
		}
		if a.id != "" && a.mode != modeTree || b.id != "" && b.mode != modeTree {
			if w.paths[prefix+name] = true; len(w.paths) > w.limit {
				return fmt.Errorf("gitcore: more than %d paths changed", w.limit)
			}
		}
		return w.changed(prefix+name+"/", depth+1, sub(a), sub(b))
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

// IntervalLimits are the bounds of FirstParentPaths, both inclusive.
type IntervalLimits struct {
	Commits int // the commits that the tip has and the base does not, those behind a merge too
	Paths   int // the paths that one commit of the chain changes
}

// FirstParentPaths returns every path that a commit on tip's first-parent chain changed against
// its first parent, from tip back to base, base itself left out. The chain must reach base; one
// that ends or goes past it, and an interval past the limits, is an error, never a shorter
// answer. A path that one commit changed and a later one restored is in it.
func (r *Repo) FirstParentPaths(base, tip string, limit IntervalLimits) (map[string]bool, error) {
	if !plumbing.IsHash(base) || !plumbing.IsHash(tip) {
		return nil, fmt.Errorf("gitcore: a first-parent interval requires full object ids")
	}
	paths := map[string]bool{}
	if base == tip {
		return paths, nil
	}
	// The commits first: an interval that is no answer, as after a force-push, compares no trees.
	reads := r.verifiedReads()
	last, err := reads.commit(base)
	if err != nil {
		return nil, err
	}
	cur, err := reads.commit(tip)
	if err != nil {
		return nil, err
	}
	trees := []string{cur.tree} // of the chain, tip's first
	for {
		if len(cur.parents) == 0 {
			return nil, fmt.Errorf("gitcore: the first-parent chain of %s ends before %s", tip, base)
		}
		if len(trees) > limit.Commits {
			return nil, fmt.Errorf("gitcore: the first-parent chain of %s does not reach %s within %d commits", tip, base, limit.Commits)
		}
		id := cur.parents[0]
		if id == base {
			break
		}
		if cur, err = reads.commit(id); err != nil {
			return nil, err
		}
		trees = append(trees, cur.tree)
	}
	if err := reads.atMostAhead(base, tip, limit.Commits); err != nil {
		return nil, err
	}
	trees = append(trees, last.tree)
	w := treeWalk{reads: reads, limit: limit.Paths, entries: treeWalkEntries, text: treeWalkText}
	for i, tree := range trees[:len(trees)-1] {
		w.paths = map[string]bool{}
		if err := w.changed("", 1, trees[i+1], tree); err != nil {
			return nil, fmt.Errorf("gitcore: a commit between %s and %s: %w", base, tip, err)
		}
		maps.Copy(paths, w.paths)
	}
	return paths, nil
}

// atMostAhead is an error when tip has more than limit commits that base, an ancestor of it, does
// not have. It goes back from both, newest first, until all that is left is base's. Commit times
// only order the walk: wrong ones make it count too many or give up, never too few.
func (v *verifiedReads) atMostAhead(base, tip string, limit int) error {
	type node struct {
		verifiedCommit
		ofBase, done bool
	}
	seen := map[string]*node{}
	var queue []*node // by time, newest last
	ahead, waiting := 0, 0
	add := func(id string, ofBase bool) error {
		if len(seen) >= 10*limit {
			return fmt.Errorf("gitcore: the commits between %s and %s cannot be counted within %d reads", base, tip, 10*limit)
		}
		c, err := v.commit(id)
		if err != nil {
			return err
		}
		n := &node{verifiedCommit: c, ofBase: ofBase}
		seen[id] = n
		at, _ := slices.BinarySearchFunc(queue, n, func(a, b *node) int { return cmp.Compare(a.when, b.when) })
		queue = slices.Insert(queue, at, n)
		if !ofBase {
			waiting++
		}
		return nil
	}
	if err := errors.Join(add(base, true), add(tip, false)); err != nil {
		return err
	}
	for waiting > 0 {
		n := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		n.done = true
		if !n.ofBase {
			waiting--
			if ahead++; ahead > limit {
				return fmt.Errorf("gitcore: %s has more than %d commits that %s does not have", tip, limit, base)
			}
		}
		for _, id := range n.parents {
			p := seen[id]
			if p == nil {
				if err := add(id, n.ofBase); err != nil {
					return err
				}
			} else if n.ofBase && !p.ofBase && !p.done {
				p.ofBase = true
				waiting--
			}
		}
	}
	return nil
}

// ErrNotRegularFile is a path that a commit does not have as a regular file: nothing there, a
// folder, a symlink or a submodule.
var ErrNotRegularFile = errors.New("gitcore: not a regular file in that commit")

// verifiedEntryAt returns what a commit has at a path; ok is false when it has nothing there. The
// path is written as Git writes it: names between single slashes.
func (r *Repo) verifiedEntryAt(commit, path string) (e verifiedEntry, ok bool, err error) {
	names := strings.Split(path, "/")
	for _, name := range names {
		if name == "" || name == "." || name == ".." || strings.Contains(name, "\x00") {
			return e, false, fmt.Errorf("gitcore: %q is not a path inside a commit", path)
		}
	}
	reads := r.verifiedReads()
	c, err := reads.commit(commit)
	if err != nil {
		return e, false, err
	}
	tree := c.tree
	for i, name := range names {
		entries, err := reads.tree(tree)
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
	case e.mode == modeCommit:
		return "commit", nil
	}
	return "blob", nil
}

// verifiedFilesMax is how many paths VerifiedFiles lists.
const verifiedFilesMax = 100_000

// VerifiedFiles returns every path below a folder of a commit, in Git's order: files, symlinks and
// submodules. A folder that is not there has none; a submodule at dir itself is the one path, as
// Git lists it. More than verifiedFilesMax are an error.
func (r *Repo) VerifiedFiles(commit, dir string) ([]string, error) {
	e, ok, err := r.verifiedEntryAt(commit, dir)
	if err == nil && ok && e.mode == modeCommit {
		return []string{dir}, nil
	}
	if err != nil || !ok || e.mode != modeTree {
		return nil, err
	}
	w := treeWalk{reads: r.verifiedReads(), paths: map[string]bool{}, limit: verifiedFilesMax, entries: treeWalkEntries, text: treeWalkText}
	if err := w.changed(dir+"/", 1, "", e.id); err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(w.paths)), nil
}

// VerifiedMessage returns a commit's message as it is stored. One that says it is not UTF-8 is an
// error.
func (r *Repo) VerifiedMessage(commit string) (string, error) {
	raw, err := r.verifiedReads().object(plumbing.CommitObject, commit)
	if err != nil {
		return "", err
	}
	header, message, ok := bytes.Cut(raw, []byte("\n\n"))
	if !ok || !utf8.Valid(message) || bytes.Contains(header, []byte("\nencoding ")) {
		return "", fmt.Errorf("gitcore: the message of commit %s is not plain UTF-8", commit)
	}
	return string(message), nil
}
