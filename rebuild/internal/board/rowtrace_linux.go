//go:build amd64 || arm64

package board

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The recorder follows a row with ptrace: every process it starts stops at each system call, where the paths are read
// out of its memory. Whatever cannot be followed is put down as the reason why there is no read set.

const (
	canTrace    = true
	traceEvents = unix.PTRACE_O_TRACESYSGOOD | unix.PTRACE_O_TRACECLONE | unix.PTRACE_O_TRACEFORK |
		unix.PTRACE_O_TRACEVFORK | unix.PTRACE_O_TRACEEXEC | unix.PTRACE_O_EXITKILL
	newNamespace = unix.CLONE_NEWNS | unix.CLONE_NEWUTS | unix.CLONE_NEWIPC | unix.CLONE_NEWUSER | unix.CLONE_NEWPID |
		unix.CLONE_NEWNET | unix.CLONE_NEWCGROUP | unix.CLONE_NEWTIME
	waitOwnThread = 0x20000000 // __WNOTHREAD: another thread's children are not ours to wait for
	lostProcess   = "the tracer lost a process"
	otherSocket   = "a connect to a local socket no traced process listens on"
	otherProcess  = "a call reaching into another process ("
)

type tracedThread struct {
	pid, tid int
	exe      string
	running  bool
	call     *openCall // the call it is in
}

// openCall is a call between its entry and its exit, with the paths as they stood on entry; "" is no path.
type openCall struct {
	call
	args     [6]uint64
	from, to string
	existed  bool
	bound    string
}

type tracer struct {
	leader, before, execs int
	goTool                string
	threads               map[int]*tracedThread
	mu                    sync.Mutex // the threads are killed from outside at the deadline
	bound                 map[string]bool
	log                   accessLog
}

// traceCommand runs a command and follows it from its before-th exec on. A non-nil error means that nothing ran.
func traceCommand(ctx context.Context, cmd *exec.Cmd, before int, goTool string) (out []byte, exit int, log accessLog, err error) {
	done := make(chan struct{})
	go func() {
		// Only the thread that started a process may trace it.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)
		out, exit, log, err = traceHere(ctx, cmd, before, goTool)
	}()
	<-done
	return out, exit, log, err
}

func traceHere(ctx context.Context, from *exec.Cmd, before int, goTool string) (out []byte, exit int, log accessLog, err error) {
	read, write, err := os.Pipe()
	if err != nil {
		return nil, -1, log, err
	}
	defer read.Close()
	cmd := &exec.Cmd{Path: from.Path, Args: from.Args, Dir: from.Dir, Env: from.Env, Stdout: write, Stderr: write,
		SysProcAttr: &syscall.SysProcAttr{Setpgid: true, Ptrace: true}}
	err = cmd.Start()
	write.Close()
	if err != nil {
		return nil, -1, log, err
	}
	var said bytes.Buffer
	copied := make(chan struct{})
	go func() {
		io.Copy(&said, read)
		close(copied)
	}()
	t := &tracer{leader: cmd.Process.Pid, before: before, goTool: goTool, threads: map[int]*tracedThread{}, bound: map[string]bool{},
		log: accessLog{created: map[string]bool{}, pids: map[int]bool{}}}
	release := context.AfterFunc(ctx, t.kill)
	exit = t.follow()
	release()
	<-copied
	cmd.Process.Release()
	return said.Bytes(), exit, t.log, nil
}

func (t *tracer) kill() {
	syscall.Kill(-t.leader, syscall.SIGKILL)
	t.mu.Lock()
	defer t.mu.Unlock()
	for tid := range t.threads {
		syscall.Kill(tid, syscall.SIGKILL)
	}
}

func (t *tracer) recording() bool { return t.execs >= t.before }

func (t *tracer) deny(why string) {
	if t.log.denied == "" && t.recording() {
		t.log.denied = why
	}
}

func (t *tracer) drop(tid int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.threads, tid)
}

func (t *tracer) thread(tid int) *tracedThread {
	t.mu.Lock()
	defer t.mu.Unlock()
	th := t.threads[tid]
	if th == nil {
		th = &tracedThread{tid: tid, pid: tid, exe: procLink(tid, "exe")}
		if n, err := strconv.Atoi(procField(tid, "status", "Tgid:")); err == nil {
			th.pid = n
		}
		t.threads[tid] = th
	}
	t.log.pids[th.pid] = true
	return th
}

