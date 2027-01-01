package cellscratch

import (
	"errors"
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// volumeOf: every mounted file system has a device of its own on macOS, which has no bind
// mounts.
func volumeOf(dir *os.File, name string) (v volume, err error) {
	conn, err := dir.SyscallConn()
	if err != nil {
		return v, err
	}
	var st unix.Stat_t
	var askErr error
	err = conn.Control(func(fd uintptr) { askErr = unix.Fstatat(int(fd), name, &st, unix.AT_SYMLINK_NOFOLLOW) })
	if err = errors.Join(err, askErr); err != nil {
		return v, err
	}
	return volume{mount: uint64(uint32(st.Dev))}, nil
}

// fileMark is a file's number on its file system and when anything about it last changed.
func fileMark(info os.FileInfo) (number uint64, changed time.Time, ok bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, time.Time{}, false
	}
	return st.Ino, time.Unix(st.Ctimespec.Unix()), true
}
