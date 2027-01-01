package cellstop

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// processTable reads one line per process from /proc. A process that exits meanwhile is left out.
func processTable() (map[int]row, error) {
	dir, err := os.Open("/proc")
	if err != nil {
		return nil, err
	}
	names, err := dir.Readdirnames(-1)
	_ = dir.Close()
	if err != nil {
		return nil, err
	}
	table := make(map[int]row, len(names))
	buf := make([]byte, 1024)
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		f, err := os.Open("/proc/" + name + "/stat")
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			continue
		}
		if err != nil {
			return nil, err
		}
		n, readErr := f.Read(buf)
		var owner syscall.Stat_t
		statErr := syscall.Fstat(int(f.Fd()), &owner)
		_ = f.Close()
		if readErr != nil || statErr != nil {
			continue
		}
		if r, ok := parseStat(pid, string(buf[:n])); ok {
			r.uid = int(owner.Uid)
			table[pid] = r
		}
	}
	return table, nil
}

func parseStat(pid int, stat string) (row, bool) {
	open, end := strings.IndexByte(stat, '('), strings.LastIndexByte(stat, ')')
	if open < 0 || end < open {
		return row{}, false
	}
	f := strings.Fields(stat[end+1:])
	if len(f) < 20 {
		return row{}, false
	}
	parent, e1 := strconv.Atoi(f[1])
	group, e2 := strconv.Atoi(f[2])
	threads, e3 := strconv.Atoi(f[17])
	if e1 != nil || e2 != nil || e3 != nil {
		return row{}, false
	}
	// As deskkit.ProcessStart: state Z describes the first thread, and others may still run.
	return row{pid: pid, parent: parent, group: group, name: stat[open+1 : end], start: f[19],
		zombie: (f[0] == "Z" || f[0] == "X") && threads <= 1}, true
}

func processFacts(pid int) facts {
	var f facts
	f.env, f.envRead, _ = processEnvironmentRead(pid)
	if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid)); err == nil && len(b) > 0 {
		f.args = strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
	}
	return f
}

// bootID names this boot: a start time counts from it.
func bootID() (string, error) {
	b, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(b)), err
}