// follow serves the stops of every thread until none is left. exit is the leader's, -1 when a signal ended it.
func (t *tracer) follow() (exit int) {
	exit = -1
	for first := true; ; {
		var at syscall.WaitStatus
		tid, err := syscall.Wait4(-1, &at, syscall.WALL|waitOwnThread, nil)
		switch {
		case err == syscall.EINTR:
			continue
		case err != nil:
			if err != syscall.ECHILD {
				t.deny(lostProcess)
			}
			return exit
		case at.Exited() || at.Signaled():
			if t.drop(tid); tid == t.leader && at.Exited() {
				exit = at.ExitStatus()
			}
			continue
		case !at.Stopped():
			continue
		}
		th, signal, pass := t.thread(tid), at.StopSignal(), 0
		switch {
		case first && tid == t.leader && signal == syscall.SIGTRAP:
			first = false
			if unix.PtraceSetOptions(tid, traceEvents) != nil {
				t.deny("the tracer could not set its options")
			}
			th.exe = procLink(tid, "exe")
		case signal == syscall.SIGTRAP|0x80:
			t.atCall(th)
		case signal == syscall.SIGTRAP && at.TrapCause() > 0:
			t.atEvent(th, at.TrapCause())
		case signal == syscall.SIGSTOP && !th.running: // how a new thread announces itself
		default:
			pass = int(signal)
		}
		if at.TrapCause() <= 0 && signal != syscall.SIGTRAP|0x80 {
			th.running = true
		}
		unix.PtraceSyscall(tid, pass)
	}
}

func (t *tracer) atEvent(th *tracedThread, cause int) {
	message, err := unix.PtraceGetEventMsg(th.tid)
	switch cause {
	case unix.PTRACE_EVENT_CLONE, unix.PTRACE_EVENT_FORK, unix.PTRACE_EVENT_VFORK:
		if err != nil {
			t.deny(lostProcess)
			return
		}
		if child := t.thread(int(message)); child.exe == "" {
			child.exe = th.exe
		}
	case unix.PTRACE_EVENT_EXEC:
		// An exec from another thread takes over the process's own id.
		open := th.call
		if former := int(message); former != th.tid {
			t.mu.Lock()
			if open = nil; t.threads[former] != nil {
				open = t.threads[former].call
			}
			delete(t.threads, former)
			t.mu.Unlock()
		}
		th.call = nil
		was := t.recording()
		t.execs++
		if th.exe = procLink(th.tid, "exe"); !was {
			return
		}
		if open != nil {
			t.touch(th, runs, open.from, false)
		}
		t.touch(th, runs, th.exe, false)
		t.atExec(th)
	}
}

// atExec notes a run of the go tool, and where the environment has git look.
func (t *tracer) atExec(th *tracedThread) {
	env := map[string]string{}
	for kv := range strings.SplitSeq(procText(th.tid, "environ"), "\x00") {
		if name, value, ok := strings.Cut(kv, "="); ok {
			env[name] = value
		}
	}
	at := procLink(th.tid, "cwd")
	for _, name := range []string{"GIT_DIR", "GIT_COMMON_DIR"} {
		if dir := env[name]; dir != "" {
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(at, dir)
			}
			t.log.gitDirs = append(t.log.gitDirs, followed(filepath.Clean(dir)))
		}
	}
	if t.goTool != "" && th.exe == t.goTool {
		args := strings.Split(strings.TrimSuffix(procText(th.tid, "cmdline"), "\x00"), "\x00")
		t.log.goCalls = append(t.log.goCalls, goCall{followed(at), args, env})
	}
}

func (t *tracer) atCall(th *tracedThread) {
	var info [88]byte
	_, _, e := unix.Syscall6(unix.SYS_PTRACE, unix.PTRACE_GET_SYSCALL_INFO, uintptr(th.tid), uintptr(len(info)), uintptr(unsafe.Pointer(&info[0])), 0, 0)
	open := th.call
	th.call = nil
	if e != 0 {
		if e != syscall.ESRCH {
			th.call = open
			t.deny("the tracer could not read a system call")
		}
		return
	}
	if !t.recording() {
		return
	}
	word := func(at int) uint64 { return binary.LittleEndian.Uint64(info[at:]) }
	switch info[0] {
	case unix.PTRACE_SYSCALL_INFO_ENTRY:
		nr := word(24)
		c, known := calls[nr]
		switch {
		case binary.LittleEndian.Uint32(info[4:]) != nativeABI:
			t.deny("a system call from another ABI")
		case !known:
			t.deny("an unclassified system call (" + strconv.FormatUint(nr, 10) + ")")
		case c.kind != callHarmless:
			open := &openCall{call: c}
			for i := range open.args {
				open.args[i] = word(32 + 8*i)
			}
			if t.enter(th, open) {
				th.call = open
			}
		}
	case unix.PTRACE_SYSCALL_INFO_EXIT:
		if open != nil {
			t.leave(th, open, int64(word(24)))
		}
	default:
		th.call = open
	}
}

