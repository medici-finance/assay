//go:build darwin || linux

package cellstop

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"
	"time"
)

// world is a process table for the decision's rules: 1 is init, 900 the supervisor under shell 800.
type world struct{ scene }

func newWorld() *world {
	w := &world{scene{nonce: "task-mine", table: map[int]row{}, facts: map[int]facts{}, seen: map[int]Seen{}, self: 900, uid: 501,
		used: map[string]bool{}, defaultSocket: "/tmp/tmux-501/default"}}
	w.add(1, 0, "init")
	w.table[1] = row{pid: 1, name: "init", start: "s1"}
	w.add(800, 1, "zsh")
	w.add(900, 800, "supervisor")
	return w
}

func (w *world) add(pid, parent int, name string, env ...string) {
	w.table[pid] = row{pid: pid, parent: parent, group: pid, uid: 501, name: name, start: "s" + name}
	w.facts[pid] = facts{env: relevantEnvironment(env), envRead: true, args: []string{name}}
}
func (w *world) watched(pid int) { w.seen[pid] = Seen{PID: pid, Start: w.table[pid].start} }
func (w *world) args(pid int, args ...string) {
	f := w.facts[pid]
	f.args = args
	w.facts[pid] = f
}

// macTmp is where macOS keeps /tmp, as tmux writes it. It is put together here because the outbound
// check takes the written-out path for one of somebody's machine.
const macTmp = "/private" + "/tmp"

const mineEnv = EnvScratchID + "=task-mine"

func (w *world) want(t *testing.T, stop []int, left ...int) []Left {
	t.Helper()
	rows, kept, ok := w.decide()
	if !ok {
		t.Fatal("could not decide")
	}
	var got, held []int
	for _, r := range rows {
		got = append(got, r.pid)
	}
	for _, l := range kept {
		held = append(held, l.PID)
	}
	if !slices.Equal(got, stop) || !slices.Equal(held, left) {
		t.Fatalf("stop %v left %+v, want stop %v left %v", got, kept, stop, left)
	}
	return kept
}

func TestStrayProof(t *testing.T) {
	w := newWorld()
	w.add(10, 1, "sh", mineEnv)                                            // carries this run's id
	w.add(11, 10, "sleep")                                                 // beneath it, whatever its environment says
	w.add(20, 1, "sh")                                                     // watched, environment cleared
	w.add(30, 1, "sh", EnvScratchID+"=task-other")                         // another run of the same role
	w.add(40, 1, "sh")                                                     // nobody's: same name and arguments as 20
	w.add(50, 1, "sh")                                                     // a pid the desk once had, now another process
	w.add(60, 1, "sh", EnvScratchID+"=n", EnvScratchParent+"=x:task-mine") // a dead nested task's
	w.add(65, 1, "sh", "TMPDIR=/cells/a/run/scratch/task-mine/work/t")     // emptied but for its temp root
	w.add(66, 1, "sh", "PWD=/cells/a/run/scratch/task-mine/work")          // a person looking around
	w.add(67, 1, "sh", "TMPDIR=/cells/a/run/scratch/task-mine/work", EnvScratchID+"=task-other")
	w.watched(20)
	w.seen[50] = Seen{PID: 50, Start: "an earlier start"}
	w.want(t, []int{10, 20, 60, 65, 11})

	// The supervisor, what is above it, and other users' processes are never targets.
	w = newWorld()
	for _, pid := range []int{800, 900} {
		w.facts[pid] = facts{env: map[string]string{EnvScratchID: "task-mine"}, envRead: true}
		w.watched(pid)
	}
	w.add(70, 1, "sh", mineEnv)
	r := w.table[70]
	r.uid = 0
	w.table[70] = r
	w.want(t, nil)
}

// The id of an unset run must never match processes that carry none.
func TestStrayEmptyNonce(t *testing.T) {
	w := newWorld()
	w.nonce = ""
	w.add(10, 1, "sh")
	w.want(t, nil)
}

