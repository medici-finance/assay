package gitcore

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/go-git/go-billy/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/hash"
)

// reflock.go — removing and writing refs under git's own locks.
//
// go-git takes no lock that git knows. Its RemoveRef reads packed-refs, writes a copy without
// one ref and renames the copy over the file, so a branch that a concurrent `git pack-refs`
// moved into packed-refs in between is lost (#10457). Its SetReference writes the loose file in
// place, so a value written while `git pack-refs` deletes that loose file is lost too.
//
// This file follows the protocol of git's files backend (refs/files-backend.c and
// refs/packed-backend.c, read at v2.43.0) for a transaction that deletes refs:
//
//  1. create <ref>.lock for each ref, then read the ref and compare it with the expected value;
//  2. create packed-refs.lock, and only then read packed-refs;
//  3. write the new packed-refs to a separate file and rename it into place;
//  4. delete the loose files, still holding packed-refs.lock;
//  5. remove packed-refs.lock, the reflogs and the <ref>.lock files.
//
// The new content is not written into packed-refs.lock itself: renaming that file would end the
// lock before step 4, and a `git pack-refs` in that gap would read the loose file and pack the
// ref again. The packed entry goes before the loose file, so a run that stops between the two
// leaves the ref at its current value and never at an older packed one.
//
// Every lock is created with O_EXCL. One that another process holds is waited for, for a limited
// time, and never removed. Every return and a panic remove the locks taken here. A killed
// process leaves them, as a killed git does: git and this package then refuse to touch what the
// lock covers until somebody deletes the file, and the error names it. The unfinished copy
// (packed-refs.new-*) that a kill can leave as well is read by nobody and blocks nothing.
//
// The git binary would do the same with `update-ref --stdin`. gitcore runs no external git and
// no hooks (see the package comment), and that command refuses the whole transaction for one ref
// that changed, where a prune keeps that ref and removes the others.

// How long to wait for a lock another process holds. git waits 1 s for packed-refs.lock and
// 100 ms for a ref. These are longer because the refs of a fetch that gives up on its staging
// namespace stay behind. Variables so that a test with a held lock is quick.
var (
	packedRefsLockWait = 5 * time.Second
	refLockWait        = time.Second
)

// packedRefsRead is called with packed-refs.lock held, after packed-refs was read and before it
// is replaced. Tests use it to run a concurrent git at exactly that point.
var packedRefsRead = func() {}

var errRefChanged = errors.New("it changed since it was read, so it was left alone")

const lockSuffix = ".lock"

// lockFile is a <path>.lock created by this process.
type lockFile struct {
	path string
	info os.FileInfo
}

// acquireLock creates path+".lock" exclusively. While another process holds it, it retries with
// git's quadratic backoff until deadline; it always tries at least once.
func acquireLock(path string, deadline time.Time) (*lockFile, error) {
	name := path + lockSuffix
	for n := 1; ; n++ {
		f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
		if err == nil {
			info, serr := f.Stat()
			if err := errors.Join(serr, f.Close()); err != nil {
				_ = os.Remove(name)
				return nil, err
			}
			return &lockFile{path: name, info: info}, nil
		}
		// Windows reports a lock file that is just being deleted as access denied.
		held := errors.Is(err, fs.ErrExist) || runtime.GOOS == "windows" && errors.Is(err, fs.ErrPermission)
		if !held {
			return nil, err
		}
		left := time.Until(deadline)
		if left <= 0 {
			return nil, fmt.Errorf("%s is held by another git process; if none is running, a killed one left it and it has to be deleted by hand: %w", name, err)
		}
		backoff := time.Duration(min(n*n, 1000)) * time.Millisecond
		time.Sleep(min(left, backoff*3/4+rand.N(backoff/2)))
	}
}

// release removes the lock file, unless somebody replaced it with one of their own. It does
// nothing the second time.
func (l *lockFile) release() {
	if l == nil || l.info == nil {
		return
	}
	if now, err := os.Lstat(l.path); err == nil && os.SameFile(now, l.info) {
		_ = os.Remove(l.path)
	}
	l.info = nil
}

