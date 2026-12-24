package board

import "golang.org/x/sys/unix"

const nativeABI = 0xc000003e

// ownCalls are the older calls that only this architecture still has.
func ownCalls() map[uint64]call {
	stat, change, create := onPath(callStat, noArg, 0, noArg), onPath(callChange, noArg, 0, noArg), onPath(callCreate, noArg, 0, noArg)
	all := map[uint64]call{
		unix.SYS_GETDENTS: {kind: callList}, unix.SYS_OPEN: onPath(callOpen, noArg, 0, 1), unix.SYS_CREAT: onPath(callOpen, noArg, 0, flagsNew),
		unix.SYS_STAT: stat, unix.SYS_LSTAT: stat, unix.SYS_ACCESS: stat, unix.SYS_READLINK: stat,
		unix.SYS_CHMOD: change, unix.SYS_CHOWN: change, unix.SYS_LCHOWN: change, unix.SYS_UTIME: change, unix.SYS_UTIMES: change,
		unix.SYS_UNLINK: change, unix.SYS_RMDIR: change, unix.SYS_FUTIMESAT: onPath(callChange, 0, 1, noArg),
		unix.SYS_MKDIR: create, unix.SYS_MKNOD: create, unix.SYS_LINK: onTwo(callLink, noArg, 0, noArg, 1),
		unix.SYS_RENAME: onTwo(callRename, noArg, 0, noArg, 1), unix.SYS_SYMLINK: onTwo(callSymlink, noArg, noArg, noArg, 1),
	}
	for _, nr := range []uint64{
		unix.SYS_ARCH_PRCTL, unix.SYS_PIPE, unix.SYS_DUP2, unix.SYS_POLL, unix.SYS_SELECT, unix.SYS_EPOLL_WAIT,
		unix.SYS_EPOLL_CREATE, unix.SYS_ALARM, unix.SYS_PAUSE, unix.SYS_TIME, unix.SYS_GETPGRP,
		unix.SYS_INOTIFY_INIT, unix.SYS_EVENTFD, unix.SYS_SIGNALFD, unix.SYS_FORK, unix.SYS_VFORK,
	} {
		all[nr] = call{}
	}
	return all
}
