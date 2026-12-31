package main

import (
	"context"
	"os/exec"

	"golang.org/x/sys/unix"
)

// su is the system's su, by its full path on this platform.
func su(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "/usr/bin/su", args...)
}

// swapDirs exchanges two directories of one file system in one step, after asking for their
// files to be written out.
func swapDirs(a, b string) error {
	_ = unix.Sync()
	return unix.RenamexNp(a, b, unix.RENAME_SWAP)
}
