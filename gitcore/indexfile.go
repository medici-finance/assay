package gitcore

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // git's own checksum, not a security control
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
)

// go-git's decoder drops the assume-unchanged mark, which the tracked-files walk has to know. So the
// index is read here. This takes only what it knows for certain: for anything else the caller asks
// go-git, whose answer or error stands.
//
// WHAT IS TRUSTED. Any program can write this file, and some keep parts of it that they do not
// understand, as they were before their change. So nothing in it is believed about anything else in
// it:
//
//   - The checksum only says that the file is whole. One of zeros says nothing, as git has it.
//   - An entry's mode, id, stage and marks are believed: they are what is staged.
//   - An entry's size and times are believed as git and go-git believe them: a file that still has
//     all of them was not written since, unless it is as new as the index (trackedWalk.look). They
//     come from whoever wrote the entry. One that took them from a file it did not read would
//     deceive git, go-git and this alike, and only reading every file would show it.
//   - The cached tree ids (TREE) are NOT used. GitPython writes the old ones back after a change, so
//     git status takes what was staged that way for committed. indexTrees works the ids out.
//   - The untracked cache (UNTR), the fsmonitor state (FSMN) and the conflicts that were resolved
//     (REUC) are not used either, nor are the tables that say where the entries are (EOIE, IEOT).
//     Each of them only saves a reader some work, or is about the past.
//   - A split index (link) and a sparse one (sdir) keep entries elsewhere: they are left to go-git.

// errIndexUnknown is an index, or a checkout, that the walk leaves to go-git.
var errIndexUnknown = errors.New("gitcore: not for the tracked-files walk")

// errIndexDamaged is a file that is no whole index.
var errIndexDamaged = errors.New("the index is damaged")

// indexFile is a git index with its entries in order.
type indexFile struct {
	entries []indexEntry
	stat    os.FileInfo
	// unsealed: written without its checksum (index.skipHash). Git reads such a file, go-git does not.
	unsealed bool
}

type indexEntry struct {
	name             string
	hash             plumbing.Hash
	mode             filemode.FileMode
	ctime, mtime     [2]uint32 // seconds, nanoseconds
	inode, uid, gid  uint32
	size             uint32
	assumed, skipped bool  // assume-unchanged, skip-worktree
	toAdd            bool  // only to be added (git add -N)
	stage            uint8 // not 0: a side of a conflict
}

// after reports whether e may follow before: by name, and a path in conflict once for each side.
func (e *indexEntry) after(before *indexEntry) bool {
	return e.name > before.name || e.name == before.name && before.stage != 0 && e.stage > before.stage
}

// settled reports whether the entry is what a commit would take.
func (e *indexEntry) settled() bool { return e.stage == 0 && !e.toAdd }

const (
	indexHeader  = 12
	entryHeader  = 62 // up to the name, with a SHA-1 id
	entryAssumed = 1 << 15
	entryLonger  = 1 << 14
	entryStage   = 12 // and up, 2 bits
	entryNameLen = 1<<12 - 1
	entrySkipped = 1 << 14 // in the second flags word
	entryToAdd   = 1 << 13 // also there
)

