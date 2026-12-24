//go:build unix

package cred

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func ensureCacheDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	if err = f.Chmod(0o700); err == nil {
		err = checkPrivateHandle(f, true)
	}
	return errors.Join(err, f.Close())
}

func checkPrivateHandle(f *os.File, dir bool) error {
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if meta, ok := st.Sys().(*syscall.Stat_t); !ok || int(meta.Uid) != os.Geteuid() {
		return fmt.Errorf("%s is not owned by the current user", f.Name())
	}
	perm := st.Mode().Perm()
	if dir && st.IsDir() && perm == 0o700 || !dir && st.Mode().IsRegular() && perm == 0o600 {
		return nil
	}
	return fmt.Errorf("%s must be a private directory (0700) or regular file (0600)", f.Name())
}

func createPrivate(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
}