// replaceFile renames from over to. Windows refuses that while a reader has to open, so there it
// is retried for a short time, as git does.
func replaceFile(from, to string) error {
	err := os.Rename(from, to)
	for n := 1; err != nil && runtime.GOOS == "windows" && n <= 10; n++ {
		time.Sleep(time.Duration(n) * 10 * time.Millisecond)
		err = os.Rename(from, to)
	}
	return err
}

// refRemoval is one ref to remove. With a non-nil old it is removed only while it is a direct
// ref with that value; a nil old removes it whatever it holds, as `git update-ref -d` does
// without an old value.
type refRemoval struct {
	name plumbing.ReferenceName
	old  *plumbing.Hash
}

// refOutcome says whether the ref is gone. err can be set for a removed ref too: its reflog
// could then not be removed.
type refOutcome struct {
	removed bool
	err     error
}

// heldRef is a ref whose <ref>.lock removeRefs holds.
type heldRef struct {
	index int // in the caller's list
	refRemoval
	gitDir string // the directory its loose file and its reflog are in
	path   string
	lock   *lockFile
	loose  bool
}

// removeRefs removes refs as git does (see the top of this file), all packed ones in a single
// rewrite of packed-refs. The outcomes are in the order of refs. A ref that cannot be locked or
// changed is left alone and reported, and the others are still removed; when packed-refs cannot
// be locked, read or replaced, no ref is removed. A ref that does not exist counts as removed.
//
// drop, when not empty, is a namespace ("refs/x/") whose packed entries go in the same rewrite.
func (r *Repo) removeRefs(refs []refRemoval, drop string) []refOutcome {
	out := make([]refOutcome, len(refs))
	held := make([]*heldRef, 0, len(refs))
	defer func() {
		for _, h := range held {
			h.lock.release()
			removeEmptyParents(filepath.Join(h.gitDir, "refs"), h.name.String())
		}
	}()

	// One limit for all refs together, so that many left-over locks do not add up.
	deadline := time.Now().Add(refLockWait)
	for i, ref := range refs {
		h := &heldRef{index: i, refRemoval: ref}
		if out[i].err = r.lockForRemoval(h, deadline); out[i].err == nil {
			held = append(held, h)
		} else if h.lock != nil {
			h.lock.release()
			removeEmptyParents(filepath.Join(h.gitDir, "refs"), ref.name.String())
		}
	}
	if len(held) == 0 {
		return out
	}

	common, err := r.commonGitDir()
	if err == nil {
		err = rewritePackedRefs(common, func(records []packedRef) map[int]bool {
			return selectPacked(records, held, out, drop)
		}, func() {
			for _, h := range held {
				if h.loose && out[h.index].err == nil {
					if rerr := os.Remove(h.path); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
						out[h.index].err = rerr
					}
				}
			}
		})
	}
	for _, h := range held {
		o := &out[h.index]
		switch {
		case err != nil:
			o.err = err
		case o.err == nil:
			// The ref lock is still held, so no new ref of this name can have a reflog yet.
			o.removed, o.err = true, removeReflog(h.gitDir, h.name.String())
		}
	}
	return out
}

// lockForRemoval takes h's ref lock and checks the loose value.
func (r *Repo) lockForRemoval(h *heldRef, deadline time.Time) (err error) {
	if h.gitDir, h.path, err = r.refPath(h.name.String()); err != nil {
		return err
	}
	if h.lock, err = lockRef(h.path, deadline); err != nil {
		return err
	}
	value, err := readLooseRef(h.path)
	if err != nil {
		return err
	}
	h.loose = value.exists && spelledExactly(h.gitDir, h.name.String())
	if h.loose && h.old != nil && (value.symbolic || value.hash != *h.old) {
		return errRefChanged
	}
	return nil
}

