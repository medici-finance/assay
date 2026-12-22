//go:build linux

package deskkit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// readProc reads pid's record name under proc. A missing record is not proof of
// exit: hidepid hides a process this user may not trace, and /proc may not be
// mounted. Only signal 0 answered with ESRCH proves the pid names no process.
func readProc(proc string, pid int, name string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(proc, strconv.Itoa(pid), name))
	if !errors.Is(err, os.ErrNotExist) {
		return b, err
	}
	if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		return nil, errProcessGone
	}
	return nil, fmt.Errorf("%w: pid %d exists but %s does not show it", errCouldNotCheck, pid, proc)
}

// procStart returns pid's start time in clock ticks since boot (/proc/<pid>/stat
// field 22), which distinguishes a reused pid from the recorded process.
func procStart(pid int) (string, error) { return procStartIn("/proc", pid) }

func procStartIn(proc string, pid int) (string, error) {
	b, err := readProc(proc, pid, "stat")
	if err != nil {
		return "", err
	}
	s := string(b)
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return "", errors.New("unparseable /proc stat")
	}
	fields := strings.Fields(s[i+1:])
	if len(fields) < 20 {
		return "", errors.New("short /proc stat")
	}
	threads, err := strconv.Atoi(fields[17]) // field 20; 0 once the process is being reaped
	if err != nil {
		return "", errors.New("unparseable /proc stat")
	}
	// State Z describes the first thread only: while there are others, they still
	// run and hold the process's descriptors.
	if (fields[0] == "Z" || fields[0] == "X") && threads <= 1 {
		return "", errProcessGone // a zombie holds no descriptors
	}
	return fields[19], nil
}

func procCommand(pid int) (string, error) { return procCommandIn("/proc", pid) }

func procCommandIn(proc string, pid int) (string, error) {
	b, err := readProc(proc, pid, "comm")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// procHoldsFile reports whether pid has f's file open, by identity, via
// /proc/<pid>/fd. Unreadable descriptor tables are could-not-check, never "no".
func procHoldsFile(pid int, f *os.File) (bool, error) {
	want, err := f.Stat()
	if err != nil {
		return false, err
	}
	dir := "/proc/" + strconv.Itoa(pid) + "/fd"
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, fmt.Errorf("%w: %v", errCouldNotCheck, err)
	}
	for _, e := range entries {
		if st, err := os.Stat(dir + "/" + e.Name()); err == nil && os.SameFile(st, want) {
			return true, nil
		}
	}
	return false, nil
}

func procTerminate(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }
