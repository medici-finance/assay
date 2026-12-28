//go:build !windows

package ownprogram

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

func othersWrite(fi os.FileInfo) bool {
	mode := fi.Mode().Perm()
	if mode&0o022 == 0 {
		return false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || mode&0o002 != 0 {
		return true
	}
	passwd, _ := os.ReadFile("/etc/passwd")
	group, _ := os.ReadFile("/etc/group")
	return !ownGroup(st.Uid, st.Gid, runtime.GOOS, string(passwd), string(group))
}

// ownGroup says whether a group's right to write gives nobody a new power: the group of root, the
// administrators of a Mac, to whom Homebrew gives its folders, and a group that holds the owner
// alone, which many Linux systems give to every user and let write by default. A group that the two
// files do not describe is not one of them.
func ownGroup(uid, gid uint32, targetOS, passwd, group string) bool {
	if gid == 0 || targetOS == "darwin" && gid == 80 {
		return true
	}
	owner, id := "", strconv.FormatUint(uint64(gid), 10)
	for f := range fields(passwd, 4) {
		if f[3] != id {
			continue
		}
		if f[2] != strconv.FormatUint(uint64(uid), 10) {
			return false
		}
		owner = f[0]
	}
	for f := range fields(group, 4) {
		if f[2] == id && f[3] != "" && f[3] != owner {
			return false
		}
	}
	return owner != ""
}

// fields gives the lines of a colon-separated file that have at least n fields.
func fields(text string, n int) func(func([]string) bool) {
	return func(yield func([]string) bool) {
		for line := range strings.Lines(text) {
			if f := strings.Split(strings.TrimSpace(line), ":"); len(f) >= n && !yield(f) {
				return
			}
		}
	}
}
