//go:build unix

package main

import (
	"errors"
	"os"
	"syscall"
)

func createScratch(path string) error { return os.Mkdir(path, 0o700) }

func verifyScratch(dir *os.Root) error {
	st, err := dir.Stat(".")
	if err != nil {
		return err
	}
	meta, ok := st.Sys().(*syscall.Stat_t)
	if !ok || int(meta.Uid) != os.Geteuid() || st.Mode().Perm() != 0o700 {
		return errors.New("deskboard scratch must be a private directory owned by this user")
	}
	return nil
}
