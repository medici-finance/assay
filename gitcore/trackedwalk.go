package gitcore

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// The tracked-files walk answers what status(false) answers, without the work go-git puts in:
//
//   - Staged changes. The tree id of each folder is worked out from the entries of the index. Where
//     it is the one HEAD has, the folder is not compared. What the index file says else is not
//     believed (indexfile.go).
//   - Changed files. Each tracked file is looked at once. It is read only when its size or times do
//     not settle it, by go-git's own rule. No .gitignore is read: it says nothing about a tracked
//     file.
//   - Names. Each folder that holds a tracked file is then listed once. What the disk does not list
//     is not there: it may open a file by another spelling, or through a link.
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
func (r *Repo) LookTracked() (TrackedLook, error) { return r.lookTracked(false) }

// LookUntilChanged is LookTracked for a caller that asks only whether Changed is empty. Changed may
// then leave out changes, and call one by another letter. No folder is listed once a change is
// found, so one that cannot be listed no longer makes the answer an error.
func (r *Repo) LookUntilChanged() (TrackedLook, error) { return r.lookTracked(true) }

func (r *Repo) lookTracked(anyChange bool) (TrackedLook, error) {
	st, look, err := r.trackedStatus(anyChange)
	if err != nil {
		return TrackedLook{}, fmt.Errorf("gitcore: status: %w", err)
	}
	look.Changed = trackedPorcelain(st)
	return look, nil
}

// trackedStatus is status(false) by the walk, or by go-git where the walk does not know.
func (r *Repo) trackedStatus(anyChange bool) (git.Status, TrackedLook, error) {
	st, look, err := r.walkTracked(anyChange)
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
	changed []git.StatusCode // for each entry: 0 when nothing was found by its name
	inexact []bool           // for each entry
	seen    []bool           // for each entry: its folder lists it
}

type trackedFolder struct {
	path          string
	kept, skipped bool // has entries that are checked out, or that skip-worktree leaves out
	listed        bool // its parent's listing has it as a folder
	absent        bool // it could not be opened, as there is none
	beside        []string
	err           error
}