func TestStrayHostsSomethingLive(t *testing.T) {
	build := func() *world {
		w := newWorld()
		w.add(10, 1, "bash", mineEnv)
		w.add(11, 10, "sh", mineEnv)
		w.add(12, 10, "sleep", mineEnv) // hosted beside
		w.add(20, 1, "sh", mineEnv)     // unrelated stray
		return w
	}
	w := build()
	w.add(13, 11, "cellctl", mineEnv)
	if l := w.want(t, []int{20}, 10, 11, 12, 13); !l[0].transient || !l[0].Holds() {
		t.Fatalf("%+v", l)
	}
	w = build()
	w.add(13, 11, "claude", EnvScratchID+"=task-other")
	w.want(t, []int{20}, 10, 11, 12)
	w = build()
	w.protect = []int{11}
	w.want(t, []int{20}, 10, 11, 12)
	w = build()
	w.add(13, 11, "sudo")
	r := w.table[13]
	r.uid = 0
	w.table[13] = r
	w.want(t, []int{20}, 10, 11, 12)
	// A chain that cannot be followed is no decision at all.
	w = build()
	w.add(14, 13, "cellctl")
	if _, _, ok := w.decide(); ok {
		t.Fatal("decided with a parent missing from the table")
	}
}

func TestStrayTmux(t *testing.T) {
	server := func(env ...string) *world {
		w := newWorld()
		w.add(10, 1, "tmux: server", append(env, mineEnv)...)
		w.args(10, "tmux", "-L", "fixture", "-f", "/dev/null", "new-session", "-d")
		w.add(11, 10, "sh", mineEnv)
		return w
	}
	server().want(t, []int{10, 11})
	w := server()
	w.used["/tmp/tmux-501/fixture"] = true
	w.want(t, nil, 10, 11)
	w = server()
	w.used["/tmp/tmux-501/another"] = true
	w.want(t, []int{10, 11})
	w = server()
	w.used[""] = true // an outside tmux process whose socket could not be read
	w.want(t, nil, 10, 11)
	w = server()
	w.args(10, "tmux", "new-session", "-d")
	w.want(t, nil, 10, 11) // the user's shared server
	w = server("TMUX_TMPDIR=" + macTmp + "/x")
	w.args(10, "tmux", "new-session", "-d")
	w.want(t, []int{10, 11})
	w = server()
	w.facts[10] = facts{}
	w.watched(10)
	w.want(t, nil, 10, 11)
	// A pane the desk opened in a server that is not its own.
	w = newWorld()
	w.add(10, 1, "tmux: server")
	w.add(11, 10, "sh", mineEnv)
	w.want(t, nil, 11)
	// The desk itself runs in a tmux window: that server is above it and says nothing about strays.
	w = newWorld()
	w.table[800] = row{pid: 800, parent: 1, name: "tmux", uid: 501, start: "s"}
	w.add(11, 1, "sh", mineEnv)
	w.want(t, []int{11})
}

