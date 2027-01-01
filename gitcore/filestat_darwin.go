package gitcore

import (
	"os"
	"syscall"
)

// sameOwnerAndChange: see filestat_linux.go.
func sameOwnerAndChange(e *indexEntry, fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && sameStat(e, int64(st.Ctimespec.Sec), int64(st.Ctimespec.Nsec), st.Ino, st.Uid, st.Gid)
}
