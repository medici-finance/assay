package ownfile

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// readKernelFile reads a file under /proc and refuses one that something else is mounted over.
func readKernelFile(path string) ([]byte, error) {
	const top, firstInode = "/proc", 1
	root, err := unix.Open(top, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("%s unopenable: %v", top, err)
	}
	defer unix.Close(root)
	var fsys unix.Statfs_t
	if err := unix.Fstatfs(root, &fsys); err != nil {
		return nil, fmt.Errorf("%s: filesystem type unreadable: %v", top, err)
	}
	var st unix.Stat_t
	if err := unix.Fstat(root, &st); err != nil {
		return nil, fmt.Errorf("%s: unstattable: %v", top, err)
	}
	if int64(fsys.Type) != unix.PROC_SUPER_MAGIC || st.Ino != firstInode {
		return nil, fmt.Errorf("%s is not a procfs root (filesystem type %#x, inode %d)", top, fsys.Type, st.Ino)
	}
	fd, err := unix.Openat2(root, strings.TrimPrefix(path, top+"/"), &unix.OpenHow{
		Flags:   unix.O_RDONLY | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_NO_XDEV | unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_BENEATH,
	})
	if errors.Is(err, unix.EXDEV) {
		return nil, fmt.Errorf("%s: a mount lies on the path, so it is not the kernel's own file", path)
	} else if err != nil {
		return nil, fmt.Errorf("%s: no mount-free open (openat2): %v", path, err)
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	return io.ReadAll(f)
}
