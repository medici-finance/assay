//go:build unix

package procstate

import (
	"errors"
	"syscall"
)

// GroupEmpty reports whether no process in group pgid is still running. A group
// that holds only zombies is empty. A member state that cannot be read is not
// proof: the group is then reported as not empty, with the signal-0 error when
// there was one (EPERM for a member this user may not signal). On Linux a /proc
// mounted with hidepid is such a case for every group that signal 0 still finds,
// because a running member could be hidden from it.
func GroupEmpty(pgid int) (bool, error) {
	err := syscall.Kill(-pgid, 0)
	switch {
	case errors.Is(err, syscall.ESRCH):
		return true, nil
	// Linux delivers signal 0 to a zombie; macOS answers EPERM for a group
	// that holds only zombies.
	case (err == nil || errors.Is(err, syscall.EPERM)) && zombiesOnly(pgid):
		return true, nil
	}
	return false, err
}
