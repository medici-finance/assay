package gitcore

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/storer"
)

// The tracked-files walk answers what status(false) answers, without the work go-git puts in:
//
//   - Staged changes. The index keeps the tree id of each folder that nobody staged a change in.
//     Where that id is the one HEAD has, the folder is not compared.
//   - Changed files. Each folder that holds a tracked file is listed once, by several goroutines,
//     and each tracked file in it is looked at once. It is read only when its size or times do not
//     settle it, by go-git's own rule. No .gitignore is read: it says nothing about a tracked file.
//
// It goes by the names the disk lists and never looks a name up, so a disk that ignores case cannot
// answer for another spelling, nor a link for a folder.
//
// It knows plain cases only: files and links, and folders on both sides. For anything else, and for
// every error, go-git is asked as before, and its answer or its error stands.

// TrackedLook is what one look at a checkout found.
type TrackedLook struct {
	// Changed is DirtyTrackedPorcelain's answer.
	Changed string
	// Exact says that git itself would find no change in a tracked file without reading one: each
	// has the size, times, owner and inode that git recorded, none was written as late as the
	// index was, and nothing is staged. It also says that the index has no mark that hides a
	// change, no submodule and no conflict.
	Exact bool
	// Untracked has every file and folder that stands beside the tracked ones, ignored or not, when
	// Exact is set. What is inside such a folder was not looked at.
	Untracked []string
}

// LookTracked is DirtyTrackedPorcelain with what the same look at the disk says besides.
func (r *Repo) LookTracked() (TrackedLook, error) {
	st, look, err := r.trackedStatus()
	if err != nil {
		return TrackedLook{}, err
	}
	look.Changed = trackedPorcelain(st)
	return look, nil
}

// trackedStatus is status(false) by the walk, or by go-git where the walk does not know.
func (r *Repo) trackedStatus() (git.Status, TrackedLook, error) {
	st, look, err := r.walkTracked()
	if err != nil {
		st, err = r.status(false)
		look = TrackedLook{}
	}
	return st, look, err
}

// trackedWalk is one run of the walk.
type trackedWalk struct {
	top     string
	disk    billy.Filesystem // go-git's view of the checkout, which refuses some names
	idx     *indexFile
	names   map[string]int // an entry's place in idx.entries, or ^ a folder's place in folders
	folders []trackedFolder
	changed []git.StatusCode // for each entry
}

type trackedFolder struct {
	path          string
	kept, skipped bool // has entries that are checked out, or that skip-worktree leaves out
	listed        bool // its parent's listing has it as a folder
	absent        bool // it could not be opened, as there is none
	beside        []string
	inexact       bool
	err           error
}

func (r *Repo) walkTracked() (git.Status, TrackedLook, error) {
	none := TrackedLook{}
	if r.gitDir == "" {
		return nil, none, errIndexUnknown
	}
	wt, err := r.repo.Worktree()
	if err != nil {
		return nil, none, err
	}
	indexPath := filepath.Join(r.gitDir, "index")
	idx, err := readIndexFile(indexPath)
	if err != nil {
		return nil, none, err
	}
	w := &trackedWalk{top: wt.Filesystem.Root(), disk: wt.Filesystem, idx: idx, names: make(map[string]int, len(idx.entries)*5/4)}
	// go-git reads the submodules from this file, whatever the index says.
	if _, err := os.Lstat(filepath.Join(w.top, ".gitmodules")); !os.IsNotExist(err) {
		return nil, none, errIndexUnknown
	}
	if err := w.plan(); err != nil {
		return nil, none, err
	}
	staged, err := r.stagedChanges(w)
	if err != nil {
		return nil, none, err
	}
	w.run()
	st, look, err := w.result(staged)
	if err != nil {
		return nil, none, err
	}
	// Somebody staged or checked out something meanwhile: the answer is of no one moment.
	if now, err := os.Lstat(indexPath); err != nil || !os.SameFile(now, idx.stat) || now.Size() != idx.stat.Size() || !now.ModTime().Equal(idx.stat.ModTime()) {
		return nil, none, errIndexUnknown
	}
	return st, look, nil
}

