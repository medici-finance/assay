//go:build !windows

package main

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// folderCanBeEmptied: the owner, and root, can always change the mode. Anyone else needs the
// access the folder gives them now.
func folderCanBeEmptied(p string, fi fs.FileInfo) error {
	euid := os.Geteuid()
	if st, ok := fi.Sys().(*syscall.Stat_t); euid == 0 || (ok && int64(st.Uid) == int64(euid)) {
		return nil
	}
	if unix.Access(p, unix.R_OK|unix.W_OK|unix.X_OK) != nil {
		return errors.New("it belongs to another user")
	}
	return nil
}
