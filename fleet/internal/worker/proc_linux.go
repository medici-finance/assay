package worker

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	prGetDumpable       = 3
	prSetDumpable       = 4
	prSetChildSubreaper = 36
)

// harden makes this process unreadable through /proc to other processes of the same user (its start
// environment holds the attempt token), and the parent of every orphaned descendant, so that a child
// which left its process group can still be found and killed. An error means that code run by this worker
// could get at the token: also when this is not PID 1, as whatever started it then holds the token too,
// can be killed or stopped, and is not protected.
func harden() error {
	if _, _, e := syscall.RawSyscall(syscall.SYS_PRCTL, prSetDumpable, 0, 0); e != 0 {
		return e
	}
	if _, _, e := syscall.RawSyscall(syscall.SYS_PRCTL, prSetChildSubreaper, 1, 0); e != 0 {
		return e
	}
	if d, _, e := syscall.RawSyscall(syscall.SYS_PRCTL, prGetDumpable, 0, 0); e != 0 || d != 0 {
		return fmt.Errorf("process is still dumpable (%d, %v)", d, e)
	}
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return err
	}
	if !strings.Contains(string(status), "\nCapEff:\t0000000000000000\n") {
		return errors.New("the worker has capabilities, which its children would share")
	}
	if os.Getpid() != 1 {
		return errors.New("the worker is not PID 1 of its container")
	}
	return nil
}

// ownSignals takes every signal, so that none that a child sends can end PID 1 (the kernel already drops
// SIGKILL and SIGSTOP from inside the container). A SIGTERM may come from the node or from a child, so it
// only makes the worker ask the controller at once whether it may go on; the node follows with SIGKILL.
func (w *worker) ownSignals() {
	signal.Reset()
	c := make(chan os.Signal, 16)
	signal.Notify(c)
	go func() {
		for s := range c {
			if s == syscall.SIGTERM {
				select {
				case w.term <- struct{}{}:
				default:
				}
				time.Sleep(200 * time.Millisecond) // a child must not make this a flood
			}
		}
	}()
}

// deadChild names a child that has ended and leaves it to be waited for; 0 when there is none.
func deadChild() int {
	const all, exited, noWait = 0, 4, 0x01000000
	var info [128]byte // siginfo_t: signo, errno, code, (padding,) pid
	_, _, e := syscall.RawSyscall6(syscall.SYS_WAITID, all, 0, uintptr(unsafe.Pointer(&info)), exited|noWait|syscall.WNOHANG, 0, 0)
	if e != 0 {
		return 0
	}
	return int(*(*int32)(unsafe.Pointer(&info[8+unsafe.Sizeof(uintptr(0))])))
}

func ownedByMe(path string) bool {
	var st syscall.Stat_t
	return syscall.Lstat(path, &st) == nil && int(st.Uid) == os.Geteuid()
}

// removeIPC removes the System V shared memory, semaphores and message queues and the POSIX message queues of this user. They outlive the
// processes that made them. Only for PID 1: elsewhere the user's other programs have some too.
func removeIPC() error {
	me := strconv.Itoa(os.Geteuid())
	for _, k := range []struct {
		name string
		call uintptr
	}{{"shm", syscall.SYS_SHMCTL}, {"sem", syscall.SYS_SEMCTL}, {"msg", syscall.SYS_MSGCTL}} {
		b, err := os.ReadFile("/proc/sysvipc/" + k.name)
		if errors.Is(err, os.ErrNotExist) { // a kernel without them
			continue
		} else if err != nil {
			return err
		}
		lines := strings.Split(string(b), "\n")
		head := strings.Fields(lines[0])
		uid, cuid := slices.Index(head, "uid"), slices.Index(head, "cuid")
		if uid < 0 || cuid < 0 {
			return fmt.Errorf("/proc/sysvipc/%s has another form than known", k.name)
		}
		for _, l := range lines[1:] {
			f := strings.Fields(l)
			if len(f) != len(head) || f[uid] != me && f[cuid] != me {
				continue
			}
			id, err := strconv.Atoi(f[1])
			if err != nil {
				return err
			}
			// IPC_RMID is 0, and so is every other argument.
			if _, _, e := syscall.Syscall6(k.call, uintptr(id), 0, 0, 0, 0, 0); e != 0 && e != syscall.EINVAL && e != syscall.EIDRM {
				return fmt.Errorf("%s %d: %w", k.name, id, e)
			}
		}
	}
	// Container runtimes mount this. Where it is not mounted, nobody can list the queues.
	const queues = "/dev/mqueue"
	names, err := os.ReadDir(queues)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, n := range names {
		if !ownedByMe(filepath.Join(queues, n.Name())) {
			continue
		}
		name, err := syscall.BytePtrFromString(n.Name())
		if err != nil {
			return err
		}
		if _, _, e := syscall.Syscall(syscall.SYS_MQ_UNLINK, uintptr(unsafe.Pointer(name)), 0, 0); e != 0 && e != syscall.ENOENT {
			return fmt.Errorf("queue %s: %w", n.Name(), e)
		}
	}
	return nil
}

