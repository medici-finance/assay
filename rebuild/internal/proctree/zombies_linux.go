package proctree

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// zombiesOnly looks twice, for a process that changed its group in between.
func zombiesOnly(pgid int) bool { return scan(pgid) && scan(pgid) }

func scan(pgid int) bool {
	mounts, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil || !showsEveryProcess(string(mounts)) {
		return false
	}
	entries, err := os.ReadDir("/proc")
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
		raw, err := os.ReadFile("/proc/" + e.Name() + "/stat")
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			continue
		}
		if err != nil {
			return false
		}
		group, dead, ok := parseStat(string(raw))
		if !ok || group == pgid && !dead {
			return false
		}
		zombie = zombie || group == pgid
	}
	return zombie && initSeen
}

// showsEveryProcess reports a /proc that hides no other user's processes.
func showsEveryProcess(mountinfo string) bool {
	found := false
	for line := range strings.Lines(mountinfo) {
		mount, fs, ok := strings.Cut(strings.TrimSuffix(line, "\n"), " - ")
		at, kind := strings.Split(mount, " "), strings.Split(fs, " ")
		if !ok || len(at) < 6 || len(kind) < 3 {
			return false
		}
		if at[4] != "/proc" || kind[0] != "proc" {
			continue
		}
		found = true
		if slices.ContainsFunc(strings.Split(kind[2], ","), func(option string) bool {
			v, set := strings.CutPrefix(option, "hidepid=")
			return set && v != "0" && v != "off"
		}) {
			return false
		}
	}
	return found
}

// parseStat reads the group and whether the process has exited. A leader in state Z may still have running threads.
func parseStat(raw string) (group int, dead, ok bool) {
	end := strings.LastIndex(raw, ") ")
	if end < 0 {
		return 0, false, false
	}
	f := strings.Fields(raw[end+2:])
	if len(f) < 18 {
		return 0, false, false
	}
	group, err := strconv.Atoi(f[2])
	threads, terr := strconv.Atoi(f[17])
	if err != nil || terr != nil {
		return 0, false, false
	}
	return group, (f[0] == "Z" || f[0] == "X") && threads <= 1, true
}