// selectPacked picks the packed-refs records to leave out: those of the held refs and those under
// drop. A held ref that is only packed, with another value than expected, is reported and kept.
func selectPacked(records []packedRef, held []*heldRef, out []refOutcome, drop string) map[int]bool {
	byName := make(map[string]*heldRef, len(held))
	for _, h := range held {
		byName[h.name.String()] = h
	}
	for _, rec := range records {
		if h := byName[rec.name]; h != nil && !h.loose && h.old != nil && rec.hash != *h.old {
			out[h.index].err = errRefChanged
		}
	}
	gone := map[int]bool{}
	for i, rec := range records {
		h := byName[rec.name]
		if h != nil && out[h.index].err == nil || drop != "" && strings.HasPrefix(rec.name, drop) {
			gone[i] = true
		}
	}
	return gone
}

// writeRef sets ref name to value under its <ref>.lock. A non-nil old is the value it must still
// have, and the zero hash means that it must not exist; otherwise nothing is written. A symbolic
// ref is replaced, not followed, and only when old is nil. No reflog is written.
func (r *Repo) writeRef(name plumbing.ReferenceName, value plumbing.Hash, old *plumbing.Hash) error {
	gitDir, path, err := r.refPath(name.String())
	if err != nil {
		return err
	}
	return writeRefFile(gitDir, path, name.String(), value, old)
}

// writeRefFile is writeRef for the ref whose loose file is path. It also writes HEAD.
func writeRefFile(gitDir, path, name string, value plumbing.Hash, old *plumbing.Hash) (err error) {
	lock, err := lockRef(path, time.Now().Add(refLockWait))
	if err != nil {
		return err
	}
	defer func() {
		lock.release()
		if err != nil {
			removeEmptyParents(filepath.Join(gitDir, "refs"), name)
		}
	}()
	if old != nil {
		now, err := readLooseRef(path)
		if err != nil {
			return err
		}
		if !now.exists {
			if now.hash, err = packedValue(gitDir, name); err != nil {
				return err
			}
		}
		if now.symbolic || now.hash != *old {
			return errRefChanged
		}
	}
	if err := os.WriteFile(lock.path, []byte(value.String()+"\n"), 0o666); err != nil {
		return err
	}
	// An empty directory left by refs below this name is in the way, as for git.
	removeEmptyTree(filepath.Join(gitDir, "refs"), name)
	if err := replaceFile(lock.path, path); err != nil {
		return err
	}
	lock.info = nil // renamed: there is no lock file any more
	return nil
}

// refPath returns the git directory that holds ref name and the path of its loose file. That is
// the common directory, except for the refs git keeps for each worktree on its own.
func (r *Repo) refPath(name string) (gitDir, path string, err error) {
	if gitDir, err = r.commonGitDir(); err != nil {
		return "", "", fmt.Errorf("could not locate the common git directory: %w", err)
	}
	for _, own := range []string{"refs/bisect/", "refs/rewritten/", "refs/worktree/"} {
		if strings.HasPrefix(name, own) {
			if gitDir, _, err = resolveGitDir(r.dir); err != nil {
				return "", "", err
			}
		}
	}
	path = looseRefPath(filepath.Join(gitDir, "refs"), name)
	if path == "" || !safeRefName(name) {
		return "", "", fmt.Errorf("%q is not a ref name that can be stored", name)
	}
	return gitDir, path, nil
}

// safeRefName refuses the names git never stores that would lead outside refs/, or to a lock
// file or a device, on one of the supported systems. looseRefPath refuses "." and "..".
func safeRefName(name string) bool {
	if !filepath.IsLocal(filepath.FromSlash(name)) || strings.ContainsFunc(name, func(c rune) bool {
		return c < 0x20 || c == 0x7f || strings.ContainsRune(`\:*?[~^ `, c)
	}) {
		return false
	}
	return !slices.ContainsFunc(strings.Split(name, "/"), func(part string) bool {
		return strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".") || strings.HasSuffix(part, lockSuffix)
	})
}