func asInt(arg uint64) int { return int(int32(uint32(arg))) }

func (t *tracer) follows(pid int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return pid > 0 && (t.log.pids[pid] || t.threads[pid] != nil)
}

// enter judges a call before it is made; wait is that its outcome matters too.
func (t *tracer) enter(th *tracedThread, c *openCall) (wait bool) {
	arg := c.args
	switch c.kind {
	case callOutside:
		t.deny("a call the recorder does not trace (" + c.name + ")")
		return false
	case callProcess:
		if !t.follows(asInt(arg[c.dir])) || c.path >= 0 && !t.follows(asInt(arg[c.path])) {
			t.deny(otherProcess + c.name + ")")
		}
		return false
	case callPidfd:
		pid, _ := strconv.Atoi(procField(th.pid, "fdinfo/"+strconv.Itoa(asInt(arg[0])), "Pid:"))
		if !t.follows(pid) {
			t.deny(otherProcess + "pidfd_getfd)")
		}
		return false
	case callClone:
		if arg[0]&newNamespace != 0 {
			t.deny("a namespace, mount or root change (clone)")
		}
		return false
	case callClone3:
		if flags, ok := th.word(arg[0]); !ok || flags&newNamespace != 0 {
			t.deny("a namespace, mount or root change (clone3)")
		}
		return false
	case callBind:
		c.bound = th.address(arg[1], int(arg[2])).unix
		return true
	case callConnect:
		t.contact(th, th.address(arg[1], int(arg[2])))
		return false
	case callSendTo:
		if arg[4] != 0 {
			t.contact(th, th.address(arg[4], int(arg[5])))
		}
		return false
	case callSendMsg:
		t.contactFrom(th, arg[1])
		return false
	case callSendMany:
		for i := range uint64(max(0, min(int(arg[2]), 1024))) {
			t.contactFrom(th, arg[1]+64*i)
		}
		return false
	case callList:
		c.from = th.fd(asInt(arg[0]))
		return true
	}
	if c.path >= 0 {
		if arg[c.path] == 0 && c.kind == callChange {
			return false
		}
		text := th.text(arg[c.path])
		if text == "" && c.dir >= 0 && c.flagsOf(th)&unix.AT_EMPTY_PATH != 0 {
			if c.kind != callExec {
				return false
			}
			c.from = th.fd(asInt(arg[c.dir]))
		} else {
			c.from = th.resolve(text, c.dir, arg)
		}
	}
	if c.path2 >= 0 {
		c.to = th.resolve(th.text(arg[c.path2]), c.dir2, arg)
	}
	if c.from != "" {
		_, err := os.Lstat(c.from)
		c.existed = err == nil
	}
	return true
}

func (c *openCall) flagsOf(th *tracedThread) (flags uint64) {
	switch {
	case c.kind == callOpenHow:
		flags, _ = th.word(c.args[c.flags])
	case c.flags >= 0:
		flags = c.args[c.flags]
	case c.flags == flagsNew:
		flags = unix.O_CREAT | unix.O_WRONLY | unix.O_TRUNC
	}
	return flags
}

func (t *tracer) leave(th *tracedThread, c *openCall, result int64) {
	failed := result < 0 && result > -4096
	missing := failed && (syscall.Errno(-result) == syscall.ENOENT || syscall.Errno(-result) == syscall.ENOTDIR)
	made := func(path string) {
		switch {
		case path == "":
		case failed:
			t.touch(th, seenStat, path, missing)
		default:
			t.log.created[followed(path)] = true
		}
	}
	switch c.kind {
	case callBind:
		if name := c.bound; !failed && name != "" {
			if name[0] != '@' {
				name = th.fromWorkDir(name)
				t.log.created[followed(name)] = true
			}
			t.bound[name] = true
		}
	case callList:
		if !failed {
			t.touch(th, seenList, c.from, false)
		}
	case callOpen, callOpenHow:
		kind, flags := seenRead, c.flagsOf(th)
		if !failed && flags&unix.O_CREAT != 0 && !c.existed {
			made(c.from)
			return
		}
		if failed || flags&unix.O_ACCMODE == unix.O_WRONLY {
			kind = seenStat
		}
		t.touch(th, kind, c.from, missing)
	case callStat, callChange:
		t.touch(th, seenStat, c.from, missing)
	case callExec:
		if failed {
			t.touch(th, seenStat, c.from, missing)
		}
	case callCreate:
		made(c.from)
	case callLink:
		t.touch(th, seenRead, c.from, missing)
		made(c.to)
	case callRename:
		t.touch(th, seenStat, c.from, missing)
		made(c.to)
	case callSymlink:
		made(c.to)
	}
}

