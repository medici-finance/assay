//go:build unix

package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func checkOwner(fi os.FileInfo) error {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("the owner of the directory cannot be read")
	}
	if uid := os.Getuid(); int(st.Uid) != uid {
		return fmt.Errorf("the directory is owned by uid %d, not by the invoking user (uid %d)", st.Uid, uid)
	}
	return nil
}