// lockRef takes <path>.lock, creating the directories of the ref. Another process may remove an
// empty one of them at the same time, so that is tried again.
func lockRef(path string, deadline time.Time) (*lockFile, error) {
	for try := 1; ; try++ {
		err := os.MkdirAll(filepath.Dir(path), 0o777)
		if err == nil {
			var lock *lockFile
			if lock, err = acquireLock(path, deadline); err == nil {
				return lock, nil
			}
		}
		if try == 3 || !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
}

// looseRef is what a loose ref file holds.
type looseRef struct {
	exists   bool
	symbolic bool
	hash     plumbing.Hash
}

// readLooseRef reads the loose ref at path. A file that holds no ref is an error, as for git.
func readLooseRef(path string) (looseRef, error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || err == nil && fi.IsDir() {
		return looseRef{}, nil
	}
	if err != nil {
		return looseRef{}, err
	}
	if fi.Mode()&fs.ModeSymlink != 0 { // the old form of a symbolic ref
		return looseRef{exists: true, symbolic: true}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return looseRef{}, err
	}
	text := strings.TrimSpace(string(data))
	if strings.HasPrefix(text, "ref:") {
		return looseRef{exists: true, symbolic: true}, nil
	}
	id, _, _ := strings.Cut(text, " ")
	if !isObjectID(id) {
		return looseRef{}, errors.New("its file does not hold a ref")
	}
	return looseRef{exists: true, hash: plumbing.NewHash(id)}, nil
}

func isObjectID(s string) bool {
	return len(s) == hash.HexSize && strings.Trim(s, "0123456789abcdefABCDEF") == ""
}

// removeReflog removes the reflog of ref name and the directories that leaves empty.
func removeReflog(gitDir, name string) error {
	logs := filepath.Join(gitDir, "logs", "refs")
	path := looseRefPath(logs, name)
	// Only a file is a reflog; a directory (or a path through a file) is none of this ref's.
	if fi, err := os.Lstat(path); err == nil && !fi.IsDir() {
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("removed, but its reflog could not be: %w", err)
		}
	}
	removeEmptyParents(logs, name)
	return nil
}

// spelledExactly reports whether the loose file of ref name is stored under that very spelling.
// On a file system that ignores case, the path of a packed refs/heads/Fix also opens the loose
// file of refs/heads/fix, and that one must not be deleted.
func spelledExactly(gitDir, name string) bool {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		return true
	}
	return storedAs(name, func(dir string) ([]os.DirEntry, error) {
		return os.ReadDir(filepath.Join(gitDir, filepath.FromSlash(dir)))
	})
}

func storedAs(name string, list func(dir string) ([]os.DirEntry, error)) bool {
	dir := ""
	for part := range strings.SplitSeq(name, "/") {
		entries, err := list(dir)
		if err != nil || !slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == part }) {
			return false
		}
		dir += part + "/"
	}
	return true
}

// packedRef is one ref in packed-refs. Its bytes, with the peeled line that may follow, are
// data[start:end].
type packedRef struct {
	name       string
	hash       plumbing.Hash
	start, end int
}

// parsePackedRefs reads the content of packed-refs. The header and other comment lines belong to
// no record. Any other line that is not a ref, or the peeled value of the ref before it, is an
// error, and so is a last line without its newline: git refuses such a file as well.
func parsePackedRefs(data []byte) ([]packedRef, error) {
	var records []packedRef
	peelable := false
	for pos := 0; pos < len(data); {
		size := bytes.IndexByte(data[pos:], '\n') + 1
		if size == 0 {
			return nil, errors.New("packed-refs ends in the middle of a line")
		}
		line, end := string(data[pos:pos+size-1]), pos+size
		id, name, isRef := strings.Cut(line, " ")
		switch {
		case strings.HasPrefix(line, "#"):
			peelable = false
		case peelable && strings.HasPrefix(line, "^") && isObjectID(line[1:]):
			records[len(records)-1].end = end
			peelable = false
		case isRef && isObjectID(id) && name != "" && !strings.Contains(name, " "):
			records = append(records, packedRef{name: name, hash: plumbing.NewHash(id), start: pos, end: end})
			peelable = true
		default:
			return nil, fmt.Errorf("packed-refs has a line that is not a ref at byte %d", pos)
		}
		pos = end
	}
	return records, nil
}