// plan names every folder that has an entry.
func (w *trackedWalk) plan() error {
	w.folders = []trackedFolder{{listed: true}}
	w.names[""] = ^0
	w.changed = make([]git.StatusCode, len(w.idx.entries))
	for i, e := range w.idx.entries {
		if _, taken := w.names[e.name]; taken || !treeName(lastName(e.name)) {
			return errIndexUnknown
		}
		w.names[e.name] = i
		for p := parentFolder(e.name); ; p = parentFolder(p) {
			at, known := w.names[p]
			if known && at >= 0 {
				return errIndexUnknown // a file and a folder of one name
			}
			if !known {
				if name := lastName(p); !ordinaryName(name) {
					// Where go-git refuses the name, its error stands.
					if _, err := w.disk.Lstat(p); !treeName(name) || err != nil && !os.IsNotExist(err) {
						return errIndexUnknown
					}
				}
				at = ^len(w.folders)
				w.names[p] = at
				w.folders = append(w.folders, trackedFolder{path: p})
			}
			f := &w.folders[^at]
			told := e.skipped && f.skipped || !e.skipped && f.kept // then so is every folder above it
			f.skipped, f.kept = f.skipped || e.skipped, f.kept || !e.skipped
			if p == "" || told {
				break
			}
		}
	}
	w.folders[0].kept = true
	return nil
}

func lastName(p string) string { return p[strings.LastIndexByte(p, '/')+1:] }

// ordinaryName reports whether go-git surely takes one part of a path as it is, in a tree and on
// disk. It refuses what may be a spelling of .git, a control character and, on disk, the device
// names of Windows with any extension.
func ordinaryName(name string) bool {
	for i := range len(name) {
		if c := name[i]; c < ' ' || c > '~' || c == '\\' || c == ':' || c == '~' {
			return false
		}
	}
	low := strings.ToLower(name[:min(len(name), 4)])
	if low == ".git" {
		return false
	}
	stem, _, _ := strings.Cut(strings.ToLower(name), ".")
	switch stem = strings.TrimRight(stem, " "); stem {
	case "con", "prn", "aux", "nul":
		return false
	}
	return len(stem) != 4 || low[:3] != "com" && low[:3] != "lpt"
}

// treeName reports whether go-git takes name as one of a tree's entries.
func treeName(name string) bool {
	if ordinaryName(name) {
		return true
	}
	walk := object.NewTreeWalker(&object.Tree{Entries: []object.TreeEntry{{Name: name, Mode: filemode.Regular}}}, false, nil)
	defer walk.Close()
	_, _, err := walk.Next()
	return err == nil
}

// stagedChanges is what differs between HEAD and the index.
func (r *Repo) stagedChanges(w *trackedWalk) (map[string]git.StatusCode, error) {
	packs, store := r.packs, r.repo.Storer
	if packs == nil {
		own := NewPackReader(NewObjectCache())
		defer func() { _ = own.Close() }() // only read from
		store, packs = own.over(store, r.commonDir)
	}
	head, err := r.headTree(store, packs)
	if err != nil {
		return nil, err
	}
	if w.unstaged("", head) {
		return nil, nil
	}
	if w.folders[0].skipped {
		return nil, errIndexUnknown // go-git takes no notice of what is staged there
	}
	d := stagedDiff{w, store, map[string]git.StatusCode{}, make([]bool, len(w.idx.entries))}
	if err := d.folder("", head); err != nil {
		return nil, err
	}
	for i, seen := range d.inHead {
		if !seen {
			d.found[w.idx.entries[i].name] = git.Added
		}
	}
	return d.found, nil
}

// below is the range of the entries in folder, which the index keeps together.
func (w *trackedWalk) below(folder string) (from, to int) {
	if folder == "" {
		return 0, len(w.idx.entries)
	}
	first := func(bound string) int {
		at, _ := slices.BinarySearchFunc(w.idx.entries, bound, func(e indexEntry, s string) int { return strings.Compare(e.name, s) })
		return at
	}
	return first(folder + "/"), first(folder + "0") // the character after the slash
}