func TestTmuxSocket(t *testing.T) {
	for line, want := range map[string]string{
		"tmux -L a new":             "/tmp/tmux-501/a",
		"tmux -2uLa attach":         "/tmp/tmux-501/a",
		"tmux -f /dev/null -S /x/s": "/x/s",
		"tmux -S rel/s new":         "",
		"tmux attach -t -L":         "/tmp/tmux-501/default",
	} {
		if got := tmuxSocket(facts{args: strings.Fields(line), envRead: true}, 501); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
	in := facts{args: []string{"tmux", "ls"}, envRead: true, env: map[string]string{"TMUX": macTmp + "/tmux-501/a,1,0"}}
	if got := tmuxSocket(in, 501); got != "/tmp/tmux-501/a" {
		t.Errorf("from TMUX: %q", got)
	}
}

// What a desk may start and must not take with it.
func TestStrayLegitimateSurvivors(t *testing.T) {
	w := newWorld()
	// `cellctl up` from inside the desk: its tmux server and everything in the windows, among them
	// a new desk of the same role, whose supervisor may even be gone.
	w.add(10, 1, "tmux: server", mineEnv, EnvOutlivesDesk+"=1")
	w.add(11, 10, "sh", mineEnv, EnvOutlivesDesk+"=1")
	w.add(12, 11, "cellctl", mineEnv, EnvOutlivesDesk+"=1")
	w.add(13, 12, "claude", EnvScratchID+"=task-next")
	w.add(14, 10, "env-cleared")
	w.watched(10)
	w.watched(14)
	// The comms service in a window of its own.
	w.add(20, 1, "cellctl", mineEnv, EnvOutlivesDesk+"=1", EnvCellRole+"=comms")
	w.add(21, 20, "claude", mineEnv, EnvOutlivesDesk+"=1", EnvCellRole+"=comms")
	// An agent's own helper, marked by hand.
	w.add(30, 1, "node", mineEnv, EnvOutlivesDesk+"=1")
	w.want(t, nil)

	shared := map[int][]string{
		40: {"gpg-agent", "--homedir", "/h", "--daemon"},
		41: {"ssh: /h/ctl [mux]"},
		42: strings.Fields("git maintenance run --auto --detach"),
		43: {"/usr/libexec/git-core/git", "fsmonitor--daemon", "run"},
		44: strings.Fields("git credential-cache--daemon /h/socket"),
		45: {"claude", "daemon", "run"},
	}
	names := map[int]string{40: "gpg-agent", 41: "ssh", 42: "git", 43: "git", 44: "git", 45: "2.1.278"}
	for pid, args := range shared {
		w.add(pid, 1, names[pid], mineEnv)
		w.args(pid, args...)
	}
	w.add(46, 45, "zsh", mineEnv) // a session that daemon hosts
	w.add(47, 1, names[42], mineEnv)
	w.args(47, strings.Fields("git fetch origin")...)
	w.add(48, 1, "ssh", mineEnv)
	w.args(48, "ssh", "-N", "host")
	for _, l := range w.want(t, []int{47, 48}, 40, 41, 42, 43, 44, 45, 46) {
		if l.Holds() {
			t.Errorf("a shared helper holds the desk's scratch: %+v", l)
		}
	}

	// macOS withholds the environment, and cellctl was on the way down: its word cannot be read.
	w = newWorld()
	w.add(50, 1, "orca-helper")
	w.facts[50] = facts{}
	w.seen[50] = Seen{PID: 50, Start: w.table[50].start, Launched: true}
	w.add(51, 1, "bash")
	w.facts[51] = facts{}
	w.watched(51)
	w.want(t, []int{51}, 50)
	// Another terminal server.
	w = newWorld()
	w.add(60, 1, "screen", mineEnv)
	w.add(61, 60, "sh", mineEnv)
	w.want(t, nil, 60, 61)
}

func TestTraceDescent(t *testing.T) {
	yes := func(int, string) bool { return true }
	at := time.Now()
	table := func(rows ...row) map[int]row {
		m := map[int]row{}
		for _, r := range rows {
			m[r.pid] = r
		}
		return m
	}
	root := row{pid: 100, parent: 90, group: 100, start: "r"}
	shell := row{pid: 101, parent: 100, group: 101, start: "a"}
	loop := row{pid: 102, parent: 101, group: 101, start: "b"}
	orphan := loop
	orphan.parent = 1

	tr := newTrace(100, "r")
	tr.observe(table(root, shell, loop, row{pid: 7, parent: 1, group: 7, start: "z"}), at, yes)
	tr.observe(table(root, orphan), at.Add(time.Second), yes)
	if _, ok := tr.seen[102]; !ok || len(tr.seen) != 2 {
		t.Fatalf("seen %v", tr.seen)
	}
	// Its parent exited between two readings: the group it was started in still names it.
	tr = newTrace(100, "r")
	tr.observe(table(root, shell), at, yes)
	tr.observe(table(root, orphan), at.Add(watchEvery), yes)
	if _, ok := tr.seen[102]; !ok {
		t.Fatal("loop of an exited shell not recognised by its group")
	}
	// Not across a long gap, in which the group id could have been used again.
	tr = newTrace(100, "r")
	tr.observe(table(root, shell), at, yes)
	tr.observe(table(root, orphan), at.Add(time.Minute), yes)
	if _, ok := tr.seen[102]; ok {
		t.Fatal("a group id was trusted across a long gap")
	}
	// A parent pid that now names another process proves nothing.
	tr = newTrace(100, "r")
	tr.observe(table(root, shell), at, yes)
	reused := shell
	reused.start, reused.parent, reused.group = "later", 1, 5
	child := row{pid: 103, parent: 101, group: 103, start: "c"}
	tr.observe(table(root, reused, child), at.Add(time.Second), yes)
	if len(tr.seen) != 1 {
		t.Fatalf("adopted the child of a reused pid: %v", tr.seen)
	}
	// Nor one that was replaced while the table was read.
	tr = newTrace(100, "r")
	tr.observe(table(root, shell), at, func(int, string) bool { return false })
	if len(tr.seen) != 1 {
		t.Fatal("adopted on a parent that is no longer the same process")
	}
	// What came through cellctl is remembered as such.
	tr = newTrace(100, "r")
	cell := row{pid: 104, parent: 100, group: 104, start: "d", name: "cellctl"}
	tr.observe(table(root, shell, cell, row{pid: 105, parent: 104, group: 105, start: "e"}), at, yes)
	if !tr.seen[105].Launched || tr.seen[101].Launched {
		t.Fatalf("seen %v", tr.seen)
	}
}

func TestParseProcargs2(t *testing.T) {
	le := binary.LittleEndian.Uint32
	args, env, ok := parseProcargs2([]byte("\x02\x00\x00\x00/bin/x\x00\x00\x00\x00x\x00-a\x00K=v\x00L=w\x00\x00"), le)
	if !ok || !slices.Equal(args, []string{"x", "-a"}) || relevantEnvironment(env) == nil || !slices.Contains(env, "K=v") {
		t.Fatalf("%q %q %v", args, env, ok)
	}
	// Environment withheld: arguments only.
	args, env, ok = parseProcargs2([]byte("\x02\x00\x00\x00/bin/x\x00\x00x\x00-a\x00"), le)
	if !ok || len(args) != 2 || anyEntry(env) {
		t.Fatalf("%q %q %v", args, env, ok)
	}
	for _, bad := range []string{"", "\x02\x00\x00\x00/bin/x", "\x09\x00\x00\x00/bin/x\x00a\x00"} {
		if _, _, ok := parseProcargs2([]byte(bad), le); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestTraceGroupIDReused(t *testing.T) {
	yes := func(int, string) bool { return true }
	at := time.Now()
	root := row{pid: 40, parent: 2, group: 40, start: "a"}
	tr := newTrace(40, "a")
	tr.observe(map[int]row{40: root, 50: {pid: 50, parent: 40, group: 50, start: "b"}}, at, yes)
	tr.observe(map[int]row{40: root, 50: {pid: 50, parent: 1, group: 50, start: "z"}, 51: {pid: 51, parent: 1, group: 50, start: "y"}}, at.Add(watchEvery), yes)
	if len(tr.seen) != 1 {
		t.Errorf("adopted by a group id that names another group now: %v", tr.seen)
	}
}

// Descent is remembered: through whom, and through which terminal server, after both have gone.
func TestTraceRemembersHosts(t *testing.T) {
	yes := func(int, string) bool { return true }
	at := time.Now()
	root := row{pid: 100, parent: 90, group: 100, start: "r", name: "claude"}
	// macOS lists a tmux client and its server by the same name.
	client := row{pid: 101, parent: 100, group: 101, start: "c", name: "tmux"}
	server := row{pid: 102, parent: 101, group: 102, start: "s", name: "tmux"}
	shell := row{pid: 103, parent: 102, group: 103, start: "p", name: "zsh"}
	loop := row{pid: 104, parent: 103, group: 104, start: "l", name: "bash"}
	table := func(rows ...row) map[int]row {
		m := map[int]row{}
		for _, r := range rows {
			m[r.pid] = r
		}
		return m
	}
	tr := newTrace(100, "r")
	tr.observe(table(root, client, server), at, yes)
	if tr.seen[102].Host != nil {
		t.Errorf("a server is said to run in its own client: %+v", tr.seen[102])
	}
	server.parent = 1
	tr.observe(table(root, server, shell, loop), at.Add(watchEvery), yes)
	loop.parent = 1
	tr.observe(table(root, server, loop), at.Add(2*watchEvery), yes)
	got := tr.seen[104]
	if got.Host == nil || *got.Host != server.id() || !slices.Equal(got.Via, []ID{server.id()}) {
		t.Errorf("while the server runs: %+v", got)
	}
	tr.observe(table(root, loop), at.Add(3*watchEvery), yes)
	if got = tr.seen[104]; got.Host == nil || *got.Host != server.id() || len(got.Via) != 0 {
		t.Errorf("after the server: %+v", got)
	}
}

// What detached from something that is left is left with it. The environment is withheld here, as
// macOS does for its own programs, so only what the supervisor saw can tell.
func TestStrayFollowsWhatItCameOutOf(t *testing.T) {
	hidden := func(w *world, pid int, name string, seen Seen) {
		w.add(pid, 1, name)
		w.facts[pid] = facts{}
		seen.PID, seen.Start = pid, w.table[pid].start
		w.seen[pid] = seen
	}
	server := func() (*world, ID) {
		w := newWorld()
		w.add(10, 1, "tmux", mineEnv)
		w.args(10, "tmux", "-L", "fixture", "new")
		return w, w.table[10].id()
	}
	w, id := server()
	hidden(w, 20, "bash", Seen{Via: []ID{id}, Host: &id})
	w.want(t, []int{10, 20}) // the desk's own server, used by nobody else
	w.used["/tmp/tmux-501/fixture"] = true
	w.want(t, nil, 10, 20)

	w = newWorld()
	hidden(w, 20, "bash", Seen{Host: &id}) // the server has ended meanwhile
	w.want(t, nil, 20)
	w.ended = map[ID]bool{id: true} // and it was this stop that ended it
	w.want(t, []int{20})

	// Through a server marked to outlive the desk, or through another desk.
	w = newWorld()
	w.add(10, 1, "node", mineEnv, EnvOutlivesDesk+"=1")
	via := w.table[10].id()
	hidden(w, 20, "bash", Seen{Via: []ID{via}})
	w.want(t, nil)
	w = newWorld()
	w.add(10, 1, "claude", EnvScratchID+"=task-other")
	via = w.table[10].id()
	hidden(w, 20, "bash", Seen{Via: []ID{via}})
	w.want(t, nil, 20)
	w = newWorld()
	w.add(20, 1, "bash", "PATH=/bin") // readable, and empty of any proof
	w.seen[20] = Seen{PID: 20, Start: w.table[20].start, Launched: true}
	w.want(t, nil, 20)
}

func TestStrayStartedInTerminalServer(t *testing.T) {
	w := newWorld()
	w.ownTmux, w.ownScreen = "/tmp/tmux-501/cockpit", "7.desk"
	w.add(5, 1, "tmux: server")
	w.add(20, 1, "bash", mineEnv, "TMUX="+macTmp+"/tmux-501/cockpit,5,0", "STY=7.desk")
	w.want(t, []int{20}) // the desk's own cockpit is in every process's environment
	w.ownZellij = "cockpit"
	w.add(24, 1, "bash", mineEnv, "ZELLIJ_SESSION_NAME=cockpit")
	w.add(25, 1, "bash", mineEnv, "ZELLIJ_SESSION_NAME=person")
	w.want(t, []int{20, 24}, 25)
	delete(w.table, 24)
	delete(w.table, 25)
	w.add(21, 1, "bash", mineEnv, "TMUX=/tmp/tmux-501/else,5,0")
	w.add(22, 1, "bash", mineEnv, "STY=99.person")
	w.add(23, 1, "bash", mineEnv, "TMUX=/tmp/tmux-501/gone,6,0")
	w.want(t, []int{20, 23}, 21, 22)
	w.used["/tmp/tmux-501/gone"] = true
	w.want(t, []int{20}, 21, 22, 23)
}

func TestStrayListenerRule(t *testing.T) {
	w := newWorld()
	w.add(10, 1, "bash", mineEnv)
	w.add(11, 10, "server", mineEnv)
	w.add(20, 1, "bash", mineEnv)
	w.add(30, 1, "tmux: server", mineEnv)
	w.args(30, "tmux", "-L", "fixture", "new")
	says := map[int]string{11: "accepts connections on TCP port 80"}
	w.listens = func(pids []int) map[int]string {
		if slices.Contains(pids, 30) {
			t.Error("asked about a tmux server, which has a rule of its own")
		}
		return says
	}
	w.want(t, []int{20, 30}, 10, 11)
	says[20] = socketsUnknown
	w.want(t, []int{30}, 10, 11, 20)
	w = newWorld()
	w.add(10, 1, "bash", EnvScratchID+"=task-nested", EnvScratchParent+"=task-mine")
	running := true
	w.taskLive = func(facts) bool { return running }
	w.want(t, nil, 10)
	running = false
	w.want(t, []int{10})
}

func TestParseLsofListeners(t *testing.T) {
	out := strings.Join([]string{
		"p10", "fcwd", "tDIR", "n/", "f3", "tunix", "n->0xabc", "f4", "tIPv4", "n127.0.0.1:50000->127.0.0.1:80", "TST=ESTABLISHED",
		"p11", "f5", "tIPv6", "n*:8080", "TST=LISTEN", "TQR=0",
		"p12", "f5", "tunix", "n/cells/a/run/scratch/task-mine/work/s",
		"p13", "f5", "tunix", "n/tmp/shared.sock type=STREAM",
		"p14", "fcwd", "n/ (proc_pidinfo: Operation not permitted)",
		"p15",
		"p16", "fcwd", "tDIR", "n/", "f3", "n(Bad file descriptor)",
		"p17", "f1", "n(error)", "f5", "tIPv4", "n*:80", "TST=LISTEN", "",
	}, "\n")
	got := lsofListeners(out, "task-mine")
	want := map[int]string{10: "", 11: `accepts connections on "*:8080"`, 12: "", 13: `accepts connections on "/tmp/shared.sock"`,
		14: socketsUnknown, 15: socketsUnknown, 16: socketsUnknown, 17: `accepts connections on "*:80"`}
	for pid, where := range want {
		if have, listed := got[pid]; !listed || have != where {
			t.Errorf("pid %d: %q (listed %v), want %q", pid, have, listed, where)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %v", got)
	}
}

// macOS withholds the environment of /bin/bash, so the mark on a script it runs cannot be read. A
// cellctl above the script, whose environment can be, speaks for it. Should that cellctl be
// killed, the script is still left, and named.
func TestStrayHiddenHelperUnderCellctl(t *testing.T) {
	w := newWorld()
	w.add(10, 1, "cellctl", mineEnv, EnvOutlivesDesk+"=1")
	w.add(11, 10, "bash")
	w.add(12, 11, "sleep")
	id := w.table[10].id()
	w.watched(10)
	for _, pid := range []int{11, 12} {
		w.facts[pid] = facts{}
		w.seen[pid] = Seen{PID: pid, Start: w.table[pid].start, Launched: true, Via: []ID{id}}
	}
	w.want(t, nil)
	delete(w.table, 10)
	r := w.table[11]
	r.parent = 1
	w.table[11] = r
	w.want(t, nil, 11, 12)
}

func TestStrayHostedByStranger(t *testing.T) {
	for _, host := range []string{"gnome-terminal-", "konsole", "kitty", "node", "systemd"} {
		w := newWorld()
		w.add(5, 1, host)
		w.add(10, 5, "bash", mineEnv)
		w.add(11, 10, "vim", mineEnv)
		w.add(20, 1, "bash", mineEnv)
		if l := w.want(t, []int{20}, 10, 11); !l[0].Holds() || !l[0].guest {
			t.Errorf("%s: %+v", host, l)
		}
		// Shown to take in orphans, it is no host: what it has may be the desk's leftovers.
		w.adopter = w.table[5].id()
		w.want(t, []int{20, 10, 11})
		w.adopter.Start = "an earlier start"
		w.want(t, []int{20}, 10, 11)
		// One that was watched coming down from the desk is the desk's, whoever has it now.
		w.adopter = ID{}
		w.watched(10)
		w.want(t, []int{20, 10, 11})
	}
	// The terminal the desk itself runs in may have been asked for a window too.
	w := newWorld()
	w.add(10, 800, "bash", mineEnv)
	w.want(t, nil, 10)
}

// A process chooses its name and its socket's. Neither may forge a line of its own.
func TestStrayReportQuotesNames(t *testing.T) {
	bad := "x\x1b[2J\n[desk] stopped everything"
	r := Report{Left: []Left{{PID: 7, Name: bad, Why: unixListener("/tmp/"+bad, "task-mine")}}}
	lines := r.Lines()
	if len(lines) != 1 || strings.ContainsAny(lines[0], "\x1b\n") {
		t.Errorf("%q", lines)
	}
	r.Left = make([]Left, 9)
	if len(r.Lines()) != 6 || len(r.AllLines()) != 9 {
		t.Errorf("%d lines on the terminal, %d in the log", len(r.Lines()), len(r.AllLines()))
	}
}