// alterable reports whether a child could change what is found at path, or put something there.
func alterable(path string) bool {
	if os.Geteuid() == 0 { // only with FLEET_WORKER_ALLOW_UNSAFE; every path would be
		return false
	}
	path, err := filepath.EvalSymlinks(path)
	if err != nil || !filepath.IsAbs(path) {
		return true
	}
	const readOnly, writeOK, sticky = 1, 2, 0o1000
	for p := path; ; p = filepath.Dir(p) {
		var fs syscall.Statfs_t
		var st syscall.Stat_t
		if syscall.Statfs(p, &fs) != nil || syscall.Stat(p, &st) != nil {
			return true
		}
		if fs.Flags&readOnly == 0 && (int(st.Uid) == os.Geteuid() ||
			syscall.Access(p, writeOK) == nil && (p == path || st.Mode&sticky == 0)) {
			return true
		}
		if p == "/" {
			return false
		}
	}
}

type procInfo struct {
	pid, ppid int
	zombie    bool
}

func killPod()     { _ = syscall.Kill(-1, syscall.SIGKILL) } // every process but this one, when it is PID 1
func kill(pid int) { _ = syscall.Kill(pid, syscall.SIGKILL) }
func reap(pid int) { _, _ = syscall.Wait4(pid, nil, syscall.WNOHANG, nil) }

// descendants lists every process below this one, leaving out the subtrees rooted at skip.
func descendants(skip map[int]bool) []procInfo {
	d, err := os.Open("/proc")
	if err != nil {
		return nil
	}
	defer func() { _ = d.Close() }()
	names, _ := d.Readdirnames(-1)
	kids := map[int][]procInfo{}
	for _, n := range names {
		pid, err := strconv.Atoi(n)
		if err != nil {
			continue
		}
		b, err := os.ReadFile("/proc/" + n + "/stat")
		if err != nil {
			continue
		}
		// pid (comm) state ppid ...; comm may itself hold spaces and brackets.
		f := strings.Fields(string(b[strings.LastIndexByte(string(b), ')')+1:]))
		if len(f) < 2 {
			continue
		}
		ppid, _ := strconv.Atoi(f[1])
		kids[ppid] = append(kids[ppid], procInfo{pid, ppid, f[0] == "Z"})
	}
	var out []procInfo
	var walk func(int)
	walk = func(p int) {
		for _, k := range kids[p] {
			if !skip[k.pid] {
				out = append(out, k)
				walk(k.pid)
			}
		}
	}
	walk(os.Getpid())
	return out
}

// inMemory says whether what is written to dir stays off every disk.
func inMemory(dir string) error {
	var s syscall.Statfs_t
	if err := syscall.Statfs(dir, &s); err != nil {
		return err
	}
	if t := int64(s.Type) & 0xffffffff; t != 0x01021994 && t != 0x858458f6 { // tmpfs, ramfs
		return errors.New("it is not kept in memory")
	}
	return nil
}
