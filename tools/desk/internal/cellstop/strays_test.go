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
	w = server("TMUX_TMPDIR=/private/tmp/x")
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
	in := facts{args: []string{"tmux", "ls"}, envRead: true, env: map[string]string{"TMUX": "/private/tmp/tmux-501/a,1,0"}}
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
