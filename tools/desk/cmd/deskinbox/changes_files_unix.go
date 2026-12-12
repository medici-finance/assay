//go:build unix

package main

import (
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// openStateFile opens a cursor-state file for reading, or for locking when create is set,
// without following a symbolic link at the final component and without blocking on a
// special file planted in its place. A link here would let whoever can write the scope
// directory redirect the lock or the cursor onto a file of their choosing.
func openStateFile(path string, create bool) (*os.File, error) {
	flags := unix.O_NOFOLLOW | unix.O_NONBLOCK | unix.O_CLOEXEC
	if create {
		flags |= unix.O_RDWR | unix.O_CREAT
	} else {
		flags |= unix.O_RDONLY
	}
	fd, err := unix.Open(path, flags, 0o600)
	if err != nil {
		return nil, &os.PathError{Op: "open inbox cursor state", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(fd), path)
	st, err := f.Stat()
	if err == nil && !st.Mode().IsRegular() {
		err = fmt.Errorf("inbox cursor state %s is not a regular file", path)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// checkStateDir refuses a scope directory that is a link, belongs to someone else, or is
// open to group or world. The scope directory holds delivery receipts; a wider mode lets
// another account replace the cursor between the lock and the rename.
func checkStateDir(dir string) error {
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("inbox cursor scope %s is not a directory", dir)
	}
	if perm := st.Mode().Perm(); perm&0o077 != 0 {
		return fmt.Errorf("inbox cursor scope %s has permissions %04o; must not be accessible to group or others - run: chmod 700 %s", dir, perm, dir)
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok && int(sys.Uid) != os.Geteuid() {
		return fmt.Errorf("inbox cursor scope %s is owned by uid %d, not the current user", dir, sys.Uid)
	}
	return nil
}
