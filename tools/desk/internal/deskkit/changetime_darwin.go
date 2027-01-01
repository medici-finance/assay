package deskkit

import (
	"os"
	"syscall"
	"time"
)

// changeTime is the inode change time of info. ok is false when it is not known.
func changeTime(info os.FileInfo) (t time.Time, ok bool) {
	if s, isStat := info.Sys().(*syscall.Stat_t); isStat {
		return time.Unix(int64(s.Ctimespec.Sec), int64(s.Ctimespec.Nsec)), true
	}
	return time.Time{}, false
}