// unstaged reports whether the index holds in folder just what tree does, by git's own note of it.
func (w *trackedWalk) unstaged(folder string, tree plumbing.Hash) bool {
	noted, ok := w.idx.folders[folder]
	from, to := w.below(folder)
	return ok && noted.tree == tree && noted.entries == to-from
}

// stagedDiff compares the folders of HEAD with the index.
type stagedDiff struct {
	*trackedWalk
	store  storer.EncodedObjectStorer
	found  map[string]git.StatusCode
	inHead []bool // for each entry
}

func (d *stagedDiff) folder(folder string, id plumbing.Hash) error {
	if d.unstaged(folder, id) {
		from, to := d.below(folder)
		for i := from; i < to; i++ {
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
		at, known := d.names[name]
		switch {
		case !treeName(e.Name) || known && (at < 0) != (e.Mode == filemode.Dir):
			return errIndexUnknown
		case e.Mode == filemode.Dir:
			if err := d.folder(name, e.Hash); err != nil {
				return err
			}
		case !known:
			// go-git takes a path that is still on disk for an untracked file, unless git ignores it.
			if _, err := os.Lstat(filepath.Join(d.top, filepath.FromSlash(name))); !os.IsNotExist(err) {
				return errIndexUnknown
			}
			d.found[name] = git.Deleted
		default:
			d.inHead[at] = true
			mode := e.Mode
			if mode == filemode.Deprecated {
				mode = filemode.Regular
			}
			if in := &d.idx.entries[at]; in.hash != e.Hash || in.mode != mode {
				d.found[name] = git.Modified
			}
		}
	}
	return nil
}

// run lists every folder that has a file checked out.
func (w *trackedWalk) run() {
	todo := make(chan *trackedFolder)
	var wg sync.WaitGroup
	for range min(walkers, len(w.folders)) {
		wg.Go(func() {
			for f := range todo {
				f.err = w.list(f)
			}
		})
	}
	for i := range w.folders {
		if w.folders[i].kept {
			todo <- &w.folders[i]
		}
	}
	close(todo)
	wg.Wait()
}

// walkers is how many folders are read at a time. The kernel does most of the work, and more than a
// few callers at once wait for each other there.
var walkers = min(8, runtime.GOMAXPROCS(0))

// list reads one folder. What it finds counts only if every folder above turns out to be one.
func (w *trackedWalk) list(f *trackedFolder) error {
	dir, err := os.Open(filepath.Join(w.top, filepath.FromSlash(f.path)))
	if os.IsNotExist(err) {
		f.absent = true
		return nil
	}
	if err != nil {
		return err
	}
	entries, err := dir.ReadDir(-1)
	if err = errors.Join(err, dir.Close()); err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if f.path != "" {
			name = f.path + "/" + name
		}
		at, tracked := w.names[name]
		switch {
		case !tracked:
			if name != git.GitDirName {
				f.beside = append(f.beside, name)
			}
		case at < 0 != e.IsDir():
			return errIndexUnknown // a file where a folder was, or the other way round
		case at < 0:
			w.folders[^at].listed = true // no other goroutine writes it: a folder has one parent
		case w.idx.entries[at].skipped:
		default:
			code, exact, err := w.look(&w.idx.entries[at], e)
			if err != nil {
				return err
			}
			w.changed[at] = code
			f.inexact = f.inexact || !exact
		}
	}
	return nil
}

// look compares a file with its entry as go-git does. exact is whether git would not read it.
func (w *trackedWalk) look(e *indexEntry, found os.DirEntry) (code git.StatusCode, exact bool, err error) {
	fi, err := entryInfo(found)
	if err != nil {
		return 0, false, err
	}
	mode, err := filemode.NewFromOSFileMode(fi.Mode())
	if err != nil { // a pipe, a socket or a device
		return 0, false, err
	}
	mtime, written := fi.ModTime(), w.idx.stat.ModTime()
	if uint32(fi.Size()) == e.size && mode == e.mode && e.mtime != [2]uint32{} && mtime.Before(written) && //nolint:gosec // git keeps as many bits
		mtime.Equal(time.Unix(int64(e.mtime[0]), int64(e.mtime[1]))) {
		return git.Unmodified, w.settled(e, fi), nil
	}
	if mode == e.mode && w.hash(e.name, fi) == e.hash {
		return git.Unmodified, false, nil
	}
	return git.Modified, false, nil
}

