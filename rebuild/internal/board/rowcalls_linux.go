//go:build amd64 || arm64

package board

import (
	"maps"

	"golang.org/x/sys/unix"
)

// What each system call does that a read set must know of. A call that is not here stops the recording, so that a new
// kernel's calls are never taken for harmless.

type callKind int

const (
	callHarmless callKind = iota // names no path and reaches no other process
	callOpen
	callOpenHow // the flags are in a struct
	callStat    // looks at a path
	callChange  // changes a path without reading it
	callCreate
	callLink    // reads the first path, creates the second
	callRename  // looks at the first path, creates the second
	callSymlink // creates the second path
	callList
	callExec
	callConnect
	callSendTo
	callSendMsg
	callSendMany
	callBind
	callClone
	callClone3
	callProcess // reaches another process by its id
	callPidfd   // reaches another process by a descriptor for it
	callOutside // leaves the namespace or the root
)

const (
	noArg     = -1
	flagsNew  = -2 // creat has no flags argument: it always creates and truncates
	atWorkDir = -100
)

// call says which arguments hold the path, the directory it starts at and the flags.
type call struct {
	kind             callKind
	dir, path, flags int
	dir2, path2      int
	name             string
}

func onPath(kind callKind, dir, path, flags int) call {
	return call{kind, dir, path, flags, noArg, noArg, ""}
}

func onTwo(kind callKind, dir, path, dir2, path2 int) call {
	return call{kind, dir, path, noArg, dir2, path2, ""}
}

var calls = func() map[uint64]call {
	stat, change, create := onPath(callStat, noArg, 0, noArg), onPath(callChange, noArg, 0, noArg), onPath(callCreate, 0, 1, noArg)
	statAt, changeAt := onPath(callStat, 0, 1, noArg), onPath(callChange, 0, 1, noArg)
	all := map[uint64]call{
		unix.SYS_OPENAT: onPath(callOpen, 0, 1, 2), unix.SYS_OPENAT2: onPath(callOpenHow, 0, 1, 2),
		unix.SYS_NEWFSTATAT: onPath(callStat, 0, 1, 3), unix.SYS_STATX: onPath(callStat, 0, 1, 2),
		unix.SYS_FACCESSAT: statAt, unix.SYS_FACCESSAT2: statAt, unix.SYS_READLINKAT: statAt,
		unix.SYS_CHDIR: stat, unix.SYS_STATFS: stat, unix.SYS_GETXATTR: stat, unix.SYS_LGETXATTR: stat,
		unix.SYS_LISTXATTR: stat, unix.SYS_LLISTXATTR: stat,
		unix.SYS_SETXATTR: change, unix.SYS_LSETXATTR: change, unix.SYS_REMOVEXATTR: change, unix.SYS_LREMOVEXATTR: change,
		unix.SYS_TRUNCATE: change, unix.SYS_FCHMODAT: changeAt, unix.SYS_UNLINKAT: changeAt,
		unix.SYS_FCHMODAT2: onPath(callChange, 0, 1, 3), unix.SYS_UTIMENSAT: onPath(callChange, 0, 1, 3),
		unix.SYS_FCHOWNAT: onPath(callChange, 0, 1, 4), unix.SYS_MKDIRAT: create, unix.SYS_MKNODAT: create,
		unix.SYS_LINKAT: onTwo(callLink, 0, 1, 2, 3), unix.SYS_SYMLINKAT: onTwo(callSymlink, noArg, noArg, 1, 2),
		unix.SYS_RENAMEAT: onTwo(callRename, 0, 1, 2, 3), unix.SYS_RENAMEAT2: onTwo(callRename, 0, 1, 2, 3),
		unix.SYS_EXECVE: onPath(callExec, noArg, 0, noArg), unix.SYS_EXECVEAT: onPath(callExec, 0, 1, 4),
		unix.SYS_GETDENTS64: {kind: callList}, unix.SYS_CONNECT: {kind: callConnect}, unix.SYS_BIND: {kind: callBind},
		unix.SYS_SENDTO: {kind: callSendTo}, unix.SYS_SENDMSG: {kind: callSendMsg}, unix.SYS_SENDMMSG: {kind: callSendMany},
		unix.SYS_CLONE: {kind: callClone}, unix.SYS_CLONE3: {kind: callClone3}, unix.SYS_PIDFD_GETFD: {kind: callPidfd},
		unix.SYS_PTRACE:            {kind: callProcess, dir: 1, path: noArg, name: "ptrace"},
		unix.SYS_PROCESS_VM_READV:  {kind: callProcess, dir: 0, path: noArg, name: "process_vm_readv"},
		unix.SYS_PROCESS_VM_WRITEV: {kind: callProcess, dir: 0, path: noArg, name: "process_vm_writev"},
		unix.SYS_PIDFD_OPEN:        {kind: callProcess, dir: 0, path: noArg, name: "pidfd_open"},
		unix.SYS_KCMP:              {kind: callProcess, dir: 0, path: 1, name: "kcmp"},
	}
	for name, nr := range map[string]uint64{
		"unshare": unix.SYS_UNSHARE, "setns": unix.SYS_SETNS, "mount": unix.SYS_MOUNT, "umount2": unix.SYS_UMOUNT2,
		"pivot_root": unix.SYS_PIVOT_ROOT, "chroot": unix.SYS_CHROOT, "fsopen": unix.SYS_FSOPEN, "fsmount": unix.SYS_FSMOUNT,
		"fspick": unix.SYS_FSPICK, "fsconfig": unix.SYS_FSCONFIG, "open_tree": unix.SYS_OPEN_TREE, "move_mount": unix.SYS_MOVE_MOUNT,
		"mount_setattr": unix.SYS_MOUNT_SETATTR, "open_by_handle_at": unix.SYS_OPEN_BY_HANDLE_AT,
	} {
		all[nr] = call{kind: callOutside, name: name}
	}
	for _, nr := range harmlessCalls {
		all[nr] = call{}
	}
	maps.Copy(all, ownCalls())
	return all
}()

