//go:build !windows

package comms

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// private refuses a socket unless its directory and, when it must exist, the socket itself are this user's alone.
func private(address string, mustExist bool) error {
	if !filepath.IsAbs(address) {
		return errors.New("comms socket must be an absolute path")
	}
	dir := filepath.Dir(address)
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() || fi.Mode().Perm()&0o077 != 0 {
		return errors.New("comms socket parent must be an owner-only directory")
	}
	if err := ours(dir, fi); err != nil || !mustExist {
		return err
	}
	if fi, err = os.Lstat(address); err != nil {
		return err
	}
	if fi.Mode()&os.ModeSocket == 0 {
		return errNotSocket
	}
	return ours(address, fi)
}

var errNotSocket = errors.New("comms endpoint is not a socket")

func ours(path string, fi os.FileInfo) error {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("comms endpoint owner cannot be established: %s", path)
	}
	if int(st.Uid) != os.Getuid() {
		return fmt.Errorf("comms endpoint %s is not owned by the current user", path)
	}
	return nil
}

func Listen(address string) (net.Listener, error) {
	if err := private(address, false); err != nil {
		return nil, err
	}
	ln, err := net.Listen("unix", address)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(address, 0o600); err != nil {
		ln.Close()
		return nil, err
	}
	return ln, nil
}

func Dial(address string, timeout time.Duration) (net.Conn, error) {
	if err := private(address, true); err != nil {
		return nil, err
	}
	return net.DialTimeout("unix", address, timeout)
}

// RemoveStale removes a socket that no gateway listens on any more.
func RemoveStale(address string) error {
	err := private(address, true)
	if errors.Is(err, errNotSocket) {
		return errors.New("comms endpoint exists and is not a socket")
	}
	if errors.Is(err, os.ErrNotExist) && private(address, false) == nil {
		return nil
	}
	if err != nil {
		return err
	}
	c, err := net.DialTimeout("unix", address, time.Second)
	if err == nil {
		c.Close()
		return errors.New("comms endpoint is held by a live gateway")
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return fmt.Errorf("comms endpoint state could not be established: %w", err)
	}
	return os.Remove(address)
}
