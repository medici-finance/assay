//go:build unix

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

const openFlags = unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_NONBLOCK | unix.O_CLOEXEC

// openOwnDir opens a directory that only the signer can write, so that the payload is opened below what was checked.
func openOwnDir(dir string) (*os.File, error) {
	fd, err := unix.Open(dir, openFlags|unix.O_DIRECTORY, 0)
	if errors.Is(err, unix.ELOOP) || errors.Is(err, unix.ENOTDIR) {
		return nil, fmt.Errorf("its directory %s is not a directory (a link or other entry)", dir)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot inspect its directory %s: %v", dir, err)
	}
	d := os.NewFile(uintptr(fd), dir)
	if err := checkOwnDir(d, dir); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func checkOwnDir(d *os.File, dir string) error {
	fi, err := d.Stat()
	if err != nil {
		return fmt.Errorf("cannot inspect its directory %s: %v", dir, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("its directory %s is not a directory (a link or other entry)", dir)
	}
	if perm := fi.Mode().Perm(); perm&0o022 != 0 {
		return fmt.Errorf("its directory %s is writable by group or other (mode %#o)", dir, perm)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("cannot read the owner of its directory %s", dir)
	}
	if int64(st.Uid) != int64(os.Geteuid()) {
		return fmt.Errorf("its directory %s is owned by uid %d, not the signer's uid %d", dir, st.Uid, os.Geteuid())
	}
	return nil
}

func openIn(dir *os.File, path string) (*os.File, error) {
	fd, err := unix.Openat(int(dir.Fd()), filepath.Base(path), openFlags, 0)
	if err != nil {
		wrapped := &os.PathError{Op: "open", Path: path, Err: err}
		if errors.Is(err, unix.ELOOP) {
			return nil, fmt.Errorf("%w: %v", errIsLink, wrapped)
		}
		return nil, wrapped
	}
	return os.NewFile(uintptr(fd), path), nil
}
