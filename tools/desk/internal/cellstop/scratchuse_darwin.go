package cellstop

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"golang.org/x/sys/unix"
)

func sessionOf(pid int) int {
	sid, err := unix.Getsid(pid)
	if err != nil {
		return 0
	}
	return sid
}

// lsofLimit bounds the listing of open files; a listing cut short is no listing.
const lsofLimit = 60 * time.Second

// scratchFiles asks lsof, at the fixed path macOS ships it, for every file it can see.
// lsof exits 1 whenever it could not read something, which lsofFileUse shows per process;
// a missing lsof, a timeout or an empty listing fails the whole reading.
func scratchFiles(parent context.Context, _ map[int]process) (map[int]fileUse, error) {
	ctx, cancel := context.WithTimeout(parent, lsofLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/sbin/lsof", "-n", "-P", "-w", "-F", "pfn")
	cmd.WaitDelay = listingWait
	out, err := cmd.Output()
	var exit *exec.ExitError
	if parent.Err() != nil {
		return nil, parent.Err()
	}
	if ctx.Err() != nil {
		return nil, fmt.Errorf("cannot list open files: lsof took longer than %s", lsofLimit)
	}
	partial := errors.As(err, &exit) && exit.ExitCode() == 1
	if err != nil && !partial {
		return nil, fmt.Errorf("cannot list open files: %w", err)
	}
	files := lsofFileUse(string(out))
	if len(files) == 0 {
		return nil, errors.New("cannot list open files: lsof showed none")
	}
	return files, nil
}
