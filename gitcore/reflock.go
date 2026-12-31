package gitcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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
// time, and never removed. Every return and a panic remove the locks taken here.
//
// A process that is stopped by a signal leaves them. git removes its own in a signal handler, but
// a Go library cannot do that safely. Listening for a signal keeps it from ending the process, so
// the library would have to send it again, and it cannot find out whether the command listens too
// (some do, and finish their work on the first signal): that command would get the signal twice,
// and one that does not would live on if the library sent nothing. So the locks are held as short
// as the protocol allows instead. No lock is held while waiting for packed-refs.lock, and the new
// packed-refs is written and synced to disk before any lock is taken; under the locks it is only
// checked against the current file and renamed. If a lock is left all the same, git and this
// package refuse to touch what it covers until somebody deletes the file, and the error says which
// file and when that is safe. An unfinished copy (packed-refs.new-*) is read by nobody and blocks
// nothing.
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

// refLocksReleased is called when the ref locks of a removal are released and the directories they
// were in are not removed yet, for the same purpose.
var refLocksReleased = func() {}

var errRefChanged = errors.New("it changed since it was read, so it was left alone")

var errOtherSpelling = errors.New("there is no ref of this name, only one whose name differs only in case; that one was left alone")

const lockSuffix = ".lock"

// lockFile is a <path>.lock created by this process.
type lockFile struct {
	path string
	info os.FileInfo
}

// errLockHeld is wrapped by the error for a lock that another process holds.
var errLockHeld = errors.New("another git process holds the lock")

// tryLock creates path+".lock" exclusively, or fails with errLockHeld.
func tryLock(path string) (*lockFile, error) {
	name := path + lockSuffix
	f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
	if errors.Is(err, syscall.ENAMETOOLONG) {
		// The ref can be stored, but <ref>.lock cannot. No git can lock such a ref, so none can
		// write or pack-and-delete it either: the lock is for other processes of this package,
		// under a name that git does not take for a ref. One that starts with a dot would make
		// git fsck fail. Spellings that open the same file share the lock.
		base := filepath.Base(path)
		if foldsCase {
			base = strings.ToLower(base)
		}
		sum := sha256.Sum256([]byte(base))
		name = filepath.Join(filepath.Dir(path), hex.EncodeToString(sum[:])+lockSuffix)
		f, err = os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
	}
	if err == nil {
		info, serr := f.Stat()
		if err := errors.Join(serr, f.Close()); err != nil {
			_ = os.Remove(name)
			return nil, err
		}
		return &lockFile{path: name, info: info}, nil
	}
	// Windows reports a lock file that is just being deleted as access denied.
	if errors.Is(err, fs.ErrExist) || runtime.GOOS == "windows" && errors.Is(err, fs.ErrPermission) {
		return nil, heldError(name)
	}
	return nil, err
}

func heldError(name string) error {
	return fmt.Errorf("%w %s; if that file is still there when no git and no desk command runs in this repository, a stopped one left it, and it is safe to delete it", errLockHeld, name)
}

// lockWait is how much longer the holder of locks may wait for one. Only time spent waiting is
// taken off, so one value can be the limit for many locks together.
type lockWait time.Duration

// acquireLock is tryLock that waits for a held lock as long as left allows. It always tries once.
func acquireLock(path string, left *lockWait) (*lockFile, error) {
	for n := 1; ; n++ {
		lock, err := tryLock(path)
		if !errors.Is(err, errLockHeld) || !left.backOff(n) {
			return lock, err
		}
	}
}

// backOff sleeps before the next try after the nth, with git's quadratic backoff. It returns
// false, without sleeping, when nothing is left.
func (left *lockWait) backOff(n int) bool {
	if *left <= 0 {
		return false
	}
	start := time.Now()
	wait := time.Duration(min(n*n, 1000)) * time.Millisecond
	time.Sleep(min(time.Duration(*left), wait*3/4+rand.N(wait/2)))
	*left -= lockWait(time.Since(start))
	return true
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
	value  looseRef // of the file at path
	loose  bool     // that file is this ref's
	packed bool     // packed-refs has an entry of this ref
	names  spelling
}

