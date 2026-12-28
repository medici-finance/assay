//go:build unix

package main

import (
	"fmt"
	"os"
	"syscall"
)

// getuid is the invoking uid; tests replace it to stand for a file another user owns.
var getuid = os.Getuid

// checkPrivate refuses a file another user could have written. exact demands mode 0600 (the
// kubeconfig); otherwise the file need only not be group- or world-writable (deskkube.env).
// Either way the file must be owned by the invoking uid.
func checkPrivate(path string, fi os.FileInfo, exact bool) error {
	mode := fi.Mode().Perm()
	if exact && mode != 0o600 {
		return fmt.Errorf("%s has mode %04o, want 0600", path, mode)
	}
	if !exact && mode&0o022 != 0 {
		return fmt.Errorf("%s is group- or world-writable (mode %04o)", path, mode)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("cannot determine the owner of %s", path)
	}
	if uid := getuid(); int(st.Uid) != uid {
		return fmt.Errorf("%s is owned by uid %d, not the invoking uid %d", path, st.Uid, uid)
	}
	return nil
}
