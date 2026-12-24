package main

import (
	"io/fs"
	"syscall"
	"time"
)

const ctimeKnown = true

func ctime(fi fs.FileInfo) time.Time {
	if s, ok := fi.Sys().(*syscall.Stat_t); ok {
		return time.Unix(int64(s.Ctim.Sec), int64(s.Ctim.Nsec))
	}
	return time.Time{}
}