func (r *Repo) walkTracked(anyChange bool) (git.Status, TrackedLook, error) {
	none := TrackedLook{}
	if r.gitDir == "" {
		return nil, none, errIndexUnknown
	}
	wt, err := r.repo.Worktree()
	if err != nil {
		return nil, none, err
	}
	indexPath := filepath.Join(r.gitDir, "index")
	if fi, err := os.Lstat(indexPath); err != nil || !fi.Mode().IsRegular() {
		return nil, none, errIndexUnknown
	}
	idx, err := readIndexFile(indexPath)
	if err != nil {
		return nil, none, err
	}
	if idx.unsealed {
		return nil, none, errIndexUnknown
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
	if len(staged) > 0 && anyChange {
		return stagedStatus(staged), none, nil
	}
	if err := w.lookAll(); err != nil {
		return nil, none, err
	}
	if anyChange {
		for i, code := range w.changed {
			if e := &w.idx.entries[i]; code == 0 && !e.skipped {
				code = git.Deleted // no name opens it
			} else if code != git.Modified {
				continue
			}
			return git.Status{w.idx.entries[i].name: {Staging: git.Unmodified, Worktree: code}}, none, nil
		}
	}
	w.listAll()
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
	n := len(w.idx.entries)
	w.changed, w.inexact, w.seen = make([]git.StatusCode, n), make([]bool, n), make([]bool, n)
	for i := range w.idx.entries {
		e := &w.idx.entries[i]
		if _, taken := w.names[e.name]; taken || !e.settled() || e.mode == filemode.Submodule || !treeName(lastName(e.name)) {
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

// stagedChanges is what differs between HEAD and the index, where go-git says so too.
func (r *Repo) stagedChanges(w *trackedWalk) (map[string]git.StatusCode, error) {
	store, packs, done := r.heldReads()
	defer done()
	head, err := r.headTree(store, packs)
	if err != nil {
		return nil, err
	}
	staged, err := stagedEntries(w.idx.entries, store, head)
	if err != nil {
		return nil, err
	}
	if len(staged) > 0 && w.folders[0].skipped {
		return nil, errIndexUnknown // go-git takes no notice of what is staged there
	}
	for p, code := range staged {
		if code == git.Deleted && !w.surelyDeleted(p) {
			return nil, errIndexUnknown
		}
	}
	return staged, nil
}

// surelyDeleted reports whether go-git too calls p, which only HEAD has, deleted. It takes a path
// that is still on disk for an untracked file, unless git ignores it, and refuses some names.
func (w *trackedWalk) surelyDeleted(p string) bool {
	if _, folder := w.names[p]; folder {
		return false
	}
	_, err := os.Lstat(filepath.Join(w.top, filepath.FromSlash(p)))
	if !os.IsNotExist(err) {
		return false
	}
	for ; p != ""; p = parentFolder(p) {
		if at, known := w.names[p]; known && at >= 0 || !treeName(lastName(p)) {
			return false
		}
	}
	return true
}

func stagedStatus(staged map[string]git.StatusCode) git.Status {
	st := git.Status{}
	for p, code := range staged {
		st[p] = &git.FileStatus{Staging: code, Worktree: git.Unmodified}
	}
	return st
}

// walkers is how many goroutines look at the disk at a time. The kernel does most of the work, and
// more than a few callers at once wait for each other there.
var walkers = min(4, runtime.GOMAXPROCS(0))

// each calls do for every number below n, from several goroutines. It stops at an error.
func each(n int, do func(int) error) error {
	const batch = 64
	var next atomic.Int64
	var failed atomic.Pointer[error]
	var wg sync.WaitGroup
	for range min(walkers, n/batch+1) {
		wg.Go(func() {
			for failed.Load() == nil {
				to := int(next.Add(batch))
				if to-batch >= n {
					return
				}
				for i := to - batch; i < min(to, n); i++ {
					if err := do(i); err != nil {
						failed.Store(&err)
						return
					}
				}
			}
		})
	}
	wg.Wait()
	if err := failed.Load(); err != nil {
		return *err
	}
	return nil
}

var lstatTracked = os.Lstat // a test counts the files that are looked at

// lookAll looks at every tracked file by its name. What it finds counts only if the folder lists it.
func (w *trackedWalk) lookAll() error {
	return each(len(w.idx.entries), func(i int) error {
		e := &w.idx.entries[i]
		if e.skipped {
			return nil
		}
		fi, err := lstatTracked(filepath.Join(w.top, filepath.FromSlash(e.name)))
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		code, exact, err := w.look(e, fi)
		w.changed[i], w.inexact[i] = code, !exact
		return err
	})
}

// listAll lists every folder that has a file checked out.
func (w *trackedWalk) listAll() {
	_ = each(len(w.folders), func(i int) error { // each folder keeps its own error
		if f := &w.folders[i]; f.kept {
			f.err = w.list(f)
		}
		return nil
	})
}

var openFolder = os.Open // a test counts the folders that are listed

// list reads one folder. What it finds counts only if every folder above turns out to be one.
func (w *trackedWalk) list(f *trackedFolder) error {
	dir, err := openFolder(filepath.Join(w.top, filepath.FromSlash(f.path)))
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
		default:
			w.seen[at] = true
		}
	}
	return nil
}

// look compares a file with its entry as go-git does. exact is whether git would not read it.
func (w *trackedWalk) look(e *indexEntry, fi os.FileInfo) (code git.StatusCode, exact bool, err error) {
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
	st := stagedStatus(staged)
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
		look.Untracked = append(look.Untracked, f.beside...)
	}
	for i := range w.idx.entries {
		e := &w.idx.entries[i]
		look.Exact = look.Exact && !e.assumed && !w.inexact[i]
		if e.skipped {
			continue
		}
		code := w.changed[i]
		if !w.seen[i] || !w.folders[^w.names[parentFolder(e.name)]].listed {
			code = git.Deleted
		} else if code == 0 {
			return nil, look, errIndexUnknown // it came between the look and the listing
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
