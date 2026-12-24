package kit

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
)

func readProc(pid int, name string) (string, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/%s", pid, name))
	if !errors.Is(err, os.ErrNotExist) {
		return string(b), err
	}
	if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		return "", errProcessGone
	}
	return "", fmt.Errorf("%w: pid %d exists but /proc does not show it", errCouldNotCheck, pid)
}

// procStart is a process's start time in clock ticks; with the pid it identifies the process for good.
func procStart(pid int) (string, error) {
	s, err := readProc(pid, "stat")
	if err != nil {
		return "", err
	}
	// The command, in parentheses, may itself hold spaces and parentheses.
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return "", errors.New("unparseable /proc stat")
	}
	fields := strings.Fields(s[i+1:])
	if len(fields) < 20 {
		return "", errors.New("short /proc stat")
	}
	threads, err := strconv.Atoi(fields[17])
	if err != nil {
		return "", errors.New("unparseable /proc stat")
	}
	if in(fields[0], "Z", "X") && threads <= 1 {
		return "", errProcessGone
	}
	return fields[19], nil
}

func procCommand(pid int) (string, error) {
	s, err := readProc(pid, "comm")
	return strings.TrimSpace(s), err
}

func procHoldsFile(pid int, f *os.File) (bool, error) {
	want, err := f.Stat()
	if err != nil {
		return false, err
	}
	dir := fmt.Sprintf("/proc/%d/fd/", pid)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, fmt.Errorf("%w: %v", errCouldNotCheck, err)
	}
	for _, e := range entries {
		if st, err := os.Stat(dir + e.Name()); err == nil && os.SameFile(st, want) {
			return true, nil
		}
	}
	return false, nil
}

func procTerminate(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }
