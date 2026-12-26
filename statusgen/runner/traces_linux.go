package runner

import (
	"io/fs"
	"syscall"
)

// stamp tells one state of a file from another. The change time is the kernel's: whoever writes a
// file, or puts its old date back, cannot put that back.
type stamp struct {
	mode       fs.FileMode
	ino        uint64
	size       int64
	sec, nanos int64
}

func stampOf(i fs.FileInfo) stamp {
	s := stamp{mode: i.Mode()}
	if st, ok := i.Sys().(*syscall.Stat_t); ok {
		s.ino = st.Ino
		if !i.IsDir() { // a folder changes with what is put into it, which is seen by itself
			s.size, s.sec, s.nanos = i.Size(), int64(st.Ctim.Sec), int64(st.Ctim.Nsec)
		}
	}
	return s
}
