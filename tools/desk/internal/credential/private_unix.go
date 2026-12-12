//go:build unix

package credential

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func ensureCacheDirectory(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	if err = f.Chmod(0o700); err == nil {
		err = verifyPrivateHandle(f, true)
	}
	return errors.Join(err, f.Close())
}

func createPrivate(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
}

func verifyPrivateHandle(f *os.File, directory bool) error {
	st, err := f.Stat()
	if err != nil {
		return err
	}
	meta, ok := st.Sys().(*syscall.Stat_t)
	if !ok || int(meta.Uid) != os.Geteuid() {
		return fmt.Errorf("%s is not owned by the current user", f.Name())
	}
	if directory && st.IsDir() && st.Mode().Perm() == 0o700 {
		return nil
	}
	if !directory && st.Mode().IsRegular() && st.Mode().Perm() == 0o600 {
		return nil
	}
	return fmt.Errorf("%s must be a private directory (0700) or regular file (0600)", f.Name())
}
