package kit

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
)

// SystemPath is the search path of children that must not run a program from a user's own directories.
const SystemPath = "/usr/bin:/bin"

// ErrOwnerUnverified says that owners read here may be remapped, so none can be trusted.
var ErrOwnerUnverified = errors.New("could-not-check")

const identityIDMap = "0 0 4294967295"

func ownersReadable() error {
	for _, p := range []string{"/proc/self/uid_map", "/proc/self/gid_map"} {
		b, err := readKernelFile(p)
		if runtime.GOOS != "linux" && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("%w: %s unreadable, so no file owner can be trusted: %v", ErrOwnerUnverified, p, err)
		}
		if got := strings.Join(strings.Fields(string(b)), " "); got != identityIDMap {
			return fmt.Errorf("%w: %s is %q, not the initial user namespace's identity mapping %q, so a file owner read here may be a remapped caller",
				ErrOwnerUnverified, p, got, identityIDMap)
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

// TrustedFile checks that only root can change an installed file: its path holds no link and every directory is root's.
func TrustedFile(path string) (os.FileInfo, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, errors.New("expected a canonical absolute installation path")
	}
	var dirs []string
	for d := filepath.Dir(path); ; d = filepath.Dir(d) {
		dirs = append(dirs, d)
		if d == filepath.Dir(d) {
			break
		}
	}
	slices.Reverse(dirs)
	for _, d := range dirs {
		fi, err := os.Lstat(d)
		if err != nil {
			return nil, err
		}
		if !fi.IsDir() || OwnedBy(d, 0) != nil {
			return nil, fmt.Errorf("untrusted installation directory %s", d)
		}
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm()&0o022 != 0 {
		return nil, fmt.Errorf("invalid installed file %s", path)
	}
	return fi, OwnedBy(path, 0)
}

// TrustedExecutable checks a program that is about to be given a credential.
func TrustedExecutable(path string) error {
	fi, err := TrustedFile(path)
	if err == nil && fi.Mode().Perm()&0o111 == 0 {
		err = fmt.Errorf("callout %q is not executable (mode %04o)", path, fi.Mode().Perm())
	}
	return err
}