// packedRefsPath is the packed-refs file of a common git directory. As git does, it follows a
// symbolic link, so that the file it names is locked and replaced and the link stays.
func packedRefsPath(gitDir string) string {
	path := filepath.Join(gitDir, "packed-refs")
	for range 5 {
		target, err := os.Readlink(path)
		if err != nil {
			break
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		path = target
	}
	return path
}

// readPackedRefs reads and parses packed-refs; a missing file holds no refs.
func readPackedRefs(path string) ([]byte, []packedRef, error) {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	records, err := parsePackedRefs(data)
	return data, records, err
}

// packedValue is the value ref name has in packed-refs, or the zero hash.
func packedValue(gitDir, name string) (plumbing.Hash, error) {
	_, records, err := readPackedRefs(packedRefsPath(gitDir))
	for _, rec := range records {
		if rec.name == name {
			return rec.hash, err
		}
	}
	return plumbing.ZeroHash, err
}

// rewritePackedRefs takes packed-refs.lock, reads packed-refs and leaves out the records that
// choose returns the indexes of. All other bytes stay as they are; with nothing to leave out the
// file is not written. It then calls then, still holding the lock. After an error packed-refs is
// unchanged and then was not called.
func rewritePackedRefs(gitDir string, choose func([]packedRef) map[int]bool, then func()) error {
	path := packedRefsPath(gitDir)
	lock, err := acquireLock(path, time.Now().Add(packedRefsLockWait))
	if err != nil {
		return err
	}
	defer lock.release()
	data, records, err := readPackedRefs(path)
	if err != nil {
		return err
	}
	gone := choose(records)
	packedRefsRead()
	if len(gone) > 0 {
		kept := make([]byte, 0, len(data))
		from := 0
		for i, rec := range records {
			if gone[i] {
				kept = append(kept, data[from:rec.start]...)
				from = rec.end
			}
		}
		if err := replacePackedRefs(path, append(kept, data[from:]...)); err != nil {
			return err
		}
	}
	then()
	return nil
}

// replacePackedRefs replaces the file at path, keeping its mode.
func replacePackedRefs(path string, data []byte) (err error) {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "packed-refs.new-*")
	if err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = os.Chmod(tmp.Name(), fi.Mode().Perm()); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = replaceFile(tmp.Name(), path); err != nil {
		return err
	}
	done = true
	return nil
}

// refLocksHidden is a repository filesystem whose listings of refs/ leave out lock files, as git
// does. go-git reads every file there as a ref: an empty <ref>.lock of a running git made it
// refuse the whole listing, and one with a value was listed as a ref, which a prune then deleted.
type refLocksHidden struct{ billy.Filesystem }

func (f refLocksHidden) Capabilities() billy.Capability { return billy.Capabilities(f.Filesystem) }

// Chmod keeps go-git's object files read-only: it looks for this method on the filesystem.
func (f refLocksHidden) Chmod(name string, mode os.FileMode) error {
	if c, ok := f.Filesystem.(billy.Chmod); ok {
		return c.Chmod(name, mode)
	}
	return billy.ErrNotSupported
}

func (f refLocksHidden) ReadDir(path string) ([]os.FileInfo, error) {
	entries, err := f.Filesystem.ReadDir(path)
	if p := filepath.ToSlash(filepath.Clean(path)); p == "refs" || strings.HasPrefix(p, "refs/") {
		entries = slices.DeleteFunc(entries, func(e os.FileInfo) bool { return strings.HasSuffix(e.Name(), lockSuffix) })
	}
	return entries, err
}