// removeRefs removes refs as git does (see the top of this file), all packed ones in a single
// rewrite of packed-refs. The outcomes are in the order of refs. A ref that cannot be locked or
// changed is left alone and reported, and the others are still removed; when packed-refs cannot
// be locked, read or replaced, no ref is removed. A ref that does not exist counts as removed.
//
// drop, when not empty, is a namespace ("refs/x/") whose packed entries go in the same rewrite.
func (r *Repo) removeRefs(refs []refRemoval, drop string) []refOutcome {
	out := make([]refOutcome, len(refs))
	if len(refs) == 0 {
		return out
	}
	common, err := r.commonGitDir()
	if err != nil {
		for i := range out {
			out[i].err = err
		}
		return out
	}
	path := packedRefsPath(common)
	draft := draftWithout(path, refs, drop)
	defer draft.discard()

	pending := make([]*heldRef, len(refs))
	for i, ref := range refs {
		pending[i] = &heldRef{index: i, refRemoval: ref}
	}
	// One limit for all refs together, so that many left-over locks do not add up.
	refsLeft, packedLeft := lockWait(refLockWait), lockWait(packedRefsLockWait)
	for n := 1; ; n++ {
		var err error
		if _, serr := os.Lstat(path + lockSuffix); serr == nil {
			err = heldError(path + lockSuffix) // so the refs need not be locked for this try
		} else {
			if pending = r.lockForRemoval(pending, out, &refsLeft); len(pending) == 0 {
				return out
			}
			err = removeLocked(path, draft, pending, out, drop)
		}
		if !errors.Is(err, errLockHeld) || !packedLeft.backOff(n) {
			for _, h := range pending {
				if err != nil {
					out[h.index] = refOutcome{err: err}
				}
			}
			return out
		}
	}
}

// removeLocked is one try to remove refs whose locks are held. It releases those locks, whatever
// happens. With errLockHeld, packed-refs.lock was not free and nothing was changed.
func removeLocked(path string, draft *packedDraft, held []*heldRef, out []refOutcome, drop string) error {
	defer releaseRefs(held)
	packed, err := tryLock(path)
	if err != nil {
		return err
	}
	defer packed.release()
	err = rewritePackedRefs(path, draft, func(records []packedRef) map[int]bool {
		return selectPacked(records, held, out, drop)
	})
	if err != nil {
		return err
	}
	for _, h := range held {
		// A prune wants the ref to be gone, and it is. Without an old value the caller named a ref
		// that opens a file, so silence would claim that this file was removed.
		if h.value.exists && !h.loose && !h.packed && h.old == nil {
			out[h.index].err = errOtherSpelling
		}
		if h.loose && out[h.index].err == nil {
			if err := os.Remove(h.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				out[h.index].err = err
			}
		}
	}
	packed.release()
	for _, h := range held {
		if o := &out[h.index]; o.err == nil {
			// The ref lock is still held, so no new ref of this name can have a reflog yet.
			o.removed, o.err = true, h.removeReflog()
		}
	}
	return nil
}

// releaseRefs releases the ref locks that were taken, and then removes the directories that are
// empty without them. In this order, as git does it: the lock file is in the directory.
func releaseRefs(held []*heldRef) {
	if len(held) == 0 {
		return
	}
	for _, h := range held {
		h.lock.release()
	}
	refLocksReleased()
	for _, h := range held {
		if h.lock != nil {
			removeEmptyParents(filepath.Join(h.gitDir, "refs"), h.name.String())
		}
	}
}

// lockForRemoval locks the refs and checks their loose values. It returns those that it holds;
// the outcomes of the others say why not.
func (r *Repo) lockForRemoval(refs []*heldRef, out []refOutcome, left *lockWait) []*heldRef {
	var held, failed []*heldRef
	done := false
	defer func() {
		releaseRefs(failed)
		if !done {
			releaseRefs(held)
		}
	}()
	for _, h := range refs {
		if err := r.lockOneForRemoval(h, left); err != nil {
			out[h.index].err = err
			failed = append(failed, h)
		} else {
			held = append(held, h)
		}
	}
	// Only now, with all the locks held, no other process can change how these refs are spelled.
	var names spelling
	if foldsCase {
		names = spelling{}
	}
	held = slices.DeleteFunc(held, func(h *heldRef) bool {
		h.names = names
		h.loose = h.value.exists && names.stored(h.gitDir, h.name.String())
		if h.loose && h.old != nil && (h.value.symbolic || h.value.hash != *h.old) {
			out[h.index].err = errRefChanged
			failed = append(failed, h)
			return true
		}
		return false
	})
	done = true
	return held
}

