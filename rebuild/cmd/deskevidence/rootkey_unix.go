//go:build unix

package main

import (
	"fmt"
	"os"
	"syscall"
)

// rootIdentity names a directory however it is spelled.
func rootIdentity(at string) string {
	if fi, err := os.Stat(at); err == nil {
		if st, ok := fi.Sys().(*syscall.Stat_t); ok {
			return fmt.Sprintf("dev:%d:ino:%d", uint64(st.Dev), uint64(st.Ino))
		}
	}
	return "path:" + at
}
