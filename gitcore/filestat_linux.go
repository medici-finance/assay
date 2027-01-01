package gitcore

import (
	"os"
	"syscall"
)

// sameOwnerAndChange compares what the index keeps of a file besides its size, mode and last write:
// the time of its last change of any kind, its inode and its owner.
func sameOwnerAndChange(e *indexEntry, fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && sameStat(e, int64(st.Ctim.Sec), int64(st.Ctim.Nsec), st.Ino, st.Uid, st.Gid)
}
