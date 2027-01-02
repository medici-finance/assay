//go:build darwin || linux

package cellcache

import (
	"errors"
	"fmt"
	"github.com/medici-finance/assay/loopadmin/procstate"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const noFollow = unix.O_NOFOLLOW

// noBlock keeps a FIFO or device at a metadata path from stalling its reader;
// on regular files it is ignored.
const noBlock = unix.O_NONBLOCK

// Ancestors may be shared only when sticky (e.g. /tmp). No symlink component
// is accepted; Resolve canonicalizes only the trusted cell location beforehand.
func validatePath(path string) error {
	for cur := path; ; cur = filepath.Dir(cur) {
		st, err := os.Lstat(cur)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil {
			if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("cache path contains a non-directory or symlink: %s", cur)
			}
			sys, ok := st.Sys().(*syscall.Stat_t)
			if !ok || (sys.Uid != uint32(os.Getuid()) && sys.Uid != 0) {
				return fmt.Errorf("foreign cache ancestor: %s", cur)
			}
			if st.Mode().Perm()&0022 != 0 && st.Mode()&os.ModeSticky == 0 {
				return fmt.Errorf("writable cache ancestor: %s", cur)
			}
			if cur == path && (sys.Uid != uint32(os.Getuid()) || st.Mode().Perm()&0077 != 0) {
				return fmt.Errorf("cache root must be owned by this user and mode 0700")
			}
		}
		if filepath.Dir(cur) == cur {
			return nil
		}
	}
}

func identity(st os.FileInfo) (device uint64, inode uint64, err error) {
	s, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, fmt.Errorf("filesystem identity unavailable")
	}
	return uint64(s.Dev), s.Ino, nil
}

// selfUID is asked once: checkEntry needs it for every entry of a cache.
var selfUID = uint32(os.Getuid())

func checkEntry(st os.FileInfo, dev uint64) error {
	d, _, err := identity(st)
	if err != nil {
		return err
	}
	s := st.Sys().(*syscall.Stat_t)
	if d != dev || s.Uid != selfUID || st.Mode()&os.ModeSymlink != 0 || (!st.IsDir() && !st.Mode().IsRegular()) || (!st.IsDir() && s.Nlink != 1) {
		return fmt.Errorf("foreign, linked or unsupported cache entry %q", st.Name())
	}
	if st.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("cache entry writable by another principal")
	}
	return nil
}
func diskFree(path string) (uint64, error) {
	var s unix.Statfs_t
	if err := unix.Statfs(path, &s); err != nil {
		return 0, err
	}
	if s.Bsize <= 0 {
		return 0, fmt.Errorf("filesystem block size unavailable")
	}
	return uint64(s.Bavail) * uint64(s.Bsize), nil
}

// changeTime is the inode change time of the directory name under r. It is
// never earlier than the directory's creation and, unlike the modification
// time, no caller can set it.
func changeTime(r *os.Root, name string) (time.Time, error) {
	f, err := r.OpenFile(name, os.O_RDONLY|noFollow|noBlock, 0)
	if err != nil {
		return time.Time{}, err
	}
	var s unix.Stat_t
	if err := errors.Join(unix.Fstat(int(f.Fd()), &s), f.Close()); err != nil {
		return time.Time{}, err
	}
	return time.Unix(s.Ctim.Unix()), nil
}
func filesystemName(dev uint64) string { return fmt.Sprintf("device:%d", dev) }

// groupEmpty reports whether no process in group id is still running; a group
// that holds only zombies is empty. A group with a running or unreadable member
// that this account may not signal (EPERM) reads as not empty, not as a failure.
// A reused group id reads as not empty, which keeps a record live, never sweeps
// one.
func groupEmpty(id int) (bool, error) {
	empty, err := procstate.GroupEmpty(id)
	if errors.Is(err, syscall.EPERM) {
		return false, nil
	}
	return empty, err
}
