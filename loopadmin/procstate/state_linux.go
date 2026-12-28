package procstate

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// zombiesOnly reads /proc twice: one listing can miss a member forked after it
// was taken by a parent that then exited before its own record was read.
func zombiesOnly(pgid int) bool {
	for range 2 {
		if !scan("/proc", pgid) {
			return false
		}
	}
	return true
}

// scan reports whether proc shows at least one member of group pgid and every
// member it shows is a zombie. A restricted view may hide a running member, so
// it proves nothing: a /proc mounted with hidepid (which still shows PID 1 to
// the user PID 1 runs as), or a listing without PID 1.
func scan(proc string, pgid int) bool {
	mounts, err := os.ReadFile(filepath.Join(proc, "self", "mountinfo"))
	if err != nil || !showsEveryProcess(string(mounts)) {
		return false
	}
	entries, err := os.ReadDir(proc)
	if err != nil {
		return false
	}
	zombie, initSeen := false, false
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		initSeen = initSeen || pid == 1
		raw, err := os.ReadFile(filepath.Join(proc, e.Name(), "stat"))
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			continue // reaped since the listing
		}
		if err != nil {
			return false
		}
		group, dead, ok := parseStat(string(raw))
		if !ok {
			return false
		}
		if group != pgid {
			continue
		}
		if !dead {
			return false
		}
		zombie = true
	}
	return zombie && initSeen
}

// showsEveryProcess reports whether a mountinfo record has procfs at /proc and
// no hidepid option on any mount there. It does not ask whether this process is
// exempt from hidepid (its gid= group, or CAP_SYS_PTRACE).
func showsEveryProcess(mountinfo string) bool {
	found := false
	for line := range strings.Lines(mountinfo) {
		// id parent dev root mountpoint options [tags...] - fstype source superoptions
		// One space separates fields; a source can be empty or hold other white space.
		mount, fs, ok := strings.Cut(strings.TrimSuffix(line, "\n"), " - ")
		at, kind := strings.Split(mount, " "), strings.Split(fs, " ")
		if !ok || len(at) < 6 || len(kind) < 3 {
			return false
		}
		if at[4] != "/proc" || kind[0] != "proc" {
			continue
		}
		found = true
		for _, option := range strings.Split(kind[2], ",") {
			// The kernel prints hidepid by number before Linux 5.8, by name since.
			if v, set := strings.CutPrefix(option, "hidepid="); set && v != "0" && v != "off" {
				return false
			}
		}
	}
	return found
}

// parseStat reads the process group and whether the process has exited from a
// /proc/<pid>/stat record. State Z alone is not enough: a thread group whose
// first thread has exited shows Z while its other threads still run.
func parseStat(raw string) (group int, dead, ok bool) {
	// The command name is parenthesised and may itself hold ") ".
	end := strings.LastIndex(raw, ") ")
	if end < 0 {
		return 0, false, false
	}
	fields := strings.Fields(raw[end+2:]) // state ppid pgrp ... num_threads
	if len(fields) < 18 {
		return 0, false, false
	}
	group, gerr := strconv.Atoi(fields[2])
	threads, terr := strconv.Atoi(fields[17])
	if gerr != nil || terr != nil {
		return 0, false, false
	}
	state := fields[0]
	return group, (state == "Z" || state == "X") && threads <= 1, true
}
