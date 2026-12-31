package cellstop

import (
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// A desk's strays are the processes it started that left its process group and outlived it: a
// setsid'd polling loop, a daemon, a test's tmux server. The group kill at the desk's end does not
// reach them. This file decides, over one process table, which of them are provably that desk
// run's own and which of those must be left alone. It signals nothing and reads nothing, so every
// rule can be tested on any platform.
//
// Proof is one of two things, never a path or a command line:
//   - the process carries the run's scratch id, a nonce made for this one run, in its environment
//     (carriesRun); or
//   - the live supervisor watched the process descend from the desk's child, and the same pid
//     still has the same kernel start time (Watch). macOS withholds the environment of its own
//     binaries (/bin/bash, /bin/sleep), and a program can clear its environment, so the nonce
//     alone misses those.
//
// Names and arguments are read only to leave more running, never to stop something.

const (
	EnvScratchID = "ASSAY_SCRATCH_ID"
	// EnvScratchParent lists the scratch ids a nested managed task (`cellctl scratch run` inside a
	// desk) runs under, colon-separated. The task has its own id and lease; when its own
	// supervisor is gone, what it left belongs to the desk above it.
	EnvScratchParent = "ASSAY_SCRATCH_PARENT"
	// EnvOutlivesDesk marks a process that is meant to outlive the desk it was started from.
	// cellctl sets it for everything it starts from inside a desk (a cockpit's tmux server or
	// window, the comms service); a person or an agent may set it on a helper of their own.
	EnvOutlivesDesk = "ASSAY_OUTLIVES_DESK"
)

// carriesRun reports that an environment came from the run named nonce: by its id, by a nested
// task's list of the ids above it, or by a TMPDIR inside the run's own work directory, which the
// launch sets and whose path holds the id. The last is what is left when a test script empties its
// environment but keeps its temporary files where it was told to.
func carriesRun(env map[string]string, nonce string) bool {
	if nonce == "" {
		return false
	}
	return env[EnvScratchID] == nonce || slices.Contains(strings.Split(env[EnvScratchParent], ":"), nonce) ||
		env[EnvScratchID] == "" && slices.Contains(strings.Split(env["TMPDIR"], "/"), nonce)
}

// row is one process as the kernel's table lists it. start has deskkit.ProcessStart's format.
type row struct {
	pid, parent, group, uid int
	start, name             string
	zombie                  bool
}

// facts is what a stray decision reads about one process beyond its row.
type facts struct {
	env     map[string]string
	envRead bool // false: the environment is withheld, which is not an empty environment
	args    []string
}

// Seen is one process the supervisor watched descend from the desk's child. Its pid and start time
// together name it for as long as this system is up.
type Seen struct {
	PID   int    `json:"pid"`
	Start string `json:"start"`
	// Launched: it came through a cellctl process, which may have started it to outlive the desk.
	Launched bool `json:"launched,omitempty"`
	since    time.Time
}

// Left is a process that is provably the run's and was not stopped, and why.
type Left struct {
	PID  int
	Name string
	Why  string
	// transient: the reason is another process that may be gone in a moment.
	transient bool
	// shared: a helper other programs of this user rely on. It holds none of the desk's scratch.
	shared bool
}

// Holds reports that the process may still use the desk's scratch.
func (l Left) Holds() bool { return !l.shared }

// trace follows a desk's descendants from table to table. It is pure: tables go in, proof comes out.
type trace struct {
	seen map[int]Seen
	// leaders are the process groups led by a seen process in the last table, so that a loop whose
	// shell has just exited is still recognised by the group it was started in.
	leaders  map[int]bool
	launched map[int]bool // groups that held a cellctl process
	last     time.Time
}

// groupGap bounds the time between two tables across which a group id is trusted after its leader
// exited. The id cannot be reused while the group has a member, and a pid cannot come round again
// in so short a time.
var groupGap = 2 * watchEvery

func newTrace(pid int, start string) *trace {
	return &trace{seen: map[int]Seen{pid: {PID: pid, Start: start}}, leaders: map[int]bool{}, launched: map[int]bool{}}
}

// observe adds every process of table that descends from a seen one, and drops the seen that are
// gone. still re-reads a parent's start time after the table was taken: a parent that is still the
// same process was so the whole time, so its child's parent pid named it.
func (t *trace) observe(table map[int]row, now time.Time, still func(pid int, start string) bool) {
	for pid, s := range t.seen {
		if r, ok := table[pid]; !ok || r.start != s.Start {
			delete(t.seen, pid)
		}
	}
	recent := !t.last.IsZero() && now.Sub(t.last) <= groupGap
	checked := map[int]bool{}
	adopt := func(r row, launched bool) {
		t.seen[r.pid] = Seen{PID: r.pid, Start: r.start, Launched: launched || isCellctl(r.name), since: now}
	}
	for changed := true; changed; {
		changed = false
		for pid, r := range table {
			if _, ok := t.seen[pid]; ok || pid <= 1 {
				continue
			}
			if p, ok := t.seen[r.parent]; ok {
				same, done := checked[p.PID]
				if !done {
					same = still(p.PID, p.Start)
					checked[p.PID] = same
				}
				if same {
					adopt(r, p.Launched)
					changed = true
					continue
				}
			}
			if recent && t.leaders[r.group] {
				adopt(r, t.launched[r.group])
				changed = true
			}
		}
	}
	leaders := map[int]bool{}
	for pid, s := range t.seen {
		r := table[pid]
		if isCellctl(r.name) && !s.Launched {
			s.Launched = true
			t.seen[pid] = s
		}
		if s.Launched {
			t.launched[r.group] = true
		}
		if r.group == pid {
			leaders[pid] = true
		}
	}
	for g := range t.launched {
		if !leaders[g] {
			delete(t.launched, g)
		}
	}
	t.leaders, t.last = leaders, now
}

func isCellctl(name string) bool { return filepath.Base(name) == "cellctl" }
func isTmux(name string) bool    { return name == "tmux" || strings.HasPrefix(name, "tmux: ") }

// scene is everything one decision reads.
type scene struct {
	nonce   string
	table   map[int]row
	facts   map[int]facts
	seen    map[int]Seen
	self    int
	uid     int
	protect []int // live lease holders
	// used are the tmux sockets some process that is not this run's was seen to use; "" is one
	// that could not be read. defaultSocket is the user's shared tmux server.
	used          map[string]bool
	defaultSocket string
}

// decide returns the processes to stop, hosts before what they host, and those left running. It
// refuses to decide when a parent chain it must follow is incomplete.
func (s scene) decide() (stop []row, left []Left, ok bool) {
	above := map[int]bool{}
	for pid, n := s.self, 0; pid > 0 && !above[pid] && n <= len(s.table); n++ {
		above[pid] = true
		pid = s.table[pid].parent
	}
	children := map[int][]int{}
	for pid, r := range s.table {
		children[r.parent] = append(children[r.parent], pid)
	}
	// down visits pid and everything beneath it, stopping where visit says no.
	down := func(pid int, visit func(int) bool) {
		been := map[int]bool{}
		for todo := []int{pid}; len(todo) > 0; {
			p := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if been[p] || !visit(p) {
				continue
			}
			been[p] = true
			todo = append(todo, children[p]...)
		}
	}

	proven := map[int]bool{}
	other := map[int]bool{} // carries another run's scratch id
	for pid := range s.table {
		f := s.facts[pid]
		id := f.env[EnvScratchID]
		other[pid] = f.envRead && id != "" && !carriesRun(f.env, s.nonce)
	}
	mine := func(pid int) bool {
		r, f := s.table[pid], s.facts[pid]
		if r.zombie || pid <= 1 || above[pid] || r.uid != s.uid || other[pid] {
			return false
		}
		if seen, ok := s.seen[pid]; ok && seen.Start == r.start {
			return true
		}
		return carriesRun(f.env, s.nonce)
	}
	for pid := range s.table {
		if proven[pid] || !mine(pid) {
			continue
		}
		down(pid, func(c int) bool {
			r := s.table[c]
			if proven[c] || r.zombie || above[c] || r.uid != s.uid || other[c] {
				return false
			}
			proven[c] = true
			return true
		})
	}

	// Started to outlive the desk: it and everything beneath it is not the desk's to stop, and
	// nothing needs saying.
	handed := map[int]bool{}
	for pid := range s.table {
		if s.facts[pid].env[EnvOutlivesDesk] != "" {
			down(pid, func(c int) bool { n := !handed[c]; handed[c] = true; return n })
		}
	}

	keep := map[int]Left{}
	hold := func(pid int, l Left) { // pid and everything it hosts
		down(pid, func(c int) bool {
			if _, held := keep[c]; held {
				return false
			}
			if proven[c] {
				l.PID, l.Name = c, s.table[c].name
				keep[c] = l
			}
			return true
		})
	}
	// Something live sits on it: hold everything from there up to the topmost proven process, and
	// all that is hosted beside it.
	live := func(pid int, why string) bool {
		top := 0
		for p, n := pid, 0; p > 1; n++ {
			r, listed := s.table[p]
			if !listed || n > len(s.table) {
				return false
			}
			if proven[p] {
				top = p
			}
			p = r.parent
		}
		if top != 0 {
			hold(top, Left{Why: why, transient: true})
		}
		return true
	}
	for _, pid := range s.protect {
		if _, listed := s.table[pid]; listed && pid != s.self && !live(pid, "a live desk or service runs in it") {
			return nil, nil, false
		}
	}
	for pid, r := range s.table {
		if r.zombie || pid == s.self {
			continue
		}
		why := ""
		switch {
		case isCellctl(r.name):
			why = "cellctl process " + strconv.Itoa(pid) + " runs in it"
		case other[pid]:
			why = "process " + strconv.Itoa(pid) + " of another desk or task runs in it"
		case r.uid != s.uid:
			why = "process " + strconv.Itoa(pid) + " of another user runs in it"
		case handed[pid] && proven[r.parent] && !handed[r.parent]:
			why = "process " + strconv.Itoa(pid) + " was started in it to outlive the desk"
		default:
			continue
		}
		if !live(pid, why) {
			return nil, nil, false
		}
	}
	for pid, r := range s.table {
		if !proven[pid] {
			// A window of a terminal server that is not this run's: someone may be looking at it.
			if !r.zombie && !above[pid] && (isTmux(r.name) || terminalHosts[r.name]) {
				hold(pid, Left{Why: "it runs in a terminal server the desk did not start"})
			}
			continue
		}
		f := s.facts[pid]
		switch {
		case terminalHosts[r.name]:
			hold(pid, Left{Why: "it hosts terminals, and whether someone uses them cannot be checked"})
		case isTmux(r.name):
			if why := s.tmuxInUse(f); why != "" {
				hold(pid, Left{Why: why})
			}
		case sharedHelper(r.name, f.args):
			hold(pid, Left{Why: "it is a helper other programs may be using", shared: true})
		case !f.envRead && s.seen[pid].Launched:
			hold(pid, Left{Why: "cellctl started it, and whether it should outlive the desk cannot be read"})
		}
	}

	depth := func(pid int) (n int) {
		for p := s.table[pid].parent; p > 1 && n <= len(s.table); p = s.table[p].parent {
			n++
		}
		return n
	}
	for pid := range proven {
		if handed[pid] {
			continue
		}
		if l, held := keep[pid]; held {
			left = append(left, l)
		} else {
			stop = append(stop, s.table[pid])
		}
	}
	sort.Slice(stop, func(i, j int) bool {
		if a, b := depth(stop[i].pid), depth(stop[j].pid); a != b {
			return a < b
		}
		return stop[i].pid < stop[j].pid
	})
	sort.Slice(left, func(i, j int) bool { return left[i].PID < left[j].PID })
	return stop, left, true
}

// terminalHosts keep a person's terminals alive after they detach. tmux is judged separately.
var terminalHosts = map[string]bool{
	"screen": true, "SCREEN": true, "zellij": true, "herdr": true, "orca": true, "dtach": true,
	"abduco": true, "mosh-server": true, "ttyd": true, "wezterm-mux-ser": true, "wezterm-mux-serv": true,
}

// tmuxInUse says why a tmux process of this run must be left, or "". A server on a socket of its
// own that only this run ever talked to has nobody else in it.
func (s scene) tmuxInUse(f facts) string {
	socket := tmuxSocket(f, s.uid)
	switch {
	case socket == "":
		return "whether someone uses this tmux server cannot be checked"
	case socket == s.defaultSocket:
		return "it is your default tmux server, which other programs share"
	case s.used[socket]:
		return "something other than the desk has used this tmux server"
	case s.used[""]:
		return "a tmux process outside the desk may be using this server"
	}
	return ""
}

// tmuxSocket is the socket a tmux process was started for, or "" when that cannot be told.
func tmuxSocket(f facts, uid int) string {
	if len(f.args) == 0 || !f.envRead {
		return ""
	}
	name, path := "", ""
	args := f.args[1:]
	for len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-' {
		flags := args[0][1:]
		args = args[1:]
		for i := 0; i < len(flags); i++ {
			if !strings.ContainsRune("cfLST", rune(flags[i])) {
				continue
			}
			value := flags[i+1:]
			if value == "" && len(args) > 0 {
				value, args = args[0], args[1:]
			}
			switch flags[i] {
			case 'L':
				name = value
			case 'S':
				path = value
			}
			break
		}
	}
	if path == "" && name == "" {
		path, _, _ = strings.Cut(f.env["TMUX"], ",")
	}
	if path != "" {
		if !filepath.IsAbs(path) {
			return ""
		}
		return plainPath(path)
	}
	if name == "" {
		name = "default"
	}
	dir := f.env["TMUX_TMPDIR"]
	if dir == "" {
		dir = "/tmp"
	}
	return plainPath(filepath.Join(dir, "tmux-"+strconv.Itoa(uid), name))
}

