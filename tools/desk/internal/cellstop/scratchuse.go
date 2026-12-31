package cellstop

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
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
	// Users are the live processes tied to a task, by its id: it is in their environment
	// (the id itself, or a path such as TMPDIR), their working or root directory, program,
	// an open or mapped file, or a path among their arguments. Whose processes they are does
	// not matter; what can be read of them counts.
	Users map[string][]ScratchUser
	// Hidden counts this user's processes that show neither environment nor files.
	Hidden int
	// Others are the processes that show no tie to any task, with where they work and
	// what they have open, for a caller that knows where a desk worked.
	Others []ScratchPlace
	// Strays are the hidden processes nothing else explains (hiddenStrays).
	Strays []ScratchUser
}

// ScratchUser is one process. Start is its kernel start identity, "" when unreadable.
type ScratchUser struct {
	PID     int
	Program string
	Start   string
}

// ScratchPlace is a process and the paths it works in or has open.
type ScratchPlace struct {
	ScratchUser
	Paths []string
}

// fileUse is which task directories one process has files in. read is false when that
// could not be seen.
type fileUse struct {
	ids   []string
	paths []string // its working directory and open files
	read  bool
}

// taskPath finds task ids that are a whole path component. The ids are random and used
// once, so where the path leads, or under which mount, does not matter.
var (
	taskID   = regexp.MustCompile(`task-[0-9a-f]{16}`)
	taskPath = regexp.MustCompile(`/(task-[0-9a-f]{16})(?:[^0-9a-zA-Z_.-]|$)`)
)

func pathIDs(text string) []string {
	var ids []string
	for _, m := range taskPath.FindAllStringSubmatch(text, -1) {
		ids = append(ids, m[1])
	}
	return ids
}

// ScratchHolders lists which scratch tasks live processes belong to or use. An error is
// could-not-check, never an empty answer. The table is read twice: a process forked while
// its parent was being read, and whose parent then exited, is in the second reading.
func ScratchHolders(ctx context.Context) (ScratchUse, error) {
	use := ScratchUse{Users: map[string][]ScratchUser{}}
	type tie struct {
		id  string
		pid int
	}
	seen := map[tie]bool{}
	for range 2 {
		if err := ctx.Err(); err != nil {
			return ScratchUse{}, err
		}
		all, err := inventoryAll()
		if err != nil {
			return ScratchUse{}, err
		}
		arguments, err := processArguments(ctx)
		if err != nil {
			return ScratchUse{}, err
		}
		files, err := scratchFiles(ctx, all)
		if err != nil {
			return ScratchUse{}, err
		}
		hidden := map[int]bool{}
		use.Others = nil
		for pid, p := range all {
			if pid == os.Getpid() {
				continue
			}
			if p.foreign { // the inventory reads no environment of another user's process
				if env, readable, err := processEnvironmentRead(pid); err == nil {
					p.env, p.envRead = env, readable
				}
			}
			ids := append(pathIDs(arguments[pid]), files[pid].ids...)
			for _, v := range p.env {
				ids = append(ids, taskID.FindAllString(v, -1)...)
			}
			for _, id := range ids {
				if !seen[tie{id, pid}] {
					seen[tie{id, pid}] = true
					use.Users[id] = append(use.Users[id], ScratchUser{PID: pid, Program: p.comm})
				}
			}
			if len(ids) == 0 && len(files[pid].paths) > 0 {
				if start, gone, _ := deskkit.ProcessStart(pid); !gone {
					use.Others = append(use.Others, ScratchPlace{ScratchUser{PID: pid, Program: p.comm, Start: start}, files[pid].paths})
				}
			}
			if !p.envRead && !files[pid].read && !p.foreign && pid != 1 { // pid 1 is no desk's child
				hidden[pid] = true
			}
		}
		use.Strays, use.Hidden = nil, 0
		for _, pid := range hiddenStrays(all, hidden, runtime.GOOS == "darwin", sessionOf, launchdJobs) {
			start, gone, err := deskkit.ProcessStart(pid)
			if gone {
				continue
			}
			if err != nil {
				start = ""
			}
			use.Strays = append(use.Strays, ScratchUser{PID: pid, Program: all[pid].comm, Start: start})
		}
		use.Hidden = len(hidden)
	}
	for _, users := range use.Users {
		sort.Slice(users, func(i, j int) bool { return users[i].PID < users[j].PID })
	}
	return use, nil
}

