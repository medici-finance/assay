package cellstop

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// EnvScratchID names the managed scratch task a process was started for. cellctl sets it
// on every role child; the value is a random id used once, so a live process that carries
// it descends from that task's desk.
const EnvScratchID = "ASSAY_SCRATCH_ID"

// ScratchUse is what the process table says about managed scratch tasks. It is read-only
// evidence: nothing listed here is ever a reason to signal a process.
type ScratchUse struct {
	Carriers map[string][]int // live processes by the scratch task id they carry
	// Hidden counts this user's processes whose environment could not be read. macOS
	// withholds it for the programs it ships (/bin/bash, /usr/bin/python3), so a process
	// of that kind that belongs to a task cannot be recognised by its id.
	Hidden int
	// Strays are the hidden processes that may be a leftover of a desk: see hiddenStrays.
	Strays []HiddenStray
}

// HiddenStray is one unattributable leftover candidate. Started is zero when unreadable.
type HiddenStray struct {
	PID     int
	Program string
	Started time.Time
}

// ScratchHolders lists which scratch tasks live processes carry. An error is
// could-not-check, never an empty answer. The table is read twice: a process forked while
// its parent was being read, and whose parent then exited, is in the second reading.
func ScratchHolders() (ScratchUse, error) {
	use := ScratchUse{Carriers: map[string][]int{}}
	seen := map[int]bool{}
	for range 2 {
		all, err := inventoryAll()
		if err != nil {
			return ScratchUse{}, err
		}
		use.Hidden = 0
		for pid, p := range all {
			if p.foreign || pid == os.Getpid() {
				continue
			}
			if !p.envRead {
				use.Hidden++
			}
			if id := p.env[EnvScratchID]; id != "" && !seen[pid] {
				seen[pid] = true
				use.Carriers[id] = append(use.Carriers[id], pid)
			}
		}
		// Only macOS withholds the environment of ordinary shells and tools.
		if runtime.GOOS == "darwin" {
			use.Strays = describeStrays(all, hiddenStrays(all, os.Getpid(), launchdJobs))
		}
	}
	for _, pids := range use.Carriers {
		sort.Ints(pids)
	}
	return use, nil
}

// hiddenStrays names the hidden processes that could be a desk's leftovers and nothing
// better explains. Such a process has lost its parent (its chain of parents, all hidden,
// ends at pid 1), runs a user command rather than a system service, and is not a job
// launchd itself started. A hidden process under a readable parent is not one: that
// parent's own environment already answers for it. jobs is asked only when needed.
func hiddenStrays(all map[int]process, self int, jobs func() map[int]bool) []int {
	var out []int
	var managed map[int]bool
	for pid, p := range all {
		if p.foreign || p.envRead || pid == self || !userCommand(p.comm) {
			continue
		}
		top, stray := p, false
		for steps := 0; steps <= len(all); steps++ {
			if top.parent <= 1 {
				stray = true
				break
			}
			next, ok := all[top.parent]
			if !ok { // the parent has gone since the listing began
				stray = true
				break
			}
			if next.foreign || next.envRead {
				break
			}
			top = next
		}
		if !stray {
			continue
		}
		if managed == nil {
			if managed = jobs(); managed == nil {
				managed = map[int]bool{}
			}
		}
		if !managed[top.pid] {
			out = append(out, pid)
		}
	}
	sort.Ints(out)
	return out
}

// userCommand reports a program from the user command directories. System services live
// elsewhere (/usr/libexec, /usr/sbin, /System). A bare name could be anything.
func userCommand(comm string) bool {
	if !strings.Contains(comm, "/") {
		return true
	}
	dir := path.Dir(comm)
	return dir == "/bin" || dir == "/usr/bin"
}

// launchdJobs is every process launchd started as a job of this user, or nil when it
// cannot be asked: then no process is excused.
func launchdJobs() map[int]bool {
	out, err := exec.Command("/bin/launchctl", "list").Output()
	if err != nil {
		return nil
	}
	return parseLaunchdJobs(string(out))
}

// parseLaunchdJobs reads `launchctl list`: "PID Status Label", "-" for a job not running.
func parseLaunchdJobs(out string) map[int]bool {
	jobs := map[int]bool{}
	for line := range strings.Lines(out) {
		if f := strings.Fields(line); len(f) >= 3 {
			if pid, err := strconv.Atoi(f[0]); err == nil && pid > 1 {
				jobs[pid] = true
			}
		}
	}
	return jobs
}

func describeStrays(all map[int]process, pids []int) []HiddenStray {
	var out []HiddenStray
	for _, pid := range pids {
		start, gone, err := deskkit.ProcessStart(pid)
		if gone {
			continue
		}
		s := HiddenStray{PID: pid, Program: all[pid].comm}
		if err == nil {
			s.Started, _ = WallStart(start)
		}
		out = append(out, s)
	}
	return out
}

// WallStart reads a macOS start identity ("seconds.microseconds" since the epoch, set by
// the kernel when the process began) as a time. A Linux identity is ticks since boot and
// is not one.
func WallStart(start string) (time.Time, error) {
	sec, usec, ok := strings.Cut(start, ".")
	s, errS := strconv.ParseInt(sec, 10, 64)
	u, errU := strconv.ParseInt(usec, 10, 64)
	if !ok || errS != nil || errU != nil {
		return time.Time{}, fmt.Errorf("start identity %q is not a wall-clock time", start)
	}
	return time.Unix(s, u*1000), nil
}
