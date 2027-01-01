//go:build unix

package cellstop

import "syscall"

const keptOpenFlags = syscall.O_NOFOLLOW | syscall.O_NONBLOCK