// plainPath gives macOS's /tmp and /var one spelling: tmux resolves them to /private/... in TMUX.
func plainPath(p string) string {
	p = filepath.Clean(p)
	if short := strings.TrimPrefix(p, "/private"); strings.HasPrefix(short, "/tmp/") || strings.HasPrefix(short, "/var/") {
		return short
	}
	return p
}

// sharedHelper names the background helpers a desk may be the first to need but that serve every
// program of the user from then on. Stopping one would lock keys or end someone else's work.
func sharedHelper(name string, args []string) bool {
	switch name {
	case "gpg-agent", "keyboxd", "dirmngr", "scdaemon", "ssh-agent", "watchman", "colima", "limactl":
		return true
	}
	if name == "ssh" {
		return len(args) > 0 && strings.HasSuffix(strings.TrimSpace(strings.Join(args, " ")), "[mux]")
	}
	if name == "git" || strings.HasPrefix(name, "git-") {
		for _, a := range args {
			switch filepath.Base(a) {
			case "maintenance", "gc", "fsmonitor--daemon", "credential-cache--daemon",
				"git-credential-cache--daemon", "git-maintenance", "git-gc":
				return true
			}
		}
	}
	// "<program> daemon ..." is how a program says it is a service of its own (a harness's
	// background-session daemon hosts the user's other sessions).
	return len(args) > 1 && args[1] == "daemon"
}

// parseProcargs2 splits macOS's kern.procargs2: the argument count, the executable, padding, the
// arguments, then the environment. env is empty when the kernel withheld it.
func parseProcargs2(b []byte, order func([]byte) uint32) (args, env []string, ok bool) {
	if len(b) < 4 {
		return nil, nil, false
	}
	argc := int(order(b[:4]))
	_, rest, found := strings.Cut(string(b[4:]), "\x00")
	if !found {
		return nil, nil, false
	}
	fields := strings.Split(strings.TrimLeft(rest, "\x00"), "\x00")
	if argc < 0 || argc >= len(fields) {
		return nil, nil, false
	}
	return fields[:argc], fields[argc:], true
}
