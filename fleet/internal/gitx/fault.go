package gitx

import (
	"errors"
	"os/exec"
	"strings"
	"syscall"
)

// Machine says whether a failed git command failed by something around it, not by what it was given: git did not run or was cut short, or
// it names an error of the system, such as a full disk. Git's exit code is the same for both.
func Machine(err error) bool {
	var e *exec.ExitError
	if err == nil {
		return false
	}
	if !errors.As(err, &e) || e.ExitCode() < 0 {
		return true
	}
	text := strings.ToLower(err.Error())
	for _, s := range []string{"died of signal", "out of memory", "malloc failed", "cannot lock ref", ".lock'"} {
		if strings.Contains(text, s) {
			return true
		}
	}
	for _, n := range []syscall.Errno{syscall.ENOSPC, syscall.EDQUOT, syscall.EFBIG, syscall.EIO, syscall.EROFS, syscall.EACCES, syscall.EPERM, syscall.ENOMEM, syscall.EMFILE, syscall.ENFILE, syscall.EAGAIN} {
		if strings.Contains(text, ": "+n.Error()) {
			return true
		}
	}
	return false
}
