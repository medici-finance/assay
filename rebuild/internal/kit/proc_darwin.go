package kit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func procAlive(pid int) error {
	switch err := unix.Kill(pid, 0); {
	case errors.Is(err, unix.ESRCH):
		return errProcessGone
	case errors.Is(err, unix.EPERM):
		return nil
	default:
		return err
	}
}

func procInfo(pid int) (*unix.KinfoProc, error) {
	const zombie = 5 // it holds no files any more
	if err := procAlive(pid); err != nil {
		return nil, err
	}
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	switch {
	case err != nil && procAlive(pid) == errProcessGone:
		return nil, errProcessGone
	case err != nil:
		return nil, err
	case int(kp.Proc.P_pid) != pid || kp.Proc.P_stat == zombie:
		return nil, errProcessGone
	}
	return kp, nil
}

func procStart(pid int) (string, error) {
	kp, err := procInfo(pid)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d.%06d", kp.Proc.P_starttime.Sec, kp.Proc.P_starttime.Usec), nil
}

func procCommand(pid int) (string, error) {
	kp, err := procInfo(pid)
	if err != nil {
		return "", err
	}
	name, _, _ := bytes.Cut(kp.Proc.P_comm[:], []byte{0})
	return string(name), nil
}

func procHoldsFile(pid int, f *os.File) (bool, error) {
	const lsof = "/usr/sbin/lsof"
	if _, err := os.Stat(lsof); err != nil {
		return false, fmt.Errorf("%w: lsof not found at %s", errCouldNotCheck, lsof)
	}
	path := f.Name()
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, lsof, "-n", "-P", "-w", "-F", "p", "--", path).Output()
	if slices.Contains(strings.Split(string(out), "\n"), "p"+strconv.Itoa(pid)) {
		return true, nil
	}
	var exit *exec.ExitError
	if err == nil || errors.As(err, &exit) && exit.ExitCode() == 1 && ctx.Err() == nil {
		return false, nil
	}
	return false, fmt.Errorf("%w: lsof: %v", errCouldNotCheck, err)
}

func procTerminate(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }
