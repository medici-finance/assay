//go:build !windows

package main

import (
	"fmt"
	"os"
	"syscall"
)

// checkPrivate refuses a cursor directory somebody else could read or own.
func checkPrivate(dir string, st os.FileInfo) error {
	if perm := st.Mode().Perm(); perm&0o077 != 0 {
		return fmt.Errorf("inbox cursor scope %s has permissions %04o; must not be accessible to group or others - run: chmod 700 %s", dir, perm, dir)
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok && int(sys.Uid) != os.Geteuid() {
		return fmt.Errorf("inbox cursor scope %s is owned by uid %d, not the current user", dir, sys.Uid)
	}
	return nil
}