var harmlessCalls = []uint64{
	// open files and memory
	unix.SYS_READ, unix.SYS_WRITE, unix.SYS_CLOSE, unix.SYS_CLOSE_RANGE, unix.SYS_FSTAT, unix.SYS_LSEEK,
	unix.SYS_MMAP, unix.SYS_MPROTECT, unix.SYS_MUNMAP, unix.SYS_BRK, unix.SYS_MREMAP, unix.SYS_MSYNC,
	unix.SYS_MINCORE, unix.SYS_MADVISE, unix.SYS_MLOCK, unix.SYS_MLOCK2, unix.SYS_MUNLOCK, unix.SYS_MLOCKALL,
	unix.SYS_MUNLOCKALL, unix.SYS_MEMBARRIER, unix.SYS_MBIND, unix.SYS_SET_MEMPOLICY, unix.SYS_GET_MEMPOLICY,
	unix.SYS_IOCTL, unix.SYS_PREAD64, unix.SYS_PWRITE64, unix.SYS_READV, unix.SYS_WRITEV, unix.SYS_PREADV,
	unix.SYS_PWRITEV, unix.SYS_PREADV2, unix.SYS_PWRITEV2, unix.SYS_SENDFILE, unix.SYS_SPLICE, unix.SYS_TEE,
	unix.SYS_VMSPLICE, unix.SYS_COPY_FILE_RANGE,
	unix.SYS_DUP, unix.SYS_DUP3, unix.SYS_PIPE2, unix.SYS_FCNTL, unix.SYS_FLOCK, unix.SYS_FSYNC,
	unix.SYS_FDATASYNC, unix.SYS_SYNC_FILE_RANGE, unix.SYS_SYNCFS, unix.SYS_FTRUNCATE, unix.SYS_FALLOCATE,
	unix.SYS_FADVISE64, unix.SYS_READAHEAD, unix.SYS_FCHDIR, unix.SYS_FCHMOD, unix.SYS_FCHOWN,
	unix.SYS_FSTATFS, unix.SYS_FGETXATTR, unix.SYS_FLISTXATTR, unix.SYS_FSETXATTR, unix.SYS_FREMOVEXATTR,
	unix.SYS_GETCWD, unix.SYS_UMASK, unix.SYS_MEMFD_CREATE,
	unix.SYS_IO_SETUP, unix.SYS_IO_DESTROY, unix.SYS_IO_SUBMIT, unix.SYS_IO_CANCEL, unix.SYS_IO_GETEVENTS,
	unix.SYS_IO_PGETEVENTS,
	// signals, scheduling and time
	unix.SYS_RT_SIGACTION, unix.SYS_RT_SIGPROCMASK, unix.SYS_RT_SIGRETURN, unix.SYS_RT_SIGPENDING,
	unix.SYS_RT_SIGTIMEDWAIT, unix.SYS_RT_SIGQUEUEINFO, unix.SYS_RT_SIGSUSPEND, unix.SYS_RT_TGSIGQUEUEINFO,
	unix.SYS_SIGALTSTACK, unix.SYS_RESTART_SYSCALL,
	unix.SYS_SCHED_YIELD, unix.SYS_SCHED_GETAFFINITY, unix.SYS_SCHED_SETAFFINITY, unix.SYS_SCHED_GETPARAM,
	unix.SYS_SCHED_SETPARAM, unix.SYS_SCHED_GETSCHEDULER, unix.SYS_SCHED_SETSCHEDULER, unix.SYS_SCHED_GETATTR,
	unix.SYS_SCHED_SETATTR, unix.SYS_SCHED_GET_PRIORITY_MAX, unix.SYS_SCHED_GET_PRIORITY_MIN,
	unix.SYS_SCHED_RR_GET_INTERVAL, unix.SYS_GETCPU, unix.SYS_GETPRIORITY, unix.SYS_SETPRIORITY,
	unix.SYS_IOPRIO_GET, unix.SYS_IOPRIO_SET,
	unix.SYS_NANOSLEEP, unix.SYS_CLOCK_NANOSLEEP, unix.SYS_CLOCK_GETTIME, unix.SYS_CLOCK_GETRES,
	unix.SYS_GETTIMEOFDAY, unix.SYS_GETITIMER, unix.SYS_SETITIMER, unix.SYS_TIMES,
	unix.SYS_TIMER_CREATE, unix.SYS_TIMER_SETTIME, unix.SYS_TIMER_GETTIME, unix.SYS_TIMER_GETOVERRUN,
	unix.SYS_TIMER_DELETE, unix.SYS_TIMERFD_CREATE, unix.SYS_TIMERFD_SETTIME, unix.SYS_TIMERFD_GETTIME,
	unix.SYS_EVENTFD2, unix.SYS_SIGNALFD4, unix.SYS_EPOLL_CREATE1, unix.SYS_EPOLL_CTL, unix.SYS_EPOLL_PWAIT,
	unix.SYS_EPOLL_PWAIT2, unix.SYS_PPOLL, unix.SYS_PSELECT6, unix.SYS_INOTIFY_INIT1,
	// the process itself
	unix.SYS_GETPID, unix.SYS_GETPPID, unix.SYS_GETTID, unix.SYS_GETUID, unix.SYS_GETEUID, unix.SYS_GETGID,
	unix.SYS_GETEGID, unix.SYS_GETRESUID, unix.SYS_GETRESGID, unix.SYS_GETGROUPS, unix.SYS_GETPGID,
	unix.SYS_SETPGID, unix.SYS_GETSID, unix.SYS_SETSID, unix.SYS_SETUID, unix.SYS_SETGID, unix.SYS_SETREUID,
	unix.SYS_SETREGID, unix.SYS_SETRESUID, unix.SYS_SETRESGID, unix.SYS_SETFSUID, unix.SYS_SETFSGID,
	unix.SYS_SETGROUPS, unix.SYS_CAPGET, unix.SYS_CAPSET, unix.SYS_PRCTL, unix.SYS_PERSONALITY, unix.SYS_SECCOMP,
	unix.SYS_GETRLIMIT, unix.SYS_SETRLIMIT, unix.SYS_PRLIMIT64, unix.SYS_GETRUSAGE, unix.SYS_SYSINFO,
	unix.SYS_UNAME, unix.SYS_GETRANDOM,
	unix.SYS_EXIT, unix.SYS_EXIT_GROUP, unix.SYS_WAIT4, unix.SYS_WAITID, unix.SYS_KILL, unix.SYS_TKILL,
	unix.SYS_TGKILL, unix.SYS_PIDFD_SEND_SIGNAL,
	unix.SYS_SET_TID_ADDRESS, unix.SYS_SET_ROBUST_LIST, unix.SYS_GET_ROBUST_LIST, unix.SYS_FUTEX,
	unix.SYS_FUTEX_WAITV, unix.SYS_RSEQ,
	// sockets that are not being pointed at anyone
	unix.SYS_SOCKET, unix.SYS_SOCKETPAIR, unix.SYS_LISTEN, unix.SYS_ACCEPT, unix.SYS_ACCEPT4,
	unix.SYS_GETSOCKNAME, unix.SYS_GETPEERNAME, unix.SYS_SETSOCKOPT, unix.SYS_GETSOCKOPT, unix.SYS_SHUTDOWN,
	unix.SYS_RECVFROM, unix.SYS_RECVMSG, unix.SYS_RECVMMSG,
}
