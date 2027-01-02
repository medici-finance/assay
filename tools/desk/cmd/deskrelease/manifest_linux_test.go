package main

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// A snapshot catches writes but cannot tell whether help or a usage error
// opened the staging directory. Watch the built command's working directory
// and pass it as the operand too.
func TestManifestOfflineAccess(t *testing.T) {
	bin := toolBinary(t)
	dir := t.TempDir()
	env := []string{"HOME=" + t.TempDir()}
	if err := os.WriteFile(filepath.Join(dir, "tool"), []byte("tool"), 0o644); err != nil {
		t.Fatal(err)
	}
	fd, err := unix.InotifyInit1(unix.IN_NONBLOCK | unix.IN_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	if _, err := unix.InotifyAddWatch(fd, dir, unix.IN_OPEN|unix.IN_ACCESS|unix.IN_CREATE|unix.IN_MODIFY|unix.IN_DELETE); err != nil {
		t.Fatal(err)
	}
	accessed := func() bool {
		t.Helper()
		var events [4096]byte
		n, err := unix.Read(fd, events[:])
		if err != nil && err != unix.EAGAIN {
			t.Fatal(err)
		}
		return n > 0
	}
	for _, args := range helpForms() {
		execIn(t, bin, dir, env, args...)
		if accessed() {
			t.Errorf("%q accessed staging directory", args)
		}
	}
	for _, args := range [][]string{
		{"manifest", "unknown", dir},
		{"manifest", "write", dir, "extra"},
		{"manifest", "check", dir, "extra"},
	} {
		r := execIn(t, bin, dir, env, args...)
		if accessed() || r.code != 2 {
			t.Errorf("%q: want usage exit without directory access, got %+v", args, r)
		}
	}
	r := execIn(t, bin, dir, env, "manifest", "write", dir)
	if !accessed() || r.code != 0 {
		t.Fatalf("expected a real write to access the directory, got %+v", r)
	}
}
