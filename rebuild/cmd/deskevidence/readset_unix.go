//go:build unix

package main

import (
	"os"
	"syscall"
)

func openState(file string) (*os.File, error) {
	f, err := os.OpenFile(file, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err == nil {
		return f, nil
	}
	if fi, statErr := os.Lstat(file); statErr == nil && !fi.Mode().IsRegular() {
		return nil, errNotRegular
	}
	return nil, err
}
