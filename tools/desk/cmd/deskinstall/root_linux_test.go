package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// TestLockDoesNotWaitToOpen: a file whose opening would block, here for a lease on it, is
// refused at once.
func TestLockDoesNotWaitToOpen(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bin")
	f, err := os.OpenFile(bin+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := unix.FcntlInt(f.Fd(), unix.F_SETLEASE, unix.F_WRLCK); err != nil {
		t.Skipf("this file system has no leases: %v", err)
	}
	opened := make(chan error, 1)
	go func() {
		lock, err := lockInstall(bin)
		if err == nil {
			_ = lock.Close()
		}
		opened <- err
	}()
	select {
	case err := <-opened:
		if err == nil {
			t.Error("the file was opened")
		}
	case <-time.After(10 * time.Second):
		t.Error("waits for the lease to end")
	}
}
