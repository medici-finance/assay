package kit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
)

func openProc(pid int) (windows.Handle, error) {
	const stillActive = 259
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return 0, errProcessGone
	} else if err != nil {
		return 0, err
	}
	var code uint32
	if err = windows.GetExitCodeProcess(h, &code); err == nil && code != stillActive {
		err = errProcessGone
	}
	if err != nil {
		windows.CloseHandle(h)
		return 0, err
	}
	return h, nil
}

func procStart(pid int) (string, error) {
	h, err := openProc(pid)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	var created, exited, kernel, user windows.Filetime
	if err = windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return "", err
	}
	return strconv.FormatInt(created.Nanoseconds(), 10), nil
}

func procCommand(pid int) (string, error) {
	h, err := openProc(pid)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if err = windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return "", err
	}
	return strings.TrimSuffix(strings.ToLower(filepath.Base(windows.UTF16ToString(buf[:n]))), ".exe"), nil
}

func procHoldsFile(int, *os.File) (bool, error) {
	return false, fmt.Errorf("%w: windows exposes no per-process open-file listing to this tool", errCouldNotCheck)
}

func procTerminate(int) error {
	return fmt.Errorf("%w: ending a lock holder is not supported on windows", errCouldNotCheck)
}