// settled reports whether git too, at its strictest, takes a file that go-git's rule takes for
// unchanged to be so.
func (w *trackedWalk) settled(e *indexEntry, fi os.FileInfo) bool {
	// Git sets the size to 0 to have a file that was written as late as the index read next time.
	if e.size == 0 && e.hash != emptyBlob {
		return false
	}
	// Some disks keep only whole or even seconds: a later write may then have the same time.
	if mtime := fi.ModTime(); mtime.Nanosecond() == 0 && w.idx.stat.ModTime().Sub(mtime) < 3*time.Second {
		return false
	}
	return sameOwnerAndChange(e, fi)
}

var emptyBlob = plumbing.ComputeHash(plumbing.BlobObject, nil)

// hash is the id of a file's content as it is on disk, or the zero id if it cannot be read. Like
// go-git it goes through no filter.
func (w *trackedWalk) hash(name string, fi os.FileInfo) plumbing.Hash {
	h := plumbing.NewHasher(plumbing.BlobObject, fi.Size())
	if fi.Mode()&os.ModeSymlink != 0 {
		target, err := w.disk.Readlink(name)
		if err != nil {
			return plumbing.ZeroHash
		}
		_, _ = io.WriteString(h, target) // a hash never fails a write
		return h.Sum()
	}
	f, err := w.disk.Open(name)
	if err != nil {
		return plumbing.ZeroHash
	}
	defer func() { _ = f.Close() }()
	if _, err := io.Copy(h, f); err != nil {
		return plumbing.ZeroHash
	}
	return h.Sum()
}

// result puts together what the goroutines found.
func (w *trackedWalk) result(staged map[string]git.StatusCode) (git.Status, TrackedLook, error) {
	st := git.Status{}
	for p, code := range staged {
		st[p] = &git.FileStatus{Staging: code, Worktree: git.Unmodified}
	}
	look := TrackedLook{Exact: len(staged) == 0 && !w.folders[0].skipped}
	order := make([]int, len(w.folders))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return strings.Compare(w.folders[a].path, w.folders[b].path) })
	for _, i := range order { // a folder comes after the one it is in
		f := &w.folders[i]
		if f.listed = f.listed && w.folders[^w.names[parentFolder(f.path)]].listed; !f.listed {
			if f.kept && f.skipped {
				return nil, look, errIndexUnknown // go-git calls a file deleted that is left out on purpose
			}
			continue
		}
		if f.err != nil || f.absent && f.kept {
			return nil, look, errors.Join(errIndexUnknown, f.err)
		}
		look.Exact = look.Exact && !f.inexact
		look.Untracked = append(look.Untracked, f.beside...)
	}
	for i := range w.idx.entries {
		e := &w.idx.entries[i]
		look.Exact = look.Exact && !e.assumed
		if e.skipped {
			continue
		}
		code := w.changed[i]
		if code == 0 || !w.folders[^w.names[parentFolder(e.name)]].listed {
			code = git.Deleted // no listing has it
		}
		if code == git.Unmodified {
			continue
		}
		look.Exact = false
		if s := st[e.name]; s != nil {
			s.Worktree = code
		} else {
			st[e.name] = &git.FileStatus{Staging: git.Unmodified, Worktree: code}
		}
	}
	if !look.Exact {
		look.Untracked = nil
	}
	slices.Sort(look.Untracked)
	return st, look, nil
}

// sameStat compares as git does, which keeps the low 32 bits of each.
func sameStat(e *indexEntry, sec, nsec int64, inode uint64, uid, gid uint32) bool {
	return e.ctime == [2]uint32{uint32(sec), uint32(nsec)} && e.inode == uint32(inode) && e.uid == uid && e.gid == gid //nolint:gosec // on purpose
}
