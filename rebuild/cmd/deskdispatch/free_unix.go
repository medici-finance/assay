//go:build darwin || linux

package main

import (
	"errors"

	"golang.org/x/sys/unix"
)

func freeBytes(path string) (uint64, error) {
	var s unix.Statfs_t
	if err := unix.Statfs(path, &s); err != nil {
		return 0, err
	}
	blocks, size := uint64(s.Bavail), uint64(s.Bsize)
	if s.Bsize <= 0 {
		return 0, errors.New("filesystem block size unavailable")
	} else if blocks > ^uint64(0)/size {
		return 0, errors.New("filesystem available bytes overflow")
	}
	return blocks * size, nil
}