// listingWait is how long a cancelled listing command may still hold its output open.
const listingWait = 2 * time.Second

// processArguments is every process's command line, which the system shows of all.
func processArguments(ctx context.Context) (map[int]string, error) {
	cmd := exec.CommandContext(ctx, "ps", "-axww", "-o", "pid=,args=")
	cmd.WaitDelay = listingWait
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("cannot list process arguments: %w", err)
	}
	args := map[int]string{}
	for line := range strings.Lines(string(out)) {
		pid, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		if n, err := strconv.Atoi(pid); err == nil {
			args[n] = rest
		}
	}
	return args, nil
}

// hiddenStrays names the hidden processes that nothing ties to something else that lives.
// Such a process may be what a dead desk left behind. Ties are evidence, not guesses:
//
//   - a live parent or ancestor that can be seen, on a system where an orphan always goes to
//     pid 1 (parents). Elsewhere any process may have adopted it, so the ancestor
//     must also share its session, as a login or terminal does with what it started;
//   - launchd started it, or it is one of the system's own services.
func hiddenStrays(all map[int]process, hidden map[int]bool, parents bool, session func(int) int, jobs func() map[int]bool) []int {
	var out []int
	var managed map[int]bool
	for pid := range hidden {
		tied, top := false, pid
		for up, steps := all[pid].parent, 0; up > 1 && steps <= len(all) && !tied; steps++ {
			a, ok := all[up]
			if !ok {
				break // it has gone since the listing began
			}
			if !hidden[up] {
				own := session(pid)
				tied = parents || own > 0 && own == session(up)
			}
			top, up = up, a.parent
		}
		if comm := all[pid].comm; strings.HasPrefix(comm, "/System/") || strings.HasPrefix(comm, "/usr/libexec/") {
			tied = true
		}
		if tied {
			continue
		}
		if parents && managed == nil {
			if managed = jobs(); managed == nil {
				managed = map[int]bool{}
			}
		}
		if !managed[top] {
			out = append(out, pid)
		}
	}
	sort.Ints(out)
	return out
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

// parseLsof reads `lsof -F pfn`. A process whose working directory lsof names was read;
// one it lists without, or leaves out, was not.
func parseLsof(out string) map[int]fileUse {
	files := map[int]fileUse{}
	pid, fd := 0, ""
	for line := range strings.Lines(out) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" {
			continue
		}
		switch value := line[1:]; line[0] {
		case 'p':
			pid, _ = strconv.Atoi(value)
			fd = ""
		case 'f':
			fd = value
		case 'n':
			u := files[pid]
			u.ids = append(u.ids, pathIDs(value)...)
			if strings.HasPrefix(value, "/") && (fd == "cwd" || fd != "" && fd[0] >= '0' && fd[0] <= '9') {
				u.paths = append(u.paths, value)
			}
			u.read = u.read || fd == "cwd" && strings.HasPrefix(value, "/")
			files[pid] = u
		}
	}
	return files
}

// StartedBefore reports that start identity a is earlier than b, both of this boot. An
// identity that is empty or of another form is before nothing.
func StartedBefore(a, b string) bool {
	as, au, okA := splitStart(a)
	bs, bu, okB := splitStart(b)
	return okA && okB && strings.Contains(a, ".") == strings.Contains(b, ".") && (as < bs || as == bs && au < bu)
}

func splitStart(start string) (whole, part int64, ok bool) {
	head, tail, dotted := strings.Cut(start, ".")
	whole, err := strconv.ParseInt(head, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	if dotted {
		if part, err = strconv.ParseInt(tail, 10, 64); err != nil {
			return 0, 0, false
		}
	}
	return whole, part, true
}

// WallStart reads a macOS start identity ("seconds.microseconds" since the epoch, set by
// the kernel when the process began) as a time. A Linux identity is ticks since boot and
// is not one.
func WallStart(start string) (time.Time, error) {
	s, u, ok := splitStart(start)
	if !ok || !strings.Contains(start, ".") {
		return time.Time{}, fmt.Errorf("start identity %q is not a wall-clock time", start)
	}
	return time.Unix(s, u*1000), nil
}