// readIndexFile reads the index at file. The time it gives is that of the bytes it read.
func readIndexFile(file string) (*indexFile, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	stat, err := f.Stat()
	var raw []byte
	if err == nil && stat.Mode().IsRegular() {
		raw, err = io.ReadAll(f)
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	idx := &indexFile{stat: stat}
	if err := idx.decode(raw); err != nil {
		return nil, err
	}
	return idx, nil
}

func (x *indexFile) decode(raw []byte) error {
	if len(raw) < indexHeader+sha1.Size || string(raw[:4]) != "DIRC" {
		return errIndexDamaged
	}
	body, sum := raw[:len(raw)-sha1.Size], raw[len(raw)-sha1.Size:]
	x.unsealed = bytes.Equal(sum, make([]byte, sha1.Size))
	if got := sha1.Sum(body); !x.unsealed && !bytes.Equal(got[:], sum) { //nolint:gosec // as above
		return errIndexDamaged
	}
	version, count := binary.BigEndian.Uint32(raw[4:]), int(binary.BigEndian.Uint32(raw[8:]))
	if version < 2 || version > 4 || count > len(body)/entryHeader {
		return errIndexUnknown
	}
	x.entries = make([]indexEntry, count)
	rest, before := body[indexHeader:], indexEntry{}
	for i := range x.entries {
		e := &x.entries[i]
		n := e.decode(rest, version, before.name)
		if n == 0 || !e.after(&before) {
			return errIndexUnknown
		}
		rest, before = rest[n:], *e
	}
	if !skippable(rest) {
		return errIndexUnknown
	}
	return nil
}

// decode reads one entry and returns how many bytes it took, or 0 for one it does not know, such as a
// name that no checkout can have.
func (e *indexEntry) decode(raw []byte, version uint32, before string) int {
	if len(raw) < entryHeader {
		return 0
	}
	word := func(i int) uint32 { return binary.BigEndian.Uint32(raw[4*i:]) }
	e.ctime, e.mtime = [2]uint32{word(0), word(1)}, [2]uint32{word(2), word(3)}
	e.inode, e.mode, e.uid, e.gid, e.size = word(5), filemode.FileMode(word(6)), word(7), word(8), word(9)
	copy(e.hash[:], raw[40:])
	flags, n := binary.BigEndian.Uint16(raw[60:]), entryHeader
	e.assumed = flags&entryAssumed != 0
	e.stage = uint8(flags>>entryStage) & 3
	switch e.mode {
	case filemode.Regular, filemode.Executable, filemode.Symlink, filemode.Submodule:
	default:
		return 0
	}
	if flags&entryLonger != 0 {
		if version < 3 || len(raw) < n+2 {
			return 0
		}
		more := binary.BigEndian.Uint16(raw[n:])
		if more&^(entrySkipped|entryToAdd) != 0 {
			return 0
		}
		e.skipped, e.toAdd = more&entrySkipped != 0, more&entryToAdd != 0
		n += 2
	}
	kept := ""
	if version == 4 { // the name is what is left of the one before, and the rest of its own
		drop, size := offsetVarint(raw[n:])
		if size == 0 || drop > len(before) {
			return 0
		}
		n, kept = n+size, before[:len(before)-drop]
	}
	end := bytes.IndexByte(raw[n:], 0)
	if end < 0 || version < 4 && end != int(flags&entryNameLen) && (flags&entryNameLen != entryNameLen || end < entryNameLen) {
		return 0
	}
	e.name = kept + string(raw[n:n+end])
	if e.name == "" || path.Clean("/"+e.name) != "/"+e.name {
		return 0
	}
	if version == 4 {
		return n + end + 1
	}
	n = (n + end + 8) &^ 7
	if n > len(raw) {
		return 0
	}
	return n
}

// offsetVarint reads the number git writes before a name in version 4, and its length.
func offsetVarint(raw []byte) (value, size int) {
	for size < len(raw) && size < 4 {
		c := raw[size]
		if size++; size > 1 {
			value++
		}
		value = value<<7 | int(c&0x7f)
		if c&0x80 == 0 {
			return value, size
		}
	}
	return 0, 0
}

// skippable reports whether raw is a list of extensions that a reader may pass over. One that it may
// not (a split or a sparse index) makes the entries only a part of the answer.
func skippable(raw []byte) bool {
	for len(raw) > 0 {
		if len(raw) < 8 || raw[0] < 'A' || raw[0] > 'Z' {
			return false
		}
		size := int(binary.BigEndian.Uint32(raw[4:]))
		if size > len(raw)-8 {
			return false
		}
		raw = raw[8+size:]
	}
	return true
}
