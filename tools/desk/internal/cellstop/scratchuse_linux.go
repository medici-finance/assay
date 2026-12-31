package cellstop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

func sessionOf(pid int) int {
	sid, err := unix.Getsid(pid)
	if err != nil {
		return 0
	}
	return sid
}

// scratchFiles reads each process's directories, program, open and mapped files from
// /proc. For a process in another mount namespace, such as a container's, the mounts
// count too: a task mounted there under another name shows its own only in that list.
func scratchFiles(_ context.Context, all map[int]process) (map[int]fileUse, error) {
	here, err := os.Readlink("/proc/self/ns/mnt")
	if err != nil {
		return nil, err
	}
	files := map[int]fileUse{}
	for pid := range all {
		dir := filepath.Join("/proc", strconv.Itoa(pid))
		var u fileUse
		cwd, err := os.Readlink(filepath.Join(dir, "cwd"))
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			// Gone, or a kernel thread: neither holds a file.
			files[pid] = fileUse{read: true}
			continue
		}
		u.read = err == nil
		u.ids = pathIDs(cwd)
		if err == nil {
			u.paths = append(u.paths, cwd)
		}
		for _, name := range []string{"root", "exe"} {
			target, _ := os.Readlink(filepath.Join(dir, name))
			u.ids = append(u.ids, pathIDs(target)...)
		}
		fds, err := os.ReadDir(filepath.Join(dir, "fd"))
		u.read = u.read && (err == nil || errors.Is(err, os.ErrNotExist))
		for _, fd := range fds {
			target, _ := os.Readlink(filepath.Join(dir, "fd", fd.Name()))
			u.ids = append(u.ids, pathIDs(target)...)
			if strings.HasPrefix(target, "/") && !strings.HasPrefix(target, "/dev/") {
				u.paths = append(u.paths, target)
			}
		}
		maps, _ := os.ReadFile(filepath.Join(dir, "maps"))
		u.ids = append(u.ids, pathIDs(string(maps))...)
		if there, err := os.Readlink(filepath.Join(dir, "ns", "mnt")); err == nil && there != here {
			mounts, _ := os.ReadFile(filepath.Join(dir, "mountinfo"))
			u.ids = append(u.ids, pathIDs(string(mounts))...)
		}
		files[pid] = u
	}
	return files, nil
}
