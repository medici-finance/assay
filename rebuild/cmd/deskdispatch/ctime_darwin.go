package main

import (
	"io/fs"
	"syscall"
	"time"
)

const ctimeKnown = true

func ctime(fi fs.FileInfo) time.Time {
	if s, ok := fi.Sys().(*syscall.Stat_t); ok {
		return time.Unix(s.Ctimespec.Sec, s.Ctimespec.Nsec)
	}
	return time.Time{}
}
