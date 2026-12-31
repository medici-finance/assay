//go:build unix

package worker

import "syscall"

// noWaitNoLink opens a file without waiting for a pipe and without following a link.
const noWaitNoLink = syscall.O_NONBLOCK | syscall.O_NOFOLLOW