// lockOneForRemoval takes h's ref lock and reads the loose value.
func (r *Repo) lockOneForRemoval(h *heldRef, left *lockWait) (err error) {
	h.lock = nil
	if h.gitDir, h.path, err = r.refPath(h.name.String()); err != nil {
		return err
	}
	if h.lock, err = lockRef(h.path, left); err != nil {
		return err
	}
	h.value, err = readLooseRef(h.path)
	return err
}

// selectPacked picks the packed-refs records to leave out: those of the held refs and those under
// drop. A held ref that is only packed, with another value than expected, is reported and kept.
func selectPacked(records []packedRef, held []*heldRef, out []refOutcome, drop string) map[int]bool {
	byName := make(map[string]*heldRef, len(held))
	for _, h := range held {
		byName[h.name.String()] = h
	}
	for _, rec := range records {
		h := byName[rec.name]
		if h == nil {
			continue
		}
		h.packed = true
		if !h.loose && h.old != nil && rec.hash != *h.old {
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
// ref is replaced, not followed, and only when old is nil. No reflog is written. The wait for a
// held lock is taken off left.
func (r *Repo) writeRef(name plumbing.ReferenceName, value plumbing.Hash, old *plumbing.Hash, left *lockWait) error {
	gitDir, path, err := r.refPath(name.String())
	if err != nil {
		return err
	}
	return writeRefFile(gitDir, path, name.String(), value, old, left)
}

// writeRefFile is writeRef for the ref whose loose file is path. It also writes HEAD.
func writeRefFile(gitDir, path, name string, value plumbing.Hash, old *plumbing.Hash, left *lockWait) (err error) {
	lock, err := lockRef(path, left)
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

// windowsNames says that file names follow the rules of Windows. A variable for tests.
var windowsNames = runtime.GOOS == "windows"

// safeRefName refuses names that would lead outside refs/ or to another file than their own. git
// accepts none of them (git check-ref-format), except on Windows: there a device name such as
// "nul" and a component that ends in a dot, which Windows drops, are refused as well. A name that
// git accepts must not be refused elsewhere, because every fetch of it would then fail.
// looseRefPath refuses "." and "..".
func safeRefName(name string) bool {
	if !filepath.IsLocal(filepath.FromSlash(name)) || strings.ContainsFunc(name, func(c rune) bool {
		return c < 0x20 || c == 0x7f || strings.ContainsRune(`\:*?[~^ `, c)
	}) || strings.HasSuffix(name, ".") {
		return false
	}
	return !slices.ContainsFunc(strings.Split(name, "/"), func(part string) bool {
		return strings.HasPrefix(part, ".") || strings.HasSuffix(part, lockSuffix) || windowsNames && strings.HasSuffix(part, ".")
	})
}

// lockRef takes <path>.lock, creating the directories of the ref. Another process may remove an
// empty one of them at the same time, so that is tried again.
func lockRef(path string, left *lockWait) (*lockFile, error) {
	for try := 1; ; try++ {
		err := os.MkdirAll(filepath.Dir(path), 0o777)
		if err == nil {
			var lock *lockFile
			if lock, err = acquireLock(path, left); err == nil {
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

// removeReflog removes the reflog of the ref and the directories that leaves empty.
func (h *heldRef) removeReflog() error {
	root, name := filepath.Join(h.gitDir, "logs"), h.name.String()
	logs := filepath.Join(root, "refs")
	path := looseRefPath(logs, name)
	// Only a file is a reflog; a directory (or a path through a file) is none of this ref's.
	if fi, err := os.Lstat(path); err == nil && !fi.IsDir() && h.names.stored(root, name) {
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("removed, but its reflog could not be: %w", err)
		}
	}
	removeEmptyParents(logs, name)
	return nil
}

// foldsCase says that file names that differ only in case usually name the same file here. A
// variable, as is listDir, so that a test can turn it on.
var (
	foldsCase = runtime.GOOS == "darwin" || runtime.GOOS == "windows"
	listDir   = os.ReadDir
)

// spelling knows under which names the files of refs are stored. On a file system that ignores
// case, the path of a packed refs/heads/Fix also opens the loose file and the reflog of
// refs/heads/fix, and those must not be deleted. It is nil where that cannot happen.
//
// It is filled while all the ref locks of a removal are held, so that it cannot be out of date,
// and lists a directory once: with thousands of refs in one directory, a listing for each of them
// takes minutes.
type spelling map[string]map[string]bool

// stored reports whether the existing file of ref name below dir is stored under that very
// spelling.
func (s spelling) stored(dir, name string) bool {
	if s == nil {
		return true
	}
	for part := range strings.SplitSeq(name, "/") {
		names, listed := s[dir]
		if !listed {
			names = map[string]bool{}
			entries, _ := listDir(dir) // one that cannot be listed holds no name that may be deleted
			for _, e := range entries {
				names[e.Name()] = true
			}
			s[dir] = names
		}
		if !names[part] {
			return false
		}
		dir = filepath.Join(dir, part)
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

// rewritePackedRefs leaves out of packed-refs the records that choose returns the indexes of. The
// caller holds packed-refs.lock. All other bytes stay as they are; with nothing to leave out the
// file is not written. After an error packed-refs is unchanged. The draft is used when it is what
// packed-refs has to become.
func rewritePackedRefs(path string, draft *packedDraft, choose func([]packedRef) map[int]bool) error {
	data, records, err := readPackedRefs(path)
	if err != nil {
		return err
	}
	gone := choose(records)
	packedRefsRead()
	if len(gone) == 0 {
		return nil
	}
	kept := withoutRecords(data, records, gone)
	if draft == nil || !bytes.Equal(draft.data, kept) {
		fresh, err := writeDraft(path, kept)
		if err != nil {
			return err
		}
		defer fresh.discard()
		draft = fresh
	}
	if err := replaceFile(draft.path, path); err != nil {
		return err
	}
	draft.path = "" // renamed
	return nil
}

func withoutRecords(data []byte, records []packedRef, gone map[int]bool) []byte {
	kept := make([]byte, 0, len(data))
	from := 0
	for i, rec := range records {
		if gone[i] {
			kept = append(kept, data[from:rec.start]...)
			from = rec.end
		}
	}
	return append(kept, data[from:]...)
}

// packedDraft is a complete new packed-refs beside the current one, synced to disk.
type packedDraft struct {
	path string
	data []byte
}

// draftWithout writes a draft without refs and without the refs under drop, from the packed-refs
// of this moment and without a lock. It is only a preparation: when it is nil, or not what
// packed-refs has to become by the time the lock is held, the file is written then.
func draftWithout(path string, refs []refRemoval, drop string) *packedDraft {
	data, records, err := readPackedRefs(path)
	if err != nil {
		return nil
	}
	held := make([]*heldRef, len(refs))
	for i, ref := range refs {
		held[i] = &heldRef{index: i, refRemoval: ref}
	}
	gone := selectPacked(records, held, make([]refOutcome, len(refs)), drop)
	if len(gone) == 0 {
		return nil
	}
	draft, err := writeDraft(path, withoutRecords(data, records, gone))
	if err != nil {
		return nil
	}
	return draft
}

// writeDraft writes data beside the file at path, with the mode of that file.
func writeDraft(path string, data []byte) (*packedDraft, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "packed-refs.new-*")
	if err != nil {
		return nil, err
	}
	draft := &packedDraft{path: tmp.Name(), data: data}
	_, err = tmp.Write(data)
	if err == nil {
		err = os.Chmod(draft.path, fi.Mode().Perm())
	}
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		draft.discard()
		return nil, err
	}
	return draft, nil
}

// discard removes a draft that was not used.
func (d *packedDraft) discard() {
	if d != nil && d.path != "" {
		_ = os.Remove(d.path)
		d.path = ""
	}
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
