//go:build unix

package ownfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

const identityIDMap = "0 0 4294967295"

func ownersReadable() error {
	for _, p := range []string{"/proc/self/uid_map", "/proc/self/gid_map"} {
		b, err := readKernelFile(p)
		if runtime.GOOS != "linux" && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("%w: %s unreadable, so no file owner can be trusted: %v", ErrUnverified, p, err)
		}
		if got := strings.Join(strings.Fields(string(b)), " "); got != identityIDMap {
			return fmt.Errorf("%w: %s is %q, not the initial user namespace's identity mapping %q, so a file owner read here may be a remapped caller",
				ErrUnverified, p, got, identityIDMap)
		}
	}
	return nil
}

// OwnedBy checks that only uid can change path, or root the directories above it.
func OwnedBy(path string, uid uint32) error {
	if err := ownersReadable(); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	for p := real; ; p = filepath.Dir(p) {
		fi, err := os.Lstat(p)
		if err != nil {
			return fmt.Errorf("%s: %v", p, err)
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok {
			return fmt.Errorf("%s: owner unreadable", p)
		}
		writable := fi.Mode().Perm()&0o022 != 0
		switch {
		case p == real && st.Uid != uid:
			return fmt.Errorf("%s is owned by uid %d, not %d", p, st.Uid, uid)
		case p == real && writable:
			return fmt.Errorf("%s is group- or world-writable (%04o)", p, fi.Mode().Perm())
		case st.Uid != uid && st.Uid != 0:
			return fmt.Errorf("parent %s is owned by uid %d, not %d or root", p, st.Uid, uid)
		case p != real && writable && fi.Mode()&os.ModeSticky == 0:
			return fmt.Errorf("parent %s is group- or world-writable (%04o)", p, fi.Mode().Perm())
		}
		if p == filepath.Dir(p) {
			return nil
		}
	}
}

// CheckRoster refuses a roster file, or its directory, that somebody else could have written. purpose is for Windows.
func CheckRoster(path string, fi os.FileInfo, purpose string) error {
	if mode := fi.Mode().Perm(); mode&0o022 != 0 {
		kind, fix := "file", "0600"
		if fi.IsDir() {
			kind, fix = "directory", "0700"
		}
		return fmt.Errorf("roster config %s %s is group- or world-writable (mode %04o): "+
			"anything that can write it can name the accounts this tool trusts. Fix with `chmod %s %s`", kind, path, mode, fix, path)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("cannot determine the owner of %s — refusing to read a roster whose ownership cannot be established", path)
	}
	if uid := os.Getuid(); int(st.Uid) != uid {
		return fmt.Errorf("roster config %s is owned by uid %d, not by the invoking user (uid %d) — "+
			"refusing to take the trusted-identity list from a file this user does not own", path, st.Uid, uid)
	}
	return nil
}

func ownerOnly(path string, fi os.FileInfo) error {
	if perm := fi.Mode().Perm(); perm != 0o600 {
		return fmt.Errorf("custody token file at %s has permissions %04o; must be 0600 — run: chmod 600 %s", path, perm, path)
	}
	return nil
}

func classify(path string, fi os.FileInfo) Verdict {
	if err := ownerOnly(path, fi); err != nil {
		return Verdict{Refused, err}
	}
	return Verdict{State: Verified}
}
