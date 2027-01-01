package gitcore

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // git's own checksum, not a security control
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
)

// go-git's decoder leaves out two things the tracked-files walk needs: the assume-unchanged mark of
// an entry, and which folders of the cached trees are out of date (it drops those lines, and with
// them the folder that each later line belongs to). So the walk reads the file itself. It takes
// only what it knows for certain: for anything else the caller asks go-git, whose answer or error
// stands.

// errIndexUnknown is an index, or a checkout, that the walk leaves to go-git.
var errIndexUnknown = errors.New("gitcore: not for the tracked-files walk")

// indexFile is a git index with every entry at stage 0 and in order.
type indexFile struct {
	entries []indexEntry
	folders map[string]cachedFolder // the folders whose tree id is up to date; "" is the root
	stat    os.FileInfo
}

type indexEntry struct {
	name             string
	hash             plumbing.Hash
	mode             filemode.FileMode
	ctime, mtime     [2]uint32 // seconds, nanoseconds
	inode, uid, gid  uint32
	size             uint32
	assumed, skipped bool // assume-unchanged, skip-worktree
}

// cachedFolder is the id of a folder's tree, and how many entries it was made from.
type cachedFolder struct {
	tree    plumbing.Hash
	entries int
}

const (
	indexHeader  = 12
	entryHeader  = 62 // up to the name, with a SHA-1 id
	entryAssumed = 1 << 15
	entryLonger  = 1 << 14
	entryStage   = 3 << 12
	entryNameLen = 1<<12 - 1
	entrySkipped = 1 << 14 // in the second flags word
)

// readIndexFile reads the index at file. The time it gives is that of the bytes it read.
func readIndexFile(file string) (*indexFile, error) {
	if fi, err := os.Lstat(file); err != nil || !fi.Mode().IsRegular() {
		return nil, errIndexUnknown
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	stat, err := f.Stat()
	var raw []byte
	if err == nil {
		raw, err = io.ReadAll(f)
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	idx := &indexFile{stat: stat}
	if !idx.decode(raw) {
		return nil, errIndexUnknown
	}
	return idx, nil
}

func (x *indexFile) decode(raw []byte) bool {
	if len(raw) < indexHeader+sha1.Size || string(raw[:4]) != "DIRC" {
		return false
	}
	body, sum := raw[:len(raw)-sha1.Size], raw[len(raw)-sha1.Size:]
	if got := sha1.Sum(body); !bytes.Equal(got[:], sum) { //nolint:gosec // as above
		return false
	}
	version, count := binary.BigEndian.Uint32(raw[4:]), int(binary.BigEndian.Uint32(raw[8:]))
	if version < 2 || version > 4 || count > len(body)/entryHeader {
		return false
	}
	x.entries = make([]indexEntry, count)
	rest, before := body[indexHeader:], ""
	for i := range x.entries {
		e := &x.entries[i]
		n := e.decode(rest, version, before)
		if n == 0 || e.name <= before { // also an empty name
			return false
		}
		rest, before = rest[n:], e.name
	}
	return x.extensions(rest)
}

// decode reads one entry and returns how many bytes it took, or 0 for one the walk does not know: a
// stage of a conflict, a path that is only to be added (git add -N), a submodule, or a name that no
// checkout can have.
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
	if flags&entryStage != 0 || e.mode != filemode.Regular && e.mode != filemode.Executable && e.mode != filemode.Symlink {
		return 0
	}
	if flags&entryLonger != 0 {
		if version < 3 || len(raw) < n+2 {
			return 0
		}
		more := binary.BigEndian.Uint16(raw[n:])
		if more&^entrySkipped != 0 {
			return 0
		}
		e.skipped = true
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
	if path.Clean("/"+e.name) != "/"+e.name {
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

// extensions looks for the cached trees. An extension that git may not skip (a split or a sparse
// index) makes the entries above only a part of the answer.
func (x *indexFile) extensions(raw []byte) bool {
	for len(raw) > 0 {
		if len(raw) < 8 || raw[0] < 'A' || raw[0] > 'Z' {
			return false
		}
		size := int(binary.BigEndian.Uint32(raw[4:]))
		if size > len(raw)-8 {
			return false
		}
		if string(raw[:4]) == "TREE" {
			x.folders = map[string]cachedFolder{}
			if left, ok := x.cached("", true, raw[8:8+size]); !ok || len(left) > 0 {
				return false
			}
		}
		raw = raw[8+size:]
	}
	return true
}

// cached reads one folder of the cached trees and those below it. above is empty or ends in a slash.
func (x *indexFile) cached(above string, root bool, raw []byte) (left []byte, ok bool) {
	name, raw, ok := bytes.Cut(raw, []byte{0})
	if !ok || (len(name) == 0) != root {
		return nil, false
	}
	line, raw, ok := bytes.Cut(raw, []byte{'\n'})
	if !ok {
		return nil, false
	}
	count, below, _ := strings.Cut(string(line), " ")
	entries, err := strconv.Atoi(count)
	folders, err2 := strconv.Atoi(below)
	if err != nil || err2 != nil {
		return nil, false
	}
	folder := above + string(name)
	if entries >= 0 {
		f := cachedFolder{entries: entries}
		if copy(f.tree[:], raw) != len(f.tree) {
			return nil, false
		}
		raw, x.folders[folder] = raw[len(f.tree):], f
	}
	if folder != "" {
		folder += "/"
	}
	for range folders {
		if raw, ok = x.cached(folder, false, raw); !ok {
			return nil, false
		}
	}
	return raw, true
}