func (t *tracer) touch(th *tracedThread, kind, path string, absent bool) {
	if path != "" {
		t.log.touched = append(t.log.touched, access{kind, followed(path), linksIn(path), absent, th.exe})
	}
}

func followed(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	if dir := filepath.Dir(path); dir != path {
		return filepath.Join(followed(dir), filepath.Base(path))
	}
	return path
}

// linksIn are the symbolic links a path goes through.
func linksIn(path string) (links []string) {
	at := "/"
	for part := range strings.SplitSeq(strings.TrimPrefix(path, "/"), "/") {
		at = filepath.Join(at, part)
		info, err := os.Lstat(at)
		if err != nil {
			break
		}
		if info.Mode()&os.ModeSymlink != 0 {
			links = append(links, at)
			if real, err := filepath.EvalSymlinks(at); err == nil {
				at = real
			}
		}
	}
	return links
}

func procText(id int, name string) string {
	text, _ := os.ReadFile(fmt.Sprintf("/proc/%d/%s", id, name))
	return string(text)
}

func procLink(id int, name string) string {
	to, _ := os.Readlink(fmt.Sprintf("/proc/%d/%s", id, name))
	return to
}

func procField(id int, name, field string) string {
	for line := range strings.SplitSeq(procText(id, name), "\n") {
		if value, ok := strings.CutPrefix(line, field); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func (th *tracedThread) fromWorkDir(path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(procLink(th.tid, "cwd"), path)
}

func (th *tracedThread) fd(n int) string {
	to := procLink(th.tid, "fd/"+strconv.Itoa(n))
	if !filepath.IsAbs(to) {
		return ""
	}
	return strings.TrimSuffix(to, " (deleted)")
}

// resolve makes a path a call names absolute, and reads the magic links of /proc as that process sees them.
func (th *tracedThread) resolve(path string, dir int, args [6]uint64) string {
	if path == "" {
		return ""
	}
	if !filepath.IsAbs(path) {
		base := ""
		if dir >= 0 && asInt(args[dir]) != atWorkDir {
			base = th.fd(asInt(args[dir]))
		} else {
			base = procLink(th.tid, "cwd")
		}
		if !filepath.IsAbs(base) {
			return ""
		}
		path = filepath.Join(base, path)
	}
	path = filepath.Clean(path)
	proc := fmt.Sprintf("/proc/%d", th.pid)
	for _, alias := range [][2]string{{"/proc/self", proc}, {"/proc/thread-self", fmt.Sprintf("%s/task/%d", proc, th.tid)}, {"/dev/fd", proc + "/fd"},
		{"/dev/stdin", proc + "/fd/0"}, {"/dev/stdout", proc + "/fd/1"}, {"/dev/stderr", proc + "/fd/2"}} {
		if below(alias[0], path) {
			path = alias[1] + strings.TrimPrefix(path, alias[0])
		}
	}
	part := strings.Split(path, "/") // "", proc, pid, name, ...
	if len(part) < 4 || part[1] != "proc" {
		return path
	}
	if _, err := strconv.Atoi(part[2]); err != nil {
		return path
	}
	link := 0
	switch {
	case part[3] == "fd" && len(part) > 4:
		link = 5
	case in(part[3], "cwd", "root", "exe"):
		link = 4
	default:
		return path
	}
	to, err := os.Readlink(strings.Join(part[:link], "/"))
	if err != nil {
		return path
	}
	if !filepath.IsAbs(to) {
		return ""
	}
	return filepath.Join(append([]string{to}, part[link:]...)...)
}

// memory reads up to n bytes of the thread's memory.
func (th *tracedThread) memory(at uint64, n int) []byte {
	f, err := os.Open(fmt.Sprintf("/proc/%d/mem", th.tid))
	if at == 0 || n <= 0 || err != nil {
		f.Close()
		return nil
	}
	defer f.Close()
	b := make([]byte, n)
	got, _ := f.ReadAt(b, int64(at))
	return b[:got]
}

func (th *tracedThread) word(at uint64) (uint64, bool) {
	b := th.memory(at, 8)
	if len(b) < 8 {
		return 0, false
	}
	return binary.LittleEndian.Uint64(b), true
}

func (th *tracedThread) text(at uint64) string {
	var out []byte
	for len(out) < 4096 && at != 0 {
		b := th.memory(at+uint64(len(out)), 256)
		if end := bytes.IndexByte(b, 0); end >= 0 {
			return string(append(out, b[:end]...))
		}
		if len(b) == 0 {
			break
		}
		out = append(out, b...)
	}
	return string(out)
}

// netAddress is where a socket is pointed; unix is a path, or "@name" for one that is in no directory.
type netAddress struct {
	family uint16 // 0 with unread
	ip     net.IP
	port   int
	unix   string
	unread bool
}

func (th *tracedThread) address(at uint64, size int) netAddress {
	b := th.memory(at, min(size, 128))
	if len(b) < 2 {
		return netAddress{unread: true}
	}
	a := netAddress{family: binary.LittleEndian.Uint16(b)}
	switch {
	case a.family == unix.AF_UNIX:
		name, _, _ := bytes.Cut(b[2:], []byte{0})
		if a.unix = string(name); len(b) > 2 && b[2] == 0 {
			a.unix = "@" + string(bytes.TrimRight(b[3:], "\x00"))
		}
	case a.family == unix.AF_INET && len(b) >= 8:
		a.port, a.ip = int(binary.BigEndian.Uint16(b[2:])), net.IP(b[4:8])
	case a.family == unix.AF_INET6 && len(b) >= 24:
		a.port, a.ip = int(binary.BigEndian.Uint16(b[2:])), net.IP(b[8:24])
	case a.family == unix.AF_INET || a.family == unix.AF_INET6:
		return netAddress{unread: true}
	}
	return a
}

// contactFrom judges the address in a message header, if it has one.
func (t *tracer) contactFrom(th *tracedThread, header uint64) {
	b := th.memory(header, 12)
	if len(b) < 12 {
		t.contact(th, netAddress{unread: true})
		return
	}
	if at, size := binary.LittleEndian.Uint64(b), binary.LittleEndian.Uint32(b[8:]); at != 0 && size != 0 {
		t.contact(th, th.address(at, int(size)))
	}
}

// contact lets a row speak only to what it started itself.
func (t *tracer) contact(th *tracedThread, a netAddress) {
	switch {
	case a.unread:
		t.deny("a connect the tracer could not decode")
	case a.family == unix.AF_UNSPEC || a.family == unix.AF_NETLINK:
	case a.family == unix.AF_UNIX:
		name := a.unix
		if !strings.HasPrefix(name, "@") {
			name = followed(th.fromWorkDir(name))
			if _, err := os.Lstat(name); errors.Is(err, os.ErrNotExist) {
				return
			}
		}
		if !t.bound[name] && !t.bound[a.unix] {
			t.deny(otherSocket)
		}
	case a.family != unix.AF_INET && a.family != unix.AF_INET6:
		t.deny("a connect to an unclassified address family")
	case !a.ip.IsLoopback():
		t.deny("a connect to a non-loopback address")
	case !t.listensOn(th.tid, a.port):
		t.deny(otherSocket)
	}
}

// listensOn is whether a followed process holds a socket that serves this local port.
func (t *tracer) listensOn(tid, port int) bool {
	sockets := map[string]bool{}
	for _, table := range []string{"tcp", "tcp6", "udp", "udp6"} {
		for line := range strings.SplitSeq(procText(tid, "net/"+table), "\n") {
			f := strings.Fields(line)
			if len(f) < 10 {
				continue
			}
			_, hex, _ := strings.Cut(f[1], ":")
			n, err := strconv.ParseInt(hex, 16, 32)
			if listening := f[3] == "0A" || strings.HasPrefix(table, "udp"); err == nil && int(n) == port && listening {
				sockets["socket:["+f[9]+"]"] = true
			}
		}
	}
	if len(sockets) == 0 {
		return false
	}
	for pid := range t.log.pids {
		open, _ := os.ReadDir(fmt.Sprintf("/proc/%d/fd", pid))
		for _, fd := range open {
			if sockets[procLink(pid, "fd/"+fd.Name())] {
				return true
			}
		}
	}
	return false
}
