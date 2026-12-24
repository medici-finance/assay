//go:build darwin || linux

package cellcache

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/medici-finance/assay/rebuild/internal/proctree"
)

const (
	noFollow = unix.O_NOFOLLOW
	noBlock  = unix.O_NONBLOCK
)

// validatePath refuses a cache path that anyone but this user or root could redirect.
func validatePath(path string) error {
	for cur := path; ; cur = filepath.Dir(cur) {
		info, err := os.Lstat(cur)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil {
			if !info.IsDir() {
				return fmt.Errorf("cache path contains a non-directory or symlink: %s", cur)
			}
			sys, ok := info.Sys().(*syscall.Stat_t)
			mine := ok && sys.Uid == uint32(os.Getuid())
			if !mine && !(ok && sys.Uid == 0) {
				return fmt.Errorf("foreign cache ancestor: %s", cur)
			}
			if info.Mode().Perm()&0o022 != 0 && info.Mode()&os.ModeSticky == 0 {
				return fmt.Errorf("writable cache ancestor: %s", cur)
			}
			if cur == path && (!mine || info.Mode().Perm()&0o077 != 0) {
				return errors.New("cache root must be owned by this user and mode 0700")
			}
		}
		if filepath.Dir(cur) == cur {
			return nil
		}
	}
}

func identity(info os.FileInfo) (device, inode uint64, err error) {
	s, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, errors.New("filesystem identity unavailable")
	}
	return uint64(s.Dev), s.Ino, nil
}

// checkEntry refuses anything in a cache that is not an unshared file or a directory of this user's, on the cache's device.
func checkEntry(info os.FileInfo, dev uint64) error {
	d, _, err := identity(info)
	if err != nil {
		return err
	}
	s := info.Sys().(*syscall.Stat_t)
	if d != dev || s.Uid != uint32(os.Getuid()) || !info.IsDir() && (!info.Mode().IsRegular() || s.Nlink != 1) {
		return fmt.Errorf("foreign, linked or unsupported cache entry %s", info.Name())
	}
	if info.Mode().Perm()&0o022 != 0 {
		return errors.New("cache entry writable by another principal")
	}
	return nil
}

func diskFree(path string) (uint64, error) {
	var s unix.Statfs_t
	if err := unix.Statfs(path, &s); err != nil {
		return 0, err
	}
	if s.Bsize <= 0 {
		return 0, errors.New("filesystem block size unavailable")
	}
	return uint64(s.Bavail) * uint64(s.Bsize), nil
}

func changeTime(r *os.Root, name string) (at time.Time, err error) {
	f, err := r.OpenFile(name, os.O_RDONLY|noFollow|noBlock, 0)
	if err != nil {
		return at, err
	}
	var s unix.Stat_t
	if err := errors.Join(unix.Fstat(int(f.Fd()), &s), f.Close()); err != nil {
		return at, err
	}
	return time.Unix(s.Ctim.Unix()), nil
}

func filesystemName(dev uint64) string { return fmt.Sprintf("device:%d", dev) }

func groupEmpty(id int) (bool, error) {
	empty, err := proctree.GroupEmpty(id)
	if errors.Is(err, syscall.EPERM) {
		return false, nil // another user's process has the number now
	}
	return empty, err
}
