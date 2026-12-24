//go:build unix

package kit

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

func tryLock(f *os.File, how int) error {
	err := syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return ErrLockBusy
	}
	return err
}

func TryLockExclusive(f *os.File) error { return tryLock(f, syscall.LOCK_EX) }
func TryLockShared(f *os.File) error    { return tryLock(f, syscall.LOCK_SH) }
func UnlockFile(f *os.File) error       { return syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }

// OpenRegular opens path without following a link or blocking on a pipe, and refuses anything but a regular file.
func OpenRegular(path string, create bool) (*os.File, error) {
	flags := unix.O_RDONLY
	if create {
		flags = unix.O_RDWR | unix.O_CREAT
	}
	fd, err := unix.Open(path, flags|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return nil, &os.PathError{Op: "open roster file", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("roster file must be regular")
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func replacePath(from, to string) error { return os.Rename(from, to) }

// killWithChildren makes the end of a command's time end everything it started too.
func killWithChildren(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return err
	}
}

// execPinned becomes the program at path; it returns only when that fails.
func execPinned(path string, args, env []string) int {
	err := syscall.Exec(path, append([]string{path}, args...), env)
	fmt.Fprintf(os.Stderr, "desk-tools: could not exec pinned %s: %v\n", path, err)
	return ExitUnverifiable
}
