package cellscratch

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// volumeOf asks for the mount, because a bind mount has the device of what it shows. The
// device counts for directories only: an overlay, as in a container, gives its files the
// devices of its layers.
func volumeOf(dir *os.File, name string) (v volume, err error) {
	conn, err := dir.SyscallConn()
	if err != nil {
		return v, err
	}
	var st unix.Statx_t
	var number uint64
	var askErr error
	err = conn.Control(func(fd uintptr) {
		askErr = unix.Statx(int(fd), name, unix.AT_SYMLINK_NOFOLLOW|unix.AT_NO_AUTOMOUNT, unix.STATX_TYPE|unix.STATX_MNT_ID, &st)
		if askErr == nil && st.Mask&unix.STATX_MNT_ID == 0 {
			number, askErr = mountNumber(int(fd), name)
		} else {
			number = st.Mnt_id
		}
	})
	if err = errors.Join(err, askErr); err != nil {
		return v, err
	}
	v.mount = number
	if st.Mode&unix.S_IFMT == unix.S_IFDIR {
		v.device = unix.Mkdev(st.Dev_major, st.Dev_minor)
	}
	return v, nil
}

// mountNumber is for a kernel before 5.8: /proc shows the mount of an open file.
func mountNumber(dir int, name string) (number uint64, err error) {
	fd, err := unix.Openat(dir, name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, unix.Close(fd)) }()
	b, err := os.ReadFile(fmt.Sprintf("/proc/self/fdinfo/%d", fd))
	if err != nil {
		return 0, err
	}
	for line := range strings.Lines(string(b)) {
		if value, ok := strings.CutPrefix(line, "mnt_id:"); ok {
			return strconv.ParseUint(strings.TrimSpace(value), 10, 64)
		}
	}
	return 0, errors.New("the system does not tell its mount")
}

// fileMark is a file's number on its file system and when anything about it last changed.
func fileMark(info os.FileInfo) (number uint64, changed time.Time, ok bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, time.Time{}, false
	}
	return st.Ino, time.Unix(st.Ctim.Unix()), true
}
